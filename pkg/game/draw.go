package game

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/tutorial"
	"github.com/narasux/jutland/pkg/resources/font"
	abbrMapImg "github.com/narasux/jutland/pkg/resources/images/abbrmap"
	bgImg "github.com/narasux/jutland/pkg/resources/images/background"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// Drawer 图像绘制工具
type Drawer struct {
	abbrMaps map[string]*ebiten.Image
}

// NewDrawer ...
func NewDrawer() *Drawer {
	return &Drawer{
		abbrMaps: map[string]*ebiten.Image{},
	}
}

// drawBackgroundCover 等比缩放铺满屏幕，超出部分居中裁掉，避免胜负图被拉伸变形。
func (d *Drawer) drawBackgroundCover(screen *ebiten.Image, bg *ebiten.Image) {
	w, h := float64(bg.Bounds().Dx()), float64(bg.Bounds().Dy())
	scale := max(float64(screen.Bounds().Dx())/w, float64(screen.Bounds().Dy())/h)
	opts := d.genDefaultDrawImageOptions()
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(
		(float64(screen.Bounds().Dx())-w*scale)/2,
		(float64(screen.Bounds().Dy())-h*scale)/2,
	)
	screen.DrawImage(bg, opts)
}

// 绘制背景
func (d *Drawer) drawBackground(screen *ebiten.Image, bg *ebiten.Image) {
	w, h := bg.Bounds().Dx(), bg.Bounds().Dy()

	scaleX := float64(screen.Bounds().Dx()) / float64(w)
	scaleY := float64(screen.Bounds().Dy()) / float64(h)

	opts := d.genDefaultDrawImageOptions()
	opts.GeoM.Scale(scaleX, scaleY)
	screen.DrawImage(bg, opts)
}

// centeredButtonTextY 按实际字体的 ascent/descent 把单行按钮文字垂直居中，避免不同字体固定 +10px 时偏下。
func centeredButtonTextY(
	textStr string, buttonY, buttonH, fontSize float64, textFont *text.GoTextFaceSource,
) float64 {
	face := &text.GoTextFace{Source: font.ForText(textStr, textFont), Size: fontSize}
	metrics := face.Metrics()
	return buttonY + (buttonH-(metrics.HAscent+metrics.HDescent))/2
}

func (d *Drawer) drawMissionSelect(
	screen *ebiten.Image,
	curMission string,
	category metadata.MissionCategory,
	playerSide faction.Side,
	states *objStates,
	aiGen *aiGenState,
) {
	screenW, screenH := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	isTutorial := category == metadata.MissionCategoryTutorial
	abbrMap := d.getAbbrMap(curMission)

	// 暖色系（参照图鉴卡片）
	titleClr := color.RGBA{R: 240, G: 232, B: 218, A: 255}
	subtitleClr := color.RGBA{R: 175, G: 165, B: 150, A: 255}
	labelClr := color.RGBA{R: 214, G: 201, B: 178, A: 255}
	bodyClr := color.RGBA{R: 224, G: 210, B: 188, A: 255}
	cardFillClr := color.RGBA{R: 18, G: 18, B: 18, A: 172}
	cardBorderClr := color.RGBA{R: 214, G: 201, B: 178, A: 190}

	window := bgImg.MissionWindow
	windowWidth, windowHeight := window.Bounds().Dx(), window.Bounds().Dy()
	opts := d.genDefaultDrawImageOptions()
	opts.GeoM.Scale(screenW/float64(windowWidth), screenH/float64(windowHeight))
	screen.DrawImage(window, opts)

	// 缩略地图（左侧）
	abbrX, abbrY := 50.0, 45.0
	// 高度从 abbrY 起算，底部预留分类行与主操作行。
	abbrMaxWidth, abbrMaxHeight := screenW*0.48, screenH-abbrY-110
	abbrSrcW, abbrSrcH := float64(abbrMap.Bounds().Dx()), float64(abbrMap.Bounds().Dy())
	abbrScale := min(abbrMaxWidth/abbrSrcW, abbrMaxHeight/abbrSrcH)
	abbrW := abbrSrcW * abbrScale
	abbrH := abbrSrcH * abbrScale

	opts = d.genDefaultDrawImageOptions()
	opts.GeoM.Scale(abbrScale, abbrScale)
	opts.GeoM.Translate(abbrX, abbrY)
	screen.DrawImage(abbrMap, opts)

	// 地图银色边框
	strokeWidth := float32(4)
	vector.StrokeRect(
		screen,
		float32(abbrX), float32(abbrY)+strokeWidth,
		float32(abbrW), float32(abbrH)-2*strokeWidth,
		strokeWidth, colorx.Silver, false,
	)

	// 右侧详情卡片（与地图等高）
	misMD := metadata.Get(curMission)
	cardGap := 60.0
	cardX := abbrX + abbrW + cardGap
	cardY := abbrY
	cardW := screenW - cardX - 50
	cardH := abbrH

	// 卡片背景 + 边框（与图鉴卡片一致）
	vector.FillRect(
		screen,
		float32(cardX), float32(cardY), float32(cardW), float32(cardH),
		cardFillClr, false,
	)
	vector.StrokeRect(
		screen,
		float32(cardX), float32(cardY), float32(cardW), float32(cardH),
		2, cardBorderClr, false,
	)

	// 卡片内边距
	pad := 28.0
	panelX := cardX + pad
	curY := cardY + 32.0

	// 关卡索引放在标题右侧，底部不再单独占一行。
	missions := metadata.AvailableMissions(category)
	idxText := ""
	for i, m := range missions {
		if m == curMission {
			idxText = fmt.Sprintf("%d / %d", i+1, len(missions))
			break
		}
	}

	d.drawText(screen, misMD.DisplayName, panelX, curY, 36, font.LocalizedUI(font.Hang), titleClr)

	curY += 50
	d.drawText(screen, misMD.MapCfg.LocalizedDisplayName(), panelX, curY, 20, font.LocalizedUI(font.Kai), subtitleClr)

	// 标题分隔线
	curY += 32
	vector.StrokeLine(
		screen,
		float32(panelX), float32(curY),
		float32(cardX+cardW-pad), float32(curY),
		1, color.RGBA{R: 214, G: 201, B: 178, A: 120}, false,
	)

	curY += 22
	// 数据行：教学页展示步骤数，不展示舰队/资金统计。
	dataLine := i18n.Format(i18n.MsgMissionStats, map[string]any{
		"Funds": misMD.InitFunds, "ShipLimit": misMD.MaxShipCount, "OilPlatforms": misMD.OilPlatformCount,
	})
	if isTutorial {
		steps := tutorial.StepCount(curMission)
		messageID := i18n.MsgTutorialStats
		if config.IsTutorialCompleted(curMission) {
			messageID = i18n.MsgTutorialStatsDone
		}
		dataLine = i18n.Format(messageID, map[string]any{"Steps": steps})
	}
	statsFontSize := 19.0
	statsLineHeight := 28.0
	statsMaxWidth := cardW - 2*pad
	dataLines := wrapText(dataLine, statsMaxWidth, statsFontSize)
	for idx, line := range dataLines {
		d.drawText(
			screen, line, panelX, curY+float64(idx)*statsLineHeight,
			statsFontSize, font.LocalizedUI(font.Kai), labelClr,
		)
	}

	curY += float64(len(dataLines))*statsLineHeight + 4
	if !isTutorial {
		// 战力对比
		allyStats, enemyStats := misMD.StatsForPlayerSide(playerSide)
		battleLine := i18n.Format(i18n.MsgMissionBattleStats, map[string]any{
			"AllyShips": allyStats.ShipCount, "EnemyShips": enemyStats.ShipCount,
			"AllyPoints": allyStats.ReinforceCount, "EnemyPoints": enemyStats.ReinforceCount,
		})
		battleLines := wrapText(battleLine, statsMaxWidth, statsFontSize)
		for idx, line := range battleLines {
			d.drawText(
				screen, line, panelX, curY+float64(idx)*statsLineHeight,
				statsFontSize, font.LocalizedUI(font.Kai), bodyClr,
			)
		}
		curY += float64(len(battleLines))*statsLineHeight + 14
	}
	// 描述区：按卡片剩余高度截断，给卡片底部的 AI 操作留位置，避免文字溢出卡片。
	descFontSize := 18.0
	descLineHeight := 28.0
	descMaxWidth := cardW - 2*pad
	isAIMission := misMD.Category == metadata.MissionCategoryAI
	actionBlockH := 0.0
	if isAIMission {
		actionBlockH = 62.0
	}
	descBottom := cardY + cardH - 18 - actionBlockH
	descLines := wrapText(misMD.Description, descMaxWidth, descFontSize)
	maxDescLines := int((descBottom - curY) / descLineHeight)
	if maxDescLines < 1 {
		maxDescLines = 1
	}
	if len(descLines) > maxDescLines {
		descLines = descLines[:maxDescLines]
		descLines[len(descLines)-1] += "…"
	}
	descFont := font.LocalizedUI(font.Kai)
	for idx, line := range descLines {
		d.drawText(
			screen,
			line,
			panelX,
			curY+float64(idx)*descLineHeight,
			descFontSize,
			descFont,
			bodyClr,
		)
	}

	// AI 操作收进详情卡片底部，不再占用底部主操作区。
	var generateButton, saveButton, deleteButton clickableArea
	if isAIMission {
		actionY := cardY + cardH - 54
		vector.StrokeLine(
			screen,
			float32(panelX), float32(actionY-12),
			float32(cardX+cardW-pad), float32(actionY-12),
			1, color.RGBA{R: 214, G: 201, B: 178, A: 120}, false,
		)
		actionFont := font.LocalizedUI(font.Hang)
		actionFontSize := 18.0
		drawCardAction := func(label string, x, minW float64) clickableArea {
			textW := layout.CalcTextWidth(label, actionFontSize, actionFont)
			button := clickableArea{X: x, Y: actionY, W: max(minW, textW+28), H: 36}
			textColor, borderColor := bodyClr, subtitleClr
			if isHoverArea(button) {
				textColor, borderColor = colorx.White, colorx.SkyBlue
			}
			vector.StrokeRect(
				screen,
				float32(button.X), float32(button.Y), float32(button.W), float32(button.H),
				1, borderColor, false,
			)
			d.drawText(
				screen, label, button.X+(button.W-textW)/2,
				centeredButtonTextY(label, button.Y, button.H, actionFontSize, actionFont),
				actionFontSize, actionFont, textColor,
			)
			return button
		}
		actionX := panelX
		generateButton = drawCardAction(i18n.Text(i18n.MsgAIGenerate), actionX, 88)
		actionX = generateButton.X + generateButton.W + 8
		saveButton = drawCardAction(i18n.Text(i18n.MsgAISave), actionX, 108)
		actionX = saveButton.X + saveButton.W + 8
		deleteButton = drawCardAction(i18n.Text(i18n.MsgAIDelete), actionX, 76)
		actionX = deleteButton.X + deleteButton.W + 20

		// 生成/保存结果放在操作行右侧，和按钮同一条基线。
		if aiGen != nil && aiGen.notice != "" {
			noticeColor := colorx.SkyBlue
			if aiGen.noticeIsError {
				noticeColor = colorx.Red
			}
			noticeFont := font.LocalizedUI(font.Kai)
			noticeMaxW := max(cardX+cardW-pad-actionX, 120)
			noticeLines := wrapText(aiGen.notice, noticeMaxW, 16)
			noticeText := noticeLines[0]
			if len(noticeLines) > 1 {
				noticeText += "…"
			}
			noticeW := layout.CalcTextWidth(noticeText, 16, noticeFont)
			d.drawText(
				screen, noticeText, cardX+cardW-pad-noticeW,
				centeredButtonTextY(noticeText, actionY, 36, 16, noticeFont),
				16, noticeFont, noticeColor,
			)
		}
	}

	// 底部主操作区：开始/返回保持居中，阵营贴右。
	startText := i18n.Text(i18n.MsgMissionStart)
	if isTutorial {
		startText = i18n.Text(i18n.MsgTutorialStart)
	}
	startFont := font.LocalizedUI(font.Hang)
	startTW := layout.CalcTextWidth(startText, 22, startFont)
	backText := i18n.Text(i18n.MsgBack)
	backFont := font.LocalizedUI(font.Hang)
	backTW := layout.CalcTextWidth(backText, 22, backFont)
	buttonW := max(150.0, max(startTW, backTW)+48)
	buttonH := 40.0
	rowPrimaryY := screenH - 58

	// 开始任务 / 返回：保持屏幕居中。
	startX := screenW/2 - buttonW - 28
	startBtn := clickableArea{X: startX, Y: rowPrimaryY, W: buttonW, H: buttonH}
	startColor := bodyClr
	startBorderColor := subtitleClr
	if isHoverArea(startBtn) {
		startColor = colorx.White
		startBorderColor = colorx.SkyBlue
	}
	vector.StrokeRect(
		screen,
		float32(startX),
		float32(rowPrimaryY),
		float32(buttonW),
		float32(buttonH),
		1,
		startBorderColor,
		false,
	)
	d.drawText(
		screen, startText, startX+(buttonW-startTW)/2,
		centeredButtonTextY(startText, rowPrimaryY, buttonH, 22, startFont),
		22, startFont, startColor,
	)

	backX := screenW/2 + 28
	backBtn := clickableArea{X: backX, Y: rowPrimaryY, W: buttonW, H: buttonH}
	backColor := bodyClr
	backBorderColor := subtitleClr
	if isHoverArea(backBtn) {
		backColor = colorx.White
		backBorderColor = colorx.SkyBlue
	}
	vector.StrokeRect(
		screen,
		float32(backX),
		float32(rowPrimaryY),
		float32(buttonW),
		float32(buttonH),
		1,
		backBorderColor,
		false,
	)
	d.drawText(
		screen, backText, backX+(buttonW-backTW)/2,
		centeredButtonTextY(backText, rowPrimaryY, buttonH, 22, backFont),
		22, backFont, backColor,
	)

	// 阵营选择：放在主操作行最右侧。
	var sideP1Button, sideP2Button clickableArea
	if !isTutorial {
		sideFont := font.LocalizedUI(font.Hang)
		sideFontSize := 20.0
		sideButtonW := 54.0
		sideButtonGap := 6.0
		sideLabel := i18n.Text(i18n.MsgMissionPlayerSide)
		sideLabelW := layout.CalcTextWidth(sideLabel, sideFontSize, sideFont)
		showSideLabel := screenW >= 900
		sideSelectorW := sideButtonW*2 + sideButtonGap
		if showSideLabel {
			sideSelectorW += sideLabelW + 12
		}
		sideX := screenW - sideSelectorW - 50
		sideY := rowPrimaryY

		if showSideLabel {
			d.drawText(
				screen,
				sideLabel,
				sideX,
				centeredButtonTextY(sideLabel, sideY, buttonH, sideFontSize, sideFont),
				sideFontSize,
				sideFont,
				labelClr,
			)
			sideX += sideLabelW + 12
		}

		drawSideButton := func(text string, side faction.Side, x float64) clickableArea {
			button := clickableArea{X: x, Y: sideY, W: sideButtonW, H: buttonH}
			textW := layout.CalcTextWidth(text, sideFontSize, sideFont)
			textColor, buttonBorderColor := bodyClr, subtitleClr
			if playerSide == side {
				vector.FillRect(
					screen,
					float32(button.X), float32(button.Y), float32(button.W), float32(button.H),
					color.RGBA{R: 68, G: 116, B: 138, A: 90}, false,
				)
				textColor, buttonBorderColor = colorx.SkyBlue, colorx.SkyBlue
			} else if isHoverArea(button) {
				textColor, buttonBorderColor = colorx.White, colorx.SkyBlue
			}
			vector.StrokeRect(
				screen,
				float32(button.X), float32(button.Y), float32(button.W), float32(button.H),
				1, buttonBorderColor, false,
			)
			d.drawText(
				screen,
				text,
				button.X+(button.W-textW)/2,
				centeredButtonTextY(text, button.Y, button.H, sideFontSize, sideFont),
				sideFontSize,
				sideFont,
				textColor,
			)
			return button
		}
		sideP1Button = drawSideButton(string(faction.SideP1), faction.SideP1, sideX)
		sideP2Button = drawSideButton(
			string(faction.SideP2),
			faction.SideP2,
			sideX+sideButtonW+sideButtonGap,
		)
	}

	// 分类收成下拉框，位于主操作行左侧；菜单向上弹出，避免遮挡底部。
	categoryFont := font.LocalizedUI(font.Hang)
	categoryFontSize := 20.0
	categoryMenuWidth := 0.0
	for _, menuCategory := range missionCategoryOrder {
		labelW := layout.CalcTextWidth(
			i18n.Text(categoryMessageID(menuCategory)), categoryFontSize, categoryFont,
		)
		categoryMenuWidth = max(categoryMenuWidth, labelW+48)
	}
	categoryMenuWidth = max(categoryMenuWidth, 104)
	categoryButton := clickableArea{X: 50, Y: rowPrimaryY, W: categoryMenuWidth, H: buttonH}
	categoryOpen := states != nil && states.MissionSelectCategoryOpen
	categoryText := i18n.Text(categoryMessageID(category))
	categoryTextColor, categoryBorderColor := bodyClr, subtitleClr
	if categoryOpen {
		vector.FillRect(
			screen,
			float32(categoryButton.X), float32(categoryButton.Y),
			float32(categoryButton.W), float32(categoryButton.H),
			color.RGBA{R: 68, G: 116, B: 138, A: 90}, false,
		)
		categoryTextColor, categoryBorderColor = colorx.SkyBlue, colorx.SkyBlue
	} else if isHoverArea(categoryButton) {
		categoryTextColor, categoryBorderColor = colorx.White, colorx.SkyBlue
	}
	vector.StrokeRect(
		screen,
		float32(categoryButton.X), float32(categoryButton.Y),
		float32(categoryButton.W), float32(categoryButton.H),
		1, categoryBorderColor, false,
	)
	d.drawText(
		screen, categoryText, categoryButton.X+18,
		centeredButtonTextY(categoryText, categoryButton.Y, categoryButton.H, categoryFontSize, categoryFont),
		categoryFontSize, categoryFont, categoryTextColor,
	)
	// 下拉箭头（两条线画出的 chevron，不依赖字体里是否有 ▼）。
	chevronX := categoryButton.X + categoryButton.W - 16
	chevronY := categoryButton.Y + categoryButton.H/2
	vector.StrokeLine(
		screen, float32(chevronX-6), float32(chevronY-3),
		float32(chevronX), float32(chevronY+3), 2, categoryBorderColor, false,
	)
	vector.StrokeLine(
		screen, float32(chevronX), float32(chevronY+3),
		float32(chevronX+6), float32(chevronY-3), 2, categoryBorderColor, false,
	)

	// 翻页箭头紧挨分类下拉，和底部操作放在一起，不再放到地图两侧。
	arrowSize := 30.0
	navX := categoryButton.X + categoryButton.W + 22
	leftArrow := clickableArea{
		X: navX, Y: centerAlignY(arrowSize, rowPrimaryY, buttonH),
		W: arrowSize, H: arrowSize,
	}
	idxFont := font.LocalizedUI(font.Kai)
	idxW := layout.CalcTextWidth(idxText, 20, idxFont)
	indexX := navX + arrowSize + 8
	rightX := indexX + idxW + 8
	if idxText == "" || rightX+arrowSize > startBtn.X-12 {
		// 窄屏放不下页码时只保留箭头。
		indexX = 0
		rightX = navX + arrowSize + 10
	}
	rightArrow := clickableArea{
		X: rightX, Y: leftArrow.Y, W: arrowSize, H: arrowSize,
	}
	drawNavArrow := func(area clickableArea, glyph string) {
		textColor := colorx.Gray
		if isHoverArea(area) {
			textColor = colorx.SkyBlue
		}
		glyphW := layout.CalcTextWidth(glyph, 26, categoryFont)
		d.drawText(
			screen, glyph, area.X+(area.W-glyphW)/2,
			centeredButtonTextY(glyph, area.Y, area.H, 26, categoryFont),
			26, categoryFont, textColor,
		)
	}
	// 极端窄屏：连箭头都放不下时隐藏翻页，避免压住主操作。
	if rightArrow.X+rightArrow.W <= startBtn.X-8 {
		drawNavArrow(leftArrow, "<")
		drawNavArrow(rightArrow, ">")
		if indexX > 0 {
			d.drawText(
				screen, idxText, indexX,
				centeredButtonTextY(idxText, rowPrimaryY, buttonH, 20, idxFont),
				20, idxFont, subtitleClr,
			)
		}
	} else {
		leftArrow = clickableArea{}
		rightArrow = clickableArea{}
	}

	// 下拉菜单横向展开在按钮上方、卡片与主操作行之间的空档里，不覆盖地图。
	var categoryItems []clickableArea
	if categoryOpen {
		itemH := 32.0
		popupPad := 4.0
		popupH := itemH + 2*popupPad
		itemGap := 6.0
		itemWidths := make([]float64, 0, len(missionCategoryOrder))
		totalW := 2 * popupPad
		for _, menuCategory := range missionCategoryOrder {
			labelW := layout.CalcTextWidth(
				i18n.Text(categoryMessageID(menuCategory)), 17, categoryFont,
			)
			itemWidths = append(itemWidths, max(56, labelW+22))
			totalW += itemWidths[len(itemWidths)-1] + itemGap
		}
		totalW -= itemGap
		popupX := categoryButton.X
		popupY := categoryButton.Y - 8 - popupH
		vector.FillRect(
			screen, float32(popupX), float32(popupY),
			float32(totalW), float32(popupH),
			color.RGBA{R: 18, G: 18, B: 18, A: 235}, false,
		)
		vector.StrokeRect(
			screen, float32(popupX), float32(popupY),
			float32(totalW), float32(popupH),
			1, cardBorderClr, false,
		)
		itemX := popupX + popupPad
		for idx, menuCategory := range missionCategoryOrder {
			item := clickableArea{
				X: itemX, Y: popupY + popupPad,
				W: itemWidths[idx], H: itemH,
			}
			label := i18n.Text(categoryMessageID(menuCategory))
			textW := layout.CalcTextWidth(label, 17, categoryFont)
			textColor := bodyClr
			if menuCategory == category {
				vector.FillRect(
					screen, float32(item.X), float32(item.Y),
					float32(item.W), float32(item.H),
					color.RGBA{R: 68, G: 116, B: 138, A: 90}, false,
				)
				textColor = colorx.SkyBlue
			} else if isHoverArea(item) {
				textColor = colorx.White
			}
			d.drawText(
				screen, label, item.X+(item.W-textW)/2,
				centeredButtonTextY(label, item.Y, item.H, 17, categoryFont),
				17, categoryFont, textColor,
			)
			categoryItems = append(categoryItems, item)
			itemX += item.W + itemGap
		}
	}

	// 同步 UI 点击热区（基于实际屏幕尺寸，避免与 ebiten.WindowSize() 不一致）
	if states != nil {
		states.MissionSelectUI = &missionSelectUI{
			LeftArrow:      leftArrow,
			RightArrow:     rightArrow,
			SideP1Button:   sideP1Button,
			SideP2Button:   sideP2Button,
			StartButton:    startBtn,
			BackButton:     backBtn,
			CategoryButton: categoryButton,
			CategoryItems:  categoryItems,
			GenerateButton: generateButton,
			SaveButton:     saveButton,
			DeleteButton:   deleteButton,
		}
	}
}

// categoryMessageID 返回任务分类对应的 i18n 文案 ID。
func categoryMessageID(category metadata.MissionCategory) i18n.MessageID {
	switch category {
	case metadata.MissionCategoryTutorial:
		return i18n.MsgMissionCategoryTutorial
	case metadata.MissionCategoryTest:
		return i18n.MsgMissionCategoryTest
	case metadata.MissionCategoryAI:
		return i18n.MsgMissionCategoryAI
	default:
		return i18n.MsgMissionCategoryClassic
	}
}

func (d *Drawer) getAbbrMap(curMission string) *ebiten.Image {
	if img, ok := d.abbrMaps[curMission]; ok {
		return img
	}
	// 初始化
	misMD := metadata.Get(curMission)
	_, wHeight := ebiten.WindowSize()

	abbrMapSize := float64(wHeight) - 2*50
	abbrMap := abbrMapImg.NewComposite(
		misMD.MapCfg.Source,
		misMD.MapCfg.Width,
		misMD.MapCfg.Height,
		int(abbrMapSize),
	)

	d.abbrMaps[curMission] = abbrMap
	return abbrMap
}

// centerAlignY 把固定高度的元素在行内垂直居中。
func centerAlignY(elementH, rowY, rowH float64) float64 {
	return rowY + (rowH-elementH)/2
}

// wrapText 先按显式换行拆段，再按宽度折行；底层文本绘制不处理换行符，
// 直接传多行字符串会出现  回到行首、文字重叠的问题。
func wrapText(text string, maxWidth, fontSize float64) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	paragraphs := strings.Split(text, "\n")
	lines := make([]string, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}
		textFont := font.ForText(paragraph, font.LocalizedUI(font.Kai))
		lines = append(lines, layout.WrapText(paragraph, maxWidth, fontSize, textFont)...)
	}
	return lines
}

// 绘制游戏标题
func (d *Drawer) drawGameTitle(screen *ebiten.Image) {
	textStr := i18n.Text(i18n.MsgGameTitle)
	fontSize := float64(96)
	if !i18n.CurrentLanguage().UsesLatinVisualScale() {
		// 中文字体��同等字号下视觉上偏小，放大补偿
		fontSize = 130
	}
	titleFont := font.LocalizedTitle(font.Hang)
	posX := (float64(screen.Bounds().Dx()) - layout.CalcTextWidth(textStr, fontSize, titleFont)) / 2
	posY := float64(screen.Bounds().Dy()) / 5 * 4
	d.drawText(screen, textStr, posX, posY, fontSize, titleFont, colorx.White)
}

// 绘制游戏菜单
func (d *Drawer) drawGameMenu(screen *ebiten.Image, states *menuButtonStates) {
	for _, b := range []*menuButton{
		states.MissionSelect,
		states.Collection,
		states.GameSetting,
		states.ExitGame,
	} {
		d.drawText(screen, b.Text, b.PosX, b.PosY, b.FontSize, b.Font, b.Color)
	}
}

// 绘制游戏通用提示
func (d *Drawer) drawGameTip(screen *ebiten.Image, textStr string) {
	fontSize := float64(64)
	tipFont := font.LocalizedUI(font.Hang)
	posX := float64(screen.Bounds().Dx()) - layout.CalcTextWidth(textStr, fontSize, tipFont) - 50
	posY := float64(screen.Bounds().Dy()) / 10 * 9
	d.drawText(screen, textStr, posX, posY, fontSize, tipFont, colorx.White)
}

// drawMissionReady 绘制已完成加载的任务预览提示。
func (d *Drawer) drawMissionReady(screen *ebiten.Image) {
	screenW, screenH := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	title := i18n.Text(i18n.MsgMissionStarted)
	hint := i18n.Text(i18n.MsgMissionContinueHint)
	titleFont := font.LocalizedUI(font.Hang)
	hintFont := font.LocalizedUI(font.Kai)
	titleSize, hintSize := 56.0, 24.0
	titleW := layout.CalcTextWidth(title, titleSize, titleFont)
	hintW := layout.CalcTextWidth(hint, hintSize, hintFont)

	d.drawText(screen, title, max(30, screenW-titleW-50), screenH-105, titleSize, titleFont, colorx.White)
	d.drawText(screen, hint, max(30, screenW-hintW-50), screenH-55, hintSize, hintFont, colorx.Silver)
}

// 绘制任务结果
func (d *Drawer) drawMissionResult(screen *ebiten.Image, textStr string, textColor color.Color) {
	screenW, screenH := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	resultFont := font.LocalizedUI(font.Hang)
	fontSize := 96.0
	textWidth := layout.CalcTextWidth(textStr, fontSize, resultFont)
	if maxWidth := screenW * 0.82; textWidth > maxWidth {
		fontSize = max(28, fontSize*maxWidth/textWidth)
		textWidth = layout.CalcTextWidth(textStr, fontSize, resultFont)
	}

	// 横向回到旧版的左下角摆法，并留出最小安全边距，避免长文本贴边。
	marginX := max(48.0, screenW*0.04)
	posX := max(marginX, (screenW-textWidth)/7)
	marginY := max(48.0, screenH*0.04)
	posY := screenH - marginY - fontSize
	d.drawText(screen, textStr, posX+4, posY+4, fontSize, resultFont, color.RGBA{A: 190})
	d.drawText(screen, textStr, posX, posY, fontSize, resultFont, textColor)
}

// 绘制鸣谢
func (d *Drawer) drawCredits(screen *ebiten.Image) {
	textStr := i18n.Text(i18n.MsgGameCredits)
	fontSize := float64(96)
	creditsFont := font.Hang
	maxWidth := float64(screen.Bounds().Dx()) - 100
	if textWidth := layout.CalcTextWidth(textStr, fontSize, creditsFont); textWidth > maxWidth {
		fontSize *= maxWidth / textWidth
	}
	posX := (float64(screen.Bounds().Dx()) - layout.CalcTextWidth(textStr, fontSize, creditsFont)) / 2
	posY := float64(screen.Bounds().Dy()) / 6 * 5
	d.drawText(screen, textStr, posX, posY, fontSize, creditsFont, colorx.White)
}

// 绘制文本
func (d *Drawer) drawText(
	screen *ebiten.Image,
	textStr string,
	posX, posY, fontSize float64,
	textFont *text.GoTextFaceSource,
	textColor color.Color,
) {
	opts := &text.DrawOptions{}
	opts.GeoM.Translate(posX, posY)
	opts.ColorScale.ScaleWithColor(textColor)
	textFont = font.ForText(textStr, textFont)
	textFace := text.GoTextFace{
		Source: textFont,
		Size:   fontSize,
	}
	text.Draw(screen, textStr, &textFace, opts)
}

// 默认绘制配置
func (d *Drawer) genDefaultDrawImageOptions() *ebiten.DrawImageOptions {
	return &ebiten.DrawImageOptions{
		// 线性过滤：通过计算周围像素的加权平均值来进行插值，可使得边缘 & 色彩转换更加自然
		Filter: ebiten.FilterLinear,
	}
}

// isHoverArea 判定鼠标是否在可点击区域内
func isHoverArea(area clickableArea) bool {
	r := image.Rectangle{
		Min: image.Point{X: int(area.X), Y: int(area.Y)},
		Max: image.Point{X: int(area.X + area.W), Y: int(area.Y + area.H)},
	}
	return image.Pt(ebiten.CursorPosition()).In(r)
}
