package drawer

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestBuildBattleRecordRowsFormatsMetrics 验证六条纪录的主值、右侧说明和同名舰序号。
// 场景：我方 DD-2 击沉 2 艘共 4500 吨，飞机击落 3 架；大和累计输出 5000（占比 50%）。
// 武藏承伤 6000 已沉；大和单发 1200 为 460mm 三倍暴击；最大战果是 36500 吨敌舰。
// 预期：击沉主值「2 艘」、说明「4,500 t」；击落「3 架」、说明「空战」；
// 输出说明「占 50%」；承伤说明「已沉」；单发说明「舰炮 · 暴击 ×3」；
// 最大战果「36,500 t」、说明「RecordTestBB 击沉」；所有行都单行显示，不依赖第二行。
// 覆盖：构造完整 Records 与 ShipsInitialByClass（两艘同名 DD），断言六行 label/value/note
// 以及击沉保持者带 "#2"、最大战果保持者不带序号。
func TestBuildBattleRecordRowsFormatsMetrics(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(string(i18n.LanguageZhHans)) })
	i18n.SetLanguage(string(i18n.LanguageZhHans))

	side := state.BattleSideStats{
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
				Name: "RecordTestFighter", Type: "fighter", IsPlane: true, Value: 3, Count: 3,
			},
			TopDamage: state.BattleRecordUnit{Name: "RecordTestBB", Type: "battleship", Value: 5000},
			TopTaken:  state.BattleRecordUnit{Name: "RecordTestBB2", Type: "battleship", Value: 6000},
			TopHit: state.BattleRecordUnit{
				Name: "RecordTestBB", Type: "battleship", Value: 1200,
				Hit: objUnit.HitInfo{
					WeaponType: "shell", Caliber: "460", Diameter: 460,
					Damage: 1200, Critical: objBullet.CriticalTypeThreeTimes,
				},
			},
			BiggestKill: state.BattleRecordUnit{
				Name: "RecordTestCV", Type: "aircraftCarrier", Value: 36500, Tonnage: 36500,
				Killer: state.BattleCombatant{
					Player: faction.HumanAlpha, Name: "RecordTestBB", Type: "battleship",
				},
			},
		},
	}
	opponent := state.BattleSideStats{
		ShipsInitialByClass: map[string]int{"RecordTestCV": 1},
	}

	rows := buildBattleRecordRows(side)
	require.Len(t, rows, 6)
	require.Equal(t, "2 艘", rows[0].value)
	require.Equal(t, "4,500 t", rows[0].note)
	require.Equal(t, "3 架", rows[1].value)
	require.Equal(t, "空战", rows[1].note)
	require.Equal(t, "5,000", rows[2].value)
	require.Equal(t, "占 50%", rows[2].note)
	require.Equal(t, "6,000", rows[3].value)
	require.Equal(t, "已沉", rows[3].note)
	require.Equal(t, "1,200", rows[4].value)
	require.Contains(t, rows[4].note, "舰炮")
	require.Contains(t, rows[4].note, "暴击 ×3")
	require.Equal(t, "36,500 t", rows[5].value)
	require.Contains(t, rows[5].note, "RecordTestBB")
	require.Contains(t, rows[5].note, "击沉")

	require.Equal(t, "RecordTestDD #2", battleRecordHolderLabel(side, side.Records.BestSink))
	require.Equal(t, "RecordTestCV", battleRecordHolderLabel(opponent, side.Records.BiggestKill))
}

// TestBuildBattleRecordRowsEmptyState 验证无纪录时全部显示「—」，不会出现 0 吨 / 0 架。
// 场景：刚开局或纯运输关，六条纪录都是零值。
// 预期：六行 value 都是「—」，右侧说明为空；失败意味着空数据被当作有效纪录绘制。
// 覆盖：构造空 BattleSideStats 调用 buildBattleRecordRows，逐行断言 value/note。
func TestBuildBattleRecordRowsEmptyState(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(string(i18n.LanguageZhHans)) })
	i18n.SetLanguage(string(i18n.LanguageZhHans))

	rows := buildBattleRecordRows(state.BattleSideStats{})
	require.Len(t, rows, 6)
	for _, row := range rows {
		require.Equal(t, "—", row.value)
		require.Empty(t, row.note)
	}
}
