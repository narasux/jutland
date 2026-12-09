package human

import (
	"testing"

	"github.com/stretchr/testify/require"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

func formationTestShip(uid string, length float64) *objUnit.BattleShip {
	return &objUnit.BattleShip{Uid: uid, Length: length, Width: 30}
}

// TestPlanGroupMoveTargetsSpreadsShips 验证多选移动按网格分配互不重叠的落点。
// 场景：4 艘 150m 驱逐舰选中同一点，点击点 (50,30)，地图 200x200。
// 预期：4 个落点互不相同，任意两点的横向/纵向间距至少为 3 格；重复调用结果一致。
// 失败说明多舰仍被塞到随机 ±2 格内，落点会重叠。
// 覆盖：planGroupMoveTargets 两次调用（UID 顺序相反），断言数量、去重、最小距离与确定性。
func TestPlanGroupMoveTargetsSpreadsShips(t *testing.T) {
	ships := map[string]*objUnit.BattleShip{
		"d": formationTestShip("d", 150),
		"a": formationTestShip("a", 150),
		"c": formationTestShip("c", 150),
		"b": formationTestShip("b", 150),
	}
	center := objPos.NewR(50, 30)
	mapCfg := &mapcfg.MapCfg{Width: 200, Height: 200}
	first := planGroupMoveTargets(center, []string{"a", "b", "c", "d"}, ships, mapCfg)
	second := planGroupMoveTargets(center, []string{"d", "c", "b", "a"}, ships, mapCfg)
	require.Len(t, first, 4)
	require.Equal(t, first, second, "targets must be deterministic regardless of selection order")

	points := make([]objPos.MapPos, 0, 4)
	for _, point := range first {
		points = append(points, point)
	}
	for i := 0; i < len(points); i++ {
		for j := i + 1; j < len(points); j++ {
			dx := points[i].RX - points[j].RX
			dy := points[i].RY - points[j].RY
			require.GreaterOrEqual(t, max(abs(dx), abs(dy)), 2.99, "formation slots must not overlap")
		}
	}
}

// TestPlanGroupMoveTargetsSingleShip 验证单舰移动仍精确使用点击点。
// 场景：只选 1 艘驱逐舰，点击 (50,30)。
// 预期：唯一落点就是点击点，不做编队展开。
// 覆盖：planGroupMoveTargets 单元素输入，断言落点等于 center。
func TestPlanGroupMoveTargetsSingleShip(t *testing.T) {
	ships := map[string]*objUnit.BattleShip{"a": formationTestShip("a", 150)}
	center := objPos.NewR(50, 30)
	targets := planGroupMoveTargets(center, []string{"a"}, ships, nil)
	require.Len(t, targets, 1)
	require.Equal(t, center, targets["a"])
}

// TestPlanGroupMoveTargetsScalesWithHullLength 验证落点间距随最大舰长放大。
// 场景：2 艘 300m 战列舰选中同一点，点击 (50,30)，地图 200x200。
// 预期：两个落点中心距至少 4 格，避免 2.34 格长的舰体在到达容差内重叠。
// 覆盖：planGroupMoveTargets 输入 2 艘长舰，断言两点间距 >= 4。
func TestPlanGroupMoveTargetsScalesWithHullLength(t *testing.T) {
	ships := map[string]*objUnit.BattleShip{
		"a": formationTestShip("a", 300),
		"b": formationTestShip("b", 300),
	}
	targets := planGroupMoveTargets(objPos.NewR(50, 30), []string{"a", "b"}, ships,
		&mapcfg.MapCfg{Width: 200, Height: 200})
	pa, pb := targets["a"], targets["b"]
	require.GreaterOrEqual(t, pa.Distance(pb), 3.99)
}

// TestPlanGroupMoveTargetsIgnoresUnselectedShips 验证编队间距只按选中舰船的最大舰长计算。
// 场景：选中 2 艘 150m 驱逐舰，舰队里另有一艘未选中的 320m 战列舰。
// 预期：两个落点间距仍是 3 格，不被未选中的大舰放大到 4 格。
// 失败说明编队间距扫描了全场舰船，玩家只选小船时也会被大舰撑开。
// 覆盖：planGroupMoveTargets 传入 3 艘船但只选 2 艘，断言两点中心距在 3 格附近。
func TestPlanGroupMoveTargetsIgnoresUnselectedShips(t *testing.T) {
	ships := map[string]*objUnit.BattleShip{
		"a":     formationTestShip("a", 150),
		"b":     formationTestShip("b", 150),
		"other": formationTestShip("other", 320),
	}
	targets := planGroupMoveTargets(objPos.NewR(50, 30), []string{"a", "b"}, ships,
		&mapcfg.MapCfg{Width: 200, Height: 200})
	pa, pb := targets["a"], targets["b"]
	require.InDelta(t, 3.0, pa.Distance(pb), 1e-9)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
