package human

import (
	"math"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/mission/action"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
)

// pendingScout 玩家已经下令、但基地起飞点还在冷却的侦察目标。
type pendingScout struct {
	baseUid string
	target  objPos.MapPos
}

// pendingScoutDedupeRange 同一基地重复点到这个距离内的方向视为同一条命令，
// 避免双击在甲板冷却时给同一个方向排出两架飞机。
const pendingScoutDedupeRange = 1.0

// handleScout 处理 Shift + 右键的侦察指令。
// 第二个返回值表示这次点击是否已经被侦察指令消费：只要选中列表里有航空基地，
// 即使这一拍派不出飞机也要吞掉点击，不能退化成让航母自己冲向目标点。
func (h *HumanInputHandler) handleScout(ms *state.MissionState) (map[string]instr.Instruction, bool) {
	// 没按 Shift，或点在界面上，就交给原来的右键移动。
	if !ebiten.IsKeyPressed(ebiten.KeyShift) || ms.UI.UIConsumesCursor {
		return nil, false
	}
	pos := action.DetectMouseButtonClickOnMap(ms, ebiten.MouseButtonRight)
	if pos == nil {
		return nil, false
	}
	return h.scoutAt(ms, *pos)
}

// flushPendingScouts 放飞上一拍因为起飞点冷却没放出去的侦察机。
// 每次输入更新都调用：起飞点一空就补放飞；基地没了、飞机派完或不能起降的排队直接作废。
func (h *HumanInputHandler) flushPendingScouts(ms *state.MissionState) map[string]instr.Instruction {
	out := map[string]instr.Instruction{}
	if len(h.pendingScouts) == 0 {
		return out
	}
	remaining := h.pendingScouts[:0]
	for _, order := range h.pendingScouts {
		base, aircraft := findScoutBase(ms, order.baseUid)
		if aircraft == nil || aircraft.Disable || !aircraft.CanManualScout() ||
			!objUnit.CanOperateAircraft(base) {
			continue
		}
		plane := aircraft.TakeOffManualScout(base)
		if plane == nil {
			// 起飞点还在冷却：保留排队，下一拍继续试。
			remaining = append(remaining, order)
			continue
		}
		plane.ScoutManual = true
		ms.Arena.PutPlane(plane)
		ms.Stats.RecordPlaneSortie(plane)
		instruction := instr.NewPlaneScout(plane.Uid, order.target, true)
		out[instruction.Uid()] = instruction
	}
	h.pendingScouts = remaining
	return out
}

// scoutAt 是侦察指令的落点逻辑，与输入设备解耦，便于测试。
func (h *HumanInputHandler) scoutAt(
	ms *state.MissionState,
	target objPos.MapPos,
) (map[string]instr.Instruction, bool) {
	candidates := h.scoutBasesByPriority(ms, target)
	if len(candidates) == 0 {
		return nil, hasSelectedAirBase(ms)
	}
	// 侦察目标点打个望远镜标记，让玩家知道 Shift + 右键是侦察而不是移动。
	ms.UI.GameMarks[objMark.IDScout] = objMark.NewImg(
		objMark.IDScout, target, textureImg.ScoutTarget, 20,
	)
	out := map[string]instr.Instruction{}
	// 先找能立刻起飞的基地：名额还有就派一架新的手动侦察机。
	// 排在前面但甲板正在冷却的基地先跳过，让编队里其他能起飞的基地接这一单。
	for _, candidate := range candidates {
		if candidate.inFlight >= candidate.limit || !candidate.aircraft.CanManualScout() {
			continue
		}
		if plane := candidate.aircraft.TakeOffManualScout(candidate.base); plane != nil {
			plane.ScoutManual = true
			ms.Arena.PutPlane(plane)
			ms.Stats.RecordPlaneSortie(plane)
			order := instr.NewPlaneScout(plane.Uid, target, true)
			out[order.Uid()] = order
			return out, true
		}
	}
	// 没有基地能立刻起飞时，把这次方向排到第一个还有名额的基地上，
	// 等起飞点空出来再放飞。不能反过来给已经派出去的侦察机改点，
	// 否则连点多个方向只会剩最后一架。
	for _, candidate := range candidates {
		if candidate.inFlight >= candidate.limit || !candidate.aircraft.CanManualScout() {
			continue
		}
		// 同方向重复点击（双击）不再排队，一次命令只占一架飞机。
		if h.hasPendingScoutNear(candidate.base.BaseUid(), target) {
			return out, true
		}
		h.pendingScouts = append(h.pendingScouts, pendingScout{
			baseUid: candidate.base.BaseUid(), target: target,
		})
		return out, true
	}
	// 名额都占满了：改现有最近那架的目标点。
	for _, candidate := range candidates {
		if existing := nearestManualScout(candidate.scouts, target); existing != nil {
			order := instr.NewPlaneScout(existing.Uid, target, true)
			out[order.Uid()] = order
			return out, true
		}
	}
	return out, true
}

// scoutCandidate 是一个能响应侦察指令的选中基地，带上它的优先级与到点击点的距离。
type scoutCandidate struct {
	base     objUnit.AircraftBase
	aircraft *objUnit.ShipAircraft
	scouts   []*objUnit.Plane
	priority int
	distance float64
	// inFlight 已经在空的 + 排队等起飞的侦察机数量。
	inFlight int
	// limit 这个基地同时可保有的手动侦察机上限。
	limit int
}

// 基地响应侦察指令的优先级，数字越小越先派。
const (
	// scoutPriorityNeverLaunched 还没派过手动侦察机：先让它出第一架。
	// 选中一个编队连续点击时，这样能一艘接一艘轮着派，而不是死盯着最近那艘。
	scoutPriorityNeverLaunched = iota
	// scoutPriorityHasSlot 派过了，但名额还没占满，可以补派。
	scoutPriorityHasSlot
	// scoutPriorityRetarget 名额已满或库存不足，只能改现有侦察机的目标点。
	scoutPriorityRetarget
)

// scoutBasesByPriority 收集选中的航空基地，按（优先级，到点击点距离）排序。
// 同一档里取最近的，所以编队里想先派哪艘就往哪边点。
func (h *HumanInputHandler) scoutBasesByPriority(
	ms *state.MissionState, target objPos.MapPos,
) []scoutCandidate {
	candidates := make([]scoutCandidate, 0, len(ms.Interaction.SelectedShips)+1)
	consider := func(base objUnit.AircraftBase, aircraft *objUnit.ShipAircraft) {
		if aircraft == nil {
			return
		}
		scouts := manualScouts(ms, base.BaseUid())
		// 排队中的侦察机也算名额，否则连点同一个基地会排出超过上限的飞机。
		inFlight := len(scouts) + h.pendingScoutCount(base.BaseUid())
		limit := objUnit.ManualScoutLimit(base)
		priority := scoutPriorityRetarget
		switch {
		case aircraft.CanManualScout() && inFlight == 0:
			priority = scoutPriorityNeverLaunched
		case aircraft.CanManualScout() && inFlight < limit:
			priority = scoutPriorityHasSlot
		case len(scouts) > 0:
			priority = scoutPriorityRetarget
		default:
			// 没库存、天上也没有手动侦察机：这个基地帮不上忙。
			return
		}
		pos := base.BasePos()
		candidates = append(candidates, scoutCandidate{
			base: base, aircraft: aircraft, scouts: scouts,
			priority: priority, distance: pos.Distance(target),
			inFlight: inFlight, limit: limit,
		})
	}
	for _, uid := range ms.Interaction.SelectedShips {
		if ship := ms.Arena.Ships[uid]; ship != nil {
			consider(ship, &ship.Aircraft)
		}
	}
	if field := ms.Arena.Airfields[ms.Interaction.SelectedAirfieldUid]; field != nil {
		consider(field, &field.Aircraft)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		return candidates[i].distance < candidates[j].distance
	})
	return candidates
}

// hasSelectedAirBase 当前选中列表里有没有航空基地（航母或机场）。
func hasSelectedAirBase(ms *state.MissionState) bool {
	if ms.Arena.Airfields[ms.Interaction.SelectedAirfieldUid] != nil {
		return true
	}
	for _, uid := range ms.Interaction.SelectedShips {
		if ship := ms.Arena.Ships[uid]; ship != nil && ship.Aircraft.HasPlane {
			return true
		}
	}
	return false
}

// findScoutBase 按基地 uid 找回舰船或机场，供排队放飞时定位基地。
func findScoutBase(ms *state.MissionState, baseUid string) (objUnit.AircraftBase, *objUnit.ShipAircraft) {
	if ship := ms.Arena.Ships[baseUid]; ship != nil {
		return ship, &ship.Aircraft
	}
	if field := ms.Arena.Airfields[baseUid]; field != nil {
		return field, &field.Aircraft
	}
	return nil, nil
}

// pendingScoutCount 数这个基地还有几个侦察方向在排队等起飞。
func (h *HumanInputHandler) pendingScoutCount(baseUid string) int {
	count := 0
	for _, order := range h.pendingScouts {
		if order.baseUid == baseUid {
			count++
		}
	}
	return count
}

// hasPendingScoutNear 这个基地是否已经排了一个差不多同方向的侦察目标。
func (h *HumanInputHandler) hasPendingScoutNear(baseUid string, target objPos.MapPos) bool {
	for _, order := range h.pendingScouts {
		if order.baseUid == baseUid && order.target.Distance(target) <= pendingScoutDedupeRange {
			return true
		}
	}
	return false
}

// manualScouts 找出这个基地还在执行手动侦察、可以改点的飞机。
// 侦察任务已经结束（盘旋完毕或油尽返航）的飞机不再占用名额；
// 打击机顶班的侦察机同样算数，否则每次点击都会多派一架。
func manualScouts(ms *state.MissionState, baseUid string) []*objUnit.Plane {
	scouts := []*objUnit.Plane{}
	for _, plane := range ms.Arena.Planes {
		if plane.BelongShip != baseUid || !plane.ScoutManual || plane.CurHP <= 0 || plane.MustReturn() {
			continue
		}
		scouts = append(scouts, plane)
	}
	return scouts
}

// nearestManualScout 取离改点目标最近的一架手动侦察机。
// 同一基地允许多架手动侦察机时，改点的应该是离点击点最近的那架。
func nearestManualScout(scouts []*objUnit.Plane, target objPos.MapPos) *objUnit.Plane {
	var best *objUnit.Plane
	bestDist := math.MaxFloat64
	for _, plane := range scouts {
		dist := plane.CurPos.Distance(target)
		if best == nil || dist < bestDist || (dist == bestDist && plane.Uid < best.Uid) {
			bestDist, best = dist, plane
		}
	}
	return best
}
