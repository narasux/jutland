# manager

`manager` package 是任务关卡运行时的帧更新中枢。它把任务状态、绘制器、侧边栏、终端、玩家输入、电脑输入、指令集、音效和战斗结算串在一起，负责在每一帧推进 `MissionState`。

核心类型是 `MissionManager`。它本身不定义舰船、飞机、弹药或建筑的底层行为，而是按固定顺序调用这些对象和 `instruction` 的逻辑。

## 初始化

`New(mission, ui)` 创建一个完整的任务管理器：

- `state.NewMissionState` 初始化任务状态。
- `drawer.NewDrawer` 初始化任务绘制器。
- `sidebar.New` 初始化侧边栏 UI。
- `hacker.NewTerminal` 初始化调试终端。
- `NewInstructionSet` 创建运行中的指令集。
- 玩家一使用 `human.NewHandler(faction.HumanAlpha)`。
- 玩家二使用 `computer.NewHandler(faction.ComputerAlpha)`。
- `audioPlayer.NewWeaponFire` 初始化武器开火音效播放器。

目前玩家阵营是固定的：用户为 `HumanAlpha`，电脑为 `ComputerAlpha`。

## 每帧主流程

`Update()` 是任务运行的主入口。它先根据当前 `MissionStatus` 处理 UI 和模式输入，再在可模拟状态下按固定步长推进游戏模拟，最后统一结算任务状态。

模拟固定为 60 拍/秒。速度档（慢 0.5 / 标准 1 / 快 2）只决定每个渲染帧推进几拍：`simAccumulator` 逐帧累加倍率，满 1 拍执行一次模拟，慢档每两帧一拍、快档每帧两拍。单拍内的移动、装填、加速、概率、碰撞和 AI 决策都不读速度倍率，因此三档共享同一套模拟逻辑。

整体顺序如下：

1. 读取当前任务状态 `status := m.state.Core.MissionStatus`。
2. 如果是 `MissionRunning`，更新侧边栏；否则清除 `SidebarConsumesCursor`。
3. 按状态处理即时输入：
   - `MissionRunning`：处理集结线点击、集结点右键设置、滚轮缩放。
   - `MissionInTerminal`：更新终端。
   - `MissionPaused`：处理暂停菜单输入，并允许移动相机。
4. 如果当前状态会推进模拟：
   - 每帧采样一次人类玩家输入（`updateHumanInstructions`）；
   - 按速度预算执行 0~2 次固定模拟拍，每拍由 `updateSimulationInstructions` 生成 AI 指令并依次执行命令、支援、战斗、胜负结算；
   - 相机、预热和选择/编组每帧只更新一次：本帧有模拟拍时挂在第一拍中间，慢档没有模拟拍时单独执行。
5. 整帧模拟结束后，对仍可模拟的状态调用 `updateMissionStatus` 一次，处理 Esc/M/B/终端等模式快捷键；暂停、终端等不推进模拟的状态走另一分支，同样每帧调用一次。
6. 返回更新后的 `MissionStatus`。

会推进模拟的状态由 `missionStatusRunsSimulation` 判断：

- `MissionRunning`
- `MissionInMap`
- `MissionInBuilding`

暂停和终端模式不会推进战斗模拟。终端模式只更新终端输入；暂停模式只处理暂停菜单和相机。

## 慢档渲染插值

0.5x 时模拟每两帧推进一拍；如果绘制直接使用当前位姿，世界对象会看起来以约 30Hz 走一下停一下。
慢档且任务运行时，`Update()` 用本帧剩余的速度预算作为 `alpha`，`Draw()` 在绘制前把可绘制单位的位姿
临时换成「上一模拟拍 → 当前拍」按 `alpha` 插值后的位姿，绘制完成后恢复模拟位姿：

- 插值对象：舰船、飞机（含消亡中）、飞行中的弹药与抛离助推段。
- 逻辑（碰撞、命中、装填、寻路、AI）始终读取真实模拟位姿，临时替换只在单次 `Draw` 内有效。
- 标准/快档、暂停、终端、地图/建筑视图和 headless 不开启插值，直接绘制当前值。
- 插值只处理运动位姿；尾流、爆炸和贴图帧动画仍按模拟拍更新。慢档画面会比逻辑最多晚一个模拟拍。

插值快照在 `advanceSimulationTick` 开始时采集；新对象在构造或放入战场时先写入出生位姿，
避免新生成单位在首帧被插值到旧位置。

## 绘制入口

`Draw(screen)` 负责一帧绘制：

- 先调用 `drawer.Draw(screen, m.state, m.terminal)` 绘制主战场和终端相关内容。
- 再调用 `sidebar.Draw(screen, m.state)` 绘制侧边栏。

绘制不推进模拟状态。

## 命令阶段

正式游戏循环把指令更新拆成两段：

- `updateHumanInstructions()` 每渲染帧调用一次，只采样人类玩家输入；人类点击/按键是帧级输入，不能随快档的多拍重复处理。
- `updateSimulationInstructions()` 每个模拟拍调用一次，生成电脑侧与玩家托管 AI 的指令。

`updateInstructions()` 仍保留给测试和一次性推进路径，等价于先调用玩家输入、再调用模拟指令。

`updateCommandPhase()` 包含：

1. `updateInstructions()`
2. `executeInstructions()`

`updateInstructions()` 的执行顺序是：

- `RemoveExecuted` 删除已经执行完成的指令。
- 调用人类玩家输入处理器，把返回的指令合并到指令集。
- 调用电脑玩家输入处理器，把返回的指令合并到指令集。

指令合并是覆盖合并：相同指令 UID 的新指令会覆盖旧指令。指令 UID 通常由对象 UID 和指令名组成，因此同一对象通常只能有一个同名指令，例如一艘舰不会同时保留两个普通移动目标。

`executeInstructions()` 调用 `InstructionSet.ExecAll(m.state)`，逐条执行当前指令。指令执行失败只记录日志，不中断本帧更新。

## InstructionSet

`InstructionSet` 是带锁的指令容器，内部字段为：

- `instructions map[string]instr.Instruction`

主要函数：

- `NewInstructionSet`：创建空指令集。
- `Add`：按 `Instruction.Uid()` 添加或覆盖单条指令。
- `Assign`：批量覆盖合并指令。
- `Remove`：按 UID 删除指令。
- `RemoveExecuted`：清理 `Executed() == true` 的指令。
- `Items`：返回当前指令 map。
- `Exists`：检查某个 UID 是否存在。
- `ExecAll`：遍历并执行所有指令。

注意：`Items()` 返回的是内部 map 本身，不是拷贝；调用者需要避免在无锁上下文中长期持有并修改它。

## 相机和缩放

`updateGameOptions(skipCursorInput)` 处理滚轮缩放：

- 如果 `skipCursorInput == true`，跳过鼠标滚轮。
- 鼠标滚轮向上调用 `StepZoomAtScreenPoint(1, sx, sy)`。
- 鼠标滚轮向下调用 `StepZoomAtScreenPoint(-1, sx, sy)`。
- 缩放以当前鼠标屏幕坐标为锚点。

`updateCameraPosition()` 根据当前模式选择相机移动策略：

- `MissionInMap` 使用 `getNextCameraPosInFullMapMode`。
- 其他模式使用 `getNextCameraPosInGameMode`。

得到下一帧位置后，会按 `Camera.BaseMoveSpeed` 对坐标取整裁剪，避免移动后出现黑边。

`getNextCameraPosInFullMapMode()` 用于全屏地图：

- 只有鼠标左键刚按下时才计算。
- 把点击的缩略图坐标换算成地图坐标。
- 将相机移动到点击位置居中。
- 调用 `EnsureBorder` 限制在地图边界内。
- 如果点击后相机位置没有变化，则退出全屏地图，模拟双击关闭效果。

`getNextCameraPosInGameMode()` 用于正常游戏画面：

- 根据鼠标是否悬停在屏幕边缘或角落决定移动方向。
- 每帧移动 `Camera.BaseMoveSpeed`。
- 移动后同样限制在地图边界内。

## 地图块缓存预热

`WarmupMapBlocks()` 和运行时的 `updateMapBlockPrewarm()` 使用同一套逻辑，用于分帧预热相机附近地图块的缩放缓存，减少首次缩放卡顿。

关键参数：

- `mapBlockPrewarmMargin = 2`：预热视野外额外边距。
- `mapBlockPrewarmIdleBudget = 4`：普通帧预热预算。
- `mapBlockPrewarmZoomBudget = 24`：缩放或视野变化后的突发预算。
- `mapBlockPrewarmZoomTicks = 45`：突发预算持续帧数。

触发重置的条件：

- 当前 zoom 变化。
- 相机位置变化。
- 相机宽高变化。

预热顺序：

1. 先预热当前 zoom 下相机附近地图块。
2. 如果当前视野附近仍有缺失块，本帧结束。
3. 如果还有剩余预算，再通过 `getAdjacentZooms` 预热相邻 zoom 档位。

`getAdjacentZooms(zoom)` 会在 `state.AvailableZooms` 中找到当前 zoom，并返回前后相邻档位。

## 交互选择和编组

`updateSelectedShips()` 只在 `MissionRunning` 下有效：

- 鼠标框选区域内的己方舰船会成为当前选择。
- 非编组模式下，按数字键会选中对应编组的己方舰船。
- 如果再次按下当前已选编组，会把相机移动到该编组第一艘舰船附近。
- 已被摧毁或不存在的舰船会从选择列表中移除。
- 如果选择列表为空，会重置 `SelectedGroupID`。

`updateShipGroups()` 只在 `MissionRunning` 下有效：

- 左 Ctrl 刚按下时切换编组模式。
- 左 Ctrl 松开时退出编组模式。
- 编组模式下按数字键，会先清除该数字对应的旧编组，再把当前选中舰船设置为该编组。

进入终端的快捷键包含 Ctrl，因此 `updateMissionStatus` 在进入终端时会强制关闭 `IsGrouping`，避免误留在编组模式。

## 增援点交互

`updateReinforcePoints()` 只在 `MissionInBuilding` 下有效，处理查看和配置己方增援点：

- 收集当前玩家所属的增援点 UID，并排序。
- 上/下方向键切换增援点。
- 左/右方向键切换当前增援点可提供的舰船。
- Enter 调用 `rp.Summon` 追加待增援舰船。
- Backspace 取消最后一个待增援舰船。
- 在界面中的缩略地图区域左键点击，可以设置增援点集结位置。

`setReinforcePointRallyPos(rp, pos)` 负责实际设置集结点：

- 坐标先裁剪到地图范围内。
- 如果目标格是陆地，设置 `RallySetFailedTick = 60` 并拒绝设置。
- 如果不是陆地，再裁剪实际坐标并调用 `rp.SetRallyPos(pos)`。

`updateRallyLineClick()` 用于正常游戏画面：

- 左键点击主地图。
- 如果点击位置距离己方增援点小于 3，则显示该增援点的集结线。
- 如果没有点中己方增援点，则清空集结线显示。

`updateRallyPointRightClick()` 用于正常游戏画面：

- 只有当前已经显示某个集结线时才生效。
- 右键点击主地图后，将当前显示的增援点集结点设置为点击位置。
- 如果增援点不存在或不属于当前玩家，会清空显示状态。

## 支援阶段

`updateSupportPhase()` 依次调用：

1. `updateGameMarks`
2. `updateBuildings`
3. `updateHospitalShipHealing`

`updateGameMarks()` 更新浮动文字等局内标识：

- 每帧递减 `mark.Life`。
- 生命周期归零后删除。
- `RallySetFailedTick` 大于 0 时每帧递减。

`updateBuildings()` 更新增援点和油井：

- 每个增援点调用 `rp.Update`，如果返回新舰船，就加入 `Arena.Ships`。
- 当前玩家召唤舰船会扣除 `CurFunds`。
- 电脑玩家资金暂时固定传入 `50000`，不受真实资金限制。
- 新生成舰船会收到一个前往集结点附近的 `ShipMove` 指令，随机散开范围是 `[-3, 3]`。
- 油井会检测附近己方货轮；货轮在油井半径内时加入装载列表，不在时移除。
- 装载计时完成后增加玩家资金，并生成金色收益文字。

`updateHospitalShipHealing()` 更新医疗船和维修船治疗：

- 只处理存活的医疗船或维修船。
- 治疗间隔 5 秒按固定 60 拍/秒换算（`unit.ReloadTicks(5)`），速度档只改变每帧推进拍数，卡帧时与战斗模拟一起变慢。
- 目标必须同阵营、存活、未满血、位于 `HospitalShipEffectRange` 内。
- 治疗量为 `ship.Length * ship.Width / 6`，不会超过目标最大 HP。
- 治疗时生成绿色浮动文字。
- 一艘支援舰完成一轮扫描后更新 `LastHealTick`。

## 战斗阶段

`updateCombatPhase()` 的执行顺序固定为：

1. `updateTargetPlanning`
2. `weaponFirePlayer.Update`
3. `updateShipWeaponFire`
4. `updatePlaneAttackOrReturn`
5. `updatePlaneWeaponFire`
6. `updateObjectTrails`
7. `updateShotBullets`
8. `updateExplosions`
9. `updateMissionShips`
10. `updateMissionPlanes`

这个顺序很重要：本帧先产生新弹药和飞机指令，再更新尾流、推进弹药、结算命中，最后把 HP 归零的单位移入消亡队列。

### 舰船开火

`updateShipWeaponFire()` 遍历所有舰船，先由 `shipFireTargets()` 按武器类别分层选敌，
再交给 `ship.FireAt(targets)` 开火：

- 敌舰使用 `MaxToShipRange` 判断，敌机使用 `MaxToPlaneRange` 判断，都要通过 `SeenBy` 可见性检查。
- 主炮 / 鱼雷 / 火箭集火同一个主目标：`primaryTargetScore = 舰种价值 × 已损失血量比例`，
  先比评分、再比舰种价值、最后比舰体大小与剩余血量，即「射程内最大、血量比例最低」。
- 副炮打射程内最近的敌舰。
- 防空炮独立搜索射程内最近的敌机；即使舰船被点名对舰，防空炮也不会哑火。
  舰载防空炮若配置炮级 `antiAircraftRangeFactor`，对飞机的实际开火距离为 `Range × 系数`（省略或 0 按 1，全射程）；对舰、反导和展示射程不变，近防炮与飞机航炮不受该字段影响。舰射 VT 破片命中概率同理：炮级 `vtFragmentChance` 优先，省略按默认 `0.55`。
- 防空导弹由每艘舰独立分配给射程内最近的敌机：本舰每座已装填的发射架各拿一个不同目标，不因其他友舰已有导弹在飞而跳过（否则近防导弹会被远射程导弹饿死）。
- 威胁导弹最优先：`rebuildAntiMissileCandidates()` 每拍收集所有在飞的对舰/对地导弹并计算在飞拦截期望伤害（空对空导弹不进入炮射反导）；`buildAntiMissileTargets()` 只保留已发现、且目标 UID 指向本阵营舰船/飞机的敌方导弹（保护本舰与附近友舰），按预计命中时间排序，跳过已被在飞火力覆盖的导弹后交给 `FireTargets.AntiMissiles`。
- 所有 `AntiAircraft=true` 的主炮 / 副炮 / 防空炮 / 防空火箭和已装填防空弹的发射架都先通过 `BattleShip.fireAntiMissile()` 尝试反导（仅对舰/对地导弹）；单目标时全舰集火，多目标时每成功开火一次轮转到下一枚。已开火武器进入装填，后续对舰/对空流程不会再重复使用。
- 如果舰船已有有效 `AttackTarget`（射程内且可见），主 / 副炮只打该点名目标，不走上面的评分与最近规则。
- `BattleShip.FireAt()` 按类别派发；`Fire(enemy)` 仍保留为 `Attacker` 接口要求的单目标版本。
  高平两用炮有跨类别回退：没有舰目标时主炮 / 副炮转打敌机，没有敌机时防空炮转打舰船，
  某门炮能否开火最终仍由武器自身按目标类型 / 射程 / 射界过滤。
- 生成的弹药加入 `Arena.ForwardingBullets`。
- 只有开火舰船在当前相机内时，才统计音效。

音效统计逻辑：

- 鱼雷只记录是否有发射。
- 火箭只记录是否有发射。
- 普通炮弹记录本帧最大口径。
- 最后统一调用 `PlayShipFire`。

### 飞机出动、攻击和返航

`updatePlaneAttackOrReturn()` 分两段处理。

第一段遍历携带飞机的舰船：

- 没有飞机能力的舰船跳过。
- 如果舰船有 `AttackTarget`，优先使用该明确目标。
- 否则从目标计划的基地队列中按机种取下一个目标。
- 调用 `ship.Aircraft.TakeOff(ship, targetType)` 起飞合适飞机。
- 航母在“对空 / 对舰”目标类型之间轮转；同一目标类型下也会在不同机型编组之间轮转，避免首个战斗机编组长期占用全部出击位。
- 起飞成功后加入 `Arena.Planes`。
- 立即添加 `PlaneAttack` 指令。

第二段遍历已经在场的飞机：

- 先统计每架敌机当前被多少架飞机追击，同一架敌机最多被 `maxAirAttackersPerTarget = 2` 架飞机追击，避免整个 CAP 扑向同一架飞机。
- 已经扑在同一架敌机上超编的飞机放掉锁定目标，本帧重新分配。
- 如果 `plane.MustReturn()`，添加 `PlaneReturn` 指令。
- 如果已有 `PlaneAttack` 指令，跳过。
- 否则从所属基地的目标队列取下一个同目标类型的目标；名额已满的空中目标会跳过。
- 有目标则添加新的 `PlaneAttack` 指令，并摘掉可能挂着的 `PlanePatrol` 指令。
- 没有目标时按机种分流：战斗机添加 `PlanePatrol` 指令，绕基地 / 航母盘旋等下一个目标；其余飞机添加 `PlaneReturn` 指令。

目标选择会检查作战半径：飞机剩余航程必须覆盖「飞抵目标 + 从目标返航基地」两段距离（`targetReachableByPlane`），
基地起飞时则要求机型航程覆盖基地到目标的往返距离（`takeOffFromBase` 把 `distance * 2` 交给
`CanTakeOffWithinRange` / `TakeOffWithinRange`）。因此作战半径外的敌舰不会被指派，基地保持待命，
等敌舰驶入半径再放飞。已存在的 `AttackTarget` 明确指令不受该限制（玩家或 AI 可直接命令出击）。

注意：起飞滑跑本身会消耗少量航程，而返航段按目标到基地的距离计算，所以刚好卡在
`2 × 距离 == 航程` 边界的目标可能出现「起飞后立刻判定不可达而返航」，等敌舰靠近后自然恢复。

航程换算与这套往返门槛是耦合的：`planes.json5` 的 `range` 在初始化时按
`unit.PlaneRangeScale`（当前 4）折算成内部续航，因此**往返可达的出击半径 = range / 4 / 2 = range / 8**。
调整这个系数会同时改变所有机型的续航与出击半径；图鉴显示通过 `unit.PlaneRangeDisplayScale` 保持不变。

> 空战 AI 的分层（CAP/护航/波次）与轰炸机自卫火力改造方案见
> [docs/air-combat/README.md](../../../docs/air-combat/README.md)。

### 攻击目标调度

目标候选、舰队聚类、评分和基地目标队列由 `pkg/mission/targeting` 计算。
主循环最多每 30 个模拟帧检查一次目标计划；正式游戏与 headless 都在当前模拟拍内同步完成
`BuildPlan`，避免后台线程完成时机随速度档变化。快档每帧推进两拍时计算量也相应翻倍。
异步分支与容量为 1 的结果通道仅保留给测试，不再是正式游戏的默认路径。

- 敌舰按 20 格连通距离自动聚类，首轮覆盖四个舰队，再按均衡、价值和距离填充基地队列。
- 对空目标按威胁、距离和当前分配量排序；同一架敌机在一个基地的队列里只出现一次，防止单个基地把全部飞机都派向同一架敌机。
- 每个基地、每种目标类型最多保留 12 个目标。
- 目标距离不得超过该基地同类型可用机型中最低的总航程，避免短腿机飞到一半因燃油耗尽返航。
- 飞机消费基地队列游标后标记计划脏，目标消失或队列耗尽不会在主线程重新全场扫描。

### 飞机开火

`updatePlaneWeaponFire()` 遍历在场飞机：

- 飞机先通过 `firePlaneAntiMissile()` 检查本阵营已发现的威胁导弹，命中优先于对舰投放/对空自卫；成功开火后本拍跳过其余攻击。
- 空战飞机收集 `MaxToPlaneRange` 内敌机。
- 对舰飞机收集 `MaxToShipRange` 内敌舰。
- 若 `CurAttackTarget` 仍在对应武器的最大射程内，优先对它开火；否则才从其他候选随机选择。
- 调用 `plane.Fire(enemy)`，战斗机的追击航向和机炮判定共用该目标的实际武器弹速提前点。
- 生成弹药加入 `Arena.ForwardingBullets`。
- 只有飞机在相机内时，才统计炸弹、火箭、鱼雷音效。
- 每类飞机音效本帧只需记录一次，最后调用 `PlayPlaneFire`。

### 弹药推进和命中

`updateShotBullets()` 先让所有 `ForwardingBullets` 调用 `Forward()`，再逐颗判断是否继续飞行或结算伤害。

反导预结算在普通命中前执行：

- `resolveMissileInterceptions()` 先结算所有 `TargetObjType == TypeMissile` 的拦截弹：把拦截弹与目标导弹的位移换算到目标坐标系，直射炮弹按“相对运动线段 × 0.24×0.08 格旋转矩形”求交并每发掷一次 `aaHitChance`；防空导弹 / 防空火箭按相对线段到最近距离判定近炸，再掷 `AntiAirHitChance`。
- 直射命中按炮弹 `Damage` 扣导弹 `CurHP`（未配 hp 的非反舰弹任意命中即毁）；防空导弹命中即毁。未击落的导弹置 `Damaged=true`，后续拉更密的黑烟。
- 导弹被击毁时立即置 `HitObjType=TypeMissile`，同一拍不会再结算对舰伤害、核爆或 MIRV 释放；预结算还会在 `Arena.Explosions` 里生成击落空爆，并把 `BattleLogMissileShotDown` 战报归因到开火单位与武器。
- 导弹被发现需要本阵营舰船 / 在空飞机 / 机场的视距覆盖；`Stealth` 小于 1 的低可探测导弹（LRASM 为 0.5）按视距 × Stealth 缩短发现距离。

命中计算分几类：

- 对舰直射：检查弹药上一帧到当前帧的线段是否与旋转舰体矩形相交。
- 对舰曲射：只有到达目标点附近时，检查目标点是否落在旋转舰体矩形内。
- 对空射击：按线段与旋转飞机矩形相交计算；空对空炮弹在相交后还要按双方最大速度比掷一次命中判定，目标速度高于射手时命中率按 `(射手最大速度 / 目标最大速度)²` 衰减（最低 5%），空对空导弹不套用该判定。
- 鱼雷如果碰到陆地，命中类型设为 `Land` 并停止。
- 生命周期归零或越过瞄准点时，按落点地图格判定：海岸 / 陆地记 `Land`，其余记 `Water`（见 `bulletFallObjType()`）。

### 导弹助推段抛离

分体导弹（`bullets.json5` 的 `sections`）在起飞加速段结束、刚到巡航速度时抛离助推段，
`TakeJettisonedBooster()`
生成尾部助推段并加入 `Arena.Boosters`：

- 助推段保留离架速度，只相对原弹道偏 2~8°（夹角与左右都由位置散列决定，不消耗随机数），之后沿该方向直线飞行、速度按 0.90/拍衰减。
- 固定 20 拍后落水：落点在水面生成 `KindSplash` 水花，落在陆地则生成 `KindDust` 尘土，受
  `GameOpts.DisplayHitEffects` 控制。燃料已耗尽，助推段不产生尾迹。
- 只做表现，不参与命中、伤害与战报结算；左右方向由位置散列决定，不消耗战斗随机数。

友军伤害受 `GameOpts.FriendlyFire` 控制。关闭友军伤害时，同阵营目标不会受伤；射手自己也不会被自己的弹药命中。

舰对空有额外命中概率限制：

- 小口径防空炮（≤40mm）基础命中率为 `1/6`。
- 中口径高平两用炮（≤155mm）基础命中率为 `1/12`。
- 大口径舰炮（>155mm）基础命中率为 `1/18`。
- 对俯冲轰炸机时，上述命中率统一再降为三分之一。

对空火箭有近炸逻辑：

- 火箭生命结束、接近目标点，或进入敌机近炸半径时爆炸。
- 爆炸后对 `BlastRadius` 内合法飞机造成伤害。
- 生成局部火箭爆炸效果。
- 如果爆炸位置在相机内，播放火箭爆炸音效。

命中舰船或飞机后，如果开启 `DisplayDamageNumber`，会生成伤害数字：

- 普通命中：白色，字号 16。
- 三倍暴击：黄色，字号 20。
- 十倍暴击：红色，字号 24。
- Debug 的 `DamageColorByTeam` 开启时，会用青色/暗红区分敌我伤害。

命中特效由 `hitEffect()` 按「弹药类型 + 落点 + 口径」给出，受 `GameOpts.DisplayHitEffects` 控制：

| 落点 | ≤40mm | 41-155mm | >155mm | 炸弹 | 鱼雷 |
| --- | --- | --- | --- | --- | --- |
| 舰体 | 爆炸 0.22 格 | 爆炸 0.34 格 | 爆炸 0.50 格 | 大爆炸 0.70 格 | 水下爆炸 0.70 格 |
| 飞机 | 不生成 | 不生成 | 不生成 | — | — |
| 水面 | 不生成 | 水花 0.28 格 | 水花 0.45 格 | 大水花 0.80 格 | — |
| 陆地 | 不生成 | 尘土 0.40 格 | 尘土 0.75 格 | 大尘土 1.30 格 | — |

- **运行时粒子，不是序列帧**：每种特效是一组粒子（`drawEffectParticles()`），
  粒子参数由特效种子做确定性散列（`effectRand()`，见下），随时间 **每 tick 连续演化**。
  这样做的原因：序列帧方案在 45-90 像素下会被看成"某个形状"，而且逐帧重新随机、
  跳帧明显。尾流（白色柔圆 + `ColorScale` 缩放、每 tick 连续插值）观感好，
  命中特效因此改用同一套画法，模板是 `texture.EffectCircle()`（柔边白圆）。
- 组成：命中爆炸 = **短促暖色亮核**（衰减指数 3.2，只占前 ~15% 进度）+ 少量贴近中心的
  破片火星（很快淡出）+ **深色硝烟**（主体，先涨后落，并沿弹道反方向拖曳 `lean`）；
  水花 = 中心泡沫 + 贴着中心的泡沫团（不往外甩飞溅水滴：那个尺寸下会看成雪花）；
  尘土 = 土黄烟团 + 抛散土块。
- 爆炸的烟要**比水面更暗**（0.20 左右）：早期版本把烟画成浅灰，等于在暗色海面上加了一团
  亮斑，整块看起来就是一个发光圆球，也就是"浮夸"的来源。
- 尺寸：粒子按 `Size`（地图格）铺开，绘制时乘 `MapBlockSize` 与相机 `ZoomScale`。
  战舰身长约 2-3 格，最大的舰体爆炸也只有舰身的六分之一，不会盖住舰体。
- 命中飞机不出特效：防空弹幕命中太频繁，飞机被击落时本来就有坠机爆炸动画。
- 小口径防空弹落水 / 落陆不生成特效：防空弹幕每秒可达数百次。
- 层级：只有命中爆炸绘制在舰船之上（命中点就在舰体表面）；水花、尘土与鱼雷水柱都在
  海面 / 地面，绘制在舰船之下（`Explosion.Kind.OverShips()`）。
- 落点在舰体内的"落水"不画水花：炮弹在命中判定前一 tick 寿命耗尽、或吊射越过瞄准点
  （瞄准点就是目标舰）时都会落到舰体上，这时泛白沫看着就像水花浮在舰上。
- 同一帧内落点间距小于 0.25 格的命中合并成一个特效：一轮齐射打在同一条船上时
  十几个相同特效会叠成一团大亮斑。
- 粒子使用**确定性散列**而不是全局随机数：命中特效不能挪动战斗随机序列，
  否则炮弹散布与暴击判定都会跟着变。
- 单帧最多生成 10 个、同时最多存在 200 个。

## 尾流、爆炸和单位消亡

`updateObjectTrails()` 更新并生成尾流：

- 先更新已有尾流并删除生命周期结束的尾流。
- 战舰通过 `ship.GenTrails()` 生成尾流。
- 非炸弹弹药通过 `bt.GenTrails()` 生成尾流。
- 消亡中的飞机如果仍有速度，会在尾部生成火焰和黑烟尾流。

`updateExplosions()` 更新局部爆炸效果，并清理已经结束的爆炸。

`updateMissionShips()` 处理战舰消亡：

- 当战舰 `CurHP <= 0` 时，从 `Arena.Ships` 移入 `Arena.DestroyedShips`。
- 进入消亡队列时，把 `CurHP` 设置为 `textureImg.MaxShipExplodeState`，复用为爆炸动画状态。
- 相机内最多播放 2 次战舰爆炸音效。
- 消亡中的战舰每帧 `CurHP -= 0.5`。
- 速度每帧减少 `MaxSpeed / 30`，直到 0。
- `CurHP <= 0` 后从消亡队列移除。

`updateMissionPlanes()` 处理飞机消亡：

- 当飞机 `CurHP <= 0` 时，从 `Arena.Planes` 移入 `Arena.DestroyedPlanes`。
- 进入消亡队列时，把 `CurHP` 设置为 `textureImg.MaxPlaneExplodeState`。
- 使用 `RemainRange = unit.RandFloat64() - 0.5` 临时保存坠落旋转偏转（无头模拟可注入 seeded RNG）。
- 消亡中的飞机每帧 `CurHP -= 1`。
- 速度每帧减少 `MaxSpeed / 60`，直到 0。
- 如果仍有速度，会按当前旋转保持惯性前进，并限制在地图边界内。
- `CurHP <= 0` 后从消亡队列移除。

## 任务状态切换

`updateMissionStatus()` 在每个渲染帧末尾执行一次，用于处理模式快捷键和状态切换；它不能跟着模拟拍多次执行。单拍内的胜负结算由 `updateMissionStatusAfterSimulationTick()` 负责：快档每帧两拍时每拍都要判断；慢档某帧没有模拟拍时，仍然要由帧级的 `updateMissionStatus()` 消费一次 `IsKeyJustPressed`，否则 Esc/M/B/终端入口会漏按，快档则会把 M/B 等开关触发两次。

胜负判断由内部函数 `calcNextStatusByShips` 完成：

- 只要还有 `DestroyedShips`，任务继续，避免沉没动画未结束就立刻胜负结算。
- 当前玩家没有任何存活舰船时，任务失败。
- 敌方没有任何存活舰船时，任务成功。
- 其他情况保持当前状态。

各状态下的输入：

- `MissionRunning`
  - Esc：进入暂停。
  - 同时做胜负判断。
- `MissionPaused`
  - Debug 模式下：Q 直接失败退出，Esc 直接恢复。
  - 普通模式下：Q、Esc、鼠标点击暂停面板按钮会交给 `state.ApplyPauseInput` 处理确认流程。
- `MissionInMap`
  - Esc：回到运行态。
  - 同时做胜负判断。
- `MissionInTerminal`
  - Esc：回到运行态。
  - 不继续处理后续快捷键。
- `MissionInBuilding`
  - Esc：回到运行态。
- 其他未知状态
  - 重置为 `MissionRunning`。

通用快捷键在上述状态处理后执行：

- M：在全屏地图和运行态之间切换。
- B：在建筑/增援点查看模式和运行态之间切换。
- LeftCtrl + LeftShift + `：进入终端，播放作弊音效，并退出编组模式。

## 当前实现特征

- `Update` 是严格的阶段式流程，阶段顺序会影响同一帧的结果。
- 玩家和电脑输入都先转成 `instruction`，再统一执行。
- 多数目标选择使用随机候选，而不是威胁评估或最优目标选择。
- 命中和消亡动画都在 manager 中集中结算，底层对象主要提供移动、开火、受伤、尾流等局部行为。
- 部分字段被复用于动画状态，例如消亡单位的 `CurHP` 和坠落飞机的 `RemainRange`。
- 医疗船使用真实时间间隔，和基于帧推进的战斗、尾流、爆炸不同。
- 电脑玩家资金暂不严格受经济系统限制。
