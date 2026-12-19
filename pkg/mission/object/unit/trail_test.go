package unit

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

func primeWakeEmission(ship *BattleShip) {
	ship.lastWakeEmitPos = objPos.NewR(ship.CurPos.RX-1, ship.CurPos.RY)
	ship.wakeTrailInitialized = true
}

// TestObserveWakeRestDetectsInPlaceTurnAndResetsWhileMoving 验证停船原地转向检测会跨 0/360 取最短夹角，
// 并在重新航行后清除停船状态。
// 场景：舰船在 0° 停船，先转 5° 再转 90°；随后以 0.1 格/拍重新航行，再在 350° 停船后转到 10°。
// 预期：首次采样 false；5° false；90° true；航行时调用返回 false；重新停船后先记录新航向并返回 false，
// 跨北向转到 10°（最短夹角 20°）返回 true。
// 覆盖：直接构造 BattleShip 修改 CurSpeed/CurRotation，表驱动断言 ObserveWakeRest(8) 的返回值。
func TestObserveWakeRestDetectsInPlaceTurnAndResetsWhileMoving(t *testing.T) {
	ship := &BattleShip{CurSpeed: 0, CurRotation: 0}
	if ship.ObserveWakeRest(8) {
		t.Fatal("first stationary sample should only record heading")
	}
	ship.CurRotation = 5
	if ship.ObserveWakeRest(8) {
		t.Fatal("5-degree turn should stay below the 8-degree threshold")
	}
	ship.CurRotation = 90
	if !ship.ObserveWakeRest(8) {
		t.Fatal("90-degree in-place turn was not detected")
	}

	ship.CurSpeed = 0.1
	if ship.ObserveWakeRest(8) {
		t.Fatal("moving ship should not report an in-place turn")
	}
	ship.CurSpeed = 0
	ship.CurRotation = 350
	if ship.ObserveWakeRest(8) {
		t.Fatal("first sample after re-stopping should only record heading")
	}
	ship.CurRotation = 10
	if !ship.ObserveWakeRest(8) {
		t.Fatal("20-degree turn across north was not detected")
	}
}

// TestSwordfishTrailsFollowTailAnimationWithoutPerTickStacking 验证剑鱼尾流跟随尾部动画步进，
// 同一动画帧不重复生成。
// 场景：剑鱼动画 8 帧、每 6 tick 换帧；尾流应只在动画步变化时生成左右两簇，而不是每帧堆叠。
// 预期：首帧 2 条小圆尾流、位于舰尾左后方；同一步再次调用返回 nil；AnimationAge=24 切到右后方，
// 且扩散率大于 0。
// 覆盖：直接设置 AnimationAge/LastTrailAnimationStep，连续调用 GenTrails 断言数量/形状/位置/扩散。
func TestSwordfishTrailsFollowTailAnimationWithoutPerTickStacking(t *testing.T) {
	ship := &BattleShip{
		TypeAbbr: "Swordfish",
		Length:   180,
		Width:    76,
		MaxSpeed: 1,
		CurSpeed: 1,
		CurPos:   objPos.NewR(10, 10),
		Animation: ShipAnimation{
			TopFrames:  []string{"01", "02", "03", "04", "05", "04", "03", "02"},
			FrameTicks: 6,
		},
		LastTrailAnimationStep: -1,
	}

	left := ship.GenTrails()
	if len(left) != 2 {
		t.Fatalf("first animation step trails=%d, want 2", len(left))
	}
	if left[0].Shape != textureImg.TrailShapeCircle || left[1].Shape != textureImg.TrailShapeCircle {
		t.Fatalf("unexpected swordfish trail shapes: %v, %v", left[0].Shape, left[1].Shape)
	}
	if left[0].CurSize >= 10 || left[1].CurSize >= 10 {
		t.Fatalf("water disturbance is too large: %v/%v", left[0].CurSize, left[1].CurSize)
	}
	if left[0].Pos.RX >= ship.CurPos.RX || left[0].Pos.RY <= ship.CurPos.RY {
		t.Fatalf("left-tail wake position=%s, want behind and left of ship", left[0].Pos.String())
	}
	if trails := ship.GenTrails(); trails != nil {
		t.Fatalf("same animation step generated %d duplicate trails", len(trails))
	}

	ship.AnimationAge = 24
	right := ship.GenTrails()
	if len(right) != 2 {
		t.Fatalf("right animation step trails=%d, want 2", len(right))
	}
	if right[0].Pos.RX <= ship.CurPos.RX || right[0].Pos.RY <= ship.CurPos.RY {
		t.Fatalf("right-tail wake position=%s, want behind and right of ship", right[0].Pos.String())
	}
	if left[0].DiffusionRate <= 0 || right[0].DiffusionRate <= 0 {
		t.Fatalf("water disturbance must expand before fading")
	}
}

// TestSurfaceShipWakeMatchesOriginalWhitePair 验证普通舰船默认生成前后两条白色尾流，
// 尺寸/寿命/航迹长度符合设计。
// 场景：驱逐/战列等没有自定义 WakeHulls 的舰船，航行时应保留原有“一前一后白沫”的观感。
// 预期：2 条尾流、Color=nil（默认白）、OwnerUid=舰 UID；艏尾尺寸 0.6W/W；艏在舰前、艉在舰后；
// 航迹长度=设计比例 × 航速/最大速度，寿命=wakeAlpha。
// 覆盖：primeWakeEmission 后调用 GenTrails，逐项断言颜色/归属/尺寸/位置/寿命/长度。
func TestSurfaceShipWakeMatchesOriginalWhitePair(t *testing.T) {
	ship := &BattleShip{
		Length:   128,
		Width:    20,
		MaxSpeed: 0.1,
		CurSpeed: 0.05,
		CurPos:   objPos.NewR(10, 10),
	}
	primeWakeEmission(ship)

	trails := ship.GenTrails()
	if len(trails) != 2 {
		t.Fatalf("default hull trails=%d, want 2", len(trails))
	}
	if trails[0].Color != nil || trails[1].Color != nil {
		t.Fatalf("original foam is default white, got %v %v", trails[0].Color, trails[1].Color)
	}
	if trails[0].OwnerUid != ship.Uid || trails[1].OwnerUid != ship.Uid {
		t.Fatalf(
			"wake owners = %q/%q, want ship uid %q",
			trails[0].OwnerUid, trails[1].OwnerUid, ship.Uid,
		)
	}
	if trails[0].CurSize != ship.Width*0.6 || trails[1].CurSize != ship.Width {
		t.Fatalf("unexpected wake size: %v %v", trails[0].CurSize, trails[1].CurSize)
	}
	if trails[0].Pos.RY >= ship.CurPos.RY {
		t.Fatalf("bow wake %s should be forward of ship", trails[0].Pos.String())
	}
	if trails[1].Pos.RY <= ship.CurPos.RY {
		t.Fatalf("stern wake %s should be aft of ship", trails[1].Pos.String())
	}
	// 尾迹总长 = 设计航迹长度（life / 衰减速度 = 航迹需要的帧数）
	travelCells := ship.CurSpeed * trails[0].CurLife / trails[0].LifeReductionRate
	wantCells := ship.Length * bowWakeTrailRatio / constants.MapBlockSize * ship.CurSpeed / ship.MaxSpeed
	if math.Abs(travelCells-wantCells) > 1e-9 {
		t.Fatalf("default bow trail=%v cells, want %v", travelCells, wantCells)
	}
	if trails[0].CurLife != wakeAlpha {
		t.Fatalf("default bow life=%v, want %v", trails[0].CurLife, wakeAlpha)
	}
}

// TestSurfaceShipWakeSkipsWhenNearlyStopped 验证航速低于最大航速 5% 时不再生成普通舰体尾流。
// 场景：碰撞分离把舰体横向推挤时航速已接近 0（但大于 0），船位仍会被分离位移拖动；
// 旧实现会继续按位移在舰艏/舰艉生成尾流点，在舷侧拖出两条与舰体垂直的白色痕迹。
// 预期：CurSpeed=MaxSpeed×0.04 时 GenTrails 返回 nil；CurSpeed=MaxSpeed×0.06 时恢复两条尾流；
// 失败意味着被推挤或濒临停船的舰体仍在刷横向尾迹。
// 覆盖：wakeMinSpeedRatio 阈值两侧各取一档，primeWakeEmission 先满足位移采样条件。
func TestSurfaceShipWakeSkipsWhenNearlyStopped(t *testing.T) {
	ship := &BattleShip{
		Length:   128,
		Width:    20,
		MaxSpeed: 0.1,
		CurSpeed: 0.004,
		CurPos:   objPos.NewR(10, 10),
	}
	primeWakeEmission(ship)
	if trails := ship.GenTrails(); trails != nil {
		t.Fatalf("nearly stopped ship generated %d wake trails, want none", len(trails))
	}

	ship.CurSpeed = 0.006
	if trails := ship.GenTrails(); len(trails) != 2 {
		t.Fatalf("ship above wake threshold trails=%d, want 2", len(trails))
	}
}

// TestStationarySubmarineDiveFoam 验证静止潜艇只在下潜/上浮的发射拍生成舷侧泡沫。
// 场景：CurSpeed=0、Type=submarine 的潜艇位于 (10,10)、航向 0、Length=67.1、Width=6.2，
// 过渡总拍数 24；Diving 取 diveTicksLeft=24（发射拍）与 23（非发射拍），Surfacing 取 12（发射拍），
// 另以 Surface、Submerged 和改 Type=destroyer 的 Diving 作反例。
// 预期：两种过渡态在发射拍各返回 4 条 TrailShapeCircle 白色泡沫，OwnerUid 与艇一致，
// 位置沿舰体在 ±0.42×Length/128 格、横向在 Width/128 的 0.5~0.85 格内且两侧都有，DiffusionRate>0；
// 非发射拍与反例都返回 nil。失败意味着静止潜浮没有水面反馈，或每拍重复堆叠、位置脱离舰体。
// 覆盖：表驱动 6 组状态/拍数/舰种，逐条断言数量、形状、颜色、归属、相对舰体位置与扩散。
func TestStationarySubmarineDiveFoam(t *testing.T) {
	newShip := func(shipType ShipType, state DiveState, ticksLeft int64) *BattleShip {
		return &BattleShip{
			Uid:      "sub-1",
			Type:     shipType,
			Length:   67.1,
			Width:    6.2,
			CurSpeed: 0,
			CurPos:   objPos.NewR(10, 10),
			Submarine: SubmarineState{
				DiveState:      state,
				diveTotalTicks: 24,
				diveTicksLeft:  ticksLeft,
			},
		}
	}
	cases := []struct {
		name     string
		shipType ShipType
		state    DiveState
		left     int64
		wantFoam bool
	}{
		{name: "diving emission tick", shipType: ShipTypeSubmarine, state: DiveStateDiving, left: 24, wantFoam: true},
		{
			name:     "surfacing emission tick",
			shipType: ShipTypeSubmarine,
			state:    DiveStateSurfacing,
			left:     12,
			wantFoam: true,
		},
		{name: "diving between ticks", shipType: ShipTypeSubmarine, state: DiveStateDiving, left: 23},
		{name: "surface idle", shipType: ShipTypeSubmarine, state: DiveStateSurface, left: 16},
		{name: "submerged idle", shipType: ShipTypeSubmarine, state: DiveStateSubmerged, left: 16},
		{name: "non-submarine is ignored", shipType: ShipTypeDestroyer, state: DiveStateDiving, left: 24},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ship := newShip(tc.shipType, tc.state, tc.left)
			trails := ship.GenTrails()
			if !tc.wantFoam {
				if trails != nil {
					t.Fatalf("trails=%d, want none", len(trails))
				}
				return
			}
			if len(trails) != stationaryDiveFoamBubbles {
				t.Fatalf("foam trails=%d, want %d", len(trails), stationaryDiveFoamBubbles)
			}
			var sides [2]bool
			for i, foam := range trails {
				if foam.Shape != textureImg.TrailShapeCircle {
					t.Fatalf("foam[%d] shape=%v, want circle", i, foam.Shape)
				}
				if foam.Color != colorx.White {
					t.Fatalf("foam[%d] color=%v, want white", i, foam.Color)
				}
				if foam.OwnerUid != ship.Uid {
					t.Fatalf("foam[%d] owner=%q, want %q", i, foam.OwnerUid, ship.Uid)
				}
				if foam.DiffusionRate <= 0 || foam.LifeReductionRate <= 0 || foam.CurLife <= 0 {
					t.Fatalf(
						"foam[%d] must spread and fade, got diffusion=%v life=%v rate=%v",
						i, foam.DiffusionRate, foam.CurLife, foam.LifeReductionRate,
					)
				}
				along := ship.CurPos.RY - foam.Pos.RY
				lateral := foam.Pos.RX - ship.CurPos.RX
				lengthCells := ship.Length / constants.MapBlockSize
				widthCells := ship.Width / constants.MapBlockSize
				if math.Abs(along) > lengthCells*0.42+1e-9 {
					t.Fatalf("foam[%d] along=%v exceeds hull span", i, along)
				}
				if math.Abs(lateral) < widthCells*0.5-1e-9 || math.Abs(lateral) > widthCells*0.85+1e-9 {
					t.Fatalf("foam[%d] lateral=%v outside both hull sides", i, lateral)
				}
				sides[0] = sides[0] || lateral > 0
				sides[1] = sides[1] || lateral < 0
			}
			if !sides[0] || !sides[1] {
				t.Fatalf("foam sides=%v, want bubbles on both sides", sides)
			}
		})
	}
}

// TestSurfaceShipWakePausesWhileInContact 验证舰体接触期间暂停生成舰体尾流。
// 场景：两舰相撞后被碰撞分离横向拖动，航速仍高于尾流阈值，但本拍刚发生过接触（MarkContact）；
// 旧实现会沿横向位移在舷侧补出两条与舰体垂直的尾流。
// 预期：MarkContact 当拍 GenTrails 返回 nil；SimTick 前进 2 拍后恢复两条尾流；
// 失败意味着碰撞拖拽仍会画出横向尾迹。
// 覆盖：InContact 的「本拍 / 上一拍」窗口与 GenTrails 的接触分支。
func TestSurfaceShipWakePausesWhileInContact(t *testing.T) {
	SetSimTick(10)
	t.Cleanup(func() { SetSimTick(0) })

	ship := &BattleShip{
		Length:   128,
		Width:    20,
		MaxSpeed: 0.1,
		CurSpeed: 0.05,
		CurPos:   objPos.NewR(10, 10),
	}
	primeWakeEmission(ship)
	ship.MarkContact()
	if trails := ship.GenTrails(); trails != nil {
		t.Fatalf("ship in contact generated %d wake trails, want none", len(trails))
	}

	SetSimTick(12)
	ship.CurPos = objPos.NewR(10, 9)
	if trails := ship.GenTrails(); len(trails) != 2 {
		t.Fatalf("ship after contact trails=%d, want 2", len(trails))
	}
}

// TestSurfaceShipWakeIsVisibleBehindHull 验证尾流点能在寿命内走出舰体投影，并且露出舰体后仍保持可见，
// 否则整段尾流会被战舰贴图盖住、玩家看不到。
// 场景：驱逐舰 118×11/36kn、战列舰 175×32/21kn、慢速战列舰 114×22/16kn、超战列舰 251×36/30kn
// 全速航行；舰艏尾流点在 +0.25 舰长、舰艉点在 -0.20 舰长，走出舰体分别需要 0.75 / 0.30 舰长。
// 预期：每舰生成 2 条尾流；世界航迹长度 ≥ 舰长 ×(走出比例 + 0.5 舰长可见尾迹)，
// 且走出舰体那一刻剩余 life（= 透明度）≥ 10。
// 覆盖：四型舰调用 primeWakeEmission + GenTrails，按 clearRatios{0.75, 0.30} 与 wantVisibleRatio=0.5
// 逐条断言航迹长度与透明度。
func TestSurfaceShipWakeIsVisibleBehindHull(t *testing.T) {
	cases := []struct {
		name          string
		length, width float64
		knots         float64
	}{
		{name: "destroyer", length: 118, width: 11, knots: 36},
		{name: "battleship", length: 175, width: 32, knots: 21},
		{name: "slow battleship", length: 114, width: 22, knots: 16},
		{name: "super battleship", length: 251, width: 36, knots: 30},
	}
	// 舰艏点在 +0.25 舰长、舰艉点在 -0.20 舰长，走出舰体分别需要 0.75 / 0.30 舰长
	clearRatios := []float64{0.75, 0.30}
	// 露出舰体后还希望保留至少半个舰长的可见尾迹
	const wantVisibleRatio = 0.5

	for _, tc := range cases {
		speed := tc.knots / ShipSpeedScale
		ship := &BattleShip{
			Length:   tc.length,
			Width:    tc.width,
			MaxSpeed: speed,
			CurSpeed: speed,
			CurPos:   objPos.NewR(20, 20),
		}
		primeWakeEmission(ship)
		trails := ship.GenTrails()
		if len(trails) != 2 {
			t.Fatalf("%s: trails=%d, want 2", tc.name, len(trails))
		}

		for idx, trail := range trails {
			travelCells := ship.CurSpeed * trail.CurLife / trail.LifeReductionRate
			wantCells := tc.length * (clearRatios[idx] + wantVisibleRatio) / constants.MapBlockSize
			if travelCells < wantCells {
				t.Fatalf(
					"%s: trail %d travel=%.2f cells, want >= %.2f", tc.name, idx, travelCells, wantCells,
				)
			}
			// 露出舰体那一刻透明度（= 剩余 life）必须仍然可见，否则尾流等于没画。
			clearFrames := tc.length * clearRatios[idx] / constants.MapBlockSize / ship.CurSpeed
			if visibleLife := trail.CurLife - trail.LifeReductionRate*clearFrames; visibleLife < 10 {
				t.Fatalf("%s: trail %d alpha when leaving hull=%.1f, want >= 10", tc.name, idx, visibleLife)
			}
		}
	}
}

// TestSlowShipWakeStaysNarrowAndFaint 验证低速航行时尾流寿命与尺寸扩散随航速收紧，
// 不会因为寿命变长而膨成又白又圆的泡沫团。
// 场景：同为 175×32 的战列舰，分别以 21kn 巡航与 4kn 慢速航行；低速时寿命衰减更慢，
// 若不按航速收紧，尾流点会越漂越宽、越漂越白。
// 预期：慢速的艏/艉尾流世界航迹长度都短于巡航；两条尾流 CurLife ≤ wakeAlpha=100；
// 末端尺寸 CurSize + DiffusionRate×CurLife/LifeReductionRate 不超过 舰宽 ×(bowWakeEndWidth=2 /
// sternWakeEndWidth=1.6)。
// 覆盖：newShip 构造两种航速并 GenTrails，逐条比较航迹长度、透明度上限与末端尺寸。
func TestSlowShipWakeStaysNarrowAndFaint(t *testing.T) {
	newShip := func(knots float64) *BattleShip {
		speed := knots / ShipSpeedScale
		ship := &BattleShip{
			Length: 175, Width: 32,
			MaxSpeed: speed, CurSpeed: speed,
			CurPos: objPos.NewR(20, 20),
		}
		primeWakeEmission(ship)
		return ship
	}
	fast, slow := newShip(21), newShip(4)
	fastTrails, slowTrails := fast.GenTrails(), slow.GenTrails()
	endSize := func(size, diffusion, life, reduction float64) float64 {
		return size + diffusion*life/reduction
	}

	endRatios := []float64{bowWakeEndWidth, sternWakeEndWidth}
	for idx, name := range []string{"bow", "stern"} {
		fastTrail, slowTrail := fastTrails[idx], slowTrails[idx]
		fastCells := fast.CurSpeed * fastTrail.CurLife / fastTrail.LifeReductionRate
		slowCells := slow.CurSpeed * slowTrail.CurLife / slowTrail.LifeReductionRate
		if slowCells >= fastCells {
			t.Fatalf("%s: slow wake trail=%v cells, want shorter than cruise %v", name, slowCells, fastCells)
		}
		// 寿命兼透明度，任何航速下都不能比完全展开的尾流更白。
		if fastTrail.CurLife > wakeAlpha || slowTrail.CurLife > wakeAlpha {
			t.Fatalf("%s: wake alpha=%v/%v, want <= %v", name, fastTrail.CurLife, slowTrail.CurLife, wakeAlpha)
		}
		// 末端尺寸始终不超过设计宽度，避免低速时膨胀成大圆泡。
		fastEnd := endSize(fastTrail.CurSize, fastTrail.DiffusionRate, fastTrail.CurLife, fastTrail.LifeReductionRate)
		slowEnd := endSize(slowTrail.CurSize, slowTrail.DiffusionRate, slowTrail.CurLife, slowTrail.LifeReductionRate)
		if maxEnd := slow.Width * endRatios[idx]; fastEnd > maxEnd || slowEnd > maxEnd {
			t.Fatalf("%s: wake end size=%v/%v, want <= %v", name, fastEnd, slowEnd, maxEnd)
		}
	}
}

// TestSurfaceShipWakeLengthIsIndependentOfGlobalSpeed 验证全局速度倍率只改变尾流寿命衰减速度，
// 不改变世界空间长度。
// 场景：玩家在 0.5x/1x/2x 之间切换；若尾流长度随倍率变化，慢速档会留下过短/过长的白带。
// 预期：三档倍率下 CurSpeed*CurLife/(LifeReductionRate*multiplier) 一致。
// 覆盖：遍历三档设置 config.G，构造同型舰生成尾流，比较归一化长度。
func TestSurfaceShipWakeLengthIsIndependentOfGlobalSpeed(t *testing.T) {
	previous := config.G
	t.Cleanup(func() { config.G = previous })

	var wantLength float64
	for idx, multiplier := range []float64{
		config.SpeedSlowMultiplier,
		config.SpeedStandardMultiplier,
		config.SpeedFastMultiplier,
	} {
		config.G = &config.GameSettings{SpeedMultiplier: multiplier}
		ship := &BattleShip{
			Length:   128,
			Width:    20,
			MaxSpeed: 0.1,
			CurSpeed: 0.1 * multiplier,
			CurPos:   objPos.NewR(10, 10),
		}
		primeWakeEmission(ship)
		trails := ship.GenTrails()
		gotLength := ship.CurSpeed * trails[0].CurLife / (trails[0].LifeReductionRate * multiplier)
		if idx == 0 {
			wantLength = gotLength
			continue
		}
		if math.Abs(gotLength-wantLength) > 1e-9 {
			t.Fatalf("wake length at multiplier %v = %v, want %v", multiplier, gotLength, wantLength)
		}
	}
}

// TestSurfaceShipWakeDoesNotStackAtLowSpeed 验证低速航行不会逐帧堆出大量尾流。
// 场景：舰船以 0.003 格/帧爬行，100 帧只走 0.3 格；若每帧都按半舰艏半径采样，会生成上百组白点。
// 预期：100 帧内生成尾流的帧数小于 10。
// 覆盖：每帧移动后调用 GenTrails，统计非空次数。
func TestSurfaceShipWakeDoesNotStackAtLowSpeed(t *testing.T) {
	previous := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = previous })

	ship := &BattleShip{
		Length:   128,
		Width:    20,
		MaxSpeed: 0.03,
		CurSpeed: 0.003,
		CurPos:   objPos.NewR(10, 10),
	}
	if trails := ship.GenTrails(); trails != nil {
		t.Fatalf("initial stationary position generated %d trails, want none", len(trails))
	}

	emitted := 0
	for range 100 {
		ship.CurPos.AddRy(ship.CurSpeed)
		if trails := ship.GenTrails(); len(trails) > 0 {
			emitted++
		}
	}

	// 100 帧只航行 0.3 格，按半个舰艏圆半径采样不应逐帧堆出一百组白点。
	if emitted >= 10 {
		t.Fatalf("low-speed wake emitted %d groups in 100 frames", emitted)
	}
}

// TestConfiguredWakeHullsEmitPerHull 验证三体舰按 WakeHulls 配置给每个船体生成独立尾流。
// 场景：主舰体 + 左右副体，横向偏移 ±93.5；若只按一个船体生成，副体尾流会缺失或叠在中间。
// 预期：6 条尾流（每船体前后各 1）；X 顺序为中心→右→左；主舰尾在飞行甲板之后；副体尺寸=28；
// 副体航迹短于主舰且符合船体长度比例。
// 覆盖：配置 3 个 WakeHull，生成后断言数量/顺序/位置/尺寸/长度。
func TestConfiguredWakeHullsEmitPerHull(t *testing.T) {
	ship := &BattleShip{
		Length:   493,
		Width:    54,
		MaxSpeed: 0.1,
		CurSpeed: 0.05,
		CurPos:   objPos.NewR(20, 20),
		WakeHulls: []WakeHull{
			{Lateral: 0, Width: 54, Front: 0.25, Back: -0.45},
			{Lateral: 93.5, Width: 28, Front: 0.08, Back: -0.46},
			{Lateral: -93.5, Width: 28, Front: 0.08, Back: -0.46},
		},
	}
	primeWakeEmission(ship)
	trails := ship.GenTrails()
	if len(trails) != 6 {
		t.Fatalf("trimaran trails=%d, want 6", len(trails))
	}

	var xs []float64
	for i := 0; i < len(trails); i += 2 {
		xs = append(xs, trails[i].Pos.RX)
	}
	if xs[1] <= xs[0] || xs[2] >= xs[0] {
		t.Fatalf("hull wake X=%v, want center then starboard then port", xs)
	}

	mainStern := trails[1]
	sideStern := trails[3]
	sideWakeLength := ship.Length * (0.08 - (-0.46))
	if mainStern.Pos.RY < ship.CurPos.RY+ship.Length/constants.MapBlockSize*0.40 {
		t.Fatalf("main stern wake %s is still under the flight deck", mainStern.Pos.String())
	}
	if sideStern.CurSize != 28 {
		t.Fatalf("side stern size=%v, want widened 28", sideStern.CurSize)
	}
	// 侧船体航迹比主船体短；初始透明度一致（长度差异由寿命衰减速度体现）。
	fullShipBowCells := ship.CurSpeed * trails[0].CurLife / trails[0].LifeReductionRate
	wantSideCells := sideWakeLength * sternWakeTrailRatio / constants.MapBlockSize
	wantSideCells *= ship.CurSpeed / ship.MaxSpeed
	sideCells := ship.CurSpeed * sideStern.CurLife / sideStern.LifeReductionRate
	if sideCells >= fullShipBowCells || math.Abs(sideCells-wantSideCells) > 1e-9 {
		t.Fatalf(
			"side wake=%v cells, want hull-span trail %v shorter than full ship %v",
			sideCells, wantSideCells, fullShipBowCells,
		)
	}
}

// TestSurfaceShipWakeLifetimeUsesMaxSpeed 验证尾流寿命/扩散按 MaxSpeed 计算，而不是当前航速。
// 场景：同一艘船慢速与全速航行；若按当前速度算，慢速时尾流寿命会被拉长、扩散变快，看起来像泡沫团。
// 预期：慢速/全速生成的对应尾流 LifeReductionRate、DiffusionRate 相同。
// 覆盖：同型舰分别以 0.01/0.1 生成尾流，逐条比较两个衰减参数。
func TestSurfaceShipWakeLifetimeUsesMaxSpeed(t *testing.T) {
	newShip := func(speed float64) *BattleShip {
		ship := &BattleShip{
			Length:   128,
			Width:    20,
			MaxSpeed: 0.1,
			CurSpeed: speed,
			CurPos:   objPos.NewR(10, 10),
		}
		primeWakeEmission(ship)
		return ship
	}

	slowTrails := newShip(0.01).GenTrails()
	fastTrails := newShip(0.1).GenTrails()
	for idx := range slowTrails {
		if slowTrails[idx].LifeReductionRate != fastTrails[idx].LifeReductionRate {
			t.Fatalf(
				"trail %d slow fade rate=%v, fast=%v; lifetime must use max speed",
				idx, slowTrails[idx].LifeReductionRate, fastTrails[idx].LifeReductionRate,
			)
		}
		if slowTrails[idx].DiffusionRate != fastTrails[idx].DiffusionRate {
			t.Fatalf(
				"trail %d slow diffusion=%v, fast=%v; diffusion must use max speed",
				idx, slowTrails[idx].DiffusionRate, fastTrails[idx].DiffusionRate,
			)
		}
	}
}

// TestStoppedSwordfishResetsTrailAnimationStep 验证停船时动画计时与尾流步进复位。
// 场景：剑鱼从航行到停船；若 AnimationAge 继续累加，下次起步会从中途帧开始，尾流也会跳步。
// 预期：AdvanceAnimation 后 AnimationAge=0、LastTrailAnimationStep=-1。
// 覆盖：构造 CurSpeed=0、已有 AnimationAge/LastTrailAnimationStep 的舰船，调用 AdvanceAnimation(1) 断言。
func TestStoppedSwordfishResetsTrailAnimationStep(t *testing.T) {
	ship := &BattleShip{
		CurSpeed: 0,
		Animation: ShipAnimation{
			TopFrames:  []string{"01"},
			FrameTicks: 6,
		},
		AnimationAge:           12,
		LastTrailAnimationStep: 2,
	}
	ship.AdvanceAnimation(1)
	if ship.AnimationAge != 0 || ship.LastTrailAnimationStep != -1 {
		t.Fatalf("stopped animation state=%v/%d, want 0/-1", ship.AnimationAge, ship.LastTrailAnimationStep)
	}
}

// TestWakeTrailTuningScalesShipWake 验证设置页的尾流长度/宽度/浓度会作用到舰船尾流。
// 场景：默认值生成一组 128×20、0.1 格/帧的尾流后，把 config.G.WakeTrail 改成
// Length=2、Width=1.5、Opacity=0.5；玩家期望尾迹拖长一倍、变宽一半、变淡一半。
// 预期：新尾流的 world 航迹长度是基准的 2 倍，艏/艉初始尺寸是基准的 1.5 倍，
// AlphaScale=0.5；失败说明设置只写进配置、没有传给 GenTrails。
// 覆盖：两次 primeWakeEmission + GenTrails，比较 CurLife/LifeReductionRate/CurSize/AlphaScale。
func TestWakeTrailTuningScalesShipWake(t *testing.T) {
	previous := config.G
	t.Cleanup(func() { config.G = previous })

	newShip := func() *BattleShip {
		ship := &BattleShip{
			Length:   128,
			Width:    20,
			MaxSpeed: 0.1,
			CurSpeed: 0.1,
			CurPos:   objPos.NewR(10, 10),
		}
		primeWakeEmission(ship)
		return ship
	}

	config.G = config.NewDefaultGameSettings()
	baseShip := newShip()
	base := baseShip.GenTrails()
	if len(base) != 2 {
		t.Fatalf("default trails=%d, want 2", len(base))
	}

	config.G.WakeTrail = config.WakeTrailSettings{Length: 2, Width: 1.5, Opacity: 0.5}
	tunedShip := newShip()
	tuned := tunedShip.GenTrails()
	if len(tuned) != 2 {
		t.Fatalf("tuned trails=%d, want 2", len(tuned))
	}

	baseLength := baseShip.CurSpeed * base[0].CurLife / base[0].LifeReductionRate
	tunedLength := tunedShip.CurSpeed * tuned[0].CurLife / tuned[0].LifeReductionRate
	if math.Abs(tunedLength-2*baseLength) > 1e-9 {
		t.Fatalf("tuned wake length=%v cells, want %v", tunedLength, 2*baseLength)
	}
	for idx := range base {
		if math.Abs(tuned[idx].CurSize-1.5*base[idx].CurSize) > 1e-9 {
			t.Fatalf("trail %d tuned size=%v, want %v", idx, tuned[idx].CurSize, 1.5*base[idx].CurSize)
		}
		if tuned[idx].AlphaScale != 0.5 {
			t.Fatalf("trail %d alpha scale=%v, want 0.5", idx, tuned[idx].AlphaScale)
		}
	}
}
