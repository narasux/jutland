package game

import "testing"

// TestOpenGameSettingRecordsReturnMode 验证从任务内打开设置会记住返回战斗。
// 场景：玩家在任务运行中点击右侧战术面板设置入口，游戏层以 GameModeMissionRunning
// 调用 openGameSetting；若返回模式丢失，关闭设置页会退回主菜单而不是当前战斗。
// 预期：mode 变为 GameModeGameSetting，settingReturnMode 记录 MissionRunning；
// 再从主菜单入口调用时返回模式被覆盖为 MenuSelect。
// 覆盖：用未初始化 settingUI 的 Game 调 openGameSetting 两次，断言 mode 与 settingReturnMode。
func TestOpenGameSettingRecordsReturnMode(t *testing.T) {
	g := &Game{}
	g.openGameSetting(GameModeMissionRunning)
	if g.mode != GameModeGameSetting {
		t.Fatalf("mode = %v, want GameModeGameSetting", g.mode)
	}
	if g.settingReturnMode != GameModeMissionRunning {
		t.Fatalf("return mode = %v, want GameModeMissionRunning", g.settingReturnMode)
	}

	g.openGameSetting(GameModeMenuSelect)
	if g.settingReturnMode != GameModeMenuSelect {
		t.Fatalf("return mode = %v, want GameModeMenuSelect", g.settingReturnMode)
	}
}
