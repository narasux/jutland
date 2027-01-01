package unit

import (
	"fmt"
)

// ResolveTorpedoDefenseConfig 校验现代潜艇鱼雷软杀伤反制配置。
// 未配置诱饵数量的潜艇保持原来的无反制行为；诱饵一旦启用，范围、概率与冷却必须合法。
func (s *BattleShip) ResolveTorpedoDefenseConfig() error {
	if s.Type != ShipTypeSubmarine {
		return nil
	}
	sub := &s.Submarine
	if sub.TorpedoDecoyCharges < 0 {
		return fmt.Errorf("ship %q torpedoDecoyCharges must be >= 0", s.Name)
	}
	if sub.TorpedoDecoyCharges > 0 {
		if sub.TorpedoDecoyRange <= 0 {
			return fmt.Errorf("ship %q torpedoDecoyRange must be > 0", s.Name)
		}
		if sub.TorpedoDecoyChance <= 0 || sub.TorpedoDecoyChance > 1 {
			return fmt.Errorf("ship %q torpedoDecoyChance must be in (0,1]", s.Name)
		}
		if sub.TorpedoDecoyCooldown < 0 {
			return fmt.Errorf("ship %q torpedoDecoyCooldown must be >= 0", s.Name)
		}
	}
	if sub.TorpedoEvasionChance < 0 || sub.TorpedoEvasionChance > 1 {
		return fmt.Errorf("ship %q torpedoEvasionChance must be in [0,1]", s.Name)
	}
	return nil
}

// ReadyForTorpedoDecoy 返回潜艇当前是否可以投放一枚声诱饵。
func (s *BattleShip) ReadyForTorpedoDecoy(tick int64) bool {
	if s == nil || s.Type != ShipTypeSubmarine || !s.Submerged() {
		return false
	}
	return s.Submarine.TorpedoDecoyChargesLeft > 0 && tick >= s.Submarine.torpedoDecoyReadyTick
}

// TriggerTorpedoDecoy 消耗一枚声诱饵并进入装填冷却。
func (s *BattleShip) TriggerTorpedoDecoy(tick int64) {
	s.Submarine.TorpedoDecoyChargesLeft--
	s.Submarine.torpedoDecoyReadyTick = tick + ReloadTicks(s.Submarine.TorpedoDecoyCooldown)
}

// TorpedoDecoysLeft 返回剩余声诱饵数量。
func (s *BattleShip) TorpedoDecoysLeft() int {
	if s == nil {
		return 0
	}
	return s.Submarine.TorpedoDecoyChargesLeft
}

// TryEvadeTorpedo 在来袭鱼雷命中前做一次末段闪避判定。
// 普通舰船与未配置闪避概率的潜艇始终返回 false。
func (s *BattleShip) TryEvadeTorpedo() bool {
	if s == nil || s.Type != ShipTypeSubmarine {
		return false
	}
	chance := s.Submarine.TorpedoEvasionChance
	if chance <= 0 {
		return false
	}
	if chance > 1 {
		chance = 1
	}
	return RandFloat64() < chance
}
