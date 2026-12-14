package manager

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestBoosterLandingSpawnsSplash 验证助推段落水后生成水花并从战场移除。
// 场景：Life=1、位置 (3,3)、速度为 0 的助推段，DisplayHitEffects 开启，推进一拍。
// 预期：Boosters 清空，Explosions 恰好 1 个且 Kind=KindSplash、Size=boosterSplashCells、
// Life=boosterSplashLife、落点等于助推段位置；失败意味着助推段会留在场上或落水没有表现。
// 覆盖：updateBoosters 的 Update→Life<=0→水花生成→切片压缩四个步骤。
func TestBoosterLandingSpawnsSplash(t *testing.T) {
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Boosters: []*objBullet.Booster{{Pos: objPos.NewR(3, 3), Life: 1}},
		},
	}}
	m.state.UI.GameOpts.DisplayHitEffects = true

	m.updateBoosters()

	require.Empty(t, m.state.Arena.Boosters)
	require.Len(t, m.state.Arena.Explosions, 1)
	splash := m.state.Arena.Explosions[0]
	assert.Equal(t, objExplosion.KindSplash, splash.Kind)
	assert.Equal(t, boosterSplashCells, splash.Size)
	assert.Equal(t, boosterSplashLife, splash.Life)
	assert.Equal(t, 3.0, splash.Pos.RX)
	assert.Equal(t, 3.0, splash.Pos.RY)
}

// TestBoosterLandingWithoutHitEffects 验证关闭命中特效时助推段仍会落水移除，只是不生成水花。
// 场景：同样的 Life=1 助推段，DisplayHitEffects=false 时推进一拍。
// 预期：Boosters 清空、Explosions 保持为空；失败意味着关闭特效会把助推段永久留在场上。
// 覆盖：updateBoosters 中“Life<=0 后因关闭特效直接丢弃”的分支。
func TestBoosterLandingWithoutHitEffects(t *testing.T) {
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Boosters: []*objBullet.Booster{{Pos: objPos.NewR(3, 3), Life: 1}},
		},
	}}
	m.state.UI.GameOpts.DisplayHitEffects = false

	m.updateBoosters()

	assert.Empty(t, m.state.Arena.Boosters)
	assert.Empty(t, m.state.Arena.Explosions)
}

// TestMissileJettisonSpawnsBoosterInBattle 验证实战里分体导弹飞到抛离点会把助推段交给管理端。
// 场景：JettisonDistances=0.2 格、Speed=0.25 的导弹放进 ForwardingBullets，跑一拍 updateShotBullets。
// 预期：Arena.Boosters 恰好 1 个、速度 0.25、剩余寿命大于 0；继续推进到寿命耗尽后
// Boosters 清空并生成 1 个水花；失败意味着 Forward→TakeJettisonedBooster→updateBoosters
// 这条接线断了，实战里助推段永远不会出现或永远不落水。
// 覆盖：updateShotBullets 的生成分支、updateBoosters 的整段生命周期。
func TestMissileJettisonSpawnsBoosterInBattle(t *testing.T) {
	bt := &objBullet.Bullet{
		Name:              "test/booster",
		Type:              objBullet.TypeMissile,
		Sections:          []float64{0.5, 0.5},
		JettisonDistances: []float64{0.2},
		Speed:             0.25,
		Life:              10,
	}
	m := newBulletFallManager(bt)
	m.state.UI.GameOpts.DisplayHitEffects = true

	m.updateShotBullets()

	require.Len(t, m.state.Arena.Boosters, 1)
	booster := m.state.Arena.Boosters[0]
	assert.InDelta(t, 0.25, booster.Speed, 1e-9)
	assert.Positive(t, booster.Life)

	for i := 0; booster.Life > 0 && i < 200; i++ {
		m.updateBoosters()
	}

	assert.Empty(t, m.state.Arena.Boosters)
	assert.Len(t, m.state.Arena.Explosions, 1)
	assert.Equal(t, objExplosion.KindSplash, m.state.Arena.Explosions[0].Kind)
}

// TestASROCTerminalTorpedoEntrySpawnsSplash 验证管理端在反潜导弹飞到目标附近后把前段转成鱼雷并入水。
// 场景：注册一个 324mm 反潜鱼雷模板，构造一枚已到抛离点、且已进入目标 2 格内的 ASROC 导弹：TypeMissile、
// AntiSubmarine、Sections [0.662,0.338]、JettisonDistances=0.2、Speed=0.25、制导跟踪点 (5,1.5)、
// TerminalTorpedo=模板名，放在海面 (3.5,1.5)，开启命中特效，跑一拍 updateShotBullets。
// 预期：Arena.Boosters 恰好 1 个；导弹 Type 变成 torpedo、Diameter=324、Sections=nil、Fuel=0；
// Explosions 恰好 1 个 KindSplash，位置等于前进 0.25 格后的入水点 (3.75,1.5)；再跑一拍不会重复生成水花。
// 失败意味着 updateShotBullets 没有把目标附近的前段转成鱼雷，或入水水花缺失 / 重复。
// 覆盖：TakeJettisonedBooster → SplashdownTerminalTorpedo → spawnTorpedoEntrySplash 的接线，
// 以及第二次 updateShotBullets 的去重分支。
func TestASROCTerminalTorpedoEntrySpawnsSplash(t *testing.T) {
	const terminalName = "test/terminal-torpedo"
	oldTorpedo, hadTorpedo := objBullet.Map[terminalName]
	objBullet.Map[terminalName] = &objBullet.Bullet{
		Name: terminalName, Type: objBullet.TypeTorpedo, Diameter: 324, AntiSubmarine: true,
		Guidance: &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 150},
	}
	t.Cleanup(func() {
		if hadTorpedo {
			objBullet.Map[terminalName] = oldTorpedo
		} else {
			delete(objBullet.Map, terminalName)
		}
	})

	bt := &objBullet.Bullet{
		Name:              "test/asroc",
		Type:              objBullet.TypeMissile,
		AntiSubmarine:     true,
		Sections:          []float64{0.662, 0.338},
		JettisonDistances: []float64{0.2},
		Speed:             0.25,
		MaxSpeed:          0.25,
		Fuel:              100,
		Life:              100,
		TerminalTorpedo:   terminalName,
		CurPos:            objPos.NewR(3.5, 1.5),
		TargetPos:         objPos.NewR(6, 1.5),
		GuidePos:          objPos.NewR(5, 1.5),
		TargetObjType:     object.TypeShip,
		Rotation:          90,
	}
	m := newBulletFallManager(bt)
	m.state.UI.GameOpts.DisplayHitEffects = true

	m.updateShotBullets()

	require.Len(t, m.state.Arena.Boosters, 1)
	assert.Equal(t, objBullet.TypeTorpedo, bt.Type)
	assert.Equal(t, 324, bt.Diameter)
	assert.Nil(t, bt.Sections)
	assert.Zero(t, bt.Fuel)
	require.Len(t, m.state.Arena.Explosions, 1)
	assert.Equal(t, objExplosion.KindSplash, m.state.Arena.Explosions[0].Kind)
	assert.Equal(t, 3.75, m.state.Arena.Explosions[0].Pos.RX)
	assert.Equal(t, 1.5, m.state.Arena.Explosions[0].Pos.RY)

	m.updateShotBullets()
	assert.Len(t, m.state.Arena.Explosions, 1, "terminal torpedo must not splash twice")
}
