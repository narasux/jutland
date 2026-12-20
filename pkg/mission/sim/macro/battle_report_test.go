package macro

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/sim"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestBuildBattleReportExportsOverviewDetailsAndLog 验证 F3 战报从结算状态导出总览、明细和战况。
// 场景：珍珠港这类长战斗结束后，HTML 需要复刻游戏结算页的双方汇总、舰艇明细和最新战况；
// 战况日志按最新在前，完整日志则保持时间顺序供 jsonl 使用。
// 预期：4 张摘要卡、双方数量行、舰艇/飞机明细、1 条关键战果和 3 条完整战况；
// 最新事件在前，击沉文案含吨位，资金按初始 → 结余展开。
// 覆盖：构造含双方 Stats、3 条 BattleLog、2 个 Timeline 采样的 MissionState，调用 buildBattleReport。
func TestBuildBattleReportExportsOverviewDetailsAndLog(t *testing.T) {
	ms := &state.MissionState{
		Player: state.MissionPlayerState{
			CurPlayer: faction.HumanAlpha,
			CurEnemy:  faction.ComputerAlpha,
		},
		Stats: state.BattleStats{
			Sides: map[faction.Player]*state.BattleSideStats{
				faction.HumanAlpha: {
					ShipsInitial:        2,
					ShipsLost:           1,
					InitialTonnage:      1000,
					SunkTonnage:         500,
					DamageDealt:         1234,
					ShipsInitialByClass: map[string]int{"kaga": 1, "akagi": 1},
					ShipsLostByClass:    map[string]int{"kaga": 1},
					PlanesInitial:       10,
					PlanesLost:          2,
					PlanesLostWithShip:  1,
					PlanesInitialByType: map[string]int{"A6M2": 10},
					PlanesLostByType:    map[string]int{"A6M2": 2},
				},
				faction.ComputerAlpha: {
					ShipsInitial:        1,
					ShipsLost:           1,
					InitialTonnage:      30000,
					SunkTonnage:         30000,
					DamageDealt:         500,
					ShipsInitialByClass: map[string]int{"arizona": 1},
					ShipsLostByClass:    map[string]int{"arizona": 1},
				},
			},
			FundsStart:  100,
			FundsSpent:  20,
			FundsEarned: 5,
			BattleLog: []state.BattleLogEntry{
				{
					Tick: 10, ActorPlayer: faction.HumanAlpha,
					ActorName: "kaga", ActorType: string(objUnit.ShipTypeAircraftCarrier),
					TargetPlayer: faction.ComputerAlpha,
					TargetName:   "arizona", TargetType: string(objUnit.ShipTypeBattleShip),
					Action: state.BattleLogShipSunk, Tonnage: 30000,
					Hit:         objUnit.HitInfo{WeaponType: "torpedo", Diameter: 610, Damage: 1000},
					TotalDamage: 5000,
				},
				{
					Tick: 60, ActorPlayer: faction.ComputerAlpha,
					ActorName: "arizona", ActorType: string(objUnit.ShipTypeBattleShip),
					TargetPlayer: faction.HumanAlpha,
					TargetName:   "kaga", TargetType: string(objUnit.ShipTypeAircraftCarrier),
					Action: state.BattleLogShipHit, Count: 2,
					Hit: objUnit.HitInfo{WeaponType: "shell", Diameter: 356, Damage: 200},
				},
				{
					Tick: 120, TargetPlayer: faction.HumanAlpha,
					TargetName: "A6M2", TargetType: string(objUnit.PlaneTypeFighter), TargetIsPlane: true,
					Action: state.BattleLogPlaneLost,
				},
			},
			Timeline: []state.BattleTimelineSample{
				{
					Tick: 0,
					Sides: map[faction.Player]state.BattleTimelineSide{
						faction.HumanAlpha:    {ShipsRemaining: 2, PlanesRemaining: 10},
						faction.ComputerAlpha: {ShipsRemaining: 1},
					},
				},
				{
					Tick: 60,
					Sides: map[faction.Player]state.BattleTimelineSide{
						faction.HumanAlpha:    {ShipsRemaining: 1, PlanesRemaining: 8, ShipsLost: 1, PlanesLost: 2},
						faction.ComputerAlpha: {ShipsRemaining: 0, ShipsLost: 1},
					},
				},
			},
		},
	}
	report, fullLog := buildBattleReport(ms, "P1", state.MissionSuccess, 120)

	require.NotNil(t, report)
	require.Len(t, report.Cards, 4)
	require.Equal(t, "2 / 0 / 1 / 1", report.Own.ShipsLine)
	require.Equal(t, "10 / 0 / 2 / 8", report.Own.PlanesLine)
	require.Equal(t, "1", report.Own.PlanesWithShip)
	require.Equal(t, "100 → 85 (+5 / -20)", report.Own.Funds)
	require.Len(t, report.OwnShipRows, 2)
	require.Len(t, report.OwnPlaneRows, 1)
	require.NotEmpty(t, report.OwnShipRows[0].Name)
	require.Equal(t, 1, report.KillsTotal)
	require.Len(t, report.Kills, 1)
	require.Contains(t, report.Kills[0].Summary, "击沉")
	require.Contains(t, report.Kills[0].Summary, "30,000 吨")
	require.Equal(t, 3, report.EventsTotal)
	require.Len(t, report.Events, 3)
	require.Contains(t, report.Events[0].Summary, "损失")
	require.Equal(t, int64(120), report.Events[0].Tick)
	require.Len(t, report.Trend, 2)
	require.Equal(t, 1, report.Trend[1].OwnShips)
	require.Equal(t, 0, report.Trend[1].EnemyShips)
	require.Len(t, fullLog, 3)
	require.Equal(t, int64(10), fullLog[0].Tick)
	require.NotEmpty(t, report.Exchange)
	require.NotEmpty(t, report.Survival)
}

// TestLatestEventsKeepsNewestAndCountsOmitted 验证战报条数上限只保留最新记录并统计省略数。
// 场景：F3 完整战斗可能有数千条命中，HTML 不能全量展开；完整日志另写 jsonl，
// 因此切片必须取尾部、按最新在前返回，并准确报告被省略的旧记录数。
// 预期：5 条保留 2 条时返回 tick 4/3，omitted=3；limit<=0 时返回 nil 且 omitted=总数。
// 覆盖：构造 5 条递增 tick 的事件，调用 latestEvents 断言顺序、长度和省略数。
func TestLatestEventsKeepsNewestAndCountsOmitted(t *testing.T) {
	events := make([]sim.BattleReportEvent, 0, 5)
	for tick := int64(0); tick < 5; tick++ {
		events = append(events, sim.BattleReportEvent{Tick: tick})
	}
	got, omitted := latestEvents(events, 2)
	require.Len(t, got, 2)
	require.Equal(t, int64(4), got[0].Tick)
	require.Equal(t, int64(3), got[1].Tick)
	require.Equal(t, 3, omitted)

	got, omitted = latestEvents(events, 0)
	require.Nil(t, got)
	require.Equal(t, 5, omitted)
}

// TestBattleWeaponAndDamageTextStable 验证战报武器/伤害文案的关键分支。
// 场景：游戏内战报按弹药类型和平台生成「610mm 鱼雷 / 127mm 防空炮」，
// 小伤害保留小数，大伤害加千位分隔；这些文案直接进入 HTML 与 summary。
// 预期：鱼雷取精确口径、防空炮按目标为飞机识别、0.52 保留两位、30000 加逗号。
// 覆盖：构造 torpedo/shell 命中与 0.52/30000 两个伤害值，断言 battleWeaponText/battleDamageText。
func TestBattleWeaponAndDamageTextStable(t *testing.T) {
	torpedo := state.BattleLogEntry{
		Hit: objUnit.HitInfo{WeaponType: "torpedo", Diameter: 610},
	}
	require.Equal(t, "610mm 鱼雷", battleWeaponText(torpedo))
	aa := state.BattleLogEntry{
		TargetIsPlane: true,
		Hit:           objUnit.HitInfo{WeaponType: "shell", Diameter: 127},
	}
	require.Equal(t, "127mm 防空炮", battleWeaponText(aa))
	missile := state.BattleLogEntry{
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeMissile),
			AmmoName:   "US/MSL/1959/RIM-8G",
		},
	}
	require.Equal(t, "黄铜骑士 导弹", battleWeaponText(missile))
	require.Equal(t, "0.52", battleDamageText(0.52))
	require.Equal(t, "30,000", battleDamageText(30000))
	require.True(t, strings.Contains(battleDamageText(1234.4), "1,234"))
}

// TestBattleWeaponTextRailGunUsesName 验证 headless 战报中的小黄鸭超电磁炮不按 1024mm 弹径显示成舰炮。
// 场景：RailGun 命中走 TypeShell 伤害管线，BattleLogEntry 的 Hit.WeaponName 记录 "RailGun"，弹径为 1024。
// 预期：battleWeaponText 返回「超电磁炮」；没有 WeaponName 的普通 1024mm 炮弹仍返回「1024mm 舰炮」。
// 覆盖：构造 RailGun 与普通炮弹两个 BattleLogEntry，分别断言特殊名分支和口径回退分支。
func TestBattleWeaponTextRailGunUsesName(t *testing.T) {
	railGun := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType: string(objBullet.TypeShell),
		WeaponName: "RailGun",
		Diameter:   1024,
	}}
	require.Equal(t, "超电磁炮", battleWeaponText(railGun))

	ordinary := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType: string(objBullet.TypeShell),
		Diameter:   1024,
	}}
	require.Equal(t, "1024mm 舰炮", battleWeaponText(ordinary))
}

// TestBattleWeaponTextShowsMIRVSourceMissile 验证 headless 战报的分弹头文案带出母弹型号。
// 场景：W76 分弹头的 HitInfo 带 AmmoName=US/MSL/2030/W76、SourceAmmoName=US/MSL/2030/UGM-133A；
// 旧逻辑只输出「W76 分弹头 导弹」，与游戏内战报一样丢失三叉戟 II D5 的来源。
// 预期：battleWeaponText 返回「三叉戟 II D5 导弹的 W76 分弹头」，无来源的普通导弹仍返回「黄铜骑士 导弹」。
// 覆盖：构造带来源与不带来源两个 BattleLogEntry，调用 battleWeaponText 断言两条分支。
func TestBattleWeaponTextShowsMIRVSourceMissile(t *testing.T) {
	mirv := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType:     string(objBullet.TypeMissile),
		AmmoName:       "US/MSL/2030/W76",
		SourceAmmoName: "US/MSL/2030/UGM-133A",
	}}
	require.Equal(t, "三叉戟 II D5 导弹的 W76 分弹头", battleWeaponText(mirv))

	ordinary := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType: string(objBullet.TypeMissile),
		AmmoName:   "US/MSL/1959/RIM-8G",
	}}
	require.Equal(t, "黄铜骑士 导弹", battleWeaponText(ordinary))
}

// TestBattleWeaponTextFritzXUsesName 验证 F3 战报不再把 Fritz X 显示成泛化的「1400kg 炸弹」。
// 场景：Do217K 投放的制导弹 WeaponType 仍是 bomb，Weight 仍为 1400；旧逻辑只按重量拼「1400kg 炸弹」，
// 战报无法区分 Fritz X 与普通 1400kg 炸弹。
// 预期：WeaponName 含 FritzX（或旧战报的 PC1400X）时返回 "Fritz X"；普通 1400kg 炸弹仍返回 "1400kg 炸弹"。
// 覆盖：直接构造 Bomb 类型的 BattleLogEntry，分别带 Fritz X 发射器名与普通炸弹发射器名，断言两个展示分支。
func TestBattleWeaponTextFritzXUsesName(t *testing.T) {
	fritz := state.BattleLogEntry{
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeBomb),
			WeaponName: "GER/FritzX/1",
			Weight:     1400,
		},
	}
	if got := battleWeaponText(fritz); got != "Fritz X" {
		t.Fatalf("Fritz X weapon text = %q, want Fritz X", got)
	}

	ordinary := state.BattleLogEntry{
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeBomb),
			WeaponName: "GER/BB/1400/LB/SC1400",
			Weight:     1400,
		},
	}
	if got := battleWeaponText(ordinary); got != "1400kg 炸弹" {
		t.Fatalf("ordinary bomb weapon text = %q, want 1400kg 炸弹", got)
	}
}

// TestBuildBattleReportExportsRecords 验证 F3 战报把双方「之最」导出为可渲染行。
// 场景：我方 DD-2 击沉 2 艘共 4500 吨、击落 3 架，累计输出 5000（总伤害 10000）；
// 最高单发为 460mm 三倍暴击；最大战果是敌方 36500 吨航母。
// 预期：OwnRecords 六行，击沉值「2 艘 · 4,500 t」、击落「3 架」、输出副行「占 50%」、
// 单发副行含「460mm 舰炮」与「暴击 ×3」、最大战果「36,500 t」且副行含击沉者；
// 敌方没有纪录时 EnemyRecords 六行全部为「—」。
// 覆盖：构造带 Records 的 MissionState，调用 buildBattleReport 后断言六行字段与空值行。
func TestBuildBattleReportExportsRecords(t *testing.T) {
	ms := &state.MissionState{
		Player: state.MissionPlayerState{
			CurPlayer: faction.HumanAlpha,
			CurEnemy:  faction.ComputerAlpha,
		},
		Stats: state.BattleStats{
			Sides: map[faction.Player]*state.BattleSideStats{
				faction.HumanAlpha: {
					DamageDealt: 10000,
					ShipsInitialByClass: map[string]int{
						"RecordTestDD": 2,
					},
					Records: state.BattleRecords{
						BestSink: state.BattleRecordUnit{
							UID: "HA/DD-2", Name: "RecordTestDD", Type: "destroyer",
							Value: 2, Count: 2, Tonnage: 4500,
						},
						BestShootDown: state.BattleRecordUnit{
							Name: "RecordTestFighter", Type: "fighter", IsPlane: true,
							Value: 3, Count: 3,
						},
						TopDamage: state.BattleRecordUnit{
							Name: "RecordTestDD", Type: "destroyer", Value: 5000,
						},
						TopTaken: state.BattleRecordUnit{
							Name: "RecordTestDD", Type: "destroyer", Value: 6000,
						},
						TopHit: state.BattleRecordUnit{
							Name: "RecordTestDD", Type: "destroyer", Value: 1200,
							Hit: objUnit.HitInfo{
								WeaponType: "shell", Caliber: "460", Diameter: 460,
								Damage: 1200, Critical: objBullet.CriticalTypeThreeTimes,
							},
						},
						BiggestKill: state.BattleRecordUnit{
							Name: "RecordTestCV", Type: "aircraftCarrier",
							Value: 36500, Tonnage: 36500,
							Killer: state.BattleCombatant{
								Player: faction.HumanAlpha, Name: "RecordTestDD", Type: "destroyer",
							},
						},
					},
				},
				faction.ComputerAlpha: {},
			},
		},
	}

	report, _ := buildBattleReport(ms, "P1", state.MissionSuccess, 100)
	require.NotNil(t, report)
	require.Len(t, report.OwnRecords, 6)
	require.Equal(t, "最佳击沉", report.OwnRecords[0].Label)
	require.Contains(t, report.OwnRecords[0].Unit, "RecordTestDD")
	require.Contains(t, report.OwnRecords[0].Unit, "#2")
	require.Equal(t, "2 艘 · 4,500 t", report.OwnRecords[0].Value)
	require.Equal(t, "3 架", report.OwnRecords[1].Value)
	require.Equal(t, "5,000", report.OwnRecords[2].Value)
	require.Equal(t, "占 50%", report.OwnRecords[2].Sub)
	require.Equal(t, "1,200", report.OwnRecords[4].Value)
	require.Contains(t, report.OwnRecords[4].Sub, "460mm 舰炮")
	require.Contains(t, report.OwnRecords[4].Sub, "暴击 ×3")
	require.Equal(t, "36,500 t", report.OwnRecords[5].Value)
	require.Contains(t, report.OwnRecords[5].Sub, "RecordTestDD")
	require.Contains(t, report.OwnRecords[5].Sub, "击沉")

	require.Len(t, report.EnemyRecords, 6)
	for _, row := range report.EnemyRecords {
		require.Equal(t, "—", row.Unit)
		require.Equal(t, "—", row.Value)
	}
}
