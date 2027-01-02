package manager

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// 反潜直升机的调度参数。战斗机制只依赖这些上层的几何关系与计数，
// 具体声呐/武器数值仍由配置和现有运行时对象决定。
const (
	// 四个象限各覆盖 90°；每个方向分近、远两层：基准近层 14~20 格，远层 28~34 格。
	// 基准图案是不做外移时的模板；母舰最外层 65 dB 声呐圈使近层内弧越过基准时整组外移，
	// 外移量见 heloPatrolOffsetCells。两层各配 8 格吊放声呐，基准图案探测范围在 20~28 格交叠。
	heloQuadrantHalfAngleDeg = 45.0
	heloQuadrantArcPoints    = 3
	heloNearInnerRadiusCells = 14.0
	heloNearOuterRadiusCells = 20.0
	heloFarInnerRadiusCells  = 28.0
	heloFarOuterRadiusCells  = 34.0
	// heloPatrolSonarTierDB 是 V 键声呐圈的噪声层；调度按该层的最外圈计算外移量，
	// 避免直升机仍然落在 65 dB 外圈以内。
	heloPatrolSonarTierDB = 65.0
	// heloSonarPatrolClearanceCells 是最内层航点及单环/半球圈与外层声呐圈之间的最小余量。
	heloSonarPatrolClearanceCells = 2.0
	// 只有 1~2 架时不分远近层：1 架绕舰整圈，2 架各守一个半球。
	heloOrbitWaypoints      = 8
	heloHemisphereArcPoints = 5

	heloDipTicks        = int64(180)
	heloSearchTicks     = int64(360)
	heloAttackWaitTicks = int64(150)
	// 接战半径要略大于吊放半径，才能接住相邻航点或本舰点亮的接触。
	heloEngageRangeCells    = 16.0
	heloTakeoffTicks        = int64(72)
	heloLandingTicks        = int64(54)
	heloSpoolDownTicks      = int64(60)
	heloPatrolSpeedRatio    = 0.62
	heloAttackSpeedRatio    = 0.84
	heloReturnSpeedRatio    = 0.80
	heloPatrolIdleFuelRatio = 0.06
	// 返航余量除了回程油量，还要覆盖起降位在舰尾和末段减速；
	// 对静止或迎向本舰的母舰，距离由 distanceHome*1.25 覆盖，额外 3 格留给
	// 舰尾落点和末段减速；母舰远离本舰时另由 heloReturnPlanningMargin 追加闭合余量。
	heloReturnReserveBaseCells = 3.0
	// heloReturnPlanningMargin 母舰远离本机时，按相对闭合速度折算回程油量后的安全余量。
	heloReturnPlanningMargin = 1.10
)

type heloMode uint8

const (
	heloModeTakeoff heloMode = iota
	heloModePatrolTransit
	heloModeDip
	heloModeAttack
	heloModeSearch
	heloModeReturn
	heloModeLanding
	heloModeSpoolDown
)

// heloBand 是同一象限内的巡逻层次；近层贴近本舰，远层负责提前发现。
type heloBand uint8

const (
	heloBandNear heloBand = iota
	heloBandFar
)

// heloZone 是一架直升机负责的巡逻分区。
// 机队足够时按前向、右舷、后向、左舷四个象限分配，每层再分近/远；机队很少时使用整圈或半球。
type heloZone uint8

const (
	heloZoneFullOrbit heloZone = iota
	heloZoneForwardHemisphere
	heloZoneAftHemisphere
	heloZoneForwardNear
	heloZoneForwardFar
	heloZoneStarboardNear
	heloZoneStarboardFar
	heloZoneAftNear
	heloZoneAftFar
	heloZonePortNear
	heloZonePortFar
	heloZoneCount
)

type heloPatrolSpec struct {
	centerDeg    float64
	halfWidthDeg float64
	innerRadius  float64
	outerRadius  float64
	arcPoints    int
	fullCircle   bool
}

// heloPatrolSpecs 保存基准巡逻图案；实际半径由 heloPatrolSpecFor 按母舰最外层声呐圈计算。
var heloPatrolSpecs = [...]heloPatrolSpec{
	heloZoneFullOrbit: {
		innerRadius: heloNearOuterRadiusCells,
		outerRadius: heloNearOuterRadiusCells,
		arcPoints:   heloOrbitWaypoints,
		fullCircle:  true,
	},
	heloZoneForwardHemisphere: {
		halfWidthDeg: 90,
		innerRadius:  heloNearOuterRadiusCells,
		outerRadius:  heloNearOuterRadiusCells,
		arcPoints:    heloHemisphereArcPoints,
	},
	heloZoneAftHemisphere: {
		centerDeg:    180,
		halfWidthDeg: 90,
		innerRadius:  heloNearOuterRadiusCells,
		outerRadius:  heloNearOuterRadiusCells,
		arcPoints:    heloHemisphereArcPoints,
	},
	heloZoneForwardNear: {
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloNearInnerRadiusCells,
		outerRadius:  heloNearOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZoneForwardFar: {
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloFarInnerRadiusCells,
		outerRadius:  heloFarOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZoneStarboardNear: {
		centerDeg:    90,
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloNearInnerRadiusCells,
		outerRadius:  heloNearOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZoneStarboardFar: {
		centerDeg:    90,
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloFarInnerRadiusCells,
		outerRadius:  heloFarOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZoneAftNear: {
		centerDeg:    180,
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloNearInnerRadiusCells,
		outerRadius:  heloNearOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZoneAftFar: {
		centerDeg:    180,
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloFarInnerRadiusCells,
		outerRadius:  heloFarOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZonePortNear: {
		centerDeg:    270,
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloNearInnerRadiusCells,
		outerRadius:  heloNearOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
	heloZonePortFar: {
		centerDeg:    270,
		halfWidthDeg: heloQuadrantHalfAngleDeg,
		innerRadius:  heloFarInnerRadiusCells,
		outerRadius:  heloFarOuterRadiusCells,
		arcPoints:    heloQuadrantArcPoints,
	},
}

// heloAgent 是单架反潜直升机的局内自动警戒状态，不属于飞机配置。
type heloAgent struct {
	mode               heloMode
	pad                int
	zone               heloZone
	waypoint           int
	timer              int64
	slot               int
	targetUID          string
	lastKnownTargetPos objPos.MapPos
	nextAttackTick     int64
}

// updateHelicopterASW 驱动反潜直升机自动起飞、分区巡逻、吊放、攻击、返航和回收。
// 固定翼飞机完全不进入这里；它只把舰载机库存中 type=helicopter 的编组作为来源。
func (m *MissionManager) updateHelicopterASW() {
	if m.state == nil {
		return
	}
	if m.heloAgents == nil {
		m.heloAgents = map[string]*heloAgent{}
	}
	if m.heloSlots == nil {
		m.heloSlots = map[string]int{}
	}
	m.launchAutomaticHelicopters()

	var removeUIDs []string
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane == nil || !plane.IsHelicopter() || plane.CurHP <= 0 {
			continue
		}
		agent := m.heloAgents[plane.Uid]
		if agent == nil {
			// 测试或调试直接放入战场的直升机也要能进入巡逻，而不是因为没有调度
			// 状态卡死在半空。
			base, _ := m.state.FindAircraftBase(plane.BelongShip)
			var plan []heloZone
			if base != nil {
				plan = heloPatrolPlan(heloWingSize(base.BaseAircraft()))
			}
			slot := m.heloSlots[plane.BelongShip]
			agent = &heloAgent{
				mode: heloModePatrolTransit,
				pad:  -1,
				zone: m.nextHeloZone(plane.BelongShip, plan, slot),
				slot: slot,
			}
			m.heloSlots[plane.BelongShip]++
			m.heloAgents[plane.Uid] = agent
		}
		m.stepHelicopter(plane, agent, &removeUIDs)
	}
	for _, uid := range removeUIDs {
		m.state.Arena.RemovePlane(uid)
		delete(m.heloAgents, uid)
	}
	for uid := range m.heloAgents {
		if plane := m.state.Arena.Planes[uid]; plane == nil || plane.CurHP <= 0 {
			delete(m.heloAgents, uid)
		}
	}
}

// launchAutomaticHelicopters 把所有可用直升机依次送上舰岛后的空闲起降位。
// 两个位各自由 TakeOffHelicopter 的占用计时限制，因此同一拍最多起飞两架，
// 但不会因为只有两个位而限制空中总架数。
func (m *MissionManager) launchAutomaticHelicopters() {
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship == nil || ship.CurHP <= 0 || !ship.Aircraft.HasPlane {
			continue
		}
		plan := heloPatrolPlan(heloWingSize(&ship.Aircraft))
		for {
			plane, pad, ok := ship.Aircraft.TakeOffHelicopter(ship)
			if !ok {
				break
			}
			slot := m.heloSlots[ship.Uid]
			m.heloSlots[ship.Uid] = slot + 1
			m.state.Arena.PutPlane(plane)
			m.heloAgents[plane.Uid] = &heloAgent{
				mode: heloModeTakeoff,
				pad:  pad,
				zone: m.nextHeloZone(ship.Uid, plan, slot),
				slot: slot,
			}
			plane.SetRotorTargetRPM(1)
		}
	}
}

func (m *MissionManager) stepHelicopter(plane *objUnit.Plane, agent *heloAgent, removeUIDs *[]string) {
	base, ok := m.state.FindAircraftBase(plane.BelongShip)
	if !ok || base == nil {
		// 母舰已经不在：不给失去起降点的直升机凭空造一个机场。
		plane.CurHP = 0
		return
	}
	aircraft := base.BaseAircraft()
	mapCfg := m.state.Core.MissionMD.MapCfg

	if agent.mode == heloModeTakeoff {
		m.stepHeloTakeoff(plane, agent, base, aircraft)
		return
	}
	if agent.mode == heloModeSpoolDown {
		m.stepHeloSpoolDown(plane, agent, base, aircraft, removeUIDs)
		return
	}
	// 航空总开关关闭时，已经起飞的机队返航；开关重新打开后再由库存放飞新的
	// 直升机。这和固定翼“停用只阻止新起飞”的语义保持一致。
	if aircraft.Disable && agent.mode != heloModeReturn && agent.mode != heloModeLanding {
		m.enterHeloReturn(plane, agent)
	}
	if agent.mode != heloModeReturn && agent.mode != heloModeLanding &&
		m.heloShouldReturn(plane, base) {
		m.enterHeloReturn(plane, agent)
	}

	switch agent.mode {
	case heloModePatrolTransit, heloModeDip:
		if target := m.acquireHeloAttackTarget(plane, agent); target != nil {
			m.startHeloAttack(plane, agent, target)
			plane.DippingSonarActive = false
		}
		if agent.mode == heloModeAttack {
			m.stepHeloAttack(plane, agent, mapCfg)
			return
		}
		if agent.mode == heloModeDip {
			m.stepHeloDip(plane, agent, base)
		} else {
			m.stepHeloPatrolTransit(plane, agent, base, mapCfg)
		}
	case heloModeAttack:
		m.stepHeloAttack(plane, agent, mapCfg)
	case heloModeSearch:
		m.stepHeloSearch(plane, agent, mapCfg)
	case heloModeReturn:
		m.stepHeloReturn(plane, agent, base, aircraft, mapCfg)
	case heloModeLanding:
		m.stepHeloLanding(plane, agent, base, aircraft)
	}
}

func (m *MissionManager) stepHeloTakeoff(
	plane *objUnit.Plane,
	agent *heloAgent,
	base objUnit.AircraftBase,
	aircraft *objUnit.ShipAircraft,
) {
	agent.timer++
	plane.SetRotorTargetRPM(1)
	plane.DippingSonarActive = false
	plane.Flight.Phase = objUnit.PlaneFlightPhaseTakingOff
	plane.Flight.Progress = float64(agent.timer) / float64(heloTakeoffTicks)
	if plane.Flight.Progress > 1 {
		plane.Flight.Progress = 1
	}
	plane.Flight.VisualScaleStart = 0.62
	plane.Flight.VisualScaleEnd = 1
	if padPos, ok := aircraft.HelipadWorldPos(base, agent.pad); ok {
		plane.CurPos = padPos
	}
	plane.CurRotation = base.BaseRotation()
	plane.CurSpeed = 0
	if agent.timer >= heloTakeoffTicks {
		plane.FinishTakeoff()
		agent.mode = heloModePatrolTransit
		agent.timer = 0
	}
}

func (m *MissionManager) stepHeloSpoolDown(
	plane *objUnit.Plane,
	agent *heloAgent,
	base objUnit.AircraftBase,
	aircraft *objUnit.ShipAircraft,
	removeUIDs *[]string,
) {
	agent.timer++
	plane.SetRotorTargetRPM(0)
	plane.DippingSonarActive = false
	plane.CurSpeed = 0
	plane.Flight.Phase = objUnit.PlaneFlightPhaseLandingHelipad
	plane.Flight.Progress = 1
	plane.Flight.VisualScaleStart = 0.62
	plane.Flight.VisualScaleEnd = 0.62
	if padPos, ok := aircraft.HelipadWorldPos(base, agent.pad); ok {
		plane.CurPos = padPos
	}
	plane.CurRotation = base.BaseRotation()
	if agent.timer < heloSpoolDownTicks {
		return
	}
	// 起转/降转完成后才把飞机退回机库库存，下一拍可由空闲起降位重新放飞。
	aircraft.Recovery(plane)
	*removeUIDs = append(*removeUIDs, plane.Uid)
}

func (m *MissionManager) stepHeloPatrolTransit(
	plane *objUnit.Plane,
	agent *heloAgent,
	base objUnit.AircraftBase,
	mapCfg *mapcfg.MapCfg,
) {
	plane.DippingSonarActive = false
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
	plane.SetRotorTargetRPM(1)
	target := heloZoneWaypoint(base, agent.zone, agent.waypoint)
	if m.heloNodeOccupied(plane.BelongShip, agent.zone, agent.waypoint, plane.Uid) {
		waitPoint := heloNodeWaitPoint(base, agent.zone, agent.waypoint, agent.slot)
		m.moveHeloToward(plane, mapCfg, waitPoint, heloPatrolSpeedRatio*0.8)
		if plane.CurPos.Distance(waitPoint) <= 0.2 {
			plane.CurSpeed = 0
		}
		return
	}
	m.moveHeloToward(plane, mapCfg, target, heloPatrolSpeedRatio)
	if plane.CurPos.Distance(target) <= 0.12 {
		plane.CurPos = target
		plane.CurSpeed = 0
		agent.mode = heloModeDip
		agent.timer = 0
		plane.DippingSonarActive = true
	}
}

// heloNodeOccupied 判断同一航母同一分区内的同一航点是否正被另一架直升机吊放占用。
// 多机绕同一分区航线飞行时，后机可能追上前面慢放的飞机；在航点外等待可以避免两架
// 完全重叠成“只剩三架”的视觉错误，也让吊放相位自然错开。
func (m *MissionManager) heloNodeOccupied(baseUID string, zone heloZone, waypoint int, selfUID string) bool {
	for uid, other := range m.heloAgents {
		if uid == selfUID || other == nil || other.mode != heloModeDip ||
			other.zone != zone || other.waypoint != waypoint {
			continue
		}
		plane := m.state.Arena.Planes[uid]
		if plane != nil && plane.CurHP > 0 && plane.BelongShip == baseUID {
			return true
		}
	}
	return false
}

func (m *MissionManager) stepHeloDip(plane *objUnit.Plane, agent *heloAgent, base objUnit.AircraftBase) {
	plane.CurPos = heloZoneWaypoint(base, agent.zone, agent.waypoint)
	plane.CurSpeed = 0
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
	plane.SetRotorTargetRPM(1)
	plane.DippingSonarActive = true
	heloTurnTowardHeading(plane, base.BaseRotation())
	heloConsumeFuel(plane, plane.MaxSpeed*heloPatrolIdleFuelRatio)
	agent.timer++
	if agent.timer < heloDipTicks {
		return
	}
	plane.DippingSonarActive = false
	agent.waypoint = (agent.waypoint + 1) % heloZoneWaypointCount(agent.zone)
	agent.mode = heloModePatrolTransit
	agent.timer = 0
}

func (m *MissionManager) acquireHeloAttackTarget(
	plane *objUnit.Plane,
	agent *heloAgent,
) *objUnit.BattleShip {
	if !heloHasTorpedo(plane) {
		return nil
	}
	var best *objUnit.BattleShip
	bestDistance := heloEngageRangeCells + 1
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship == nil || ship.CurHP <= 0 || ship.Type != objUnit.ShipTypeSubmarine ||
			ship.BelongPlayer == plane.BelongPlayer {
			continue
		}
		if !m.state.CanSeeShip(plane.BelongPlayer, ship) {
			continue
		}
		distance := plane.CurPos.Distance(ship.CurPos)
		if distance > heloEngageRangeCells || distance >= bestDistance {
			continue
		}
		if m.heloTargetClaimed(plane.Uid, ship.Uid) {
			continue
		}
		best = ship
		bestDistance = distance
	}
	return best
}

// heloTargetClaimed 检查是否已有另一架直升机负责同一潜艇。锁定目标只在攻击/
// 丢失接触后的短时搜索期间成立；搜索超时就让出目标，允许其他直升机接手。
func (m *MissionManager) heloTargetClaimed(selfUID, targetUID string) bool {
	for uid, other := range m.heloAgents {
		if uid == selfUID || other == nil {
			continue
		}
		if other.targetUID != targetUID {
			continue
		}
		if other.mode == heloModeAttack || other.mode == heloModeSearch {
			return true
		}
	}
	return false
}

func (m *MissionManager) startHeloAttack(
	plane *objUnit.Plane,
	agent *heloAgent,
	target *objUnit.BattleShip,
) {
	agent.mode = heloModeAttack
	agent.timer = 0
	agent.targetUID = target.Uid
	agent.lastKnownTargetPos = target.CurPos
	plane.DippingSonarActive = false
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
}

func (m *MissionManager) stepHeloAttack(
	plane *objUnit.Plane,
	agent *heloAgent,
	mapCfg *mapcfg.MapCfg,
) {
	target := m.state.Arena.Ships[agent.targetUID]
	if target == nil || target.CurHP <= 0 || target.Type != objUnit.ShipTypeSubmarine ||
		target.BelongPlayer == plane.BelongPlayer {
		m.resumeHeloPatrol(plane, agent)
		return
	}
	if !m.state.CanSeeShip(plane.BelongPlayer, target) {
		agent.mode = heloModeSearch
		agent.timer = 0
		plane.DippingSonarActive = false
		return
	}
	agent.lastKnownTargetPos = target.CurPos
	if !heloHasTorpedo(plane) {
		m.resumeHeloPatrol(plane, agent)
		return
	}
	releaseRange := heloTorpedoReleaseRange(plane)
	// 投放器会按目标当前速度计算提前量，预测落点可能比当前距离更远。
	// 因此进入投放条件时不要贴着射程边缘悬停，要压到约 60% 射程内再投。
	releaseStandoff := releaseRange * 0.60
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
	plane.SetRotorTargetRPM(1)
	plane.DippingSonarActive = false
	distance := plane.CurPos.Distance(target.CurPos)
	if distance > releaseStandoff {
		m.moveHeloToward(plane, mapCfg, target.CurPos, heloAttackSpeedRatio)
		distance = plane.CurPos.Distance(target.CurPos)
	} else {
		plane.CurSpeed = 0
		heloConsumeFuel(plane, plane.MaxSpeed*heloPatrolIdleFuelRatio)
		heloTurnTowardPoint(plane, target.CurPos)
	}
	if distance > releaseRange-0.02 || m.simTick < agent.nextAttackTick {
		return
	}
	if !m.fireHeloTorpedo(plane, target) {
		return
	}
	agent.nextAttackTick = m.simTick + heloAttackWaitTicks
	// 一次只投一枚；目标沉没会在下一拍使攻击状态退出。剩余第二枚留给下一次
	// 有效接触，不能在同一拍齐射。
	if !heloHasTorpedo(plane) {
		m.resumeHeloPatrol(plane, agent)
	}
}

func (m *MissionManager) stepHeloSearch(
	plane *objUnit.Plane,
	agent *heloAgent,
	mapCfg *mapcfg.MapCfg,
) {
	if target := m.acquireHeloAttackTarget(plane, agent); target != nil {
		m.startHeloAttack(plane, agent, target)
		m.stepHeloAttack(plane, agent, mapCfg)
		return
	}
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
	plane.SetRotorTargetRPM(1)
	if plane.CurPos.Distance(agent.lastKnownTargetPos) > 0.15 {
		plane.DippingSonarActive = false
		m.moveHeloToward(plane, mapCfg, agent.lastKnownTargetPos, heloAttackSpeedRatio*0.8)
		return
	}
	plane.CurPos = agent.lastKnownTargetPos
	plane.CurSpeed = 0
	plane.DippingSonarActive = true
	heloConsumeFuel(plane, plane.MaxSpeed*heloPatrolIdleFuelRatio)
	if plane.BelongShip != "" {
		if base, ok := m.state.FindAircraftBase(plane.BelongShip); ok && base != nil {
			heloTurnTowardHeading(plane, base.BaseRotation())
		}
	}
	agent.timer++
	if agent.timer >= heloSearchTicks {
		m.resumeHeloPatrol(plane, agent)
	}
}

func (m *MissionManager) stepHeloReturn(
	plane *objUnit.Plane,
	agent *heloAgent,
	base objUnit.AircraftBase,
	aircraft *objUnit.ShipAircraft,
	mapCfg *mapcfg.MapCfg,
) {
	plane.DippingSonarActive = false
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
	plane.SetRotorTargetRPM(1)
	padCount := aircraft.HelipadCount()
	if padCount == 0 {
		hold := heloHoldingPoint(base, agent.slot)
		m.moveHeloToward(plane, mapCfg, hold, heloReturnSpeedRatio)
		if plane.CurPos.Distance(hold) <= 0.2 {
			plane.CurSpeed = 0
		}
		return
	}
	// 返航机直接回本机对应的起降位，不检查是否空闲；着陆允许重叠，
	// 避免为了等甲板空位而在母舰外长时间等待；即使燃油耗尽也仍会继续返航降落。
	pad := agent.pad
	if pad < 0 || pad >= padCount {
		pad = agent.slot % padCount
	}
	padPos, ok := aircraft.HelipadWorldPos(base, pad)
	if !ok {
		return
	}
	m.moveHeloToward(plane, mapCfg, padPos, heloReturnSpeedRatio)
	if plane.CurPos.Distance(padPos) <= 0.35 {
		aircraft.MarkHelipadUsed(pad)
		agent.pad = pad
		agent.mode = heloModeLanding
		agent.timer = 0
		plane.StartHelicopterLanding(base)
	}
}

func (m *MissionManager) stepHeloLanding(
	plane *objUnit.Plane,
	agent *heloAgent,
	base objUnit.AircraftBase,
	aircraft *objUnit.ShipAircraft,
) {
	agent.timer++
	plane.SetRotorTargetRPM(1)
	plane.DippingSonarActive = false
	plane.CurSpeed = 0
	plane.Flight.Phase = objUnit.PlaneFlightPhaseLandingHelipad
	plane.Flight.Progress = float64(agent.timer) / float64(heloLandingTicks)
	if plane.Flight.Progress > 1 {
		plane.Flight.Progress = 1
	}
	plane.Flight.VisualScaleStart = 1
	plane.Flight.VisualScaleEnd = 0.62
	if padPos, ok := aircraft.HelipadWorldPos(base, agent.pad); ok {
		plane.CurPos = padPos
	}
	plane.CurRotation = base.BaseRotation()
	if agent.timer < heloLandingTicks {
		return
	}
	agent.mode = heloModeSpoolDown
	agent.timer = 0
	plane.Flight.Progress = 1
	plane.Flight.VisualScaleStart = 0.62
	plane.Flight.VisualScaleEnd = 0.62
	plane.SetRotorTargetRPM(0)
}

func (m *MissionManager) enterHeloReturn(plane *objUnit.Plane, agent *heloAgent) {
	if agent.mode == heloModeReturn || agent.mode == heloModeLanding {
		return
	}
	agent.mode = heloModeReturn
	agent.timer = 0
	agent.targetUID = ""
	plane.DippingSonarActive = false
	plane.CurAttackTarget = ""
}

func (m *MissionManager) resumeHeloPatrol(plane *objUnit.Plane, agent *heloAgent) {
	agent.mode = heloModePatrolTransit
	agent.timer = 0
	agent.targetUID = ""
	plane.DippingSonarActive = false
	plane.Flight.Phase = objUnit.PlaneFlightPhaseCruising
}

func (m *MissionManager) heloShouldReturn(plane *objUnit.Plane, base objUnit.AircraftBase) bool {
	distanceHome := plane.CurPos.Distance(base.BasePos())
	fuelNeeded := distanceHome * 1.25
	returnSpeed := plane.MaxSpeed * heloReturnSpeedRatio
	if distanceHome > 1e-9 && base.BaseSpeed() > 0 {
		// 母舰沿舰艏方向移动。取母舰速度在“本机→母舰”方向上的分量：
		// 为正说明母舰正在远离，本机需要追得比静止回程更久；为负则是迎面靠近。
		toBaseX := (base.BasePos().RX - plane.CurPos.RX) / distanceHome
		toBaseY := (base.BasePos().RY - plane.CurPos.RY) / distanceHome
		radians := base.BaseRotation() * math.Pi / 180
		awaySpeed := base.BaseSpeed() * (toBaseX*math.Sin(radians) - toBaseY*math.Cos(radians))
		closingSpeed := returnSpeed - awaySpeed
		if closingSpeed <= 0 {
			return true
		}
		fuelNeeded = max(
			fuelNeeded,
			distanceHome*returnSpeed/closingSpeed*heloReturnPlanningMargin,
		)
	}
	return plane.RemainRange <= fuelNeeded+heloReturnReserveBaseCells
}

func (m *MissionManager) moveHeloToward(
	plane *objUnit.Plane,
	mapCfg *mapcfg.MapCfg,
	target objPos.MapPos,
	speedRatio float64,
) {
	dx := target.RX - plane.CurPos.RX
	dy := target.RY - plane.CurPos.RY
	distance := math.Hypot(dx, dy)
	maxSpeed := plane.MaxSpeed * speedRatio
	accel := max(plane.Acceleration, maxSpeed*0.02)
	desired := maxSpeed
	if distance > 0 {
		desired = min(desired, math.Sqrt(2*accel*distance))
	}
	if plane.CurSpeed < desired {
		plane.CurSpeed = min(desired, plane.CurSpeed+accel)
	} else if plane.CurSpeed > desired {
		plane.CurSpeed = max(desired, plane.CurSpeed-accel)
	}
	step := min(plane.CurSpeed, distance)
	moved := 0.0
	if distance > 1e-6 && step > 0 {
		next := objPos.NewR(plane.CurPos.RX+dx/distance*step, plane.CurPos.RY+dy/distance*step)
		if mapCfg != nil && mapCfg.Width > 2 && mapCfg.Height > 2 {
			next.EnsureBorder(float64(mapCfg.Width-2), float64(mapCfg.Height-2))
		}
		moved = next.Distance(plane.CurPos)
		plane.CurPos = next
		heloTurnTowardPoint(plane, target)
	}
	heloConsumeFuel(plane, max(moved, plane.MaxSpeed*heloPatrolIdleFuelRatio))
}

func heloTurnTowardPoint(plane *objUnit.Plane, target objPos.MapPos) {
	heloTurnTowardHeading(plane, plane.CurPos.Angle(target))
}

func heloTurnTowardHeading(plane *objUnit.Plane, target float64) {
	delta := math.Mod(target-plane.CurRotation+540, 360) - 180
	delta = max(-plane.RotateSpeed, min(plane.RotateSpeed, delta))
	plane.CurRotation = math.Mod(plane.CurRotation+delta+360, 360)
}

func heloConsumeFuel(plane *objUnit.Plane, amount float64) {
	if amount <= 0 {
		return
	}
	plane.RemainRange = max(0, plane.RemainRange-amount)
}

func heloHasTorpedo(plane *objUnit.Plane) bool {
	for _, torpedo := range plane.Weapon.Torpedoes {
		if torpedo != nil && !torpedo.Released {
			return true
		}
	}
	return false
}

func heloTorpedoReleaseRange(plane *objUnit.Plane) float64 {
	releaseRange := 0.0
	for _, torpedo := range plane.Weapon.Torpedoes {
		if torpedo != nil && !torpedo.Released && torpedo.Range > releaseRange {
			releaseRange = torpedo.Range
		}
	}
	return releaseRange
}

func (m *MissionManager) fireHeloTorpedo(plane *objUnit.Plane, target *objUnit.BattleShip) bool {
	for _, torpedo := range plane.Weapon.Torpedoes {
		if torpedo == nil || torpedo.Released || !torpedo.CanDropOn(target) {
			continue
		}
		bullets := torpedo.Fire(plane, target)
		if len(bullets) == 0 {
			continue
		}
		markBulletShooter(bullets, plane.Name, string(plane.Type))
		m.observeShots(bullets)
		m.state.Arena.ForwardingBullets = append(m.state.Arena.ForwardingBullets, bullets...)
		return true
	}
	return false
}

// heloBaseOuterSonarRange 返回母舰对外层 65 dB 目标噪声的声呐探测距离；非水面舰艇按 0 处理。
func heloBaseOuterSonarRange(base objUnit.AircraftBase) float64 {
	ship, ok := base.(*objUnit.BattleShip)
	if !ok || ship == nil {
		return 0
	}
	return ship.SonarDetectRange(heloPatrolSonarTierDB)
}

// heloPatrolOffsetCells 返回外层声呐圈使近/远层象限图案外移的格数。
// 近层内弧基准 14 格；当母舰外层声呐圈 R 加余量 2 格超过它时，整组图案外移 R+2-14，
// 使最内层航点始终位于外层声呐圈外 2 格，同时保持各层宽度与层间空隙不变。
func heloPatrolOffsetCells(outerSonarRange float64) float64 {
	if outerSonarRange <= 0 {
		return 0
	}
	return max(0, outerSonarRange+heloSonarPatrolClearanceCells-heloNearInnerRadiusCells)
}

// heloPatrolSpecFor 返回指定母舰和分区实际使用的巡逻半径。
// 1~2 架直升机的单环/半球圈直接取外层声呐圈外 2 格（不低于基准 20 格）；
// 3 架以上的象限近/远层保持层宽与空隙，随外层声呐圈整体外移。
func heloPatrolSpecFor(base objUnit.AircraftBase, zone heloZone) heloPatrolSpec {
	spec := heloPatrolSpecs[zone]
	outerSonarRange := heloBaseOuterSonarRange(base)
	if spec.innerRadius == spec.outerRadius {
		radius := max(heloNearOuterRadiusCells, outerSonarRange+heloSonarPatrolClearanceCells)
		spec.innerRadius, spec.outerRadius = radius, radius
		return spec
	}
	offset := heloPatrolOffsetCells(outerSonarRange)
	spec.innerRadius += offset
	spec.outerRadius += offset
	return spec
}

func heloCarrierLocal(base objUnit.AircraftBase, forward, lateral float64) objPos.MapPos {
	radians := base.BaseRotation() * math.Pi / 180
	sinValue, cosValue := math.Sin(radians), math.Cos(radians)
	pos := base.BasePos()
	return objPos.NewR(
		pos.RX+sinValue*forward+cosValue*lateral,
		pos.RY-cosValue*forward+sinValue*lateral,
	)
}

// heloNodeWaitPoint 返回航点外侧的待命悬停位；按槽位横向错开，避免后机挤在一起。
func heloNodeWaitPoint(base objUnit.AircraftBase, zone heloZone, waypoint, slot int) objPos.MapPos {
	target := heloZoneWaypoint(base, zone, waypoint)
	center := base.BasePos()
	dx, dy := target.RX-center.RX, target.RY-center.RY
	distance := math.Hypot(dx, dy)
	if distance < 1e-6 {
		return target
	}
	const standoffCells = 0.9
	towardX, towardY := -dx/distance*standoffCells, -dy/distance*standoffCells
	sidewise := float64(slot%3-1) * 0.35
	sideX, sideY := -dy/distance*sidewise, dx/distance*sidewise
	return objPos.NewR(target.RX+towardX+sideX, target.RY+towardY+sideY)
}

// heloPatrolPlan 按航母的直升机编制生成分区队列。
// 一架绕舰整圈，两架分守前后半球；三架以上按前、右舷、后、左舷的
// 4:3:2:3 权重分配，并在每个象限内交替给出近层与远层。
// 满编 24 架时得到前向 4+4、右舷 3+3、后向 2+2、左舷 3+3。
// 实际放飞时从当前槽位起按计划顺序补齐缺额，返航不会改动其他飞机的分区。
func heloPatrolPlan(total int) []heloZone {
	if total <= 0 {
		return nil
	}
	if total == 1 {
		return []heloZone{heloZoneFullOrbit}
	}
	if total == 2 {
		return []heloZone{heloZoneForwardHemisphere, heloZoneAftHemisphere}
	}

	const sectorCount = 4
	const weightSum = 12
	// 前向权重最高，左右舷次之且相等，后向最低。
	weights := [sectorCount]int{4, 3, 2, 3}
	currents := [sectorCount]int{}
	occurrences := [sectorCount]int{}
	plan := make([]heloZone, 0, total)
	for range total {
		for sector := range weights {
			currents[sector] += weights[sector]
		}
		best := 0
		for sector := 1; sector < sectorCount; sector++ {
			if currents[sector] > currents[best] {
				best = sector
			}
		}
		currents[best] -= weightSum
		band := heloBand(occurrences[best] % 2)
		occurrences[best]++
		plan = append(plan, heloZoneFor(best, band))
	}
	return plan
}

// heloZoneFor 把象限序号和近/远层次映射到具体巡逻分区。
func heloZoneFor(sector int, band heloBand) heloZone {
	return heloZoneForwardNear + heloZone(sector*2) + heloZone(band)
}

// heloZoneForSlot 返回队列中指定槽位负责的分区；队列为空时退回整圈巡逻。
func heloZoneForSlot(plan []heloZone, slot int) heloZone {
	if len(plan) == 0 || slot < 0 {
		return heloZoneFullOrbit
	}
	return plan[slot%len(plan)]
}

// nextHeloZone 在当前在岗机中找出仍低于计划配额的分区，从槽位对应的计划位置开始找。
// 这样新机补的是缺额，不会因返航顺序不同让四个象限逐渐偏科；初次填满时仍按计划顺序
// 交替覆盖各象限。
func (m *MissionManager) nextHeloZone(shipUID string, plan []heloZone, cursor int) heloZone {
	if len(plan) == 0 {
		return heloZoneFullOrbit
	}
	quotas := [heloZoneCount]int{}
	active := [heloZoneCount]int{}
	for _, zone := range plan {
		quotas[zone]++
	}
	for uid, agent := range m.heloAgents {
		if agent == nil || agent.zone >= heloZoneCount {
			continue
		}
		plane := m.state.Arena.Planes[uid]
		if plane == nil || plane.BelongShip != shipUID {
			continue
		}
		active[agent.zone]++
	}
	start := ((cursor % len(plan)) + len(plan)) % len(plan)
	for offset := range len(plan) {
		zone := plan[(start+offset)%len(plan)]
		if active[zone] < quotas[zone] {
			return zone
		}
	}
	return heloZoneForSlot(plan, cursor)
}

// heloWingSize 返回该舰编制内反潜直升机的总架数，用于决定分区数量。
func heloWingSize(aircraft *objUnit.ShipAircraft) int {
	if aircraft == nil {
		return 0
	}
	total := 0
	for _, group := range aircraft.Groups {
		if group.MaxCount <= 0 {
			continue
		}
		if plane, ok := objUnit.PlaneMap[group.Name]; ok && plane.IsHelicopter() {
			total += int(group.MaxCount)
		}
	}
	return total
}

// heloZoneWaypointCount 返回一个分区的航点数。
func heloZoneWaypointCount(zone heloZone) int {
	if zone >= heloZoneCount {
		return 0
	}
	spec := heloPatrolSpecs[zone]
	if spec.innerRadius == spec.outerRadius {
		return spec.arcPoints
	}
	return spec.arcPoints * 2
}

// heloZoneWaypoint 返回分区内指定编号的巡逻航点。
// 近层或远层的扇区由外弧扫向另一舷，再沿内弧反向扫回；整圈分区为单一圆环，
// 半球分区为 180° 单弧。所有坐标都锚定在航母局部系，随舰平移和转向。
func heloZoneWaypoint(base objUnit.AircraftBase, zone heloZone, index int) objPos.MapPos {
	count := heloZoneWaypointCount(zone)
	if count == 0 {
		return base.BasePos()
	}
	index = (index%count + count) % count
	spec := heloPatrolSpecFor(base, zone)
	if spec.fullCircle {
		angle := 2 * math.Pi * float64(index) / float64(count)
		return heloCarrierLocal(
			base,
			spec.outerRadius*math.Cos(angle),
			spec.outerRadius*math.Sin(angle),
		)
	}
	if spec.innerRadius == spec.outerRadius {
		t := -1.0
		if count > 1 {
			t = -1 + 2*float64(index)/float64(count-1)
		}
		angle := (spec.centerDeg + t*spec.halfWidthDeg) * math.Pi / 180
		return heloCarrierLocal(
			base,
			spec.outerRadius*math.Cos(angle),
			spec.outerRadius*math.Sin(angle),
		)
	}

	points := spec.arcPoints
	radius := spec.innerRadius
	t := 1 - 2*float64(index-points)/float64(points-1)
	if index < points {
		radius = spec.outerRadius
		t = -1 + 2*float64(index)/float64(points-1)
	}
	angle := (spec.centerDeg + t*spec.halfWidthDeg) * math.Pi / 180
	return heloCarrierLocal(base, radius*math.Cos(angle), radius*math.Sin(angle))
}

func heloHoldingPoint(base objUnit.AircraftBase, slot int) objPos.MapPos {
	// 没有起降位配置时的兜底等待点，放在舰尾后方近距离，避免飞到远处烧掉返航燃油。
	length := base.BaseLength() / constants.MapBlockSize
	forward := -(length*0.5 + 0.8 + 0.25*float64(slot%3))
	lateral := float64(1-2*(slot%2)) * (0.5 + 0.3*float64((slot/2)%3))
	return heloCarrierLocal(base, forward, lateral)
}
