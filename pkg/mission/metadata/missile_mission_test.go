package metadata

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
)

// TestMissileTestMissionLaysOutLongBeachesTransportAndSubs 验证导弹测试关的 P1 三舰、
// P2 运输船/潜艇和机场布局，以及初始镜头覆盖 P1 舰队中心。
// 场景：P1 由 2 艘长滩和 1 艘长滩 D 型组成，在机场以南约 36 格展开；若离机场 <20 格
// 会退化成贴脸炮战，若超过 38 格则测试关展开过远。P2 运输船是胜利目标，潜艇用于反潜。
// 预期：P1 恰有 2 艘 long_beach + 1 艘 long_beach_scheme_D；P2 恰有 1 艘 liberty + 2 艘 i_168；
// P1 距机场 20～38 格；运输船 ≤13 格；潜艇 ≤17 格；全部舰位是海格且 ClearanceAt≥2；
// 初始镜头覆盖 P1 三舰的几何中心；机场归 P2 且驻 D3A1/B5N2 各 8 架。
// 覆盖：Get("MissileTest") 的 InitShips/InitAirfields 与 CameraPosForPlayerSide，
// 逐舰断言阵营、海格、离岸距离和机场距离，逐机场断言陆格与机型数量，并检查镜头中心。
func TestMissileTestMissionLaysOutLongBeachesTransportAndSubs(t *testing.T) {
	md := Get("MissileTest")
	require.NotNil(t, md)
	require.NotNil(t, md.MapCfg)
	require.Equal(t, "wake", md.MapCfg.Name, "导弹测试关应使用威克岛地图")

	longBeaches, schemeDs, transports, submarines := 0, 0, 0, 0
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
		switch {
		case init.BelongSide == faction.SideP1 && init.ShipName == "long_beach":
			longBeaches++
		case init.BelongSide == faction.SideP1 && init.ShipName == "long_beach_scheme_D":
			schemeDs++
		case init.BelongSide == faction.SideP2 && init.ShipName == "liberty":
			transports++
		case init.BelongSide == faction.SideP2 && init.ShipName == "i_168":
			submarines++
		}
	}
	require.Equal(t, 2, longBeaches, "P1 应为两艘 long_beach")
	require.Equal(t, 1, schemeDs, "P1 应有一艘 long_beach_scheme_D")
	require.Equal(t, 1, transports, "P2 应有一艘 liberty 运输船")
	require.Equal(t, 2, submarines, "P2 应有两艘 i_168 潜艇")

	airfieldCount := 0
	for _, airfield := range md.InitAirfields {
		if airfield.BelongSide != faction.SideP2 {
			continue
		}
		airfieldCount++
		x, y := int(airfield.Pos.RX), int(airfield.Pos.RY)
		require.True(
			t, md.MapCfg.Map.IsLand(x, y),
			"机场中心 (%d,%d) 不在陆地上，跑道会浮在海面", x, y,
		)
		groups := map[string]int64{}
		for _, group := range airfield.PlaneGroups {
			groups[group.Name] = group.MaxCount
		}
		require.Equal(t, int64(8), groups["D3A1"], "机场应驻 8 架 D3A1")
		require.Equal(t, int64(8), groups["B5N2"], "机场应驻 8 架 B5N2")

		for _, init := range md.InitShips {
			distance := math.Hypot(init.Pos.RX-airfield.Pos.RX, init.Pos.RY-airfield.Pos.RY)
			switch {
			case init.BelongSide == faction.SideP1:
				require.GreaterOrEqual(
					t, distance, 20.0,
					"%s 距机场 %.2f 格，仍然贴着机场", init.ShipName, distance,
				)
				require.LessOrEqual(
					t, distance, 38.0,
					"%s 距机场 %.2f 格，展开过远", init.ShipName, distance,
				)
			case init.ShipName == "liberty":
				require.LessOrEqual(
					t, distance, 13.0,
					"运输船距机场 %.2f 格，不在机场旁边", distance,
				)
			case init.ShipName == "i_168":
				require.LessOrEqual(
					t, distance, 17.0,
					"潜艇距机场 %.2f 格，不在机场附近", distance,
				)
			}
		}
	}
	require.Equal(t, 1, airfieldCount, "MissileTest 应只有一座 P2 机场")

	// 三舰横向拉开 20 格，1280 宽视口无法同时容纳全部舰体；初始镜头只要求覆盖舰队中心。
	sumX, sumY, p1Count := 0.0, 0.0, 0
	for _, init := range md.InitShips {
		if init.BelongSide != faction.SideP1 {
			continue
		}
		sumX += init.Pos.RX
		sumY += init.Pos.RY
		p1Count++
	}
	require.Positive(t, p1Count, "P1 没有初始舰船")
	centroidX, centroidY := sumX/float64(p1Count), sumY/float64(p1Count)

	const (
		viewWidth  = 1280.0/128.0 + 1
		viewHeight = 720.0/128.0 + 1
	)
	cam := md.CameraPosForPlayerSide(faction.SideP1)
	require.GreaterOrEqual(t, centroidX, cam.RX, "P1 舰队中心在初始镜头左侧外")
	require.LessOrEqual(t, centroidX, cam.RX+viewWidth, "P1 舰队中心在初始镜头右侧外")
	require.GreaterOrEqual(t, centroidY, cam.RY, "P1 舰队中心在初始镜头上侧外")
	require.LessOrEqual(t, centroidY, cam.RY+viewHeight, "P1 舰队中心在初始镜头下侧外")
}
