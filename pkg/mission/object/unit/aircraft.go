package unit

import (
	"slices"

	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// ShipAircraft 战舰上的飞机，也能算是武器吧 :D
type ShipAircraft struct {
	// TakeOffTime 起飞冷却（单位：秒），作为所有起飞点的默认冷却
	TakeOffTime float64 `json:"takeOffTime"`
	// Deck 起降甲板模板名（configs/carrier_decks.json5），搭载舰载机时必填
	Deck string `json:"deck"`
	// Groups 战机分组
	Groups []PlaneGroup `json:"groups"`

	// 是否禁用舰载机
	Disable bool
	// 是否拥有舰载机
	HasPlane bool
	// 最近起飞的游戏拍
	LatestTakeOffTick int64

	// deck 解析后的甲板模板（init 阶段填充，不参与序列化）
	deck *CarrierDeck
	// takeoffPointTicks 各起飞点的最近起飞游戏拍，与模板起飞点一一对应
	takeoffPointTicks []int64
	// helipadTicks 各直升机起降位的最近一次占用游戏拍
	helipadTicks []int64
	// 各目标类型的下一编组游标，避免同类型第一个机型长期抢占出击位。
	nextGroupCursor map[object.Type]int
	// 当前同型弹射波次最近使用的目标类型与编组；takeoffWaveGroup<0 表示无有效波次。
	takeoffWaveTarget object.Type
	takeoffWaveGroup  int
	// 本轮同型波次已弹射的飞机数；一轮覆盖该编组可用的全部起飞点后结束并轮换编组，
	// 避免连续弹射时同型窗口始终不断而独占整个甲板。
	takeoffWaveLaunches int

	// 以下字段只服务于局内回收调度，不参与配置序列化。
	landingSlots map[string]int
	// landingLaneBySlot 记录当前槽位实际使用的着舰滑道，nextLandingLane 让后续架次轮换。
	landingLaneBySlot map[int]int
	nextLandingLane   int
}

// ResolveDeck 绑定解析后的甲板模板，并初始化各起飞点的冷却计时。
// 模板为 init 阶段加载的只读配置的拷贝，各舰实例互不影响；deck 为 nil 时清除绑定。
func (sa *ShipAircraft) ResolveDeck(deck *CarrierDeck) {
	sa.deck = deck
	sa.takeoffWaveTarget = object.TypeNone
	sa.takeoffWaveGroup = -1
	sa.takeoffWaveLaunches = 0
	sa.nextGroupCursor = map[object.Type]int{}
	if deck == nil {
		sa.takeoffPointTicks = nil
		sa.helipadTicks = nil
		return
	}
	sa.takeoffPointTicks = make([]int64, len(deck.TakeoffPoints))
	sa.helipadTicks = make([]int64, len(deck.Helipads))
}

// ensureTakeoffPointTicks 保证起飞点冷却时间与模板起飞点数量一致。
func (sa *ShipAircraft) ensureTakeoffPointTicks() {
	points := 0
	if sa.deck != nil {
		points = len(sa.deck.TakeoffPoints)
	}
	if len(sa.takeoffPointTicks) != points {
		sa.takeoffPointTicks = make([]int64, points)
	}
}

// ensureHelipadTicks 保证起降位占用计时与模板数量一致。
func (sa *ShipAircraft) ensureHelipadTicks() {
	points := 0
	if sa.deck != nil {
		points = len(sa.deck.Helipads)
	}
	if len(sa.helipadTicks) != points {
		sa.helipadTicks = make([]int64, points)
	}
}

// HelipadCount 返回舰岛后独立起降位数量。
func (sa *ShipAircraft) HelipadCount() int {
	if sa == nil || sa.deck == nil {
		return 0
	}
	return len(sa.deck.Helipads)
}

// helipadCooldown 返回一次起降占用起降位的秒数；未配置时用 5 秒保底，
// 避免零冷却让机队在同一拍把所有起降位当成无限资源。
func (sa *ShipAircraft) helipadCooldown() float64 {
	if sa != nil && sa.TakeOffTime > 0 {
		return sa.TakeOffTime
	}
	return 5
}

// helipadBusy 判断某个起降位在当前拍是否仍被占用或处于冷却。
func (sa *ShipAircraft) helipadBusy(idx int, nowTick int64) bool {
	if idx < 0 || idx >= len(sa.helipadTicks) {
		return true
	}
	last := sa.helipadTicks[idx]
	return last > 0 && last+ReloadTicks(sa.helipadCooldown()) > nowTick
}

// FreeHelipadIndex 返回当前空闲的最低编号起降位，没有则返回 -1。
func (sa *ShipAircraft) FreeHelipadIndex() int {
	if sa == nil || sa.deck == nil {
		return -1
	}
	sa.ensureHelipadTicks()
	nowTick := max(SimTick(), 1)
	for idx := range sa.deck.Helipads {
		if !sa.helipadBusy(idx, nowTick) {
			return idx
		}
	}
	return -1
}

// ReserveHelipad 占用一个当前空闲的起降位，返回编号；两位都忙时返回 false。
func (sa *ShipAircraft) ReserveHelipad() (int, bool) {
	idx := sa.FreeHelipadIndex()
	if idx < 0 {
		return -1, false
	}
	sa.MarkHelipadUsed(idx)
	return idx, true
}

// MarkHelipadUsed 把指定起降位记为刚被占用，不检查它是否空闲。
// 着陆允许重叠，返航流程无条件调用它；起飞仍通过 FreeHelipadIndex/ReserveHelipad 等空位。
func (sa *ShipAircraft) MarkHelipadUsed(idx int) bool {
	if sa == nil || sa.deck == nil || idx < 0 || idx >= len(sa.deck.Helipads) {
		return false
	}
	sa.ensureHelipadTicks()
	sa.helipadTicks[idx] = max(SimTick(), 1)
	return true
}

// HelipadWorldPos 返回指定起降位的世界坐标。
func (sa *ShipAircraft) HelipadWorldPos(base AircraftBase, idx int) (objPos.MapPos, bool) {
	if sa == nil || sa.deck == nil || idx < 0 || idx >= len(sa.deck.Helipads) {
		return objPos.MapPos{}, false
	}
	return HelipadWorldPos(base, sa.deck.Helipads[idx]), true
}

// helicopterGroupIdx 返回第一个仍有库存的直升机编组下标。
func (sa *ShipAircraft) helicopterGroupIdx() int {
	for idx := range sa.Groups {
		if sa.Groups[idx].CurCount <= 0 {
			continue
		}
		if plane, ok := PlaneMap[sa.Groups[idx].Name]; ok && plane.IsHelicopter() {
			return idx
		}
	}
	return -1
}

// TakeOffHelicopter 从空闲起降位放飞一架反潜直升机。
// 返回飞机和占用的起降位编号；无库存、起降位已满或被禁用时返回 ok=false。
func (sa *ShipAircraft) TakeOffHelicopter(base AircraftBase) (*Plane, int, bool) {
	if sa == nil || sa.Disable || sa.deck == nil || len(sa.deck.Helipads) == 0 {
		return nil, -1, false
	}
	if !CanOperateAircraft(base) {
		return nil, -1, false
	}
	groupIdx := sa.helicopterGroupIdx()
	if groupIdx < 0 {
		return nil, -1, false
	}
	padIdx, ok := sa.ReserveHelipad()
	if !ok {
		return nil, -1, false
	}
	sa.Groups[groupIdx].CurCount--
	sa.LatestTakeOffTick = max(SimTick(), 1)
	plane := NewPlane(
		sa.Groups[groupIdx].Name,
		base.BasePos(), base.BaseRotation(),
		base.BaseUid(), base.BaseBelongPlayer(),
	)
	if padPos, ok := sa.HelipadWorldPos(base, padIdx); ok {
		plane.CurPos = padPos
	}
	plane.StartHelicopterTakeoff()
	return plane, padIdx, true
}

// takeOffCooldown 返回指定起飞点的实际冷却秒数（点覆盖 > 舰船默认）。
func (sa *ShipAircraft) takeOffCooldown(point TakeoffPoint) float64 {
	if point.TakeOffTime > 0 {
		return point.TakeOffTime
	}
	return sa.TakeOffTime
}

// matchingGroupIdx 返回该起飞点可用的编组下标：目标类型匹配、有库存、
// 机型在白名单内，并且运行时航程足够飞到目标。
func (sa *ShipAircraft) matchingGroupIdx(
	point TakeoffPoint,
	targetObjType object.Type,
	requiredRange float64,
	requireAntiSub bool,
) int {
	if len(sa.Groups) == 0 {
		return -1
	}
	start := 0
	if sa.nextGroupCursor != nil {
		start = sa.nextGroupCursor[targetObjType] % len(sa.Groups)
	}
	for offset := 0; offset < len(sa.Groups); offset++ {
		idx := (start + offset) % len(sa.Groups)
		g := sa.Groups[idx]
		if !sa.takeoffGroupMatches(g, targetObjType, requiredRange, requireAntiSub) ||
			!takeoffGroupFitsPoint(g.Name, point) {
			continue
		}
		return idx
	}
	return -1
}

// takeoffGroupMatches 判断编组是否有库存、能带适合该目标的挂载并满足航程要求。
func (sa *ShipAircraft) takeoffGroupMatches(
	group PlaneGroup, targetObjType object.Type, requiredRange float64, requireAntiSub bool,
) bool {
	if group.CurCount <= 0 {
		return false
	}
	template, ok := GetPlaneLoadoutForTarget(group.Name, targetObjType)
	if !ok {
		return false
	}
	if requireAntiSub && !template.HasAntiSubWeapon() {
		return false
	}
	if requiredRange > 0 {
		if template.Range > 0 && template.Range < requiredRange {
			return false
		}
	}
	return true
}

// takeoffGroupFitsPoint 判断飞机机型是否在起飞点的服务白名单内。
func takeoffGroupFitsPoint(planeName string, point TakeoffPoint) bool {
	return len(point.PlaneTypes) == 0 || slices.Contains(point.PlaneTypes, planeTypeOf(planeName))
}

// takeoffWaveGapTicks 返回同型弹射波次与相邻起飞点避让的时间窗口（游戏拍）。
func (sa *ShipAircraft) takeoffWaveGapTicks() int64 {
	if sa.deck == nil || sa.deck.AdjacentTakeoffGap <= 0 {
		return 0
	}
	return ReloadTicks(sa.deck.AdjacentTakeoffGap)
}

// takeoffPointsAdjacent 判断两个起飞点是否属于同一舰体上的相邻弹射位。
// 同一 Hull 内按配置顺序相邻才视为相邻；中间隔着同 Hull 的其他点或不同 Hull 均不算。
func (sa *ShipAircraft) takeoffPointsAdjacent(a, b int) bool {
	if a == b || sa.deck == nil {
		return false
	}
	points := sa.deck.TakeoffPoints
	if a < 0 || b < 0 || a >= len(points) || b >= len(points) {
		return false
	}
	hull := points[a].Hull
	if hull == "" || points[b].Hull != hull {
		return false
	}
	lo, hi := a, b
	if lo > hi {
		lo, hi = hi, lo
	}
	for idx := lo + 1; idx < hi; idx++ {
		if points[idx].Hull == hull {
			return false
		}
	}
	return true
}

// takeoffPointReady 判断起飞点自身冷却与相邻弹射避让窗口是否都已结束。
func (sa *ShipAircraft) takeoffPointReady(idx int, nowTick int64) bool {
	point := sa.deck.TakeoffPoints[idx]
	cooldown := sa.takeOffCooldown(point)
	if cooldown > 0 &&
		sa.takeoffPointTicks[idx] > 0 &&
		sa.takeoffPointTicks[idx]+ReloadTicks(cooldown) > nowTick {
		return false
	}
	gapTicks := sa.takeoffWaveGapTicks()
	for other := range sa.deck.TakeoffPoints {
		if !sa.takeoffPointsAdjacent(idx, other) {
			continue
		}
		last := sa.takeoffPointTicks[other]
		if last <= 0 {
			continue
		}
		if gapTicks > 0 && nowTick < last+gapTicks {
			return false
		}
		if gapTicks == 0 && last == nowTick {
			return false
		}
	}
	return true
}

// takeoffWaveActive 判断当前拍是否仍处于上一轮同型弹射波次内。
func (sa *ShipAircraft) takeoffWaveActive(nowTick int64) bool {
	gapTicks := sa.takeoffWaveGapTicks()
	if gapTicks <= 0 || sa.LatestTakeOffTick <= 0 ||
		sa.takeoffWaveTarget == object.TypeNone || sa.takeoffWaveGroup < 0 {
		return false
	}
	return nowTick >= sa.LatestTakeOffTick && nowTick-sa.LatestTakeOffTick <= gapTicks
}

// TakeoffWaveTargetType 返回当前同型弹射波次偏好的目标类型，供基地调度在邻接波次内保持同型。
func (sa *ShipAircraft) TakeoffWaveTargetType(nowTick int64) (object.Type, bool) {
	if !sa.takeoffWaveActive(nowTick) ||
		sa.takeoffWaveGroup >= len(sa.Groups) ||
		sa.Groups[sa.takeoffWaveGroup].CurCount <= 0 {
		return object.TypeNone, false
	}
	return sa.takeoffWaveTarget, true
}

// takeoffWaveCapacity 返回编组一轮同型波次能使用的起飞点数。
func (sa *ShipAircraft) takeoffWaveCapacity(groupIdx int) int {
	if sa.deck == nil || groupIdx < 0 || groupIdx >= len(sa.Groups) {
		return 0
	}
	name := sa.Groups[groupIdx].Name
	capacity := 0
	for _, point := range sa.deck.TakeoffPoints {
		if takeoffGroupFitsPoint(name, point) {
			capacity++
		}
	}
	return capacity
}

// tryTakeoffGroup 为该编组寻找第一个可用且允许其机型弹射的起飞点。
func (sa *ShipAircraft) tryTakeoffGroup(
	groupIdx int, targetObjType object.Type, requiredRange float64, nowTick int64,
	requireAntiSub bool,
) (int, bool) {
	group := sa.Groups[groupIdx]
	if !sa.takeoffGroupMatches(group, targetObjType, requiredRange, requireAntiSub) {
		return -1, false
	}
	for pointIdx := range sa.deck.TakeoffPoints {
		point := sa.deck.TakeoffPoints[pointIdx]
		if !takeoffGroupFitsPoint(group.Name, point) {
			continue
		}
		if sa.takeoffPointReady(pointIdx, nowTick) {
			return pointIdx, true
		}
	}
	return -1, false
}

// selectTakeoffPoint 先选飞机编组再选可用弹射点：同一波次窗口内优先保持同一机型。
func (sa *ShipAircraft) selectTakeoffPoint(
	targetObjType object.Type, requiredRange float64, nowTick int64, requireAntiSub bool,
) (pointIdx, groupIdx int) {
	groupCount := len(sa.Groups)
	if groupCount == 0 || sa.deck == nil || len(sa.deck.TakeoffPoints) == 0 {
		return -1, -1
	}
	waveGroup := -1
	if sa.takeoffWaveActive(nowTick) && sa.takeoffWaveTarget == targetObjType &&
		sa.takeoffWaveGroup < groupCount {
		waveGroup = sa.takeoffWaveGroup
		if idx, ok := sa.tryTakeoffGroup(waveGroup, targetObjType, requiredRange, nowTick, requireAntiSub); ok {
			return idx, waveGroup
		}
	}
	start := 0
	if sa.nextGroupCursor != nil {
		start = sa.nextGroupCursor[targetObjType] % groupCount
	}
	for offset := 0; offset < groupCount; offset++ {
		idx := (start + offset) % groupCount
		if idx == waveGroup {
			continue
		}
		if pointIdx, ok := sa.tryTakeoffGroup(idx, targetObjType, requiredRange, nowTick, requireAntiSub); ok {
			return pointIdx, idx
		}
	}
	return -1, -1
}

// markTakeoff 记录弹射点占用、当前同型波次与下一轮编组游标。
func (sa *ShipAircraft) markTakeoff(
	pointIdx, groupIdx int, targetObjType object.Type, nowTick int64,
) {
	sa.takeoffPointTicks[pointIdx] = nowTick
	sa.LatestTakeOffTick = nowTick
	continuedWave := sa.takeoffWaveActive(nowTick) &&
		sa.takeoffWaveTarget == targetObjType &&
		sa.takeoffWaveGroup == groupIdx
	if !continuedWave {
		if sa.nextGroupCursor == nil {
			sa.nextGroupCursor = map[object.Type]int{}
		}
		sa.nextGroupCursor[targetObjType] = (groupIdx + 1) % len(sa.Groups)
		sa.takeoffWaveLaunches = 0
	}
	sa.takeoffWaveTarget = targetObjType
	sa.takeoffWaveGroup = groupIdx
	sa.takeoffWaveLaunches++
	if capacity := sa.takeoffWaveCapacity(groupIdx); capacity > 0 && sa.takeoffWaveLaunches >= capacity {
		// 一轮覆盖全部可用弹射位后立即结束同型窗口；下一批（即使只隔 1.5 秒）
		// 从下一编组开始，甲乙两型按波次轮流升空，避免先起飞机型永久占甲板。
		sa.takeoffWaveTarget = object.TypeNone
		sa.takeoffWaveGroup = -1
		sa.takeoffWaveLaunches = 0
	}
}

// planeTypeOf 查询飞机模板的机型；未知飞机返回空值（不匹配任何白名单）。
func planeTypeOf(name string) PlaneType {
	if p, ok := PlaneMap[name]; ok {
		return p.Type
	}
	return ""
}

// RequestLanding 为返航飞机分配稳定的回收槽位。
func (sa *ShipAircraft) RequestLanding(planeUID string) int {
	if slot, exists := sa.landingSlots[planeUID]; exists {
		return slot
	}

	usedSlots := make([]bool, len(sa.landingSlots)+1)
	for _, slot := range sa.landingSlots {
		if slot < len(usedSlots) {
			usedSlots[slot] = true
		}
	}
	slot := 0
	for usedSlots[slot] {
		slot++
	}
	if sa.landingSlots == nil {
		sa.landingSlots = map[string]int{}
	}
	sa.landingSlots[planeUID] = slot
	if laneCount := len(sa.landingConfigs()); laneCount > 1 {
		if sa.landingLaneBySlot == nil {
			sa.landingLaneBySlot = map[int]int{}
		}
		usedLanes := make([]bool, laneCount)
		for activeSlot, lane := range sa.landingLaneBySlot {
			if activeSlot == slot {
				continue
			}
			if lane >= 0 && lane < laneCount {
				usedLanes[lane] = true
			}
		}
		startLane := sa.nextLandingLane % laneCount
		lane := startLane
		for offset := 0; offset < laneCount; offset++ {
			candidate := (startLane + offset) % laneCount
			if !usedLanes[candidate] {
				lane = candidate
				break
			}
		}
		sa.landingLaneBySlot[slot] = lane
		sa.nextLandingLane = (lane + 1) % laneCount
	}
	return slot
}

// CancelLanding 将飞机从回收槽位中移除。
func (sa *ShipAircraft) CancelLanding(planeUID string) {
	if slot, ok := sa.landingSlots[planeUID]; ok {
		delete(sa.landingLaneBySlot, slot)
	}
	delete(sa.landingSlots, planeUID)
}

// CanTakeOffWithinRange 判断基地是否有库存中的机型可以到达指定距离。
// 这里不检查起飞点冷却，目标规划只需要知道机型能力。
func (sa *ShipAircraft) CanTakeOffWithinRange(targetObjType object.Type, requiredRange float64) bool {
	return sa.canTakeOffWithinRange(targetObjType, requiredRange, false)
}

// CanTakeOffWithinRangeASW 判断基地是否有能到达指定距离且可攻击下潜潜艇的编组。
func (sa *ShipAircraft) CanTakeOffWithinRangeASW(targetObjType object.Type, requiredRange float64) bool {
	return sa.canTakeOffWithinRange(targetObjType, requiredRange, true)
}

func (sa *ShipAircraft) canTakeOffWithinRange(
	targetObjType object.Type, requiredRange float64, requireAntiSub bool,
) bool {
	if sa == nil || sa.Disable || sa.deck == nil {
		return false
	}
	for _, point := range sa.deck.TakeoffPoints {
		if sa.matchingGroupIdx(point, targetObjType, requiredRange, requireAntiSub) >= 0 {
			return true
		}
	}
	return false
}

// TakeOff 起飞战机（不区分飞机种类，只看打击对象类型）。
// 每个起飞点独立冷却；同舰体相邻点在同一拍及避让窗口内互斥，不同舰体可并行。
// 同一窗口优先延续同型编组，planeTypes 白名单实现「长起飞点专供轰炸机 / 鱼雷机」。
func (sa *ShipAircraft) TakeOff(base AircraftBase, targetObjType object.Type) *Plane {
	return sa.takeOff(base, targetObjType, 0, false)
}

// TakeOffASW 起飞一架能攻击下潜潜艇的飞机；没有反潜挂载时返回 nil。
func (sa *ShipAircraft) TakeOffASW(base AircraftBase, targetObjType object.Type) *Plane {
	return sa.takeOff(base, targetObjType, 0, true)
}

// TakeOffScout 起飞一架侦察机，并把剩余航程翻倍。模板上的航程不变。
func (sa *ShipAircraft) TakeOffScout(base AircraftBase) *Plane {
	if sa.Disable || sa.deck == nil || len(sa.deck.TakeoffPoints) == 0 {
		return nil
	}
	// 同上：潜艇没浮出水面就不能弹射侦察机。
	if !CanOperateAircraft(base) {
		return nil
	}
	sa.ensureTakeoffPointTicks()
	nowTick := max(SimTick(), 1)
	for idx, point := range sa.deck.TakeoffPoints {
		// 这个起飞点还在冷却或被相邻点避让窗口挡住就换下一个。
		if !sa.takeoffPointReady(idx, nowTick) {
			continue
		}
		// 只从类型为 scout 的编组里扣一架。
		groupIdx := sa.scoutGroupIdx()
		if groupIdx < 0 {
			continue
		}
		sa.Groups[groupIdx].CurCount--
		sa.takeoffPointTicks[idx] = nowTick
		sa.LatestTakeOffTick = nowTick
		sa.takeoffWaveTarget = object.TypeNone
		sa.takeoffWaveGroup = -1
		plane := NewPlane(
			sa.Groups[groupIdx].Name,
			base.BasePos(), base.BaseRotation(),
			base.BaseUid(), base.BaseBelongPlayer(),
		)
		// 只加这一架的剩余航程。模板上的航程留给图鉴，不改。
		plane.RemainRange *= 2
		plane.StartTakeoff(base, point)
		return plane
	}
	return nil
}

func (sa *ShipAircraft) scoutGroupIdx() int {
	for idx, group := range sa.Groups {
		if group.CurCount <= 0 {
			continue
		}
		plane, ok := PlaneMap[group.Name]
		if ok && plane.Type == PlaneTypeScout {
			return idx
		}
	}
	return -1
}

func (sa *ShipAircraft) ScoutStock() int {
	total := 0
	for _, group := range sa.Groups {
		plane, ok := PlaneMap[group.Name]
		if ok && plane.Type == PlaneTypeScout {
			total += int(group.CurCount)
		}
	}
	return total
}

// StandbyCount 返回甲板上仍可出击的飞机总数，供战舰图标行判断航空状态。
func (sa *ShipAircraft) StandbyCount() int {
	total := 0
	for _, group := range sa.Groups {
		if plane, ok := PlaneMap[group.Name]; ok && plane.IsHelicopter() {
			continue
		}
		total += int(group.CurCount)
	}
	return total
}

// searchMinStock 搜索出击的最低库存：起飞后甲板上还要留一架。
const searchMinStock = 2

// CanSearch 这个基地现在能不能派搜索机。库存不够时把最后几架留在甲板上。
func (sa *ShipAircraft) CanSearch() bool { return sa.SearchStock() >= searchMinStock }

// SearchStock 返回这个基地还能拿来搜索出击的飞机数。
// 侦察机够用就只算侦察机，否则退回全部可用机——二战航母本来也常用鱼雷机做搜索。
func (sa *ShipAircraft) SearchStock() int {
	if total := sa.ScoutStock(); total >= searchMinStock {
		return total
	}
	total := 0
	for _, group := range sa.Groups {
		total += int(group.CurCount)
	}
	return total
}

// TakeOffSearch 起飞一架搜索机：侦察机够用就派侦察机（剩余航程翻倍），
// 否则用打击机顶上。
func (sa *ShipAircraft) TakeOffSearch(base AircraftBase) *Plane {
	if sa.ScoutStock() >= searchMinStock {
		return sa.TakeOffScout(base)
	}
	return sa.TakeOff(base, object.TypeShip)
}

// CanManualScout 玩家手动侦察现在能不能派机。
// 与自动搜索不同，玩家明确下单时不再保留甲板库存。
func (sa *ShipAircraft) CanManualScout() bool {
	return sa.ScoutStock() >= 1 || sa.strikeStock() >= 1
}

// TakeoffPointCount 返回起飞点（弹射器）数量。
// 没有甲板模板的旧单位返回 0，由调用方退化为 1 架。
func (sa *ShipAircraft) TakeoffPointCount() int {
	if sa == nil || sa.deck == nil {
		return 0
	}
	return len(sa.deck.TakeoffPoints)
}

// CarrierManualScoutLimit 航母同时可保有手动侦察机的上限。
// 航母能按多个搜索方向各放一架，不受弹射器数量限制；
// 战列舰 / 巡洋舰的水上侦察机仍按弹射器数量算。
const CarrierManualScoutLimit = 6

// ManualScoutLimit 返回基地同时可保有手动侦察机的上限：
// 航母固定 CarrierManualScoutLimit 架；其他舰船与机场按起飞点（弹射器）数量，
// 没有甲板信息时退化为 1 架。
func ManualScoutLimit(base AircraftBase) int {
	if ship, ok := base.(*BattleShip); ok && ship.Type.IsCarrierLike() {
		return CarrierManualScoutLimit
	}
	if base != nil {
		if aircraft := base.BaseAircraft(); aircraft != nil {
			if count := aircraft.TakeoffPointCount(); count > 0 {
				return count
			}
		}
	}
	return 1
}

// TakeOffManualScout 起飞一架手动侦察机：有侦察机就优先派侦察机
// （剩余航程翻倍），没有就派一架对舰打击机顶上，和历史上一线航母
// 拿鱼雷机 / 轰炸机做搜索的做法一致。
func (sa *ShipAircraft) TakeOffManualScout(base AircraftBase) *Plane {
	if sa.ScoutStock() >= 1 {
		return sa.TakeOffScout(base)
	}
	return sa.TakeOff(base, object.TypeShip)
}

// strikeStock 基地上还能出击的对舰打击机数量。
func (sa *ShipAircraft) strikeStock() int {
	total := 0
	for _, group := range sa.Groups {
		if _, ok := GetPlaneLoadoutForTarget(group.Name, object.TypeShip); ok {
			total += int(group.CurCount)
		}
	}
	return total
}

// TakeOffWithinRange 起飞一架能够到达指定距离的飞机。
func (sa *ShipAircraft) TakeOffWithinRange(
	base AircraftBase,
	targetObjType object.Type,
	requiredRange float64,
) *Plane {
	return sa.takeOff(base, targetObjType, requiredRange, false)
}

// TakeOffWithinRangeASW 起飞一架能到达目标且能攻击下潜潜艇的飞机。
func (sa *ShipAircraft) TakeOffWithinRangeASW(
	base AircraftBase,
	targetObjType object.Type,
	requiredRange float64,
) *Plane {
	return sa.takeOff(base, targetObjType, requiredRange, true)
}

// takeOff 是普通起飞和航程约束起飞的共同实现。
// requiredRange 大于 0 时，只考虑运行时航程足够到达目标的机型。
func (sa *ShipAircraft) takeOff(
	base AircraftBase,
	targetObjType object.Type,
	requiredRange float64,
	requireAntiSub bool,
) *Plane {
	// 禁止起飞只阻止新飞机离舰，不影响已经出击飞机继续作战或返航。
	if sa.Disable {
		return nil
	}
	if sa.deck == nil || len(sa.deck.TakeoffPoints) == 0 {
		return nil
	}
	// 潜艇下潜时弹射器在水下，不能放飞新机；已经出击的飞机不受影响。
	if !CanOperateAircraft(base) {
		return nil
	}
	sa.ensureTakeoffPointTicks()

	nowTick := max(SimTick(), 1)
	pointIdx, groupIdx := sa.selectTakeoffPoint(targetObjType, requiredRange, nowTick, requireAntiSub)
	if pointIdx < 0 {
		return nil
	}
	sa.markTakeoff(pointIdx, groupIdx, targetObjType, nowTick)
	sa.Groups[groupIdx].CurCount--
	name := sa.Groups[groupIdx].Name
	template, ok := GetPlaneLoadoutForTarget(name, targetObjType)
	if !ok {
		return nil
	}
	plane := NewPlaneWithLoadout(
		name, template.LoadoutId,
		base.BasePos(), base.BaseRotation(),
		base.BaseUid(), base.BaseBelongPlayer(),
	)
	plane.StartTakeoff(base, sa.deck.TakeoffPoints[pointIdx])
	return plane
}

// Recovery 回收飞机，返回是否恢复库存（飞机血量低于 15% 时无回收价值）。
func (sa *ShipAircraft) Recovery(plane *Plane) bool {
	sa.CancelLanding(plane.Uid)
	// 飞机血量低于 15% 时，没有回收价值
	if plane.CurHP/plane.TotalHP < 0.15 {
		return false
	}
	// 逐个组按名称匹配
	for idx, g := range sa.Groups {
		if g.Name != plane.Name {
			continue
		}
		if g.CurCount >= g.MaxCount {
			continue
		}
		// 添加库存数量（非指针需要通过索引修改）
		sa.Groups[idx].CurCount++
		return true
	}
	return false
}
