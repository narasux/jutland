package game

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/manager"
	"github.com/narasux/jutland/pkg/mission/metadata"
)

// TestSelectMissionCategoryStartsAtFirstMission 验证切换任务分类后落到该分类第一关。
// 场景：当前 classic 的最后一关 Samar1944，依次切到 tutorial、test，再切回 classic。
// 预期：返回 true 且分别选中 TutorialBasicControls、TestHelicopterASW、PearlHarbor1941；失败意味着分类与关卡不同步。
// 覆盖：Game 初始 classic/Samar1944，三次 selectMissionCategory 后断言分类与首关。
func TestSelectMissionCategoryStartsAtFirstMission(t *testing.T) {
	previousDir, previousSettings := config.ConfigBaseDir, config.G
	t.Cleanup(func() { config.ConfigBaseDir, config.G = previousDir, previousSettings })
	config.ConfigBaseDir = t.TempDir()
	config.G = config.NewDefaultGameSettings()

	g := &Game{
		curMissionCategory: metadata.MissionCategoryClassic,
		curMission:         "Samar1944",
	}

	require.True(t, g.selectMissionCategory(metadata.MissionCategoryTutorial))
	require.Equal(t, metadata.MissionCategoryTutorial, g.curMissionCategory)
	require.Equal(t, "TutorialBasicControls", g.curMission)

	g.curMission = "TutorialFormation"
	require.True(t, g.selectMissionCategory(metadata.MissionCategoryTest))
	require.Equal(t, metadata.MissionCategoryTest, g.curMissionCategory)
	require.Equal(t, "TestHelicopterASW", g.curMission)

	g.curMission = "TestAntiAircraft"
	require.True(t, g.selectMissionCategory(metadata.MissionCategoryClassic))
	require.Equal(t, metadata.MissionCategoryClassic, g.curMissionCategory)
	require.Equal(t, "PearlHarbor1941", g.curMission)
}

// TestNextMissionCategoryCycles 验证经典/教学/测试三分类按方向循环且不越界。
// 场景：关卡选择页有 classic、tutorial、test 三个非空分类，Tab 与 Shift+Tab 都要工作。
// 预期：正向 classic→tutorial→test→classic，反向 classic→test；失败意味着某个方向会停在原分类。
// 覆盖：调用 nextMissionCategory 四次，断言三个正向结果和一个反向结果。
func TestNextMissionCategoryCycles(t *testing.T) {
	require.Equal(t, metadata.MissionCategoryTutorial, nextMissionCategory(metadata.MissionCategoryClassic, 1))
	require.Equal(t, metadata.MissionCategoryTest, nextMissionCategory(metadata.MissionCategoryTutorial, 1))
	require.Equal(t, metadata.MissionCategoryClassic, nextMissionCategory(metadata.MissionCategoryTest, 1))
	require.Equal(t, metadata.MissionCategoryTest, nextMissionCategory(metadata.MissionCategoryClassic, -1))
}

// TestCycleMissionWrapsWithinGivenCategory 验证 cycleMission 在分类内首尾循环而不越界。
// 场景：classic 10 关、test 18 关、tutorial 6 关；各取首尾用 ±1 偏移检查回绕。
// 预期：classic 得 PearlHarbor1941/Samar1944，tutorial 得 TutorialFormation/TutorialBasicControls，test 得 MidwayFourCornersTest/TestHelicopterASW。
// 覆盖：分别取三类 AvailableMissions，调用 cycleMission 六次并断言结果。
func TestCycleMissionWrapsWithinGivenCategory(t *testing.T) {
	classic := metadata.AvailableMissions(metadata.MissionCategoryClassic)
	tests := metadata.AvailableMissions(metadata.MissionCategoryTest)
	tutorials := metadata.AvailableMissions(metadata.MissionCategoryTutorial)

	require.Equal(t, "PearlHarbor1941", cycleMission(classic, "Samar1944", 1))
	require.Equal(t, "Samar1944", cycleMission(classic, "PearlHarbor1941", -1))
	require.Equal(t, "TutorialFormation", cycleMission(tutorials, "TutorialBasicControls", 1))
	require.Equal(t, "TutorialBasicControls", cycleMission(tutorials, "TutorialFormation", -1))
	require.Equal(t, "MidwayFourCornersTest", cycleMission(tests, "TestAntiAircraft", 1))
	require.Equal(t, "TestHelicopterASW", cycleMission(tests, "TestAll", -1))
}

// TestStartMissionLoadingResetsPreviousMission 验证开始新关卡会丢弃旧管理器并复位加载界面。
// 场景：上一局仍在 MissionRunning，任务管理器和音频播放器均非 nil，三个加载标志均为 true。
// 预期：mode=MissionLoading、missionMgr=nil，Ready/MissionRunningDrawn/LoadedAudioPlayed 全为 false。
// 覆盖：构造带 manager/player 与全 true 标志的 Game，调用一次 startMissionLoading 后逐项断言。
func TestStartMissionLoadingResetsPreviousMission(t *testing.T) {
	g := &Game{
		mode:       GameModeMissionRunning,
		missionMgr: &manager.MissionManager{},
		player:     &audio.Player{},
		objStates: &objStates{LoadingInterface: &loadingInterface{
			Ready:               true,
			MissionRunningDrawn: true,
			LoadedAudioPlayed:   true,
		}},
	}

	g.startMissionLoading()

	require.Equal(t, GameMode(GameModeMissionLoading), g.mode)
	require.Nil(t, g.missionMgr)
	require.False(t, g.objStates.LoadingInterface.Ready)
	require.False(t, g.objStates.LoadingInterface.MissionRunningDrawn)
	require.False(t, g.objStates.LoadingInterface.LoadedAudioPlayed)
}

// TestGameLayoutCachesLogicalSizeForMissionBootstrap 验证 Layout 会记录最近一次逻辑屏幕尺寸。
// 场景：打开关卡前 Ebiten 已用 1600×900 调过 Layout；manager.New 默认按显示器尺寸建任务状态，
// 创建后需要用这份缓存尺寸立刻 Resize，否则贴底的教程卡/侧栏把手会先画到屏幕外再跳正。
// 预期：Layout 返回 1600×900 且 screenWidth/screenHeight 同步；再次 Layout(1280×720) 后更新为 1280×720。
// 覆盖：直接对空 Game 调两次 Layout（missionMgr 为 nil），断言返回值与两个缓存字段。
func TestGameLayoutCachesLogicalSizeForMissionBootstrap(t *testing.T) {
	g := &Game{}

	width, height := g.Layout(1600, 900)
	require.Equal(t, 1600, width)
	require.Equal(t, 900, height)
	require.Equal(t, 1600, g.screenWidth)
	require.Equal(t, 900, g.screenHeight)

	width, height = g.Layout(1280, 720)
	require.Equal(t, 1280, width)
	require.Equal(t, 720, height)
	require.Equal(t, 1280, g.screenWidth)
	require.Equal(t, 720, g.screenHeight)
}

// TestCreateMissionManagerUsesActualScreenSize 验证任务管理器创建时立即套用 Layout 逻辑尺寸。
// 场景：显示器尺寸与 Ebiten 实际窗口尺寸不一致（Retina 缩放/全屏切换）时，
// manager.New 默认按显示器建任务状态；若不立刻 Resize，首帧教程卡和侧栏把手会画到屏幕外再跳正。
// 预期：创建后 State().View.Layout 精确等于缓存的 1600×900，而不是显示器尺寸。
// 覆盖：构造带 screenWidth/Height 与 TutorialBasicControls 的 Game，调用 createMissionManager，
// 断言任务状态的布局宽高。
func TestCreateMissionManagerUsesActualScreenSize(t *testing.T) {
	g := &Game{
		curMission:   "TutorialBasicControls",
		screenWidth:  1600,
		screenHeight: 900,
	}

	g.createMissionManager()
	require.NotNil(t, g.missionMgr)
	require.Equal(t, 1600, g.missionMgr.State().View.Layout.Width)
	require.Equal(t, 900, g.missionMgr.State().View.Layout.Height)
}

// TestInitialMissionCategoryUsesSavedChoice 验证启动分类取上次保存的选择。
// 场景：玩家上次停在 test 或 classic，配置里记住该分类；全局设置为 nil（配置尚未加载）时启动不能 panic。
// 预期：G.MissionCategory 为 test/classic/tutorial 时分别返回同名分类；G=nil 时回退 classic。
// 覆盖：临时替换 config.G 后调用 initialMissionCategory 四次，Cleanup 恢复原指针。
func TestInitialMissionCategoryUsesSavedChoice(t *testing.T) {
	previous := config.G
	t.Cleanup(func() { config.G = previous })

	config.G = config.NewDefaultGameSettings()
	require.Equal(t, metadata.MissionCategoryTutorial, initialMissionCategory())

	config.G.MissionCategory = config.MissionCategoryTest
	require.Equal(t, metadata.MissionCategoryTest, initialMissionCategory())

	config.G.MissionCategory = config.MissionCategoryClassic
	require.Equal(t, metadata.MissionCategoryClassic, initialMissionCategory())

	config.G = nil
	require.Equal(t, metadata.MissionCategoryClassic, initialMissionCategory())
}

// TestSelectMissionCategoryPersistsChoice 验证玩家切换分类会写回 game_settings.json5。
// 场景：新装配置默认停在教学，玩家用 Tab 或下拉切到 test；重启后应读回 test 而不是回到教学。
// 预期：selectMissionCategory(test) 返回 true，G.MissionCategory=test，磁盘出现 game_settings.json5，
// 重新 Load 后分类仍为 test；失败意味着每次启动都会被拉回教学。
// 覆盖：临时目录替换 ConfigBaseDir，构造停在教学的 Game 切到 test 后断言内存值、文件存在与重新加载结果。
func TestSelectMissionCategoryPersistsChoice(t *testing.T) {
	previousDir, previousSettings := config.ConfigBaseDir, config.G
	t.Cleanup(func() { config.ConfigBaseDir, config.G = previousDir, previousSettings })

	config.ConfigBaseDir = t.TempDir()
	config.G = config.NewDefaultGameSettings()

	g := &Game{curMissionCategory: metadata.MissionCategoryTutorial, curMission: "TutorialBasicControls"}
	require.True(t, g.selectMissionCategory(metadata.MissionCategoryTest))
	require.Equal(t, config.MissionCategoryTest, config.G.MissionCategory)
	_, err := os.Stat(filepath.Join(config.ConfigBaseDir, "game_settings.json5"))
	require.NoError(t, err)

	config.G = nil
	config.LoadGameSettings()
	require.Equal(t, config.MissionCategoryTest, config.G.MissionCategory)
}
