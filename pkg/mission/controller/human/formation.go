package human

import (
	"math"
	"sort"

	"github.com/narasux/jutland/pkg/common/constants"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// groupMoveSpacing 返回多舰编队落点间距（格）：按最大舰长留出余量，
// 保证相邻舰船停在各自落点容差内时仍不会重叠。
func groupMoveSpacing(uids []string, ships map[string]*objUnit.BattleShip) float64 {
	maxLen := 0.0
	for _, uid := range uids {
		ship := ships[uid]
		if ship == nil {
			continue
		}
		maxLen = max(maxLen, ship.Length/constants.MapBlockSize)
	}
	return max(3, math.Ceil(maxLen+1))
}

// planGroupMoveTargets 为多选移动生成互不重叠的网格阵位。
// 单舰仍精确落在点击点；多舰按行列展开，避免旧实现 ±2 格随机落点堆在一起。
func planGroupMoveTargets(
	center objPos.MapPos, uids []string, ships map[string]*objUnit.BattleShip, mapCfg *mapcfg.MapCfg,
) map[string]objPos.MapPos {
	targets := make(map[string]objPos.MapPos, len(uids))
	if len(uids) == 0 {
		return targets
	}
	sorted := append([]string(nil), uids...)
	sort.Strings(sorted)
	if len(sorted) == 1 {
		targets[sorted[0]] = center
		return targets
	}
	spacing := groupMoveSpacing(sorted, ships)
	cols := int(math.Ceil(math.Sqrt(float64(len(sorted)))))
	rows := (len(sorted) + cols - 1) / cols
	originX := center.RX - float64(cols-1)/2*spacing
	originY := center.RY - float64(rows-1)/2*spacing
	// 靠近地图边缘时整体平移阵型，避免逐点夹取把多艘船压到同一角。
	if mapCfg != nil {
		minX, minY := 0.5, 0.5
		maxX, maxY := float64(mapCfg.Width)-0.5, float64(mapCfg.Height)-0.5
		if originX < minX {
			originX = minX
		}
		if originX+float64(cols-1)*spacing > maxX {
			originX = maxX - float64(cols-1)*spacing
		}
		if originY < minY {
			originY = minY
		}
		if originY+float64(rows-1)*spacing > maxY {
			originY = maxY - float64(rows-1)*spacing
		}
	}
	for idx, uid := range sorted {
		col, row := idx%cols, idx/cols
		target := objPos.NewR(originX+float64(col)*spacing, originY+float64(row)*spacing)
		if mapCfg != nil {
			target.EnsureBorder(float64(mapCfg.Width)-0.5, float64(mapCfg.Height)-0.5)
		}
		targets[uid] = target
	}
	return targets
}
