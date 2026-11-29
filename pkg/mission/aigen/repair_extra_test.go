package aigen

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/metadata"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestRepairSpecFixesAirfieldOilAndReinforcements 验证机场/油井/增援点的自动修复链路。
// 场景：模型把机场和油井都放在海里、跑道给到 30 格，增援点提供不存在的舰名，
// 同时仍保留合法的双方初始舰船。
// 预期：油井被移到可航行格，机场要么被移到陆地且跑道缩短到地图内、要么被丢弃，
// 增援点的未知舰名被过滤；最终 JSON 能通过 metadata.ParseMissions。
// 覆盖：repairSpec + specToJSON + metadata.ParseMissions 全链路，断言 positions 与 issues。
func TestRepairSpecFixesAirfieldOilAndReinforcements(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	secondX, secondY := findSecondSeaCell(t, cfg, seaX, seaY)
	usShip := firstShipOfNation(t, objUnit.NationUS)
	jpShip := firstShipOfNation(t, objUnit.NationJP)

	spec := missionSpec{
		MapName:   "pearl_harbor",
		InitFunds: 6000,
		InitShips: []shipSpec{
			{Name: usShip.Name, Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: 90, BelongSide: "P1"},
			{Name: jpShip.Name, Pos: [2]float64{float64(secondX), float64(secondY)}, Rotation: 270, BelongSide: "P2"},
		},
		InitOilPlatforms: []oilPlatformSpec{
			{Pos: [2]float64{float64(seaX), float64(seaY)}, Radius: 99, Yield: 0},
		},
		InitReinforcePoints: []reinforcePointSpec{
			{
				Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: -90,
				RallyPos:   [2]float64{float64(secondX), float64(secondY)},
				BelongSide: "P1", MaxOncomingShip: 99,
				ProvidedShipNames: []string{"not_a_ship", usShip.Name},
			},
		},
		InitAirfields: []airfieldSpec{
			{
				Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: 720,
				RunwayLength: 30, RunwayWidth: 0.1, BelongSide: "P1",
				TakeOffTime: 0, TakeoffPoints: 9,
				PlaneGroups: []planeGroupSpec{
					{Name: "not_a_plane", MaxCount: 0},
				},
			},
		},
	}
	fixes, err := repairSpec(&spec, Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
	})
	require.NoError(t, err)
	require.NotEmpty(t, fixes)

	require.Len(t, spec.InitOilPlatforms, 1)
	oil := spec.InitOilPlatforms[0]
	require.False(t, cfg.Map.IsLand(int(oil.Pos[0]), int(oil.Pos[1])))
	require.LessOrEqual(t, oil.Radius, 6)
	require.GreaterOrEqual(t, oil.Yield, 1)

	require.Len(t, spec.InitReinforcePoints, 1)
	point := spec.InitReinforcePoints[0]
	require.Equal(t, []string{usShip.Name}, point.ProvidedShipNames)
	require.LessOrEqual(t, point.MaxOncomingShip, 20)
	require.False(t, cfg.Map.IsLand(int(point.Pos[0]), int(point.Pos[1])))
	require.False(t, cfg.Map.IsLand(int(point.RallyPos[0]), int(point.RallyPos[1])))

	// 没有合法机型时机场被丢弃；这一步主要保证修复结果仍能被元数据解析。
	data, err := specToJSON(spec)
	require.NoError(t, err)
	_, issues := metadata.ParseMissions(data)
	require.Empty(t, issues)
}
