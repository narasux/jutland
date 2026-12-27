package unit

import (
	"math"
	"testing"
)

// TestPlaneSpeedCurveIsStrictlyMonotonic 验证飞机速度折算曲线随现实速度严格递增且锚点正确。
// 场景：从 0.1 到 3000 km/h 取覆盖低速线性段、拐点 100 km/h 与高速幂函数段的递增输入；
// 旧实现飞机比同物理速度战舰慢 4.86 倍，若新曲线某段掉头，现实更快的飞机又会折算得更慢。
// 预期：相邻输出严格递增，100/124/224/462/661/900/2500 km/h 与文档参考值误差小于 0.0005 格/拍；
// 0、负数、NaN、Inf 一律返回 0。
// 覆盖：表驱动覆盖线性段、拐点两侧、典型战机与极速虚构机，并断言非法输入返回 0。
func TestPlaneSpeedCurveIsStrictlyMonotonic(t *testing.T) {
	inputs := []float64{
		0.1, 1, 10, 55.6, 92.6, 100, 100.1, 124, 217, 224, 300, 382, 462,
		533, 605, 661, 755, 900, 1000, 1300, 1850, 2500, 3000,
	}
	prev := 0.0
	for _, kmh := range inputs {
		got := PlaneSpeedKMHToInternal(kmh)
		if got <= prev {
			t.Fatalf("PlaneSpeedKMHToInternal(%v) = %v, must be greater than previous %v", kmh, got, prev)
		}
		prev = got
	}
	want := map[float64]float64{
		100:  0.0450,
		124:  0.0490,
		224:  0.0621,
		462:  0.0830,
		661:  0.0958,
		900:  0.1084,
		2500: 0.1631,
	}
	for kmh, expected := range want {
		if got := PlaneSpeedKMHToInternal(kmh); math.Abs(got-expected) > 5e-4 {
			t.Fatalf("PlaneSpeedKMHToInternal(%v) = %.4f, want about %.4f", kmh, got, expected)
		}
	}
	for _, kmh := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if got := PlaneSpeedKMHToInternal(kmh); got != 0 {
			t.Fatalf("PlaneSpeedKMHToInternal(%v) = %v, want 0", kmh, got)
		}
	}
}

// TestPlaneSpeedCurveMatchesShipLinearBelowKnee 验证 100 km/h 及以下飞机与战舰使用同一线性折算。
// 场景：5/11/21/30/36/45/50 节分别换算成 km/h 后调用飞机曲线；战舰仍按 节 / ShipSpeedScale 折算。
// 预期：两者差值小于 1e-12，说明低速段是同一条曲线；50 节战舰 0.0417 格/拍严格小于最慢配置飞机
// 124 km/h 的 0.0490 格/拍，现实速度排序不再颠倒。
// 覆盖：逐一比较七个节数在两条折算路径上的输出，并断言最慢飞机仍快于 50 节战舰。
func TestPlaneSpeedCurveMatchesShipLinearBelowKnee(t *testing.T) {
	for _, knots := range []float64{5, 11, 21, 30, 36, 45, 50} {
		planeSide := PlaneSpeedKMHToInternal(knots * knotsToKMH)
		shipSide := knots / ShipSpeedScale
		if math.Abs(planeSide-shipSide) > 1e-12 {
			t.Fatalf("%v kn: plane curve = %v, ship linear = %v, want equal", knots, planeSide, shipSide)
		}
	}
	if slowestPlane, fastestShip := PlaneSpeedKMHToInternal(124), 50.0/ShipSpeedScale; slowestPlane <= fastestShip {
		t.Fatalf("slowest plane %v must be faster than 50 kn ship %v", slowestPlane, fastestShip)
	}
}

// TestPlaneSpeedCurveRoundTrips 验证内部速度能准确还原配置的 km/h，供图鉴与战力评估使用。
// 场景：1 到 2500 km/h 的配置速度先折算为内部速度再还原，覆盖线性段与幂函数段。
// 预期：往返误差不超过原值的 1e-9 相对误差；内部速度 0、负数、NaN、Inf 还原为 0。
// 覆盖：表驱动低速、拐点、典型战机与极速虚构机，以及非法内部速度的零值分支。
func TestPlaneSpeedCurveRoundTrips(t *testing.T) {
	for _, kmh := range []float64{1, 50, 100, 124, 224, 533, 661, 900, 1000, 2500} {
		internal := PlaneSpeedKMHToInternal(kmh)
		got := PlaneSpeedInternalToKMH(internal)
		if math.Abs(got-kmh) > kmh*1e-9 {
			t.Fatalf("round trip %.6f km/h -> %.8f internal -> %.6f km/h", kmh, internal, got)
		}
	}
	for _, internal := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if got := PlaneSpeedInternalToKMH(internal); got != 0 {
			t.Fatalf("PlaneSpeedInternalToKMH(%v) = %v, want 0", internal, got)
		}
	}
}
