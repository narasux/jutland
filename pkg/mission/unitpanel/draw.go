package unitpanel

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/object"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/font"
	shipImg "github.com/narasux/jutland/pkg/resources/images/ship"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/ebutil"
	textLayout "github.com/narasux/jutland/pkg/utils/layout"
	"github.com/narasux/jutland/pkg/utils/theme"
)

var (
	sectionFill   = theme.CardBackground
	sectionBorder = theme.CardBorder
	buttonIdle    = theme.ButtonIdle
	buttonHover   = theme.ButtonHover
	progressTrack = theme.ProgressTrack
	progressFill  = theme.ProgressFill
	// toggle 状态按钮采用低对比淡色样式，弱化其存在感。
	toggleFill      = color.RGBA{R: 12, G: 31, B: 38, A: 70}
	toggleBorder    = color.RGBA{R: 90, G: 138, B: 148, A: 90}
	toggleHoverFill = color.RGBA{R: 31, G: 66, B: 75, A: 130}
	togglePressFill = color.RGBA{R: 12, G: 34, B: 41, A: 150}
)

// navChevronSize 是导航按钮 V 形箭头的开口半宽。
const navChevronSize = 5.0

// targetChevronSize 是「目标」行内联按钮的箭头开口半宽。
// 该按钮只有 infoLineH（17px）高，沿用导航按钮的尺寸会顶到上下两行的数字。
const targetChevronSize = 4.0

// Draw 将单位信息内容绘制到滚动视口 region 内，并按 scrollY 上移。
// 内容先绘制到离屏缓冲再整体贴回屏幕，从而把滚动溢出的部分裁剪在视口内。
func (p *Panel) Draw(screen *ebiten.Image, ms *state.MissionState, region Rect, scrollY float64) {
	if ms.Core.MissionStatus != state.MissionRunning {
		return
	}
	if region.W <= 0 || region.H <= 0 {
		return
	}
	p.refreshWeaponSnapshot(ms)
	p.layout = p.ensureLayout(ms, region, scrollY)
	p.viewport = region
	p.ensureBuffer(region)
	p.drawSections(p.renderBuf, ms)
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Translate(region.X, region.Y)
	screen.DrawImage(p.renderBuf, opts)
}

func (p *Panel) ensureBuffer(region Rect) {
	w, h := int(math.Ceil(region.W)), int(math.Ceil(region.H))
	if p.renderBuf == nil || p.renderBuf.Bounds().Dx() != w || p.renderBuf.Bounds().Dy() != h {
		p.renderBuf = ebiten.NewImage(w, h)
	}
	p.renderBuf.Clear()
}

// drawSections 按纵向分区绘制单位信息内容（到 offscreen 缓冲）。
func (p *Panel) drawSections(screen *ebiten.Image, ms *state.MissionState) {
	// 选中机场时展示机场信息面板，与战舰面板互斥
	if af := selectedAirfield(ms); af != nil {
		p.drawAirfieldSections(screen, ms, af)
		return
	}
	ships := selectedShips(ms)
	title := i18n.Text(i18n.MsgUnitPanelNoSelection)
	if len(ships) == 1 {
		title = objUnit.GetShipDisplayName(ships[0].Name)
	} else if focus := focusedShip(ms); focus != nil {
		title = objUnit.GetShipDisplayName(focus.Name)
	}
	p.drawHeader(screen, ms, title)
	if len(ships) == 0 {
		return
	}

	ui := p.layout
	for _, area := range []Rect{ui.Visual, ui.Info, ui.Systems} {
		if area.W == 0 || area.H == 0 {
			continue
		}
		theme.FillRoundedRect(
			screen,
			area.X,
			area.Y,
			area.W,
			area.H,
			theme.CornerRadius,
			sectionFill,
			sectionBorder,
			theme.CardBorderWidth,
		)
	}

	if len(ships) == 1 {
		p.drawShipVisual(screen, ships[0])
	} else {
		p.drawFocusList(screen, ms, ships)
	}
	p.drawBasicInfo(screen, ms, ships)
	p.drawSystems(screen, ms, ships)
}

// drawHeader 在舰名同一行右侧绘制当前资金与己方舰数，不展示敌方数量。
func (p *Panel) drawHeader(screen *ebiten.Image, ms *state.MissionState, title string) {
	area := p.layout.Header
	funds := i18n.Format(i18n.MsgSidebarFunds, map[string]any{"Funds": ms.Player.CurFunds})
	fleet := i18n.Format(i18n.MsgSidebarAllyFleet, map[string]any{
		"Count": ms.Fleet(ms.Player.CurPlayer).Total,
	})
	stats := funds + "  " + fleet
	statsSize := float64(theme.SizeCaption)
	statsFace := theme.Body()
	statsW := textLayout.CalcTextWidth(stats, statsSize, statsFace)
	statsX := area.X + area.W - statsW
	p.drawText(screen, stats, statsX, area.Y+8, statsSize, statsFace, colorx.Silver)

	nameSize := float64(theme.SizeBody)
	maxNameW := statsX - area.X - 12
	if maxNameW < 36 {
		maxNameW = 36
	}
	p.drawText(
		screen,
		p.fitText(title, maxNameW, nameSize, theme.Title()),
		area.X+4,
		area.Y+4,
		nameSize,
		theme.Title(),
		colorx.White,
	)
}

// drawShipVisual 复用增援点界面的朝向与缩放规则绘制侧视图和俯视图。
// 侧视图与俯视图共用同一像素比例，保证舰船在两视图中的比例与大小一致。
func (p *Panel) drawShipVisual(screen *ebiten.Image, ship *objUnit.BattleShip) {
	area := p.layout.Visual
	zoom := 2
	if area.W > 300 {
		zoom = 4
	}
	side := shipImg.GetSide(ship.Name, zoom)
	top := shipImg.GetTop(ship.Name, zoom)
	if side == nil || top == nil {
		return
	}

	sideW, sideH := float64(side.Bounds().Dx()), float64(side.Bounds().Dy())
	// 俯视图顺时针旋转 90 度后，显示宽高与源图互换。
	topW, topH := float64(top.Bounds().Dy()), float64(top.Bounds().Dx())

	contentW := area.W * 0.78
	contentH := area.H * 0.72
	// 与增援点预览一致：侧视图与俯视图取同一个缩放，避免两视图比例不一致。
	scale := min(1, contentW/sideW, contentH*0.35/sideH, contentW/topW, contentH*0.48/topH)
	sideDrawW, sideDrawH := sideW*scale, sideH*scale
	topDrawW, topDrawH := topW*scale, topH*scale
	centerX := area.X + area.W/2
	sideY := area.Y + area.H*0.34
	topY := area.Y + area.H*0.68

	sideOpts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	sideOpts.GeoM.Scale(scale, scale)
	sideOpts.GeoM.Translate(centerX-sideDrawW/2, sideY-sideDrawH/2)
	screen.DrawImage(side, sideOpts)

	topOpts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	ebutil.SetOptsCenterRotation(topOpts, top, 90)
	topOpts.GeoM.Scale(scale, scale)
	topOpts.GeoM.Translate(centerX-topDrawW/2, topY-topDrawH/2)
	topOpts.GeoM.Translate((topDrawW-topDrawH)/2, (topDrawH-topDrawW)/2)
	screen.DrawImage(top, topOpts)
}

func (p *Panel) drawFocusList(screen *ebiten.Image, ms *state.MissionState, ships []*objUnit.BattleShip) {
	p.drawText(
		screen,
		i18n.Format(i18n.MsgUnitPanelSelectedCount, map[string]any{"Count": len(ships)}),
		p.layout.Visual.X+10,
		p.layout.Visual.Y+7,
		theme.SizeBody,
		theme.Body(),
		colorx.Silver,
	)
	p.drawNavButton(screen, p.previousFocusRect(), theme.TriangleLeft, navChevronSize)
	p.drawNavButton(screen, p.nextFocusRect(), theme.TriangleRight, navChevronSize)
	for _, entry := range p.visibleFocusShips(ships, ms.Interaction.FocusedShipUid) {
		selected := entry.Ship.Uid == ms.Interaction.FocusedShipUid
		fill := color.RGBA{A: 0}
		border := sectionBorder
		if selected {
			fill = color.RGBA{R: 58, G: 69, B: 55, A: 225}
			border = colorx.Gold
		}
		if p.cursorAt(entry.Rect) {
			fill = buttonHover
		}
		p.drawRoundedRect(screen, entry.Rect, theme.CornerRadius, fill, border)
		name := p.fitText(objUnit.GetShipDisplayName(entry.Ship.Name), entry.Rect.W-68, theme.SizeBody-1, theme.Body())
		p.drawText(screen, name, entry.Rect.X+8, entry.Rect.Y+5, theme.SizeBody-1, theme.Body(), colorx.White)
		hp := fmt.Sprintf("%.0f%%", entry.Ship.CurHP/entry.Ship.TotalHP*100)
		p.drawText(
			screen,
			hp,
			entry.Rect.X+entry.Rect.W-52,
			entry.Rect.Y+5,
			theme.SizeCaption,
			theme.Numeric(),
			colorx.Silver,
		)
	}
}

// infoItem 是信息列中的单行：label 为字段名，value 为字段值。
// numeric 表示值应靠右对齐并使用等宽字体。
type infoItem struct {
	label   string
	value   string
	numeric bool
}

// infoGroup 是信息列中的分组节：包含节标题与其所属的字段行。
type infoGroup struct {
	title string
	items []infoItem
}

// drawBasicInfo 绘制单舰基础信息或多选舰队汇总。
func (p *Panel) drawBasicInfo(screen *ebiten.Image, ms *state.MissionState, ships []*objUnit.BattleShip) {
	area := p.layout.Info
	if area.W == 0 || area.H == 0 {
		return
	}
	p.drawText(
		screen,
		i18n.Text(i18n.MsgUnitPanelBasicInfo),
		area.X+10,
		area.Y+5,
		theme.SizeSection,
		theme.Title(),
		colorx.White,
	)

	groups := p.buildInfoGroups(ms, ships)
	if len(groups) == 0 {
		return
	}
	info := p.infoGroupLayout(area, groups)
	labelW := math.Min(70.0, area.W*0.34)

	y := info.contentTop
	for _, group := range groups {
		if group.title != "" {
			p.drawText(screen, group.title, area.X+10, y, theme.SizeCaption, theme.Title(), colorx.Gold)
			y += info.lineH
		}
		for _, item := range group.items {
			p.drawInfoRow(screen, y, info.lineH, labelW, item)
			y += info.lineH
		}
	}

	if len(ships) == 1 && p.hasTarget {
		p.drawNavButton(screen, p.targetButtonRect(), theme.TriangleRight, targetChevronSize)
	}
	if len(ships) == 1 && ships[0].Type == objUnit.ShipTypeSubmarine {
		p.drawDiveButton(screen, ms, ships[0])
	}
}

// drawDiveButton 在「潜航状态」行右侧绘制下潜/上浮按钮。
// 按钮文案是下一步动作：过渡中也能点击反向切换。
func (p *Panel) drawDiveButton(screen *ebiten.Image, ms *state.MissionState, ship *objUnit.BattleShip) {
	area := p.computeDiveRect(ms, ship)
	if area.W == 0 {
		return
	}
	fill, border, textColor := buttonIdle, sectionBorder, colorx.Gold
	if p.cursorAt(area) {
		fill = buttonHover
	}
	p.drawRoundedRect(screen, area, theme.CornerRadius, fill, border)
	p.drawCenteredText(screen, ship.DiveActionText(), area, theme.SizeCaption, textColor)
}

// infoGroupLayout 计算分组节的统一行高与内容起始 Y，供绘制与命中区共用同一几何。
// 纵向布局不再压缩行高，使用固定 infoLineH，溢出交由滚动条处理。
func (p *Panel) infoGroupLayout(area Rect, groups []infoGroup) infoLayout {
	return infoLayout{contentTop: area.Y + infoTitleH, lineH: infoLineH}
}

type infoLayout struct {
	contentTop float64
	lineH      float64
}

// targetButtonRect 返回单舰有攻击目标时"→"居中按钮的位置，与信息分组行对齐。
func (p *Panel) targetButtonRect() Rect {
	return p.targetRect
}

// computeTargetRect 定位"→"居中按钮，使其落在「目标」字段行的右侧。
func (p *Panel) computeTargetRect(ms *state.MissionState, ship *objUnit.BattleShip) Rect {
	groups := p.shipGroups(ms, ship)
	info := p.infoGroupLayout(p.layout.Info, groups)
	y := info.contentTop
	targetLabel := i18n.Text(i18n.MsgUnitPanelTarget)
	for _, group := range groups {
		if group.title != "" {
			y += info.lineH
		}
		for _, item := range group.items {
			if item.label == targetLabel {
				// 按钮压在单行内：上下各留 1px，避免边框/箭头碰到相邻行的数字。
				const buttonH = infoLineH - 2
				return Rect{
					X: p.layout.Info.X + p.layout.Info.W - 36,
					Y: y + (info.lineH-buttonH)/2,
					W: 22,
					H: buttonH,
				}
			}
			y += info.lineH
		}
	}
	return Rect{}
}

// computeDiveRect 定位「潜航状态」行右侧的下潜/上浮按钮。
func (p *Panel) computeDiveRect(ms *state.MissionState, ship *objUnit.BattleShip) Rect {
	groups := p.shipGroups(ms, ship)
	info := p.infoGroupLayout(p.layout.Info, groups)
	y := info.contentTop
	diveLabel := i18n.Text(i18n.MsgUnitPanelDiveState)
	for _, group := range groups {
		if group.title != "" {
			y += info.lineH
		}
		for _, item := range group.items {
			if item.label == diveLabel {
				return Rect{
					X: p.layout.Info.X + p.layout.Info.W - 62,
					Y: y + (info.lineH-15)/2,
					W: 54,
					H: 15,
				}
			}
			y += info.lineH
		}
	}
	return Rect{}
}

// buildInfoGroups 根据单选/多选组装分组节。
func (p *Panel) buildInfoGroups(ms *state.MissionState, ships []*objUnit.BattleShip) []infoGroup {
	if len(ships) > 1 {
		return []infoGroup{p.fleetGroup(ships)}
	}
	return p.shipGroups(ms, ships[0])
}

// shipGroups 把单舰信息压成单页紧凑列表。
func (p *Panel) shipGroups(ms *state.MissionState, ship *objUnit.BattleShip) []infoGroup {
	target := ms.Arena.Ships[ship.AttackTarget]
	targetName, distance := i18n.Text(i18n.MsgUnitPanelNoTarget), i18n.Text(i18n.MsgUnitPanelNoTarget)
	if target != nil {
		targetName = objUnit.GetShipDisplayName(target.Name)
		distance = fmt.Sprintf("%.1f", ship.CurPos.Distance(target.CurPos))
	}
	group := i18n.Text(i18n.MsgUnitPanelNoTarget)
	if ship.GroupID != object.GroupIDNone {
		group = fmt.Sprintf("%d", ship.GroupID)
	}
	status := i18n.Text(i18n.MsgUnitPanelIdle)
	if ship.AttackTarget != "" {
		status = i18n.Text(i18n.MsgUnitPanelEngaging)
	} else if ship.CurSpeed > 0 {
		status = i18n.Text(i18n.MsgUnitPanelMoving)
	}

	items := []infoItem{
		{label: i18n.Text(i18n.MsgUnitPanelName), value: objUnit.GetShipDisplayName(ship.Name)},
		{label: i18n.Text(i18n.MsgUnitPanelType), value: ship.TypeDisplayName()},
		{
			label:   i18n.Text(i18n.MsgUnitPanelHP),
			value:   fmt.Sprintf("%.0f%%", ship.CurHP/ship.TotalHP*100),
			numeric: true,
		},
		{
			label: i18n.Text(i18n.MsgUnitPanelSpeed),
			// 上限跟随当前深度状态：水下航速高于水面的潜艇（如 XXI 型）不会出现
			// “当前航速 > 最大航速”的读数。
			value: fmt.Sprintf(
				"%.1f / %.1f",
				ship.CurSpeedKnots(),
				ship.CruiseSpeedKnots(),
			),
			numeric: true,
		},
		{
			label:   i18n.Text(i18n.MsgUnitPanelHeading),
			value:   fmt.Sprintf("%03.0f°", math.Mod(ship.CurRotation+360, 360)),
			numeric: true,
		},
		{label: i18n.Text(i18n.MsgUnitPanelStatus), value: status},
	}
	if ship.Type == objUnit.ShipTypeSubmarine {
		items = append(
			items,
			infoItem{label: i18n.Text(i18n.MsgUnitPanelDiveState), value: ship.DiveStateText()},
			infoItem{
				label:   i18n.Text(i18n.MsgUnitPanelSonar),
				value:   fmt.Sprintf("%.0f", ship.SonarRange()),
				numeric: true,
			},
			infoItem{label: i18n.Text(i18n.MsgUnitPanelDetected), value: detectedText(ship)},
		)
	}
	items = append(items, infoItem{label: i18n.Text(i18n.MsgUnitPanelGroup), value: group, numeric: true})
	if ship.Aircraft.HasPlane {
		aircraft := ship.Aircraft.Status(ship.Uid, ms.Arena.Planes).Total
		items = append(items, infoItem{
			label:   i18n.Text(i18n.MsgUnitPanelAircraft),
			value:   fmt.Sprintf("%d / %d", aircraft.Alive(), aircraft.Initial()),
			numeric: true,
		})
	}
	items = append(
		items,
		infoItem{label: i18n.Text(i18n.MsgUnitPanelTarget), value: targetName},
		infoItem{label: i18n.Text(i18n.MsgUnitPanelDistance), value: distance, numeric: true},
	)

	return []infoGroup{{title: "", items: items}}
}

// fleetGroup 组装多选舰队的汇总卡。
func (p *Panel) fleetGroup(ships []*objUnit.BattleShip) infoGroup {
	var hpPercent, speed float64
	for _, ship := range ships {
		hpPercent += ship.CurHP / ship.TotalHP * 100
		speed += ship.CurSpeedKnots()
	}
	focusName := i18n.Text(i18n.MsgUnitPanelNoTarget)
	if ship := focusedShipFromSlice(ships, p.lastFocus); ship != nil {
		focusName = objUnit.GetShipDisplayName(ship.Name)
	}
	return infoGroup{
		title: i18n.Text(i18n.MsgUnitPanelGroupFleet),
		items: []infoItem{
			{label: i18n.Text(i18n.MsgUnitPanelName), value: focusName},
			{label: i18n.Text(i18n.MsgUnitPanelTotal), value: fmt.Sprintf("%d", len(ships)), numeric: true},
			{
				label:   i18n.Text(i18n.MsgUnitPanelAverageHP),
				value:   fmt.Sprintf("%.0f%%", hpPercent/float64(len(ships))),
				numeric: true,
			},
			{
				label:   i18n.Text(i18n.MsgUnitPanelAverageSpeed),
				value:   fmt.Sprintf("%.1f kn", speed/float64(len(ships))),
				numeric: true,
			},
		},
	}
}

// drawInfoRow 绘制单个 label/value 行；numeric 时值靠右对齐。
func (p *Panel) drawInfoRow(screen *ebiten.Image, y, lineH, labelW float64, item infoItem) {
	fontSize := math.Min(theme.SizeBody, math.Max(theme.SizeCaption, lineH-2))
	area := p.layout.Info
	p.drawText(screen, item.label, area.X+10, y, fontSize, theme.Body(), colorx.Gold)

	valueFace := theme.Body()
	if item.numeric {
		valueFace = theme.Numeric()
	}
	valueX := area.X + 10 + labelW
	maxW := area.W - labelW - 20
	value := p.fitText(item.value, maxW, fontSize, valueFace)
	if item.numeric {
		vw := textLayout.CalcTextWidth(value, fontSize, valueFace)
		valueX = area.X + area.W - 12 - vw
	}
	p.drawText(screen, value, valueX, y, fontSize, valueFace, colorx.White)
}

// detectedText 己方潜艇当前是否被任一敌方声呐点亮。
func detectedText(ship *objUnit.BattleShip) string {
	if ship.DetectedByAny(objUnit.SimTick()) {
		return i18n.Text(i18n.MsgUnitPanelDetected)
	}
	return i18n.Text(i18n.MsgUnitPanelNotDetected)
}

func focusedShipFromSlice(ships []*objUnit.BattleShip, uid string) *objUnit.BattleShip {
	for _, ship := range ships {
		if ship.Uid == uid {
			return ship
		}
	}
	return nil
}

func (p *Panel) drawSystems(screen *ebiten.Image, ms *state.MissionState, ships []*objUnit.BattleShip) {
	weaponTab, aircraftTab := p.tabRects()
	p.drawTab(screen, weaponTab, i18n.Text(i18n.MsgUnitPanelWeaponTab), p.tab == TabWeapons)
	p.drawTab(screen, aircraftTab, i18n.Text(i18n.MsgUnitPanelAircraftTab), p.tab == TabAircraft)
	if p.tab == TabAircraft {
		p.drawAircraft(screen, ms, ships)
		return
	}
	p.drawWeapons(screen, ships)
}

func (p *Panel) drawTab(screen *ebiten.Image, area Rect, label string, active bool) {
	fill, border, textColor := buttonIdle, sectionBorder, colorx.Silver
	if active {
		fill, border, textColor = color.RGBA{R: 58, G: 69, B: 55, A: 235}, colorx.Gold, colorx.White
	} else if p.cursorAt(area) {
		fill = buttonHover
	}
	p.drawRoundedRect(screen, area, theme.CornerRadius, fill, border)
	p.drawCenteredText(screen, label, area, theme.SizeCaption, textColor)
}

func (p *Panel) drawWeapons(screen *ebiten.Image, ships []*objUnit.BattleShip) {
	if len(p.weaponGroups) == 0 {
		p.drawCenteredText(
			screen,
			i18n.Text(i18n.MsgUnitPanelNoTarget),
			p.systemsBodyRect(),
			theme.SizeSection,
			colorx.Silver,
		)
		return
	}
	p.drawText(
		screen,
		i18n.Text(i18n.MsgUnitPanelAllWeapons),
		p.layout.Systems.X+4,
		p.systemsContentTop()+8,
		float64(theme.SizeBody),
		theme.Body(),
		colorx.White,
	)
	p.drawWeaponSwitch(screen, p.allWeaponsToggleRect(), allWeaponsToggle(ships), true)
	if p.weaponsSwitchOnly() {
		p.drawWeaponSwitchGrid(screen)
		return
	}
	for index := range p.weaponGroups {
		p.drawWeaponGroup(screen, index)
	}
}

// drawWeaponSwitchGrid 绘制多选舰队的开关网格：每格一个纵向开关 + 武器名，不展示装填进度。
func (p *Panel) drawWeaponSwitchGrid(screen *ebiten.Image) {
	fontSize := float64(theme.SizeBody)
	for index := range p.weaponGroups {
		cell := p.weaponSwitchCellRect(index)
		p.drawWeaponSwitch(screen, p.weaponToggleRect(index), p.weaponGroups[index].Toggle, false)
		labelWidth := cell.W - weaponSwitchCellW - weaponSwitchLabelPad
		label := p.fitText(p.weaponLabel(p.weaponGroups[index].Type), labelWidth, fontSize, theme.Body())
		p.drawText(screen, label, cell.X+weaponSwitchCellW-2, cell.Y+4, fontSize, theme.Body(), colorx.White)
	}
}

// drawWeaponGroup 绘制一类武器：标题行（开关 + 名称 + 就绪数）+ 明细或汇总进度条。
func (p *Panel) drawWeaponGroup(screen *ebiten.Image, index int) {
	group := p.weaponGroups[index]
	top := p.weaponGroupTop(index)
	area := p.layout.Systems
	fontSize := float64(theme.SizeBody)

	p.drawWeaponSwitch(screen, p.weaponToggleRect(index), group.Toggle, false)
	p.drawText(screen, p.weaponLabel(group.Type), area.X+44, top+2, fontSize, theme.Body(), colorx.White)
	if group.switchOnly {
		// 多选舰队只控制启停，不展示装填进度。
		return
	}
	// 就绪数与舷别文字同字号，避免数字比「左舷/右舷」高出一截。
	ready := fmt.Sprintf("%d/%d", group.Ready, group.Equipped)
	if group.Type == objUnit.WeaponTypeMissile {
		// 导弹有有限备弹：在就绪/发射架数后附剩余弹量。
		ready = fmt.Sprintf("%d/%d (%d)", group.Ready, group.Equipped, group.Ammo)
	}
	countSize := float64(theme.SizeCaption)
	readyFont := font.ForText(ready, theme.Numeric())
	readyX := area.X + area.W - 8 - textLayout.CalcTextWidth(ready, countSize, readyFont)
	p.drawText(screen, ready, readyX, top+3, countSize, readyFont, colorx.Silver)

	if !group.detail {
		p.drawProgress(
			screen,
			Rect{X: area.X + 44, Y: top + weaponSummaryH - 14, W: area.W - 56, H: 8},
			group.Progress,
		)
		return
	}
	if group.Type == objUnit.WeaponTypeAntiAircraftGun {
		p.drawAntiAircraftTypeRows(screen, group, top+weaponGroupHeaderH)
		return
	}
	if group.Type == objUnit.WeaponTypeRocket {
		p.drawRocketTypeRows(screen, group, top+weaponGroupHeaderH)
		return
	}
	if group.Type == objUnit.WeaponTypeMissile {
		p.drawMissileMounts(screen, group, top+weaponGroupHeaderH)
		return
	}
	if group.Type == objUnit.WeaponTypeTorpedo {
		p.drawTorpedoMounts(screen, group, top+weaponGroupHeaderH)
		return
	}
	if weaponGroupInline(group) {
		p.drawInlineMainMounts(screen, group, top)
		return
	}
	p.drawGunMounts(screen, group, top+weaponGroupHeaderH)
}

// drawGunMounts 绘制分舷炮位灯带。
// 左侧固定预留舷别列（主炮留空）；灯位按该组最多一行炮位数切成等宽列，
// 保证左右舷、主炮各行同序号的灯纵向对齐。
func (p *Panel) drawGunMounts(screen *ebiten.Image, group weaponGroupRow, top float64) {
	area := p.layout.Systems
	lampX0 := area.X + 44 + weaponMountLabelGutter
	lampX1 := area.X + area.W - 10
	if lampX1 <= lampX0 {
		lampX1 = lampX0 + 1
	}
	columns := int(group.mountColumns)
	if columns < 1 {
		columns = 1
	}
	pitch := (lampX1 - lampX0) / float64(columns)
	// 炮位多时缩小灯径，避免 12px 的灯在 14 门一排时互相粘连。
	diameter := min(weaponLampSize, pitch*0.74)
	y := top
	for runIndex := range group.sideCount {
		run := group.sideRuns[runIndex]
		if group.sideCount > 1 {
			p.drawText(
				screen, weaponSideLabel(run.side),
				area.X+42, y+3, theme.SizeCaption, theme.Body(), colorx.Silver,
			)
		}
		mounts := p.weaponMounts[group.MountStart+run.start : group.MountStart+run.start+run.count]
		p.drawWeaponLampRow(screen, mounts, lampX0, pitch, diameter, y+7)
		y += weaponSideRowH
	}
}

// drawInlineMainMounts 把单舷主炮的炮位灯并到「主炮」标题行，画在名称与就绪数之间。
func (p *Panel) drawInlineMainMounts(screen *ebiten.Image, group weaponGroupRow, top float64) {
	area := p.layout.Systems
	fontSize := float64(theme.SizeBody)
	label := p.weaponLabel(group.Type)
	nameX := area.X + 44
	nameW := textLayout.CalcTextWidth(label, fontSize, theme.Body())
	count := fmt.Sprintf("%d/%d", group.Ready, group.Equipped)
	countSize := float64(theme.SizeCaption)
	countFont := font.ForText(count, theme.Numeric())
	countX := area.X + area.W - 8 - textLayout.CalcTextWidth(count, countSize, countFont)
	lampX0 := nameX + nameW + 8
	lampX1 := countX - 8
	if lampX1 <= lampX0 {
		lampX1 = lampX0 + 1
	}
	columns := int(group.mountColumns)
	if columns < 1 {
		columns = 1
	}
	pitch := (lampX1 - lampX0) / float64(columns)
	diameter := min(weaponLampSize, pitch*0.74)
	mounts := p.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	p.drawWeaponLampRow(screen, mounts, lampX0, pitch, diameter, top+weaponGroupHeaderH/2)
}

// drawWeaponLampRow 在固定等宽列上绘制一条炮位灯带（艏→艉）；不足列数的尾部留空。
func (p *Panel) drawWeaponLampRow(
	screen *ebiten.Image, mounts []weaponMountRow, x0, pitch, diameter, lampY float64,
) {
	for index := range mounts {
		cx := x0 + pitch*(float64(index)+0.5)
		p.drawWeaponLamp(screen, cx, lampY, diameter, mounts[index])
	}
}

// drawRocketTypeRows 每个火箭发射器型号一行：用途 × 每轮弹数 + 聚合装填灯 + 就绪/总数与本轮余弹。
// 同型号发射器可能多达十余座，逐座画灯会挤成一排，这里沿用防空炮的型号聚合语言。
func (p *Panel) drawRocketTypeRows(screen *ebiten.Image, group weaponGroupRow, top float64) {
	area := p.layout.Systems
	fontSize := float64(theme.SizeCaption - 3)
	y := top
	for index := range group.MountCount {
		row := p.rocketRows[group.MountStart+index]
		rowY := y + float64(index)*weaponRocketRowH
		p.drawWeaponLamp(screen, area.X+52, rowY+weaponRocketRowH/2, weaponLampSize, weaponMountRow{
			ready:    row.steps >= weaponProgressSteps,
			steps:    row.steps,
			disabled: row.disabled,
		})
		role := missileRoleLabel(row.role)
		label := fmt.Sprintf("%s ×%d", role, row.salvo)
		count := fmt.Sprintf("%d/%d · %d", row.ready, row.equipped, row.rounds)
		countFont := font.ForText(count, theme.Numeric())
		countW := textLayout.CalcTextWidth(count, fontSize, countFont)
		countX := area.X + area.W - 8
		p.drawText(
			screen,
			p.fitText(label, countX-countW-6-(area.X+62), fontSize, theme.Body()),
			area.X+62, rowY+2, fontSize, theme.Body(), missileRoleColor(row.role),
		)
		p.drawText(screen, count, countX-countW, rowY+2, fontSize, countFont, colorx.Silver)
	}
}

// drawAntiAircraftTypeRows 每个防空炮型号一行：装填灯 + 型号 + 就绪/总数。
// 防空炮炮位太多，逐门画灯既密又难读，按型号聚合后同型号的装填相位基本一致。
func (p *Panel) drawAntiAircraftTypeRows(screen *ebiten.Image, group weaponGroupRow, top float64) {
	area := p.layout.Systems
	fontSize := float64(theme.SizeCaption - 2)
	y := top
	for index := range group.MountCount {
		mount := p.weaponMounts[group.MountStart+index]
		rowY := y + float64(index)*weaponAARowH
		p.drawWeaponLamp(screen, area.X+80, rowY+weaponAARowH/2, weaponLampSize*0.9, mount)
		count := fmt.Sprintf("%d/%d", mount.rounds, mount.capacity)
		countFont := font.ForText(count, theme.Numeric())
		countW := textLayout.CalcTextWidth(count, fontSize, countFont)
		nameX := area.X + 90
		p.drawText(
			screen,
			p.fitText(mount.name, area.X+area.W-8-countW-6-nameX, fontSize, theme.Body()),
			nameX, rowY+2, fontSize, theme.Body(), colorx.White,
		)
		p.drawText(screen, count, area.X+area.W-8-countW, rowY+2, fontSize, countFont, colorx.Silver)
	}
}

// drawMissileMounts 逐发射架绘制导弹行：用途 + 型号 + 弹仓余弹 + 装填灯。
func (p *Panel) drawMissileMounts(screen *ebiten.Image, group weaponGroupRow, top float64) {
	area := p.layout.Systems
	fontSize := float64(theme.SizeCaption - 3)
	y := top
	for index := range group.MountCount {
		mount := p.weaponMounts[group.MountStart+index]
		rowH := missileMountHeight(mount)
		rowY := y
		p.drawWeaponLamp(screen, area.X+52, rowY+9, weaponLampSize, mount)
		role := missileRoleLabel(mount.role)
		p.drawText(screen, role, area.X+62, rowY+3, fontSize, theme.Body(), missileRoleColor(mount.role))
		// 余弹文本固定靠右；弹仓格子一格一弹，每行 8 格一组、两组并排。
		count := fmt.Sprintf("%d/%d (%d)", mount.rounds, mount.capacity, mount.ammo)
		if mount.empty {
			count = "-"
		}
		countFont := font.ForText(count, theme.Numeric())
		countW := textLayout.CalcTextWidth(count, fontSize, countFont)
		countX := area.X + area.W - 8
		nameX := area.X + 62 + textLayout.CalcTextWidth(role, fontSize, theme.Body()) + 6
		// 混装垂发在总余弹行下方按用途逐型分组，格子整体下移。
		hasLoadout := len(mount.loadout) > 0
		pipsTop := rowY + missilePipTextH + float64(len(mount.loadout))*missileLoadoutLineH
		if hasLoadout {
			lineY := rowY + missileLoadoutLineY
			for entryIndex := range mount.loadout {
				entry := mount.loadout[entryIndex]
				label := missileRoleLabel(entry.role)
				p.drawText(
					screen, label, area.X+74, lineY, fontSize, theme.Body(), missileRoleColor(entry.role),
				)
				nameX := area.X + 74 + textLayout.CalcTextWidth(label, fontSize, theme.Body()) + 6
				entryCount := fmt.Sprintf("%d/%d", entry.rounds, entry.capacity)
				entryFont := font.ForText(entryCount, theme.Numeric())
				entryW := textLayout.CalcTextWidth(entryCount, fontSize, entryFont)
				p.drawText(
					screen,
					p.fitText(entry.name, countX-entryW-6-nameX, fontSize, theme.Body()),
					nameX, lineY, fontSize, theme.Body(), colorx.White,
				)
				p.drawText(screen, entryCount, countX-entryW, lineY, fontSize, entryFont, colorx.Silver)
				lineY += missileLoadoutLineH
			}
		}
		cells := mount.pipCells()
		if cells <= missilePipGroupSize && !hasLoadout {
			// 单行弹仓：格子夹在型号与余弹之间，型号宽度让位给格子。
			pipsW := missilePipRowWidth(cells)
			pipsStart := countX - countW - 8 - pipsW
			p.drawText(
				screen,
				p.fitText(mount.name, pipsStart-nameX-6, fontSize, theme.Body()),
				nameX, rowY+3, fontSize, theme.Body(), colorx.White,
			)
			drawMissilePips(screen, pipsStart, rowY+5, mount.capacity, mount.rounds, cells, cells)
		} else {
			// 多单元弹仓：首行文字用满宽度，格子排在文字下方、与余弹右对齐。
			// 混装垂发不再单列主弹种名，型号都在逐型分组行里。
			if !hasLoadout {
				p.drawText(
					screen,
					p.fitText(mount.name, countX-countW-6-nameX, fontSize, theme.Body()),
					nameX, rowY+3, fontSize, theme.Body(), colorx.White,
				)
			}
			drawMissilePips(
				screen, countX-missilePipRowWidth(missilePipPerRow), pipsTop,
				mount.capacity, mount.rounds, cells, missilePipPerRow,
			)
		}
		p.drawText(screen, count, countX-countW, rowY+3, fontSize, countFont, colorx.Silver)
		y += rowH
	}
}

// drawTorpedoMounts 逐发射管绘制鱼雷行：舷别 + 鱼雷型号 + 待发/管数 + 装填灯。
func (p *Panel) drawTorpedoMounts(screen *ebiten.Image, group weaponGroupRow, top float64) {
	area := p.layout.Systems
	fontSize := float64(theme.SizeCaption - 3)
	y := top
	for index := range group.MountCount {
		mount := p.weaponMounts[group.MountStart+index]
		rowY := y + float64(index)*weaponTorpedoRowH
		p.drawWeaponLamp(screen, area.X+52, rowY+9, weaponLampSize, mount)
		side := weaponSideLabel(mount.side)
		p.drawText(screen, side, area.X+62, rowY+3, fontSize, theme.Body(), colorx.Silver)
		nameX := area.X + 62 + textLayout.CalcTextWidth(side, fontSize, theme.Body()) + 6
		count := fmt.Sprintf("%d/%d", mount.rounds, mount.capacity)
		countFont := font.ForText(count, theme.Numeric())
		countW := textLayout.CalcTextWidth(count, fontSize, countFont)
		countX := area.X + area.W - 8
		// 鱼雷行只有一行高，管数超过一个八联装单元时只显示数字，避免格子溢出。
		showPips := mount.capacity > 0 && mount.capacity <= missilePipGroupSize
		pipsW := 0.0
		nameEndX := countX - countW - 6
		if showPips {
			pipsW = missilePipRowWidth(mount.capacity)
			nameEndX = countX - countW - 8 - pipsW
		}
		p.drawText(
			screen,
			p.fitText(mount.name, nameEndX-nameX-6, fontSize, theme.Body()),
			nameX, rowY+3, fontSize, theme.Body(), colorx.White,
		)
		if showPips {
			drawMissilePips(
				screen, countX-countW-8-pipsW, rowY+5,
				mount.capacity, mount.rounds, mount.capacity, mount.capacity,
			)
		}
		p.drawText(screen, count, countX-countW, rowY+3, fontSize, countFont, colorx.Silver)
	}
}

// drawMissilePips 绘制一座发射架的弹仓格子：cells 是物理单元数，每行 columns 格、
// 每 8 格一组空出一格。每格按 capacity/cells 拆成多枚小格（一坑多弹）逐发显示，
// 已发射的小格填深灰；未配置物理单元数时每格一弹。
func drawMissilePips(screen *ebiten.Image, x, y float64, capacity, rounds, cells, columns int) {
	if cells <= 0 {
		return
	}
	perCell := 1
	if capacity > cells {
		perCell = capacity / cells
	}
	for cell := range cells {
		column, row := cell%columns, cell/columns
		drawMissilePipCell(
			screen,
			x+missilePipOffsetX(column),
			y+float64(row)*missilePipPitchY,
			missilePipCellRounds(rounds, cell, perCell), perCell,
		)
	}
}

// missilePipCellRounds 返回第 cell 个弹仓格子的剩余弹数：前面的格子先装满，每格至多 perCell 发。
func missilePipCellRounds(rounds, cell, perCell int) int {
	return min(max(rounds-cell*perCell, 0), perCell)
}

// drawMissilePipCell 绘制单个弹仓格：perCell > 1 时按格子内小格逐发填绿，
// 剩余弹数从左上开始占位，其余深灰表示已发射；perCell 为 1 时整格一弹。
func drawMissilePipCell(screen *ebiten.Image, x, y float64, remaining, perCell int) {
	empty := color.RGBA{R: 40, G: 55, B: 60, A: 255}
	if perCell <= 1 {
		fill := empty
		if remaining > 0 {
			fill = colorx.Green
		}
		vector.FillRect(screen, float32(x), float32(y), missilePipW, missilePipH, fill, false)
		return
	}
	vector.FillRect(screen, float32(x), float32(y), missilePipW, missilePipH, empty, false)
	columns := 1
	if perCell >= 4 {
		columns = 2
	}
	rows := (perCell + columns - 1) / columns
	const gap = 1.0
	subW := (missilePipW - float64(columns-1)*gap) / float64(columns)
	subH := (missilePipH - float64(rows-1)*gap) / float64(rows)
	for index := range min(remaining, perCell) {
		column, row := index%columns, index/columns
		vector.FillRect(
			screen,
			float32(x+float64(column)*(subW+gap)),
			float32(y+float64(row)*(subH+gap)),
			float32(subW), float32(subH), colorx.Green, false,
		)
	}
}

// weaponSideLabel 返回舷别展示文案。
func weaponSideLabel(side weaponMountSide) string {
	switch side {
	case mountSidePort:
		return i18n.Text(i18n.MsgUnitPanelPort)
	case mountSideStarboard:
		return i18n.Text(i18n.MsgUnitPanelStarboard)
	default:
		return i18n.Text(i18n.MsgUnitPanelBothSides)
	}
}

// missileRoleLabel 返回导弹用途的短标签，窄面板下只占两三个字。
func missileRoleLabel(role missileRole) string {
	switch role {
	case missileRoleAntiAircraft:
		return i18n.Text(i18n.MsgUnitPanelMissileAA)
	case missileRoleAntiShip:
		return i18n.Text(i18n.MsgUnitPanelMissileAS)
	case missileRoleAntiSubmarine:
		return i18n.Text(i18n.MsgUnitPanelMissileASW)
	case missileRoleVLS:
		return i18n.Text(i18n.MsgUnitPanelMissileVLS)
	default:
		return i18n.Text(i18n.MsgUnitPanelMissileMulti)
	}
}

// missileRoleColor 用颜色区分导弹用途，与弹仓格子/装填灯配合使用。
func missileRoleColor(role missileRole) color.Color {
	switch role {
	case missileRoleAntiAircraft:
		return color.RGBA{R: 130, G: 210, B: 230, A: 255}
	case missileRoleAntiShip:
		return color.RGBA{R: 255, G: 170, B: 120, A: 255}
	case missileRoleAntiSubmarine:
		return color.RGBA{R: 205, G: 165, B: 245, A: 255}
	case missileRoleVLS:
		// 垂发是发射装置类型而不是任务用途，用中性钢灰蓝区分于逐型用途色。
		return color.RGBA{R: 175, G: 198, B: 208, A: 255}
	default:
		return colorx.Gold
	}
}

// 方块开关尺寸（逻辑像素）：全部武器用横向开关，武器分组用纵向开关。
const (
	weaponSwitchHGapW   = 34.0
	weaponSwitchHGapH   = 18.0
	weaponSwitchHKnob   = 12.0
	weaponSwitchVGapW   = 14.0
	weaponSwitchVGapH   = 20.0
	weaponSwitchVKnob   = 8.0
	weaponSwitchKnobPad = 3.0
)

// drawWeaponSwitch 绘制方块样式的启停开关（直角、非胶囊）。
// horizontal 为 true 时是横向开关（全部武器、航空出击），否则是纵向开关（武器分组）。
// 开：滑块在右/上；关：滑块在左/下；混合态滑块居中。
func (p *Panel) drawWeaponSwitch(
	screen *ebiten.Image, area Rect, state toggleState, horizontal bool,
) {
	trackW, trackH, knob := weaponSwitchHGapW, weaponSwitchHGapH, weaponSwitchHKnob
	if !horizontal {
		trackW, trackH, knob = weaponSwitchVGapW, weaponSwitchVGapH, weaponSwitchVKnob
	}
	x := area.X + (area.W-trackW)/2
	y := area.Y + (area.H-trackH)/2
	border := toggleDotBorder(state)
	// 三种状态共用深色轨道 + 彩色描边，只有滑块颜色和位置不同；
	// 关状态不再整块填红，避免在深色面板上看起来像另一套控件。
	var trackFill color.Color = color.RGBA{R: 12, G: 31, B: 38, A: 230}
	if p.cursorAt(area) {
		trackFill = color.RGBA{R: 21, G: 48, B: 56, A: 245}
	}
	vector.FillRect(screen, float32(x), float32(y), float32(trackW), float32(trackH), trackFill, false)
	vector.StrokeRect(
		screen, float32(x), float32(y), float32(trackW), float32(trackH),
		1, border, false,
	)

	// 开：滑块在右/上；关：滑块在左/下；混合：居中。
	knobX, knobY := x+trackW-weaponSwitchKnobPad-knob, y+weaponSwitchKnobPad
	if horizontal {
		knobY = y + (trackH-knob)/2
		switch state {
		case toggleDisabled:
			knobX = x + weaponSwitchKnobPad
		case toggleMixed:
			knobX = x + (trackW-knob)/2
		}
	} else {
		knobX = x + (trackW-knob)/2
		switch state {
		case toggleDisabled:
			knobY = y + trackH - weaponSwitchKnobPad - knob
		case toggleMixed:
			knobY = y + (trackH-knob)/2
		}
	}
	knobFill := toggleDotFill(state)
	if state == toggleDisabled {
		// 关状态滑块用实心红，和开/混合状态的实心绿/金滑块保持同一套样式。
		knobFill = toggleDotBorder(state)
	}
	vector.FillRect(screen, float32(knobX), float32(knobY), float32(knob), float32(knob), knobFill, false)
	vector.StrokeRect(screen, float32(knobX), float32(knobY), float32(knob), float32(knob), 1, border, false)
}

// weaponLampSize 是装填状态灯的最大直径（逻辑像素）；灯贴图按 2 倍分辨率生成。
const (
	weaponLampSize  = 12.0
	weaponLampPixel = 24.0
)

// weaponLampCache 预渲染 8 档装填灯 + 就绪/禁用灯，避免每帧用矢量重画圆环。
// 面板每帧要画几十个灯，贴图绘制比逐段描边稳定得多。
type weaponLampCache struct {
	ready    *ebiten.Image
	disabled *ebiten.Image
	loading  [weaponProgressSteps]*ebiten.Image
}

var (
	weaponLampTrack    = color.RGBA{R: 44, G: 70, B: 78, A: 230}
	weaponLampDisabled = color.RGBA{R: 196, G: 96, B: 96, A: 255}
)

// newWeaponLampCache 生成装填灯贴图：环上按 1/8 档填充，8 档由就绪灯表示。
// 用一段连续的弧表达比例，比 8 个小断点更容易在 12px 内读出进度。
func newWeaponLampCache() *weaponLampCache {
	const (
		ringRadius = 9.2
		ringWidth  = 4.8
		stepAngle  = 360.0 / weaponProgressSteps
	)
	size := int(weaponLampPixel)
	center := float32(weaponLampPixel / 2)
	track := func(dst *ebiten.Image) {
		vector.StrokeCircle(dst, center, center, ringRadius, ringWidth, weaponLampTrack, true)
	}
	drawProgress := func(dst *ebiten.Image, steps int) {
		if steps <= 0 {
			return
		}
		// 从 12 点方向顺时针填充，0 档只留暗色轨道。
		from := float32(-90 * math.Pi / 180)
		to := float32((-90 + float64(steps)*stepAngle) * math.Pi / 180)
		var path vector.Path
		path.Arc(center, center, ringRadius, from, to, vector.Clockwise)
		stroke := &vector.StrokeOptions{Width: ringWidth, LineCap: vector.LineCapRound}
		opts := &vector.DrawPathOptions{AntiAlias: true}
		opts.ColorScale.ScaleWithColor(progressFill)
		vector.StrokePath(dst, &path, stroke, opts)
	}
	cache := &weaponLampCache{}
	for steps := range cache.loading {
		img := ebiten.NewImage(size, size)
		track(img)
		drawProgress(img, steps)
		cache.loading[steps] = img
	}
	cache.ready = ebiten.NewImage(size, size)
	vector.FillCircle(cache.ready, center, center, ringRadius, colorx.Green, true)
	cache.disabled = ebiten.NewImage(size, size)
	vector.StrokeCircle(cache.disabled, center, center, ringRadius, ringWidth, weaponLampDisabled, true)
	return cache
}

// ensureWeaponLamps 延迟到首次绘制时创建灯贴图（Ebiten 图形上下文此时已就绪）。
func (p *Panel) ensureWeaponLamps() *weaponLampCache {
	if p.lampCache == nil {
		p.lampCache = newWeaponLampCache()
		// 2 倍贴图缩到 1x 显示，需要线性过滤避免锯齿。
		p.lampDrawOpts.Filter = ebiten.FilterLinear
	}
	return p.lampCache
}

// drawWeaponLamp 在 (cx, cy) 以 diameter 逻辑像素绘制单个炮位的装填状态灯。
func (p *Panel) drawWeaponLamp(screen *ebiten.Image, cx, cy, diameter float64, mount weaponMountRow) {
	lamps := p.ensureWeaponLamps()
	var icon *ebiten.Image
	switch {
	case mount.disabled || mount.empty:
		icon = lamps.disabled
	case mount.ready:
		icon = lamps.ready
	default:
		icon = lamps.loading[mount.steps]
	}
	scale := diameter / weaponLampPixel
	opts := &p.lampDrawOpts
	opts.GeoM.Reset()
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(math.Round(cx-diameter/2), math.Round(cy-diameter/2))
	screen.DrawImage(icon, opts)
}

// drawToggleDot 绘制一个小巧的状态圆点用作开关：启用(绿)/禁用(红圈空芯)/混合(金)。
// 光标悬停到圆点区域时给出圆形光晕，提示可点击。
func (p *Panel) drawToggleDot(screen *ebiten.Image, area Rect, state toggleState) {
	cx, cy := area.X+area.W/2, area.Y+area.H/2
	if p.cursorAt(area) {
		vector.FillCircle(screen, float32(cx), float32(cy), 12, buttonHover, false)
	}
	vector.FillCircle(screen, float32(cx), float32(cy), 9, toggleDotBorder(state), false)
	vector.FillCircle(screen, float32(cx), float32(cy), 6, toggleDotFill(state), false)
}

func toggleDotBorder(state toggleState) color.Color {
	switch state {
	case toggleDisabled:
		return color.RGBA{R: 196, G: 96, B: 96, A: 255}
	case toggleMixed:
		return colorx.Gold
	default:
		return colorx.Green
	}
}

func toggleDotFill(state toggleState) color.Color {
	switch state {
	case toggleDisabled:
		return color.RGBA{R: 16, G: 30, B: 38, A: 255}
	case toggleMixed:
		return color.RGBA{R: 196, G: 171, B: 101, A: 255}
	default:
		return colorx.Green
	}
}

// drawNavButton 绘制小巧的上一艘/下一艘导航按钮，使用矢量 V 形箭头，避免字体缺失字形导致空白。
func (p *Panel) drawNavButton(
	screen *ebiten.Image, area Rect, dir theme.TriangleDir, chevronSize float64,
) {
	fill, border := toggleFill, toggleBorder
	if p.cursorAt(area) {
		fill = toggleHoverFill
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			fill = togglePressFill
		}
	}
	p.drawRoundedRect(screen, area, theme.CornerRadius, fill, border)
	theme.DrawChevron(screen, area.X+area.W/2, area.Y+area.H/2, chevronSize, dir, theme.HandleArrow)
}

// drawAircraft 绘制单一表头、各机型数据、合计行和出击总开关。
func (p *Panel) drawAircraft(screen *ebiten.Image, ms *state.MissionState, ships []*objUnit.BattleShip) {
	rows, total := aircraftRows(ms)
	if len(rows) == 0 {
		p.drawCenteredText(
			screen,
			i18n.Text(i18n.MsgUnitPanelAircraftEmpty),
			p.systemsBodyRect(),
			theme.SizeSection,
			colorx.Silver,
		)
		return
	}
	p.drawText(
		screen,
		i18n.Text(i18n.MsgUnitPanelTakeoff),
		p.layout.Systems.X+4,
		p.systemsContentTop()+8,
		float64(theme.SizeBody),
		theme.Body(),
		colorx.White,
	)
	toggle := aircraftToggle(ships)
	p.drawWeaponSwitch(screen, p.aircraftToggleRect(), toggle, true)

	tableY := p.systemsContentTop() + 42
	rowH := aircraftRowH
	columns := []float64{0, 0.5, 0.66, 0.81, 0.9}
	headings := []string{
		i18n.Text(i18n.MsgUnitPanelPlaneType),
		i18n.Text(i18n.MsgUnitPanelStandby),
		i18n.Text(i18n.MsgUnitPanelInCombat),
		i18n.Text(i18n.MsgUnitPanelReturning),
		i18n.Text(i18n.MsgUnitPanelLost),
	}
	for index, heading := range headings {
		p.drawText(
			screen,
			heading,
			p.layout.Systems.X+columns[index]*p.layout.Systems.W+4,
			tableY,
			theme.SizeCaption,
			theme.Body(),
			colorx.Gold,
		)
	}
	vector.StrokeLine(
		screen,
		float32(p.layout.Systems.X+4),
		float32(tableY+rowH-3),
		float32(p.layout.Systems.X+p.layout.Systems.W-4),
		float32(tableY+rowH-3),
		1,
		sectionBorder,
		false,
	)
	for index, row := range rows {
		p.drawAircraftRow(screen, row, tableY+rowH*float64(index+1), columns, rowH, false)
	}
	p.drawAircraftRow(screen, total, tableY+rowH*float64(len(rows)+1), columns, rowH, true)
}

func (p *Panel) drawAircraftRow(
	screen *ebiten.Image,
	row objUnit.AircraftGroupStatus,
	y float64,
	columns []float64,
	rowH float64,
	total bool,
) {
	name := objUnit.GetPlaneDisplayName(row.Name)
	textColor := colorx.White
	if total {
		name = i18n.Text(i18n.MsgUnitPanelTotal)
		textColor = colorx.Gold
		vector.StrokeLine(
			screen,
			float32(p.layout.Systems.X+4),
			float32(y-3),
			float32(p.layout.Systems.X+p.layout.Systems.W-4),
			float32(y-3),
			1,
			sectionBorder,
			false,
		)
	}
	values := []string{
		name,
		fmt.Sprintf("%d", row.Standby),
		fmt.Sprintf("%d", row.InCombat),
		fmt.Sprintf("%d", row.Returning),
		fmt.Sprintf("%d", row.Lost),
	}
	fontSize := math.Min(theme.SizeBody, math.Max(theme.SizeCaption, rowH-8))
	for index, value := range values {
		maxW := p.layout.Systems.W * 0.12
		if index == 0 {
			maxW = p.layout.Systems.W * 0.46
		}
		face := theme.Body()
		if index > 0 {
			face = theme.Numeric()
		}
		value = p.fitText(value, maxW, fontSize, face)
		p.drawText(
			screen,
			value,
			p.layout.Systems.X+columns[index]*p.layout.Systems.W+4,
			y+2,
			fontSize,
			face,
			textColor,
		)
	}
}

func (p *Panel) weaponLabel(weaponType objUnit.WeaponType) string {
	switch weaponType {
	case objUnit.WeaponTypeMainGun:
		return i18n.Text(i18n.MsgUnitPanelMainGun)
	case objUnit.WeaponTypeSecondaryGun:
		return i18n.Text(i18n.MsgUnitPanelSecondaryGun)
	case objUnit.WeaponTypeAntiAircraftGun:
		return i18n.Text(i18n.MsgUnitPanelAntiAircraftGun)
	case objUnit.WeaponTypeTorpedo:
		return i18n.Text(i18n.MsgUnitPanelTorpedo)
	case objUnit.WeaponTypeRocket:
		return i18n.Text(i18n.MsgUnitPanelRocket)
	case objUnit.WeaponTypeMissile:
		return i18n.Text(i18n.MsgUnitPanelMissile)
	default:
		return "-"
	}
}

// drawProgress 绘制下一次可发射的装填进度条。
func (p *Panel) drawProgress(screen *ebiten.Image, area Rect, progress float64) {
	p.drawRoundedRect(screen, area, area.H/2, progressTrack, sectionBorder)
	progress = min(1, max(0, progress))
	if progress <= 0 {
		return
	}
	fillArea := area
	fillArea.W *= progress
	if fillArea.W < fillArea.H {
		fillArea.W = fillArea.H
	}
	p.drawRoundedRect(screen, fillArea, area.H/2, progressFill, progressFill)
}

// drawRoundedRect 使用共享 theme 绘制主题化圆角矩形。
func (p *Panel) drawRoundedRect(screen *ebiten.Image, area Rect, radius float64, fill, stroke color.Color) {
	theme.FillRoundedRect(screen, area.X, area.Y, area.W, area.H, radius, fill, stroke, 1)
}

func (p *Panel) drawText(
	screen *ebiten.Image,
	value string,
	x, y, size float64,
	source *text.GoTextFaceSource,
	textColor color.Color,
) {
	opts := &text.DrawOptions{}
	opts.GeoM.Translate(x, y)
	opts.ColorScale.ScaleWithColor(textColor)
	text.Draw(screen, value, &text.GoTextFace{Source: source, Size: size}, opts)
}

func (p *Panel) drawCenteredText(screen *ebiten.Image, value string, area Rect, size float64, textColor color.Color) {
	source := theme.Body()
	width, height := text.Measure(value, &text.GoTextFace{Source: source, Size: size}, 0)
	p.drawText(screen, value, area.X+(area.W-width)/2, area.Y+(area.H-height)/2, size, source, textColor)
}

func (p *Panel) fitText(value string, maxWidth, size float64, source *text.GoTextFaceSource) string {
	if textLayout.CalcTextWidth(value, size, source) <= maxWidth {
		return value
	}
	runes := []rune(strings.TrimSpace(value))
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "…"
		if textLayout.CalcTextWidth(candidate, size, source) <= maxWidth {
			return candidate
		}
	}
	return "…"
}

// drawAirfieldSections 绘制选中机场的面板内容：标题 + 信息卡（起飞间隔 + 驻场机队）。
func (p *Panel) drawAirfieldSections(screen *ebiten.Image, ms *state.MissionState, af *objBuilding.Airfield) {
	p.drawHeader(screen, ms, i18n.Text(i18n.MsgAirfieldPanelTitle))
	area := p.layout.Info
	if area.W != 0 && area.H != 0 {
		theme.FillRoundedRect(
			screen,
			area.X,
			area.Y,
			area.W,
			area.H,
			theme.CornerRadius,
			sectionFill,
			sectionBorder,
			theme.CardBorderWidth,
		)
	}
	p.drawAirfieldInfo(screen, ms, af)
}

// airfieldInfoItems 组装机场面板的基础信息行（起飞间隔）。
// 跑道位置/朝向/尺寸在地图选中态即可直观看到，不在面板重复展示。
func airfieldInfoItems(af *objBuilding.Airfield) []infoItem {
	return []infoItem{
		{
			label:   i18n.Text(i18n.MsgAirfieldTakeOffInterval),
			value:   fmt.Sprintf("%.1fs", af.Aircraft.TakeOffTime),
			numeric: true,
		},
	}
}

// baselineOffsetY 混排段基线对齐偏移：text.Draw 以行框顶部定位，不同字体的
// ascent 不同，同一 y 会让数字明显偏下；返回 target 字体相对 reference 字体
// 需要附加的 y 偏移（画在 referenceY + 偏移处，两者基线一致）。
func baselineOffsetY(reference, target *text.GoTextFaceSource, size float64) float64 {
	rm := (&text.GoTextFace{Source: reference, Size: size}).Metrics()
	tm := (&text.GoTextFace{Source: target, Size: size}).Metrics()
	return rm.HAscent - tm.HAscent
}

// drawAirfieldInfo 绘制机场信息卡：起飞间隔、机场开关（可点击）、当前生产
// 机型进度条、驻场机队机型行（可点击切换生产机型），行高统一 airfieldLineH。
func (p *Panel) drawAirfieldInfo(screen *ebiten.Image, ms *state.MissionState, af *objBuilding.Airfield) {
	area := p.layout.Info
	if area.W == 0 || area.H == 0 {
		return
	}
	labelW := math.Min(70.0, area.W*0.34)

	y := area.Y + airfieldInfoPad
	for _, item := range airfieldInfoItems(af) {
		p.drawInfoRow(screen, y, airfieldLineH, labelW, item)
		y += airfieldLineH
	}

	// 机场状态行：右侧状态圆点开关（绿=运行中，红=停用），停用时文字置灰
	p.drawText(
		screen, i18n.Text(i18n.MsgAirfieldStatusLabel),
		area.X+10, y, theme.SizeBody, theme.Body(), colorx.Gold,
	)
	statusClr := colorx.White
	statusText := i18n.MsgAirfieldOn
	if af.Disabled {
		statusClr, statusText = colorx.Silver, i18n.MsgAirfieldOff
	}
	p.drawText(
		screen, i18n.Text(statusText),
		area.X+10+labelW, y, theme.SizeBody, theme.Body(), statusClr,
	)
	if af.Disabled {
		p.drawToggleDot(screen, p.airfieldToggleRect(af), toggleDisabled)
	} else {
		p.drawToggleDot(screen, p.airfieldToggleRect(af), toggleAllowed)
	}
	y += airfieldLineH

	// 驻场机队节标题（金色，楷体）+ 机队表格；字号与上方信息行一致
	// （SizeBody），不再用小一号的说明档
	p.drawText(
		screen,
		i18n.Text(i18n.MsgAirfieldSquadTitle),
		area.X+10,
		y,
		theme.SizeBody,
		theme.Body(),
		colorx.Gold,
	)
	y += airfieldLineH

	// 机队表格：表头 + 各机型行，样式对齐舰载机页签的机型表
	// （金色表头 + 分隔线；机型名楷体、数值列等宽，列内基线对齐）；
	// 制造中列展示生产进度条（不显示百分比），资金不足时改显红色提示
	columns := []float64{0, 0.3, 0.48, 0.64, 0.78}
	headings := []string{
		i18n.Text(i18n.MsgUnitPanelPlaneType),
		i18n.Text(i18n.MsgUnitPanelStandby),
		i18n.Text(i18n.MsgAirfieldSortie),
		i18n.Text(i18n.MsgAirfieldLostCount),
		i18n.Text(i18n.MsgAirfieldProducingTag),
	}
	for index, heading := range headings {
		p.drawText(
			screen,
			heading,
			area.X+10+columns[index]*area.W,
			y,
			theme.SizeBody,
			theme.Body(),
			colorx.Gold,
		)
	}
	vector.StrokeLine(
		screen,
		float32(area.X+4),
		float32(y+airfieldLineH-3),
		float32(area.X+area.W-4),
		float32(y+airfieldLineH-3),
		1,
		sectionBorder,
		false,
	)
	y += airfieldLineH
	rows := airfieldSquadRows(ms, af)
	// 全部满编：无可生产机型，停止生产（在指定机型行提示容量已满）
	capacityFull := airfieldCapacityFull(rows)
	for index, row := range rows {
		clr := colorx.Silver
		if row.Producing {
			// 当前生产机型金色高亮
			clr = colorx.Gold
		} else if p.cursorAt(p.airfieldSquadRowRect(af, index)) {
			// 悬停反馈：可选生产机型提亮为白色
			clr = colorx.White
		}
		// 机型列（楷体，超长截断）
		p.drawText(
			screen,
			p.fitText(row.Name, columns[1]*area.W, theme.SizeBody, theme.Body()),
			area.X+10,
			y,
			theme.SizeBody,
			theme.Body(),
			clr,
		)
		// 数值列（等宽字体，按楷体基线对齐）
		values := []string{
			fmt.Sprintf("%d/%d", row.Stock, row.Max),
			fmt.Sprintf("%d", row.Flying),
			fmt.Sprintf("%d", row.Lost),
		}
		numericY := y + baselineOffsetY(theme.Body(), theme.Numeric(), theme.SizeBody)
		for vi, value := range values {
			p.drawText(
				screen,
				value,
				area.X+10+columns[vi+1]*area.W,
				numericY,
				theme.SizeBody,
				theme.Numeric(),
				clr,
			)
		}
		// 制造中列：生产机型显示进度条；资金不足时改显红色「资金不足」；
		// 全部满编时在指定机型行改显「容量已满」提示
		if row.Producing {
			if fundsLow(ms, af) {
				hint := i18n.Text(i18n.MsgFundsInsufficient)
				hintX := area.X + area.W - 12 - textLayout.CalcTextWidth(hint, theme.SizeBody, theme.Body())
				p.drawText(screen, hint, hintX, y, theme.SizeBody, theme.Body(), colorx.Red)
			} else {
				barX := area.X + columns[4]*area.W
				p.drawProgress(screen, Rect{
					X: barX, Y: y + (airfieldLineH-6)/2,
					W: area.W - 12 - (columns[4] * area.W), H: 6,
				}, float64(row.Progress)/100)
			}
		} else if capacityFull && index == af.ProducingGroupIdx() {
			hint := i18n.Text(i18n.MsgAirfieldCapacityFull)
			hintX := area.X + area.W - 12 - textLayout.CalcTextWidth(hint, theme.SizeBody, theme.Body())
			p.drawText(screen, hint, hintX, y, theme.SizeBody, theme.Body(), colorx.Silver)
		}
		y += airfieldLineH
	}
}
