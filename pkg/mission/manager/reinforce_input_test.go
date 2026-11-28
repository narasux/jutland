package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// TestUpdateReinforcePointsWithClicksSwitchesSelection 验证点击按键帽与键盘方向键等价。
// 场景：增援界面里玩家用鼠标点 ↑/↓ 键帽切换增援点、点 ←/→ 键帽选择舰船，
// 输入快照与键盘按下的字段相同；三个增援点、每种三条可召唤舰船。
// 预期：↑ 从 rp-a 到 rp-b，↓ 回到 rp-a 再绕回 rp-c；→ 使舰船下标 0→1，← 回到 0 再绕到 2。
// 覆盖：updateReinforcePointsWith 依次传入 pointUp/pointDown/shipRight/shipLeft，
// 断言 SelectedReinforcePointUid 与 CurSelectedShipIndex 的环形变化。
func TestUpdateReinforcePointsWithClicksSwitchesSelection(t *testing.T) {
	manager, ms := newReinforceInputManager()

	manager.updateReinforcePointsWith(reinforceInput{pointUp: true})
	require.Equal(t, "rp-b", ms.Interaction.SelectedReinforcePointUid)

	manager.updateReinforcePointsWith(reinforceInput{pointDown: true})
	require.Equal(t, "rp-a", ms.Interaction.SelectedReinforcePointUid)

	manager.updateReinforcePointsWith(reinforceInput{pointDown: true})
	require.Equal(t, "rp-c", ms.Interaction.SelectedReinforcePointUid)

	rp := ms.Arena.ReinforcePoints["rp-c"]
	manager.updateReinforcePointsWith(reinforceInput{shipRight: true})
	require.Equal(t, 1, rp.CurSelectedShipIndex)

	manager.updateReinforcePointsWith(reinforceInput{shipLeft: true})
	require.Equal(t, 0, rp.CurSelectedShipIndex)

	manager.updateReinforcePointsWith(reinforceInput{shipLeft: true})
	require.Equal(t, 2, rp.CurSelectedShipIndex)
}

// TestUpdateReinforcePointsWithClicksSummonCancelAndClose 验证召唤、取消与关闭按钮只改对应状态。
// 场景：玩家点击「召唤舰船」后队列多一条，再点「取消增援」撤掉队尾；最后点「返回战场」退出界面。
// 预期：召唤写入当前选中舰船 bb，取消后队列为空，关闭把 MissionInBuilding 切回 MissionRunning。
// 覆盖：同一管理器依次传 summon/cancel/close 输入，断言 OncomingShips 长度、队尾名称与任务状态。
func TestUpdateReinforcePointsWithClicksSummonCancelAndClose(t *testing.T) {
	manager, ms := newReinforceInputManager()
	rp := ms.Arena.ReinforcePoints["rp-a"]

	manager.updateReinforcePointsWith(reinforceInput{summon: true})
	require.Len(t, rp.OncomingShips, 1)
	require.Equal(t, "bb", rp.OncomingShips[0].Name)

	manager.updateReinforcePointsWith(reinforceInput{cancel: true})
	require.Empty(t, rp.OncomingShips)

	manager.updateReinforcePointsWith(reinforceInput{close: true})
	require.Equal(t, state.MissionRunning, ms.Core.MissionStatus)
}

// TestUpdateReinforcePointsWithClickRespectsAIControl 验证托管期间点击按钮只浏览不操作。
// 场景：玩家把舰队交给 AI 托管后仍打开增援界面；点召唤和取消都不应改变 AI 的建造队列，
// 但左右浏览和关闭界面仍可用。
// 预期：招募队列保持原有一条，舰船下标从 0 变 1，关闭后状态回到 MissionRunning。
// 覆盖：预置一条 OncomingShip，传 summon/cancel 后断言长度仍为 1，再传 shipRight 与 close。
func TestUpdateReinforcePointsWithClickRespectsAIControl(t *testing.T) {
	manager, ms := newReinforceInputManager()
	ms.Core.PlayerAIControl = true
	rp := ms.Arena.ReinforcePoints["rp-a"]
	rp.OncomingShips = []*objBuilding.OncomingShip{{Name: "bb"}}

	manager.updateReinforcePointsWith(reinforceInput{summon: true, cancel: true})
	require.Len(t, rp.OncomingShips, 1)

	manager.updateReinforcePointsWith(reinforceInput{shipRight: true})
	require.Equal(t, 1, rp.CurSelectedShipIndex)

	manager.updateReinforcePointsWith(reinforceInput{close: true})
	require.Equal(t, state.MissionRunning, ms.Core.MissionStatus)
}

// TestUpdateReinforcePointsWithMapClickSetsRally 验证点击缩略地图仍按共享布局换算集结点。
// 场景：Layout 从增援界面移入 state 后，管理器的地图点击换算必须和绘制使用同一矩形；
// 地图 10×10 全水域，点击缩略地图正中心。
// 预期：当前增援点集结点落在中心格 (4,4)~(5,5) 内（整数截断允许差 1 格），
// 失败意味着点击偏移与绘制地图错位。
// 覆盖：构造 10×10 MapCfg，传 hasMapClick + Map 中心坐标，断言 RallyPos.MX/MY。
func TestUpdateReinforcePointsWithMapClickSetsRally(t *testing.T) {
	manager, ms := newReinforceInputManager()
	ms.Core.MissionMD = metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{
		Map: mapcfg.MapData{
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
			"SSSSSSSSSS",
		},
		Width:  10,
		Height: 10,
	}}
	ui := state.CalcReinforceUILayout(ms.View.Layout)
	clickX := int(ui.Map.X + ui.Map.W/2)
	clickY := int(ui.Map.Y + ui.Map.H/2)

	manager.updateReinforcePointsWith(reinforceInput{
		hasMapClick: true,
		mapClickX:   clickX,
		mapClickY:   clickY,
	})

	rp := ms.Arena.ReinforcePoints["rp-a"]
	require.InDelta(t, 5, rp.RallyPos.MX, 1)
	require.InDelta(t, 5, rp.RallyPos.MY, 1)
}

func newReinforceInputManager() (*MissionManager, *state.MissionState) {
	points := map[string]*objBuilding.ReinforcePoint{}
	for _, uid := range []string{"rp-a", "rp-b", "rp-c"} {
		rp := objBuilding.NewReinforcePoint(
			objPos.New(1, 1), 0, objPos.New(1, 1),
			faction.HumanAlpha, 2, []string{"bb", "ca", "dd"},
		)
		rp.Uid = uid
		points[uid] = rp
	}
	ms := &state.MissionState{
		Core: state.MissionCoreState{MissionStatus: state.MissionInBuilding},
		View: state.MissionViewState{Layout: layout.ScreenLayout{Width: 1920, Height: 1080}},
		Player: state.MissionPlayerState{
			CurPlayer: faction.HumanAlpha,
			CurFunds:  5000,
		},
		Interaction: state.MissionInteractionState{SelectedReinforcePointUid: "rp-a"},
		Arena:       state.MissionArenaState{ReinforcePoints: points},
	}
	return &MissionManager{state: ms}, ms
}
