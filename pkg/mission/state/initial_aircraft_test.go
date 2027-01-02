package state

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestNewMissionStateAppliesDisableAllAircraft 验证 disableAllAircraft 对所有初始舰船与机场的航空器生效，不区分阵营。
// 场景：P1/P2 各有一艘福建舰和一座带 F4F-3 库存的机场，任务开启 disableAllAircraft。
// 预期：两艘航母的 Aircraft.Disable 均为 true；两座机场的 Disabled 与 Aircraft.Disable 均为 true；失败意味着任一初始基地仍能放开航空器。
// 覆盖：NewMissionStateWithMetadata 初始化双方航母与机场，遍历 Arena.Ships/Airfields 断言禁飞标记。
func TestNewMissionStateAppliesDisableAllAircraft(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	md := metadata.MissionMetadata{
		Name:     "disable-all-aircraft-state-test",
		Category: metadata.MissionCategoryTest,
		MapCfg:   &mapcfg.MapCfg{Width: 32, Height: 32},
		PlayerSides: []faction.Side{
			faction.SideP1,
			faction.SideP2,
		},
		InitShips: []metadata.InitShipMetadata{
			{ShipName: "fujian", Pos: objPos.New(8, 8), Rotation: 90, BelongSide: faction.SideP1},
			{ShipName: "fujian", Pos: objPos.New(24, 8), Rotation: 90, BelongSide: faction.SideP2},
		},
		InitAirfields: []metadata.InitAirfieldMetadata{
			{
				Pos: objPos.New(10, 20), Rotation: 90, RunwayLength: 4, RunwayWidth: 1,
				BelongSide: faction.SideP1, TakeOffTime: 1,
				PlaneGroups: []metadata.InitAirfieldGroupMetadata{
					{Name: "F4F-3", MaxCount: 2, InitCount: 2},
				},
			},
			{
				Pos: objPos.New(22, 20), Rotation: 90, RunwayLength: 4, RunwayWidth: 1,
				BelongSide: faction.SideP2, TakeOffTime: 1,
				PlaneGroups: []metadata.InitAirfieldGroupMetadata{
					{Name: "F4F-3", MaxCount: 2, InitCount: 2},
				},
			},
		},
		InitCameraPositions: map[faction.Side]objPos.MapPos{
			faction.SideP1: objPos.New(0, 0),
			faction.SideP2: objPos.New(12, 4),
		},
		DisableAllAircraft: true,
	}

	ms := NewMissionStateWithMetadata(md, faction.SideP1)
	require.Len(t, ms.Arena.Ships, 2)
	for _, ship := range ms.Arena.Ships {
		require.True(t, ship.Aircraft.HasPlane)
		require.True(t, ship.Aircraft.Disable, "ship %s aircraft should start disabled", ship.Uid)
	}
	require.Len(t, ms.Arena.Airfields, 2)
	for _, airfield := range ms.Arena.Airfields {
		require.True(t, airfield.Disabled, "airfield %s should start disabled", airfield.Uid)
		require.True(t, airfield.Aircraft.Disable, "airfield %s aircraft should start disabled", airfield.Uid)
	}
}
