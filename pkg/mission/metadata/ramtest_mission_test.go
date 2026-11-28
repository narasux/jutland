package metadata

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
)

// TestRamTestReinforcePointClearsFleetClickRadius 验证撞击测试场的增援点退到舰队左后方，不会抢走选船的点击。
// 场景：主地图左键点击距增援点 3 格内会优先判定为增援点（updateRallyLineClick），
// P1 初始舰停在 x=92，增援点原来贴在 (88, 50)，框选舰队左侧时经常误触。
// 预期：P1 增援点与最近 P1 初始舰中心的距离 ≥8 格（当前 (82, 50)～(92, 50) 为 10 格），
// 且增援点所在格不是陆地；失败说明增援点又被挪回舰队旁边，选船时会误选增援点。
// 覆盖：Get("RamTest") 的 InitReinforcePoints / InitShips / MapCfg，逐个算欧氏距离取最小值，
// 断言 3 格判定圈之外还有 5 格余量，并校验增援点不在陆地。
func TestRamTestReinforcePointClearsFleetClickRadius(t *testing.T) {
	const minClearance = 8.0

	md := Get("RamTest")

	points := 0
	for _, rp := range md.InitReinforcePoints {
		if rp.BelongSide != faction.SideP1 {
			continue
		}
		points++
		require.False(
			t, md.MapCfg.Map.IsLand(rp.Pos.MX, rp.Pos.MY),
			"增援点 %v 落在陆地上", rp.Pos,
		)
		nearest := math.Inf(1)
		for _, init := range md.InitShips {
			if init.BelongSide != faction.SideP1 {
				continue
			}
			nearest = math.Min(nearest, rp.Pos.Distance(init.Pos))
		}
		require.GreaterOrEqual(
			t, nearest, minClearance,
			"增援点距最近 P1 初始舰太近，点击判定圈会抢走选船操作",
		)
	}
	require.Equal(t, 1, points, "RamTest 应有一个 P1 增援点")
}
