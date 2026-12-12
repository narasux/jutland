package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestMissileLoadoutPicksAmmoByTargetType 验证混装发射架按目标类型选弹并各自计弹。
// 场景：发射架装 2 发防空弹 + 1 发反潜弹；先打飞机、再打水下潜艇，最后弹仓打空。
// 预期：打飞机只消耗防空弹，打潜艇只消耗反潜弹；三发后 AmmoLeft 归零、Reloaded 为 false。
// 覆盖：pickAmmo 的角色筛选、ammo.Loaded/LoadedTotal 扣减、startReload 无备弹时的空仓分支。
func TestMissileLoadoutPicksAmmoByTargetType(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-loadout-aa", false)
	registerLoadoutBullet(t, "test-loadout-asw", true)

	launcher := &MissileLauncher{
		Name: "test-loadout", Loadout: []MissileAmmo{
			{
				BulletName: "test-loadout-aa", Count: 2, Range: 10, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
			{
				BulletName: "test-loadout-asw", Count: 1, Range: 10, BulletSpeed: 0.3,
				AntiSubmarine: true, Loaded: 1,
			},
		},
		LoadedTotal: 3, ShotInterval: 0, ReloadTime: 5, LaunchRangeRatio: 0.9,
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	plane := &Plane{
		Uid: "plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}
	sub := &BattleShip{
		Uid: "sub", Type: ShipTypeSubmarine, CurHP: 100,
		CurPos: objPos.NewR(11, 10), BelongPlayer: faction.ComputerAlpha,
	}
	sub.Submarine.DiveState = DiveStateSubmerged

	SetSimTick(1)
	aaBullets := launcher.Fire(shooter, plane)
	require.Len(t, aaBullets, 1)
	require.Equal(t, "test-loadout-aa", aaBullets[0].Name, "打飞机应选防空弹")
	require.Equal(t, 1, launcher.Loadout[0].Loaded)
	require.Equal(t, 2, launcher.LoadedTotal)

	aswBullets := launcher.Fire(shooter, sub)
	require.Len(t, aswBullets, 1)
	require.Equal(t, "test-loadout-asw", aswBullets[0].Name, "打潜艇应选反潜弹")
	require.Zero(t, launcher.Loadout[1].Loaded)
	require.Equal(t, 1, launcher.LoadedTotal)

	aaBullets = launcher.Fire(shooter, plane)
	require.Len(t, aaBullets, 1)
	require.Zero(t, launcher.AmmoLeft(), "三发打完后混装弹仓应为空")
	require.False(t, launcher.Reloaded(), "没有备用弹时不应再装填")
}

// TestMissileLoadoutSingleTypeReloadsFromSpare 验证单型 loadout 仍可按弹仓装填备用弹。
// 场景：单型混装弹仓容量 2、总备弹 4；连打两发后进入装填，装填结束再打两发。
// 预期：第一次两发后 Reloaded 为 false，推进装填时间后恢复；总共能打出 4 发后空仓。
// 覆盖：loadout 单型 Spare 扣减、ReloadStartTick 门限与 LoadedTotal 重置。
func TestMissileLoadoutSingleTypeReloadsFromSpare(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-loadout-single", false)

	launcher := &MissileLauncher{
		Name: "test-loadout-single", Loadout: []MissileAmmo{
			{
				BulletName: "test-loadout-single", Count: 2, Range: 10, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2, Spare: 2,
			},
		},
		LoadedTotal: 2, ShotInterval: 0, ReloadTime: 1, LaunchRangeRatio: 0.9,
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	plane := &Plane{
		Uid: "plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}

	SetSimTick(1)
	require.Len(t, launcher.Fire(shooter, plane), 1)
	SetSimTick(2)
	require.Len(t, launcher.Fire(shooter, plane), 1)
	require.False(t, launcher.Reloaded(), "弹仓打空后应等待装填")
	require.Equal(t, 2, launcher.AmmoLeft(), "弹库应还剩一整仓备弹")

	SetSimTick(70)
	require.True(t, launcher.Reloaded(), "装填完成后应恢复")
	require.Len(t, launcher.Fire(shooter, plane), 1)
	SetSimTick(71)
	require.Len(t, launcher.Fire(shooter, plane), 1)
	require.Zero(t, launcher.AmmoLeft(), "备弹打完后应为空")
	require.False(t, launcher.Reloaded())
}

// registerLoadoutBullet 注册一枚测试导弹并登记清理。
func registerLoadoutBullet(t *testing.T, name string, antiSubmarine bool) {
	t.Helper()
	old, had := objBullet.Map[name]
	objBullet.Map[name] = &objBullet.Bullet{
		Name: name, Type: objBullet.TypeMissile, Damage: 10, AntiSubmarine: antiSubmarine,
	}
	t.Cleanup(func() {
		if had {
			objBullet.Map[name] = old
			return
		}
		delete(objBullet.Map, name)
	})
}

// TestMissileLoadoutReportsRangePerTargetRole 验证混装发射架按弹种分别上报对舰/对空/对潜射程。
// 场景：同一弹仓装反舰弹（60 格）、防空弹（20 格）与反潜弹（15 格），反舰弹射程最远；
// 舰船初始化用这些射程决定 AI 的搜索半径。
// 预期：MaxAntiShipRange=60、MaxAntiAircraftRange=20、MaxAntiSubmarineRange=15；
// 单型发射架按自身角色返回 Range，其他角色返回 0；失败意味着反舰弹的远射程被算进防空/反潜射程。
// 覆盖：三型混装弹仓断言三个角色射程，再用单型防空发射架断言非本角色返回 0。
func TestMissileLoadoutReportsRangePerTargetRole(t *testing.T) {
	mixed := &MissileLauncher{
		Name: "test-role-range",
		Loadout: []MissileAmmo{
			{BulletName: "as", Count: 8, Range: 60, AntiShip: true},
			{BulletName: "aa", Count: 8, Range: 20, AntiAircraft: true},
			{BulletName: "asw", Count: 8, Range: 15, AntiSubmarine: true},
		},
		Range: 60, AntiShip: true, AntiAircraft: true, AntiSubmarine: true,
	}
	require.Equal(t, 60.0, mixed.MaxAntiShipRange())
	require.Equal(t, 20.0, mixed.MaxAntiAircraftRange())
	require.Equal(t, 15.0, mixed.MaxAntiSubmarineRange())

	single := &MissileLauncher{Name: "test-aa-range", Range: 30, AntiAircraft: true}
	require.Equal(t, 30.0, single.MaxAntiAircraftRange())
	require.Zero(t, single.MaxAntiShipRange())
	require.Zero(t, single.MaxAntiSubmarineRange())
}

// TestDualRoleMissileLauncherFiresAntiShipRound 验证防空/反舰混装发射架仍能向舰船发射反舰弹。
// 场景：一座 055 式混装垂发同时装防空弹与反舰弹，本拍没有飞机目标，只有反舰目标；
// 旧逻辑把“能防空”的发射架整体排除在反舰目标分配之外，混装垂发的反舰弹会永远打不出去。
// 预期：FireAt 用该发射架打出 1 发反舰弹（test-dual-as），防空弹数量不变；
// 失败意味着混装发射架被对空过滤器挡住，鹰击-20 这类弹无法出管。
// 覆盖：构造带 loadout 的发射架与敌舰，调用 BattleShip.FireAt 后断言弹名与两种弹的剩余量。
func TestDualRoleMissileLauncherFiresAntiShipRound(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-dual-aa", false)
	registerLoadoutBullet(t, "test-dual-as", false)

	launcher := &MissileLauncher{
		Name: "test-dual", Loadout: []MissileAmmo{
			{
				BulletName: "test-dual-aa", Count: 2, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
			{
				BulletName: "test-dual-as", Count: 2, Range: 60, BulletSpeed: 0.3,
				AntiShip: true, Loaded: 2,
			},
		},
		LoadedTotal: 4, AntiAircraft: true, AntiShip: true, Range: 60,
		ReloadTime: 1, LaunchRangeRatio: 0.9,
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "dual", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	shooter.Weapon.Missiles = []*MissileLauncher{launcher}
	enemy := &BattleShip{
		Uid: "enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(15, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}

	SetSimTick(1)
	bullets := shooter.FireAt(FireTargets{AntiShipTargets: []Hurtable{enemy}})
	require.Len(t, bullets, 1, "混装发射架应能打出反舰弹")
	require.Equal(t, "test-dual-as", bullets[0].Name)
	require.Equal(t, 2, launcher.Loadout[0].Loaded, "防空弹不应被消耗")
	require.Equal(t, 1, launcher.Loadout[1].Loaded)
}
