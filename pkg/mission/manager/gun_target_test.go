package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestShipFireTargetsPicksGunTargetInsideMainGunRange 验证主炮会挑一门打得到的集火目标。
// 场景：测试舰主炮射程 8 格、对舰射程 90 格（导弹够得着）；远处 25 格有一艘战列舰（价值高，
// 会被 betterPrimaryTarget 选成 Primary），近处 4 格有一艘驱逐舰。旧逻辑只把 Primary 传给
// 主炮，主炮对着 25 格外的战列舰空等，近处的驱逐舰反而没人打。
// 预期：targets.Primary 仍是远处的高价值战列舰，targets.GunTarget 是 4 格内那艘驱逐舰；
// 失败说明主炮仍只认整舰对舰射程里的集火目标，会出现"敌舰在眼前却不还击"。
// 覆盖：构造两艘敌舰 + 一座射程 8 的主炮，断言两个字段各自的 UID；不依赖具体伤害数值。
func TestShipFireTargetsPicksGunTargetInsideMainGunRange(t *testing.T) {
	ship := &objUnit.BattleShip{
		Uid: "gunner", CurHP: 1000, Length: 100, Width: 10,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha,
	}
	ship.Weapon.MainGuns = []*objUnit.Gun{{
		Name: "test-main", Range: 8, AntiShip: true,
		RightFiringArc: objUnit.FiringArc{Start: 0, End: 180},
		LeftFiringArc:  objUnit.FiringArc{Start: 180, End: 360},
	}}
	ship.Weapon.MaxToShipRange = 90

	far := &objUnit.BattleShip{
		Uid: "far", Type: objUnit.ShipTypeBattleShip, CurHP: 1000, TotalHP: 1000,
		Length: 200, Width: 30, CurPos: objPos.NewR(10, 35), BelongPlayer: faction.ComputerAlpha,
	}
	near := &objUnit.BattleShip{
		Uid: "near", Type: objUnit.ShipTypeDestroyer, CurHP: 1000, TotalHP: 1000,
		Length: 100, Width: 10, CurPos: objPos.NewR(14, 10), BelongPlayer: faction.ComputerAlpha,
	}
	m := &MissionManager{state: &state.MissionState{
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha, IgnoreFog: true},
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{ship.Uid: ship, far.Uid: far, near.Uid: near},
		},
	}}
	m.rebuildCombatBuckets()
	m.missileTargetReservations = map[string]bool{}

	targets := m.shipFireTargets(ship)
	require.Equal(t, "far", targets.Primary.ID(), "Primary 应仍是整舰射程内的高价值目标")
	require.NotNil(t, targets.GunTarget, "主炮射程内有敌舰时必须给主炮一个 GunTarget")
	require.Equal(t, "near", targets.GunTarget.ID(), "GunTarget 应取主炮自己够得着的敌舰")
}
