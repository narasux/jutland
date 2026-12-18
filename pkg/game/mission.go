package game

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/manager"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/state"
	audioRes "github.com/narasux/jutland/pkg/resources/audio"
)

// 任务选择
func (g *Game) handleMissionSelect() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		direction := 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			direction = -1
		}
		g.objStates.MissionSelectCategoryOpen = false
		g.selectMissionCategory(nextMissionCategory(g.curMissionCategory, direction))
		return nil
	}

	ui := g.objStates.MissionSelectUI
	if ui != nil && isMouseButtonLeftJustPressed() {
		// 分类下拉展开时优先处理菜单项；点击菜单外只关闭菜单，避免误触主操作。
		if g.objStates.MissionSelectCategoryOpen {
			for idx, item := range ui.CategoryItems {
				if isHoverArea(item) {
					g.selectMissionCategoryFromMenu(missionCategoryOrder[idx])
					return nil
				}
			}
			g.objStates.MissionSelectCategoryOpen = false
			return nil
		}
		if isHoverArea(ui.CategoryButton) {
			g.objStates.MissionSelectCategoryOpen = true
			return nil
		}
		if isHoverArea(ui.GenerateButton) {
			g.openAIGenerate()
			return nil
		}
		if isHoverArea(ui.SaveButton) {
			g.saveCurrentAIMission()
			return nil
		}
		if isHoverArea(ui.DeleteButton) {
			g.deleteCurrentAIMission()
			return nil
		}
		if g.curMissionCategory != metadata.MissionCategoryTutorial {
			if isHoverArea(ui.SideP1Button) && g.selectMissionPlayerSide(faction.SideP1) {
				return nil
			}
			if isHoverArea(ui.SideP2Button) && g.selectMissionPlayerSide(faction.SideP2) {
				return nil
			}
		}
	}

	missions := metadata.AvailableMissions(g.curMissionCategory)
	offset := 0

	// 左右方向键选择关卡
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		offset--
	} else if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) ||
		inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		offset++
	}

	// 鼠标滚轮切换
	_, wheelY := ebiten.Wheel()
	if wheelY > 0 {
		offset--
	} else if wheelY < 0 {
		offset++
	}

	// 鼠标点击左右箭头
	if ui != nil {
		if isHoverArea(ui.LeftArrow) && isMouseButtonLeftJustPressed() {
			offset--
		}
		if isHoverArea(ui.RightArrow) && isMouseButtonLeftJustPressed() {
			offset++
		}
	}

	if offset != 0 && g.aiGen != nil {
		g.aiGen.notice = ""
		g.aiGen.confirmDelete = ""
	}
	if offset != 0 {
		g.objStates.MissionSelectCategoryOpen = false
	}
	g.curMission = cycleMission(missions, g.curMission, offset)
	g.normalizeMissionPlayerSide()

	// 确定：Enter 键或点击「开始任务」；分类下拉展开时 Enter 不触发开局。
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		if !g.objStates.MissionSelectCategoryOpen {
			g.startMissionLoading()
		}
	} else if ui != nil && isHoverArea(ui.StartButton) && isMouseButtonLeftJustPressed() {
		g.startMissionLoading()
	} else if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.mode = GameModeMenuSelect
	} else if ui != nil && isHoverArea(ui.BackButton) && isMouseButtonLeftJustPressed() {
		g.mode = GameModeMenuSelect
	}
	return nil
}

var missionCategoryOrder = []metadata.MissionCategory{
	metadata.MissionCategoryClassic,
	metadata.MissionCategoryTutorial,
	metadata.MissionCategoryTest,
	metadata.MissionCategoryAI,
}

// nextMissionCategory 按方向切换到下一个非空任务分类。
func nextMissionCategory(category metadata.MissionCategory, direction int) metadata.MissionCategory {
	if direction == 0 {
		direction = 1
	}
	index := lo.IndexOf(missionCategoryOrder, category)
	if index < 0 {
		index = 0
	}
	count := len(missionCategoryOrder)
	for step := 1; step <= count; step++ {
		candidate := missionCategoryOrder[((index+direction*step)%count+count)%count]
		if len(metadata.AvailableMissions(candidate)) > 0 {
			return candidate
		}
	}
	return category
}

// initialMissionCategory 返回启动时停留的任务分类：优先上次保存的选择，
// 该分类没有可用关卡时退回经典，再退回教学。
func initialMissionCategory() metadata.MissionCategory {
	category := metadata.MissionCategoryClassic
	if config.G != nil && config.G.MissionCategory != "" {
		category = metadata.MissionCategory(config.G.MissionCategory)
	}
	for _, candidate := range []metadata.MissionCategory{
		category,
		metadata.MissionCategoryClassic,
		metadata.MissionCategoryTutorial,
	} {
		if len(metadata.AvailableMissions(candidate)) > 0 {
			return candidate
		}
	}
	return category
}

func cycleMission(missions []string, current string, offset int) string {
	if len(missions) == 0 {
		return current
	}
	index := lo.IndexOf(missions, current)
	if index < 0 {
		index = 0
	}
	index = (index + offset%len(missions) + len(missions)) % len(missions)
	return missions[index]
}

// selectMissionCategoryFromMenu 处理分类下拉的选择：空分类且为 AI 时直接进生成页。
func (g *Game) selectMissionCategoryFromMenu(category metadata.MissionCategory) {
	if g.objStates != nil {
		g.objStates.MissionSelectCategoryOpen = false
	}
	if len(metadata.AvailableMissions(category)) == 0 {
		if category == metadata.MissionCategoryAI {
			g.openAIGenerate()
		}
		return
	}
	g.selectMissionCategory(category)
}

// selectMissionCategory 切换任务分类，并落到该分类的第一关。
func (g *Game) selectMissionCategory(category metadata.MissionCategory) bool {
	if g.objStates != nil {
		g.objStates.MissionSelectCategoryOpen = false
	}
	if category == g.curMissionCategory && g.curMission != "" {
		return false
	}
	missions := metadata.AvailableMissions(category)
	if len(missions) == 0 {
		return false
	}
	g.curMissionCategory = category
	g.curMission = missions[0]
	g.normalizeMissionPlayerSide()
	// 记住分类选择；AI 生成页只是入口，不作为下次启动停留的分类。
	if category != metadata.MissionCategoryAI {
		if err := config.SetMissionCategory(string(category)); err != nil {
			log.Printf("[ERROR] Failed to save mission category: %v", err)
		}
	}
	return true
}

// normalizeMissionPlayerSide 将当前选择修正为任务可用的 P1/P2。
func (g *Game) normalizeMissionPlayerSide() {
	if g.curMission == "" {
		g.curMissionPlayerSide = faction.SideP1
		return
	}
	g.curMissionPlayerSide = metadata.Get(g.curMission).NormalizePlayerSide(g.curMissionPlayerSide)
}

// currentMissionPlayerSide 返回本次进入关卡使用的配置阵营。
func (g *Game) currentMissionPlayerSide() faction.Side {
	g.normalizeMissionPlayerSide()
	return g.curMissionPlayerSide
}

// selectMissionPlayerSide 记录玩家选择的配置阵营。
func (g *Game) selectMissionPlayerSide(side faction.Side) bool {
	if !metadata.Get(g.curMission).HasPlayerSide(side) {
		return false
	}
	g.curMissionPlayerSide = side
	return true
}

// 任务加载
func (g *Game) handleMissionLoading() error {
	g.player.PlayLazy(audioRes.NewMissionsBackground)

	// 确保先展示加载中的界面，再加载地图数据
	if !g.objStates.LoadingInterface.Ready {
		return nil
	}
	if g.missionMgr == nil {
		g.createMissionManager()
	}
	if !g.missionMgr.WarmupMapBlocks() {
		return nil
	}
	g.mode = GameModeMissionRunning
	return nil
}

// createMissionManager 创建任务管理器，并立即把布局同步到 Ebiten 当前逻辑尺寸。
// manager.New 里的任务状态默认按显示器尺寸初始化；若等到下一次 Layout 回调才 Resize，
// 首帧会把贴底的教程卡、侧栏把手画到屏幕外，下一帧再跳正。
func (g *Game) createMissionManager() {
	g.missionMgr = manager.New(g.curMission, g.currentMissionPlayerSide())
	if g.screenWidth > 0 && g.screenHeight > 0 {
		g.missionMgr.Resize(g.screenWidth, g.screenHeight)
	}
	g.attachDebugRecorder()
}

// startMissionLoading 进入关卡加载状态，并重置加载界面与完成音效状态。
func (g *Game) startMissionLoading() {
	if g.objStates != nil {
		g.objStates.MissionSelectCategoryOpen = false
	}
	if g.aiGen != nil {
		g.aiGen.notice = ""
		g.aiGen.confirmDelete = ""
	}
	g.closeDebugRecorder()
	g.objStates.LoadingInterface.Reset()
	if g.missionMgr != nil {
		g.missionMgr.ClearBattleStats()
	}
	g.missionMgr = nil
	g.mode = GameModeMissionLoading
	g.player.Close()
}

// 任务运行
func (g *Game) handleMissionRunning() error {
	// 等关卡至少实际绘制一帧后再播放提示音，避免声音先于关卡画面出现。
	if g.objStates.LoadingInterface.MissionRunningDrawn &&
		!g.objStates.LoadingInterface.LoadedAudioPlayed {
		audio.PlayAudioToEnd(audioRes.NewMissionLoaded())
		g.objStates.LoadingInterface.LoadedAudioPlayed = true
	}
	status, err := g.missionMgr.Update()
	if err != nil {
		log.Fatal("failed to update mission: ", err)
	}
	// 侧栏设置入口：暂停当前任务，打开全屏游戏设置；关闭后回到原战斗。
	if g.missionMgr.ConsumeOpenSettingsRequest() && status == state.MissionRunning {
		g.openGameSetting(GameModeMissionRunning)
		return nil
	}
	if g.missionMgr.TutorialRestartRequested() {
		g.startMissionLoading()
		return nil
	}
	if g.missionMgr.TutorialNextRequested() {
		g.advanceTutorial()
		return nil
	}
	if g.missionMgr.TutorialExitRequested() {
		g.leaveTutorial()
		return nil
	}
	if status == state.MissionSuccess {
		g.enterMissionSplash(GameModeMissionSuccess)
	} else if status == state.MissionFailed {
		g.enterMissionSplash(GameModeMissionFailed)
	}
	return nil
}

// finishTutorial 保存教学完成进度并清理当前任务，但不决定后续回到列表还是进入下一关。
func (g *Game) finishTutorial() {
	completed := g.missionMgr != nil && g.missionMgr.TutorialCompleted()
	if g.missionMgr != nil {
		g.missionMgr.ClearBattleStats()
	}
	g.missionMgr = nil
	if completed && g.curMissionCategory == metadata.MissionCategoryTutorial {
		if err := config.MarkTutorialCompleted(g.curMission); err != nil {
			log.Printf("[WARN] failed to save tutorial progress: %v", err)
		}
	}
	if g.objStates != nil && g.objStates.LoadingInterface != nil {
		g.objStates.LoadingInterface.Reset()
	}
	if g.player != nil {
		g.player.Close()
	}
	g.closeDebugRecorder()
}

// leaveTutorial 结束教学并回到教学列表，不进入胜负图或战役总结。
func (g *Game) leaveTutorial() {
	g.finishTutorial()
	if g.player != nil {
		g.player.PlayLazy(audioRes.NewMenuBackground)
	}
	g.mode = GameModeMissionSelect
}

// advanceTutorial 完成当前教学后直接进入教学列表中的下一关。
func (g *Game) advanceTutorial() {
	nextMission := ""
	if g.missionMgr != nil {
		nextMission = g.missionMgr.TutorialNextMission()
	}
	g.finishTutorial()
	if nextMission == "" {
		if g.player != nil {
			g.player.PlayLazy(audioRes.NewMenuBackground)
		}
		g.mode = GameModeMissionSelect
		return
	}
	g.curMission = nextMission
	g.curMissionCategory = metadata.MissionCategoryTutorial
	g.normalizeMissionPlayerSide()
	g.startMissionLoading()
}

// resultSplashMinTicks 胜负全屏图至少展示的帧数，避免战斗末尾的点击直接跳过。
const resultSplashMinTicks = 30

// enterMissionSplash 进入胜负全屏图阶段，并记住成功 / 失败用于后续战报背景。
func (g *Game) enterMissionSplash(mode GameMode) {
	g.resultMode = mode
	g.resultSplashTicks = 0
	g.mode = mode
}

// 任务成功：先展示全屏胜利图，再进入战役总结。
func (g *Game) handleMissionSuccess() error {
	g.player.PlayLazy(audioRes.NewMissionSuccess)
	return g.handleMissionSplash()
}

// 任务失败：先展示全屏失败图，再进入战役总结。
func (g *Game) handleMissionFailed() error {
	g.player.PlayLazy(audioRes.NewMissionFailed)
	return g.handleMissionSplash()
}

// handleMissionSplash 等待玩家点击后跳转到战役总结。
func (g *Game) handleMissionSplash() error {
	// 防御：管理器缺失时仍允许点击返回战役页面，避免空指针。
	if g.missionMgr == nil {
		if isMouseButtonLeftJustPressed() {
			g.mode = GameModeMenuSelect
			g.player.Close()
		}
		return nil
	}
	if g.resultSplashTicks < resultSplashMinTicks {
		g.resultSplashTicks++
		return nil
	}
	if isMouseButtonLeftJustPressed() {
		g.mode = GameModeMissionReport
	}
	return nil
}

// missionResultAction 结算页上的一次显式操作。
type missionResultAction int

const (
	missionResultActionNone missionResultAction = iota
	missionResultActionRestart
	missionResultActionBack
)

// handleMissionReport 处理战役总结页的操作：
// 点击页签或按 Tab 切换总览 / 舰艇 / 飞机 / 曲线 / 详情 / 之最，点击重开 / 返回或按 Esc 返回战役页面。
func (g *Game) handleMissionReport() {
	// 战报页允许按 Esc 返回战役页面，不必精确点中「返回」按钮。
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.leaveMissionResult()
		return
	}
	// 防御：管理器缺失时退回旧行为，避免空指针。
	if g.missionMgr == nil {
		if isMouseButtonLeftJustPressed() {
			g.leaveMissionResult()
		}
		return
	}
	// Tab 循环切换战报页签；Shift+Tab 反向。
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		step := 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			step = -1
		}
		g.missionMgr.CycleBattleReportPage(step)
		return
	}
	sx, sy := ebiten.CursorPosition()
	if _, dy := ebiten.Wheel(); dy != 0 {
		g.missionMgr.ScrollBattleReportByWheel(dy, sx, sy)
	}
	if g.missionMgr.UpdateBattleReportScrollDrag(sx, sy) {
		return
	}
	if !isMouseButtonLeftJustPressed() {
		return
	}
	layout := g.missionMgr.BattleReportLayout(true)
	if g.missionMgr.HandleBattleReportEventFilterClick(sx, sy) {
		return
	}
	if g.missionMgr.HandleBattleReportTrendModeClick(sx, sy) {
		return
	}
	if page, ok := layout.PageAt(sx, sy); ok {
		g.missionMgr.SetBattleReportPage(page)
		return
	}
	switch missionResultClickAction(layout, sx, sy) {
	case missionResultActionRestart:
		g.startMissionLoading()
	case missionResultActionBack:
		g.leaveMissionResult()
	}
}

// leaveMissionResult 返回战役页面。
func (g *Game) leaveMissionResult() {
	if g.missionMgr != nil {
		g.missionMgr.ClearBattleStats()
	}
	if g.player != nil {
		g.player.PlayLazy(audioRes.NewMenuBackground)
	}
	g.mode = GameModeMissionSelect
}

// missionResultClickAction 把鼠标点击位置映射为结算页操作。
func missionResultClickAction(report state.BattleReportLayout, x, y int) missionResultAction {
	switch {
	case report.RestartButton.Contains(x, y):
		return missionResultActionRestart
	case report.BackButton.Contains(x, y):
		return missionResultActionBack
	default:
		return missionResultActionNone
	}
}
