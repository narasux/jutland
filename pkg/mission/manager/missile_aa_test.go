package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// newMissileAATestManager 造一套只含一架敌机与一枚在飞防空导弹的最小战场。
func newMissileAATestManager(planePos objPos.MapPos) (*MissionManager, *objUnit.Plane, *objBullet.Bullet) {
	plane := &objUnit.Plane{
		Uid:          "target-plane",
		Name:         "test-plane",
		TotalHP:      40,
		CurHP:        40,
		Length:       12,
		Width:        12,
		CurPos:       planePos,
		BelongPlayer: faction.ComputerAlpha,
	}
	bt := &objBullet.Bullet{
		Name:            "test-aa-missile",
		Type:            objBullet.TypeMissile,
		Damage:          120,
		TargetObjType:   object.TypePlane,
		Shooter:         "shooter",
		ShooterObjType:  object.TypeShip,
		BelongPlayer:    faction.HumanAlpha,
		CurPos:          objPos.NewR(10, 10),
		Rotation:        0,
		Speed:           0.2,
		Life:            200,
		ProximityRadius: 0.4,
		BlastRadius:     0.45,
		Guidance:        &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
		TargetPlaneUid:  plane.Uid,
		GuidePos:        plane.CurPos,
	}
	m := &MissionManager{
		headless: true,
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Planes:            map[string]*objUnit.Plane{plane.Uid: plane},
				ForwardingBullets: []*objBullet.Bullet{bt},
			},
			// 空地图：测试只关心弹道与空爆，不关心地形。
			Core: state.MissionCoreState{
				MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}},
			},
		},
	}
	return m, plane, bt
}

// TestGuideBulletTracksPlane 验证防空导弹每拍把追踪点更新到飞机当前位置。
// 场景：飞机从 (14,10) 移到 (14,12)，导弹在 (10,10) 朝正北，制导模式 pursuit。
// 预期：调用 guideBullet 后 TargetPlaneUid 不变、GuidePos 等于飞机新位置，且弹头朝向改变；
// 失败意味着对空制导仍走舰船分支或丢失目标。
// 覆盖：guideBullet 的 TargetPlaneUid 分支与 SeenBy 可见时的 GuidePos 更新。
func TestGuideBulletTracksPlane(t *testing.T) {
	planePos := objPos.NewR(14, 10)
	m, plane, bt := newMissileAATestManager(planePos)
	beforeRotation := bt.Rotation

	plane.CurPos = objPos.NewR(14, 12)
	m.guideBullet(bt)

	if bt.TargetPlaneUid != plane.Uid {
		t.Fatalf("target plane uid = %q, want %q", bt.TargetPlaneUid, plane.Uid)
	}
	if bt.GuidePos != plane.CurPos {
		t.Fatalf("guide pos = %v, want %v", bt.GuidePos, plane.CurPos)
	}
	if bt.Rotation == beforeRotation {
		t.Fatalf("rotation unchanged (%v), want turn toward the plane", beforeRotation)
	}
}

// TestMissileAirburstKillsPlane 验证防空导弹靠近炸破片而不是直击击落飞机。
// 场景：导弹从 (10,10) 朝正北、速度 0.2、寿命 200，静止飞机在正北 6 格 (10,4)；
// 弹药 TargetObjType=plane、ProximityRadius=0.35、BlastRadius=0.45、Damage=120。
// 预期：推进到导弹消亡前飞机 CurHP 降到 0；失败意味着近炸分支没有结算、或舰射对空
// 伤害上限（60% 血量）把导弹也截断了。
// 覆盖：updateShotBullets 的 HasAirburst 分支、rocketShouldExplode 的制导弹药判定与
// resolveRocketDamage 对飞机的破片伤害。
func TestMissileAirburstKillsPlane(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	m, plane, _ := newMissileAATestManager(objPos.NewR(10, 4))

	for tick := 0; tick < 200 && len(m.state.Arena.ForwardingBullets) > 0; tick++ {
		m.updateShotBullets()
	}

	if plane.CurHP > 0 {
		t.Fatalf("plane survived the missile: HP = %.1f, want 0", plane.CurHP)
	}
	if got := len(m.state.Arena.ForwardingBullets); got != 0 {
		t.Fatalf("forwarding bullets = %d after the hit, want 0", got)
	}
}

// TestMissileFuelBurnsFasterWhileTurning 验证导弹转弯时燃料消耗高于直飞，并在燃料耗尽后停止制导。
// 场景：导弹在 (10,10) 朝北，飞机在正东 (14,10)，需要约 90° 转弯；燃料设为 20 拍。
// 预期：连续 guideBullet 后 Fuel 在约 14 拍内归零（直飞需要 20 拍），归零时 Guidance=nil；
// 失败意味着转弯没有额外耗油，或燃料耗尽后仍在无限追踪。
// 覆盖：guideBullet 的 Fuel 扣减、missileTurnFuelPenalty 与燃料耗尽分支。
func TestMissileFuelBurnsFasterWhileTurning(t *testing.T) {
	m, _, bt := newMissileAATestManager(objPos.NewR(14, 10))
	bt.Fuel = 20

	ticks := 0
	for bt.Fuel > 0 && ticks < 100 {
		m.guideBullet(bt)
		ticks++
	}

	if bt.Fuel > 0 {
		t.Fatalf("fuel still %.2f after %d ticks, want exhausted", bt.Fuel, ticks)
	}
	if ticks >= 20 {
		t.Fatalf("fuel lasted %d ticks while turning, want < 20", ticks)
	}
	if bt.Guidance != nil {
		t.Fatal("guidance still active after fuel exhausted")
	}
}

// TestVTShellAirburstUsesFlakBurstEffect 验证舰射 VT 炮弹空爆使用小破片硝烟，而不是火箭火球。
// 场景：127mm 对空编程炮弹在飞机正上方近炸，引信触发后结算破片伤害并生成特效。
// 预期：特效列表至少有一个 KindFlakBurst，且不含 KindRocketAirburst；失败意味着 VT 又套用了
// 火箭空爆的飞机爆炸帧，一轮弹幕会在天空叠出抢眼的橙色火球。
// 覆盖：updateShotBullets 的 HasAirburst 分支、resolveRocketDamage 的命中/落水两条路径，
// 遍历 Arena.Explosions 断言特效种类与 FlakBurstSize。
func TestVTShellAirburstUsesFlakBurstEffect(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	m, plane, _ := newMissileAATestManager(objPos.NewR(10, 10))
	bt := &objBullet.Bullet{
		Name:            "test-vt-shell",
		Type:            objBullet.TypeShell,
		Diameter:        127,
		Damage:          20,
		TargetObjType:   object.TypePlane,
		Shooter:         "shooter",
		ShooterObjType:  object.TypeShip,
		BelongPlayer:    faction.HumanAlpha,
		CurPos:          plane.CurPos,
		TargetPos:       plane.CurPos,
		Speed:           0,
		Life:            10,
		ProximityRadius: 0.5,
		BlastRadius:     0.8,
	}
	m.state.Arena.ForwardingBullets = []*objBullet.Bullet{bt}

	m.updateShotBullets()

	found := false
	for _, effect := range m.state.Arena.Explosions {
		require.NotEqual(t, objExplosion.KindRocketAirburst, effect.Kind)
		if effect.Kind != objExplosion.KindFlakBurst {
			continue
		}
		found = true
		require.Equal(t, objExplosion.FlakBurstSize, effect.Size)
	}
	require.True(t, found, "VT airburst should spawn a flak burst effect")
}
