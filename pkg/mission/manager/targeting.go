package manager

import (
	"sort"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/targeting"
)

// markTargetingDirty 标记目标计划需要重算，实际计算会合并到下一次调度。
func (m *MissionManager) markTargetingDirty() {
	m.targetingDirty = true
}

// updateTargetPlanning 在低频模拟帧生成目标计划，并优先消费已有结果。
// 正式游戏走同步分支，在当前拍内构建计划；异步分支保留给测试，主线程只做
// 快照复制和 O(1) 结果切换。
func (m *MissionManager) updateTargetPlanning() {
	if m.targetingResults == nil {
		m.targetingResults = make(chan targeting.Plan, 1)
	}
	if m.targetingCursors == nil {
		m.targetingCursors = map[string]map[object.Type]int{}
	}

	select {
	case plan := <-m.targetingResults:
		if plan.Revision >= m.targetingPlan.Revision {
			m.targetingPlan = plan
			m.clampTargetingCursors()
		}
		m.targetingBusy = false
	default:
	}

	if m.targetingBusy {
		return
	}
	intervalReady := m.targetingLastRequestTick == 0 ||
		m.simTick-m.targetingLastRequestTick >= targeting.ReplanIntervalTicks
	planExpired := m.targetingPlan.ComputedTick == 0 ||
		m.simTick-m.targetingPlan.ComputedTick >= targeting.PlanTTLTicks
	if (!m.targetingDirty && !planExpired) || !intervalReady {
		return
	}

	snapshot := m.buildTargetingSnapshot()
	if m.syncTargeting {
		m.targetingPlan = targeting.BuildPlan(snapshot)
		m.clampTargetingCursors()
		m.targetingBusy = false
		m.targetingDirty = false
		m.targetingLastRequestTick = m.simTick
		return
	}
	m.targetingBusy = true
	m.targetingDirty = false
	m.targetingLastRequestTick = m.simTick
	results := m.targetingResults
	go func() {
		plan := targeting.BuildPlan(snapshot)
		select {
		case results <- plan:
		default:
		}
	}()
}

// SetSyncTargeting 让目标规划在当前 tick 内同步完成。
// 正式游戏与 headless 都开启，避免 goroutine 完成时机随速度档变化；异步分支仅用于测试。
func (m *MissionManager) SetSyncTargeting(sync bool) {
	m.syncTargeting = sync
	if sync {
		m.targetingBusy = false
	}
}

// buildTargetingSnapshot 复制主线程状态，生成后台规划所需的不可变输入。
func (m *MissionManager) buildTargetingSnapshot() targeting.Snapshot {
	snapshot := targeting.Snapshot{
		Tick:        m.simTick,
		Bases:       make([]targeting.Base, 0, len(m.state.Arena.Airfields)+len(m.state.Arena.Ships)),
		Planes:      make([]targeting.Plane, 0, len(m.state.Arena.Planes)),
		EnemyShips:  make([]targeting.EnemyShip, 0, len(m.state.Arena.Ships)),
		EnemyPlanes: make([]targeting.EnemyPlane, 0, len(m.state.Arena.Planes)),
	}

	for _, airfield := range m.state.Arena.OrderedAirfields() {
		if !airfield.Aircraft.HasPlane {
			continue
		}
		groups := snapshotPlaneGroups(airfield.Aircraft.Groups)
		if airfield.Disabled {
			for idx := range groups {
				groups[idx].Available = 0
			}
		}
		snapshot.Bases = append(snapshot.Bases, targeting.Base{
			UID:    airfield.Uid,
			Player: airfield.BelongPlayer,
			Pos:    targeting.Point{X: airfield.Pos.RX, Y: airfield.Pos.RY},
			Groups: groups,
		})
	}
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship.CurHP <= 0 || !ship.Aircraft.HasPlane {
			continue
		}
		snapshot.Bases = append(snapshot.Bases, targeting.Base{
			UID:    ship.Uid,
			Player: ship.BelongPlayer,
			Pos:    targeting.Point{X: ship.CurPos.RX, Y: ship.CurPos.RY},
			Groups: snapshotPlaneGroups(ship.Aircraft.Groups),
		})
	}

	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.CurHP <= 0 {
			continue
		}
		if plane.IsCruising() && m.opponentCanSee(plane.BelongPlayer, plane.CurPos.MX, plane.CurPos.MY) {
			threat := float64(plane.CombatPower.Total) / 100
			if threat <= 0 {
				threat = 0.5
			}
			snapshot.EnemyPlanes = append(snapshot.EnemyPlanes, targeting.EnemyPlane{
				UID:      plane.Uid,
				Player:   plane.BelongPlayer,
				Pos:      targeting.Point{X: plane.CurPos.RX, Y: plane.CurPos.RY},
				Threat:   threat,
				Airborne: true,
			})
		}
		targetType := snapshotPlaneTargetType(plane)
		if targetType == object.TypeNone {
			continue
		}
		snapshot.Planes = append(snapshot.Planes, targeting.Plane{
			UID:        plane.Uid,
			BaseUID:    plane.BelongShip,
			Player:     plane.BelongPlayer,
			TargetType: targetType,
			TargetUID:  plane.CurAttackTarget,
			Pos:        targeting.Point{X: plane.CurPos.RX, Y: plane.CurPos.RY},
		})
	}
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship.CurHP <= 0 {
			continue
		}
		if !m.opponentCanSeeShip(ship.BelongPlayer, ship) {
			continue
		}
		snapshot.EnemyShips = append(snapshot.EnemyShips, targeting.EnemyShip{
			UID:    ship.Uid,
			Player: ship.BelongPlayer,
			Pos:    targeting.Point{X: ship.CurPos.RX, Y: ship.CurPos.RY},
			Value:  shipTargetingValue(ship),
		})
	}
	// 快照来自 map；按 UID 排序后，后台/同步规划不受插入顺序影响。
	sort.Slice(snapshot.Bases, func(i, j int) bool { return snapshot.Bases[i].UID < snapshot.Bases[j].UID })
	sort.Slice(snapshot.Planes, func(i, j int) bool { return snapshot.Planes[i].UID < snapshot.Planes[j].UID })
	sort.Slice(
		snapshot.EnemyShips,
		func(i, j int) bool { return snapshot.EnemyShips[i].UID < snapshot.EnemyShips[j].UID },
	)
	sort.Slice(
		snapshot.EnemyPlanes,
		func(i, j int) bool { return snapshot.EnemyPlanes[i].UID < snapshot.EnemyPlanes[j].UID },
	)
	return snapshot
}

// opponentCanSee 敌方单位是否被某个对手看见。
// 两方各打对方，所以一艘船只要对手没开迷雾，或者对手的可见格盖到它，就进入快照。
func (m *MissionManager) opponentCanSee(owner faction.Player, mx, my int) bool {
	if !m.state.Core.FogOfWar {
		return true
	}
	for player := range m.state.Player.Visions {
		if player == owner {
			continue
		}
		if m.state.SeenBy(player, mx, my) {
			return true
		}
	}
	return false
}

// opponentCanSeeShip 敌方是否被任一对手看见：水面按迷雾规则，
// 水下潜艇只认声呐探测记忆（探测独立于迷雾）。
func (m *MissionManager) opponentCanSeeShip(owner faction.Player, ship *objUnit.BattleShip) bool {
	if !ship.Submerged() {
		return m.opponentCanSee(owner, ship.CurPos.MX, ship.CurPos.MY)
	}
	now := m.state.Core.SimTick
	for player, detection := range ship.Submarine.DetectedBy {
		if player != owner && detection.UntilTick > now {
			return true
		}
	}
	return false
}

// snapshotPlaneTargetType 返回飞机运行时使用的攻击目标类型。
func snapshotPlaneTargetType(plane *objUnit.Plane) object.Type {
	if plane.Name != "" {
		if _, ok := objUnit.PlaneMap[plane.Name]; ok {
			return plane.AttackObjType()
		}
	}
	switch plane.Type {
	case objUnit.PlaneTypeFighter:
		return object.TypePlane
	case objUnit.PlaneTypeDiveBomber,
		objUnit.PlaneTypeLevelBomber,
		objUnit.PlaneTypeTorpedoBomber,
		objUnit.PlaneTypeAttacker:
		return object.TypeShip
	default:
		return object.TypeNone
	}
}

// snapshotPlaneGroups 把机库编组转换成规划器使用的机型范围和库存信息。
func snapshotPlaneGroups(groups []objUnit.PlaneGroup) []targeting.Group {
	result := make([]targeting.Group, 0, len(groups))
	for _, group := range groups {
		if group.CurCount <= 0 {
			continue
		}
		for _, targetType := range objUnit.GetPlaneTargetObjTypes(group.Name) {
			plane, ok := objUnit.GetPlaneLoadoutForTarget(group.Name, targetType)
			if !ok {
				continue
			}
			result = append(result, targeting.Group{
				Name:       group.Name,
				TargetType: targetType,
				Available:  group.CurCount,
				Range:      plane.Range,
			})
		}
	}
	return result
}

// shipTargetingValue 按舰种返回对舰目标的基础价值。
func shipTargetingValue(ship *objUnit.BattleShip) float64 {
	switch ship.Type {
	case objUnit.ShipTypeAircraftCarrier, objUnit.ShipTypeAmphibs:
		return 1
	case objUnit.ShipTypeBattleShip:
		return 0.85
	case objUnit.ShipTypeCruiser:
		return 0.60
	case objUnit.ShipTypeDestroyer, objUnit.ShipTypeFrigate, objUnit.ShipTypeSubmarine:
		return 0.35
	case objUnit.ShipTypeTorpedoBoat:
		return 0.20
	default:
		return 0.10
	}
}

// payloadDamage 返回一架飞机尚未投放的对舰弹药总伤害（炸弹 + 鱼雷），
// 用于判断这一波载弹能否一波带走目标；未注册的弹药按 0 计。
func payloadDamage(plane *objUnit.Plane) float64 {
	if plane == nil {
		return 0
	}
	total := 0.0
	for _, bomb := range plane.Weapon.Bombs {
		if bomb != nil && !bomb.Released {
			total += bulletDamage(bomb.BulletName)
		}
	}
	for _, torpedo := range plane.Weapon.Torpedoes {
		if torpedo != nil && !torpedo.Released {
			total += bulletDamage(torpedo.BulletName)
		}
	}
	for _, missile := range plane.Weapon.Missiles {
		if missile == nil || missile.Unloaded {
			continue
		}
		if len(missile.Loadout) > 0 {
			for i := range missile.Loadout {
				ammo := &missile.Loadout[i]
				if ammo.AntiShip {
					total += float64(ammo.Loaded+ammo.Spare) * bulletDamage(ammo.BulletName)
				}
			}
			continue
		}
		if missile.AntiShip {
			total += float64(missile.AmmoLeft()) * bulletDamage(missile.BulletName)
		}
	}
	return total
}

// maxGroupPayloadDamage 返回基地指定目标类型下，可出机型模板中的最大单机载弹伤害。
func maxGroupPayloadDamage(aircraft *objUnit.ShipAircraft, targetType object.Type) float64 {
	if aircraft == nil {
		return 0
	}
	best := 0.0
	for _, group := range aircraft.Groups {
		if group.CurCount <= 0 {
			continue
		}
		if plane, ok := objUnit.GetPlaneLoadoutForTarget(group.Name, targetType); ok {
			best = max(best, payloadDamage(plane))
		}
	}
	return best
}

// bulletDamage 查询弹药面板伤害，未注册的弹药按 0 计。
func bulletDamage(bulletName string) float64 {
	if bullet, ok := objBullet.Map[bulletName]; ok && bullet != nil {
		return bullet.Damage
	}
	return 0
}

// oneSalvoKillablePrefer 返回「剩余载弹一波能带走」的候选判定函数；
// 载弹伤害为 0 时返回 nil，目标选择保持原有轮转行为。
func (m *MissionManager) oneSalvoKillablePrefer(payload float64) func(string) bool {
	if payload <= 0 {
		return nil
	}
	return func(uid string) bool {
		// 按面板伤害估算，未计装甲减免与散布，仅作偏好而非硬保证
		target := m.state.Arena.Ships[uid]
		return target != nil && target.CurHP > 0 && target.CurHP <= payload
	}
}

// peekTargetUID 查看基地游标处第一个有效目标，但不推进游标。
func (m *MissionManager) peekTargetUID(baseUID string, targetType object.Type) (string, bool) {
	idx, uid, ok := m.findTargetAtCursor(baseUID, targetType)
	if ok {
		m.setTargetCursor(baseUID, targetType, idx)
	}
	return uid, ok
}

// peekTargetUIDWhere 查看游标后第一个满足条件的有效目标，但不推进游标。
// prefer 非空时优先返回满足 prefer 的候选，没有则回退到第一个满足 accept 的目标。
func (m *MissionManager) peekTargetUIDWhere(
	baseUID string,
	targetType object.Type,
	accept func(string) bool,
	prefer func(string) bool,
) (string, bool) {
	idx, uid, ok := m.findTargetAtCursorWhere(baseUID, targetType, accept, prefer)
	if ok {
		m.setTargetCursor(baseUID, targetType, idx)
	}
	return uid, ok
}

// nextTargetUID 取出基地游标处的有效目标，并推进游标。
func (m *MissionManager) nextTargetUID(baseUID string, targetType object.Type) (string, bool) {
	idx, uid, ok := m.findTargetAtCursor(baseUID, targetType)
	if !ok {
		return "", false
	}
	m.advanceTargetCursor(baseUID, targetType, idx)
	return uid, true
}

// nextTargetUIDForPlane 为已起飞飞机选择当前 RemainRange 足够到达的下一个目标。
// loads 是本帧各目标已分配的火力，用于跳过名额已满的空中目标或超出两倍残血预算的敌舰。
// 对舰目标优先挑选「剩余载弹一波能带走」的敌舰，让整舱投给残血目标；
// 没有合适目标时回退到游标轮转顺序。
func (m *MissionManager) nextTargetUIDForPlane(plane *objUnit.Plane, loads map[string]targetLoad) (string, bool) {
	targetType := plane.AttackObjType()
	payload := payloadDamage(plane)
	accept := func(uid string) bool {
		if !m.targetHasSlotFor(plane.BelongShip, targetType, uid, loads, payload) ||
			!m.targetReachableByPlane(plane, uid, targetType) {
			return false
		}
		// 对舰任务要求至少还有一件能对该舰投放的弹药；只剩反潜深弹的飞机
		// 不应再被派去水面舰上方盘旋，交给调用方转返航。
		if targetType == object.TypeShip {
			target := m.state.Arena.Ships[uid]
			return target != nil && plane.HasUsableOrdnanceFor(target)
		}
		return true
	}
	var prefer func(string) bool
	if targetType == object.TypeShip {
		prefer = m.oneSalvoKillablePrefer(payload)
	}
	idx, uid, ok := m.findTargetAtCursorWhere(plane.BelongShip, targetType, accept, prefer)
	if !ok {
		return "", false
	}
	m.advanceTargetCursor(plane.BelongShip, targetType, idx)
	return uid, true
}

// targetLoad 记录一个目标当前已分配的火力。
// 空中目标只关心 planes 是否已达 maxAirAttackersPerTarget；
// 对舰目标同时按基地累计 damage：每艘航母/机场拥有自己的出击预算，
// 先起飞的基地占满全局额度后，后面的航母仍能派出自己的攻击波。
type targetLoad struct {
	planes int
	damage float64
	byBase map[string]targetBaseLoad
}

// targetBaseLoad 是一个基地对同一目标已承诺的架数与理论载弹伤害。
type targetBaseLoad struct {
	planes int
	damage float64
}

// targetHasSlotFor 判断这个目标还能不能再分给一架飞机。
// 空中目标用固定名额，避免迷雾下整个 CAP 围殴一两架可见敌机；
// 对舰目标按基地独立预算：每个基地允许把理论伤害堆到目标当前 HP 的
// shipAttackerOverkillFactor 倍（飞机可能被击落、投弹可能 miss）；
// 多个基地同时集火时再用全局 shipAttackerGlobalOverkillFactor 兜底。
// 任何基地对空目标的第一架都放行，避免残血目标无人收尾。
func (m *MissionManager) targetHasSlotFor(
	baseUID string, targetType object.Type, uid string, loads map[string]targetLoad, payload float64,
) bool {
	if loads == nil {
		return true
	}
	load := loads[uid]
	switch targetType {
	case object.TypePlane:
		return load.planes < maxAirAttackersPerTarget
	case object.TypeShip:
		target := m.state.Arena.Ships[uid]
		if target == nil || target.CurHP <= 0 {
			return false
		}
		// 第一架必须放行：单机载弹可能就大于残血，但仍需要有人去补刀。
		if load.planes == 0 {
			return true
		}
		// 没有对舰载弹的飞机不应继续占用对舰目标。
		if payload <= 0 {
			return false
		}
		baseLoad := load.byBase[baseUID]
		// 每个基地的第一架不受其他基地的预算影响，避免先起飞的航母把后续航母饿死。
		if baseLoad.planes == 0 {
			return load.damage+payload <= target.CurHP*shipAttackerGlobalOverkillFactor
		}
		// 每个基地按自己的两倍残血预算判断，不吃其他基地的额度。
		if baseLoad.damage+payload > target.CurHP*shipAttackerOverkillFactor {
			return false
		}
		// 多个基地同时集火时，全局理论伤害不超过四倍残血。
		return load.damage+payload <= target.CurHP*shipAttackerGlobalOverkillFactor
	default:
		return true
	}
}

// findTargetAtCursor 从基地游标开始查找第一个仍然存在的目标。
func (m *MissionManager) findTargetAtCursor(baseUID string, targetType object.Type) (int, string, bool) {
	return m.findTargetAtCursorWhere(baseUID, targetType, nil, nil)
}

// findTargetAtCursorWhere 从基地游标开始查找满足 accept 条件的第一个有效目标。
// prefer 非空时优先返回满足 prefer 的候选（游标起扫一整圈），否则回退到
// 第一个满足 accept 的目标；扫描完整圈仍无结果时会将游标归零并标记计划失效。
func (m *MissionManager) findTargetAtCursorWhere(
	baseUID string,
	targetType object.Type,
	accept func(string) bool,
	prefer func(string) bool,
) (int, string, bool) {
	if m.targetingPlan.BaseQueues == nil {
		m.markTargetingDirty()
		return 0, "", false
	}
	queue := m.targetingPlan.BaseQueues[baseUID][targetType]
	if len(queue) == 0 {
		m.markTargetingDirty()
		return 0, "", false
	}

	cursor := m.targetCursor(baseUID, targetType)
	fallback := -1
	for offset := 0; offset < len(queue); offset++ {
		idx := (cursor + offset) % len(queue)
		uid := queue[idx].UID
		if !m.targetExists(uid, targetType) || (accept != nil && !accept(uid)) {
			continue
		}
		if prefer == nil || prefer(uid) {
			return idx, uid, true
		}
		if fallback < 0 {
			fallback = idx
		}
	}
	if fallback >= 0 {
		return fallback, queue[fallback].UID, true
	}
	m.setTargetCursor(baseUID, targetType, 0)
	m.markTargetingDirty()
	return 0, "", false
}

// targetReachableByPlane 判断飞机的剩余航程是否够飞抵目标并返航（作战半径检查）。
// 基地已不存在（航母被击沉等）时退回单程可达判定：飞机本就无处可返，
// 返航段交给消亡与着陆流程处理。
func (m *MissionManager) targetReachableByPlane(plane *objUnit.Plane, uid string, targetType object.Type) bool {
	if plane == nil || plane.RemainRange <= 0 {
		return false
	}
	targetDistance, ok := m.targetDistanceFrom(plane.CurPos, uid, targetType)
	if !ok {
		return false
	}
	base, ok := m.state.FindAircraftBase(plane.BelongShip)
	if !ok {
		return targetDistance <= plane.RemainRange
	}
	// 回程按「目标到基地」的真实距离计算，而不是把去程翻倍：航母会移动，
	// 飞机也可能从目标另一侧返航，两点间距离更接近实际返航航程。
	returnDistance, ok := m.targetDistanceFrom(base.BasePos(), uid, targetType)
	if !ok {
		return false
	}
	return targetDistance+returnDistance <= plane.RemainRange
}

// targetDistanceFrom 返回指定位置到目标当前位置的距离，并校验目标是否存活。
func (m *MissionManager) targetDistanceFrom(
	from objPos.MapPos,
	uid string,
	targetType object.Type,
) (float64, bool) {
	var targetPos objPos.MapPos
	switch targetType {
	case object.TypePlane:
		target := m.state.Arena.Planes[uid]
		if target == nil || target.CurHP <= 0 {
			return 0, false
		}
		targetPos = target.CurPos
	case object.TypeShip:
		target := m.state.Arena.Ships[uid]
		if target == nil || target.CurHP <= 0 {
			return 0, false
		}
		targetPos = target.CurPos
	default:
		return 0, false
	}
	return from.Distance(targetPos), true
}

// targetExists 判断目标是否仍然存在于任务状态中。
func (m *MissionManager) targetExists(uid string, targetType object.Type) bool {
	switch targetType {
	case object.TypePlane:
		target := m.state.Arena.Planes[uid]
		return target != nil && target.CurHP > 0
	case object.TypeShip:
		target := m.state.Arena.Ships[uid]
		return target != nil && target.CurHP > 0
	default:
		return false
	}
}

// targetCursor 返回基地在指定目标类型上的当前队列游标。
func (m *MissionManager) targetCursor(baseUID string, targetType object.Type) int {
	if m.targetingCursors == nil {
		m.targetingCursors = map[string]map[object.Type]int{}
	}
	if m.targetingCursors[baseUID] == nil {
		m.targetingCursors[baseUID] = map[object.Type]int{}
	}
	return m.targetingCursors[baseUID][targetType]
}

// setTargetCursor 设置基地在指定目标类型上的队列游标。
func (m *MissionManager) setTargetCursor(baseUID string, targetType object.Type, cursor int) {
	_ = m.targetCursor(baseUID, targetType)
	m.targetingCursors[baseUID][targetType] = cursor
}

// advanceTargetCursor 将基地游标推进到已消费目标的下一个位置并标记计划需要重算。
func (m *MissionManager) advanceTargetCursor(baseUID string, targetType object.Type, idx int) {
	queue := m.targetingPlan.BaseQueues[baseUID][targetType]
	if len(queue) == 0 {
		m.setTargetCursor(baseUID, targetType, 0)
		return
	}
	m.setTargetCursor(baseUID, targetType, (idx+1)%len(queue))
	m.markTargetingDirty()
}

// clampTargetingCursors 在新计划到达后把旧游标限制到新队列范围内，
// 并给还没有游标的基地设置稳定错开的起始位置，避免所有航母同时把第一波
// 砸向队列第一艘船、后面的航母因目标预算被占满而一架都派不出去。
func (m *MissionManager) clampTargetingCursors() {
	if m.targetingCursors == nil {
		m.targetingCursors = map[string]map[object.Type]int{}
	}
	baseUIDs := make([]string, 0, len(m.targetingPlan.BaseQueues))
	for baseUID := range m.targetingPlan.BaseQueues {
		baseUIDs = append(baseUIDs, baseUID)
	}
	if len(m.targetingPlan.BaseRank) > 0 {
		sort.SliceStable(baseUIDs, func(i, j int) bool {
			return m.targetingPlan.BaseRank[baseUIDs[i]] < m.targetingPlan.BaseRank[baseUIDs[j]]
		})
	} else {
		// 手工构造 Plan 的测试/旧计划没有 BaseRank，退回 UID 排序。
		sort.Strings(baseUIDs)
	}
	for baseIdx, baseUID := range baseUIDs {
		byType := m.targetingCursors[baseUID]
		if byType == nil {
			byType = map[object.Type]int{}
			m.targetingCursors[baseUID] = byType
		}
		for targetType, queue := range m.targetingPlan.BaseQueues[baseUID] {
			if len(queue) == 0 {
				byType[targetType] = 0
				continue
			}
			cursor, exists := byType[targetType]
			if !exists {
				byType[targetType] = baseIdx % len(queue)
				continue
			}
			byType[targetType] = cursor % len(queue)
		}
	}
}

// takeoffTargetTypes 返回基地当前库存中可出击的目标类型，顺序按机库编组排列。
func takeoffTargetTypes(aircraft *objUnit.ShipAircraft) []object.Type {
	if aircraft == nil {
		return nil
	}
	result := make([]object.Type, 0, len(aircraft.Groups))
	seen := map[object.Type]bool{}
	for _, group := range aircraft.Groups {
		if group.CurCount <= 0 {
			continue
		}
		for _, targetType := range objUnit.GetPlaneTargetObjTypes(group.Name) {
			if targetType == object.TypeNone || seen[targetType] {
				continue
			}
			seen[targetType] = true
			result = append(result, targetType)
		}
	}
	return result
}

// takeOffFromBase 从基地派出一架飞机并领取基地队列目标。
// 目标类型按批次轮转；具体机型必须满足目标距离，起飞后才推进目标游标。
// loads 为目标已分配的火力：名额满的敌机、会被打溢出的敌舰不会被派机。
func (m *MissionManager) takeOffFromBase(
	base objUnit.AircraftBase,
	loads map[string]targetLoad,
) (*objUnit.Plane, object.Type, string, bool) {
	if base == nil {
		return nil, object.TypeNone, "", false
	}
	targetTypes := takeoffTargetTypes(base.BaseAircraft())
	if len(targetTypes) == 0 {
		return nil, object.TypeNone, "", false
	}
	baseUID := base.BaseUid()
	if m.takeoffTypeCursors == nil {
		m.takeoffTypeCursors = map[string]int{}
	}
	start := m.takeoffTypeCursors[baseUID] % len(targetTypes)
	// 航母弹射波次窗口内优先延续上一架的目标类型，让相邻分舰体同时放飞同型飞机；
	// 机场或没有波次约束的基地保持原有的目标类型轮转。
	nowTick := max(objUnit.SimTick(), 1)
	if waveType, ok := base.BaseAircraft().TakeoffWaveTargetType(nowTick); ok {
		for idx, targetType := range targetTypes {
			if targetType == waveType {
				start = idx
				break
			}
		}
	}
	for offset := 0; offset < len(targetTypes); offset++ {
		idx := (start + offset) % len(targetTypes)
		targetType := targetTypes[idx]
		aircraft := base.BaseAircraft()
		requiredRange := 0.0
		// 起飞目标同样优先「一波能带走」的敌舰，与在空飞机的重新分配保持一致
		payload := maxGroupPayloadDamage(aircraft, targetType)
		var prefer func(string) bool
		if targetType == object.TypeShip {
			prefer = m.oneSalvoKillablePrefer(payload)
		}
		targetUID, ok := m.peekTargetUIDWhere(baseUID, targetType, func(uid string) bool {
			if !m.targetHasSlotFor(baseUID, targetType, uid, loads, payload) {
				return false
			}
			distance, exists := m.targetDistanceFrom(base.BasePos(), uid, targetType)
			if !exists {
				return false
			}
			// 作战半径：机型航程必须覆盖往返距离，否则这架飞机出击后回不来。
			roundTrip := distance * 2
			if target := m.state.Arena.Ships[uid]; target != nil && target.Submerged() {
				// 下潜潜艇只能由反潜机攻击；普通战斗机/轰炸机不能因为潜艇接触被派出。
				if !aircraft.CanTakeOffWithinRangeASW(targetType, roundTrip) {
					return false
				}
			} else if !aircraft.CanTakeOffWithinRange(targetType, roundTrip) {
				return false
			}
			requiredRange = roundTrip
			return true
		}, prefer)
		if !ok {
			continue
		}
		var plane *objUnit.Plane
		if target := m.state.Arena.Ships[targetUID]; target != nil && target.Submerged() {
			plane = aircraft.TakeOffWithinRangeASW(base, targetType, requiredRange)
		} else {
			plane = aircraft.TakeOffWithinRange(base, targetType, requiredRange)
		}
		if plane == nil {
			continue
		}
		// 不推进游标：同一基地连续出击时先打完当前目标，形成成规模的攻击波；
		// 目标预算满后 peekTargetUIDWhere 会自动跳到队列中的下一个目标。
		m.takeoffTypeCursors[baseUID] = (idx + 1) % len(targetTypes)
		m.markTargetingDirty()
		return plane, targetType, targetUID, true
	}
	return nil, object.TypeNone, "", false
}
