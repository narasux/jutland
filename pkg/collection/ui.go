package collection

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	uiImage "github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/pkg/browser"

	"github.com/narasux/jutland/pkg/i18n"
	objRef "github.com/narasux/jutland/pkg/mission/object/reference"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/font"
	bgImg "github.com/narasux/jutland/pkg/resources/images/background"
	planeImg "github.com/narasux/jutland/pkg/resources/images/plane"
	shipImg "github.com/narasux/jutland/pkg/resources/images/ship"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/layout"
)

type shipClassFilter string

type collectionCategory int

const (
	collectionCategoryShip collectionCategory = iota
	collectionCategoryPlane
)

const (
	shipClassAll        shipClassFilter = "all"
	shipClassCarrier    shipClassFilter = "carrier"
	shipClassAmphibs    shipClassFilter = "amphibs"
	shipClassBattleship shipClassFilter = "battleship"
	shipClassCruiser    shipClassFilter = "cruiser"
	shipClassDestroyer  shipClassFilter = "destroyer"
	shipClassFrigate    shipClassFilter = "frigate"
	shipClassTorpedo    shipClassFilter = "torpedo_boat"
	shipClassSubmarine  shipClassFilter = "submarine"
	shipClassCargo      shipClassFilter = "cargo"
	shipClassHospital   shipClassFilter = "hospital"
	shipClassRepair     shipClassFilter = "repair"
	shipClassSpecial    shipClassFilter = "special"
)

func (f shipClassFilter) display() string {
	switch f {
	case shipClassCarrier:
		return i18n.Text(i18n.MsgShipTypeCarrier)
	case shipClassAmphibs:
		return i18n.Text(i18n.MsgShipTypeAmphibs)
	case shipClassBattleship:
		return i18n.Text(i18n.MsgShipTypeBattleship)
	case shipClassCruiser:
		return i18n.Text(i18n.MsgShipTypeCruiser)
	case shipClassDestroyer:
		return i18n.Text(i18n.MsgShipTypeDestroyer)
	case shipClassFrigate:
		return i18n.Text(i18n.MsgShipTypeFrigate)
	case shipClassTorpedo:
		return i18n.Text(i18n.MsgShipTypeTorpedoBoat)
	case shipClassSubmarine:
		return i18n.Text(i18n.MsgShipTypeSubmarine)
	case shipClassCargo:
		return i18n.Text(i18n.MsgShipTypeCargo)
	case shipClassHospital:
		return i18n.Text(i18n.MsgShipTypeHospital)
	case shipClassRepair:
		return i18n.Text(i18n.MsgShipTypeRepair)
	case shipClassSpecial:
		return i18n.Text(i18n.MsgCollectionSpecial)
	default:
		return i18n.Text(i18n.MsgCollectionAll)
	}
}

var shipClassFilters = []shipClassFilter{
	shipClassAll, shipClassCarrier, shipClassAmphibs, shipClassBattleship, shipClassCruiser,
	shipClassDestroyer, shipClassFrigate, shipClassSubmarine, shipClassTorpedo, shipClassCargo,
	shipClassHospital, shipClassRepair, shipClassSpecial,
}

type historicalFilter string

const (
	historicalFilterAll        historicalFilter = "all"
	historicalFilterReal       historicalFilter = "real"
	historicalFilterIncomplete historicalFilter = "incomplete"
	historicalFilterPrototype  historicalFilter = "prototype"
	historicalFilterLimited    historicalFilter = "limited"
	historicalFilterPaper      historicalFilter = "paper"
	historicalFilterFictional  historicalFilter = "fictional"
)

func (f historicalFilter) display() string {
	switch f {
	case historicalFilterReal:
		return i18n.Text(i18n.MsgCollectionHistoricalReal)
	case historicalFilterIncomplete:
		return i18n.Text(i18n.MsgCollectionHistoricalIncomplete)
	case historicalFilterPrototype:
		return i18n.Text(i18n.MsgCollectionHistoricalPrototype)
	case historicalFilterLimited:
		return i18n.Text(i18n.MsgCollectionHistoricalLimited)
	case historicalFilterPaper:
		return i18n.Text(i18n.MsgCollectionHistoricalPaper)
	case historicalFilterFictional:
		return i18n.Text(i18n.MsgCollectionHistoricalFictional)
	default:
		return i18n.Text(i18n.MsgCollectionAll)
	}
}

var shipHistoricalFilters = []historicalFilter{
	historicalFilterAll, historicalFilterReal, historicalFilterIncomplete,
	historicalFilterPaper, historicalFilterFictional,
}

var planeHistoricalFilters = []historicalFilter{
	historicalFilterAll, historicalFilterReal, historicalFilterPrototype,
	historicalFilterLimited, historicalFilterPaper, historicalFilterFictional,
}

func historicalFiltersFor(category collectionCategory) []historicalFilter {
	if category == collectionCategoryPlane {
		return planeHistoricalFilters
	}
	return shipHistoricalFilters
}

type planeTypeFilter string

const (
	planeTypeAll        planeTypeFilter = "all"
	planeTypeFighter    planeTypeFilter = "fighter"
	planeTypeMultirole  planeTypeFilter = "multirole"
	planeTypeDive       planeTypeFilter = "dive_bomber"
	planeTypeLevel      planeTypeFilter = "level_bomber"
	planeTypeTorpedo    planeTypeFilter = "torpedo_bomber"
	planeTypeHelicopter planeTypeFilter = "helicopter"
	planeTypeAttacker   planeTypeFilter = "attacker"
	planeTypeScout      planeTypeFilter = "scout"
	planeTypeOther      planeTypeFilter = "other"
)

func (f planeTypeFilter) display() string {
	switch f {
	case planeTypeFighter:
		return i18n.Text(i18n.MsgPlaneTypeFighter)
	case planeTypeMultirole:
		return i18n.Text(i18n.MsgPlaneTypeMultirole)
	case planeTypeDive:
		return i18n.Text(i18n.MsgPlaneTypeDiveBomber)
	case planeTypeLevel:
		return i18n.Text(i18n.MsgPlaneTypeLevelBomber)
	case planeTypeTorpedo:
		return i18n.Text(i18n.MsgPlaneTypeTorpedoBomber)
	case planeTypeHelicopter:
		return i18n.Text(i18n.MsgPlaneTypeHelicopter)
	case planeTypeAttacker:
		return i18n.Text(i18n.MsgPlaneTypeAttacker)
	case planeTypeScout:
		return i18n.Text(i18n.MsgPlaneTypeScout)
	case planeTypeOther:
		return i18n.Text(i18n.MsgPlaneTypeOther)
	default:
		return i18n.Text(i18n.MsgCollectionAll)
	}
}

var planeTypeFilters = []planeTypeFilter{
	planeTypeAll, planeTypeFighter, planeTypeMultirole, planeTypeDive, planeTypeLevel, planeTypeTorpedo,
	planeTypeHelicopter, planeTypeAttacker, planeTypeScout, planeTypeOther,
}

type collectionUILayout struct {
	// Blueprint 是舰船页上半部分的主蓝图区域，只负责展示船体图，不塞额外信息。
	Blueprint image.Rectangle
	// Toolbar 是舰船页共用筛选栏。
	Toolbar image.Rectangle
	// PlaneToolbar 是飞机页的专用筛选栏，和舰船页分开计算高度，避免按钮挤压。
	PlaneToolbar image.Rectangle
	// 下面三个卡片组成舰船页下半部分，从左到右分别承载档案、作战能力和来源信息。
	ShipArchive collectionCard
	ShipCombat  collectionCard
	ShipSource  collectionCard
	// 飞机页使用完整宽度的独立视口，卡片按视口高度整体缩放。
	PlaneViewport image.Rectangle
}

type collectionMetrics struct {
	// Scale 是统一缩放因子，所有字号、间距、卡片尺寸都基于它派生。
	Scale       float64
	ToolbarFont float64
	CardTitle   float64
	ShipName    float64
	Body        float64
	History     float64
	RadarLabel  float64
	Tooltip     float64
}

// calculateCollectionMetrics 根据当前分辨率计算图鉴的统一缩放参数。
// 这里故意只放一个总缩放系数，避免字号、卡片、滑条各自漂移后难以维护。
func calculateCollectionMetrics(width, height int) collectionMetrics {
	scale := clampFloat(min(float64(width)/1600, float64(height)/900), 1, 1.30)
	return collectionMetrics{
		Scale: scale, ToolbarFont: 20 * scale, CardTitle: 22 * scale,
		ShipName: 30 * scale, Body: 18 * scale, History: 18 * scale,
		RadarLabel: 14 * scale, Tooltip: 17 * scale,
	}
}

type collectionLink struct {
	// Area 是图鉴中的点击命中区域，Draw 阶段根据它判断是否打开外部链接。
	Area clickableArea
	URL  string
}

type planeLoadoutHit struct {
	PlaneName string
	Area      clickableArea
}

type collectionNameOption struct {
	Name  string
	Label string
}

type truncatedTextHitArea struct {
	Rect  image.Rectangle
	Lines []string
}

type collectionDropdown int

const (
	// 下拉框状态是手动维护的，原因是 EbitenUI 的临时窗口和全局鼠标状态会被图鉴自己的输入层穿透。
	collectionDropdownNone collectionDropdown = iota
	collectionDropdownNation
	collectionDropdownType
	collectionDropdownHistorical
	collectionDropdownName
)

// yearRange 表示年份筛选使用的 [start, end) 左闭右开区间；零值表示不筛选。
type yearRange struct {
	start int
	end   int
}

type yearHandle int

const (
	yearHandleNone yearHandle = iota
	yearHandleStart
	yearHandleEnd
)

// CollectionUI 管理图鉴的整套交互状态。
// 它同时持有筛选条件、飞机首项位置、当前选中对象和本帧重建标记。
// 这样做的目的，是让页面切换只替换根容器，而不是销毁共享 EbitenUI 实例。
type CollectionUI struct {
	drawer *Drawer
	root   widget.Containerer

	width   int
	height  int
	layout  collectionUILayout
	metrics collectionMetrics

	shipBlueprintScale float64

	// planeScaleRatio 是飞机图鉴卡片图片的统一缩放倍率，乘在每架飞机的
	// GetDisplayScale 上，使所有飞机按统一像素/米比例展示，而不是各自填满固定卡片框。
	planeScaleRatio float64

	category collectionCategory

	shipNation     objUnit.Nation
	shipClass      shipClassFilter
	shipHistorical historicalFilter
	shipYears      yearRange
	curShip        string

	planeNation     objUnit.Nation
	planeType       planeTypeFilter
	planeHistorical historicalFilter
	planeYears      yearRange

	planeFirstIndex int
	planeLoadoutIdx map[string]int

	// yearAxisMin / yearAxisMax 是年份选择器的值域上限（yearAxisMax 为开区间端点）。
	yearAxisMin int
	yearAxisMax int

	shipScales       abilityScales
	planeScales      abilityScales
	radarHits        []radarHitArea
	powerHits        []combatPowerHitArea
	textHits         []truncatedTextHitArea
	links            []collectionLink
	planeLoadoutHits []planeLoadoutHit

	planeCanvas     *ebiten.Image
	comboButtons    []*widget.ListComboButton
	tabButtons      map[collectionCategory]*widget.Button
	nationCombo     *widget.ListComboButton
	typeCombo       *widget.ListComboButton
	historicalCombo *widget.ListComboButton
	nameCombo       *widget.ListComboButton
	yearSelector    *widget.Container
	yearDrag        yearHandle
	yearPickerOpen  bool
	planeCount      *widget.Label
	pendingRebuild  bool
	openDropdown    collectionDropdown
	dropdownOffset  int
}

// UI 是游戏图鉴界面的对外别名，保留给 game 包直接持有。
type UI = CollectionUI

// New 创建图鉴界面，供上层以默认绘制器初始化使用。
func New() *UI { return NewCollectionUI() }

// NewCollectionUI 创建图鉴界面。
// drawer 参数允许测试注入更轻量的绘制器；生产代码通常不需要传参。
func NewCollectionUI(drawers ...*Drawer) *CollectionUI {
	drawer := NewDrawer()
	if len(drawers) > 0 && drawers[0] != nil {
		drawer = drawers[0]
	}
	ui := &CollectionUI{
		drawer:          drawer,
		category:        collectionCategoryShip,
		shipNation:      objUnit.NationAll,
		shipClass:       shipClassAll,
		shipHistorical:  historicalFilterAll,
		curShip:         "lowa",
		planeNation:     objUnit.NationAll,
		planeType:       planeTypeAll,
		planeHistorical: historicalFilterAll,
		planeLoadoutIdx: map[string]int{},
	}
	ui.yearAxisMin, ui.yearAxisMax = collectionYearBounds()
	ui.refreshShipAbilityScales()
	ui.refreshPlaneAbilityScales()
	screen := layout.NewScreenLayout()
	ui.resize(screen.Width, screen.Height)
	return ui
}

func (c *CollectionUI) Update() {
	// 输入处理顺序固定为：Tab 切换分类，方向键/滚轮导航，最后交给手动工具栏输入。
	// 这样可以保证单帧内的状态更新是可预测的，也便于和共享 EbitenUI 输入层共存。
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		c.toggleCategory()
	}

	if c.category == collectionCategoryShip {
		_, wheelY := ebiten.Wheel()
		cursor := image.Pt(ebiten.CursorPosition())
		wheelNavigates := !cursor.In(c.layout.Toolbar) && !c.comboExpanded()
		up := inpututil.IsKeyJustPressed(ebiten.KeyArrowUp)
		down := inpututil.IsKeyJustPressed(ebiten.KeyArrowDown)
		if up || down {
			if up {
				c.moveShipClass(-1)
			} else {
				c.moveShipClass(1)
			}
		} else {
			offset := unitNavigationOffset(
				inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft),
				inpututil.IsKeyJustPressed(ebiten.KeyArrowRight),
				wheelY, wheelNavigates,
			)
			if offset != 0 {
				c.moveShip(offset)
			}
		}
	} else if !c.comboExpanded() {
		_, wheelY := ebiten.Wheel()
		cursor := image.Pt(ebiten.CursorPosition())
		up := inpututil.IsKeyJustPressed(ebiten.KeyArrowUp)
		down := inpututil.IsKeyJustPressed(ebiten.KeyArrowDown)
		if up || down {
			if up {
				c.movePlaneType(-1)
			} else {
				c.movePlaneType(1)
			}
		} else {
			offset := unitNavigationOffset(
				inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft),
				inpututil.IsKeyJustPressed(ebiten.KeyArrowRight),
				wheelY, !cursor.In(c.layout.PlaneToolbar),
			)
			if offset != 0 {
				c.movePlane(offset)
			}
		}
	}

	c.updateYearSelectorInput()
	c.updateManualToolbarInput()
	// 工具栏下拉框由原生输入层处理，避免全屏模式下 EbitenUI 临时窗口丢失点击。
	for _, combo := range c.comboButtons {
		if combo.ContentVisible() {
			combo.SetContentVisible(false)
		}
	}

	c.applyPendingRebuild()

	if isMouseButtonLeftJustPressed() {
		for _, hit := range c.planeLoadoutHits {
			if isHoverArea(hit.Area) {
				c.cyclePlaneLoadout(hit.PlaneName)
				break
			}
		}
		for _, link := range c.links {
			if isHoverArea(link.Area) {
				_ = browser.OpenURL(link.URL)
				break
			}
		}
	}
}

func unitNavigationOffset(left, right bool, wheelY float64, wheelAllowed bool) int {
	// 左右方向键和滚轮共用一个结果，返回 -1 / 1 表示向前或向后切换条目。
	// 这让 Update 里只需要处理一次移动逻辑。
	if left || (wheelAllowed && wheelY > 0) {
		return -1
	}
	if right || (wheelAllowed && wheelY < 0) {
		return 1
	}
	return 0
}

func (c *CollectionUI) applyPendingRebuild() {
	// 控件回调只修改状态，不直接重建 UI。
	// 这样可以避开按钮释放事件、下拉框弹层和滚轮状态在同一帧内被打断的问题。
	if !c.pendingRebuild {
		return
	}
	c.pendingRebuild = false
	c.buildUI()
}

// Container 返回由游戏共享 EbitenUI 主实例承载的图鉴容器。
func (c *CollectionUI) Container() widget.Containerer { return c.root }

// ReloadLanguage 标记图鉴控件在下次更新时按当前语言重建。
func (c *CollectionUI) ReloadLanguage() { c.pendingRebuild = true }

func (c *CollectionUI) comboExpanded() bool {
	return c.openDropdown != collectionDropdownNone
}

func (c *CollectionUI) updateManualToolbarInput() {
	// 这里是 EbitenUI 的补偿路径。
	// 某些按钮和列表控件在共享 UI 容器切换后会失去稳定的点击命中，所以图鉴把关键筛选动作再做一层原生命中处理。
	point := image.Pt(ebiten.CursorPosition())
	if c.openDropdown != collectionDropdownNone {
		_, wheelY := ebiten.Wheel()
		if wheelY != 0 && point.In(c.dropdownListRect(c.openDropdown)) {
			if wheelY > 0 {
				c.dropdownOffset--
			} else {
				c.dropdownOffset++
			}
			c.clampDropdownOffset()
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		c.handleToolbarClick(point)
	}
}

func (c *CollectionUI) handleToolbarClick(point image.Point) {
	// 手动点击处理按命中优先级从高到低排列：
	// 1. 下拉列表内容；2. 分类按钮；3. 筛选下拉框。
	// 这样可以避免一次点击同时触发多个状态变更。
	if c.openDropdown != collectionDropdownNone && point.In(c.dropdownListRect(c.openDropdown)) {
		row := (point.Y - c.dropdownListRect(c.openDropdown).Min.Y) / c.dropdownRowHeight()
		entries := c.dropdownEntries(c.openDropdown)
		index := c.dropdownOffset + row
		if index >= 0 && index < len(entries) {
			c.selectDropdownEntry(c.openDropdown, entries[index])
		}
		return
	}
	if button := c.tabButtons[collectionCategoryShip]; button != nil && point.In(button.GetWidget().Rect) {
		c.selectCategory(collectionCategoryShip)
		return
	}
	if button := c.tabButtons[collectionCategoryPlane]; button != nil && point.In(button.GetWidget().Rect) {
		c.selectCategory(collectionCategoryPlane)
		return
	}
	if c.nationCombo != nil && point.In(c.nationCombo.GetWidget().Rect) {
		c.toggleDropdown(collectionDropdownNation)
		return
	}
	if c.typeCombo != nil && point.In(c.typeCombo.GetWidget().Rect) {
		c.toggleDropdown(collectionDropdownType)
		return
	}
	if c.historicalCombo != nil && point.In(c.historicalCombo.GetWidget().Rect) {
		c.toggleDropdown(collectionDropdownHistorical)
		return
	}
	if c.nameCombo != nil && point.In(c.nameCombo.GetWidget().Rect) {
		c.toggleDropdown(collectionDropdownName)
		return
	}
	c.openDropdown = collectionDropdownNone
}

func (c *CollectionUI) toggleDropdown(dropdown collectionDropdown) {
	// 同一个下拉框再次点击时收起；切换到其他下拉框时直接打开目标框并重置滚动偏移。
	if c.openDropdown == dropdown {
		c.openDropdown = collectionDropdownNone
		return
	}
	c.openDropdown = dropdown
	c.dropdownOffset = 0
	c.clampDropdownOffset()
}

func (c *CollectionUI) dropdownButton(dropdown collectionDropdown) *widget.ListComboButton {
	switch dropdown {
	case collectionDropdownNation:
		return c.nationCombo
	case collectionDropdownType:
		return c.typeCombo
	case collectionDropdownHistorical:
		return c.historicalCombo
	case collectionDropdownName:
		return c.nameCombo
	default:
		return nil
	}
}

func (c *CollectionUI) dropdownEntries(dropdown collectionDropdown) []any {
	// 下拉框内容完全由当前页面状态派生，避免额外缓存导致切换分类后出现陈旧条目。
	switch dropdown {
	case collectionDropdownNation:
		entries := make([]any, 0, len(objUnit.AvailableNations()))
		for _, nation := range objUnit.AvailableNations() {
			entries = append(entries, nation)
		}
		return entries
	case collectionDropdownType:
		if c.category == collectionCategoryPlane {
			entries := make([]any, 0, len(planeTypeFilters))
			for _, planeType := range planeTypeFilters {
				entries = append(entries, planeType)
			}
			return entries
		}
		entries := make([]any, 0, len(shipClassFilters))
		for _, class := range shipClassFilters {
			entries = append(entries, class)
		}
		return entries
	case collectionDropdownHistorical:
		filters := historicalFiltersFor(c.category)
		entries := make([]any, 0, len(filters))
		for _, filter := range filters {
			entries = append(entries, filter)
		}
		return entries
	case collectionDropdownName:
		ships := c.filteredShips()
		entries := make([]any, 0, len(ships))
		for _, ship := range ships {
			entries = append(entries, collectionNameOption{
				Name: ship.Name, Label: objUnit.GetShipDisplayName(ship.Name),
			})
		}
		return entries
	default:
		return nil
	}
}

func (c *CollectionUI) dropdownEntryLabel(entry any) string {
	switch value := entry.(type) {
	case objUnit.Nation:
		return value.ToDisplay()
	case shipClassFilter:
		return value.display()
	case planeTypeFilter:
		return value.display()
	case historicalFilter:
		return value.display()
	case collectionNameOption:
		return value.Label
	default:
		return ""
	}
}

func (c *CollectionUI) selectDropdownEntry(dropdown collectionDropdown, entry any) {
	// 选择项后只更新状态，并延迟重建界面。
	// 这样可以让当前帧的 UI 事件先完成，再刷新按钮、标签和下拉列表内容。
	switch dropdown {
	case collectionDropdownNation:
		if c.category == collectionCategoryPlane {
			c.setPlaneNation(entry.(objUnit.Nation))
		} else {
			c.setShipNation(entry.(objUnit.Nation))
		}
	case collectionDropdownType:
		if c.category == collectionCategoryPlane {
			c.setPlaneType(entry.(planeTypeFilter))
		} else {
			c.setShipClass(entry.(shipClassFilter))
		}
	case collectionDropdownHistorical:
		if c.category == collectionCategoryPlane {
			c.setPlaneHistorical(entry.(historicalFilter))
		} else {
			c.setShipHistorical(entry.(historicalFilter))
		}
	case collectionDropdownName:
		c.setCurrentShip(entry.(collectionNameOption).Name)
	}
	c.openDropdown = collectionDropdownNone
}

func (c *CollectionUI) dropdownRowHeight() int {
	return max(32, int(math.Round(36*c.metrics.Scale)))
}

func (c *CollectionUI) dropdownVisibleRows(dropdown collectionDropdown) int {
	return min(7, len(c.dropdownEntries(dropdown)))
}

func (c *CollectionUI) clampDropdownOffset() {
	maxOffset := max(0, len(c.dropdownEntries(c.openDropdown))-c.dropdownVisibleRows(c.openDropdown))
	c.dropdownOffset = max(0, min(c.dropdownOffset, maxOffset))
}

func (c *CollectionUI) dropdownListRect(dropdown collectionDropdown) image.Rectangle {
	// 下拉列表按最长条目加左右边距自适应，避免英文舰种和机种越出列表边界。
	button := c.dropdownButton(dropdown)
	if button == nil {
		return image.Rectangle{}
	}
	buttonRect := button.GetWidget().Rect
	labels := make([]string, 0, len(c.dropdownEntries(dropdown)))
	for _, entry := range c.dropdownEntries(dropdown) {
		labels = append(labels, c.dropdownEntryLabel(entry))
	}
	width := dropdownListWidth(
		buttonRect.Dx(), c.width-buttonRect.Min.X-12, c.metrics.Scale, c.metrics.ToolbarFont, labels,
	)
	height := c.dropdownVisibleRows(dropdown) * c.dropdownRowHeight()
	return image.Rect(buttonRect.Min.X, buttonRect.Max.Y+2, buttonRect.Min.X+width, buttonRect.Max.Y+2+height)
}

func dropdownListWidth(buttonWidth, availableWidth int, scale, fontSize float64, labels []string) int {
	contentWidth := 0.0
	for _, label := range labels {
		contentWidth = max(contentWidth, estimateCollectionTextWidth(label, fontSize))
	}
	width := max(buttonWidth, int(math.Ceil(contentWidth+36*scale)))
	return min(width, max(buttonWidth, availableWidth))
}

func (c *CollectionUI) drawYearSelector(screen *ebiten.Image, point image.Point) {
	if c.yearSelector == nil || c.yearAxisMin >= c.yearAxisMax {
		return
	}
	triggerRect := c.yearSelector.GetWidget().Rect
	if triggerRect.Empty() {
		return
	}
	scale := c.metrics.Scale
	triggerBG := color.RGBA{30, 28, 25, 235}
	if point.In(triggerRect) || c.yearPickerOpen {
		triggerBG = color.RGBA{80, 69, 52, 245}
	}
	vector.FillRect(
		screen, float32(triggerRect.Min.X), float32(triggerRect.Min.Y),
		float32(triggerRect.Dx()), float32(triggerRect.Dy()), triggerBG, false,
	)
	if c.yearPickerOpen {
		vector.StrokeRect(
			screen, float32(triggerRect.Min.X), float32(triggerRect.Min.Y),
			float32(triggerRect.Dx()), float32(triggerRect.Dy()), 1,
			color.RGBA{100, 92, 80, 255}, false,
		)
	}
	r := c.currentYearRange()
	triggerFace := &text.GoTextFace{
		Source: font.LocalizedUI(font.Kai), Size: c.metrics.ToolbarFont,
	}
	triggerMetrics := triggerFace.Metrics()
	triggerY := float64(triggerRect.Min.Y) +
		(float64(triggerRect.Dy())-(triggerMetrics.HAscent+triggerMetrics.HDescent))*0.5
	c.drawer.drawText(
		screen, collectionYearRangeLabel(r, c.yearAxisMin, c.yearAxisMax),
		float64(triggerRect.Min.X)+12*scale, triggerY,
		c.metrics.ToolbarFont, font.LocalizedUI(font.Kai), colorx.White,
	)
	chevron := dropdownChevronGeometry(triggerRect, scale)
	strokeWidth := float32(max(1.2, 1.4*scale))
	vector.StrokeLine(
		screen, chevron.LeftX, chevron.LeftY, chevron.CenterX, chevron.CenterY,
		strokeWidth, colorx.White, true,
	)
	vector.StrokeLine(
		screen, chevron.CenterX, chevron.CenterY, chevron.RightX, chevron.RightY,
		strokeWidth, colorx.White, true,
	)
	if !c.yearPickerOpen {
		return
	}
	popup := yearPopupRect(triggerRect, scale, c.width)
	vector.FillRect(
		screen, float32(popup.Min.X), float32(popup.Min.Y),
		float32(popup.Dx()), float32(popup.Dy()), color.RGBA{20, 19, 17, 252}, false,
	)
	vector.StrokeRect(
		screen, float32(popup.Min.X), float32(popup.Min.Y),
		float32(popup.Dx()), float32(popup.Dy()), 1.5,
		color.RGBA{86, 83, 78, 255}, false,
	)
	c.drawer.drawText(
		screen, collectionYearRangeLabel(r, c.yearAxisMin, c.yearAxisMax),
		float64(popup.Min.X)+20*scale, float64(popup.Min.Y)+12*scale,
		c.metrics.ToolbarFont*0.78, font.LocalizedUI(font.Kai),
		color.RGBA{214, 201, 178, 255},
	)
	geometry := newYearSelectorGeometry(popup, scale)
	trackHeight := 4 * scale
	vector.FillRect(
		screen, float32(geometry.trackX0), float32(geometry.trackY-trackHeight/2),
		float32(geometry.trackX1-geometry.trackX0), float32(trackHeight),
		color.RGBA{64, 62, 59, 255}, false,
	)
	startX := geometry.xForYear(r.start, c.yearAxisMin, c.yearAxisMax)
	endX := geometry.xForYear(r.end, c.yearAxisMin, c.yearAxisMax)
	vector.FillRect(
		screen, float32(startX), float32(geometry.trackY-trackHeight/2),
		float32(endX-startX), float32(trackHeight),
		color.RGBA{142, 139, 135, 255}, false,
	)
	handleColor := color.Color(color.RGBA{186, 184, 180, 255})
	for idx := 0; idx < 2; idx++ {
		x := startX
		active := c.yearDrag == yearHandleStart
		if idx == 1 {
			x = endX
			active = c.yearDrag == yearHandleEnd
		}
		clr := handleColor
		if active {
			clr = colorx.White
		}
		vector.FillCircle(
			screen, float32(x), float32(geometry.trackY), float32(geometry.handleRadius), clr, true,
		)
	}
	axisFontSize := c.metrics.ToolbarFont * 0.72
	axisY := float64(popup.Min.Y) + 68*scale
	axisColor := color.RGBA{205, 198, 187, 255}
	c.drawer.drawText(
		screen, fmt.Sprintf("%d", c.yearAxisMin), geometry.trackX0, axisY,
		axisFontSize, font.LocalizedUI(font.Kai), axisColor,
	)
	rightLabel := fmt.Sprintf("%d", c.yearAxisMax-1)
	c.drawer.drawText(
		screen, rightLabel,
		geometry.trackX1-estimateCollectionTextWidth(rightLabel, axisFontSize), axisY,
		axisFontSize, font.LocalizedUI(font.Kai), axisColor,
	)
	if yearRangeIsFull(r, c.yearAxisMin, c.yearAxisMax) {
		return
	}
	resetRect := yearPopupResetRect(popup, scale)
	resetColor := color.Color(color.RGBA{170, 167, 162, 255})
	if point.In(resetRect) {
		resetColor = colorx.White
	}
	resetLabel := i18n.Text(i18n.MsgCollectionYearReset)
	resetFontSize := c.metrics.ToolbarFont * 0.68
	c.drawer.drawText(
		screen, resetLabel,
		float64(resetRect.Min.X)+(float64(resetRect.Dx())-estimateCollectionTextWidth(resetLabel, resetFontSize))*0.5,
		float64(resetRect.Min.Y)+(float64(resetRect.Dy())-resetFontSize)*0.5,
		resetFontSize, font.LocalizedUI(font.Kai), resetColor,
	)
}

func (c *CollectionUI) DrawOverlay(screen *ebiten.Image) {
	// hover 提示与下拉列表都在共享 UI 之后绘制，保证舰船和战机工具栏视觉一致。
	point := image.Pt(ebiten.CursorPosition())
	if rect, ok := c.hoveredTab(point); ok {
		c.drawToolbarHover(screen, rect)
	}
	if rect, ok := c.hoveredComboRect(point); ok {
		c.drawToolbarHover(screen, rect)
	}
	c.drawDropdownChevrons(screen, point)
	c.drawYearSelector(screen, point)
	if c.openDropdown == collectionDropdownNone {
		return
	}
	rect := c.dropdownListRect(c.openDropdown)
	vector.FillRect(
		screen,
		float32(rect.Min.X),
		float32(rect.Min.Y),
		float32(rect.Dx()),
		float32(rect.Dy()),
		color.RGBA{20, 19, 17, 252},
		false,
	)
	vector.StrokeRect(
		screen,
		float32(rect.Min.X),
		float32(rect.Min.Y),
		float32(rect.Dx()),
		float32(rect.Dy()),
		1.5,
		colorx.Gold,
		false,
	)
	entries := c.dropdownEntries(c.openDropdown)
	cursor := image.Pt(ebiten.CursorPosition())
	rowHeight := c.dropdownRowHeight()
	for row := 0; row < c.dropdownVisibleRows(c.openDropdown); row++ {
		index := c.dropdownOffset + row
		if index >= len(entries) {
			break
		}
		rowRect := image.Rect(rect.Min.X, rect.Min.Y+row*rowHeight, rect.Max.X, rect.Min.Y+(row+1)*rowHeight)
		if cursor.In(rowRect) {
			vector.FillRect(
				screen,
				float32(rowRect.Min.X),
				float32(rowRect.Min.Y),
				float32(rowRect.Dx()),
				float32(rowRect.Dy()),
				color.RGBA{80, 69, 52, 255},
				false,
			)
		}
		c.drawer.drawText(
			screen, c.dropdownEntryLabel(entries[index]), float64(rowRect.Min.X)+12*c.metrics.Scale,
			float64(rowRect.Min.Y)+6*c.metrics.Scale, c.metrics.ToolbarFont, font.LocalizedUI(font.Kai), colorx.White,
		)
	}
}

type dropdownChevron struct {
	LeftX, LeftY     float32
	CenterX, CenterY float32
	RightX, RightY   float32
}

func dropdownChevronGeometry(rect image.Rectangle, scale float64) dropdownChevron {
	width := float32(max(6.0, math.Round(8*scale)))
	height := float32(max(3.0, math.Round(4*scale)))
	rightPadding := float32(max(11.0, math.Round(13*scale)))
	centerX := float32(rect.Max.X) - rightPadding
	centerY := float32(rect.Min.Y) + float32(rect.Dy())/2
	return dropdownChevron{
		LeftX: centerX - width/2, LeftY: centerY - height/2,
		CenterX: centerX, CenterY: centerY + height/2,
		RightX: centerX + width/2, RightY: centerY - height/2,
	}
}

func (c *CollectionUI) drawDropdownChevrons(screen *ebiten.Image, point image.Point) {
	// 下拉提示独立绘制，避免俄语、日语等字体缺少旧版 ⌄ 字形时发生字体回退或显示方框。
	strokeWidth := float32(max(1.2, 1.4*c.metrics.Scale))
	for _, combo := range c.comboButtons {
		if combo == nil {
			continue
		}
		rect := combo.GetWidget().Rect
		if rect.Empty() {
			continue
		}
		clr := color.Color(colorx.White)
		if point.In(rect) {
			clr = colorx.Gold
		}
		chevron := dropdownChevronGeometry(rect, c.metrics.Scale)
		vector.StrokeLine(
			screen, chevron.LeftX, chevron.LeftY, chevron.CenterX, chevron.CenterY,
			strokeWidth, clr, true,
		)
		vector.StrokeLine(
			screen, chevron.CenterX, chevron.CenterY, chevron.RightX, chevron.RightY,
			strokeWidth, clr, true,
		)
	}
}

func (c *CollectionUI) drawToolbarHover(screen *ebiten.Image, rect image.Rectangle) {
	// 分类按钮和下拉框使用同一层轻量提示，避免默认高亮颜色过强或不同容器表现不一致。
	if rect.Empty() {
		return
	}
	vector.FillRect(
		screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()),
		color.RGBA{R: 145, G: 126, B: 92, A: 42}, false,
	)
	vector.StrokeRect(
		screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()),
		1, color.RGBA{R: 190, G: 176, B: 148, A: 125}, false,
	)
}

func (c *CollectionUI) hoveredTab(point image.Point) (image.Rectangle, bool) {
	// 当前分类已经有选中底色，只为另一个分类绘制 hover，保证舰船页和战机页行为对称。
	for category, button := range c.tabButtons {
		if category == c.category || button == nil {
			continue
		}
		rect := button.GetWidget().Rect
		if !rect.Empty() && point.In(rect) {
			return rect, true
		}
	}
	return image.Rectangle{}, false
}

func (c *CollectionUI) hoveredComboRect(point image.Point) (image.Rectangle, bool) {
	// 不依赖 EbitenUI 的 hover 状态，直接用当前控件几何命中，避免不同根容器下表现不一致。
	for _, combo := range c.comboButtons {
		if combo == nil {
			continue
		}
		rect := combo.GetWidget().Rect
		if !rect.Empty() && point.In(rect) {
			return rect, true
		}
	}
	return image.Rectangle{}, false
}

func (c *CollectionUI) Draw(screen *ebiten.Image) {
	// Draw 只负责渲染当前状态，不做筛选计算以外的副作用。
	// 任何会改变控件树的操作都放在 Update 的尾部或回调中通过 pendingRebuild 排队处理。
	if c.width != screen.Bounds().Dx() || c.height != screen.Bounds().Dy() {
		c.resize(screen.Bounds().Dx(), screen.Bounds().Dy())
	}
	c.radarHits = c.radarHits[:0]
	c.powerHits = c.powerHits[:0]
	c.textHits = c.textHits[:0]
	c.links = c.links[:0]
	c.planeLoadoutHits = c.planeLoadoutHits[:0]

	if c.category == collectionCategoryShip {
		c.drawShip(screen)
	} else {
		c.drawPlanes(screen)
	}
	if hit := hoveredTruncatedTextArea(c.textHits); hit != nil {
		c.drawer.drawTruncatedTextTooltip(screen, hit, c.metrics.Tooltip)
	} else if hit := hoveredCombatPowerArea(c.powerHits); hit != nil {
		c.drawer.drawCombatPowerTooltip(screen, hit, c.metrics.Tooltip)
	} else {
		c.drawer.drawRadarTooltip(screen, hoveredRadarArea(c.radarHits), c.metrics.Tooltip)
	}
}

func (c *CollectionUI) resize(width, height int) {
	// 分辨率变化时同时重算布局、缩放和飞机视口画布。
	// 这里重新 build UI 是为了让控件尺寸和命中区跟随新的布局矩形。
	c.width, c.height = width, height
	c.metrics = calculateCollectionMetrics(width, height)
	c.layout = calculateCollectionUILayout(width, height)
	c.shipBlueprintScale = collectionShipBlueprintScale(c.layout.Blueprint)
	c.planeScaleRatio = collectionPlaneCardScale(c.calculatePlaneCardGeometry().Scale)
	c.clampPlaneFirstIndex()
	c.planeCanvas = ebiten.NewImage(c.layout.PlaneViewport.Dx(), c.layout.PlaneViewport.Dy())
	c.buildUI()
}

const collectionBlueprintMinGap = 40.0

func collectionBlueprintMinViewGap(innerH float64) float64 {
	if innerH <= 0 {
		return 0
	}
	// 素材贴边时固定 12px 看起来像黏在一起；按画布高度留出可见间隔。
	return max(collectionBlueprintMinGap, innerH*0.12)
}

func collectionBlueprintInnerSize(rect image.Rectangle) (innerW, innerH, gap float64) {
	innerW = float64(rect.Dx() - 48)
	innerH = float64(rect.Dy() - 36)
	gap = collectionBlueprintMinViewGap(innerH)
	return innerW, innerH, gap
}

// collectionBlueprintViewGap 侧视与俯视的实际间距。
// 空间紧时只用最小间隔，避免再挤缩放；留白多时把一部分余量放到两图中间。
func collectionBlueprintViewGap(innerH, sideH, topH, minGap float64) float64 {
	if sideH <= 0 || topH <= 0 {
		return 0
	}
	leftover := innerH - sideH - topH
	if leftover <= minGap {
		return max(0, leftover)
	}
	gap := leftover * 0.5
	if gap < minGap {
		gap = minGap
	}
	// 至少留一点上下边距，并把间隔封顶，避免两图被拆到画布两端。
	maxGap := leftover - minGap
	cap := innerH * 0.24
	return min(gap, maxGap, cap)
}

func collectionBlueprintHalfHeight(innerH, gap float64) float64 {
	return (innerH - gap) / 2
}

func collectionBlueprintScaleBarHeight(uiScale float64) float64 {
	return max(3, 3*uiScale)
}

func collectionBlueprintScaleBarMargin(uiScale float64) float64 {
	return max(16, 16*uiScale)
}

func collectionBlueprintScaleBarOrigin(blueprint image.Rectangle, uiScale float64) (x, y, barH, margin float64) {
	margin = collectionBlueprintScaleBarMargin(uiScale)
	barH = collectionBlueprintScaleBarHeight(uiScale)
	x = float64(blueprint.Min.X) + margin
	y = float64(blueprint.Max.Y) - margin - barH
	return x, y, barH, margin
}

func collectionShipLengthPixels(sideImage, topImage *ebiten.Image, scale float64) float64 {
	sideImage = collectionUsableBlueprintImage(sideImage)
	topImage = collectionUsableBlueprintImage(topImage)
	var lengthPx float64
	if sideW, _ := collectionImageRotatedSize(sideImage, 0); sideW > 0 {
		lengthPx = sideW * scale
	}
	if topW, _ := collectionImageRotatedSize(topImage, 90); topW > 0 {
		lengthPx = max(lengthPx, topW*scale)
	}
	return lengthPx
}

func collectionUsableBlueprintImage(img *ebiten.Image) *ebiten.Image {
	// 水滴、翻车鱼等彩蛋只有俯视，侧视是 1×1 占位图，不能当舰长。
	if img == nil || img.Bounds().Dx() <= 2 || img.Bounds().Dy() <= 2 {
		return nil
	}
	return img
}

func collectionPixelsPerMeter(lengthPx, lengthM float64) float64 {
	if lengthPx <= 0 || lengthM <= 0 {
		return 0
	}
	return lengthPx / lengthM
}

const collectionBlueprintScaleMeters = 100.0

func collectionImageLengthFitScale(img *ebiten.Image, innerW float64) float64 {
	// 俯视图舰艏朝上，Dy 是舰长；公共倍率只按这条长轴约束，避免片体全宽拖死全体舰船。
	if img == nil || innerW <= 0 {
		return 0
	}
	length := float64(img.Bounds().Dy())
	if length <= 0 {
		return 0
	}
	return min(1, innerW/length)
}

func collectionShipBlueprintFitScale(sideImage, topImage *ebiten.Image, innerW, innerH, gap float64) float64 {
	// 侧视很扁、俯视旋转后可能很宽：两图共用一个倍率，按整块蓝图高度一起排，
	// 不再各占一半，避免超宽俯视把整舰压得很小、左右留白。
	sideImage = collectionUsableBlueprintImage(sideImage)
	topImage = collectionUsableBlueprintImage(topImage)
	sideW, sideH := collectionImageRotatedSize(sideImage, 0)
	topW, topH := collectionImageRotatedSize(topImage, 90)
	if sideW <= 0 && topW <= 0 {
		return 0
	}
	scale := 1.0
	if sideW > 0 {
		scale = min(scale, innerW/sideW)
	}
	if topW > 0 {
		scale = min(scale, innerW/topW)
	}
	contentH := sideH + topH
	if contentH > 0 && innerH > gap {
		scale = min(scale, (innerH-gap)/contentH)
	}
	if scale <= 0 {
		return 0
	}
	return min(1, scale)
}

func collectionImageRotatedSize(img *ebiten.Image, rotation float64) (float64, float64) {
	if img == nil {
		return 0, 0
	}
	width, height := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	if int(math.Mod(math.Abs(rotation), 180)) == 90 {
		return height, width
	}
	return width, height
}

func collectionShipBlueprintDrawScale(
	sharedScale float64,
	ship *objUnit.BattleShip,
	sideImage, topImage *ebiten.Image,
	innerW, innerH, gap float64,
) float64 {
	fitScale := collectionShipBlueprintFitScale(sideImage, topImage, innerW, innerH, gap)
	if sharedScale <= 0 || ship == nil ||
		ship.Nation == objUnit.NationSpecial || ship.Type == objUnit.ShipTypeDefault {
		// 彩蛋素材没有遵循常规舰船的统一像素比例，继续按自身画布适配。
		return fitScale
	}
	if fitScale <= 0 {
		return sharedScale
	}
	// 超宽舰在自身画布内再缩小，不回头压低其他舰的公共倍率。
	return min(sharedScale, fitScale)
}

func collectionShipBlueprintScale(rect image.Rectangle) float64 {
	// 常规舰船素材约按统一像素比例制作，因此图鉴也必须使用同一个绘制倍率。
	// 公共倍率只按舰长和侧视高度取值，俯视舰宽留给单舰绘制时再 clamp。
	innerW, innerH, gap := collectionBlueprintInnerSize(rect)
	halfHeight := collectionBlueprintHalfHeight(innerH, gap)
	if innerW <= 0 || halfHeight <= 0 {
		return 0
	}

	scale := 1.0
	found := false
	for _, name := range objUnit.AllShipNames {
		ship := objUnit.ShipMap[name]
		if ship == nil || ship.Nation == objUnit.NationSpecial || ship.Type == objUnit.ShipTypeDefault {
			continue
		}
		for _, candidate := range []float64{
			collectionImageFitScale(shipImg.GetSide(name, 4), innerW, halfHeight, 0, false),
			collectionImageLengthFitScale(shipImg.GetTop(name, 4), innerW),
		} {
			if candidate <= 0 {
				continue
			}
			scale = min(scale, candidate)
			found = true
		}
	}
	if !found {
		return 0
	}
	return scale
}

func calculateCollectionUILayout(width, height int) collectionUILayout {
	// 上半部分给蓝图，下面给信息卡片。
	// 飞机页不复用舰船页布局，因为飞机卡片需要在独立视口内完整纵向展示。
	metrics := calculateCollectionMetrics(width, height)
	marginX := max(34, int(float64(width)*0.06))
	blueprintY := 42
	blueprintH := int(float64(height) * 0.48)
	blueprint := image.Rect(marginX, blueprintY, width-marginX, blueprintY+blueprintH)
	toolbarH := int(math.Round(48 * metrics.Scale))
	toolbar := image.Rect(marginX, blueprint.Max.Y+12, width-marginX, blueprint.Max.Y+12+toolbarH)
	detailsY := toolbar.Max.Y + 12
	detailsH := max(150, height-detailsY-38)
	detailsW := blueprint.Dx()
	gap := 18
	archiveW := int(float64(detailsW) * 0.20)
	combatW := int(float64(detailsW) * 0.50)
	sourceW := detailsW - archiveW - combatW - 2*gap

	planeToolbar := image.Rect(marginX, 26, width-marginX, 26+toolbarH)
	planeTop, planeBottom := planeToolbar.Max.Y+14, height-24
	planeViewport := image.Rect(marginX, planeTop, width-marginX, planeBottom)

	return collectionUILayout{
		Blueprint:    blueprint,
		Toolbar:      toolbar,
		PlaneToolbar: planeToolbar,
		ShipArchive: collectionCard{
			X: float64(marginX), Y: float64(detailsY), W: float64(archiveW), H: float64(detailsH),
		},
		ShipCombat: collectionCard{
			X: float64(marginX + archiveW + gap), Y: float64(detailsY), W: float64(combatW), H: float64(detailsH),
		},
		ShipSource: collectionCard{
			X: float64(
				marginX + archiveW + combatW + 2*gap,
			), Y: float64(detailsY), W: float64(sourceW), H: float64(detailsH),
		},
		PlaneViewport: planeViewport,
	}
}

func (c *CollectionUI) buildUI() {
	// 每次重建只替换根容器，不创建新的 ebitenui.UI 实例。
	// 这样可以保留共享输入、焦点和事件分发链路。
	c.comboButtons = c.comboButtons[:0]
	c.tabButtons = map[collectionCategory]*widget.Button{}
	c.nationCombo, c.typeCombo, c.historicalCombo, c.nameCombo = nil, nil, nil, nil
	c.yearSelector = nil
	c.planeCount = nil
	root := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewAnchorLayout()))
	toolbarRect := c.layout.Toolbar
	if c.category == collectionCategoryPlane {
		toolbarRect = c.layout.PlaneToolbar
	}
	toolbar := c.buildToolbar(toolbarRect)
	root.AddChild(toolbar)
	toolbar.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionStart,
		Padding:            &widget.Insets{Left: toolbarRect.Min.X, Top: toolbarRect.Min.Y},
	}

	c.root = root
}

func (c *CollectionUI) buildToolbar(rect image.Rectangle) *widget.Container {
	if c.category == collectionCategoryPlane {
		return c.buildPlaneToolbar(rect)
	}
	// 工具栏统一使用行布局，方便在宽屏下横向展开，在窄屏下保持一致的命中和间距规则。
	panel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(uiImage.NewNineSliceColor(color.RGBA{18, 18, 18, 215})),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(rect.Dx(), rect.Dy())),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(int(math.Round(9*c.metrics.Scale))),
			widget.RowLayoutOpts.Padding(&widget.Insets{
				Left: int(math.Round(12 * c.metrics.Scale)), Right: int(math.Round(12 * c.metrics.Scale)),
				Top: int(math.Round(7 * c.metrics.Scale)), Bottom: int(math.Round(7 * c.metrics.Scale)),
			}),
		)),
	)
	shipTab := c.newTabButton(collectionCategoryShip)
	planeTab := c.newTabButton(collectionCategoryPlane)
	c.tabButtons[collectionCategoryShip] = shipTab
	c.tabButtons[collectionCategoryPlane] = planeTab
	panel.AddChild(shipTab)
	panel.AddChild(planeTab)

	c.nationCombo = c.newNationCombo(c.shipNation, func(nation objUnit.Nation) {
		c.setShipNation(nation)
	})
	c.typeCombo = c.newShipClassCombo()
	c.historicalCombo = c.newHistoricalCombo(c.shipHistorical, func(filter historicalFilter) {
		c.setShipHistorical(filter)
	})
	c.yearSelector = c.newYearRangeSelector()
	c.nameCombo = c.newShipNameCombo()
	panel.AddChild(c.nationCombo)
	panel.AddChild(c.typeCombo)
	panel.AddChild(c.historicalCombo)
	panel.AddChild(c.yearSelector)
	panel.AddChild(c.nameCombo)
	return panel
}

func (c *CollectionUI) buildPlaneToolbar(rect image.Rectangle) *widget.Container {
	// 飞机数量独立锚定在整条工具栏中央，不受左侧筛选控件宽度影响。
	panel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(uiImage.NewNineSliceColor(color.RGBA{18, 18, 18, 215})),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(rect.Dx(), rect.Dy())),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	controls := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
		widget.RowLayoutOpts.Spacing(int(math.Round(9*c.metrics.Scale))),
		widget.RowLayoutOpts.Padding(&widget.Insets{
			Left: int(math.Round(12 * c.metrics.Scale)), Right: int(math.Round(12 * c.metrics.Scale)),
			Top: int(math.Round(7 * c.metrics.Scale)), Bottom: int(math.Round(7 * c.metrics.Scale)),
		}),
	)))
	shipTab := c.newTabButton(collectionCategoryShip)
	planeTab := c.newTabButton(collectionCategoryPlane)
	c.tabButtons[collectionCategoryShip] = shipTab
	c.tabButtons[collectionCategoryPlane] = planeTab
	c.nationCombo = c.newNationCombo(c.planeNation, func(nation objUnit.Nation) {
		c.setPlaneNation(nation)
	})
	c.typeCombo = c.newPlaneTypeCombo()
	c.historicalCombo = c.newHistoricalCombo(c.planeHistorical, func(filter historicalFilter) {
		c.setPlaneHistorical(filter)
	})
	c.yearSelector = c.newYearRangeSelector()
	controls.AddChild(shipTab)
	controls.AddChild(planeTab)
	controls.AddChild(c.nationCombo)
	controls.AddChild(c.typeCombo)
	controls.AddChild(c.historicalCombo)
	controls.AddChild(c.yearSelector)
	controls.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
	}
	panel.AddChild(controls)

	planeCount := len(c.filteredPlanes())
	count := c.newLabel(i18n.Plural(i18n.MsgCollectionPlaneCount, planeCount, map[string]any{
		"Count": planeCount,
	}), c.metrics.ToolbarFont*0.78)
	count.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding: &widget.Insets{
			Right: int(math.Round(18 * c.metrics.Scale)),
		},
	}
	panel.AddChild(count)
	c.planeCount = count
	return panel
}

func collectionCategoryLabel(category collectionCategory) string {
	if category == collectionCategoryPlane {
		return i18n.Text(i18n.MsgCollectionPlane)
	}
	return i18n.Text(i18n.MsgCollectionShip)
}

func (c *CollectionUI) newTabButton(category collectionCategory) *widget.Button {
	// 标签按钮只是分类切换入口，不携带额外状态。
	return c.newButton(collectionCategoryLabel(category), 72, c.category == category, func() {
		c.selectCategory(category)
	})
}

func (c *CollectionUI) newButton(label string, width int, selected bool, clicked func()) *widget.Button {
	// 所有按钮共用同一套视觉参数，区别只在是否处于选中态。
	face := collectionFace(c.metrics.ToolbarFont, font.Kai)
	idle := color.RGBA{30, 28, 25, 230}
	textIdle := colorx.White
	if selected {
		idle = color.RGBA{190, 157, 92, 255}
		textIdle = colorx.Black
	}
	scale := c.metrics.Scale
	return widget.NewButton(
		widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(
			int(math.Round(float64(width)*scale)), int(math.Round(34*scale)),
		)),
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle: uiImage.NewNineSliceColor(idle), Hover: uiImage.NewNineSliceColor(idle),
			Pressed: uiImage.NewNineSliceColor(color.RGBA{45, 40, 34, 255}),
		}),
		widget.ButtonOpts.Text(label, face, &widget.ButtonTextColor{
			Idle: textIdle, Hover: textIdle, Pressed: colorx.White,
		}),
		widget.ButtonOpts.TextPadding(&widget.Insets{
			Left: int(math.Round(12 * scale)), Right: int(math.Round(12 * scale)),
			Top: int(math.Round(6 * scale)), Bottom: int(math.Round(6 * scale)),
		}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { clicked() }),
	)
}

func (c *CollectionUI) newLabel(label string, size float64) *widget.Label {
	return widget.NewLabel(widget.LabelOpts.Text(
		label, collectionFace(size, font.Kai),
		&widget.LabelColor{Idle: color.RGBA{214, 201, 178, 255}, Disabled: color.RGBA{214, 201, 178, 255}},
	))
}

func (c *CollectionUI) newNationCombo(
	selected objUnit.Nation, changed func(objUnit.Nation),
) *widget.ListComboButton {
	// 国籍筛选在舰船和飞机页复用同一控件，只是回调目标不同。
	entries := make([]any, 0, len(objUnit.AvailableNations()))
	for _, nation := range objUnit.AvailableNations() {
		entries = append(entries, nation)
	}
	return c.newCombo(
		entries, selected, 132,
		func(entry any) string {
			return i18n.Format(i18n.MsgCollectionNationValue, map[string]any{
				"Value": entry.(objUnit.Nation).ToDisplay(),
			})
		},
		func(entry any) string { return entry.(objUnit.Nation).ToDisplay() },
		func(entry any) { changed(entry.(objUnit.Nation)) },
	)
}

func (c *CollectionUI) newShipClassCombo() *widget.ListComboButton {
	// 舰种筛选按大类归并，和图鉴的历史分类口径一致。
	entries := make([]any, 0, len(shipClassFilters))
	for _, filter := range shipClassFilters {
		entries = append(entries, filter)
	}
	return c.newCombo(
		entries, c.shipClass, 148,
		func(entry any) string {
			return i18n.Format(i18n.MsgCollectionShipClass, map[string]any{
				"Value": entry.(shipClassFilter).display(),
			})
		},
		func(entry any) string { return entry.(shipClassFilter).display() },
		func(entry any) {
			c.setShipClass(entry.(shipClassFilter))
		},
	)
}

func (c *CollectionUI) newPlaneTypeCombo() *widget.ListComboButton {
	// 飞机类型筛选直接映射到配置里的机种枚举。
	entries := make([]any, 0, len(planeTypeFilters))
	for _, filter := range planeTypeFilters {
		entries = append(entries, filter)
	}
	return c.newCombo(
		entries, c.planeType, 160,
		func(entry any) string {
			return i18n.Format(i18n.MsgCollectionPlaneType, map[string]any{
				"Value": entry.(planeTypeFilter).display(),
			})
		},
		func(entry any) string { return entry.(planeTypeFilter).display() },
		func(entry any) {
			c.setPlaneType(entry.(planeTypeFilter))
		},
	)
}

func (c *CollectionUI) newHistoricalCombo(
	selected historicalFilter, changed func(historicalFilter),
) *widget.ListComboButton {
	filters := historicalFiltersFor(c.category)
	entries := make([]any, 0, len(filters))
	for _, filter := range filters {
		entries = append(entries, filter)
	}
	return c.newCombo(
		entries, selected, 180,
		func(entry any) string {
			return i18n.Format(i18n.MsgCollectionHistoricalFilter, map[string]any{
				"Value": entry.(historicalFilter).display(),
			})
		},
		func(entry any) string { return entry.(historicalFilter).display() },
		func(entry any) {
			changed(entry.(historicalFilter))
		},
	)
}

// collectionYearBounds 返回全部图鉴单位覆盖的年份范围 [min, max)，没有数据时返回 (0, 0)。
func collectionYearBounds() (int, int) {
	minYear, maxYear := 0, 0
	include := func(year int) {
		if year <= 0 {
			return
		}
		if minYear == 0 || year < minYear {
			minYear = year
		}
		if year > maxYear {
			maxYear = year
		}
	}
	for _, name := range objUnit.AllShipNames {
		if ship := objUnit.ShipMap[name]; ship != nil {
			include(ship.Year)
		}
	}
	for _, name := range objUnit.AllPlaneNames {
		if plane := objUnit.PlaneMap[name]; plane != nil {
			include(plane.Year)
		}
	}
	if minYear == 0 {
		return 0, 0
	}
	return minYear, maxYear + 1
}

func matchYearRange(year int, r yearRange) bool {
	if r.start == 0 && r.end == 0 {
		return true
	}
	return year >= r.start && year < r.end
}

func yearRangeIsFull(r yearRange, axisMin, axisMax int) bool {
	if r.start == 0 && r.end == 0 {
		return true
	}
	return axisMin < axisMax && r.start <= axisMin && r.end >= axisMax
}

func collectionYearRangeLabel(r yearRange, axisMin, axisMax int) string {
	value := ""
	switch {
	case yearRangeIsFull(r, axisMin, axisMax):
		value = i18n.Text(i18n.MsgCollectionAll)
	case r.end-r.start <= 1:
		value = fmt.Sprintf("%d", r.start)
	default:
		// 内部区间是左闭右开 [start, end)，展示给玩家时换算回包含结束年的自然范围。
		value = fmt.Sprintf("%d-%d", r.start, r.end-1)
	}
	return i18n.Format(i18n.MsgCollectionYearFilter, map[string]any{"Value": value})
}

func clampYearRange(start, end, axisMin, axisMax int) yearRange {
	if axisMin >= axisMax {
		return yearRange{}
	}
	start = max(axisMin, min(start, axisMax-1))
	end = max(axisMin+1, min(end, axisMax))
	if start >= end {
		if start == axisMax-1 {
			end = axisMax
		} else {
			end = start + 1
		}
	}
	return yearRange{start: start, end: end}
}

const (
	yearPopupWidth       = 280.0
	yearPopupHeight      = 108.0
	yearPopupTrackOffset = 58.0
)

type yearSelectorGeometry struct {
	rect         image.Rectangle
	trackX0      float64
	trackX1      float64
	trackY       float64
	handleRadius float64
}

func yearPopupRect(trigger image.Rectangle, scale float64, screenWidth int) image.Rectangle {
	width := int(math.Round(yearPopupWidth * scale))
	if screenWidth > 0 {
		available := screenWidth - trigger.Min.X - int(math.Round(8*scale))
		width = min(width, max(trigger.Dx(), available))
	}
	height := int(math.Round(yearPopupHeight * scale))
	top := trigger.Max.Y + int(math.Round(4*scale))
	return image.Rect(trigger.Min.X, top, trigger.Min.X+width, top+height)
}

func yearPopupResetRect(popup image.Rectangle, scale float64) image.Rectangle {
	width := int(math.Round(56 * scale))
	height := int(math.Round(24 * scale))
	right := popup.Max.X - int(math.Round(16*scale))
	top := popup.Min.Y + int(math.Round(8*scale))
	return image.Rect(right-width, top, right, top+height)
}

func newYearSelectorGeometry(rect image.Rectangle, scale float64) yearSelectorGeometry {
	pad := 20 * scale
	return yearSelectorGeometry{
		rect:         rect,
		trackX0:      float64(rect.Min.X) + pad,
		trackX1:      float64(rect.Max.X) - pad,
		trackY:       float64(rect.Min.Y) + yearPopupTrackOffset*scale,
		handleRadius: 6 * scale,
	}
}

func (g yearSelectorGeometry) xForYear(year, axisMin, axisMax int) float64 {
	if axisMax <= axisMin || g.trackX1 <= g.trackX0 {
		return g.trackX0
	}
	t := clampFloat(float64(year-axisMin)/float64(axisMax-axisMin), 0, 1)
	return g.trackX0 + t*(g.trackX1-g.trackX0)
}

func (g yearSelectorGeometry) yearAtX(x float64, axisMin, axisMax int) int {
	if axisMax <= axisMin || g.trackX1 <= g.trackX0 {
		return axisMin
	}
	t := clampFloat((x-g.trackX0)/(g.trackX1-g.trackX0), 0, 1)
	return axisMin + int(math.Round(t*float64(axisMax-axisMin)))
}

func (c *CollectionUI) newYearRangeSelector() *widget.Container {
	// 占位容器只负责在工具栏行布局里预留宽度，按钮与弹窗滑块都在 DrawOverlay 中自绘。
	// 宽度跟随当前区间文案收缩，选择“全部”时不会留出大段空白。
	label := ""
	if c.yearAxisMin < c.yearAxisMax {
		label = collectionYearRangeLabel(c.currentYearRange(), c.yearAxisMin, c.yearAxisMax)
	}
	scale := c.metrics.Scale
	width := max(90*scale, estimateCollectionTextWidth(label, c.metrics.ToolbarFont)+48*scale)
	return widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(
			int(math.Round(width)), int(math.Round(34*scale)),
		)),
	)
}

func (c *CollectionUI) currentYearRange() yearRange {
	r := c.shipYears
	if c.category == collectionCategoryPlane {
		r = c.planeYears
	}
	if r.start == 0 && r.end == 0 {
		return yearRange{start: c.yearAxisMin, end: c.yearAxisMax}
	}
	return r
}

func (c *CollectionUI) applyYearRange(r yearRange, rebuild bool) {
	if c.yearAxisMin >= c.yearAxisMax {
		return
	}
	if yearRangeIsFull(r, c.yearAxisMin, c.yearAxisMax) {
		r = yearRange{}
	} else {
		r = clampYearRange(r.start, r.end, c.yearAxisMin, c.yearAxisMax)
		if yearRangeIsFull(r, c.yearAxisMin, c.yearAxisMax) {
			r = yearRange{}
		}
	}
	if c.category == collectionCategoryPlane {
		if c.planeYears == r {
			return
		}
		c.planeYears = r
		c.resetPlanePosition()
		c.refreshPlaneAbilityScales()
	} else {
		if c.shipYears == r {
			return
		}
		c.shipYears = r
		c.ensureCurrentShip()
		c.refreshShipAbilityScales()
	}
	if rebuild {
		c.pendingRebuild = true
	}
}

func (c *CollectionUI) updateYearSelectorInput() {
	if c.yearSelector == nil || c.yearAxisMin >= c.yearAxisMax {
		c.yearDrag = yearHandleNone
		c.yearPickerOpen = false
		return
	}
	triggerRect := c.yearSelector.GetWidget().Rect
	if triggerRect.Empty() {
		c.yearDrag = yearHandleNone
		return
	}
	popupRect := yearPopupRect(triggerRect, c.metrics.Scale, c.width)
	point := image.Pt(ebiten.CursorPosition())
	pressed := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		switch {
		case point.In(triggerRect):
			c.openDropdown = collectionDropdownNone
			c.yearPickerOpen = !c.yearPickerOpen
			c.yearDrag = yearHandleNone
			return
		case c.yearPickerOpen && point.In(yearPopupResetRect(popupRect, c.metrics.Scale)):
			c.applyYearRange(yearRange{}, true)
			return
		case c.yearPickerOpen && point.In(popupRect):
			sliderTop := popupRect.Min.Y + int(math.Round(36*c.metrics.Scale))
			sliderBottom := popupRect.Min.Y + int(math.Round(88*c.metrics.Scale))
			if point.Y < sliderTop || point.Y > sliderBottom {
				return
			}
			geometry := newYearSelectorGeometry(popupRect, c.metrics.Scale)
			r := c.currentYearRange()
			startX := geometry.xForYear(r.start, c.yearAxisMin, c.yearAxisMax)
			endX := geometry.xForYear(r.end, c.yearAxisMin, c.yearAxisMax)
			if math.Abs(float64(point.X)-startX) <= math.Abs(float64(point.X)-endX) {
				c.yearDrag = yearHandleStart
			} else {
				c.yearDrag = yearHandleEnd
			}
			c.dragYearTo(float64(point.X), geometry)
		default:
			c.yearPickerOpen = false
			c.yearDrag = yearHandleNone
			return
		}
	}
	if !c.yearPickerOpen || c.yearDrag == yearHandleNone {
		return
	}
	if pressed {
		geometry := newYearSelectorGeometry(popupRect, c.metrics.Scale)
		c.dragYearTo(float64(point.X), geometry)
		return
	}
	c.yearDrag = yearHandleNone
	c.pendingRebuild = true
}

func (c *CollectionUI) dragYearTo(x float64, geometry yearSelectorGeometry) {
	value := geometry.yearAtX(x, c.yearAxisMin, c.yearAxisMax)
	r := c.currentYearRange()
	switch c.yearDrag {
	case yearHandleStart:
		r.start = min(value, r.end-1)
	case yearHandleEnd:
		r.end = max(value, r.start+1)
	default:
		return
	}
	c.applyYearRange(r, false)
}

func (c *CollectionUI) newShipNameCombo() *widget.ListComboButton {
	// 舰名下拉框只列出当前筛选结果，保证翻页、键盘和筛选始终指向同一批对象。
	ships := c.filteredShips()
	entries := make([]any, 0, len(ships))
	selected := collectionNameOption{}
	for _, ship := range ships {
		option := collectionNameOption{
			Name: ship.Name, Label: objUnit.GetShipDisplayName(ship.Name),
		}
		entries = append(entries, option)
		if ship.Name == c.curShip {
			selected = option
		}
	}
	if len(entries) == 0 {
		entries = append(entries, collectionNameOption{Label: i18n.Text(i18n.MsgCollectionNoMatchingShip)})
		selected = entries[0].(collectionNameOption)
	}
	return c.newCombo(
		entries, selected, 210,
		func(entry any) string {
			return i18n.Format(i18n.MsgCollectionShipName, map[string]any{
				"Value": entry.(collectionNameOption).Label,
			})
		},
		func(entry any) string { return entry.(collectionNameOption).Label },
		func(entry any) {
			option := entry.(collectionNameOption)
			if option.Name != "" {
				c.setCurrentShip(option.Name)
			}
		},
	)
}

func (c *CollectionUI) setShipNation(nation objUnit.Nation) {
	// 切换国籍后，当前舰船若不再命中筛选条件，就会自动跳到第一个可见舰船。
	c.shipNation = nation
	c.ensureCurrentShip()
	c.refreshShipAbilityScales()
	c.pendingRebuild = true
}

func (c *CollectionUI) setShipClass(class shipClassFilter) {
	// 舰种变化和国籍变化一样，需要重新保证当前舰船仍然有效。
	c.shipClass = class
	c.ensureCurrentShip()
	c.refreshShipAbilityScales()
	c.pendingRebuild = true
}

func (c *CollectionUI) setShipHistorical(filter historicalFilter) {
	// 历史属性变化后同样要保证当前舰船仍命中所选条件。
	if c.shipHistorical == filter {
		return
	}
	c.shipHistorical = filter
	c.ensureCurrentShip()
	c.refreshShipAbilityScales()
	c.pendingRebuild = true
}

func (c *CollectionUI) setCurrentShip(name string) {
	// 舰名选择器直接指定当前舰船，但仍然走 pendingRebuild，保证卡片内容同步刷新。
	c.curShip = name
	c.pendingRebuild = true
}

func (c *CollectionUI) setPlaneNation(nation objUnit.Nation) {
	// 只有筛选值真正变化时才回到第一架，避免焦点控件的重复事件覆盖键盘导航结果。
	if c.planeNation == nation {
		return
	}
	c.planeNation = nation
	c.resetPlanePosition()
	c.refreshPlaneAbilityScales()
	c.pendingRebuild = true
}

func (c *CollectionUI) setPlaneType(planeType planeTypeFilter) {
	// 机种切换和国籍切换的处理方式一致。
	if c.planeType == planeType {
		return
	}
	c.planeType = planeType
	c.resetPlanePosition()
	c.refreshPlaneAbilityScales()
	c.pendingRebuild = true
}

func (c *CollectionUI) setPlaneHistorical(filter historicalFilter) {
	// 历史属性切换后回到第一架飞机，并重建对比池。
	if c.planeHistorical == filter {
		return
	}
	c.planeHistorical = filter
	c.resetPlanePosition()
	c.refreshPlaneAbilityScales()
	c.pendingRebuild = true
}

func (c *CollectionUI) newCombo(
	entries []any,
	selected any,
	width int,
	buttonLabel func(any) string,
	entryLabel func(any) string,
	selectedHandler func(any),
) *widget.ListComboButton {
	// 所有下拉框都走同一套样式和选中回调，差异只来自条目生成器。
	faceSource := font.ForText(buttonLabel(selected), font.LocalizedUI(font.Kai))
	faceValue := text.Face(&text.GoTextFace{Source: faceSource, Size: c.metrics.ToolbarFont})
	face := &faceValue
	scale := c.metrics.Scale
	buttonImage := &widget.ButtonImage{
		Idle:    uiImage.NewNineSliceColor(color.RGBA{30, 28, 25, 235}),
		Hover:   uiImage.NewNineSliceColor(color.RGBA{80, 69, 52, 245}),
		Pressed: uiImage.NewNineSliceColor(color.RGBA{45, 40, 34, 255}),
	}
	textColor := &widget.ButtonTextColor{Idle: colorx.White, Hover: colorx.Gold, Pressed: colorx.White}
	sliderTrack := &widget.SliderTrackImage{
		Idle:  uiImage.NewNineSliceColor(color.RGBA{45, 40, 34, 255}),
		Hover: uiImage.NewNineSliceColor(color.RGBA{70, 61, 48, 255}),
	}
	sliderHandle := &widget.ButtonImage{
		Idle:    uiImage.NewNineSliceColor(color.RGBA{180, 158, 116, 255}),
		Hover:   uiImage.NewNineSliceColor(colorx.Gold),
		Pressed: uiImage.NewNineSliceColor(color.RGBA{145, 123, 83, 255}),
	}
	minHandleSize := int(math.Round(16 * scale))
	listImage := &widget.ScrollContainerImage{
		Idle: uiImage.NewNineSliceColor(color.RGBA{20, 19, 17, 250}),
		Mask: uiImage.NewNineSliceColor(color.White),
	}
	combo := widget.NewListComboButton(
		widget.ListComboButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(
			int(math.Round(float64(width)*scale)), int(math.Round(34*scale)),
		)),
		widget.ListComboButtonOpts.Entries(entries),
		widget.ListComboButtonOpts.InitialEntry(selected),
		widget.ListComboButtonOpts.ButtonParams(&widget.ButtonParams{
			Image: buttonImage,
			TextPadding: &widget.Insets{
				// 右侧为独立绘制的 V 形箭头留出空间，避免长舰名或宽字形与箭头重叠。
				Left: int(math.Round(12 * scale)), Right: int(math.Round(32 * scale)),
				Top: int(math.Round(6 * scale)), Bottom: int(math.Round(6 * scale)),
			},
		}),
		widget.ListComboButtonOpts.Text(face, nil, textColor),
		widget.ListComboButtonOpts.ListParams(&widget.ListParams{
			ScrollContainerImage: listImage,
			Slider: &widget.SliderParams{
				TrackImage: sliderTrack, HandleImage: sliderHandle, MinHandleSize: &minHandleSize,
			},
			EntryFace: face,
			EntryColor: &widget.ListEntryColor{
				Unselected:                 colorx.White,
				Selected:                   colorx.Gold,
				DisabledUnselected:         colorx.Gray,
				DisabledSelected:           colorx.Gray,
				SelectingBackground:        color.RGBA{80, 69, 52, 255},
				SelectedBackground:         color.RGBA{45, 40, 34, 255},
				FocusedBackground:          color.RGBA{65, 55, 43, 255},
				SelectingFocusedBackground: color.RGBA{90, 76, 57, 255},
				SelectedFocusedBackground:  color.RGBA{65, 55, 43, 255},
				DisabledSelectedBackground: color.RGBA{30, 28, 25, 255},
			},
			EntryTextPadding: &widget.Insets{
				Left: int(math.Round(12 * scale)), Right: int(math.Round(12 * scale)),
				Top: int(math.Round(6 * scale)), Bottom: int(math.Round(6 * scale)),
			},
		}),
		widget.ListComboButtonOpts.EntryLabelFunc(buttonLabel, entryLabel),
		widget.ListComboButtonOpts.EntrySelectedHandler(func(args *widget.ListComboButtonEntrySelectedEventArgs) {
			selectedHandler(args.Entry)
		}),
		// 方向键由图鉴导航独占；否则获得焦点的下拉框会先展开，再让本帧导航被 comboExpanded 拦截。
		widget.ListComboButtonOpts.DisableDefaultKeys(true),
		widget.ListComboButtonOpts.MaxContentHeight(int(math.Round(280*scale))),
	)
	c.comboButtons = append(c.comboButtons, combo)
	return combo
}

func collectionFace(size float64, source *text.GoTextFaceSource) *text.Face {
	// 统一字体生成入口，避免图鉴不同控件各自拼字号导致视觉不一致。
	face := text.Face(&text.GoTextFace{Source: font.LocalizedUI(source), Size: size})
	return &face
}

func (c *CollectionUI) toggleCategory() {
	// 分类切换后保留各自的筛选状态，便于在舰船和飞机页之间来回查看。
	if c.category == collectionCategoryShip {
		c.selectCategory(collectionCategoryPlane)
		return
	}
	c.selectCategory(collectionCategoryShip)
}

func (c *CollectionUI) selectCategory(category collectionCategory) {
	// 鼠标、EbitenUI 回调和 Tab 键统一走同一状态转换，确保两个分类的切换行为完全一致。
	c.openDropdown = collectionDropdownNone
	c.yearDrag = yearHandleNone
	c.yearPickerOpen = false
	if c.category == category {
		return
	}
	c.category = category
	c.pendingRebuild = true
}

func (c *CollectionUI) resetPlanePosition() {
	c.planeFirstIndex = 0
}

type planeCardGeometry struct {
	Scale         float64
	Width, Height int
	Gap, Padding  int
	VisibleCount  int
}

func (c *CollectionUI) calculatePlaneCardGeometry() planeCardGeometry {
	// 340×850 是飞机卡片的设计基准；宽高连同边距整体缩放，保证卡片始终完整落在视口内。
	viewport := c.layout.PlaneViewport
	scale := min(
		c.metrics.Scale,
		float64(viewport.Dy())/(850+24),
		float64(viewport.Dx())/(340+24),
	)
	scale = max(0.1, scale)
	width := max(1, int(math.Round(340*scale)))
	height := max(1, int(math.Round(850*scale)))
	gap := max(1, int(math.Round(18*scale)))
	padding := max(1, int(math.Round(12*scale)))
	availableWidth := max(1, viewport.Dx()-2*padding)
	visibleCount := max(1, (availableWidth+gap)/(width+gap))
	return planeCardGeometry{
		Scale: scale, Width: width, Height: height,
		Gap: gap, Padding: padding, VisibleCount: visibleCount,
	}
}

// collectionPlaneCardScale 返回飞机图鉴卡片图片的统一缩放倍率（乘在每架飞机的 GetDisplayScale 上）。
// 每架飞机的 GetDisplayScale 已把各自素材归一到约 10 像素/米，但 drawPlaneCard 的“按卡片框等比缩放”
// 会让不同大小的飞机各自填满固定图片框，导致长 22.5 米的 B-17G 和长 12.1 米的海獭式看起来一样大。
// 这里取全体机型在 GetDisplayScale 下的最大展示尺寸，统一乘上同一个倍率严格正比于真实长度/翼展，
// 使最大机型恰好占满卡片框，其余机型按真实比例缩小。special 测试机不参与计算（等同舰船蓝图处理）。
func collectionPlaneCardScale(cardScale float64) float64 {
	// 与 drawPlaneCard 的图片框一致：卡片基准宽 340，两侧各留 24，高 116。
	boxW := (340 - 48) * cardScale
	boxH := 116 * cardScale
	var maxDisplayW, maxDisplayH float64
	for _, name := range objUnit.AllPlaneNames {
		plane := objUnit.PlaneMap[name]
		if plane == nil || plane.Nation == objUnit.NationSpecial {
			continue
		}
		img := planeImg.GetOriginal(name)
		scale := planeImg.GetDisplayScale(name)
		if img == nil || scale <= 0 || img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
			continue
		}
		maxDisplayW = max(maxDisplayW, float64(img.Bounds().Dx())*scale)
		maxDisplayH = max(maxDisplayH, float64(img.Bounds().Dy())*scale)
	}
	if maxDisplayW <= 0 || maxDisplayH <= 0 || boxW <= 0 || boxH <= 0 {
		return 0
	}
	return min(boxW/maxDisplayW, boxH/maxDisplayH)
}

// collectionPlaneCardMinImageFill 是小尺寸飞机在卡片图片框内的最低填充比例。
// 全体飞机共用一个真实比例尺时，轻型战斗机会因 B-29 等大型机占满基准而显得过小。
const collectionPlaneCardMinImageFill = 0.62

// collectionPlaneCardDrawScale 返回单架飞机在卡片中使用的最终绘制倍率。
// 大机型继续使用全体飞机的统一比例尺，较小机型至少放大到图片框的 62%。
func collectionPlaneCardDrawScale(name string, ratio, cardScale float64) float64 {
	img := planeImg.GetOriginal(name)
	displayScale := planeImg.GetDisplayScale(name)
	if img == nil || displayScale <= 0 || img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		return 0
	}

	baseScale := displayScale * ratio
	if cardScale <= 0 {
		return baseScale
	}
	boxW := (340 - 48) * cardScale
	boxH := 116 * cardScale
	minimumScale := collectionPlaneCardMinImageFill * min(
		boxW/float64(img.Bounds().Dx()),
		boxH/float64(img.Bounds().Dy()),
	)
	return max(baseScale, minimumScale)
}

func (c *CollectionUI) maxPlaneFirstIndex() int {
	return max(0, len(c.filteredPlanes())-c.calculatePlaneCardGeometry().VisibleCount)
}

func (c *CollectionUI) clampPlaneFirstIndex() {
	c.planeFirstIndex = max(0, min(c.planeFirstIndex, c.maxPlaneFirstIndex()))
}

func (c *CollectionUI) movePlane(offset int) {
	// 左右箭头每次移动一个飞机卡片，并在首尾处停止，行为与原水平滚动条一致。
	c.planeFirstIndex = max(0, min(c.planeFirstIndex+offset, c.maxPlaneFirstIndex()))
}

func (c *CollectionUI) movePlaneType(offset int) {
	// 上下方向键切换机种；当前国籍下没有飞机的机种会被跳过，行为对齐舰船页的舰种导航。
	if offset == 0 || len(planeTypeFilters) == 0 {
		return
	}
	current := 0
	for idx, planeType := range planeTypeFilters {
		if planeType == c.planeType {
			current = idx
			break
		}
	}
	direction := 1
	if offset < 0 {
		direction = -1
	}
	for step := 1; step <= len(planeTypeFilters); step++ {
		idx := (current + direction*step + len(planeTypeFilters)) % len(planeTypeFilters)
		c.planeType = planeTypeFilters[idx]
		if len(c.filteredPlanes()) == 0 {
			continue
		}
		c.resetPlanePosition()
		c.refreshPlaneAbilityScales()
		c.pendingRebuild = true
		return
	}
	c.planeType = planeTypeFilters[current]
}

func clampFloat(value, minimum, maximum float64) float64 {
	return min(maximum, max(minimum, value))
}

func (c *CollectionUI) filteredShips() []*objUnit.BattleShip {
	// 舰船过滤顺序与“分类 -> 国籍 -> 名称”工具栏一致，方便用户和代码逻辑对应。
	ships := make([]*objUnit.BattleShip, 0, len(objUnit.AllShipNames))
	for _, name := range objUnit.AllShipNames {
		ship := objUnit.ShipMap[name]
		if ship == nil || (c.shipNation != objUnit.NationAll && ship.Nation != c.shipNation) ||
			!matchShipClass(ship.Type, c.shipClass) ||
			!matchHistoricalStatus(ship.Historical, c.shipHistorical) ||
			!matchYearRange(ship.Year, c.shipYears) {
			continue
		}
		ships = append(ships, ship)
	}
	return ships
}

func matchShipClass(shipType objUnit.ShipType, filter shipClassFilter) bool {
	// 图鉴里的“舰种”是大类而不是精细子类，所以这里要把多个底层类型合并到同一筛选项。
	switch filter {
	case shipClassAll:
		return true
	case shipClassCarrier:
		return shipType == objUnit.ShipTypeAircraftCarrier
	case shipClassAmphibs:
		return shipType == objUnit.ShipTypeAmphibs
	case shipClassBattleship:
		return shipType == objUnit.ShipTypeBattleShip
	case shipClassCruiser:
		return shipType == objUnit.ShipTypeCruiser
	case shipClassDestroyer:
		return shipType == objUnit.ShipTypeDestroyer
	case shipClassFrigate:
		return shipType == objUnit.ShipTypeFrigate
	case shipClassTorpedo:
		return shipType == objUnit.ShipTypeTorpedoBoat
	case shipClassSubmarine:
		return shipType == objUnit.ShipTypeSubmarine
	case shipClassCargo:
		return shipType == objUnit.ShipTypeCargo
	case shipClassHospital:
		return shipType == objUnit.ShipTypeHospital
	case shipClassRepair:
		return shipType == objUnit.ShipTypeRepair
	case shipClassSpecial:
		return shipType == objUnit.ShipTypeDefault
	default:
		return false
	}
}

func matchHistoricalStatus(status objUnit.HistoricalStatus, filter historicalFilter) bool {
	if filter == "" || filter == historicalFilterAll {
		return true
	}
	return string(status) == string(filter)
}

func (c *CollectionUI) filteredPlanes() []*objUnit.Plane {
	// 飞机页只按国籍和机种筛选，保持列表足够短，便于纵列和横向滚动展示。
	planes := make([]*objUnit.Plane, 0, len(objUnit.AllPlaneNames))
	for _, name := range objUnit.AllPlaneNames {
		plane := objUnit.PlaneMap[name]
		if plane == nil || (c.planeNation != objUnit.NationAll && plane.Nation != c.planeNation) ||
			!matchPlaneType(plane.Type, c.planeType) ||
			!matchHistoricalStatus(plane.Historical, c.planeHistorical) ||
			!matchYearRange(plane.Year, c.planeYears) {
			continue
		}
		planes = append(planes, c.selectedPlaneLoadout(plane))
	}
	return planes
}

// selectedPlaneLoadout 返回该飞机在图鉴中当前选中的挂载模板；没有多挂载时返回机体模板。
func (c *CollectionUI) selectedPlaneLoadout(plane *objUnit.Plane) *objUnit.Plane {
	variants := objUnit.PlaneLoadoutMap[plane.Name]
	if len(variants) < 2 {
		return plane
	}
	idx := c.planeLoadoutIdx[plane.Name]
	if idx < 0 || idx >= len(variants) {
		idx = 0
	}
	return variants[idx]
}

// cyclePlaneLoadout 在下一次绘制前切换到下一份挂载，并重算雷达图的比较尺度。
func (c *CollectionUI) cyclePlaneLoadout(name string) {
	variants := objUnit.PlaneLoadoutMap[name]
	if len(variants) < 2 {
		return
	}
	if c.planeLoadoutIdx == nil {
		c.planeLoadoutIdx = map[string]int{}
	}
	c.planeLoadoutIdx[name] = (c.planeLoadoutIdx[name] + 1) % len(variants)
	c.refreshPlaneAbilityScales()
}

// planeLoadoutName 返回挂载的本地化短名，未知 ID 直接回退到 ID。
func planeLoadoutName(id string) string {
	switch id {
	case "air_to_air":
		return i18n.Text(i18n.MsgPlaneLoadoutAirToAir)
	case "anti_ship":
		return i18n.Text(i18n.MsgPlaneLoadoutAntiShip)
	default:
		return id
	}
}

func matchPlaneType(planeType objUnit.PlaneType, filter planeTypeFilter) bool {
	// 飞机机种与配置枚举一一对应，只有“全部”是额外的宽松筛选项。
	return filter == planeTypeAll || string(planeType) == string(filter)
}

func (c *CollectionUI) ensureCurrentShip() {
	// 如果当前舰船被筛掉，就自动跳到筛选结果里的第一艘，避免卡片区显示空壳状态。
	ships := c.filteredShips()
	for _, ship := range ships {
		if ship.Name == c.curShip {
			return
		}
	}
	if len(ships) > 0 {
		c.curShip = ships[0].Name
	} else {
		c.curShip = ""
	}
}

func (c *CollectionUI) moveShip(offset int) {
	// 舰船导航是循环的，前后切换永远停在某一艘有效对象上。
	ships := c.filteredShips()
	if len(ships) == 0 {
		return
	}
	idx := 0
	for current, ship := range ships {
		if ship.Name == c.curShip {
			idx = current
			break
		}
	}
	idx = (idx + offset + len(ships)) % len(ships)
	c.curShip = ships[idx].Name
	c.pendingRebuild = true
}

func (c *CollectionUI) moveShipClass(offset int) {
	// 上下方向键只切换舰种，不改变国籍；没有当前国籍舰船的舰种会被跳过。
	if offset == 0 || len(shipClassFilters) == 0 {
		return
	}
	current := 0
	for idx, class := range shipClassFilters {
		if class == c.shipClass {
			current = idx
			break
		}
	}
	direction := 1
	if offset < 0 {
		direction = -1
	}
	for step := 1; step <= len(shipClassFilters); step++ {
		idx := (current + direction*step + len(shipClassFilters)) % len(shipClassFilters)
		c.shipClass = shipClassFilters[idx]
		ships := c.filteredShips()
		if len(ships) == 0 {
			continue
		}
		c.curShip = ships[0].Name
		c.refreshShipAbilityScales()
		c.pendingRebuild = true
		return
	}
	c.shipClass = shipClassFilters[current]
}

func (c *CollectionUI) drawShip(screen *ebiten.Image) {
	// 舰船页上半部分是纯蓝图，下半部分是档案、作战能力和来源三块内容。
	ship := objUnit.ShipMap[c.curShip]
	if ship == nil {
		c.drawer.drawText(
			screen,
			i18n.Text(i18n.MsgCollectionNoMatchingShip),
			80,
			float64(c.layout.ShipArchive.Y+40),
			24,
			font.LocalizedUI(font.Kai),
			colorx.White,
		)
		return
	}
	c.drawShipBlueprint(screen, ship)
	c.drawShipArchive(screen, ship)
	c.drawShipCombat(screen, ship)
	c.drawShipSource(screen, ship)
}

func (c *CollectionUI) drawShipBlueprint(screen *ebiten.Image, ship *objUnit.BattleShip) {
	// 蓝图区只放船体侧视和俯视图，不额外塞战力或档案信息。
	rect := c.layout.Blueprint
	bg := bgImg.MissionWindowParchment
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Scale(float64(rect.Dx())/float64(bg.Bounds().Dx()), float64(rect.Dy())/float64(bg.Bounds().Dy()))
	opts.GeoM.Translate(float64(rect.Min.X), float64(rect.Min.Y))
	screen.DrawImage(bg, opts)
	vector.StrokeRect(
		screen,
		float32(rect.Min.X),
		float32(rect.Min.Y),
		float32(rect.Dx()),
		float32(rect.Dy()),
		4,
		colorx.Silver,
		false,
	)

	innerX, innerY := float64(rect.Min.X+24), float64(rect.Min.Y+18)
	innerW, innerH, minGap := collectionBlueprintInnerSize(rect)
	_, barY, _, _ := collectionBlueprintScaleBarOrigin(rect, c.metrics.Scale)
	usableH := min(innerH, barY-8-innerY)
	if usableH < 0 {
		usableH = 0
	}
	sideImage := collectionUsableBlueprintImage(shipImg.GetSide(ship.Name, 4))
	topImage := collectionUsableBlueprintImage(shipImg.GetTop(ship.Name, 4))
	scale := collectionShipBlueprintDrawScale(
		c.shipBlueprintScale, ship, sideImage, topImage, innerW, usableH, minGap,
	)
	_, sideH := collectionImageRotatedSize(sideImage, 0)
	_, topH := collectionImageRotatedSize(topImage, 90)
	sideH *= scale
	topH *= scale
	gap := collectionBlueprintViewGap(usableH, sideH, topH, minGap)
	contentH := sideH + topH
	if sideH > 0 && topH > 0 {
		contentH += gap
	}
	startY := innerY
	if usableH > contentH {
		startY += (usableH - contentH) / 2
	}
	if sideH > 0 {
		c.drawer.drawCollectionImageScaled(screen, sideImage, innerX, startY, innerW, sideH, 0, scale)
	}
	if topH > 0 {
		topY := startY + sideH
		if sideH > 0 {
			topY += gap
		}
		c.drawer.drawCollectionImageScaled(screen, topImage, innerX, topY, innerW, topH, 90, scale)
	}
	c.drawer.drawCollectionScaleBar(
		screen,
		rect,
		collectionShipLengthPixels(sideImage, topImage, scale),
		ship.Length,
		c.metrics.Scale,
	)
}

func (c *CollectionUI) drawShipArchive(screen *ebiten.Image, ship *objUnit.BattleShip) {
	// 档案卡片优先使用 reference 里的标准资料，缺失时才退回到配置字段。
	card := c.layout.ShipArchive
	scale := c.metrics.Scale
	c.drawer.drawCollectionCard(screen, card, i18n.Text(i18n.MsgCollectionShipArchive), c.metrics)
	ref := objRef.GetReference(ship.Name)
	shipName := objUnit.GetShipDisplayName(ship.Name)
	c.drawFittedText(
		screen, shipName, card.X+20*scale, card.Y+54*scale,
		card.W-40*scale, c.metrics.ShipName, font.LocalizedUI(font.Hang), colorx.White,
		image.Point{}, []string{shipName},
	)
	if position := c.currentShipPositionLabel(); position != "" {
		c.drawer.drawText(
			screen, position, card.X+20*scale, card.Y+88*scale,
			c.metrics.Body, font.LocalizedUI(font.Kai), color.RGBA{175, 165, 150, 255},
		)
	}
	c.drawCompactInfoItems(screen, shipArchiveInfoItems(ship, ref), card, card.Y+116*scale)
}

func (c *CollectionUI) currentShipPositionLabel() string {
	position, total := 0, 0
	for _, name := range objUnit.AllShipNames {
		ship := objUnit.ShipMap[name]
		if ship == nil || (c.shipNation != objUnit.NationAll && ship.Nation != c.shipNation) ||
			!matchShipClass(ship.Type, c.shipClass) || !matchYearRange(ship.Year, c.shipYears) {
			continue
		}
		total++
		if ship.Name == c.curShip {
			position = total
		}
	}
	if position == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d", position, total)
}

// shipCollectionCostValue 返回图鉴中展示的费用文本。
// 航母展示舰体费 + 舰载机费合计；其他舰种只展示舰体费。
func shipCollectionCostValue(ship *objUnit.BattleShip) string {
	totalFunds := ship.FundsCost
	for _, group := range ship.Aircraft.Groups {
		if plane, ok := objUnit.PlaneMap[group.Name]; ok {
			totalFunds += group.MaxCount * plane.FundsCost
		}
	}
	return i18n.Format(i18n.MsgValueCost, map[string]any{
		"Funds":   totalFunds,
		"Seconds": ship.TimeCost,
	})
}

// formatCollectionYear 返回档案中的年份文本；未完工、仅试验机、少量生产、图纸与架空单位在年份后加括号备注。
// 史实单位只显示年份，避免每个史实单位都多出一段无信息量的标注。
func formatCollectionYear(year int, status objUnit.HistoricalStatus) string {
	yearText := "--"
	if year != 0 {
		yearText = fmt.Sprintf("%d", year)
	}
	if status == "" || status == objUnit.HistoricalStatusReal {
		return yearText
	}
	return i18n.Format(i18n.MsgCollectionYearWithHistorical, map[string]any{
		"Year": yearText, "Status": status.ToDisplay(),
	})
}

func shipArchiveInfoItems(ship *objUnit.BattleShip, ref *objRef.Reference) []objRef.InfoItem {
	// reference 只保留精细舰种名称，其余档案数据全部来自 ships.json5 初始化后的舰船对象。
	width := ship.Width
	if ship.DisplayWidth > 0 {
		width = ship.DisplayWidth
	}
	items := []objRef.InfoItem{
		{Label: i18n.Text(i18n.MsgCollectionNationLabel), Value: ship.Nation.ToDisplay()},
		{Label: i18n.Text(i18n.MsgCollectionTypeLabel), Value: shipTypeDisplayValue(ship, ref)},
		{
			Label: i18n.Text(i18n.MsgCollectionYear),
			Value: formatCollectionYear(ship.Year, ship.Historical),
		},
		{
			Label: i18n.Text(i18n.MsgCollectionDimensions),
			Value: i18n.Format(i18n.MsgValueLengthWidth, map[string]any{
				"Length": formatShipArchiveNumber(ship.Length),
				"Width":  formatShipArchiveNumber(width),
			}),
		},
		{Label: i18n.Text(i18n.MsgCollectionTonnage), Value: fmt.Sprintf("%.0f", ship.Tonnage)},
	}
	// 潜艇水下航速可能高于水面（如 XXI 型），只给一档“速度”会误导，必须分开展示。
	items = append(items, shipArchiveSpeedItems(ship)...)
	return append(
		items,
		objRef.InfoItem{Label: i18n.Text(i18n.MsgCollectionCost), Value: shipCollectionCostValue(ship)},
		objRef.InfoItem{
			Label: i18n.Text(i18n.MsgCollectionHorizontalDR),
			Value: formatShipArchiveNumber(ship.HorizontalDamageReduction*100) + "%",
		},
		objRef.InfoItem{
			Label: i18n.Text(i18n.MsgCollectionVerticalDR),
			Value: formatShipArchiveNumber(ship.VerticalDamageReduction*100) + "%",
		},
	)
}

// shipArchiveSpeedItems 返回图鉴中的航速行。
// 水面舰艇只有一档航速；潜艇同时给出水面与水下两档，避免水下更快时被误读。
func shipArchiveSpeedItems(ship *objUnit.BattleShip) []objRef.InfoItem {
	knotsItem := func(label i18n.MessageID, knots float64) objRef.InfoItem {
		return objRef.InfoItem{
			Label: i18n.Text(label),
			Value: i18n.Format(
				i18n.MsgValueKnots,
				map[string]any{"Value": formatShipArchiveNumber(knots)},
			),
		}
	}
	if ship.Type != objUnit.ShipTypeSubmarine {
		return []objRef.InfoItem{knotsItem(i18n.MsgCollectionSpeed, ship.MaxSpeedKnots())}
	}
	return []objRef.InfoItem{
		knotsItem(i18n.MsgCollectionSpeedSurface, ship.MaxSpeedKnots()),
		knotsItem(i18n.MsgCollectionSpeedSubmerged, ship.SubmergedMaxSpeedKnots()),
	}
}

func shipTypeDisplayValue(ship *objUnit.BattleShip, ref *objRef.Reference) string {
	display := ship.Type.ToDisplay()
	if ref != nil && strings.TrimSpace(ref.Type) != "" {
		display = strings.TrimSpace(ref.Type)
	}
	if ship.TypeAbbr == "" {
		return display
	}
	return i18n.Format(i18n.MsgTypeWithAbbr, map[string]any{"Type": display, "Abbr": ship.TypeAbbr})
}

func formatShipArchiveNumber(value float64) string {
	// 航速最多保留一位小数；同时避免初始化换算带来的浮点尾数。
	return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0")
}

func (c *CollectionUI) drawShipCombat(screen *ebiten.Image, ship *objUnit.BattleShip) {
	// 作战卡片左边展示武装，右边展示雷达，顶部补一行总战力，方便快速扫读。
	card := c.layout.ShipCombat
	scale := c.metrics.Scale
	c.drawer.drawCollectionCard(screen, card, i18n.Text(i18n.MsgCollectionCombat), c.metrics)
	label := i18n.Text(i18n.MsgCollectionTotalPower)
	value := fmt.Sprintf("%d", ship.CombatPower.Total)
	labelX, valueX := combatPowerHeaderPositions(card, scale, label, value)
	c.drawer.drawText(
		screen, label, labelX, card.Y+18*scale,
		c.metrics.Body, font.LocalizedUI(font.Kai), color.RGBA{214, 201, 178, 255},
	)
	c.drawer.drawText(
		screen, value, valueX, card.Y+15*scale,
		24*scale, font.JetbrainsMono, colorx.White,
	)
	if ship.Type.IsCarrierLike() {
		c.powerHits = append(c.powerHits, combatPowerHitArea{
			Rect: image.Rect(
				int(labelX-8*scale), int(card.Y+8*scale),
				int(card.X+card.W-14*scale), int(card.Y+48*scale),
			),
			Subject: radarSubject{Name: objUnit.GetShipDisplayName(ship.Name), Power: ship.CombatPower},
		})
	}

	weaponW := card.W * 0.44
	items := shipArmamentItems(ship)
	weaponCard := collectionCard{X: card.X, Y: card.Y, W: weaponW, H: card.H}
	c.drawArmamentItems(screen, items, weaponCard, card.Y+58*scale)

	radius := min(card.H*0.28, (card.W-weaponW)*0.30)
	radius = max(48, radius)
	centerX := card.X + weaponW + (card.W-weaponW)/2
	centerY := card.Y + card.H/2 + 12
	hits := c.drawer.drawAbilityRadar(
		screen,
		centerX,
		centerY,
		radius,
		radarSubject{
			Name:  objUnit.GetShipDisplayName(ship.Name),
			Power: ship.CombatPower,
		},
		c.shipScales,
		image.Point{},
		c.metrics.RadarLabel,
	)
	c.radarHits = append(c.radarHits, hits...)
	c.drawRadarScaleNote(
		screen, card.X+weaponW+12*scale, card.Y+card.H-38*scale,
		card.W-weaponW-24*scale, c.metrics.RadarLabel,
		i18n.Text(i18n.MsgCollectionRelativeNote),
	)
}

func combatPowerHeaderPositions(card collectionCard, scale float64, label, value string) (float64, float64) {
	valueWidth := layout.CalcTextWidth(value, 24*scale, font.JetbrainsMono)
	valueX := card.X + card.W - 20*scale - valueWidth
	labelWidth := estimateCollectionTextWidth(label, 18*scale)
	labelX := valueX - 14*scale - labelWidth
	return labelX, valueX
}

func (c *CollectionUI) drawRadarScaleNote(
	screen *ebiten.Image, x, y, width, fontSize float64, note string,
) {
	lineHeight := fontSize * 1.25
	for idx, line := range radarScaleNoteLines(note, width, fontSize) {
		if idx >= 2 {
			break
		}
		lineWidth := estimateCollectionTextWidth(line, fontSize)
		c.drawer.drawText(
			screen, line, x+(width-lineWidth)/2, y+float64(idx)*lineHeight,
			fontSize, font.LocalizedUI(font.Kai), color.RGBA{175, 165, 150, 255},
		)
	}
}

// radarScaleNoteLines 将雷达说明拆成最多两行。
// 文案中的换行符用于指定断行位置，避免中文按字宽换行时把 P95 这类短词拆开。
func radarScaleNoteLines(note string, width, fontSize float64) []string {
	lines := make([]string, 0, 2)
	for _, paragraph := range strings.Split(note, "\n") {
		if len(lines) >= 2 {
			break
		}
		lines = append(lines, wrapCollectionText(paragraph, width, fontSize)...)
	}
	return lines
}

func (c *CollectionUI) drawCompactInfoItems(
	screen *ebiten.Image, items []objRef.InfoItem, card collectionCard, startY float64,
) {
	c.drawInfoItems(screen, items, card, startY, false)
}

func (c *CollectionUI) drawArmamentItems(
	screen *ebiten.Image, items []objRef.InfoItem, card collectionCard, startY float64,
) {
	// 英文/俄文的武装数值带完整型号，单行键值会把数值挤成省略号，因此标签与数值各占一行。
	c.drawInfoItems(screen, items, card, startY, i18n.CurrentLanguage().UsesWordWrapping())
}

func (c *CollectionUI) drawInfoItems(
	screen *ebiten.Image, items []objRef.InfoItem, card collectionCard, startY float64, stacked bool,
) {
	// 这里不是完整表格，只是紧凑的键值排版，所以会对文本长度做保守截断。
	fontSize := c.metrics.Body
	rowHeight := fontSize * 1.35
	valueGap := 0.0
	if stacked {
		// 标签与数值贴在一起，数值到下一项标签之间留出稍大的间隙，形成清晰的分组。
		valueGap = fontSize * 1.1
		rowHeight = valueGap + fontSize*1.4
	}
	scale := c.metrics.Scale
	labelX := card.X + 20*scale
	maxRows := max(1, int((card.Y+card.H-startY-10*scale)/rowHeight))
	visibleItems := min(len(items), maxRows)
	for idx, item := range items[:visibleItems] {
		y := startY + float64(idx)*rowHeight
		c.drawer.drawText(
			screen, item.Label, labelX, y,
			fontSize, font.LocalizedUI(font.Kai), color.RGBA{214, 201, 178, 255},
		)
		if stacked {
			// 数值缩进一行，避免和下一项的标签混在一起。
			valueX := labelX + 14*scale
			if item.Nuclear {
				markSize := fontSize * nuclearMarkSizeRatio
				c.drawer.drawNuclearMark(
					screen, valueX, y+valueGap+(fontSize-markSize)/2, markSize,
				)
				valueX += nuclearMarkOffset(fontSize)
			}
			c.drawFittedText(
				screen, item.Value, valueX, y+valueGap,
				card.X+card.W-16*scale-valueX, fontSize, font.LocalizedUI(font.Kai), colorx.White,
				image.Point{}, []string{item.Label, item.Value},
			)
			continue
		}
		valueX := compactInfoValueX(item.Label, card, fontSize, scale)
		if item.Nuclear {
			markSize := fontSize * nuclearMarkSizeRatio
			c.drawer.drawNuclearMark(
				screen, valueX, y+(fontSize-markSize)/2, markSize,
			)
			valueX += nuclearMarkOffset(fontSize)
		}
		maxWidth := card.X + card.W - 16*scale - valueX
		c.drawFittedText(
			screen, item.Value, valueX, y, maxWidth, fontSize, font.LocalizedUI(font.Kai), colorx.White,
			image.Point{}, []string{item.Label + "  " + item.Value},
		)
	}
	if visibleItems >= len(items) {
		return
	}
	// 省略号画在最后一条完整内容之后，不能覆盖它（否则会白白少显示一行）；
	// 极矮窗口连省略号都放不下时直接省略。
	ellipsisY := startY + float64(visibleItems)*rowHeight
	if ellipsisY+fontSize <= card.Y+card.H {
		c.drawer.drawText(
			screen, "…", labelX, ellipsisY,
			fontSize, font.LocalizedUI(font.Kai), colorx.White,
		)
	}
}

func (c *CollectionUI) drawFittedText(
	screen *ebiten.Image, value string, x, y, maxWidth, fontSize float64,
	textFont *text.GoTextFaceSource, textColor color.Color, screenOffset image.Point, tooltipLines []string,
) {
	display, truncated := truncateCollectionText(value, maxWidth, fontSize, textFont)
	c.drawer.drawText(screen, display, x, y, fontSize, textFont, textColor)
	if !truncated {
		return
	}
	if len(tooltipLines) == 0 {
		tooltipLines = []string{value}
	}
	c.addTruncatedTextHit(x, y, maxWidth, fontSize, screenOffset, tooltipLines)
}

func (c *CollectionUI) addTruncatedTextHit(
	x, y, width, fontSize float64, screenOffset image.Point, lines []string,
) {
	if width <= 0 || len(lines) == 0 {
		return
	}
	c.textHits = append(c.textHits, truncatedTextHitArea{
		Rect: image.Rect(
			int(math.Floor(x))+screenOffset.X,
			int(math.Floor(y))+screenOffset.Y,
			int(math.Ceil(x+width))+screenOffset.X,
			int(math.Ceil(y+fontSize*1.3))+screenOffset.Y,
		),
		Lines: append([]string(nil), lines...),
	})
}

func compactInfoValueX(label string, card collectionCard, fontSize, scale float64) float64 {
	// value 始终放在 label 实际宽度之后；长舰载机名称不再受固定列宽上限影响。
	labelX := card.X + 20*scale
	return max(card.X+76*scale, labelX+estimateCollectionTextWidth(label, fontSize)+16*scale)
}

func shipArmamentItems(ship *objUnit.BattleShip) []objRef.InfoItem {
	// 舰船武装直接采用 reference 摘要；航母的舰载机已经按角色写入配置，不再从编组重复追加。
	items := []objRef.InfoItem{}
	ref := objRef.GetReference(ship.Name)
	if ref != nil {
		items = append(items, ref.Armaments...)
	}
	if len(items) == 0 {
		items = append(items, objRef.InfoItem{
			Label: i18n.Text(i18n.MsgCollectionArmaments),
			Value: i18n.Text(i18n.MsgCollectionNone),
		})
	}
	return items
}

func (c *CollectionUI) drawShipSource(screen *ebiten.Image, ship *objUnit.BattleShip) {
	// 来源卡片不做外链抓取，只展示本地配置和 reference 数据，保持图鉴离线可用。
	card := c.layout.ShipSource
	scale := c.metrics.Scale
	c.drawer.drawCollectionCard(screen, card, i18n.Text(i18n.MsgCollectionHistorySource), c.metrics)
	ref := objRef.GetReference(ship.Name)
	if ref == nil {
		c.drawer.drawText(
			screen, i18n.Text(i18n.MsgCollectionNoHistory), card.X+20*scale, card.Y+58*scale,
			c.metrics.History, font.LocalizedUI(font.Kai), colorx.White,
		)
		return
	}
	fontSize := c.metrics.History
	if i18n.CurrentLanguage().UsesLatinVisualScale() {
		fontSize *= 0.82
	}
	lineHeight := fontSize * 1.35
	contentWidth := card.W - 40*scale
	descriptionLines := wrapCollectionText(ref.Description, card.W-40*scale, fontSize)
	authorLines := []string{}
	if ref.Author != "" {
		authorText := i18n.Format(i18n.MsgCollectionAssetAuthor, map[string]any{"Author": ref.Author})
		authorLines = wrapCollectionText(authorText, contentWidth, fontSize)
	}
	linkLines := make([][]string, min(2, len(ref.Links)))
	metadataLines := len(authorLines)
	for idx := range linkLines {
		linkLines[idx] = wrapCollectionText(
			fmt.Sprintf("[%d] %s", idx+1, ref.Links[idx].Name), contentWidth, fontSize,
		)
		metadataLines += len(linkLines[idx])
	}
	descriptionY := card.Y + 56*scale
	// 历史正文之后固定留一行空白，再按内容流顺序绘制作者和链接。
	reservedHeight := float64(metadataLines+1)*lineHeight + 12*scale
	maxLines := max(1, int((card.Y+card.H-descriptionY-reservedHeight)/lineHeight))
	drawnLines, descriptionTruncated := c.drawer.drawCollectionLines(
		screen, descriptionLines, card.X+20*scale, descriptionY,
		card.W-40*scale, fontSize, lineHeight, font.LocalizedUI(font.Kai), maxLines, colorx.White,
	)
	if descriptionTruncated {
		c.addTruncatedTextHit(
			card.X+20*scale,
			descriptionY+float64(drawnLines-1)*lineHeight,
			contentWidth,
			fontSize,
			image.Point{},
			[]string{ref.Description},
		)
	}
	metaY := descriptionY + float64(drawnLines+1)*lineHeight
	for _, line := range authorLines {
		c.drawer.drawText(
			screen, line, card.X+20*scale, metaY, fontSize,
			font.LocalizedUI(font.Kai), color.RGBA{214, 201, 178, 255},
		)
		metaY += lineHeight
	}
	for idx, lines := range linkLines {
		for _, line := range lines {
			area := clickableArea{
				X: card.X + 20*scale, Y: metaY,
				W: estimateCollectionTextWidth(line, fontSize), H: fontSize * 1.25,
			}
			clr := colorx.White
			if isHoverArea(area) {
				clr = colorx.SkyBlue
			}
			c.drawer.drawText(screen, line, area.X, area.Y, fontSize, font.LocalizedUI(font.Kai), clr)
			c.links = append(c.links, collectionLink{Area: area, URL: ref.Links[idx].URL})
			metaY += lineHeight
		}
	}
}

func (c *CollectionUI) drawPlanes(screen *ebiten.Image) {
	// 飞机页只横向排列完整卡片；可见范围由两侧箭头按单架飞机步进。
	viewport := c.layout.PlaneViewport
	if c.planeCanvas == nil || c.planeCanvas.Bounds().Dx() != viewport.Dx() ||
		c.planeCanvas.Bounds().Dy() != viewport.Dy() {
		c.planeCanvas = ebiten.NewImage(viewport.Dx(), viewport.Dy())
	}
	c.planeCanvas.Clear()
	vector.FillRect(
		c.planeCanvas,
		0,
		0,
		float32(viewport.Dx()),
		float32(viewport.Dy()),
		color.RGBA{12, 12, 12, 150},
		false,
	)

	planes := c.filteredPlanes()
	if len(planes) == 0 {
		c.drawer.drawText(
			c.planeCanvas, i18n.Text(i18n.MsgCollectionNoMatchingPlane),
			24*c.metrics.Scale, 30*c.metrics.Scale, c.metrics.CardTitle, font.LocalizedUI(font.Kai), colorx.White,
		)
	} else {
		geometry := c.calculatePlaneCardGeometry()
		maxFirst := max(0, len(planes)-geometry.VisibleCount)
		c.planeFirstIndex = max(0, min(c.planeFirstIndex, maxFirst))
		visibleCount := min(geometry.VisibleCount, len(planes)-c.planeFirstIndex)
		contentWidth := visibleCount*geometry.Width + max(0, visibleCount-1)*geometry.Gap
		startX := (viewport.Dx() - contentWidth) / 2
		y := (viewport.Dy() - geometry.Height) / 2
		for column := 0; column < visibleCount; column++ {
			plane := planes[c.planeFirstIndex+column]
			x := startX + column*(geometry.Width+geometry.Gap)
			c.drawPlaneCard(
				c.planeCanvas, plane, x, y, geometry.Width, geometry.Height,
				geometry.Scale, viewport.Min,
				c.planeFirstIndex+column+1, len(planes),
			)
		}
	}

	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Translate(float64(viewport.Min.X), float64(viewport.Min.Y))
	screen.DrawImage(c.planeCanvas, opts)
	vector.StrokeRect(
		screen,
		float32(viewport.Min.X),
		float32(viewport.Min.Y),
		float32(viewport.Dx()),
		float32(viewport.Dy()),
		2,
		color.RGBA{214, 201, 178, 180},
		false,
	)
}

func (c *CollectionUI) drawPlaneCard(
	screen *ebiten.Image, plane *objUnit.Plane, x, y, width, height int,
	scale float64, screenOffset image.Point, index, total int,
) {
	// 每张飞机卡片从上到下固定分为：标题、素材、基础数据、武器配置、雷达图和总战力。
	px := func(value float64) float64 { return value * scale }
	vector.FillRect(
		screen,
		float32(x),
		float32(y),
		float32(width),
		float32(height),
		color.RGBA{25, 23, 20, 235},
		false,
	)
	vector.StrokeRect(
		screen,
		float32(x),
		float32(y),
		float32(width),
		float32(height),
		1.5,
		color.RGBA{214, 201, 178, 190},
		false,
	)
	c.drawFittedText(
		screen, objUnit.GetPlaneTitle(plane.Name), float64(x)+px(20), float64(y)+px(20),
		float64(width)-px(40), px(27), font.LocalizedUI(font.Hang), colorx.White, screenOffset, nil,
	)
	subtitle := plane.Nation.ToDisplay() + " · " + plane.Type.ToDisplay()
	switchableLoadout := len(objUnit.PlaneLoadoutMap[plane.Name]) > 1
	subtitleWidth := float64(width) - px(40)
	var loadoutLabel string
	var buttonFontSize, buttonWidth float64
	if switchableLoadout {
		// 挂载开关使用独立按钮，不能拼在机型副标题里被截断。
		loadoutLabel = i18n.Text(i18n.MsgPlaneLoadout) + ": " + planeLoadoutName(plane.LoadoutId)
		buttonFontSize = px(14)
		buttonWidth = min(
			estimateCollectionTextWidth(loadoutLabel, buttonFontSize)+px(18), px(170),
		)
		subtitleWidth -= buttonWidth + px(10)
	}
	c.drawFittedText(
		screen, subtitle,
		float64(x)+px(20), float64(y)+px(54), subtitleWidth, px(18),
		font.LocalizedUI(font.Kai), color.RGBA{175, 165, 150, 255}, screenOffset, nil,
	)
	if switchableLoadout {
		buttonHeight := px(18)
		buttonX := float64(x+width) - px(20) - buttonWidth
		buttonY := float64(y) + px(59)
		area := clickableArea{
			X: buttonX + float64(screenOffset.X), Y: buttonY + float64(screenOffset.Y),
			W: buttonWidth, H: buttonHeight,
		}
		buttonFill := color.RGBA{52, 45, 34, 220}
		if isHoverArea(area) {
			buttonFill = color.RGBA{91, 76, 51, 255}
		}
		vector.FillRect(
			screen,
			float32(buttonX),
			float32(buttonY),
			float32(buttonWidth),
			float32(buttonHeight),
			buttonFill,
			false,
		)
		vector.StrokeRect(
			screen,
			float32(buttonX),
			float32(buttonY),
			float32(buttonWidth),
			float32(buttonHeight),
			1,
			color.RGBA{214, 201, 178, 190},
			false,
		)
		c.drawFittedText(
			screen, loadoutLabel, buttonX+px(7), buttonY+px(1), buttonWidth-px(14), buttonFontSize,
			font.LocalizedUI(font.Kai), colorx.White, screenOffset, nil,
		)
		c.planeLoadoutHits = append(c.planeLoadoutHits, planeLoadoutHit{
			PlaneName: plane.Name,
			Area:      area,
		})
	}
	if total > 0 {
		posText := fmt.Sprintf("%d/%d", index, total)
		posFont := font.ForText(posText, font.LocalizedUI(font.Kai))
		posWidth := estimateCollectionTextWidth(posText, px(18))
		c.drawer.drawText(
			screen, posText,
			float64(x+width)-px(20)-posWidth, float64(y)+px(18),
			px(18), posFont, color.RGBA{175, 165, 150, 255},
		)
	}
	baseScale := collectionPlaneCardDrawScale(plane.Name, c.planeScaleRatio, scale)
	if baseScale <= 0 {
		// 兜底：拿不到统一倍率时退回单机素材比例，避免飞机完全消失。
		baseScale = planeImg.GetDisplayScale(plane.Name)
	}
	c.drawer.drawCollectionImageAtBaseScale(
		screen, planeImg.GetOriginal(plane.Name), float64(x)+px(24), float64(y)+px(78),
		float64(width)-px(48), px(116), 0, baseScale,
	)

	sectionY := y + int(math.Round(px(208)))
	c.drawPlaneSectionTitle(screen, x, sectionY, width, scale, i18n.Text(i18n.MsgCollectionBasicData))
	bodyFont := font.LocalizedUI(font.Kai)
	basicLines := []string{
		i18n.Text(i18n.MsgCollectionYear) + " " + formatCollectionYear(plane.Year, plane.Historical),
		i18n.Format(i18n.MsgCollectionDurability, map[string]any{"Value": fmt.Sprintf("%.0f", plane.TotalHP)}),
		i18n.Text(i18n.MsgCollectionDimensions) + " " + i18n.Format(
			i18n.MsgValueLengthWidth, map[string]any{
				"Length": formatShipArchiveNumber(plane.Length),
				"Width":  formatShipArchiveNumber(plane.Width),
			},
		),
		i18n.Format(
			i18n.MsgCollectionPlaneSpeed,
			map[string]any{"Value": fmt.Sprintf("%.0f", objUnit.PlaneSpeedInternalToKMH(plane.MaxSpeed))},
		),
		i18n.Format(
			i18n.MsgCollectionRange,
			map[string]any{"Value": fmt.Sprintf("%.0f", plane.Range*objUnit.PlaneRangeDisplayScale)},
		),
	}
	// 5 行基础数据（含年份）沿用 20px 行距，在武器小节前留出余量。
	for idx, line := range basicLines {
		c.drawFittedText(
			screen, line, float64(x)+px(22), float64(sectionY)+px(28+float64(idx)*20),
			float64(width)-px(44), px(18), bodyFont, colorx.White, screenOffset, nil,
		)
	}

	weaponY := sectionY + int(math.Round(px(150)))
	c.drawPlaneSectionTitle(screen, x, weaponY, width, scale, i18n.Text(i18n.MsgCollectionWeaponConfig))
	weaponLines := planeWeaponLines(plane)
	const maxWeaponRows = 6
	for idx := 0; idx < min(len(weaponLines), maxWeaponRows); idx++ {
		lineY := float64(weaponY) + px(34+float64(idx)*24)
		if idx == maxWeaponRows-1 && len(weaponLines) > maxWeaponRows {
			c.drawer.drawText(
				screen, "…", float64(x)+px(22), lineY, px(18), bodyFont, colorx.White,
			)
			c.addTruncatedTextHit(
				float64(x)+px(22), lineY, float64(width)-px(44), px(18),
				screenOffset, weaponLines[idx:],
			)
			break
		}
		c.drawFittedText(
			screen, weaponLines[idx], float64(x)+px(22), lineY, float64(width)-px(44),
			px(18), bodyFont, colorx.White, screenOffset, nil,
		)
	}

	radarY := weaponY + int(math.Round(px(184)))
	c.drawPlaneSectionTitle(screen, x, radarY, width, scale, i18n.Text(i18n.MsgCollectionCombatAbility))
	radarCenterX, radarCenterY := float64(x+width/2), float64(radarY)+px(114)
	hits := c.drawer.drawAbilityRadar(
		screen, radarCenterX, radarCenterY, px(70),
		radarSubject{Name: objUnit.GetPlaneDisplayName(plane.Name), Power: plane.CombatPower, IsPlane: true},
		c.planeScales, screenOffset, px(14),
	)
	viewportScreen := c.layout.PlaneViewport
	for _, hit := range hits {
		if hit.LabelRect.Overlaps(viewportScreen) {
			c.radarHits = append(c.radarHits, hit)
		}
	}
	c.drawRadarScaleNote(
		screen, float64(x)+px(20), float64(radarY)+px(208), float64(width)-px(40), px(14),
		i18n.Format(i18n.MsgCollectionFormationNote, map[string]any{"Count": plane.CombatPower.FormationSize}),
	)
	formationLabel := i18n.Format(
		i18n.MsgCollectionFormationPower,
		map[string]any{"Count": plane.CombatPower.FormationSize},
	)
	valueText := fmt.Sprintf("%d", plane.CombatPower.Total)
	valueSize := px(26)
	valueX := float64(x+width) - px(22) - estimateCollectionTextWidth(valueText, valueSize)
	labelX := float64(x) + px(22)
	labelSize := px(18)
	labelMaxWidth := valueX - labelX - px(12)
	if labelWidth := estimateCollectionTextWidth(formationLabel, labelSize); labelWidth > labelMaxWidth {
		labelSize *= labelMaxWidth / labelWidth
	}
	c.drawer.drawText(
		screen,
		formationLabel,
		labelX,
		float64(y+height)-px(48),
		labelSize,
		bodyFont,
		color.RGBA{214, 201, 178, 255},
	)
	c.drawer.drawText(
		screen,
		valueText,
		valueX,
		float64(y+height)-px(52),
		valueSize,
		font.JetbrainsMono,
		colorx.White,
	)
}

func (c *CollectionUI) drawPlaneSectionTitle(
	screen *ebiten.Image, x, y, width int, scale float64, title string,
) {
	// 小节标题统一使用短横线分隔，保持飞机卡片的纵向阅读节奏。
	titleX := float64(x) + 20*scale
	titleSize := 18 * scale
	c.drawer.drawText(
		screen,
		title,
		titleX,
		float64(y),
		titleSize,
		font.LocalizedUI(font.Kai),
		color.RGBA{214, 201, 178, 255},
	)
	lineStartX := titleX + estimateCollectionTextWidth(title, titleSize) + 12*scale
	lineEndX := float64(x+width) - 20*scale
	if lineStartX >= lineEndX {
		return
	}
	vector.StrokeLine(
		screen, float32(lineStartX), float32(float64(y)+12*scale),
		float32(lineEndX), float32(float64(y)+12*scale),
		1, color.RGBA{214, 201, 178, 100}, false,
	)
}

func planeWeaponLines(plane *objUnit.Plane) []string {
	// 优先使用 references 中的武装描述，缺失时回退到原始武器名。
	ref := objRef.GetReference(plane.Name)
	if ref != nil && len(ref.Armaments) > 0 {
		lines := make([]string, 0, len(ref.Armaments))
		for _, item := range ref.Armaments {
			if item.LoadoutId != "" && item.LoadoutId != plane.LoadoutId {
				continue
			}
			lines = append(lines, item.Label+"  "+item.Value)
		}
		return lines
	}
	items := planeArmamentItems(plane)
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, item.Label+"  "+item.Value)
	}
	return lines
}

func (c *CollectionUI) refreshShipAbilityScales() {
	// 舰船雷达只和当前国籍、舰种筛选结果比较；舰名选择不会改变比较池。
	ships := c.filteredShips()
	powers := make([]objUnit.CombatPowerInfo, 0, len(ships))
	for _, ship := range ships {
		powers = append(powers, ship.CombatPower)
	}
	c.shipScales = calculateAbilityScales(powers)
}

func (c *CollectionUI) refreshPlaneAbilityScales() {
	// 飞机雷达使用独立的当前筛选池，避免把舰炮与飞机的投送距离放在同一尺度比较。
	planes := c.filteredPlanes()
	powers := make([]objUnit.CombatPowerInfo, 0, len(planes))
	for _, plane := range planes {
		powers = append(powers, plane.CombatPower)
	}
	c.planeScales = calculateAbilityScales(powers)
}
