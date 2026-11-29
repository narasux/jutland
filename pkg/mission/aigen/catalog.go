package aigen

import (
	"fmt"
	"sort"
	"strings"

	_ "github.com/narasux/jutland/pkg/mission/object/initialize" // 保证 ShipMap / PlaneMap 已加载
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// nationOptions 是生成界面可选的国家；special 为科幻/特殊单位，不参与常规关卡生成。
var nationOptions = []objUnit.Nation{
	objUnit.NationCN,
	objUnit.NationSU,
	objUnit.NationUS,
	objUnit.NationDE,
	objUnit.NationUK,
	objUnit.NationFR,
	objUnit.NationJP,
	objUnit.NationIT,
}

// NationOptions 返回生成界面可选国家。
func NationOptions() []objUnit.Nation {
	out := make([]objUnit.Nation, len(nationOptions))
	copy(out, nationOptions)
	return out
}

// nationEnglishName 提示词里使用英文国名，避免跟随界面语言漂移。
func nationEnglishName(nation objUnit.Nation) string {
	switch nation {
	case objUnit.NationCN:
		return "China"
	case objUnit.NationSU:
		return "Soviet Union"
	case objUnit.NationUS:
		return "United States"
	case objUnit.NationDE:
		return "Germany"
	case objUnit.NationUK:
		return "United Kingdom"
	case objUnit.NationFR:
		return "France"
	case objUnit.NationJP:
		return "Japan"
	case objUnit.NationIT:
		return "Italy"
	default:
		return string(nation)
	}
}

// mapGridText 把地图压缩成块状地形图：'#' 陆地/海岸，'s' 浅海，'.' 深海/开阔海。
// block=4 时 128x192 地图输出 32x48，控制在 1.5KB 左右。
func mapGridText(cfg *mapcfg.MapCfg) string {
	const block = 4
	var b strings.Builder
	for by := 0; by < cfg.Height; by += block {
		for bx := 0; bx < cfg.Width; bx += block {
			land, shallow, total := 0, 0, 0
			for y := by; y < by+block && y < cfg.Height; y++ {
				for x := bx; x < bx+block && x < cfg.Width; x++ {
					chr := cfg.Map.Get(x, y)
					total++
					switch chr {
					case mapcfg.ChrLand, mapcfg.ChrCoast:
						land++
					case mapcfg.ChrShallow:
						shallow++
					}
				}
			}
			switch {
			case total == 0:
				b.WriteByte('.')
			case land*2 >= total:
				b.WriteByte('#')
			case shallow > total/2:
				b.WriteByte('s')
			default:
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// shipCatalogLines 输出指定国家的舰船目录，按名称排序保证 prompt 稳定。
func shipCatalogLines(nations []objUnit.Nation) []string {
	allowed := map[objUnit.Nation]bool{}
	for _, n := range nations {
		allowed[n] = true
	}
	names := make([]string, 0, len(objUnit.ShipMap))
	for name := range objUnit.ShipMap {
		names = append(names, name)
	}
	sort.Strings(names)
	lines := make([]string, 0, len(names))
	for _, name := range names {
		ship := objUnit.ShipMap[name]
		if !allowed[ship.Nation] {
			continue
		}
		lines = append(lines, fmt.Sprintf(
			"- %s | %s | %s | %d | %.0fm | %.0ft | cost %d",
			ship.Name, ship.Nation, ship.TypeAbbr, ship.Year, ship.Length, ship.Tonnage, ship.FundsCost,
		))
	}
	return lines
}

// planeCatalogLines 输出指定国家的机型目录。
func planeCatalogLines(nations []objUnit.Nation) []string {
	allowed := map[objUnit.Nation]bool{}
	for _, n := range nations {
		allowed[n] = true
	}
	names := make([]string, 0, len(objUnit.PlaneMap))
	for name := range objUnit.PlaneMap {
		names = append(names, name)
	}
	sort.Strings(names)
	lines := make([]string, 0, len(names))
	for _, name := range names {
		plane := objUnit.PlaneMap[name]
		if !allowed[plane.Nation] {
			continue
		}
		lines = append(lines, fmt.Sprintf(
			"- %s | %s | %s | %d | cost %d",
			plane.Name, plane.Nation, plane.TypeAbbr, plane.Year, plane.FundsCost,
		))
	}
	return lines
}
