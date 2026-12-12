package state

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
)

// TestSyncDisplayOptionsPicksUpChangedSettings 验证从设置页返回时显示类开关会重新同步。
// 场景：任务开局时 GameOpts 里常显战舰状态 / 伤害数字 / 命中特效均为开启，
// 随后玩家在任务内设置页（侧栏齿轮）把三项全部关闭并保存，config.G 已变为 false，
// 而任务状态仍是开局快照；旧实现会让关闭常显后血条与武器图标继续绘制。
// 预期：SyncDisplayOptions 后三项与 config.G 一致变为 false，且不改动缩放等其他字段。
// 覆盖：先按三项开启构造开局快照并附一个非默认 Zoom，再写入关闭的设置后调用一次同步，
// 逐字段断言；t.Cleanup 恢复全局 config.G，避免影响同包其他测试。
func TestSyncDisplayOptionsPicksUpChangedSettings(t *testing.T) {
	prev := config.G
	t.Cleanup(func() { config.G = prev })

	config.G = &config.GameSettings{
		ForceDisplayState:   true,
		DisplayDamageNumber: true,
		DisplayHitEffects:   true,
	}
	ms := &MissionState{}
	ms.UI.GameOpts = GameOptions{
		ForceDisplayState:   true,
		DisplayDamageNumber: true,
		DisplayHitEffects:   true,
		Zoom:                2,
	}

	config.G.ForceDisplayState = false
	config.G.DisplayDamageNumber = false
	config.G.DisplayHitEffects = false
	ms.SyncDisplayOptions()

	if ms.UI.GameOpts.ForceDisplayState {
		t.Fatal("ForceDisplayState should follow the saved setting")
	}
	if ms.UI.GameOpts.DisplayDamageNumber {
		t.Fatal("DisplayDamageNumber should follow the saved setting")
	}
	if ms.UI.GameOpts.DisplayHitEffects {
		t.Fatal("DisplayHitEffects should follow the saved setting")
	}
	if ms.UI.GameOpts.Zoom != 2 {
		t.Fatalf("Zoom should be preserved, got %d", ms.UI.GameOpts.Zoom)
	}
}
