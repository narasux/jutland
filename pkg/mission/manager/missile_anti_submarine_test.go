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

// TestAntiSubmarineMissilesCapAtTwoPerSubmarine 验证同一艘潜艇同时最多只占用两发在飞反潜导弹。
// 场景：一艘已装填长缨-8 的 055 在 (10,10)，10 格外有一艘 206 HP 的下潜潜艇；分别构造
// 已有 1 发、已有 2 发长缨-8 在飞的两种局面，各跑一次 updateShipWeaponFire。
// 预期：1 发在飞时允许再补 1 发（ForwardingBullets 从 1 变 2、占用数为 2）；
// 2 发在飞时不再补射（仍为 2），AntiSubmarine 仍指向潜艇给火炮/火箭用，
// 但 AntiSubmarineMissileTarget 为空；清空在飞弹后发射架恢复发射。
// 失败意味着 055 会在第一发命中前按 1 秒间隔连续补射 4~5 发，或名额把正常的双发点射也挡掉。
// 覆盖：updateShipWeaponFire 的在飞反潜武器计数、shipFireTargets 的两发名额门限、
// FireAt 对 AntiSubmarineMissileTarget 为空的跳过分支，以及名额清空后的恢复发射。
func TestAntiSubmarineMissilesCapAtTwoPerSubmarine(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	newSetup := func(inflight int) (*MissionManager, *objUnit.BattleShip, *objUnit.BattleShip) {
		shooter := &objUnit.BattleShip{
			Uid: "nanchang", Type: objUnit.ShipTypeDestroyer, CurHP: 13000,
			CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
			Length: 180, Width: 22,
		}
		shooter.Weapon.MaxToSubmergedRange = 20
		shooter.Weapon.Missiles = []*objUnit.MissileLauncher{{
			Name: "test-yu8", ReloadTime: 10, Range: 20, BulletSpeed: 0.07,
			AntiSubmarine: true, BulletName: "CN/MSL/2006/CY-8",
			LeftFiringArc:  objUnit.FiringArc{Start: 0, End: 360},
			RightFiringArc: objUnit.FiringArc{Start: 0, End: 360},
		}}
		sub := &objUnit.BattleShip{
			Uid: "sub", Type: objUnit.ShipTypeSubmarine, TotalHP: 206, CurHP: 206,
			CurPos: objPos.NewR(20, 10), BelongPlayer: faction.ComputerAlpha,
		}
		sub.Submarine.DiveState = objUnit.DiveStateSubmerged

		bullets := make([]*objBullet.Bullet, 0, inflight)
		for range inflight {
			bullets = append(bullets, &objBullet.Bullet{
				Name: "CN/MSL/2006/CY-8", Type: objBullet.TypeMissile, AntiSubmarine: true,
				TargetShipUid: sub.Uid, TargetObjType: object.TypeShip,
				CurPos: shooter.CurPos, GuidePos: sub.CurPos,
			})
		}
		return &MissionManager{headless: true, state: &state.MissionState{
			Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha, IgnoreFog: true},
			Arena: state.MissionArenaState{
				Ships:             map[string]*objUnit.BattleShip{shooter.Uid: shooter, sub.Uid: sub},
				ForwardingBullets: bullets,
			},
		}}, shooter, sub
	}

	// 已有一发在飞：允许补第二发，形成双发点射。
	m, _, sub := newSetup(1)
	m.updateShipWeaponFire()
	require.Len(t, m.state.Arena.ForwardingBullets, 2, "一发在飞时应允许再补一发")
	require.Equal(t, 2, m.antiSubmarineWeaponReservations[sub.Uid])

	// 已有两发在飞：发射架空等，直到其中一发命中或失效。
	m, shooter, sub := newSetup(2)
	m.updateShipWeaponFire()
	require.Len(t, m.state.Arena.ForwardingBullets, 2, "两发在飞时不应再补射第三发")
	require.Equal(t, 2, m.antiSubmarineWeaponReservations[sub.Uid])

	targets := m.shipFireTargets(shooter)
	require.NotNil(t, targets.AntiSubmarine, "火炮 / 火箭仍应能继续攻击潜艇")
	require.Nil(t, targets.AntiSubmarineMissileTarget, "名额已满时发射架应空等")

	// 在飞弹全部清空后，发射架恢复开火。
	m.state.Arena.ForwardingBullets = nil
	m.updateShipWeaponFire()
	require.Len(t, m.state.Arena.ForwardingBullets, 1, "在飞反潜武器清空后应恢复发射")
	require.Equal(t, sub.Uid, m.state.Arena.ForwardingBullets[0].TargetShipUid)
}
