package state

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestNewMissionStateAppliesDisableAllWeapons 验证任务级 disableAllWeapons 会停用初始舰船的全部武器分组，同时保留逐组启用入口。
// 场景：带 disableAllWeapons 的最小任务让湘潭舰（拥有主炮、防空炮、鱼雷、火箭、导弹五类武器）与翻车鱼在开局生成。
// 预期：湘潭舰五类武器的分组禁用标记和各挂点 Disable 全为 true；EnableWeapon(MainGun) 后仅主炮组和主炮挂点恢复。
// 覆盖：NewMissionStateWithMetadata 初始化两艘舰；遍历五类武器分组，断言所有分组与挂点状态，并做一次单组启用对照。
func TestNewMissionStateAppliesDisableAllWeapons(t *testing.T) {
	md := metadata.MissionMetadata{
		Name:     "disable-all-weapons-state-test",
		Category: metadata.MissionCategoryTest,
		MapCfg:   &mapcfg.MapCfg{Width: 24, Height: 24},
		PlayerSides: []faction.Side{
			faction.SideP1,
			faction.SideP2,
		},
		InitShips: []metadata.InitShipMetadata{
			{ShipName: "xiangtan", Pos: objPos.New(10, 10), Rotation: 90, BelongSide: faction.SideP1},
			{ShipName: "molamola", Pos: objPos.New(18, 10), Rotation: 90, BelongSide: faction.SideP2},
		},
		InitCameraPositions: map[faction.Side]objPos.MapPos{
			faction.SideP1: objPos.New(0, 0),
			faction.SideP2: objPos.New(12, 4),
		},
		DisableAllWeapons: true,
	}

	ms := NewMissionStateWithMetadata(md, faction.SideP1)
	var xiangtan *objUnit.BattleShip
	for _, ship := range ms.Arena.Ships {
		if ship.Name == "xiangtan" {
			xiangtan = ship
		}
	}
	require.NotNil(t, xiangtan)

	w := &xiangtan.Weapon
	require.True(t, w.MainGunDisabled)
	require.True(t, w.AntiAircraftGunDisabled)
	require.True(t, w.TorpedoDisabled)
	require.True(t, w.RocketDisabled)
	require.True(t, w.MissileDisabled)
	for _, guns := range [][]*objUnit.Gun{w.MainGuns, w.AntiAircraftGuns} {
		require.NotEmpty(t, guns)
		for _, gun := range guns {
			require.True(t, gun.Disable)
		}
	}
	for _, launcher := range w.Torpedoes {
		require.True(t, launcher.Disable)
	}
	for _, launcher := range w.Rockets {
		require.True(t, launcher.Disable)
	}
	for _, launcher := range w.Missiles {
		require.True(t, launcher.Disable)
	}

	xiangtan.EnableWeapon(objUnit.WeaponTypeMainGun)
	require.False(t, w.MainGunDisabled)
	for _, gun := range w.MainGuns {
		require.False(t, gun.Disable)
	}
	require.True(t, w.AntiAircraftGunDisabled)
	require.True(t, w.TorpedoDisabled)
	require.True(t, w.RocketDisabled)
	require.True(t, w.MissileDisabled)
}
