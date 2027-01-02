package unit

import (
	"testing"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestTakeoffVisualScaleStaysLowUntilLiftoff 验证弹射与普通甲板滑跑在离舰前都保持低空贴图倍率。
// 场景：493m 航母、相同 F-35C 级速度与滑跑距离，分别用 catapult=true 与 false 从静止起飞；
// 每帧 UpdateTakeoff 检查 IsOnGround 与 VisualScaleMultiplier。
// 预期：所有 IsOnGround 为 true 的拍缩放都等于 planeLowAltitudeVisualScale；离舰后缩放单调不减，
// 进入巡航时恢复到 1；离舰点到巡航点的距离保持 takeoffClimbLength 个基准舰长，不因滑跑段冻结缩放而缩短。
// 旧实现按整段起飞进度缩放，飞机仍在 IsOnGround 的滑跑段内就已经放大，必须被此测试拦住。
// 覆盖：表驱动弹射/普通两种起飞，统计离舰前后的帧数，逐拍断言甲板倍率、离舰后不减、爬升段总长与最终巡航倍率。
func TestTakeoffVisualScaleStaysLowUntilLiftoff(t *testing.T) {
	useDefaultSettings(t)
	ship := &BattleShip{
		Length: 493, Width: 54,
		CurPos: objPos.NewR(50, 50), CurRotation: 0,
	}
	point := TakeoffPoint{Forward: 0.31, Lateral: 0, RunLength: 0.35}
	maxSpeed := 1960.0 / 5400
	cfg := &mapcfg.MapCfg{Width: 200, Height: 200}

	cases := []struct {
		name     string
		catapult bool
	}{
		{name: "catapult", catapult: true},
		{name: "runway", catapult: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plane := &Plane{
				MaxSpeed: maxSpeed, Acceleration: 0.01, RotateSpeed: 20,
				CurHP: 100, RemainRange: 1000,
			}
			startPoint := point
			startPoint.Catapult = tc.catapult
			plane.StartTakeoff(ship, startPoint)
			requireClose(t, plane.VisualScaleMultiplier(), planeLowAltitudeVisualScale)
			requireClose(
				t,
				plane.Takeoff.totalLength-plane.Takeoff.runLength,
				phaseUnitInMapBlocks(ship)*takeoffClimbLength,
			)

			groundFrames, airFrames := 0, 0
			previousScale := plane.VisualScaleMultiplier()
			for frames := 1; frames <= 200 && plane.Flight.Phase != PlaneFlightPhaseCruising; frames++ {
				plane.UpdateTakeoff(cfg, ship)
				scale := plane.VisualScaleMultiplier()
				if plane.IsOnGround() {
					groundFrames++
					requireClose(t, scale, planeLowAltitudeVisualScale)
				} else {
					airFrames++
				}
				if scale+1e-9 < previousScale {
					t.Fatalf("takeoff scale decreased at frame %d: %v -> %v",
						frames, previousScale, scale)
				}
				previousScale = scale
			}
			if groundFrames == 0 || airFrames == 0 {
				t.Fatalf("groundFrames=%d airFrames=%d, want both > 0", groundFrames, airFrames)
			}
			if plane.Flight.Phase != PlaneFlightPhaseCruising {
				t.Fatal("takeoff did not reach cruising phase")
			}
			requireClose(t, plane.VisualScaleMultiplier(), 1)
		})
	}
}
