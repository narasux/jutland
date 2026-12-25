# Jutland 已知性能热点与判定公式

> 本文件记录 2026-12-25 的排查快照和首轮优化后的状态；代码行号、配置数值和性能占比都会变化。
> 已修项目集中在 §1，仍开放的检查项在 §2–§3；每轮优化前重新采样确认，不要把历史占比当作当前数据。
> 完整背景、原始数据和提交级证据见 [2026-12-25 缩放卡帧排查报告](../../../../docs/performance/2026-12-25-zoom-stutter-report.md)。

## 1. 已修：密集舰队 Update 的空间桶查询放大

**状态（2026-12-25）：已修，commit `6fa172c9`。** `combatIndex` 记录当前索引中 `shipBounds` / `planeBounds` 实际占用的桶范围，查询半径盒先与它求交，只访问交集内的桶。这样既跳过地图外的空桶，也不依赖“单位一定在地图内”的假设；修复后 TestAll 120 拍同命令 A/B 的 Update p50 为 **16.03 → 4.78 ms**、p99 **23.04 → 6.84 ms**，`eachBucket` 累计样本 **46.4% → 4.3%**。下面保留修复前的现象、公式和证据，用于确认是否回退或重新出现。

**修复前现象**：`TestAll`（达尔文港，265 艘舰）默认档单拍 Update 中位数 11.6–12.6 ms、p99 约 16–17 ms；最远档 Update p50 16.7 ms。即使不缩放，Update 也已经接近/超过 60 Hz 预算。

**pprof（2026-12-25）**：

- `MissionManager.Update` 累计 39.4%，`updateCombatPhase` 38.5%，`updateShipWeaponFire` / `shipFireTargets` 34.6%。
- `eachBucket` 累计 35.6%，其中 [spatial.go](../../../../pkg/mission/manager/spatial.go) 的 `eachBucket` 内层 `buckets[combatCellKey(ix, iy)]` 占 330 ms（总样本 1.04 s；修复前）。
- `runtime.mapaccess1_fast64` flat 16.35%、累计 31.73%。

**位置与机制**：

- [`spatial.go`](../../../../pkg/mission/manager/spatial.go)：`combatCellSize = 8`；`combatIndex` 用 `map[uint64][]*BattleShip` / `map[uint64][]*Plane` 存桶；修复前 `eachBucket` 对半径 `radius` 遍历 `(2*ceil(radius/8)+1)²` 个桶，每个桶做一次 map 查找，**没有边界限制**。现在查询只遍历与 `shipBounds`/`planeBounds` 的交集。
- [`combat.go`](../../../../pkg/mission/manager/combat.go) `shipFireTargets`：`queryRange := max(ship.Weapon.MaxToShipRange, ship.Weapon.MaxToSubmergedRange)`，使用整舰的静态最大射程，不区分当前哪组武器已装填。
- `AnyReloaded()` 为真就会进入 `shipFireTargets`；因此只要一座短程炮装填好，超远程导弹即使还在再装填也会触发大范围扫描。

**桶数量公式（验证热点时手算）**：

```text
rangeCells = max(MaxToShipRange, MaxToSubmergedRange)   # 运行时值，不是配置原始值
rings      = ceil(rangeCells / 8)
buckets    = (2*rings + 1)^2                            # 修复前 eachBucket 的实际循环次数
mapBuckets = ceil(mapWidth / 8) * ceil(mapHeight / 8)   # 地图内最多有多少桶
```

配置里的 `range` 在初始化阶段常会除以 2；现代导弹、火箭、鱼雷的初始化在 `pkg/mission/object/initialize`，以运行时值为准。

**2026-12-25 的极端值**：

| 舰船 | 运行时最大对舰射程（格） | rings | 单次主查询桶数 |
|---|---:|---:|---:|
| `america` | 3680 | 460 | 848,241 |
| `kentucky_bbg_1956` | 1100 | 138 | 76,729 |
| `nanchang` | 750 | 94 | 35,721 |
| `kunming` | 270 | 34 | 4,761 |
| `lanzhou` | 200 | 25 | 2,601 |
| 全 265 艘合计 | — | — | 979,761 |

达尔文港 128×128，按 8 格一桶只有 16×16 = 256 个桶。America 单次主查询的桶数约为整张地图桶网格的 3313 倍。前三艘贡献约 98% 的整轮桶访问量。把查询框夹到地图内后，全 265 艘的理论整轮桶访问量约 1 万（约 1/98）。

**时间线候选原因**：

- `fcc1280c`（2026-12-14）给 America 加 Trident 发射架，配置 `range: 7360`（`configs/missile_launchers.json5`），折算 3680 格。
- `e18da1ff`（2026-12-12）加入 Nanchang（YJ-20 配置 range 1500，折算 750 格），随后进入 `TestAll`。
- 两者都让本来 1–25 格量级的典型交火搜索变成全图/超远距离扫描。
- 这是时间线推断，不是旧版本 A/B 证明；以重新 profile 为准。

**修复前建议与落地情况**：

1. **已完成**：查询范围与本拍索引实际有单位的桶范围求交；没有改桶容器和地图参数，先拿低风险收益。回归测试覆盖范围裁剪与原有的距离复核语义。
2. **未做**：只用“当前已装填武器组”的最大射程（P0-2）。需要先处理目标选择语义：`FireAt` 的 `Primary`/`Secondary` 会参考整舰静态最大射程，缩小搜索范围可能改变远程武器装填时先选哪个目标的结果；不要当作纯性能改动直接上。
3. **未做**：在主查询里顺带收集近程应急/反潜/最近目标，减少同一拍重复 `eachShip`。
4. **长期方向**：把桶容器改成按 `(x,y)` 索引的连续切片，省掉哈希并天然限制在界内；这项改动更大，需要在当前裁剪版本后重新 profile 确认还有足够收益再做。

### 1.2 已修：碰撞几何重复计算 sin/cos（`4a658cde`）

- [`geometry.go`](../../../../pkg/utils/geometry/geometry.go) 的 `RotatedRectContact` 原来每处理一个投影轴、一个矩形就要重新算 `math.Sin/Cos`；现在构造 `rotatedRect` 时只算一次，后续投影和最近点计算复用同一组 sin/cos。
- 证据：微基准 **96.2 → 52.6 ns/op**；TestAll pprof 中 `RotatedRectContact` 累计样本 **4.51% → 1.57%**。
- 行为等价由既有五个旋转矩形接触场景的几何测试覆盖。

### 1.3 已修：每拍重建的 map（`d7e5f1c3`、`5cff64fe`）

- `updateObjectTrails` 的停船舰只尾流淡出表、`targetAttackerLoads` 的飞机目标/基地占用表改成 `MissionManager` 字段，每拍先清空再重建；目标占用表的内层 `byBase` map 在目标继续被使用时复用。
- 证据（265 单位微基准）：尾流表每拍 **13,608 B / 3 allocs → 0 B / 0 allocs**、**7.4 → 6.6 µs/op**；目标占用表 **9,304 B / 47 allocs → 0 B / 0 allocs**、**12.5 → 11.1 µs/op**。
- 回归测试覆盖“每拍清空后不会残留上一拍 UID/目标/基地计数”；后续再加复用 map 时沿用同样做法并补清空测试。

## 2. 仍开放：最远档地图绘制每格一次 DrawImage

- [`pkg/mission/drawer/camera.go`](../../../../pkg/mission/drawer/camera.go) 的 `drawCameraView` 按当前相机范围逐格调用 `ForDrawBlocksByCharAndPosZoom`，每个可见格再 `screen.DrawImage`；浅海/海岸会叠两层。
- 1280×720 时循环范围：默认档 zoom=4 共 96 格，最远档 zoom=1 共 1050 格（约 10.9 倍）。最远档每帧实际 `DrawImage` 次数通常还要更高。
- 2026-12-25 珍珠港测量：Draw p50 0.64 ms（默认档）→ 2.98 ms（最远档）；Update+Draw 配对帧 p99 2.57 → 6.57 ms。最远档在 120 Hz（8.33 ms 帧预算）下余量很薄。
- 优化方向：最远档使用 2×2/4×4 超级地图块，或按相机/档位缓存屏幕大小的地形层；要检查接缝、最近邻过滤、地图边缘和内存增量。优先做超级地图块，因为它在静止和移动相机下都能减少提交次数。

## 3. 仍开放：缩放切档/预热

- [`pkg/mission/manager/manager.go`](../../../../pkg/mission/manager/manager.go) `updateMapBlockPrewarm`：当前档 24 张/拍、空闲 4 张/拍、每拍共享像素预算约 4 MiB RGBA 与 3 ms 时间片，缩放变化后 burst 45 拍。2026-12-25 `fdfd0f96` 起当前视野和相邻视野共享剩余张数、像素与时间预算。
- [`pkg/resources/images/mapblock/block.go`](../../../../pkg/resources/images/mapblock/block.go) `SchedulePrewarmAround` / `StepPrewarm`：按张数和像素面积限制；时间片兜底 CPU 侧创建，GPU 上传/合成是否同步仍以实测为准。
- 相邻档预热使用当前档的 `camera.Width/Height` 调度，而不是按目标档位的格子数换算。1× 缩到 0.5× 时同一区域所需格子数翻倍，实际只预热了约 1/4 面积；第一次缩小时剩余缺口要靠后续 burst 补齐。
- 2026-12-25 后续尝试了两种修正：按屏幕中心缩放后的目标视野预热所有相邻档，以及只对放大方向这样预热。两者都没有在非前台 A/B 下稳定改善 `frame CPU p99`，已回退；同一 cycle 的 zoom=8 阶段 p99 在多次运行中约 **1.5–7.6 ms** 波动，受窗口遮挡、调度和 GC 时机影响很大。重新尝试前，需要可靠的前台 60/120 Hz 测量，并同时记录 GC、预热队列和实际生成张数；不要再把“预热视野覆盖”当作已经证实的修复。
- `jutland-profile --gc-percent` 可做 GC 归因对照（默认 50%，-1 关闭 GC）。2026-12-25 在后台窗口（ActualFPS≈9.5）的一次 50% vs -1 对照中，Update/Draw p99 接近，且两边都没有复现 zoom=8 尖峰；这还不能排除个别尖峰与 GC 有关，但说明后台单轮 phase p99 不足以归因 GC 或预热面积。
- 高倍档单张缓存尺寸：zoom=1 33×33、zoom=4 129×129、zoom=8 257×257、zoom=16 513×513。24 张 513×513 的 RGBA 约 24.1 MiB；`fdfd0f96` 已改为每拍约 4 MiB RGBA 的像素预算，并让当前/相邻视野共享剩余预算。
- 缓存没有淘汰：`zoomData` 一旦生成只在换关卡 `Init` 时清空。以珍珠港 15931 个非海洋格 × 5 个缩放档全部缓存估算，缩放缓存层约 20.8 GiB（理论上限，短局不会全量达到）。长时间平移/缩放是风险。
- 逐阶段探针（2026-12-25，`--mode cycle --hold 30`，1280×720，后台窗口）：不同运行的预热工作量差异很大。同一 GC50 命令中，zoom=4→8 阶段有一轮生成 **0 张**预热图，另一轮生成 **224 张**、最慢 tick 3.39 ms 中预热 0.88 ms、GC 为 0；缩小档阶段曾把队列积到 1400+ 张。GC10 对照出现 GC（单阶段约 55 ms GC CPU），但最慢 tick 仍可为 0 GC。可见高倍档预热缺口并非每次都会出现，GC 也不是所有切档尖峰的根因；需要按阶段的 `prewarmTiles`、`prewarmQueueMax`、`gcCycles`、`gcCpuMs` 和 `slowestUpdate` 判定。
- 2026-12-25 冷启动 cycle 对照（`--warmup 0`，`fdfd0f96` 前/后）：zoom=8 阶段同样生成 88 张预热图，该阶段预热总耗时约 **80.5 → 6.44 ms**，单拍预热峰值约 **8.5–9.2 → 1.7–2.2 ms**；整轮生成张数 **3085 → 3417**，没有用少预热换低峰值。后台 frame p99 仍不能代表前台体感；高倍档当前视野缺口、目标档视野换算和队列优先级仍未解决。
- 2026-12-25 的 2×–16× 切档巡检中，Update p99 从默认档静态的 0.75 ms 升到 6.81 ms；尖峰集中在切档后的后续拍，但后续多轮复测与预热实验没有把尖峰和预热覆盖建立稳定因果（见上一条）。

## 4. 本仓库常见的读取陷阱

- **窗口遮挡**：macOS 后台窗口的显示链路会把实际渲染降到约 10 Hz；如果 `jutland-profile --focus=false` 看到 `frameInterval` 约 100 ms，不要把它当游戏帧率。它仍然可以用于 CPU 时间/profile，但单次 cycle 阶段 p99 会被遮挡/调度放大数倍；小优化优先用同包微基准和 pprof 函数/分配证据交叉验证。
- **120 Hz 与 60 TPS**：Ebiten 可能在一次 Update 之间调用两次 Draw；`Update` 成本要按“该呈现帧包含的所有 Update + Draw”来评估。`jutland-profile` 的 `frameCpu` 是按这个口径配对的，不能用单个 Update 或单个 Draw 代替。
- **资源加载的假热点**：初始 `NewImageFromImage` / `image.NewNRGBA` / 图片解码会占掉整进程 profile 的大部分；诊断工具等地图预热并跳过加载阶段后才开始采样，但 alloc profile 若从进程启动开始仍会被加载污染。
- **预热尾部**：默认档静态采样在 `--warmup` 不够长时也会夹带相邻档预热的 Update 成本。对最远档/切档采样时把 warmup 调大，或直接看带阶段的 cycle 数据。
- **测的是 CPU，不是 GPU**：pprof 看不到 Metal 上传/绘制等待；CPU 每帧很小但前台仍掉帧时，需要前台窗口复测或 Metal/Instruments 查 GPU。
- **全局地图缓存**：同一进程内连续创建多个 `MissionManager` 可能复用地图缓存。基准每个样本用独立进程。
- **`TestAll` 不代表普通关卡**：它是 265 艘舰的最坏用例；先在用户实际关卡上复测，避免把测试关的量级当成全游戏回归。

## 5. 当前（2026-12-25）工具对应关系

- `cmd/jutland-profile`：采集上述数据；`--mode static` 查固定档，`--mode cycle` 查切档，`--cpuprofile` 出 CPU pprof。
- `make sim-frame*`：仅固定档门禁；不模拟切档，历史只记默认档。
- `make sim-perf`：F3 headless tick p99；不包含 Update 中的绘制和真实前台呈现。
- 历史报告和原始 pprof：`docs/performance/2026-12-25-zoom-stutter-report.md` 与本地 `reports/performance-2026-12-25/`（后者被 `.gitignore` 忽略）。
