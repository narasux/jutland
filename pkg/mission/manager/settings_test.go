package manager

import (
	"testing"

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
