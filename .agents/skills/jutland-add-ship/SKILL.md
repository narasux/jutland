---
name: jutland-add-ship
description: Add or update a Jutland ship from user-confirmed transparent source images and historical references. Use after white-background cleanup has been reviewed; covers view extraction, orientation, aspect-preserving scaling, backups, ship and weapon configuration, references, hybrid ships, TestAll integration, and validation. Do not use this skill to clean white backgrounds.
---

# Jutland 添加战舰

## 核心规则

- 图片来源、原尺寸备份和中间候选统一放 `raw_resources/`（如 `raw_resources/princeton side.png`），只有正式图片写入 `resources/`；脚本不得写死机器绝对路径。
- 只接受已完成白底清理且经用户确认的透明图；仍有白底或未确认时，先用 `jutland-clean-ship-image` 并在预览后停止。本 skill 不做白底透明化，只允许拆分、裁剪、旋转和等比例缩放，不重绘或风格化。
- 保持 `name`、PNG 文件名和所有配置引用一致；优先复用现有舰船、武器、飞机和发射器模式，不为一次性需求扩展数据模型。默认只做构建验证，改 Go 行为时才跑相关测试。
- 导弹挂载的备弹 `ammo` 必须显式填写，且必须是发射架联装数（`bulletCount`）的整数倍；不允许省略、负数或无限备弹。鱼雷快慢装填与日本 61cm 管数据见「5 → 鱼雷与导弹挂载规则」。
- 所有导弹必须在 `configs/bullets.json5` 配置起飞速度段：`launchSpeedRatio` 在 (0,1)、`accelerationTime` > 0，哪怕加速时间极短也不能省略；分体导弹的助推段固定在同一时刻（到速）抛离，不存在 `jettisonAt` 兼容字段。
- 导弹界面显示名只来自 `configs/references.<locale>.json5` 的 `displayName`，`configs/bullets.json5` 不配置显示名。英文使用目标语言的通行名称；苏/俄制导弹有 NATO reporting name 时使用该代号，并在显示名或描述中用型号区分共用代号的改型（如 `SS-N-22 Sunburn (3M80EBR)`）。
- 图鉴 `configs/references*.json5` 只写现实参数，不写游戏内射程、伤害、射速等平衡值；这类对照记录在 `references/ciws-balance.md`、`references/trident-mirv.md` 等 skill 参考笔记里。
- 用户（开发者）在标记页导出的 JSON 是挂点与射界的唯一权威数据：`posPercent`、`side`、`type`、数量、左右射界角度全部按原值写入配置，不得自行补齐、归一化、夹紧或按目测/历史资料改写。导出结果缺项、`expected` 与 `actual` 不符，或看起来与资料矛盾时，先停下来向用户确认，不要猜。
- 自己的推断（俯视图目测、历史资料、同型舰布局、预期数量）与用户标注有明显出入时，**必须把差异摆出来让用户确认**：列出字段、用户标注值、你的推测值和依据。确认前以用户标注为准，不得静默改成自己的推测，也不得两边折中。

## 目标文件

- 舰船：`configs/ships.json5`（数组顺序即图鉴顺序，插入位置见「5 → 插入位置（ships.json5 排序规则）」）
- 武器：`configs/guns.json5` 及弹药/发射器配置（插入位置见「5 → 插入位置（武器/弹药配置排序规则）」）
- 图鉴：`configs/references.json5`｜测试任务：`configs/missions.json5` 的 `TestAll`
- 正式图片：`resources/images/ships/{top,side}/<type>/<name>.png`
- 原尺寸备份：`raw_resources/<ship name> side.png`、`raw_resources/<ship name> top.png`
- 脚本：`scripts/resize_ship_image.py`；炮塔标记页 `tools/turret_marker/server.py`

`type` 必须匹配 `pkg/resources/images/ship/ship.go` 扫描的现有目录：`aircraft_carrier`、`amphibs`、`battleship`、`cruiser`、`destroyer`、`frigate`、`torpedo_boat`、`cargo`、`hospital`、`repair`。

## 工作流程

### 1. 确认输入与现有模式

- 确定 `name`、展示名、国家、`type`、`typeAbbr`、资料链接、素材来源和作者；常用舰名转 snake_case，高风险命名歧义在写文件前确认。
- 先按「5 → 插入位置」定位新舰要插入的小节和代际位置，再处理图片。
- 读相邻的舰船、图鉴和 `TestAll` 条目，选 1~3 艘同阵营、同年代、同定位舰船作为费用、减伤、加速度和转向的基准。
- 优先读取用户提供的资料链接；无法访问时索要长度、舰体宽度、排水量、速度和武装。

### 2. 拆分并定向图片

- 从确认过的透明图中提取需要的视图，默认只保留俯视和侧视。边界不明显时按 alpha 或非背景像素做行列密度扫描。
- 裁剪必须保留桅杆、天线、索具和舷外结构；侧视图最上方内容上方至少保留 50 px 原始分辨率余量。
- 裁剪后最外层非透明像素不贴边，舰艏、舰艉只保留防截断所需的小安全边，通常 2~6 px 且不超过舰体长轴的 1%。不要把整张素材画布或大段透明区域带入缩放，否则按真实长度生成的资源会让可见舰体偏小。
- 以主视图的 alpha 边界核对舰艏、舰艉裁切位置，忽略签名、网址、比例尺和其他视图的零散像素；原图某端已贴边时，在该端补 2~4 px 透明安全边，不得继续裁掉船体。
- 方向统一为俯视图舰艏朝上、侧视图舰艏朝右，只旋转或裁剪，不改舰体比例。用户提供的舰船图默认舰艏朝右、测试图不旋转；拆分出的俯视图逆时针旋转 90°（Pillow `rotate(90, expand=True)`）后写入游戏资源，只有用户明确说明方向不同时才特殊处理。
- 此时发现白底残留，交回 `jutland-clean-ship-image` 处理并等待用户重新确认。

### 3. 备份并等比例缩放

- 必须使用 `scripts/resize_ship_image.py`，不要为单舰临时重写缩放代码；系统 Python 缺 Pillow 时先调用 `load_workspace_dependencies` 取工作区 Python。
- 脚本在缩放前校验并保留原尺寸图，已有原尺寸图内容不同时拒绝覆盖。备份路径用实际舰名替代 `<ship name>`，不要放仓库根目录，也不要用 `resources/images/ships/original`。
- `length` 和 `width` 写入四舍五入后的真实舰体尺寸；航母 `width` 用舰体宽度，不用飞行甲板外廓宽度。
- 正式 PNG 是运行时 `zoom=4` 资源，加载器再生成 1/2 和 1/4 档，因此长轴通常必须保持约 `length*4`。提高该数值会改变舰船显示尺寸，不能用作保细节手段。
- 缩放前记录画布边界与 alpha 边界的间距，确认长轴两端只剩小安全边。
- 用 `--target-long-axis` 或单个目标轴，另一轴由脚本按原比例计算；默认 `--mode line-art` 在预乘 alpha 的 Lanczos 缩放后做温和锐化，`--mode plain` 只做 Lanczos。缩放比例 `<0.5` 时分别生成两种候选并比较高对比预览；锐化无法恢复缩放后不足 1 px 的结构，必要时换用更高分辨率源图。
- 始终用 `--preview-dir` 生成黑底和洋红底预览并用 `view_image` 检查；仍有白底残留则交回 `jutland-clean-ship-image`。
- 用 `sips` 确认目标尺寸，检查脚本报告的缩放率和细节风险，再用 `--overwrite-output` 覆盖正式图片。

```bash
python3 .agents/skills/jutland-add-ship/scripts/resize_ship_image.py \
  raw_resources/example.cleaned.png resources/images/ships/top/cruiser/example.png \
  --backup "raw_resources/example top.png" \
  --target-long-axis 1044 --mode line-art --preview-dir "$(mktemp -d)"
```

### 4. 浏览器确认武器位置

- 正式俯视图缩放完成后、写入 `ships.json5` 前，必须启动 `tools/turret_marker/server.py` 让用户在浏览器中确认所有武器挂点；不得仅凭侧视图或俯视图目测填写 `posPercent`。
- 标记页会把竖向俯视图自动顺时针旋转 90°、始终以舰艏朝右的横向预览显示，源图不会被改写；可以直接传游戏资源里的竖向俯视图。只有源图舰艏不是默认方向（竖图朝上、横图朝右）时，才用 `--bow` 指明。

```bash
python3 tools/turret_marker/server.py \
  '/tmp/example top bow-right.png' \
  --types 'main:5,secondary:14,aa75:8'
```

- 用户导出的“项目 JSON”是**唯一权威输入**，以下字段必须逐项按原值写入 `ships.json5`，一个数字都不许改：
  - `posPercent`（该值来自用户点击，不是估算）；
  - `side` / 武器类型 / 数量；
  - `arcs.rightStart`、`arcs.rightEnd`、`arcs.leftStart`、`arcs.leftEnd`（原样写成 `rightFiringArc` / `leftFiringArc`）。
- **射界不许“归一化”**。用户标的射界可能很窄（例如垂直舰体 ±5° 的 `[265, 275]` / `[85, 95]`）、不对称、只覆盖单舷，甚至不含正前方；这是有意的挂载朝向，照抄即可。制导导弹本来就会先按射界边缘出管，再转向目标，不要因为“看起来像写错了”就改成前向大夹角。
- 不得用默认值、其他舰船的射界、历史资料或目测结果去补全或覆盖导出数据；也不得把两座舷侧发射架“合并”成对称射界。
- 导出里某类武器 `expected` 与实际标记数不一致、或用户没标完时，**停止写入并询问**；不要自行补挂点、补射界或补数量。
- 只有导出结果没有给出某一舷的具体射界、且用户明确要求按舷侧炮处理时，才按 `side` 单舷配置：左舷写 `rightFiringArc: [0, 0]`，右舷写 `leftFiringArc: [360, 360]`。导出里已有明确角度时，一律以导出为准，不要按这条改写。
- 如果导出值与你的推测/资料冲突（射界方向、挂点数、左右舷、射击朝向等），先在回复里列出差异并请用户确认；用户确认前原样使用导出值或暂停写入，不得自行修正、也不得按“折中值”改写。
- 对导出数据有疑问时，先指出具体字段并请用户确认，确认前不得直接改配置。
- 默认端口被占用时改用 `--port`，不要终止来源不明的既有服务。

### 5. 添加舰船配置

- 按下面的「插入位置」把条目插到正确的国家/舰种/舰级位置，**不要追加到文件末尾**，也不要放到同舰种块的最后。
- `totalHP` 优先使用满载排水量；`maxSpeed` 使用节；费用、时间、减伤、加速度和转向从选定基准推导。
- 主炮、副炮、防空炮、鱼雷、火箭和舰载机挂点只引用存在的配置名称；挂点与射界一律沿用第 4 步导出的 JSON，核对 `posPercent`、射界和数量逐项一致。
- 主炮按 `posPercent` 从大到小排列；副炮和防空炮先按武器口径从大到小分组，同口径内再按 `posPercent` 从大到小排列。同一炮座组或同一区域（如“前炮塔左右”“舰桥左右”“后部平台左右”）的条目必须相邻，并用简短注释标明区域。
- 航空母舰只编入仓库已有飞机；缺少历史机型时复用同阵营、同任务角色的可用机型。图鉴直接列出实际配置，不添加模板化免责声明。

#### 插入位置（ships.json5 排序规则）

初始化按数组顺序依次 append 到 `objUnit.AllShipNames`，图鉴列表直接沿用该顺序，因此**位置错了图鉴顺序就错**。`configs/ships.json5` 固定为三层排序：

1. **国家**：中国 `cn` → 苏联 `su` → 美国 `us` → 德国 `de` → 法国 `fr` → 日本 `jp` → 英国 `uk` → 意大利 `it` → 特殊 `special`。
   该顺序与 `pkg/mission/object/unit/types.go` 的 `AvailableNations()` 必须一致；新增国家时两处同步修改。
2. **舰种**：航空母舰 `aircraft_carrier` → 两栖战舰 `amphibs` → 战列舰 `battleship` → 重巡洋舰 → 轻巡洋舰 → 驱逐舰 `destroyer` → 护卫舰 `frigate` → 鱼雷艇 `torpedo_boat` → 潜艇 `submarine` → 其他。
   - 潜艇单独成段，横幅写 `// --------- 潜艇 ----------`，排在鱼雷艇段之后、其他（货轮/维修/医疗/测试）之前；段内按国家（见第 1 条）分组，同国按艇级代际逆序（例：`u_boat_type_viic` 在德国段、`i_168` 在日本段、`uss_nautilus` 在美国段）。
   - 巡洋舰共用 `type: "cruiser"`，按 `typeAbbr` 归段：`CA`/`CB` 属重巡洋舰段，`CL`/`CLAA`/`CM`/`CGN` 属轻巡洋舰段。
   - “其他”指 `cargo`、`repair`、`hospital` 与测试用 `default`，内部按 货轮 → 维修船 → 医疗船 → 测试单位。
- 潜艇必须显式配置 `sightRange`（不配会被主炮射程封顶）与 `submarine.diveTime`/`submarine.surfaceTime`/`submarine.submergedSpeedRatio`/`submarine.defaultDiveState`；深弹/反潜挂载写在 `weapon.rockets`（纯反潜的火箭条目只伤潜艇，见 `configs/rocket_launchers.json5` 的 `UK/DC/5/MkVII`）。
3. **舰级代际（逆序）**：越新锐越靠前。同一国家同一舰种内按舰级家族分段，家族之间按最新型号逆序，家族内部按代际逆序；**同一舰级的多艘舰不排序**，保持既有相对顺序。例：美国战列舰 `montana → lowa → south_dakota → … → south_carolina → connecticut → virginia → kentucky`；日本战列舰 `edo → satsuma → yamato → nagato → ise → fuso → kongo`。
   判断代际以该舰的舰级（见相邻条目的 `// <舰名>` 注释、references 的精细舰种、历史资料）为准，**不要用 `year` 字段直接排序**：`year` 是配置年份，同级改型、纸面方案和改装舰会互相矛盾。

子段约定（除注明外，子段排在主线之后、段内同样逆序）：

- 航母：正规航母（`CV`/`CVB`）→ 轻母 `CVL` → 护航航母 `CVE` → 商船航母 `MAC` → 水上飞机母舰 `AV` → 训练航母 `IX`。
- 重巡洋舰：`CB`（大型巡洋舰）排在 `CA` 之前。
- 轻巡洋舰：段内**统一按舰级代际逆序**，不要把防空巡洋舰 `CLAA`、布雷巡洋舰 `CM`、导弹巡洋舰 `CGN` 固定排在段首或段尾。例：美国 `long_beach（CGN 1961）→ uss_worcester_1958 → fargo → charlotte（CL-154 1945 方案）→ atlanta（1941）→ st_louis（1939）→ brooklyn（1937）`。
- 战列巡洋舰 `BC`（如 `lexington_bc`、`kongo`、`hood`、`tiger`、`scharnhorst`）没有独立舰种，按设计年代插进该国战列舰线内。
- 实操方法：先读该「国家 × 舰种」小节**现有条目的先后**（多数小节按代际由旧到新书写），再决定新舰插在哪两艘之间；不要按 `typeAbbr` 另立子段规则，除非该小节原本就这么分段（如航母的 CVL/CVE/MAC/AV 子段）。

分组横幅注释必须同步：

- 每个「国家 × 舰种」小节以 `// <国家>海军` + `// --------- <舰种> ----------` 开头，子段写作 `// --------- 航空母舰 · 轻母（CVL） ----------`。
- 目标小节已存在时，直接在该小节内的代际位置插入条目，并保留该舰自己的 `// <舰名>` 注释；不要新建重复横幅。确实需要新建国家或舰种小节时，横幅位置同样遵循上面的三层顺序。

#### Mark 专用武器

- 现有通用武器不能表达明确且有性能差异的 Mark 型号时，新增独立条目；不要修改已有舰船引用。
- 命名使用 `country/caliber/length/barrel_count/MKtype`，例如 `US/203/55/3/MK16`；无 Mark 或单装时沿用仓库现有简写。
- 弹药可复用最接近的现有条目；按历史射速、射程和散布调整性能，`bulletCount` 表示每座炮的炮管数。
- 口径 `>=40mm` 的专用防空炮保留 Mark 标识；更小口径沿用通用条目。同步更新图鉴武装描述。

#### 插入位置（武器/弹药配置排序规则）

`configs/guns.json5`、`bullets.json5`、`torpedo_launchers.json5`、`rocket_launchers.json5`、`plane_rocket_launchers.json5`、`releasers.json5` 的数组顺序不影响加载（运行时按 `name` 建 map），但作为人工可读的插入约定统一为四层；完整 550 条对照见仓库根目录 `weapons-order-plan.md`：

1. **国家**：中国 `CN` → 苏联 `SU` → 美国 `US` → 德国 `GER` → 法国 `FR` → 日本 `JP` → 英国 `UK` → 意大利 `IT` → 特殊 `SE`。
2. **弹种/类型**（仅 `bullets.json5`、`releasers.json5` 需要）：炮弹 `shell` → 鱼雷 `torpedo` → 炸弹 `bomb` → 火箭弹 `rocket` → 镭射 `laser`；释放器为炸弹 `BB` → 航空鱼雷 `AST`。
3. **口径/威力降序**：取名称中的口径段（`US/127/38/MK12` → `127`，`FR/138.6/55/Mle1910` → `138.6`）；炸弹无口径，取名称中的重量（美制为磅、其余为千克）。
4. **年份降序**：弹药取名称第 4 段的年份（`US/GB/457/1922` → 1922，`GER/BB/1800/1942` → 1942；`2000`/`907` 这类磅重与千克数不算年份）；发射器取所引用弹药的年份。同年份时按 **联装/挂载数降序 → 倍径降序 → 原文件顺序** 收尾。

- **不要追加到文件末尾**；按上面四层找到对应小节内的插入点，逐「国家 × 类型」小节维护横幅 `// {国家}` + `// --------- {类型} ----------`（彩蛋段为 `// 特殊 / 彩蛋与测试`）。
- 彩蛋/测试条目（`RailGun`、`Impact`、`RushYa`、`RunYa`、`FlyYa`、`LeiYa`、`DuckRocket`、`YaLei`、`ShanDa`、两条 `SE/...` 弹药）不参与国家排序，保持在文件最前、内部原序。
- `guns.json5` 的年份取自所引用弹药，同口径多型号常共用同一弹种（美制 5" 全部指向 `US/GB/127/1932`）：全文件 64 个同口径多条目组中有 52 组年份相同，此时规则 4 失效，实际靠 联装数 → 倍径 收尾，不要误以为已按服役年排好。

#### 鱼雷与导弹挂载规则

新增或修改舰船武器挂载时，必须同时检查发射管模板和舰船挂载项。完整的配置字段说明见 `configs/Readme.md` 的「鱼雷发射器配置」「导弹发射器配置」两节。

**鱼雷发射管**

- `torpedo_launchers.json5` 的 `reloadTime` 是正常/慢装填时间；`fastReloadTime` 是快速装填时间（0 = 无快装能力）；`fastReloadRounds` 是模板默认快装轮数（0/1/2）。
- 舰船 `torpedoes[]` 挂载项可用 `fastReloadRounds` 覆盖模板默认值：0 = 这艘舰没有快装能力，1/2 = 快装轮数。第 1..N 轮用 `fastReloadTime`，之后回落到 `reloadTime`；初始已装填的一轮不消耗快装轮数。
- 当前日本 61cm 管的处理：
  - 九二式四联一/二/四型、九〇式三联：带次发装填装置，快装 70/54 秒、1 轮；慢装填按 3 倍取 210/162 秒。
  - 九二式四联三型（大井/北上重雷装）、零式五联（岛风）、纸面七联（秋津风）：历史上无再装填能力，`fastReloadTime = 0`，直接按 210 秒慢装填。
  - 松型历史上无鱼雷再装填能力；若后续实装松型，必须在挂载项写 `fastReloadRounds: 0`。
  - 高雄/爱宕历史备雷为 16 管 + 8 枚，本作按每座 1 轮近似；需要精确存量时把其中两座写成 `fastReloadRounds: 0`。
  - **先按联装数确定基础 `reloadTime`，再单独判断快装能力**：同口径、同年代、同技术条件下，2 联装最快，3/4/5 联装的基础装填不应更快（5 联装必须明显慢于 2 联装）；快速装填是叠加在这个基础慢装之上的额外能力，不能反过来用双联装的快装时间去填五联装。
  - 峯風/球磨/天龍/夕張等 1920 年代双联装保留 30~33 秒，是因为它们只有 2 管，不是“旧所以快”；新增 3/4/5 联装时不要照抄这个值。
  - 零式五联（岛风）210 秒是无快装能力的五联装基础慢装；如果未来给五联装加快装，应保留 210 秒作为回落慢装，再另配 `fastReloadTime` 和快装轮数，不能把快装时间当成基础装填时间。
  - 九二式四联 210 秒慢装 + 70 秒快装 1 轮，是“四联基础慢装 + 次发装填装置”的组合；不要把它简化成“所有 61cm 管都 210 秒”。
  - 新增鱼雷管时的检查顺序：①按联装数定未装快装装置时的基础 `reloadTime`；②查资料确认是否有次发装填装置，有则填 `fastReloadTime`/`fastReloadRounds`，无则 `fastReloadTime: 0`；③和同口径/同年代相邻条目对比，确认管数多的不比管数少的更快。

**导弹发射架**

- 发射架模板在 `configs/missile_launchers.json5`；舰船 `missiles[]` 的每一条挂载都必须写 `ammo`，表示该发射架从开局到打完的总备弹（含管内待发）。**不允许省略，也不允许无限备弹。**
- `ammo` 必须是正整数，并且必须是发射架 `bulletCount`（联装数/弹仓容量）的整数倍。例：八联装 Mk 16 ASROC 只能配 16/24/32…，不能配 20；双联装 Mk 10 只能配偶数。
- 初始化会校验：`ammo` 缺失、`<= 0` 或不能被 `bulletCount` 整除都会 `log.Fatal`；`NewMissileLauncher` 内部还会再校验一次。不要通过省略 `ammo` 或写负数得到无限导弹。
- **每枚导弹都必须配置起飞速度段**：`launchSpeedRatio` 必须在 (0,1)，`accelerationTime` 必须为正，哪怕时间极短也不能省略。初始化会按 `type: missile` 校验，缺任何一个或写 0 都会 `log.Fatal`；不允许保留“离架即最高速”的旧行为。
- 分体导弹（`sections`）的助推段在导弹加速到巡航速度的那一拍抛离；不要再写 `jettisonAt`，也不要为旧字段保留缺省值或兼容分支。近距离射击可能还没到速就命中，助推器会留在弹体上一起撞上去。
- 修改发射架 `bulletSpeed` 或导弹的 `launchSpeedRatio` / `accelerationTime` 后，同步检查分离距离是否仍符合预期；分离点由加速段自动算出，不再单独配置。
- 每轮装填从弹库补满一整架；弹库耗尽后发射架不再装填，单位面板显示空弹。
- 当前两艘导弹巡洋舰：长滩 Mk10 ×2 各 60（合计 120）、Mk12 52、Mk16 ASROC 24（历史 20，按八联装向上取整）；奥克兰 Mk10 ×2 各 40（合计 80）、Mk4 RAT 20。
- 同一舰上不同型号导弹分别写 `ammo`；同型号多座按全舰总备弹拆分（如长滩两座 Terrier 各 60）。
- 修改后至少运行：

```bash
go test ./pkg/mission/object/initialize/ ./pkg/mission/object/unit/
go build ./pkg/...
```

### 6. 处理混合舰种

- 航空战列舰、航空巡洋舰按主要水面身份选择现有 `type`，航空能力通过 `aircraft` 表达；只有独立 UI 分类、资源路由或玩法规则确实需要时，才扩展 Go 枚举和加载器。
- 图片保留甲板、弹射器和舷外平台的原始比例，配置 `width` 仍使用舰体宽度。
- 不为单舰修改全局起降、返航或回收逻辑。`TestAll` 只按主 `type` 分组一次。

### 7. 更新图鉴与 TestAll

- 在所有正式语言的 references 文件中添加同名条目：简短历史或背景、作者以及资料链接；规格、游戏中实际武装和飞机配置由结构化字段承载。
- 新增或修改导弹挂载时，英文 `displayName` 有通行 NATO reporting name 就使用代号，并在 `description` 或武装摘要中保留型号/GRAU 记号，避免 3M80 与 3M80EBR 这类改型在界面上无法区分；不要修改 `bullets.json5` 的稳定 `name`。
- `description` 不得重复 `totalHP`、`length`、`width`、`maxSpeed`、`armaments`、`aircraft` 或“本作配置/装备”等字段；只保留历史身份、背景、特殊状态和必要的素材假设，各语言保持同一信息层级。
- 每个舰船图鉴的 `links` 统一只保留两项且顺序固定：第一项是用户提供或原作者发布的素材来源；第二项是目标语言维基百科中与该舰、舰级或型号最直接相关的条目。目标语言没有对应条目时，第二项回退到英文维基百科。
- 用 Wikipedia API、搜索结果或实际打开页面确认维基链接存在或可重定向，不得凭标题猜测 URL。四种语言允许因本地化维基条目不同而使用不同的第二项 URL，但第一项素材来源必须保持一致。
- 在 `TestAll` 对应 `providedShipNames` 添加舰名，并在同舰种网格中增加一艘己方 `HA` 初始舰，避免重叠。除用户明确要求外，不修改其他任务。

### 8. 验证

- 确认原尺寸备份和正式俯视/侧视 PNG 均存在，方向正确，缩放保持长宽比；正式图舰艏、舰艉不得有会使可见舰体明显小于 `length*4` 的透明留白。
- 确认炮塔标记项目 JSON 已由用户确认，且 `ships.json5` 中的 `posPercent`、左右舷、武器数量与**左右射界角度**都和导出结果逐字段一致（包括看起来反常的窄射界）。
- 交付前确认不存在未经用户确认的“推测修正”：任何与导出 JSON 不同的字段，都必须有用户明确同意的记录；否则按导出值写回或继续等待确认。
- 搜索舰名，确认 `ships.json5`、`references.json5`、`TestAll` 和 PNG 文件名一致且没有重复定义；搜索所有武器、弹药、发射器和飞机引用，确认上游配置存在。
- 确认新舰插入到了正确的国家/舰种/舰级位置（国家 → 舰种 → 舰级代际逆序），没有落到文件末尾或同舰种块尾部，也没有打乱同小节既有条目的相对顺序；需要时打印各「国家 × 舰种」小节的舰船列表核对。
- 用 `view_image` 检查正式 PNG 的完整轮廓和透明边缘；用 `git diff --check` 检查文本问题；运行 `go build ./pkg/...`。最终说明资料来源、配置选择和未验证的视觉区域。
