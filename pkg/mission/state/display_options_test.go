package state

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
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

// TestSyncDisplayOptionsTogglesFogOfWar 验证对局内切换迷雾设置会立即生效。
// 场景：任务开局迷雾开启且两张视野图已分配，玩家从设置页关闭迷雾；随后又重新开启。
// 旧实现只在开局拷贝 Core.FogOfWar，关闭设置后视野图与迷雾仍按旧状态运行。
// 预期：关闭后 Core.FogOfWar 为 false 且 Visions 释放为 nil；重新开启后按地图宽高
// 重建双方视野图；失败意味着对局内开关迷雾不生效或重建出错误尺寸。
// 覆盖：构造带 4×3 地图配置、已开迷雾的 MissionState，两次写入 config.G 并调用
// SyncDisplayOptions，断言 FogOfWar、Visions 的 nil/数量与宽高；t.Cleanup 恢复 config.G。
func TestSyncDisplayOptionsTogglesFogOfWar(t *testing.T) {
	prev := config.G
	t.Cleanup(func() { config.G = prev })

	config.G = &config.GameSettings{EnableFogOfWar: true}
	ms := &MissionState{
		Core: MissionCoreState{
			FogOfWar:  true,
			MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{Width: 4, Height: 3}},
		},
	}
	ms.allocateVisions(4, 3)
	if len(ms.Player.Visions) != 2 {
		t.Fatalf("setup: expected 2 vision maps, got %d", len(ms.Player.Visions))
	}

	config.G.EnableFogOfWar = false
	ms.SyncDisplayOptions()
	if ms.Core.FogOfWar {
		t.Fatal("fog should turn off after saving the setting")
	}
	if ms.Player.Visions != nil {
		t.Fatal("vision maps should be released when fog turns off")
	}

	config.G.EnableFogOfWar = true
	ms.SyncDisplayOptions()
	if !ms.Core.FogOfWar {
		t.Fatal("fog should turn back on after saving the setting")
	}
	if len(ms.Player.Visions) != 2 {
		t.Fatalf("expected both vision maps after re-enabling fog, got %d", len(ms.Player.Visions))
	}
	for _, vision := range ms.Player.Visions {
		if vision.Width != 4 || vision.Height != 3 {
			t.Fatalf("rebuilt vision size = %dx%d, want 4x3", vision.Width, vision.Height)
		}
	}
}
