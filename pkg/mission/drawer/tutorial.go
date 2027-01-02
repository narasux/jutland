package drawer

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/i18n"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/tutorial"
	"github.com/narasux/jutland/pkg/resources/font"
	"github.com/narasux/jutland/pkg/utils/layout"
	"github.com/narasux/jutland/pkg/utils/theme"
)

const (
	tutorialKeycapH    = 28.0
	tutorialKeycapFont = 14.0
	// tutorialToggleChevron 与侧栏把手的 handleChevronSize 保持一致。
	tutorialToggleChevron = 6.0
)

// DrawTutorial 绘制当前教学步骤卡；普通任务不会调用到这里。
func (d *Drawer) DrawTutorial(screen *ebiten.Image, ms *state.MissionState, view tutorial.View) {
	if !view.Visible {
		return
	}
	if tutorial.CardHidden(ms) {
		return
	}
	// 目标点脉冲圈：教学脚本配了 target 时标出该点，避免玩家在开阔海面 / 靶舰群中找错位置。
	if view.Target != nil && !view.Finished {
		d.drawTutorialTarget(screen, ms, *view.Target)
	}

	body := tutorial.WrapBody(view.Body, float64(ms.View.Layout.Width))
	ui := tutorial.CalcLayout(
		float64(ms.View.Layout.Width), float64(ms.View.Layout.Height), ms.UI.TutorialCardCollapsed,
		tutorial.CardOptions{
			Body: body, Finished: view.Finished, HasNext: view.HasNext, Context: view.StuckHint,
		},
	)
	if ms.UI.TutorialCardCollapsed {
		d.drawCollapsedTutorialCard(screen, ms, ui, view)
		return
	}
	card := ui.Card
	cardFill := color.RGBA{R: 8, G: 20, B: 26, A: 224}
	cardBorder := color.RGBA{R: 116, G: 168, B: 178, A: 236}
	if view.Succeeded {
		cardFill = color.RGBA{R: 10, G: 30, B: 25, A: 230}
		cardBorder = color.RGBA{R: 126, G: 196, B: 148, A: 245}
	}
	theme.FillRoundedRect(
		screen,
		card.X, card.Y, card.W, card.H,
		theme.CornerRadius,
		cardFill, cardBorder, 2,
	)
	// 把手骑在卡片上缘，提示可以像侧栏一样收起。
	d.drawTutorialToggle(screen, ui.Toggle, false)

	titleFont := font.LocalizedUI(font.Hang)
	bodyFont := font.ForText(view.Body, font.LocalizedUI(font.Kai))

	title := view.Title
	titleFont = font.ForText(title, titleFont)
	titleX := ui.Title.X
	if view.Succeeded {
		d.drawTutorialCheck(screen, ui.Title.X+8, ui.Title.Y+14)
		titleX += 28
	}
	d.drawText(screen, title, titleX, ui.Title.Y, 22, titleFont, color.RGBA{R: 240, G: 232, B: 218, A: 255})

	// 进度与标题同一行：像图鉴一样名称靠左、序号靠右，不再单独占一行。
	if !view.Finished {
		progress := i18n.Format(i18n.MsgTutorialProgress, map[string]any{
			"Current": view.StepIndex,
			"Total":   view.StepCount,
		})
		progressFont := font.ForText(progress, font.LocalizedUI(font.Kai))
		const progressSize = 14.0
		progressW := layout.CalcTextWidth(progress, progressSize, progressFont)
		// 与右侧「退出」按钮共用同一行中心，避免进度文字比按钮文字低半行。
		progressY := ui.Exit.Y + (ui.Exit.H-progressSize)/2
		d.drawText(
			screen, progress, ui.Exit.X-12-progressW, progressY,
			progressSize, progressFont, color.RGBA{R: 162, G: 184, B: 188, A: 255},
		)
	}

	for idx, line := range body.Lines {
		if idx >= 3 {
			break
		}
		bodyColor := color.RGBA{R: 214, G: 224, B: 220, A: 255}
		if view.Succeeded {
			bodyColor = color.RGBA{R: 198, G: 234, B: 202, A: 255}
		}
		d.drawText(
			screen, line, ui.Body.X, ui.Body.Y+float64(idx)*body.LineHeight,
			body.FontSize, font.ForText(line, bodyFont),
			bodyColor,
		)
	}

	if view.StuckHint != "" {
		d.drawTutorialContextHint(screen, ui.Hint, view.StuckHint)
	}
	hintEndX := d.drawTutorialHint(screen, ui.KeyRow, view.Hint)
	if view.Observe && !view.Succeeded && !view.Finished {
		d.drawTutorialObserveLabel(screen, ui.KeyRow, hintEndX)
	}

	if view.Finished {
		if view.HasNext {
			d.drawTutorialButton(screen, ui.Next, i18n.Text(i18n.MsgTutorialNextLevel), true)
			d.drawTutorialButton(screen, ui.Back, i18n.Text(i18n.MsgTutorialBackToTutorials), false)
		} else {
			d.drawTutorialButton(screen, ui.Next, i18n.Text(i18n.MsgTutorialBackToTutorials), true)
		}
		d.drawTutorialButton(screen, ui.Skip, i18n.Text(i18n.MsgTutorialRestart), false)
		d.drawTutorialButton(screen, ui.Exit, i18n.Text(i18n.MsgTutorialExit), false)
		return
	}
	if view.AllowSkip {
		d.drawTutorialButton(screen, ui.Skip, i18n.Text(i18n.MsgTutorialSkip), false)
	}
	if view.Mode == tutorial.ModeInfo || view.Mode == tutorial.ModeScripted || view.Mode == tutorial.ModeFree {
		d.drawTutorialButton(screen, ui.Next, i18n.Text(i18n.MsgTutorialNext), true)
	}
	d.drawTutorialButton(screen, ui.Exit, i18n.Text(i18n.MsgTutorialExit), false)
}

// drawTutorialTarget 在目标点画脉冲圈，避免玩家在开阔海面上找不到该点哪里。
// drawCollapsedTutorialCard 绘制收起态：底部窄条 + 展开把手。
func (d *Drawer) drawCollapsedTutorialCard(
	screen *ebiten.Image, ms *state.MissionState, ui tutorial.UILayout, view tutorial.View,
) {
	card := ui.Card
	theme.FillRoundedRect(
		screen, card.X, card.Y, card.W, card.H,
		theme.CornerRadius,
		color.RGBA{R: 8, G: 20, B: 26, A: 232}, color.RGBA{R: 116, G: 168, B: 178, A: 236}, 2,
	)

	label := i18n.Format(i18n.MsgTutorialProgress, map[string]any{
		"Current": view.StepIndex,
		"Total":   view.StepCount,
	})
	if view.Title != "" {
		label += "  ·  " + view.Title
	}
	textFont := font.ForText(label, font.LocalizedUI(font.Kai))
	size := 15.0
	avail := ui.Toggle.X - (card.X + 14) - 8
	for size > 11 && layout.CalcTextWidth(label, size, textFont) > avail {
		size--
	}
	d.drawText(
		screen, label, card.X+14, card.Y+(card.H-size)/2-2, size, textFont,
		color.RGBA{R: 224, G: 232, B: 226, A: 255},
	)
	d.drawTutorialToggle(screen, ui.Toggle, true)
}

// drawTutorialToggle 绘制收起 / 展开把手：展开时箭头朝下，收起时朝上。
// 填充、描边与箭头都取自 theme 的把手样式，和侧栏小地图面板的把手保持同一观感。
func (d *Drawer) drawTutorialToggle(screen *ebiten.Image, rect tutorial.Rect, collapsed bool) {
	fill := theme.HandleFill
	if sx, sy := ebiten.CursorPosition(); rect.Contains(sx, sy) {
		fill = theme.HandleHover
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			fill = theme.ButtonPressed
		}
	}
	theme.FillRoundedRect(
		screen, rect.X, rect.Y, rect.W, rect.H, rect.H/2,
		fill, theme.HandleBorder, theme.CardBorderWidth,
	)

	dir := theme.TriangleDown
	if collapsed {
		dir = theme.TriangleUp
	}
	theme.DrawChevron(
		screen,
		rect.X+rect.W/2,
		rect.Y+rect.H/2,
		tutorialToggleChevron,
		dir,
		theme.HandleArrow,
	)
}

func (d *Drawer) drawTutorialTarget(screen *ebiten.Image, ms *state.MissionState, target objPos.MapPos) {
	x, y := ms.CameraPosToScreen(target)
	if x < 0 || y < 0 || x > float64(screen.Bounds().Dx()) || y > float64(screen.Bounds().Dy()) {
		return
	}
	pulse := 15 + 4*math.Sin(float64(ms.Core.SimTick)*0.15)
	clr := color.RGBA{R: 230, G: 196, B: 118, A: 235}
	vector.StrokeCircle(screen, float32(x), float32(y), float32(pulse), 2, clr, true)
	vector.StrokeCircle(
		screen, float32(x), float32(y), float32(pulse+9), 1,
		color.RGBA{R: 230, G: 196, B: 118, A: 140}, true,
	)
	vector.StrokeLine(screen, float32(x-6), float32(y), float32(x+6), float32(y), 1, clr, true)
	vector.StrokeLine(screen, float32(x), float32(y-6), float32(x), float32(y+6), 1, clr, true)
}

// drawTutorialHint 绘制键位/鼠标提示，返回最后一个键帽右侧的 X 坐标。
func (d *Drawer) drawTutorialHint(
	screen *ebiten.Image,
	rect tutorial.Rect,
	hint tutorial.Hint,
) float64 {
	x := rect.X
	y := rect.Y
	if len(hint.Actions) == 0 {
		return x
	}

	hold := hint.Hold
	specs := make([]tutorial.ActionSpec, 0, len(hint.Actions))
	for _, action := range hint.Actions {
		spec, ok := tutorial.TokensFor(action)
		if !ok {
			continue
		}
		specs = append(specs, spec)
		if spec.Hold {
			hold = true
		}
	}
	if len(specs) == 0 {
		return x
	}

	labelFont := font.LocalizedUI(font.Kai)
	if hold {
		holdText := i18n.Text(i18n.MsgTutorialHold)
		d.drawText(
			screen,
			holdText,
			x,
			y+7,
			14,
			font.ForText(holdText, labelFont),
			color.RGBA{R: 162, G: 184, B: 188, A: 255},
		)
		x += layout.CalcTextWidth(holdText, 14, font.ForText(holdText, labelFont)) + 8
	}

	for specIdx, spec := range specs {
		if specIdx > 0 {
			d.drawText(screen, "+", x, y+6, 16, font.JetbrainsMono, color.RGBA{R: 162, G: 184, B: 188, A: 255})
			x += 16
		}
		for tokenIdx, token := range spec.Tokens {
			label := tutorialTokenLabel(token)
			if label == "" {
				continue
			}
			tokenFont := font.ForText(label, font.JetbrainsMono)
			textW := layout.CalcTextWidth(label, tutorialKeycapFont, tokenFont)
			keyW := textW + 18
			theme.FillRoundedRect(
				screen, x, y, keyW, tutorialKeycapH,
				theme.CornerRadius,
				color.RGBA{R: 30, G: 54, B: 60, A: 240}, color.RGBA{R: 128, G: 178, B: 188, A: 240}, 1,
			)
			d.drawText(
				screen, label, x+9, y+7, tutorialKeycapFont, tokenFont,
				color.RGBA{R: 238, G: 230, B: 210, A: 255},
			)
			x += keyW + 6
			if tokenIdx < len(spec.Tokens)-1 {
				d.drawText(screen, "+", x, y+6, 16, font.JetbrainsMono, color.RGBA{R: 162, G: 184, B: 188, A: 255})
				x += 16
			}
		}
	}
	return x
}

// drawTutorialContextHint 在独立的提示行里绘制具体原因；空间不足时缩字号并裁剪。
func (d *Drawer) drawTutorialContextHint(screen *ebiten.Image, rect tutorial.Rect, hint string) {
	if hint == "" || rect.W <= 0 {
		return
	}
	hintFont := font.ForText(hint, font.LocalizedUI(font.Kai))
	size := 14.0
	for size > 11 && layout.CalcTextWidth(hint, size, hintFont) > rect.W {
		size--
	}
	display := hint
	if layout.CalcTextWidth(display, size, hintFont) > rect.W {
		// 复用增援卡片的省略号裁剪，保证俄语等长文案也保持单行。
		display, _ = truncateReinforceText(display, rect.W, size, hintFont)
	}
	d.drawText(
		screen, display, rect.X, rect.Y+(rect.H-size)/2,
		size, hintFont, color.RGBA{R: 230, G: 196, B: 118, A: 255},
	)
}

// drawTutorialCheck 在完成态标题左侧画一个勾，替代不可靠的字形依赖。
func (d *Drawer) drawTutorialCheck(screen *ebiten.Image, x, y float64) {
	clr := color.RGBA{R: 132, G: 216, B: 158, A: 255}
	vector.StrokeLine(screen, float32(x-5), float32(y), float32(x-1), float32(y+4), 2.5, clr, true)
	vector.StrokeLine(screen, float32(x-1), float32(y+4), float32(x+7), float32(y-5), 2.5, clr, true)
}

// drawTutorialObserveLabel 在自动演示步骤的键位行标出“无需操作”，避免玩家误以为自己卡住。
func (d *Drawer) drawTutorialObserveLabel(screen *ebiten.Image, rect tutorial.Rect, hintEndX float64) {
	label := i18n.Text(i18n.MsgTutorialObserveStep)
	labelFont := font.ForText(label, font.LocalizedUI(font.Kai))
	x := rect.X
	if hintEndX > rect.X {
		x = hintEndX + 12
	}
	d.drawText(
		screen, label, x, rect.Y+6, 14, labelFont,
		color.RGBA{R: 230, G: 196, B: 118, A: 255},
	)
}

func tutorialTokenLabel(token tutorial.Token) string {
	switch token.Kind {
	case tutorial.TokenKey:
		return token.Label
	case tutorial.TokenMouseLeft:
		return i18n.Text(i18n.MsgTutorialMouseLeft)
	case tutorial.TokenMouseRight:
		return i18n.Text(i18n.MsgTutorialMouseRight)
	case tutorial.TokenMouseDrag:
		return i18n.Text(i18n.MsgTutorialMouseDrag)
	case tutorial.TokenMouseWheel:
		return i18n.Text(i18n.MsgTutorialMouseWheel)
	default:
		return ""
	}
}

func (d *Drawer) drawTutorialButton(screen *ebiten.Image, rect tutorial.Rect, label string, primary bool) {
	fill := color.RGBA{R: 30, G: 54, B: 60, A: 230}
	border := color.RGBA{R: 116, G: 156, B: 166, A: 220}
	textColor := color.RGBA{R: 220, G: 226, B: 220, A: 255}
	if primary {
		fill = color.RGBA{R: 40, G: 92, B: 108, A: 238}
		border = color.RGBA{R: 144, G: 206, B: 216, A: 245}
		textColor = color.RGBA{R: 245, G: 240, B: 224, A: 255}
	}
	theme.FillRoundedRect(screen, rect.X, rect.Y, rect.W, rect.H, theme.CornerRadius, fill, border, 1)
	textFont := font.ForText(label, font.LocalizedUI(font.Kai))
	size := 15.0
	textW := layout.CalcTextWidth(label, size, textFont)
	for size > 11 && textW > rect.W-12 {
		size--
		textW = layout.CalcTextWidth(label, size, textFont)
	}
	// 文字按按钮高度居中；不要再额外上移，CJK 字形本身上缘留白少，上移会明显偏高。
	d.drawText(
		screen, label,
		rect.X+(rect.W-textW)/2,
		rect.Y+(rect.H-size)/2,
		size, textFont, textColor,
	)
}
