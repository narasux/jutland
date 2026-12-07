package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestUSCapitalShipsCarryFloatplaneScouts 验证美国主力舰能弹射水上侦察机，保障「从战舰起飞飞机侦察」。
// 场景：开启迷雾设置后加载 PearlHarbor1941（SideP1），遍历 HumanAlpha 且 HasPlane 的舰船，要求 SearchStock≥searchMinStock=2。
// 预期：每艘可派机舰船的 TakeOffSearch 返回非 nil，机型 Type=PlaneTypeScout，SightRange≥SightRangeScout=36；checked>0。
// 覆盖：ShipAircraft.SearchStock/TakeOffSearch 的保留甲板库存规则（起飞后还要留一架）与侦察机视距。
func TestUSCapitalShipsCarryFloatplaneScouts(t *testing.T) {
	useFogSettings(t)
	m := New("PearlHarbor1941", faction.SideP1)

	checked := 0
	for _, ship := range m.state.Arena.Ships {
		if ship.BelongPlayer != faction.HumanAlpha || !ship.Aircraft.HasPlane {
			continue
		}
		checked++
		if ship.Aircraft.SearchStock() < 2 {
			t.Errorf("%s 的搜索库存只有 %d，派不出侦察机", ship.Name, ship.Aircraft.SearchStock())
			continue
		}
		plane := ship.Aircraft.TakeOffSearch(ship)
		if plane == nil {
			t.Errorf("%s 起飞搜索机失败", ship.Name)
			continue
		}
		if plane.Type != objUnit.PlaneTypeScout {
			t.Errorf("%s 派出的 %s 不是侦察机，type=%s", ship.Name, plane.Name, plane.Type)
		}
		if plane.SightRange < objUnit.SightRangeScout {
			t.Errorf("%s 的 %s 视距只有 %.0f", ship.Name, plane.Name, plane.SightRange)
		}
	}
	if checked == 0 {
		t.Fatal("珍珠港关卡里没有可派侦察机的美国主力舰")
	}
}
