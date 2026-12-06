package manager

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// newNuclearTestShip 造一艘用于核爆 AoE 断言的 58000 HP 战列舰。
func newNuclearTestShip(uid string, x, y float64) *objUnit.BattleShip {
	return &objUnit.BattleShip{
		Uid:                       uid,
		TotalHP:                   58000,
		CurHP:                     58000,
		HorizontalDamageReduction: 0.5,
		VerticalDamageReduction:   0.3,
		CurPos:                    objPos.NewR(x, y),
		BelongPlayer:              faction.ComputerAlpha,
	}
}

// newNuclearTestPlane 造一架用于核爆 AoE 断言的 100 HP 飞机。
func newNuclearTestPlane(uid string, x, y float64) *objUnit.Plane {
	return &objUnit.Plane{
		Uid:             uid,
		Name:            uid,
		TotalHP:         100,
		CurHP:           100,
		DamageReduction: 0.5,
		CurPos:          objPos.NewR(x, y),
		BelongPlayer:    faction.ComputerAlpha,
		Flight:          objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
}

// TestNuclearBlastDamagesShipsAndPlanesByDistance 验证核爆按爆心距衰减，同时结算舰船与飞机。
// 场景：3 格核爆在 (10,10)，敌舰在 0 / 1.5 / 3.0 / 3.1 格，敌机在 0.5 / 1.5 / 3.0 / 3.2 格；
// 另有 1 格内的友舰、友机与下潜潜艇；FriendlyFire=false。
// 预期：中心舰 14000 伤害、1.5 格 11400、3.0 格 4900，3.1 格与友军/下潜潜艇不掉血；
// 3 格内敌机全部被击落，3.2 格与友机保持 100 HP；结算后 bt.Damage 还原 20000、bt.Plunge 还原 0。
// 覆盖：resolveNuclearDamage 的 eachShip / eachPlane 半径过滤、垂直装甲结算、FriendlyFire 与 Submerged 分支。
func TestNuclearBlastDamagesShipsAndPlanesByDistance(t *testing.T) {
	center := newNuclearTestShip("center", 10, 10)
	near := newNuclearTestShip("near", 11.5, 10)
	edge := newNuclearTestShip("edge", 13, 10)
	outside := newNuclearTestShip("outside", 13.1, 10)
	friendlyShip := newNuclearTestShip("friendly-ship", 10, 11)
	friendlyShip.BelongPlayer = faction.HumanAlpha
	submerged := newNuclearTestShip("submerged", 10, 9)
	submerged.Type = objUnit.ShipTypeSubmarine
	submerged.Submarine.DiveState = objUnit.DiveStateSubmerged

	centerPlane := newNuclearTestPlane("center-plane", 10, 10.5)
	nearPlane := newNuclearTestPlane("near-plane", 11.5, 11)
	edgePlane := newNuclearTestPlane("edge-plane", 13, 10)
	outsidePlane := newNuclearTestPlane("outside-plane", 13.2, 10)
	friendlyPlane := newNuclearTestPlane("friendly-plane", 10, 9.5)
	friendlyPlane.BelongPlayer = faction.HumanAlpha

	missionState := &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				center.Uid: center, near.Uid: near, edge.Uid: edge, outside.Uid: outside,
				friendlyShip.Uid: friendlyShip, submerged.Uid: submerged,
			},
			Planes: map[string]*objUnit.Plane{
				centerPlane.Uid: centerPlane, nearPlane.Uid: nearPlane,
				edgePlane.Uid: edgePlane, outsidePlane.Uid: outsidePlane,
				friendlyPlane.Uid: friendlyPlane,
			},
		},
	}
	missionState.UI.GameOpts.FriendlyFire = false
	manager := &MissionManager{state: missionState}
	manager.rebuildCombatBuckets()

	bt := &objBullet.Bullet{
		Name:           "test-nuclear-missile",
		Type:           objBullet.TypeMissile,
		Nuclear:        true,
		Damage:         20000,
		CriticalRate:   0,
		BlastRadius:    3.0,
		TargetObjType:  object.TypeShip,
		BelongPlayer:   faction.HumanAlpha,
		CurPos:         objPos.NewR(10, 10),
		Shooter:        "shooter",
		ShooterObjType: object.TypeShip,
		TargetShipUid:  center.Uid,
	}
	manager.resolveNuclearDamage(bt)

	assertShipDamage := func(ship *objUnit.BattleShip, want float64) {
		t.Helper()
		got := ship.TotalHP - ship.CurHP
		if math.Abs(got-want) > 1 {
			t.Fatalf("%s damage = %.1f, want %.1f", ship.Uid, got, want)
		}
	}
	assertShipDamage(center, 14000)
	assertShipDamage(near, 11400)
	assertShipDamage(edge, 4900)
	for _, ship := range []*objUnit.BattleShip{outside, friendlyShip, submerged} {
		if ship.CurHP != ship.TotalHP {
			t.Fatalf("%s HP = %.0f, want untouched %.0f", ship.Uid, ship.CurHP, ship.TotalHP)
		}
	}
	for _, plane := range []*objUnit.Plane{centerPlane, nearPlane, edgePlane} {
		if plane.CurHP != 0 {
			t.Fatalf("%s HP = %.0f, want destroyed", plane.Uid, plane.CurHP)
		}
	}
	for _, plane := range []*objUnit.Plane{outsidePlane, friendlyPlane} {
		if plane.CurHP != plane.TotalHP {
			t.Fatalf("%s HP = %.0f, want untouched %.0f", plane.Uid, plane.CurHP, plane.TotalHP)
		}
	}
	if math.Abs(bt.Damage-20000) > 1e-9 {
		t.Fatalf("bt.Damage = %v, want restored 20000", bt.Damage)
	}
	if bt.Plunge != 0 {
		t.Fatalf("bt.Plunge = %v, want restored 0", bt.Plunge)
	}
	if bt.HitKind != "nuclear_blast" {
		t.Fatalf("HitKind = %q, want nuclear_blast", bt.HitKind)
	}
	if bt.HitObjType != object.TypeShip {
		t.Fatalf("HitObjType = %v, want ship", bt.HitObjType)
	}
}

// TestNuclearBlastFriendlyFireOption 验证打开 FriendlyFire 后核爆同样会伤及友军。
// 场景：友舰与友机都在爆心 0 格，FriendlyFire=true；关闭时由上一个测试覆盖。
// 预期：友舰掉 14000 HP、友机被击落；失败意味着核爆把友军无条件排除了。
// 覆盖：resolveNuclearDamage 在 FriendlyFire=true 时不再跳过同阵营目标。
func TestNuclearBlastFriendlyFireOption(t *testing.T) {
	friendlyShip := newNuclearTestShip("friendly-ship", 10, 10)
	friendlyShip.BelongPlayer = faction.HumanAlpha
	friendlyPlane := newNuclearTestPlane("friendly-plane", 10, 10)
	friendlyPlane.BelongPlayer = faction.HumanAlpha
	missionState := &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{friendlyShip.Uid: friendlyShip},
			Planes: map[string]*objUnit.Plane{friendlyPlane.Uid: friendlyPlane},
		},
	}
	missionState.UI.GameOpts.FriendlyFire = true
	manager := &MissionManager{state: missionState}
	manager.rebuildCombatBuckets()
	bt := &objBullet.Bullet{
		Type: objBullet.TypeMissile, Nuclear: true, Damage: 20000,
		BlastRadius: 3.0, TargetObjType: object.TypeShip,
		BelongPlayer: faction.HumanAlpha, CurPos: objPos.NewR(10, 10),
		Shooter: "shooter", ShooterObjType: object.TypeShip,
	}
	manager.resolveNuclearDamage(bt)
	if friendlyShip.CurHP >= friendlyShip.TotalHP {
		t.Fatal("friendly ship should take nuclear blast damage when FriendlyFire is on")
	}
	if friendlyPlane.CurHP != 0 {
		t.Fatalf("friendly plane HP = %.0f, want destroyed", friendlyPlane.CurHP)
	}
}

// TestNuclearMissileDetonatesAtClosestApproach 验证核导弹在最近点 / 引信距离 / 寿命耗尽时引爆。
// 场景：目标在 (10,10)，导弹从 (10,8) 朝南接近；随后到 (10,9.5) 朝东（最近点），再到 (10,9.8) 贴脸，
// 最后把寿命设为 0 并挪到 (0,0)。
// 预期：接近途中不引爆；最近点、0.2 格贴脸、寿命耗尽三种情况都返回 true。
// 覆盖：nuclearMissileShouldDetonate 的距离 > BlastRadius 分支、0.35 格引信、速度/目标方向点积与 Life<=0 分支。
func TestNuclearMissileDetonatesAtClosestApproach(t *testing.T) {
	manager := &MissionManager{state: &state.MissionState{}}
	bt := &objBullet.Bullet{
		Type: objBullet.TypeMissile, Nuclear: true, BlastRadius: 3.0,
		Life: 100, Rotation: 180, CurPos: objPos.NewR(10, 8),
		GuidePos: objPos.NewR(10, 10),
	}
	if manager.nuclearMissileShouldDetonate(bt) {
		t.Fatal("missile detonated while still approaching the target")
	}
	bt.CurPos = objPos.NewR(10, 9.5)
	bt.Rotation = 90
	if !manager.nuclearMissileShouldDetonate(bt) {
		t.Fatal("missile should detonate at the closest approach point")
	}
	bt.CurPos = objPos.NewR(10, 9.8)
	bt.Rotation = 180
	if !manager.nuclearMissileShouldDetonate(bt) {
		t.Fatal("missile should detonate inside the 0.35-cell fuse radius")
	}
	bt.Life = 0
	bt.CurPos = objPos.NewR(0, 0)
	if !manager.nuclearMissileShouldDetonate(bt) {
		t.Fatal("missile should detonate when its life runs out")
	}
}

// TestNuclearMissileDetonatesThroughUpdateShotBullets 验证核导弹在 updateShotBullets 主循环里真正引爆并结算伤害。
// 场景：目标舰在 (10,10)，核导弹从 (10,8) 朝南、速度 0.1、寿命 100；主循环最多推进 50 拍。
// 预期：导弹从 ForwardingBullets 移除，目标舰 CurHP 低于 TotalHP；失败意味着分支没有接进主循环。
// 覆盖：updateShotBullets 的核导弹分支、guideBullet/Forward 推进、resolveNuclearDamage 与到达弹药移除。
func TestNuclearMissileDetonatesThroughUpdateShotBullets(t *testing.T) {
	target := newNuclearTestShip("target", 10, 10)
	missionState := &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{target.Uid: target},
			Planes: map[string]*objUnit.Plane{},
		},
	}
	bt := &objBullet.Bullet{
		Name: "test-nuclear-missile", Type: objBullet.TypeMissile, Nuclear: true,
		Damage: 20000, BlastRadius: 3.0, TargetObjType: object.TypeShip,
		BelongPlayer: faction.HumanAlpha, Shooter: "shooter", ShooterObjType: object.TypeShip,
		CurPos: objPos.NewR(10, 8), Rotation: 180, Speed: 0.1, Life: 100,
		TargetShipUid: target.Uid, GuidePos: target.CurPos,
	}
	missionState.Arena.ForwardingBullets = []*objBullet.Bullet{bt}
	manager := &MissionManager{headless: true, state: missionState}
	for i := 0; i < 50 && len(missionState.Arena.ForwardingBullets) > 0; i++ {
		manager.updateShotBullets()
	}
	if len(missionState.Arena.ForwardingBullets) != 0 {
		t.Fatalf("nuclear missile still in flight after 50 ticks")
	}
	if target.CurHP >= target.TotalHP {
		t.Fatalf("target HP = %.0f, want less than %.0f", target.CurHP, target.TotalHP)
	}
}

// TestNuclearMissileDoesNotDetonateOverLand 验证核导弹飞越陆地时不会把陆地当成命中点。
// 场景：地图 (10,8) 为陆地，导弹在 (10,8) 上空朝南飞向 (10,10) 的目标，寿命 100，仍在接近。
// 预期：nuclearMissileShouldDetonate 返回 false；旧实现会在 bulletFallObjType==Land 时立即引爆。
// 覆盖：MapCfg 陆地判定与核导弹引爆条件；只有寿命耗尽 / 引信 / 最近点才引爆。
func TestNuclearMissileDoesNotDetonateOverLand(t *testing.T) {
	mapData := make(mapcfg.MapData, 12)
	for i := 0; i < 12; i++ {
		mapData = append(mapData, "...........")
	}
	mapData[8] = "..........L"
	manager := &MissionManager{state: &state.MissionState{
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{
			MapCfg: &mapcfg.MapCfg{Map: mapData},
		}},
	}}
	bt := &objBullet.Bullet{
		Type: objBullet.TypeMissile, Nuclear: true, BlastRadius: 3.0,
		Life: 100, Rotation: 180, CurPos: objPos.NewR(10, 8),
		GuidePos: objPos.NewR(10, 10),
	}
	if manager.nuclearMissileShouldDetonate(bt) {
		t.Fatal("nuclear missile detonated over land while still approaching the target")
	}
	bt.CurPos = objPos.NewR(10, 9.8)
	if !manager.nuclearMissileShouldDetonate(bt) {
		t.Fatal("nuclear missile should still detonate at the fuse distance")
	}
}
