package computer

import (
	"github.com/narasux/jutland/pkg/mission/controller"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/grid"
)

const (
	// 逻辑帧 60。三档错开，避免整队同时编组并挤进只有 2 个工人的寻路。
	checkInterval   int64 = 8
	pathInterval    int64 = 30
	regroupInterval int64 = 60

	nearbyRadius        = 20.0
	clusterRadius       = 12.0
	chaseAnchorRadius   = 12.0
	isolatedRadius      = 15.0
	pathRefreshDistance = 8.0
	// arrivalDistance 是 AI 判断“到阵位”的容差。与舰船 MoveTo 的 0.6 格到达判定
	// 对齐，避免 AI 停在离槽位 1 格的位置，和相邻槽位的舰船叠在一起。
	arrivalDistance = 0.6

	healthyHP   = 0.7
	criticalHP  = 0.35
	garrisonMin = 1.5
	garrisonCap = 2.0
	pressMin    = 1.0
	pressStop   = 0.85
	pressResume = 1.15
	raidAbandon = 1.5
	raidMaxShip = 3

	retreatAsternCells = 6
	// formationStepDefault 是 formationPos 的默认间距（格）；AI 生产路径用
	// formationStepFor 按舰长放大，最小 3 格。
	formationStepDefault = 2
	scoutMaxShip         = 2
	scoutStandoff        = isolatedRadius
)

// fleetOrder 是驻守、进攻或袭击之一。成员按 uid 排序，序号即寻路相位。
type fleetOrder struct {
	members       []string
	targetUID     string
	needsReselect bool
	pressing      bool
	fellBack      bool
	// relentless 表示这条进攻指令没有后方：没勾防守策略时，停止压上只会退回初始
	// 泊位，目标暂时消失也不该让整队掉头，保持当前航路等下一次重选。
	relentless bool
	// 没有可见目标时转入搜索推进：整队朝最近的接触或未探索海面开。
	// searchDest 是本轮编组算出来的推进点，全队共用，下一轮编组重算。
	searching  bool
	searchDest objPos.MapPos
	searchSet  bool
}

// routeMemory 记录这艘舰上次下发的目的地，用来判断目标是否已经挪过 8 格。
type routeMemory struct {
	dest      objPos.MapPos
	targetUID string
}

// ComputerDecisionHandler 电脑决策处理器。编组记在处理器上，不写入任务状态。
type ComputerDecisionHandler struct {
	player faction.Player

	garrison *fleetOrder
	attack   *fleetOrder
	counter  *fleetOrder
	raid     *fleetOrder
	scout    *fleetOrder

	retreats     map[string]objPos.MapPos
	retreatOrder []string

	anchor      objPos.MapPos
	anchorFixed bool

	// stations 记录初始舰队各舰的任务给定站位。没有增援集结点时，锚点只是初始
	// 舰队自己的重心，AI 应保持任务布置好的阵型（含朝向），而不是把整队重排成
	// 锚点外的环形阵位。
	stations map[string]objPos.MapPos

	routes map[string]routeMemory
	// asw 是这一轮被指派去猎潜的反潜舰（uid）。只影响编组，不写任务状态。
	asw map[string]bool
	// subSearch 缓存迷雾下每艘 AI 潜艇的搜索点，避免每个决策拍都扫全图。
	subSearch map[string]subSearchMemo
	// subPatrol 记录每艘 AI 潜艇下一个巡逻点下标，无接触时循环机动。
	subPatrol map[string]int
	// formationStep 是本轮编队的阵位间距（格），按舰队最大舰长计算。
	formationStep int
	// formationStepFixed 为 true 时保留显式设置的间距（测试/特殊队形用）。
	formationStepFixed bool
}

// NewHandler ...
func NewHandler(player faction.Player) *ComputerDecisionHandler {
	return &ComputerDecisionHandler{
		player:    player,
		retreats:  map[string]objPos.MapPos{},
		routes:    map[string]routeMemory{},
		subSearch: map[string]subSearchMemo{},
		subPatrol: map[string]int{},
	}
}

var _ controller.InputHandler = (*ComputerDecisionHandler)(nil)

// Handle 按 8 / 30 / 60 帧处理电脑舰队。返回的指令由调用方合并进指令集。
func (h *ComputerDecisionHandler) Handle(
	curInstructions map[string]instr.Instruction, misState *state.MissionState,
) map[string]instr.Instruction {
	tick := misState.Core.SimTick
	regrouping := tick%regroupInterval == 0
	checking := tick%checkInterval == 0
	if !checking && !regrouping && !h.anyPathDue(tick) {
		return nil
	}

	snap := h.snapshot(misState)
	out := map[string]instr.Instruction{}
	if checking {
		h.markSunkTargets(snap)
	}
	if regrouping {
		for uid, ins := range h.regroup(snap) {
			out[uid] = ins
		}
	}
	for uid, ins := range h.maintainPaths(tick, curInstructions, snap) {
		out[uid] = ins
	}
	// 潜艇与反潜舰不进入水面编队，单独下发深度与航路
	for uid, ins := range h.submarineInstructions(snap, tick) {
		out[uid] = ins
	}
	for uid, ins := range h.aswInstructions(snap) {
		out[uid] = ins
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (h *ComputerDecisionHandler) anyPathDue(tick int64) bool {
	if h.garrison != nil && groupDue(tick, len(h.garrison.members)) {
		return true
	}
	if h.attack != nil && groupDue(tick, len(h.attack.members)) {
		return true
	}
	if h.counter != nil && groupDue(tick, len(h.counter.members)) {
		return true
	}
	if h.raid != nil && groupDue(tick, len(h.raid.members)) {
		return true
	}
	if h.scout != nil && groupDue(tick, len(h.scout.members)) {
		return true
	}
	return groupDue(tick, len(h.retreatOrder))
}

func (h *ComputerDecisionHandler) markSunkTargets(snap *battleSnapshot) {
	h.markSunk(h.attack, snap)
	h.markSunk(h.counter, snap)
	h.markSunk(h.raid, snap)
	h.markSunk(h.scout, snap)
}

func (h *ComputerDecisionHandler) markSunk(order *fleetOrder, snap *battleSnapshot) {
	if order == nil || order.targetUID == "" {
		return
	}
	ship := snap.byUID[order.targetUID]
	if ship == nil || ship.CurHP <= 0 {
		order.needsReselect = true
	}
}

func (h *ComputerDecisionHandler) maintainPaths(
	tick int64, cur map[string]instr.Instruction, snap *battleSnapshot,
) map[string]instr.Instruction {
	h.reselectSharedTargets(tick, snap)
	out := map[string]instr.Instruction{}
	if h.garrison != nil {
		h.issueMembers(out, tick, cur, snap, h.garrison, routeGarrison)
	}
	if h.attack != nil {
		h.issueMembers(out, tick, cur, snap, h.attack, routeAttack)
	}
	if h.counter != nil {
		h.issueMembers(out, tick, cur, snap, h.counter, routeCounter)
	}
	if h.raid != nil {
		h.issueMembers(out, tick, cur, snap, h.raid, routeRaid)
	}
	if h.scout != nil {
		h.issueMembers(out, tick, cur, snap, h.scout, routeScout)
	}
	h.issueRetreats(out, tick, cur, snap)
	return out
}

func (h *ComputerDecisionHandler) reselectSharedTargets(tick int64, snap *battleSnapshot) {
	if h.attack != nil && h.attack.needsReselect && groupDue(tick, len(h.attack.members)) {
		members := snap.ships(h.attack.members)
		if target := chooseAttackTarget(members, snap.enemy); target != nil {
			h.attack.targetUID = target.Uid
		} else {
			h.attack.targetUID = ""
		}
		h.attack.needsReselect = false
	}
	if h.counter != nil && h.counter.needsReselect && groupDue(tick, len(h.counter.members)) {
		members := snap.ships(h.counter.members)
		pool := shipsWithin(h.anchor, snap.enemy, nearbyRadius)
		if target := chooseAttackTarget(members, pool); target != nil {
			h.counter.targetUID = target.Uid
		} else {
			h.counter.targetUID = ""
		}
		h.counter.needsReselect = false
	}
	if h.raid != nil && h.raid.needsReselect && groupDue(tick, len(h.raid.members)) {
		members := snap.ships(h.raid.members)
		if target := chooseRaidTarget(members, snap.enemy); target != nil {
			h.raid.targetUID = target.Uid
		} else {
			h.raid.targetUID = ""
		}
		h.raid.needsReselect = false
	}
	if h.scout != nil && h.scout.needsReselect && groupDue(tick, len(h.scout.members)) {
		members := snap.ships(h.scout.members)
		if target := chooseScoutTarget(members, snap.enemy); target != nil {
			h.scout.targetUID = target.Uid
		} else {
			h.scout.targetUID = ""
		}
		h.scout.needsReselect = false
	}
}

type routeKind int

const (
	routeGarrison routeKind = iota
	routeAttack
	routeCounter
	routeRaid
	routeScout
)

type shipRoute struct {
	dest      objPos.MapPos
	targetUID string
}

func (h *ComputerDecisionHandler) issueMembers(
	out map[string]instr.Instruction,
	tick int64,
	cur map[string]instr.Instruction,
	snap *battleSnapshot,
	order *fleetOrder,
	kind routeKind,
) {
	for index, uid := range order.members {
		if !phaseDue(tick, index) {
			continue
		}
		ship := h.ownShip(snap, uid)
		if ship == nil {
			continue
		}
		desired, ok := h.desiredRoute(ship, index, order, kind, snap)
		if !ok {
			continue
		}
		// 先吸附再比较：路由记忆里存的是吸附后的落点，比较也必须用同一个口径，
		// 否则落在陆地上的阵位会每次都判定为“目标挪了”，反复重下同一条指令。
		desired.dest = navigableDest(snap, ship, desired.dest)
		if !h.shouldIssue(cur, ship, desired) {
			continue
		}
		h.setRoute(out, ship, desired, snap)
	}
}

func (h *ComputerDecisionHandler) issueRetreats(
	out map[string]instr.Instruction,
	tick int64,
	cur map[string]instr.Instruction,
	snap *battleSnapshot,
) {
	for index, uid := range h.retreatOrder {
		if !phaseDue(tick, index) {
			continue
		}
		ship := h.ownShip(snap, uid)
		if ship == nil {
			continue
		}
		slot := h.retreatSlot(snap, ship)
		if ship.CurPos.Near(slot, arrivalDistance) {
			continue
		}
		desired := shipRoute{dest: navigableDest(snap, ship, slot)}
		if !h.shouldIssue(cur, ship, desired) {
			continue
		}
		h.setRoute(out, ship, desired, snap)
	}
}

func (h *ComputerDecisionHandler) desiredRoute(
	ship *objUnit.BattleShip, index int, order *fleetOrder, kind routeKind, snap *battleSnapshot,
) (shipRoute, bool) {
	switch kind {
	case routeAttack:
		if order.pressing {
			if route, ok := h.pursue(order, snap); ok {
				return route, true
			}
			// 没有后方时目标暂时消失（刚被打沉、还没轮到重选）也不掉头回锚点，
			// 保持当前航路继续压上，等重选给出新目标。
			if order.relentless {
				return shipRoute{}, false
			}
		}
		// 中途发现了目标就退出搜索，交回阵位 / 追击逻辑。
		if order.searching {
			if target := snap.byUID[order.targetUID]; target != nil && target.CurHP > 0 {
				order.searching = false
			} else if route, ok := h.searchRoute(order, ship, snap); ok {
				return route, true
			}
		}
		slot := h.stationPos(snap, ship, h.garrisonCount()+index)
		return h.anchorRoute(ship, slot, snap)
	case routeCounter:
		if order.pressing {
			if route, ok := h.pursue(order, snap); ok {
				return route, true
			}
		}
		slot := h.stationPos(snap, ship, h.garrisonCount()+index)
		return h.anchorRoute(ship, slot, snap)
	case routeRaid:
		if route, ok := h.pursue(order, snap); ok {
			return route, true
		}
		slot := h.stationPos(snap, ship, h.anchorOccupants()+index)
		if ship.CurPos.Near(slot, arrivalDistance) {
			return shipRoute{}, false
		}
		return shipRoute{dest: slot}, true
	case routeScout:
		if route, ok := h.scoutRoute(ship, order, snap); ok {
			return route, true
		}
		slot := h.stationPos(snap, ship, h.anchorOccupants()+index)
		if ship.CurPos.Near(slot, arrivalDistance) {
			return shipRoute{}, false
		}
		return shipRoute{dest: slot}, true
	default:
		slot := h.stationPos(snap, ship, index)
		return h.anchorRoute(ship, slot, snap)
	}
}

// searchRoute 搜索推进：整队朝同一个搜索点开，到了就等下一轮编组换点。
func (h *ComputerDecisionHandler) searchRoute(
	order *fleetOrder, ship *objUnit.BattleShip, snap *battleSnapshot,
) (shipRoute, bool) {
	dest, ok := h.searchPoint(order, snap)
	if !ok || ship.CurPos.Near(dest, arrivalDistance) {
		return shipRoute{}, false
	}
	return shipRoute{dest: dest}, true
}

// searchPoint 本轮搜索推进点：最近的未过期接触优先，其次未探索海面的重心。
// 每轮编组只算一次并全队共用，避免各舰朝各自最近的前线散开成一片。
func (h *ComputerDecisionHandler) searchPoint(
	order *fleetOrder, snap *battleSnapshot,
) (objPos.MapPos, bool) {
	if order.searchSet {
		return order.searchDest, true
	}
	if snap.misState == nil || !snap.misState.UsesFog(h.player) {
		return objPos.MapPos{}, false
	}
	vision := snap.misState.Player.Visions[h.player]
	dest, ok := searchAdvancePoint(vision, h.anchor, snap.misState.Core.SimTick)
	if !ok {
		return objPos.MapPos{}, false
	}
	order.searchDest, order.searchSet = dest, true
	return dest, true
}

func (h *ComputerDecisionHandler) scoutRoute(
	ship *objUnit.BattleShip, order *fleetOrder, snap *battleSnapshot,
) (shipRoute, bool) {
	target := snap.byUID[order.targetUID]
	if target == nil || target.CurHP <= 0 {
		return shipRoute{}, false
	}
	dest := standoffPos(centroid(snap.ships(order.members)), target.CurPos, scoutStandoff)
	if ship.CurPos.Near(dest, arrivalDistance) {
		return shipRoute{}, false
	}
	return shipRoute{dest: dest, targetUID: target.Uid}, true
}

func (h *ComputerDecisionHandler) pursue(order *fleetOrder, snap *battleSnapshot) (shipRoute, bool) {
	if order.targetUID == "" {
		return shipRoute{}, false
	}
	target := snap.byUID[order.targetUID]
	if target == nil || target.CurHP <= 0 {
		return shipRoute{}, false
	}
	return shipRoute{dest: target.CurPos, targetUID: target.Uid}, true
}

// anchorRoute 是驻守，以及进攻停下后的行为：锚点附近才短距离追击，否则回阵位。
func (h *ComputerDecisionHandler) anchorRoute(
	ship *objUnit.BattleShip, slot objPos.MapPos, snap *battleSnapshot,
) (shipRoute, bool) {
	if foe := chaseTarget(ship, snap.enemy, h.anchor); foe != nil {
		return shipRoute{dest: foe.CurPos, targetUID: foe.Uid}, true
	}
	if ship.CurPos.Near(slot, arrivalDistance) {
		return shipRoute{}, false
	}
	return shipRoute{dest: slot}, true
}

func (h *ComputerDecisionHandler) shouldIssue(
	cur map[string]instr.Instruction, ship *objUnit.BattleShip, desired shipRoute,
) bool {
	if _, moving := cur[instr.GenInstrUid(instr.NameShipMove, ship.Uid)]; !moving {
		return true
	}
	mem, ok := h.routes[ship.Uid]
	if !ok {
		return true
	}
	if desired.targetUID != mem.targetUID {
		return true
	}
	return desired.dest.Distance(mem.dest) > pathRefreshDistance
}

func (h *ComputerDecisionHandler) setRoute(
	out map[string]instr.Instruction, ship *objUnit.BattleShip, desired shipRoute, snap *battleSnapshot,
) {
	dest := navigableDest(snap, ship, desired.dest)
	h.routes[ship.Uid] = routeMemory{dest: dest, targetUID: desired.targetUID}
	var ins instr.Instruction
	if ship.CanOnLand() {
		ins = instr.NewShipMove(ship.Uid, dest)
	} else {
		ins = instr.NewShipMovePath(ship.Uid, ship.CurPos, dest, ship.CurSpeed)
	}
	out[ins.Uid()] = ins
}

// navigableDest 把 AI 的目标点吸附到与舰船同一片水域的可航行格心。
// 环形阵位、撤退点、搜索推进点都可能落在陆地上，直接下发会变成“永远到不了”的
// 指令：舰船停在岸边水面，AI 认为没到位，于是每轮决策反复重下同一条指令。
func navigableDest(snap *battleSnapshot, ship *objUnit.BattleShip, dest objPos.MapPos) objPos.MapPos {
	if snap == nil || snap.misState == nil {
		return dest
	}
	mapCfg := snap.misState.Core.MissionMD.MapCfg
	if mapCfg == nil || mapCfg.Map.IsSea(dest.MX, dest.MY) {
		return dest
	}
	_, goal := mapCfg.SnapPathEndpoints(
		grid.Point{X: ship.CurPos.MX, Y: ship.CurPos.MY},
		grid.Point{X: dest.MX, Y: dest.MY},
	)
	return objPos.NewR(float64(goal.X)+0.5, float64(goal.Y)+0.5)
}

func (h *ComputerDecisionHandler) ownShip(snap *battleSnapshot, uid string) *objUnit.BattleShip {
	ship := snap.byUID[uid]
	if ship == nil || ship.CurHP <= 0 || ship.BelongPlayer != h.player {
		return nil
	}
	return ship
}

func (h *ComputerDecisionHandler) garrisonCount() int {
	if h.garrison == nil {
		return 0
	}
	return len(h.garrison.members)
}

func (h *ComputerDecisionHandler) anchorOccupants() int {
	n := h.garrisonCount()
	if h.attack != nil && !h.attack.pressing {
		n += len(h.attack.members)
	}
	if h.counter != nil && !h.counter.pressing {
		n += len(h.counter.members)
	}
	return n
}

func (h *ComputerDecisionHandler) retreatSlot(snap *battleSnapshot, ship *objUnit.BattleShip) objPos.MapPos {
	anchor := h.retreats[ship.Uid]
	index := 0
	for _, id := range h.retreatOrder {
		if id == ship.Uid {
			break
		}
		if samePos(h.retreats[id], anchor) {
			index++
		}
	}
	if !samePos(anchor, h.anchor) {
		return formationPos(anchor, index)
	}
	base := h.anchorOccupants()
	if h.raid != nil && h.raid.targetUID == "" {
		base += len(h.raid.members)
	}
	return h.stationPos(snap, ship, base+index)
}

// stationPos 返回舰船的锚点阵位。没有增援集结点时，锚点只是初始舰队自己的重心，
// 此时初始舰队保留任务布置的站位：航母这类长舰不会再被 2 格间距的环形阵位挤到
// 一起、也不会为了排队而各自转向。有集结点时，以及后加入、没有初始站位的舰船，
// 仍使用锚点外的环形阵位。
func (h *ComputerDecisionHandler) stationPos(
	snap *battleSnapshot, ship *objUnit.BattleShip, index int,
) objPos.MapPos {
	if len(snap.points) == 0 {
		if station, ok := h.stations[ship.Uid]; ok {
			return station
		}
	}
	// 环形阵位可能落在岸上，吸附到与舰船同域的水面：AI 的到位判定与实际下发的
	// 目的地必须一致，否则会在岸边反复重下同一条指令。
	return navigableDest(snap, ship, formationPos(h.anchor, index))
}

func phaseDue(tick int64, index int) bool {
	return (tick+int64(index))%pathInterval == 0
}

func groupDue(tick int64, n int) bool {
	if n <= 0 {
		return false
	}
	residue := int((pathInterval - tick%pathInterval) % pathInterval)
	return residue < n
}
