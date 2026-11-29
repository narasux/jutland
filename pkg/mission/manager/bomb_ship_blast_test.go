package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// newTakingOffTestPlane 造一架正在甲板/跑道滑跑的飞机。
// 手工构造的实例没有滑跑长度，IsOnGround 按地面处理，正好用来模拟滑跑中的飞机。
func newTakingOffTestPlane(uid, baseUid string, x, y float64) *objUnit.Plane {
	return &objUnit.Plane{
		Uid: uid, TotalHP: 100, CurHP: 100,
		CurPos:       objPos.NewR(x, y),
		BelongShip:   baseUid,
		BelongPlayer: faction.ComputerAlpha,
		Flight:       objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseTakingOff},
	}
}

// TestBombHitShipDamagesTakingOffPlanes 验证炸弹命中舰体时，本舰与附近正在起飞的飞机会被波及。
// 场景：炸弹 40 伤害命中 (10,10) 的敌舰 cv；cv 甲板上有一架滑跑中的飞机（离爆心 2 格，
// 超出 1 格爆炸半径），邻舰有一架 0.3 格内的滑跑飞机、5 格外的滑跑飞机，以及 cv 上
// 一架巡航中的飞机；FriendlyFire=false。
// 预期：cv 掉 40 HP；cv 甲板飞机与 0.3 格内邻舰飞机各掉 40 HP（本舰甲板不受 1 格半径限制），
// 远处的滑跑飞机和巡航飞机保持 100 HP。失败说明炸弹命中舰体不会伤及甲板飞机，
// 或爆炸半径错误地波及了空中目标。
// 覆盖：updateShotBullets 的舰体命中分支调用 damageGroundPlanesFromShipHit，
// 断言四架飞机与舰船的 HP。
func TestBombHitShipDamagesTakingOffPlanes(t *testing.T) {
	carrier := &objUnit.BattleShip{
		Uid: "cv", TotalHP: 1000, CurHP: 1000, Length: 128, Width: 32,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.ComputerAlpha,
	}
	deckPlane := newTakingOffTestPlane("deck-plane", carrier.Uid, 12, 10)
	nearPlane := newTakingOffTestPlane("near-plane", "other", 10.3, 10)
	farPlane := newTakingOffTestPlane("far-plane", "other", 15, 10)
	airborne := &objUnit.Plane{
		Uid: "airborne", TotalHP: 100, CurHP: 100,
		CurPos:       objPos.NewR(10.2, 10.2),
		BelongShip:   carrier.Uid,
		BelongPlayer: faction.ComputerAlpha,
		Flight:       objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}

	bomb := &objBullet.Bullet{
		Type: objBullet.TypeBomb, Damage: 40, CriticalRate: 0, Plunge: 1,
		TargetObjType: object.TypeShip, Shooter: "sb2c",
		ShooterObjType: object.TypePlane, BelongPlayer: faction.HumanAlpha,
		CurPos: objPos.NewR(10, 12), TargetPos: objPos.NewR(10, 10),
		Speed: 0.5, Life: 60,
	}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships:  map[string]*objUnit.BattleShip{carrier.Uid: carrier},
				Planes: map[string]*objUnit.Plane{},
				ForwardingBullets: []*objBullet.Bullet{
					bomb,
				},
			},
		},
	}
	manager.state.UI.GameOpts.FriendlyFire = false
	for _, plane := range []*objUnit.Plane{deckPlane, nearPlane, farPlane, airborne} {
		manager.state.Arena.Planes[plane.Uid] = plane
	}

	for i := 0; i < 100 && len(manager.state.Arena.ForwardingBullets) > 0; i++ {
		manager.updateShotBullets()
	}

	if carrier.CurHP != 960 {
		t.Fatalf("carrier HP = %.0f, want 960 after the bomb hit", carrier.CurHP)
	}
	if deckPlane.CurHP != 60 {
		t.Fatalf("deck plane HP = %.0f, want 60: a bomb on the hull must hit planes rolling on deck", deckPlane.CurHP)
	}
	if nearPlane.CurHP != 60 {
		t.Fatalf("nearby plane HP = %.0f, want 60 inside the blast radius", nearPlane.CurHP)
	}
	if farPlane.CurHP != 100 {
		t.Fatalf("far plane HP = %.0f, want 100 outside the blast radius", farPlane.CurHP)
	}
	if airborne.CurHP != 100 {
		t.Fatalf("airborne plane HP = %.0f, want 100, bombs must not hit cruising planes", airborne.CurHP)
	}
}

// TestBombCannotHitClimbingPlane 验证炸弹落向已经离舰爬升的飞机时不会命中。
// 场景：飞机从航母 (10,10) 起飞并推进到爬升段（Phase 仍是 taking_off，但 IsOnGround=false），
// 炸弹从飞机正后方 3 格处瞄准其位置、Plunge=1 推进；若没有落点仍是地面飞机的判定，
// 弹道会直接穿过机体重伤/击落这架已经在空中的飞机。
// 预期：飞机保持 100 HP，炸弹 HitObjType 不是 TypePlane；失败说明炸弹仍能点名空中的飞机。
// 覆盖：updateShotBullets 的 TypePlane 分支对 TypeBomb 增加 IsOnGround 门槛，
// 断言爬升飞机的 HP 与落点类型。
func TestBombCannotHitClimbingPlane(t *testing.T) {
	carrier := &objUnit.BattleShip{
		Uid: "cv", TotalHP: 1000, CurHP: 1000, Length: 128, Width: 32,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.ComputerAlpha,
	}
	climbing := &objUnit.Plane{
		Uid: "climbing", TotalHP: 100, CurHP: 100, Length: 10, Width: 10, MaxSpeed: 10,
		BelongShip: carrier.Uid, BelongPlayer: faction.ComputerAlpha,
	}
	climbing.StartTakeoff(carrier, objUnit.TakeoffPoint{Forward: 0.4, RunLength: 0.5})
	for i := 0; i < 600 && climbing.IsOnGround(); i++ {
		climbing.UpdateTakeoff(nil, carrier)
	}
	if climbing.IsOnGround() {
		t.Fatal("setup: plane should have left the deck and be climbing")
	}
	if climbing.Flight.Phase != objUnit.PlaneFlightPhaseTakingOff {
		t.Fatalf("setup: phase = %s, want still taking off", climbing.Flight.Phase)
	}

	start := objPos.NewR(climbing.CurPos.RX, climbing.CurPos.RY+3)
	bomb := &objBullet.Bullet{
		Type: objBullet.TypeBomb, Damage: 40, CriticalRate: 0, Plunge: 1,
		TargetObjType: object.TypePlane, Shooter: "sb2c",
		ShooterObjType: object.TypePlane, BelongPlayer: faction.HumanAlpha,
		CurPos: start, TargetPos: climbing.CurPos.Copy(),
		Speed: 0.5, Life: 60, Rotation: start.Angle(climbing.CurPos),
	}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships:             map[string]*objUnit.BattleShip{carrier.Uid: carrier},
				Planes:            map[string]*objUnit.Plane{climbing.Uid: climbing},
				ForwardingBullets: []*objBullet.Bullet{bomb},
			},
		},
	}
	manager.state.UI.GameOpts.FriendlyFire = false

	for i := 0; i < 200 && len(manager.state.Arena.ForwardingBullets) > 0; i++ {
		manager.updateShotBullets()
	}

	if climbing.CurHP != 100 {
		t.Fatalf(
			"climbing plane HP = %.0f, want 100: bombs must not hit planes that already left the deck",
			climbing.CurHP,
		)
	}
	if bomb.HitObjType == object.TypePlane {
		t.Fatalf("bomb hit type = %v, want no direct plane hit", bomb.HitObjType)
	}
}
