package unit

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// newTorpedoSalvoTestPair 创建四根鱼雷管的齐射测试台。
// 副作用：临时注册 objBullet.Map 中的测试弹药并写入全局 SimTick，t.Cleanup 负责恢复。
func newTorpedoSalvoTestPair(
	t *testing.T, salvoSize int, salvoInterval float64,
) (*BattleShip, *BattleShip) {
	t.Helper()
	return newTorpedoSalvoTestPairWithTubes(t, salvoSize, salvoInterval, 4)
}

// newTorpedoSalvoTestPairWithTubes 创建指定鱼雷管数量的齐射测试台。
// 副作用：临时注册 objBullet.Map 中的测试弹药并写入全局 SimTick，t.Cleanup 负责恢复。
func newTorpedoSalvoTestPairWithTubes(
	t *testing.T, salvoSize int, salvoInterval float64, tubeCount int,
) (*BattleShip, *BattleShip) {
	t.Helper()

	const bulletName = "test-salvo-torpedo"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Name: bulletName, Type: objBullet.TypeTorpedo, Damage: 100,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	oldTick := SimTick()
	SetSimTick(1)
	t.Cleanup(func() { SetSimTick(oldTick) })

	shooter := &BattleShip{
		Uid: "salvo-shooter", Type: ShipTypeSubmarine, CurHP: 100,
		CurPos: objPos.NewR(10, 20), BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid: "salvo-target", Type: ShipTypeDestroyer, CurHP: 1000,
		CurPos: objPos.NewR(20, 20), BelongPlayer: faction.ComputerAlpha,
	}
	launchers := make([]*TorpedoLauncher, tubeCount)
	for idx := range launchers {
		launchers[idx] = &TorpedoLauncher{
			Name: "test-tube", BulletName: bulletName, BulletCount: 1,
			ShotInterval: 1, ReloadTime: 30, Range: 20, BulletSpeed: 1,
			RightFiringArc: FiringArc{Start: 0, End: 180},
			LeftFiringArc:  FiringArc{Start: 180, End: 360},
			FanStride:      1, FanTracks: tubeCount,
		}
	}
	shooter.Weapon = ShipWeapon{
		Torpedoes: launchers,
		TorpedoSalvo: TorpedoSalvoConfig{
			Size: salvoSize, Interval: salvoInterval,
		},
	}
	return shooter, target
}

// TestModernSubmarineHalfSalvoFiresHalfOfEachTorpedoType 验证混合八管潜艇每轮各取两种鱼雷的一半并逐枚发射。
// 场景：四根 533 与四根 650 型号鱼雷管，TorpedoSalvo.Size=4、TorpedoSalvo.Interval=4s；在本轮每个 4 秒补发点、本轮结束后的冷却期以及第二轮四个补发点调用 FireAt。
// 预期：首轮在 tick1、241、481、721 依次发射 533 前两根、650 前两根，tick961 不出弹；
// tick1801 起第二轮发射剩余两根 533 和剩余两根 650；八根管各只在一轮使用。若同型号组未取半或仍四枚同拍齐射，
// 逐管 LatestFireTick 与单次最多一发断言会失败。
// 覆盖：按 BulletName 分组、每组取半、组间分批顺序、TorpedoSalvo.Interval 逐枚间隔和跨轮轮转。
func TestModernSubmarineHalfSalvoFiresHalfOfEachTorpedoType(t *testing.T) {
	shooter, target := newTorpedoSalvoTestPairWithTubes(t, 4, 4, 8)
	const heavyBullet = "test-salvo-heavy-torpedo"
	oldHeavy, hadHeavy := objBullet.Map[heavyBullet]
	objBullet.Map[heavyBullet] = &objBullet.Bullet{
		Name: heavyBullet, Type: objBullet.TypeTorpedo, Damage: 200,
	}
	t.Cleanup(func() {
		if hadHeavy {
			objBullet.Map[heavyBullet] = oldHeavy
		} else {
			delete(objBullet.Map, heavyBullet)
		}
	})
	for idx := 4; idx < 8; idx++ {
		shooter.Weapon.Torpedoes[idx].BulletName = heavyBullet
	}
	fireAt := func(tick int64) int {
		SetSimTick(tick)
		return len(shooter.FireAt(FireTargets{Primary: target}))
	}

	firstRound := []int64{1, 1 + ReloadTicks(4), 1 + 2*ReloadTicks(4), 1 + 3*ReloadTicks(4)}
	for _, tick := range firstRound {
		if got := fireAt(tick); got != 1 {
			t.Fatalf("first round at tick %d fired %d torpedoes, want 1", tick, got)
		}
	}
	if got := fireAt(firstRound[len(firstRound)-1] + ReloadTicks(4)); got != 0 {
		t.Fatalf("salvo exceeded its four-torpedo limit: fired %d torpedoes", got)
	}

	secondRoundStart := 1 + ReloadTicks(30)
	secondRound := []int64{
		secondRoundStart,
		secondRoundStart + ReloadTicks(4),
		secondRoundStart + 2*ReloadTicks(4),
		secondRoundStart + 3*ReloadTicks(4),
	}
	for _, tick := range secondRound {
		if got := fireAt(tick); got != 1 {
			t.Fatalf("second round at tick %d fired %d torpedoes, want 1", tick, got)
		}
	}

	expectedFireTick := map[int]int64{
		0: firstRound[0],
		1: firstRound[1],
		4: firstRound[2],
		5: firstRound[3],
		2: secondRound[0],
		3: secondRound[1],
		6: secondRound[2],
		7: secondRound[3],
	}
	for idx, wantTick := range expectedFireTick {
		if gotTick := shooter.Weapon.Torpedoes[idx].LatestFireTick; gotTick != wantTick {
			t.Fatalf(
				"launcher %d fired at tick %d, want %d; check half-per-type grouping and batch order",
				idx, gotTick, wantTick,
			)
		}
	}
}

// TestModernSubmarineTorpedoSalvoFiresOneThenFollowsUp 验证现代潜艇鱼雷齐射先发一枚、间隔后最多补发一枚。
// 场景：四根 30 秒装填鱼雷管，TorpedoSalvo.Size=2、TorpedoSalvo.Interval=4s；分别在首发后的下一拍、补发前、
// 补发后、冷却前和冷却后调用 FireAt。
// 预期：tick1 只出 1 弹，tick241 才补发 1 弹，tick242 至 tick1800 不出弹，
// tick1801 开始下一轮；第二轮补发后四根发射管均已被轮转使用。
// 覆盖：FireAt 的齐射上限分支、补发间隔闸门、装填冷却闸门和轮转发射管逻辑。
func TestModernSubmarineTorpedoSalvoFiresOneThenFollowsUp(t *testing.T) {
	shooter, target := newTorpedoSalvoTestPair(t, 2, 4)
	fireAt := func(tick int64) int {
		SetSimTick(tick)
		return len(shooter.FireAt(FireTargets{Primary: target}))
	}

	if got := fireAt(1); got != 1 {
		t.Fatalf("first salvo tick 1 fired %d torpedoes, want 1", got)
	}
	if got := fireAt(2); got != 0 {
		t.Fatalf("tick 2 fired %d torpedoes before the 4s follow-up interval", got)
	}
	if got := fireAt(1 + ReloadTicks(4) - 1); got != 0 {
		t.Fatalf("follow-up fired early at tick %d: %d torpedoes", SimTick(), got)
	}
	if got := fireAt(1 + ReloadTicks(4)); got != 1 {
		t.Fatalf("follow-up at tick %d fired %d torpedoes, want 1", SimTick(), got)
	}
	if got := fireAt(242); got != 0 {
		t.Fatalf("third shot fired at tick 242: %d torpedoes", got)
	}
	if got := fireAt(1 + ReloadTicks(30) - 1); got != 0 {
		t.Fatalf("next salvo started before reload cooldown at tick %d: %d torpedoes", SimTick(), got)
	}
	if got := fireAt(1 + ReloadTicks(30)); got != 1 {
		t.Fatalf("next salvo at tick %d fired %d torpedoes, want 1", SimTick(), got)
	}
	nextFollowUp := 1 + ReloadTicks(30) + ReloadTicks(4)
	if got := fireAt(nextFollowUp); got != 1 {
		t.Fatalf("second salvo follow-up fired %d torpedoes, want 1", got)
	}
	for idx, launcher := range shooter.Weapon.Torpedoes {
		if launcher.LatestFireTick == 0 {
			t.Fatalf("launcher %d was never rotated into a salvo", idx)
		}
	}
}

// TestLegacyTorpedoShipFiresAllReadyTubes 验证未配置齐射上限的舰船仍每拍发射所有就绪鱼雷管。
// 场景：同一四管鱼雷测试台，TorpedoSalvo.Size=0；这是二战潜艇与旧配置的默认行为。
// 预期：tick1 一次 FireAt 返回 4 枚鱼雷；失败意味着新齐射门控误伤了旧舰船。
// 覆盖：未配置/0 的旧分支，并对照四根发射管同拍齐射。
func TestLegacyTorpedoShipFiresAllReadyTubes(t *testing.T) {
	shooter, target := newTorpedoSalvoTestPair(t, 0, 0)
	SetSimTick(1)
	if got := len(shooter.FireAt(FireTargets{Primary: target})); got != 4 {
		t.Fatalf("legacy torpedo salvo fired %d torpedoes, want 4", got)
	}
}
