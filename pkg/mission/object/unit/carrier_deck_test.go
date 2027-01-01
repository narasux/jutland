package unit

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// registerTestPlane 注册临时飞机模板并注册清理函数。
func registerTestPlane(t *testing.T, name string, planeType PlaneType) {
	t.Helper()
	oldTemplate, hadTemplate := PlaneMap[name]
	PlaneMap[name] = &Plane{Name: name, Type: planeType, MaxSpeed: 0.12}
	t.Cleanup(func() {
		if hadTemplate {
			PlaneMap[name] = oldTemplate
		} else {
			delete(PlaneMap, name)
		}
	})
}

// TestLandingConfigForSlotAlternatesSeaSides 验证水上飞机着舰位按槽位交替分配到左右舷，甲板模式不受影响。
// 场景：水上飞机母舰/无甲板舰用 LandingModeSea 回收飞机，多机同时着舰需要左右分舷避免叠在一起。
// 预期：slot0 在左舷、slot1 在右舷，横向幅度为配置值；配置幅度过小时回落到默认 1.1；Deck 模式两个槽位相同。
// 覆盖：分别用 Sea/窄 Sea/Deck 三套甲板调用 landingConfigForSlot(0/1)，断言 Lateral 符号与绝对值。
func TestLandingConfigForSlotAlternatesSeaSides(t *testing.T) {
	sa := &ShipAircraft{}
	sa.ResolveDeck(&CarrierDeck{
		Name: "sea-sides",
		Landing: LandingConfig{
			Mode:           LandingModeSea,
			Forward:        0.5,
			Lateral:        1.1,
			ApproachLength: 3,
		},
	})

	left := sa.landingConfigForSlot(0)
	right := sa.landingConfigForSlot(1)
	if left.Lateral >= 0 || right.Lateral <= 0 {
		t.Fatalf("sea slots should alternate sides: slot0=%v slot1=%v", left.Lateral, right.Lateral)
	}
	requireClose(t, math.Abs(left.Lateral), 1.1)
	requireClose(t, math.Abs(right.Lateral), 1.1)

	// 配置幅度不足舷外时，回落到默认 1.1 舰宽
	sa.ResolveDeck(&CarrierDeck{
		Name:    "sea-narrow",
		Landing: LandingConfig{Mode: LandingModeSea, Forward: 0.5, Lateral: 0.2},
	})
	narrow := sa.landingConfigForSlot(0)
	requireClose(t, narrow.Lateral, -1.1)

	// 甲板回收不受槽位影响
	sa.ResolveDeck(&CarrierDeck{
		Name:    "deck",
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.75, Lateral: 0.15},
	})
	deckLeft := sa.landingConfigForSlot(0)
	deckRight := sa.landingConfigForSlot(1)
	requireClose(t, deckLeft.Lateral, 0.15)
	requireClose(t, deckRight.Lateral, 0.15)
}

// TestSeaLandingTouchdownUsesOppositeSides 验证水上着舰的实际溅落点落在舰尾左右两舷，且前后位置一致。
// 场景：绘制与回收逻辑都调用 takeoffLandingPos 计算触点；若两个槽位都落在同侧，多机会重叠。
// 预期：左槽 lateral<0、右槽>0，两侧绝对值相等，forward 都为 0（舰尾回收点）。
// 覆盖：解析 Sea 甲板后对 slot0/1 调用 takeoffLandingPos，断言符号/对称性/纵向位置。
func TestSeaLandingTouchdownUsesOppositeSides(t *testing.T) {
	ship := &BattleShip{
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
		Aircraft:    ShipAircraft{},
	}
	sa := &ShipAircraft{}
	sa.ResolveDeck(&CarrierDeck{
		Name: "seaplane-tender",
		Landing: LandingConfig{
			Mode:           LandingModeSea,
			Forward:        0.5,
			Lateral:        1.1,
			ApproachLength: 3,
		},
	})
	ship.Aircraft = *sa

	left := takeoffLandingPos(ship, ship.Aircraft.landingConfigForSlot(0))
	right := takeoffLandingPos(ship, ship.Aircraft.landingConfigForSlot(1))
	if left.lateral >= 0 || right.lateral <= 0 {
		t.Fatalf("sea touchdown should use both sides: left=%v right=%v", left.lateral, right.lateral)
	}
	requireClose(t, left.forward, 0)
	requireClose(t, right.forward, 0)
	requireClose(t, math.Abs(left.lateral), math.Abs(right.lateral))
}

// TestDeckValidateNormalizesFields 验证 CarrierDeck.Validate 把配置中的越界值夹到合法范围并补默认值。
// 场景：手写 carrier_decks.json5 时 Forward 可能 >1、Lateral 超限、RunLength 为 0/负、Landing.Mode 拼错。
// 预期：Forward 夹到 [0,1]、Lateral 夹到 [-1,1]（宽甲板外伸甲板需要超舷位置）；RunLength/TakeOffTime/ApproachLength 补默认或下限；
// 未知 Mode 回退 Deck，Sea 模式保留。
// 覆盖：构造含多组越界字段的甲板，Validate 后逐项断言；再测 Sea 短进近段。
func TestDeckValidateNormalizesFields(t *testing.T) {
	deck := &CarrierDeck{
		Name: "normalize-test",
		TakeoffPoints: []TakeoffPoint{
			{Forward: 1.5, Lateral: -2, RunLength: 0, TakeOffTime: -3},
			{Forward: -1, Lateral: 1.4, RunLength: 0.2},
		},
		Landing: LandingConfig{Mode: "bogus", Forward: 2, ApproachLength: -1},
	}
	deck.Validate()

	p0, p1 := deck.TakeoffPoints[0], deck.TakeoffPoints[1]
	requireClose(t, p0.Forward, 1)
	requireClose(t, p0.Lateral, -1)
	requireClose(t, p0.RunLength, defaultTakeoffRunLength)
	requireClose(t, p0.TakeOffTime, 0)
	requireClose(t, p1.Forward, 0)
	requireClose(t, p1.Lateral, 1)
	requireClose(t, p1.RunLength, 0.2)

	requireClose(t, deck.Landing.Forward, 1)
	requireClose(t, deck.Landing.ApproachLength, defaultApproachLength)
	if deck.Landing.Mode != LandingModeDeck {
		t.Fatalf("landing mode = %s, want %s", deck.Landing.Mode, LandingModeDeck)
	}

	// 过短的进近段抬升到下限，sea 模式保留
	seaDeck := &CarrierDeck{
		Name:    "sea-test",
		Landing: LandingConfig{Mode: LandingModeSea, Forward: 0.5, ApproachLength: 0.5},
	}
	seaDeck.Validate()
	if seaDeck.Landing.Mode != LandingModeSea {
		t.Fatalf("sea landing mode was overwritten: %s", seaDeck.Landing.Mode)
	}
	requireClose(t, seaDeck.Landing.ApproachLength, minApproachLength)
}

// TestTakeOffUsesIndependentPointCooldowns 验证双弹射器各自独立冷却，同一时刻每个点只服务一架。
// 场景：航母两条弹射器同时放飞；若共用一个冷却计时，第二架会被第一架挡住，出击效率异常。
// 预期：同一 tick 两架从不同点起飞、库存 -2；第三架被两个冷却挡住；只释放点 0 后第四架从点 0 起飞，
// 随后再次被挡。
// 覆盖：构造双点 6s 冷却甲板，连续 TakeOff 并手动回拨单点计时，断言数量/位置/库存。
func TestTakeOffUsesIndependentPointCooldowns(t *testing.T) {
	useDefaultSettings(t)
	registerTestPlane(t, "test-deck-fighter", PlaneTypeFighter)

	// 双弹射器：同一舰船可并行起飞，但每个点同一时刻只服务一架
	deck := &CarrierDeck{
		Name: "cooldown-test",
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.4, Lateral: 0, RunLength: 0.5, TakeOffTime: 6},
			{Forward: 0.4, Lateral: -0.4, RunLength: 0.5, TakeOffTime: 6},
		},
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.5, ApproachLength: 3},
	}
	ship := &BattleShip{
		Uid:         "carrier-cooldown-test",
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
		Aircraft:    ShipAircraft{},
	}
	sa := &ShipAircraft{
		TakeOffTime: 6,
		Groups: []PlaneGroup{{
			Name:       "test-deck-fighter",
			MaxCount:   10,
			CurCount:   10,
			TargetType: object.TypePlane,
		}},
	}
	sa.ResolveDeck(deck)
	ship.Aircraft = *sa

	p1 := sa.TakeOff(ship, object.TypePlane)
	if p1 == nil {
		t.Fatal("first takeoff failed")
	}
	p2 := sa.TakeOff(ship, object.TypePlane)
	if p2 == nil {
		t.Fatal("second takeoff failed: parallel points should serve independently")
	}
	if p1.CurPos.Distance(p2.CurPos) < 0.01 {
		t.Fatalf("parallel takeoffs spawned at the same point: %s", p1.CurPos.String())
	}
	if sa.Groups[0].CurCount != 8 {
		t.Fatalf("group count = %d, want 8", sa.Groups[0].CurCount)
	}

	// 两个点都在冷却中：互斥性生效，无法连续起飞第三架
	if p3 := sa.TakeOff(ship, object.TypePlane); p3 != nil {
		t.Fatal("third takeoff should be blocked by per-point cooldowns")
	}

	// 点 0 冷却结束（点 1 仍在冷却）：只有点 0 可用
	sa.takeoffPointTicks[0] -= ReloadTicks(6) + 1
	p4 := sa.TakeOff(ship, object.TypePlane)
	if p4 == nil {
		t.Fatal("takeoff should succeed after the first point's cooldown expires")
	}
	expectedStart := takeoffStartPos(ship, deck.TakeoffPoints[0])
	if p4.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("plane took off from wrong point: %s, want near %s",
			p4.CurPos.String(), expectedStart.String())
	}

	// 点 0 刚重新占用、点 1 仍在冷却：再次起飞被阻止
	if p5 := sa.TakeOff(ship, object.TypePlane); p5 != nil {
		t.Fatal("takeoff should be blocked while every point is cooling down")
	}
}

// TestTakeOffCooldownAdvancesWithSimTicks 验证航母起飞冷却按游戏拍推进，不被真实时间跳过。
// 场景：单起飞点冷却 6 秒，SimTick=100 首次起飞；同一拍、提前 1 拍与满 ReloadTicks(6) 拍各再尝试一次。
// 预期：同拍与提前 1 拍返回 nil 且库存仍为 3；满 ReloadTicks(6) 拍后起飞成功、库存降为 2。
// 覆盖：useDefaultSettings + registerTestPlane，SetSimTick 手动推进，断言冷却边界与库存变化。
func TestTakeOffCooldownAdvancesWithSimTicks(t *testing.T) {
	useDefaultSettings(t)
	registerTestPlane(t, "test-tick-fighter", PlaneTypeFighter)

	deck := &CarrierDeck{
		Name: "tick-cooldown-test",
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.4, Lateral: 0, RunLength: 0.5, TakeOffTime: 6},
		},
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.5, ApproachLength: 3},
	}
	ship := &BattleShip{
		Uid:         "carrier-tick-cooldown-test",
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
	}
	sa := &ShipAircraft{
		TakeOffTime: 6,
		Groups: []PlaneGroup{{
			Name:       "test-tick-fighter",
			MaxCount:   4,
			CurCount:   4,
			TargetType: object.TypePlane,
		}},
	}
	sa.ResolveDeck(deck)
	ship.Aircraft = *sa

	oldTick := SimTick()
	SetSimTick(100)
	t.Cleanup(func() { SetSimTick(oldTick) })

	if sa.TakeOff(ship, object.TypePlane) == nil {
		t.Fatal("first takeoff failed")
	}
	if sa.TakeOff(ship, object.TypePlane) != nil {
		t.Fatal("same tick takeoff should be blocked by cooldown")
	}
	SetSimTick(100 + ReloadTicks(6) - 1)
	if sa.TakeOff(ship, object.TypePlane) != nil {
		t.Fatal("takeoff one tick early should be blocked")
	}
	if sa.Groups[0].CurCount != 3 {
		t.Fatalf("group count = %d, want 3 while cooling", sa.Groups[0].CurCount)
	}
	SetSimTick(100 + ReloadTicks(6))
	if sa.TakeOff(ship, object.TypePlane) == nil {
		t.Fatal("takeoff should succeed after cooldown ticks elapse")
	}
	if sa.Groups[0].CurCount != 2 {
		t.Fatalf("group count = %d, want 2 after second takeoff", sa.Groups[0].CurCount)
	}
}

// TestTakeOffRoutesPlaneTypesToWhitelistedPoints 验证按机型白名单选择弹射位，
// 白名单不可用时回退到无白名单备用点。
// 场景：短跑道只供战斗机、长跑道供轰炸机/鱼雷机；配置 TakeoffPoint.PlaneTypes 后，机种必须走对应点。
// 预期：对舰先出俯冲轰炸机走长点，对空出战斗机走短点；长点冷却时鱼雷机回退到备用点；
// 长点恢复后仍优先白名单点。
// 覆盖：三点甲板 + 三种机型，逐步 TakeOff 并比较出生点与机名。
func TestTakeOffRoutesPlaneTypesToWhitelistedPoints(t *testing.T) {
	useDefaultSettings(t)
	registerTestPlane(t, "test-route-fighter", PlaneTypeFighter)
	registerTestPlane(t, "test-route-dive", PlaneTypeDiveBomber)
	registerTestPlane(t, "test-route-torpedo", PlaneTypeTorpedoBomber)

	deck := &CarrierDeck{
		Name: "route-test",
		TakeoffPoints: []TakeoffPoint{
			// 短点专供战斗机
			{
				Forward: 0.4, Lateral: 0, RunLength: 0.5, TakeOffTime: 60,
				PlaneTypes: []PlaneType{PlaneTypeFighter},
			},
			// 长点专供轰炸机与鱼雷机
			{
				Forward: 0.55, Lateral: 0.2, RunLength: 0.7, TakeOffTime: 60,
				PlaneTypes: []PlaneType{PlaneTypeDiveBomber, PlaneTypeTorpedoBomber},
			},
			// 无白名单的备用点：任意机型
			{Forward: 0.3, Lateral: -0.3, RunLength: 0.5, TakeOffTime: 60},
		},
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.5, ApproachLength: 3},
	}
	ship := &BattleShip{
		Uid:         "carrier-route-test",
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
		Aircraft:    ShipAircraft{},
	}
	sa := &ShipAircraft{
		TakeOffTime: 60,
		Groups: []PlaneGroup{
			{Name: "test-route-fighter", MaxCount: 4, CurCount: 4, TargetType: object.TypePlane},
			{Name: "test-route-dive", MaxCount: 4, CurCount: 4, TargetType: object.TypeShip},
			{Name: "test-route-torpedo", MaxCount: 4, CurCount: 4, TargetType: object.TypeShip},
		},
	}
	sa.ResolveDeck(deck)
	ship.Aircraft = *sa

	// 对舰打击：战斗机组不参与，轰炸机按顺序走长点而非备用点
	dive := sa.TakeOff(ship, object.TypeShip)
	if dive == nil || dive.Name != "test-route-dive" {
		t.Fatalf("dive bomber takeoff = %v, want test-route-dive", dive)
	}
	expectedStart := takeoffStartPos(ship, deck.TakeoffPoints[1])
	if dive.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("dive bomber took off from wrong point: %s", dive.CurPos.String())
	}

	// 空战：战斗机走短点
	fighter := sa.TakeOff(ship, object.TypePlane)
	if fighter == nil || fighter.Name != "test-route-fighter" {
		t.Fatalf("fighter takeoff = %v, want test-route-fighter", fighter)
	}
	expectedStart = takeoffStartPos(ship, deck.TakeoffPoints[0])
	if fighter.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("fighter took off from wrong point: %s", fighter.CurPos.String())
	}

	// 轰炸机组清空后：鱼雷机按白名单走长点（长点被首次起飞占用，先解除冷却）
	sa.Groups[1].CurCount = 0
	sa.takeoffPointTicks[1] -= ReloadTicks(60) + 1
	torpedo := sa.TakeOff(ship, object.TypeShip)
	if torpedo == nil || torpedo.Name != "test-route-torpedo" {
		t.Fatalf("torpedo bomber takeoff = %v, want test-route-torpedo", torpedo)
	}
	expectedStart = takeoffStartPos(ship, deck.TakeoffPoints[1])
	if torpedo.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("torpedo bomber took off from wrong point: %s", torpedo.CurPos.String())
	}

	// 恢复轰炸机库存并让长点、备用点冷却结束
	sa.Groups[1].CurCount = 4
	sa.takeoffPointTicks[1] -= ReloadTicks(60) + 1
	sa.takeoffPointTicks[2] -= ReloadTicks(60) + 1
	dive2 := sa.TakeOff(ship, object.TypeShip)
	if dive2 == nil || dive2.Name != "test-route-dive" {
		t.Fatalf("second dive bomber takeoff = %v, want test-route-dive", dive2)
	}
	expectedStart = takeoffStartPos(ship, deck.TakeoffPoints[1])
	if dive2.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("second dive bomber should prefer the whitelisted long point: %s",
			dive2.CurPos.String())
	}

	// 长点冷却中：同目标类型的下一个机种轮转到无白名单的备用点
	torpedoFallback := sa.TakeOff(ship, object.TypeShip)
	if torpedoFallback == nil || torpedoFallback.Name != "test-route-torpedo" {
		t.Fatalf("fallback torpedo bomber takeoff = %v, want test-route-torpedo", torpedoFallback)
	}
	expectedStart = takeoffStartPos(ship, deck.TakeoffPoints[2])
	if torpedoFallback.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("fallback torpedo bomber should use the unwhitelisted point: %s",
			torpedoFallback.CurPos.String())
	}
}

// TestTakeOffWithinRangeSkipsShortRangeGroups 验证按目标距离起飞时跳过航程不足的机组。
// 场景：目标距航母 80 格，机库同时有航程 20 和 100 的俯冲轰炸机；短航程机起飞后无法抵达/返航。
// 预期：TakeOffWithinRange 只返回长航程机组。
// 覆盖：构造两组同类型不同 Range 的飞机，调用 TakeOffWithinRange(80) 断言机名。
func TestTakeOffWithinRangeSkipsShortRangeGroups(t *testing.T) {
	useDefaultSettings(t)
	const shortName = "test-range-short"
	const longName = "test-range-long"
	registerTestPlane(t, shortName, PlaneTypeDiveBomber)
	registerTestPlane(t, longName, PlaneTypeDiveBomber)
	PlaneMap[shortName].Range = 20
	PlaneMap[longName].Range = 100

	deck := &CarrierDeck{
		Name: "range-test",
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.5, Lateral: 0, RunLength: 0.5},
		},
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.5, ApproachLength: 3},
	}
	ship := &BattleShip{
		Uid:         "carrier-range-test",
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
	}
	sa := &ShipAircraft{
		TakeOffTime: 60,
		Groups: []PlaneGroup{
			{Name: shortName, MaxCount: 1, CurCount: 1, TargetType: object.TypeShip},
			{Name: longName, MaxCount: 1, CurCount: 1, TargetType: object.TypeShip},
		},
	}
	sa.ResolveDeck(deck)
	ship.Aircraft = *sa

	plane := sa.TakeOffWithinRange(ship, object.TypeShip, 80)
	if plane == nil || plane.Name != longName {
		t.Fatalf("plane = %v, want long-range group for an 80-cell target", plane)
	}
}

// TestStartTakeoffAppliesLaunchAngle 验证弹射位 LaunchAngle 叠加到舰体航向，并从配置的舷侧位置出生。
// 场景：斜角甲板/侧舷弹射器让飞机斜着离舰；若忽略 LaunchAngle，飞机航向会与跑道方向不一致。
// 预期：CurRotation = normalize(舰体航向 + LaunchAngle)，CurPos 在 takeoffStartPos 附近，
// Flight.Phase 为 TakingOff。
// 覆盖：舰体 30° + LaunchAngle -90°，调用 StartTakeoff 后逐项断言。
func TestStartTakeoffAppliesLaunchAngle(t *testing.T) {
	useDefaultSettings(t)
	ship := &BattleShip{
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 30,
	}
	plane := &Plane{MaxSpeed: 0.12, CurHP: 100, RemainRange: 100}
	point := TakeoffPoint{Forward: 0.68, Lateral: -0.32, RunLength: 0.4, LaunchAngle: -90}
	plane.StartTakeoff(ship, point)

	// 起飞航向 = 舰体航向 + 弹射偏转角
	requireClose(t, plane.CurRotation, normalizeAngle(ship.CurRotation+point.LaunchAngle))
	// 起点位于配置的舷侧弹射位
	expectedStart := takeoffStartPos(ship, point)
	if plane.CurPos.Distance(expectedStart) > 0.01 {
		t.Fatalf("takeoff start = %s, want near %s",
			plane.CurPos.String(), expectedStart.String())
	}
	if plane.Flight.Phase != PlaneFlightPhaseTakingOff {
		t.Fatalf("flight phase = %s, want %s", plane.Flight.Phase, PlaneFlightPhaseTakingOff)
	}
}

// TestNewShipKeepsTakeoffDeckAfterCopy 验证 NewShip 深拷贝模板后仍保留已解析的甲板指针，飞机可以正常起飞。
// 场景：initShipMap 先给模板舰 ResolveDeck，再 deepcopy 生成局内舰；deepcopy 不复制未导出字段。
// 预期：新舰 HasPlane 为 true、Aircraft.deck 非 nil、TakeOff 成功、库存 4→3。
// 覆盖：注册模板舰和 DeckMap，NewShip 后检查 deck/起飞/库存。
func TestNewShipKeepsTakeoffDeckAfterCopy(t *testing.T) {
	useDefaultSettings(t)
	registerTestPlane(t, "test-newship-fighter", PlaneTypeFighter)

	// 模拟 initShipMap：模板舰解析甲板模板
	template := &BattleShip{
		Uid:         "carrier-template-test",
		Name:        "test-newship-carrier",
		TypeAbbr:    "CVT",
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
		Aircraft: ShipAircraft{
			TakeOffTime: 1,
			Deck:        "newship-test-deck",
			HasPlane:    true,
			Groups: []PlaneGroup{{
				Name:       "test-newship-fighter",
				MaxCount:   4,
				CurCount:   4,
				TargetType: object.TypePlane,
			}},
		},
	}
	testDeck := &CarrierDeck{
		Name: "newship-test-deck",
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.4, Lateral: 0, RunLength: 0.5, TakeOffTime: 0},
		},
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.5, ApproachLength: 3},
	}
	template.Aircraft.ResolveDeck(testDeck)
	ShipMap[template.Name] = template
	t.Cleanup(func() { delete(ShipMap, template.Name) })
	// 模拟 initCarrierDeckMap 的全局模板注册
	DeckMap[testDeck.Name] = testDeck
	t.Cleanup(func() { delete(DeckMap, testDeck.Name) })

	// NewShip 通过 deepcopy 复制模板；未导出的 deck 指针若丢失，
	// 会导致局内 TakeOff 直接返回 nil，飞机无法起飞
	uidGen := NewShipUidGenerator(faction.HumanAlpha)
	ship := NewShip(uidGen, template.Name, objPos.NewR(60, 60), 0, faction.HumanAlpha)
	if !ship.Aircraft.HasPlane {
		t.Fatal("copied ship lost aircraft")
	}
	if ship.Aircraft.deck == nil {
		t.Fatal("copied ship lost the resolved deck: deepcopy drops unexported fields")
	}
	plane := ship.Aircraft.TakeOff(ship, object.TypePlane)
	if plane == nil {
		t.Fatal("plane cannot take off after NewShip copy")
	}
	if ship.Aircraft.Groups[0].CurCount != 3 {
		t.Fatalf("group count = %d, want 3", ship.Aircraft.Groups[0].CurCount)
	}
}

// TestTakeOffSixCatapultsRespectAdjacencyAndKeepWaveType 验证三舰体六弹射点的邻接避让、并行上限与同型波次。
// 场景：主体/左分舰体/右分舰体各两点，同舰体两点相邻；AdjacentTakeoffGap=1.5s、单点冷却6s，A/B 两型战斗机各有12架。
// 预期：同一拍连续 TakeOff 最多放出3架且全为A型，分别来自三个舰体的同侧点（0/2/4）；第90拍仍全被邻接窗口挡住，第91拍另三个点再放3架A型；窗口过期且首点冷却完成后下一架才轮到B型。
// 覆盖：逐次调用 TakeOff 检查弹名与起点、领队点的游标推进、TakeoffWaveTargetType 窗口和库存变化。
func TestTakeOffSixCatapultsRespectAdjacencyAndKeepWaveType(t *testing.T) {
	useDefaultSettings(t)
	const (
		typeA = "six-cat-type-a"
		typeB = "six-cat-type-b"
	)
	registerTestPlane(t, typeA, PlaneTypeFighter)
	registerTestPlane(t, typeB, PlaneTypeFighter)
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	deck := &CarrierDeck{
		Name:               "six-cat-test",
		AdjacentTakeoffGap: 1.5,
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.31, Lateral: -0.05, RunLength: 0.35, TakeOffTime: 6, Hull: "center"},
			{Forward: 0.31, Lateral: 0.05, RunLength: 0.35, TakeOffTime: 6, Hull: "center"},
			{Forward: 0.48, Lateral: -0.385, RunLength: 0.35, TakeOffTime: 6, Hull: "port"},
			{Forward: 0.48, Lateral: -0.345, RunLength: 0.35, TakeOffTime: 6, Hull: "port"},
			{Forward: 0.48, Lateral: 0.345, RunLength: 0.35, TakeOffTime: 6, Hull: "starboard"},
			{Forward: 0.48, Lateral: 0.385, RunLength: 0.35, TakeOffTime: 6, Hull: "starboard"},
		},
		Landing: LandingConfig{
			Mode:           LandingModeDeck,
			Forward:        0.62,
			Lateral:        -0.22,
			ApproachAngle:  -9,
			ApproachLength: 3,
		},
	}
	ship := &BattleShip{
		Uid: "six-cat-carrier", Length: 493, Width: 54, CurPos: objPos.NewR(50, 50),
		HitHulls: []HitHull{{Width: 54, Front: 0.5, Back: -0.5}},
	}
	ship.Aircraft = ShipAircraft{
		Groups: []PlaneGroup{
			{Name: typeA, MaxCount: 12, CurCount: 12, TargetType: object.TypePlane},
			{Name: typeB, MaxCount: 12, CurCount: 12, TargetType: object.TypePlane},
		},
	}
	ship.Aircraft.ResolveDeck(deck)

	SetSimTick(1)
	first := make([]*Plane, 0, 4)
	for range 6 {
		if plane := ship.Aircraft.TakeOff(ship, object.TypePlane); plane != nil {
			first = append(first, plane)
		}
	}
	if len(first) != 3 {
		t.Fatalf("first simultaneous takeoff = %d planes, want 3 (one per hull)", len(first))
	}
	for i, pointIdx := range []int{0, 2, 4} {
		plane := first[i]
		if plane.Name != typeA {
			t.Fatalf("first wave plane %d = %s, want same type %s", i, plane.Name, typeA)
		}
		wantPos := takeoffStartPos(ship, deck.TakeoffPoints[pointIdx])
		if plane.CurPos.Distance(wantPos) > 1e-9 {
			t.Fatalf("plane %d start = %s, want point %d %s", i, plane.CurPos.String(), pointIdx, wantPos.String())
		}
	}
	if ship.Aircraft.Groups[0].CurCount != 9 || ship.Aircraft.Groups[1].CurCount != 12 {
		t.Fatalf(
			"stock after first wave = %d/%d, want 9/12",
			ship.Aircraft.Groups[0].CurCount,
			ship.Aircraft.Groups[1].CurCount,
		)
	}
	if waveType, ok := ship.Aircraft.TakeoffWaveTargetType(1); !ok || waveType != object.TypePlane {
		t.Fatalf("wave target type at tick 1 = %v, %v; want plane", waveType, ok)
	}

	SetSimTick(90)
	if plane := ship.Aircraft.TakeOff(ship, object.TypePlane); plane != nil {
		t.Fatalf("adjacent point launched before 1.5s gap elapsed: %s", plane.Name)
	}

	SetSimTick(91)
	second := make([]*Plane, 0, 4)
	for range 6 {
		if plane := ship.Aircraft.TakeOff(ship, object.TypePlane); plane != nil {
			second = append(second, plane)
		}
	}
	if len(second) != 3 {
		t.Fatalf("second simultaneous takeoff = %d planes, want 3", len(second))
	}
	for i, pointIdx := range []int{1, 3, 5} {
		plane := second[i]
		if plane.Name != typeA {
			t.Fatalf("second wave plane %d = %s, want same wave type %s", i, plane.Name, typeA)
		}
		wantPos := takeoffStartPos(ship, deck.TakeoffPoints[pointIdx])
		if plane.CurPos.Distance(wantPos) > 1e-9 {
			t.Fatalf(
				"second wave plane %d start = %s, want point %d %s",
				i,
				plane.CurPos.String(),
				pointIdx,
				wantPos.String(),
			)
		}
	}

	SetSimTick(361)
	next := ship.Aircraft.TakeOff(ship, object.TypePlane)
	if next == nil || next.Name != typeB {
		t.Fatalf("next wave after cooldown = %v, want type rotation to %s", next, typeB)
	}
}

// TestContinuousThreeSecondDeckRotatesWaveGroup 验证冷却3秒、邻接1.5秒的六点甲板连续弹射时不会永久垄断同一编组。
// 场景：三舰体各两点、单点冷却3秒、邻接避让1.5秒；A/B 两型战斗机各12架，每轮连续调用 TakeOff 补齐三个起飞点。
// 预期：第1拍首三点放飞3架A，第91拍相邻三点再放飞3架A后本轮6点完成；第181拍下一轮改放3架B而不是继续A；
// 失败意味着1.5秒间隔始终小于波次窗口，同型粘滞会让第一型独占整个甲板。
// 覆盖：TakeoffWaveTargetType/markTakeoff 的轮次计数与编组游标推进，模拟 CVX-100 冷却3秒连续弹射。
func TestContinuousThreeSecondDeckRotatesWaveGroup(t *testing.T) {
	useDefaultSettings(t)
	const (
		typeA = "three-sec-wave-a"
		typeB = "three-sec-wave-b"
	)
	registerTestPlane(t, typeA, PlaneTypeFighter)
	registerTestPlane(t, typeB, PlaneTypeFighter)
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	deck := &CarrierDeck{
		Name:               "three-sec-six-points",
		AdjacentTakeoffGap: 1.5,
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.31, Lateral: -0.04, RunLength: 0.35, TakeOffTime: 3, Hull: "center"},
			{Forward: 0.31, Lateral: 0.04, RunLength: 0.35, TakeOffTime: 3, Hull: "center"},
			{Forward: 0.58, Lateral: -0.39, RunLength: 0.35, TakeOffTime: 3, Hull: "port"},
			{Forward: 0.58, Lateral: -0.34, RunLength: 0.35, TakeOffTime: 3, Hull: "port"},
			{Forward: 0.58, Lateral: 0.34, RunLength: 0.35, TakeOffTime: 3, Hull: "starboard"},
			{Forward: 0.58, Lateral: 0.39, RunLength: 0.35, TakeOffTime: 3, Hull: "starboard"},
		},
	}
	ship := &BattleShip{
		Uid: "three-sec-carrier", Length: 300, Width: 54, CurPos: objPos.NewR(50, 50),
		HitHulls: []HitHull{{Width: 54, Front: 0.5, Back: -0.5}},
	}
	ship.Aircraft = ShipAircraft{
		Groups: []PlaneGroup{
			{Name: typeA, MaxCount: 12, CurCount: 12, TargetType: object.TypePlane},
			{Name: typeB, MaxCount: 12, CurCount: 12, TargetType: object.TypePlane},
		},
	}
	ship.Aircraft.ResolveDeck(deck)
	wave := func(tick int64) []string {
		SetSimTick(tick)
		names := []string{}
		for range 6 {
			if plane := ship.Aircraft.TakeOff(ship, object.TypePlane); plane != nil {
				names = append(names, plane.Name)
			}
		}
		return names
	}

	require.Equal(t, []string{typeA, typeA, typeA}, wave(1), "首批应由三个舰体各弹1架A")
	require.Equal(t, []string{typeA, typeA, typeA}, wave(91), "1.5秒后相邻三点补齐本轮6架A")
	require.Equal(t, []string{typeB, typeB, typeB}, wave(181), "3秒后新一轮应轮换到B组，不能被A组持续占满")
}

// TestCarrierDeckUsesTrimaranFullBeam 验证三体航母的起降横向比例以全舰体宽度换算。
// 场景：America 的中央舰体 width=54m，hitHulls 整宽矩形为255m；普通单舰体宽度40m。
// 预期：三体舰 carrierWidthInMapBlocks=255/128 格；普通舰仍按40/128格，失败会使两侧分舰体弹射坐标被压缩到中央舰体。
// 覆盖：调用 HullBeam 与 carrierWidthInMapBlocks，对比三体舰、普通舰两种舰体输入。
func TestCarrierDeckUsesTrimaranFullBeam(t *testing.T) {
	trimaran := &BattleShip{
		Width: 54,
		HitHulls: []HitHull{
			{Width: 54, Front: 0.5, Back: -0.5},
			{Width: 255, Front: 0.12, Back: -0.49},
		},
	}
	if got, want := carrierWidthInMapBlocks(trimaran), 255.0/128; math.Abs(got-want) > 1e-9 {
		t.Fatalf("trimaran deck beam = %v blocks, want %v", got, want)
	}
	monohull := &BattleShip{Width: 40}
	if got, want := carrierWidthInMapBlocks(monohull), 40.0/128; math.Abs(got-want) > 1e-9 {
		t.Fatalf("monohull deck beam = %v blocks, want %v", got, want)
	}
	if got, want := trimaran.HullBeam(), 255.0; math.Abs(got-want) > 1e-9 {
		t.Fatalf("trimaran HullBeam = %v, want %v", got, want)
	}
}

// TestRequestLandingRotatesAcrossMultiLaneDeck 验证多滑道甲板的返航槽位复用会轮换着舰滑道。
// 场景：模板配置4条可区分的 deck landingLanes；单机降落后取消再申请，以及4架同时占槽后取消中间一架再补机。
// 预期：单机连续复用槽位0时依次使用4条滑道而不是总停在同一条；4机同时在空时槽位0..3对应4条滑道，取消槽位1后补机复用槽位1并优先填回空闲滑道1；失败意味着返航总落在同一滑道或复用槽位破坏分散。
// 覆盖：调用 ResolveDeck、RequestLanding、CancelLanding 与 landingConfigForSlot，断言稳定槽位号、复用值和滑道 Forward 顺序。
func TestRequestLandingRotatesAcrossMultiLaneDeck(t *testing.T) {
	laneForward := []float64{0.10, 0.20, 0.30, 0.40}
	lanes := make([]LandingConfig, 0, len(laneForward))
	for _, forward := range laneForward {
		lanes = append(lanes, LandingConfig{Mode: LandingModeDeck, Forward: forward, ApproachLength: 1})
	}
	deck := &CarrierDeck{
		Name:          "multi-lane-rotation-test",
		TakeoffPoints: []TakeoffPoint{{}},
		LandingLanes:  lanes,
	}
	sa := &ShipAircraft{}
	sa.ResolveDeck(deck)
	for round, wantForward := range laneForward {
		uid := fmt.Sprintf("sequential-%d", round)
		slot := sa.RequestLanding(uid)
		if slot != 0 {
			t.Fatalf("sequential round %d slot = %d, want compact reused slot 0", round, slot)
		}
		got := sa.landingConfigForSlot(slot)
		if math.Abs(got.Forward-wantForward) > 1e-9 {
			t.Fatalf("sequential round %d config forward = %v, want lane %v", round, got.Forward, wantForward)
		}
		sa.CancelLanding(uid)
	}

	active := &ShipAircraft{}
	active.ResolveDeck(deck)
	for idx := range 4 {
		slot := active.RequestLanding(fmt.Sprintf("active-%d", idx))
		if slot != idx {
			t.Fatalf("active plane %d slot = %d, want %d", idx, slot, idx)
		}
		if got := active.landingConfigForSlot(slot); math.Abs(got.Forward-laneForward[idx]) > 1e-9 {
			t.Fatalf("active plane %d lane forward = %v, want %v", idx, got.Forward, laneForward[idx])
		}
	}
	active.CancelLanding("active-1")
	replacement := active.RequestLanding("replacement")
	if replacement != 1 {
		t.Fatalf("replacement slot = %d, want reused slot 1", replacement)
	}
	if got := active.landingConfigForSlot(replacement); math.Abs(got.Forward-laneForward[1]) > 1e-9 {
		t.Fatalf("replacement lane forward = %v, want freed lane %v", got.Forward, laneForward[1])
	}
}

// TestSideHullLongitudinalLandingLanesReachOutriggers 验证左右分舰体各一条纵向着舰滑道可从舰尾完成进近并停在侧体弹射位后方。
// 场景：模拟 America 的493m×255m三体舰与两条 forward=0.64、approachAngle=0 的侧体滑道；飞机从舰尾方向的进近引导点起动，逐阶段推进到甲板减速停止。
// 预期：两槽位分别分配到左/右分舰体滑道（|lateral|≈0.36、进近切线朝舰艏）；staging/approach/deck 全部在限定帧数内完成，最终舰体局部横向仍匹配对应侧体，
// 纵向落点在侧体弹射位（forward≈0.585）后方，不越过弹射器；失败意味着从舰尾着舰、拦阻或滑行停止位置不正确。
// 覆盖：调用 RequestLanding、landingConfigForSlot、landingApproachTangent、landingGateLocalOffset、buildLandingApproachArc，并用真实
// UpdateLandingStaging/Approach/Deck 循环断言完成状态与最终局部坐标。
func TestSideHullLongitudinalLandingLanesReachOutriggers(t *testing.T) {
	useDefaultSettings(t)
	deck := &CarrierDeck{
		Name:          "side-hull-longitudinal-landing-test",
		TakeoffPoints: []TakeoffPoint{{}},
		LandingLanes: []LandingConfig{
			{Mode: LandingModeDeck, Forward: 0.64, Lateral: -0.3664, ApproachAngle: 0, ApproachLength: 1},
			{Mode: LandingModeDeck, Forward: 0.64, Lateral: 0.3632, ApproachAngle: 0, ApproachLength: 1},
		},
	}
	ship := &BattleShip{
		Length: 493, Width: 54, CurPos: objPos.NewR(80, 80),
		HitHulls: []HitHull{
			{Width: 54, Front: 0.5, Back: -0.5},
			{Width: 255, Front: 0.12, Back: -0.49},
		},
	}
	ship.Aircraft.ResolveDeck(deck)
	length := phaseUnitInMapBlocks(ship)
	wantLateral := []float64{-0.3664, 0.3632}

	for slot, laneLateral := range wantLateral {
		uid := fmt.Sprintf("longitudinal-sim-%d", slot)
		if got := ship.Aircraft.RequestLanding(uid); got != slot {
			t.Fatalf("request slot = %d, want %d", got, slot)
		}
		cfg := ship.Aircraft.landingConfigForSlot(slot)
		if math.Abs(cfg.Forward-0.64) > 1e-9 || math.Abs(cfg.Lateral-laneLateral) > 1e-9 ||
			math.Abs(cfg.ApproachAngle) > 1e-9 || cfg.Mode != LandingModeDeck {
			t.Fatalf("slot %d lane = %+v, want forward=0.64 lateral=%v stern approach", slot, cfg, laneLateral)
		}
		if math.Abs(cfg.Lateral) < 0.3 {
			t.Fatalf("slot %d landing lateral = %v, must stay on outriggers", slot, cfg.Lateral)
		}
		tangent := landingApproachTangent(cfg)
		if math.Abs(tangent.forward-1) > 1e-9 || math.Abs(tangent.lateral) > 1e-9 {
			t.Fatalf("slot %d approach tangent = %+v, want forward from stern", slot, tangent)
		}
		gate := landingGateLocalOffset(slot)
		arc, ok := buildLandingApproachArc(gate, ship, 0.12, cfg)
		if !ok {
			t.Fatalf("slot %d stern landing gate %+v could not build approach arc", slot, gate)
		}
		leadIn := landingLeadInLocalOffset(arc)
		plane := &Plane{
			Uid: uid, MaxSpeed: 0.12, Acceleration: 0.01, RotateSpeed: 12,
			CurHP: 100, RemainRange: 10000, CurSpeed: 0.1,
			CurPos:      carrierRelativePos2D(ship, length*leadIn.forward, length*leadIn.lateral),
			CurRotation: 0,
		}
		plane.StartLandingStaging(nil, ship, slot)
		reachedGate := false
		for range 1600 {
			if plane.UpdateLandingStaging(nil, ship) {
				reachedGate = true
				break
			}
		}
		if !reachedGate {
			t.Fatalf("slot %d never reached stern approach gate: leg=%v local=%+v",
				slot, plane.Landing.stagingLeg, planeCarrierLocalOffset(plane, ship))
		}
		plane.StartLandingApproach(ship)
		reachedDeck := false
		for range 1600 {
			if plane.UpdateLandingApproach(ship) {
				reachedDeck = true
				break
			}
		}
		if !reachedDeck {
			t.Fatalf("slot %d never finished longitudinal approach: local=%+v heading=%.2f",
				slot, planeCarrierLocalOffset(plane, ship), plane.CurRotation)
		}
		plane.StartLandingDeck(ship)
		stopped := false
		for range 4000 {
			if plane.UpdateLandingDeck(ship) {
				stopped = true
				break
			}
		}
		if !stopped {
			t.Fatalf("slot %d never finished longitudinal landing run: local=%+v progress=%v",
				slot, planeCarrierLocalOffset(plane, ship), plane.Flight.Progress)
		}
		local := planeCarrierLocalOffset(plane, ship)
		want := takeoffLandingPos(ship, cfg)
		if math.Abs(local.forward-want.forward) > 0.05 || math.Abs(local.lateral-want.lateral) > 0.05 {
			t.Fatalf("slot %d stopped at %+v, want touchdown %+v", slot, local, want)
		}
		if local.lateral*cfg.Lateral <= 0 || math.Abs(local.lateral) < 0.3 {
			t.Fatalf("slot %d stopped off its outrigger lane: local=%+v lane=%+v", slot, local, cfg)
		}
		if local.forward >= length*(0.5-0.584594) {
			t.Fatalf("slot %d did not stop aft of side catapult: local forward=%v, catapult=%v",
				slot, local.forward, length*(0.5-0.584594))
		}
	}
}

// TestTakeOffSelectsLoadoutForTargetType 验证同一机库编组可按目标选择挂载并共享库存。
// 场景：多用途机同时登记对空/对海两份挂载，航程分别为 100 与 20 格、初始库存 2；航母同时有对空与对海需求。
// 预期：对海 50 格任务不会误用短航程对海挂载；对空起飞生成对空挂载，随后对海起飞生成对海挂载，两次共用同一库存扣到 0，第三次起飞失败。
// 覆盖：TakeOffWithinRange 检查按目标挂载的航程，TakeOff 检查正确 LoadoutId/TargetType 与编组 CurCount 的连续递减。
func TestTakeOffSelectsLoadoutForTargetType(t *testing.T) {
	useDefaultSettings(t)
	const name = "test-loadout-multirole"
	oldPlane, hadPlane := PlaneMap[name]
	oldVariants, hadVariants := PlaneLoadoutMap[name]
	t.Cleanup(func() {
		if hadPlane {
			PlaneMap[name] = oldPlane
		} else {
			delete(PlaneMap, name)
		}
		if hadVariants {
			PlaneLoadoutMap[name] = oldVariants
		} else {
			delete(PlaneLoadoutMap, name)
		}
	})
	base := Plane{Name: name, Type: PlaneTypeMultirole, MaxSpeed: 0.12, Range: 100}
	air := base
	air.LoadoutId = "air"
	air.TargetType = object.TypePlane
	shipAttack := base
	shipAttack.LoadoutId = "ship"
	shipAttack.TargetType = object.TypeShip
	shipAttack.Range = 20
	PlaneMap[name] = &air
	PlaneLoadoutMap[name] = []*Plane{&air, &shipAttack}
	if got := GetPlaneTargetObjTypes(name); len(got) != 2 || got[0] != object.TypePlane || got[1] != object.TypeShip {
		t.Fatalf("target types = %v, want [plane ship]", got)
	}

	deck := &CarrierDeck{
		Name: "loadout-test",
		TakeoffPoints: []TakeoffPoint{
			{Forward: 0.4, Lateral: 0, RunLength: 0.5},
			{Forward: 0.4, Lateral: -0.3, RunLength: 0.5},
		},
		Landing: LandingConfig{Mode: LandingModeDeck, Forward: 0.5, ApproachLength: 3},
	}
	sa := &ShipAircraft{Groups: []PlaneGroup{{Name: name, MaxCount: 2, CurCount: 2, TargetType: object.TypePlane}}}
	sa.ResolveDeck(deck)
	ship := &BattleShip{
		Uid: "carrier-loadout-test", Length: 256, Width: 64,
		CurPos: objPos.NewR(50, 50), CurRotation: 0,
	}
	if got := sa.TakeOffWithinRange(ship, object.TypeShip, 50); got != nil {
		t.Fatalf("short-range ship loadout took off for a 50-cell target: %+v", got)
	}
	airPlane := sa.TakeOffWithinRange(ship, object.TypePlane, 50)
	if airPlane == nil || airPlane.LoadoutId != "air" || airPlane.AttackObjType() != object.TypePlane {
		t.Fatalf("air takeoff = %+v, want air loadout", airPlane)
	}
	if sa.Groups[0].CurCount != 1 {
		t.Fatalf("stock after air takeoff = %d, want 1", sa.Groups[0].CurCount)
	}
	shipPlane := sa.TakeOff(ship, object.TypeShip)
	if shipPlane == nil || shipPlane.LoadoutId != "ship" || shipPlane.AttackObjType() != object.TypeShip {
		t.Fatalf("ship takeoff = %+v, want ship loadout", shipPlane)
	}
	if sa.Groups[0].CurCount != 0 {
		t.Fatalf("stock after both takeoffs = %d, want 0", sa.Groups[0].CurCount)
	}
	if got := sa.TakeOff(ship, object.TypePlane); got != nil {
		t.Fatalf("third takeoff succeeded with empty shared stock: %+v", got)
	}
}
