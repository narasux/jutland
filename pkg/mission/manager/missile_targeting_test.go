package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// newMissileTargetingShip 造一艘只带 n 座已装填导弹发射架的测试舰。
func newMissileTargetingShip(uid string, pos objPos.MapPos, mounts int) *objUnit.BattleShip {
	ship := &objUnit.BattleShip{
		Uid:          uid,
		CurHP:        1000,
		CurPos:       pos,
		BelongPlayer: faction.HumanAlpha,
	}
	ship.Weapon.MaxToPlaneRange = 20
	for range mounts {
		ship.Weapon.Missiles = append(ship.Weapon.Missiles, &objUnit.MissileLauncher{
			Name:           "test-missile",
			ReloadTime:     20,
			Range:          18,
			AntiAircraft:   true,
			RightFiringArc: objUnit.FiringArc{Start: 0, End: 180},
			LeftFiringArc:  objUnit.FiringArc{Start: 180, End: 360},
		})
	}
	return ship
}

// TestShipFireTargetsDistributesMissilesAcrossPlanes 验证同一艘舰的多座导弹发射架
// 拿到的是不同飞机，且已被认领的飞机不会被后续舰重复分配。
// 场景：两艘长滩各 2 座发射架，三架敌机在 4~5 格内；第一艘应分到最近的两架，
// 第二艘只剩第三架可拿。
// 预期：首舰 MissileTargets=2 且 UID 互不相同，次舰 MissileTargets=1 且不是首舰拿到的两架；
// 失败意味着多座发射架仍会齐射同一架飞机，或认领表没有跨舰生效。
// 覆盖：shipFireTargets 的导弹候选收集、按距离排序、MissilesReadyCount 上限与
// missileTargetReservations 跨舰去重。
func TestShipFireTargetsDistributesMissilesAcrossPlanes(t *testing.T) {
	first := newMissileTargetingShip("s1", objPos.NewR(10, 10), 2)
	second := newMissileTargetingShip("s2", objPos.NewR(12, 10), 2)
	planes := map[string]*objUnit.Plane{
		"p1": {Uid: "p1", CurPos: objPos.NewR(10, 14), BelongPlayer: faction.ComputerAlpha},
		"p2": {Uid: "p2", CurPos: objPos.NewR(12, 14), BelongPlayer: faction.ComputerAlpha},
		"p3": {Uid: "p3", CurPos: objPos.NewR(14, 14), BelongPlayer: faction.ComputerAlpha},
	}
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{first.Uid: first, second.Uid: second},
			Planes: planes,
		},
	}}
	m.rebuildCombatBuckets()
	m.missileTargetReservations = map[string]bool{}

	firstTargets := m.shipFireTargets(first)
	require.Len(t, firstTargets.MissileTargets, 2)
	firstIDs := map[string]bool{}
	for _, target := range firstTargets.MissileTargets {
		firstIDs[target.ID()] = true
	}
	require.Len(t, firstIDs, 2, "首舰的两座发射架不应拿同一架飞机")

	secondTargets := m.shipFireTargets(second)
	require.Len(t, secondTargets.MissileTargets, 1, "第二艘舰只应分到剩余的一架")
	for _, target := range secondTargets.MissileTargets {
		require.False(t, firstIDs[target.ID()], "第二艘舰重复认领了首舰的飞机")
	}
}
