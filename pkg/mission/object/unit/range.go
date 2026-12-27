package unit

import "math"

// 非线性射程换算：武器配置按现实公里填写，折算到地图格数时不再统一除以 2。
// 近距离少缩、远距离重缩，既让近防武器拥有可用的拦截窗口，又避免超远程
// 武器把射程无限铺到整张地图之外。
//
// 曲线取 cells = 5 × (km / 3)^0.7：
//
//	3 km → 5 格，5.5 km → 7.64 格，10 km → 11.61 格，50 km → 35.8 格，
//	180 km → 87.84 格，300 km → 125.6 格，1500 km → 387.5 格。
//
// 所有正数公里共用同一条严格递增曲线，现实射程更长的武器不会得到更短的
// 游戏射程；对舰、对空、反导和对潜射程都走这一套换算。
const (
	rangeCurveBaseKM     = 3.0
	rangeCurveBaseCells  = 5.0
	rangeCurveExponent   = 0.7
	rangeCurveInverseExp = 1.0 / rangeCurveExponent
	// PointDefenseRangeFactor 近防炮平衡系数：在非线性射程换算之后再乘 2/3，
	// 即近防炮游戏内射程整体比同现实射程的普通武器缩短 1/3。
	// 只作用于配置了 pointDefense: true 的近防炮，不改写配置里的现实射程。
	PointDefenseRangeFactor = 2.0 / 3.0
)

// RangeKMToCells 把配置的现实射程（公里）折算为运行时地图格数。
// 非正数（未配置或空发射架）返回 0。
func RangeKMToCells(km float64) float64 {
	if km <= 0 || math.IsNaN(km) || math.IsInf(km, 0) {
		return 0
	}
	return rangeCurveBaseCells * math.Pow(km/rangeCurveBaseKM, rangeCurveExponent)
}

// RangeCellsToKM 把运行时地图格数还原成配置时的现实射程（公里）。
// 用于图鉴、战力评估等展示换算，是 RangeKMToCells 的严格反函数。
func RangeCellsToKM(cells float64) float64 {
	if cells <= 0 || math.IsNaN(cells) || math.IsInf(cells, 0) {
		return 0
	}
	return rangeCurveBaseKM * math.Pow(cells/rangeCurveBaseCells, rangeCurveInverseExp)
}

// airRangeCellsPerKM 是空战层的距离比例尺：1 公里 = 0.25 格（1 格 = 4 公里）。
// 飞机航程按 maxSpeed/10800 的同一套时间压缩飞行；机载武器必须共用这套比例，
// 才能保留“导弹射程小于飞机作战半径”的现实关系。舰载武器的非线性曲线不适用于空射武器。
const airRangeCellsPerKM = 0.25

// AirRangeKMToCells 把空射武器的现实公里折算为地图格数。
// 非正数（未配置）返回 0。空射导弹射程是发射后导弹自己飞的距离，
// 不计入飞机航程，调用方不要把它和飞机作战半径相加。
func AirRangeKMToCells(km float64) float64 {
	if km <= 0 || math.IsNaN(km) || math.IsInf(km, 0) {
		return 0
	}
	return km * airRangeCellsPerKM
}
