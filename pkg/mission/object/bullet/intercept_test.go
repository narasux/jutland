package bullet

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

// TestTakeInterceptDamageUsesMissileHP 验证反舰导弹按 HP 吃近防炮弹、防空导弹一击击毁。
// 场景：HP 40 的轻型反舰弹 CurHP=40，用 10 发 type=shell、damage=4 的炮弹依次命中；另一枚 HP 240 的重型弹被 type=missile 的拦截弹命中；未配置 HP 的导弹 CurHP=1
// 被 1 发 0.11 伤害的机枪弹命中。
// 预期：前 9 发炮弹只扣血不击毁（CurHP 从 36 到 4），第 10 发击毁并置 HitObjType=TypeMissile；重型弹被导弹一发击毁；无 HP 导弹任意正伤害击毁；已击毁目标再次结算返回 0/false。
// 覆盖：TakeInterceptDamage 的 HP 扣减、TypeMissile 直接击毁、HP<=0 默认一发击毁与已死亡保护分支。
func TestTakeInterceptDamageUsesMissileHP(t *testing.T) {
	target := &Bullet{Type: TypeMissile, HP: 40, CurHP: 40}
	shell := &Bullet{Type: TypeShell, Damage: 4}
	for i := 1; i <= 9; i++ {
		applied, killed := target.TakeInterceptDamage(shell)
		if applied != 4 || killed {
			t.Fatalf("hit %d: applied=%v killed=%v, want 4/false", i, applied, killed)
		}
	}
	applied, killed := target.TakeInterceptDamage(shell)
	if applied != 4 || !killed || target.HitObjType != object.TypeMissile || target.CurHP != 0 {
		t.Fatalf("10th hit: applied=%v killed=%v hit=%v HP=%v, want 4/true/TypeMissile/0",
			applied, killed, target.HitObjType, target.CurHP)
	}
	if applied, killed := target.TakeInterceptDamage(shell); applied != 0 || killed {
		t.Fatalf("dead target took applied=%v killed=%v, want 0/false", applied, killed)
	}

	heavy := &Bullet{Type: TypeMissile, HP: 240, CurHP: 240}
	sam := &Bullet{Type: TypeMissile, Damage: 130}
	if applied, killed := heavy.TakeInterceptDamage(sam); applied != 240 || !killed {
		t.Fatalf("SAM hit heavy: applied=%v killed=%v, want 240/true", applied, killed)
	}

	unconfigured := &Bullet{Type: TypeMissile, CurHP: 1}
	mg := &Bullet{Type: TypeShell, Damage: 0.11}
	if applied, killed := unconfigured.TakeInterceptDamage(mg); applied != 1 || !killed {
		t.Fatalf("unconfigured missile hit: applied=%v killed=%v, want 1/true", applied, killed)
	}
}

// TestDamagedMissileLeavesDenseSmokeTrail 验证受伤导弹持续拉更密的深色烟迹。
// 场景：两枚同速导弹 ForwardAge=2、Speed=0.2，一枚 Damaged=false 一枚 Damaged=true，各调用一次 GenTrails。
// 预期：未受伤导弹累计 0.2 格刚好生成一个尾焰或灰烟；受伤导弹在 0.12 格采样阈值下立即生成更大尺寸、DarkSilver 色的烟点。
// 覆盖：genMissileTrails 的 Damaged 分支、采样间距、尺寸与颜色。
func TestDamagedMissileLeavesDenseSmokeTrail(t *testing.T) {
	healthy := &Bullet{
		Type: TypeMissile, ForwardAge: 2, Speed: 0.2,
		CurPos: objPos.NewR(5, 5),
	}
	if trails := healthy.GenTrails(); len(trails) != 1 {
		t.Fatalf("healthy trail count = %d, want 1", len(trails))
	}
	damaged := &Bullet{
		Type: TypeMissile, ForwardAge: 2, Speed: 0.2,
		CurPos: objPos.NewR(5, 5), Damaged: true,
	}
	trails := damaged.GenTrails()
	if len(trails) != 1 {
		t.Fatalf("damaged trail count = %d, want 1", len(trails))
	}
	if trails[0].Color != colorx.DarkSilver || trails[0].CurSize <= 5.5 {
		t.Fatalf("damaged trail size/color = %.1f/%v, want larger DarkSilver smoke",
			trails[0].CurSize, trails[0].Color)
	}
}
