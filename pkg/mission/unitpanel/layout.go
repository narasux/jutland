package unitpanel

import (
	"math"
	"strings"

	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/theme"
)

// 单位内容区各分区的固定尺寸（局部坐标系，相对滚动视口原点）。
const (
	// headerHeight 是内容区顶部「舰名 + 资金 + 己方舰数」标题带的高度。
	headerHeight = 30.0
	// sectionGap 是内容区相邻分区之间的屏幕像素间距。
	sectionGap = 12.0
	// infoLineH 是基础信息分区单行的屏幕像素高度。
	infoLineH = 17.0
	// infoTitleH 是基础信息分区「基础信息」标题带的高度。
	infoTitleH = 26.0
	// weaponRowH 是武器控制分区单行的屏幕像素高度（两行式：信息行 + 进度行）。
	weaponRowH = 44.0
	// aircraftRowH 是航空状态表单行的屏幕像素高度。
	aircraftRowH = 24.0
	// systemTabH 是武器/航空页签条的高度。
	systemTabH = 30.0
	// systemTabPad 是页签条与系统分区卡片边界之间的内边距，避免页签直接压在描边上。
	systemTabPad = 8.0
	// focusRowH 是多选舰船列表单行的屏幕像素高度。
	focusRowH = 30.0
	// maxFocusRows 是多选焦点舰列表单次展示的最大行数，超出部分通过上一艘/下一艘切换。
	maxFocusRows = 6
	// contentPad 是内容区左右以及顶部相对滚动视口的内边距。
	contentPad = float64(theme.PanelPadding)
)

type Rect struct {
	X, Y, W, H float64
}

func (r Rect) contains(x, y int) bool {
	fx, fy := float64(x), float64(y)
	return fx >= r.X && fx <= r.X+r.W && fy >= r.Y && fy <= r.Y+r.H
}

// panelLayout 描述单位内容在滚动视口中的纵向分区几何。
// 所有坐标均为局部坐标：原点 (0,0) 是滚动视口左上角，Y 已叠加 scrollY 偏移。
type panelLayout struct {
	Region        Rect
	Header        Rect
	Visual        Rect
	Info          Rect
	Systems       Rect
	contentHeight float64
}

// sectionHeights 计算各分区在给定内容宽度下的自然高度。
// 内容超出视口高度时由外层滚动条处理，而不是压缩行高。
func (p *Panel) sectionHeights(ms *state.MissionState, width float64) (visualH, infoH, systemsH float64) {
	if af := selectedAirfield(ms); af != nil {
		return airfieldSectionHeights(ms, af, width)
	}
	ships := selectedShips(ms)
	if len(ships) == 0 {
		return 0, 0, 0
	}
	if len(ships) == 1 {
		// 单舰侧/俯视图占一个近似正方形区域。
		visualH = math.Min(width, 180)
	} else {
		// 多选展示焦点舰列表：只显示以焦点为中心的一组行，避免选中大量舰船时列表过高。
		rows := min(len(ships), maxFocusRows)
		visualH = 28 + float64(rows)*focusRowH + 8
	}
	if groups := p.buildInfoGroups(ms, ships); len(groups) > 0 {
		infoH = infoTitleH + float64(infoLineCount(groups))*infoLineH
	}
	if p.tab == TabAircraft {
		if rows, _ := aircraftRows(ms); len(rows) > 0 {
			// 页签条内边距 + 页签条 + 起飞总开关 + 表头 + 各行 + 合计行。
			systemsH = systemTabPad + systemTabH + 46 + float64(len(rows)+2)*aircraftRowH
		} else {
			systemsH = systemTabPad + systemTabH + 42
		}
	} else {
		if rows := weaponRows(ms, objUnit.SimTick()); len(rows) > 0 {
			// 页签条内边距 + 页签条 + 全部武器开关 + 各行。
			systemsH = systemTabPad + systemTabH + 46 + float64(len(rows))*weaponRowH
		} else {
			systemsH = systemTabPad + systemTabH + 42
		}
	}
	return
}

// airfieldInfoPad 是机场信息卡顶部内边距（无节标题，行直接开始）。
const airfieldInfoPad = 8.0

// airfieldLineH 是机场信息卡单行的屏幕像素高度；比常规信息行更松，
// 保证起飞间隔与驻场机队各机型行之间有可读的行间距。
const airfieldLineH = 22.0

// airfieldSectionHeights 机场面板分区高度：信息行（起飞间隔 + 机场开关 +
// 机队表格），无视图区与系统页签。
func airfieldSectionHeights(
	ms *state.MissionState,
	af *objBuilding.Airfield,
	width float64,
) (visualH, infoH, systemsH float64) {
	// 基础信息行 + 开关行 + 机队节标题 + 表头 + 各机型行
	lines := len(airfieldInfoItems(af)) + 3 + len(airfieldSquadRows(ms, af))
	infoH = airfieldInfoPad + float64(lines)*airfieldLineH
	return 0, infoH, 0
}

// airfieldToggleRect 机场状态开关的点击区域（开关行右侧的状态圆点），
// 绘制与命中检测共用，保证视觉与可点区域一致。
func (p *Panel) airfieldToggleRect(af *objBuilding.Airfield) Rect {
	area := p.layout.Info
	y := area.Y + airfieldInfoPad + float64(len(airfieldInfoItems(af)))*airfieldLineH
	return Rect{X: area.X + area.W - 30, Y: y + 2, W: 18, H: 18}
}

// airfieldSquadRowRect 第 index 个机型选择行的点击区域（整行）。
func (p *Panel) airfieldSquadRowRect(af *objBuilding.Airfield, index int) Rect {
	area := p.layout.Info
	// 行偏移：基础信息行 + 开关行 + 机队节标题 + 表头
	offset := len(airfieldInfoItems(af)) + 3 + index
	y := area.Y + airfieldInfoPad + float64(offset)*airfieldLineH
	return Rect{X: area.X + 4, Y: y, W: area.W - 8, H: airfieldLineH}
}

type unitLayoutKey struct {
	x, y, w, h float64
	scroll     float64
	tab        Tab
	focused    string
	selected   string
	// airfield 选中机场必须参与缓存键：机场面板与「未选中任何单位」的布局
	// 在舰船/焦点字段上完全同值，缺了它会复用旧布局，导致信息卡画不出来。
	airfield string
}

func (p *Panel) ensureLayout(ms *state.MissionState, region Rect, scrollY float64) panelLayout {
	selected := strings.Join(ms.Interaction.SelectedShips, "\x00")
	key := unitLayoutKey{
		x: region.X, y: region.Y, w: region.W, h: region.H,
		scroll: scrollY, tab: p.tab, focused: ms.Interaction.FocusedShipUid, selected: selected,
		airfield: ms.Interaction.SelectedAirfieldUid,
	}
	if p.layoutReady && p.layoutKey == key {
		return p.layout
	}
	p.layout = p.calcLayout(ms, region, scrollY)
	p.layoutKey = key
	p.layoutReady = true
	return p.layout
}

func (p *Panel) calcLayout(ms *state.MissionState, region Rect, scrollY float64) panelLayout {
	visualH, infoH, systemsH := p.sectionHeights(ms, region.W)
	innerX := contentPad
	innerW := region.W - contentPad*2
	cardTop := contentPad

	layout := panelLayout{Region: Rect{X: 0, Y: 0, W: region.W, H: region.H}}
	header := Rect{X: innerX, Y: cardTop, W: innerW, H: headerHeight}
	layout.Header = header
	cursor := header.Y + headerHeight + sectionGap

	place := func(h float64) Rect {
		r := Rect{X: innerX, Y: cursor, W: innerW, H: h}
		cursor = cursor + h + sectionGap
		return r
	}
	if visualH > 0 {
		layout.Visual = place(visualH)
	}
	if infoH > 0 {
		layout.Info = place(infoH)
	}
	if systemsH > 0 {
		layout.Systems = place(systemsH)
	}
	// 自然内容高度：从视口顶部到最后一个分区底部的距离。
	bottom := header.Y + headerHeight
	for _, section := range []Rect{layout.Visual, layout.Info, layout.Systems} {
		if section.H > 0 {
			bottom = section.Y + section.H
		}
	}
	layout.contentHeight = bottom

	// 应用滚动偏移：所有分区上移 scrollY。
	offset := -scrollY
	layout.Region.Y += offset
	layout.Header.Y += offset
	layout.Visual.Y += offset
	layout.Info.Y += offset
	layout.Systems.Y += offset
	return layout
}

// systemsContentTop 返回系统分区页签条下缘的 Y 坐标（局部坐标）；
// 页签条自身再向内缩 systemTabPad，保证不与分区描边重合。
func (p *Panel) systemsContentTop() float64 {
	return p.layout.Systems.Y + systemTabPad + systemTabH
}

// systemsBodyRect 返回页签条下方的内容区域，供空状态文案居中，
// 避免文案画到页签上。
func (p *Panel) systemsBodyRect() Rect {
	area := p.layout.Systems
	top := p.systemsContentTop()
	return Rect{
		X: area.X + systemTabPad,
		Y: top,
		W: area.W - systemTabPad*2,
		H: math.Max(0, area.Y+area.H-top),
	}
}

// infoLineCount 累计分组节占用的行数（节标题行 + 字段行）。
func infoLineCount(groups []infoGroup) int {
	lines := 0
	for _, group := range groups {
		if group.title != "" {
			lines++
		}
		lines += len(group.items)
	}
	return lines
}
