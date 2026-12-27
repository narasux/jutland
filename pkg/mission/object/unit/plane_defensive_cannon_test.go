package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestDefensiveCannonsFireOccasionalBurstsAndSkipShips 验证自卫机炮只对空中敌机偶尔短点射，不向舰船扫射。
// 场景：现代喷气机挂单管点射测试炮，DefensiveCannons=true；敌机停在正前方 2 格，先逐拍开火覆盖短点射窗口和冷却，
// 再用同配置飞机向正前方舰船调用 Fire 对照常规非自卫机型。
// 预期：前 51 拍合计只打出 3 发（完整短点射），冷却期到第 177 拍仍为 0，第 178 拍开始下一轮；对舰开火 0 发，
// 而 DefensiveCannons=false 的普通机型对同一舰船仍会正常开炮。
// 覆盖：Plane.Fire 自卫分支、fireDefensiveGuns 的空中目标筛选/短点射窗口/冷却，以及非自卫机型旧路径。
func TestDefensiveCannonsFireOccasionalBurstsAndSkipShips(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	gun, _, _ := newBurstTestGun(t, 1, 3, 0.01, 0.5)
	gun.AntiAircraft = true
	gun.AntiShip = true
	jet := &Plane{
		Uid: "defensive-jet", Type: PlaneTypeAttacker, DefensiveCannons: true,
		CurHP: 100, CurPos: objPos.NewR(10, 10), CurRotation: 0,
		BelongPlayer: faction.HumanAlpha, Length: 10, Width: 10,
		Weapon: PlaneWeapon{Guns: []*Gun{gun}},
	}
	enemyPlane := &Plane{
		Uid: "airborne-enemy", CurHP: 30, TotalHP: 30, CurPos: objPos.NewR(10, 8),
		BelongPlayer: faction.ComputerAlpha,
		Flight:       FlightState{Phase: PlaneFlightPhaseCruising},
	}

	burstRounds := 0
	for tick := int64(100); tick <= 150; tick++ {
		SetSimTick(tick)
		burstRounds += len(jet.Fire(enemyPlane))
	}
	require.Equal(t, 3, burstRounds, "一次自卫窗口只应完成一轮 3 发短点射")

	SetSimTick(177)
	require.Empty(t, jet.Fire(enemyPlane), "冷却未结束不应重新开火")
	SetSimTick(178)
	require.NotEmpty(t, jet.Fire(enemyPlane), "冷却结束后遭遇敌机应能再次短点射")

	ship := &BattleShip{
		Uid: "enemy-ship", Type: ShipTypeDestroyer, CurHP: 100, TotalHP: 100,
		CurPos: objPos.NewR(10, 8), BelongPlayer: faction.ComputerAlpha,
	}
	gun2, _, _ := newBurstTestGun(t, 1, 3, 0.01, 0.5)
	gun2.AntiAircraft = true
	gun2.AntiShip = true
	jet.Weapon.Guns = []*Gun{gun2}
	SetSimTick(300)
	require.Empty(t, jet.Fire(ship), "自卫机炮不应用于对舰扫射")

	gun3, _, _ := newBurstTestGun(t, 1, 3, 0.01, 0.5)
	gun3.AntiAircraft = true
	gun3.AntiShip = true
	ordinary := &Plane{
		Uid: "ordinary-plane", Type: PlaneTypeFighter, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 0, BelongPlayer: faction.HumanAlpha,
		Length: 10, Width: 10, Weapon: PlaneWeapon{Guns: []*Gun{gun3}},
	}
	SetSimTick(400)
	require.NotEmpty(t, ordinary.Fire(ship), "未启用自卫机炮的普通飞机应保持原开火行为")
}

// TestDefensiveCannonJetsWithdrawWhenMissilesAreGone 验证现代喷气机导弹打空后返航，不留下用机炮继续空战。
// 场景：DefensiveCannons=true 的飞机仍带机炮，分别构造对空/对舰目标以及抗空弹、反舰弹仍有余弹与已打空的组合。
// 预期：对空任务有抗空导弹才留空、打空即返航；对舰任务只有反舰导弹能维持攻击，反舰弹打空后即使仍有自卫抗空弹也返航，
// 但仍有反舰弹时即使抗空弹打空也不提前撤离；未启用自卫机炮的飞机打空导弹后仍按旧规则留空。
// 覆盖：MissileLauncher 待发数改动驱动 Plane.MustReturn 的目标类型与弹种分支。
func TestDefensiveCannonJetsWithdrawWhenMissilesAreGone(t *testing.T) {
	newAA := func(loaded int) *MissileLauncher {
		return &MissileLauncher{
			AntiAircraft: true,
			Loadout: []MissileAmmo{{
				Count: 1, Loaded: loaded, AntiAircraft: true, Range: 10,
			}},
		}
	}
	newAS := func(loaded int) *MissileLauncher {
		return &MissileLauncher{
			AntiShip: true,
			Loadout: []MissileAmmo{{
				Count: 1, Loaded: loaded, AntiShip: true, Range: 20,
			}},
		}
	}
	planeFor := func(target object.Type, missiles ...*MissileLauncher) *Plane {
		return &Plane{
			Type: PlaneTypeMultirole, TargetType: target,
			DefensiveCannons: true, RemainRange: 100,
			Weapon: PlaneWeapon{
				Guns:     []*Gun{{AntiShip: true, AntiAircraft: true}},
				Missiles: missiles,
			},
		}
	}

	require.False(t, planeFor(object.TypePlane, newAA(1)).MustReturn(), "对空弹未打空时应继续接敌")
	require.True(t, planeFor(object.TypePlane, newAA(0)).MustReturn(), "对空弹打空后不应留下继续机炮狗斗")
	require.False(t, planeFor(object.TypeShip, newAS(1), newAA(0)).MustReturn(),
		"反舰弹仍应继续投送，哪怕自卫抗空弹已打空")
	require.True(t, planeFor(object.TypeShip, newAS(0), newAA(1)).MustReturn(),
		"反舰弹已打空后应返航，剩余自卫抗空弹不应迫使飞机留在敌区")

	ordinary := planeFor(object.TypePlane, newAA(0))
	ordinary.DefensiveCannons = false
	require.False(t, ordinary.MustReturn(), "旧机型导弹打空仍保持原规则")
}

// TestAirToShipMissileReleaseWindowAndAirborneDelay 验证空射反舰弹受最近/最远射程窗口与离舰稳定期约束。
// 场景：40 格射程、最近 40%、最远 90% 的合成反舰弹挂机；飞机先对 10/20/38 格目标发射，
// 再用经 FinishTakeoff 进入巡航的飞机在稳定期结束前一拍与结束拍向 20 格目标发射。
// 预期：10 格（低于 16 格）拒绝发射且不扣弹，20 格正常发射，38 格（超过 36 格）拒绝；
// 离舰后 2 秒前为 0 发，到第 2 秒才发射 1 发；失败意味着仍会贴脸或刚起飞就丢反舰弹。
// 覆盖：MissileLauncher.launch 的 MinLaunchRangeRatio 门槛、Plane.Fire 的 airborneShipMissileLaunchReady 门槛与 FinishTakeoff 记录。
func TestAirToShipMissileReleaseWindowAndAirborneDelay(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	const bulletName = "test-standoff-asm"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           100,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 90},
		LaunchSpeedRatio: 0.5,
		AccelerationTime: 1,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	newLauncher := func() *MissileLauncher {
		return &MissileLauncher{
			Name: "test-standoff-launcher", BulletName: bulletName, BulletCount: 10,
			ReloadTime: 0, Range: 40, BulletSpeed: 0.1, AntiShip: true,
			LaunchRangeRatio: 0.9, MinLaunchRangeRatio: 0.4,
			LeftFiringArc:  FiringArc{Start: 180, End: 360},
			RightFiringArc: FiringArc{Start: 0, End: 180},
		}
	}
	newPlane := func(launcher *MissileLauncher) *Plane {
		return &Plane{
			Uid: "standoff-jet", Type: PlaneTypeAttacker, CurHP: 100,
			CurPos: objPos.NewR(10, 80), CurRotation: 0, BelongPlayer: faction.HumanAlpha,
			Length: 10, Width: 10, Weapon: PlaneWeapon{Missiles: []*MissileLauncher{launcher}},
		}
	}
	target := &BattleShip{
		Uid: "standoff-target", Type: ShipTypeCruiser, CurHP: 1000, TotalHP: 1000,
		BelongPlayer: faction.ComputerAlpha,
	}

	launcher := newLauncher()
	plane := newPlane(launcher)
	SetSimTick(100)
	target.CurPos = objPos.NewR(10, 70) // 距离 10，低于最近发射距离 16
	require.Empty(t, plane.Fire(target), "低于最近发射距离不应贴脸发射")
	require.Zero(t, launcher.ShotCountBeforeReload, "拒射不应消耗弹药")
	require.True(t, plane.Weapon.AntiShipMissilesTooClose(10))
	require.False(t, plane.Weapon.AntiShipMissilesTooClose(20))

	target.CurPos = objPos.NewR(10, 60) // 距离 20，处于发射窗口内
	require.Len(t, plane.Fire(target), 1, "发射窗口内应正常发射")
	target.CurPos = objPos.NewR(10, 42) // 距离 38，高于最远发射距离 36
	SetSimTick(101)
	require.Empty(t, plane.Fire(target), "远于最远发射距离不应发射")

	launcher2 := newLauncher()
	plane2 := newPlane(launcher2)
	target.CurPos = objPos.NewR(10, 60) // 距离 20
	SetSimTick(500)
	plane2.FinishTakeoff()
	SetSimTick(500 + ReloadTicks(airborneShipMissileDelaySeconds) - 1)
	require.Empty(t, plane2.Fire(target), "完成爬升后的稳定期结束前不应发射反舰弹")
	SetSimTick(500 + ReloadTicks(airborneShipMissileDelaySeconds))
	require.Len(t, plane2.Fire(target), 1, "稳定期结束后在射程窗口内应发射")
}
