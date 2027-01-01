package unit

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestSubmarineGuidedTorpedoAttacksFrontHemisphere 验证潜艇制导鱼雷可覆盖前半球内、管射界外的目标。
// 场景：潜艇朝北，艏管射界为右 0–10°、左 350–360°；目标在射程内，分别位于相对艇艏 5°、60°、90°、120°；
// 同时对照非制导鱼雷和 SubmarineLaunched=false 的制导发射器攻击 60° 目标。
// 预期：潜艇制导鱼雷在 5° 时按原瞄准线出管，在 60°、90° 时沿最近管射界边缘 10° 出管并锁定目标；
// 120° 后半球、60° 非制导鱼雷和 60° 非潜艇制导发射器均不出弹。若仍按 ±10° 管射界直接拒射，60°/90° 会失败。
// 覆盖：Fire 的潜艇制导前半球分支、nearestFiringArcAngle 的最近管射界边缘选择、
// 前半球与后半球边界、制导/非制导与潜艇/非潜艇发射器的差异。
func TestSubmarineGuidedTorpedoAttacksFrontHemisphere(t *testing.T) {
	const (
		guidedName = "test/sub-front-guided"
		plainName  = "test/sub-front-plain"
	)
	oldGuided, hadGuided := objBullet.Map[guidedName]
	oldPlain, hadPlain := objBullet.Map[plainName]
	objBullet.Map[guidedName] = &objBullet.Bullet{
		Name: guidedName, Type: objBullet.TypeTorpedo, Damage: 100,
		Guidance: &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 120},
	}
	objBullet.Map[plainName] = &objBullet.Bullet{
		Name: plainName, Type: objBullet.TypeTorpedo, Damage: 100,
	}
	t.Cleanup(func() {
		if hadGuided {
			objBullet.Map[guidedName] = oldGuided
		} else {
			delete(objBullet.Map, guidedName)
		}
		if hadPlain {
			objBullet.Map[plainName] = oldPlain
		} else {
			delete(objBullet.Map, plainName)
		}
	})
	oldTick := SimTick()
	SetSimTick(100)
	t.Cleanup(func() { SetSimTick(oldTick) })

	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeSubmarine, CurHP: 100, TotalHP: 100,
		Length: 128, Width: 10, CurPos: objPos.NewR(50, 50), BelongPlayer: faction.HumanAlpha,
	}
	targetAt := func(bearing float64) *BattleShip {
		radians := bearing * math.Pi / 180
		return &BattleShip{
			Uid: "target", Type: ShipTypeDestroyer, CurHP: 100, TotalHP: 100,
			CurPos: objPos.NewR(
				shooter.CurPos.RX+math.Sin(radians)*10,
				shooter.CurPos.RY-math.Cos(radians)*10,
			),
			BelongPlayer: faction.ComputerAlpha,
		}
	}
	newLauncher := func(bulletName string, submarineLaunched bool) *TorpedoLauncher {
		return &TorpedoLauncher{
			Name: "test/front-arc-launcher", BulletName: bulletName,
			BulletCount: 1, ReloadTime: 30, Range: 20, BulletSpeed: 0.2,
			RightFiringArc:    FiringArc{Start: 0, End: 10},
			LeftFiringArc:     FiringArc{Start: 350, End: 360},
			SubmarineLaunched: submarineLaunched,
			FanStride:         1, FanTracks: 1,
		}
	}

	for _, tc := range []struct {
		name         string
		bulletName   string
		submarine    bool
		bearing      float64
		wantFired    bool
		wantRotation float64
	}{
		{name: "guided in arc", bulletName: guidedName, submarine: true, bearing: 5, wantFired: true, wantRotation: 5},
		{
			name: "guided front off arc", bulletName: guidedName, submarine: true,
			bearing: 60, wantFired: true, wantRotation: 10,
		},
		{name: "guided front beam", bulletName: guidedName, submarine: true, bearing: 90, wantFired: true, wantRotation: 10},
		{name: "guided rear hemisphere", bulletName: guidedName, submarine: true, bearing: 120, wantFired: false},
		{name: "unguided front off arc", bulletName: plainName, submarine: true, bearing: 60, wantFired: false},
		{name: "surface guided front off arc", bulletName: guidedName, submarine: false, bearing: 60, wantFired: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := targetAt(tc.bearing)
			bullets := newLauncher(tc.bulletName, tc.submarine).Fire(shooter, target)
			require.Len(t, bullets, boolToInt(tc.wantFired), "fire result")
			if !tc.wantFired {
				return
			}
			bt := bullets[0]
			require.InDelta(t, tc.wantRotation, bt.Rotation, 1e-9, "launch bearing should clamp to tube arc edge")
			require.Equal(t, target.Uid, bt.TargetShipUid, "fired guided torpedo should still lock the real target")
		})
	}
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
