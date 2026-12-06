package state

import "github.com/narasux/jutland/pkg/utils/layout"

// PauseUIRect 表示暂停面板中可绘制、可点击的矩形区域。
type PauseUIRect struct {
	X, Y, W, H float64
}

// Empty 返回矩形是否尚未分配（例如确认放弃 / 教学暂停时没有战报按钮）。
func (r PauseUIRect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// Contains 判断屏幕坐标是否落在暂停 UI 矩形内；空矩形永远不命中。
func (r PauseUIRect) Contains(x, y int) bool {
	if r.Empty() {
		return false
	}
	fx, fy := float64(x), float64(y)
	return fx >= r.X && fx <= r.X+r.W && fy >= r.Y && fy <= r.Y+r.H
}

// PauseUILayout 保存暂停面板和按钮的共享布局，避免绘制区域和点击区域不一致。
type PauseUILayout struct {
	Panel         PauseUIRect
	PrimaryButton PauseUIRect
	// ReportButton 进入实时战报；确认放弃或教学暂停时为空。
	ReportButton PauseUIRect
	DangerButton PauseUIRect
}

// CalcPauseUILayout 根据当前屏幕尺寸计算暂停面板布局。
// withReport 为 true 时在「继续」和「放弃」之间插入「实时战报」按钮；
// 确认放弃 / 教学暂停只有两个操作按钮，保持原来的居中布局。
func CalcPauseUILayout(screen layout.ScreenLayout, confirmQuit, withReport bool) PauseUILayout {
	// 按钮行底部原留白 56px，收到 42px（3/4），避免三按钮面板下方空得过多。
	panelW, panelH := 500.0, 206.0
	buttonW, buttonH := 112.0, 38.0

	panelX := (float64(screen.Width) - panelW) / 2
	panelY := (float64(screen.Height) - panelH) / 2
	buttonY := panelY + 126

	layout := PauseUILayout{
		Panel: PauseUIRect{X: panelX, Y: panelY, W: panelW, H: panelH},
	}
	if confirmQuit || !withReport {
		gap := 34.0
		primaryX := panelX + (panelW-buttonW*2-gap)/2
		layout.PrimaryButton = PauseUIRect{X: primaryX, Y: buttonY, W: buttonW, H: buttonH}
		layout.DangerButton = PauseUIRect{
			X: primaryX + buttonW + gap, Y: buttonY, W: buttonW, H: buttonH,
		}
		return layout
	}

	gap := 20.0
	startX := panelX + (panelW-buttonW*3-gap*2)/2
	layout.PrimaryButton = PauseUIRect{X: startX, Y: buttonY, W: buttonW, H: buttonH}
	layout.ReportButton = PauseUIRect{
		X: startX + buttonW + gap, Y: buttonY, W: buttonW, H: buttonH,
	}
	layout.DangerButton = PauseUIRect{
		X: startX + (buttonW+gap)*2, Y: buttonY, W: buttonW, H: buttonH,
	}
	return layout
}
