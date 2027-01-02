package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// TestFujianOverlappingHitHullsDamageOnce 验证一发炮弹落在福建舰两块相交命中矩形内时只结算一次伤害。
// 场景：316m × 76m 靶舰位于 (10,10)，中段整宽矩形与全长窄条在中线重叠；
// 炮弹从 (10,9.8) 沿 +Y 以 0.2 格/拍前进，落点 (10,10) 同时落在两块命中矩形内。
// 预期：updateShotBullets 后 CurHP 从 100 降到 90，DamageTaken 与 RealDamage 都为 10，
// HitObjType 为 TypeShip，ForwardingBullets 清空；再推进一拍 CurHP 仍为 90。
// 覆盖：先用 HitHullRect 与 IsPointInRotatedRectangle 确认舰心同时属于 2 块矩形，
// 再走完整弹道结算并断言生命值、承伤统计、弹药伤害、命中类型和队列去留，排除按矩形逐块扣血的重复结算。
func TestFujianOverlappingHitHullsDamageOnce(t *testing.T) {
	target := &objUnit.BattleShip{
		Uid:          "fujian-hit-target",
		TotalHP:      100,
		CurHP:        100,
		Length:       316,
		Width:        76,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.ComputerAlpha,
		HitHulls: []objUnit.HitHull{
			{Lateral: 0, Width: 0, Front: 0.25, Back: -0.45},
			{Lateral: 2, Width: 40, Front: 0.5, Back: -0.5},
		},
	}
	bullet := &objBullet.Bullet{
		Type:          objBullet.TypeShell,
		Damage:        10,
		TargetObjType: object.TypeShip,
		Shooter:       "shooter",
		BelongPlayer:  faction.HumanAlpha,
		CurPos:        objPos.NewR(10, 9.8),
		Rotation:      180,
		Speed:         0.2,
		Life:          10,
	}
	manager := newShellImpactManager(target, bullet)

	overlaps := 0
	for _, hull := range target.ResolvedHitHulls() {
		cx, cy, length, width, rotation := target.HitHullRect(hull)
		if geometry.IsPointInRotatedRectangle(10, 10, cx, cy, length, width, rotation) {
			overlaps++
		}
	}
	if overlaps != 2 {
		t.Fatalf("impact point covered by %d hit hulls, want 2", overlaps)
	}

	manager.updateShotBullets()

	if target.CurHP != 90 {
		t.Fatalf("target HP = %.1f, want 90 after one hit", target.CurHP)
	}
	if target.Damage.DamageTaken != 10 {
		t.Fatalf("DamageTaken = %.1f, want 10", target.Damage.DamageTaken)
	}
	if bullet.RealDamage != 10 {
		t.Fatalf("bullet RealDamage = %.1f, want 10", bullet.RealDamage)
	}
	if bullet.HitObjType != object.TypeShip {
		t.Fatalf("hit type = %v, want %v", bullet.HitObjType, object.TypeShip)
	}
	if got := len(manager.state.Arena.ForwardingBullets); got != 0 {
		t.Fatalf("forwarding bullets = %d, want 0", got)
	}

	manager.updateShotBullets()
	if target.CurHP != 90 {
		t.Fatalf("target HP = %.1f after next tick, want 90", target.CurHP)
	}
}
