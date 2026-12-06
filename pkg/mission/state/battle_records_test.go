package state

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestBattleStatsRecordsDamageOutputAndTaken 验证累计输出、最高单发与最高承伤按单位刷新。
// 场景：我方 DD-1 先打 1200，再打 800；敌方 DD-1 承受 900 后又承受 1500；
// 另一艘敌舰打出 1200 想追平最高单发，最后我方 DD-1 用 2000 命中飞机刷新单发。
// 预期：TopDamage 为 DD-1 的 4000 累计值，TopHit 为 2000 且 TargetIsPlane=true，
// TopTaken 为 1500；同伤害不覆盖先达成者；失败意味着比较或归属写错。
// 覆盖：三次 RecordDamageDealt + 两次 RecordDamageTaken，断言双方 Records 的 Name/Value/
// Hit.Caliber/TargetIsPlane/Alive，并检查敌方阵营独立记账。
func TestBattleStatsRecordsDamageOutputAndTaken(t *testing.T) {
	stats := NewBattleStats()
	actor := BattleCombatant{
		Player: faction.HumanAlpha, UID: "HA/DD-1", Name: "fletcher", Type: "destroyer",
	}
	rival := BattleCombatant{
		Player: faction.HumanAlpha, UID: "HA/DD-2", Name: "kagero", Type: "destroyer",
	}
	target := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/DD-1", Name: "yuudachi", Type: "destroyer",
	}
	planeTarget := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/PL-1", Name: "A6M2", Type: "fighter", IsPlane: true,
	}
	shell := objUnit.HitInfo{WeaponType: "shell", Caliber: "127", Damage: 1200}

	stats.RecordDamageDealt(actor, target, 1200, shell, 10)
	stats.RecordDamageDealt(actor, target, 800, shell, 20)
	stats.RecordDamageTaken(target, 900, 15)
	stats.RecordDamageTaken(target, 1500, 25)
	stats.RecordDamageDealt(rival, target, 1200, shell, 30)
	stats.RecordDamageDealt(actor, planeTarget, 2000, shell, 40)

	own := stats.Side(faction.HumanAlpha)
	require.Equal(t, "HA/DD-1", own.Records.TopDamage.UID)
	require.Equal(t, 4000.0, own.Records.TopDamage.Value)
	require.True(t, own.Records.TopDamage.Alive)
	require.Equal(t, "HA/DD-1", own.Records.TopHit.UID)
	require.Equal(t, 2000.0, own.Records.TopHit.Value)
	require.Equal(t, "127", own.Records.TopHit.Hit.Caliber)
	require.True(t, own.Records.TopHit.TargetIsPlane)

	enemy := stats.Side(faction.ComputerAlpha)
	require.Equal(t, "CA/DD-1", enemy.Records.TopTaken.UID)
	require.Equal(t, 1500.0, enemy.Records.TopTaken.Value)
	require.True(t, enemy.Records.TopTaken.Alive)
}

// TestBattleStatsRecordsShipAndPlaneKillsSeparately 验证击沉与击落分开累计，互不合并。
// 场景：同一艘驱逐舰击沉两艘敌舰（2000 / 2500 吨），另外击落三架敌机；
// 只看击沉数量时它应排第一，但击落榜不能被这两艘舰的吨位影响。
// 预期：BestSink Count=2、Tonnage=4500；BestShootDown Count=3；BiggestKill 为 2500 吨敌舰；
// TopDamage 仍为空；失败意味着把舰艇击杀和飞机击杀混进同一个计数。
// 覆盖：两次 RecordShipSink + 三次 RecordPlaneShootDown，断言四条纪录的 Count/Tonnage/
// Name/Killer，并确认未记录伤害时最高伤害保持空值。
func TestBattleStatsRecordsShipAndPlaneKillsSeparately(t *testing.T) {
	stats := NewBattleStats()
	killer := BattleCombatant{
		Player: faction.HumanAlpha, UID: "HA/DD-2", Name: "fletcher", Type: "destroyer",
	}
	shipA := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/DD-1", Name: "yuudachi", Type: "destroyer",
	}
	shipB := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/DD-2", Name: "shigure", Type: "destroyer",
	}
	plane := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/PL-1", Name: "A6M2", Type: "fighter", IsPlane: true,
	}

	stats.RecordShipSink(killer, shipA, 2000, 10)
	stats.RecordShipSink(killer, shipB, 2500, 20)
	stats.RecordPlaneShootDown(killer, plane, 30)
	stats.RecordPlaneShootDown(killer, plane, 40)
	stats.RecordPlaneShootDown(killer, plane, 50)

	own := stats.Side(faction.HumanAlpha)
	require.Equal(t, "HA/DD-2", own.Records.BestSink.UID)
	require.Equal(t, 2, own.Records.BestSink.Count)
	require.Equal(t, 4500.0, own.Records.BestSink.Tonnage)
	require.Equal(t, 3, own.Records.BestShootDown.Count)
	require.Equal(t, "HA/DD-2", own.Records.BestShootDown.UID)
	require.Equal(t, "CA/DD-2", own.Records.BiggestKill.UID)
	require.Equal(t, 2500.0, own.Records.BiggestKill.Tonnage)
	require.Equal(t, "HA/DD-2", own.Records.BiggestKill.Killer.UID)
	require.Zero(t, own.Records.TopDamage.Value)
}

// TestBattleStatsRecordsPlaneKillsAggregateByType 验证飞机按机型聚合击落数，舰艇按实例记录。
// 场景：两架同型 A6M2 分别击落 1、2 架敌机；另一艘舰只击沉 1 艘敌舰。
// 预期：BestShootDown 保持 Name=A6M2、IsPlane=true、Count=3（两架合并），
// BestSink 的 UID 是舰艇实例；失败意味着飞机按 UUID 拆散或舰机纪录混淆。
// 覆盖：用两个不同 UID、同 Name 的飞机各调用 RecordPlaneShootDown，再加一次 RecordShipSink，
// 断言击落榜的 Name/UID/IsPlane 与击沉榜的 UID。
func TestBattleStatsRecordsPlaneKillsAggregateByType(t *testing.T) {
	stats := NewBattleStats()
	planeA := BattleCombatant{
		Player: faction.HumanAlpha, UID: "plane-a", Name: "A6M2", Type: "fighter", IsPlane: true,
	}
	planeB := BattleCombatant{
		Player: faction.HumanAlpha, UID: "plane-b", Name: "A6M2", Type: "fighter", IsPlane: true,
	}
	ship := BattleCombatant{
		Player: faction.HumanAlpha, UID: "HA/DD-1", Name: "fletcher", Type: "destroyer",
	}
	victim := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/DD-1", Name: "yuudachi", Type: "destroyer",
	}

	stats.RecordPlaneShootDown(planeA, victim, 10)
	stats.RecordPlaneShootDown(planeB, victim, 20)
	stats.RecordPlaneShootDown(planeA, victim, 30)
	stats.RecordShipSink(ship, victim, 2000, 40)

	own := stats.Side(faction.HumanAlpha)
	require.Equal(t, "A6M2", own.Records.BestShootDown.Name)
	require.Empty(t, own.Records.BestShootDown.UID)
	require.True(t, own.Records.BestShootDown.IsPlane)
	require.Equal(t, 3, own.Records.BestShootDown.Count)
	require.Equal(t, "HA/DD-1", own.Records.BestSink.UID)
	require.Equal(t, 1, own.Records.BestSink.Count)
}

// TestBattleStatsMarkShipSunkFreezesAliveState 验证沉没后纪录标记为已沉，且在飞弹药不会刷回存活。
// 场景：DD-1 先以 1800 承伤占据 TopTaken、以 900 输出占据 TopDamage；随后沉没。
// 预期：TopTaken/TopDamage 的 Alive 均为 false；沉没后再记一笔 1200 输出也不会把 Alive 改回 true；
// 失败意味着结算页会把沉没舰显示成「存活」。
// 覆盖：RecordDamageDealt/RecordDamageTaken → MarkShipSunk → 再 RecordDamageDealt，断言三个 Alive 布尔值。
func TestBattleStatsMarkShipSunkFreezesAliveState(t *testing.T) {
	stats := NewBattleStats()
	ship := BattleCombatant{
		Player: faction.HumanAlpha, UID: "HA/DD-1", Name: "fletcher", Type: "destroyer",
	}
	target := BattleCombatant{
		Player: faction.ComputerAlpha, UID: "CA/DD-1", Name: "yuudachi", Type: "destroyer",
	}
	hit := objUnit.HitInfo{WeaponType: "shell", Caliber: "127", Damage: 900}

	stats.RecordDamageDealt(ship, target, 900, hit, 10)
	stats.RecordDamageTaken(ship, 1800, 20)
	stats.MarkShipSunk(faction.HumanAlpha, "HA/DD-1")
	stats.RecordDamageDealt(ship, target, 1200, hit, 30)

	own := stats.Side(faction.HumanAlpha)
	require.False(t, own.Records.TopTaken.Alive)
	require.False(t, own.Records.TopDamage.Alive)
	require.Equal(t, 1200.0, own.Records.TopHit.Value)
	require.False(t, own.Records.TopHit.Alive)
}
