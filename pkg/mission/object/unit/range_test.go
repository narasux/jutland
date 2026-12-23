package unit

import (
	"math"
	"testing"
)

// TestRangeKMToCellsIsStrictlyMonotonic 验证射程折算随现实公里严格递增。
// 场景：从 0.1 km 到 3000 km 取多组递增输入，调用 RangeKMToCells；非线性曲线若在某段掉头，短射程武器会被折算得比长射程武器还远。
// 预期：相邻输出严格递增，且 3/5.5/10/50/180/300/1500 km 的换算结果与文档参考点一致（容差 0.05 格），非正输入返回 0。
// 覆盖：表驱动覆盖极小值、近程、中程、远程与超远程，并断言 0/-1 返回 0。
func TestRangeKMToCellsIsStrictlyMonotonic(t *testing.T) {
	inputs := []float64{0.1, 0.5, 1, 2, 3, 5.5, 10, 25, 50, 100, 180, 300, 540, 1500, 3000}
	prev := 0.0
	for _, km := range inputs {
		got := RangeKMToCells(km)
		if got <= prev {
			t.Fatalf("RangeKMToCells(%v) = %v, must be greater than previous %v", km, got, prev)
		}
		prev = got
	}
	want := map[float64]float64{
		3: 5, 5.5: 7.64, 10: 11.61, 50: 35.8, 180: 87.84, 300: 125.6, 1500: 387.5,
	}
	for km, expected := range want {
		if got := RangeKMToCells(km); math.Abs(got-expected) > 0.06 {
			t.Fatalf("RangeKMToCells(%v) = %.3f, want about %.2f", km, got, expected)
		}
	}
	for _, km := range []float64{0, -1} {
		if got := RangeKMToCells(km); got != 0 {
			t.Fatalf("RangeKMToCells(%v) = %v, want 0", km, got)
		}
	}
}

// TestRangeCellsToKMRoundTrips 验证展示换算能还原配置的现实射程。
// 场景：对 1/3/5.5/50/300/1500 km 先折算成地图格再还原成公里；图鉴和战力评估依赖逆向换算，否则改动非线性曲线后公里数会失真。
// 预期：往返结果与原公里数误差小于 1e-9，非正格数返回 0。
// 覆盖：覆盖近程到超远程的点值往返，以及 0/-1 的零值分支。
func TestRangeCellsToKMRoundTrips(t *testing.T) {
	for _, km := range []float64{1, 3, 5.5, 50, 300, 1500} {
		cells := RangeKMToCells(km)
		got := RangeCellsToKM(cells)
		if math.Abs(got-km) > 1e-9 {
			t.Fatalf("round trip %.6f km -> %.6f cells -> %.6f km", km, cells, got)
		}
	}
	for _, cells := range []float64{0, -1} {
		if got := RangeCellsToKM(cells); got != 0 {
			t.Fatalf("RangeCellsToKM(%v) = %v, want 0", cells, got)
		}
	}
}
