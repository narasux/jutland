package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
)

// TestConsumeSimulationTicksFixedStepBudget 验证速度档只改变每帧推进的模拟拍数，预算会跨帧保留小数余量。
// 场景：分别把 SpeedMultiplier 设为 0.5、1、2，连续调用 consumeSimulationTicks 观察每帧结果；
// 慢档 0.5 拍需要两帧攒成一拍，标准档每帧一拍，快档每帧两拍。
// 预期：慢档序列为 0/1/0/1，标准档恒为 1，快档恒为 2；切档后余量不会被清空或重复计数。
// 覆盖：表驱动三个档位各 4 次调用，断言每帧拍数与累计拍数；测试结束恢复 config.G。
func TestConsumeSimulationTicksFixedStepBudget(t *testing.T) {
	oldSettings := config.G
	t.Cleanup(func() { config.G = oldSettings })
	config.G = config.NewDefaultGameSettings()

	cases := []struct {
		name       string
		multiplier float64
		perFrame   []int
		totalTicks int
	}{
		{name: "slow", multiplier: config.SpeedSlowMultiplier, perFrame: []int{0, 1, 0, 1}, totalTicks: 2},
		{name: "standard", multiplier: config.SpeedStandardMultiplier, perFrame: []int{1, 1, 1, 1}, totalTicks: 4},
		{name: "fast", multiplier: config.SpeedFastMultiplier, perFrame: []int{2, 2, 2, 2}, totalTicks: 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config.G.SpeedMultiplier = tc.multiplier
			m := &MissionManager{}
			total := 0
			for frame, want := range tc.perFrame {
				got := m.consumeSimulationTicks()
				total += got
				require.Equal(t, want, got, "frame %d", frame)
			}
			require.Equal(t, tc.totalTicks, total)
			require.Less(t, m.simAccumulator, 1.0, "unspent fraction must stay below one tick")
		})
	}
}

// TestConsumeSimulationTicksCarriesFractionAcrossSpeedChange 验证局内切换速度时小数预算按比例继续累计，不丢拍也不额外补拍。
// 场景：慢档先累计 1 帧（0.5 预算），随后切到快档再累计 1 帧；预期总预算 2.5 拍，本帧推进 2 拍并留 0.5 拍。
// 预期：第一次返回 0、第二次返回 2，余量 0.5；第三次在快档返回 2（累计 4.5 后留 0.5），不会吞掉第一次的余量。
// 覆盖：直接调用 consumeSimulationTicks，切换 config.G.SpeedMultiplier 后断言返回值和 simAccumulator。
func TestConsumeSimulationTicksCarriesFractionAcrossSpeedChange(t *testing.T) {
	oldSettings := config.G
	t.Cleanup(func() { config.G = oldSettings })
	config.G = config.NewDefaultGameSettings()

	m := &MissionManager{}
	config.G.SpeedMultiplier = config.SpeedSlowMultiplier
	require.Equal(t, 0, m.consumeSimulationTicks())
	config.G.SpeedMultiplier = config.SpeedFastMultiplier
	require.Equal(t, 2, m.consumeSimulationTicks())
	require.InDelta(t, 0.5, m.simAccumulator, 1e-9)
	require.Equal(t, 2, m.consumeSimulationTicks())
	require.InDelta(t, 0.5, m.simAccumulator, 1e-9)
}
