package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// newTrimaranHitTarget 造一条美利坚号尺寸的三体靶舰，命中框与 ships.json5 一致
// （中央舰体 + 覆盖左右侧体与中间区域的整宽矩形）。
func newTrimaranHitTarget() *objUnit.BattleShip {
	return &objUnit.BattleShip{
		Uid:          "trimaran",
		TotalHP:      100,
		CurHP:        100,
		Length:       493,
		Width:        54,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.ComputerAlpha,
		HitHulls: []objUnit.HitHull{
			{Lateral: 0, Width: 54, Front: 0.5, Back: -0.5},
			{Lateral: 0, Width: 255, Front: 0.12, Back: -0.49},
		},
	}
}

// TestDirectShellHitsTrimaranHulls 验证炮弹按三体舰的两块命中矩形结算。
// 场景：493 m × 54 m 三体靶舰在 (10,10)；三发炮弹都从 y=9.5 沿 180° 飞 0.2 格，
// 分别瞄准右侧体中线 x=10+93.5/128、中央舰体与侧体之间的中段 x=10+60/128、
// 超出 255 m 总宽的外侧 x=10+130/128。
// 预期：侧体与中段各扣 10 HP（100→90），外侧不命中并保留在 ForwardingBullets；
// 旧四块配置里中段空隙不判命中，现在整宽矩形把侧体与中间区域一起罩住。
// 覆盖：表驱动三个落点，复用 updateShotBullets 走完整弹道结算，逐项断言 CurHP、HitObjType 与队列长度。
func TestDirectShellHitsTrimaranHulls(t *testing.T) {
	lateralCells := 93.5 / constants.MapBlockSize
	gapCells := 60.0 / constants.MapBlockSize
	outsideCells := 130.0 / constants.MapBlockSize
	cases := []struct {
		name     string
		startX   float64
		startY   float64
		wantHP   float64
		wantType object.Type
	}{
		{name: "right outrigger", startX: 10 + lateralCells, startY: 9.5, wantHP: 90, wantType: object.TypeShip},
		{name: "mid hull gap covered", startX: 10 + gapCells, startY: 9.5, wantHP: 90, wantType: object.TypeShip},
		{name: "outside beam", startX: 10 + outsideCells, startY: 9.5, wantHP: 100, wantType: object.TypeNone},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			target := newTrimaranHitTarget()
			bullet := &objBullet.Bullet{
				Type:          objBullet.TypeShell,
				Damage:        10,
				TargetObjType: object.TypeShip,
				Shooter:       "shooter",
				BelongPlayer:  faction.HumanAlpha,
				CurPos:        objPos.NewR(tt.startX, tt.startY),
				Rotation:      180,
				Speed:         0.2,
				Life:          10,
			}
			manager := newShellImpactManager(target, bullet)

			manager.updateShotBullets()

			if target.CurHP != tt.wantHP {
				t.Fatalf("target HP = %.1f, want %.1f", target.CurHP, tt.wantHP)
			}
			if bullet.HitObjType != tt.wantType {
				t.Fatalf("hit type = %v, want %v", bullet.HitObjType, tt.wantType)
			}
			wantAlive := 1
			if tt.wantHP < 100 {
				wantAlive = 0
			}
			if len(manager.state.Arena.ForwardingBullets) != wantAlive {
				t.Fatalf("forwarding bullets = %d, want %d",
					len(manager.state.Arena.ForwardingBullets), wantAlive)
			}
		})
	}
}
