package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestGunApplyAirburst 验证近炸引信只给对空炮弹写入 proximity/blast 参数。
// 场景：高射炮对飞机与来袭导弹开火时应生成空爆弹；对舰平射炮弹不应带空爆参数；无配置的炮不应产生爆炸。
// 预期：对空弹与反导弹 ProximityRadius/BlastRadius 等于炮配置且 HasAirburst，VTFragmentChance 从炮配置写入；
// 对舰弹两者为 0；空配置炮对空也不爆炸。
// 覆盖：构造四组 Gun/Bullet，调用 applyAirburst 后逐字段断言，包括炮级 VT 破片概率透传。
func TestGunApplyAirburst(t *testing.T) {
	gun := &Gun{ProximityRadius: 0.20, BlastRadius: 0.32, VTFragmentChance: 0.10}

	planeShell := &objBullet.Bullet{TargetObjType: object.TypePlane}
	gun.applyAirburst(planeShell, object.TypePlane)
	assert.InDelta(t, 0.20, planeShell.ProximityRadius, 1e-9)
	assert.InDelta(t, 0.32, planeShell.BlastRadius, 1e-9)
	assert.InDelta(t, 0.10, planeShell.VTFragmentChance, 1e-9)
	assert.True(t, planeShell.HasAirburst())

	missileShell := &objBullet.Bullet{TargetObjType: object.TypeMissile}
	gun.applyAirburst(missileShell, object.TypeMissile)
	assert.InDelta(t, 0.20, missileShell.ProximityRadius, 1e-9)
	assert.InDelta(t, 0.32, missileShell.BlastRadius, 1e-9)
	assert.InDelta(t, 0.10, missileShell.VTFragmentChance, 1e-9)
	assert.True(t, missileShell.HasAirburst())

	shipShell := &objBullet.Bullet{}
	gun.applyAirburst(shipShell, object.TypeShip)
	assert.Equal(t, 0.0, shipShell.ProximityRadius)
	assert.Equal(t, 0.0, shipShell.BlastRadius)

	ww2 := &Gun{}
	plain := &objBullet.Bullet{}
	ww2.applyAirburst(plain, object.TypePlane)
	assert.Equal(t, 0.0, plain.BlastRadius)
}

// TestGunAntiAircraftRangeFactorOnlyScalesPlaneFire 验证炮级对空射程系数只限制舰炮打飞机，默认与对舰不受影响。
// 场景：测试舰炮 Range=20、对空/对舰均可用，在 15 格处分别放敌机与敌舰；系数省略时敌机可打，
// 系数 0.5 时 15 格敌机应被拒绝、8 格敌机可打，但 15 格敌舰仍可打。
// 预期：省略系数与对舰射击返回 1 发；0.5 系数在 15 格飞机返回 0 发、8 格飞机返回 1 发；
// 失败意味着现代炮默认被削弱，或对空平衡误伤了对舰/反导射程。
// 覆盖：Gun.Fire 的 AntiAircraftRangeFactor=0 默认、0.5 射程门限与目标类型过滤三个分支。
func TestGunAntiAircraftRangeFactorOnlyScalesPlaneFire(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test/aa-range-factor-shell"
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Name: bulletName, Type: objBullet.TypeShell, Damage: 10,
	}
	t.Cleanup(func() { delete(objBullet.Map, bulletName) })

	newGun := func(factor float64) *Gun {
		return &Gun{
			Name: bulletName, BulletName: bulletName, BulletCount: 1,
			Range: 20, BulletSpeed: 0.1, AntiShip: true, AntiAircraft: true,
			AntiAircraftRangeFactor: factor,
			LeftFiringArc:           FiringArc{Start: 0, End: 360},
			RightFiringArc:          FiringArc{Start: 0, End: 360},
		}
	}
	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeDestroyer,
		CurPos: objPos.NewR(10, 10), CurRotation: 0,
		BelongPlayer: faction.HumanAlpha,
	}
	planeAt := func(x float64) *Plane {
		return &Plane{
			Uid: "enemy-plane", CurPos: objPos.NewR(x, 10),
			TotalHP: 100, CurHP: 100, BelongPlayer: faction.ComputerAlpha,
		}
	}
	shipAt := func(x float64) *BattleShip {
		return &BattleShip{
			Uid: "enemy-ship", Type: ShipTypeDestroyer,
			CurPos: objPos.NewR(x, 10), TotalHP: 100, CurHP: 100,
			BelongPlayer: faction.ComputerAlpha,
		}
	}

	assert.Len(t, newGun(0).Fire(shooter, planeAt(25)), 1, "省略系数应按完整射程打飞机")
	assert.Empty(t, newGun(0.5).Fire(shooter, planeAt(25)), "0.5 系数应拒绝 15 格外的敌机")
	assert.Len(t, newGun(0.5).Fire(shooter, planeAt(18)), 1, "0.5 系数内 8 格敌机仍应可打")
	assert.Len(t, newGun(0.5).Fire(shooter, shipAt(25)), 1, "对空系数不应缩短对舰射程")
}
