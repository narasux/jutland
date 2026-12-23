package macro

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/sim"
	"github.com/narasux/jutland/pkg/mission/state"
)

const (
	// battleReportEventLimit 是 HTML 战况记录保留的最近条数，完整记录另写 jsonl。
	battleReportEventLimit = 400
	// battleReportKillLimit 是 HTML 关键战果保留的最近条数。
	battleReportKillLimit = 500
)

// buildBattleReport 把任务结算数据整理成 HTML / JSON 可直接渲染的战报。
// 返回值第二项是完整战况，供 WriteReport 写成 battle-log.jsonl。
func buildBattleReport(
	ms *state.MissionState, side string, status state.MissionStatus, ticks int64,
) (*sim.BattleReport, []sim.BattleReportEvent) {
	if ms == nil {
		return nil, nil
	}
	ownPlayer, enemyPlayer := statePlayers(ms)
	own, enemy := ms.Stats.Side(ownPlayer), ms.Stats.Side(enemyPlayer)
	report := &sim.BattleReport{
		Side:      side,
		Status:    string(status),
		EndReason: string(ms.Stats.EndReason),
		Ticks:     ticks,
	}
	report.Cards = []sim.BattleReportCard{
		{
			Label: "建造舰船",
			Value: formatThousands(int64(own.ShipsBuilt)),
			Sub:   fmt.Sprintf("初始 %s 艘", formatThousands(int64(own.ShipsInitial))),
		},
		{
			Label: "舰艇损失",
			Value: formatThousands(int64(own.ShipsLost)),
			Sub:   fmt.Sprintf("%s 吨", formatThousands(int64(math.Round(own.SunkTonnage)))),
		},
		{
			Label: "敌方被击沉",
			Value: formatThousands(int64(enemy.ShipsLost)),
			Sub:   fmt.Sprintf("%s 吨", formatThousands(int64(math.Round(enemy.SunkTonnage)))),
		},
		{
			Label: "飞机损失",
			Value: formatThousands(int64(own.PlanesLost)),
			Sub:   fmt.Sprintf("敌方 %s 架", formatThousands(int64(enemy.PlanesLost))),
		},
	}
	report.Own = battleReportSide("我方", ms, own, true)
	report.Enemy = battleReportSide("敌方", ms, enemy, false)
	report.OwnShipRows = battleShipRows(own)
	report.EnemyShipRows = battleShipRows(enemy)
	report.OwnPlaneRows = battlePlaneRows(own)
	report.EnemyPlaneRows = battlePlaneRows(enemy)
	report.OwnRecords = battleRecordRows(own, enemy)
	report.EnemyRecords = battleRecordRows(enemy, own)

	fullLog := make([]sim.BattleReportEvent, 0, len(ms.Stats.BattleLog))
	kills := make([]sim.BattleReportEvent, 0, 64)
	for _, entry := range ms.Stats.BattleLog {
		event := battleReportEvent(entry, ownPlayer)
		fullLog = append(fullLog, event)
		if event.Kill {
			kills = append(kills, event)
		}
	}
	report.EventsTotal = len(fullLog)
	report.KillsTotal = len(kills)
	report.Events, report.EventsOmitted = latestEvents(fullLog, battleReportEventLimit)
	report.Kills, report.KillsOmitted = latestEvents(kills, battleReportKillLimit)
	report.Trend = battleTrend(ms, ownPlayer, enemyPlayer)

	if ratio, ok := ms.Stats.ExchangeRatio(ownPlayer, enemyPlayer); ok {
		if math.IsInf(ratio, 1) {
			report.Exchange = "∞"
		} else {
			report.Exchange = fmt.Sprintf("%.2fx", ratio)
		}
	} else {
		report.Exchange = "—"
	}
	if rate, ok := own.SurvivalRate(); ok {
		report.Survival = fmt.Sprintf("%.1f%%", rate*100)
	} else {
		report.Survival = "—"
	}
	return report, fullLog
}

func statePlayers(ms *state.MissionState) (own, enemy faction.Player) {
	own, enemy = ms.Player.CurPlayer, ms.Player.CurEnemy
	if own == "" {
		own = faction.HumanAlpha
	}
	if enemy == "" {
		enemy = faction.ComputerAlpha
	}
	return own, enemy
}

func battleReportSide(
	label string, ms *state.MissionState, side state.BattleSideStats, ownSide bool,
) sim.BattleReportSide {
	funds := "无数据"
	if ownSide {
		end := ms.Stats.FundsStart + ms.Stats.FundsEarned - ms.Stats.FundsSpent
		funds = fmt.Sprintf(
			"%s → %s (+%s / -%s)",
			formatThousands(ms.Stats.FundsStart),
			formatThousands(end),
			formatThousands(ms.Stats.FundsEarned),
			formatThousands(ms.Stats.FundsSpent),
		)
	}
	return sim.BattleReportSide{
		Label: label,
		ShipsLine: fmt.Sprintf(
			"%s / %s / %s / %s",
			formatThousands(int64(side.ShipsInitial)),
			formatThousands(int64(side.ShipsBuilt)),
			formatThousands(int64(side.ShipsLost)),
			formatThousands(int64(side.RemainingShips())),
		),
		PlanesLine: fmt.Sprintf(
			"%s / %s / %s / %s",
			formatThousands(int64(side.PlanesInitial)),
			formatThousands(int64(side.PlanesBuilt)),
			formatThousands(int64(side.PlanesLost)),
			formatThousands(int64(side.RemainingPlanes())),
		),
		PlanesWithShip: formatThousands(int64(side.PlanesLostWithShip)),
		InitialTonnage: formatThousands(int64(math.Round(side.InitialTonnage))),
		SunkTonnage:    formatThousands(int64(math.Round(side.SunkTonnage))),
		ActiveTonnage:  formatThousands(int64(math.Round(side.SurvivingTonnage()))),
		DamageDealt:    formatThousands(int64(math.Round(side.DamageDealt))),
		Funds:          funds,
	}
}

func battleTrend(
	ms *state.MissionState, ownPlayer, enemyPlayer faction.Player,
) []sim.BattleReportTrendPoint {
	points := make([]sim.BattleReportTrendPoint, 0, len(ms.Stats.Timeline))
	for _, sample := range ms.Stats.Timeline {
		own := sample.TimelineSide(ownPlayer)
		enemy := sample.TimelineSide(enemyPlayer)
		points = append(points, sim.BattleReportTrendPoint{
			Minute:          int(sample.Tick / 60),
			OwnShips:        own.ShipsRemaining,
			EnemyShips:      enemy.ShipsRemaining,
			OwnPlanes:       own.PlanesRemaining,
			EnemyPlanes:     enemy.PlanesRemaining,
			OwnBuilt:        own.ShipsBuilt,
			OwnLost:         own.ShipsLost,
			EnemyBuilt:      enemy.ShipsBuilt,
			EnemyLost:       enemy.ShipsLost,
			OwnPlaneBuilt:   own.PlanesBuilt,
			OwnPlaneLost:    own.PlanesLost,
			EnemyPlaneBuilt: enemy.PlanesBuilt,
			EnemyPlaneLost:  enemy.PlanesLost,
		})
	}
	return points
}

func battleShipRows(side state.BattleSideStats) []sim.BattleReportDetailRow {
	rows := detailRows(side.ShipsInitialByClass, side.ShipsBuiltByClass, side.ShipsLostByClass)
	sort.Slice(rows, func(i, j int) bool {
		left, right := shipTonnage(rows[i].Name), shipTonnage(rows[j].Name)
		if left != right {
			return left > right
		}
		leftTotal := rows[i].Initial + rows[i].Built + rows[i].Lost
		rightTotal := rows[j].Initial + rows[j].Built + rows[j].Lost
		if leftTotal != rightTotal {
			return leftTotal > rightTotal
		}
		return rows[i].Name < rows[j].Name
	})
	for idx := range rows {
		rows[idx].Name = objUnit.GetShipDisplayName(rows[idx].Name)
	}
	return rows
}

func battlePlaneRows(side state.BattleSideStats) []sim.BattleReportDetailRow {
	rows := detailRows(side.PlanesInitialByType, side.PlanesBuiltByType, side.PlanesLostByType)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Lost != rows[j].Lost {
			return rows[i].Lost > rows[j].Lost
		}
		leftTotal := rows[i].Initial + rows[i].Built + rows[i].Lost
		rightTotal := rows[j].Initial + rows[j].Built + rows[j].Lost
		if leftTotal != rightTotal {
			return leftTotal > rightTotal
		}
		return rows[i].Name < rows[j].Name
	})
	for idx := range rows {
		rows[idx].Name = objUnit.GetPlaneDisplayName(rows[idx].Name)
	}
	return rows
}

func detailRows(initial, built, lost map[string]int) []sim.BattleReportDetailRow {
	byName := map[string]*sim.BattleReportDetailRow{}
	ensure := func(name string) *sim.BattleReportDetailRow {
		row := byName[name]
		if row == nil {
			row = &sim.BattleReportDetailRow{Name: name}
			byName[name] = row
		}
		return row
	}
	for name, count := range initial {
		ensure(name).Initial += count
	}
	for name, count := range built {
		ensure(name).Built += count
	}
	for name, count := range lost {
		ensure(name).Lost += count
	}
	rows := make([]sim.BattleReportDetailRow, 0, len(byName))
	for _, row := range byName {
		row.Remaining = max(0, row.Initial+row.Built-row.Lost)
		if row.Initial+row.Built+row.Lost+row.Remaining == 0 {
			continue
		}
		rows = append(rows, *row)
	}
	return rows
}

func shipTonnage(name string) float64 {
	if ship, ok := objUnit.ShipMap[name]; ok {
		return ship.Tonnage
	}
	return 0
}

// latestEvents 返回最新在前的战况切片，并给出因上限被省略的旧记录数。
func latestEvents(events []sim.BattleReportEvent, limit int) ([]sim.BattleReportEvent, int) {
	if len(events) == 0 || limit <= 0 {
		return nil, len(events)
	}
	start := max(0, len(events)-limit)
	out := make([]sim.BattleReportEvent, 0, len(events)-start)
	for idx := len(events) - 1; idx >= start; idx-- {
		out = append(out, events[idx])
	}
	return out, start
}

func battleReportEvent(entry state.BattleLogEntry, own faction.Player) sim.BattleReportEvent {
	actor := battleCombatantText(entry.ActorName, entry.ActorType, entry.ActorIsPlane)
	target := battleCombatantText(entry.TargetName, entry.TargetType, entry.TargetIsPlane)
	if entry.TargetIsMissile {
		target = battleMissileText(entry.TargetName)
	}
	event := sim.BattleReportEvent{
		Tick:        entry.Tick,
		Time:        state.BattleReportDurationText(entry.Tick),
		Actor:       actor,
		ActorSide:   battleSideLabel(entry.ActorPlayer, own),
		Weapon:      battleWeaponText(entry),
		Action:      battleActionText(entry),
		Target:      target,
		TargetSide:  battleSideLabel(entry.TargetPlayer, own),
		Damage:      entry.Hit.Damage,
		TotalDamage: entry.TotalDamage,
		Count:       entry.Count,
		Tonnage:     entry.Tonnage,
		Kill:        entry.IsKill(),
	}
	sidePlayer := entry.ActorPlayer
	if entry.Action == state.BattleLogPlaneLost || entry.ActorName == "" {
		sidePlayer = entry.TargetPlayer
	}
	event.Side, event.SideClass = battleSideText(sidePlayer, own)
	event.Summary = battleEventSummary(entry, event)
	return event
}

// battleEventSummary 生成与游戏内战报一致的可读文案；时间由表格单独展示。
func battleEventSummary(entry state.BattleLogEntry, event sim.BattleReportEvent) string {
	if entry.Action == state.BattleLogPlaneWithShip {
		return fmt.Sprintf(
			"%s 随舰损失飞机 %s 架",
			event.Actor,
			formatThousands(int64(entry.Count)),
		)
	}
	if entry.Action == state.BattleLogShipSelfHit {
		return fmt.Sprintf(
			"%s %s 反作用自伤 %s",
			event.Actor,
			event.Weapon,
			battleDamageText(entry.Hit.Damage),
		)
	}
	parts := make([]string, 0, 4)
	if event.Actor != "" {
		parts = append(parts, event.Actor)
	} else if event.Side != "" {
		parts = append(parts, event.Side)
	}
	if event.Weapon != "" {
		parts = append(parts, event.Weapon)
	}
	parts = append(parts, event.Action)
	if event.Target != "" {
		parts = append(parts, event.Target)
	}
	text := strings.Join(parts, " ")

	if entry.Hit.WeaponType != "" || entry.Hit.Damage > 0 {
		text += "，造成 " + battleDamageText(entry.Hit.Damage) + " 伤害"
	}
	if entry.TotalDamage > entry.Hit.Damage+0.5 {
		text += "（累计 " + battleDamageText(entry.TotalDamage) + "）"
	}
	if entry.Count > 1 {
		text += "，共 " + formatThousands(int64(entry.Count)) + " 次"
	}
	if entry.Tonnage > 0 {
		text += "，吨位 " + formatThousands(int64(math.Round(entry.Tonnage))) + " 吨"
	}
	return text
}

// battleMissileText 生成被拦截导弹的显示名，例如「鹰击-18A 导弹」。
func battleMissileText(name string) string {
	display := objBullet.DisplayName(name)
	if display == "" {
		display = name
	}
	return display + " 导弹"
}

func battleCombatantText(name, kind string, isPlane bool) string {
	if name == "" {
		return ""
	}
	if isPlane {
		if kind != "" {
			return objUnit.PlaneType(kind).ToDisplay() + " " + objUnit.GetPlaneDisplayName(name)
		}
		return objUnit.GetPlaneDisplayName(name)
	}
	if kind != "" {
		return objUnit.ShipType(kind).ToDisplay() + " " + objUnit.GetShipDisplayName(name)
	}
	return objUnit.GetShipDisplayName(name)
}

func battleActionText(entry state.BattleLogEntry) string {
	switch entry.Action {
	case state.BattleLogShipHit, state.BattleLogPlaneHit:
		return "命中"
	case state.BattleLogShipSelfHit:
		return "自伤"
	case state.BattleLogShipSunk:
		if entry.ActorName == "" {
			return "沉没"
		}
		return "击沉"
	case state.BattleLogPlaneShotDown, state.BattleLogMissileShotDown:
		return "击落"
	case state.BattleLogPlaneLost:
		return "损失"
	case state.BattleLogPlaneWithShip:
		return "随舰损失"
	default:
		return string(entry.Action)
	}
}

func battleWeaponText(entry state.BattleLogEntry) string {
	caliber := entry.Hit.Caliber
	if caliber == "" && entry.Hit.Diameter > 0 {
		caliber = strconv.Itoa(entry.Hit.Diameter)
	}
	switch entry.Hit.WeaponType {
	case string(objBullet.TypeShell):
		// 小黄鸭的超电磁炮虽然走 shell 伤害管线，但 1024mm 只是弹丸口径，不是炮种名。
		if entry.Hit.WeaponName == "RailGun" {
			return "超电磁炮"
		}
		switch {
		case entry.ActorIsPlane:
			if caliber != "" {
				if entry.Hit.Diameter < 20 {
					return caliber + "mm 机枪"
				}
				return caliber + "mm 机炮"
			}
		case entry.TargetIsPlane, entry.TargetIsMissile:
			if caliber != "" {
				return caliber + "mm 防空炮"
			}
		default:
			if caliber != "" {
				return caliber + "mm 舰炮"
			}
		}
	case string(objBullet.TypeTorpedo):
		if caliber != "" {
			return caliber + "mm 鱼雷"
		}
	case string(objBullet.TypeBomb):
		// Fritz X 是制导武器，按重量显示会把型号抹成「1400kg 炸弹」。
		// PC1400X 兼容重放旧战报里的历史挂架名。
		if strings.Contains(entry.Hit.WeaponName, "FritzX") ||
			strings.Contains(entry.Hit.WeaponName, "PC1400X") {
			return "Fritz X"
		}
		if entry.Hit.Weight > 0 {
			return strconv.Itoa(entry.Hit.Weight) + "kg 炸弹"
		}
		return "炸弹"
	case string(objBullet.TypeRocket):
		// 火箭深弹按 rocket 类型飞行，靠发射器的反潜标记与普通火箭区分
		if objUnit.IsASWRocketLauncher(entry.Hit.WeaponName) {
			return "反潜火箭"
		}
		return "火箭弹"
	case string(objBullet.TypeMissile):
		display := objBullet.DisplayName(entry.Hit.AmmoName)
		if source := objBullet.DisplayName(entry.Hit.SourceAmmoName); source != "" && display != "" {
			return source + " 导弹的 " + display
		}
		if display != "" {
			return display + " 导弹"
		}
		return "导弹"
	case string(objBullet.TypeDepthCharge):
		switch {
		case strings.Contains(entry.Hit.WeaponName, "Hedgehog"),
			strings.Contains(entry.Hit.WeaponName, "Mk10"):
			return "刺猬弹"
		default:
			return "深水炸弹"
		}
	case string(objBullet.TypeRam):
		return "撞击"
	case string(objBullet.TypeLaser):
		return "激光"
	}
	if entry.Hit.WeaponName != "" {
		return entry.Hit.WeaponName
	}
	return ""
}

func battleSideLabel(player, own faction.Player) string {
	if player == "" {
		return ""
	}
	if player == own {
		return "我方"
	}
	return "敌方"
}

func battleSideText(player, own faction.Player) (label, class string) {
	switch battleSideLabel(player, own) {
	case "我方":
		return "我方", "side-own"
	case "敌方":
		return "敌方", "side-enemy"
	default:
		return "", ""
	}
}

// battleDamageText 与游戏内战报一致：小伤害保留小数，其他取整加千位分隔。
func battleDamageText(value float64) string {
	if value > 0 && value < 10 && value != math.Trunc(value) {
		precision := 1
		if value < 1 {
			precision = 2
		}
		return strconv.FormatFloat(value, 'f', precision, 64)
	}
	return formatThousands(int64(math.Round(value)))
}

func formatThousands(value int64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	digits := strconv.FormatInt(value, 10)
	first := len(digits) % 3
	if first == 0 {
		first = 3
	}
	var builder strings.Builder
	builder.Grow(len(digits) + len(digits)/3 + len(sign))
	builder.WriteString(sign)
	builder.WriteString(digits[:first])
	for idx := first; idx < len(digits); idx += 3 {
		builder.WriteByte(',')
		builder.WriteString(digits[idx : idx+3])
	}
	return builder.String()
}

// battleRecordRows 把一侧的「之最」整理成 HTML / Markdown 可直接渲染的行。
// 报告是中文单语输出，文案与游戏内保持一致的关键词（最佳击沉 / 最高伤害等）。
func battleRecordRows(side, opponent state.BattleSideStats) []sim.BattleReportRecordRow {
	records := side.Records
	rows := []sim.BattleReportRecordRow{
		{
			Label: "最佳击沉",
			Unit:  battleRecordUnitText(side, records.BestSink),
			Value: battleRecordSinkText(records.BestSink),
		},
		{
			Label: "最佳击落",
			Unit:  battleRecordUnitText(side, records.BestShootDown),
			Value: battleRecordDownText(records.BestShootDown),
		},
		{
			Label: "最高伤害",
			Unit:  battleRecordUnitText(side, records.TopDamage),
			Value: battleRecordDamageText(records.TopDamage),
		},
		{
			Label: "最高承伤",
			Unit:  battleRecordUnitText(side, records.TopTaken),
			Value: battleRecordDamageText(records.TopTaken),
		},
		{
			Label: "最高单发",
			Unit:  battleRecordUnitText(side, records.TopHit),
			Value: battleRecordDamageText(records.TopHit),
		},
		{
			Label: "最大战果",
			Unit:  battleRecordUnitText(opponent, records.BiggestKill),
			Value: battleRecordBigKillText(records.BiggestKill),
		},
	}

	if side.DamageDealt > 0 && records.TopDamage.Value > 0 {
		rows[2].Sub = fmt.Sprintf(
			"占 %d%%",
			int(math.Round(records.TopDamage.Value/side.DamageDealt*100)),
		)
	}
	if records.TopTaken.Name != "" {
		rows[3].Sub = "存活"
		if !records.TopTaken.Alive {
			rows[3].Sub = "已沉"
		}
	}
	rows[4].Sub = battleRecordHitSub(records.TopHit)
	if records.BiggestKill.Killer.Name != "" {
		rows[5].Sub = "由 " + battleCombatantText(
			records.BiggestKill.Killer.Name,
			records.BiggestKill.Killer.Type,
			records.BiggestKill.Killer.IsPlane,
		) + " 击沉"
	}
	return rows
}

// battleRecordUnitText 返回纪录保持者的显示名；同名舰追加 UID 序号。
func battleRecordUnitText(stats state.BattleSideStats, record state.BattleRecordUnit) string {
	if record.Name == "" {
		return "—"
	}
	text := battleCombatantText(record.Name, record.Type, record.IsPlane)
	if record.IsPlane {
		return text
	}
	total := stats.ShipsInitialByClass[record.Name] + stats.ShipsBuiltByClass[record.Name]
	if total <= 1 {
		return text
	}
	if ordinal := battleRecordOrdinal(record.UID); ordinal > 0 {
		return fmt.Sprintf("%s #%d", text, ordinal)
	}
	return text
}

// battleRecordOrdinal 从 HA/DD-2 这类 UID 里取战斗序号。
func battleRecordOrdinal(uid string) int {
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

// battleRecordSinkText 返回击沉主值：艘数与累计吨位。
func battleRecordSinkText(record state.BattleRecordUnit) string {
	if record.Name == "" {
		return "—"
	}
	return fmt.Sprintf(
		"%d 艘 · %s t",
		record.Count,
		formatThousands(int64(math.Round(record.Tonnage))),
	)
}

// battleRecordDownText 返回击落主值：架数。
func battleRecordDownText(record state.BattleRecordUnit) string {
	if record.Name == "" {
		return "—"
	}
	return fmt.Sprintf("%d 架", record.Count)
}

// battleRecordDamageText 返回伤害类主值。
func battleRecordDamageText(record state.BattleRecordUnit) string {
	if record.Name == "" {
		return "—"
	}
	return battleDamageText(record.Value)
}

// battleRecordBigKillText 返回最大战果主值：被击沉舰艇吨位。
func battleRecordBigKillText(record state.BattleRecordUnit) string {
	if record.Name == "" {
		return "—"
	}
	return formatThousands(int64(math.Round(record.Tonnage))) + " t"
}

// battleRecordHitSub 返回最高单发的武器与暴击说明。
func battleRecordHitSub(record state.BattleRecordUnit) string {
	if record.Name == "" {
		return ""
	}
	entry := state.BattleLogEntry{
		Hit:           record.Hit,
		ActorIsPlane:  record.IsPlane,
		TargetIsPlane: record.TargetIsPlane,
	}
	parts := make([]string, 0, 2)
	if weapon := battleWeaponText(entry); weapon != "" {
		parts = append(parts, weapon)
	}
	switch record.Hit.Critical {
	case objBullet.CriticalTypeThreeTimes:
		parts = append(parts, "暴击 ×3")
	case objBullet.CriticalTypeTenTimes:
		parts = append(parts, "暴击 ×10")
	}
	return strings.Join(parts, " · ")
}
