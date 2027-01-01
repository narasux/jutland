package manager

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

const (
	// torpedoEvadedHitKind 鱼雷命中前被现代潜艇末段规避的命中类型。
	torpedoEvadedHitKind = "torpedo_evaded"
	// torpedoDecoyHitKind 鱼雷追到自航声诱饵后自毁的命中类型。
	torpedoDecoyHitKind = "torpedo_decoy"
	// submarineDecoySpeedKnots 自航声诱饵离艇后的航速（节）。
	submarineDecoySpeedKnots = 20.0
	// submarineDecoyLifeTicks 自航声诱饵的航行时间（60 拍/秒）；到期后停在最后位置。
	submarineDecoyLifeTicks = 3 * constants.MaxTPS
	// submarineDecoySternGapCells 诱饵出生点与艇尾之间的安全余量（地图格）。
	submarineDecoySternGapCells = 0.08
)

// updateSubmarineDecoys 推进自航声诱饵并移除到期的诱饵。
// 鱼雷端持有诱饵指针，移除后仍可读取最后位置继续自毁，不会产生悬空坐标。
func (m *MissionManager) updateSubmarineDecoys() {
	if m == nil || m.state == nil || len(m.state.Arena.Decoys) == 0 {
		return
	}
	alive := m.state.Arena.Decoys[:0]
	for _, decoy := range m.state.Arena.Decoys {
		if decoy == nil || decoy.Life <= 0 {
			continue
		}
		decoy.Update()
		if decoy.Life > 0 {
			alive = append(alive, decoy)
		}
	}
	m.state.Arena.Decoys = alive
}

// updateSubmarineTorpedoDefense 推进现代潜艇的自动反鱼雷软杀伤。
// 来袭的敌方制导鱼雷进入潜艇诱饵范围且潜艇有剩余诱饵、冷却结束时，自动投放一枚
// 自航声诱饵；范围内每条仍以该潜艇为目标的制导鱼雷各自按概率改追这枚诱饵。
func (m *MissionManager) updateSubmarineTorpedoDefense() {
	if m == nil || m.state == nil || len(m.state.Arena.ForwardingBullets) == 0 {
		return
	}
	tick := max(m.state.Core.SimTick, int64(1))
	for _, ship := range m.state.Arena.OrderedShips() {
		if !ship.ReadyForTorpedoDecoy(tick) {
			continue
		}
		sub := &ship.Submarine
		var nearest *objBullet.Bullet
		nearestDist := math.MaxFloat64
		for _, bt := range m.state.Arena.ForwardingBullets {
			if !m.isTorpedoDecoyCandidate(bt, ship) {
				continue
			}
			dist := bt.CurPos.Distance(ship.CurPos)
			if dist > sub.TorpedoDecoyRange || dist >= nearestDist {
				continue
			}
			nearest, nearestDist = bt, dist
		}
		if nearest == nil {
			continue
		}
		ship.TriggerTorpedoDecoy(tick)
		decoy := m.spawnSubmarineDecoy(ship)
		for _, bt := range m.state.Arena.ForwardingBullets {
			if !m.isTorpedoDecoyCandidate(bt, ship) ||
				bt.CurPos.Distance(ship.CurPos) > sub.TorpedoDecoyRange {
				continue
			}
			if objUnit.RandFloat64() >= sub.TorpedoDecoyChance {
				continue
			}
			bt.Decoyed = true
			bt.DecoyTargetUID = ship.Uid
			bt.Decoy = decoy
			bt.TargetShipUid = ""
			bt.GuidePos = decoy.Pos
			bt.TargetPos = decoy.Pos
		}
	}
}

// spawnSubmarineDecoy 在潜艇艇尾外沿释放一枚自航式声诱饵，沿艇尾方向向后航行。
func (m *MissionManager) spawnSubmarineDecoy(ship *objUnit.BattleShip) *objBullet.SubmarineDecoy {
	radians := ship.CurRotation * math.Pi / 180
	aft := ship.Length/constants.MapBlockSize/2 + submarineDecoySternGapCells
	pos := ship.CurPos.Copy()
	pos.AddRx(-math.Sin(radians) * aft)
	pos.AddRy(math.Cos(radians) * aft)
	decoy := &objBullet.SubmarineDecoy{
		Pos:          pos,
		Rotation:     math.Mod(ship.CurRotation+180, 360),
		Speed:        submarineDecoySpeedKnots / objUnit.ShipSpeedScale,
		Life:         submarineDecoyLifeTicks,
		BelongPlayer: ship.BelongPlayer,
	}
	decoy.CaptureRenderPrev()
	m.state.Arena.Decoys = append(m.state.Arena.Decoys, decoy)
	return decoy
}

// isTorpedoDecoyCandidate 判断来袭鱼雷是否能被这艘潜艇的声诱饵欺骗。
func (m *MissionManager) isTorpedoDecoyCandidate(
	bt *objBullet.Bullet, ship *objUnit.BattleShip,
) bool {
	return bt != nil && ship != nil &&
		bt.Type == objBullet.TypeTorpedo && bt.IsGuided() && !bt.Decoyed &&
		bt.HitObjType == object.TypeNone && bt.Life > 0 &&
		bt.BelongPlayer != ship.BelongPlayer && bt.TargetShipUid == ship.Uid
}
