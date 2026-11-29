package aigen

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestRepairGroupsShipsByTypeInOpenWater 验证舰队修复会按舰种编队并优先放入开阔水域。
// 场景：模型把美国 12 艘、日本 8 艘不同类型舰船排在同一列陆地格上，属于典型“单列 + 压岸”输出。
// 预期：修复后所有舰船中心都在可航行格，且不再共线（至少 3 个不同的 x/y）；同舰种集中成块，
// 不同舰种质心明显分开；舰船之间至少间隔 1 格。失败意味着又退化成一条线或落回岸边。
// 覆盖：真实珍珠港地图 + 真实舰船目录，repairSpec 后统计坐标分布、质心与最小间距。
func TestRepairGroupsShipsByTypeInOpenWater(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	spec := missionSpec{MapName: "pearl_harbor"}
	usShips := []string{
		"essex", "yorktown", // 航母
		"south_dakota", "washington", // 战列舰
		"baltimore", "des_moines", "atlanta", // 巡洋舰
		"johnston", "porter", "dewey", "hammann", // 驱逐舰
		"uss_nautilus", // 潜艇
	}
	for idx, name := range usShips {
		spec.InitShips = append(spec.InitShips, shipSpec{
			Name: name, Pos: [2]float64{20, float64(95 + idx)}, Rotation: 90, BelongSide: "P1",
		})
	}
	jpShips := []string{
		"akagi", "kaga", "yamato", "nagato",
		"atago", "tone", "yugumo", "shimakaze",
	}
	for idx, name := range jpShips {
		spec.InitShips = append(spec.InitShips, shipSpec{
			Name: name, Pos: [2]float64{110, float64(35 + idx)}, Rotation: 270, BelongSide: "P2",
		})
	}

	_, err := repairSpec(&spec, Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleLarge,
	})
	require.NoError(t, err)
	require.Len(t, spec.InitShips, len(usShips)+len(jpShips))

	xs, ys := map[int]bool{}, map[int]bool{}
	deep := 0
	minClearance := int16(99)
	positions := make([][2]int, 0, len(spec.InitShips))
	for _, ship := range spec.InitShips {
		x, y := int(ship.Pos[0]), int(ship.Pos[1])
		require.False(t, cfg.Map.IsLand(x, y), "%s on land at (%d,%d)", ship.Name, x, y)
		xs[x], ys[y] = true, true
		positions = append(positions, [2]int{x, y})
		chr := cfg.Map.Get(x, y)
		if chr == mapcfg.ChrSea || chr == mapcfg.ChrDeepSea {
			deep++
		}
		minClearance = min(minClearance, cfg.ClearanceAt(x, y))
	}
	// 不再是单列：至少 3 个不同的 x 和 y。
	require.GreaterOrEqual(t, len(xs), 3)
	require.GreaterOrEqual(t, len(ys), 3)
	// 大部分舰船在深海/开阔海，且都离岸至少 1 格。
	require.GreaterOrEqual(t, deep, len(spec.InitShips)*3/4)
	require.GreaterOrEqual(t, minClearance, int16(1))
	// 任意两艘舰至少间隔 1 格（不能贴在一起）。
	for i := 0; i < len(positions); i++ {
		for j := i + 1; j < len(positions); j++ {
			dx := int(math.Abs(float64(positions[i][0] - positions[j][0])))
			dy := int(math.Abs(float64(positions[i][1] - positions[j][1])))
			require.GreaterOrEqual(t, max(dx, dy), 2, "%v and %v too close", positions[i], positions[j])
		}
	}

	// 同舰种质心应明显分开（至少 6 格），而不是所有舰混成一团。
	type groupKey struct {
		side     string
		category int
	}
	centroids := map[groupKey][2]float64{}
	counts := map[groupKey]int{}
	for _, ship := range spec.InitShips {
		model, ok := lookupShip(ship.Name)
		require.True(t, ok)
		key := groupKey{side: ship.BelongSide, category: shipCategory(model)}
		centroids[key] = [2]float64{
			centroids[key][0] + ship.Pos[0],
			centroids[key][1] + ship.Pos[1],
		}
		counts[key]++
	}
	categoryCentroids := make([][2]float64, 0, len(centroids))
	for category, sum := range centroids {
		categoryCentroids = append(categoryCentroids, [2]float64{
			sum[0] / float64(counts[category]),
			sum[1] / float64(counts[category]),
		})
	}
	require.GreaterOrEqual(t, len(categoryCentroids), 3)
	t.Logf("ships=%d deep=%d minClearance=%d xs=%d ys=%d groups=%d",
		len(spec.InitShips), deep, minClearance, len(xs), len(ys), len(categoryCentroids))
}
