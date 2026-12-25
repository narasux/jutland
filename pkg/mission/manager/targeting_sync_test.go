package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestSyncTargetingBuildsInline 验证同步规划在当前 tick 完成，不启动后台 goroutine。
// 场景：headless 同 seed 复现要求 plan 的 ComputedTick/Revision 固定，后台 goroutine 的完成时机不能参与结果。
// 预期：SetSyncTargeting(true) 后 updateTargetPlanning 立即写入 Revision=simTick、Busy=false、Dirty=false。
// 覆盖：最小 MissionState + simTick=100，markTargetingDirty 后调用 updateTargetPlanning，断言 plan 字段与标志。
func TestSyncTargetingBuildsInline(t *testing.T) {
	m := &MissionManager{state: &state.MissionState{}}
	m.simTick = 100
	m.SetSyncTargeting(true)
	m.markTargetingDirty()

	m.updateTargetPlanning()

	require.False(t, m.targetingBusy)
	require.False(t, m.targetingDirty)
	require.Equal(t, int64(100), m.targetingPlan.Revision)
	require.Equal(t, int64(100), m.targetingPlan.ComputedTick)
	require.Greater(t, m.targetingPlan.ExpiresTick, m.targetingPlan.ComputedTick)
}

// TestNewGameManagerEnablesSyncTargeting 验证正式游戏构造的管理器默认同步生成目标计划。
// 场景：New("PearlHarbor1941", faction.SideP1) 创建真实游戏管理器；旧实现默认 syncTargeting=false，
// 计划会在线程池中计算，快档下计划可用的游戏时间会随线程调度漂移。
// 预期：标脏后调用 updateTargetPlanning 立即生成计划，targetingBusy=false、targetingDirty=false、
// Revision/ComputedTick 等于当前 simTick；失败说明正式游戏仍会等待后台 goroutine。
// 覆盖：真实任务构造 + simTick=100 + markTargetingDirty + 单次 updateTargetPlanning，断言状态与计划拍号。
func TestNewGameManagerEnablesSyncTargeting(t *testing.T) {
	manager := New("PearlHarbor1941", faction.SideP1)
	manager.simTick = 100
	manager.markTargetingDirty()

	manager.updateTargetPlanning()

	require.True(t, manager.syncTargeting)
	require.False(t, manager.targetingBusy)
	require.False(t, manager.targetingDirty)
	require.Equal(t, int64(100), manager.targetingPlan.Revision)
	require.Equal(t, int64(100), manager.targetingPlan.ComputedTick)
}
