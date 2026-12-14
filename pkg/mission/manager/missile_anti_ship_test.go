package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// newAntiShipMissileShip 造一艘带 n 座已装填反舰导弹发射架的测试舰。
func newAntiShipMissileShip(uid string, pos objPos.MapPos, mounts int) *objUnit.BattleShip {
	ship := &objUnit.BattleShip{
		Uid:          uid,
		CurHP:        1000,
		CurPos:       pos,
		BelongPlayer: faction.HumanAlpha,
	}
	ship.Weapon.MaxToShipRange = 20
	for range mounts {
		ship.Weapon.Missiles = append(ship.Weapon.Missiles, &objUnit.MissileLauncher{
			Name:         "test-anti-ship-missile",
			ReloadTime:   10,
			Range:        18,
			AntiShip:     true,
			AntiAircraft: false,
			BulletName:   "US/MSL/1960/UGM-27A",
		})
	}
	return ship
}

// TestShipFireTargetsCapsAntiShipMissilesPerTarget 验证反舰导弹不会全部追同一艘敌舰。
// 场景：一艘 4 座已装填反舰发射架的测试舰，两艘敌舰分别在 6 格与 10 格外，
// 本拍没有任何在空导弹；发射架全部就绪，若不加限制会四座齐射最近的一艘。
// 预期：AntiShipTargets 共 4 个，按距离先给两艘敌舰各一发再各补一发，
// 两艘敌舰各出现两次；任一敌舰超过两次说明两发上限失效。
// 覆盖：shipFireTargets 的反舰候选收集、距离排序与 antiShipMissileTargetCap 两发上限。
func TestShipFireTargetsCapsAntiShipMissilesPerTarget(t *testing.T) {
	shooter := newAntiShipMissileShip("s1", objPos.NewR(10, 10), 4)
	near := &objUnit.BattleShip{
		Uid: "e1", CurHP: 3000, CurPos: objPos.NewR(10, 16), BelongPlayer: faction.ComputerAlpha,
	}
	far := &objUnit.BattleShip{
		Uid: "e2", CurHP: 3000, CurPos: objPos.NewR(10, 20), BelongPlayer: faction.ComputerAlpha,
	}
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{shooter.Uid: shooter, near.Uid: near, far.Uid: far},
		},
	}}
	m.rebuildCombatBuckets()

	targets := m.shipFireTargets(shooter)
	require.Len(t, targets.AntiShipTargets, 4)
	require.Equal(t, []string{"e1", "e2", "e1", "e2"}, []string{
		targets.AntiShipTargets[0].ID(),
		targets.AntiShipTargets[1].ID(),
		targets.AntiShipTargets[2].ID(),
		targets.AntiShipTargets[3].ID(),
	})
}

// TestShipFireTargetsLeavesLauncherIdleWhenTargetCapped 验证目标打满两发后发射架空等而不是继续补射。
// 场景：同一艘 4 座反舰发射架的测试舰，场上只有一艘 6 格外的敌舰。
// 预期：AntiShipTargets 只有 2 个且都指向该敌舰，其余两座发射架本拍不分配目标；
// 失败意味着单舰会把四发弹药全砸向同一目标，造成两倍以上的溢出伤害。
// 覆盖：shipFireTargets 在候选被 antiShipMissileTargetCap 占满后的跳过分支。
func TestShipFireTargetsLeavesLauncherIdleWhenTargetCapped(t *testing.T) {
	shooter := newAntiShipMissileShip("s1", objPos.NewR(10, 10), 4)
	enemy := &objUnit.BattleShip{
		Uid: "e1", CurHP: 3000, CurPos: objPos.NewR(10, 16), BelongPlayer: faction.ComputerAlpha,
	}
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{shooter.Uid: shooter, enemy.Uid: enemy},
		},
	}}
	m.rebuildCombatBuckets()

	targets := m.shipFireTargets(shooter)
	require.Len(t, targets.AntiShipTargets, 2)
	for _, target := range targets.AntiShipTargets {
		require.Equal(t, "e1", target.ID())
	}
}

// TestShipFireTargetsFindsCloseSurfaceFallback 验证近程应急对舰只锁定半射程内的水面舰。
// 场景：一艘带 ASW+ASM 混装发射架的测试舰，应急对舰距离 10 格；近处水面舰在 6 格，
// 远处水面舰在 20 格，潜艇在 5 格；另有一组只有远处水面舰和潜艇的对照。
// 预期：CloseSurface 指向 6 格外的水面舰；20 格外和潜艇都不选；没有近程水面舰时为空。
// 覆盖：shipFireTargets 的近程对舰扫描、距离门槛、潜艇排除。
func TestShipFireTargetsFindsCloseSurfaceFallback(t *testing.T) {
	newShooter := func() *objUnit.BattleShip {
		shooter := &objUnit.BattleShip{
			Uid: "s1", CurHP: 1000, CurPos: objPos.NewR(10, 10),
			BelongPlayer: faction.HumanAlpha,
		}
		shooter.Weapon.MaxToShipRange = 100
		shooter.Weapon.MaxToSubmergedRange = 20
		shooter.Weapon.MaxToCloseSurfaceRange = 10
		shooter.Weapon.Missiles = []*objUnit.MissileLauncher{{
			Name: "test-close-surface", Range: 20, AntiShip: true, AntiSubmarine: true,
			Loadout: []objUnit.MissileAmmo{
				{
					BulletName: "test-close-asw", Count: 16, Loaded: 16,
					Range: 20, AntiSubmarine: true,
				},
				{
					BulletName: "test-close-as", Count: 24, Loaded: 0,
					Range: 100, AntiShip: true,
				},
			},
			LoadedTotal: 16,
		}}
		return shooter
	}
	near := &objUnit.BattleShip{
		Uid: "near", CurHP: 3000, CurPos: objPos.NewR(10, 16), BelongPlayer: faction.ComputerAlpha,
	}
	far := &objUnit.BattleShip{
		Uid: "far", CurHP: 3000, CurPos: objPos.NewR(10, 30), BelongPlayer: faction.ComputerAlpha,
	}
	sub := &objUnit.BattleShip{
		Uid: "sub", Type: objUnit.ShipTypeSubmarine, CurHP: 3000,
		CurPos: objPos.NewR(10, 15), BelongPlayer: faction.ComputerAlpha,
	}

	shooter := newShooter()
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				shooter.Uid: shooter, near.Uid: near, far.Uid: far, sub.Uid: sub,
			},
		},
	}}
	m.rebuildCombatBuckets()
	targets := m.shipFireTargets(shooter)
	require.NotNil(t, targets.CloseSurface)
	require.Equal(t, "near", targets.CloseSurface.ID())

	farOnly := newShooter()
	m = &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				farOnly.Uid: farOnly, far.Uid: far, sub.Uid: sub,
			},
		},
	}}
	m.rebuildCombatBuckets()
	targets = m.shipFireTargets(farOnly)
	require.Nil(t, targets.CloseSurface)
}

// TestShipFireTargetsAllowsMoreMissilesOnLastHighHpTarget 验证最后一个高血量目标不再卡两发上限。
// 场景：4 座已装填反舰发射架，场上只剩一艘 30000 HP 的敌舰；旧逻辑只会分配 2 个目标，
// 剩余两座发射架空等。
// 预期：AntiShipTargets 共 4 个且都指向该敌舰；失败意味着最后清场仍被两发上限拖成少量 LRASM 反复磨。
// 覆盖：shipFireTargets 的 antiShipMissileLastTargetCap 放宽分支，与低血量目标仍保持两发上限对照。
func TestShipFireTargetsAllowsMoreMissilesOnLastHighHpTarget(t *testing.T) {
	shooter := newAntiShipMissileShip("s1", objPos.NewR(10, 10), 4)
	enemy := &objUnit.BattleShip{
		Uid: "e1", CurHP: 30000, CurPos: objPos.NewR(10, 16), BelongPlayer: faction.ComputerAlpha,
	}
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{shooter.Uid: shooter, enemy.Uid: enemy},
		},
	}}
	m.rebuildCombatBuckets()

	targets := m.shipFireTargets(shooter)
	require.Len(t, targets.AntiShipTargets, 4)
	for _, target := range targets.AntiShipTargets {
		require.Equal(t, "e1", target.ID())
	}
}
