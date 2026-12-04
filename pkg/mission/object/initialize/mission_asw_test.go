package initialize

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestMissionsWithSubmarinesGiveOpponentASW 验证有潜艇的关卡不会让对手完全无法反潜。
// 场景：潜艇只有声呐点亮后才可被深弹/反潜鱼雷命中；若一方有潜艇而另一方没有任何
// 反潜舰、反潜增援或反潜飞机，玩家清完水面舰后会卡在最后一条潜航艇上。
// 预期：除脚本化教学关外，任一方初始/增援名单含潜艇时，对方必须在初始舰、增援舰或
// 机场机队里至少有一种 HasAntiSubWeapon 的手段；失败意味着该关存在无解软锁。
// 覆盖：遍历 metadata.AllMissions()，分别扫描 InitShips、InitReinforcePoints 和
// InitAirfields.PlaneGroups；教学关因胜利条件由脚本控制而跳过。
func TestMissionsWithSubmarinesGiveOpponentASW(t *testing.T) {
	for _, name := range metadata.AllMissions() {
		md := metadata.Get(name)
		if md.Category == metadata.MissionCategoryTutorial {
			continue
		}
		for _, side := range []faction.Side{faction.SideP1, faction.SideP2} {
			enemy := faction.SideP1
			if side == faction.SideP1 {
				enemy = faction.SideP2
			}
			if !missionSideHasSubmarines(md, side) {
				continue
			}
			require.True(t, missionSideHasASW(md, enemy),
				"关卡 %q：%s 有潜艇，但 %s 没有任何反潜手段", name, side, enemy)
		}
	}
}

func missionSideHasSubmarines(md metadata.MissionMetadata, side faction.Side) bool {
	for _, ship := range md.InitShips {
		if ship.BelongSide == side && isSubmarineName(ship.ShipName) {
			return true
		}
	}
	for _, point := range md.InitReinforcePoints {
		if point.BelongSide != side {
			continue
		}
		for _, name := range point.ProvidedShipNames {
			if isSubmarineName(name) {
				return true
			}
		}
	}
	return false
}

func missionSideHasASW(md metadata.MissionMetadata, side faction.Side) bool {
	for _, ship := range md.InitShips {
		if ship.BelongSide == side && isASWShipName(ship.ShipName) {
			return true
		}
	}
	for _, point := range md.InitReinforcePoints {
		if point.BelongSide != side {
			continue
		}
		for _, name := range point.ProvidedShipNames {
			if isASWShipName(name) {
				return true
			}
		}
	}
	for _, field := range md.InitAirfields {
		if field.BelongSide != side {
			continue
		}
		for _, group := range field.PlaneGroups {
			if plane, ok := objUnit.PlaneMap[group.Name]; ok && plane.HasAntiSubWeapon() {
				return true
			}
		}
	}
	return false
}

func isSubmarineName(name string) bool {
	ship, ok := objUnit.ShipMap[name]
	return ok && ship.Type == objUnit.ShipTypeSubmarine
}

func isASWShipName(name string) bool {
	ship, ok := objUnit.ShipMap[name]
	return ok && ship.Weapon.HasAntiSubWeapon
}
