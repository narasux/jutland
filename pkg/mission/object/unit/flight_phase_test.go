package unit

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/config"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

func requireClose(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func angleDifference(left, right float64) float64 {
	delta := math.Mod(left-right+540, 360) - 180
	return math.Abs(delta)
}

func useDefaultSettings(t *testing.T) {
	t.Helper()
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
}

// TestCarrierFlightPhasePoints 验证航母起飞/着舰关键点相对舰体的坐标换算。
// 场景：甲板中部直跑、舷侧弹射、舰体旋转 90° 三种配置；坐标换算错误会让飞机出生在舰体外面。
// 预期：直跑起点/终点、带 lateral/LaunchAngle 的终点、着舰点/最终进近起点都符合公式；
// 旋转 90° 后沿 +X 前移。
// 覆盖：用 takeoffStartPos/takeoffRunPos/takeoffLandingPos/landingFinalStartOffset 逐点断言。
func TestCarrierFlightPhasePoints(t *testing.T) {
	ship := &BattleShip{
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(10, 10),
		CurRotation: 0,
	}
	// 甲板中部直跑：起点位于舰艏后方 0.4 舰长，沿舰艏方向滑跑 0.6 舰长
	point := TakeoffPoint{Forward: 0.4, Lateral: 0, RunLength: 0.6}
	start := takeoffStartPos(ship, point)
	requireClose(t, start.RX, 10)
	requireClose(t, start.RY, 10-(0.5-0.4)*256/128)
	end := takeoffRunPos(ship, point, 256/128*0.6)
	requireClose(t, end.RX, 10)
	requireClose(t, end.RY, 10-(0.5-0.4+0.6)*256/128)

	// 带横向偏移与弹射偏转角的起飞点（伊势式两舷弹射器）
	angled := TakeoffPoint{Forward: 0.68, Lateral: -0.5, RunLength: 0.4, LaunchAngle: -90}
	angledStart := takeoffStartPos(ship, angled)
	requireClose(t, angledStart.RX, 10+(-0.5)*64/128)
	requireClose(t, angledStart.RY, 10-(0.5-0.68)*256/128)
	angledEnd := takeoffRunPos(ship, angled, 256/128*0.4)
	requireClose(t, angledEnd.RX, angledStart.RX-256/128*0.4)
	requireClose(t, angledEnd.RY, angledStart.RY)

	// 着舰点与最终进近段起点（默认配置：舰中回收、3 舰长直线进近）
	landing := LandingConfig{Forward: 0.5, Lateral: 0, ApproachAngle: 0, ApproachLength: 3}
	touchdown := takeoffLandingPos(ship, landing)
	requireClose(t, touchdown.forward, 0)
	requireClose(t, touchdown.lateral, 0)
	finalStart := landingFinalStartOffset(ship, landing)
	requireClose(t, finalStart.forward, -3)
	requireClose(t, finalStart.lateral, 0)

	ship.CurRotation = 90
	// 旋转 90 度后舰艏指向 +X：起点沿舰艏前移 (0.5-0.4) 舰长
	requireClose(t, takeoffStartPos(ship, point).RX, 10+(0.5-0.4)*256/128)
	requireClose(t, takeoffStartPos(ship, point).RY, 10)
}

// TestTakeoffUsesSmoothMonotonicAcceleration 验证起飞速度/视觉缩放单调不减，且首帧不突跳。
// 场景：飞机从静止开始滑跑，玩家期望平滑加速到 MaxSpeed 并在完成起飞后恢复到 1x 视觉缩放。
// 预期：速度/缩放不下降；首帧速度增量不超过 MaxSpeed*1%；100..150 帧内进入 Cruising；
// 结束时速度=MaxSpeed、缩放=1。
// 覆盖：每帧 UpdateTakeoff 记录速度/缩放/帧数，循环到 Cruising。
func TestTakeoffUsesSmoothMonotonicAcceleration(t *testing.T) {
	useDefaultSettings(t)
	ship := &BattleShip{
		Length:      247,
		Width:       42,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
	}
	plane := &Plane{
		MaxSpeed:     533.0 / 5400,
		Acceleration: 30.0 / 600,
		CurHP:        100,
		RemainRange:  100,
	}
	plane.StartTakeoff(ship, TakeoffPoint{Forward: 0.4, Lateral: 0, RunLength: 0.6})
	initialSpeed := plane.CurSpeed
	previousSpeed := initialSpeed
	previousScale := plane.VisualScaleMultiplier()
	firstSpeedStep := 0.0
	cfg := &mapcfg.MapCfg{Width: 100, Height: 100}
	frames := 0
	for frames < 180 && plane.Flight.Phase != PlaneFlightPhaseCruising {
		plane.UpdateTakeoff(cfg, ship)
		if frames == 0 {
			firstSpeedStep = plane.CurSpeed - initialSpeed
		}
		if plane.CurSpeed+1e-9 < previousSpeed {
			t.Fatalf("takeoff speed decreased: %v -> %v", previousSpeed, plane.CurSpeed)
		}
		scale := plane.VisualScaleMultiplier()
		if scale+1e-9 < previousScale {
			t.Fatalf("takeoff scale decreased: %v -> %v", previousScale, scale)
		}
		previousSpeed, previousScale = plane.CurSpeed, scale
		frames++
	}

	if plane.Flight.Phase != PlaneFlightPhaseCruising {
		t.Fatalf("takeoff did not reach cruising phase")
	}
	// 慢加速起步（initial 0.04、120 帧 S 曲线）下完整起飞约 110~140 帧
	if frames < 100 || frames > 150 {
		t.Fatalf("takeoff duration = %d frames, want 100..150", frames)
	}
	if firstSpeedStep > plane.MaxSpeed*0.01 {
		t.Fatalf("first takeoff speed step = %v, want <= %v", firstSpeedStep, plane.MaxSpeed*0.01)
	}
	requireClose(t, plane.CurSpeed, plane.MaxSpeed)
	requireClose(t, plane.VisualScaleMultiplier(), 1)
}

// TestCatapultTakeoffAcceleratesFasterThanRunway 验证弹射器采用近似匀加速的短行程起飞，明显快于普通跑道滑跑。
// 场景：同一艘493m航母、同一F-35C级速度与滑跑距离，分别用 catapult=true 与 false 从静止加速；比较首帧速度增量、离舰帧数、离舰速度与完成起飞总帧数。
// 预期：弹射首帧增量达到最大速度约3%，15帧左右离舰且离舰速度超过最大速度的45%，40帧内完成；弹射离舰与总耗时均少于普通跑道方案的一半，且速度全程单调、结束时达到最大速度；失败意味着仍按平缓S曲线慢悠悠滑跑。
// 覆盖：对两架参数相同的飞机调用 StartTakeoff 与逐帧 UpdateTakeoff，记录首次离开甲板的速度和帧数，并断言弹射相对跑道及绝对节拍。
func TestCatapultTakeoffAcceleratesFasterThanRunway(t *testing.T) {
	useDefaultSettings(t)
	ship := &BattleShip{
		Length: 493, Width: 54,
		CurPos: objPos.NewR(50, 50), CurRotation: 0,
	}
	point := TakeoffPoint{Forward: 0.31, Lateral: 0, RunLength: 0.35}
	maxSpeed := 1960.0 / 5400
	cfg := &mapcfg.MapCfg{Width: 200, Height: 200}

	run := func(catapult bool) (runFrames, totalFrames int, liftoffSpeed, firstStep float64) {
		p := &Plane{
			MaxSpeed: maxSpeed, Acceleration: 0.01, RotateSpeed: 20,
			CurHP: 100, RemainRange: 1000,
		}
		startPoint := point
		startPoint.Catapult = catapult
		p.StartTakeoff(ship, startPoint)
		initialSpeed := p.CurSpeed
		previousSpeed := initialSpeed
		for frames := 1; frames <= 200 && p.Flight.Phase != PlaneFlightPhaseCruising; frames++ {
			p.UpdateTakeoff(cfg, ship)
			if frames == 1 {
				firstStep = p.CurSpeed - initialSpeed
			}
			if p.CurSpeed+1e-9 < previousSpeed {
				t.Fatalf(
					"catapult=%t speed decreased at frame %d: %v -> %v",
					catapult,
					frames,
					previousSpeed,
					p.CurSpeed,
				)
			}
			previousSpeed = p.CurSpeed
			if runFrames == 0 && !p.IsOnGround() {
				runFrames = frames
				liftoffSpeed = p.CurSpeed
			}
			totalFrames = frames
			if p.Flight.Phase == PlaneFlightPhaseCruising {
				break
			}
		}
		if p.Flight.Phase != PlaneFlightPhaseCruising {
			t.Fatalf("catapult=%t did not reach cruising within 200 frames", catapult)
		}
		if catapult {
			requireClose(t, p.CurSpeed, maxSpeed)
		}
		requireClose(t, p.VisualScaleMultiplier(), 1)
		return runFrames, totalFrames, liftoffSpeed, firstStep
	}

	catRun, catTotal, catLiftoff, catFirstStep := run(true)
	runwayRun, runwayTotal, runwayLiftoff, runwayFirstStep := run(false)
	if catRun <= 0 || catTotal <= 0 {
		t.Fatalf("catapult never recorded liftoff/finish: run=%d total=%d", catRun, catTotal)
	}
	if catFirstStep < maxSpeed*0.028 {
		t.Fatalf(
			"catapult first-frame speed step = %v (%.1f%% max), want >=2.8%%",
			catFirstStep,
			catFirstStep/maxSpeed*100,
		)
	}
	if catFirstStep <= runwayFirstStep*5 {
		t.Fatalf("catapult first-frame step %.1f%% max not sharply above runway %.2f%%",
			catFirstStep/maxSpeed*100, runwayFirstStep/maxSpeed*100)
	}
	if catRun > 18 || catTotal > 40 {
		t.Fatalf("catapult takeoff too slow: liftoff frame=%d total=%d, want <=18 / <=40", catRun, catTotal)
	}
	if catLiftoff < maxSpeed*0.45 {
		t.Fatalf("catapult liftoff speed = %.1f%% max, want >=45%%", catLiftoff/maxSpeed*100)
	}
	if catRun*2 >= runwayRun || float64(catTotal) >= float64(runwayTotal)*0.6 {
		t.Fatalf("catapult not clearly faster than runway: liftoff %d vs %d frames, total %d vs %d",
			catRun, runwayRun, catTotal, runwayTotal)
	}
	if catLiftoff < runwayLiftoff*2 {
		t.Fatalf("catapult liftoff speed %.1f%% max not at least twice runway %.1f%%",
			catLiftoff/maxSpeed*100, runwayLiftoff/maxSpeed*100)
	}
}

// TestTakeoffRunStaysOnDeckWhileCarrierTurns 验证航母满舵转向时滑跑段仍锁定甲板弹射线，离舰速度/航向连续。
// 场景：航母每帧 0.8° 转向，飞机从甲板中部滑跑并带 15° 弹射偏角；若按世界坐标滑跑会滑出甲板。
// 预期：滑跑段位置/航向与 takeoffRunPos 一致；离舰速度相对末帧跳变不超过 0.03；
// 单帧转角不超过 RotateSpeed；最终进入 Cruising。
// 覆盖：每帧 moveTestCarrier 后 UpdateTakeoff，逐帧断言滑跑坐标/速度/转角，记录离舰帧。
func TestTakeoffRunStaysOnDeckWhileCarrierTurns(t *testing.T) {
	useDefaultSettings(t)
	ship := &BattleShip{
		Length:      256,
		Width:       64,
		CurPos:      objPos.NewR(50, 50),
		CurRotation: 0,
		CurSpeed:    0.05,
	}
	plane := &Plane{
		MaxSpeed:     0.12,
		Acceleration: 0.01,
		RotateSpeed:  12,
		CurHP:        100,
		RemainRange:  100,
	}
	point := TakeoffPoint{Forward: 0.4, Lateral: 0, RunLength: 0.6, LaunchAngle: 15}
	plane.StartTakeoff(ship, point)

	// 航母满舵转向期间完成起飞：滑跑段位置与机头必须锁定甲板弹射线
	previousRotation := plane.CurRotation
	previousSpeed := plane.CurSpeed
	speedAtLastRunFrame := 0.0
	reachedClimb := false
	for range 200 {
		if plane.Flight.Phase != PlaneFlightPhaseTakingOff {
			break
		}
		moveTestCarrier(ship, 0.8)
		plane.UpdateTakeoff(nil, ship)
		if plane.Takeoff.distance < plane.Takeoff.runLength {
			requireClose(
				t,
				plane.CurRotation,
				normalizeAngle(ship.CurRotation+point.LaunchAngle),
			)
			expected := takeoffRunPos(ship, point, plane.Takeoff.distance)
			if plane.CurPos.Distance(expected) > 1e-6 {
				t.Fatalf(
					"takeoff run left the deck line: %s, want near %s",
					plane.CurPos.String(),
					expected.String(),
				)
			}
			speedAtLastRunFrame = plane.CurSpeed
		} else if !reachedClimb {
			reachedClimb = true
			// 离舰合成速度：与滑跑段末帧的世界位移连续，不允许速度突跳
			if delta := math.Abs(plane.CurSpeed - speedAtLastRunFrame); delta > 0.03 {
				t.Fatalf(
					"liftoff speed jumped: run frame %v -> climb frame %v",
					speedAtLastRunFrame,
					plane.CurSpeed,
				)
			}
			if step := angleDifference(plane.CurRotation, previousRotation); step > plane.RotateSpeed+1e-9 {
				t.Fatalf(
					"heading snapped at liftoff: step = %.2f exceeds rotate speed %.2f",
					step,
					plane.RotateSpeed,
				)
			}
		}
		if step := angleDifference(plane.CurRotation, previousRotation); step > plane.RotateSpeed+1e-9 {
			t.Fatalf(
				"takeoff heading step = %.2f exceeds rotate speed %.2f",
				step,
				plane.RotateSpeed,
			)
		}
		if plane.CurSpeed+1e-6 < previousSpeed-0.03 {
			t.Fatalf("takeoff speed dropped: %v -> %v", previousSpeed, plane.CurSpeed)
		}
		previousRotation = plane.CurRotation
		previousSpeed = plane.CurSpeed
	}

	if !reachedClimb {
		t.Fatal("takeoff never left the run segment")
	}
	if plane.Flight.Phase != PlaneFlightPhaseCruising {
		t.Fatalf("flight phase = %s, want %s", plane.Flight.Phase, PlaneFlightPhaseCruising)
	}
}

// TestPlaneIsOnGroundOnlyWhileRolling 验证飞机离舰进入爬升后不再算地面目标。
// 场景：起飞阶段滑跑距离 0.4（仍在甲板）与 1.0（刚到滑跑长度、已离舰）、巡航阶段，
// 以及手工构造、没有滑跑长度的起飞实例；炸弹只能命中还在地面滑跑的飞机。
// 预期：依次为 true、false、false、true；否则爬升中的飞机会继续被炸弹点名。
// 覆盖：直接设置 Flight.Phase 与 Takeoff.runLength/distance，表驱动断言 IsOnGround 四个输入。
func TestPlaneIsOnGroundOnlyWhileRolling(t *testing.T) {
	rolling := &Plane{
		Flight:  FlightState{Phase: PlaneFlightPhaseTakingOff},
		Takeoff: TakeoffState{runLength: 1, distance: 0.4},
	}
	climbing := &Plane{
		Flight:  FlightState{Phase: PlaneFlightPhaseTakingOff},
		Takeoff: TakeoffState{runLength: 1, distance: 1},
	}
	cruising := &Plane{Flight: FlightState{Phase: PlaneFlightPhaseCruising}}
	handmade := &Plane{Flight: FlightState{Phase: PlaneFlightPhaseTakingOff}}

	cases := []struct {
		name  string
		plane *Plane
		want  bool
	}{
		{"rolling on deck", rolling, true},
		{"climbing after liftoff", climbing, false},
		{"cruising", cruising, false},
		{"handmade taking-off instance without run length", handmade, true},
	}
	for _, tc := range cases {
		if got := tc.plane.IsOnGround(); got != tc.want {
			t.Errorf("%s: IsOnGround = %v, want %v", tc.name, got, tc.want)
		}
	}
}
