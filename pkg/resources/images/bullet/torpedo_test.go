package bullet

import (
	"math"
	"testing"
)

// TestSmallTorpedoSpriteKeepsMinimumWidth 验证 324mm 鱼雷贴图加载后仍保持最小可见宽度。
// 场景：324.png 原图只有 9x51，旧的 1/5 缓存尺寸会把它缩成 1x10；324mm Mk44 与
// ASROC 末端鱼雷共用这张贴图，尾迹宽度/生命又由贴图宽度推导，1px 宽会让鱼雷本体和尾迹一起消失。
// 预期：GetTorpedo(324) 宽度 >= 3，高度/宽度比与原图 51/9 一致（±0.05），说明是等比放大；
// 失败意味着 324mm 鱼雷又缩成默认缩放下看不见的宽度，或者被非等比拉伸。
// 覆盖：资源预加载后的 324mm 图尺寸、宽高比与 NotFount 判定。
func TestSmallTorpedoSpriteKeepsMinimumWidth(t *testing.T) {
	img := GetTorpedo(324)
	if img == NotFount {
		t.Fatal("324mm torpedo sprite is missing")
	}
	bounds := img.Bounds()
	if bounds.Dx() < 3 {
		t.Fatalf("324mm torpedo sprite width = %d, want >= 3", bounds.Dx())
	}
	got := float64(bounds.Dy()) / float64(bounds.Dx())
	want := 51.0 / 9.0
	if math.Abs(got-want) > 0.05 {
		t.Fatalf("324mm torpedo aspect = %.3f, want %.3f", got, want)
	}
}
