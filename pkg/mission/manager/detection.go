package manager

import (
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// updateSubmarineDetection 是独立于迷雾的声呐探测 pass。
// 只遍历水下潜艇，按潜艇当前航速噪声与探测舰门限曲线换算距离，
// 用邻域桶找敌方舰船/飞机；命中的写回 8 秒记忆。
// 必须在 updateVision 之前执行，且先按这一拍的位置重建桶。
func (m *MissionManager) updateSubmarineDetection() {
	ships := m.state.Arena.OrderedShips()
	hasSubmarine := false
	maxSonarRef := 0.0
	for _, ship := range ships {
		if ship.CurHP <= 0 {
			continue
		}
		if r := ship.SonarReferenceRange(); r > maxSonarRef {
			maxSonarRef = r
		}
		if ship.Type == objUnit.ShipTypeSubmarine {
			hasSubmarine = true
		}
	}
	if !hasSubmarine {
		return
	}
	m.rebuildCombatBuckets()
	now := m.state.Core.SimTick
	memory := objUnit.ReloadTicks(objUnit.SubmarineDetectionMemorySeconds)

	for _, sub := range ships {
		if sub.Type != objUnit.ShipTypeSubmarine || sub.CurHP <= 0 {
			continue
		}
		if !sub.Submerged() {
			// 上浮 / 过渡：清空记忆，回到水面可见规则。
			sub.ClearDetection()
			continue
		}
		// 目标分贝每拍只算一次；距离倍率对候选舰复用，避免在候选循环里做 log/pow。
		factor := objUnit.SonarSignatureRangeFactor(sub.SubmarineNoiseDB())
		queryRadius := maxSonarRef * factor
		// 舰船声呐与水听器
		if queryRadius > 0 {
			m.combatBuckets.eachShip(
				sub.CurPos.RX, sub.CurPos.RY, queryRadius,
				func(detector *objUnit.BattleShip) bool {
					if detector.BelongPlayer == sub.BelongPlayer || detector.CurHP <= 0 {
						return false
					}
					refRange := detector.SonarReferenceRange()
					if refRange <= 0 {
						return false
					}
					limit := refRange * factor
					dx := sub.CurPos.RX - detector.CurPos.RX
					dy := sub.CurPos.RY - detector.CurPos.RY
					if dx*dx+dy*dy <= limit*limit {
						sub.MarkDetected(detector.BelongPlayer, now+memory, sub.CurPos)
					}
					return false
				},
			)
		}
		// 飞机目视：只算仍在空中、能提供视野的机型
		m.combatBuckets.eachPlane(
			sub.CurPos.RX, sub.CurPos.RY, objUnit.PlaneSonarRange,
			func(plane *objUnit.Plane) bool {
				if plane.BelongPlayer == sub.BelongPlayer || plane.CurHP <= 0 || !plane.ProvidesSight() {
					return false
				}
				if sub.CurPos.Distance(plane.CurPos) <= objUnit.PlaneSonarRange {
					sub.MarkDetected(plane.BelongPlayer, now+memory, sub.CurPos)
				}
				return false
			},
		)
	}
}
