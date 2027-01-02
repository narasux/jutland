package tutorial

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	md "github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

func newControllerTestState() *state.MissionState {
	ms := &state.MissionState{
		Core: state.MissionCoreState{MissionStatus: state.MissionRunning},
		Player: state.MissionPlayerState{
			CurPlayer: faction.HumanAlpha,
		},
		Arena: state.MissionArenaState{Ships: map[string]*objUnit.BattleShip{}},
		UI:    state.MissionUIState{GameOpts: state.GameOptions{Zoom: state.DefaultZoom()}},
	}
	ms.View.Layout.Width = 1280
	ms.View.Layout.Height = 720
	return ms
}

func addControllerTestShip(ms *state.MissionState, uid string, pos objPos.MapPos) *objUnit.BattleShip {
	ship := &objUnit.BattleShip{
		Uid:          uid,
		Name:         uid,
		Type:         objUnit.ShipTypeDestroyer,
		CurHP:        100,
		CurPos:       pos,
		BelongPlayer: faction.HumanAlpha,
		GroupID:      object.GroupIDNone,
	}
	ms.Arena.Ships[uid] = ship
	return ship
}

// skipStepDwell 把步骤开始时间回拨，绕过最短展示时间，便于断言状态推进。
func skipStepDwell(c *Controller) {
	c.stepStartedAt = time.Now().Add(-tutorialMinStepTime)
}

// observeTutorialStep 让一次 Observe 完成判定与反馈停留：先锁存完成条件，再跨过展示时长进入下一步。
func observeTutorialStep(c *Controller, ms *state.MissionState) {
	skipStepDwell(c)
	c.Observe(ms)
	if c.stepSatisfied {
		c.stepStartedAt = time.Now().Add(-tutorialMinStepTime - tutorialSuccessHold - time.Second)
		c.stepSatisfiedAt = time.Now().Add(-tutorialSuccessHold - time.Second)
		c.Observe(ms)
	}
}

// TestControllerWalksBasicControls 验证基础操作章节按选中/移动/缩放/地图/暂停顺序推进。
// 场景：1280x720 的测试状态，先跳过欢迎信息卡，依次构造选中舰、位移、缩放、
// 打开地图、返回、暂停、恢复，逐步调用 Observe。
// 预期：stepIndex 从 1 依次推进到 8，最后 Finished 与 View(ms).Succeeded 为 true，且 stepSatisfied 已复位；
// 失败意味着某个完成条件没被状态变化触发、步骤顺序不符，或最终完成卡仍被上一步的成功反馈占用。
// 覆盖：真实 TutorialBasicControls 脚本 + 最小 BattleShip/MissionState，断言每一步的索引、最终状态、反馈标志与完成文案。
func TestControllerWalksBasicControls(t *testing.T) {
	ms := newControllerTestState()
	ship := addControllerTestShip(ms, "HA/DD-1", objPos.New(20, 36))

	controller, err := New("TutorialBasicControls", ms)
	require.NoError(t, err)
	require.Equal(t, 0, controller.stepIndex)

	// 跳过欢迎信息卡，进入“选中舰队”。
	controller.advance(ms)
	require.Equal(t, 1, controller.stepIndex)

	ms.Interaction.SelectedShips = []string{ship.Uid}
	observeTutorialStep(controller, ms)
	require.Equal(t, 2, controller.stepIndex)

	ship.CurPos = objPos.NewR(24, 36)
	observeTutorialStep(controller, ms)
	require.Equal(t, 3, controller.stepIndex)

	ms.UI.GameOpts.Zoom = 8
	observeTutorialStep(controller, ms)
	require.Equal(t, 4, controller.stepIndex)

	ms.Core.MissionStatus = state.MissionInMap
	observeTutorialStep(controller, ms)
	require.Equal(t, 5, controller.stepIndex)

	ms.Core.MissionStatus = state.MissionRunning
	observeTutorialStep(controller, ms)
	require.Equal(t, 6, controller.stepIndex)

	ms.Core.MissionStatus = state.MissionPaused
	observeTutorialStep(controller, ms)
	require.Equal(t, 7, controller.stepIndex)

	ms.Core.MissionStatus = state.MissionRunning
	observeTutorialStep(controller, ms)
	require.True(t, controller.Finished())
	require.False(t, controller.stepSatisfied)
	finishedView := controller.View(ms)
	require.True(t, finishedView.Finished)
	require.True(t, finishedView.Succeeded)
	require.Equal(
		t,
		i18n.Format(i18n.MsgTutorialCompletedBody, map[string]any{"Steps": 8}),
		finishedView.Body,
	)
}

// TestShipMovedSettleWaitsForShipsToStop 验证 settle 的位移完成条件会等选中舰停稳，避免散开余速让下一步秒过。
// 场景：编队章「散开 / 方向键微调」用 shipMoved + settle；选中舰从基线移动 0.5 格（阈值 0.3）但仍有航速，随后停稳。
// 预期：未停稳时 completionMet=false；CurSpeed=0 后返回 true；同一状态在 settle=false 时保持原有的位移即完成语义，立即 true。
// 覆盖：Controller.baseline=capture(ms)、单舰 0.5 格位移，分别断言 settle 开/关与停稳前/后的分支。
func TestShipMovedSettleWaitsForShipsToStop(t *testing.T) {
	ms := newControllerTestState()
	ship := addControllerTestShip(ms, "HA/DD-1", objPos.New(20, 36))
	ms.Interaction.SelectedShips = []string{ship.Uid}
	controller := &Controller{baseline: capture(ms)}

	ship.CurPos = objPos.NewR(20.5, 36)
	ship.CurSpeed = 1
	settle := Completion{Kind: CompletionShipMoved, Distance: 0.3, Settle: true}
	require.False(t, controller.completionMet(settle, ms), "散开余速未停稳时不能判定完成")
	require.True(
		t,
		controller.completionMet(Completion{Kind: CompletionShipMoved, Distance: 0.3}, ms),
		"未开启 settle 时保持原有的位移即完成语义",
	)

	ship.CurSpeed = 0
	require.True(t, controller.completionMet(settle, ms))
}

// TestControllerAbortAndExit 验证主动退出会标记 ExitAborted 且视图隐藏。
// 场景：教学刚进入第一步（欢迎信息卡）就调用 Abort，模拟玩家按卡片退出。
// 预期：ExitRequested 为 true、ExitKind 为 ExitAborted、View.Visible 为 false；
// 失败意味着退出后仍会继续绘制教学卡或无法离开教学。
// 覆盖：New + Abort + ExitRequested/ExitKind/View 四个断言。
func TestControllerAbortAndExit(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialBasicControls", ms)
	require.NoError(t, err)

	controller.Abort()

	require.True(t, controller.ExitRequested())
	require.Equal(t, ExitAborted, controller.ExitKind())
	require.False(t, controller.View(ms).Visible)
}

// TestControllerLatchesStepCompletion 验证步骤条件首次满足即锁存，玩家随后撤销操作也不会吞掉完成。
// 场景：基础章进入「选中舰队」步骤，在最短展示时间内选中一艘己方舰并调用 Observe，
// 随后立刻清空选择模拟 2.5 秒内框选又取消；再把时间推进到完成反馈结束。
// 预期：首次 Observe 后 StepIndex 仍停在 1，但 stepSatisfied 已为 true、successSerial 为 1；
// 清空选择不会阻止下一次 Observe 进入步骤 2；失败意味着玩家做对后撤销就永远卡住。
// 覆盖：真实 TutorialBasicControls 脚本、选中/取消选中、锁存字段与 View 完成态，以及跨过反馈时长后的推进。
func TestControllerLatchesStepCompletion(t *testing.T) {
	ms := newControllerTestState()
	ship := addControllerTestShip(ms, "HA/DD-1", objPos.New(20, 36))
	controller, err := New("TutorialBasicControls", ms)
	require.NoError(t, err)
	controller.advance(ms)
	require.Equal(t, 1, controller.stepIndex)

	ms.Interaction.SelectedShips = []string{ship.Uid}
	controller.Observe(ms)
	require.True(t, controller.stepSatisfied, "条件满足后应立即锁存")
	require.Equal(t, 1, controller.StepIndex(), "最短展示时间未到时不展示完成反馈")
	require.Equal(t, 1, controller.SuccessSerial())

	ms.Interaction.SelectedShips = nil
	controller.stepStartedAt = time.Now().Add(-tutorialMinStepTime - time.Second)
	controller.stepSatisfiedAt = time.Now().Add(-tutorialSuccessHold - time.Second)
	view := controller.View(ms)
	require.True(t, view.Succeeded)
	require.False(t, view.AllowSkip)
	require.Equal(t, i18n.Format(i18n.MsgTutorialStepDone, map[string]any{"Title": "先选中舰队"}), view.Body)
	controller.Observe(ms)
	require.Equal(t, 2, controller.StepIndex(), "撤销选择后仍应继续下一步")
	require.False(t, controller.stepSatisfied, "进入新步骤应清掉上一步反馈")
}

// TestObserveStepUsesObservationCopy 验证观察步骤会显示“自动演示”标识，完成后使用观察完成文案。
// 场景：战斗章进入「反潜深弹」观察步骤，先查看普通态；锁存一次舰船深弹命中并把展示时间推进到完成反馈。
// 预期：普通态 Observe=true 且没有按键提示；完成态 Succeeded/Observe 均为 true、正文为观察完成格式、
// 不再显示跳过按钮；失败意味着自动步骤仍会让玩家误以为必须操作或已经亲手完成。
// 覆盖：真实 TutorialCombat 脚本（五个自动步骤均标记 observe）、一场深弹命中的 BattleLog、i18n.Format 对比，
// 以及完成态字段断言。
func TestObserveStepUsesObservationCopy(t *testing.T) {
	ms := newControllerTestState()
	script, ok := ScriptForMission("TutorialCombat")
	require.True(t, ok)
	for idx := 1; idx < len(script.Steps); idx++ {
		require.True(t, script.Steps[idx].Observe, "第 %d 步应由系统自动演示", idx+1)
	}
	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	controller.enterStep(1, ms)

	initial := controller.View(ms)
	require.True(t, initial.Observe)
	require.False(t, initial.Succeeded)
	require.Empty(t, initial.Hint.Actions)

	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 1, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
		Action: state.BattleLogShipHit, Hit: objUnit.HitInfo{WeaponType: "depth_charge"},
	})
	controller.Observe(ms)
	require.True(t, controller.stepSatisfied)
	controller.stepStartedAt = time.Now().Add(-tutorialMinStepTime - time.Second)
	controller.stepSatisfiedAt = time.Now().Add(-tutorialSuccessHold - time.Second)

	view := controller.View(ms)
	require.True(t, view.Succeeded)
	require.True(t, view.Observe)
	require.False(t, view.AllowSkip)
	require.Equal(
		t,
		i18n.Format(i18n.MsgTutorialObserveDone, map[string]any{"Title": "反潜深弹"}),
		view.Body,
	)
}

// TestZoomOutStepCompletesAtFarthestZoom 验证缩小视野步骤要滚到最远档才完成，并给出继续滚动提示。
// 场景：进入 TutorialHelicopterASW 的缩小视野步骤，缩放档位依次设为默认 4、2 和最远的 1。
// 预期：4 与 2 档都不满足 zoomAtMost:1；1 档满足；缩放仍为 4 时超时后 StuckHint 是继续缩小的提示。
// 覆盖：真实脚本第 2 步的 Completion、zoomAtMost 的 4/2/1 三个边界，以及 stuckHint 的 CompletionZoomAtMost 分支。
func TestZoomOutStepCompletesAtFarthestZoom(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialHelicopterASW", ms)
	require.NoError(t, err)
	controller.enterStep(1, ms)
	completion := controller.currentStep().Completion
	require.Equal(t, CompletionZoomAtMost, completion.Kind)
	require.Equal(t, 1, completion.MaxZoom)

	ms.UI.GameOpts.Zoom = 4
	controller.stepStartedAt = time.Now().Add(-tutorialStuckHintDelay - time.Second)
	require.Equal(t, i18n.Text(i18n.MsgTutorialHintZoomOut), controller.View(ms).StuckHint)
	require.False(t, controller.completionMet(completion, ms))
	ms.UI.GameOpts.Zoom = 2
	require.False(t, controller.completionMet(completion, ms))
	ms.UI.GameOpts.Zoom = 1
	require.True(t, controller.completionMet(completion, ms))
}

// TestHelicopterASWSetupFramesShipsAndHoldsAircraft 验证反潜教学的镜头取景与航空兵暂扣/放行 setup。
// 场景：己方航母在 (10,10) 带机队，敌方舰在 (20,20)，镜头视野宽高各 10；依次执行暂扣、取景、放行。
// 预期：暂扣后己方航母 Aircraft.Disable=true；取景后镜头左上角为两舰包围盒中心 (15,15) 减去半个视野，即 (10,10)；
// 放行后 Aircraft.Disable=false；失败意味着观察步骤前飞机会提前起飞，或关键舰艇在视野外。
// 覆盖：applySetup 的 SetupDisablePlayerAircraft、SetupFrameShips、SetupEnablePlayerAircraft 三个分支，无地图边界时的取景。
func TestHelicopterASWSetupFramesShipsAndHoldsAircraft(t *testing.T) {
	ms := newControllerTestState()
	carrier := &objUnit.BattleShip{
		Uid: "HA/CV-1", Type: objUnit.ShipTypeAircraftCarrier, CurHP: 100,
		CurPos: objPos.New(10, 10), BelongPlayer: faction.HumanAlpha,
		Aircraft: objUnit.ShipAircraft{HasPlane: true},
	}
	enemy := addControllerTestShip(ms, "CA/enemy", objPos.New(20, 20))
	enemy.BelongPlayer = faction.ComputerAlpha
	ms.Arena.Ships[carrier.Uid] = carrier
	ms.View.Camera.Width, ms.View.Camera.Height = 10, 10

	applySetup(ms, SetupDisablePlayerAircraft)
	require.True(t, carrier.Aircraft.Disable)
	applySetup(ms, SetupFrameShips)
	require.InDelta(t, float64(10), ms.View.Camera.Pos.RX, 1e-9)
	require.InDelta(t, float64(10), ms.View.Camera.Pos.RY, 1e-9)
	applySetup(ms, SetupEnablePlayerAircraft)
	require.False(t, carrier.Aircraft.Disable)
}

// TestHelicopterAirborneCompletionRequiresCruisingFriendlyHelicopter 验证自动起飞步骤只认己方已进入巡航的直升机。
// 场景：TutorialHelicopterASW 的自动起飞步骤；先放一架仍在垂直起飞阶段的己方 SH-60B，再放一架已巡航的敌方直升机，
// 最后把己方直升机切到巡航。
// 预期：前两种状态都不满足 helicopterAirborne；己方机转巡航后才满足；失败意味着起飞步骤会把敌方或尚未离地的直升机算进来。
// 覆盖：CompletionHelicopterAirborne 的 IsHelicopter、BelongPlayer、CurHP 与 Flight.Phase==Cruising 四个筛选条件。
func TestHelicopterAirborneCompletionRequiresCruisingFriendlyHelicopter(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialHelicopterASW", ms)
	require.NoError(t, err)
	controller.enterStep(2, ms)
	require.Equal(t, CompletionHelicopterAirborne, controller.currentStep().Completion.Kind)

	own := &objUnit.Plane{
		Uid: "HA/SH-1", Type: objUnit.PlaneTypeHelicopter, CurHP: 10, TotalHP: 10,
		BelongPlayer: faction.HumanAlpha,
	}
	own.Flight.Phase = objUnit.PlaneFlightPhaseTakingOff
	enemy := &objUnit.Plane{
		Uid: "CA/SH-1", Type: objUnit.PlaneTypeHelicopter, CurHP: 10, TotalHP: 10,
		BelongPlayer: faction.ComputerAlpha, Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
	ms.Arena.PutPlane(own)
	ms.Arena.PutPlane(enemy)
	completion := controller.currentStep().Completion
	require.False(t, controller.completionMet(completion, ms))

	own.FinishTakeoff()
	require.True(t, controller.completionMet(completion, ms))
}

// TestHelicopterContactRequiresActiveDippingSonarAndDetection 验证吊放声呐接触步骤同时要求“正在吊放”与“已点亮潜艇”。
// 场景：己方 SH-60B 与 4 格外的敌方潜艇均在测试状态；依次检查未吊放但有探测记忆、吊放但无探测记忆、吊放且点亮。
// 预期：前两种都不满足 helicopterContact；只有直升机 DippingSonarActive 且潜艇 Detection 未过期时才满足。
// 失败意味着直升机没有吊放声呐，或只靠其他探测源，也能提前完成这一步。
// 覆盖：CompletionHelicopterContact 的吊放、潜艇存活/阵营/潜没状态、Detection 有效期与 8 格距离判定。
func TestHelicopterContactRequiresActiveDippingSonarAndDetection(t *testing.T) {
	ms := newControllerTestState()
	ms.Core.SimTick = 100
	helicopter := &objUnit.Plane{
		Uid: "HA/SH-1", Type: objUnit.PlaneTypeHelicopter, CurHP: 10, TotalHP: 10,
		BelongPlayer: faction.HumanAlpha, CurPos: objPos.New(100, 100),
	}
	sub := addControllerTestShip(ms, "CA/SS-1", objPos.New(104, 100))
	sub.BelongPlayer = faction.ComputerAlpha
	sub.Type = objUnit.ShipTypeSubmarine
	sub.Submarine.DiveState = objUnit.DiveStateSubmerged
	sub.Submarine.NoiseDB = 60
	ms.Arena.PutPlane(helicopter)
	completion := Completion{Kind: CompletionHelicopterContact}
	controller := &Controller{}

	sub.MarkDetected(faction.HumanAlpha, 200, sub.CurPos)
	helicopter.DippingSonarActive = false
	require.False(t, controller.completionMet(completion, ms))

	helicopter.DippingSonarActive = true
	sub.ClearDetection()
	require.False(t, controller.completionMet(completion, ms))

	sub.MarkDetected(faction.HumanAlpha, 200, sub.CurPos)
	require.True(t, controller.completionMet(completion, ms))
}

// TestHelicopterTorpedoCompletionFiltersActorTargetAndWeapon 验证反潜鱼雷步骤只认己方反潜直升机对潜艇的鱼雷命中。
// 场景：进入 TutorialHelicopterASW 的鱼雷步骤（Tick=100）；依次写入舰艇鱼雷命中潜艇、普通固定翼鱼雷命中水面舰、
// 直升机火箭命中潜艇、直升机鱼雷命中水面舰，最后写入直升机鱼雷命中潜艇。
// 预期：前四条战报都不推进；只有“actor=helicopter、targetType=submarine、weapon=torpedo”的命中让步骤前进。
// 失败意味着其他武器、其他飞机或其他舰艇能冒充直升机反潜战果。
// 覆盖：enemyHitSinceBaseline 的 Actor=helicopter、TargetType 与 Weapon 三个筛选分支，以及 BattleLog 基线之后的过滤。
func TestHelicopterTorpedoCompletionFiltersActorTargetAndWeapon(t *testing.T) {
	ms := newControllerTestState()
	ms.Core.SimTick = 100
	controller, err := New("TutorialHelicopterASW", ms)
	require.NoError(t, err)
	controller.enterStep(4, ms)
	require.Equal(t, CompletionEnemyHit, controller.currentStep().Completion.Kind)

	appendHit := func(tick int64, actorType string, actorIsPlane bool, targetType, weapon string) {
		ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
			Tick: tick, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
			ActorType: actorType, ActorIsPlane: actorIsPlane, TargetType: targetType,
			Action: state.BattleLogShipHit, Hit: objUnit.HitInfo{WeaponType: weapon},
		})
	}
	appendHit(101, string(objUnit.ShipTypeDestroyer), false, string(objUnit.ShipTypeSubmarine), "torpedo")
	appendHit(102, string(objUnit.PlaneTypeTorpedoBomber), true, string(objUnit.ShipTypeDestroyer), "torpedo")
	appendHit(103, string(objUnit.PlaneTypeHelicopter), true, string(objUnit.ShipTypeSubmarine), "rocket")
	appendHit(104, string(objUnit.PlaneTypeHelicopter), true, string(objUnit.ShipTypeDestroyer), "torpedo")
	observeTutorialStep(controller, ms)
	require.Equal(t, 4, controller.StepIndex(), "不符合筛选条件的战报不应推进")

	appendHit(105, string(objUnit.PlaneTypeHelicopter), true, string(objUnit.ShipTypeSubmarine), "torpedo")
	observeTutorialStep(controller, ms)
	require.Equal(t, 5, controller.StepIndex())
}

// TestCalcLayoutShrinksCardToBodyLines 验证正文行数少时卡片会压缩，行数多时再撑开。
// 场景：暂停教学等步骤正文只有一行，旧布局固定 196 高会留下大片空白；三步正文则需要更多高度。
// 预期：一行正文的卡片明显矮于三行正文的卡片，两者底边仍贴住同一屏幕底部；
// 正文底线不越过键位行，键位行不越出卡片；失败意味着压缩后内容会重叠或被裁切。
// 覆盖：1920×1080 下用 "短正文" 与 200 个字符的正文分别 WrapBody + CalcLayout，
// 断言卡片高度关系、底边对齐和 Body/KeyRow/Card 的纵向边界。
func TestCalcLayoutShrinksCardToBodyLines(t *testing.T) {
	const (
		screenW = 1920.0
		screenH = 1080.0
	)
	oneLine := CalcLayout(screenW, screenH, false, CardOptions{Body: WrapBody("短正文", screenW)})
	threeLines := CalcLayout(screenW, screenH, false, CardOptions{Body: WrapBody(strings.Repeat("长", 200), screenW)})

	require.Less(t, oneLine.Card.H, threeLines.Card.H)
	require.Less(t, oneLine.Card.H, 150.0)
	require.InDelta(t, oneLine.Card.Y+oneLine.Card.H, threeLines.Card.Y+threeLines.Card.H, 1e-9)
	require.LessOrEqual(t, oneLine.Body.Y+oneLine.Body.H, oneLine.KeyRow.Y)
	require.LessOrEqual(t, oneLine.KeyRow.Y+oneLine.KeyRow.H, oneLine.Card.Y+oneLine.Card.H)
	require.LessOrEqual(t, threeLines.Body.Y+threeLines.Body.H, threeLines.KeyRow.Y)
	require.LessOrEqual(t, threeLines.KeyRow.Y+threeLines.KeyRow.H, threeLines.Card.Y+threeLines.Card.H)
}

// TestCalcLayoutReservesContextHintRow 验证具体卡关提示独占一行，不会挤进键帽区或被裁掉。
// 场景：1280x720 下比较同一段正文在无提示和有“先选中战列舰…”提示时的卡片布局。
// 预期：带提示时卡片增高且 Hint 位于正文与键位行之间；Hint 非空、完整落在卡片内，按钮仍在卡内。
// 覆盖：CardOptions.Context 为空与具体提示两个输入，断言 Card.H/Hint 矩形与纵向顺序。
func TestCalcLayoutReservesContextHintRow(t *testing.T) {
	const (
		screenW = 1280.0
		screenH = 720.0
	)
	body := WrapBody("按住鼠标左键拖出一个框，框住海上的舰船。", screenW)
	without := CalcLayout(screenW, screenH, false, CardOptions{Body: body})
	with := CalcLayout(screenW, screenH, false, CardOptions{
		Body: body, Context: "先选中带水上侦察机的战列舰，再按住 Shift 右键海面。",
	})

	require.Greater(t, with.Card.H, without.Card.H)
	require.Zero(t, without.Hint.W)
	require.Positive(t, with.Hint.W)
	require.LessOrEqual(t, with.Body.Y+with.Body.H, with.Hint.Y)
	require.LessOrEqual(t, with.Hint.Y+with.Hint.H, with.KeyRow.Y)
	for _, rect := range []Rect{with.Hint, with.Skip, with.Exit} {
		require.GreaterOrEqual(t, rect.X, with.Card.X)
		require.LessOrEqual(t, rect.X+rect.W, with.Card.X+with.Card.W)
		require.GreaterOrEqual(t, rect.Y, with.Card.Y)
		require.LessOrEqual(t, rect.Y+rect.H, with.Card.Y+with.Card.H)
	}
}

// TestCalcLayoutFinishedButtonsFollowNextAvailability 验证完成卡按是否有下一关排布按钮。
// 场景：中间章节完成时显示「重玩 / 返回教学列表 / 下一关」三个底部按钮；
// 最后一章没有下一关，只剩「重玩 / 返回教学列表」，不能留下空按钮位。
// 预期：有下一关时 Back 非空且顺序为 Skip < Back < Next；无下一关时 Back 为零矩形，
// Skip 紧邻 Next；所有按钮都在卡片内且互不重叠。
// 覆盖：1920×1080 下分别用 HasNext true/false 调 CalcLayout，断言按钮矩形与横向顺序。
func TestCalcLayoutFinishedButtonsFollowNextAvailability(t *testing.T) {
	const (
		screenW = 1920.0
		screenH = 1080.0
	)
	body := WrapBody("短正文", screenW)
	withNext := CalcLayout(screenW, screenH, false, CardOptions{
		Body: body, Finished: true, HasNext: true,
	})
	last := CalcLayout(screenW, screenH, false, CardOptions{
		Body: body, Finished: true, HasNext: false,
	})

	require.Positive(t, withNext.Back.W)
	require.Less(t, withNext.Skip.X+withNext.Skip.W, withNext.Back.X)
	require.Less(t, withNext.Back.X+withNext.Back.W, withNext.Next.X)

	require.Zero(t, last.Back.W)
	require.Less(t, last.Skip.X+last.Skip.W, last.Next.X)

	for _, ui := range []UILayout{withNext, last} {
		for _, rect := range []Rect{ui.Skip, ui.Back, ui.Next, ui.Exit} {
			if rect.W == 0 {
				continue
			}
			require.GreaterOrEqual(t, rect.X, ui.Card.X)
			require.GreaterOrEqual(t, rect.Y, ui.Card.Y)
			require.LessOrEqual(t, rect.X+rect.W, ui.Card.X+ui.Card.W)
			require.LessOrEqual(t, rect.Y+rect.H, ui.Card.Y+ui.Card.H)
		}
		require.False(t, rectsOverlap(ui.Skip, ui.Back))
		require.False(t, rectsOverlap(ui.Back, ui.Next))
	}
}

// TestCalcLayoutKeepsButtonsInsideCard 验证步骤卡与按钮始终落在屏幕内且互不重叠。
// 场景：1280x720 与 1920x1080 两种基准分辨率，教学卡需要避开右上侧栏和屏幕边缘。
// 预期：卡片四边在屏幕内；Next/Skip/Exit 都在卡片内；Skip 在 Next 左侧且不与其重叠；
// 收起把手在屏幕上且不与 Exit 重叠；失败意味着按钮可能点不到、被裁切或互相抢点击。
// 覆盖：表驱动两种分辨率，比较矩形边界、Next/Skip 水平关系、标题与正文的上下顺序，
// 以及 Toggle 与 Exit 的相交情况。
func TestCalcLayoutKeepsButtonsInsideCard(t *testing.T) {
	for _, size := range []struct {
		name   string
		width  float64
		height float64
	}{
		{name: "1280x720", width: 1280, height: 720},
		{name: "1920x1080", width: 1920, height: 1080},
	} {
		t.Run(size.name, func(t *testing.T) {
			ui := CalcLayout(size.width, size.height, false, CardOptions{Body: WrapBody("", size.width)})
			require.GreaterOrEqual(t, ui.Card.X, 0.0)
			require.GreaterOrEqual(t, ui.Card.Y, 0.0)
			require.LessOrEqual(t, ui.Card.X+ui.Card.W, size.width)
			require.LessOrEqual(t, ui.Card.Y+ui.Card.H, size.height)
			for _, rect := range []Rect{ui.Next, ui.Skip, ui.Exit} {
				require.GreaterOrEqual(t, rect.X, ui.Card.X)
				require.GreaterOrEqual(t, rect.Y, ui.Card.Y)
				require.LessOrEqual(t, rect.X+rect.W, ui.Card.X+ui.Card.W)
				require.LessOrEqual(t, rect.Y+rect.H, ui.Card.Y+ui.Card.H)
			}
			require.LessOrEqual(t, ui.Skip.X+ui.Skip.W, ui.Next.X)
			require.LessOrEqual(t, ui.Title.Y+ui.Title.H, ui.Body.Y, "标题行必须整行位于正文之上")
			require.GreaterOrEqual(t, ui.Toggle.X, ui.Card.X)
			require.GreaterOrEqual(t, ui.Toggle.Y, 0.0)
			require.LessOrEqual(t, ui.Toggle.X+ui.Toggle.W, ui.Card.X+ui.Card.W)
			require.False(t, rectsOverlap(ui.Toggle, ui.Exit), "收起把手不能压住退出按钮")
		})
	}
}

// rectsOverlap 判断两个矩形是否有面积交叠（仅边界相接不算）。
func rectsOverlap(a, b Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// TestCalcLayoutCollapsedBarSticksToBottom 验证收起态只剩贴底窄条，把手落在条内。
// 场景：1280x720 与 1920x1080 下分别计算收起布局。
// 预期：窄条底边贴住屏幕底边、水平居中、把手完全在窄条内；失败意味着收起后仍会挡面板，
// 或者玩家点不到展开把手。
// 覆盖：表驱动两种分辨率，断言 Card 的 Y+H 等于屏幕高、左右留白相等、Toggle 在 Card 内。
func TestCalcLayoutCollapsedBarSticksToBottom(t *testing.T) {
	for _, size := range []struct {
		name   string
		width  float64
		height float64
	}{
		{name: "1280x720", width: 1280, height: 720},
		{name: "1920x1080", width: 1920, height: 1080},
	} {
		t.Run(size.name, func(t *testing.T) {
			ui := CalcLayout(size.width, size.height, true, CardOptions{Body: WrapBody("", size.width)})
			require.True(t, ui.Collapsed)
			require.InDelta(t, size.height, ui.Card.Y+ui.Card.H, 1e-6)
			require.InDelta(t, ui.Card.X, size.width-(ui.Card.X+ui.Card.W), 1e-6)
			require.GreaterOrEqual(t, ui.Toggle.X, ui.Card.X)
			require.LessOrEqual(t, ui.Toggle.X+ui.Toggle.W, ui.Card.X+ui.Card.W)
			require.GreaterOrEqual(t, ui.Toggle.Y, ui.Card.Y)
			require.LessOrEqual(t, ui.Toggle.Y+ui.Toggle.H, ui.Card.Y+ui.Card.H)
		})
	}
}

// TestStuckHintExplainsMissingSelection 验证移动步骤卡住时会指出先重新选中舰船。
// 场景：进入基础操作「让舰队移动」步骤且当前没有任何选中舰，把步骤开始时间手动回拨 9 秒（阈值 8 秒）。
// 预期：View.StuckHint 等于“先重新选中要指挥的舰船…”提示；失败意味着玩家照着右键海面也毫无反应却不知原因。
// 覆盖：New + advance 到 guided 移动步骤，修改 stepStartedAt 后调用 View 断言具体提示文案。
func TestStuckHintExplainsMissingSelection(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialBasicControls", ms)
	require.NoError(t, err)
	controller.advance(ms)
	controller.advance(ms)
	controller.stepStartedAt = time.Now().Add(-9 * time.Second)

	require.Equal(t, i18n.Text(i18n.MsgTutorialHintSelectShips), controller.View(ms).StuckHint)
}

// TestStuckHintNamesStepSpecificPrerequisite 验证不同步骤卡住时会给出对应的具体前置条件。
// 场景：表驱动六个实际步骤——战列舰侦察未选中战列舰、设置集结点未点选增援点、机场生产步骤被玩家取消选中机场、
// 编队章未编组就进入选队步骤、反潜直升机章仍停在默认缩放档、以及战斗章自动观察步骤；
// 每个场景都是该步骤最常见的误操作后状态。
// 预期：分别返回选战列舰、点增援点、选机场、重建 1 号队、继续缩小视野、自动演示六类提示，而非通用“再试一次”。
// 失败意味着提示仍不能指导下一步。
// 覆盖：六行表构造真实脚本步骤与对应缺失状态（清空 SelectedAirfieldUid、无编组、缩放仍为 4 等），
// 断言 View.StuckHint 等于预期文案。
func TestStuckHintNamesStepSpecificPrerequisite(t *testing.T) {
	cases := []struct {
		name    string
		mission string
		step    int
		prepare func(*state.MissionState)
		want    string
	}{
		{
			name: "battleship scout", mission: "TutorialAviation", step: 3,
			want: i18n.Text(i18n.MsgTutorialHintSelectBB),
		},
		{
			name: "rally point", mission: "TutorialReinforce", step: 5,
			want: i18n.Text(i18n.MsgTutorialHintSelectRally),
		},
		{
			name: "airfield deselected", mission: "TutorialAviation", step: 4,
			prepare: func(ms *state.MissionState) { ms.Interaction.SelectedAirfieldUid = "" },
			want:    i18n.Text(i18n.MsgTutorialHintSelectAir),
		},
		{
			name: "formation missing", mission: "TutorialFormation", step: 3,
			want: i18n.Format(i18n.MsgTutorialHintCreateGroup, map[string]any{"Group": 1}),
		},
		{
			name: "zoom not far enough", mission: "TutorialHelicopterASW", step: 1,
			want: i18n.Text(i18n.MsgTutorialHintZoomOut),
		},
		{
			name: "automatic observation", mission: "TutorialCombat", step: 1,
			want: i18n.Text(i18n.MsgTutorialHintObserve),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ms := newControllerTestState()
			controller, err := New(tc.mission, ms)
			require.NoError(t, err)
			controller.enterStep(tc.step, ms)
			if tc.prepare != nil {
				tc.prepare(ms)
			}
			controller.stepStartedAt = time.Now().Add(-tutorialStuckHintDelay - time.Second)
			require.Equal(t, tc.want, controller.View(ms).StuckHint)
		})
	}
}

// TestScriptLookup 验证教学任务能查到脚本、步骤数固定，且机场步骤的目标点与机场图标中心重合。
// 场景：configs/missions.json5 与 configs/tutorials.json5 已加载，检查七个教学章节；航空章机场中心在 66.2，target 曾按整数格写成 66，提示圈因此比图标高一截。
// 预期：七个任务都有脚本，步骤数依次为 8/6/5/6/6/6/6；航空机场步骤的 target 两轴都等于 TutorialAviation 的 initAirfields[0] 中心；
// 反潜直升机的起飞、吊放声呐、鱼雷三步均标记 observe；失败意味着脚本漏配、任务改名、观察标记遗漏或提示圈重新偏离机场图标。
// 覆盖：ScriptForMission 七次、StepCount 七次、脚本 ID、基础/航空目标点坐标、直升机观察标记，以及机场 target 与 metadata 机场中心的双轴 InDelta 断言。
func TestScriptLookup(t *testing.T) {
	basic, ok := ScriptForMission("TutorialBasicControls")
	require.True(t, ok)
	require.Equal(t, "basic-controls", basic.ID)
	require.Len(t, basic.Steps, 8)
	require.Equal(t, 8, StepCount("TutorialBasicControls"))
	require.NotNil(t, basic.Steps[2].Target)
	require.Equal(t, 18, basic.Steps[2].Target.MX)
	require.Equal(t, 30, basic.Steps[2].Target.MY)

	formation, ok := ScriptForMission("TutorialFormation")
	require.True(t, ok)
	require.Equal(t, "formation", formation.ID)
	require.Len(t, formation.Steps, 6)
	require.Equal(t, 6, StepCount("TutorialFormation"))

	submarine, ok := ScriptForMission("TutorialSubmarine")
	require.True(t, ok)
	require.Equal(t, "submarine", submarine.ID)
	require.Equal(t, 5, StepCount("TutorialSubmarine"))

	aviation, ok := ScriptForMission("TutorialAviation")
	require.True(t, ok)
	require.Equal(t, "aviation", aviation.ID)
	require.Equal(t, 6, StepCount("TutorialAviation"))
	require.NotNil(t, aviation.Steps[2].Target)
	require.Equal(t, 58, aviation.Steps[2].Target.MX)
	require.Equal(t, 70, aviation.Steps[2].Target.MY)
	require.NotNil(t, aviation.Steps[3].Target)
	require.Equal(t, 62, aviation.Steps[3].Target.MX)
	require.Equal(t, 78, aviation.Steps[3].Target.MY)
	// 机场提示圈必须落在机场图标中心：图标画在 initAirfields[0].Pos，target 若按
	// 整数格取 66 会比图标（66.2）高 0.2 格，高倍缩放下看得非常明显。
	aviationMD := md.Get("TutorialAviation")
	require.Len(t, aviationMD.InitAirfields, 1)
	require.NotNil(t, aviation.Steps[4].Target)
	require.InDelta(t, aviationMD.InitAirfields[0].Pos.RX, aviation.Steps[4].Target.RX, 1e-9)
	require.InDelta(t, aviationMD.InitAirfields[0].Pos.RY, aviation.Steps[4].Target.RY, 1e-9)

	helicopter, ok := ScriptForMission("TutorialHelicopterASW")
	require.True(t, ok)
	require.Equal(t, "helicopter-asw", helicopter.ID)
	require.Len(t, helicopter.Steps, 6)
	require.Equal(t, 6, StepCount("TutorialHelicopterASW"))
	for idx := 2; idx <= 4; idx++ {
		require.True(t, helicopter.Steps[idx].Observe, "反潜直升机第 %d 步应为自动观察", idx+1)
	}

	reinforce, ok := ScriptForMission("TutorialReinforce")
	require.True(t, ok)
	require.Equal(t, "reinforce", reinforce.ID)
	require.Equal(t, 6, StepCount("TutorialReinforce"))

	combat, ok := ScriptForMission("TutorialCombat")
	require.True(t, ok)
	require.Equal(t, "combat", combat.ID)
	require.Equal(t, 6, StepCount("TutorialCombat"))

	require.Equal(t, 0, StepCount("PearlHarbor1941"))
}

// TestSonarStepRequiresHoldingV 验证声呐步骤要连续按住 V 一段时间才推进。
// 场景：潜艇章节直接进入最后的「看声呐范围」步骤，选中潜艇后第一帧 ShowSonarRanges=true 表示玩家刚按下 V；
// 中途松开一次，再重新按住并把计时回拨到超过 tutorialSonarHoldTime。
// 预期：刚按下不完成（圈还在画），松开清零，按住够时长后才 Finished；失败意味着声呐范围只显示一帧，
// 玩家还没看清覆盖圈就被翻到完成卡。
// 覆盖：enterStep 直接进入第 5 步，构造并选中一艘潜艇，分「刚按下 / 松开 / 按住够久」观察，断言步数与 finished。
func TestSonarStepRequiresHoldingV(t *testing.T) {
	ms := newControllerTestState()
	submarine := &objUnit.BattleShip{
		Uid: "HA/SS-1", Type: objUnit.ShipTypeSubmarine, CurHP: 100,
		BelongPlayer: faction.HumanAlpha,
	}
	ms.Arena.Ships[submarine.Uid] = submarine
	ms.Interaction.SelectedShips = []string{submarine.Uid}
	controller, err := New("TutorialSubmarine", ms)
	require.NoError(t, err)

	const sonarStep = 4
	controller.enterStep(sonarStep, ms)

	ms.UI.ShowSonarRanges = true
	observeTutorialStep(controller, ms)
	require.Equal(t, sonarStep, controller.StepIndex())
	require.False(t, controller.Finished(), "刚按下 V 不应立即完成")

	ms.UI.ShowSonarRanges = false
	observeTutorialStep(controller, ms)
	require.True(t, controller.sonarHeldSince.IsZero(), "松开 V 后按住计时应清零")
	require.False(t, controller.Finished())

	ms.UI.ShowSonarRanges = true
	observeTutorialStep(controller, ms)
	controller.sonarHeldSince = time.Now().Add(-tutorialSonarHoldTime)
	observeTutorialStep(controller, ms)
	require.True(t, controller.Finished())
}

// TestScoutStepWaitsForTakeoff 验证侦察步骤要等飞机离舰后才推进。
// 场景：航空章节进入航母来源的「派侦察机」步骤（进入时没有手动侦察机），随后出现一架属于航母、仍在甲板滑跑、
// Flight.Phase=taking_off 的手动侦察机，再调用 FinishTakeoff 让它转入巡航。
// 预期：滑跑阶段不推进，转入巡航后才进入下一步；失败意味着 Shift+右键那一帧就翻页，
// 玩家看不到侦察机从甲板起飞。
// 覆盖：enterStep 进入第 3 步，构造航母与归属它的 ScoutManual Plane 并切换 Flight.Phase，
// 两次观察判定断言 stepIndex 停在 2 再推进到 3。
func TestScoutStepWaitsForTakeoff(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialAviation", ms)
	require.NoError(t, err)
	controller.enterStep(2, ms)
	carrier := &objUnit.BattleShip{
		Uid: "carrier", Type: objUnit.ShipTypeAircraftCarrier, CurHP: 100,
		BelongPlayer: faction.HumanAlpha,
	}
	ms.Arena.Ships[carrier.Uid] = carrier

	plane := &objUnit.Plane{
		Uid: "scout", Type: objUnit.PlaneTypeScout, CurHP: 10, TotalHP: 10,
		ScoutManual: true, BelongPlayer: faction.HumanAlpha, BelongShip: carrier.Uid,
	}
	plane.Flight.Phase = objUnit.PlaneFlightPhaseTakingOff
	ms.Arena.PutPlane(plane)

	observeTutorialStep(controller, ms)
	require.Equal(t, 2, controller.StepIndex(), "飞机还在甲板滑跑时不应推进")

	plane.FinishTakeoff()
	observeTutorialStep(controller, ms)
	require.Equal(t, 3, controller.StepIndex())
}

// TestScoutStepRequiresRequestedShipType 验证“战舰也带侦察机”步骤不会把航母派出的侦察机算进去。
// 场景：航空章进入战列舰侦察步骤，先后放入一架归属航母和一架归属战列舰的新起飞手动侦察机。
// 预期：只有战列舰侦察机出现后才推进；失败意味着玩家不操作战列舰、只派航母侦察机也能莫名过关。
// 覆盖：真实 TutorialAviation 第 4 个步骤、carrier/battleship 两种源舰、两架新 UID 的手动侦察机，
// 以两次观察判定分别断言 stepIndex 停在 3 再推进到 4。
func TestScoutStepRequiresRequestedShipType(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialAviation", ms)
	require.NoError(t, err)
	controller.enterStep(3, ms)

	carrier := &objUnit.BattleShip{
		Uid: "carrier", Type: objUnit.ShipTypeAircraftCarrier, CurHP: 100,
		BelongPlayer: faction.HumanAlpha,
	}
	battleship := &objUnit.BattleShip{
		Uid: "battleship", Type: objUnit.ShipTypeBattleShip, CurHP: 100,
		BelongPlayer: faction.HumanAlpha,
	}
	ms.Arena.Ships[carrier.Uid] = carrier
	ms.Arena.Ships[battleship.Uid] = battleship

	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "carrier-scout", Type: objUnit.PlaneTypeScout, CurHP: 10, TotalHP: 10,
		ScoutManual: true, BelongPlayer: faction.HumanAlpha, BelongShip: carrier.Uid,
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 3, controller.StepIndex(), "航母派出的侦察机不应算作战列舰步骤")

	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "battleship-scout", Type: objUnit.PlaneTypeScout, CurHP: 10, TotalHP: 10,
		ScoutManual: true, BelongPlayer: faction.HumanAlpha, BelongShip: battleship.Uid,
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 4, controller.StepIndex())
}

// TestAirfieldStepCompletesOnProductionSwitch 验证机场步骤只在玩家切换生产机型后推进。
// 场景：航空章节进入「陆地机场与生产」步骤，场上有一架 P1 机场，初始生产机型 F4F-3；
// 先保持机型不变调用 Observe，再把 CurProducing 改成 SBD-3 调用 Observe。
// 预期：未切换时停在原步骤，切换后才进入下一步；失败意味着卡片承诺的「选择生产机型」没有被识别。
// 覆盖：enterStep 进入第 5 步，构造 Airfield（Uid/BelongPlayer/CurProducing）放入 Arena；
// 断言进场即选中机场并展开面板，两次观察判定确认 stepIndex 从 4 推进到 5。
func TestAirfieldStepCompletesOnProductionSwitch(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialAviation", ms)
	require.NoError(t, err)

	airfield := &objBuilding.Airfield{
		Uid: "af-1", Pos: objPos.New(70, 22), BelongPlayer: faction.HumanAlpha, CurProducing: "F4F-3",
	}
	ms.Arena.Airfields = map[string]*objBuilding.Airfield{airfield.Uid: airfield}
	ms.View.Camera.Width, ms.View.Camera.Height = 15, 10
	ms.Core.MissionMD.MapCfg = &mapcfg.MapCfg{Width: 128, Height: 128}
	controller.enterStep(4, ms)
	// setup focus-airfield 应把镜头居中到机场（70,22），玩家一进这一步就能看到跑道。
	require.InDelta(t, 62.5, ms.View.Camera.Pos.RX, 1e-6)
	require.InDelta(t, 17, ms.View.Camera.Pos.RY, 1e-6)
	require.Equal(t, airfield.Uid, ms.Interaction.SelectedAirfieldUid, "机场步骤应自动选中机场")
	require.True(t, ms.UI.SidebarExpanded, "选中机场后应展开单位面板")

	observeTutorialStep(controller, ms)
	require.Equal(t, 4, controller.StepIndex(), "未切换生产机型时不应推进")

	airfield.CurProducing = "SBD-3"
	observeTutorialStep(controller, ms)
	require.Equal(t, 5, controller.StepIndex())
}

// TestCombatEnemyHitCompletionFiltersWeaponAndActor 验证敌舰命中按武器与攻击者筛选，且不认步骤前的旧记录。
// 场景：战斗章节进入「对舰鱼雷」步骤（基线 Tick=200），先写入一条 200 帧的旧炮弹命中，
// 再写入 201 帧的飞机鱼雷命中，最后写入 202 帧的舰船鱼雷命中。
// 预期：旧记录与飞机鱼雷都不推进（actor=ship），只有舰船鱼雷命中后步骤前进；失败意味着
// 教学会被历史命中或舰载机鱼雷提前完成。
// 覆盖：enterStep 进入第 3 步，逐条追加 Stats.BattleLog 后 Observe，断言 stepIndex 2 → 3。
func TestCombatEnemyHitCompletionFiltersWeaponAndActor(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	ms.Core.SimTick = 200
	controller.enterStep(2, ms)

	// 步骤开始前（同一帧）的炮弹命中：不能算本步骤的战果。
	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 200, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
		Action: state.BattleLogShipHit, Hit: objUnit.HitInfo{WeaponType: "shell"},
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 2, controller.StepIndex())

	// 飞机投下的鱼雷命中：actor 不是舰船，不满足「对舰鱼雷」步骤。
	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 201, ActorPlayer: faction.HumanAlpha, ActorIsPlane: true,
		TargetPlayer: faction.ComputerAlpha, Action: state.BattleLogShipHit,
		Hit: objUnit.HitInfo{WeaponType: "torpedo"},
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 2, controller.StepIndex())

	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 202, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
		Action: state.BattleLogShipHit, Hit: objUnit.HitInfo{WeaponType: "torpedo"},
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 3, controller.StepIndex())
}

// TestCombatPlaneShotDownCompletion 验证对空步骤只认我方击落敌机的战况。
// 场景：进入「对空拦截」步骤（0-based 5，基线 Tick=400），依次写入敌机坠毁、我方飞机被击落、
// 我方舰船防空击落敌机三条记录。
// 预期：前两条不推进，第三条才完成；失败意味着一架坠毁敌机或我方损失也能让教学过关。
// 覆盖：enterStep 进入第 5 步，逐条追加 BattleLog 后 Observe，断言 stepIndex 5 → 6（完成）。
func TestCombatPlaneShotDownCompletion(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	ms.Core.SimTick = 400
	controller.enterStep(5, ms)

	// 敌机自行坠毁：Action 不是 shotDown，且没有攻击者。
	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 401, TargetPlayer: faction.ComputerAlpha, TargetIsPlane: true,
		Action: state.BattleLogPlaneLost,
	})
	// 我方飞机被敌机击落：我方是受害者，不算「击落敌机」。
	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 402, ActorPlayer: faction.ComputerAlpha, TargetPlayer: faction.HumanAlpha,
		TargetIsPlane: true, Action: state.BattleLogPlaneShotDown,
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 5, controller.StepIndex())

	// 我方舰船防空击落敌机。
	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 403, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
		TargetIsPlane: true, Action: state.BattleLogPlaneShotDown,
	})
	observeTutorialStep(controller, ms)
	require.True(t, controller.Finished())
}

// TestCombatDisarmSetupSilencesEnemy 验证战斗教学的 welcome 步骤会关闭敌方武器。
// 场景：场上有一艘 P1 舰与一艘 P2 靶舰，进入带 disarm-enemy 的欢迎步骤。
// 预期：P2 舰的主炮 / 副炮 / 防空 / 鱼雷 / 火箭全部置为禁用，P1 舰不受影响；
// 失败意味着靶舰会还击，教学可能被打断。
// 覆盖：enterStep(0) 后断言双方 Weapon 的 Disabled 标志。
func TestCombatDisarmSetupSilencesEnemy(t *testing.T) {
	ms := newControllerTestState()
	enemy := addControllerTestShip(ms, "CA/enemy", objPos.New(30, 30))
	enemy.BelongPlayer = faction.ComputerAlpha
	ally := addControllerTestShip(ms, "HA/ally", objPos.New(20, 30))

	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	controller.enterStep(0, ms)

	for _, disabled := range []bool{
		enemy.Weapon.MainGunDisabled, enemy.Weapon.SecondaryGunDisabled,
		enemy.Weapon.AntiAircraftGunDisabled, enemy.Weapon.TorpedoDisabled, enemy.Weapon.RocketDisabled,
	} {
		require.True(t, disabled, "敌方靶舰的所有武器都应被关闭")
	}
	if ally.Weapon.MainGunDisabled || ally.Weapon.TorpedoDisabled {
		t.Fatal("己方舰船不应被 disarm-enemy 影响")
	}
}

// TestCombatASWDepthChargeCompletion 验证反潜步骤只认我方舰船投下的深弹命中。
// 场景：战斗章节进入第 2 步（0-based 1）「反潜深弹」（基线 Tick=600），先写一条 601 帧炮弹命中，
// 再写一条 602 帧舰载机深弹命中，最后写 603 帧驱逐舰深弹命中。
// 预期：炮弹与飞机投弹都不推进，只有 actor=ship、weapon=depth_charge 的命中才进入下一步；失败意味着
// 反潜步骤会被普通炮击或航空深弹提前完成。
// 覆盖：enterStep(1)，逐条追加 BattleLog 后 Observe，断言 stepIndex 1 → 2。
func TestCombatASWDepthChargeCompletion(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	ms.Core.SimTick = 600
	controller.enterStep(1, ms)

	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 601, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
		Action: state.BattleLogShipHit, Hit: objUnit.HitInfo{WeaponType: "shell"},
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 1, controller.StepIndex(), "普通炮弹命中不应完成反潜步骤")

	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 602, ActorPlayer: faction.HumanAlpha, ActorIsPlane: true,
		TargetPlayer: faction.ComputerAlpha, Action: state.BattleLogShipHit,
		Hit: objUnit.HitInfo{WeaponType: "depth_charge"},
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 1, controller.StepIndex(), "飞机投下的深弹不算舰船反潜")

	ms.Stats.BattleLog = append(ms.Stats.BattleLog, state.BattleLogEntry{
		Tick: 603, ActorPlayer: faction.HumanAlpha, TargetPlayer: faction.ComputerAlpha,
		Action: state.BattleLogShipHit, Hit: objUnit.HitInfo{WeaponType: "depth_charge"},
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 2, controller.StepIndex())
}

// TestCombatRevealSubmarinesSetup 验证反潜教学进入欢迎步骤时就会点亮敌方潜艇。
// 场景：场上有一艘 P2 水下潜艇，玩家进入带 reveal-submarines 的 TutorialCombat welcome 步骤；
// 若等到第一帧声呐刷新再点亮，主炮/鱼雷可能先朝运输舰开火，后面的鱼雷步骤会被 90 秒装填卡住。
// 预期：进入第 0 步后 CanSeeShip(HumanAlpha, sub) 为 true，Detection 的 UntilTick 大于当前 SimTick；
// 失败意味着潜艇仍隐藏，反潜步骤无法稳定开始。
// 覆盖：构造 DiveStateSubmerged 的 P2 潜艇，New + enterStep(0) 后断言可见性与探测到期拍。
func TestCombatRevealSubmarinesSetup(t *testing.T) {
	ms := newControllerTestState()
	sub := addControllerTestShip(ms, "CA/SS-1", objPos.New(30, 30))
	sub.BelongPlayer = faction.ComputerAlpha
	sub.Type = objUnit.ShipTypeSubmarine
	sub.Submarine.DiveState = objUnit.DiveStateSubmerged

	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	controller.enterStep(0, ms)

	require.True(t, ms.CanSeeShip(faction.HumanAlpha, sub), "welcome 步骤应提前点亮敌方潜艇")
	detection, ok := sub.Detection(faction.HumanAlpha)
	require.True(t, ok)
	require.Greater(t, detection.UntilTick, ms.Core.SimTick)
}

// TestCombatAirStrikeSetupAndCompletion 验证航空攻击步骤会替航母指定目标，并在舰载机受命后完成。
// 场景：战斗章节进入第 5 步（0-based 4）「航空攻击」，场上有一艘己方航母和一艘最近敌舰；
// setup order-air-strike 应把航母 AttackTarget 指向该敌舰，随后放入一架已锁定该敌舰的舰载机。
// 预期：航母已拿到攻击目标，舰载机受命后步骤推进到下一步；失败意味着航母不会自动派机，
// 或空袭判定不认 CurAttackTarget。
// 覆盖：enterStep(4) 触发 setup 并断言 AttackTarget；构造带 CurAttackTarget 的 Plane 后 Observe
// 断言 stepIndex 4 → 5。
func TestCombatAirStrikeSetupAndCompletion(t *testing.T) {
	ms := newControllerTestState()
	enemy := addControllerTestShip(ms, "CA/enemy", objPos.New(30, 30))
	enemy.BelongPlayer = faction.ComputerAlpha
	carrier := &objUnit.BattleShip{
		Uid: "HA/CV-1", Name: "essex", Type: objUnit.ShipTypeAircraftCarrier,
		CurHP: 100, CurPos: objPos.New(20, 30), BelongPlayer: faction.HumanAlpha,
		Aircraft: objUnit.ShipAircraft{HasPlane: true},
	}
	ms.Arena.Ships[carrier.Uid] = carrier

	controller, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	controller.enterStep(4, ms)
	require.Equal(t, enemy.Uid, carrier.AttackTarget, "setup 应给航母指定最近的敌舰")

	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "HA/TBF-1", Type: objUnit.PlaneTypeTorpedoBomber, CurHP: 10,
		BelongPlayer: faction.HumanAlpha, CurAttackTarget: enemy.Uid,
	})
	observeTutorialStep(controller, ms)
	require.Equal(t, 5, controller.StepIndex())
}

// TestControllerNextMissionTracksTutorialOrder 验证完成卡按教学列表顺序给出下一关。
// 场景：首章完成后应能直接进入第二章；航空章完成后进入新的反潜直升机章；最后一章完成后没有下一关。
// 预期：TutorialBasicControls 的 NextMission 为 TutorialFormation，View(ms).HasNext 与 Succeeded 为 true；
// TutorialAviation 指向 TutorialHelicopterASW，后者指向 TutorialReinforce；TutorialCombat 的 NextMission 为空，
// View(ms).HasNext 为 false、Succeeded 为 true；
// 失败意味着顺序错位、末章仍在招下一关，或最终完成卡没有进入成功样式。
// 覆盖：用同一份测试状态分别 New 四个真实脚本，直接查 NextMission 与完成态 View 的 HasNext/Succeeded。
func TestControllerNextMissionTracksTutorialOrder(t *testing.T) {
	ms := newControllerTestState()

	first, err := New("TutorialBasicControls", ms)
	require.NoError(t, err)
	require.Equal(t, "TutorialFormation", first.NextMission())
	first.finished = true
	firstView := first.View(ms)
	require.True(t, firstView.HasNext)
	require.True(t, firstView.Succeeded)

	aviation, err := New("TutorialAviation", ms)
	require.NoError(t, err)
	require.Equal(t, "TutorialHelicopterASW", aviation.NextMission())

	helicopter, err := New("TutorialHelicopterASW", ms)
	require.NoError(t, err)
	require.Equal(t, "TutorialReinforce", helicopter.NextMission())

	last, err := New("TutorialCombat", ms)
	require.NoError(t, err)
	require.Empty(t, last.NextMission())
	last.finished = true
	lastView := last.View(ms)
	require.False(t, lastView.HasNext)
	require.True(t, lastView.Succeeded)

	// 「下一关」按钮：有下一关时进入下一关，末章则退回教学列表。
	first.completeOrAdvance()
	require.Equal(t, ExitNext, first.ExitKind())
	last.completeOrAdvance()
	require.Equal(t, ExitCompleted, last.ExitKind())
}

// TestIntroCardDoesNotAutoAdvance 验证章节介绍卡不会按墙钟自动跳走。
// 场景：潜艇教学第一步是 info 介绍卡，把开始时间回拨一分钟模拟玩家长时间阅读；此时调用 HandleInput。
// 预期：卡片仍停在 step 0 且继续独占本帧输入；失败意味着慢读玩家还没点「开始/下一步」就被带进操作步。
// 覆盖：New("TutorialSubmarine") 后修改 stepStartedAt 并调用 HandleInput，断言 stepIndex 与 Mode 不变。
func TestIntroCardDoesNotAutoAdvance(t *testing.T) {
	ms := newControllerTestState()
	controller, err := New("TutorialSubmarine", ms)
	require.NoError(t, err)
	require.Equal(t, 0, controller.stepIndex)
	require.Equal(t, ModeInfo, controller.currentStep().Mode)

	controller.stepStartedAt = time.Now().Add(-time.Minute)
	require.True(t, controller.HandleInput(ms))
	require.Equal(t, 0, controller.stepIndex, "介绍卡必须等待玩家明确继续")
	require.Equal(t, ModeInfo, controller.currentStep().Mode)
}

// TestCardHiddenDoesNotConsumeInputWhileFullScreenPanelOpen 验证全屏终端或暂停战报盖住教学卡时，教学层不再吞掉输入。
// 场景：基础章停在信息卡，依次把任务状态设为运行中、暂停、暂停并打开战报、终端；后两种状态绘制层本就不画教学卡。
// 预期：仅后两种 CardHidden 为 true 且 HandleInput 返回 false；前两种仍由信息卡独占输入返回 true。
// 失败意味着不可见的教学卡还在屏幕底部偷走点击，玩家会以为全屏界面按钮失灵。
// 覆盖：表驱动四种 MissionStatus/PauseStats 组合，断言 tutorial.CardHidden 与 HandleInput 的返回值。
func TestCardHiddenDoesNotConsumeInputWhileFullScreenPanelOpen(t *testing.T) {
	cases := []struct {
		name       string
		status     state.MissionStatus
		pauseStats bool
		hidden     bool
		consume    bool
	}{
		{name: "running", status: state.MissionRunning, hidden: false, consume: true},
		{name: "pause panel", status: state.MissionPaused, hidden: false, consume: true},
		{name: "pause stats", status: state.MissionPaused, pauseStats: true, hidden: true, consume: false},
		{name: "terminal", status: state.MissionInTerminal, hidden: true, consume: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ms := newControllerTestState()
			ms.Core.MissionStatus = tc.status
			ms.UI.PauseStats = tc.pauseStats
			controller, err := New("TutorialBasicControls", ms)
			require.NoError(t, err)
			require.Equal(t, tc.hidden, CardHidden(ms))
			require.Equal(t, tc.consume, controller.HandleInput(ms))
		})
	}
}

// TestCompletionReinforceRallySetRequiresChangedRally 验证增援点集结点变化才算完成。
// 场景：增援教学最后一步要求选中己方增援点后右键改集结点；刚进入步骤时集结点未变，
// 玩家改到另一格海面后才应推进，敌方增援点变化不算。
// 预期：初始为 false；己方集结点从 (1,1) 改到 (2,3) 后为 true。
// 覆盖：构造一个己方增援点并 capture 基线，先后用原集结点与新集结点调用 completionMet。
func TestCompletionReinforceRallySetRequiresChangedRally(t *testing.T) {
	ms := newControllerTestState()
	rp := objBuilding.NewReinforcePoint(
		objPos.New(1, 1), 0, objPos.New(1, 1),
		faction.HumanAlpha, 1, []string{"johnston"},
	)
	rp.Uid = "rp-1"
	ms.Arena.ReinforcePoints = map[string]*objBuilding.ReinforcePoint{"rp-1": rp}

	controller := &Controller{baseline: capture(ms)}
	completion := Completion{Kind: CompletionReinforceRallySet}
	require.False(t, controller.completionMet(completion, ms))

	rp.SetRallyPos(objPos.New(2, 3))
	require.True(t, controller.completionMet(completion, ms))
}
