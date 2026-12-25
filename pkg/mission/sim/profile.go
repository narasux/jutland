package sim

import (
	"sort"
	"time"
)

// DurationStats 是一组耗时分位统计，单位为毫秒。
type DurationStats struct {
	Count int     `json:"count"`
	P50MS float64 `json:"p50Ms"`
	P95MS float64 `json:"p95Ms"`
	P99MS float64 `json:"p99Ms"`
	MaxMS float64 `json:"maxMs"`
}

// BuildDurationStats 计算耗时样本的 p50/p95/p99/max。
// 分位索引与帧门禁的 BuildFrameReport 保持一致，保证诊断数据可与既有历史对照。
func BuildDurationStats(samples []time.Duration) DurationStats {
	stats := DurationStats{Count: len(samples)}
	if len(samples) == 0 {
		return stats
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	pick := func(q float64) float64 {
		idx := int(float64(len(sorted)-1) * q)
		return float64(sorted[idx].Microseconds()) / 1000
	}
	stats.P50MS, stats.P95MS, stats.P99MS = pick(0.50), pick(0.95), pick(0.99)
	stats.MaxMS = float64(sorted[len(sorted)-1].Microseconds()) / 1000
	return stats
}

// BuildZoomCyclePlan 返回一次缩放巡检的档位序列。
// 从 start 出发，每次只切换相邻档：先缩到最小档，再放大到最大档，最后回到 start。
// levels 必须按升序排列；start 不在 levels 中时返回 nil。
func BuildZoomCyclePlan(start int, levels []int) []int {
	startIdx := -1
	for i, level := range levels {
		if level == start {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return nil
	}

	plan := []int{start}
	for i := startIdx - 1; i >= 0; i-- {
		plan = append(plan, levels[i])
	}
	for i := 1; i < len(levels); i++ {
		plan = append(plan, levels[i])
	}
	for i := len(levels) - 2; i >= startIdx; i-- {
		plan = append(plan, levels[i])
	}
	return plan
}
