package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestConsumeOpenSettingsRequestClearsFlag 验证侧栏设置请求只被消费一次。
// 场景：任务运行中玩家点击右侧战术面板的设置入口，游戏层每帧调用
// ConsumeOpenSettingsRequest；若不清零，下一帧会再次进入设置页。
// 预期：首次返回 true 并把 OpenSettingsRequested 置 false，第二次返回 false；
// 管理器没有任务状态时也不 panic，直接返回 false。
// 覆盖：带请求位的 MissionState 连续调用两次，再以 state 为 nil 的 MissionManager 调用一次。
func TestConsumeOpenSettingsRequestClearsFlag(t *testing.T) {
	ms := &state.MissionState{
		UI: state.MissionUIState{OpenSettingsRequested: true},
	}
	manager := &MissionManager{state: ms}

	if !manager.ConsumeOpenSettingsRequest() {
		t.Fatal("first call should consume the pending settings request")
	}
	if ms.UI.OpenSettingsRequested {
		t.Fatal("settings request flag was not cleared")
	}
	if manager.ConsumeOpenSettingsRequest() {
		t.Fatal("second call should return false after the request is consumed")
	}
	if (&MissionManager{}).ConsumeOpenSettingsRequest() {
		t.Fatal("manager without state should not report a settings request")
	}
}

// TestSyncDisplayOptionsUpdatesPausedMissionState 验证游戏层关闭设置页时能同步到暂停中的任务。
// 场景：侧栏齿轮暂停任务后打开设置页，玩家关闭常显战舰状态并保存，
// 游戏层通过 MissionManager.SyncDisplayOptions 把 config.G 推回任务状态；若不同步，
// 返回战斗后血条与武器图标仍按开局快照绘制。
// 预期：带任务状态的管理器调用后 GameOpts 三项跟随 config.G 变为 false；state 为 nil 时不 panic。
// 覆盖：构造 ForceDisplayState 等三项开启的 MissionState 与关闭的 config.G，调用一次同步后断言三项，
// 再用空 MissionManager 调用一次验证空指针保护；t.Cleanup 恢复全局 config.G。
func TestSyncDisplayOptionsUpdatesPausedMissionState(t *testing.T) {
	prev := config.G
	t.Cleanup(func() { config.G = prev })
	config.G = &config.GameSettings{}

	ms := &state.MissionState{}
	ms.UI.GameOpts = state.GameOptions{
		ForceDisplayState:   true,
		DisplayDamageNumber: true,
		DisplayHitEffects:   true,
	}
	manager := &MissionManager{state: ms}
	manager.SyncDisplayOptions()

	opts := ms.UI.GameOpts
	if opts.ForceDisplayState || opts.DisplayDamageNumber || opts.DisplayHitEffects {
		t.Fatalf("display options were not synced: %+v", opts)
	}
	(&MissionManager{}).SyncDisplayOptions()
}
