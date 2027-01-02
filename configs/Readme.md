# 配置文件说明

## 费用与耗时评估

飞机与舰船的 `fundsCost` / `timeCost` 不建议手工长期维护。新增或重平衡单位后，优先使用仓库内的 Codex skill 统一评估，避免同类单位价格口径不一致。

### 飞机费用（planes.json5）

使用 skill：`jutland-evaluate-plane-cost`

目标文件：`configs/planes.json5`

主流程优先使用运行时战力数据：

```bash
bash .agents/skills/jutland-evaluate-plane-cost/scripts/evaluate_plane_costs.sh
```

如果当前环境因 Ebiten 图形初始化等问题无法运行 Go 测试导出，可使用备用配置估算器：

```bash
python3 .agents/skills/jutland-evaluate-plane-cost/scripts/plane_cost_calc.py configs/planes.json5
python3 .agents/skills/jutland-evaluate-plane-cost/scripts/plane_cost_calc.py configs/planes.json5 --apply
```

当前飞机费用公式：

```text
rawFunds  = combatPower * typeMultiplier * scaleFactor
fundsCost = clamp(round(rawFunds), 3, 120)
timeCost  = clamp(round(fundsCost * 0.35 + 2), 3, 50)
```

费用按整数写回，不再做 `$5` 粗粒度分档。备用估算器使用 `fallbackScaleFactor = 0.30`，其 `cpEstimate` 仅用于无法取得 Go 图鉴战力时的替代评估。`$30 / 10s` 仅约束普通机型；重型/大型轰炸机（如 B-17 家族）战力与载弹量高，允许明显超过该值（重型轰炸机就是贵）；`nation == special` 的彩蛋飞机保留手工价格，评估与 `--apply` 均不覆盖。

### 舰船费用（ships.json5）

使用 skill：`jutland-evaluate-ship-cost`

目标文件：`configs/ships.json5`、`configs/guns.json5`、`configs/torpedo_launchers.json5`、`configs/rocket_launchers.json5`，并依赖 `configs/bullets.json5`、`configs/planes.json5` 与初始化后的运行时战力。

查看建议费用：

```bash
bash .agents/skills/jutland-evaluate-ship-cost/scripts/evaluate_ship_costs.sh
```

确认后写回：

```bash
python3 .agents/skills/jutland-evaluate-ship-cost/scripts/evaluate_weapon_costs.py --apply
python3 .agents/skills/jutland-evaluate-ship-cost/scripts/apply_ship_costs.py
```

武器参考价同时考虑持续输出与首轮爆发：

```text
expectedDamage = damage * (1 + 2.7 * criticalRate)
salvoDamage    = expectedDamage * projectileCount
referenceScore = salvoDamage * (0.70 / actualCycle + 0.30 / referenceCycle)
               * weaponTypeFactor
weaponCost     = clamp(roundTo5(referenceScore / 5), 1, 100)
```

`referenceScore` 只用于比较武器强弱，除以 `5` 后才映射为游戏资金。标准武器统一计算；没有阵营路径的彩蛋武器保留手工价格，但同样限制在 `$1–100`。武器 `fundsCost` 当前不会在运行时被单独购买。

舰船价格以 `combatpower.CalculateShip` 的运行时结果为主，并用有效生命值防止无武装或低输出舰体被低估：

```text
economicPower = HullPower + 0.25 * Burst + 0.10 * Projection
combatCost    = roundTo5(typeBaseCost + economicPower * typePowerFactor)
hullFloor     = roundTo5(EHP^0.45 * hullFloorMultiplier * 3.0)
fundsCost     = max(5, combatCost, hullFloor)
```

航母和航空战列舰的 `Burst` / `Projection` 已混入航空贡献，因此舰体定价只使用 `HullPower`，舰载机资金仍在运行时全额追加：

```text
aircraftCost = sum(planeCount * planeFundsCost)
totalCost    = fundsCost + aircraftCost
```

医疗船的常规战力为零，使用 `roundTo5(hullFloor + 25)`，其中 `$25` 表示治疗设施和支援价值。维修船当前与货轮使用相同的费用系数。`nation == special` 的彩蛋舰船保留手工价格。

少数科技树终局舰可以在用户确认后使用显式战略倍率。当前 `satsuma=1.10`，用于让其价格贴近大和；`edo=1.15`，用于确保江户明显高于大和。此类例外只解决科技树层级，不应改动全局战列舰系数。

舰载机不线性增加舰船建造时间；舰船和飞机生产视为可并行，只增加小额飞行队适配时间：

```text
airWingFitPenalty = clamp(
    round(sqrt(aircraftCount) * avgPlaneTime * 0.12 + (aircraftTypes - 1) * 1.5),
    0,
    18,
)

普通舰种：
baseTime = clamp(round(2 + fundsCost * 0.35), 3, 130)

战列舰：
baseTime = clamp(round(40 + fundsCost * 0.13), 85, 180)

timeCost = clamp(
    baseTime + airWingFitPenalty * nationAirFitMultiplier,
    3,
    typeTimeMax,
)
```

当前适配时间国家倍率：`us=0.75`、`uk=0.90`、`jp/de/fr=1.00`、`ru/su=1.05`、`cn=0.50`。

### 验证

写回费用后至少运行：

```bash
make build
```

若只改费用脚本，可额外运行 Python 语法检查：

```bash
PYTHONPYCACHEPREFIX=/tmp/jutland_pycache python3 -m py_compile \
  .agents/skills/jutland-evaluate-plane-cost/scripts/plane_cost_calc.py \
  .agents/skills/jutland-evaluate-ship-cost/scripts/evaluate_weapon_costs.py \
  .agents/skills/jutland-evaluate-ship-cost/scripts/evaluate_ship_costs.py \
  .agents/skills/jutland-evaluate-ship-cost/scripts/apply_ship_costs.py
```

## 弹药配置（bullets.json5）

```json5
[
  {
    // 弹药名称（不可重复）
    // US 表示所属阵营
    // GB (gun bullet) 表示是火炮弹药
    // TB (torpedo bullet) 表示鱼雷弹药
    // RB (rocket bullet) 表示火箭弹
    // MSL (missile bullet) 表示导弹；导弹不用口径段，直接写年份与型号
    // 127 表示口径 127mm（炮弹/鱼雷/深弹用，导弹不写）
    // 1932 表示 1932 年研制（不一定准确，主要是做区分）
    // 末段为可选的型号（如 Mk15 / Type93Mod1 / G7a / F5 / SC50 / R4M），
    // 无官方型号的弹药（如意、法按重量称名的炸弹）省略该段
    name: "US/GB/127/1932",
    // name: "US/TB/533/1935/Mk15"
    // 弹药类型
    // shell 炮弹
    // torpedo 鱼雷
    // bomb 炸弹
    // rocket 火箭弹
    // depth_charge 深水炸弹（只伤潜艇；水面舰普通鱼雷/炮弹打不到下潜潜艇）
    // missile 导弹（制导，可追踪舰船或飞机）
    //   导弹贴图按型号名匹配：bullets/missiles/<name 最后一段>.png（如 RIM-2D.png），
    //   不按口径共用；同口径的不同型号也必须各自放图
    //   贴图比例：像素高度 = 真实弹长 × 20（4x 资源，默认缩放下 1 米 = 5 像素），
    //   所有导弹共用这一比例；新增型号按真实弹长缩放贴图，不要统一拉成同一长度
    //   鱼雷贴图优先按型号名匹配：bullets/torpedoes/<弹药名最后一段>.png（如 Mk48.png）；
    //   缺图时回退到同口径贴图 bullets/torpedoes/<diameter>.png（如 533.png）
    // laser 镭射
    type: "shell",
    // 口径（炮弹/鱼雷/深弹用；导弹不填）
    diameter: 305,
    // 弹药命中伤害值
    // 推荐公式：现实炮弹重量（kg) * 3
    damage: 100,
    // 暴击率：造成暴击伤害的几率（击中弹药库之类）
    // 注：超级暴击率固定为暴击率的 1/10
    criticalRate: 0.002,
    // 防空导弹对空命中率（可选，0–1，例如 0.85）：仅 missile + antiAircraft 使用；
    // 留空或 0 会回退到按口径的通用防空炮命中率（导弹未设口径时为 20%）
    antiAirHitChance: 0.85,
    // 导弹拦截生命值（仅 type: "missile" 生效）：近防炮等实弹按 damage 扣血，
    // 防空导弹命中即毁；对舰/对地导弹省略或 0 时会被任意防空火力命中即毁，必须填写。
    // 空对空导弹不进入炮射反导，但仍应填写 hp，避免以后开放专用反导武器时回退成 1 点。
    // 轻/中/重分档参考：轻 30~50、中 80~110、重 160~240；hp 是唯一事实来源
    // hp: 40,
    // 低可探测系数（可选，0–1，省略按 1）：被发现距离 = 探测单位视距 × stealth
    // 例如 LRASM 填 0.5 表示需要进入探测单位一半视距内才会被发现
    // stealth: 0.5,
    // 反潜弹药（可选）：true 时鱼雷与 rocket 类型的火箭深弹可命中下潜潜艇；
    // 深水炸弹本身恒可反潜。65 式反潜火箭必须同时写 type: "rocket" 与本字段
    antiSubmarine: false,
    // 核战斗部（可选）：true 时对舰导弹按核爆 AoE 结算；命中点 blastRadius 内
    // 所有舰船与飞机都按爆心距衰减受伤，并使用核爆专属特效。仅核弹头填写
    nuclear: false,
    // 爆炸伤害半径（地图格，可选）：深水炸弹 / 火箭深弹 / 火箭弹等 AoE 弹药使用；
    // 深水炸弹必须大于 0，否则落点结算会因半径 0 直接跳过，表现为投弹无伤害；
    // 对舰核导弹（nuclear: true）的 blastRadius 为核爆杀伤半径
    blastRadius: 0,
    // 命中减伤带（可选，仅需要攻顶的导弹填写）：0 / 不写 = 跟随弹道落角，
    // 平射吃水平装甲带、垂直落下吃垂直装甲带；1 = 强制按垂直落下结算。
    // 只改减伤带与穿甲角，不改变弹道、危险界与制导，例如 YJ-20 的末段俯冲攻顶。
    // armorPlunge: 1,
    // 显示名不在这里配置：一律写进 references 图鉴（references.<locale>.json5 的 displayName），
    // 运行时按当前语言直接读取；未登记的名称返回空串，不回退型号名。
    // 每型导弹（type: "missile"）都必须在图鉴中有同名条目，缺失会在启动阶段报错。
    // 制导参数（可选）：不写＝普通直线弹药
    // mode: pursuit 纯追踪（追尾）——每拍把弹头转向目标当前位置
    // turnRate: 最大转向角速度（度/秒，60 拍基准），1x/2x 速度下自动换算
    // 制导鱼雷 / 机载制导炸弹（Fritz X）/ 导弹通用；制导弹药的寿命会按射程放宽 1.5 倍（转弯会绕路）
    // 导弹的 blastRadius > 0 且目标为飞机时走近炸破片结算，不做直击判定；
    // nuclear: true 的对舰导弹走核爆近炸分支，不看直击几何
    guidance: { mode: "pursuit", turnRate: 150 },
    // 起飞速度段（必选，仅 missile）：导弹离架先以巡航速度的 launchSpeedRatio 飞行，
    // 再在 accelerationTime 秒内加速到发射架配置的巡航速度。
    // 所有导弹都必须配置，哪怕加速时间非常短；不写或写 0 会在启动时报错。
    // 比例必须在 (0,1)，秒数必须为正；速度档只决定每渲染帧推进的模拟拍数，不改变单拍内的加速。
    // 空射导弹离架时初速还会继承载机速度向量，随后在 accelerationTime 内回落到自身巡航速度
    // （高于巡航则减速）；巡航上限不加载机速度。详见机载导弹发射器配置一节。
    // 例如弹道导弹用 0.12 / 3.3 秒慢速爬升，出管瞬间不会直接满速。
    // launchSpeedRatio: 0.12,
    // accelerationTime: 3.3,
    // 分体导弹（可选）：支持 2~4 段，即弹头 + 1~3 级助推器。
    // sections 为弹头→弹尾的长度比例（和必须为 1），贴图按比例裁切，不需要额外素材。
    // 分离顺序从弹尾到弹头：第一级在加速到巡航速度时抛离，后续级沿剩余航程依次铺开，
    // 最后一级在 MIRV 释放半径之前抛离；近距离射击时可能还没分离就命中，助推器会留在弹体上一同撞上去。
    // 每抛一级只画剩下的前段，弹头位置不变；抛离段作为独立物体沿弹道方向以小夹角减速落海。
    // 不写 sections 表示整弹飞行。
    // deployedSprite（可选）：全部分离后切换的贴图名，适合 LRASM 这种抛掉助推段后展开弹翼的导弹；
    // 切换后按整图绘制，不再按 sections 裁切。
    // 分离点用 `make missile-marker` 在贴图上标记后自动生成，不要目测填写。
    // 两级：sections: [0.5, 0.5]
    // 三级（弹头 + 两级助推）：sections: [0.4, 0.25, 0.35]
    // 四级（弹头 + 三级助推）：sections: [0.10, 0.16, 0.24, 0.50]
    // boosterBurnTime（可选，仅两段导弹）：尾部助推器按时间抛离，单位秒。
    // 到点即分离，不看是否已经加速到巡航速度，也不按飞行距离；省略或 0 时仍按上面的距离表分离。
    // 时间按固定 60 拍/秒的模拟时间计，不随速度档变化。
    // boosterBurnTime: 1.2,
    // terminalSprint（可选，仅带 boosterBurnTime 的两段导弹）：按发射时锁定的航程比例
    // 进入末段。达到阈值后抛掉巡航级，切换成独立终段贴图、加速并跟踪目标。
    // entryRangeRatio 是剩余距离占发射时 FireDistance 的比例，必须在 (0,1)；
    // speedRatio 相对发射架配置的巡航速度且必须 >1；accelerationTime 单位为秒。
    // turnRate 是末段转向角速度（度/秒）；weaveAngleMin/weaveAngleMax 是每次转弯的
    // 航向偏角范围，weaveTurns 是左右交替的转弯次数（半个 S 波算一次），首摆方向随机。
    // 每个转弯各抽一次 [min,max] 的偏角；航向以目标方向为基线偏移，起点与收直点
    // 都回到 0，按末段飞过的距离计算进度。随机数沿用战斗 RNG，无头模拟同 seed 可复现。
    // weaveEndRatio 是收直时的末段进度（0,1]；例如 0.8 表示前八成做 S，后两成直攻，
    // 必须留出修正段，否则高速弹可能带着横向偏差擦过窄舰体后持续绕圈。
    // 进入后只进不退；目标在发射时已在阈值内，也要等助推器按时间抛离后才进入。
    // terminalSprint: {
    //   entryRangeRatio: 0.2,
    //   speedRatio: 3.6,
    //   accelerationTime: 0.8,
    //   turnRate: 180,
    //   weaveAngleMin: 18,
    //   weaveAngleMax: 32,
    //   weaveTurns: 4,
    //   weaveEndRatio: 0.8,
    //   sprite: "YJ-18A-terminal",
    //   jettisonSprite: "YJ-18A-cruise-stage",
    // },
    // sprite 是抛掉巡航级后主弹体继续飞行的终段贴图；jettisonSprite 是掉下来的
    // 无弹头巡航级贴图，两张都必须存在，避免分离件继续沿用带弹头的整弹裁切。
    // 末端鱼雷（可选，仅反潜导弹）：整弹飞行（没有 sections）或抛掉助推段后的前段继续按导弹
    // 飞向目标，飞到目标附近（约 2 格）才入水，切换成这里引用的鱼雷。
    // 引用必须是 bullets.json5 中 type=torpedo、antiSubmarine=true 的弹药；
    // 入水后使用该鱼雷的贴图、口径、穿深、伤害、暴击与转向能力，按普通反潜鱼雷继续追踪目标，
    // 不再按导弹飞完剩余航程；不同反潜导弹可以带不同末端雷，伤害按鱼雷模板分档。
    // 例如 ASROC 引用 324mm Mk44，长缨-8 引用鱼-7；长缨-11 / 15 整弹入水，分别引用鱼-11 / 鱼-15。
    // terminalTorpedo: "US/TB/324/1957/Mk44"
  }
]
```

导弹弹名不使用口径段，例如：

```json5
name: "US/MSL/1962/RIM-2D"   // 年份 + 型号
name: "US/MSL/1961/ASROC"
```

`diameter` 对导弹没有意义（VLS 之前专架专用），不要为了填字段去查口径。

## 舰炮配置（guns.json5）

```json5
[
  {
    // 舰炮名称（不可重复）
    // US 是所属阵营，127 是口径，38 是倍径，MK12 是型号（可选）
    // 注：如果是多管炮，则追加炮管数量，如：UK/152/50/2
    name: "US/127/38/MK12",
    // 弹药名称（需确保一定存在）
    bulletName: "US/GB/127/1932",
    // 炮管数量（同一次齐射同时出膛的弹数）；省略时按单管 1 发处理
    bulletCount: 1,
    // 单轮点射发数；省略/0/1 表示一次发射只打一发，多联装仍按 bulletCount 同拍齐射
    // 高射速自动炮（730/1130 等）用点射表达射速：一轮 burstRounds 发逐发出膛
    burstRounds: 0,
    // 点射内相邻两发的间隔（单位：秒）；仅 burstRounds > 1 时生效
    burstInterval: 0,
    // 装填时间（单位：秒）
    // 推荐值：现实装填速度 / 2
    // 注：多管炮的 reloadTime 是整座炮的装填时间，各管同一次齐射，
    //     因此每管射速 = bulletCount / reloadTime，同型单装/多装不应出现几倍差距
    reloadTime: 1,
    // 射程：按现实射程（km）填写，初始化时经非线性曲线折算为地图格数
    // 换算见 pkg/mission/object/unit/range.go；3 km≈5 格，10 km≈11.6 格，180 km≈87.8 格
    // pointDefense: true 的近防炮再乘 2/3（例如 5.5 km→7.64 格→5.09 格）
    range: 20,
    // 散布半径
    bulletSpread: 50,
    // 炮弹速度
    // 推荐值：1km/s -> 1000
    bulletSpeed: 1000,
    // 是否对舰
    antiShip: true,
    // 是否对空
    antiAircraft: true,
    // 近防炮（可选，默认 false）：730 / 1130 / AK-630 / 卡什坦 / 密集阵等 CIWS 填 true；
    // 初始化在非线性射程换算后再乘 2/3（PointDefenseRangeFactor），对空/对舰/反导射程统一缩短 1/3。
    // 历史现实射程仍按 range 的公里数填写，不要为了平衡把配置值改小
    pointDefense: false,
    // 目标优先级：air / ship / submarine / land；省略表示默认顺序（先舰后机）
    // 目前作用于主炮，例如 76mm 配 air：飞机进入自身对空射程时先打飞机
    priority: "",
    // 注：对空且弹径 ≤ 40mm 的自动炮会在初始化时自动获得反鱼雷能力，
    //     射击本舰反鱼雷射程内最近的敌方鱼雷（不要求航迹指向本舰）；
    //     整舰按舰种火控间隔组织拦截（驱逐 0.5s / 巡洋 1s / 主力舰 1.5s），
    //     一次只动用一座炮，单发引爆概率再乘鱼雷战斗部系数。无需额外配置字段。
    // 注：所有 antiAircraft=true 的炮都能拦截来袭的对舰/对地导弹，单发命中后按导弹 hp 扣血；
    //     空对空导弹不进入炮射反导目标列表，不能靠机炮或小口径防空炮扫掉。
    // 可选：舰载防空炮对飞机的有效射程系数（0 或省略=1，全射程）；旧式炮可按需配置（如 0.5）。
    //       只影响对飞机开火距离，不改变对舰、反导、展示射程与飞机航炮。
    antiAircraftRangeFactor: 1,
    // 可选：舰射 VT 近炸炮弹的破片命中概率（0 或省略=0.55）；默认与现代 PFF/VT 炮一致。
    vtFragmentChance: 0.55,
    // 对空近炸触发半径（地图格）；仅编程引信弹药填写，二战直射炮省略
    proximityRadius: 0.20,
    // 对空爆炸伤害范围（地图格）；进入近炸后对半径内飞机结算伤害
    blastRadius: 0.32,
  }
]
```

- `burstRounds` / `burstInterval` 用于高射速自动炮：一轮打 `burstRounds` 发，相邻两发间隔 `burstInterval` 秒，整轮从开始到下一轮仍由 `reloadTime` 控制。它和 `bulletCount` 的区别是：`bulletCount` 是同一拍一起出膛的炮管数，`burstRounds` 是分拍打出的连发数。不写时保持原来的同拍齐射行为。
- 单管炮可以省略 `bulletCount`（按 1 处理），只写 `burstRounds`；多联装炮仍用 `bulletCount` 表示同拍齐射的炮管数。

## 图鉴引用配置（references.json5 / references.LOCALE.json5）

图鉴引用按语言拆分为五个同结构文件：`references.json5` 为简体中文，
`references.zh-Hant.json5`、`references.en.json5`、`references.ru.json5`、`references.ja.json5`
分别为繁体中文、英文、俄文和日文。
五个文件必须保持完全一致的 `name` 集合和武装条目数量；
`name`、武器数量、口径、型号及素材作者署名属于稳定数据，不应在翻译时改变。
运行时会按各语言的回退顺序读取对应条目：繁体中文 → 简体中文 → 英文，英文 → 简体中文，俄语/日语 → 英文 → 简体中文。
每型导弹弹药（`bullets.json5` 中 `type: "missile"`）都必须在图鉴中有同名条目并填写 `displayName`，
否则启动阶段直接报错；弹药显示名只从图鉴读取，不再回退到 `bullets.json5` 中的名称。
英文 `displayName` 在苏/俄制武器有通行 NATO reporting name 时使用该代号，并在武装摘要或描述中保留原型号，
以区分共用代号的改型，例如 `SS-N-22 Sunburn (3M80EBR)`。

舰船/飞机图鉴的 `links` 按固定顺序排列：第一项为素材来源，第二项为当前语言维基百科条目（缺失时回退英文）；
武器等其他条目可以没有链接。链接标题统一写作“来源站点 - 对象名”，例如 `Pinterest - 企业号（CV-6）`；
作者署名放在 `author` 字段，不要写进链接标题，也不要用“素材来源”“双视图”等泛化词代替对象名。
AI 生成素材不登记素材来源链接（`author` 已写明生成模型），只保留维基百科等资料链接。

舰船武装摘要中的舰炮条目需要标注型号，型号取自 `guns.json5` 名称末段
（同一型号的书写与“武器”类图鉴 `displayName` 保持一致：阿拉伯数字写作 `Mk7`、`Mk12`，
罗马数字写作 `Mk I`、`Mk VIII`；德/苏/日/意/法等国别武器使用其代号，如 `SK C/33`、`B-38`、`九六式`）。
`guns.json5` 未给出型号的炮座（如美制 40mm/56 Bofors、英制 20mm/70）只写口径与厂牌，
不自行补充史料型号。
核武器武装条目可加 `nuclear: true`，五个语言文件同位置的条目必须保持一致，
图鉴会在该条目的数值前绘制辐射标志；普通武器不要设置此字段。

```json5
[
  {
    // 对象名称，通常与 ships.json5 中的 name 对应
    name: "duck",
    // 图鉴使用的精细舰种名称；缩写、排水量、速度、费用和减伤从 ships.json5 读取
    type: "特殊",
    // 图鉴武装摘要
    armaments: [
      {label: "主炮", value: "1x8 406mm"},
      {label: "战略垂发", value: "2x16 UGM-133A 三叉戟 II D5", nuclear: true},
    ],
    // 历史与来源描述。这里使用单个字符串，长文案由 UI 自动换行。
    description: "小黄鸭是一种利用塑胶或者聚氯乙烯制成雏鸭形状的玩具，中空而且质料轻软。",
    // 素材原作者
    author: "未知",
    // 参考链接
    links: [
      {
        name: "百度百科 - 小黄鸭",
        url: "https://baike.baidu.com/item/%E5%B0%8F%E9%BB%84%E9%B8%AD/3214424"
      }
    ]
  }
]
```

带 `loadouts` 的飞机可在武装条目上写 `loadoutId`，图鉴只显示与当前挂载同 ID 的条目；省略则对所有挂载通用。

## 鱼雷发射器配置（torpedo_launchers.json5）

```json5
[
  {
    // 鱼雷发射器名称
    // US 是所属阵营，533 表示口径，4 表示管数
    // 末段为可选的型号（如 Mk15 / Type92Mod1 / C34 / PTA53-30BIS），
    // 史料无官方型号的发射管（如意、英、法的多数型号）省略该段
    name: "US/533/4",
    // name: "US/533/5/Mk15"
    // 鱼雷名称
    bulletName: "US/TB/533/1931",
    // 发射器管数
    bulletCount: 4,
    // 发射间隔（单位：秒）
    //（建议至少为 1）
    shotInterval: 1,
    // 正常 / 慢装填时间（单位：秒）；没有快速装填能力时，每一轮都按这个时间装填
    // 推荐值：不要少于 35，否则很破坏平衡
    reloadTime: 50,
    // 快速装填时间（单位：秒）；0 表示没有快速装填能力
    // 只有带次发装填装置的发射管才配置；必须明显短于 reloadTime
    fastReloadTime: 0,
    // 模板默认的快速装填轮数；舰船挂载项可用 fastReloadRounds 覆盖
    // 0 表示无快装能力，1/2 表示有 1/2 轮备雷
    fastReloadRounds: 0,
    // 射程：按现实射程（km）填写，初始化时经非线性曲线折算为地图格数
    range: 12,
    // 鱼雷速度
    // 推荐值：实际速度（节）如 45 节 -> 45
    bulletSpeed: 45,
  },
]
```

- 鱼雷管打空后先按 `fastReloadTime` 装填，最多 `fastReloadRounds` 轮；轮数用完后回落到 `reloadTime`。备弹仍然无限，只是后续装填更慢。
- 潜艇发射的制导鱼雷可覆盖艇艏前半球：目标在发射管射界外但在前半球（相对艇艏 ≤90°）且射程内时，鱼雷沿最近管射界边缘出管，离管后再转向真实目标；后半球仍需转向艇体。未制导鱼雷、舰射制导鱼雷仍按各自发射管射界严格判定。
- 新增鱼雷管时先按联装数确定基础 `reloadTime`：同口径、同年代、同技术条件下 2 联装最快，3/4/5 联装的基础装填不应更快（5 联装必须明显慢于 2 联装）；再单独判断有没有次发装填装置。不要照抄双联装的 30 秒级数值去填五联装，也不要把 `fastReloadTime` 当成基础装填时间。
- 舰船 `torpedoes[]` 挂载项可以写 `fastReloadRounds` 覆盖模板默认值（0 = 这艘舰没有快装能力，1/2 = 快装轮数），用于同型号发射管装在不同舰上的差异。
- 当前日本 61cm 管按 3 倍慢装填取：九二式一/二/四型 70→210 秒，九〇式三型 54→162 秒；无次发装填装置的九二式三型、零式五连装、纸面七连装直接按 210 秒慢装填。
- 重雷装巡洋舰（大井）和島風没有鱼雷再装填能力；前者 10 座管、后者 3 座五联装都按无快装处理。
- 高雄型重巡（高雄/爱宕等）历史备雷为 16 管 + 8 枚，本作按每座 1 轮快装近似；若需要精确存量，可在挂载项把其中两座设为 `fastReloadRounds: 0`。

## 火箭发射器配置（rocket_launchers.json5）

```json5
[
  {
    // 火箭发射器名称
    // 末段为可选的型号（如 Type4 / Type65）
    name: "JP/120/21/Type4/AA",
    // 火箭弹名称
    bulletName: "JP/RB/120/1944",
    // 单轮装填火箭弹数量
    rocketCount: 21,
    // 单次齐射投放数量；0/1 表示每次一枚，等于 rocketCount 时整轮同帧齐投
    // 刺猬弹这类整轮同帧齐投的武器才使用该字段；65 式反潜火箭改回逐发投放，不写
    salvoSize: 1,
    // 分组数量，21 发 / 3 组即每组 7 发
    groupCount: 3,
    // 组内单发发射间隔（单位：秒）
    shotInterval: 0.06,
    // 分组发射间隔（单位：秒）
    groupInterval: 0.35,
    // 装填时间（单位：秒）
    reloadTime: 45,
    // 射程：按现实射程（km）填写，初始化时经非线性曲线折算为地图格数
    range: 12,
    // 火箭弹散布
    bulletSpread: 140,
    // 火箭弹速度
    bulletSpeed: 700,
    // 是否具备反舰能力
    antiShip: false,
    // 是否具备防空能力
    antiAircraft: true,
    // 是否具备反潜能力（深水炸弹 / 反潜火箭）：true 时只打潜艇，可命中下潜潜艇
    antiSubmarine: false,
    // 近炸触发半径（地图格数）
    proximityRadius: 0.25,
    // 爆炸伤害半径（地图格数）
    blastRadius: 0.45,
  },
]
```

## 导弹发射器配置（missile_launchers.json5）

```json5
[
  {
    // 发射装置名称（末段为型号）
    name: "US/Mk10/2/RIM-2D",
    // 导弹名称（需在 bullets.json5 中存在，且 type = missile）
    bulletName: "US/MSL/1962/RIM-2D",
    // 待发弹数（多联装/弹仓容量）；省略、0 或 1 表示单发
    bulletCount: 2,
    // 同一弹仓内相邻两发的发射间隔（单位：秒）
    shotInterval: 1.0,
    // 一个弹仓全部打完后才进入装填（单位：秒）
    reloadTime: 15,
    // 射程：按现实射程（km）填写，初始化时经非线性曲线折算为地图格数
    range: 36,
    // 导弹巡航速度（配置值 ÷4000 = 格/拍）；离架初速与起飞加速由弹药配置决定
    bulletSpeed: 1000,
    // 是否具备反舰能力
    antiShip: false,
    // 是否具备防空能力
    antiAircraft: true,
    // 是否具备反潜能力（ASROC 这类反潜导弹）
    antiSubmarine: false,
    // 近防导弹（如海红旗-10）：仅影响单位面板排序，排在所有其他导弹之后
    pointDefense: false,
    // 造价
    fundsCost: 20
  },
]
```

- 多联装发射架按 `bulletCount` 逐发发射，**全部打完后才进入 `reloadTime` 装填**；`shotInterval` 控制同一弹仓内相邻两发的间隔。省略 `bulletCount` 时为单发，行为与旧配置一致。
- 整舰垂发也可以按**总弹仓**建模：把多组 8 格模块合成一具发射架，`shotInterval` 按并联模块数折算（4 具各 1 秒/发 → 0.25 秒/发）；`ammo` 等于总格数时打空即止。此时 `reloadTime` 只影响图鉴战力估算，按等效装填周期填写。
- 单型发射架可写 `cellCount` 指定物理发射单元数（如 Mk41 72 格）：单位面板按单元数画格子，每格内再按剩余弹数拆成小格展示一坑多弹（ESSM 一坑四弹即 72 格、每格 4 发）。弹仓容量（`bulletCount` 或单型 `loadout.count`）必须是 `cellCount` 的正整数倍；多型混装不支持 `cellCount`。省略时一弹一格。
- 只做容量、暂不装弹的垂发写 `unloaded: true` + `bulletCount: 容量` + `displayName`：它不能发射、不计入战力与射程，单位面板按 `displayName` 显示空发射架；舰船挂载项可以不写 `ammo`。
- 超大型战略垂发（如三叉戟 II D5）可以按普通单型发射架配置，但 `13.4 m` 级弹体远超 Mk41 的 7.6 m，只能在设定里视为专用深井；是否核爆由弹药自身的 `nuclear` / `blastRadius` 决定。
- 核导弹可以用 `mirv` 做分弹头：`{ count: 7, warhead: "US/MSL/2030/W76", releaseRadius: 2.5, spread: 3.0 }`。母弹飞到制导点 `releaseRadius` 内（或越过、寿命耗尽）时释放 `count` 枚 `warhead`，弹头在目标周围按 `spread` 不均匀散开；分弹头本身必须是 `bullets.json5` 中带 `nuclear` 的 missile。落点相同的多枚弹头只保留一朵核爆特效；当前三叉戟按 1 个中心点 + 6 个环向点布置，7 枚各形成一朵蘑菇云。
- 多型混装（垂发）用 `loadout` 列表代替 `bulletName` / `bulletCount`：

  ```json5
  loadout: [
    { bulletName: "CN/MSL/2006/CY-8", count: 4, range: 50, bulletSpeed: 275, antiSubmarine: true },
    { bulletName: "CN/MSL/2008/HHQ-16A", count: 28, range: 50, bulletSpeed: 1372, antiAircraft: true }
  ]
  ```

  每型 `count` 是装填数（多型混装时也是该型总备弹），弹仓容量为各型之和；每型必须写 `range` / `bulletSpeed` 和至少一个目标角色（`antiShip` / `antiAircraft` / `antiSubmarine`），发射时按目标类型自动选型。多型混装时挂载项的 `ammo` 必须等于总格数（不支持海上再装填）；单型混装仍可带备用弹。
- 混装发射架的 `loadout` 顺序同时是同一拍内的目标优先级：排在前面的弹种先打对应目标，高优先级目标不可打时再尝试下一类。055 后部垂发因此按 长缨-15（反潜）→ 鹰击-20（反舰）→ 海红旗-9C（防空）排列，反舰弹不会被同拍的防空目标占住发射通道。
- 同时装有反舰弹和反潜弹的混装发射架，反潜弹可在近程应急对舰：目标必须是水面舰、距离不超过反潜弹射程的 50%、反舰弹全部打完、反潜射程内没有潜艇，且反潜弹仍保留一半。反舰弹始终优先，反潜弹不会抢反舰目标。
- `pointDefense: true` 表示近防导弹发射架（如海红旗-10），单位面板固定排在所有其他导弹之后；只影响展示顺序，不影响战斗逻辑。
- 导弹总备弹写在**舰船挂载项**的 `ammo` 字段（见 `ships.json5`），是该发射架从开局到打完的总弹数（含管内待发）。`ammo` 不允许省略，必须是正整数，且必须是发射架容量的整数倍（如八联装 ASROC 只能配 16/24/32… 发）；初始化时校验，缺少或不整除会直接退出。
- 每轮装填从弹库补满 `bulletCount` 发；弹库耗尽后发射架不再装填，单位面板会显示 `0` 和空进度。
- 没有齐射 / 散布 / 分组的概念；命中与追踪由弹药自身的 `guidance` 决定。
- 反舰导弹需要把 `antiShip` 设为 true，并在 `bullets.json5` 里使用 `type: "missile"`。
- 防空导弹按 antiAircraft 既打飞机也拦截来袭的对舰/对地导弹；反潜导弹只打潜艇；没有对应目标时发射装置不会开火。
- 最远发射距离按本次目标类别自动取标称射程比例：反舰、反潜导弹打舰目标为 95%，防空导弹打空中目标为 90%；不再配置 `launchRangeRatio`。目标的射界外会夹到最近射界边缘发射，离轴角越大，实际允许距离越短。
- 所有带 antiAircraft 的防空武器都自动参与对舰/对地反导：来袭导弹必须具备类型 missile、配置 hp（未配置按一发即毁），进入射程前需先被本阵营单位发现（LRASM 等低可探测导弹按 stealth 缩短发现距离）。空对空导弹不进入炮射反导目标列表：AIM-54、AIM-9X 等空对空导弹不会被机炮或小口径防空炮击落。威胁导弹优先于原对舰/对空目标，单目标集火、多目标按预计命中时间分摊。
- 反导拦截结果写入战报：防空导弹命中即击落，近防炮按 hp 扣血并让未击落的导弹冒烟，击落时生成空中爆炸。
- 反潜导弹（整弹飞行或已抛掉助推段）继续按导弹飞向目标，到目标附近鱼雷入水，按普通反潜鱼雷继续追踪：入水后的型号、口径、伤害、暴击与转向都取 `terminalTorpedo` 指向的鱼雷模板，不再沿用导弹阶段的数值；RAT 仍用末端鱼雷自导的追踪近似。目标在射界外时仍受发射架射界限制。
- 射界限制的是发射架而不是导弹：目标在射界外时，导弹朝最近射界边缘出管，离架后再转向目标；转弯会额外消耗燃料，燃料耗尽后不再制导。

## 飞机火箭发射器配置（plane_rocket_launchers.json5）

```json5
[
  {
    // 飞机火箭发射器名称
    // 名称建议包含总备弹数量，如 127/4 表示 127mm / 4 发挂载
    // 末段为可选的型号（如 HVAR / MightyMouse / R4M / RS82）
    name: "US/AIR/RB/127/4/HVAR",
    // 火箭弹名称
    bulletName: "US/RB/127/1944/HVAR",
    // 挂载总数；飞机火箭弹不会在空中重装
    rocketCount: 4,
    // 单发发射间隔（单位：秒）
    shotInterval: 0.18,
    // 射程：按现实射程（km）填写，初始化时经非线性曲线折算为地图格数
    range: 8,
    // 火箭弹散布
    bulletSpread: 140,
    // 火箭弹速度
    bulletSpeed: 700,
    // 是否具备反舰能力；反舰火箭只能攻击战舰与地面停放目标
    antiShip: true,
    // 是否具备防空能力；防空火箭只能攻击空中目标
    antiAircraft: false,
    // 近炸触发半径；实际只有对空目标会进入近炸分支
    proximityRadius: 0.22,
    // 爆炸伤害半径；实际只有对空目标会进入范围伤害分支
    blastRadius: 0.35,
  },
]
```

对海挂载（`antiShip: true, antiAircraft: false`）与对空挂载
（`antiShip: false, antiAircraft: true`）是两种独立配置，按载机分工挂载：
轰炸机/攻击机挂对海火箭，战斗机挂对空火箭；载机开火时只会有与
目标类型匹配的挂载响应。

## 战舰配置（ships.json5）

```json5
[
  {
    // 战舰名称（不可重复）
    name: "atlanta",
    // 国籍，用于图鉴筛选，可选值：
    // us 美国 / jp 日本 / de 德国 / uk 英国
    // su 苏联 / cn 中国 / special 特殊或中立单位
    nation: "us",
    // 战舰类型，可选值：
    // aircraft_carrier 航空母舰
    // amphibs 两栖战舰（LHA/LHD/LPD/LSD；平甲板载机舰，视距/声呐/反鱼雷默认值同航母）
    // battleship 战列舰
    // cruiser 巡洋舰
    // destroyer 驱逐舰
    // frigate 护卫舰
    // cargo 货轮
    // repair 维修船
    // submarine 潜艇（可下潜：水下仅能用鱼雷，甲板炮/防空炮锁定）
    // torpedo_boat 快艇
    type: "cruiser",
    // 视距（地图格）。0 或不写时用舰种默认值；有主炮时不超过主炮射程。
    // 单艘可写大于 0 的值覆盖默认。测试船 type 为 default 时不套用默认表。
    sightRange: 0,
    // 声呐门限（dB）：参考距离 7 格处，目标噪声达到该值才会被发现。
    // 0 或不写表示没有对潜声呐。目标噪声比门限高 20 dB 时探测距离十倍：
    // r = 7 * 10^((目标噪声 - sonarThreshold) / 20)；只探测水下潜艇。
    sonarThreshold: 0,
    // 潜艇专属配置；其他舰种不要写
    submarine: {
      // 下潜耗时（秒）；0 或不写取默认 10 秒
      diveTime: 0,
      // 上浮耗时（秒）；0 或不写取默认 8 秒
      surfaceTime: 0,
      // 水下航速倍率（相对 maxSpeed）；0 或不写取 0.35
      // 二战潜艇实测水下/水面航速比多在 0.36~0.46（例：VIIC 7.6/17.7 ≈ 0.43）
      submergedSpeedRatio: 0.35,
      // 6 节时的潜艇目标噪声 dB（被声呐探测时的分贝值）；潜艇必填。
      // 运行时按当前航速实时换算：航速每翻一倍 +6 dB，停船按 1 节下限。
      noiseDB: 60,
      // 入场深度状态：submerged（默认）/ surface
      // 默认所有潜艇入场即水下；需要水面开局时显式写 surface
      defaultDiveState: "submerged",
      // 现代潜艇反鱼雷软杀伤（可选，0/不写表示没有该能力）：
      // torpedoDecoyCharges 携带量；torpedoDecoyRange 来袭制导鱼雷触发半径（地图格）；
      // torpedoDecoyChance 范围内每枚来袭制导鱼雷被诱走的概率 (0,1]；
      // torpedoDecoyCooldown 两次投放间隔（秒）；
      // torpedoEvasionChance 未被诱走时命中前的末段闪避概率 [0,1]。
      torpedoDecoyCharges: 0,
      torpedoDecoyRange: 0,
      torpedoDecoyChance: 0,
      torpedoDecoyCooldown: 0,
      torpedoEvasionChance: 0,
    },
    // 类型缩写
    typeAbbr: "CL",
    // 历史属性，图鉴会在年份后显示对应备注：
    // real 史实（实际建成或服役，含战时改装舰）
    // incomplete 未完工（已开工或下水，但从未建成服役）
    // paper 图纸（真实历史方案，从未开工建造）
    // fictional 架空（游戏原创、架空改型或幻想单位）
    historical: "real",
    // 初始生命值
    // 推荐值：满载排水量（单位：吨）
    totalHP: 1000,
    // 伤害减免比例（必须 <= 1）
    // 0.7 -> (1-0.7=0.3) -> 仅受到击中的弹药的 30% 伤害
    // -0.5 -> (1+0.5=1.5) -> 会收到击中的弹药的 150% 伤害
    // 水平：计算鱼雷 / 直射炮弹用
    horizontalDamageReduction: 0.5,
    // 垂直：计算曲射炮弹用，一般要大于水平的值
    verticalDamageReduction: 0.25,
    // 最大速度
    // 推荐值：实际速度（节）如 30 节 -> 30
    // 折算：舰船按 节 ÷ 1200 线性换算为内部速度；waterdrop 等特殊高速单位也保持该线性结果
    maxSpeed: 30,
    // 加速度
    // 推荐值：最大速度的 1/500 - 1/200，船越大越慢
    acceleration: 0.3,
    // 转向速度（度）
    rotateSpeed: 2,
    // 长度（实际长度，单位：米）
    length: 220,
    // 宽度（实际宽度，单位：米）
    width: 22,
    // 可选：图鉴展示宽度（米）；不填或为 0 时沿用 width。
    // 用于玩法按舰体或碰撞宽度填写、但图鉴应展示飞行甲板/多体外廓总宽的舰船。
    displayWidth: 22,
    // 可选：多体船尾流船体。不填则只在中线按 width 生成舰艏/舰艉两点。
    // lateral 为距中线横向偏移（米，右舷为正）；front/back 为距中点的舰长比例。
    wakeHulls: [
      { lateral: 0, width: 54, front: 0.25, back: -0.45 },
      { lateral: 93.5, width: 28, front: 0.08, back: -0.46 },
    ],
    // 可选：多体船命中船体。不填则整舰按 length × width 单矩形结算。
    // 每项描述一块矩形：lateral 为距中线横向偏移（米，右舷为正），width 为该船体宽度（米，0 取舰 width），
    // front/back 为船体前后缘距中点的舰长比例（0.5 = 舰艏，-0.5 = 舰艉，两者都省略才按整舰）。
    // 分开配置后，船体之间的空隙不会判命中；需要覆盖连接区域（如三体航母的侧体与中间甲板）时，
    // 直接用一块更宽的矩形把各船体和中间区域一起罩住即可，不必逐块建模。
    hitHulls: [
      { lateral: 0, width: 54, front: 0.5, back: -0.5 },
      { lateral: 93.5, width: 28, front: 0.12, back: -0.49 },
    ],
    // 资金消耗
    fundsCost: 150,
    // 增援时间
    timeCost: 12,
    // 吨位
    tonnage: 8000,
    // 可选：冲角 / 撞击能力；不写表示该舰不能撞击。
    // 撞击伤害由基础伤害、接近速度、角度、双方吨位与目标减伤共同决定。
    ram: {
      // 满速正撞同吨位目标的基础伤害；0 表示没有撞击能力（负值启动时报错）
      damage: 1800,
      // 同一对舰船的撞击冷却（秒），默认 3
      cooldown: 4,
      // 撞击方按基础伤害承受的反作用比例，0~1，默认 0.1
      selfDamageRatio: 0.25,
      // 有效撞击的最低接近速度（节），默认 3
      minSpeed: 4,
      // 舰艏撞击判定的半角（度），默认 60
      bowArc: 60,
      // 是否允许撞击飞机，默认 false；仅特殊单位（水滴）开启
      canHitPlanes: false,
      // 是否无视游戏设置里的撞击总开关，默认 false；特殊单位（水滴 / 巨大剑鱼）开启
      alwaysOn: false,
    },
    // 未显式配置 ram 的普通战舰，初始化时会按舰种推导默认撞击（仍受 enableRamming 控制）；
    // 这只是新舰/漏配时的兜底，存量的战列 / 巡洋 / 驱逐 / 护卫舰已在 ships.json5 逐舰显式配置：
    // 舰种      伤害系数（× totalHP）  自伤基数  冷却（秒）
    // battleship       0.30            0.15      4
    // cruiser          0.24            0.22      4
    // destroyer        0.30            0.30      5
    // frigate          0.26            0.28      5
    // 实际伤害 = totalHP × 系数 × (1 + 0.5 × 装甲)，自伤比 = 基数 × (1 - 0.35 × 装甲)，
    // 装甲取水平/垂直减伤的最大值（上限 0.9）。航母 / 货轮 / 维修船 / 医疗船 / 潜艇 /
    // 鱼雷艇不推导默认撞击。撞击只在实战接触中结算，不进入静态战力、贡献明细与费用。
    // 可选：俯视逐帧动画；静止时使用 idleTopFrame
    animation: {
      topFrames: ["swordfish_01", "swordfish_02", "swordfish_03"],
      idleTopFrame: "swordfish_03",
      frameTicks: 6,
    },
    // 战舰描述（建议不多于 4 行）
    description: [
      "导弹巡洋舰（美）",
      "主炮：2 座单装 127mm/38",
    ],
    // 武器配置
    weapon: {
      // 主炮
      mainGuns: [
        // 前主炮 A
        {
          // 舰炮名称，需保证存在
          name: "US/127/38/MK12",
          // 相对位置
          // 0.35 -> 从中心往舰首 0.35 × 半舰长
          // -0.3 -> 从中心往舰尾 0.3 × 半舰长
          // 1.0 = 舰艏，-1.0 = 舰艉
          posPercent: 0.3,
          // 可选：显式舰体挂点，写了就完全覆盖 posPercent，可用于把武器从甲板中线移到舷侧。
          // percent 与 posPercent 同口径；lateral 是舰体全宽比例：0 = 中线，0.5 = 右舷边缘，-0.5 = 左舷边缘。
          // 分母取 hitHulls 覆盖的全宽（三体舰就是三体总宽），没有 hitHulls 时回退到 width。
          // pos: { percent: 0.3, lateral: 0.25 },
          // 右侧射界（顺时针，12 点钟为 0，3 点钟为 90，6 点钟为 180，以此类推）
          rightFiringArc: [0, 150],
          // 左侧射界（若某侧射界不存在，则使用 right: [0, 0] 或 left: [360, 360]）
          leftFiringArc: [210, 360]
        },
        // 后主炮 B
        {
          name: "US/127/38/MK12",
          posPercent: -0.5,
          rightFiringArc: [30, 180],
          leftFiringArc: [180, 330]
        }
      ],
      // 副炮（参数与主炮相同）
      secondaryGuns: [
        // 副炮 A
        {
          name: "US/76/50/MK10",
          posPercent: 0.3,
          rightFiringArc: [0, 120],
          leftFiringArc: [240, 360]
        },
      ],
      // 防空炮（参数与主炮相同）
      antiAircraftGuns: [
        // 防空炮 A
        {
          name: "US/20/70/MK4",
          posPercent: 0.5,
          rightFiringArc: [0, 180],
          leftFiringArc: [180, 360]
        },
      ],
      // 可选：鱼雷齐射节拍。整个对象省略或 size 为 0 时保持旧行为（所有就绪管同拍开火）。
      // torpedoSalvo.size 为本轮最多发射数，torpedoSalvo.interval 为相邻两发的间隔（秒）。
      // 按舰船战术填写：洛杉矶号全弹发射填 4 与 1.5；阿库拉级按型号各取一半填 4 与 1.5。
      // 同一型号按配置顺序拆成前后两半轮转；达到本轮数量后等待本轮首管装填完成。
      // 例：4 根同型号鱼雷填 4 会一轮打完全部 4 管，填 2 则每轮 2 枚、两轮用完。
      torpedoSalvo: {
        size: 2,
        interval: 4,
      },
      // 鱼雷发射器（参数与主炮相同）
      torpedoes: [
        // 中轴鱼雷 A
        {
          name: "US/533/5/Mk15",
          posPercent: 0.1,
          rightFiringArc: [30, 150],
          leftFiringArc: [210, 330]
        },
      ],
      // 火箭发射器（参数与主炮相同）
      rockets: [
        // 右防空火箭炮 A
        {
          name: "JP/120/21/Type4/AA",
          posPercent: 0,
          rightFiringArc: [0, 180],
          leftFiringArc: [360, 360]
        },
      ],
      // 导弹发射装置（参数与主炮相同）
      missiles: [
        // 前防空导弹发射装置 A
        {
          name: "US/Mk10/2/RIM-2D",
          posPercent: 0.5,
          rightFiringArc: [0, 180],
          leftFiringArc: [180, 360]
        },
      ]
    },
      // 舰载机联队（航空母舰、两栖战舰等载机舰需要时配置）
    aircraft: {
      // 起飞间隔（单位：秒），作为所有起飞点的默认冷却
      takeOffTime: 1,
      // 起降甲板模板名（需确保在 carrier_decks.json5 中存在；搭载舰载机时必填，
      // 缺失会在初始化阶段直接报错退出）
      deck: "StraightDeckNoCatapult",
      // 飞机编组。开战争迷雾时电脑会从这里派搜索机：
      // 编组里有 scout 型飞机（至少 2 架）就派侦察机，剩余航程翻倍；
      // 没有 scout 型就从打击编组里起飞一架顶替，剩余航程不加成。
      groups: [
        {
          // 飞机名称（需确保在 planes.json5 中存在）
          name: "F",
          // 最大数量
          maxCount: 12
        },
        {
          name: "B",
          maxCount: 12
        },
        {
          name: "A",
          maxCount: 12
        }
      ]
    }
  }
]
```

`aircraft.groups` 中也可以编入 `type: "helicopter"` 的反潜直升机。它们不使用固定翼起飞点：
需要 ship 的 `aircraft.deck` 指向带 `helipads` 的甲板模板，舰载机会按燃油、起降位冷却和
库存自动完成起飞、按机队规模分区的全向近/远巡逻（满编 24 架时前向 4+4、后向 2+2、
左右各 3+3；1 架整圈、2 架分守前后半球）、悬停吊放、两枚反潜鱼雷逐次攻击、返航和补弹再出动。
`aircraft.takeOffTime` 同时作为直升机起降位一次占用（起飞或回收）后的冷却秒数；省略时
起降位按 5 秒保底冷却。

## 航母起降甲板配置（carrier_decks.json5）

定义航母起飞/降落的相对位置模板，供 `ships.json5` 中 `aircraft.deck` 按名称引用。
多艘航母可共享同一模板，无需逐舰重复配置；模板缺失或结构不完整会在初始化阶段报错退出。

坐标约定：
- `forward`：距舰艏的舰长比例（0=舰艏，1=舰尾）
- `lateral`：舰体全宽比例（0=中线，正值=右舷；普通舰取 `width`，带 `hitHulls` 的多体舰取命中体覆盖的总宽，例如三体航母的中央舰体和左右分舰体都落在 ±0.5 内；起飞点裁到 ±0.5，舷侧水面回收可 >0.5 表示舰外）

直升机起降位使用独立坐标系：`helipads[].forward` 仍为距舰艏的舰长比例，但
`helipads[].lateral` 也是**舰长比例**而不是舰宽比例（三体航母的飞行甲板展开宽度远大于
标称舰宽，用舰宽比例无法对到俯视图上的起降标志）。

```json5
[
  {
    // 模板名称（不可重复）
    name: "StraightDeckNoCatapult",
    // 同一 Hull 内相邻起飞点的最小弹射间隔（秒）；<=0 时仍阻止同一拍发射；
    // 不同 Hull 的点互不阻塞，可以同一拍各弹一架
    adjacentTakeoffGap: 0,
    // 起飞点列表（多弹射器并行且独享：各点独立计时冷却，同一时刻一个点只服务一架，
    // 同一波次窗口优先使用同型编组，再按配置顺序选可用点；该编组每个可用弹射位
    // 放出一架后即结束本轮波次，下一轮从下一编组继续，避免连续弹射时被同型长期垄断）
    takeoffPoints: [
      {
        // 滑跑起点距舰艏的舰长比例
        forward: 0.4,
        // 滑跑起点横向舰宽比例
        lateral: 0,
        // 滑跑距离（舰长倍数），飞过该距离后升空
        runLength: 0.6,
        // 是否弹射器加速起飞：true 为电磁/蒸汽弹射式快速直线加速，
        // false 为普通跑道滑跑（平缓 S 曲线）
        catapult: false,
        // 弹射航向相对舰体航向的偏转角（度），正=右舷（舷侧弹射器使用）
        launchAngle: 0,
        // 服务机型白名单（fighter/dive_bomber/level_bomber/torpedo_bomber/other），
        // 空 = 任意机型；可用于实现「长起飞点专供轰炸机 / 鱼雷机」
        planeTypes: [],
        // 该点独立冷却（单位：秒），<=0 时使用舰船的 takeOffTime
        takeOffTime: 0,
        // 所在舰体标识；同一非空 hull 内按配置顺序相邻的点不能同一拍发射，
        // 且在 adjacentTakeoffGap 窗口内需错开；空 = 不参与相邻约束（旧模板默认）
        hull: ""
      }
    ],
    // 单滑道降落配置（未配置 landingLanes 时使用）
    landing: {
      // 着舰方式：deck 甲板回收 / sea 舷侧着水回收（水上飞机降落到舰侧水面）
      mode: "deck",
      // 着舰回收点距舰艏的舰长比例（斜角甲板偏离中线时配合 lateral）
      forward: 0.5,
      // 着舰回收点横向舰宽比例
      lateral: 0,
      // 进近方向相对舰体航向的夹角（度），正=右舷偏转
      approachAngle: 0,
      // 最终直线进近段长度（舰长倍数），同时决定进近减速距离
      approachLength: 3
    },
    // 可选：多滑道降落列表。非空时替代 landing，返航飞机按稳定的回收槽位轮换滑道；
    // 同一时段优先把新返航飞机分到空闲滑道，槽位复用时继续轮换。每条滑道字段与 landing 相同。
    // landingLanes: [
    //   { mode: "deck", forward: 0.64, lateral: -0.3664, approachAngle: 0, approachLength: 1 },
    //   { mode: "deck", forward: 0.64, lateral: 0.3632, approachAngle: 0, approachLength: 1 }
    // ],
    // 可选：舰岛后侧或舷侧的独立直升机起降位；与固定翼起飞点/着舰点互不共用。
    // 每个位同一时刻只能起降一架，按起飞或降落动作占用并按 aircraft.takeOffTime 冷却。
    helipads: [
      {
        // 距舰艏的舰长比例
        forward: 0.96,
        // 横向偏移的舰长比例（0=中线，正=右舷）
        lateral: -0.06
      },
      {
        forward: 0.96,
        lateral: 0.06
      }
    ]
  }
]
```

甲板模板必须至少有一个 `takeoffPoints` 或一个 `helipads`，否则初始化报错；只搭载反潜直升机的
舰艇（航母、驱逐舰、护卫舰）可以只有 `helipads`。每个起降位独立占用，数量只限制并发起降，
不限制机队编制或同时在空的直升机数量。

参考模板：
- `StraightDeckNoCatapult`：二战直通甲板航母（舰体中部起飞，中线甲板回收）
- `modernCatapult`：现代蒸汽/电磁弹射航母（舰艏双弹射点 + 舰体中部长点专供轰炸机，斜角甲板回收）
- `CVX100America`：CVX-100 美利坚号三体电磁弹射甲板（六个标注弹射点全部朝前，主体、左分舰体、右分舰体各 2 点；单点冷却 3s、同舰体相邻点避让 1.5s，每次并行弹射 3 架、每 1.5 秒再放 3 架；主舰体只起飞不着舰，左右分舰体各一条纵向着舰滑道，从舰尾进近、拦阻后停在侧体弹射位后方，不越过弹射器；另在舰岛后侧设有两个独立直升机起降位；见[六点弹射甲板标注](../docs/air-combat/america-catapult-deck.png)）
- `CNHelipad_luohe`／`CNHelipad_nanchang`：漯河舰、南昌舰的舰尾单直升机起降位（只含 `helipads`，无固定翼起飞点；对应 Z-20F 编组分别为 1 架与 2 架）
- `CNCatapult_fujian`：福建舰三弹射点与单着舰滑道；另登记 5 个手动标注的甲板直升机起降位，供 6 架 Z-20F 轮换使用
- `IseAviationBattleship`：航空战列舰（伊势级，两舷弹射器带偏转角，短后甲板回收）
- `BowSingleCatapultSeaplaneTender`：舰艏单弹射器水上飞机母舰（舰艏中线弹射起飞，左右舷水面着水回收）
- `SeaplaneWaterNoCatapult`：无弹射器水上飞机母舰（舷侧水面滑跑起飞，左右舷水面着水回收）
- `FrenchSingleCatapultSeaplane`：法国战列舰单弹射器（艉部中线向后弹射，水面回收）
- `FrenchTwinCatapultSeaplane`：法国战列舰/巡洋舰双弹射器（艉部左右交错，水面回收）
- `FrenchQuadCatapultSeaplaneTender`：法国水上飞机母舰四弹射器（舯部两舷向外弹射，水面回收）

## 飞机配置（planes.json5）

```json5
[
  {
    // 飞机名称（不可重复）
    name: "F4F-3",
    // 展示用名称
    displayName: "野猫",
    // 国籍，取值与舰船配置一致
    nation: "us",
    // 飞机类型，可选值：
    // fighter 战斗机
    // multirole 多用途战斗机（本次攻击目标由挂载的 targetType 决定）
    // dive_bomber 俯冲轰炸机
    // level_bomber 水平轰炸机
    // torpedo_bomber 鱼雷轰炸机
    // attacker 攻击机（对舰机炮/火箭/小型炸弹，复用对舰攻击流程）
    // helicopter 反潜直升机（独立垂直起降、吊放声呐；由自动反潜警戒调度）
    // scout 侦察机
    // other 其他
    type: "fighter",
    // 类型缩写
    typeAbbr: "F",
    // 服役年份
    year: 1940,
    // 历史属性，图鉴会在年份后显示对应备注：
    // real 史实（大批量生产并广泛服役）
    // prototype 仅试验机（只有原型/试作/预生产机，未量产服役）
    // limited 少量生产（小批量生产并投入使用，未形成大批量装备）
    // paper 图纸（真实历史方案，从未造出原型机）
    // fictional 架空（游戏原创、架空改型或幻想单位）
    historical: "real",
    // 初始生命值
    totalHP: 35,
    // 最大速度
    // 按现实速度（km/h）填写，初始化时经非线性曲线折算为内部速度（见 pkg/mission/object/unit/speed.go）：
    // 100 km/h 以下与战舰线性折算一致，100 km/h 以上按 0.045 × (v / 100)^0.4 压缩，现实更快的飞机折算后一定更快
    maxSpeed: 533,
    // 加速度
    acceleration: 30,
    // 转向速度（度）
    rotateSpeed: 12,
    // 飞机长度（实际长度，单位：米）
    length: 9,
    // 飞机宽度（翼展，单位：米）
    width: 12,
    // 可变后掠翼（可选）。空速达到最大速度的该比例后，绘制 <name>_swept.png 高速构型；
    // 低速与未配置时绘制 <name>.png 展开构型，不配置表示机翼固定。
    variableSweep: {
      sweptAboveSpeedRatio: 0.75,
    },
    // 造价
    fundsCost: 10,
    // 耗时
    timeCost: 5,
    // 吨位
    tonnage: 3.367,
    // 总航程
    range: 1360,
    // 视距（地图格）。0 或不写时：侦察机 36，战斗机 22，轰炸机 26，反潜直升机 13。
    sightRange: 0,
    // 对舰射防空火力的脆弱度（命中率乘数）：1 = 常规，<1 更难被打中，>1 更易被打中。
    // 所有机型都必须显式配置；漏配（0 或负数）按常规 1 处理。
    // 只影响舰炮直射防空；近炸 / 编程引信弹与空对空不走该判定。
    flakVulnerability: 0.83,
    // 现代喷气机的自卫机炮（可选，默认 false）。true 时机炮不用于对舰/对地扫射，
    // 只在敌机进入机炮射界后做短促自卫点射（每轮约 0.3 秒、冷却约 1 秒）；
    // 对空/对海导弹打空后立即返航，不会留下来用机炮与螺旋桨飞机缠斗。
    defensiveCannons: true,
    // 武器配置
    weapon: {
      // 机炮（参数与舰炮武器挂载点相同）
      guns: [
        {
          // 舰炮名称，需保证存在
          name: "US/12.7/M2",
          // 相对位置（与战舰武器位置参数含义相同）
          posPercent: 0.5,
          // 右侧射界
          rightFiringArc: [0, 20],
          // 左侧射界
          leftFiringArc: [340, 360]
        },
      ],
      // 炸弹（仅俯冲轰炸机使用，参数与机炮挂载点相同）
      bombs: [
        {
          // 释放器名称（需确保在 releasers.json5 中存在）
          name: "US/BB/907/AN-M66",
          posPercent: 0.3,
          rightFiringArc: [0, 20],
          leftFiringArc: [340, 360]
        },
      ],
      // 鱼雷（仅鱼雷轰炸机使用，参数与机炮挂载点相同）
      torpedoes: [
        {
          // 释放器名称（需确保在 releasers.json5 中存在）
          name: "US/AST/570/Mk13",
          posPercent: 0.3,
          rightFiringArc: [0, 20],
          leftFiringArc: [340, 360]
        },
      ],
      // 火箭弹（参数与机炮挂载点相同，名称需确保在 plane_rocket_launchers.json5 中存在）
      rockets: [
        {
          name: "US/AIR/RB/127/4/HVAR",
          posPercent: 0.25,
          rightFiringArc: [0, 25],
          leftFiringArc: [335, 360]
        },
      ],
      // 空射导弹（名称需确保在 plane_missile_launchers.json5 中存在）
      // 左右机翼各一个三联挂架；每个挂载项只装一仓弹，空中不重新装填
      missiles: [
        {
          name: "CN/YJ-83/AIR/3",
          pos: { percent: 0.3, lateral: 0.25 },
          rightFiringArc: [0, 90],
          leftFiringArc: [270, 360]
        },
        {
          name: "CN/YJ-83/AIR/3",
          pos: { percent: 0.3, lateral: -0.25 },
          rightFiringArc: [0, 90],
          leftFiringArc: [270, 360]
        }
      ],
      // 释放间隔（单位：秒，炸弹/鱼雷两次投放之间的最小间隔）
      releaseInterval: 5,
      // 同一架飞机相邻两发空射导弹的最小间隔（单位：秒，跨挂架生效）
      // 省略或写 0 时，只受各发射架自身的 shotInterval 限制
      missileInterval: 0.5,
      // 单次释放动作每组最多投放的挂载数；0 或不写等于 1
      // 小型攻击机/俯冲轰炸机可设为 2，减少反复通场暴露在防空火力中的时间
      salvoSize: 2
    },
    // 仅 type=helicopter 使用：主动吊放声呐基准半径、机体、主旋翼拆件与旋翼枢轴位置。
    // 运行时优先绘制 planes/helicopter/parts/<name>_body.png（无桨叶机体）和
    // parts/<name>_rotor.png（主旋翼），两张拆件与整机顶视图共用画布；
    // xPercent/yPercent 为桨毂在画布中的比例位置，radiusPercent 为旋翼半径
    // 相对画布高度的比例，blades 为桨叶数。
    helicopter: {
      // 主动吊放声呐对 60 dB / 6 节基准潜艇的探测半径（地图格）；省略按 8 格。
      dippingSonarReferenceRange: 8,
      mainRotor: {
        xPercent: 0.4978,
        yPercent: 0.3752,
        radiusPercent: 0.3508,
        blades: 4
      }
    }
  }
]
```

`type: "helicopter"` 的飞机不会进入普通固定翼的对舰/对空攻击队列。它们需要：
`weapon.torpedoes` 引用带 `antiSubmarine` 的弹药（释放器会自动继承弹药的防潜标记），
运行时按架内库存逐枚投放；`helicopter.mainRotor` 与可选机体/主旋翼拆件用于旋翼动画。
缺少机体拆件时局内退回整机贴图绘制；缺少主旋翼拆件时用程序生成的桨叶。反潜直升机的
主动吊放声呐基准半径按机型由 `helicopter.dippingSonarReferenceRange` 配置，未配置时回退到
8 格默认值；鱼雷数不与数值快照测试绑定，调整平衡时请用行为测试确认。

### flakVulnerability 取值

所有机型都已显式配置该字段，取值分两套规则。

**水平轰炸机：按典型投弹高度分带。** 高度是这类飞机挨舰炮的决定性因素，所以不套用尺寸因子——否则大型高空轰炸机会被算得比中型更低空、更容易被打中，方向正好相反。当前 `0.17`（B-29A、Ar 234B）到 `0.43`（低空水上巡逻机）：

- 高空（6000 m 以上）基准 `0.20`：B-29A、Ar 234B、B-24D、B-17G、Pe-8。
- 中空（4000–6000 m）基准 `0.28`：He 177、Do 217、Ju 88、Z.1007、Yer-2、He 111、BR.20、Do 17。
- 低空（4000 m 以下）基准 `0.40`：A-20、A-26、B-25、B-26，以及 BV 138、Br 521、Sea Otter、Fw 200 这类低空海上巡逻机。
- 速度在基准上 ±0.03 微调（更快 → 更难被打中）。

**其余机种：机种基准 × 尺寸 × 速度 × 机动**，当前范围 `0.34`（小型快速俯冲轰炸机）到 `1.22`（大型慢速运输机）：

- 机种基准：战斗机 / 鱼雷机 / 攻击机 / 侦察机 / 其他 = `1`，俯冲轰炸机 = `0.50`（俯冲段贴舰、姿态剧烈变化，是防空火力最密的时刻）。
- 尺寸因子 = `(length × width / 120) ^ 0.08`，夹取 `[0.88, 1.12]`。
- 速度因子 = `(550 / maxSpeed) ^ 0.08`，夹取 `[0.90, 1.10]`。
- 机动因子 = `(14 / rotateSpeed) ^ 0.06`，夹取 `[0.93, 1.07]`。

调平衡时直接改单个机型的数值即可，不必重算公式；新增机型按所属规则取值。该字段是唯一事实来源，代码里不再按机种回退。

### 可选挂载（loadouts）

有多套挂载的飞机在顶层写 `loadouts`，不再写顶层 `weapon`；启动时会为每个挂载生成独立运行时模板，
库存仍按机型编组共享。每项字段为：`id`（唯一挂载 ID）、`name`（显示名）、`targetType`
（`plane` 或 `ship`，表示本次主要目标）与 `weapon`（字段与顶层武器配置相同）。
`performance` 可选，字段 `maxSpeed`、`range`、`acceleration`、`rotateSpeed`、`flakVulnerability`
使用绝对值覆盖机体基准，未写的字段继承基准；覆盖发生在速度、航程换算和战力计算之前。
`PlaneMap[name]` 指向第一项默认挂载，`PlaneLoadoutMap[name]` 保存完整模板列表；自动出击按目标类型
选择对应挂载，同一编组的库存由所有挂载共享。没有 `loadouts` 的飞机继续使用顶层 `weapon` 与 `type`。

## 机载导弹发射器配置（plane_missile_launchers.json5）

机载与舰载导弹分开建模。机载导弹模板沿用导弹发射架的字段，但射程按空战比例尺
`0.25 格/km` 初始化（见 `pkg/mission/object/unit/range.go` 的 `AirRangeKMToCells`），
不能套用舰载武器的非线性射程曲线：180 km 空射弹是 45 格，而不是舰载口径的 87.8 格。
飞机模板的 `range` 在初始化时同样按 `/8` 得到单程作战半径（特殊攻击机 A 的 4100 km 对应 512.5 格），
因此“导弹射程 < 飞机作战半径”的关系在空战层内保持一致。

```json5
[
  {
    name: "CN/YJ-83/AIR/3",
    bulletName: "CN/MSL/2004/YJ-83",
    bulletCount: 3,
    // 同一挂架相邻两枚导弹的发射间隔（秒）；左右各三发的攻击机用 0.5 秒快速点射
    shotInterval: 0.5,
    // 空射型只带一仓弹，无空中再装填；该字段保留但不参与空中装填
    reloadTime: 0,
    // 空射有效射程（现实 km），初始化时按空战比例尺折成格
    range: 180,
    bulletSpeed: 300,
    antiShip: true,
    antiAircraft: false,
    fundsCost: 40
  }
]
```

- 飞机在 `weapon.missiles` 挂载模板；每个挂载项只装该模板的一仓待发弹，`SpareAmmo/Spare` 被清零，空中不会用备用弹重新装填。
- 挂载项可省略 `ammo`；若填写，必须等于该模板的弹仓容量（暂不支持空中多仓装填）。
- 空射时把载机速度向量叠加到导弹离架初速，方向按合成向量确定；之后导弹在 `AccelerationTime` 内回到自身巡航速度（初速偏高则减速，偏低则加速）。载机速度不会抬高导弹巡航上限，舰射导弹不继承舰速。
- 空射导弹不会参与“射程内任意敌人”的机会射击，只对当前攻击指令/任务目标发射；短程机炮、炸弹和火箭仍按原规则处理。
- `plane_missile_launchers.json5` 也支持多型空射 `loadout`：F-24 的 `US/F-24/AIR/8` 按 `AIM-54(4) → AIM-7P Block II(2) → AIM-9X(2)` 顺序装填，发射时优先选列表中第一型仍有余弹的弹药，打空后不空中装填；该路径有空射混装回归测试。
- 空射导弹的最远发射距离也按目标类别自动取标称射程比例：反舰、反潜导弹为 95%，防空、空对空导弹为 90%；混装挂载按本次目标所选弹种所属类别计算。空射反舰导弹在飞机完成起飞爬升后先稳定飞行 2 秒，目标进入 95% 射程才发射；没有最近发射距离限制，进入射程后不会因距离过近拒射或返航。混装发射架以主目标对舰弹为先，避免自卫空空弹占用间隔把反舰弹拖到近距才打；打完反舰弹后即使仍带自卫空空弹也直接撤离。
- 对舰机型可用空对空导弹自卫：`PlaneWeapon.AntiAircraftReady` 会识别待发的对空导弹，F-35C 的 `AIM-120(2) → AIM-9X(2)` 与 `AGM-154(2)` 同仓混装，对舰时先打 AGM-154，遇敌机时按列表顺序发射对空导弹；F/A-18E 的 `LRASM(4) → AIM-9X(2)` 采用同一自卫流程。F-35C、F/A-18E 与 F/A-70 都有对空与对海两套挂载：`US/F-35C/AIR/6-AA` 为 `AIM-120(4) → AIM-9X(2)`，`US/FA-18E/AIR/8-AA` 为 `AIM-120(6) → AIM-9X(2)`；F/A-70 的 `US/FA-70/AIR/10` 为 `AIM-120(8) → AIM-9X(2)`，`US/FA-70/AIR/10-AS` 为 `AGM-154(6) → AIM-120(2) → AIM-9X(2)`。
- F/A-18E 的 LRASM 使用单独的空射型 `US/MSL/2018/AGM-158C-AIR`：不带助推器，省略 `sections`/`deployedSprite`，从离架起就直接使用展开弹翼的贴图；舰射型继续保留助推段分离流程。

## 释放器配置（releasers.json5）

```json5
[
  {
    // 释放器名称（不可重复）
    // US 是所属阵营，BB 表示炸弹，AST 表示航空鱼雷
    // 末段为可选的型号（如 AN-M66 / SC50 / Type91Mod2 / MkXII），
    // 无官方型号的（如意、法按重量称名的炸弹）省略该段
    name: "US/BB/907/AN-M66",
    // 弹药名称（需确保在 bullets.json5 中存在）
    bulletName: "US/BB/2000/907",
    // 是否反潜：深弹条目初始化时按弹药类型自动置位；航空深弹只会投给潜艇
    // antiSubmarine: true,
    // 射程（地图格数）
    range: 1.5,
    // 弹药速度
    bulletSpeed: 30,
  }
]
```

## 地图配置（maps.json5）

```json5
[
  {
    // 地图名称（不可重复）
    name: "darwin",
    // 展示用名称
    displayName: "达尔文港",
    // 英文展示用名称；英文界面使用
    displayNameEn: "Darwin Harbour",
    // 其他语言展示用名称；缺失时按 zh-Hant → zh-Hans → en、ru/ja → en → zh-Hans 回退
    displayNameRu: "Порт-Дарвин",
    displayNameJa: "ダーウィン港",
    displayNameZhHant: "達爾文港",
    // 地图资源名称
    source: "darwin"
  }
]
```

## 游戏设置配置（game_settings.json5）

该文件属于用户数据：`make pack` 不会把它打进发布包，新安装首次启动时由 `LoadGameSettings`
按默认值生成（`missionCategory` 默认 `tutorial`，即先进入教学分类）。

本地测试时不要直接改这份文件（它会随仓库提交）。开发仓库首次 `LoadGameSettings` 时，如果
`configs/game_settings_local.json5` 不存在，会自动把默认文件复制成它；该文件被 `.gitignore` 排除，
之后加载和设置页保存都只走它，仓库里的默认文件不会被动到。
它是完整替代而不是合并，缺的字段按默认值处理；删掉这个文件后，下次启动会从默认文件重新生成。

```json5
{
  // 全局速度倍率；只决定每渲染帧推进多少模拟拍，不改变单拍内的物理与概率
  // 可选值: 慢=0.50 / 标准=1.00 / 快=2.00，默认值: 1.00
  "speedMultiplier": 1.00,
  // 游戏界面语言；当前正式启用 zh-Hans / zh-Hant / en / ru / ja
  "language": "zh-Hans",
  // 背景音乐音量，范围 0.00 ~ 1.00；0 为静音，默认值: 1.00
  "bgmVolume": 1.00,
  // 战场音效（火炮 / 鱼雷 / 爆炸等）音量，范围 0.00 ~ 1.00；0 为静音，默认值: 1.00
  "effectsVolume": 1.00,
  // 电脑舰队可用策略；false 时对局中不使用对应策略
  "aiStrategies": {
    "attack": true,
    "defend": true,
    "counter": true,
    "raid": true,
    "scout": true
  },
  // 陆地机场功能总开关；false 时所有任务不生成机场
  "enableLandAirfield": true,
  // 战争迷雾总开关；关闭时不计算迷雾
  "enableFogOfWar": false,
  // 撞击伤害总开关，默认 false；只影响普通战舰的 ram 配置，
  // ram.alwaysOn=true 的特殊单位（水滴 / 巨大剑鱼）不受影响。
  // 注意：舰体碰撞分离 / 掉速始终开启，与撞击伤害开关无关。
  "enableRamming": false,
  // 小地图总开关；开启时开局自动展开右上战术面板显示小地图
  "enableMinimap": true,
  // 命中特效总开关；关闭后命中舰体 / 落水 / 落陆不再生成特效
  "displayHitEffects": true,
  // 是否显示命中伤害数字
  "displayDamageNumber": true,
  // 是否常显战舰状态（HP / 武器装填）；关闭后仅选中时显示
  "forceDisplayState": true,
  // 战舰水面尾流自定义参数；1.00 为原始观感
  "wakeTrail": {
    // 航迹长度倍率，范围 0.40 ~ 2.50
    "length": 1.00,
    // 尾流宽度倍率，范围 0.40 ~ 2.00
    "width": 1.00,
    // 尾流浓度倍率，范围 0.20 ~ 1.50
    "opacity": 1.00
  },
  // 任务选择页停留的分类；首次安装默认教学，玩家切换后自动写回
  // 可选值: classic / tutorial / test
  "missionCategory": "tutorial",
  // 已完成的教学任务名称；用于任务选择页标记
  "tutorialCompleted": []
}
```

## 任务关卡配置（missions.json5）

```json5
[
  {
    // 任务关卡名称（不可重复）
    name: "default",
    // 任务分类：classic（经典）、tutorial（教学）或 test（测试）；缺省时按 classic 处理
    category: "classic",
    // 教学脚本 ID；仅 category=tutorial 时使用，对应 configs/tutorials.json5 的 id
    // tutorialScript: "basic-controls",
    // 分类内显示顺序沿用本数组中的书写顺序
    // 展示用名称
    displayName: "默认",
    // 英文展示用名称；英文界面使用
    displayNameEn: "Default",
    // 其他语言展示用名称；缺失时按 zh-Hant → zh-Hans → en、ru/ja → en → zh-Hans 回退
    displayNameRu: "По умолчанию",
    displayNameJa: "デフォルト",
    displayNameZhHant: "預設",
    // 初始资金
    initFunds: 10000,
    // 初始相机视角位置，按 [P1 坐标, P2 坐标] 配置（均需在地图范围内）
    initCameraPos: [
      [30, 30], // P1
      [70, 70] // P2
    ],
    // 地图名称（需确保存在）
    mapName: "default",
    // 最大战舰数量（目前不生效）
    maxShipCount: 5,
    // 是否在开局禁用全部初始舰船的武器分组（缺省 false，不区分阵营）；仍可在单位面板中逐组启用
    disableAllWeapons: false,
    // 是否在开局禁用全部初始舰船与陆地机场的航空器（缺省 false，不区分阵营）；可在单位面板/机场面板恢复起飞
    disableAllAircraft: false,
    // 关卡描述；中文界面使用
    description: "默认关卡",
    // 英文关卡描述；英文界面使用
    descriptionEn: "Default mission",
    // 其他语言关卡描述；缺失时按 zh-Hant → zh-Hans → en、ru/ja → en → zh-Hans 回退
    descriptionRu: "Стандартная миссия",
    descriptionJa: "デフォルト作戦",
    descriptionZhHant: "預設關卡",
    // 增援点信息
    initReinforcePoints: [
      {
        // 位置
        pos: [1, 20],
        // 方向
        rotation: 90,
        // 集结点
        rallyPos: [25, 35],
        // 任务配置所属方：P1 / P2；进入关卡时选择的阵营会映射为运行时 HA
        belongPlayer: "P1",
        // 最大队列数量
        maxOncomingShip: 10,
        // 可选择的战舰名称
        providedShipNames: [
          "south_dakota",
          "astoria",
          "atlanta",
          "porter",
          "PT_791",
          "liberty",
        ],
      },
    ],
    // 石油平台
    initOilPlatforms: [
      {
        // 位置
        pos: [10, 10],
        // 半径
        radius: 3,
        // 单次产生资金
        yield: 10
      },
      {
        pos: [40, 68],
        radius: 4,
        yield: 25
      }
    ],
    // 陆地机场（受 game_settings.json5 的 enableLandAirfield 总开关控制，false 时全部不生成）
    initAirfields: [
      {
        // 机场中心位置；支持浮点格坐标（如 [76.5, 74.2]），便于与地图素材
        // 精确对齐；落格判断取包含该点的格（向下取整），必须为陆地格，
        // 否则启动时报错退出
        pos: [76, 74],
        // 跑道朝向（度），即起飞方向；0=北、90=东、180=南、270=西
        rotation: 90,
        // 跑道长度（格）；飞机从跑道后端滑跑起飞，滑跑与进近待场几何按
        // 封顶基准（4 格）缩放，超长跑道不会把进近结构放大到地图之外
        runwayLength: 8,
        // 跑道宽度（格）
        runwayWidth: 0.8,
        // 任务配置所属方：P1 / P2；进入关卡时选择的阵营会映射为运行时 HA
        belongPlayer: "P1",
        // 起飞冷却（秒）；两次起飞之间的最小间隔；双起飞点「一前一后 +
        // 一左一右」斜向错位，双机并行弹射时斜向单列跟进而非并排
        takeOffTime: 2,
        // 驻场机队；机型名称需在 planes.json5 中存在。机库存放不生成实体、
        // 不绘制地面停放贴图（与航母一致：起飞在跑道刷新、降落后入库）；
        // 场上出现敌机 / 敌舰时自动升空迎战
        planeGroups: [
          {
            name: "F4F-3",
            // 最大数量
            maxCount: 6,
            // 初始库存数量；缺省（<=0）时等于 maxCount
            initCount: 4
          }
        ]
      }
    ],
    initShips: [
      // P1 初始战舰；选择 P1 时由玩家控制，否则由电脑控制
      {
        name: "default",
        pos: [40, 33],
        rotation: 90,
        belongPlayer: "P1"
      },
      // P2 初始战舰；选择 P2 时由玩家控制，否则由电脑控制
      {
        name: "default",
        pos: [70, 35],
        rotation: 90,
        belongPlayer: "P2"
      }
    ]
  }
]
```

`initShips[]` 可选 `aircraftGroups: [{ name, maxCount }]` 覆盖该舰本局的舰载机编队；模板舰必须自带起降甲板，机型需存在于 `planes.json5`，同一艘舰内编队名不能重复。未写该字段则沿用 `ships.json5` 的原始机队。教学关用它把美利坚号裁成单架 SH-60B，避免固定翼与其余直升机遮挡观察。

## AI 生成关卡（missions_ai.json5）

实现流程、提示词（含系统提示词全文）与限制见 [docs/ai-generation/README.md](../docs/ai-generation/README.md)。

游戏内「AI 生成」用大模型生成临时关卡；保存后写入独立文件 `configs/missions_ai.json5`，
不修改手写 `missions.json5`，避免重写文件时丢失设计注释。该文件使用与 `missions.json5` 相同的字段，
但 `category` 固定为 `"ai"`，在选关页的「AI 生成」分类中展示。

```json5
[
  {
    name: "AI_20261128_153000",
    category: "ai",
    displayName: "珍珠港夜战",
    // displayNameZhHant / displayNameEn / displayNameRu / displayNameJa 同理
    initFunds: 6000,
    initCameraPos: [[64, 66], [101, 146]],
    mapName: "pearl_harbor",
    maxShipCount: 12,
    description: "……",
    initShips: [
      { name: "nevada", pos: [68, 57], rotation: 225, belongPlayer: "P1" },
      { name: "yamato", pos: [30, 150], rotation: 90, belongPlayer: "P2" }
    ],
    initReinforcePoints: [],
    initOilPlatforms: [],
    initAirfields: []
  }
]
```

生成与落盘规则：

- 入口：选关页左下角分类下拉选择「AI 生成」；分类为空时直接进入生成页，已有 AI 关卡时在右侧详情卡底部点「生成」。
- 生成界面选择地图、双方国家、舰队规模，并填写关卡需求描述（文字为主，地图/国家/规模是硬约束）。
- 生成/保存/删除按钮和生成结果提示都在右侧详情卡底部同一行，底部主操作区只保留「开始任务 / 返回 / 阵营」。
- 生成界面预填 DeepSeek 官方端点 `https://api.deepseek.com/chat/completions` 与模型 `deepseek-chat`；API Key 启动时从 `DEEPSEEK_API_KEY` 读取，读不到时由玩家在界面填写。
- 三个输入框（API 端点 / API Key / 模型）支持任意 OpenAI 兼容的 `chat/completions` 服务；服务端不支持 `response_format=json_object` 时会自动去掉该字段重试一次。
- 模型输入框右侧的列表图标会请求 `GET <端点同源>/models`（Bearer 鉴权）并弹出可选模型：滚轮翻页、点击选中；服务端未实现该接口时在状态行提示错误。
- 端点、Key 与模型只保存在当前进程内存里，不写入 `game_settings.json5`；每次重启都需要重新填写自定义值。输入框右侧的剪贴板图标可直接粘贴，Key 失焦时只显示末尾 4 位。
- Ebiten 没有输入法支持，游戏内文本框只能输入 ASCII；点「多行输入」会用系统文本编辑器打开一个提示词临时文件（macOS TextEdit / Windows 记事本 / Linux `$EDITOR` 或 `xdg-open`），可多行、可粘贴；保存后游戏自动读取。
- 生成结果会先做本地校验与自动修复：落陆舰船吸附到最近可航行格、目录外舰名/机型丢弃、重算双方镜头质心、
  收敛资金与舰队数量、把机场跑道缩短到地图范围内；无法修复时带错误反馈重试一次。
- 修复后的关卡会先用无头模式跑约 4 秒真实更新，确认开局不 panic 才允许进入选关页。
- 保存/删除只作用于 `missions_ai.json5`；保存会整体重写该文件（保留条目，但不保留手写注释）；
  启动时逐关校验，坏关卡打印 `WARN` 并跳过，不影响正常启动。
- 每次生成的提示词、模型原始响应、校验记录与最终 JSON 会留档到 `reports/ai-missions/<时间>_<地图>/`；留档只记录模型名，不记录端点和 API Key。

## 教学脚本（tutorials.json5）

教学任务在 `missions.json5` 中使用 `category: "tutorial"` 和 `tutorialScript` 指向本文件；每个教学 mission 必须有对应脚本，否则启动期报错。

```json5
[
  {
    id: "basic-controls",
    mission: "TutorialBasicControls",
    // title / titleEn / titleRu / titleJa / titleZhHant
    steps: [
      {
        id: "select-fleet",
        // info: 信息卡冻结战场；guided: 实时等待动作；free: 自由练习
        mode: "guided",
        // title / titleEn / titleRu / titleJa / titleZhHant
        // body / bodyEn / bodyRu / bodyJa / bodyZhHant
        // 可选 observe: true：guided 步骤但无需操作，等待系统自动演示完成；
        // 卡片显示“自动演示，无需操作”，完成时用“观察完成”文案。
        observe: false,
        // 语义动作，见 pkg/mission/tutorial/actions.go
        hint: { actions: ["select-area"] },
        // 可选：地图目标点 [x, y]，允许小数格（如机场中心 66.2）；绘制脉冲圈提示右键/Shift+右键点哪里
        target: [20, 31],
        // 进入步骤时执行：clear-selection / select-player-fleet / open-sidebar / close-sidebar /
        // focus-airfield / select-airfield / disarm-enemy / order-air-strike / reveal-submarines /
        // disable-player-aircraft / enable-player-aircraft / frame-ships
        // select-airfield 会选中己方机场、清空舰船选择并展开右侧面板；focus-airfield 只移动镜头。
        // disable/enable-player-aircraft 暂扣或放行玩家舰载机；frame-ships 按当前缩放把全部存活舰船纳入视野。
        setup: ["clear-selection"],
        // 完成条件：selectedShips / shipMoved / groupAssigned / groupSelected /
        // diveState / sonarVisible / mapOpened / mapReturned / paused / resumed /
        // zoomChanged / zoomAtMost / cameraMoved / scoutLaunched / reinforceOpened /
        // reinforceSummoned / reinforceCanceled / reinforceClosed / sidebarExpanded /
        // terminalOpened / airfieldProduction / enemyHit / planeShotDown / airStrike /
        // helicopterAirborne / helicopterContact / manual
        // enemyHit 可选 weapon（shell / torpedo / bomb / rocket / depth_charge）、actor（ship / plane / helicopter）
        // 与 targetType（submarine）筛选，只统计进入步骤后的战况；planeShotDown 只统计我方击落敌机。
        // zoomAtMost 用 maxZoom 指定完成所需的最大缩放档位（1/2/4/8/16）。
        // helicopterAirborne 等待己方反潜直升机进入巡航；helicopterContact 要求正在吊放声呐的己方直升机点亮潜艇。
        // scoutLaunched 可选 source（carrier / battleship），只统计指定来源舰派出的手动侦察机。
        // shipMoved 可选 distance（格）与 settle: true：settle 会等选中舰全部停稳再判定，
        // 用于散开/方向键微调，避免惯性余速让下一步秒过，也让玩家看清完整机动。
        completion: { kind: "selectedShips", min: 1 },
        allowSkip: true
      }
    ]
  }
]
```

`info` 步骤用 `manual` 完成；`guided` 步骤必须使用可检测的状态条件，避免卡住；自动演示步骤加 `observe: true`。完成条件首次满足即锁存，`tutorialMinStepTime` 后展示“已完成/观察完成”约 0.9 秒再翻页；卡住超过 8 秒会按缺失的前置条件给出具体提示。文案缺失、未知动作/完成条件/来源、脚本与任务不匹配都会在启动期失败。
