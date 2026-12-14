package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestTridentMIRVDetonatesSevenMushroomClouds 验证三叉戟母弹释放 7 枚分弹头后，
// 1 个中心点和 6 个环向点各自生成一朵核爆，最终为 7 朵蘑菇云。
// 场景：母弹在 (10,9.5) 飞向 (10,12)，释放半径 2.5、散布 3；靶舰 100 万 HP 静止在 (10,12)，
// 分弹头模板为 22000 伤害、1.2 格核爆半径的核导弹，DisplayHitEffects 开启。
// 预期：首拍释放后 ForwardingBullets 为 7 枚；继续推进 200 拍后核爆特效 KindNuclearBlast 恰为 7 朵，
// 靶舰 HP 下降；失败说明分弹头没有释放、母弹仍按单弹头结算，或有落点被错误合并。
// 覆盖：updateShotBullets 的 MIRV 释放分支、母弹退出结算、分弹头核爆与特效计数。
func TestTridentMIRVDetonatesSevenMushroomClouds(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const warheadName = "test/trident-w76"
	oldWarhead, hadWarhead := objBullet.Map[warheadName]
	objBullet.Map[warheadName] = &objBullet.Bullet{
		Name: warheadName, Type: objBullet.TypeMissile, Nuclear: true,
		Damage: 22000, BlastRadius: 1.2,
	}
	t.Cleanup(func() {
		if hadWarhead {
			objBullet.Map[warheadName] = oldWarhead
		} else {
			delete(objBullet.Map, warheadName)
		}
	})

	target := &objUnit.BattleShip{
		Uid: "target", TotalHP: 1_000_000, CurHP: 1_000_000,
		Length: 493, Width: 54,
		CurPos: objPos.NewR(10, 12), BelongPlayer: faction.ComputerAlpha,
	}
	bus := &objBullet.Bullet{
		Name: "US/MSL/2030/UGM-133A", Type: objBullet.TypeMissile, Nuclear: true,
		Damage: 22000, BlastRadius: 1.2,
		CurPos: objPos.NewR(10, 9.5), TargetPos: objPos.NewR(10, 12), GuidePos: objPos.NewR(10, 12),
		Rotation: 180, Speed: 0.2, MaxSpeed: 0.2, Life: 30,
		TargetObjType: object.TypeShip, TargetUID: target.Uid,
		Shooter: "america", ShooterName: "america", ShooterType: string(objUnit.ShipTypeAircraftCarrier),
		WeaponName: "US/Trident/16/UGM-133A", BelongPlayer: faction.HumanAlpha,
		MIRV: &objBullet.MIRVConfig{
			Count: 7, Warhead: warheadName, ReleaseRadius: 2.5, Spread: 3,
		},
	}
	manager := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{target.Uid: target},
			ForwardingBullets: []*objBullet.Bullet{bus},
		},
	}}
	manager.state.UI.GameOpts.DisplayHitEffects = true

	manager.updateShotBullets()
	require.Len(t, manager.state.Arena.ForwardingBullets, 7, "MIRV should release seven warheads")

	for i := 0; i < 200 && len(manager.state.Arena.ForwardingBullets) > 0; i++ {
		manager.updateShotBullets()
	}

	nuclearBlasts := 0
	for _, explosion := range manager.state.Arena.Explosions {
		if explosion.Kind == objExplosion.KindNuclearBlast {
			nuclearBlasts++
		}
	}
	require.Equal(t, 7, nuclearBlasts, "seven warheads should produce seven mushroom clouds")
	require.Less(t, target.CurHP, target.TotalHP)
}
