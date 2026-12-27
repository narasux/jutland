package bullet

import (
	"math"

	"github.com/narasux/jutland/pkg/mission/object"
)

// MaxInterceptHP 返回导弹的拦截生命上限。
// 对舰/对地导弹按配置 hp；空对空导弹不进入炮射反导目标列表，不会被普通机炮扫掉。
// 未配置 hp 的导弹仍按 1 发即毁处理，返回 1 同时避免 CurHP 为 0 被误判为已击毁。
func (b *Bullet) MaxInterceptHP() float64 {
	if b == nil || b.Type != TypeMissile {
		return 0
	}
	if b.HP <= 0 {
		return 1
	}
	return b.HP
}

// StealthFactor 返回被探测距离系数。配置省略或非法时按常规（1）处理。
func (b *Bullet) StealthFactor() float64 {
	if b == nil || b.Stealth <= 0 || b.Stealth > 1 || math.IsNaN(b.Stealth) {
		return 1
	}
	return b.Stealth
}

// TakeInterceptDamage 结算防空火力对导弹的拦截：
//   - 防空导弹命中即毁（命中率由发射方在起爆时判定，这里只负责击毁）；
//   - 近防炮等实弹按 interceptor.Damage 扣 HP；
//   - 未配置 hp 的非反舰导弹任意命中即毁。
//
// 返回实际造成的拦截伤害与是否击毁；击毁时同时设置 HitObjType，
// 让导弹在当前结算拍立即退出飞行与对舰伤害链路。
func (b *Bullet) TakeInterceptDamage(interceptor *Bullet) (applied float64, killed bool) {
	if b == nil || interceptor == nil || b.Type != TypeMissile ||
		b.HitObjType != object.TypeNone || b.CurHP <= 0 {
		return 0, false
	}
	damage := interceptor.Damage
	if interceptor.Type == TypeMissile || b.HP <= 0 {
		damage = b.CurHP
	}
	if damage <= 0 {
		damage = b.CurHP
	}
	applied = math.Min(damage, b.CurHP)
	b.CurHP -= applied
	b.InterceptDamageTaken += applied
	if b.CurHP <= 0 {
		b.CurHP = 0
		b.HitObjType = object.TypeMissile
		return applied, true
	}
	b.Damaged = true
	return applied, false
}

// initInterceptHP 在新建导弹或生成分弹头时初始化其拦截生命值。
func (b *Bullet) initInterceptHP() {
	if b != nil && b.Type == TypeMissile {
		b.CurHP = b.MaxInterceptHP()
		b.Damaged = false
		b.InterceptDamageTaken = 0
	} else if b != nil {
		b.CurHP = 0
		b.Damaged = false
		b.InterceptDamageTaken = 0
	}
}
