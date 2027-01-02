package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestDebugTabOnlyAvailableInMission 验证调试页签只在局内设置出现，并随绑定同步开关初值。
// 场景：主菜单打开设置时未绑定任务；从对局侧栏打开时绑定 MissionState，之后再次打开全局设置会解除绑定。
// 预期：未绑定只有游戏/视听两页且 localDebug 为零值；绑定后追加 debug 页并把任务 DebugFlags 拷到本地；
// 传入 nil 后恢复两页并清空本地调试开关。
// 覆盖：对同一个 UI 依次调用 availableTabs 与 SetDebugState(nil/任务状态/nil)，断言页签顺序和 localDebug。
func TestDebugTabOnlyAvailableInMission(t *testing.T) {
	ui := &UI{}
	require.Equal(t, []settingsTab{tabGame, tabAV}, ui.availableTabs())
	require.Equal(t, state.DebugFlags{}, ui.localDebug)

	flags := state.DebugFlags{DamageColorByTeam: true, ShowPlaneHP: true, CompactPauseHint: true}
	ms := &state.MissionState{UI: state.MissionUIState{DebugFlags: flags}}
	ui.SetDebugState(ms)
	require.Equal(t, []settingsTab{tabGame, tabAV, tabDebug}, ui.availableTabs())
	require.Equal(t, flags, ui.localDebug)

	ui.SetDebugState(nil)
	require.Equal(t, []settingsTab{tabGame, tabAV}, ui.availableTabs())
	require.Equal(t, state.DebugFlags{}, ui.localDebug)
}

// TestDebugSwitchesApplyOnlyWhenSaved 验证调试开关只随保存写入当前任务，取消重置会丢弃未保存改动。
// 场景：对局已有 DamageColorByTeam=true；玩家在调试页点全部开启后取消，再只打开命中框与机场跑道并保存。
// 预期：enableAll 后本地五项全真但任务未变；loadFromSettings（设置页 Reset 所走路径）把本地恢复为任务原值；
// 保存后任务标志等于目标值，config.G 仍等于默认设置，说明调试项没有写入全局配置。
// 覆盖：SetDebugState 读取初值、enableAllDebugFlags 置全真、loadFromSettings 丢弃改动、save 写入任务并返回关闭状态。
func TestDebugSwitchesApplyOnlyWhenSaved(t *testing.T) {
	previousDir, previousSettings := config.ConfigBaseDir, config.G
	previousBGM, previousEffects := audio.BGMVolume(), audio.EffectsVolume()
	config.ConfigBaseDir = t.TempDir()
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() {
		config.ConfigBaseDir, config.G = previousDir, previousSettings
		audio.SetBGMVolume(previousBGM)
		audio.SetEffectsVolume(previousEffects)
	})

	initial := state.DebugFlags{DamageColorByTeam: true}
	ms := &state.MissionState{UI: state.MissionUIState{DebugFlags: initial}}
	ui := &UI{}
	ui.loadFromSettings(config.G)
	ui.SetDebugState(ms)
	require.Equal(t, initial, ui.localDebug)

	ui.enableAllDebugFlags()
	require.Equal(t, state.DebugFlags{
		DamageColorByTeam:    true,
		ShowCursorPosObjInfo: true,
		ShowPlaneHP:          true,
		ShowHitBoxes:         true,
		ShowAirfieldRunway:   true,
		CompactPauseHint:     true,
	}, ui.localDebug)
	require.Equal(t, initial, ms.UI.DebugFlags, "unsaved switches must not touch the mission")

	ui.loadFromSettings(config.G)
	require.Equal(t, initial, ui.localDebug, "reset should discard unsaved debug switches")
	require.Equal(t, initial, ms.UI.DebugFlags)

	target := state.DebugFlags{ShowHitBoxes: true, ShowAirfieldRunway: true}
	ui.localDebug = target
	require.Equal(t, initial, ms.UI.DebugFlags, "editing switches before save must leave the mission unchanged")
	ui.save()

	require.True(t, ui.backPressed)
	require.Equal(t, target, ms.UI.DebugFlags)
	require.Equal(t, config.NewDefaultGameSettings(), config.G)
}

// TestDumpMissionStateWritesJSONSnapshot 验证导出按钮复用的逻辑会在 debug 目录写入可解析的任务状态 JSON。
// 场景：玩家在对局调试页点击导出任务状态；Config.BaseDir 指向临时目录，MissionState 带任务名与玩家资金。
// 预期：文件落在 <BaseDir>/debug/mission-state-*.json，可解析出 Core.Mission 与 Player.CurFunds；nil 状态返回错误。
// 覆盖：调用 dumpMissionState 后用 os.ReadFile 读取快照、json.Unmarshal 检查字段，并单独断言 nil 输入报错。
func TestDumpMissionStateWritesJSONSnapshot(t *testing.T) {
	previousBase := config.BaseDir
	config.BaseDir = t.TempDir()
	t.Cleanup(func() { config.BaseDir = previousBase })

	ms := &state.MissionState{
		Core:   state.MissionCoreState{Mission: "test-mission"},
		Player: state.MissionPlayerState{CurFunds: 4321},
	}
	path, err := dumpMissionState(ms)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(config.BaseDir, "debug"), filepath.Dir(path))
	require.True(t, strings.HasPrefix(filepath.Base(path), "mission-state-"))
	require.True(t, strings.HasSuffix(path, ".json"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var got struct {
		Core struct {
			Mission string
		}
		Player struct {
			CurFunds int64
		}
	}
	require.NoError(t, json.Unmarshal(data, &got))
	require.Equal(t, "test-mission", got.Core.Mission)
	require.Equal(t, int64(4321), got.Player.CurFunds)

	_, err = dumpMissionState(nil)
	require.Error(t, err)
}
