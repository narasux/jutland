package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestRecordBattleRecordsRoutesDamageAndKills 验证命中记账按阵营与目标类型分流。
// 场景：敌方 DD-1 命中我方 DD-1 并击沉（500 伤害），随后我方 DD-1 友伤命中自己 100；
// 敌方 DD-1 再击落一架我方飞机。承伤对所有命中生效，输出/击杀只记敌方命中。
// 预期：我方 TopTaken=600；敌方 BestSink=1 艘、TopDamage=500；BestShootDown=1 架且 BestSink 仍为 1；
// 友伤不增加我方 TopDamage。失败意味着友伤被计入战果或舰/机击杀混算。
// 覆盖：直接调用 recordBattleRecords 三次，分别覆盖击沉、友伤和击落分支，断言双方 Records。
func TestRecordBattleRecordsRoutesDamageAndKills(t *testing.T) {
	manager := &MissionManager{state: &state.MissionState{}}
	manager.state.Stats = state.NewBattleStats()

	ownShip := state.BattleCombatant{
		Player: faction.HumanAlpha, UID: "HA/DD-1", Name: "fletcher", Type: "destroyer",
	}
	ownPlane := state.BattleCombatant{
		Player: faction.HumanAlpha, UID: "plane-a", Name: "A6M2", Type: "fighter", IsPlane: true,
	}
	enemyBullet := &objBullet.Bullet{Shooter: "CA/DD-1", BelongPlayer: faction.ComputerAlpha}
	ownBullet := &objBullet.Bullet{Shooter: "HA/DD-1", BelongPlayer: faction.HumanAlpha}
	hit := objUnit.HitInfo{WeaponType: "shell", Caliber: "127", Damage: 500}

	manager.recordBattleRecords(
		enemyBullet, "yuudachi", "destroyer", false, 500, hit, 10, ownShip, 500, 2000, true,
	)
	manager.recordBattleRecords(
		ownBullet, "fletcher", "destroyer", false, 100, hit, 20, ownShip, 600, 2000, true,
	)
	manager.recordBattleRecords(
		enemyBullet, "yuudachi", "destroyer", false, 0, objUnit.HitInfo{}, 30, ownPlane, 0, 0, true,
	)

	own := manager.state.Stats.Side(faction.HumanAlpha)
	enemy := manager.state.Stats.Side(faction.ComputerAlpha)
	require.Equal(t, 600.0, own.Records.TopTaken.Value)
	require.Zero(t, own.Records.TopDamage.Value)
	require.Equal(t, 1, enemy.Records.BestSink.Count)
	require.Equal(t, 2000.0, enemy.Records.BestSink.Tonnage)
	require.Equal(t, 500.0, enemy.Records.TopDamage.Value)
	require.Equal(t, 1, enemy.Records.BestShootDown.Count)
	require.Equal(t, 1, enemy.Records.BestSink.Count)
}
