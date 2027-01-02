// 游戏设置界面，使用 ebitenui 实现，风格参考游戏图鉴（羊皮纸）
package settings

import (
	"fmt"
	stdimg "image"
	"image/color"
	"math"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/font"
	bgImg "github.com/narasux/jutland/pkg/resources/images/background"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/layout"
	"github.com/narasux/jutland/pkg/utils/theme"
)

var (
	colorPanelBg = color.RGBA{R: 24, G: 21, B: 18, A: 150} // 全屏暗色蒙层，提升羊皮纸上的文字对比度
	colorCardBg  = color.RGBA{R: 28, G: 25, B: 21, A: 235} // 设置卡片背景
	colorRowBg   = color.RGBA{R: 42, G: 37, B: 30, A: 210} // 单条设置项背景
	colorAccent  = color.RGBA{R: 212, G: 180, B: 112, A: 255}
	colorMuted   = color.RGBA{R: 190, G: 180, B: 160, A: 255}
	colorSelBg   = color.RGBA{R: 190, G: 157, B: 92, A: 255}
	// colorMenuBg 下拉浮层底色；比设置行更深，配合金色描边把浮层从背景里压出来。
	colorMenuBg = color.RGBA{R: 11, G: 13, B: 16, A: 252}
	// colorMenuFrame 下拉浮层最外圈 1px 黑色描边，模拟投影，避免浮层边缘和纸面糊在一起。
	colorMenuFrame = color.RGBA{R: 0, G: 0, B: 0, A: 170}

	// 布尔开关：关=深灰轨道 + 灰圆点；开=与页签/保存按钮同款金色轨道 + 深色圆点。
	colorSwitchOffBg   = color.RGBA{R: 34, G: 37, B: 42, A: 255}
	colorSwitchOffEdge = color.RGBA{R: 84, G: 90, B: 98, A: 255}
	colorSwitchOnBg    = color.RGBA{R: 212, G: 180, B: 112, A: 255}
	colorSwitchOnEdge  = color.RGBA{R: 236, G: 214, B: 160, A: 255}
	colorSwitchKnobOff = color.RGBA{R: 132, G: 139, B: 147, A: 255}
	colorSwitchKnobOn  = color.RGBA{R: 26, G: 22, B: 16, A: 255}
)

// 固定排版常量。
const (
	controlPadX   = 36
	strategyCount = 5

	// 下拉浮层：按菜单最长文案自适应宽度，在按钮下方居中，与按钮留 6px 透明间隙；
	// 1px 黑色外框 + 2px 金色描边 + 深色底，行背景从卡片外缘内缩 2px 让描边露出来。
	settingsMenuGap      = 6
	settingsMenuExtraGap = settingsMenuGap - 2
	settingsMenuFrame    = 1
	settingsMenuPadX     = 2
	settingsMenuPadY     = 4
	// menuRowTextPadX 是菜单行文字的左右内边距：菜单按文案自适应宽度，比按钮的 18px 更紧凑。
	menuRowTextPadX = 12
	// 布尔开关：轨道 48×24；横向不留热区边距，轨道右缘与下拉按钮右缘对齐，
	// 纵向各留 6px 让点击热区撑到整行控制高度。
	switchTrackWidth  = 48
	switchTrackHeight = 24
	switchTrackPadX   = 0
	switchTrackPadY   = 6

	// gameSettingsRows 是设置页最大行数（游戏页 8 行、视听页 7 行、调试页 8 行）；新增/删除行时必须同步，
	// 否则卡片高度仍按旧行数计算，最后一行会和页脚一起溢出。
	gameSettingsRows = 8
	maxSettingsRows  = gameSettingsRows
)

type speedOption struct {
	Label i18n.MessageID
	Value float64
}

// 速度选项定义
var speedOptions = []speedOption{
	{i18n.MsgSpeedSlow, config.SpeedSlowMultiplier},
	{i18n.MsgSpeedNormal, config.SpeedStandardMultiplier},
	{i18n.MsgSpeedFast, config.SpeedFastMultiplier},
}

type settingsTab int

const (
	tabGame settingsTab = iota
	tabAV
	tabDebug
)

// availableTabs 返回当前入口可见的页签；调试页只在局内设置中出现。
func (s *UI) availableTabs() []settingsTab {
	tabs := []settingsTab{tabGame, tabAV}
	if s.debugState != nil {
		tabs = append(tabs, tabDebug)
	}
	return tabs
}

func settingsTabLabel(tab settingsTab) i18n.MessageID {
	switch tab {
	case tabAV:
		return i18n.MsgSettingsTabAV
	case tabDebug:
		return i18n.MsgSettingsTabDebug
	default:
		return i18n.MsgSettingsTabGame
	}
}

func settingsTabHint(tab settingsTab) i18n.MessageID {
	switch tab {
	case tabAV:
		return i18n.MsgSettingsAVHint
	case tabDebug:
		return i18n.MsgSettingsDebugHint
	default:
		return i18n.MsgSettingsGameHint
	}
}

// settingsMetrics 是一次构建设置页时使用的像素排版参数，按屏幕高度等比缩放。
type settingsMetrics struct {
	scale       float64
	screenW     int
	screenH     int
	panelX      int
	panelY      int
	panelW      int
	panelH      int
	titleY      int
	tabsY       int
	footerY     int
	panelPad    int
	rowPadX     int
	rowH        int
	rowGap      int
	controlW    int
	controlH    int
	sliderW     int
	valueW      int
	valueGap    int
	handle      int
	titleH      int
	hintH       int
	sectionGap  int
	tabH        int
	footerH     int
	titleSize   int
	sectionSize int
	labelSize   int
	hintSize    int
	buttonSize  int
	valueSize   int
}

func newSettingsMetrics(screen layout.ScreenLayout, rows int) settingsMetrics {
	sw, sh := screen.Width, screen.Height
	if sw <= 0 || sh <= 0 {
		sw, sh = 1280, 720
	}
	rows = min(max(rows, 1), maxSettingsRows)
	scale := min(max(float64(sh)/900, 0.80), 1.30)

	margin := int(math.Round(64 * scale))
	if margin*2 > sw/3 {
		margin = sw / 6
	}
	panelW := min(sw-2*margin, int(math.Round(940*scale)))
	if panelW < 360 {
		panelW = max(sw-2*margin, 320)
	}
	panelX := (sw - panelW) / 2

	m := settingsMetrics{
		scale:       scale,
		screenW:     sw,
		screenH:     sh,
		panelX:      panelX,
		panelW:      panelW,
		panelPad:    int(math.Round(28 * scale)),
		rowPadX:     int(math.Round(18 * scale)),
		rowH:        int(math.Round(48 * scale)),
		rowGap:      int(math.Round(8 * scale)),
		controlW:    int(math.Round(230 * scale)),
		controlH:    int(math.Round(36 * scale)),
		valueW:      int(math.Round(52 * scale)),
		valueGap:    int(math.Round(12 * scale)),
		handle:      int(math.Round(14 * scale)),
		titleH:      int(math.Round(48 * scale)),
		hintH:       int(math.Round(18 * scale)),
		sectionGap:  int(math.Round(18 * scale)),
		tabH:        int(math.Round(40 * scale)),
		footerH:     int(math.Round(42 * scale)),
		titleSize:   int(math.Round(38 * scale)),
		sectionSize: int(math.Round(26 * scale)),
		labelSize:   int(math.Round(21 * scale)),
		hintSize:    int(math.Round(14 * scale)),
		buttonSize:  int(math.Round(19 * scale)),
		valueSize:   int(math.Round(17 * scale)),
	}
	m.handle = max(m.handle, 10)
	m.sliderW = max(m.controlW-m.valueW-m.valueGap, int(math.Round(80*scale)))

	// 行数增加后，800×600 这类矮屏可能放不下；先按设计行高铺开，
	// 超出屏幕时再逐像素压缩行高（控件高度是下限），避免页脚被挤出屏幕。
	panelHeight := func() int {
		return m.panelPad*2 + m.hintH + m.sectionGap +
			rows*m.rowH + (rows-1)*m.rowGap
	}
	gap := int(math.Round(16 * scale))
	m.panelH = panelHeight()
	blockH := m.titleH + gap + m.tabH + gap + m.panelH + gap + m.footerH
	startY := max(int(math.Round(24*scale)), (sh-blockH)/2)
	minRowH := m.controlH + 2
	for startY+blockH > sh && m.rowH > minRowH {
		m.rowH--
		m.panelH = panelHeight()
		blockH = m.titleH + gap + m.tabH + gap + m.panelH + gap + m.footerH
		startY = max(int(math.Round(24*scale)), (sh-blockH)/2)
	}
	m.titleY = startY
	m.tabsY = m.titleY + m.titleH + gap
	m.panelY = m.tabsY + m.tabH + gap
	m.footerY = m.panelY + m.panelH + gap
	return m
}

// WindowHost 承载设置页的模态窗口，由游戏共享的 EbitenUI 主实例实现。
type WindowHost interface {
	AddWindow(*widget.Window) widget.RemoveWindowFunc
}

// UI 游戏设置 UI
type UI struct {
	container widget.Containerer
	metrics   settingsMetrics
	tab       settingsTab

	windowHost    WindowHost
	confirmWindow *widget.Window

	localValue         float64 // 本地副本，保存时才写回 config.G
	localLanguage      i18n.Language
	localBGMVolume     float64 // 背景音乐音量 0~1
	localEffectsVolume float64 // 战场音效音量 0~1
	localAI            config.AIStrategies
	localFog           bool
	localMinimap       bool
	localRam           bool
	localLand          bool
	// 命中特效 / 伤害数字 / 常显战舰状态：显示类开关，2026-10 从侧栏关卡设置迁入
	localHitEffects    bool
	localDamageNumbers bool
	localShipState     bool
	// 尾流长度 / 宽度 / 浓度自定义参数
	localWake config.WakeTrailSettings
	// debugState 仅在局内设置绑定当前任务；为 nil 时不显示调试页签，调试开关也不会写入配置。
	debugState *state.MissionState
	localDebug state.DebugFlags

	// combos 记录本帧构建出的下拉按钮与浮层，供 DrawOverlay 在共享 EbitenUI 画完后
	// 补画箭头、展开描边，并跳过被展开菜单盖住的按钮。
	combos []settingsCombo
	// switches 记录本帧构建出的布尔开关：点击热区是透明按钮，轨道与圆点由 DrawOverlay 绘制。
	switches []settingsSwitch

	pendingRebuild bool
	backPressed    bool
}

// New 创建设置界面
func New() *UI {
	s := &UI{}
	s.loadFromSettings(config.G)
	s.applyAudioVolumes()
	s.buildUI()
	return s
}

// Draw 绘制设置界面
func (s *UI) Draw(screen *ebiten.Image) {
	s.drawParchmentBg(screen)
}

// Update 应用控件回调里排队的重建，避免在同一帧中断按钮释放事件。
func (s *UI) Update() {
	if !s.pendingRebuild {
		return
	}
	s.pendingRebuild = false
	s.buildUI()
}

// Container 返回由游戏共享 EbitenUI 主实例承载的设置容器。
func (s *UI) Container() widget.Containerer { return s.container }

// BackPressed 返回用户是否点了返回/取消
func (s *UI) BackPressed() bool { return s.backPressed }

// SetWindowHost 注入承载确认弹窗的 EbitenUI 主实例。
func (s *UI) SetWindowHost(host WindowHost) { s.windowHost = host }

// CancelConfirm 关闭恢复默认的确认弹窗；没有弹窗时返回 false。
func (s *UI) CancelConfirm() bool {
	if s.confirmWindow == nil {
		return false
	}
	s.closeConfirm()
	return true
}

// Reset 重置本地值（重新进入设置页时调用）
func (s *UI) Reset() {
	s.closeConfirm()
	s.loadFromSettings(config.G)
	s.applyAudioVolumes()
	s.tab = tabGame
	s.pendingRebuild = false
	s.buildUI()
}

// ReloadLanguage 按当前语言重建界面控件。
func (s *UI) ReloadLanguage() {
	s.localLanguage = i18n.CurrentLanguage()
	s.pendingRebuild = true
}

func (s *UI) loadFromSettings(settings *config.GameSettings) {
	if settings == nil {
		settings = config.NewDefaultGameSettings()
	}
	s.localValue = settings.SpeedMultiplier
	s.localLanguage = i18n.NormalizeLanguage(settings.Language)
	s.localBGMVolume = settings.ResolvedBGMVolume()
	s.localEffectsVolume = settings.ResolvedEffectsVolume()
	s.localAI = settings.AI
	s.localFog = settings.EnableFogOfWar
	s.localMinimap = settings.EnableMinimap
	s.localRam = settings.EnableRamming
	s.localLand = settings.EnableLandAirfield
	s.localHitEffects = settings.DisplayHitEffects
	s.localDamageNumbers = settings.DisplayDamageNumber
	s.localShipState = settings.ForceDisplayState
	s.localWake = settings.ResolvedWakeTrail()
	s.loadDebugFlags()
	s.backPressed = false
}

// selectSpeed 选择一个速度倍率。
func (s *UI) selectSpeed(value float64) {
	s.localValue = value
}

func (s *UI) selectLanguage(value i18n.Language) {
	s.localLanguage = value
}

func fogSetting() bool {
	if config.G == nil {
		return false
	}
	return config.G.EnableFogOfWar
}

// minimapSetting 小地图默认开启，配置还没加载时也按开启处理。
func minimapSetting() bool {
	if config.G == nil {
		return true
	}
	return config.G.EnableMinimap
}

// hitEffectsSetting 命中特效默认开启，配置还没加载时也按开启处理。
func hitEffectsSetting() bool {
	if config.G == nil {
		return true
	}
	return config.G.DisplayHitEffects
}

// damageNumberSetting 伤害数字默认开启，配置还没加载时也按开启处理。
func damageNumberSetting() bool {
	if config.G == nil {
		return true
	}
	return config.G.DisplayDamageNumber
}

// displayStateSetting 常显战舰状态默认开启，配置还没加载时也按开启处理。
func displayStateSetting() bool {
	if config.G == nil {
		return true
	}
	return config.G.ForceDisplayState
}

// speedOptionIndex 返回当前 localValue 匹配的速度选项索引，不匹配时返回 -1
func (s *UI) speedOptionIndex() int {
	for i, opt := range speedOptions {
		if math.Abs(s.localValue-opt.Value) < 0.001 {
			return i
		}
	}
	return -1
}

// 绘制羊皮纸背景
func (s *UI) drawParchmentBg(screen *ebiten.Image) {
	bg := bgImg.MissionWindowParchment
	w, h := bg.Bounds().Dx(), bg.Bounds().Dy()
	scaleX := float64(screen.Bounds().Dx()) / float64(w)
	scaleY := float64(screen.Bounds().Dy()) / float64(h)
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Scale(scaleX, scaleY)
	screen.DrawImage(bg, opts)
}

func newFace(size int, source *text.GoTextFaceSource) *text.Face {
	face := text.Face(&text.GoTextFace{Source: source, Size: float64(size)})
	return &face
}

func newLabel(value string, face *text.Face, clr color.Color) *widget.Label {
	return widget.NewLabel(
		widget.LabelOpts.Text(value, face, &widget.LabelColor{Idle: clr, Disabled: clr}),
	)
}

// newWrappedLabel 按最大宽度换行，用于确认弹窗里可能较长的说明文案。
func newWrappedLabel(value string, face *text.Face, clr color.Color, maxWidth float64) *widget.Label {
	return widget.NewLabel(
		widget.LabelOpts.TextOpts(widget.TextOpts.MaxWidth(maxWidth)),
		widget.LabelOpts.Text(value, face, &widget.LabelColor{Idle: clr, Disabled: clr}),
	)
}

func (s *UI) buildUI() {
	s.metrics = newSettingsMetrics(layout.NewScreenLayout(), maxSettingsRows)
	s.combos = s.combos[:0]
	s.switches = s.switches[:0]

	titleFace := newFace(s.metrics.titleSize, font.LocalizedUI(font.Hang))
	labelFace := newFace(s.metrics.labelSize, font.LocalizedUI(font.Kai))
	hintFace := newFace(s.metrics.hintSize, font.LocalizedUI(font.Kai))
	buttonFace := newFace(s.metrics.buttonSize, font.LocalizedUI(font.Kai))
	valueFace := newFace(s.metrics.valueSize, font.LocalizedUI(font.Kai))
	// 普通下拉只显示当前语言，直接沿用当前语言字体；语言名下拉按语言分别选字体。
	comboFace := buttonFace

	// 下拉框宽度至少覆盖最长的关闭态文案，保证不同语言不截断。
	s.metrics.controlW = max(s.metrics.controlW, closedControlWidth(*comboFace, s.metrics.buttonSize))
	s.metrics.sliderW = max(
		s.metrics.controlW-s.metrics.valueW-s.metrics.valueGap,
		int(math.Round(80*s.metrics.scale)),
	)
	boxWidth := s.metrics.controlW
	boxHeight := s.metrics.controlH

	root := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewAnchorLayout()))
	mainPanel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(colorPanelBg)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	root.AddChild(mainPanel)
	mainPanel.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		StretchHorizontal:  true,
		StretchVertical:    true,
	}

	title := newLabel(i18n.Text(i18n.MsgSettingsTitle), titleFace, colorx.White)
	mainPanel.AddChild(title)
	title.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding:            &widget.Insets{Left: s.metrics.panelX, Top: s.metrics.titleY},
	}

	tabs := s.buildTabs(buttonFace)
	mainPanel.AddChild(tabs)
	tabs.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding:            &widget.Insets{Left: s.metrics.panelX, Top: s.metrics.tabsY},
	}

	panel := s.buildSectionPanel(hintFace, labelFace, comboFace, valueFace, boxWidth, boxHeight)
	mainPanel.AddChild(panel)
	panel.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding:            &widget.Insets{Left: s.metrics.panelX, Top: s.metrics.panelY},
	}

	footer := s.buildFooter(buttonFace)
	mainPanel.AddChild(footer)
	footer.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding: &widget.Insets{
			Right: max(s.metrics.screenW-s.metrics.panelX-s.metrics.panelW, 0),
			Top:   s.metrics.footerY,
		},
	}

	s.container = root
}

func (s *UI) buildTabs(face *text.Face) *widget.Container {
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(int(math.Round(10*s.metrics.scale))),
		)),
	)

	tabIDs := s.availableTabs()
	widest := 0
	for _, tabID := range tabIDs {
		widest = max(widest, int(text.Advance(i18n.Text(settingsTabLabel(tabID)), *face)+0.5))
	}
	tabW := widest + int(math.Round(52*s.metrics.scale))
	pad := &widget.Insets{
		Left: int(math.Round(22 * s.metrics.scale)), Right: int(math.Round(22 * s.metrics.scale)),
		Top: int(math.Round(6 * s.metrics.scale)), Bottom: int(math.Round(6 * s.metrics.scale)),
	}

	for _, tabID := range tabIDs {
		tabID := tabID
		selected := s.tab == tabID
		idle := color.RGBA{R: 26, G: 23, B: 19, A: 235}
		hover := color.RGBA{R: 48, G: 42, B: 34, A: 255}
		pressed := color.RGBA{R: 18, G: 16, B: 14, A: 255}
		textColor := &widget.ButtonTextColor{
			Idle: colorx.White, Hover: colorx.Gold, Pressed: colorx.Silver,
			Disabled: colorMuted,
		}
		if selected {
			idle, hover, pressed = colorSelBg, colorSelBg, color.RGBA{R: 218, G: 190, B: 132, A: 255}
			textColor = &widget.ButtonTextColor{
				Idle: colorx.Black, Hover: colorx.Black, Pressed: colorx.Black,
				Disabled: colorMuted,
			}
		}
		button := widget.NewButton(
			widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(tabW, s.metrics.tabH)),
			widget.ButtonOpts.Image(&widget.ButtonImage{
				Idle:    image.NewBorderedNineSliceColor(idle, colorAccent, 1),
				Hover:   image.NewBorderedNineSliceColor(hover, colorAccent, 1),
				Pressed: image.NewBorderedNineSliceColor(pressed, colorAccent, 1),
			}),
			widget.ButtonOpts.Text(i18n.Text(settingsTabLabel(tabID)), face, textColor),
			widget.ButtonOpts.TextPadding(pad),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
				if s.tab == tabID {
					return
				}
				s.tab = tabID
				s.pendingRebuild = true
			}),
		)
		row.AddChild(button)
	}
	return row
}

func (s *UI) buildSectionPanel(
	hintFace, labelFace, comboFace, valueFace *text.Face,
	boxWidth, boxHeight int,
) *widget.Container {
	panel := widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(s.metrics.panelW, s.metrics.panelH)),
		widget.ContainerOpts.BackgroundImage(
			image.NewBorderedNineSliceColor(colorCardBg, colorAccent, 2),
		),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)

	// 页签已经标明分类，卡片内不再重复标题，只保留一行内容说明。
	hintMsg := settingsTabHint(s.tab)

	hint := newLabel(i18n.Text(hintMsg), hintFace, colorMuted)
	panel.AddChild(hint)
	hint.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding:            &widget.Insets{Left: s.metrics.panelPad, Top: s.metrics.panelPad},
	}

	rows := s.buildRows(labelFace, comboFace, valueFace, boxWidth, boxHeight)
	panel.AddChild(rows)
	rows.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding: &widget.Insets{
			Left: s.metrics.panelPad,
			Top:  s.metrics.panelPad + s.metrics.hintH + s.metrics.sectionGap,
		},
	}
	return panel
}

func (s *UI) buildRows(
	labelFace, comboFace, valueFace *text.Face, boxWidth, boxHeight int,
) *widget.Container {
	rows := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(s.metrics.rowGap),
		)),
	)

	switch s.tab {
	case tabAV:
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsBGMVolume,
				s.valueSlider(
					valueFace,
					0,
					1,
					s.localBGMVolume,
					formatPercent,
					func(v float64) {
						s.localBGMVolume = v
						// 拖动时立即试听，取消/返回时会由 Reset 恢复已保存音量。
						audio.SetBGMVolume(v)
					},
				),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsEffectsVolume,
				s.valueSlider(
					valueFace,
					0,
					1,
					s.localEffectsVolume,
					formatPercent,
					func(v float64) {
						s.localEffectsVolume = v
						audio.SetEffectsVolume(v)
					},
				),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsHitEffects,
				s.switchControl(&s.localHitEffects),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsDamageNumbers,
				s.switchControl(&s.localDamageNumbers),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsWakeLength,
				s.valueSlider(
					valueFace,
					config.WakeTrailLengthMin,
					config.WakeTrailLengthMax,
					s.localWake.Length,
					formatScale,
					func(v float64) { s.localWake.Length = v },
				),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsWakeWidth,
				s.valueSlider(
					valueFace,
					config.WakeTrailWidthMin,
					config.WakeTrailWidthMax,
					s.localWake.Width,
					formatScale,
					func(v float64) { s.localWake.Width = v },
				),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsWakeOpacity,
				s.valueSlider(
					valueFace,
					config.WakeTrailOpacityMin,
					config.WakeTrailOpacityMax,
					s.localWake.Opacity,
					formatPercent,
					func(v float64) { s.localWake.Opacity = v },
				),
				labelFace,
			),
		)
	case tabDebug:
		s.buildDebugRows(rows, labelFace, comboFace)
	default:
		rows.AddChild(s.settingRow(i18n.MsgSettingsSpeed, s.speedCombo(comboFace, boxWidth, boxHeight), labelFace))
		rows.AddChild(
			s.settingRow(i18n.MsgSettingsLanguage, s.languageCombo(boxWidth, boxHeight), labelFace),
		)
		rows.AddChild(
			s.settingRow(i18n.MsgSettingsAI, s.strategyCombo(comboFace, boxWidth, boxHeight), labelFace),
		)
		// 布尔开关连成一组放在下拉之后，避免单个开关夹在两个下拉中间。
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsLandAirfield,
				s.switchControl(&s.localLand),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsFogOfWar,
				s.switchControl(&s.localFog),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsMinimap,
				s.switchControl(&s.localMinimap),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsRamming,
				s.switchControl(&s.localRam),
				labelFace,
			),
		)
		rows.AddChild(
			s.settingRow(
				i18n.MsgSettingsShipState,
				s.switchControl(&s.localShipState),
				labelFace,
			),
		)
	}

	return rows
}

func (s *UI) settingRow(
	labelMsg i18n.MessageID,
	control widget.PreferredSizeLocateableWidget,
	labelFace *text.Face,
) *widget.Container {
	row := widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(
			s.metrics.panelW-2*s.metrics.panelPad,
			s.metrics.rowH,
		)),
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(colorRowBg)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	label := newLabel(i18n.Text(labelMsg), labelFace, colorx.White)
	row.AddChild(label)
	label.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding:            &widget.Insets{Left: s.metrics.rowPadX},
	}
	row.AddChild(control)
	control.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding:            &widget.Insets{Right: s.metrics.rowPadX},
	}
	return row
}

func (s *UI) speedCombo(face *text.Face, boxWidth, boxHeight int) *widget.ComboButton {
	selectedIndex := s.speedOptionIndex()
	if selectedIndex < 0 {
		selectedIndex = 1
	}
	entries := make([]settingsMenuEntry, len(speedOptions))
	for idx, option := range speedOptions {
		entries[idx] = settingsMenuEntry{
			label:    i18n.Text(option.Label),
			selected: idx == selectedIndex,
		}
	}
	return s.newSettingsCombo(
		i18n.Text(speedOptions[selectedIndex].Label),
		face,
		entries,
		boxWidth,
		boxHeight,
		func(idx int) string {
			s.selectSpeed(speedOptions[idx].Value)
			return i18n.Text(speedOptions[idx].Label)
		},
	)
}

// languageCombo 构建语言下拉；每一行和关闭态都使用该语言自己的字体，避免繁中 / 日文缺字。
func (s *UI) languageCombo(boxWidth, boxHeight int) *widget.ComboButton {
	langs := i18n.SupportedLanguages()
	entries := make([]settingsMenuEntry, len(langs))
	for idx, lang := range langs {
		entries[idx] = settingsMenuEntry{
			label:    lang.NativeName(),
			face:     s.languageNameFace(lang),
			selected: lang == s.localLanguage,
		}
	}
	return s.newSettingsCombo(
		s.localLanguage.NativeName(),
		s.languageNameFace(s.localLanguage),
		entries,
		boxWidth,
		boxHeight,
		func(idx int) string {
			s.selectLanguage(langs[idx])
			// 语言切换要重建整页字体，菜单不必原地刷新。
			s.pendingRebuild = true
			return langs[idx].NativeName()
		},
	)
}

// languageNameFace 返回语言自称应使用的字体：简体中文楷体、繁体中文 jf open 粉圓、英文 JetBrains、俄文 Golos、日文 Zen Kaku。
func (s *UI) languageNameFace(lang i18n.Language) *text.Face {
	return newFace(s.metrics.buttonSize, font.ForLanguage(lang, font.Kai))
}

// switchControl 构建布尔开关：透明点击热区负责单击切换，轨道与圆点由 DrawOverlay 画在
// 共享 EbitenUI 之上，保证展开其他下拉时不会被盖住。
func (s *UI) switchControl(flag *bool) *widget.Button {
	_, _, hitW, hitH := switchMetricsFor(s.metrics.scale)
	transparent := image.NewNineSliceColor(color.RGBA{})
	button := widget.NewButton(
		widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(hitW, hitH)),
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle: transparent, Hover: transparent, Pressed: transparent,
		}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
			if flag != nil {
				*flag = !*flag
			}
		}),
	)
	s.switches = append(s.switches, settingsSwitch{button: button, on: flag})
	return button
}

func (s *UI) valueSlider(
	face *text.Face,
	minValue, maxValue, current float64,
	format func(float64) string,
	apply func(float64),
) *widget.Container {
	valueLabel := newLabel(format(current), face, colorAccent)
	valueLabel.GetWidget().LayoutData = widget.RowLayoutData{
		Position: widget.RowLayoutPositionCenter,
		MaxWidth: s.metrics.valueW,
	}
	valueLabel.GetWidget().MinWidth = s.metrics.valueW
	valueLabel.GetWidget().MinHeight = s.metrics.controlH

	handle := &widget.ButtonImage{
		Idle:    image.NewBorderedNineSliceColor(colorAccent, colorx.White, 1),
		Hover:   image.NewBorderedNineSliceColor(colorx.White, colorAccent, 1),
		Pressed: image.NewBorderedNineSliceColor(colorAccent, colorx.Black, 1),
	}
	track := &widget.SliderTrackImage{
		Idle: image.NewBorderedNineSliceColor(
			color.RGBA{R: 45, G: 40, B: 33, A: 255}, color.RGBA{R: 130, G: 112, B: 82, A: 255}, 1,
		),
		Hover: image.NewBorderedNineSliceColor(
			color.RGBA{R: 62, G: 54, B: 42, A: 255}, colorAccent, 1,
		),
	}
	slider := widget.NewSlider(
		widget.SliderOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(s.metrics.sliderW, s.metrics.handle),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
				MaxWidth: s.metrics.sliderW,
			}),
		),
		widget.SliderOpts.MinMax(
			int(math.Round(minValue*100)),
			int(math.Round(maxValue*100)),
		),
		widget.SliderOpts.InitialCurrent(int(math.Round(current*100))),
		widget.SliderOpts.MinHandleSize(s.metrics.handle),
		widget.SliderOpts.FixedHandleSize(s.metrics.handle),
		widget.SliderOpts.Images(track, handle),
		widget.SliderOpts.ChangedHandler(func(args *widget.SliderChangedEventArgs) {
			value := float64(args.Current) / 100
			apply(value)
			valueLabel.Label = format(value)
		}),
	)

	control := widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(
			s.metrics.sliderW+s.metrics.valueGap+s.metrics.valueW,
			s.metrics.controlH,
		)),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(s.metrics.valueGap),
		)),
	)
	control.AddChild(slider)
	control.AddChild(valueLabel)
	return control
}

func formatScale(value float64) string { return fmt.Sprintf("%.2f×", value) }

func formatPercent(value float64) string { return fmt.Sprintf("%.0f%%", value*100) }

func (s *UI) buildFooter(face *text.Face) *widget.Container {
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(int(math.Round(14*s.metrics.scale))),
		)),
	)
	row.AddChild(s.footerButton(i18n.MsgSettingsReset, face, false, func() {
		s.openResetConfirm()
	}))
	row.AddChild(s.footerButton(i18n.MsgSettingsCancel, face, false, func() {
		s.backPressed = true
	}))
	row.AddChild(s.footerButton(i18n.MsgSettingsSave, face, true, func() {
		s.save()
	}))
	return row
}

func (s *UI) footerButton(
	labelMsg i18n.MessageID,
	face *text.Face,
	primary bool,
	clicked func(),
) *widget.Button {
	idle := color.RGBA{R: 26, G: 23, B: 19, A: 240}
	hover := color.RGBA{R: 48, G: 42, B: 34, A: 255}
	pressed := color.RGBA{R: 18, G: 16, B: 14, A: 255}
	textColor := &widget.ButtonTextColor{
		Idle: colorx.White, Hover: colorx.Gold, Pressed: colorx.Silver, Disabled: colorMuted,
	}
	if primary {
		idle, hover, pressed = colorSelBg, color.RGBA{
			R: 218,
			G: 190,
			B: 132,
			A: 255,
		}, color.RGBA{
			R: 160,
			G: 132,
			B: 76,
			A: 255,
		}
		textColor = &widget.ButtonTextColor{
			Idle: colorx.Black, Hover: colorx.Black, Pressed: colorx.Black, Disabled: colorMuted,
		}
	}
	return widget.NewButton(
		widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(
			int(math.Round(120*s.metrics.scale)),
			s.metrics.footerH,
		)),
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle:    image.NewBorderedNineSliceColor(idle, colorAccent, 1),
			Hover:   image.NewBorderedNineSliceColor(hover, colorAccent, 1),
			Pressed: image.NewBorderedNineSliceColor(pressed, colorAccent, 1),
		}),
		widget.ButtonOpts.Text(i18n.Text(labelMsg), face, textColor),
		widget.ButtonOpts.TextPadding(&widget.Insets{
			Left: int(math.Round(20 * s.metrics.scale)), Right: int(math.Round(20 * s.metrics.scale)),
			Top: int(math.Round(8 * s.metrics.scale)), Bottom: int(math.Round(8 * s.metrics.scale)),
		}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
			clicked()
		}),
	)
}

// openResetConfirm 打开恢复默认的二次确认弹窗。没有窗口宿主时直接执行恢复。
func (s *UI) openResetConfirm() {
	if s.confirmWindow != nil {
		return
	}
	if s.windowHost == nil {
		s.restoreDefaults()
		return
	}

	screen := layout.NewScreenLayout()
	sw, sh := screen.Width, screen.Height
	if sw <= 0 || sh <= 0 {
		sw, sh = 1280, 720
	}
	scale := s.metrics.scale
	if scale <= 0 {
		scale = 1
	}
	pad := int(math.Round(26 * scale))
	gap := int(math.Round(16 * scale))
	maxCardW := sw - int(math.Round(48*scale))
	if maxCardW < 240 {
		maxCardW = sw - 16
	}
	cardW := min(int(math.Round(560*scale)), maxCardW)

	titleFace := newFace(s.metrics.sectionSize, font.LocalizedUI(font.Hang))
	labelFace := newFace(s.metrics.labelSize, font.LocalizedUI(font.Kai))
	buttonFace := newFace(s.metrics.buttonSize, font.LocalizedUI(font.Kai))

	card := widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(cardW, 0)),
		widget.ContainerOpts.BackgroundImage(
			image.NewBorderedNineSliceColor(colorCardBg, colorAccent, 2),
		),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Padding(&widget.Insets{
				Left: pad, Right: pad, Top: pad, Bottom: pad,
			}),
			widget.RowLayoutOpts.Spacing(gap),
		)),
	)
	card.AddChild(newLabel(i18n.Text(i18n.MsgSettingsResetTitle), titleFace, colorAccent))
	card.AddChild(newWrappedLabel(
		i18n.Text(i18n.MsgSettingsResetMessage),
		labelFace,
		colorx.White,
		float64(cardW-2*pad),
	))

	buttonRow := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(int(math.Round(14*s.metrics.scale))),
		)),
	)
	buttonRow.AddChild(s.footerButton(i18n.MsgSettingsCancel, buttonFace, false, func() {
		s.closeConfirm()
	}))
	buttonRow.AddChild(s.footerButton(i18n.MsgSettingsConfirmReset, buttonFace, true, func() {
		s.restoreDefaults()
	}))
	buttonArea := widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(cardW-2*pad, s.metrics.footerH),
		),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	buttonArea.AddChild(buttonRow)
	buttonRow.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionCenter,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
	}
	card.AddChild(buttonArea)

	overlay := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(
			image.NewNineSliceColor(color.RGBA{A: 170}),
		),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	overlay.AddChild(card)
	card.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionCenter,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
	}

	win := widget.NewWindow(
		widget.WindowOpts.Contents(overlay),
		widget.WindowOpts.Modal(),
		widget.WindowOpts.CloseMode(widget.NONE),
		widget.WindowOpts.Location(stdimg.Rect(0, 0, sw, sh)),
	)
	s.confirmWindow = win
	s.windowHost.AddWindow(win)
}

// closeConfirm 关闭确认弹窗，底层设置页保持原状。
func (s *UI) closeConfirm() {
	if s.confirmWindow == nil {
		return
	}
	s.confirmWindow.Close()
	s.confirmWindow = nil
}

// restoreDefaults 把全部设置恢复为默认值并立即保存，随后关闭设置页。
func (s *UI) restoreDefaults() {
	s.closeConfirm()
	defaults := config.NewDefaultGameSettings()
	config.G = defaults
	s.loadFromSettings(defaults)
	s.applyAudioVolumes()
	_ = config.SaveGameSettings()
	s.backPressed = true
}

func (s *UI) save() {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	config.G.SpeedMultiplier = s.localValue
	config.G.Language = string(s.localLanguage)
	config.G.SetBGMVolume(s.localBGMVolume)
	config.G.SetEffectsVolume(s.localEffectsVolume)
	config.G.AI = s.localAI
	config.G.EnableFogOfWar = s.localFog
	config.G.EnableMinimap = s.localMinimap
	config.G.EnableRamming = s.localRam
	config.G.EnableLandAirfield = s.localLand
	config.G.DisplayHitEffects = s.localHitEffects
	config.G.DisplayDamageNumber = s.localDamageNumbers
	config.G.ForceDisplayState = s.localShipState
	config.G.WakeTrail = s.localWake.Normalize()
	s.applyDebugFlags()
	s.applyAudioVolumes()
	_ = config.SaveGameSettings()
	s.backPressed = true
}

// applyAudioVolumes 把本地音量同步到音频层；进入/重置/保存设置时调用。
func (s *UI) applyAudioVolumes() {
	audio.SetBGMVolume(s.localBGMVolume)
	audio.SetEffectsVolume(s.localEffectsVolume)
}

type strategyOption struct {
	label i18n.MessageID
	flag  *bool
}

func closedControlWidth(comboFace text.Face, buttonSize int) int {
	labels := []string{"5/5"}
	for _, option := range speedOptions {
		labels = append(labels, i18n.Text(option.Label))
	}
	widest := 0
	for _, label := range labels {
		width := int(text.Advance(label, comboFace) + 0.5)
		if width > widest {
			widest = width
		}
	}
	for _, lang := range i18n.SupportedLanguages() {
		face := *newFace(buttonSize, font.ForLanguage(lang, font.Kai))
		widest = max(widest, int(text.Advance(lang.NativeName(), face)+0.5))
	}
	return widest + controlPadX
}

// strategyCombo 构建 AI 策略多选面板：每行独立开关，菜单保持展开，关闭态显示已启用的策略数。
func (s *UI) strategyCombo(face *text.Face, boxWidth, boxHeight int) *widget.ComboButton {
	options := []strategyOption{
		{i18n.MsgAIStrategyAttack, &s.localAI.Attack},
		{i18n.MsgAIStrategyDefend, &s.localAI.Defend},
		{i18n.MsgAIStrategyCounter, &s.localAI.Counter},
		{i18n.MsgAIStrategyRaid, &s.localAI.Raid},
		{i18n.MsgAIStrategyScout, &s.localAI.Scout},
	}
	widest := 0
	for _, option := range options {
		widest = max(widest, int(text.Advance(i18n.Text(option.label), *face)+0.5))
	}
	rowWidth := settingsMenuRowWidth(widest, s.metrics.buttonSize)
	rows := make([]*widget.Button, 0, len(options))
	var combo *widget.ComboButton
	for _, option := range options {
		option := option
		rowColor := menuRowTextColor(*option.flag)
		var row *widget.Button
		row = widget.NewButton(
			widget.ButtonOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(rowWidth, boxHeight),
			),
			widget.ButtonOpts.Image(menuRowImage(*option.flag)),
			widget.ButtonOpts.Text(i18n.Text(option.label), face, rowColor),
			widget.ButtonOpts.TextPadding(&widget.Insets{
				Left: menuRowTextPadX, Right: menuRowTextPadX, Top: 8, Bottom: 8,
			}),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
				*option.flag = !*option.flag
				row.SetImage(menuRowImage(*option.flag))
				rowColor.Idle = colorx.White
				if *option.flag {
					rowColor.Idle = colorx.Gold
				}
				if combo != nil {
					combo.SetLabel(s.strategySummary())
				}
			}),
		)
		rows = append(rows, row)
	}
	menu := newSettingsPopover(rows, boxWidth)
	combo = widget.NewComboButton(
		widget.ComboButtonOpts.Content(menu),
		widget.ComboButtonOpts.ButtonOpts(newComboButtonOpts(s.strategySummary(), face, boxWidth, boxHeight)...),
	)
	s.combos = append(s.combos, settingsCombo{button: combo, popover: menu})
	return combo
}

func (s *UI) strategySummary() string {
	selected := 0
	for _, option := range []strategyOption{
		{i18n.MsgAIStrategyAttack, &s.localAI.Attack},
		{i18n.MsgAIStrategyDefend, &s.localAI.Defend},
		{i18n.MsgAIStrategyCounter, &s.localAI.Counter},
		{i18n.MsgAIStrategyRaid, &s.localAI.Raid},
		{i18n.MsgAIStrategyScout, &s.localAI.Scout},
	} {
		if option.flag != nil && *option.flag {
			selected++
		}
	}
	return fmt.Sprintf("%d/%d", selected, strategyCount)
}

func menuRowImage(selected bool) *widget.ButtonImage {
	if selected {
		on := image.NewNineSliceColor(color.RGBA{R: 76, G: 65, B: 47, A: 255})
		return &widget.ButtonImage{Idle: on, Hover: on, Pressed: on}
	}
	idle := image.NewNineSliceColor(color.RGBA{R: 20, G: 22, B: 25, A: 250})
	hover := image.NewNineSliceColor(color.RGBA{R: 45, G: 42, B: 35, A: 255})
	return &widget.ButtonImage{Idle: idle, Hover: hover, Pressed: hover}
}

// settingsCombo 记录一个下拉按钮和它的浮层，绘制层据此判断按钮是否被展开的菜单盖住。
type settingsCombo struct {
	button  *widget.ComboButton
	popover *settingsPopover
}

// settingsMenuEntry 是下拉菜单的一行；face 为空时沿用关闭态字体（语言行需要各自语言的字体）。
type settingsMenuEntry struct {
	label    string
	face     *text.Face
	selected bool
}

// settingsMenuRowWidth 返回菜单行宽度：最长选项文字宽 + 行内边距 + 约一个半字符的额外留白。
func settingsMenuRowWidth(textWidth, textSize int) int {
	return textWidth + 2*menuRowTextPadX + settingsMenuExtraPad(textSize)
}

// settingsMenuExtraPad 返回菜单在最长文案之外额外留出的宽度（约一个半字符）。
func settingsMenuExtraPad(textSize int) int {
	return int(math.Round(1.5 * float64(textSize)))
}

// settingsMenuRowWidthFor 量出这批选项里最宽的文案，返回菜单行宽度；没有可量字体的行跳过。
func settingsMenuRowWidthFor(entries []settingsMenuEntry, face *text.Face, textSize int) int {
	widest := 0
	for _, entry := range entries {
		entryFace := face
		if entry.face != nil {
			entryFace = entry.face
		}
		if entryFace == nil {
			continue
		}
		widest = max(widest, int(text.Advance(entry.label, *entryFace)+0.5))
	}
	return settingsMenuRowWidth(widest, textSize)
}

// settingsPopover 是下拉浮层的定位包装：菜单按文案自适应宽度，在按钮下方水平居中，
// 并在 ComboButton 自带的 2px 基础上再下移 4px，凑成 6px 间隙。
type settingsPopover struct {
	*widget.Container
	// anchorWidth 是触发按钮宽度，用来把比按钮窄的菜单居中挂在按钮下方。
	anchorWidth int
}

// PreferredSize 用卡片实际尺寸加额外间隙，交给 ComboButton 计算内容矩形。
// 行高由字体和 TextPadding 决定（可能比 boxHeight 高），这里不写死公式。
func (p *settingsPopover) PreferredSize() (int, int) {
	w, h := p.Container.PreferredSize()
	return w, h + settingsMenuExtraGap
}

// SetLocation 把卡片摆到按钮下方并水平居中；菜单比按钮宽时向两侧对称伸出。
func (p *settingsPopover) SetLocation(rect stdimg.Rectangle) {
	w, h := p.Container.PreferredSize()
	min := stdimg.Point{
		X: rect.Min.X + (p.anchorWidth-w)/2,
		Y: rect.Min.Y + settingsMenuExtraGap,
	}
	p.Container.SetLocation(stdimg.Rectangle{
		Min: min,
		Max: min.Add(stdimg.Point{X: w, Y: h}),
	})
}

// newSettingsPopover 构建统一下拉浮层：1px 黑色外框 + 2px 金色描边 + 深色底，
// 行按垂直列表排布，左右各留 2px 露出描边。
func newSettingsPopover(rows []*widget.Button, anchorWidth int) *settingsPopover {
	card := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(
			image.NewBorderedNineSliceColor(colorMenuBg, colorAccent, 2),
		),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Padding(&widget.Insets{
				Left: settingsMenuPadX, Right: settingsMenuPadX,
				Top: settingsMenuPadY, Bottom: settingsMenuPadY,
			}),
		)),
	)
	for _, row := range rows {
		card.AddChild(row)
	}
	frame := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(colorMenuFrame)),
		// 1px 黑色外框用布局内边距留出来：PreferredSize 会把这段算进去，
		// 卡片不会被外框裁掉 2px。
		widget.ContainerOpts.Layout(widget.NewAnchorLayout(
			widget.AnchorLayoutOpts.Padding(&widget.Insets{
				Left: settingsMenuFrame, Top: settingsMenuFrame,
				Right: settingsMenuFrame, Bottom: settingsMenuFrame,
			}),
		)),
	)
	frame.AddChild(card)
	card.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		StretchHorizontal:  true,
		StretchVertical:    true,
	}
	return &settingsPopover{Container: frame, anchorWidth: anchorWidth}
}

// newSettingsCombo 构建统一风格的单选下拉：关闭态显示 label，展开后是浮层菜单。
// pick 返回选择后的关闭态文案；返回空串表示由调用方自行更新（语言切换会整页重建）。
func (s *UI) newSettingsCombo(
	label string,
	face *text.Face,
	entries []settingsMenuEntry,
	boxWidth, boxHeight int,
	pick func(idx int) string,
) *widget.ComboButton {
	type menuRow struct {
		button *widget.Button
		color  *widget.ButtonTextColor
	}
	rowWidth := settingsMenuRowWidthFor(entries, face, s.metrics.buttonSize)
	rows := make([]*widget.Button, 0, len(entries))
	handles := make([]menuRow, 0, len(entries))
	var combo *widget.ComboButton
	for idx := range entries {
		idx := idx
		entry := entries[idx]
		rowFace := face
		if entry.face != nil {
			rowFace = entry.face
		}
		rowColor := menuRowTextColor(entry.selected)
		row := widget.NewButton(
			widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(rowWidth, boxHeight)),
			widget.ButtonOpts.Image(menuRowImage(entry.selected)),
			widget.ButtonOpts.Text(entry.label, rowFace, rowColor),
			widget.ButtonOpts.TextPadding(&widget.Insets{
				Left: menuRowTextPadX, Right: menuRowTextPadX, Top: 8, Bottom: 8,
			}),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
				if combo != nil {
					combo.ContentVisible = false
				}
				// 不重建整页时也要把选中行的高亮挪到新选项，否则下次展开还指着旧值。
				for ridx := range handles {
					on := ridx == idx
					handles[ridx].button.SetImage(menuRowImage(on))
					handles[ridx].color.Idle = colorx.White
					if on {
						handles[ridx].color.Idle = colorx.Gold
					}
				}
				if pick == nil {
					return
				}
				if next := pick(idx); next != "" && combo != nil {
					combo.SetLabel(next)
				}
			}),
		)
		rows = append(rows, row)
		handles = append(handles, menuRow{button: row, color: rowColor})
	}
	menu := newSettingsPopover(rows, boxWidth)
	combo = widget.NewComboButton(
		widget.ComboButtonOpts.Content(menu),
		widget.ComboButtonOpts.ButtonOpts(newComboButtonOpts(label, face, boxWidth, boxHeight)...),
	)
	s.combos = append(s.combos, settingsCombo{button: combo, popover: menu})
	return combo
}

// newComboButtonOpts 返回所有下拉按钮共用的外观：同款三态描边、文字内边距和最小尺寸。
func newComboButtonOpts(label string, face *text.Face, boxWidth, boxHeight int) []widget.ButtonOpt {
	return []widget.ButtonOpt{
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(boxWidth, boxHeight),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{MaxWidth: boxWidth, MaxHeight: boxHeight}),
		),
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle: image.NewBorderedNineSliceColor(
				color.RGBA{R: 20, G: 22, B: 25, A: 250}, colorAccent, 2,
			),
			Hover: image.NewBorderedNineSliceColor(
				color.RGBA{R: 45, G: 42, B: 35, A: 255}, colorx.Silver, 2,
			),
			Pressed: image.NewBorderedNineSliceColor(
				color.RGBA{R: 12, G: 14, B: 17, A: 255}, colorx.Silver, 2,
			),
		}),
		widget.ButtonOpts.Text(label, face, &widget.ButtonTextColor{
			Idle: colorx.White, Hover: colorx.White, Pressed: colorx.White,
			Disabled: colorMuted,
		}),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: 18, Right: 18, Top: 8, Bottom: 8}),
	}
}

// menuRowTextColor 返回菜单行文字颜色：选中行金色，其余白色，悬停统一提亮成金色。
func menuRowTextColor(selected bool) *widget.ButtonTextColor {
	idle := colorx.White
	if selected {
		idle = colorx.Gold
	}
	return &widget.ButtonTextColor{
		Idle: idle, Hover: colorx.Gold, Pressed: colorx.Gold,
		Disabled: colorMuted,
	}
}

// DrawOverlay 在共享 EbitenUI 绘制之后补画开关与展开态描边。
// 有下拉菜单展开时，被菜单盖住的按钮不再补画，否则会画到浮层上面。
func (s *UI) DrawOverlay(screen *ebiten.Image) {
	if s.confirmWindow != nil {
		return
	}
	openRects := make([]stdimg.Rectangle, 0, 1)
	for _, combo := range s.combos {
		if combo.button == nil || !combo.button.ContentVisible {
			continue
		}
		if combo.popover != nil {
			openRects = append(openRects, combo.popover.GetWidget().Rect)
		}
		rect := combo.button.GetWidget().Rect
		if rect.Dx() <= 0 || rect.Dy() <= 0 {
			continue
		}
		vector.StrokeRect(
			screen,
			float32(rect.Min.X), float32(rect.Min.Y),
			float32(rect.Dx()), float32(rect.Dy()),
			1.5, colorx.Silver, false,
		)
	}
	for _, sw := range s.switches {
		if sw.button == nil {
			continue
		}
		rect := sw.button.GetWidget().Rect
		if rect.Dx() <= 0 || rect.Dy() <= 0 || coveredByRects(rect, openRects) {
			continue
		}
		s.drawSwitch(screen, sw)
	}
}

// settingsSwitch 记录一个布尔开关：透明按钮负责点击，轨道与圆点由 DrawOverlay 绘制。
type settingsSwitch struct {
	button *widget.Button
	on     *bool
}

// switchMetricsFor 返回开关轨道与点击热区的像素尺寸。
func switchMetricsFor(scale float64) (trackW, trackH, hitW, hitH int) {
	scale = max(scale, 0.1)
	trackW = int(math.Round(switchTrackWidth * scale))
	trackH = int(math.Round(switchTrackHeight * scale))
	hitW = trackW + 2*int(math.Round(switchTrackPadX*scale))
	hitH = trackH + 2*int(math.Round(switchTrackPadY*scale))
	return
}

// centeredRect 返回在 outer 内居中的 sizeW×sizeH 矩形；outer 更小时退回 outer。
func centeredRect(outer stdimg.Rectangle, sizeW, sizeH int) stdimg.Rectangle {
	if sizeW > outer.Dx() {
		sizeW = outer.Dx()
	}
	if sizeH > outer.Dy() {
		sizeH = outer.Dy()
	}
	min := stdimg.Point{
		X: outer.Min.X + (outer.Dx()-sizeW)/2,
		Y: outer.Min.Y + (outer.Dy()-sizeH)/2,
	}
	return stdimg.Rect(min.X, min.Y, min.X+sizeW, min.Y+sizeH)
}

// switchKnobCenter 返回圆点圆心：关在轨道左端半圆中心，开在右端半圆中心。
func switchKnobCenter(track stdimg.Rectangle, on bool) (float64, float64) {
	centerY := float64(track.Min.Y) + float64(track.Dy())/2
	if on {
		return float64(track.Max.X) - float64(track.Dy())/2, centerY
	}
	return float64(track.Min.X) + float64(track.Dy())/2, centerY
}

// switchKnobRadius 返回圆点半径：轨道高度的一半再留 3px 边距。
func switchKnobRadius(track stdimg.Rectangle) float64 {
	return max(float64(track.Dy())/2-3, 1)
}

// drawSwitch 绘制一个开关：胶囊轨道 + 圆点；悬停提亮描边，按下时圆点略缩。
func (s *UI) drawSwitch(screen *ebiten.Image, sw settingsSwitch) {
	if sw.button == nil {
		return
	}
	hit := sw.button.GetWidget().Rect
	if hit.Dx() <= 0 || hit.Dy() <= 0 {
		return
	}
	trackW, trackH, _, _ := switchMetricsFor(s.metrics.scale)
	track := centeredRect(hit, trackW, trackH)
	on := sw.on != nil && *sw.on

	cursorX, cursorY := ebiten.CursorPosition()
	hovered := stdimg.Pt(cursorX, cursorY).In(hit)
	pressed := hovered && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)

	fill, edge, knob := colorSwitchOffBg, colorSwitchOffEdge, colorSwitchKnobOff
	if on {
		fill, edge, knob = colorSwitchOnBg, colorSwitchOnEdge, colorSwitchKnobOn
	}
	if hovered {
		edge = colorx.White
	}
	theme.FillRoundedRect(
		screen,
		float64(track.Min.X), float64(track.Min.Y),
		float64(track.Dx()), float64(track.Dy()),
		float64(track.Dy())/2,
		fill, edge, 1.5,
	)
	radius := switchKnobRadius(track)
	if pressed {
		radius = max(radius-1, 1)
	}
	centerX, centerY := switchKnobCenter(track, on)
	vector.DrawFilledCircle(
		screen, float32(centerX), float32(centerY), float32(radius), knob, true,
	)
}

// coveredByRects 判断按钮矩形是否与任一浮层矩形相交。
func coveredByRects(rect stdimg.Rectangle, rects []stdimg.Rectangle) bool {
	for _, r := range rects {
		if rect.Overlaps(r) {
			return true
		}
	}
	return false
}
