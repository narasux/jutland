package manager

import (
	"log"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/audio"
	audioPlayer "github.com/narasux/jutland/pkg/audio/player"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/action"
	"github.com/narasux/jutland/pkg/mission/controller"
	"github.com/narasux/jutland/pkg/mission/controller/computer"
	"github.com/narasux/jutland/pkg/mission/controller/human"
	"github.com/narasux/jutland/pkg/mission/drawer"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/hacker"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/observer"
	"github.com/narasux/jutland/pkg/mission/sidebar"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/targeting"
	"github.com/narasux/jutland/pkg/mission/tutorial"
	"github.com/narasux/jutland/pkg/mission/unitpanel"
	audioRes "github.com/narasux/jutland/pkg/resources/audio"
	mapBlockImg "github.com/narasux/jutland/pkg/resources/images/mapblock"
	"github.com/narasux/jutland/pkg/utils/magnify"
)

const (
	mapBlockPrewarmMargin     = 2
	mapBlockPrewarmIdleBudget = 4
	mapBlockPrewarmZoomBudget = 24
	mapBlockPrewarmZoomTicks  = 45
	// mapBlockPrewarmPixelBudget 每拍预热贴图的像素面积上限（RGBA 约 4 MiB）。
	// 张数预算限制低倍档；这个预算限制 zoom=8/16 这类单张很大的纹理，避免单拍集中上传。
	mapBlockPrewarmPixelBudget = 1 << 20
	// mapBlockPrewarmTimeSlice 每拍预热的时间片上限；预算张数仍是硬上限，
	// 纹理创建变慢时靠时间片兜底，不让单帧开销失控。
	mapBlockPrewarmTimeSlice = 3 * time.Millisecond
	wheelZoomCooldownTicks   = 8
	// reportWheelRowsPerUnit 是一个标准滚轮刻度在战报列表里滚动的行数。
	reportWheelRowsPerUnit = 3
	// reportWheelMaxRowsPerEvent 限制单次滚轮事件的最大行数，避免触控板惯性一下跳太远。
	reportWheelMaxRowsPerEvent = 6
)

// PrewarmProfile 是一次分帧地图预热调用的诊断快照，供 jutland-profile 归因。
type PrewarmProfile struct {
	Ran          bool
	Zoom         int
	Burst        bool
	CurrentReady bool
	Duration     time.Duration
	Processed    int
	QueueLen     int
}

// MissionManager 任务管理器
type MissionManager struct {
	state              *state.MissionState
	tutorial           *tutorial.Controller
	tutorialStep       int
	tutorialSuccess    int
	drawer             *drawer.Drawer
	sidebar            *sidebar.Panel
	terminal           *hacker.Terminal
	instructionSet     *InstructionSet
	playerAlphaHandler controller.InputHandler
	playerBetaHandler  controller.InputHandler
	// playerAlphaAuto 玩家侧托管处理器；nil 表示当前未托管。
	playerAlphaAuto           controller.InputHandler
	weaponFirePlayer          *audioPlayer.WeaponFire
	pinchWheelAccum           float64
	wheelZoomCooldown         int
	reportWheelAccum          float64
	mapBlockPrewarmZoom       int
	mapBlockPrewarmBurstTicks int
	mapBlockPrewarmFocusX     int
	mapBlockPrewarmFocusY     int
	mapBlockPrewarmFocusW     int
	mapBlockPrewarmFocusH     int
	mapBlockPrewarmSettled    bool
	// prewarmProfileEnabled 打开后每拍记录地图预热耗时/任务数；默认关闭，供 jutland-profile 归因。
	prewarmProfileEnabled bool
	prewarmProfile        PrewarmProfile
	combatBuckets         combatIndex
	// antiTorpedoCandidates 本拍仍在航行的鱼雷，逐舰择敌时复用，避免扫描全部弹药。
	antiTorpedoCandidates []*objBullet.Bullet
	// antiTorpedoTarget 逐舰复用的鱼雷目标包装，避免每帧每舰堆分配。
	antiTorpedoTarget objUnit.TorpedoTarget
	// antiMissileCandidates 本拍仍在航行的敌方对舰/对地导弹，逐舰/逐机择敌时复用；不含空对空导弹。
	antiMissileCandidates []*objBullet.Bullet
	// antiMissileScratch / antiMissileSelected 逐次构建反导目标列表的复用缓冲区。
	antiMissileScratch  []antiMissileThreat
	antiMissileSelected []antiMissileThreat
	// antiMissileTargetPool / antiMissileHurtable 复用导弹目标包装，避免热路径堆分配。
	antiMissileTargetPool []objUnit.MissileTarget
	antiMissileHurtable   []objUnit.Hurtable
	// missileIncomingDamage 每枚来袭导弹已经吃到的在飞拦截期望伤害，用于降频转火。
	missileIncomingDamage map[*objBullet.Bullet]float64
	// missileCandidates / missileTargets 逐舰复用的导弹择敌缓存，避免每舰每拍分配。
	missileCandidates []missilePlaneCandidate
	missileTargets    []objUnit.Hurtable
	// antiSubmarineWeaponReservations 每艘潜艇已被多少发在飞反潜武器（导弹/鱼雷）盯上；
	// 逐拍重建，封顶后不会在第一发命中前把 4~5 发导弹连续砸向同一艘潜艇。
	antiSubmarineWeaponReservations map[string]int
	// antiShipCandidates / antiShipTargets 逐舰复用的反舰导弹择敌缓存。
	antiShipCandidates []missileShipCandidate
	antiShipTargets    []objUnit.Hurtable
	// stationaryShipFadeFrames 本拍停船舰只的尾流淡出帧数，按舰 UID 复用，
	// 避免每拍按舰队规模重新分配一张 map。
	stationaryShipFadeFrames map[string]float64
	// attackerLoads 本拍每架飞机对各目标的已分配载弹量与基地占用，逐拍清空复用。
	attackerLoads map[string]targetLoad
	// effectSeq 命中特效的确定性种子来源：不用全局随机数，避免影响战斗随机序列
	effectSeq uint32
	// combatObserver 可选的只读战斗事件接收器；默认 nil，游戏路径不产生额外分配。
	combatObserver observer.Observer
	// headless 跳过输入/相机/音频；由 SetSimulationOptions 开启。
	headless     bool
	skipCommands bool

	simTick int64
	// simAccumulator 是速度预算的小数余量；速度只决定每渲染帧推进多少模拟拍，
	// 不改变单拍内的物理与计时，慢/标准/快因此共用同一套模拟步长。
	simAccumulator           float64
	renderInterp             renderInterpolationState
	targetingPlan            targeting.Plan
	targetingResults         chan targeting.Plan
	targetingBusy            bool
	targetingDirty           bool
	syncTargeting            bool
	targetingLastRequestTick int64
	targetingCursors         map[string]map[object.Type]int
	takeoffTypeCursors       map[string]int
	// heloAgents 是反潜直升机的自动警戒状态；key 为飞机 UID。
	// 该状态只存在于局内，不写回飞机模板，也不改变固定翼编制。
	heloAgents map[string]*heloAgent
	// heloSlots 为每艘航母分配连续的反潜直升机槽位编号，用于映射巡逻分区。
	heloSlots map[string]int
}

// New 创建任务管理器，playerSide 为玩家在任务配置中选择的阵营。
func New(mission string, playerSide faction.Side) *MissionManager {
	magnify.Init()
	// 模拟决策不能依赖后台线程的墙钟完成时机：正式游戏的寻路与目标规划都在
	// 模拟拍内同步完成。快档每帧推进两拍时，计算量随之翻倍，这是速度档的正常成本。
	instr.SetSyncPathSearch(true)
	manager := &MissionManager{
		state:          state.NewMissionState(mission, playerSide),
		drawer:         drawer.NewDrawer(mission),
		sidebar:        sidebar.New(mission),
		terminal:       hacker.NewTerminal(),
		instructionSet: NewInstructionSet(),
		// 目前用户一只能是人类，用户二是电脑 TODO 支持多人远程联机
		playerAlphaHandler:              human.NewHandler(faction.HumanAlpha),
		playerBetaHandler:               computer.NewHandler(faction.ComputerAlpha),
		weaponFirePlayer:                audioPlayer.NewWeaponFire(),
		targetingResults:                make(chan targeting.Plan, 1),
		targetingDirty:                  true,
		syncTargeting:                   true,
		targetingCursors:                map[string]map[object.Type]int{},
		takeoffTypeCursors:              map[string]int{},
		heloAgents:                      map[string]*heloAgent{},
		heloSlots:                       map[string]int{},
		antiSubmarineWeaponReservations: map[string]int{},
	}
	if manager.state.Core.MissionMD.Category == metadata.MissionCategoryTutorial {
		ctrl, err := tutorial.New(mission, manager.state)
		if err != nil {
			log.Fatal("failed to create tutorial controller: ", err)
		}
		manager.tutorial = ctrl
		manager.tutorialStep = ctrl.StepIndex()
		manager.tutorialSuccess = ctrl.SuccessSerial()
	}
	return manager
}

// Resize 将 Ebiten 的真实逻辑屏幕尺寸同步到任务布局，并刷新相机视野范围。
func (m *MissionManager) Resize(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	if m.terminal != nil {
		m.terminal.Resize(height)
	}
	if m.state.View.Layout.Width == width && m.state.View.Layout.Height == height {
		return
	}
	m.state.View.Layout.Width = width
	m.state.View.Layout.Height = height
	m.state.RefreshCameraSize()
}

// Draw 绘制任务图像
func (m *MissionManager) Draw(screen *ebiten.Image) {
	defer m.renderInterp.end()
	m.renderInterp.begin(m.state)
	m.drawer.Draw(screen, m.state, m.terminal)
	m.sidebar.Draw(screen, m.state)
	if m.tutorial != nil {
		m.drawer.DrawTutorial(screen, m.state, m.tutorial.View(m.state))
	}
}

// DrawPreview 绘制开始任务前的战场预览，不激活任务侧栏。
func (m *MissionManager) DrawPreview(screen *ebiten.Image) {
	m.drawer.Draw(screen, m.state, m.terminal)
}

// ConsumeOpenSettingsRequest 返回并清除侧栏发出的打开游戏设置请求。
func (m *MissionManager) ConsumeOpenSettingsRequest() bool {
	if m.state == nil || !m.state.UI.OpenSettingsRequested {
		return false
	}
	m.state.UI.OpenSettingsRequested = false
	return true
}

// SyncDisplayOptions 把设置页里的显示类开关与战争迷雾同步到暂停中的任务状态。
// 常显战舰状态、伤害数字与命中特效只影响绘制；迷雾会重建或释放视野图。
// 关闭设置页返回战斗后这些设置都应立即生效。
func (m *MissionManager) SyncDisplayOptions() {
	if m.state == nil {
		return
	}
	m.state.SyncDisplayOptions()
}

// playTutorialStepSound 在步骤锁存完成时播放确认音，普通翻页仍使用按钮点击音。
func (m *MissionManager) playTutorialStepSound() {
	if m.tutorial == nil {
		return
	}
	success := m.tutorial.SuccessSerial()
	if success != m.tutorialSuccess {
		m.tutorialSuccess = success
		audio.PlayAudioToEnd(audioRes.NewMissionLoaded())
		return
	}
	step := m.tutorial.StepIndex()
	if step == m.tutorialStep {
		return
	}
	m.tutorialStep = step
	if m.tutorial.Finished() {
		return
	}
	audio.PlayAudioToEnd(audioRes.NewMenuButtonClick())
}

// TutorialExitRequested 教学是否已请求离开当前任务回到教学列表。
func (m *MissionManager) TutorialExitRequested() bool {
	return m.tutorial != nil && m.tutorial.ExitRequested()
}

// TutorialExitKind 教学结束方式；普通任务或未结束时返回 tutorial.ExitNone。
func (m *MissionManager) TutorialExitKind() tutorial.ExitKind {
	if m.tutorial == nil {
		return tutorial.ExitNone
	}
	return m.tutorial.ExitKind()
}

// TutorialActive 当前任务是否为教学任务。
func (m *MissionManager) TutorialActive() bool {
	return m.tutorial != nil
}

// TutorialCompleted 教学是否以“正常完成”结束（进入下一关也视为完成）。
func (m *MissionManager) TutorialCompleted() bool {
	if m.tutorial == nil {
		return false
	}
	kind := m.tutorial.ExitKind()
	return kind == tutorial.ExitCompleted || kind == tutorial.ExitNext
}

// TutorialNextRequested 教学是否已请求直接进入下一关。
func (m *MissionManager) TutorialNextRequested() bool {
	return m.tutorial != nil && m.tutorial.ExitKind() == tutorial.ExitNext
}

// TutorialNextMission 返回当前教学完成后应进入的下一关；没有下一关时为空。
func (m *MissionManager) TutorialNextMission() string {
	if m.tutorial == nil {
		return ""
	}
	return m.tutorial.NextMission()
}

// TutorialRestartRequested 教学是否请求重玩当前章节。
func (m *MissionManager) TutorialRestartRequested() bool {
	return m.tutorial != nil && m.tutorial.RestartRequested()
}

// BattleReportLayout 返回当前屏幕尺寸下的战报面板布局。
// pkg/game 与绘制层共用这份布局，保证按钮命中区域和画面一致。
func (m *MissionManager) BattleReportLayout(withButtons bool) state.BattleReportLayout {
	return state.CalcBattleReportLayout(
		m.state.View.Layout.Width,
		m.state.View.Layout.Height,
		withButtons,
	)
}

// DrawBattleReport 绘制结算 / 暂停实时战报。
func (m *MissionManager) DrawBattleReport(screen *ebiten.Image, final bool) {
	m.drawer.DrawBattleReport(screen, m.state, m.BattleReportLayout(final), final)
}

// BattleReportPage 返回战报当前页。
func (m *MissionManager) BattleReportPage() state.BattleReportPage {
	return m.state.UI.BattleReportPage
}

// openBattleReport 打开实时战报，并复位页签、滚动与筛选状态。
func (m *MissionManager) openBattleReport() {
	if m == nil || m.state == nil {
		return
	}
	m.state.UI.PauseStats = true
	m.state.UI.BattleReportPage = state.BattleReportPageOverview
	m.state.UI.BattleReportEventScroll = 0
	m.state.UI.BattleReportEventFilter = state.BattleReportEventFilterAll
	m.state.UI.BattleReportDetailScroll = [2]int{}
	m.state.UI.BattleReportTrendMode = state.BattleReportTrendModeCurrent
	m.state.UI.BattleReportScrollDrag = state.BattleReportScrollDragNone
	m.state.UI.BattleReportScrollDragOffset = 0
	m.reportWheelAccum = 0
}

// CycleBattleReportPage 循环切换战报页签；普通 Tab 向下一页，Shift+Tab 向上一页。
func (m *MissionManager) CycleBattleReportPage(step int) {
	if m == nil || m.state == nil {
		return
	}
	m.SetBattleReportPage(m.state.UI.BattleReportPage.Cycle(step))
}

// SetBattleReportPage 切换到指定战报页。
func (m *MissionManager) SetBattleReportPage(page state.BattleReportPage) {
	if !page.Valid() {
		return
	}
	if page != m.state.UI.BattleReportPage {
		m.state.UI.BattleReportEventScroll = 0
		m.state.UI.BattleReportDetailScroll = [2]int{}
		m.state.UI.BattleReportScrollDrag = state.BattleReportScrollDragNone
		m.state.UI.BattleReportScrollDragOffset = 0
		m.reportWheelAccum = 0
	}
	m.state.UI.BattleReportPage = page
}

// finalizeBattleStats 在任务进入胜败状态后收尾本局统计。
// 必须在 Game 切换模式前完成，保证结算页读到最终值。
func (m *MissionManager) finalizeBattleStats() {
	status := m.state.Core.MissionStatus
	if status != state.MissionSuccess && status != state.MissionFailed {
		return
	}
	if m.state.Stats.Finalized {
		return
	}
	reason := state.BattleEndVictory
	if status == state.MissionFailed {
		reason = state.BattleEndDefeat
		if m.state.Core.ConfirmQuitMission {
			reason = state.BattleEndAborted
		}
	}
	m.state.FinalizeBattleStats(reason)
	m.state.UI.BattleReportPage = state.BattleReportPageOverview
	m.state.UI.BattleReportEventScroll = 0
	m.state.UI.BattleReportEventFilter = state.BattleReportEventFilterAll
	m.state.UI.BattleReportDetailScroll = [2]int{}
	m.state.UI.BattleReportTrendMode = state.BattleReportTrendModeCurrent
	m.state.UI.BattleReportScrollDrag = state.BattleReportScrollDragNone
	m.state.UI.BattleReportScrollDragOffset = 0
	m.reportWheelAccum = 0
}

// EnablePrewarmProfile 开启地图预热诊断采样；默认关闭，避免生产热路径额外计时。
func (m *MissionManager) EnablePrewarmProfile() {
	m.prewarmProfileEnabled = true
}

// LastPrewarmProfile 返回最近一次 updateMapBlockPrewarm 的诊断快照。
func (m *MissionManager) LastPrewarmProfile() PrewarmProfile {
	return m.prewarmProfile
}

// WarmupMapBlocks 分帧预热地图块缓存，并报告当前视野是否已经就绪。
func (m *MissionManager) WarmupMapBlocks() bool {
	return m.updateMapBlockPrewarm()
}

// Update 更新一帧任务状态
func (m *MissionManager) Update() (state.MissionStatus, error) {
	defer m.playTutorialStepSound()
	// 只在完整模拟帧结束后重新开启慢档插值；教学卡片冻结等提前返回保持当前状态绘制。
	m.renderInterp.active = false
	if m.prewarmProfileEnabled {
		m.prewarmProfile.Ran = false
	}
	if m.tutorial != nil && m.tutorial.HandleInput(m.state) {
		// 信息卡 / 卡片按钮这一帧独占输入，战场保持冻结；声呐覆盖层仍跟随 V，
		// 让玩家在完成卡或教学卡上继续查看范围，而不是松手前就被清掉。
		m.state.UI.ShowSonarRanges = ebiten.IsKeyPressed(ebiten.KeyV)
		m.state.UI.UIConsumesCursor = false
		return m.state.Core.MissionStatus, nil
	}
	status := m.state.Core.MissionStatus
	// 声呐覆盖轮廓是按住 V 的临时覆盖层：默认不画，松开或离开运行状态立即隐藏。
	m.state.UI.ShowSonarRanges = status == state.MissionRunning &&
		ebiten.IsKeyPressed(ebiten.KeyV)
	if status == state.MissionRunning {
		actions := m.sidebar.Update(m.state)
		m.state.UI.UIConsumesCursor = m.sidebar.ConsumesCursor(m.state)
		m.handleUnitPanelActions(actions)
	} else {
		m.state.UI.UIConsumesCursor = false
	}

	switch status {
	case state.MissionRunning:
		if !m.state.UI.UIConsumesCursor {
			m.updateRallyLineClick()
			m.updateRallyPointRightClick()
			m.updateAirfieldSelection()
		}
		m.updateGameOptions(m.state.UI.UIConsumesCursor)
	case state.MissionInTerminal:
		m.updateTerminal()
	case state.MissionPaused:
		// 实时战报是整屏 UI：滚轮交给列表，不能再缩放或边缘移动背后的战场。
		reportOpen := m.state.UI.PauseStats
		m.updateGameOptions(reportOpen)
		if !reportOpen {
			m.updateCameraPosition()
		}
	}

	if missionStatusRunsSimulation(status) {
		// 玩家输入每个渲染帧采样一次；AI 与战斗模拟按固定步长逐拍推进。
		// 速度倍率只决定本帧推进几拍，因此慢/标准/快共享同一套模拟逻辑与随机序列。
		if !m.skipCommands {
			m.updateHumanInstructions()
		}
		ticks := m.consumeSimulationTicks()
		if ticks == 0 {
			// 慢档会出现本帧不推进模拟的情况；相机、预热和选择仍需按渲染帧更新。
			beforeSupport, beforeCombat := m.framePresentationHooks(status)
			beforeSupport()
			beforeCombat()
		}
		for i := 0; i < ticks; i++ {
			var beforeSupport, beforeCombat func()
			if i == 0 {
				beforeSupport, beforeCombat = m.framePresentationHooks(status)
			}
			m.advanceSimulationTick(beforeSupport, beforeCombat)
			if !missionStatusRunsSimulation(m.state.Core.MissionStatus) {
				break
			}
		}
		// 慢档可能出现本帧 0 拍；模式快捷键（Esc/M/B/终端）只在渲染帧内为 JustPressed，
		// 必须在整帧模拟结束后统一处理一次，既不能漏掉 0 拍帧，也不能在快档处理两遍。
		if missionStatusRunsSimulation(m.state.Core.MissionStatus) {
			m.updateMissionStatus()
		}
	} else {
		m.updateMissionStatus()
		m.finalizeBattleStats()
	}
	if m.tutorial != nil {
		m.tutorial.Observe(m.state)
	}
	m.updateRenderInterpolation()

	return m.state.Core.MissionStatus, nil
}

// framePresentationHooks 返回本渲染帧只执行一次的相机、预热和选择更新。
// 这些逻辑不参与战斗模拟，不能随快档的多拍重复执行；标准档仍在第一拍
// 的指令执行与支援阶段之间调用，保持原有帧内顺序。
func (m *MissionManager) framePresentationHooks(status state.MissionStatus) (beforeSupport, beforeCombat func()) {
	beforeSupport = func() {
		switch status {
		case state.MissionRunning:
			// 是否响应鼠标边缘滚动由 getNextCameraPosInGameMode 内部判断；
			// 这里必须每帧调用，否则鼠标停在 UI 面板上时进行中的相机定位会卡住。
			m.updateCameraPosition()
		case state.MissionInMap:
			m.updateCameraPosition()
		case state.MissionInBuilding:
			m.updateReinforcePoints()
		}
	}
	beforeCombat = func() {
		m.updateMapBlockPrewarm()
		if status == state.MissionRunning {
			// 编组键是键盘输入：光标停在侧栏 / 单位面板上时也要能切换编队。
			m.updateShipSelectionForTick(action.GetGroupIDByPressedKey())
			m.updateShipGroups()
		}
	}
	return beforeSupport, beforeCombat
}

// simulationSpeed 返回当前全局速度倍率；未加载或非法值按标准档处理。
func (m *MissionManager) simulationSpeed() float64 {
	if config.G == nil || config.G.SpeedMultiplier <= 0 {
		return config.SpeedStandardMultiplier
	}
	return config.G.SpeedMultiplier
}

// consumeSimulationTicks 把本渲染帧的速度预算换算成整拍模拟次数。
// 先做帧级累加再取整，慢档（0.5）每两帧推进一拍，标准档每帧一拍，
// 快档每帧两拍；单拍模拟步长始终保持 1/60 游戏秒，不随档位改变。
func (m *MissionManager) consumeSimulationTicks() int {
	m.simAccumulator += m.simulationSpeed()
	// 0.5/1/2 都是二进制可精确表示的值，这里加极小容差只是防止多次累减后的
	// 浮点尾数把恰好 1.0 的预算算成 0。
	ticks := int(math.Floor(m.simAccumulator + 1e-9))
	if ticks <= 0 {
		return 0
	}
	m.simAccumulator -= float64(ticks)
	return ticks
}

// handleUnitPanelActions 将 UI 动作转换为相机操作或游戏指令。
func (m *MissionManager) handleUnitPanelActions(actions []unitpanel.Action) {
	for _, action := range actions {
		// AI 托管期间玩家只观察：保留聚焦和相机，其余控制类动作全部忽略。
		if m.state.Core.PlayerAIControl {
			switch action.Kind {
			case unitpanel.ActionFocusShip, unitpanel.ActionCenterTarget:
			default:
				continue
			}
		}
		switch action.Kind {
		case unitpanel.ActionFocusShip:
			if ship := m.state.Arena.Ships[action.FocusUid]; ship != nil {
				m.state.Interaction.FocusedShipUid = ship.Uid
			}
		case unitpanel.ActionCenterTarget:
			if target := m.state.Arena.Ships[action.TargetUid]; target != nil {
				m.centerCameraOn(target.CurPos)
			}
		case unitpanel.ActionToggleWeapon:
			for _, shipUid := range action.ShipUids {
				if action.Enable {
					m.instructionSet.Add(instr.NewEnableWeapon(shipUid, action.WeaponType))
				} else {
					m.instructionSet.Add(instr.NewDisableWeapon(shipUid, action.WeaponType))
				}
			}
		case unitpanel.ActionToggleAircraft:
			for _, shipUid := range action.ShipUids {
				if action.Enable {
					m.instructionSet.Add(instr.NewEnableAircraft(shipUid))
				} else {
					m.instructionSet.Add(instr.NewDisableAircraft(shipUid))
				}
			}
		case unitpanel.ActionToggleDive:
			for _, shipUid := range action.ShipUids {
				if instruction := diveToggleInstruction(m.state, shipUid); instruction != nil {
					m.instructionSet.Add(instruction)
				}
			}
		case unitpanel.ActionToggleAirfield:
			if af := m.state.Arena.Airfields[action.AirfieldUid]; af != nil {
				af.Disabled = !af.Disabled
				af.Aircraft.Disable = af.Disabled
			}
		case unitpanel.ActionSetProducing:
			if af := m.state.Arena.Airfields[action.AirfieldUid]; af != nil {
				af.CurProducing = action.PlaneName
			}
		}
	}
}

// missionStatusRunsSimulation 判断当前任务状态是否需要继续推进战斗模拟
func missionStatusRunsSimulation(status state.MissionStatus) bool {
	switch status {
	case state.MissionRunning, state.MissionInMap, state.MissionInBuilding:
		return true
	default:
		return false
	}
}

// updateCommandPhase 更新玩家和电脑指令并执行已就绪指令
func (m *MissionManager) updateCommandPhase() {
	m.updateInstructions()
	m.updateFriendlyFollowCaps()
	m.executeInstructions()
}

// updateSupportPhase 更新标识、建筑和辅助单位效果
func (m *MissionManager) updateSupportPhase() {
	m.updateGameMarks()
	m.updateBuildings()
	m.updateHospitalShipHealing()
}

// updateMapBlockPrewarm 分帧预热相机附近场景地图块的缩放缓存，返回当前缩放是否就绪。
// 相机平移不重置队列：平移只是补充新视野的任务，已有排队任务（含相邻档位）
// 继续消化；只有缩放档位真正变化时才丢弃其他档位的任务并触发一轮爆发。
func (m *MissionManager) updateMapBlockPrewarm() (ready bool) {
	camera := m.state.View.Camera
	zoom := state.NormalizeZoom(m.state.UI.GameOpts.Zoom)
	processed := 0
	burst := false
	if m.prewarmProfileEnabled {
		started := time.Now()
		defer func() {
			m.prewarmProfile = PrewarmProfile{
				Ran: true, Zoom: zoom, Burst: burst, CurrentReady: ready,
				Duration: time.Since(started), Processed: processed,
				QueueLen: mapBlockImg.SceneBlockCache.PrewarmQueueLen(),
			}
		}()
	}
	zoomChanged := m.mapBlockPrewarmZoom != zoom
	focusChanged := zoomChanged ||
		m.mapBlockPrewarmFocusX != camera.Pos.MX ||
		m.mapBlockPrewarmFocusY != camera.Pos.MY ||
		m.mapBlockPrewarmFocusW != camera.Width ||
		m.mapBlockPrewarmFocusH != camera.Height
	if zoomChanged {
		mapBlockImg.SceneBlockCache.ResetPrewarmQueue(zoom)
	}
	if focusChanged {
		m.mapBlockPrewarmFocusX = camera.Pos.MX
		m.mapBlockPrewarmFocusY = camera.Pos.MY
		m.mapBlockPrewarmFocusW = camera.Width
		m.mapBlockPrewarmFocusH = camera.Height
		if zoomChanged {
			m.mapBlockPrewarmZoom = zoom
			m.mapBlockPrewarmBurstTicks = mapBlockPrewarmZoomTicks
		}
		m.mapBlockPrewarmSettled = false
	} else if m.mapBlockPrewarmSettled {
		return true
	}

	budget := mapBlockPrewarmIdleBudget
	if m.mapBlockPrewarmBurstTicks > 0 {
		budget = mapBlockPrewarmZoomBudget
		burst = true
		m.mapBlockPrewarmBurstTicks--
	}

	mapBlockImg.SceneBlockCache.SchedulePrewarmAround(
		camera.Pos.MX, camera.Pos.MY,
		camera.Width, camera.Height,
		[]int{zoom},
		mapBlockPrewarmMargin,
	)
	prewarmStart := time.Now()
	processed, pixels := mapBlockImg.SceneBlockCache.StepPrewarm(
		budget, mapBlockPrewarmPixelBudget, mapBlockPrewarmTimeSlice,
	)
	if mapBlockImg.SceneBlockCache.HasMissingAround(
		camera.Pos.MX, camera.Pos.MY,
		camera.Width, camera.Height,
		zoom,
		mapBlockPrewarmMargin,
	) {
		m.mapBlockPrewarmSettled = false
		return false
	}

	remainingBudget := budget - processed
	remainingPixels := mapBlockPrewarmPixelBudget - pixels
	remainingTime := mapBlockPrewarmTimeSlice - time.Since(prewarmStart)
	if remainingBudget <= 0 || remainingPixels <= 0 || remainingTime <= 0 {
		// 当前视野已经齐，但这一拍的张数、像素或时间预算已用完，相邻缩放下一拍再排。
		return true
	}
	adjacentZooms := getAdjacentZooms(zoom)
	if len(adjacentZooms) == 0 {
		m.mapBlockPrewarmSettled = mapBlockImg.SceneBlockCache.PrewarmQueueLen() == 0
		return true
	}
	mapBlockImg.SceneBlockCache.SchedulePrewarmAround(
		camera.Pos.MX, camera.Pos.MY,
		camera.Width, camera.Height,
		adjacentZooms,
		mapBlockPrewarmMargin,
	)
	adjacentProcessed, _ := mapBlockImg.SceneBlockCache.StepPrewarm(
		remainingBudget, remainingPixels, remainingTime,
	)
	processed += adjacentProcessed
	m.mapBlockPrewarmSettled = mapBlockImg.SceneBlockCache.PrewarmQueueLen() == 0
	return true
}

// getAdjacentZooms 返回当前 zoom 的相邻档位，当前视野热好后再作为下一层预热目标。
func getAdjacentZooms(zoom int) []int {
	zoom = state.NormalizeZoom(zoom)
	for idx, availableZoom := range state.AvailableZooms {
		if availableZoom != zoom {
			continue
		}

		zooms := []int{}
		if idx > 0 {
			zooms = append(zooms, state.AvailableZooms[idx-1])
		}
		if idx+1 < len(state.AvailableZooms) {
			zooms = append(zooms, state.AvailableZooms[idx+1])
		}
		return zooms
	}
	return nil
}

func (m *MissionManager) rebuildCombatBuckets() {
	m.combatBuckets.rebuildOrdered(m.state.Arena.OrderedShips(), m.state.Arena.OrderedPlanes())
}

// updateCombatPhase 更新武器开火、弹药、尾流和单位消亡状态
func (m *MissionManager) updateCombatPhase() {
	m.updateShipDiveStates()
	// 撞击接触在移动之后、开火之前结算：本拍被撞沉的舰船不再开火。
	m.updateShipContacts()
	// 反潜直升机自动起飞、巡逻、攻击与回收；必须在声呐探测之前更新吊放状态。
	m.updateHelicopterASW()
	// 声呐探测独立于迷雾，必须在刷新视野之前跑。
	m.updateSubmarineDetection()
	m.updateVision()
	m.updateAutoScout()
	m.updateTargetPlanning()
	if !m.headless {
		m.weaponFirePlayer.Update()
	}
	m.updateAirfieldAlertLaunch()
	m.updateShipWeaponFire()
	m.updatePlaneAttackOrReturn()
	m.updatePlaneWeaponFire()
	m.updateObjectTrails()
	m.updateShotBullets()
	m.updateBoosters()
	m.updateShipAnimations()
	m.updateExplosions()
	m.updateMissionShips()
	m.updateMissionPlanes()
}
