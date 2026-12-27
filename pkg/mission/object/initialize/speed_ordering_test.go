package initialize

import (
	"math"
	"testing"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestInitializedSpeedOrderingPreservesReality 验证初始化后的飞机内部速度全部快于常规舰船，且 waterdrop 保持原值。
// 场景：读取初始化完成后的 ShipMap 与 PlaneMap；常规舰船取除 waterdrop 外内部速度上限（50 节），
// 飞机取内部速度下限（124 km/h 的 FF33E）；旧折算下会有大量飞机慢于 30 节以上战舰。
// 预期：最慢飞机内部速度严格大于最快非 waterdrop 舰船；waterdrop 仍等于 1000 节按 ShipSpeedScale 线性折算的旧值。
// 覆盖：遍历全部运行时舰船与飞机取极值，并单独断言特殊高速作弊单位 waterdrop 的回归不变量。
func TestInitializedSpeedOrderingPreservesReality(t *testing.T) {
	fastestShip, fastestShipName := 0.0, ""
	for name, ship := range objUnit.ShipMap {
		if name == "waterdrop" {
			continue
		}
		if ship.MaxSpeed > fastestShip {
			fastestShip, fastestShipName = ship.MaxSpeed, name
		}
	}
	slowestPlane, slowestPlaneName := math.Inf(1), ""
	for name, plane := range objUnit.PlaneMap {
		if plane.MaxSpeed < slowestPlane {
			slowestPlane, slowestPlaneName = plane.MaxSpeed, name
		}
	}
	if fastestShip <= 0 || math.IsInf(slowestPlane, 1) {
		t.Fatalf("speed maps not initialized: fastestShip=%v slowestPlane=%v", fastestShip, slowestPlane)
	}
	if slowestPlane <= fastestShip {
		t.Fatalf(
			"slowest plane %s (%v) must be faster than fastest ship %s (%v)",
			slowestPlaneName, slowestPlane, fastestShipName, fastestShip,
		)
	}

	waterdrop := objUnit.ShipMap["waterdrop"]
	if waterdrop == nil {
		t.Fatal("waterdrop missing from ShipMap")
	}
	wantWaterdrop := 1000.0 / objUnit.ShipSpeedScale
	if math.Abs(waterdrop.MaxSpeed-wantWaterdrop) > 1e-12 {
		t.Fatalf("waterdrop internal speed = %v, want old linear value %v", waterdrop.MaxSpeed, wantWaterdrop)
	}
}
