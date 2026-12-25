package sim

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestBuildDurationStatsPercentiles 验证时长统计的样本数、分位数与最大值。
// 场景：1..100ms 递增样本和空输入；诊断报告的 Update/Draw/配对帧 CPU 都依赖这套统计。
// 预期：100 个样本时 count=100、p50=50、p95=95、p99=99、max=100；空输入 count=0 且各项为 0。
// 覆盖：构造 100 个递增 time.Duration，调用 BuildDurationStats 后逐项断言，再断言空切片。
func TestBuildDurationStatsPercentiles(t *testing.T) {
	samples := make([]time.Duration, 100)
	for i := range samples {
		samples[i] = time.Duration(i+1) * time.Millisecond
	}
	stats := BuildDurationStats(samples)
	require.Equal(t, 100, stats.Count)
	require.InDelta(t, 50, stats.P50MS, 0.001)
	require.InDelta(t, 95, stats.P95MS, 0.001)
	require.InDelta(t, 99, stats.P99MS, 0.001)
	require.InDelta(t, 100, stats.MaxMS, 0.001)

	empty := BuildDurationStats(nil)
	require.Equal(t, 0, empty.Count)
	require.Zero(t, empty.P50MS)
	require.Zero(t, empty.P99MS)
	require.Zero(t, empty.MaxMS)
}

// TestBuildZoomCyclePlanStepsOneLevelAtATime 验证缩放巡检计划只走相邻档并最终回到起点。
// 场景：可用档位 1/2/4/8/16，分别从最小档、默认档、最大档出发；直接跨档会与真实滚轮操作不符。
// 预期：每个相邻档位在 levels 中的下标差绝对值为 1，首尾等于起点，且同时覆盖最小和最大档。
// 覆盖：表驱动 start=1/4/16 断言完整序列与相邻步进，再用不在档位表里的 3 验证返回 nil。
func TestBuildZoomCyclePlanStepsOneLevelAtATime(t *testing.T) {
	levels := []int{1, 2, 4, 8, 16}
	cases := []struct {
		name  string
		start int
		want  []int
	}{
		{name: "min", start: 1, want: []int{1, 2, 4, 8, 16, 8, 4, 2, 1}},
		{name: "default", start: 4, want: []int{4, 2, 1, 2, 4, 8, 16, 8, 4}},
		{name: "max", start: 16, want: []int{16, 8, 4, 2, 1, 2, 4, 8, 16}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := BuildZoomCyclePlan(tc.start, levels)
			require.Equal(t, tc.want, plan)
			require.Equal(t, tc.start, plan[0])
			require.Equal(t, tc.start, plan[len(plan)-1])
			for i := 1; i < len(plan); i++ {
				prev, cur := indexOf(levels, plan[i-1]), indexOf(levels, plan[i])
				require.Equalf(t, 1, absInt(cur-prev), "step %d (%d -> %d) must be adjacent", i, plan[i-1], plan[i])
			}
			require.Contains(t, plan, levels[0])
			require.Contains(t, plan, levels[len(levels)-1])
		})
	}
	require.Nil(t, BuildZoomCyclePlan(3, levels))
}

func indexOf(levels []int, value int) int {
	for i, level := range levels {
		if level == value {
			return i
		}
	}
	return -1
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
