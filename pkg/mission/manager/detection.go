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
	// 吊放声呐只在直升机主动吊放时工作，基准半径比本舰声呐更大；
	// 查询桶需要覆盖它，否则会先被舰艇声呐的小半径截断。
	maxDipRef := 0.0
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane != nil && plane.DippingSonarActive {
			maxDipRef = objUnit.HelicopterDippingSonarReferenceRange
			break
		}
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
		// 主动吊放声呐主要依靠回波，静默潜艇也至少有基准探测距离；高速目标
		// 产生的额外噪声再把距离放大。不能沿用被动声呐的“越静越看不见”公式。
		dipFactor := max(1.0, factor)
		queryRadius := max(maxSonarRef*factor, maxDipRef*dipFactor)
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
		// 飞机探测：仍算接近的目视通道，另外加入正在吊放声呐的直升机。
		planeQueryRadius := max(objUnit.PlaneSonarRange, maxDipRef*dipFactor)
		m.combatBuckets.eachPlane(
			sub.CurPos.RX, sub.CurPos.RY, planeQueryRadius,
			func(plane *objUnit.Plane) bool {
				if plane.BelongPlayer == sub.BelongPlayer || plane.CurHP <= 0 || !plane.ProvidesSight() {
					return false
				}
				distance := sub.CurPos.Distance(plane.CurPos)
				visible := distance <= objUnit.PlaneSonarRange
				if plane.DippingSonarActive &&
					distance <= objUnit.HelicopterDippingSonarReferenceRange*dipFactor {
					// 吊放状态由反潜巡逻维护，只有真实悬停搜索的直升机才会点亮。
					visible = true
				}
				if visible {
					sub.MarkDetected(plane.BelongPlayer, now+memory, sub.CurPos)
				}
				return false
			},
		)
	}
}
