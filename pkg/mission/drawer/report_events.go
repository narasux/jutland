package drawer

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/font"
	"github.com/narasux/jutland/pkg/utils/colorx"
	layoutUtils "github.com/narasux/jutland/pkg/utils/layout"
)

// battleReportEventLog 返回详情页当前筛选结果；击杀筛选结果按日志版本缓存。
func (d *Drawer) battleReportEventLog(ms *state.MissionState) []state.BattleLogEntry {
	filter := ms.UI.BattleReportEventFilter
	if filter == state.BattleReportEventFilterAll {
		return ms.Stats.BattleLog
	}
	version := ms.Stats.BattleLogVersion
	cache := &d.eventLogCache
	if cache.ms == ms && cache.filter == filter && cache.version == version {
		return cache.log
	}
	cache.ms = ms
	cache.filter = filter
	cache.version = version
	cache.log = state.FilterBattleLog(ms.Stats.BattleLog, filter)
	return cache.log
}

// drawBattleReportEventLog 绘制可滚动的战况记录页。
// 记录按最新在前展示，scroll=0 时显示最后发生的战斗事件。
func (d *Drawer) drawBattleReportEventLog(
	screen *ebiten.Image,
	report state.BattleReportLayout,
	ms *state.MissionState,
	live bool,
	scale float64,
	bodyFont, monoFont *text.GoTextFaceSource,
) {
	panel := report.Content
	vector.FillRect(
		screen, float32(panel.X), float32(panel.Y), float32(panel.W), float32(panel.H),
		battleReportCardFill, false,
	)
	vector.StrokeRect(
		screen, float32(panel.X), float32(panel.Y), float32(panel.W), float32(panel.H),
		float32(max(1, scale)), battleReportCardBorder, false,
	)

	pad := 18 * scale
	titleRect := state.BattleReportRect{
		X: panel.X + pad, Y: panel.Y + 10*scale, W: panel.W - 2*pad, H: 30 * scale,
	}
	title := i18n.Text(i18n.MsgBattleReportEventTitle)
	d.drawReportText(
		screen, title, titleRect,
		fitReportFontSize(title, titleRect.W, 22*scale, bodyFont),
		bodyFont, battleReportTitleClr, reportAlignLeft,
	)
	if live {
		d.drawBattleReportHiddenMessage(
			screen,
			state.BattleReportRect{
				X: panel.X + pad, Y: panel.Y + 70*scale,
				W: panel.W - 2*pad, H: panel.H - 90*scale,
			},
			scale, bodyFont,
		)
		return
	}

	log := d.battleReportEventLog(ms)
	// 撞击的反作用自伤并进命中行，条数与滚动范围按合并后的行数计算。
	displayRows := battleReportVisibleRows(battleReportLogRows(log))
	rowCount := len(displayRows)
	countText := i18n.Format(i18n.MsgBattleReportEventCount, map[string]any{"Count": rowCount})
	countRect := state.BattleReportRect{
		X: panel.X + panel.W - pad - 220*scale, Y: titleRect.Y,
		W: 220 * scale, H: titleRect.H,
	}
	d.drawReportText(
		screen, countText, countRect,
		fitReportFontSize(countText, countRect.W, 14*scale, bodyFont),
		bodyFont, battleReportSubtitleClr, reportAlignRight,
	)
	d.drawBattleReportEventFilters(screen, report, ms.UI.BattleReportEventFilter, scale, bodyFont)

	dividerY := panel.Y + 46*scale
	vector.StrokeLine(
		screen,
		float32(panel.X+pad), float32(dividerY),
		float32(panel.X+panel.W-pad), float32(dividerY),
		float32(max(1, scale)), battleReportDividerClr, false,
	)

	rows := state.BattleReportEventRows
	rowH := 30 * scale
	listY := dividerY + 8*scale
	listH := float64(rows) * rowH
	scrollbar, hasScrollbar := state.BattleReportEventScrollbar(
		panel, rowCount, ms.UI.BattleReportEventScroll, scale,
	)
	scroll := 0
	if hasScrollbar {
		scroll = min(max(0, ms.UI.BattleReportEventScroll), scrollbar.MaxScroll)
	}

	// 有滚动条时在右侧预留槽位，行文字和分隔线都不进入该槽位。
	contentLeft := panel.X + pad
	contentRight := panel.X + panel.W - pad
	if hasScrollbar {
		contentRight = scrollbar.TrackX - 4*scale
	}
	// 敌我标注用「我方 / 敌方」文字代替小圆点：记录一多，5px 的绿红点很难分辨，
	// 文字带语义，色弱或灰度下也能读。预留最宽标签的列宽，保证行文字左对齐。
	sideFontSize := 14 * scale
	sideOwnText := i18n.Text(i18n.MsgBattleReportPlayer)
	sideEnemyText := i18n.Text(i18n.MsgBattleReportEnemy)
	sideGutterW := max(
		layoutUtils.CalcTextWidth(sideOwnText, sideFontSize, font.ForText(sideOwnText, bodyFont)),
		layoutUtils.CalcTextWidth(sideEnemyText, sideFontSize, font.ForText(sideEnemyText, bodyFont)),
	) + 10*scale
	sideTextRect := func(y float64) state.BattleReportRect {
		return state.BattleReportRect{
			X: contentLeft, Y: y, W: sideGutterW - 10*scale, H: rowH,
		}
	}
	lineX := contentLeft + sideGutterW
	lineW := contentRight - lineX

	if rowCount == 0 {
		empty := i18n.Text(i18n.MsgBattleReportEventEmpty)
		emptyRect := state.BattleReportRect{
			X: contentLeft, Y: listY, W: contentRight - contentLeft, H: listH,
		}
		d.drawReportText(
			screen, empty, emptyRect,
			fitReportFontSize(empty, emptyRect.W, 16*scale, bodyFont),
			bodyFont, battleReportSubtitleClr, reportAlignCenter,
		)
	} else {
		for row := 0; row < rows; row++ {
			index := rowCount - 1 - (scroll + row)
			if index < 0 {
				break
			}
			eventRow := displayRows[index]
			entry := eventRow.entry
			y := listY + float64(row)*rowH
			sidePlayer := battleReportSidePlayer(entry)
			sideClr := battleReportSubtitleClr
			switch sidePlayer {
			case ms.Player.CurPlayer:
				sideClr = battleReportOwnClr
			case ms.Player.CurEnemy:
				sideClr = battleReportLostClr
			}
			if side := battleReportSideText(sidePlayer, ms.Player.CurPlayer); side != "" {
				d.drawReportText(
					screen, side, sideTextRect(y), sideFontSize, bodyFont, sideClr, reportAlignRight,
				)
			}

			segments := battleReportEventSegmentsWithSelf(entry, eventRow.selfDamage)
			line := battleReportSegmentsText(segments)
			lineRect := state.BattleReportRect{
				X: lineX, Y: y, W: lineW, H: rowH,
			}
			d.drawBattleReportEventSegments(
				screen, segments, lineRect,
				fitReportFontSize(line, lineRect.W, 16*scale, bodyFont),
				bodyFont,
			)
			if row < rows-1 {
				separatorY := y + rowH
				vector.StrokeLine(
					screen,
					float32(contentLeft), float32(separatorY),
					float32(contentRight), float32(separatorY),
					float32(max(1, scale)), battleReportDividerClr, false,
				)
			}
		}
	}

	// 滚动条：仅在记录数超过一屏时出现。
	if hasScrollbar {
		vector.FillRect(
			screen, float32(scrollbar.TrackX), float32(scrollbar.TrackY),
			float32(scrollbar.TrackW), float32(scrollbar.TrackH),
			color.RGBA{R: 50, G: 68, B: 76, A: 190}, false,
		)
		vector.FillRect(
			screen, float32(scrollbar.TrackX), float32(scrollbar.ThumbY),
			float32(scrollbar.TrackW), float32(scrollbar.ThumbH),
			battleReportButtonBrd, false,
		)
	}

	if hasScrollbar {
		hint := i18n.Text(i18n.MsgBattleReportEventScrollHint)
		hintRect := state.BattleReportRect{
			X: panel.X + pad, Y: panel.Y + panel.H - 22*scale,
			W: panel.W - 2*pad, H: 18 * scale,
		}
		d.drawReportText(
			screen, hint, hintRect,
			fitReportFontSize(hint, hintRect.W, 13*scale, bodyFont),
			bodyFont, battleReportSubtitleClr, reportAlignLeft,
		)
	}
}

// drawBattleReportEventFilters 绘制「全部 / 击杀」筛选按钮。
func (d *Drawer) drawBattleReportEventFilters(
	screen *ebiten.Image,
	report state.BattleReportLayout,
	active state.BattleReportEventFilter,
	scale float64,
	bodyFont *text.GoTextFaceSource,
) {
	labels := [2]string{
		i18n.Text(i18n.MsgBattleReportEventFilterAll),
		i18n.Text(i18n.MsgBattleReportEventFilterKills),
	}
	sx, sy := ebiten.CursorPosition()
	for idx, rect := range report.EventFilters {
		if rect.Empty() {
			continue
		}
		fill, border := battleReportTabFill, battleReportTabBorder
		textClr := battleReportLabelClr
		if state.BattleReportEventFilter(idx) == active {
			fill, border, textClr = battleReportTabActive, battleReportButtonBrd, colorx.White
		} else if rect.Contains(sx, sy) {
			fill, border = battleReportHoverFill, battleReportHoverBrd
		}
		vector.FillRect(
			screen, float32(rect.X), float32(rect.Y), float32(rect.W), float32(rect.H), fill, false,
		)
		vector.StrokeRect(
			screen, float32(rect.X), float32(rect.Y), float32(rect.W), float32(rect.H),
			float32(max(1, scale)), border, false,
		)
		label := labels[idx]
		d.drawReportText(
			screen, label, rect,
			fitReportFontSize(label, rect.W-10*scale, 13*scale, bodyFont),
			bodyFont, textClr, reportAlignCenter,
		)
	}
}

// battleReportEventSegment 是详情行的一段文字，动作词可以单独着色。
type battleReportEventSegment struct {
	Text  string
	Color color.Color
}

// 动作占位符只在拼行时使用，不会出现在最终文本中。
const battleReportActionMarker = "\x00"

// 伤害数值占位符，用于把暴击伤害从整行里拆出来单独着色。
const battleReportDamageMarker = "\x01"

// 撞击关键词占位符：只把「撞击」与「承担反伤」染色，不再整行染色。
const battleReportRamMarker = "\x02"

// battleReportDamageColor 返回伤害数值的暴击配色，与浮动伤害数字保持一致。
func battleReportDamageColor(critical objBullet.CriticalType) color.Color {
	switch critical {
	case objBullet.CriticalTypeThreeTimes:
		return colorx.Yellow
	case objBullet.CriticalTypeTenTimes:
		return colorx.Red
	default:
		return battleReportValueClr
	}
}

// appendBattleReportMarkedSegments 把带「伤害 / 撞击」标记的文本拆成多段。
// 伤害标记用暴击色，撞击标记用撞击色，其余文字保持正文色。
func appendBattleReportMarkedSegments(
	segments []battleReportEventSegment, text string, baseColor, damageColor, ramColor color.Color,
) []battleReportEventSegment {
	mode := byte(0)
	var builder strings.Builder
	flush := func() {
		if builder.Len() == 0 {
			return
		}
		clr := baseColor
		switch mode {
		case 1:
			clr = damageColor
		case 2:
			clr = ramColor
		}
		segments = append(segments, battleReportEventSegment{Text: builder.String(), Color: clr})
		builder.Reset()
	}
	for idx := 0; idx < len(text); idx++ {
		switch text[idx] {
		case battleReportDamageMarker[0]:
			flush()
			if mode == 1 {
				mode = 0
			} else {
				mode = 1
			}
		case battleReportRamMarker[0]:
			flush()
			if mode == 2 {
				mode = 0
			} else {
				mode = 2
			}
		default:
			builder.WriteByte(text[idx])
		}
	}
	flush()
	return segments
}

// battleReportWeaponMarkedText 只在「撞击」武器文案两侧加撞击色标记，避免整行染色。
func battleReportWeaponMarkedText(entry state.BattleLogEntry) string {
	weapon := battleReportWeaponText(entry)
	if weapon != "" && entry.Hit.WeaponType == string(objBullet.TypeRam) {
		return battleReportRamMarker + weapon + battleReportRamMarker
	}
	return weapon
}

// battleReportRamImpact 判断条目是否是撞击命中或撞击击沉。
func battleReportRamImpact(entry state.BattleLogEntry) bool {
	if entry.Hit.WeaponType != string(objBullet.TypeRam) {
		return false
	}
	return entry.Action == state.BattleLogShipHit || entry.Action == state.BattleLogShipSunk
}

// battleReportEventRow 是详情页的一行：撞击的反伤会并进同一行，不再单独占一行。
type battleReportEventRow struct {
	entry      state.BattleLogEntry
	selfDamage float64
	hidden     bool
}

// battleReportLogRows 把同一拍、同一攻击者的「撞击命中/击沉 + 反作用自伤」两条日志并成一行。
// 日志顺序在命中场景是 hit→selfHit、击沉场景是 selfHit→sink，因此按 tick+actor 配对，
// 不依赖相邻顺序；配不上的自伤仍按原样单独成行。
func battleReportLogRows(log []state.BattleLogEntry) []battleReportEventRow {
	rows := make([]battleReportEventRow, len(log))
	key := func(entry state.BattleLogEntry) string {
		return strconv.FormatInt(entry.Tick, 10) + "|" + entry.ActorName
	}
	candidates := map[string][]int{}
	for idx, entry := range log {
		rows[idx].entry = entry
		if battleReportRamImpact(entry) {
			candidates[key(entry)] = append(candidates[key(entry)], idx)
		}
	}
	used := map[int]bool{}
	for idx, entry := range log {
		if entry.Action != state.BattleLogShipSelfHit {
			continue
		}
		list := candidates[key(entry)]
		for len(list) > 0 {
			partner := list[0]
			list = list[1:]
			if used[partner] {
				continue
			}
			used[partner] = true
			rows[partner].selfDamage = entry.Hit.Damage
			rows[idx].hidden = true
			break
		}
		candidates[key(entry)] = list
	}
	return rows
}

// battleReportVisibleRows 过滤掉已并入撞击行的自伤日志。
func battleReportVisibleRows(rows []battleReportEventRow) []battleReportEventRow {
	visible := make([]battleReportEventRow, 0, len(rows))
	for _, row := range rows {
		if !row.hidden {
			visible = append(visible, row)
		}
	}
	return visible
}

// battleReportEventSegments 把一条战况拆成「前缀 / 动作 / 后缀」，
// 击沉和击落动作单独用红色，其他部分保持正常文字颜色。
func battleReportEventSegments(entry state.BattleLogEntry) []battleReportEventSegment {
	return battleReportEventSegmentsWithSelf(entry, 0)
}

// battleReportEventSegmentsWithSelf 在撞击命中行末尾追加同一拍的反伤。
func battleReportEventSegmentsWithSelf(
	entry state.BattleLogEntry, selfDamage float64,
) []battleReportEventSegment {
	baseColor := color.Color(battleReportValueClr)
	actor := battleReportCombatantText(entry.ActorName, entry.ActorType, entry.ActorIsPlane)
	if entry.Action == state.BattleLogPlaneWithShip {
		return []battleReportEventSegment{{
			Text: i18n.Format(i18n.MsgBattleReportWithShipRow, map[string]any{
				"Time":  state.BattleReportDurationText(entry.Tick),
				"Actor": actor,
				"Count": groupThousands(int64(entry.Count)),
			}),
			Color: battleReportValueClr,
		}}
	}
	if entry.Action == state.BattleLogShipSelfHit {
		weapon := battleReportWeaponMarkedText(entry)
		damage := battleReportDamageMarker +
			battleReportDamageText(entry.Hit.Damage) + battleReportDamageMarker
		text := i18n.Format(i18n.MsgBattleReportSelfHitRow, map[string]any{
			"Time":   state.BattleReportDurationText(entry.Tick),
			"Actor":  actor,
			"Weapon": weapon,
			"Damage": damage,
		})
		return appendBattleReportMarkedSegments(
			nil, text, baseColor, battleReportDamageColor(entry.Hit.Critical), battleReportRamClr,
		)
	}

	target := battleReportCombatantText(entry.TargetName, entry.TargetType, entry.TargetIsPlane)
	if entry.TargetIsMissile {
		target = battleReportMissileText(entry.TargetName)
	}

	action := ""
	switch entry.Action {
	case state.BattleLogShipHit, state.BattleLogPlaneHit:
		action = i18n.Text(i18n.MsgBattleReportActionHit)
	case state.BattleLogShipSunk:
		if entry.ActorName == "" {
			action = i18n.Text(i18n.MsgBattleReportActionSunkUnknown)
		} else {
			action = i18n.Text(i18n.MsgBattleReportActionSunk)
		}
	case state.BattleLogPlaneShotDown, state.BattleLogMissileShotDown:
		action = i18n.Text(i18n.MsgBattleReportActionShotDown)
	case state.BattleLogPlaneLost:
		action = i18n.Text(i18n.MsgBattleReportActionLost)
	case state.BattleLogPlaneWithShip:
		action = i18n.Text(i18n.MsgBattleReportActionWithShip)
	}

	weapon := battleReportWeaponMarkedText(entry)
	weaponPhrase := ""
	if weapon != "" {
		weaponPhrase = i18n.Format(i18n.MsgBattleReportEventUseWeapon, map[string]any{"Weapon": weapon})
	}

	damagePhrase := ""
	if entry.Hit.WeaponType != "" {
		damagePhrase = i18n.Format(i18n.MsgBattleReportEventDamage, map[string]any{
			"Damage": battleReportDamageMarker +
				battleReportDamageText(entry.Hit.Damage) +
				battleReportDamageMarker,
		})
	}
	if entry.TotalDamage > entry.Hit.Damage+0.5 {
		damagePhrase += i18n.Format(i18n.MsgBattleReportEventTotalDamage, map[string]any{
			"Damage": battleReportDamageText(entry.TotalDamage),
		})
	}
	if selfDamage > 0 {
		damagePhrase += i18n.Format(i18n.MsgBattleReportRamRecoilFormat, map[string]any{
			"Label": battleReportRamMarker + i18n.Text(i18n.MsgBattleReportRamRecoilLabel) +
				battleReportRamMarker,
			"Damage": battleReportDamageMarker + battleReportDamageText(selfDamage) +
				battleReportDamageMarker,
		})
	}

	suffix := ""
	if entry.Count > 1 {
		suffix += i18n.Format(i18n.MsgBattleReportEventRepeat, map[string]any{
			"Count": groupThousands(int64(entry.Count)),
		})
	}
	if entry.Tonnage > 0 {
		suffix += i18n.Format(i18n.MsgBattleReportEventTonnage, map[string]any{
			"Tonnage": groupThousands(int64(math.Round(entry.Tonnage))),
		})
	}

	// 非战斗损失没有攻击者，行里只写损失的动作与机型；损失方由左侧的敌我标签标出。
	if entry.Action == state.BattleLogPlaneLost {
		text := i18n.Format(i18n.MsgBattleReportEventLossRow, map[string]any{
			"Time":   state.BattleReportDurationText(entry.Tick),
			"Action": action,
			"Target": target,
			"Suffix": suffix,
		})
		return []battleReportEventSegment{{Text: text, Color: battleReportValueClr}}
	}

	row := i18n.Format(i18n.MsgBattleReportEventRow, map[string]any{
		"Time":   state.BattleReportDurationText(entry.Tick),
		"Actor":  actor,
		"Weapon": weaponPhrase,
		"Action": battleReportActionMarker,
		"Target": target,
		"Damage": damagePhrase,
		"Suffix": suffix,
	})
	damageColor := battleReportDamageColor(entry.Hit.Critical)
	prefix, rest, ok := strings.Cut(row, battleReportActionMarker)
	if !ok || action == "" {
		row = strings.ReplaceAll(row, battleReportActionMarker, action)
		return appendBattleReportMarkedSegments(nil, row, baseColor, damageColor, battleReportRamClr)
	}

	actionColor := baseColor
	if (entry.Action == state.BattleLogShipSunk && entry.ActorName != "") ||
		entry.Action == state.BattleLogPlaneShotDown ||
		entry.Action == state.BattleLogMissileShotDown {
		actionColor = battleReportKillClr
	}
	segments := make([]battleReportEventSegment, 0, 7)
	segments = appendBattleReportMarkedSegments(segments, prefix, baseColor, damageColor, battleReportRamClr)
	segments = append(segments, battleReportEventSegment{Text: action, Color: actionColor})
	segments = appendBattleReportMarkedSegments(segments, rest, baseColor, damageColor, battleReportRamClr)
	return segments
}

// battleReportSidePlayer 返回一行战况用来标敌我的阵营：普通记录看攻击者，
// 非战斗损失没有攻击者，按损失方标记。
func battleReportSidePlayer(entry state.BattleLogEntry) faction.Player {
	if entry.Action == state.BattleLogPlaneLost {
		return entry.TargetPlayer
	}
	return entry.ActorPlayer
}

// battleReportSideText 把参战方换算成「我方 / 敌方」文案；未知方返回空串。
func battleReportSideText(player, ownPlayer faction.Player) string {
	switch {
	case player == "":
		return ""
	case player == ownPlayer:
		return i18n.Text(i18n.MsgBattleReportPlayer)
	default:
		return i18n.Text(i18n.MsgBattleReportEnemy)
	}
}

// battleReportSegmentsText 拼接一行的完整文本，用于字号适配。
func battleReportSegmentsText(segments []battleReportEventSegment) string {
	var builder strings.Builder
	for _, segment := range segments {
		builder.WriteString(segment.Text)
	}
	return builder.String()
}

// drawBattleReportEventSegments 按段绘制详情行，保持同一字号与基线。
func (d *Drawer) drawBattleReportEventSegments(
	screen *ebiten.Image,
	segments []battleReportEventSegment,
	rect state.BattleReportRect,
	fontSize float64,
	bodyFont *text.GoTextFaceSource,
) {
	fullText := battleReportSegmentsText(segments)
	if fullText == "" || rect.Empty() || fontSize <= 0 {
		return
	}
	measuredFont := font.ForText(fullText, bodyFont)
	_, height := text.Measure(fullText, &text.GoTextFace{Source: measuredFont, Size: fontSize}, 0)
	x := rect.X
	y := rect.Y + (rect.H-height)/2
	for _, segment := range segments {
		if segment.Text == "" {
			continue
		}
		d.drawText(screen, segment.Text, x, y, fontSize, measuredFont, segment.Color)
		x += layoutUtils.CalcTextWidth(segment.Text, fontSize, measuredFont)
	}
}

// battleReportMissileText 生成被拦截导弹的显示名，例如「鹰击-18A 导弹」。
func battleReportMissileText(name string) string {
	display := objBullet.DisplayName(name)
	if display == "" {
		display = name
	}
	return display + " " + strings.TrimSpace(i18n.Text(i18n.MsgBattleReportWeaponMissile))
}

// battleReportCombatantText 生成「驱逐舰 雪风 / 战斗机 FM-2」这样的类型 + 名称。
func battleReportCombatantText(name, kind string, isPlane bool) string {
	if name == "" {
		return i18n.Text(i18n.MsgBattleReportNoData)
	}
	displayName := name
	typeName := ""
	if isPlane {
		displayName = objUnit.GetPlaneTitle(name)
		if kind == "" {
			if plane := objUnit.PlaneMap[name]; plane != nil {
				kind = string(plane.Type)
			}
		}
		if kind != "" {
			typeName = objUnit.PlaneType(kind).ToDisplay()
		}
	} else {
		displayName = objUnit.GetShipDisplayName(name)
		if kind == "" {
			if ship := objUnit.ShipMap[name]; ship != nil {
				kind = string(ship.Type)
			}
		}
		if kind != "" {
			typeName = objUnit.ShipType(kind).ToDisplay()
		}
	}
	if typeName == "" {
		return displayName
	}
	return typeName + " " + displayName
}

// battleReportDamageText 小伤害保留一位小数，避免 0.11 被显示成 0。
func battleReportDamageText(value float64) string {
	if value > 0 && value < 10 && value != math.Trunc(value) {
		precision := 1
		if value < 1 {
			precision = 2
		}
		return strconv.FormatFloat(value, 'f', precision, 64)
	}
	return groupThousands(int64(math.Round(value)))
}

// battleReportCaliberText 优先使用配置里的精确口径（例如 7.62），旧数据回退整数。
func battleReportCaliberText(entry state.BattleLogEntry) string {
	if entry.Hit.Caliber != "" {
		return entry.Hit.Caliber
	}
	if entry.Hit.Diameter > 0 {
		return strconv.Itoa(entry.Hit.Diameter)
	}
	return ""
}

// battleReportDepthChargeWeapon 按发射器名区分普通深弹与刺猬弹。
// 65 式反潜火箭按 rocket 类型结算，由 battleReportWeaponText 的火箭分支单独处理。
func battleReportDepthChargeWeapon(weaponName string) i18n.MessageID {
	switch {
	case strings.Contains(weaponName, "Hedgehog"), strings.Contains(weaponName, "Mk10"):
		return i18n.MsgBattleReportWeaponHedgehog
	default:
		return i18n.MsgBattleReportWeaponDepthCharge
	}
}

// battleReportWeaponText 根据弹药类型和发射平台生成「203mm 舰炮 / 533mm 鱼雷」等武器描述。
func battleReportWeaponText(entry state.BattleLogEntry) string {
	if entry.Hit.WeaponType == "" {
		return ""
	}
	weaponType := entry.Hit.WeaponType
	caliber := battleReportCaliberText(entry)
	switch weaponType {
	case string(objBullet.TypeShell):
		// 小黄鸭的超电磁炮虽然走 shell 伤害管线，但 1024mm 只是弹丸口径，不是炮种名。
		if entry.Hit.WeaponName == "RailGun" {
			return i18n.Text(i18n.MsgBattleReportWeaponRailGun)
		}
		switch {
		case entry.ActorIsPlane:
			if caliber != "" {
				msgID := i18n.MsgBattleReportWeaponAircraftGun
				if entry.Hit.Diameter < 20 {
					msgID = i18n.MsgBattleReportWeaponAircraftMG
				}
				return i18n.Format(msgID, map[string]any{
					"Diameter": caliber,
				})
			}
		case entry.TargetIsPlane, entry.TargetIsMissile:
			if caliber != "" {
				return i18n.Format(i18n.MsgBattleReportWeaponAAGun, map[string]any{
					"Diameter": caliber,
				})
			}
		default:
			if caliber != "" {
				return i18n.Format(i18n.MsgBattleReportWeaponShell, map[string]any{
					"Diameter": caliber,
				})
			}
		}
	case string(objBullet.TypeTorpedo):
		if caliber != "" {
			return i18n.Format(i18n.MsgBattleReportWeaponTorpedo, map[string]any{
				"Diameter": caliber,
			})
		}
	case string(objBullet.TypeBomb):
		// Fritz X 是制导武器，按重量显示成「1400kg 炸弹」会丢失型号；战报直接写型号名。
		// PC1400X 兼容重放旧战报里的历史挂架名。
		if strings.Contains(entry.Hit.WeaponName, "FritzX") ||
			strings.Contains(entry.Hit.WeaponName, "PC1400X") {
			return i18n.Text(i18n.MsgBattleReportWeaponFritzX)
		}
		if entry.Hit.Weight > 0 {
			return i18n.Format(i18n.MsgBattleReportWeaponBomb, map[string]any{
				"Weight": entry.Hit.Weight,
			})
		}
		return i18n.Text(i18n.MsgBattleReportWeaponBombGeneric)
	case string(objBullet.TypeRocket):
		// 火箭深弹也是 rocket 类型，靠发射器的反潜标记与普通火箭区分
		if objUnit.IsASWRocketLauncher(entry.Hit.WeaponName) {
			return i18n.Text(i18n.MsgBattleReportWeaponASWRocket)
		}
		return i18n.Text(i18n.MsgBattleReportWeaponRocket)
	case string(objBullet.TypeMissile):
		display := objBullet.DisplayName(entry.Hit.AmmoName)
		if source := objBullet.DisplayName(entry.Hit.SourceAmmoName); source != "" && display != "" {
			return i18n.Format(i18n.MsgBattleReportWeaponMIRVWarhead, map[string]any{
				"Missile": source,
				"Warhead": display,
			})
		}
		if display != "" {
			return display + " " + strings.TrimSpace(i18n.Text(i18n.MsgBattleReportWeaponMissile))
		}
		return i18n.Text(i18n.MsgBattleReportWeaponMissile)
	case string(objBullet.TypeRam):
		return i18n.Text(i18n.MsgBattleReportWeaponRam)
	case string(objBullet.TypeDepthCharge):
		return i18n.Text(battleReportDepthChargeWeapon(entry.Hit.WeaponName))
	case string(objBullet.TypeLaser):
		return i18n.Text(i18n.MsgBattleReportWeaponLaser)
	}
	return i18n.Text(i18n.MsgBattleReportWeaponUnknown)
}
