package tutorial

import (
	"fmt"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// ExitKind 教学结束方式。
type ExitKind int

const (
	// ExitNone 仍在教学中。
	ExitNone ExitKind = iota
	// ExitCompleted 正常完成。
	ExitCompleted
	// ExitAborted 玩家主动退出。
	ExitAborted
	// ExitNext 正常完成本章后直接进入下一关。
	ExitNext
)

// Controller 单个教学任务的步骤状态机。
type Controller struct {
	script           *Script
	nextMission      string
	stepIndex        int
	finished         bool
	exit             ExitKind
	restartRequested bool
	stepStartedAt    time.Time
	// stepSatisfied 一旦在本步达成过完成条件就锁存；之后撤销操作也不再回退。
	stepSatisfied   bool
	stepSatisfiedAt time.Time
	// successSerial 每完成一个操作步骤递增一次，供管理层只在真正完成时播放成功音效。
	successSerial int
	// sonarHeldSince 声呐步骤里 V 开始按住的时刻；松开即清零。
	sonarHeldSince time.Time
	baseline       snapshot
}

const tutorialStuckHintDelay = 8 * time.Second

// tutorialSonarHoldTime 声呐步骤要求连续按住 V 的时长。
// 声呐范围只在按住时显示，若按下第一帧就判定完成，玩家还没看清范围就已翻页。
const tutorialSonarHoldTime = 1500 * time.Millisecond

// tutorialMinStepTime 操作步骤指令的最短展示时间。
// 它只决定何时展示完成反馈，不参与完成条件判定；否则玩家在最短展示时间内做完又撤销，
// 就会错过一次本应算数的操作。
const tutorialMinStepTime = 2500 * time.Millisecond

// tutorialSuccessHold 是“已完成”反馈留在卡片上的时长，让玩家看清完成原因后再翻页。
const tutorialSuccessHold = 900 * time.Millisecond

// View 绘制层需要的只读教学视图。
type View struct {
	Visible   bool
	Finished  bool
	HasNext   bool
	StepIndex int
	StepCount int
	Title     string
	Body      string
	StuckHint string
	Hint      Hint
	AllowSkip bool
	Mode      Mode
	Target    *objPos.MapPos
	// Succeeded 为 true 时正文已替换成本步完成结果，卡片不再显示跳过或操作提示。
	Succeeded bool
	// Observe 表示本步骤由系统自动演示，不要求玩家操作。
	Observe bool
}

type snapshot struct {
	// ships 是进入步骤时全部己方存活舰船的位置，供选中后移动/重新框选的步骤共用基线。
	ships      map[string]objPos.MapPos
	groups     map[string]object.GroupID
	diveStates map[string]objUnit.DiveState
	status     state.MissionStatus
	zoom       int
	camera     objPos.MapPos
	// scoutUIDs 进入步骤时已在场的手动侦察机（含仍在滑跑的），只用来判断“本步骤又派出了一架”。
	scoutUIDs map[string]struct{}
	// airfieldProduction 进入步骤时己方机场的制造机型，用于判定玩家切换了生产机型。
	airfieldProduction map[string]string
	// tick 进入步骤时的模拟帧号，战况日志只统计此后的命中。
	tick              int64
	reinforceOncoming int
	// reinforceRally 进入步骤时己方增援点的集结点，用于判断玩家是否重新设点。
	reinforceRally map[string]objPos.MapPos
}

// New 为教学任务创建控制器，并进入第一步。
func New(mission string, ms *state.MissionState) (*Controller, error) {
	script, ok := ScriptForMission(mission)
	if !ok {
		return nil, fmt.Errorf("tutorial script not found for mission %q", mission)
	}
	controller := &Controller{script: script, nextMission: nextTutorialMission(mission)}
	controller.enterStep(0, ms)
	return controller, nil
}

// ExitRequested 返回是否应离开教学并回到教学列表。
func (c *Controller) ExitRequested() bool {
	return c.exit != ExitNone
}

// ExitKind 返回结束方式；未结束时为 ExitNone。
func (c *Controller) ExitKind() ExitKind {
	return c.exit
}

// Abort 让教学立即以“玩家主动退出”结束。
func (c *Controller) Abort() {
	if c.exit == ExitNone {
		c.exit = ExitAborted
	}
}

// RestartRequested 返回是否请求重玩当前章节。
func (c *Controller) RestartRequested() bool {
	return c.restartRequested
}

// NextMission 返回完成后可进入的下一关；没有下一关时为空字符串。
func (c *Controller) NextMission() string {
	return c.nextMission
}

// StepIndex 返回当前步骤下标；完成时为步骤总数。
func (c *Controller) StepIndex() int {
	if c.finished {
		return len(c.script.Steps)
	}
	return c.stepIndex
}

// Finished 返回是否已走完所有步骤。
func (c *Controller) Finished() bool {
	return c.finished
}

// BlocksGameplay 当前帧是否需要独占输入并冻结战场。
func (c *Controller) BlocksGameplay() bool {
	if c.exit != ExitNone || c.finished {
		return true
	}
	step := c.currentStep()
	if step == nil {
		return true
	}
	return step.Mode == ModeInfo || step.Mode == ModeScripted
}

// CardHidden 返回教学卡是否被全屏界面盖住；此时教学层不能吞掉本该点给界面的输入。
func CardHidden(ms *state.MissionState) bool {
	if ms == nil {
		return true
	}
	if ms.Core.MissionStatus == state.MissionInTerminal {
		return true
	}
	return ms.Core.MissionStatus == state.MissionPaused && ms.UI.PauseStats
}

// HandleInput 处理教学卡上的输入；返回 true 表示这一帧不应再交给游戏逻辑。
func (c *Controller) HandleInput(ms *state.MissionState) bool {
	if c.exit != ExitNone {
		return true
	}
	if CardHidden(ms) {
		return false
	}
	view := c.View(ms)
	layout := CalcLayout(
		float64(ms.View.Layout.Width), float64(ms.View.Layout.Height), ms.UI.TutorialCardCollapsed,
		CardOptions{
			Body:     WrapBody(view.Body, float64(ms.View.Layout.Width)),
			Finished: view.Finished,
			HasNext:  view.HasNext,
			Context:  view.StuckHint,
		},
	)
	sx, sy := ebiten.CursorPosition()
	leftClick := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	rightClick := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
	nextPressed := inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeySpace)
	escPressed := inpututil.IsKeyJustPressed(ebiten.KeyEscape)

	// 收起 / 展开把手优先处理：它只改变卡片形态，不推进步骤。
	if leftClick && layout.Toggle.Contains(sx, sy) {
		ms.UI.TutorialCardCollapsed = !ms.UI.TutorialCardCollapsed
		return true
	}
	// 完成反馈期间不接受跳过/下一步，避免成功提示被玩家顺手点掉；只保留收起/展开和退出。
	if c.stepSatisfied && !c.finished {
		if ms.UI.TutorialCardCollapsed && leftClick && layout.Card.Contains(sx, sy) {
			ms.UI.TutorialCardCollapsed = false
			return true
		}
		if leftClick && layout.Exit.Contains(sx, sy) {
			c.exit = ExitAborted
			return true
		}
		if (leftClick || rightClick) && layout.Card.Contains(sx, sy) {
			return true
		}
		return false
	}
	if ms.UI.TutorialCardCollapsed {
		// 收起态只剩底部窄条：点它展开；回车/空格仍能推进信息卡与完成卡。
		if leftClick && layout.Card.Contains(sx, sy) {
			ms.UI.TutorialCardCollapsed = false
			return true
		}
		if c.finished {
			if nextPressed || escPressed {
				c.exit = ExitCompleted
			}
			return true
		}
		step := c.currentStep()
		if step == nil {
			c.exit = ExitAborted
			return true
		}
		if nextPressed && step.Mode != ModeGuided {
			c.advance(ms)
			return true
		}
		if step.Mode == ModeInfo && escPressed {
			c.exit = ExitAborted
			return true
		}
		// 信息卡仍冻结战场；操作步骤继续放行，玩家收起卡片后照常操作。
		return step.Mode == ModeInfo || step.Mode == ModeScripted
	}

	clickNext := leftClick && layout.Next.Contains(sx, sy)
	clickSkip := leftClick && layout.Skip.Contains(sx, sy)
	clickBack := leftClick && layout.Back.W > 0 && layout.Back.Contains(sx, sy)
	clickExit := leftClick && layout.Exit.Contains(sx, sy)

	if c.finished {
		if clickExit {
			// 已经走到完成卡，点右上角退出也视为完成本章。
			c.exit = ExitCompleted
			return true
		}
		if clickSkip {
			c.restartRequested = true
			return true
		}
		if clickNext {
			c.completeOrAdvance()
			return true
		}
		// 返回教学列表 / 退出 / Esc 仍走“完成并回到列表”。
		if clickBack || nextPressed || escPressed {
			c.exit = ExitCompleted
		}
		return true
	}

	step := c.currentStep()
	if step == nil {
		c.exit = ExitAborted
		return true
	}

	if clickExit || (step.Mode == ModeInfo && escPressed) {
		c.exit = ExitAborted
		return true
	}
	if clickSkip && step.AllowSkip {
		c.advance(ms)
		return true
	}

	switch step.Mode {
	case ModeInfo, ModeScripted:
		if clickNext || nextPressed {
			c.advance(ms)
		}
		return true
	case ModeFree:
		if clickNext || nextPressed {
			c.advance(ms)
			return true
		}
		return false
	case ModeGuided:
		// 卡片本身是 UI：点/右键在卡片范围内时不要让战场收到这次输入。
		if (leftClick || rightClick) && layout.Card.Contains(sx, sy) {
			return true
		}
		return false
	default:
		return false
	}
}

// Observe 在普通任务更新结束后比较状态：首次满足条件即锁存，展示完成反馈后再进入下一步。
func (c *Controller) Observe(ms *state.MissionState) {
	if c.exit != ExitNone || c.finished {
		return
	}
	step := c.currentStep()
	if step == nil || step.Mode != ModeGuided {
		return
	}
	if !c.stepSatisfied {
		if c.completionMet(step.Completion, ms) {
			c.stepSatisfied = true
			c.stepSatisfiedAt = time.Now()
			c.successSerial++
		}
		return
	}
	if time.Since(c.successShownAt()) < tutorialSuccessHold {
		return
	}
	c.advance(ms)
}

// successShownAt 返回完成反馈最早出现的时刻：既不能早于指令的最短展示时间，也不能早于达成时刻。
func (c *Controller) successShownAt() time.Time {
	shownAt := c.stepStartedAt.Add(tutorialMinStepTime)
	if c.stepSatisfiedAt.After(shownAt) {
		shownAt = c.stepSatisfiedAt
	}
	return shownAt
}

// successVisible 判断当前是否已经进入可见的完成反馈阶段。
func (c *Controller) successVisible() bool {
	return c.stepSatisfied && !time.Now().Before(c.successShownAt())
}

// SuccessSerial 返回本控制器累计锁存的步骤完成次数，首步进入时为 0。
func (c *Controller) SuccessSerial() int {
	return c.successSerial
}

// View 按当前任务状态返回教学卡片的只读展示数据。
func (c *Controller) View(ms *state.MissionState) View {
	if c.exit != ExitNone {
		return View{}
	}
	if c.finished {
		bodyID := i18n.MsgTutorialCompletedBody
		if c.nextMission == "" {
			bodyID = i18n.MsgTutorialCompletedBodyLast
		}
		completedBody := i18n.Format(bodyID, map[string]any{"Steps": len(c.script.Steps)})
		return View{
			Visible:   true,
			Finished:  true,
			HasNext:   c.nextMission != "",
			StepIndex: len(c.script.Steps),
			StepCount: len(c.script.Steps),
			Title:     i18n.Text(i18n.MsgTutorialCompleted),
			Body:      completedBody,
			Mode:      ModeInfo,
			Succeeded: true,
		}
	}
	step := c.currentStep()
	if step == nil {
		return View{}
	}
	if c.successVisible() {
		doneID := i18n.MsgTutorialStepDone
		if step.Observe {
			doneID = i18n.MsgTutorialObserveDone
		}
		return View{
			Visible:   true,
			StepIndex: c.stepIndex + 1,
			StepCount: len(c.script.Steps),
			Title:     step.Title.Value(),
			Body: i18n.Format(doneID, map[string]any{
				"Title": step.Title.Value(),
			}),
			Mode:      step.Mode,
			Observe:   step.Observe,
			Succeeded: true,
		}
	}
	stuckHint := ""
	if step.Mode == ModeGuided && ms != nil && !c.stepStartedAt.IsZero() &&
		time.Since(c.stepStartedAt) >= tutorialStuckHintDelay {
		stuckHint = c.stuckHint(step, ms)
	}
	return View{
		Visible:   true,
		StepIndex: c.stepIndex + 1,
		StepCount: len(c.script.Steps),
		Title:     step.Title.Value(),
		Body:      step.Body.Value(),
		StuckHint: stuckHint,
		Hint:      step.Hint,
		AllowSkip: step.AllowSkip,
		Mode:      step.Mode,
		Target:    step.Target,
		Observe:   step.Observe,
	}
}

// stuckHint 根据当前状态指出这一步缺了什么；只有确实没有更具体原因时才回退到通用提示。
func (c *Controller) stuckHint(step *Step, ms *state.MissionState) string {
	if step.Observe {
		return i18n.Text(i18n.MsgTutorialHintObserve)
	}
	switch step.Completion.Kind {
	case CompletionShipMoved, CompletionGroupAssigned:
		if len(ms.Interaction.SelectedShips) == 0 {
			return i18n.Text(i18n.MsgTutorialHintSelectShips)
		}
	case CompletionGroupSelected:
		group := object.GroupID(step.Completion.Group)
		if step.Completion.Group == 0 {
			group = object.GroupID1
		}
		if !c.hasPlayerGroup(group, ms) {
			return i18n.Format(i18n.MsgTutorialHintCreateGroup, map[string]any{"Group": int(group)})
		}
		if len(ms.Interaction.SelectedShips) == 0 || ms.Interaction.SelectedGroupID != group {
			return i18n.Text(i18n.MsgTutorialHintSelectGroup)
		}
	case CompletionDiveState, CompletionSonarVisible:
		if !c.hasSelectedSubmarine(ms) {
			return i18n.Text(i18n.MsgTutorialHintSelectSub)
		}
	case CompletionScoutLaunched:
		if !c.hasSelectedScoutSource(step.Completion.Source, ms) {
			if step.Completion.Source == "battleship" {
				return i18n.Text(i18n.MsgTutorialHintSelectBB)
			}
			return i18n.Text(i18n.MsgTutorialHintSelectScout)
		}
	case CompletionAirfieldProduction:
		if ms.Interaction.SelectedAirfieldUid == "" {
			return i18n.Text(i18n.MsgTutorialHintSelectAir)
		}
	case CompletionReinforceRallySet:
		if ms.UI.ShowRallyLinePointUid == "" {
			return i18n.Text(i18n.MsgTutorialHintSelectRally)
		}
	case CompletionZoomAtMost:
		if state.NormalizeZoom(ms.UI.GameOpts.Zoom) > step.Completion.MaxZoom {
			return i18n.Text(i18n.MsgTutorialHintZoomOut)
		}
	}
	return i18n.Text(i18n.MsgTutorialStuckHint)
}

func (c *Controller) hasSelectedSubmarine(ms *state.MissionState) bool {
	for _, uid := range ms.Interaction.SelectedShips {
		ship := ms.Arena.Ships[uid]
		if ship != nil && ship.CurHP > 0 && ship.Type == objUnit.ShipTypeSubmarine {
			return true
		}
	}
	return false
}

func (c *Controller) hasPlayerGroup(group object.GroupID, ms *state.MissionState) bool {
	for _, ship := range ms.Arena.Ships {
		if ship != nil && ship.CurHP > 0 && ship.BelongPlayer == ms.Player.CurPlayer &&
			ship.GroupID == group {
			return true
		}
	}
	return false
}

// hasSelectedScoutSource 判断当前是否选中了能按 source 要求派出手动侦察机的舰船。
func (c *Controller) hasSelectedScoutSource(source string, ms *state.MissionState) bool {
	for _, uid := range ms.Interaction.SelectedShips {
		ship := ms.Arena.Ships[uid]
		if ship == nil || ship.CurHP <= 0 || !ship.Aircraft.CanManualScout() {
			continue
		}
		switch source {
		case "carrier":
			if ship.Type.IsCarrierLike() {
				return true
			}
		case "battleship":
			if ship.Type == objUnit.ShipTypeBattleShip {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// scoutSourceMatches 按来源筛选新起飞的侦察机；空 source 不限来源。
func scoutSourceMatches(plane *objUnit.Plane, source string, ms *state.MissionState) bool {
	if source == "" {
		return true
	}
	ship := ms.Arena.Ships[plane.BelongShip]
	if ship == nil {
		return false
	}
	switch source {
	case "carrier":
		return ship.Type.IsCarrierLike()
	case "battleship":
		return ship.Type == objUnit.ShipTypeBattleShip
	default:
		return false
	}
}

// completeOrAdvance 完成本章：有下一关时请求直接进入下一关，否则回到教学列表。
func (c *Controller) completeOrAdvance() {
	if c.nextMission != "" {
		c.exit = ExitNext
		return
	}
	c.exit = ExitCompleted
}

// nextTutorialMission 返回教学任务列表中紧跟在 mission 后面的章节；没有下一关时返回空串。
func nextTutorialMission(mission string) string {
	missions := metadata.AvailableMissions(metadata.MissionCategoryTutorial)
	for idx, name := range missions {
		if name == mission && idx+1 < len(missions) {
			return missions[idx+1]
		}
	}
	return ""
}

func (c *Controller) currentStep() *Step {
	if c.stepIndex < 0 || c.stepIndex >= len(c.script.Steps) {
		return nil
	}
	return &c.script.Steps[c.stepIndex]
}

func (c *Controller) advance(ms *state.MissionState) {
	if c.stepIndex+1 >= len(c.script.Steps) {
		c.finished = true
		// 完成后要回到完成卡的按钮交互，不能继续占用“本步完成反馈”状态。
		c.stepSatisfied = false
		c.stepSatisfiedAt = time.Time{}
		return
	}
	c.stepIndex++
	c.enterStep(c.stepIndex, ms)
}

func (c *Controller) enterStep(index int, ms *state.MissionState) {
	c.stepIndex = index
	c.stepStartedAt = time.Now()
	c.stepSatisfied = false
	c.stepSatisfiedAt = time.Time{}
	c.sonarHeldSince = time.Time{}
	if index < 0 || index >= len(c.script.Steps) {
		c.finished = true
		return
	}
	for _, setup := range c.script.Steps[index].Setup {
		applySetup(ms, setup)
	}
	c.baseline = capture(ms)
}

func applySetup(ms *state.MissionState, setup SetupAction) {
	switch setup {
	case SetupClearSelection:
		ms.Interaction.SelectedShips = []string{}
		ms.Interaction.FocusedShipUid = ""
		ms.Interaction.SelectedGroupID = object.GroupIDNone
		ms.Interaction.SelectedAirfieldUid = ""
		ms.UI.ShowRallyLinePointUid = ""
		ms.Interaction.IsAreaSelecting = false
	case SetupSelectPlayerFleet:
		ms.Interaction.SelectedShips = ms.Interaction.SelectedShips[:0]
		for _, ship := range ms.Arena.OrderedShips() {
			if ship.BelongPlayer == ms.Player.CurPlayer && ship.CurHP > 0 {
				ms.Interaction.SelectedShips = append(ms.Interaction.SelectedShips, ship.Uid)
			}
		}
		if len(ms.Interaction.SelectedShips) > 0 {
			ms.Interaction.FocusedShipUid = ms.Interaction.SelectedShips[0]
		}
		ms.Interaction.SelectedGroupID = object.GroupIDNone
	case SetupOpenSidebar:
		ms.UI.SidebarExpanded = true
	case SetupOrderAirStrike:
		// 教学演示：替玩家给航母指定最近的敌舰，航母会自动派机攻击。
		for _, ship := range ms.Arena.Ships {
			if ship.BelongPlayer != ms.Player.CurPlayer ||
				!ship.Type.IsCarrierLike() || !ship.Aircraft.HasPlane {
				continue
			}
			var target *objUnit.BattleShip
			bestDistance := math.MaxFloat64
			for _, enemy := range ms.Arena.Ships {
				if enemy.BelongPlayer == ms.Player.CurPlayer || enemy.CurHP <= 0 {
					continue
				}
				if distance := ship.CurPos.Distance(enemy.CurPos); distance < bestDistance {
					bestDistance, target = distance, enemy
				}
			}
			if target != nil {
				ship.Attack(target.Uid)
			}
		}
	case SetupDisarmEnemy:
		// 教学靶舰不还击：直接关闭敌方舰船的全部武器。
		for _, ship := range ms.Arena.Ships {
			if ship.BelongPlayer != ms.Player.CurPlayer {
				ship.DisableWeapon(objUnit.WeaponTypeAll)
			}
		}
	case SetupRevealSubmarines:
		// 反潜教学：提前点亮敌方潜艇，避免主炮/鱼雷在声呐首次刷新前先朝运输舰开火。
		// 5 分钟足够走完本章；到期后常规声呐仍会重新点亮。
		untilTick := ms.Core.SimTick + objUnit.ReloadTicks(300)
		for _, ship := range ms.Arena.Ships {
			if ship.BelongPlayer == ms.Player.CurPlayer || ship.Type != objUnit.ShipTypeSubmarine {
				continue
			}
			ship.MarkDetected(ms.Player.CurPlayer, untilTick, ship.CurPos)
		}
	case SetupCloseSidebar:
		ms.UI.SidebarExpanded = false
	case SetupFocusAirfield:
		// 教学步骤专用：把镜头直接摆到己方机场，省得玩家自己找跑道。
		for _, airfield := range ms.Arena.Airfields {
			if airfield.BelongPlayer != ms.Player.CurPlayer {
				continue
			}
			ms.View.Camera.Target = nil
			ms.View.Camera.Pos.AssignRxy(
				airfield.Pos.RX-float64(ms.View.Camera.Width)/2,
				airfield.Pos.RY-float64(ms.View.Camera.Height)/2,
			)
			// 测试用的最小状态可能没有地图元数据，此时不做边界约束。
			borderX, borderY := 0.0, 0.0
			if ms.Core.MissionMD.MapCfg != nil {
				borderX, borderY = ms.CameraPosBorder()
			}
			ms.View.Camera.Pos.EnsureBorder(borderX, borderY)
			break
		}
	case SetupSelectAirfield:
		// 教学里机场步骤的难点是找到生产机型行，而不是重新找跑道；直接选中并展开面板。
		for _, airfield := range ms.Arena.Airfields {
			if airfield.BelongPlayer != ms.Player.CurPlayer {
				continue
			}
			ms.Interaction.SelectedShips = []string{}
			ms.Interaction.FocusedShipUid = ""
			ms.Interaction.SelectedGroupID = object.GroupIDNone
			ms.Interaction.SelectedAirfieldUid = airfield.Uid
			ms.UI.SidebarExpanded = true
			break
		}
	case SetupDisablePlayerAircraft:
		for _, ship := range ms.Arena.Ships {
			if ship != nil && ship.CurHP > 0 && ship.BelongPlayer == ms.Player.CurPlayer {
				ship.Aircraft.Disable = true
			}
		}
	case SetupEnablePlayerAircraft:
		for _, ship := range ms.Arena.Ships {
			if ship != nil && ship.CurHP > 0 && ship.BelongPlayer == ms.Player.CurPlayer {
				ship.Aircraft.Disable = false
			}
		}
	case SetupFrameShips:
		minX, minY := math.MaxFloat64, math.MaxFloat64
		maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
		found := false
		for _, ship := range ms.Arena.Ships {
			if ship == nil || ship.CurHP <= 0 {
				continue
			}
			minX = min(minX, ship.CurPos.RX)
			minY = min(minY, ship.CurPos.RY)
			maxX = max(maxX, ship.CurPos.RX)
			maxY = max(maxY, ship.CurPos.RY)
			found = true
		}
		if found {
			ms.View.Camera.Target = nil
			camW := max(1, ms.View.Camera.Width)
			camH := max(1, ms.View.Camera.Height)
			ms.View.Camera.Pos.AssignRxy(
				(minX+maxX)/2-float64(camW)/2,
				(minY+maxY)/2-float64(camH)/2,
			)
			if ms.Core.MissionMD.MapCfg != nil {
				ms.View.Camera.Pos.EnsureBorder(ms.CameraPosBorder())
			}
		}
	}
}

func capture(ms *state.MissionState) snapshot {
	s := snapshot{
		ships:              make(map[string]objPos.MapPos, len(ms.Arena.Ships)),
		groups:             make(map[string]object.GroupID, len(ms.Arena.Ships)),
		diveStates:         make(map[string]objUnit.DiveState, len(ms.Arena.Ships)),
		scoutUIDs:          make(map[string]struct{}, len(ms.Arena.Planes)),
		airfieldProduction: make(map[string]string, len(ms.Arena.Airfields)),
		reinforceRally:     make(map[string]objPos.MapPos, len(ms.Arena.ReinforcePoints)),
		status:             ms.Core.MissionStatus,
		zoom:               ms.UI.GameOpts.Zoom,
		camera:             ms.View.Camera.Pos,
	}
	for uid, ship := range ms.Arena.Ships {
		if ship == nil || ship.BelongPlayer != ms.Player.CurPlayer || ship.CurHP <= 0 {
			continue
		}
		s.ships[uid] = ship.CurPos
		s.groups[uid] = ship.GroupID
		s.diveStates[uid] = ship.Submarine.DiveState
	}
	for _, plane := range ms.Arena.Planes {
		if plane.ScoutManual && plane.CurHP > 0 {
			s.scoutUIDs[plane.Uid] = struct{}{}
		}
	}
	for _, airfield := range ms.Arena.Airfields {
		if airfield.BelongPlayer == ms.Player.CurPlayer {
			s.airfieldProduction[airfield.Uid] = airfield.CurProducing
		}
	}
	for _, rp := range ms.Arena.ReinforcePoints {
		if rp.BelongPlayer == ms.Player.CurPlayer {
			s.reinforceOncoming += len(rp.OncomingShips)
			s.reinforceRally[rp.Uid] = rp.RallyPos.Copy()
		}
	}
	return s
}

func (c *Controller) reinforceOncoming(ms *state.MissionState) int {
	total := 0
	for _, rp := range ms.Arena.ReinforcePoints {
		if rp.BelongPlayer == ms.Player.CurPlayer {
			total += len(rp.OncomingShips)
		}
	}
	return total
}

func (c *Controller) completionMet(completion Completion, ms *state.MissionState) bool {
	switch completion.Kind {
	case CompletionSelectedShips:
		minCount := completion.Min
		if minCount <= 0 {
			minCount = 1
		}
		return len(ms.Interaction.SelectedShips) >= minCount
	case CompletionShipMoved:
		threshold := completion.Distance
		if threshold <= 0 {
			threshold = 2
		}
		moved := false
		for _, uid := range ms.Interaction.SelectedShips {
			ship := ms.Arena.Ships[uid]
			prev, ok := c.baseline.ships[uid]
			if ship == nil || !ok {
				continue
			}
			if ship.CurPos.Distance(prev) >= threshold {
				moved = true
				break
			}
		}
		if !moved {
			return false
		}
		if !completion.Settle {
			return true
		}
		// 等选中舰全部停稳再判定：散开/方向键微调都有惯性，若刚位移就翻页，
		// 下一步会吃到同一段余速而秒过，玩家也看不到完整效果。
		for _, uid := range ms.Interaction.SelectedShips {
			if _, ok := c.baseline.ships[uid]; !ok {
				continue
			}
			if ship := ms.Arena.Ships[uid]; ship != nil && ship.CurSpeed != 0 {
				return false
			}
		}
		return true
	case CompletionGroupAssigned:
		group := object.GroupID(completion.Group)
		if completion.Group == 0 {
			group = object.GroupID1
		}
		for uid, prev := range c.baseline.groups {
			if ship := ms.Arena.Ships[uid]; ship != nil && prev != group && ship.GroupID == group {
				return true
			}
		}
		return false
	case CompletionGroupSelected:
		group := object.GroupID(completion.Group)
		if completion.Group == 0 {
			group = object.GroupID1
		}
		return ms.Interaction.SelectedGroupID == group &&
			len(ms.Interaction.SelectedShips) > 0
	case CompletionDiveState:
		for uid, prev := range c.baseline.diveStates {
			ship := ms.Arena.Ships[uid]
			if ship == nil {
				continue
			}
			if ship.Submarine.DiveState != prev && ship.Type == objUnit.ShipTypeSubmarine {
				return true
			}
		}
		return false
	case CompletionSonarVisible:
		return c.sonarHeldLongEnough(ms)
	case CompletionMapOpened:
		return ms.Core.MissionStatus == state.MissionInMap
	case CompletionMapReturned:
		return c.baseline.status == state.MissionInMap &&
			ms.Core.MissionStatus == state.MissionRunning
	case CompletionPaused:
		return ms.Core.MissionStatus == state.MissionPaused
	case CompletionResumed:
		return c.baseline.status == state.MissionPaused &&
			ms.Core.MissionStatus == state.MissionRunning
	case CompletionZoomChanged:
		return state.NormalizeZoom(ms.UI.GameOpts.Zoom) !=
			state.NormalizeZoom(c.baseline.zoom)
	case CompletionZoomAtMost:
		return state.NormalizeZoom(ms.UI.GameOpts.Zoom) <= completion.MaxZoom
	case CompletionCameraMoved:
		return ms.View.Camera.Pos.Distance(c.baseline.camera) >= 0.5
	case CompletionScoutLaunched:
		// 本步骤新派出、且已经离舰的侦察机：刚下单时飞机还在甲板滑跑，
		// 若这一帧就判定完成，玩家还没看到起飞就翻页了。
		// 用 UID 而非数量，避免步骤开始时在空的侦察机返航后基线失效。
		for _, plane := range ms.Arena.Planes {
			if !plane.ScoutManual || plane.CurHP <= 0 || plane.IsOnGround() ||
				plane.BelongPlayer != ms.Player.CurPlayer {
				continue
			}
			if _, existed := c.baseline.scoutUIDs[plane.Uid]; existed {
				continue
			}
			if !scoutSourceMatches(plane, completion.Source, ms) {
				continue
			}
			return true
		}
		return false
	case CompletionReinforceOpened:
		return ms.Core.MissionStatus == state.MissionInBuilding
	case CompletionReinforceSummoned:
		return c.reinforceOncoming(ms) > c.baseline.reinforceOncoming
	case CompletionReinforceCanceled:
		return c.reinforceOncoming(ms) < c.baseline.reinforceOncoming
	case CompletionReinforceClosed:
		return c.baseline.status == state.MissionInBuilding &&
			ms.Core.MissionStatus == state.MissionRunning
	case CompletionReinforceRallySet:
		for uid, rp := range ms.Arena.ReinforcePoints {
			if rp.BelongPlayer != ms.Player.CurPlayer {
				continue
			}
			prev, ok := c.baseline.reinforceRally[uid]
			if ok && !rp.RallyPos.MEqual(prev) {
				return true
			}
		}
		return false
	case CompletionSidebarExpanded:
		return ms.UI.SidebarExpanded
	case CompletionTerminalOpened:
		return ms.Core.MissionStatus == state.MissionInTerminal
	case CompletionAirfieldProduction:
		for _, airfield := range ms.Arena.Airfields {
			if airfield.BelongPlayer != ms.Player.CurPlayer {
				continue
			}
			if prev, ok := c.baseline.airfieldProduction[airfield.Uid]; ok && airfield.CurProducing != prev {
				return true
			}
		}
		return false
	case CompletionEnemyHit:
		return c.enemyHitSinceBaseline(ms, completion)
	case CompletionPlaneShotDown:
		return c.planeShotDownSinceBaseline(ms)
	case CompletionAirStrike:
		return c.airStrikeOrdered(ms)
	case CompletionHelicopterAirborne:
		return c.helicopterAirborne(ms)
	case CompletionHelicopterContact:
		return c.helicopterContact(ms)
	default:
		return false
	}
}

// helicopterAirborne 判断己方是否有反潜直升机已结束垂直起飞、进入巡航。
func (c *Controller) helicopterAirborne(ms *state.MissionState) bool {
	for _, plane := range ms.Arena.Planes {
		if plane != nil && plane.IsHelicopter() && plane.CurHP > 0 &&
			plane.BelongPlayer == ms.Player.CurPlayer &&
			plane.Flight.Phase == objUnit.PlaneFlightPhaseCruising {
			return true
		}
	}
	return false
}

// helicopterContact 判断正在吊放声呐的己方反潜直升机是否覆盖了一艘已点亮的敌方潜艇。
// 距离阈值与正式探测完全一致，避免教程在尚未真正点亮时提前完成。
func (c *Controller) helicopterContact(ms *state.MissionState) bool {
	player := ms.Player.CurPlayer
	for _, plane := range ms.Arena.Planes {
		if plane == nil || !plane.IsHelicopter() || plane.CurHP <= 0 ||
			plane.BelongPlayer != player || !plane.DippingSonarActive {
			continue
		}
		for _, sub := range ms.Arena.Ships {
			if sub == nil || sub.Type != objUnit.ShipTypeSubmarine || sub.CurHP <= 0 ||
				sub.BelongPlayer == player || !sub.Submerged() {
				continue
			}
			detection, ok := sub.Detection(player)
			if !ok || detection.UntilTick <= ms.Core.SimTick {
				continue
			}
			factor := max(1.0, objUnit.SonarSignatureRangeFactor(sub.SubmarineNoiseDB()))
			if plane.CurPos.Distance(sub.CurPos) <= objUnit.HelicopterDippingSonarReferenceRange*factor {
				return true
			}
		}
	}
	return false
}

// sonarHeldLongEnough 判断 V 是否已连续按住足够久；松开立即清零，短暂误触不算完成。
func (c *Controller) sonarHeldLongEnough(ms *state.MissionState) bool {
	if !ms.UI.ShowSonarRanges || !c.hasSelectedSubmarine(ms) {
		c.sonarHeldSince = time.Time{}
		return false
	}
	if c.sonarHeldSince.IsZero() {
		c.sonarHeldSince = time.Now()
		return false
	}
	return time.Since(c.sonarHeldSince) >= tutorialSonarHoldTime
}

// battleLogSince 返回进入步骤之后新增的战况记录。
// 战况日志按时间追加，从尾部往前找到第一条越过基线的记录即可。
func (c *Controller) battleLogSince(ms *state.MissionState) []state.BattleLogEntry {
	log := ms.Stats.BattleLog
	start := len(log)
	for start > 0 && log[start-1].Tick > c.baseline.tick {
		start--
	}
	if start == len(log) {
		return nil
	}
	return log[start:]
}

// enemyHitSinceBaseline 判断步骤开始后我方是否命中敌方舰船。
// weapon / actor 为空表示不筛选；命中与击沉都算。
func (c *Controller) enemyHitSinceBaseline(ms *state.MissionState, completion Completion) bool {
	player := ms.Player.CurPlayer
	for _, entry := range c.battleLogSince(ms) {
		if entry.ActorPlayer != player || entry.TargetPlayer == player || entry.TargetIsPlane {
			continue
		}
		if entry.Action != state.BattleLogShipHit && entry.Action != state.BattleLogShipSunk {
			continue
		}
		if completion.Weapon != "" && entry.Hit.WeaponType != completion.Weapon {
			continue
		}
		if completion.TargetType != "" && entry.TargetType != completion.TargetType {
			continue
		}
		switch completion.Actor {
		case "ship":
			if entry.ActorIsPlane {
				continue
			}
		case "plane":
			if !entry.ActorIsPlane {
				continue
			}
		case "helicopter":
			if !entry.ActorIsPlane || entry.ActorType != string(objUnit.PlaneTypeHelicopter) {
				continue
			}
		}
		return true
	}
	return false
}

// planeShotDownSinceBaseline 判断步骤开始后我方是否击落过敌机。
func (c *Controller) planeShotDownSinceBaseline(ms *state.MissionState) bool {
	player := ms.Player.CurPlayer
	for _, entry := range c.battleLogSince(ms) {
		if entry.Action != state.BattleLogPlaneShotDown {
			continue
		}
		if entry.ActorPlayer != player || !entry.TargetIsPlane || entry.TargetPlayer == player {
			continue
		}
		return true
	}
	return false
}

// airStrikeOrdered 判断我方是否有舰载机已受命攻击敌方舰船。
func (c *Controller) airStrikeOrdered(ms *state.MissionState) bool {
	player := ms.Player.CurPlayer
	for _, plane := range ms.Arena.Planes {
		if plane.BelongPlayer != player || plane.CurAttackTarget == "" {
			continue
		}
		if target := ms.Arena.Ships[plane.CurAttackTarget]; target != nil &&
			target.BelongPlayer != player && target.CurHP > 0 {
			return true
		}
	}
	return false
}
