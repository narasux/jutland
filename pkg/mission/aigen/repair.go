package aigen

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/narasux/jutland/pkg/mission/metadata"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

const (
	// 自动修复时最多向外搜索多少格寻找可航行/陆地格。
	repairSearchRadius = 40
	// 关卡内部名的时间格式。
	missionNameTimeFormat = "20060102_150405"
)

type repairer struct {
	mapCfg   *mapcfg.MapCfg
	ally     objUnit.Nation
	enemy    objUnit.Nation
	minShips int
	maxShips int
	fixes    []string
}

func (r *repairer) fix(format string, args ...any) {
	r.fixes = append(r.fixes, fmt.Sprintf(format, args...))
}

// repairSpec 校验并自动修复模型输出：把落陆单位吸附到最近可航行格、丢弃未知单位、
// 重算相机、收敛数值范围。无法修复的问题（例如某一方完全没有舰船）返回错误，由调用方重试。
func repairSpec(spec *missionSpec, opts Options) ([]string, error) {
	mapCfg := mapcfg.GetByName(opts.MapName)
	if mapCfg == nil {
		return nil, fmt.Errorf("map %q not found", opts.MapName)
	}
	ally, err := normalizeNation(opts.AllyNation)
	if err != nil {
		return nil, err
	}
	enemy, err := normalizeNation(opts.EnemyNation)
	if err != nil {
		return nil, err
	}
	scale := opts.Scale
	if !scale.Valid() {
		scale = ScaleMedium
	}
	minShips, maxShips := scale.ShipRange()
	r := &repairer{
		mapCfg: mapCfg, ally: ally, enemy: enemy,
		minShips: minShips, maxShips: maxShips,
	}

	spec.Category = "ai"
	spec.MapName = opts.MapName
	if spec.InitFunds < 1000 || spec.InitFunds > 50000 {
		funds := min(max(spec.InitFunds, 5000), 30000)
		r.fix("初始资金 %d 超出范围，改为 %d", spec.InitFunds, funds)
		spec.InitFunds = funds
	}

	r.repairShips(spec)
	counts := map[string]int{}
	for _, ship := range spec.InitShips {
		counts[ship.BelongSide]++
	}
	if counts["P1"] == 0 || counts["P2"] == 0 {
		return nil, fmt.Errorf("双方都必须有初始舰船（P1=%d, P2=%d）", counts["P1"], counts["P2"])
	}
	if counts["P1"] < r.minShips || counts["P2"] < r.minShips {
		r.fix(
			"每方舰船少于所选规模的 %d 艘（P1=%d, P2=%d），仍按可玩关卡保留",
			r.minShips, counts["P1"], counts["P2"],
		)
	}

	r.repairCamera(spec)
	r.repairReinforcePoints(spec)
	r.repairOilPlatforms(spec)
	r.repairAirfields(spec)
	r.repairTexts(spec)

	spec.MaxShipCount = len(spec.InitShips)
	spec.Name = uniqueMissionName()
	return r.fixes, nil
}

// fleetEntry 是过滤后准备编队的舰船。
type fleetEntry struct {
	model    *objUnit.BattleShip
	spec     shipSpec
	category int
}

const (
	// shipFormationSpacing 是同一编队内相邻舰船的格数。
	shipFormationSpacing = 3
	// shipGroupGap 是不同舰种编队之间的最小格数。
	shipGroupGap = 12
)

func (r *repairer) repairShips(spec *missionSpec) {
	perSide := map[string][]fleetEntry{}
	for _, ship := range spec.InitShips {
		side := normalizeSide(ship.BelongSide)
		if side == "" {
			r.fix("丢弃阵营为 %q 的舰船 %q", ship.BelongSide, ship.Name)
			continue
		}
		model, ok := lookupShip(ship.Name)
		if !ok {
			r.fix("丢弃目录中不存在的舰船 %q", ship.Name)
			continue
		}
		wantNation := r.ally
		if side == "P2" {
			wantNation = r.enemy
		}
		if model.Nation != wantNation {
			r.fix("丢弃 %s 方不属于 %s 的舰船 %q（%s）", side, wantNation, model.Name, model.Nation)
			continue
		}
		if len(perSide[side]) >= r.maxShips {
			r.fix("丢弃超出规模的 %s 方舰船 %q", side, model.Name)
			continue
		}
		perSide[side] = append(perSide[side], fleetEntry{
			model: model,
			spec: shipSpec{
				Name:       model.Name,
				Pos:        [2]float64{ship.Pos[0], ship.Pos[1]},
				Rotation:   normalizeRotation(ship.Rotation),
				BelongSide: side,
			},
			category: shipCategory(model),
		})
	}
	// 一方没有舰船时无法编队；保留双方实际数量，交给 repairSpec 统一报错并触发重试。
	if len(perSide["P1"]) == 0 || len(perSide["P2"]) == 0 {
		out := make([]shipSpec, 0, len(spec.InitShips))
		for _, side := range []string{"P1", "P2"} {
			for _, entry := range perSide[side] {
				out = append(out, entry.spec)
			}
		}
		spec.InitShips = out
		return
	}

	r.ensureSubmarineCounter(spec, perSide)

	anchors := map[string][2]int{}
	for _, side := range []string{"P1", "P2"} {
		anchors[side] = r.fleetAnchor(perSide[side])
	}
	used := map[[2]int]bool{}
	out := make([]shipSpec, 0, len(spec.InitShips))
	for _, side := range []string{"P1", "P2"} {
		out = append(out, r.layoutFleet(side, perSide[side], anchors[side], used)...)
	}
	spec.InitShips = out
}

// shipCategory 把舰船归入编队类别：航母、战列舰、巡洋舰、驱逐舰、护卫舰、鱼雷艇、潜艇、辅助。
func shipCategory(model *objUnit.BattleShip) int {
	switch model.TypeAbbr {
	case "CV", "CVL", "CVE":
		return 0
	case "BB", "BC":
		return 1
	case "CA", "CL", "CB":
		return 2
	case "DD", "DE":
		return 3
	case "FF":
		return 4
	case "PT":
		return 5
	case "SS", "SSN", "SSB":
		return 6
	}
	switch model.Type {
	case objUnit.ShipTypeAircraftCarrier, objUnit.ShipTypeAmphibs:
		return 0
	case objUnit.ShipTypeBattleShip:
		return 1
	case objUnit.ShipTypeCruiser:
		return 2
	case objUnit.ShipTypeDestroyer:
		return 3
	case objUnit.ShipTypeFrigate:
		return 4
	case objUnit.ShipTypeTorpedoBoat:
		return 5
	case objUnit.ShipTypeSubmarine:
		return 6
	}
	return 7
}

// fleetAnchor 以 AI 给出的舰队质心为基准，就近找一片开阔水域作为编队中心。
func (r *repairer) fleetAnchor(entries []fleetEntry) [2]int {
	sumX, sumY := 0, 0
	for _, entry := range entries {
		x, y := clampCell(r.mapCfg, entry.spec.Pos[0], entry.spec.Pos[1])
		sumX += x
		sumY += y
	}
	center := [2]int{sumX / len(entries), sumY / len(entries)}
	return r.findOpenWater(center, 60)
}

// findOpenWater 在给定范围内找适合展开舰队的锚点：优先深水、离岸远、周围有足够开阔水域，
// 同时尽量靠近 AI 给出的舰队质心。
func (r *repairer) findOpenWater(center [2]int, maxRadius int) [2]int {
	best := center
	bestScore := math.Inf(-1)
	for radius := 0; radius <= maxRadius; radius++ {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if max(abs(dx), abs(dy)) != radius {
					continue
				}
				x, y := center[0]+dx, center[1]+dy
				if x < 0 || y < 0 || x >= r.mapCfg.Width || y >= r.mapCfg.Height {
					continue
				}
				if r.mapCfg.Map.IsLand(x, y) {
					continue
				}
				score := r.waterQuality(x, y)*1.2 +
					r.openWaterRatio(x, y, 10)*60 -
					float64(radius)*0.2
				if score > bestScore {
					best, bestScore = [2]int{x, y}, score
				}
			}
		}
	}
	return best
}

// openWaterRatio 返回以 (x,y) 为中心、边长为 2*radius+1 的方块里可航行格占比。
func (r *repairer) openWaterRatio(x, y, radius int) float64 {
	total, water := 0, 0
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= r.mapCfg.Width || ny >= r.mapCfg.Height {
				continue
			}
			total++
			if !r.mapCfg.Map.IsLand(nx, ny) {
				water++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(water) / float64(total)
}

// waterQuality 评价可航行格：深海/开阔海优于浅海，离岸越远越好。
func (r *repairer) waterQuality(x, y int) float64 {
	chr := r.mapCfg.Map.Get(x, y)
	if chr == mapcfg.ChrLand || chr == mapcfg.ChrCoast {
		return -1
	}
	clearance := float64(min(r.mapCfg.ClearanceAt(x, y), 6))
	score := clearance * 3
	if chr == mapcfg.ChrSea || chr == mapcfg.ChrDeepSea {
		score += 10
	}
	return score
}

// layoutFleet 把一方的舰船按舰种分组，每组排成二维块状编队，再整体贴在锚点附近。
// 单行/单列只可能出现在 1~2 艘的小编队里，不会再出现整支舰队排成一条线。
func (r *repairer) layoutFleet(
	side string, entries []fleetEntry, anchor [2]int, used map[[2]int]bool,
) []shipSpec {
	categoryShips := map[int][]fleetEntry{}
	for _, entry := range entries {
		categoryShips[entry.category] = append(categoryShips[entry.category], entry)
	}
	categories := make([]int, 0, len(categoryShips))
	for category := range categoryShips {
		categories = append(categories, category)
	}
	sort.Ints(categories)

	type block struct {
		category int
		entries  []fleetEntry
		cols     int
		w, h     float64
	}
	blocks := make([]block, 0, len(categories))
	for _, category := range categories {
		ships := categoryShips[category]
		cols := blockColumns(len(ships))
		rows := (len(ships) + cols - 1) / cols
		blocks = append(blocks, block{
			category: category,
			entries:  ships,
			cols:     cols,
			w:        float64((cols - 1) * shipFormationSpacing),
			h:        float64((rows - 1) * shipFormationSpacing),
		})
	}

	groupsPerRow := max(1, int(math.Ceil(math.Sqrt(float64(len(blocks))))))
	rows := (len(blocks) + groupsPerRow - 1) / groupsPerRow
	rowWidths := make([]float64, rows)
	rowHeights := make([]float64, rows)
	for row := 0; row < rows; row++ {
		width := 0.0
		height := 0.0
		count := 0
		for idx := row * groupsPerRow; idx < min((row+1)*groupsPerRow, len(blocks)); idx++ {
			if count > 0 {
				width += shipGroupGap
			}
			width += blocks[idx].w
			height = max(height, blocks[idx].h)
			count++
		}
		rowWidths[row] = width
		rowHeights[row] = height
	}
	totalH := 0.0
	for row := 0; row < rows; row++ {
		if row > 0 {
			totalH += shipGroupGap
		}
		totalH += rowHeights[row]
	}

	out := make([]shipSpec, 0, len(entries))
	originY := float64(anchor[1]) - totalH/2
	for row := 0; row < rows; row++ {
		blockX := float64(anchor[0]) - rowWidths[row]/2
		for idx := row * groupsPerRow; idx < min((row+1)*groupsPerRow, len(blocks)); idx++ {
			item := blocks[idx]
			for shipIdx, entry := range item.entries {
				col := shipIdx % item.cols
				line := shipIdx / item.cols
				want := [2]int{
					int(math.Round(blockX)) + col*shipFormationSpacing,
					int(math.Round(originY)) + line*shipFormationSpacing,
				}
				pos, ok := r.placeShip(entry.model, entry.spec.Rotation, want, used)
				if !ok {
					r.fix("丢弃无处停放的舰船 %q", entry.model.Name)
					continue
				}
				used[pos] = true
				out = append(out, shipSpec{
					Name:       entry.model.Name,
					Pos:        [2]float64{float64(pos[0]), float64(pos[1])},
					Rotation:   entry.spec.Rotation,
					BelongSide: side,
				})
			}
			blockX += item.w + shipGroupGap
		}
		originY += rowHeights[row] + shipGroupGap
	}
	r.fix("按舰种将 %s 的 %d 艘舰编成 %d 个编队", side, len(entries), len(blocks))
	return out
}

// blockColumns 决定一个舰种编队用几列：小船队单列，大队队铺成 2~3 列。
func blockColumns(count int) int {
	switch {
	case count >= 7:
		return 3
	case count >= 3:
		return 2
	default:
		return 1
	}
}

// placeShip 在期望位置附近找水况与距离平衡最好的格子：
// 允许为深水偏移几格，但距离惩罚足够大，避免整个编队被吸到同一片水域。
func (r *repairer) placeShip(
	model *objUnit.BattleShip, rotation float64, want [2]int, used map[[2]int]bool,
) ([2]int, bool) {
	best := [2]int{}
	bestScore := math.Inf(-1)
	found := false
	for radius := 0; radius <= repairSearchRadius; radius++ {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if max(abs(dx), abs(dy)) != radius {
					continue
				}
				x, y := want[0]+dx, want[1]+dy
				if x < 0 || y < 0 || x >= r.mapCfg.Width || y >= r.mapCfg.Height {
					continue
				}
				if r.mapCfg.Map.IsLand(x, y) || used[[2]int{x, y}] || hasNeighborShip(used, x, y) {
					continue
				}
				if objUnit.HullLandOverlapSamples(
					r.mapCfg, objPos.New(x, y), rotation, model.Length,
				) != 0 {
					continue
				}
				score := r.waterQuality(x, y) - float64(radius)*2.0
				if score > bestScore {
					best, bestScore = [2]int{x, y}, score
					found = true
				}
			}
		}
	}
	if found {
		return best, true
	}
	// 兜底：放宽邻舰间距，但仍要可航行且舰体不压岸。
	for radius := 0; radius <= repairSearchRadius; radius++ {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if max(abs(dx), abs(dy)) != radius {
					continue
				}
				x, y := want[0]+dx, want[1]+dy
				if x < 0 || y < 0 || x >= r.mapCfg.Width || y >= r.mapCfg.Height {
					continue
				}
				if r.mapCfg.Map.IsLand(x, y) || used[[2]int{x, y}] {
					continue
				}
				if objUnit.HullLandOverlapSamples(
					r.mapCfg, objPos.New(x, y), rotation, model.Length,
				) != 0 {
					continue
				}
				return [2]int{x, y}, true
			}
		}
	}
	return [2]int{}, false
}

// hasNeighborShip 检查 8 邻域是否已有舰船，避免狭窄水道里挤成一堆。
func hasNeighborShip(used map[[2]int]bool, x, y int) bool {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			if used[[2]int{x + dx, y + dy}] {
				return true
			}
		}
	}
	return false
}

func (r *repairer) repairCamera(spec *missionSpec) {
	centroids := map[string][2]int{
		"P1": {r.mapCfg.Width / 2, r.mapCfg.Height / 2},
		"P2": {r.mapCfg.Width / 2, r.mapCfg.Height / 2},
	}
	sums := map[string][2]int{}
	counts := map[string]int{}
	for _, ship := range spec.InitShips {
		sums[ship.BelongSide] = [2]int{
			sums[ship.BelongSide][0] + int(math.Round(ship.Pos[0])),
			sums[ship.BelongSide][1] + int(math.Round(ship.Pos[1])),
		}
		counts[ship.BelongSide]++
	}
	for side, count := range counts {
		if count > 0 {
			centroids[side] = [2]int{
				int(math.Round(float64(sums[side][0]) / float64(count))),
				int(math.Round(float64(sums[side][1]) / float64(count))),
			}
		}
	}
	old := spec.InitCameraPos
	spec.InitCameraPos = [2][2]float64{
		{float64(centroids["P1"][0]), float64(centroids["P1"][1])},
		{float64(centroids["P2"][0]), float64(centroids["P2"][1])},
	}
	if old != spec.InitCameraPos {
		r.fix("按双方舰队质心重算初始镜头")
	}
}

func (r *repairer) repairReinforcePoints(spec *missionSpec) {
	out := make([]reinforcePointSpec, 0, len(spec.InitReinforcePoints))
	for _, point := range spec.InitReinforcePoints {
		side := normalizeSide(point.BelongSide)
		if side == "" {
			r.fix("丢弃阵营无效的增援点")
			continue
		}
		names := r.filterShipNames(side, point.ProvidedShipNames)
		if len(names) == 0 {
			r.fix("丢弃没有可用购舰列表的增援点")
			continue
		}
		px, py := r.nearestWater(point.Pos[0], point.Pos[1])
		rx, ry := r.nearestWater(point.RallyPos[0], point.RallyPos[1])
		out = append(out, reinforcePointSpec{
			Pos:               [2]float64{float64(px), float64(py)},
			Rotation:          normalizeRotation(point.Rotation),
			RallyPos:          [2]float64{float64(rx), float64(ry)},
			BelongSide:        side,
			MaxOncomingShip:   clampInt(point.MaxOncomingShip, 1, 20, 10),
			ProvidedShipNames: names,
		})
	}
	spec.InitReinforcePoints = out
}

func (r *repairer) filterShipNames(side string, names []string) []string {
	wantNation := r.ally
	if side == "P2" {
		wantNation = r.enemy
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		model, ok := lookupShip(name)
		if !ok || model.Nation != wantNation || seen[model.Name] {
			continue
		}
		seen[model.Name] = true
		out = append(out, model.Name)
	}
	return out
}

func (r *repairer) repairOilPlatforms(spec *missionSpec) {
	out := make([]oilPlatformSpec, 0, len(spec.InitOilPlatforms))
	for _, platform := range spec.InitOilPlatforms {
		x, y := r.nearestWater(platform.Pos[0], platform.Pos[1])
		out = append(out, oilPlatformSpec{
			Pos:    [2]float64{float64(x), float64(y)},
			Radius: clampInt(platform.Radius, 1, 6, 3),
			Yield:  clampInt(platform.Yield, 1, 50, 10),
		})
	}
	spec.InitOilPlatforms = out
}

func (r *repairer) repairAirfields(spec *missionSpec) {
	out := make([]airfieldSpec, 0, len(spec.InitAirfields))
	for _, field := range spec.InitAirfields {
		side := normalizeSide(field.BelongSide)
		if side == "" {
			r.fix("丢弃阵营无效的陆地机场")
			continue
		}
		wantNation := r.ally
		if side == "P2" {
			wantNation = r.enemy
		}
		groups := make([]planeGroupSpec, 0, len(field.PlaneGroups))
		for _, group := range field.PlaneGroups {
			plane, ok := lookupPlane(group.Name)
			if !ok || plane.Nation != wantNation {
				continue
			}
			maxCount := int64(clampInt(int(group.MaxCount), 1, 24, 8))
			initCount := group.InitCount
			if initCount <= 0 || initCount > maxCount {
				initCount = maxCount
			}
			groups = append(groups, planeGroupSpec{
				Name: plane.Name, MaxCount: maxCount, InitCount: initCount,
			})
		}
		if len(groups) == 0 {
			r.fix("丢弃没有可用机队的陆地机场")
			continue
		}
		x, y := r.nearestLand(field.Pos[0], field.Pos[1])
		length := clampFloat(field.RunwayLength, 2, 16, 8)
		width := clampFloat(field.RunwayWidth, 0.5, 3, 1)
		rotation := int(math.Round(normalizeRotation(field.Rotation))) % 360
		// 缩短跑道直到两端都在地图内；仍放不下则丢弃。
		for length > 2 && !runwayFits(r.mapCfg, x, y, rotation, length) {
			length -= 1
		}
		if !runwayFits(r.mapCfg, x, y, rotation, length) {
			r.fix("丢弃跑道越出地图边界的陆地机场")
			continue
		}
		out = append(out, airfieldSpec{
			Pos:           [2]float64{float64(x), float64(y)},
			Rotation:      float64(rotation),
			RunwayLength:  length,
			RunwayWidth:   width,
			BelongSide:    side,
			TakeOffTime:   clampFloat(field.TakeOffTime, 1, 8, 3),
			TakeoffPoints: clampInt(field.TakeoffPoints, 0, 2, 0),
			PlaneGroups:   groups,
		})
	}
	spec.InitAirfields = out
}

func (r *repairer) repairTexts(spec *missionSpec) {
	spec.DisplayName = normalizeText(spec.DisplayName, 40)
	spec.DisplayNameEn = normalizeText(spec.DisplayNameEn, 60)
	spec.DisplayNameZhHant = normalizeText(spec.DisplayNameZhHant, 40)
	spec.DisplayNameRu = normalizeText(spec.DisplayNameRu, 60)
	spec.DisplayNameJa = normalizeText(spec.DisplayNameJa, 40)
	spec.Description = normalizeText(spec.Description, 600)
	spec.DescriptionEn = normalizeText(spec.DescriptionEn, 900)
	spec.DescriptionZhHant = normalizeText(spec.DescriptionZhHant, 600)
	spec.DescriptionRu = normalizeText(spec.DescriptionRu, 900)
	spec.DescriptionJa = normalizeText(spec.DescriptionJa, 600)

	if spec.DisplayName == "" {
		spec.DisplayName = spec.DisplayNameEn
	}
	if spec.DisplayName == "" {
		spec.DisplayName = "AI Mission"
	}
	if spec.DisplayNameEn == "" {
		spec.DisplayNameEn = spec.DisplayName
	}
	if spec.DisplayNameZhHant == "" {
		spec.DisplayNameZhHant = spec.DisplayName
	}
	if spec.DisplayNameRu == "" {
		spec.DisplayNameRu = spec.DisplayNameEn
	}
	if spec.DisplayNameJa == "" {
		spec.DisplayNameJa = spec.DisplayNameEn
	}
	if spec.Description == "" {
		spec.Description = spec.DescriptionEn
	}
	if spec.Description == "" {
		spec.Description = "AI generated mission."
	}
	if spec.DescriptionEn == "" {
		spec.DescriptionEn = spec.Description
	}
	if spec.DescriptionZhHant == "" {
		spec.DescriptionZhHant = spec.Description
	}
	if spec.DescriptionRu == "" {
		spec.DescriptionRu = spec.DescriptionEn
	}
	if spec.DescriptionJa == "" {
		spec.DescriptionJa = spec.DescriptionEn
	}
}

// nearestWater 返回距离给定坐标最近的可航行格（已夹到地图范围内）。
func (r *repairer) nearestWater(fx, fy float64) (int, int) {
	x, y := clampCell(r.mapCfg, fx, fy)
	if !r.mapCfg.Map.IsLand(x, y) {
		return x, y
	}
	if nx, ny, ok := findNearestCell(r.mapCfg, x, y, false); ok {
		return nx, ny
	}
	return x, y
}

// nearestLand 返回距离给定坐标最近的陆地格。
func (r *repairer) nearestLand(fx, fy float64) (int, int) {
	x, y := clampCell(r.mapCfg, fx, fy)
	if r.mapCfg.Map.IsLand(x, y) {
		return x, y
	}
	if nx, ny, ok := findNearestCell(r.mapCfg, x, y, true); ok {
		return nx, ny
	}
	return x, y
}

func findNearestCell(cfg *mapcfg.MapCfg, x, y int, wantLand bool) (int, int, bool) {
	for radius := 1; radius <= repairSearchRadius; radius++ {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if max(abs(dx), abs(dy)) != radius {
					continue
				}
				nx, ny := x+dx, y+dy
				if nx < 0 || ny < 0 || nx >= cfg.Width || ny >= cfg.Height {
					continue
				}
				if cfg.Map.IsLand(nx, ny) == wantLand {
					return nx, ny, true
				}
			}
		}
	}
	return 0, 0, false
}

// runwayFits 判断跑道两端是否都在地图范围内（与 metadata 的校验口径一致）。
func runwayFits(cfg *mapcfg.MapCfg, x, y, rotation int, length float64) bool {
	halfLength := length / 2
	radians := float64(rotation) * math.Pi / 180
	for _, sign := range []float64{1, -1} {
		endX := float64(x) + math.Sin(radians)*halfLength*sign
		endY := float64(y) - math.Cos(radians)*halfLength*sign
		if endX < 0 || endY < 0 || endX > float64(cfg.Width-1) || endY > float64(cfg.Height-1) {
			return false
		}
	}
	return true
}

func clampCell(cfg *mapcfg.MapCfg, fx, fy float64) (int, int) {
	x := int(math.Round(fx))
	y := int(math.Round(fy))
	return min(max(x, 0), cfg.Width-1), min(max(y, 0), cfg.Height-1)
}

func clampInt(value, low, high, fallback int) int {
	if value < low {
		return fallback
	}
	return min(value, high)
}

func clampFloat(value, low, high, fallback float64) float64 {
	if math.IsNaN(value) || value < low {
		return fallback
	}
	return min(value, high)
}

func normalizeRotation(rotation float64) float64 {
	if math.IsNaN(rotation) || math.IsInf(rotation, 0) {
		return 0
	}
	rotation = math.Mod(rotation, 360)
	if rotation < 0 {
		rotation += 360
	}
	rotation = math.Round(rotation)
	if rotation >= 360 {
		rotation -= 360
	}
	return rotation
}

func normalizeSide(raw string) string {
	side := strings.ToUpper(strings.TrimSpace(raw))
	switch side {
	case "P1", "P2":
		return side
	}
	return ""
}

func normalizeText(value string, maxRunes int) string {
	value = strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(value) > maxRunes {
		runes := []rune(value)
		value = string(runes[:maxRunes])
	}
	return value
}

func lookupShip(raw string) (*objUnit.BattleShip, bool) {
	name := strings.TrimSpace(raw)
	if ship, ok := objUnit.ShipMap[name]; ok {
		return ship, true
	}
	// 模型偶尔改大小写或加空格，做一次大小写不敏感匹配。
	for candidate, ship := range objUnit.ShipMap {
		if strings.EqualFold(candidate, name) {
			return ship, true
		}
	}
	return nil, false
}

func lookupPlane(raw string) (*objUnit.Plane, bool) {
	name := strings.TrimSpace(raw)
	if plane, ok := objUnit.PlaneMap[name]; ok {
		return plane, true
	}
	for candidate, plane := range objUnit.PlaneMap {
		if strings.EqualFold(candidate, name) {
			return plane, true
		}
	}
	return nil, false
}

// uniqueMissionName 生成不会与现有任务冲突的内部名；AI 只负责展示名。
func uniqueMissionName() string {
	base := "AI_" + time.Now().Format(missionNameTimeFormat)
	name := base
	for suffix := 2; ; suffix++ {
		if metadata.Get(name).Name == "" {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, suffix)
	}
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// ensureSubmarineCounter 保证任何面对潜艇的一方都有反潜手段。
// 手写关卡缺反潜舰只会让玩家难受；AI 关卡是当场生成的，直接补一艘同国反潜舰，
// 比让模型重试更可靠。
func (r *repairer) ensureSubmarineCounter(spec *missionSpec, perSide map[string][]fleetEntry) {
	for _, side := range []string{"P1", "P2"} {
		enemy := "P1"
		if side == "P1" {
			enemy = "P2"
		}
		if !fleetHasSubmarines(perSide[enemy]) && !specSideHasReinforcementSubs(spec, enemy) {
			continue
		}
		if fleetHasAntiSub(perSide[side]) || specSideHasReinforcementASW(spec, side) ||
			specSideHasASWPlanes(spec, side) {
			continue
		}
		nation := r.ally
		if side == "P2" {
			nation = r.enemy
		}
		used := map[string]bool{}
		for _, entry := range perSide[side] {
			used[entry.spec.Name] = true
		}
		name, ok := r.pickASWEscort(nation, used)
		if !ok {
			r.fix("%s 方面对潜艇却没有可用反潜舰，目录里也补不出", side)
			continue
		}
		model, _ := lookupShip(name)
		pos := perSide[side][0].spec.Pos
		perSide[side] = append(perSide[side], fleetEntry{
			model: model,
			spec: shipSpec{
				Name: name, Pos: pos, Rotation: 90, BelongSide: side,
			},
			category: shipCategory(model),
		})
		r.fix("%s 方面对潜艇但没有反潜手段，补充反潜舰 %s", side, name)
	}
}

func fleetHasSubmarines(entries []fleetEntry) bool {
	for _, entry := range entries {
		if entry.model.Type == objUnit.ShipTypeSubmarine {
			return true
		}
	}
	return false
}

func fleetHasAntiSub(entries []fleetEntry) bool {
	for _, entry := range entries {
		if entry.model.Weapon.HasAntiSubWeapon {
			return true
		}
	}
	return false
}

func specSideHasReinforcementSubs(spec *missionSpec, side string) bool {
	for _, point := range spec.InitReinforcePoints {
		if normalizeSide(point.BelongSide) != side {
			continue
		}
		for _, name := range point.ProvidedShipNames {
			if model, ok := lookupShip(name); ok && model.Type == objUnit.ShipTypeSubmarine {
				return true
			}
		}
	}
	return false
}

func specSideHasReinforcementASW(spec *missionSpec, side string) bool {
	for _, point := range spec.InitReinforcePoints {
		if normalizeSide(point.BelongSide) != side {
			continue
		}
		for _, name := range point.ProvidedShipNames {
			if model, ok := lookupShip(name); ok && model.Weapon.HasAntiSubWeapon {
				return true
			}
		}
	}
	return false
}

func specSideHasASWPlanes(spec *missionSpec, side string) bool {
	for _, field := range spec.InitAirfields {
		if normalizeSide(field.BelongSide) != side {
			continue
		}
		for _, group := range field.PlaneGroups {
			if plane, ok := lookupPlane(group.Name); ok && plane.HasAntiSubWeapon() {
				return true
			}
		}
	}
	return false
}

// pickASWEscort 从同国目录里挑一艘最早出现的反潜舰，优先驱逐舰、其次护卫舰。
// 按名字排序，保证同一输入每次修复结果一致。
func (r *repairer) pickASWEscort(nation objUnit.Nation, used map[string]bool) (string, bool) {
	type option struct {
		name string
		rank int
	}
	var options []option
	for name, model := range objUnit.ShipMap {
		if model.Nation != nation || used[name] || !model.Weapon.HasAntiSubWeapon {
			continue
		}
		rank := 2
		switch model.Type {
		case objUnit.ShipTypeDestroyer:
			rank = 0
		case objUnit.ShipTypeFrigate:
			rank = 1
		}
		options = append(options, option{name: name, rank: rank})
	}
	if len(options) == 0 {
		return "", false
	}
	sort.Slice(options, func(i, j int) bool {
		if options[i].rank != options[j].rank {
			return options[i].rank < options[j].rank
		}
		return options[i].name < options[j].name
	})
	return options[0].name, true
}
