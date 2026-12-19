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

const testAATargetingMissile = "test/aa-targeting-missile"

// newMissileTargetingShip 造一艘只带 n 座已装填导弹发射架的测试舰。
func newMissileTargetingShip(uid string, pos objPos.MapPos, mounts int) *objUnit.BattleShip {
	ship := &objUnit.BattleShip{
		Uid:          uid,
		CurHP:        1000,
		CurPos:       pos,
		BelongPlayer: faction.HumanAlpha,
	}
	ship.Weapon.MaxToPlaneRange = 20
	for range mounts {
		ship.Weapon.Missiles = append(ship.Weapon.Missiles, &objUnit.MissileLauncher{
			Name:           "test-missile",
			ReloadTime:     20,
			Range:          18,
			AntiAircraft:   true,
			RightFiringArc: objUnit.FiringArc{Start: 0, End: 180},
			LeftFiringArc:  objUnit.FiringArc{Start: 180, End: 360},
		})
	}
	return ship
}

// TestShipFireTargetsDistributesMissilesAcrossPlanes 验证每艘舰各自按距离分配不同飞机，跨舰不去重。
// 场景：两艘长滩各 2 座发射架，三架敌机在 4~5 格内；两舰各自的最近两架都是 p1/p2。
// 预期：两舰各自 MissileTargets 长度 2 且 UID 互不相同，第二艘仍能拿到与首舰重叠的 p1/p2；
// 失败意味着同一艘舰的两座发射架仍会齐射同一架飞机，或远层认领挡住了第二艘舰。
// 覆盖：shipFireTargets 的导弹候选收集、按距离排序与 MissilesReadyCount 上限。
func TestShipFireTargetsDistributesMissilesAcrossPlanes(t *testing.T) {
	first := newMissileTargetingShip("s1", objPos.NewR(10, 10), 2)
	second := newMissileTargetingShip("s2", objPos.NewR(12, 10), 2)
	planes := map[string]*objUnit.Plane{
		"p1": {Uid: "p1", CurPos: objPos.NewR(10, 14), BelongPlayer: faction.ComputerAlpha},
		"p2": {Uid: "p2", CurPos: objPos.NewR(12, 14), BelongPlayer: faction.ComputerAlpha},
		"p3": {Uid: "p3", CurPos: objPos.NewR(14, 14), BelongPlayer: faction.ComputerAlpha},
	}
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{first.Uid: first, second.Uid: second},
			Planes: planes,
		},
	}}
	m.rebuildCombatBuckets()

	firstTargets := m.shipFireTargets(first)
	require.Len(t, firstTargets.MissileTargets, 2)
	firstIDs := map[string]bool{}
	for _, target := range firstTargets.MissileTargets {
		firstIDs[target.ID()] = true
	}
	require.Len(t, firstIDs, 2, "首舰的两座发射架不应拿同一架飞机")

	secondTargets := m.shipFireTargets(second)
	require.Len(t, secondTargets.MissileTargets, 2, "第二艘舰也应分到本舰最近的两架")
	secondIDs := map[string]bool{}
	for _, target := range secondTargets.MissileTargets {
		secondIDs[target.ID()] = true
	}
	require.Len(t, secondIDs, 2, "第二艘舰的两座发射架不应拿同一架飞机")
	require.True(t, secondIDs["p1"] && secondIDs["p2"], "第二艘舰应独立拿到自己的最近两架")
	require.True(t, secondIDs["p1"] && firstIDs["p1"], "不同舰可各自拦截同一架飞机")
}

// registerAATargetingMissile 注册一枚对空测试导弹并登记清理。
func registerAATargetingMissile(t *testing.T) {
	t.Helper()
	old, had := objBullet.Map[testAATargetingMissile]
	objBullet.Map[testAATargetingMissile] = &objBullet.Bullet{
		Name: testAATargetingMissile, Type: objBullet.TypeMissile,
		Damage: 100, BlastRadius: 0.35,
		Guidance: &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 360},
	}
	t.Cleanup(func() {
		if had {
			objBullet.Map[testAATargetingMissile] = old
		} else {
			delete(objBullet.Map, testAATargetingMissile)
		}
	})
}

// newAATargetingShip 造一艘带一座全向、已装填防空导弹发射架的测试舰。
func newAATargetingShip(uid string, pos objPos.MapPos, rangeCells float64) *objUnit.BattleShip {
	ship := &objUnit.BattleShip{
		Uid: uid, CurHP: 1000, CurPos: pos, BelongPlayer: faction.HumanAlpha,
	}
	ship.Weapon.MaxToPlaneRange = rangeCells
	ship.Weapon.Missiles = []*objUnit.MissileLauncher{{
		Name: "test-aa-launcher", BulletName: testAATargetingMissile,
		BulletCount: 1, ReloadTime: 0, ShotInterval: 0,
		Range: rangeCells, BulletSpeed: 0.2,
		AntiAircraft: true, PointDefense: true,
		LeftFiringArc:  objUnit.FiringArc{Start: 0, End: 360},
		RightFiringArc: objUnit.FiringArc{Start: 0, End: 360},
	}}
	return ship
}

// TestShipFireTargetsIgnoresInFlightFriendlyAAMissile 验证友舰防空导弹在飞时，近程舰仍独立拦截贴脸敌机。
// 场景：近程舰在 (30,10)、射程 5 的防空发射架已装填；敌机在 4 格外；场上已有一枚友舰导弹锁定该敌机。
// 预期：一帧 updateShipWeaponFire 后近程舰仍打出一枚防空导弹；失败意味着旧的在飞认领表又把近防导弹饿死。
// 覆盖：updateShipWeaponFire 的在飞导弹认领清除、shipFireTargets 的防空候选与 MissileTargets 分配。
func TestShipFireTargetsIgnoresInFlightFriendlyAAMissile(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})
	registerAATargetingMissile(t)

	near := newAATargetingShip("near-ship", objPos.NewR(30, 10), 5)
	plane := &objUnit.Plane{
		Uid: "near-plane", CurPos: objPos.NewR(30, 14), CurHP: 100,
		TotalHP: 100, BelongPlayer: faction.ComputerAlpha,
	}
	inFlight := &objBullet.Bullet{
		Name: "in-flight-friendly-aa", Type: objBullet.TypeMissile,
		TargetObjType: object.TypePlane, TargetPlaneUid: plane.Uid,
		Shooter: "far-ship", BelongPlayer: faction.HumanAlpha,
		Life: 100, Damage: 100,
	}
	m := &MissionManager{
		headless: true,
		state: &state.MissionState{Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{near.Uid: near},
			Planes:            map[string]*objUnit.Plane{plane.Uid: plane},
			ForwardingBullets: []*objBullet.Bullet{inFlight},
		}},
	}

	m.updateShipWeaponFire()

	shots := 0
	for _, bt := range m.state.Arena.ForwardingBullets {
		if bt.Shooter == near.Uid && bt.TargetObjType == object.TypePlane {
			shots++
		}
	}
	require.Equal(t, 1, shots, "友舰导弹在飞不应阻止近程舰拦截 4 格外的敌机")
}
