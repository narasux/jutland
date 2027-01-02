package tutorial

import (
	"github.com/narasux/jutland/pkg/resources/font"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// Rect 教学卡片的屏幕矩形。
type Rect struct {
	X, Y, W, H float64
}

// Contains 判断屏幕坐标是否落在矩形内。
func (r Rect) Contains(x, y int) bool {
	fx, fy := float64(x), float64(y)
	return fx >= r.X && fx <= r.X+r.W && fy >= r.Y && fy <= r.Y+r.H
}

// UILayout 步骤卡片的固定布局；绘制与命中判定共用，避免两套坐标。
type UILayout struct {
	Card  Rect
	Title Rect
	Body  Rect
	// Hint 是卡关后出现的具体操作提示；无提示时为零矩形。
	Hint   Rect
	KeyRow Rect
	Next   Rect
	Skip   Rect
	Back   Rect
	Exit   Rect
	// Toggle 是收起 / 展开把手的可点击区域。
	Toggle Rect
	// Collapsed 表示本次布局是收起态：Card 只剩底部窄条，其余区域为零值。
	Collapsed bool
}

const (
	// tutorialToggleW / tutorialToggleH 是收起/展开把手的胶囊尺寸，与侧栏把手保持一致。
	tutorialToggleW = 132.0
	tutorialToggleH = 24.0
	// tutorialCollapsedH 是收起后底部窄条的高度。
	tutorialCollapsedH = 34.0
	// tutorialCardPad 是卡片左右内边距。
	tutorialCardPad = 18.0
)

// BodyLayout 是步骤卡正文的换行结果；绘制和卡片高度共用，避免两处按不同行数排版。
type BodyLayout struct {
	Lines      []string
	FontSize   float64
	LineHeight float64
}

// WrapBody 按当前卡片宽度换行正文；超过三行时降到 14px/18px 再排一次。
func WrapBody(body string, screenW float64) BodyLayout {
	bodyWidth := cardWidth(screenW) - tutorialCardPad*2
	bodyFont := font.ForText(body, font.LocalizedUI(font.Kai))
	size, lineHeight := 16.0, 20.0
	lines := layout.WrapText(body, bodyWidth, size, bodyFont)
	if len(lines) > 3 {
		size, lineHeight = 14, 18
		lines = layout.WrapText(body, bodyWidth, size, bodyFont)
	}
	return BodyLayout{Lines: lines, FontSize: size, LineHeight: lineHeight}
}

func cardWidth(screenW float64) float64 {
	return clamp(screenW*0.56, 600, 960)
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

// CardOptions 决定步骤卡的高度和完成态按钮排布。
type CardOptions struct {
	Body     BodyLayout
	Finished bool
	HasNext  bool
	// Context 是本帧要展示的具体操作提示；有空行时卡片会增高一行。
	Context string
}

// CalcLayout 按屏幕逻辑尺寸和正文行数计算步骤卡布局；collapsed 为 true 时只给底部窄条和把手。
func CalcLayout(screenW, screenH float64, collapsed bool, opts CardOptions) UILayout {
	if collapsed {
		barW := clamp(screenW*0.4, 360, 640)
		barX := (screenW - barW) / 2
		barY := screenH - tutorialCollapsedH
		return UILayout{
			Card:      Rect{X: barX, Y: barY, W: barW, H: tutorialCollapsedH},
			Toggle:    Rect{X: barX + barW - 36, Y: barY + 5, W: 26, H: tutorialCollapsedH - 10},
			Collapsed: true,
		}
	}

	cardW := cardWidth(screenW)
	lineCount := max(1, min(3, len(opts.Body.Lines)))
	lineHeight := opts.Body.LineHeight
	if lineHeight <= 0 {
		lineHeight = 20
	}
	bodyH := float64(lineCount) * lineHeight
	contextH := 0.0
	if opts.Context != "" {
		contextH = 22
	}
	// 标题区 48 + 正文 + 操作提示行 + 正文与底部操作行间距 12 + 按钮行 32 + 底边距 18。
	cardH := 110 + bodyH + contextH
	cardX := (screenW - cardW) / 2
	cardY := screenH - cardH - 24

	pad := tutorialCardPad
	exit := Rect{X: cardX + cardW - pad - 80, Y: cardY + 10, W: 80, H: 26}
	next := Rect{X: cardX + cardW - pad - 130, Y: cardY + cardH - pad - 32, W: 130, H: 32}
	skip := Rect{X: next.X - 10 - 90, Y: next.Y, W: 90, H: 32}
	var back Rect
	if opts.Finished && opts.HasNext {
		// 完成卡：重玩 / 返回教学列表 / 下一关，主操作放在最右侧。
		back = Rect{X: next.X - 10 - 130, Y: next.Y, W: 130, H: 32}
		skip = Rect{X: back.X - 10 - 90, Y: next.Y, W: 90, H: 32}
	}

	buttonsLeft := skip.X
	if next.X < buttonsLeft {
		buttonsLeft = next.X
	}
	keyRow := Rect{
		X: cardX + pad,
		Y: cardY + cardH - pad - 32,
		W: buttonsLeft - (cardX + pad) - 12,
		H: 32,
	}
	if keyRow.W < 80 {
		keyRow.W = 80
	}
	var hint Rect
	if contextH > 0 {
		hint = Rect{
			X: cardX + pad,
			Y: cardY + 48 + bodyH + 2,
			W: cardW - pad*2,
			H: 20,
		}
	}

	return UILayout{
		Card:   Rect{X: cardX, Y: cardY, W: cardW, H: cardH},
		Title:  Rect{X: cardX + pad, Y: cardY + 12, W: cardW - pad*2 - 86, H: 28},
		Body:   Rect{X: cardX + pad, Y: cardY + 48, W: cardW - pad*2, H: bodyH},
		Hint:   hint,
		KeyRow: keyRow,
		Next:   next,
		Skip:   skip,
		Back:   back,
		Exit:   exit,
		// 把手骑在卡片上缘中央，像抽屉标签一样提示「可以收起」。
		Toggle: Rect{
			X: cardX + cardW/2 - tutorialToggleW/2,
			Y: cardY - tutorialToggleH/2,
			W: tutorialToggleW,
			H: tutorialToggleH,
		},
	}
}
