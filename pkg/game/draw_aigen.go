package game

import (
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/resources/font"
	bgImg "github.com/narasux/jutland/pkg/resources/images/background"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// drawAIGenerate 绘制 AI 生成界面，并同步点击热区。
// 界面为表单：地图、双方国家、舰队规模、API 端点/Key/模型、补充说明 + 多行输入/生成/返回。
func (d *Drawer) drawAIGenerate(
	screen *ebiten.Image, state *aiGenState, states *objStates,
) {
	screenW, screenH := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	if state == nil {
		return
	}

	titleClr := color.RGBA{R: 240, G: 232, B: 218, A: 255}
	subtitleClr := color.RGBA{R: 175, G: 165, B: 150, A: 255}
	labelClr := color.RGBA{R: 214, G: 201, B: 178, A: 255}
	bodyClr := color.RGBA{R: 224, G: 210, B: 188, A: 255}
	cardFillClr := color.RGBA{R: 18, G: 18, B: 18, A: 172}
	cardBorderClr := color.RGBA{R: 214, G: 201, B: 178, A: 190}

	window := bgImg.MissionWindow
	opts := d.genDefaultDrawImageOptions()
	opts.GeoM.Scale(
		screenW/float64(window.Bounds().Dx()),
		screenH/float64(window.Bounds().Dy()),
	)
	screen.DrawImage(window, opts)

	titleFont := font.LocalizedUI(font.Hang)
	bodyFont := font.LocalizedUI(font.Kai)
	d.drawText(screen, i18n.Text(i18n.MsgAIGenerateTitle), 60, 64, 40, titleFont, titleClr)

	cardX, cardY := 60.0, 120.0
	cardW := screenW - 120
	cardH := max(360.0, screenH-cardY-60)
	vector.FillRect(screen, float32(cardX), float32(cardY), float32(cardW), float32(cardH), cardFillClr, false)
	vector.StrokeRect(
		screen, float32(cardX), float32(cardY), float32(cardW), float32(cardH),
		2, cardBorderClr, false,
	)

	labelX := cardX + 40
	contentRight := cardX + cardW - 40
	labelSize, valueSize := 20.0, 22.0
	// 俄语等长标签按实际字宽右推控件列，避免标签压到箭头。
	labelWidth := 0.0
	for _, label := range []string{
		i18n.Text(i18n.MsgAIMap), i18n.Text(i18n.MsgAIAllyNation),
		i18n.Text(i18n.MsgAIEnemyNation), i18n.Text(i18n.MsgAIScale),
		i18n.Text(i18n.MsgAIEndpoint), i18n.Text(i18n.MsgAIAPIKey), i18n.Text(i18n.MsgAIModel),
		i18n.Text(i18n.MsgAIPrompt),
	} {
		labelWidth = max(labelWidth, layout.CalcTextWidth(label, labelSize, titleFont))
	}
	controlX := labelX + labelWidth + 24
	arrowSize := 34.0
	// 地图、双方国家、规模、API 三行共 7 行控件；剩下的高度留给提示词区。
	rowGap := min(max((cardH-250)/7, 44), 60)
	rowY := cardY + 40

	ui := &aiGenerateUI{}

	drawArrowRow := func(label string, value string, y float64, left, right *clickableArea) {
		d.drawText(screen, label, labelX, y+6, labelSize, titleFont, labelClr)
		leftArea := clickableArea{X: controlX, Y: y, W: arrowSize, H: arrowSize}
		valueW := 340.0
		rightArea := clickableArea{X: controlX + arrowSize + valueW, Y: y, W: arrowSize, H: arrowSize}
		drawArrow := func(area clickableArea, glyph string) {
			clr := colorx.Gray
			if isHoverArea(area) {
				clr = colorx.SkyBlue
			}
			vector.StrokeRect(
				screen, float32(area.X), float32(area.Y), float32(area.W), float32(area.H),
				1, clr, false,
			)
			d.drawText(
				screen, glyph, area.X+10, centeredButtonTextY(glyph, area.Y, area.H, 22, titleFont),
				22, titleFont, clr,
			)
		}
		drawArrow(leftArea, "<")
		drawArrow(rightArea, ">")
		textW := layout.CalcTextWidth(value, valueSize, titleFont)
		d.drawText(
			screen, value,
			leftArea.X+leftArea.W+(valueW-textW)/2,
			centeredButtonTextY(value, y, arrowSize, valueSize, titleFont),
			valueSize, titleFont, bodyClr,
		)
		*left, *right = leftArea, rightArea
	}

	drawArrowRow(i18n.Text(i18n.MsgAIMap), localizedMapName(state.mapName()), rowY, &ui.MapLeft, &ui.MapRight)
	rowY += rowGap
	drawArrowRow(
		i18n.Text(i18n.MsgAIAllyNation), state.allyNation().ToDisplay(), rowY,
		&ui.AllyLeft, &ui.AllyRight,
	)
	rowY += rowGap
	drawArrowRow(
		i18n.Text(i18n.MsgAIEnemyNation), state.enemyNation().ToDisplay(), rowY,
		&ui.EnemyLeft, &ui.EnemyRight,
	)
	rowY += rowGap

	// 舰队规模
	d.drawText(screen, i18n.Text(i18n.MsgAIScale), labelX, rowY+6, labelSize, titleFont, labelClr)
	scaleButtons := []struct {
		label string
		area  *clickableArea
		index int
	}{
		{i18n.Text(i18n.MsgAIScaleSmall), &ui.ScaleSmall, 0},
		{i18n.Text(i18n.MsgAIScaleMedium), &ui.ScaleMedium, 1},
		{i18n.Text(i18n.MsgAIScaleLarge), &ui.ScaleLarge, 2},
	}
	scaleX := controlX
	for _, item := range scaleButtons {
		textW := layout.CalcTextWidth(item.label, 20, titleFont)
		button := clickableArea{X: scaleX, Y: rowY, W: max(96, textW+32), H: arrowSize}
		active := state.scaleIndex%3 == item.index
		textColor, borderColor := bodyClr, cardBorderClr
		if active {
			vector.FillRect(
				screen, float32(button.X), float32(button.Y), float32(button.W), float32(button.H),
				color.RGBA{R: 68, G: 116, B: 138, A: 90}, false,
			)
			textColor, borderColor = colorx.SkyBlue, colorx.SkyBlue
		} else if isHoverArea(button) {
			textColor, borderColor = colorx.White, colorx.SkyBlue
		}
		vector.StrokeRect(
			screen, float32(button.X), float32(button.Y), float32(button.W), float32(button.H),
			1, borderColor, false,
		)
		d.drawText(
			screen, item.label, button.X+(button.W-textW)/2,
			centeredButtonTextY(item.label, button.Y, button.H, 20, titleFont),
			20, titleFont, textColor,
		)
		*item.area = button
		scaleX += button.W + 10
	}
	rowY += rowGap

	// API 端点 / Key / 模型：单行输入框，右侧图标把剪贴板内容粘进来。
	drawAPIInputRow := func(
		label string, field aiGenFocus, masked bool, placeholder string, y float64,
		input, paste *clickableArea,
	) {
		d.drawText(screen, label, labelX, y+6, labelSize, titleFont, labelClr)
		pasteSize := arrowSize
		inputW := contentRight - controlX - pasteSize - 8
		in := clickableArea{X: controlX, Y: y, W: inputW, H: pasteSize}
		pa := clickableArea{X: controlX + inputW + 8, Y: y, W: pasteSize, H: pasteSize}
		focused := state.focusField == field
		borderClr := cardBorderClr
		if focused || isHoverArea(in) {
			borderClr = colorx.SkyBlue
		}
		vector.FillRect(
			screen, float32(in.X), float32(in.Y), float32(in.W), float32(in.H),
			color.RGBA{R: 10, G: 10, B: 10, A: 120}, false,
		)
		vector.StrokeRect(
			screen, float32(in.X), float32(in.Y), float32(in.W), float32(in.H),
			1, borderClr, false,
		)

		value := state.apiFieldText(field)
		textClr := bodyClr
		display := value
		if masked && !focused && value != "" {
			display = maskSecret(value)
		}
		if display == "" {
			display, textClr = placeholder, subtitleClr
		}
		display = fitSingleLine(display, in.W-20, 18, bodyFont)
		d.drawText(
			screen, display, in.X+10,
			centeredButtonTextY(display, in.Y, in.H, 18, bodyFont), 18, bodyFont, textClr,
		)

		pasteClr := cardBorderClr
		if isHoverArea(pa) {
			pasteClr = colorx.SkyBlue
		}
		vector.StrokeRect(
			screen, float32(pa.X), float32(pa.Y), float32(pa.W), float32(pa.H),
			1, pasteClr, false,
		)
		drawPasteGlyph(screen, pa, pasteClr)
		*input, *paste = in, pa
	}

	drawAPIInputRow(
		i18n.Text(i18n.MsgAIEndpoint), aiFocusEndpoint, false, "", rowY,
		&ui.EndpointInput, &ui.EndpointPaste,
	)
	rowY += rowGap
	drawAPIInputRow(
		i18n.Text(i18n.MsgAIAPIKey), aiFocusKey, true, i18n.Text(i18n.MsgAIKeyPlaceholder),
		rowY, &ui.KeyInput, &ui.KeyPaste,
	)
	rowY += rowGap
	drawAPIInputRow(
		i18n.Text(i18n.MsgAIModel), aiFocusModel, false, "", rowY,
		&ui.ModelInput, &ui.ModelPaste,
	)
	rowY += rowGap

	// 补充说明输入区
	d.drawText(screen, i18n.Text(i18n.MsgAIPrompt), labelX, rowY+6, labelSize, titleFont, labelClr)
	promptX := controlX
	promptY := rowY - 8
	promptW := max(160, contentRight-promptX)
	// 给按钮行与状态行预留 112px，避免提示文字压到卡片边框上。
	promptH := min(max(cardY+cardH-promptY-112, 56), 420)
	vector.FillRect(
		screen, float32(promptX), float32(promptY), float32(promptW), float32(promptH),
		color.RGBA{R: 10, G: 10, B: 10, A: 120}, false,
	)
	vector.StrokeRect(
		screen, float32(promptX), float32(promptY), float32(promptW), float32(promptH),
		1, cardBorderClr, false,
	)
	promptText := state.prompt
	if promptText == "" {
		promptText = i18n.Text(i18n.MsgAIInputHint)
	}
	lines := wrapText(promptText, promptW-24, 18)
	maxLines := int((promptH - 20) / 26)
	if maxLines < 1 {
		maxLines = 1
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	for idx, line := range lines {
		d.drawText(
			screen, line, promptX+12, promptY+14+float64(idx)*26, 18, bodyFont, bodyClr,
		)
	}

	// 操作按钮
	drawButton := func(label string, x, y, minW float64) clickableArea {
		textW := layout.CalcTextWidth(label, 20, titleFont)
		button := clickableArea{X: x, Y: y, W: max(minW, textW+36), H: 42}
		textColor, borderColor := bodyClr, cardBorderClr
		if isHoverArea(button) {
			textColor, borderColor = colorx.White, colorx.SkyBlue
		}
		vector.StrokeRect(
			screen, float32(button.X), float32(button.Y), float32(button.W), float32(button.H),
			1, borderColor, false,
		)
		d.drawText(
			screen, label, button.X+(button.W-textW)/2,
			centeredButtonTextY(label, button.Y, button.H, 20, titleFont),
			20, titleFont, textColor,
		)
		return button
	}

	buttonY := promptY + promptH + 16
	labels := []string{
		i18n.Text(i18n.MsgAINativeInput),
		i18n.Text(i18n.MsgAIGenerate),
		i18n.Text(i18n.MsgBack),
	}
	widths := make([]float64, len(labels))
	total := 0.0
	for idx, label := range labels {
		widths[idx] = max(120, layout.CalcTextWidth(label, 20, titleFont)+36)
		total += widths[idx]
	}
	total += 12 * float64(len(labels)-1)
	x := max(cardX+40, (screenW-total)/2)
	buttons := make([]clickableArea, len(labels))
	for idx, label := range labels {
		buttons[idx] = drawButton(label, x, buttonY, widths[idx])
		x += widths[idx] + 12
	}
	ui.NativeInput, ui.Generate, ui.Back = buttons[0], buttons[1], buttons[2]

	// 状态行（仅在生成中/失败时展示；提示语已在标题下方）
	statusY := buttonY + 42 + 22
	if state.status == aiGenGenerating {
		dots := strings.Repeat(".", int(state.frame/12)%4)
		d.drawText(screen, state.message+dots, cardX+40, statusY, 18, bodyFont, colorx.SkyBlue)
	} else if state.status == aiGenEditing {
		for idx, line := range wrapText(state.message, cardW-80, 18) {
			if idx >= 2 {
				break
			}
			d.drawText(screen, line, cardX+40, statusY+float64(idx)*24, 18, bodyFont, colorx.SkyBlue)
		}
	} else if state.status == aiGenFailed {
		for idx, line := range wrapText(state.message, cardW-80, 18) {
			if idx >= 2 {
				break
			}
			d.drawText(screen, line, cardX+40, statusY+float64(idx)*24, 18, bodyFont, colorx.Red)
		}
	}

	if states != nil {
		states.AIGenerateUI = ui
	}
}

// fitSingleLine 在单行输入框内显示文本：超宽时从左侧截断并加省略号。
func fitSingleLine(value string, maxWidth, fontSize float64, face *text.GoTextFaceSource) string {
	if layout.CalcTextWidth(value, fontSize, face) <= maxWidth {
		return value
	}
	runes := []rune(value)
	for start := 1; start < len(runes); start++ {
		candidate := "..." + string(runes[start:])
		if layout.CalcTextWidth(candidate, fontSize, face) <= maxWidth {
			return candidate
		}
	}
	return ""
}

// maskSecret 用星号遮住密钥，只保留末尾 4 个字符方便核对。
// 用 ASCII 星号而不是圆点：Kai/Hang 字体没有 U+2022，缺失字形会让遮罩显示成空白。
func maskSecret(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return strings.Repeat("*", len(runes))
	}
	hidden := min(len(runes)-4, 24)
	return strings.Repeat("*", hidden) + string(runes[len(runes)-4:])
}

// drawPasteGlyph 画一个小剪贴板图标：底板描边 + 顶部夹子。
func drawPasteGlyph(screen *ebiten.Image, area clickableArea, clr color.Color) {
	cx, cy := float32(area.X+area.W/2), float32(area.Y+area.H/2)
	vector.StrokeRect(screen, cx-7, cy-6, 14, 18, 1, clr, false)
	vector.FillRect(screen, cx-4, cy-9, 8, 6, clr, false)
}

func localizedMapName(name string) string {
	if cfg := mapcfg.GetByName(name); cfg != nil {
		return cfg.LocalizedDisplayName()
	}
	return name
}
