package texture

import (
	"math"
	"testing"
)

// TestEffectRingAlphaPeaksAtRingRadius 验证冲击波环模板的透明度在 0.80 处达到峰值，向内/向外快速衰减。
// 场景：核爆冲击波环使用 EffectRing 模板，绘制时按半径缩放；若峰值偏移，环会变成实心圆或空环。
// 预期：dist=0 与 1 为 0，0.80 接近 1，0.70 / 0.90 明显小于 0.80。
// 覆盖：表驱动 0、0.70、0.80、0.90、1.0 五个输入，断言边界为 0 且峰值最大。
func TestEffectRingAlphaPeaksAtRingRadius(t *testing.T) {
	if got := EffectRingAlpha(0); got != 0 {
		t.Fatalf("EffectRingAlpha(0) = %v, want 0", got)
	}
	if got := EffectRingAlpha(1); got != 0 {
		t.Fatalf("EffectRingAlpha(1) = %v, want 0", got)
	}
	peak := EffectRingAlpha(0.80)
	if math.Abs(peak-1) > 1e-9 {
		t.Fatalf("EffectRingAlpha(0.80) = %v, want 1", peak)
	}
	for _, dist := range []float64{0.70, 0.90} {
		if got := EffectRingAlpha(dist); got >= peak {
			t.Fatalf("EffectRingAlpha(%v) = %v, want < peak %v", dist, got, peak)
		}
	}
}
