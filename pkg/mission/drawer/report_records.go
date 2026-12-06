package drawer

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/narasux/jutland/pkg/i18n"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/ebutil"
)

// battleRecordRow 是「之最」页的一行：指标、保持者、主值和右侧说明。
// holderIsPanelSide 表示纪录保持者属于本栏阵营；「最大战果」的保持者是被击沉敌舰。
type battleRecordRow struct {
	label             string
	record            state.BattleRecordUnit
	value             string
	note              string
	holderIsPanelSide bool
}

// buildBattleRecordRows 把一侧的六条纪录整理成绘制行。
func buildBattleRecordRows(side state.BattleSideStats) []battleRecordRow {
	records := side.Records
	rows := []battleRecordRow{
		{
			label:             i18n.Text(i18n.MsgBattleReportRecordBestSink),
			record:            records.BestSink,
			holderIsPanelSide: true,
		},
		{
			label:             i18n.Text(i18n.MsgBattleReportRecordBestDown),
			record:            records.BestShootDown,
			holderIsPanelSide: true,
		},
		{
			label:             i18n.Text(i18n.MsgBattleReportRecordTopDamage),
			record:            records.TopDamage,
			holderIsPanelSide: true,
		},
		{
			label:             i18n.Text(i18n.MsgBattleReportRecordTopTaken),
			record:            records.TopTaken,
			holderIsPanelSide: true,
		},
		{
			label:             i18n.Text(i18n.MsgBattleReportRecordTopHit),
			record:            records.TopHit,
			holderIsPanelSide: true,
		},
		{
			label:             i18n.Text(i18n.MsgBattleReportRecordBiggestKill),
			record:            records.BiggestKill,
			holderIsPanelSide: false,
		},
	}

	rows[0].value = battleRecordSinkValue(records.BestSink)
	rows[0].note = battleRecordSinkNote(records.BestSink)
	rows[1].value = battleRecordDownValue(records.BestShootDown)
	rows[1].note = battleRecordDownNote(records.BestShootDown)
	rows[2].value = battleRecordDamageValue(records.TopDamage)
	if side.DamageDealt > 0 && records.TopDamage.Value > 0 {
		rows[2].note = i18n.Format(i18n.MsgBattleReportRecordShare, map[string]any{
			"Share": int(math.Round(records.TopDamage.Value / side.DamageDealt * 100)),
		})
	}
	rows[3].value = battleRecordDamageValue(records.TopTaken)
	if records.TopTaken.Name != "" {
		key := i18n.MsgBattleReportRecordAfloat
		if !records.TopTaken.Alive {
			key = i18n.MsgBattleReportRecordSunk
		}
		rows[3].note = i18n.Text(key)
	}
	rows[4].value = battleRecordDamageValue(records.TopHit)
	rows[4].note = battleRecordHitNote(records.TopHit)
	rows[5].value = battleRecordBiggestKillValue(records.BiggestKill)
	rows[5].note = battleRecordKillerNote(records.BiggestKill)
	return rows
}

// battleRecordEmpty 判断一条纪录是否还没有数据。
func battleRecordEmpty(record state.BattleRecordUnit) bool {
	return record.Name == ""
}

// battleRecordNoData 返回统一的空值文案。
func battleRecordNoData() string {
	return i18n.Text(i18n.MsgBattleReportNoData)
}

// battleRecordHolderLabel 返回纪录保持者的显示名；舰名重复时追加 UID 序号。
func battleRecordHolderLabel(stats state.BattleSideStats, record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return battleRecordNoData()
	}
	if record.IsPlane {
		return objUnit.GetPlaneDisplayName(record.Name)
	}
	name := objUnit.GetShipDisplayName(record.Name)
	total := stats.ShipsInitialByClass[record.Name] + stats.ShipsBuiltByClass[record.Name]
	if total <= 1 {
		return name
	}
	ordinal := battleRecordShipOrdinal(record.UID)
	if ordinal <= 0 {
		return name
	}
	return fmt.Sprintf("%s #%d", name, ordinal)
}

// battleRecordShipOrdinal 从 HA/DD-2 这类 UID 里取战斗序号。
func battleRecordShipOrdinal(uid string) int {
	idx := strings.LastIndex(uid, "-")
	if idx < 0 || idx == len(uid)-1 {
		return 0
	}
	ordinal, err := strconv.Atoi(uid[idx+1:])
	if err != nil {
		return 0
	}
	return ordinal
}

// battleRecordSinkValue 返回击沉纪录的主值：击沉艘数。
func battleRecordSinkValue(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return battleRecordNoData()
	}
	return i18n.Format(i18n.MsgBattleReportRecordSinkValue, map[string]any{
		"Count": record.Count,
	})
}

// battleRecordSinkNote 返回击沉纪录的说明：累计吨位。
func battleRecordSinkNote(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) || record.Tonnage <= 0 {
		return ""
	}
	return i18n.Format(i18n.MsgBattleReportRecordTonnage, map[string]any{
		"Tonnage": groupThousands(int64(math.Round(record.Tonnage))),
	})
}

// battleRecordDownNote 返回击落纪录的来源：舰艇防空还是飞机空战。
func battleRecordDownNote(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return ""
	}
	if record.IsPlane {
		return i18n.Text(i18n.MsgBattleReportRecordAirCombat)
	}
	return i18n.Text(i18n.MsgBattleReportRecordAntiAir)
}

// battleRecordDownValue 返回击落纪录的主值。
func battleRecordDownValue(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return battleRecordNoData()
	}
	return i18n.Format(i18n.MsgBattleReportRecordDownValue, map[string]any{
		"Count": record.Count,
	})
}

// battleRecordDamageValue 返回伤害类纪录的主值。
func battleRecordDamageValue(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return battleRecordNoData()
	}
	return battleReportDamageText(record.Value)
}

// battleRecordBiggestKillValue 返回最大战果的主值：被击沉舰艇吨位。
func battleRecordBiggestKillValue(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return battleRecordNoData()
	}
	return fmt.Sprintf("%s t", groupThousands(int64(math.Round(record.Tonnage))))
}

// battleRecordHitNote 返回最高单发的紧凑说明：武器类型 + 暴击。
// 右侧说明列很窄，只保留「鱼雷 / 舰炮 / 炸弹」这类短词，不带口径。
func battleRecordHitNote(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) {
		return ""
	}
	entry := state.BattleLogEntry{
		Hit:           record.Hit,
		ActorIsPlane:  record.IsPlane,
		TargetIsPlane: record.TargetIsPlane,
	}
	parts := make([]string, 0, 2)
	if weapon := battleRecordShortWeapon(battleReportWeaponText(entry)); weapon != "" {
		parts = append(parts, weapon)
	}
	if critical := battleRecordCriticalText(record.Hit.Critical); critical != "" {
		parts = append(parts, critical)
	}
	return strings.Join(parts, " · ")
}

// battleRecordShortWeapon 去掉「610mm 鱼雷」这类前缀，只保留武器类型；
// 非数字前缀（Fritz X、黄铜骑士 导弹）保持原样，避免把型号截断。
func battleRecordShortWeapon(weapon string) string {
	fields := strings.SplitN(weapon, " ", 2)
	if len(fields) != 2 {
		return weapon
	}
	if !strings.ContainsAny(fields[0], "0123456789") {
		return weapon
	}
	return fields[1]
}

// battleRecordKillerNote 返回最大战果的击沉者说明；只显示舰名 / 机型，不带舰种前缀。
func battleRecordKillerNote(record state.BattleRecordUnit) string {
	if battleRecordEmpty(record) || record.Killer.Name == "" {
		return ""
	}
	name := objUnit.GetShipDisplayName(record.Killer.Name)
	if record.Killer.IsPlane {
		name = objUnit.GetPlaneDisplayName(record.Killer.Name)
	}
	return i18n.Format(i18n.MsgBattleReportRecordKilledBy, map[string]any{
		"Actor": name,
	})
}

// battleRecordCriticalText 把暴击类型转成「暴击 ×3 / ×10」。
func battleRecordCriticalText(critical objBullet.CriticalType) string {
	times := 0
	switch critical {
	case objBullet.CriticalTypeThreeTimes:
		times = 3
	case objBullet.CriticalTypeTenTimes:
		times = 10
	}
	if times == 0 {
		return ""
	}
	return i18n.Format(i18n.MsgBattleReportRecordCritical, map[string]any{"Times": times})
}

// drawBattleReportRecords 绘制双方「之最」页。
func (d *Drawer) drawBattleReportRecords(
	screen *ebiten.Image,
	report state.BattleReportLayout,
	own, enemy state.BattleSideStats,
	live bool,
	scale float64,
	bodyFont, monoFont *text.GoTextFaceSource,
) {
	d.drawBattleRecordPanel(
		screen, report.RecordSides[0],
		i18n.Format(i18n.MsgBattleReportRecordTitle, map[string]any{
			"Side": i18n.Text(i18n.MsgBattleReportPlayer),
		}),
		buildBattleRecordRows(own), own, enemy, true, false,
		scale, bodyFont, monoFont,
	)
	d.drawBattleRecordPanel(
		screen, report.RecordSides[1],
		i18n.Format(i18n.MsgBattleReportRecordTitle, map[string]any{
			"Side": i18n.Text(i18n.MsgBattleReportEnemy),
		}),
		buildBattleRecordRows(enemy), enemy, own, false, live,
		scale, bodyFont, monoFont,
	)
	note := i18n.Text(i18n.MsgBattleReportRecordFootnote)
	d.drawReportText(
		screen, note, report.Note,
		fitReportFontSize(note, report.Note.W, 15*scale, bodyFont),
		bodyFont, battleReportSubtitleClr, reportAlignLeft,
	)
}

// drawBattleRecordPanel 绘制单侧纪录栏。
func (d *Drawer) drawBattleRecordPanel(
	screen *ebiten.Image,
	rect state.BattleReportRect,
	title string,
	rows []battleRecordRow,
	stats, opponent state.BattleSideStats,
	ownSide, hidden bool,
	scale float64,
	bodyFont, monoFont *text.GoTextFaceSource,
) {
	vector.FillRect(
		screen, float32(rect.X), float32(rect.Y), float32(rect.W), float32(rect.H),
		battleReportCardFill, false,
	)
	vector.StrokeRect(
		screen, float32(rect.X), float32(rect.Y), float32(rect.W), float32(rect.H),
		float32(max(1, scale)), battleReportCardBorder, false,
	)

	pad := 18 * scale
	contentX := rect.X + pad
	innerW := rect.W - 2*pad
	titleRect := state.BattleReportRect{
		X: contentX, Y: rect.Y + 10*scale, W: innerW, H: 30 * scale,
	}
	d.drawReportText(
		screen, title, titleRect,
		fitReportFontSize(title, innerW, 22*scale, bodyFont),
		bodyFont, battleReportTitleClr, reportAlignLeft,
	)
	if hidden {
		d.drawBattleReportHiddenMessage(
			screen,
			state.BattleReportRect{
				X: contentX, Y: rect.Y + 60*scale, W: innerW, H: rect.H - 80*scale,
			},
			scale, bodyFont,
		)
		return
	}

	rowH := 52 * scale
	rowsY := rect.Y + 54*scale
	labelW := innerW * 0.21
	nameW := innerW * 0.29
	valueW := innerW * 0.24
	noteW := innerW - labelW - nameW - valueW
	for idx, row := range rows {
		y := rowsY + float64(idx)*rowH
		d.drawReportText(
			screen, row.label,
			state.BattleReportRect{X: contentX, Y: y, W: labelW, H: rowH},
			fitReportFontSize(row.label, labelW-6*scale, 16*scale, bodyFont),
			bodyFont, battleReportLabelClr, reportAlignLeft,
		)

		nameX := contentX + labelW
		nameRectW := nameW
		holderOwn := ownSide == row.holderIsPanelSide
		if !battleRecordEmpty(row.record) {
			switch {
			case row.record.IsPlane:
				tagH := 16 * scale
				tagColor := battleReportLostClr
				if holderOwn {
					tagColor = battleReportOwnClr
				}
				leading := d.drawBattleReportTypeTag(
					screen, battleReportPlaneTypeAbbr(row.record.Name),
					nameX, y+(rowH-tagH)/2, tagH, scale,
					tagColor, monoFont,
				)
				nameX += leading
				nameRectW -= leading
			default:
				icon := battleReportShipIcon(row.record.Name, holderOwn)
				iconSize := 18 * scale
				opts := d.genDefaultDrawImageOptions()
				ebutil.SetOptsCenterRotation(opts, icon, 90)
				opts.GeoM.Scale(
					iconSize/float64(icon.Bounds().Dx()),
					iconSize/float64(icon.Bounds().Dy()),
				)
				opts.GeoM.Translate(nameX, y+(rowH-iconSize)/2)
				screen.DrawImage(icon, opts)
				nameX += iconSize + 7*scale
				nameRectW -= iconSize + 7*scale
			}
		}
		holderStats := stats
		if !row.holderIsPanelSide {
			holderStats = opponent
		}
		label := battleRecordHolderLabel(holderStats, row.record)
		d.drawReportText(
			screen, label,
			state.BattleReportRect{X: nameX, Y: y, W: max(0, nameRectW), H: rowH},
			fitReportFontSize(label, nameRectW-6*scale, 17*scale, bodyFont),
			bodyFont, battleReportValueClr, reportAlignLeft,
		)

		// 四列统一左对齐，数值不要单独右对齐，否则会和右侧说明贴在一起。
		valueRect := state.BattleReportRect{
			X: contentX + labelW + nameW + 6*scale, Y: y, W: max(0, valueW-6*scale), H: rowH,
		}
		d.drawReportText(
			screen, row.value, valueRect,
			fitReportFontSize(row.value, valueW-12*scale, 19*scale, monoFont),
			monoFont, battleReportTitleClr, reportAlignLeft,
		)
		if row.note != "" {
			noteRect := state.BattleReportRect{
				X: contentX + labelW + nameW + valueW + 6*scale,
				Y: y, W: max(0, noteW-6*scale), H: rowH,
			}
			d.drawReportText(
				screen, row.note, noteRect,
				fitReportFontSize(row.note, noteW-6*scale, 13*scale, bodyFont),
				bodyFont, battleReportSubtitleClr, reportAlignLeft,
			)
		}
		if idx < len(rows)-1 {
			separatorY := y + rowH
			vector.StrokeLine(
				screen,
				float32(contentX), float32(separatorY),
				float32(contentX+innerW), float32(separatorY),
				float32(max(1, scale)), battleReportDividerClr, false,
			)
		}
	}
}
