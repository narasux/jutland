package unit

import "math"

// 飞机速度换算：planes.json5 的 maxSpeed（km/h）折算为运行时内部速度（地图格 / 拍）。
//
// 旧实现把飞机 km/h 统一除以 10800，而战舰按 节/1200 折算（等价于 km/h ÷ 2222.4），
// 导致同一现实速度下飞机只得到战舰的约 1/4.86：224 km/h 的鱼雷机会比 30 节（55.6 km/h）
// 的驱逐舰还慢，现实速度排序被折算颠倒。
//
// 这里改为一条严格递增的单调曲线：
//
//   - 100 km/h（约 54 节）以下保持与战舰一致的线性折算 v / 2222.4；
//   - 100 km/h 以上用凹幂函数 0.045 × (v / 100)^0.4 压缩高速端，避免飞机在地图上
//     快得不可控，同时保证现实速度更快的飞机折算后一定更快。
//
// 典型换算（内部速度，格/拍）：
//
//	100 km/h → 0.0450，124 km/h → 0.0490，224 km/h → 0.0621，382 km/h → 0.0769，
//	462 km/h → 0.0830，533 km/h → 0.0879，661 km/h → 0.0958，900 km/h → 0.1084，
//	2500 km/h → 0.1631。
//
// 舰船仍使用 ship.go 的线性 ShipSpeedScale：现实战舰都低于 100 km/h，与曲线低速段等价；
// waterdrop 等特殊高速单位按需求保留原线性折算结果，不套用高速幂函数。
const (
	// planeSpeedCurveKneeKMH 是线性段与幂函数段的拐点，100 km/h ≈ 54 节，高于所有现实舰船。
	planeSpeedCurveKneeKMH = 100.0
	// planeSpeedCurveExponent 控制高速端压缩力度：越小飞机整体越慢、机种间速度差越扁。
	planeSpeedCurveExponent = 0.4
	// knotsToKMH 是 1 节对应的 km/h。
	knotsToKMH = 1.852
	// planeSpeedCurveBaseInternal 是拐点处的内部速度，等于 100 km/h 按战舰线性折算的结果。
	planeSpeedCurveBaseInternal = planeSpeedCurveKneeKMH / (ShipSpeedScale * knotsToKMH)
)

// PlaneSpeedKMHToInternal 把配置的 km/h 折算为运行时内部速度（地图格 / 拍）。
// 非正数、NaN、Inf 返回 0。
func PlaneSpeedKMHToInternal(kmh float64) float64 {
	if kmh <= 0 || math.IsNaN(kmh) || math.IsInf(kmh, 0) {
		return 0
	}
	if kmh <= planeSpeedCurveKneeKMH {
		return kmh / (ShipSpeedScale * knotsToKMH)
	}
	return planeSpeedCurveBaseInternal *
		math.Pow(kmh/planeSpeedCurveKneeKMH, planeSpeedCurveExponent)
}

// PlaneSpeedInternalToKMH 把运行时内部速度还原成配置的 km/h。
// 图鉴、战力评估等展示换算使用，是 PlaneSpeedKMHToInternal 的严格反函数。
// 非正数、NaN、Inf 返回 0。
func PlaneSpeedInternalToKMH(internal float64) float64 {
	if internal <= 0 || math.IsNaN(internal) || math.IsInf(internal, 0) {
		return 0
	}
	if internal <= planeSpeedCurveBaseInternal {
		return internal * (ShipSpeedScale * knotsToKMH)
	}
	return planeSpeedCurveKneeKMH *
		math.Pow(internal/planeSpeedCurveBaseInternal, 1/planeSpeedCurveExponent)
}
