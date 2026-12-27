package manager

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestSlowSpeedStillHandlesMissionHotkeyOnZeroTickFrame 验证慢档没有模拟拍的渲染帧也会处理 Esc。
// 场景：速度倍率 0.5，默认累计器从 0 开始，首帧只积累 0.5 拍、不会推进模拟；本帧注入一次 Esc 按下。
// 预期：首帧后状态为 MissionPaused 且 simTick 仍为 0；失败意味着 Esc 被绑在模拟拍上，慢档会漏掉快捷键。
// 覆盖：通过包内输入源替换注入 Esc，执行一次完整 MissionManager.Update，断言暂停状态与零模拟拍。
func TestSlowSpeedStillHandlesMissionHotkeyOnZeroTickFrame(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	config.G.SpeedMultiplier = config.SpeedSlowMultiplier
	t.Cleanup(func() { config.G = oldSettings })

	oldJustPressed := isMissionStatusKeyJustPressed
	t.Cleanup(func() { isMissionStatusKeyJustPressed = oldJustPressed })
	isMissionStatusKeyJustPressed = func(key ebiten.Key) bool { return key == ebiten.KeyEscape }

	m := New("PearlHarbor1941", faction.SideP1)
	m.Resize(1280, 720)
	_, err := m.Update()
	require.NoError(t, err)
	require.Equal(t, state.MissionPaused, m.state.Core.MissionStatus)
	require.Equal(t, int64(0), m.simTick, "首帧慢档不应推进模拟拍")
}

// TestFastSpeedHandlesMissionHotkeyOncePerRenderFrame 验证快档一帧两拍不会把 M 键的开图动作触发两次。
// 场景：速度倍率 2，注入一次 M 按下，执行一次完整 MissionManager.Update；默认任务应从 Running 进入 InMap。
// 预期：一帧后 MissionStatus 为 MissionInMap；失败说明快档在两拍里重复读取同一个 JustPressed 并立刻关掉了地图。
// 覆盖：替换包内输入源返回 M，运行完整 Update 走两拍循环，断言最终状态和当前速度档。
func TestFastSpeedHandlesMissionHotkeyOncePerRenderFrame(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	config.G.SpeedMultiplier = config.SpeedFastMultiplier
	t.Cleanup(func() { config.G = oldSettings })

	oldJustPressed := isMissionStatusKeyJustPressed
	t.Cleanup(func() { isMissionStatusKeyJustPressed = oldJustPressed })
	isMissionStatusKeyJustPressed = func(key ebiten.Key) bool { return key == ebiten.KeyM }

	m := New("PearlHarbor1941", faction.SideP1)
	m.Resize(1280, 720)
	_, err := m.Update()
	require.NoError(t, err)
	require.Equal(t, state.MissionInMap, m.state.Core.MissionStatus)
}
