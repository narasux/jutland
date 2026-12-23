package unit

import (
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
)

// MissileTarget 把航行中的导弹包装成防空武器可选中的目标。
// 与 TorpedoTarget 一样复用 Gun / MissileLauncher / RocketLauncher 的提前量、
// 射程与射界计算，只在发射瞬间把真实弹体指针写回拦截弹。
type MissileTarget struct {
	Bullet *objBullet.Bullet
}

var _ Hurtable = (*MissileTarget)(nil)

// ID 导弹没有独立 UID，反导弹按 TargetMissile 指针结算。
func (t *MissileTarget) ID() string {
	return "missile"
}

// Detail 调试信息。
func (t *MissileTarget) Detail() string {
	return "missile " + t.Bullet.Name
}

// Player 导弹所属阵营。
func (t *MissileTarget) Player() faction.Player {
	return t.Bullet.BelongPlayer
}

// MovementState 导弹当前航迹，供提前量计算。
func (t *MissileTarget) MovementState() UnitMovementState {
	return UnitMovementState{
		CurPos:      t.Bullet.CurPos.Copy(),
		CurRotation: t.Bullet.Rotation,
		CurSpeed:    t.Bullet.Speed,
	}
}

// GeometricSize 导弹命中框由管理端按统一小目标矩形判定。
func (t *MissileTarget) GeometricSize() UnitGeometricSize {
	return UnitGeometricSize{}
}

// ObjType 导弹目标类型。
func (t *MissileTarget) ObjType() object.Type {
	return object.TypeMissile
}

// HurtBy 供 Hurtable 接口兜底；正常拦截走管理端的伤害与战报链路。
func (t *MissileTarget) HurtBy(bullet *objBullet.Bullet) {
	_, _ = t.Bullet.TakeInterceptDamage(bullet)
}

// assignMissileTarget 把命中的真实弹体写入拦截弹，供命中结算与制导跟踪。
func assignMissileTarget(bt *objBullet.Bullet, enemy Hurtable) {
	if target, ok := enemy.(*MissileTarget); ok {
		bt.TargetMissile = target.Bullet
	}
}

// fireAntiMissile 用舰上全部防空武器依次拦截来袭导弹。
// 单目标时所有武器集火；多目标时每成功开火一次就轮转到下一枚，
// 由炮座/发射架按预计命中时间顺序自动分摊。已开火的武器进入装填，
// 随后的对舰/对空/反潜流程不会重复使用它。
func (s *BattleShip) fireAntiMissile(targets []Hurtable) []*objBullet.Bullet {
	if len(targets) == 0 {
		return nil
	}
	cursor := 0
	var fired []*objBullet.Bullet
	for _, gun := range s.Weapon.MainGuns {
		if gun == nil || !gun.AntiAircraft {
			continue
		}
		fired = append(fired, fireGunAtMissile(s, gun, targets, &cursor)...)
	}
	for _, gun := range s.Weapon.SecondaryGuns {
		if gun == nil || !gun.AntiAircraft {
			continue
		}
		fired = append(fired, fireGunAtMissile(s, gun, targets, &cursor)...)
	}
	for _, gun := range s.Weapon.AntiAircraftGuns {
		if gun == nil || !gun.AntiAircraft {
			continue
		}
		fired = append(fired, fireGunAtMissile(s, gun, targets, &cursor)...)
	}
	for _, rocket := range s.Weapon.Rockets {
		if rocket == nil || !rocket.AntiAircraft {
			continue
		}
		fired = append(fired, fireRocketAtMissile(s, rocket, targets, &cursor)...)
	}
	for _, missile := range s.Weapon.Missiles {
		if missile == nil || !missile.HasLoadedAntiAircraft() {
			continue
		}
		fired = append(fired, fireMissileAtMissile(s, missile, targets, &cursor)...)
	}
	return fired
}

func fireGunAtMissile(
	ship *BattleShip, gun *Gun, targets []Hurtable, cursor *int,
) []*objBullet.Bullet {
	for attempt := 0; attempt < len(targets); attempt++ {
		idx := (*cursor + attempt) % len(targets)
		if bullets := gun.Fire(ship, targets[idx]); len(bullets) > 0 {
			*cursor = idx + 1
			return bullets
		}
	}
	return nil
}

func fireRocketAtMissile(
	ship *BattleShip, rocket *RocketLauncher, targets []Hurtable, cursor *int,
) []*objBullet.Bullet {
	for attempt := 0; attempt < len(targets); attempt++ {
		idx := (*cursor + attempt) % len(targets)
		if bullets := rocket.Fire(ship, targets[idx]); len(bullets) > 0 {
			*cursor = idx + 1
			return bullets
		}
	}
	return nil
}

func fireMissileAtMissile(
	ship *BattleShip, missile *MissileLauncher, targets []Hurtable, cursor *int,
) []*objBullet.Bullet {
	for attempt := 0; attempt < len(targets); attempt++ {
		idx := (*cursor + attempt) % len(targets)
		if bullets := missile.Fire(ship, targets[idx]); len(bullets) > 0 {
			*cursor = idx + 1
			return bullets
		}
	}
	return nil
}
