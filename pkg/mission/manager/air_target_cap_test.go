package manager

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/targeting"
)

// registerCapTestFighter 注册一张临时战斗机模板，测试结束自动清掉。
func registerCapTestFighter(t *testing.T, name string) {
	t.Helper()
	old, had := objUnit.PlaneMap[name]
	objUnit.PlaneMap[name] = &objUnit.Plane{
		Name: name, Type: objUnit.PlaneTypeFighter,
		Weapon: objUnit.PlaneWeapon{Guns: []*objUnit.Gun{{}}},
	}
	t.Cleanup(func() {
		if had {
			objUnit.PlaneMap[name] = old
			return
		}
		delete(objUnit.PlaneMap, name)
	})
}

// newAirCapTestManager 造一个「一架可见敌机 + n 架己方战斗机」的最小调度环境。
// 基地队列只放这一架敌机，模拟迷雾下只有一架侦察机可见的局面。
func newAirCapTestManager(t *testing.T, fighters int) (*MissionManager, string) {
	t.Helper()
	const fighterName = "cap-test-fighter"
	registerCapTestFighter(t, fighterName)

	enemy := &objUnit.Plane{
		Uid: "enemy-plane", Name: fighterName, Type: objUnit.PlaneTypeFighter,
		CurHP: 20, RemainRange: 100, BelongPlayer: faction.ComputerAlpha,
		CurPos: objPos.NewR(5, 5), Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
	planes := map[string]*objUnit.Plane{enemy.Uid: enemy}
	for idx := 0; idx < fighters; idx++ {
		uid := fmt.Sprintf("friendly-%02d", idx)
		planes[uid] = &objUnit.Plane{
			Uid: uid, Name: fighterName, Type: objUnit.PlaneTypeFighter,
			CurHP: 20, RemainRange: 100, BelongPlayer: faction.HumanAlpha,
			BelongShip: "carrier", CurPos: objPos.NewR(5, 5),
			Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		}
	}
	manager := &MissionManager{
		state:          &state.MissionState{Arena: state.MissionArenaState{Planes: planes}},
		instructionSet: NewInstructionSet(),
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{
				"carrier": {
					object.TypePlane: {{UID: enemy.Uid, TargetType: object.TypePlane}},
				},
			},
		},
		targetingCursors: map[string]map[object.Type]int{},
	}
	return manager, enemy.Uid
}

// countAirAttackers 统计己方飞机里拿到攻击指令的架数与转入巡逻的架数。
// 指令集是调度层的唯一事实来源：CurAttackTarget 要等 PlaneAttack 执行那一拍才同步。
func countAirAttackers(t *testing.T, m *MissionManager) (attackers, patrolling int) {
	t.Helper()
	for uid, plane := range m.state.Arena.Planes {
		if plane.BelongPlayer != faction.HumanAlpha {
			continue
		}
		if m.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneAttack, uid)) {
			attackers++
			continue
		}
		if m.instructionSet.Exists(instr.GenInstrUid(instr.NamePlanePatrol, uid)) {
			patrolling++
		}
	}
	return attackers, patrolling
}

// TestAirTargetCapSendsSurplusFightersOnPatrol 验证同一架敌机最多被 maxAirAttackersPerTarget=4 架追击，多出的战斗机转巡逻。
// 场景：基地队列只有 1 架可见敌机，7 架（4+3）己方战斗机同处 (5,5) 巡航，跑一帧 updatePlaneAttackOrReturn。
// 预期：4 架拿到 PlaneAttack 指令，3 架拿到 PlanePatrol 指令。
// 覆盖：nextTargetUIDForPlane 的 targetHasSlotFor 名额检查，以及无目标战斗机挂 PlanePatrol 的分支。
func TestAirTargetCapSendsSurplusFightersOnPatrol(t *testing.T) {
	const surplus = 3
	manager, _ := newAirCapTestManager(t, maxAirAttackersPerTarget+surplus)

	manager.updatePlaneAttackOrReturn()

	attackers, patrolling := countAirAttackers(t, manager)
	if attackers != maxAirAttackersPerTarget {
		t.Fatalf("attackers = %d, want %d", attackers, maxAirAttackersPerTarget)
	}
	if patrolling != surplus {
		t.Fatalf("patrolling = %d, want %d", patrolling, surplus)
	}
}

// TestUpdatePlaneAttackOrReturnReleasesSurplusAttackers 验证已经围在同一架敌机上的超编飞机要拆开重新分配。
// 场景：5 架战斗机全部 CurAttackTarget=enemy 且已挂 PlaneAttack 指令（模拟旧存档 20+ 架围殴一架侦察机的围攻，此处用 5 架触发上限），跑一帧
// updatePlaneAttackOrReturn。
// 预期：attackers 回落到 maxAirAttackersPerTarget=4，patrolling=1（多出那架转巡逻）。
// 覆盖：releaseSurplusAirAttackers 按 targetAttackerLoads 回收名额，Remove 指令并清空 CurAttackTarget 后重新分配。
func TestUpdatePlaneAttackOrReturnReleasesSurplusAttackers(t *testing.T) {
	const fighters = 5
	manager, enemyUid := newAirCapTestManager(t, fighters)

	// 先让全部战斗机都锁定这架敌机，模拟围攻已经形成。
	for uid, plane := range manager.state.Arena.Planes {
		if plane.BelongPlayer != faction.HumanAlpha {
			continue
		}
		plane.CurAttackTarget = enemyUid
		manager.instructionSet.Add(instr.NewPlaneAttack(uid, object.TypePlane, enemyUid))
	}

	manager.updatePlaneAttackOrReturn()

	attackers, patrolling := countAirAttackers(t, manager)
	if attackers != maxAirAttackersPerTarget {
		t.Fatalf("attackers after rebalance = %d, want %d", attackers, maxAirAttackersPerTarget)
	}
	if patrolling != fighters-maxAirAttackersPerTarget {
		t.Fatalf("patrolling after rebalance = %d, want %d", patrolling, fighters-maxAirAttackersPerTarget)
	}
}

// TestPatrollingFighterLeavesPatrolForNewTarget 验证巡逻中的战斗机发现新目标后脱离巡逻转入攻击。
// 场景：1 架战斗机在 (5,5)，先挂 PlanePatrol；基地队列有 1 架敌机，跑一帧 updatePlaneAttackOrReturn。
// 预期：存在 PlaneAttack 指令，且 PlanePatrol 指令已被移除。
// 覆盖：updatePlaneAttackOrReturn 的巡逻分支——拿到目标后 Remove(patrolUid) 并 Add(PlaneAttack)。
func TestPatrollingFighterLeavesPatrolForNewTarget(t *testing.T) {
	manager, _ := newAirCapTestManager(t, 1)
	lone := manager.state.Arena.Planes["friendly-00"]
	manager.instructionSet.Add(instr.NewPlanePatrol(lone.Uid))

	manager.updatePlaneAttackOrReturn()

	if !manager.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneAttack, lone.Uid)) {
		t.Fatal("巡逻中的战斗机发现目标后应该转入攻击")
	}
	if manager.instructionSet.Exists(instr.GenInstrUid(instr.NamePlanePatrol, lone.Uid)) {
		t.Fatal("战斗机拿到目标后不该继续挂着巡逻指令")
	}
}

// TestSurplusAirAttackerReleaseKeepsTakingOffFightersMoving 验证名额回收不会拆掉滑跑中飞机的攻击指令，否则它们永远停在跑道/舰尾。
// 场景：机场与航母各放飞 maxAirAttackersPerTarget+2=6 架仍处 PlaneFlightPhaseTakingOff 的战斗机，全部认领同一架敌机；先调 releaseSurplusAirAttackers，
// 再执行 900 帧 instructionSet.ExecAll + updatePlaneAttackOrReturn。
// 预期：回收后每架滑跑机仍保留 PlaneAttack 指令；900 帧后没有飞机仍处于 TakingOff（全部离地转巡航）。
// 覆盖：releaseSurplusAirAttackers 跳过 !IsCruising 的飞机，以及攻击指令的 UpdateTakeoff 分支持续推滑跑（机场停跑道、航母卡舰尾的回归）。
func TestSurplusAirAttackerReleaseKeepsTakingOffFightersMoving(t *testing.T) {
	const fighterName = "cap-test-takeoff-fighter"
	registerCapTestFighter(t, fighterName)
	// 模板默认没有速度/生命，这里补上真实战斗机的数值，才能观察滑跑是否推进。
	objUnit.PlaneMap[fighterName].TotalHP = 20
	objUnit.PlaneMap[fighterName].CurHP = 20
	objUnit.PlaneMap[fighterName].MaxSpeed = 0.05
	objUnit.PlaneMap[fighterName].Acceleration = 0.01
	objUnit.PlaneMap[fighterName].RotateSpeed = 6
	objUnit.PlaneMap[fighterName].RemainRange = 100

	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	testCases := []struct {
		name  string
		build func() (objUnit.AircraftBase, *state.MissionState)
	}{
		{
			name: "airfield",
			build: func() (objUnit.AircraftBase, *state.MissionState) {
				// 机场起飞点为双点、冷却为 0，便于同一拍连续放飞。
				airfield := objBuilding.NewAirfield(
					objPos.NewR(50, 50), 0, 6, 0.8, faction.HumanAlpha, 0,
					[]objUnit.PlaneGroup{{Name: fighterName, MaxCount: 32}},
				)
				for range 32 {
					airfield.StockPlane(fighterName)
				}
				return airfield, &state.MissionState{Arena: state.MissionArenaState{
					Ships:     map[string]*objUnit.BattleShip{},
					Airfields: map[string]*objBuilding.Airfield{airfield.Uid: airfield},
				}}
			},
		},
		{
			name: "carrier",
			build: func() (objUnit.AircraftBase, *state.MissionState) {
				deck := &objUnit.CarrierDeck{
					Name:          "capTestDeck",
					TakeoffPoints: []objUnit.TakeoffPoint{{Forward: 0.4, Lateral: 0, RunLength: 0.6}},
					Landing: objUnit.LandingConfig{
						Mode: objUnit.LandingModeDeck, Forward: 0.5, ApproachLength: 3,
					},
				}
				deck.Validate()
				carrier := &objUnit.BattleShip{
					Uid: "cap-test-carrier", CurHP: 1000, CurPos: objPos.NewR(50, 50),
					Length: 250, Width: 30, BelongPlayer: faction.HumanAlpha,
					Aircraft: objUnit.ShipAircraft{
						Groups: []objUnit.PlaneGroup{
							{
								Name: fighterName, MaxCount: 32, CurCount: 32,
								TargetType: object.TypePlane,
							},
						},
						HasPlane: true,
					},
				}
				carrier.Aircraft.ResolveDeck(deck)
				return carrier, &state.MissionState{Arena: state.MissionArenaState{
					Ships:     map[string]*objUnit.BattleShip{carrier.Uid: carrier},
					Airfields: map[string]*objBuilding.Airfield{},
				}}
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			base, missionState := testCase.build()
			enemy := &objUnit.Plane{
				Uid: "cap-enemy", Name: fighterName, Type: objUnit.PlaneTypeFighter,
				CurHP: 20, RemainRange: 100, BelongPlayer: faction.ComputerAlpha,
				CurPos: objPos.NewR(60, 60), Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
			}
			missionState.Arena.Planes = map[string]*objUnit.Plane{enemy.Uid: enemy}
			manager := &MissionManager{
				state:          missionState,
				instructionSet: NewInstructionSet(),
			}

			takingOff := []*objUnit.Plane{}
			for idx := 0; idx < maxAirAttackersPerTarget+2; idx++ {
				plane := base.BaseAircraft().TakeOff(base, object.TypePlane)
				if plane == nil {
					t.Fatalf("第 %d 架未能起飞（起飞点/库存不足）", idx)
				}
				if plane.Flight.Phase != objUnit.PlaneFlightPhaseTakingOff {
					t.Fatalf("起飞的飞机应处于滑跑阶段, got %s", plane.Flight.Phase)
				}
				manager.state.Arena.PutPlane(plane)
				// 起飞时认领同一架敌机，触发名额上限
				plane.CurAttackTarget = enemy.Uid
				manager.instructionSet.Add(instr.NewPlaneAttack(plane.Uid, object.TypePlane, enemy.Uid))
				takingOff = append(takingOff, plane)
			}

			manager.releaseSurplusAirAttackers(manager.targetAttackerLoads())

			for _, plane := range takingOff {
				if !manager.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneAttack, plane.Uid)) {
					t.Fatalf("滑跑中的飞机 %s 被拆掉了指令，将永远停在原地不动", plane.Uid)
				}
			}

			// 持续调度若干帧：所有飞机都必须离地（进入巡航），而不是留在跑道上。
			for range 900 {
				manager.instructionSet.ExecAll(manager.state)
				manager.updatePlaneAttackOrReturn()
			}
			for _, plane := range takingOff {
				if plane.Flight.Phase == objUnit.PlaneFlightPhaseTakingOff {
					t.Fatalf("飞机 %s 900 帧后仍在滑跑, speed=%.5f", plane.Uid, plane.CurSpeed)
				}
			}
		})
	}
}

// newCapQuotaManager 造一个带真实航母基地的 CAP 配额环境。
// 航母机库按 fighterCapacity 配置战斗机，空中放 fighters 架同型战斗机；没有敌机目标。
func newCapQuotaManager(t *testing.T, fighters, fighterCapacity int) *MissionManager {
	t.Helper()
	const fighterName = "cap-quota-fighter"
	registerCapTestFighter(t, fighterName)

	carrier := &objUnit.BattleShip{
		Uid: "carrier", Name: "test-carrier", Type: objUnit.ShipTypeAircraftCarrier,
		BelongPlayer: faction.HumanAlpha,
		Aircraft: objUnit.ShipAircraft{Groups: []objUnit.PlaneGroup{{
			Name: fighterName, MaxCount: int64(fighterCapacity),
			CurCount: int64(fighterCapacity), TargetType: object.TypePlane,
		}}},
	}
	planes := make(map[string]*objUnit.Plane, fighters)
	for idx := 0; idx < fighters; idx++ {
		uid := fmt.Sprintf("cap-%02d", idx)
		planes[uid] = &objUnit.Plane{
			Uid: uid, Name: fighterName, Type: objUnit.PlaneTypeFighter,
			CurHP: 20, RemainRange: 100, BelongPlayer: faction.HumanAlpha,
			BelongShip: carrier.Uid, CurPos: objPos.NewR(10, 10),
			Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		}
	}
	return &MissionManager{
		headless: true,
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Planes: planes,
				Ships:  map[string]*objUnit.BattleShip{carrier.Uid: carrier},
			},
		},
		instructionSet: NewInstructionSet(),
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{carrier.Uid: {}},
		},
		targetingCursors: map[string]map[object.Type]int{},
	}
}

// countPatrolAndReturn 统计当前挂着巡逻 / 返航指令的飞机数。
func countPatrolAndReturn(t *testing.T, m *MissionManager) (patrol, returning int) {
	t.Helper()
	for uid := range m.state.Arena.Planes {
		if m.instructionSet.Exists(instr.GenInstrUid(instr.NamePlanePatrol, uid)) {
			patrol++
		}
		if m.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneReturn, uid)) {
			returning++
		}
	}
	return patrol, returning
}

// TestCapQuotaLimitsIdleFighters 验证 AI 侧常备 CAP 按航母战斗机编制的 25% 封顶。
// 场景：航母机库 24 架战斗机、空中 12 架同型机，没有任何敌机目标；旧行为会让 12 架全部巡逻。
// 预期：capPatrolLimit=6，6 架挂 PlanePatrol，其余 6 架挂 PlaneReturn 返航待命。
// 覆盖：capPatrolLimit 的编组求和与 25% 夹取，updatePlaneAttackOrReturn 无目标分支的
// 配额判断和返航指令生成。
func TestCapQuotaLimitsIdleFighters(t *testing.T) {
	manager := newCapQuotaManager(t, 12, 24)
	require.Equal(t, 6, manager.capPatrolLimit("carrier"))

	manager.updatePlaneAttackOrReturn()

	patrol, returning := countPatrolAndReturn(t, manager)
	require.Equal(t, 6, patrol)
	require.Equal(t, 6, returning)
}

// TestCapQuotaSendsExcessPatrolHome 验证已经超编的巡逻机要主动返航，而不是维持原状。
// 场景：航母编制 24 架，空中 8 架全部已挂 PlanePatrol；配额为 6。
// 预期：更新后保留 6 架巡逻、2 架改挂 PlaneReturn；失败意味着配额只能阻止新巡逻，
// 旧存档里已经形成的 CAP 云不会收缩。
// 覆盖：updatePlaneAttackOrReturn 的 patrolling 超额分支、Remove(patrol) 与返航指令。
func TestCapQuotaSendsExcessPatrolHome(t *testing.T) {
	manager := newCapQuotaManager(t, 8, 24)
	for uid := range manager.state.Arena.Planes {
		manager.instructionSet.Add(instr.NewPlanePatrol(uid))
	}

	manager.updatePlaneAttackOrReturn()

	patrol, returning := countPatrolAndReturn(t, manager)
	require.Equal(t, 6, patrol)
	require.Equal(t, 2, returning)
}

// TestCapQuotaSkipsManualPlayer 验证玩家手动控制时不套用 CAP 配额。
// 场景：同一套 12 架战斗机 + 24 架编制的航母，但玩家侧未托管（headless=false、CurPlayer=HA）。
// 预期：12 架全部保持 / 转入巡逻，不生成返航指令；避免 AI 配额收走玩家刻意拉起的 CAP。
// 覆盖：updatePlaneAttackOrReturn 的 aiControlled 分支，与 TestCapQuotaLimitsIdleFighters 对照。
func TestCapQuotaSkipsManualPlayer(t *testing.T) {
	manager := newCapQuotaManager(t, 12, 24)
	manager.headless = false
	manager.state.Player.CurPlayer = faction.HumanAlpha

	manager.updatePlaneAttackOrReturn()

	patrol, returning := countPatrolAndReturn(t, manager)
	require.Equal(t, 12, patrol)
	require.Zero(t, returning)
}

// TestTargetAttackerLoadsRebuildsEachTick 验证复用的目标占用表每拍会清掉旧目标与旧基地计数。
// 场景：同一架飞机第一拍锁定 target-a/base-a，第二拍改锁 target-b/base-b；复用 map 时若只覆盖新增项，
// 旧目标或旧基地会残留，影响后续空中目标名额判断。
// 预期：第二拍结果只含 target-b，且 byBase 只含 base-b，planes 均为 1；失败说明 map 未逐拍清零。
// 覆盖：构造单机 manager 连续调用 targetAttackerLoads，断言旧键不存在、新键计数正确。
func TestTargetAttackerLoadsRebuildsEachTick(t *testing.T) {
	plane := &objUnit.Plane{
		Uid: "plane", CurHP: 100, CurAttackTarget: "target-a", BelongShip: "base-a",
	}
	manager := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{Planes: map[string]*objUnit.Plane{"plane": plane}},
	}}

	loads := manager.targetAttackerLoads()
	require.Equal(t, 1, loads["target-a"].planes)
	require.Equal(t, 1, loads["target-a"].byBase["base-a"].planes)

	plane.CurAttackTarget = "target-b"
	plane.BelongShip = "base-b"
	loads = manager.targetAttackerLoads()
	require.NotContains(t, loads, "target-a")
	require.Equal(t, 1, loads["target-b"].planes)
	require.Equal(t, 1, loads["target-b"].byBase["base-b"].planes)
	require.NotContains(t, loads["target-b"].byBase, "base-a")
}
