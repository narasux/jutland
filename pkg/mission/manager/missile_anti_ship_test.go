package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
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

// TestShipFireTargetsSpreadsAntiShipMissilesAcrossTargets 验证反舰导弹按距离轮转分配全部就绪发射架。
// 场景：一艘 4 座已装填反舰发射架的测试舰，两艘敌舰分别在 6 格与 10 格外，
// 发射架全部就绪且本拍没有在飞导弹。
// 预期：AntiShipTargets 共 4 个，按距离先给两艘敌舰各一发再各补一发，两艘敌舰各出现两次。
// 覆盖：shipFireTargets 的反舰候选收集、距离排序和距离轮转分配。
func TestShipFireTargetsSpreadsAntiShipMissilesAcrossTargets(t *testing.T) {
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

// TestShipFireTargetsUsesEveryReadyLauncherOnSingleTarget 验证单目标时所有就绪反舰发射架都能拿到目标。
// 场景：一艘 4 座已装填反舰发射架的测试舰，场上只有一艘 6 格外 3000 HP 的敌舰。
// 预期：AntiShipTargets 共 4 个且都指向该敌舰；不再因同一目标已有在飞弹而让发射架空等。
// 覆盖：shipFireTargets 没有在飞名额后为每座就绪发射架都分配目标的路径。
func TestShipFireTargetsUsesEveryReadyLauncherOnSingleTarget(t *testing.T) {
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
	require.Len(t, targets.AntiShipTargets, 4)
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

// TestAntiShipMissilesFireEveryReadyLauncherWithFleetInFlight 验证在飞导弹不会占住同目标的反舰发射名额。
// 场景：漯河 2 座已装填反舰发射架在 (10,10)，6 格外 3000 HP 敌舰，另有其他舰 1 发瞄准该敌舰的反舰导弹在飞。
// 预期：updateShipWeaponFire 后漯河两座发射架都各发 1 发，ForwardingBullets 从 1 变 3。
// 覆盖：updateShipWeaponFire 不再按目标维护反舰在飞名额，以及 shipFireTargets 为所有就绪发射架分配同一目标、FireAt 全部发射的分支。
func TestAntiShipMissilesFireEveryReadyLauncherWithFleetInFlight(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	shooter := newAntiShipMissileShip("luohe", objPos.NewR(10, 10), 2)
	shooter.BelongPlayer = faction.HumanAlpha
	for _, launcher := range shooter.Weapon.Missiles {
		launcher.BulletSpeed = 0.075
		launcher.LeftFiringArc = objUnit.FiringArc{Start: 0, End: 360}
		launcher.RightFiringArc = objUnit.FiringArc{Start: 0, End: 360}
	}
	enemy := &objUnit.BattleShip{
		Uid: "enemy", Name: "enemy", CurHP: 3000,
		CurPos: objPos.NewR(10, 16), BelongPlayer: faction.ComputerAlpha,
	}
	other := &objBullet.Bullet{
		Name: "CN/MSL/2004/YJ-83", Type: objBullet.TypeMissile,
		Shooter: "other", TargetShipUid: enemy.Uid, TargetObjType: object.TypeShip,
	}
	ms := &state.MissionState{
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha, IgnoreFog: true},
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{shooter.Uid: shooter, enemy.Uid: enemy},
			ForwardingBullets: []*objBullet.Bullet{other},
		},
	}
	m := &MissionManager{headless: true, state: ms}
	m.updateShipWeaponFire()

	require.Len(t, ms.Arena.ForwardingBullets, 3, "另一艘舰的在飞弹不应占用漯河的反舰导弹名额")
	shooterBullets := 0
	for _, bt := range ms.Arena.ForwardingBullets {
		if bt.Shooter == shooter.Uid {
			shooterBullets++
		}
	}
	require.Equal(t, 2, shooterBullets)
}
