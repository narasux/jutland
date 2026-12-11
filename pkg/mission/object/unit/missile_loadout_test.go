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
