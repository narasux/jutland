package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/hacker"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// TestResizeRefreshesTerminalCapacityEvenWhenLayoutMatches 验证布局尺寸未变时 Resize 仍会刷新终端容量。
// 场景：任务布局已等于 1728×1080，但终端按之前的 1600 高度保留了更大的缓冲容量；若 Resize 在尺寸比较后提前返回，
// 终端在实际窗口内仍会溢出。
// 预期：Resize(1728,1080) 后 terminal.ReservedLines 收缩到按 1080 高度计算的值，而不是保持 1600 高度容量。
// 覆盖：构造状态布局已匹配、终端容量按 1600 预热的 MissionManager，调用 Resize 后与独立按 1080 计算的容量比较。
func TestResizeRefreshesTerminalCapacityEvenWhenLayoutMatches(t *testing.T) {
	terminal := &hacker.Terminal{FontSize: 24, LineSpacing: 6}
	terminal.Resize(1600)
	tallCapacity := terminal.ReservedLines

	manager := &MissionManager{
		state: &state.MissionState{
			View: state.MissionViewState{
				Layout: layout.ScreenLayout{Width: 1728, Height: 1080},
			},
		},
		terminal: terminal,
	}
	manager.Resize(1728, 1080)

	want := &hacker.Terminal{FontSize: 24, LineSpacing: 6}
	want.Resize(1080)
	require.Less(t, terminal.ReservedLines, tallCapacity)
	require.Equal(t, want.ReservedLines, terminal.ReservedLines)
}
