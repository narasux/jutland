package state

import (
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// ReinforceRect 增援界面中的屏幕矩形区域。
type ReinforceRect struct {
	X, Y, W, H float64
}

// Contains 判断屏幕坐标是否落在矩形内（边界含左/上，含右/下）。
func (r ReinforceRect) Contains(x, y int) bool {
	fx, fy := float64(x), float64(y)
	return fx >= r.X && fx <= r.X+r.W && fy >= r.Y && fy <= r.Y+r.H
}

// ReinforceHelpAction 控制状态面板中可点击按钮对应的操作。
type ReinforceHelpAction int

const (
	// ReinforceHelpActionNone 该按钮没有绑定操作（纯提示行）。
	ReinforceHelpActionNone ReinforceHelpAction = iota
	// ReinforceHelpActionPointUp 切换上一个增援点（↑）。
	ReinforceHelpActionPointUp
	// ReinforceHelpActionPointDown 切换下一个增援点（↓）。
	ReinforceHelpActionPointDown
	// ReinforceHelpActionShipLeft 选择上一艘可召唤舰船（←）。
	ReinforceHelpActionShipLeft
	// ReinforceHelpActionShipRight 选择下一艘可召唤舰船（→）。
	ReinforceHelpActionShipRight
	// ReinforceHelpActionSummon 召唤当前舰船（Enter）。
	ReinforceHelpActionSummon
	// ReinforceHelpActionCancel 取消最后一条增援（退格）。
	ReinforceHelpActionCancel
	// ReinforceHelpActionClose 关闭增援界面（Esc）。
	ReinforceHelpActionClose
)

// ReinforceHelpKey 是控制状态面板中的一个键帽按钮。
type ReinforceHelpKey struct {
	// Label 是键帽上显示的文字（如 ↑、Enter、退格）。
	Label string
	// Action 非 None 时点击键帽触发该操作。
	Action ReinforceHelpAction
	// Rect 是键帽的绘制区域。
	Rect ReinforceRect
	// Hit 是键帽的点击区域：纵向铺满整行，便于鼠标命中。
	Hit ReinforceRect
}

// ReinforceHelpRow 是控制状态面板中的一行：一个或多个键帽 + 一句操作说明。
type ReinforceHelpRow struct {
	Keys []ReinforceHelpKey
	// Label 是操作说明文字。
	Label string
	// LabelX 是说明文字的绘制起点。
	LabelX float64
	// Rect 是整行区域；Action 非 None 时整行都可点击。
	Rect ReinforceRect
	// Action 非 None 表示单键按钮行，点击说明文字也能触发。
	Action ReinforceHelpAction
	// FontSize 是说明文字的字号。
	FontSize float64
}

// ReinforceUILayout 保存增援界面各区域的共享布局，
// 绘制、点击命中与测试断言都读同一份计算结果。
type ReinforceUILayout struct {
	Preview ReinforceRect
	Map     ReinforceRect
	Console ReinforceRect
	Info    ReinforceRect
	Queue   ReinforceRect
	Help    ReinforceRect
	// HelpCard 是控制状态卡片（Help 面板内缩后的区域）。
	HelpCard ReinforceRect
	// HelpFundsLabelY / HelpFundsValueY 是「当前资金」标题与数值的绘制 Y。
	HelpFundsLabelY float64
	HelpFundsValueY float64
	// HelpDividerY 是资金区与操作提示之间的分隔线 Y。
	HelpDividerY float64
	// HelpRows 是按显示顺序排列的操作按钮行。
	HelpRows []ReinforceHelpRow
}

// HelpActionAt 返回屏幕坐标命中的操作；没有命中时返回 None。
func (ui ReinforceUILayout) HelpActionAt(x, y int) (ReinforceHelpAction, bool) {
	for _, row := range ui.HelpRows {
		if row.Action != ReinforceHelpActionNone && row.Rect.Contains(x, y) {
			return row.Action, true
		}
		for _, key := range row.Keys {
			if key.Action != ReinforceHelpActionNone && key.Hit.Contains(x, y) {
				return key.Action, true
			}
		}
	}
	return ReinforceHelpActionNone, false
}

// CalcReinforceUILayout 计算增援界面的预览、地图、控制台和操作按钮布局。
func CalcReinforceUILayout(screen layout.ScreenLayout) ReinforceUILayout {
	w, h := float64(screen.Width), float64(screen.Height)
	margin, topGap, consoleGap := 18.0, 18.0, 4.0
	bottomMargin := 56.0
	topY := 48.0
	topH := h * 0.55
	consoleY := topY + topH + topGap
	consoleH := h - consoleY - bottomMargin
	previewW := w*0.6 - margin - topGap/2
	mapW := w - previewW - 2*margin - topGap
	consoleW := w - 2*margin
	// 操作按钮需要放下键帽和中文说明，下限比纯文字提示更宽。
	helpW := max(280.0, consoleW*0.16)
	queueW := consoleW * 0.32
	infoW := consoleW - queueW - helpW - 2*consoleGap
	ui := ReinforceUILayout{
		Preview: ReinforceRect{X: margin, Y: topY, W: previewW, H: topH},
		Map:     ReinforceRect{X: margin + previewW + topGap, Y: topY, W: mapW, H: topH},
		Console: ReinforceRect{X: margin, Y: consoleY, W: consoleW, H: consoleH},
		Info:    ReinforceRect{X: margin, Y: consoleY, W: infoW, H: consoleH},
		Queue:   ReinforceRect{X: margin + infoW + consoleGap, Y: consoleY, W: queueW, H: consoleH},
		Help:    ReinforceRect{X: margin + infoW + queueW + 2*consoleGap, Y: consoleY, W: helpW, H: consoleH},
	}
	ui.HelpCard, ui.HelpFundsLabelY, ui.HelpFundsValueY, ui.HelpDividerY, ui.HelpRows = calcReinforceHelp(ui.Help)
	return ui
}

type reinforceHelpKeySpec struct {
	label  string
	action ReinforceHelpAction
}

type reinforceHelpRowSpec struct {
	keys  []reinforceHelpKeySpec
	label string
	// action 非 None 时整行可点击，用于单键按钮行。
	action ReinforceHelpAction
}

func reinforceHelpSpecs() []reinforceHelpRowSpec {
	return []reinforceHelpRowSpec{
		{
			keys: []reinforceHelpKeySpec{
				{label: "↑", action: ReinforceHelpActionPointUp},
				{label: "↓", action: ReinforceHelpActionPointDown},
			},
			label: i18n.Text(i18n.MsgReinforceTipPoint),
		},
		{
			keys: []reinforceHelpKeySpec{
				{label: "←", action: ReinforceHelpActionShipLeft},
				{label: "→", action: ReinforceHelpActionShipRight},
			},
			label: i18n.Text(i18n.MsgReinforceTipShip),
		},
		{
			keys:   []reinforceHelpKeySpec{{label: "Enter", action: ReinforceHelpActionSummon}},
			label:  i18n.Text(i18n.MsgReinforceTipSummon),
			action: ReinforceHelpActionSummon,
		},
		{
			keys: []reinforceHelpKeySpec{
				{label: i18n.Text(i18n.MsgReinforceKeyBackspace), action: ReinforceHelpActionCancel},
			},
			label:  i18n.Text(i18n.MsgReinforceTipCancel),
			action: ReinforceHelpActionCancel,
		},
		{
			keys:   []reinforceHelpKeySpec{{label: "Esc", action: ReinforceHelpActionClose}},
			label:  i18n.Text(i18n.MsgReinforceTipClose),
			action: ReinforceHelpActionClose,
		},
		{
			keys:  []reinforceHelpKeySpec{{label: i18n.Text(i18n.MsgReinforceKeyLeftClick)}},
			label: i18n.Text(i18n.MsgReinforceTipRally),
		},
	}
}

// calcReinforceHelp 计算控制状态卡片、资金区和操作按钮行。
// 高度不足时优先保留排在前面的操作（切换增援点、选择舰船、召唤、取消），
// 避免按钮画出卡片覆盖下方界面。
func calcReinforceHelp(
	help ReinforceRect,
) (card ReinforceRect, fundsLabelY, fundsValueY, dividerY float64, rows []ReinforceHelpRow) {
	const (
		cardInsetX = 16.0
		cardInsetY = 18.0
		rowGap     = 4.0
		minRowH    = 18.0
	)
	card = ReinforceRect{
		X: help.X + cardInsetX,
		Y: help.Y + cardInsetY,
		W: help.W - cardInsetX*2,
		H: help.H - cardInsetY*2,
	}
	if card.W <= 0 || card.H <= 0 {
		return card, 0, 0, 0, nil
	}

	compact := card.H < 300
	labelOffset, valueOffset, dividerOffset, rowsOffset, bottomPad := 58.0, 84.0, 124.0, 150.0, 14.0
	gap := rowGap
	if compact {
		labelOffset, valueOffset, dividerOffset, rowsOffset, bottomPad = 48.0, 72.0, 106.0, 116.0, 10.0
		gap = 3
	}
	fundsLabelY = card.Y + labelOffset
	fundsValueY = card.Y + valueOffset
	dividerY = card.Y + dividerOffset

	specs := reinforceHelpSpecs()
	rowsTop := card.Y + rowsOffset
	available := card.Y + card.H - bottomPad - rowsTop
	count := len(specs)
	rowH := 0.0
	for count > 0 {
		candidate := (available - gap*float64(count-1)) / float64(count)
		if candidate >= minRowH {
			rowH = candidate
			break
		}
		count--
	}
	if count == 0 {
		return card, fundsLabelY, fundsValueY, dividerY, nil
	}
	rowH = min(rowH, 34)
	fontSize := min(17, max(10, rowH*0.62))

	rows = make([]ReinforceHelpRow, 0, count)
	for idx := 0; idx < count; idx++ {
		rows = append(rows, buildReinforceHelpRow(
			specs[idx], card, rowsTop+float64(idx)*(rowH+gap), rowH, fontSize,
		))
	}
	return card, fundsLabelY, fundsValueY, dividerY, rows
}

// buildReinforceHelpRow 按卡片宽度摆放一行键帽，并给说明文字留出起点。
func buildReinforceHelpRow(
	spec reinforceHelpRowSpec, card ReinforceRect, rowY, rowH, fontSize float64,
) ReinforceHelpRow {
	const (
		rowInsetX = 12.0
		keyInsetX = 20.0
		keyGap    = 6.0
		keyHitPad = 2.0
	)
	row := ReinforceHelpRow{
		Rect:     ReinforceRect{X: card.X + rowInsetX, Y: rowY, W: card.W - rowInsetX*2, H: rowH},
		Label:    spec.label,
		Action:   spec.action,
		FontSize: fontSize,
	}
	keyH := min(22, max(12, rowH-4))
	keyY := rowY + (rowH-keyH)/2
	x := card.X + keyInsetX
	for _, keySpec := range spec.keys {
		keyW := reinforceKeyWidth(keySpec.label)
		row.Keys = append(row.Keys, ReinforceHelpKey{
			Label:  keySpec.label,
			Action: keySpec.action,
			Rect:   ReinforceRect{X: x, Y: keyY, W: keyW, H: keyH},
			Hit: ReinforceRect{
				X: x - keyHitPad, Y: rowY, W: keyW + keyHitPad*2, H: rowH,
			},
		})
		x += keyW + keyGap
	}
	row.LabelX = x + 2
	return row
}

// reinforceKeyWidth 按键帽文字长度估算宽度。
// 只用于布局与命中，绘制时会再按实际字体宽度缩字号，因此无需依赖字体度量。
func reinforceKeyWidth(label string) float64 {
	width := 18.0
	for _, r := range label {
		if r >= 0x2E80 {
			width += 14
			continue
		}
		width += 9
	}
	return min(108, max(27, width))
}
