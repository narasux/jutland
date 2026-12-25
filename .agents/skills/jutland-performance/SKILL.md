---
name: jutland-performance
description: Profile and optimize Jutland runtime performance. Covers rendered-frame stutter, zoom hitch, Update/Draw split, CPU pprof, dense-fleet TestAll, map prewarm and cache regressions. Use for 性能变差, 卡帧, 掉帧, 缩放卡, 帧率, pprof, 性能回归, or before optimizing combat targeting, rendering, ships, weapons or map scale.
---

# Jutland 性能排查与优化

## 核心边界

- 本 skill 处理**运行期性能**：渲染帧、Update、Draw、GC、地图预热/缓存、内存/显存和输入相关的卡顿。玩法平衡用 `docs/simulation/README.md` 的仿真流程。
- 先量化再改。固定任务、分辨率、缩放档和行为参数；一次只改一个变量。
- 不改玩法、射速、伤害和目标选择来“顺便提速”。性能修复应保持行为等价，除非用户明确同意改变行为。
- 测试窗口默认**不抢焦点**。需要真实前台帧节奏时才用 `--focus`，并提前告知用户它会让窗口进入前台。
- 不同时运行多个 Ebiten 窗口/门禁；窗口被遮挡或后台时限速会把帧间隔拉到 100ms 左右，这不是游戏性能。
- 开始前看 `git status --short`，不要覆盖用户已有的未提交改动。

## 工具

### `cmd/jutland-profile`：可重复的性能诊断

| 能力 | 说明 |
|---|---|
| 真实加载流程 | 先调用 `WarmupMapBlocks` 等当前档地图预热完成，再跑 `--warmup` 拍并开始采样 |
| 分项计时 | 分别统计 Update、Draw、一个呈现帧的 CPU（该帧 Draw + 两次 Draw 之间的 Update）、帧间隔 |
| 缩放巡检 | `--mode cycle` 从起点逐档缩到最小、逐档放到最大、再逐档回到起点；每相隔 `--hold` 拍切一档，模拟真实滚轮 |
| pprof | `--cpuprofile` 覆盖采样窗口，可直接交给 `go tool pprof` |
| GC 归因 | `--gc-percent` 覆盖 GC 目标百分比（默认 50%，-1 关闭 GC）；用于对照阶段尖峰是否来自 GC，不代表生产设置 |
| 阶段归因 | JSON/终端输出每阶段 GC 周期与 GC CPU、预热生成张数/耗时/队列峰值/爆发拍数；`slowestUpdate` 记录最慢 Update 的对应数据 |
| 非干扰 | 默认 `--focus=false`，不要求前台；帧间隔/ActualFPS 此时只用于识别遮挡 |
| 可复现 | 输出 JSON 含参数、分阶段统计、预算超标帧、git 信息；采样前等待加载，避免把首帧资源加载误算成热路径 |

它仍然需要一个可用的图形会话（会创建但不抢占焦点的 Ebiten 窗口）；纯 headless 环境请用 `sim-perf` 等无画面路径。

常用命令：

```bash
# 密集舰队默认档基线
go run ./cmd/jutland-profile --mission TestAll --updates 300 \
  --cpuprofile reports/performance/testall-z4.cpu.pb.gz \
  --out reports/performance/testall-z4.json

# 最远档（代码 zoom=1，即画面 0.25×）；120 Hz 屏用 8.3ms 预算统计超标帧
go run ./cmd/jutland-profile --mission TestAll --zoom 1 --updates 300 \
  --budget-ms 8.3 \
  --cpuprofile reports/performance/testall-z1.cpu.pb.gz \
  --out reports/performance/testall-z1.json

# 经典关卡缩放巡检：默认档出发，逐档回到默认档
go run ./cmd/jutland-profile --mission PearlHarbor1941 --mode cycle --hold 30 \
  --cpuprofile reports/performance/pearl-zoom-cycle.cpu.pb.gz \
  --out reports/performance/pearl-zoom-cycle.json
```

- `--mode static`（默认）使用 `--updates` 指定记录拍数；`--mode cycle` 使用 `--hold` 指定每档拍数，并忽略 `--updates`。一次完整巡检通常是 9 个阶段（默认档出发时），`--hold 30` 即 270 拍。
- `--warmup` 默认 120 拍，不含地图加载阶段。最远档或需要观察相邻档预热时先保持或增加预热；要复现首次进入关卡的冷启动，把预热调小，并明确写进报告。
- `--focus` 只是打开前台帧节奏口径。不要用它测“不干扰用户”的 CPU 基准；需要在干净的 60/120 Hz 会话里复测时再用。
- `--budget-ms` 只用于统计 `overBudgetFrames`，命令不会因超预算而退出非零（保持诊断数据完整）；门禁仍由 `make sim-frame-gate` 负责。
- `--width/--height` 用于匹配用户实际分辨率。默认 1280×720；全屏 Retina 应另跑一组用户真实分辨率。
- 快捷入口：`make sim-profile`（默认 TestAll）和 `make sim-profile-zoom`（默认 PearlHarbor1941 逐档巡检）分别输出到 `reports/performance/latest*.json`；可用 `SIM_PROFILE_MISSION`、`SIM_PROFILE_UPDATES`、`SIM_PROFILE_HOLD`、`SIM_PROFILE_WARMUP`、`SIM_PROFILE_BUDGET_MS` 覆盖。

`go tool pprof` 分析：

```bash
# 先看全局和游戏代码热点
go tool pprof -top -nodecount=40 reports/performance/testall-z4.cpu.pb.gz
go tool pprof -top -cum -focus='narasux/jutland' reports/performance/testall-z4.cpu.pb.gz

# 看具体函数的行级成本
go tool pprof -list='shipFireTargets' reports/performance/testall-z4.cpu.pb.gz
go tool pprof -list='drawCameraView' reports/performance/pearl-z1.cpu.pb.gz
```

如果本机 `go tool pprof` 报 `no such tool "pprof"`（当前 DSH 工具链可能缺少该子命令），使用本机 Homebrew Go 的 pprof（例如 `/opt/homebrew/Cellar/go/*/libexec/pkg/tool/darwin_arm64/pprof`），或 `go install github.com/google/pprof@latest` 后调用 `$(go env GOPATH)/bin/pprof`。profile 文件是标准 Go CPU profile。

CPU profile 是**进程级**的：它同时包含 Ebiten 渲染线程、GC、音频和后台线程。要先把 `narasux/jutland` 之外的成本当作环境/引擎线索，再用行级 `-list` 确认实际热点；不要把 `runtime.madvise` 或资源加载阶段的 `image.NewNRGBA` 当成热路径。

### 现有工具的分工

- `make sim-frame` / `sim-frame-zoom` / `sim-frame-gate`：**门禁**，测固定缩放的渲染帧 p99，默认档写入 trend 历史。门禁不模拟缩放切档，且只记录默认档历史，不能用它证明“缩放卡顿已修好”。
- `make sim-perf` / `jutland-sim perf`：无画面 F3 仿真的 tick p99，衡量模拟逻辑，不含绘制。
- `cmd/jutland-profile`：**诊断**，测 Update/Draw 分项、缩放切档、CPU pprof；不写门禁历史。两者不能互相替代。

## 标准流程

### 1. 复现场景

1. 用用户描述的场景复现。没有具体场景时至少覆盖：一个经典关卡（如 `PearlHarbor1941`）、一个密集舰队关卡（`TestAll`）；新武器/新舰改动再加对应测试关（如 `ChineseNavyWeaponsTest`）。
2. 记录基线提交、是否有未提交改动、分辨率、显示刷新率（60/120 Hz）和机器负载。
3. 判断现象属于哪类：启动/加载慢、战斗中周期性卡、缩放切档卡、最远档持续低帧、还是只有窗口被遮挡时掉帧。不要先改渲染或配置。

### 2. 采基线

至少采集：

- 默认档静态基线；
- 最远档静态基线（看 Tail 延迟和地图绘制）；
- 一次缩放巡检（看切档/预热）；
- 如果问题在密集战斗，再采 `TestAll` 或用户关卡。

每次采样一个独立进程，参数保持一致。记录 JSON 和 CPU profile 到 `reports/performance/<日期>/`。要比较的 A/B 两次必须用相同命令、分辨率、档位和 `--warmup`；机器状态不同则重新跑。

### 3. 先读数字再开 profile

| 观察 | 下一步 |
|---|---|
| Update p99 接近/超过预算，Draw 很小 | 优先查模拟逻辑；对静态档或切档阶段采 CPU profile，看 `MissionManager.Update` 下的调用链 |
| 默认档很低、最远档 Draw 明显升高 | 查地图绘制/预热的 CPU 与 `drawCameraView` profile |
| 切档后的几拍 p99 高，切档当拍不高 | 查预热队列、相邻档覆盖和高倍档像素预算；用 `--mode cycle` 逐阶段看 |
| Update/Draw 的 CPU 都不高，但帧间隔很大 | 先排除窗口遮挡/未聚焦、VSync、GPU 饱和或其他应用；**不要直接改游戏代码** |
| 单个呈现帧 CPU 高但 Update、Draw 各自不高 | 可能是多个 Update 落在同一帧、GC 或引擎线程；看 profile 的 runtime/atlas 和帧内累积 |
| `overBudgetFrames` 很多但 Update/Draw p99 看起来正常 | 核对预算是否按显示刷新率设置、采样窗口是否包含启动/预热 |

`--focus=false` 时 JSON 会带警告，帧间隔和 `ActualFPS` 只能说明窗口被限速/遮挡，不能作为前台帧率；CPU 时间仍可用于排查。

### 4. 用 pprof 定位到行

1. 先 `-top -cum -focus='narasux/jutland'` 找业务入口。
2. 对热点函数做 `-list=<Function>`，确认成本在 map 查找、分配、循环还是调用子函数，而不是凭函数名猜测。
3. 分别看 Update 和 Draw 的 profile（例如同任务默认档与最远档）。
4. 如热点位于 `runtime`/Ebiten，确认是不是 GC、内存压力或命令提交；不要只凭 flat 占比下结论。
5. 记录 CPU 样本数、墙钟和热点占比；样本太少（几十拍）时延长采样或增加 `--hold`。

已知热点与判定公式在 [references/hotspots.md](references/hotspots.md)，只在重新测量确认后套用。

### 5. 最小修复

- 优化点必须对应 profile 中的真实热点；不要为了“以后可能用”加缓存或抽象。
- 行为等价优先。涉及目标选择、射程、碰撞、伤害的修改要有单元测试或可复核的等价性说明；纯统计/计划逻辑加表驱动测试。
- 一次只改一个点。大改（例如桶容器从 map 改二维数组）先落最小版本验证收益，再继续。
- 不添加额外分配、反射或全量遍历到 Update/Draw/碰撞/武器开火/AI 热路径。
- 改了 Go 代码后按仓库约定格式化；不要用大范围手动格式化无关文件。

### 6. A/B 验证

1. 用相同命令重跑基线场景，保存 JSON 与 pprof。
2. 比较 p50/p95/p99/max、`overBudgetFrames`、每个阶段的值，以及目标热点在 profile 中的占比/行级成本。只看 p50 或只看一次运行不算验证。
3. 渲染改动要在最远档、地图边缘、海岸/浅海和缩放切换处做视觉检查；预热或缓存改动要检查高倍档和长时间平移。
4. 运行相关 `go test`；如果改了资源加载或配置，再跑 `make build`。无 GUI 环境不能验证的项，在报告里写清手动验证方法。
5. 如果优化没收益或引入尾部变差，回退该点并保留数据，不要叠加更多未验证改动。

### 7. 交付

- 结论有测量支撑：环境、场景、基线 vs 优化后数据、pprof 证据、根因、改动、风险、未验证项。
- 原始文件放 `reports/performance/<日期>/`（已被 `.gitignore` 忽略）；需要长期保留时把结论/关键数字写进 `docs/performance/`。
- 新发现的热点（验证过）补进 [references/hotspots.md](references/hotspots.md)；不要只留在聊天记录里。
- 如果只做诊断没有改代码，明确说“未修改源码”，并给出下一步建议和优先级。

## 常见误判

- 被遮挡/未聚焦窗口的 `ActualFPS` 和帧间隔：macOS 会降频，测到的不是游戏前台表现。后台窗口的阶段 p99 也会受调度影响摆动数倍；小优化用同包微基准和 pprof 佐证，判断预热/GPU 时必须用前台窗口。用 `prewarmTiles` / `prewarmMs` / `prewarmQueueMax` 与 `gcCycles` / `gcCpuMs` 判断尖峰归属，不要只看阶段 p99。
- 120 Hz 下 Update 通常每两个 Draw 一次；不要用单个 Draw 的耗时或 Update+Draw 的简单相加去推导真实帧预算，要看逐呈现帧 CPU 和帧间隔。
- 资源加载：初始化/image atlas 会一次性分配大量内存，整进程 profile 的前几秒不能当热路径。
- 缩放预热：预热通常发生在**切档后的几拍**，不是切档当拍；要看阶段数据。
- 最远档地图格子数是默认档约 10.9 倍（1280×720 时 1050 vs 96）；只测默认档会漏掉最远档。
- `TestAll` 是 265 艘舰的最坏用例，不是普通关卡；先确认用户实际玩的是哪一类。
- 同一进程内重复创建 `MissionManager` 可能复用全局地图缓存；基准采样用独立进程，默认一次只测一个任务。
- 不要用改玩法数值去掩盖性能问题；平衡和性能分开提交。

## 验收清单

- [ ] 已保存基线/优化后的 JSON 和 CPU profile（相同命令）
- [ ] 至少覆盖默认档、最远档和目标场景；缩放问题覆盖 `--mode cycle`
- [ ] 热点有 pprof 行级证据，不只是猜测
- [ ] 行为等价；相关测试通过；格式符合仓库约定
- [ ] 已区分 CPU 口径与前台帧口径；遮挡窗口的 `ActualFPS` 未被当成结论
- [ ] 报告写清环境、参数、数据、风险、未验证项和下一步优先级
