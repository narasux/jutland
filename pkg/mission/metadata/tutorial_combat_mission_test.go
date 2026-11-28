package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
)

// TestTutorialCombatTargetsAreAfloat 验证火力打击教学的初始舰位于威克岛外海可航行水域，
// 我方配属潜艇、敌岸基机场落在主岛跑道上，且开场镜头同时框住己方舰队与反潜目标。
// 场景：本章交战区从珍珠港水道搬到威克岛环礁南侧外海，镜头左上角取 (69,90)；
// 靶舰排在 (70,91..96)，反潜靶 i_168 放在 (76,95)，我方新增下潜的 uss_nautilus (74,92)。
// 舰位若挪到环礁或浅水，145m 运输舰中心会贴岸并压上沙滩；漏配我方潜艇或把 i_168
// 移出视口，玩家开场就看不到本章的两艘潜艇。
// 预期：每艘初始舰中心是海格且 ClearanceAt ≥2（145m 运输舰半长约 0.57 格）；
// P1 初始舰共 4 艘且包含 uss_nautilus；敌方机场中心是陆格；P1 全部初始舰与 i_168
// 都落在 P1 初始镜头视口内。
// 覆盖：Get("TutorialCombat") 后先断言地图为 wake，再逐舰断言 IsSea/ClearanceAt，
// 统计 P1 舰数与潜艇资源名，遍历 InitAirfields 断言 IsLand，最后用
// CameraPosForPlayerSide(SideP1) 和 1280x720 的 11×6.625 格视口断言关键舰四边。
func TestTutorialCombatTargetsAreAfloat(t *testing.T) {
	md := Get("TutorialCombat")
	require.NotNil(t, md.MapCfg)
	require.Equal(t, "wake", md.MapCfg.Name, "火力打击应部署在威克岛地图")

	for _, init := range md.InitShips {
		x, y := int(init.Pos.RX), int(init.Pos.RY)
		require.True(
			t, md.MapCfg.Map.IsSea(x, y),
			"%s 中心 (%d,%d) 不是海格", init.ShipName, x, y,
		)
		require.GreaterOrEqual(
			t, md.MapCfg.ClearanceAt(x, y), int16(2),
			"%s 中心 (%d,%d) 离岸不足 2 格，舰体会压岸", init.ShipName, x, y,
		)
	}

	playerShipCount, playerSubCount := 0, 0
	for _, init := range md.InitShips {
		if init.BelongSide != faction.SideP1 {
			continue
		}
		playerShipCount++
		if init.ShipName == "uss_nautilus" {
			playerSubCount++
		}
	}
	require.Equal(t, 4, playerShipCount, "P1 应为航母、巡洋舰、驱逐舰和我方潜艇共 4 艘")
	require.Equal(
		t, 1, playerSubCount,
		"火力打击应给我方配属一艘潜艇（uss_nautilus）",
	)

	for _, airfield := range md.InitAirfields {
		x, y := int(airfield.Pos.RX), int(airfield.Pos.RY)
		require.True(
			t, md.MapCfg.Map.IsLand(x, y),
			"机场中心 (%d,%d) 不在陆地上，跑道会浮在海面", x, y,
		)
	}

	const (
		viewWidth  = 1280.0/128.0 + 1
		viewHeight = 720.0/128.0 + 1
	)
	cam := md.CameraPosForPlayerSide(faction.SideP1)
	for _, init := range md.InitShips {
		if init.BelongSide != faction.SideP1 && init.ShipName != "i_168" {
			continue
		}
		require.GreaterOrEqual(t, init.Pos.RX, cam.RX, "%s 在初始镜头左侧外", init.ShipName)
		require.LessOrEqual(t, init.Pos.RX, cam.RX+viewWidth, "%s 在初始镜头右侧外", init.ShipName)
		require.GreaterOrEqual(t, init.Pos.RY, cam.RY, "%s 在初始镜头上侧外", init.ShipName)
		require.LessOrEqual(t, init.Pos.RY, cam.RY+viewHeight, "%s 在初始镜头下侧外", init.ShipName)
	}
}
