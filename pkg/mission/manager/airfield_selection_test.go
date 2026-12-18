package manager

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/stretchr/testify/require"
)

// TestHitAirfieldRunway 验证机场点击命中沿跑道轴 9.5 格、横向 1.2 格的判定边界。
// 场景：复刻福特岛机场中心 (55,63)、朝向 45°、跑道 17×0.8 格，沿跑道轴与横向分别采样中心、前后端、侧偏和端外点。
// 预期：中心与前后端命中；横向 1.1 格命中、1.5 格脱靶；沿轴 9.5 格（半长 8.5 再外扩 1）仍命中，11 格脱靶。
// 覆盖：hitAirfieldRunway 的 along 投影（halfLength+1=9.5）与 perp 距离（max(0.4+0.8,1.2)=1.2）两条边界。
func TestHitAirfieldRunway(t *testing.T) {
	// 与珍珠港福特岛机场一致：中心 (55,63)，朝向 45°，跑道 17 x 0.8 格
	af := objBuilding.NewAirfield(
		objPos.New(55, 63), 45, 17, 0.8, "HA", 2.5, nil,
	)

	degrees := math.Pi / 180
	offset := func(along, lateral float64) objPos.MapPos {
		// 跑道方向 (sin45, -cos45)，垂直方向 (cos45, sin45)
		return objPos.NewR(
			55+math.Sin(45*degrees)*along+math.Cos(45*degrees)*lateral,
			63-math.Cos(45*degrees)*along+math.Sin(45*degrees)*lateral,
		)
	}

	cases := []struct {
		name string
		pos  objPos.MapPos
		hit  bool
	}{
		{"跑道中心", offset(0, 0), true},
		{"跑道前端", offset(8, 0), true},
		{"跑道后端", offset(-8, 0), true},
		{"跑道中段旁 1.1 格", offset(2, 1.1), true},
		{"跑道旁 1.5 格", offset(2, 1.5), false},
		{"端头外 1.5 格", offset(9.5, 0), true},
		{"端头外 3 格", offset(11, 0), false},
	}
	for _, c := range cases {
		if got := hitAirfieldRunway(af, c.pos); got != c.hit {
			t.Errorf("%s: hit = %v, want %v (pos=%s)", c.name, got, c.hit, c.pos.String())
		}
	}
}

// TestSelectAirfieldAtSkipsEnemyAirfield 验证敌方陆地机场不能被点击选中查看状态。
// 场景：地图上己方机场在 (55,63)、敌方机场在 (20,20)，玩家当前为 HumanAlpha；
// 先点击敌方跑道中心，再点击己方跑道中心，最后点击空白海面。
// 预期：点击敌方后 SelectedAirfieldUid 保持空；点击己方后选中己方机场并展开侧栏、
// 清空战舰选择；点击空白后清空机场选中。失败意味着玩家能打开敌方机场面板或己方机场点不中。
// 覆盖：构造两座机场后用 selectAirfieldAt 分别传入敌方中心、己方中心、空白点，
// 断言 SelectedAirfieldUid / SidebarExpanded / SelectedShips；覆盖敌方跳过与点击清除分支。
func TestSelectAirfieldAtSkipsEnemyAirfield(t *testing.T) {
	ownPos, enemyPos := objPos.New(55, 63), objPos.New(20, 20)
	own := objBuilding.NewAirfield(ownPos, 0, 17, 0.8, faction.HumanAlpha, 2.5, nil)
	enemy := objBuilding.NewAirfield(enemyPos, 0, 17, 0.8, faction.ComputerAlpha, 2.5, nil)
	ms := &state.MissionState{
		Core:   state.MissionCoreState{MissionStatus: state.MissionRunning},
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha},
		Arena: state.MissionArenaState{Airfields: map[string]*objBuilding.Airfield{
			own.Uid: own, enemy.Uid: enemy,
		}},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}},
	}
	manager := &MissionManager{state: ms}

	manager.selectAirfieldAt(enemyPos)
	require.Empty(t, ms.Interaction.SelectedAirfieldUid, "enemy airfield must not be selectable")
	require.False(t, ms.UI.SidebarExpanded)

	manager.selectAirfieldAt(ownPos)
	require.Equal(t, own.Uid, ms.Interaction.SelectedAirfieldUid)
	require.True(t, ms.UI.SidebarExpanded)
	require.Empty(t, ms.Interaction.SelectedShips)

	manager.selectAirfieldAt(objPos.New(90, 150))
	require.Empty(t, ms.Interaction.SelectedAirfieldUid)
}
