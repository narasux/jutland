package aigen

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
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

// TestRepairSpecAddsASWEscortAgainstSubmarines 验证生成关卡缺反潜手段时会自动补一艘反潜舰。
// 场景：模型给 P2 一艘潜艇，却只给 P1 一艘无深弹的战列舰；玩家清完水面舰后无法击杀潜航艇。
// 预期：repairSpec 在 P1 编队里补入同国反潜舰（HasAntiSubWeapon），fixes 记录“反潜”，
// P2 潜艇保留；失败意味着 AI 生成关卡仍可能产出无解软锁。
// 覆盖：真实珍珠港地图 + nevada（美战列舰）对 i_168（日潜艇），repairSpec 后扫描双方编队。
func TestRepairSpecAddsASWEscortAgainstSubmarines(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	secondX, secondY := findSecondSeaCell(t, cfg, seaX, seaY)
	bb, ok := lookupShip("nevada")
	require.True(t, ok)
	require.Equal(t, objUnit.ShipTypeBattleShip, bb.Type)
	require.False(t, bb.Weapon.HasAntiSubWeapon)

	spec := missionSpec{
		MapName:   "pearl_harbor",
		InitFunds: 6000,
		InitShips: []shipSpec{
			{Name: "nevada", Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: 90, BelongSide: "P1"},
			{Name: "i_168", Pos: [2]float64{float64(secondX), float64(secondY)}, Rotation: 270, BelongSide: "P2"},
		},
	}
	fixes, err := repairSpec(&spec, Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
	})
	require.NoError(t, err)

	hasASW, hasSub := false, false
	for _, ship := range spec.InitShips {
		model, found := lookupShip(ship.Name)
		require.True(t, found)
		if ship.BelongSide == "P1" && model.Weapon.HasAntiSubWeapon {
			hasASW = true
		}
		if ship.BelongSide == "P2" && model.Type == objUnit.ShipTypeSubmarine {
			hasSub = true
		}
	}
	require.True(t, hasASW, "P1 没有反潜舰，生成关卡无法结束")
	require.True(t, hasSub, "P2 潜艇不应被修复流程丢弃")

	hasFix := false
	for _, fix := range fixes {
		if strings.Contains(fix, "反潜") {
			hasFix = true
		}
	}
	require.True(t, hasFix, "应记录补充反潜舰的修复说明")
}

// TestValidateSavedMissionRejectsSubmarinesWithoutASW 验证磁盘上的旧 AI 关卡也会被反潜校验挡掉。
// 场景：旧版生成器可能写出 P2 有潜艇、P1 只有战列舰的关卡；直接加载会让玩家清完水面舰后
// 无法击杀潜航艇。
// 预期：validateSavedMission 返回 errNoASW；把 P1 换成带深弹的驱逐舰后校验通过。
// 覆盖：真实珍珠港海格 + nevada/i_168 与 johnston/i_168 两种编成，调用 validateSavedMission。
func TestValidateSavedMissionRejectsSubmarinesWithoutASW(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	secondX, secondY := findSecondSeaCell(t, cfg, seaX, seaY)

	bad := metadata.MissionMetadata{
		Name:   "old_ai_mission",
		MapCfg: cfg,
		InitShips: []metadata.InitShipMetadata{
			{ShipName: "nevada", Pos: objPos.New(seaX, seaY), BelongSide: faction.SideP1},
			{ShipName: "i_168", Pos: objPos.New(secondX, secondY), BelongSide: faction.SideP2},
		},
	}
	require.ErrorIs(t, validateSavedMission(bad), errNoASW)

	good := bad
	good.InitShips = []metadata.InitShipMetadata{
		{ShipName: "johnston", Pos: objPos.New(seaX, seaY), BelongSide: faction.SideP1},
		{ShipName: "i_168", Pos: objPos.New(secondX, secondY), BelongSide: faction.SideP2},
	}
	require.NoError(t, validateSavedMission(good))
}
