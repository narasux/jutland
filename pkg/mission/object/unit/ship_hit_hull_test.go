package unit

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/common/constants"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestResolvedHitHullsFallsBackToFullHull 验证未配置 hitHulls 的舰船仍按整舰单矩形命中。
// 场景：256 m 长、25.6 m 宽的靶舰在 (10,10)，航向 0，旧配置都没有 hitHulls 字段。
// 预期：ResolvedHitHulls 只返回 1 块整舰矩形（front 0.5 / back -0.5 / width 25.6）；
// HitHullRadius 等于对角线半径 hypot(128,12.8)/128；舰心命中，横向 0.2 格外不命中。
// 覆盖：断言默认矩形的字段与半径，并用 HitHullContainsPoint / HitHullIntersectsSegment
// 分别检查中心点和舷外点，确认缺省路径没有退化成零面积。
func TestResolvedHitHullsFallsBackToFullHull(t *testing.T) {
	ship := &BattleShip{
		Uid:    "fallback",
		Length: 256,
		Width:  25.6,
		CurPos: objPos.NewR(10, 10),
	}

	hulls := ship.ResolvedHitHulls()
	if len(hulls) != 1 {
		t.Fatalf("resolved hulls = %d, want 1 fallback hull", len(hulls))
	}
	hull := hulls[0]
	if hull.Width != 25.6 || hull.Front != 0.5 || hull.Back != -0.5 {
		t.Fatalf("fallback hull = %+v, want full hull 25.6m [0.5,-0.5]", hull)
	}

	wantRadius := math.Hypot(256.0/2, 25.6/2) / constants.MapBlockSize
	if got := ship.HitHullRadius(); math.Abs(got-wantRadius) > 1e-9 {
		t.Fatalf("hit hull radius = %.6f, want %.6f", got, wantRadius)
	}
	if !ship.HitHullContainsPoint(10, 10) {
		t.Fatal("ship centre should be inside the fallback hull")
	}
	if ship.HitHullContainsPoint(10.2, 10) {
		t.Fatal("point 0.2 cells abeam should be outside the 0.1-cell half-width hull")
	}
	if ship.HitHullIntersectsSegment(10.2, 9, 10.2, 11) {
		t.Fatal("segment through the gap beside the hull should not intersect")
	}
}

// TestTrimaranHitHullUsesOutriggers 验证三体舰用中央舰体与整宽矩形两块命中框结算。
// 场景：493 m 长、54 m 宽的三体靶舰在 (10,10)，航向 0；命中框为中央舰体（54 m，贯穿全长）与
// 覆盖左右侧体及中间区域的整宽矩形（255 m，front 0.12 / back -0.49）。
// 预期：中央舰体、右/左侧体中心与侧体之间中段都命中；超出 255 m 总宽的外侧不命中；
// HitHullRadius 覆盖整宽矩形，大于同样长宽的普通单矩形。
// 覆盖：用 HitHullContainsPoint 检查五个代表点，HitHullIntersectsSegment 检查穿侧体与超出宽度的线段，
// 并对半径做精确几何断言。
func TestTrimaranHitHullUsesOutriggers(t *testing.T) {
	const (
		length  = 493.0
		lateral = 93.5
		halfGap = 60.0
		outside = 130.0
	)
	ship := &BattleShip{
		Uid:    "trimaran",
		Length: length,
		Width:  54,
		CurPos: objPos.NewR(10, 10),
		HitHulls: []HitHull{
			{Lateral: 0, Width: 54, Front: 0.5, Back: -0.5},
			{Lateral: 0, Width: 255, Front: 0.12, Back: -0.49},
		},
	}

	lateralCells := lateral / constants.MapBlockSize
	gapCells := halfGap / constants.MapBlockSize
	outsideCells := outside / constants.MapBlockSize
	if !ship.HitHullContainsPoint(10, 10) {
		t.Fatal("centre hull should be hit at ship centre")
	}
	if !ship.HitHullContainsPoint(10+lateralCells, 10) {
		t.Fatal("right outrigger should be hit at its centreline")
	}
	if !ship.HitHullContainsPoint(10-lateralCells, 10) {
		t.Fatal("left outrigger should be hit at its centreline")
	}
	if !ship.HitHullContainsPoint(10+gapCells, 10) {
		t.Fatal("mid gap between centre hull and outrigger should be covered by the wide hull")
	}
	if ship.HitHullContainsPoint(10+outsideCells, 10) {
		t.Fatal("point beyond the 255 m beam should not be hit")
	}

	if !ship.HitHullIntersectsSegment(10+lateralCells, 8, 10+lateralCells, 11) {
		t.Fatal("segment crossing the right outrigger should intersect")
	}
	if ship.HitHullIntersectsSegment(10+outsideCells, 8, 10+outsideCells, 11) {
		t.Fatal("segment outside the 255 m beam should not intersect")
	}

	// 最远角点由整宽矩形的半宽（255/2 m）与舰艏/舰艉（0.5 舰长）共同决定。
	wantRadius := math.Hypot(255.0/2, length/2) / constants.MapBlockSize
	if got := ship.HitHullRadius(); math.Abs(got-wantRadius) > 1e-9 {
		t.Fatalf("trimaran hit radius = %.6f, want %.6f", got, wantRadius)
	}
	singleRadius := math.Hypot(length/2, 54.0/2) / constants.MapBlockSize
	if ship.HitHullRadius() <= singleRadius {
		t.Fatalf("trimaran radius %.6f should exceed single-rect radius %.6f",
			ship.HitHullRadius(), singleRadius)
	}
}
