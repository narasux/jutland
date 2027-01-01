package manager

import (
	"strings"
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/targeting"
)

// registerAlertTestBomber 注册测试用俯冲轰炸机模板（目标类型为舰船）。
func registerAlertTestBomber(t *testing.T) {
	t.Helper()
	const name = "test-alert-bomber"
	oldTemplate, hadTemplate := objUnit.PlaneMap[name]
	objUnit.PlaneMap[name] = &objUnit.Plane{
		Name:   name,
		Type:   objUnit.PlaneTypeDiveBomber,
		Weapon: objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{}}},
	}
	t.Cleanup(func() {
		if hadTemplate {
			objUnit.PlaneMap[name] = oldTemplate
		} else {
			delete(objUnit.PlaneMap, name)
		}
	})
}

// newAlertTestManager 创建单机场（库存 1 架测试轰炸机）的任务管理器。
func newAlertTestManager(t *testing.T) (*MissionManager, *objBuilding.Airfield) {
	t.Helper()
	registerAlertTestBomber(t)

	af := objBuilding.NewAirfield(
		objPos.New(50, 50), 0, 6, 0.8, faction.HumanAlpha, 0,
		[]objUnit.PlaneGroup{{Name: "test-alert-bomber", MaxCount: 2}},
	)
	af.StockPlane("test-alert-bomber")
	ms := &state.MissionState{
		Arena: state.MissionArenaState{
			Airfields: map[string]*objBuilding.Airfield{af.Uid: af},
			Planes:    map[string]*objUnit.Plane{},
			Ships:     map[string]*objUnit.BattleShip{},
		},
	}
	return &MissionManager{state: ms, instructionSet: NewInstructionSet()}, af
}

// refreshAlertTargetPlan 为同步测试显式构建一次计划，避免测试依赖后台 goroutine 时序。
func refreshAlertTargetPlan(manager *MissionManager) {
	manager.simTick++
	manager.targetingPlan = targeting.BuildPlan(manager.buildTargetingSnapshot())
	manager.targetingDirty = false
	manager.clampTargetingCursors()
}

func updateAirfieldAlertLaunchWithTargetPlan(manager *MissionManager) {
	refreshAlertTargetPlan(manager)
	manager.updateAirfieldAlertLaunch()
}

// TestAirfieldDisabledNoAlertLaunch 验证停用机场不自动起飞，恢复启用后立即警戒起飞。
// 场景：单机场库存 1 架 test-alert-bomber，af.Disabled=true 时场上放一艘 (90,90) 的敌舰，同步刷新目标计划后调用 updateAirfieldAlertLaunch；再置
// Disabled=false 重跑。
// 预期：停用期间 Arena.Planes 为 0；重新启用后为 1 架。
// 覆盖：Airfield.CanAlertLaunch 的 !Disabled 前置判定与警戒起飞主循环。
func TestAirfieldDisabledNoAlertLaunch(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	manager, af := newAlertTestManager(t)
	af.Disabled = true
	manager.state.Arena.Ships["enemy-ship"] = &objUnit.BattleShip{
		Uid:          "enemy-ship",
		CurHP:        100,
		CurPos:       objPos.New(90, 90),
		BelongPlayer: faction.ComputerAlpha,
	}
	updateAirfieldAlertLaunchWithTargetPlan(manager)
	if len(manager.state.Arena.Planes) != 0 {
		t.Fatalf("disabled airfield should stay parked, planes = %d", len(manager.state.Arena.Planes))
	}

	af.Disabled = false
	updateAirfieldAlertLaunchWithTargetPlan(manager)
	if len(manager.state.Arena.Planes) != 1 {
		t.Fatalf("re-enabled airfield should launch, planes = %d", len(manager.state.Arena.Planes))
	}
}

// TestAirfieldAlertLaunchWithoutRadius 验证机场不设警戒范围：无敌人时待命，远处敌舰出现即起飞攻击。
// 场景：单机场库存 1 架轰炸机；先无敌人同步刷新计划并更新，再在 (90,90)（距机场 (50,50) 约 56.6 格）加一艘敌舰重跑。
// 预期：无敌人时 0 架起飞且库存 CurCount=1；敌舰出现后 1 架起飞、库存归 0，并生成一条 NamePlaneAttack 指令。
// 覆盖：updateAirfieldAlertLaunch 消费 targetingPlan 的对舰队列，不按距离过滤。
func TestAirfieldAlertLaunchWithoutRadius(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	// 无敌人：不起飞
	manager, af := newAlertTestManager(t)
	updateAirfieldAlertLaunchWithTargetPlan(manager)
	if len(manager.state.Arena.Planes) != 0 {
		t.Fatalf("no enemy should keep planes parked, got %d airborne", len(manager.state.Arena.Planes))
	}
	if af.Aircraft.Groups[0].CurCount != 1 {
		t.Fatalf("stock = %d, want 1 while parked", af.Aircraft.Groups[0].CurCount)
	}

	// 远处出现敌舰：不限距离，立即起飞并下达攻击指令
	enemyShip := &objUnit.BattleShip{
		Uid:          "enemy-ship",
		CurHP:        100,
		CurPos:       objPos.New(90, 90),
		BelongPlayer: faction.ComputerAlpha,
	}
	manager.state.Arena.Ships[enemyShip.Uid] = enemyShip
	updateAirfieldAlertLaunchWithTargetPlan(manager)

	if len(manager.state.Arena.Planes) != 1 {
		t.Fatalf("enemy ship should trigger takeoff, got %d planes", len(manager.state.Arena.Planes))
	}
	if af.Aircraft.Groups[0].CurCount != 0 {
		t.Fatalf("stock = %d, want 0 after takeoff", af.Aircraft.Groups[0].CurCount)
	}
	var attack instr.Instruction
	for _, item := range manager.instructionSet.Items() {
		if strings.Contains(item.Uid(), instr.NamePlaneAttack) {
			attack = item
			break
		}
	}
	if attack == nil {
		t.Fatal("takeoff should come with a plane attack instruction")
	}
}

// TestAirfieldAlertLaunchDecoupledTargets 验证对空/对舰两路择敌互不阻塞。
// 场景：单轰炸机机场分三种局面：(a) 滑跑中的敌机 + (90,90) 敌舰；(b) 巡航敌机 (52,52) + 敌舰；(c) 只有巡航敌机。
// 预期：(a) 地面敌机不触发警戒，轰炸机照常起飞打舰，Planes=2（1 敌 + 1 我）；(b) 空中敌机不阻塞，库存归 0、Planes=2；(c) 轰炸机无机可拦且无舰可打，保持库存 1、Planes=1。
// 覆盖：BuildPlan 只收录巡航敌机、takeOffFromBase 按编组 TargetType 分流、轰炸机不拦截制空目标。
func TestAirfieldAlertLaunchDecoupledTargets(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	enemyShip := &objUnit.BattleShip{
		Uid:          "enemy-ship",
		CurHP:        100,
		CurPos:       objPos.New(90, 90),
		BelongPlayer: faction.ComputerAlpha,
	}
	airEnemy := func() *objUnit.Plane {
		return &objUnit.Plane{
			Uid:          "air-enemy",
			CurHP:        10,
			CurPos:       objPos.New(52, 52),
			Flight:       objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
			BelongPlayer: faction.ComputerAlpha,
		}
	}

	// 地面敌机不触发警戒（滑跑中的敌机 + 敌舰：应转而打舰）
	manager, af := newAlertTestManager(t)
	manager.state.Arena.Planes["ground-enemy"] = &objUnit.Plane{
		Uid:          "ground-enemy",
		CurHP:        10,
		CurPos:       objPos.New(52, 52),
		Flight:       objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseTakingOff},
		BelongPlayer: faction.ComputerAlpha,
	}
	manager.state.Arena.Ships[enemyShip.Uid] = enemyShip
	updateAirfieldAlertLaunchWithTargetPlan(manager)
	if len(manager.state.Arena.Planes) != 2 { // 1 架滑跑敌机 + 1 架我方起飞
		t.Fatalf("ground enemy should not block launch, planes = %d", len(manager.state.Arena.Planes))
	}

	// 空中敌机 + 敌舰同时存在：轰炸机不受敌机阻塞，照常出击敌舰
	manager, af = newAlertTestManager(t)
	manager.state.Arena.Ships[enemyShip.Uid] = enemyShip
	manager.state.Arena.Planes[airEnemy().Uid] = airEnemy()
	updateAirfieldAlertLaunchWithTargetPlan(manager)
	if af.Aircraft.Groups[0].CurCount != 0 {
		t.Fatalf("air enemy must not pin bombers down, stock = %d", af.Aircraft.Groups[0].CurCount)
	}
	if len(manager.state.Arena.Planes) != 2 { // 1 架空中敌机 + 1 架我方轰炸机
		t.Fatalf(
			"bombers should still strike ships with air enemy around, planes = %d",
			len(manager.state.Arena.Planes),
		)
	}

	// 只有空中敌机（无敌舰）：本场只有轰炸机，无机可拦，保持待命
	manager, af = newAlertTestManager(t)
	manager.state.Arena.Planes[airEnemy().Uid] = airEnemy()
	updateAirfieldAlertLaunchWithTargetPlan(manager)
	if af.Aircraft.Groups[0].CurCount != 1 {
		t.Fatalf("bomber airfield with no ship target should stay parked, stock = %d", af.Aircraft.Groups[0].CurCount)
	}
	if len(manager.state.Arena.Planes) != 1 {
		t.Fatalf("bomber should not launch against air target, planes = %d", len(manager.state.Arena.Planes))
	}
}

// TestAirfieldAlertLaunchSplitByTargetType 验证战斗机+轰炸机混编机场按目标类型分流，一波同时升空。
// 场景：机场两组各 1 架（test-alert-fighter、test-alert-bomber），场上同时有 (52,52) 的巡航敌机与 (90,90) 的敌舰，同步刷新计划后跑一次
// updateAirfieldAlertLaunch。
// 预期：战斗机 1 架、轰炸机 1 架起飞，两组 CurCount 均为 0；PlaneAttack 指令同时包含 air-enemy 与 enemy-ship。
// 覆盖：updateAirfieldAlertLaunch 每基地最多连发 2 架、takeOffFromBase 的目标类型轮转与指令按 targetType 分流。
func TestAirfieldAlertLaunchSplitByTargetType(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	registerAlertTestBomber(t)
	const fighterName = "test-alert-fighter"
	oldTemplate, hadTemplate := objUnit.PlaneMap[fighterName]
	objUnit.PlaneMap[fighterName] = &objUnit.Plane{
		Name:   fighterName,
		Type:   objUnit.PlaneTypeFighter,
		Weapon: objUnit.PlaneWeapon{Guns: []*objUnit.Gun{{}}},
	}
	t.Cleanup(func() {
		if hadTemplate {
			objUnit.PlaneMap[fighterName] = oldTemplate
		} else {
			delete(objUnit.PlaneMap, fighterName)
		}
	})

	af := objBuilding.NewAirfield(
		objPos.New(50, 50), 0, 6, 0.8, faction.HumanAlpha, 0,
		[]objUnit.PlaneGroup{
			{Name: fighterName, MaxCount: 2},
			{Name: "test-alert-bomber", MaxCount: 2},
		},
	)
	af.StockPlane(fighterName)
	af.StockPlane("test-alert-bomber")
	ms := &state.MissionState{
		Arena: state.MissionArenaState{
			Airfields: map[string]*objBuilding.Airfield{af.Uid: af},
			Planes:    map[string]*objUnit.Plane{},
			Ships:     map[string]*objUnit.BattleShip{},
		},
	}
	manager := &MissionManager{state: ms, instructionSet: NewInstructionSet()}

	enemyShip := &objUnit.BattleShip{
		Uid:          "enemy-ship",
		CurHP:        100,
		CurPos:       objPos.New(90, 90),
		BelongPlayer: faction.ComputerAlpha,
	}
	manager.state.Arena.Ships[enemyShip.Uid] = enemyShip
	manager.state.Arena.Planes["air-enemy"] = &objUnit.Plane{
		Uid:          "air-enemy",
		CurHP:        10,
		CurPos:       objPos.New(52, 52),
		Flight:       objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		BelongPlayer: faction.ComputerAlpha,
	}
	updateAirfieldAlertLaunchWithTargetPlan(manager)

	fighters, bombers := 0, 0
	for _, plane := range manager.state.Arena.Planes {
		switch plane.Name {
		case fighterName:
			fighters++
		case "test-alert-bomber":
			bombers++
		}
	}
	if fighters != 1 || bombers != 1 {
		t.Fatalf("expected 1 fighter + 1 bomber launched, got %d fighters + %d bombers", fighters, bombers)
	}
	if af.Aircraft.Groups[0].CurCount != 0 || af.Aircraft.Groups[1].CurCount != 0 {
		t.Fatalf("both groups should be airborne, stock = %d/%d",
			af.Aircraft.Groups[0].CurCount, af.Aircraft.Groups[1].CurCount)
	}
	// 指令按目标类型分流：战斗机攻击空中敌机，轰炸机攻击敌舰
	var attacks []string
	for _, item := range manager.instructionSet.Items() {
		if strings.Contains(item.Uid(), instr.NamePlaneAttack) {
			attacks = append(attacks, item.String())
		}
	}
	hasTarget := func(uid string) bool {
		for _, text := range attacks {
			if strings.Contains(text, uid) {
				return true
			}
		}
		return false
	}
	if !hasTarget("air-enemy") || !hasTarget("enemy-ship") {
		t.Fatalf("attack instructions should target both air enemy and ship, got %v", attacks)
	}
}
