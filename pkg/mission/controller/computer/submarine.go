package computer

import (
	"math"

	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

const (
	// subEngageRadius 潜艇发现敌舰后开始下潜接敌的距离
	subEngageRadius = 16.0
	// subRetreatHPRatio 潜艇残血线：被探测或残血时保持深水撤离
	subRetreatHPRatio = 0.35
	// subRetreatDistance 撤离时朝反方向跑的距离
	subRetreatDistance = 12.0
	// aswResponseRadius 反潜舰响应潜艇接触的最大距离
	aswResponseRadius = 24.0
	// aswFallbackEngageRange 未统计到反潜射程时的兜底贴近距离
	aswFallbackEngageRange = 4.0
	// aswSearchMemorySeconds 失去接触后继续搜索最后位置的时间
	aswSearchMemorySeconds = 30.0

	// subSearchCacheTicks 迷雾搜索点的复用时长，避免每拍扫描全图
	subSearchCacheTicks int64 = 120
)

// subSearchMemo 是一艘 AI 潜艇在迷雾下的搜索点缓存。
type subSearchMemo struct {
	pos   objPos.MapPos
	until int64
}

// subContact 是反潜舰可用的潜艇接触：live 表示当前仍被声呐点亮，
// 否则是搜索窗口内的最后已知位置。
type subContact struct {
	ship *objUnit.BattleShip
	pos  objPos.MapPos
	live bool
}

// subContactFor 读取某玩家对一艘敌潜艇的接触：优先当前点亮，
// 其次读探测记忆里的最后位置（供 AI 反潜搜索，和绘制无关）。
func subContactFor(
	ms *state.MissionState, player faction.Player, ship *objUnit.BattleShip,
) (subContact, bool) {
	if ms == nil || ship == nil || ship.Type != objUnit.ShipTypeSubmarine {
		return subContact{}, false
	}
	detection, ok := ship.Detection(player)
	if !ok {
		return subContact{}, false
	}
	now := ms.Core.SimTick
	if detection.UntilTick > now {
		return subContact{ship: ship, pos: ship.CurPos, live: true}, true
	}
	if now-detection.UntilTick > objUnit.ReloadTicks(aswSearchMemorySeconds) {
		return subContact{}, false
	}
	if detection.LastPos.RX == 0 && detection.LastPos.RY == 0 {
		return subContact{}, false
	}
	return subContact{ship: ship, pos: detection.LastPos}, true
}

// shouldIssueRoute 用路线记忆判断是否需要重新下发移动指令。
// 不复用 shouldIssue：它只认 ShipMove，对实际下发的 ShipMovePath 会每拍重算。
func (h *ComputerDecisionHandler) shouldIssueRoute(
	ship *objUnit.BattleShip, desired shipRoute,
) bool {
	mem, ok := h.routes[ship.Uid]
	if !ok {
		return true
	}
	if desired.targetUID != mem.targetUID {
		return true
	}
	return desired.dest.Distance(mem.dest) > pathRefreshDistance
}

// submarineInstructions 驱动 AI 潜艇：全程保持水下接敌，进鱼雷射程后攻击，
// 被点亮或残血时保持深度撤离。上浮会直接暴露在反潜火力下，AI 不会为了赶路或
// 换气出水。迷雾下没有可见目标时向接触/未探索海面搜索。
func (h *ComputerDecisionHandler) submarineInstructions(
	snap *battleSnapshot, tick int64,
) map[string]instr.Instruction {
	if len(snap.ownSubs) == 0 {
		return nil
	}
	out := map[string]instr.Instruction{}
	for _, sub := range snap.ownSubs {
		if sub.CurHP <= 0 {
			continue
		}
		// 潜艇的猎物包括水面舰与敌方潜艇（水听器点亮后可对潜）
		nearest, distance := nearestTarget(sub.CurPos, snap.enemy, snap.enemySubs)
		detected := sub.DetectedByAny(tick)
		lowHP := sub.TotalHP > 0 && sub.CurHP/sub.TotalHP <= subRetreatHPRatio

		targetUID := ""
		dest := objPos.MapPos{}
		hasDest := false

		switch {
		case detected || lowHP:
			// 已被点亮 / 残血：保持深水，朝远离最近敌人的方向撤离
			if nearest != nil && distance > 0 {
				dest = objPos.NewR(
					sub.CurPos.RX+(sub.CurPos.RX-nearest.CurPos.RX)/distance*subRetreatDistance,
					sub.CurPos.RY+(sub.CurPos.RY-nearest.CurPos.RY)/distance*subRetreatDistance,
				)
				hasDest = true
			}
		case nearest != nil && distance <= subEngageRadius:
			// 接敌：保持水下，进不了鱼雷射程就继续压上
			targetUID = nearest.Uid
			if distance > sub.Weapon.MaxToSubmergedRange*0.9 {
				dest = nearest.CurPos
				hasDest = true
			}
		default:
			// 水下巡航：继续向最近敌舰靠拢
			if nearest != nil {
				dest = nearest.CurPos
				hasDest = true
			}
		}

		// 迷雾下没有可见目标时不要原地待机：向最后的接触点或未探索海面搜索。
		if !hasDest && nearest == nil {
			if pos, ok := h.subSearchTarget(snap, sub, tick); ok {
				dest = pos
				hasDest = true
			}
		}

		if targetUID != "" {
			sub.AttackTarget = targetUID
		} else if !detected {
			sub.AttackTarget = ""
		}

		// AI 只下发下潜；已经在水下/下潜中时 NextDiveState 返回上浮，不会重复下发。
		// 万一被关卡配置成水面开局，也会立即回到水下。
		if next, ok := sub.NextDiveState(); ok && next == objUnit.DiveStateSubmerged {
			di := instr.NewShipDive(sub.Uid)
			out[di.Uid()] = di
		}

		if !hasDest {
			continue
		}
		desired := shipRoute{dest: dest, targetUID: targetUID}
		desired.dest = navigableDest(snap, sub, desired.dest)
		if h.shouldIssueRoute(sub, desired) {
			h.setRoute(out, sub, desired, snap)
		}
	}
	return out
}

// subSearchTarget 给没有可见目标的 AI 潜艇选一个搜索点：
// 最近的未过期接触 → 未探索海面重心/前线 → 巡逻航点。
// 后两级都用缓存，避免在 8 拍一次的决策里反复扫全图。
func (h *ComputerDecisionHandler) subSearchTarget(
	snap *battleSnapshot, sub *objUnit.BattleShip, tick int64,
) (objPos.MapPos, bool) {
	if memo, ok := h.subSearch[sub.Uid]; ok && tick < memo.until &&
		sub.CurPos.Distance(memo.pos) > arrivalDistance {
		return memo.pos, true
	}
	if snap == nil || snap.misState == nil {
		return objPos.MapPos{}, false
	}
	vision := snap.misState.Player.Visions[h.player]
	if vision != nil {
		if pos, found := nearestContact(vision, sub.CurPos, tick); found {
			h.subSearch[sub.Uid] = subSearchMemo{pos: pos, until: tick + subSearchCacheTicks}
			return pos, true
		}
		if centroid, found := vision.UnexploredCentroid(); found &&
			sub.CurPos.Distance(centroid) > searchMinAdvance {
			h.subSearch[sub.Uid] = subSearchMemo{pos: centroid, until: tick + subSearchCacheTicks}
			return centroid, true
		}
		if pos, found := nearestFrontier(vision, sub.CurPos); found {
			h.subSearch[sub.Uid] = subSearchMemo{pos: pos, until: tick + subSearchCacheTicks}
			return pos, true
		}
	}
	pos, ok := h.subPatrolTarget(snap, sub)
	if !ok {
		return objPos.MapPos{}, false
	}
	h.subSearch[sub.Uid] = subSearchMemo{pos: pos, until: tick + subSearchCacheTicks}
	return pos, true
}

// subPatrolTarget 在没有视野、没有接触或全图已探明时选择下一个巡逻航点。
// 四个航点分散在地图四分之一/四分之三交叉处，到达后轮到下一个；落岸的航点
// 先吸附到同片水域。AI 潜艇因此不会原地蹲守，会持续产生可被声呐探测的噪声。
func (h *ComputerDecisionHandler) subPatrolTarget(
	snap *battleSnapshot, sub *objUnit.BattleShip,
) (objPos.MapPos, bool) {
	if snap == nil || snap.misState == nil || sub == nil {
		return objPos.MapPos{}, false
	}
	mapCfg := snap.misState.Core.MissionMD.MapCfg
	if mapCfg == nil || mapCfg.Width <= 0 || mapCfg.Height <= 0 {
		return objPos.MapPos{}, false
	}
	if h.subPatrol == nil {
		h.subPatrol = map[string]int{}
	}
	width, height := float64(mapCfg.Width), float64(mapCfg.Height)
	points := [4]objPos.MapPos{
		objPos.NewR(width*0.25, height*0.25),
		objPos.NewR(width*0.75, height*0.25),
		objPos.NewR(width*0.75, height*0.75),
		objPos.NewR(width*0.25, height*0.75),
	}
	start := h.subPatrol[sub.Uid] % len(points)
	for offset := 0; offset < len(points); offset++ {
		idx := (start + offset) % len(points)
		dest := navigableDest(snap, sub, points[idx])
		if sub.CurPos.Distance(dest) <= searchMinAdvance {
			continue
		}
		h.subPatrol[sub.Uid] = (idx + 1) % len(points)
		return dest, true
	}
	return objPos.MapPos{}, false
}

// selectASWHunters 从当前没有编组任务的舰里挑出反潜猎手。
// 有深弹/反潜鱼雷、且 24 格内存在潜艇接触的舰离开水面编队，专职猎潜。
func (h *ComputerDecisionHandler) selectASWHunters(
	snap *battleSnapshot, used map[string]bool,
) map[string]bool {
	if len(snap.subContacts) == 0 {
		return nil
	}
	hunters := map[string]bool{}
	for _, ship := range snap.own {
		if used[ship.Uid] || ship.CurHP <= 0 || !ship.Weapon.HasAntiSubWeapon {
			continue
		}
		if _, ok := nearestSubContact(ship.CurPos, snap.subContacts); !ok {
			continue
		}
		hunters[ship.Uid] = true
	}
	return hunters
}

// aswInstructions 让反潜舰朝接触点（点亮位置或最后已知位置）机动并贴近投弹。
func (h *ComputerDecisionHandler) aswInstructions(
	snap *battleSnapshot,
) map[string]instr.Instruction {
	if len(h.asw) == 0 {
		return nil
	}
	out := map[string]instr.Instruction{}
	for uid := range h.asw {
		ship := snap.byUID[uid]
		if ship == nil || ship.CurHP <= 0 {
			continue
		}
		contact, ok := nearestSubContact(ship.CurPos, snap.subContacts)
		if !ok {
			continue
		}
		if contact.live {
			ship.AttackTarget = contact.ship.Uid
		}
		if ship.CurPos.Distance(contact.pos) <= aswEngageDistance(ship) {
			continue
		}
		desired := shipRoute{dest: contact.pos, targetUID: contact.ship.Uid}
		desired.dest = navigableDest(snap, ship, desired.dest)
		if h.shouldIssueRoute(ship, desired) {
			h.setRoute(out, ship, desired, snap)
		}
	}
	return out
}

// aswEngageDistance 反潜舰贴近到该距离内就停止推进、开始投弹。
// 必须按自身反潜射程折算：深弹架只有 2 格，若固定停在 4 格会永远够不着。
func aswEngageDistance(ship *objUnit.BattleShip) float64 {
	weaponRange := ship.Weapon.MaxToSubmergedRange
	if weaponRange <= 0 {
		return aswFallbackEngageRange
	}
	return max(1.0, weaponRange*0.6)
}

// nearestTarget 在若干候选列表里找距 origin 最近的存活敌舰。
func nearestTarget(from objPos.MapPos, groups ...[]*objUnit.BattleShip) (*objUnit.BattleShip, float64) {
	var best *objUnit.BattleShip
	bestDist := math.MaxFloat64
	for _, group := range groups {
		for _, ship := range group {
			if ship == nil || ship.CurHP <= 0 {
				continue
			}
			if dist := from.Distance(ship.CurPos); dist < bestDist {
				best, bestDist = ship, dist
			}
		}
	}
	return best, bestDist
}

// nearestSubContact 返回距离 origin 最近、且在响应半径内的潜艇接触。
func nearestSubContact(origin objPos.MapPos, contacts []subContact) (subContact, bool) {
	best, bestDist := subContact{}, aswResponseRadius
	found := false
	for _, contact := range contacts {
		dist := origin.Distance(contact.pos)
		if dist > bestDist || (found && dist == bestDist) {
			continue
		}
		best, bestDist, found = contact, dist, true
	}
	return best, found
}
