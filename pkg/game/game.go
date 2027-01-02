package game

import (
	"fmt"
	"log"
	"math/rand"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/collection"
	"github.com/narasux/jutland/pkg/common/types"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/game/settings"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/aigen"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/manager"
	"github.com/narasux/jutland/pkg/mission/metadata"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	"github.com/narasux/jutland/pkg/mission/observer"
	audioRes "github.com/narasux/jutland/pkg/resources/audio"
	"github.com/narasux/jutland/pkg/resources/font"
	bgImg "github.com/narasux/jutland/pkg/resources/images/background"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/version"
)

type Game struct {
	// 游戏模式
	mode GameMode

	// 图像绘制器
	drawer *Drawer
	// 音频播放器
	player *audio.Player

	// 对象状态
	objStates *objStates

	curMission string
	// 当前任务分类
	curMissionCategory metadata.MissionCategory
	// 当前任务选择的配置阵营（P1/P2）
	curMissionPlayerSide faction.Side
	// 最近一次 Ebiten Layout 返回的逻辑屏幕尺寸。
	// 任务管理器创建时用它初始化布局，避免先用显示器尺寸画一帧、下一帧才跳正。
	screenWidth, screenHeight int
	// 任务管理
	missionMgr *manager.MissionManager
	// 调试战斗录制；默认 nil
	debugRecord *observer.StreamRecorder
	// 结算时的成功 / 失败模式，战役总结背景使用
	resultMode GameMode
	// 胜负全屏图至少展示的帧数，防止战斗末尾的点击直接跳过
	resultSplashTicks int
	// 设置界面
	settingUI *settings.UI
	// 关闭设置页后返回的模式：主菜单进入回主菜单，任务侧栏进入回任务
	settingReturnMode GameMode
	// 游戏图鉴界面
	collectionUI *collection.UI
	// AI 生成关卡界面状态
	aiGen *aiGenState
	// 全游戏唯一的 EbitenUI 主实例
	ui          *ebitenui.UI
	emptyUIRoot widget.Containerer
	fpsLine     string
	fpsFrame    int
}

func New() *Game {
	config.G.Language = string(i18n.SetLanguage(config.G.Language))
	emptyUIRoot := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewAnchorLayout()))
	g := &Game{
		mode:                 GameModeStart,
		drawer:               NewDrawer(),
		player:               audio.NewPlayer(audio.Context),
		objStates:            nil,
		curMission:           "",
		curMissionCategory:   metadata.MissionCategoryClassic,
		curMissionPlayerSide: faction.SideP1,
		missionMgr:           nil,
		settingUI:            settings.New(),
		settingReturnMode:    GameModeMenuSelect,
		emptyUIRoot:          emptyUIRoot,
		ui: &ebitenui.UI{
			Container:           emptyUIRoot,
			DisableDefaultFocus: true,
		},
	}
	g.settingUI.SetWindowHost(g.ui)
	g.selectMissionCategory(initialMissionCategory())
	g.collectionUI = collection.New()
	g.aiGen = newAIGenState()
	for _, name := range aigen.LoadSaved() {
		g.aiGen.saved[name] = true
	}
	g.init()
	return g
}

// Update 核心方法，用于更新各资源状态
func (g *Game) Update() error {
	defer recoverAndLogThenExit()
	if g.handleUIEscape() {
		g.syncUIContainer()
		return nil
	}
	g.syncUIContainer()
	// 任务运行页使用手绘 HUD，不承载全局 EbitenUI；避免在任务运行期重复更新全局输入。
	if g.mode != GameModeMissionRunning {
		g.ui.Update()
	}

	switch g.mode {
	case GameModeStart:
		return g.handleGameStart()
	case GameModeMenuSelect:
		return g.handleMenuSelect()
	case GameModeMissionSelect:
		return g.handleMissionSelect()
	case GameModeMissionLoading:
		return g.handleMissionLoading()
	case GameModeMissionRunning:
		return g.handleMissionRunning()
	case GameModeMissionSuccess:
		return g.handleMissionSuccess()
	case GameModeMissionFailed:
		return g.handleMissionFailed()
	case GameModeMissionReport:
		g.handleMissionReport()
		return nil
	case GameModeCollection:
		return g.handleGameCollection()
	case GameModeGameSetting:
		return g.handleGameSetting()
	case GameModeAIGenerate:
		return g.handleAIGenerate()
	case GameModeEnd:
		return g.handleGameEnd()
	default:
		log.Fatalf("unknown game mode: %d", g.mode)
	}
	return nil
}

// Draw 核心方法，用于在屏幕上绘制各资源
func (g *Game) Draw(screen *ebiten.Image) {
	defer recoverAndLogThenExit()

	switch g.mode {
	case GameModeStart:
		g.drawer.drawBackground(screen, bgImg.GameStart)
		g.drawer.drawGameTitle(screen)
	case GameModeMenuSelect:
		g.objStates.AutoUpdateMenuButtonStates(screen)
		g.drawer.drawBackground(screen, bgImg.GameMenu)
		g.drawer.drawGameMenu(screen, g.objStates.MenuButton)
	case GameModeMissionSelect:
		g.drawer.drawMissionSelect(
			screen,
			g.curMission,
			g.curMissionCategory,
			g.currentMissionPlayerSide(),
			g.objStates,
			g.aiGen,
		)
	case GameModeMissionLoading:
		g.drawer.drawBackground(screen, bgImg.MissionStart)
		g.drawer.drawGameTip(screen, i18n.Text(i18n.MsgLoading))
		g.objStates.LoadingInterface.Ready = true
	case GameModeMissionRunning:
		g.missionMgr.Draw(screen)
		g.objStates.LoadingInterface.MissionRunningDrawn = true
	case GameModeMissionSuccess:
		g.drawer.drawBackgroundCover(screen, bgImg.MissionSuccess)
		g.drawer.drawMissionResult(screen, i18n.Text(i18n.MsgMissionSuccess), colorx.Green)
	case GameModeMissionFailed:
		g.drawer.drawBackgroundCover(screen, bgImg.MissionFailed)
		g.drawer.drawMissionResult(screen, i18n.Text(i18n.MsgMissionFailed), colorx.Red)
	case GameModeMissionReport:
		if g.resultMode == GameModeMissionSuccess {
			g.drawer.drawBackgroundCover(screen, bgImg.MissionSuccess)
		} else {
			g.drawer.drawBackgroundCover(screen, bgImg.MissionFailed)
		}
		if g.missionMgr != nil {
			g.missionMgr.DrawBattleReport(screen, true)
		}
	case GameModeCollection:
		g.drawer.drawBackground(screen, bgImg.MissionWindow)
		g.collectionUI.Draw(screen)
	case GameModeGameSetting:
		g.settingUI.Draw(screen)
	case GameModeAIGenerate:
		g.drawer.drawAIGenerate(screen, g.aiGen, g.objStates)
	case GameModeEnd:
		g.drawer.drawBackground(screen, bgImg.GameEnd)
		g.drawer.drawCredits(screen)
	default:
		log.Println("unknown game mode:", g.mode)
	}

	if g.mode != GameModeMissionRunning {
		g.syncUIContainer()
		g.ui.Draw(screen)
	}
	if g.mode == GameModeCollection {
		g.collectionUI.DrawOverlay(screen)
	}
	if g.mode == GameModeGameSetting {
		// 设置页下拉箭头与展开描边要画在共享 EbitenUI 之上，否则会被按钮盖住。
		g.settingUI.DrawOverlay(screen)
	}

	ebitenutil.DebugPrint(screen, g.fpsText())
}

func (g *Game) fpsText() string {
	if g.fpsFrame%15 == 0 || g.fpsLine == "" {
		g.fpsLine = fmt.Sprintf("VER %s FPS %0.2f", version.Version, ebiten.ActualFPS())
	}
	g.fpsFrame++
	return g.fpsLine
}

func (g *Game) syncUIContainer() {
	if g.mode == GameModeMissionRunning {
		return
	}
	target := g.emptyUIRoot
	switch g.mode {
	case GameModeCollection:
		target = g.collectionUI.Container()
	case GameModeGameSetting:
		target = g.settingUI.Container()
	}
	if target != nil && g.ui.Container != target {
		g.ui.Container = target
	}
}

func (g *Game) handleUIEscape() bool {
	if !inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return false
	}
	switch g.mode {
	case GameModeCollection:
		g.mode = GameModeMenuSelect
		g.player.Close()
		return true
	case GameModeGameSetting:
		// 二次确认弹窗打开时，Esc 只关闭弹窗，不退出设置页。
		if g.settingUI.CancelConfirm() {
			return true
		}
		g.settingUI.Reset()
		g.closeGameSetting()
		return true
	case GameModeMissionSelect:
		// 分类下拉展开时，Esc 只关闭菜单，不退出任务选择。
		if g.objStates != nil && g.objStates.MissionSelectCategoryOpen {
			g.objStates.MissionSelectCategoryOpen = false
			return true
		}
		return false
	case GameModeAIGenerate:
		// 模型弹层或 API 输入框优先响应 Esc，避免一次按键直接退出生成页。
		if g.aiGen != nil && g.aiGen.modelListOpen {
			g.aiGen.modelListOpen = false
			return true
		}
		if g.aiGen != nil && g.aiGen.focusField != aiFocusNone {
			g.aiGen.focusField = aiFocusNone
			return true
		}
		g.closeAIGenerate()
		return true
	default:
		return false
	}
}

// Layout 核心方法，用于设置窗口大小（全屏模式下无意义）
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	// Layout 是 Ebiten 保证在首帧 Update 前调用的真实逻辑尺寸来源。
	// 任务 HUD 的绘制与点击区域必须使用同一尺寸，不能仅依赖初始化时的显示器大小。
	if outsideWidth > 0 && outsideHeight > 0 {
		g.screenWidth, g.screenHeight = outsideWidth, outsideHeight
	}
	if g.missionMgr != nil {
		g.missionMgr.Resize(outsideWidth, outsideHeight)
	}
	return outsideWidth, outsideHeight
}

// 游戏初始化
func (g *Game) init() {
	g.initMenuButtons()
	g.objStates.LoadingInterface = &loadingInterface{Ready: false}
}

func (g *Game) initMenuButtons() {
	// 初始化菜单配置
	if g.objStates == nil {
		g.objStates = &objStates{}
	}
	menuFont := font.LocalizedTitle(font.Hang)
	btnFontSize := menuFontSize
	if !i18n.CurrentLanguage().UsesLatinVisualScale() {
		// 中文字体在同等字号下视觉上明显小于拉���字体，适当放大
		btnFontSize = 50
	}

	g.objStates.MenuButton = &menuButtonStates{
		BaseFontSize: btnFontSize,
		MissionSelect: &menuButton{
			Text:     i18n.Text(i18n.MsgMenuMissionSelect),
			FontSize: btnFontSize,
			Font:     menuFont,
			Color:    colorx.White,
			Mode:     GameModeMissionSelect,
		},
		Collection: &menuButton{
			Text:     i18n.Text(i18n.MsgMenuCollection),
			FontSize: btnFontSize,
			Font:     menuFont,
			Color:    colorx.White,
			Mode:     GameModeCollection,
		},
		GameSetting: &menuButton{
			Text:     i18n.Text(i18n.MsgMenuSettings),
			FontSize: btnFontSize,
			Font:     menuFont,
			Color:    colorx.White,
			Mode:     GameModeGameSetting,
		},
		ExitGame: &menuButton{
			Text:     i18n.Text(i18n.MsgMenuExit),
			FontSize: btnFontSize,
			Font:     menuFont,
			Color:    colorx.White,
			Mode:     GameModeEnd,
		},
	}
}

// 游戏开始
func (g *Game) handleGameStart() error {
	// 播放游戏封面的 BGM
	g.player.PlayLazy(audioRes.NewGameStartBackground)
	// 任意下一按键触发后，切换模式，关闭 BGM
	if isAnyNextInput() {
		g.mode = GameModeMenuSelect
		g.player.Close()
	}
	return nil
}

// 菜单选择
func (g *Game) handleMenuSelect() error {
	g.player.PlayLazy(audioRes.NewMenuBackground)
	// 对于菜单按钮，如果 hover 则展示红色，点击则切换游戏模式
	for _, button := range []*menuButton{
		g.objStates.MenuButton.MissionSelect,
		g.objStates.MenuButton.Collection,
		g.objStates.MenuButton.GameSetting,
		g.objStates.MenuButton.ExitGame,
	} {
		if isHoverMenuButton(button) {
			// 仅首次移动会修改颜色 & 发声
			if button.Color != colorx.DarkRed {
				button.Color = colorx.DarkRed
				audio.PlayAudioToEnd(audioRes.NewMenuButtonHover())
			}
			// 左键点击按钮：切模式，播放音效，停止 BGM
			if isMouseButtonLeftJustPressed() {
				nextMode := button.Mode
				// 注：任务关卡选择延续菜单的 BGM
				if nextMode != GameModeMissionSelect {
					g.player.Close()
				}
				if nextMode == GameModeGameSetting {
					g.openGameSetting(GameModeMenuSelect)
				} else {
					g.mode = nextMode
				}
				if nextMode == GameModeCollection {
					g.startCollectionBGM()
				}
				g.syncUIContainer()
				audio.PlayAudioToEnd(audioRes.NewMenuButtonClick())
			}
		} else {
			button.Color = colorx.White
		}
	}
	return nil
}

// 游戏图鉴
func (g *Game) handleGameCollection() error {
	g.collectionUI.Update()
	g.syncUIContainer()
	return nil
}

func (g *Game) startCollectionBGM() {
	newHarborFuncs := []func() types.AudioStream{
		audioRes.NewHarborUS,
		audioRes.NewHarborJP,
		audioRes.NewHarborUK,
		audioRes.NewHarborGEM,
		audioRes.NewHarborFR,
		audioRes.NewHarborNeutral,
	}
	g.player.PlayLazy(newHarborFuncs[rand.Intn(len(newHarborFuncs))])
}

// 游戏设置
func (g *Game) handleGameSetting() error {
	g.settingUI.Update()
	if g.settingUI.BackPressed() {
		g.applyLanguage(config.G.Language)
		g.settingUI.Reset()
		g.closeGameSetting()
	}
	g.syncUIContainer()
	return nil
}

// openGameSetting 打开设置页，并记录关闭后返回的模式。
// 从任务内打开时任务更新暂停，关闭设置页后回到原战斗继续推进。
func (g *Game) openGameSetting(returnMode GameMode) {
	g.settingReturnMode = returnMode
	if g.settingUI != nil {
		if returnMode == GameModeMissionRunning && g.missionMgr != nil {
			g.settingUI.SetDebugState(g.missionMgr.State())
		} else {
			g.settingUI.SetDebugState(nil)
		}
		g.settingUI.Reset()
	}
	g.mode = GameModeGameSetting
}

// closeGameSetting 关闭设置页并回到打开前的模式。
// 从任务内返回时把显示类开关与战争迷雾同步到暂停中的任务：
// 任务状态只在开局拷贝一次，不同步会让关闭常显战舰状态后血条继续显示，
// 也会让对局内关闭迷雾后视野仍停留在旧状态。
func (g *Game) closeGameSetting() {
	if g.settingReturnMode == GameModeMissionRunning && g.missionMgr != nil {
		g.missionMgr.SyncDisplayOptions()
	}
	if g.settingUI != nil {
		g.settingUI.SetDebugState(nil)
	}
	g.mode = g.settingReturnMode
}

func (g *Game) applyLanguage(value string) {
	lang := i18n.SetLanguage(value)
	config.G.Language = string(lang)
	g.initMenuButtons()
	g.settingUI.ReloadLanguage()
	g.collectionUI.ReloadLanguage()
}

// 游戏结束
func (g *Game) handleGameEnd() error {
	g.closeDebugRecorder()
	// 播放游戏结束的 BGM
	g.player.PlayLazy(audioRes.NewGameEndBackground)
	if isAnyNextInput() {
		return ebiten.Termination
	}
	return nil
}
