package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/targeting"
)

// TestCarrierTakeoffWaveKeepsTargetTypeThenRotates 验证航母调度在邻接窗口内优先延续同一机型，窗口结束后再轮换目标类型。
// 场景：america 实装六弹射点甲板，目标队列同时有 TypePlane 与 TypeShip；从第1拍连续三次调用 takeOffFromBase。
// 预期：前三次均为 TypePlane 且机型都是 F-24（先占三舰体同侧点）；第92拍邻接窗口与波次均结束后，返回 TypeShip 与 F-35C；失败意味着并行弹射会混放不同机型或永远不轮换。
// 覆盖：用真实初始化的飞机/甲板与目标队列调用 takeOffFromBase，检查前三架型号一致及后续波次目标类型切换。
func TestCarrierTakeoffWaveKeepsTargetTypeThenRotates(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := objUnit.SimTick()
	t.Cleanup(func() { objUnit.SetSimTick(oldTick) })

	carrier := objUnit.NewShip(
		objUnit.NewShipUidGenerator(faction.HumanAlpha),
		"america", objPos.NewR(50, 50), 0, faction.HumanAlpha,
	)
	enemyPlane := &objUnit.Plane{
		Uid: "wave-enemy-plane", CurHP: 10, TotalHP: 10, CurPos: objPos.NewR(50, 40),
		Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
	enemyShip := &objUnit.BattleShip{
		Uid: "wave-enemy-ship", CurHP: 10, TotalHP: 10, CurPos: objPos.NewR(56, 50),
	}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships:  map[string]*objUnit.BattleShip{enemyShip.Uid: enemyShip},
				Planes: map[string]*objUnit.Plane{enemyPlane.Uid: enemyPlane},
			},
		},
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{
				carrier.Uid: {
					object.TypePlane: {{UID: enemyPlane.Uid, TargetType: object.TypePlane}},
					object.TypeShip:  {{UID: enemyShip.Uid, TargetType: object.TypeShip}},
				},
			},
		},
		targetingCursors:   map[string]map[object.Type]int{},
		takeoffTypeCursors: map[string]int{},
	}

	objUnit.SetSimTick(1)
	for i := range 3 {
		plane, targetType, targetUID, ok := manager.takeOffFromBase(carrier, nil)
		if !ok || targetType != object.TypePlane || targetUID != enemyPlane.Uid {
			t.Fatalf("sortie %d = (%v, %v, %q, %v), want plane target", i, plane, targetType, targetUID, ok)
		}
		if plane.Name != "F-24" {
			t.Fatalf("sortie %d model = %s, want same wave model F-24", i, plane.Name)
		}
	}

	objUnit.SetSimTick(92)
	plane, targetType, targetUID, ok := manager.takeOffFromBase(carrier, nil)
	if !ok || targetType != object.TypeShip || targetUID != enemyShip.Uid {
		t.Fatalf("next wave = (%v, %v, %q, %v), want ship target", plane, targetType, targetUID, ok)
	}
	if plane.Name != "F-35C" {
		t.Fatalf("next wave model = %s, want F-35C after target-type rotation", plane.Name)
	}
}

// TestPutLaunchedPlaneRecordsSortieBySideAndType 验证管理器登记新起飞飞机时同步累计战报出击次数。
// 场景：HumanAlpha 连续放飞两架 F-35C，ComputerAlpha 放飞一架 Zero，战机经统一起飞登记入口进入 Arena。
// 预期：Arena.Planes 包含三架飞机；HumanAlpha PlanesSortied=2、F-35C=2，ComputerAlpha PlanesSortied=1、Zero=1；失败意味着战报出击列会漏计或串阵营。
// 覆盖：空 MissionState 上三次调用 putLaunchedPlane，断言战场登记数量与双方总次数、分机型映射。
func TestPutLaunchedPlaneRecordsSortieBySideAndType(t *testing.T) {
	manager := &MissionManager{state: &state.MissionState{}}
	manager.putLaunchedPlane(&objUnit.Plane{Uid: "sortie-1", Name: "F-35C", BelongPlayer: faction.HumanAlpha})
	manager.putLaunchedPlane(&objUnit.Plane{Uid: "sortie-2", Name: "F-35C", BelongPlayer: faction.HumanAlpha})
	manager.putLaunchedPlane(&objUnit.Plane{Uid: "sortie-3", Name: "Zero", BelongPlayer: faction.ComputerAlpha})

	if len(manager.state.Arena.Planes) != 3 {
		t.Fatalf("arena planes = %d, want 3 launched planes", len(manager.state.Arena.Planes))
	}
	human := manager.state.Stats.Sides[faction.HumanAlpha]
	if human == nil || human.PlanesSortied != 2 || human.PlanesSortiedByType["F-35C"] != 2 {
		t.Fatalf("human sorties = %+v, want total 2 / F-35C 2", human)
	}
	computer := manager.state.Stats.Sides[faction.ComputerAlpha]
	if computer == nil || computer.PlanesSortied != 1 || computer.PlanesSortiedByType["Zero"] != 1 {
		t.Fatalf("computer sorties = %+v, want total 1 / Zero 1", computer)
	}
}
