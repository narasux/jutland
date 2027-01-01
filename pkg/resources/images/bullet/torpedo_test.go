package bullet

import (
	"math"
	"testing"
)

// TestSmallTorpedoSpriteKeepsMinimumWidth 验证 324mm 鱼雷贴图加载后仍保持最小可见宽度。
// 场景：324.png 原图只有 9x51，旧的 1/5 缓存尺寸会把它缩成 1x10；324mm Mk44 与
// ASROC 末端鱼雷共用这张贴图，尾迹宽度/生命又由贴图宽度推导，1px 宽会让鱼雷本体和尾迹一起消失。
// 预期：未命中型号贴图时 GetTorpedo 回退到 324，宽度 >= 3，高度/宽度比与原图 51/9 一致（±0.05），说明是等比放大；
// 失败意味着 324mm 鱼雷又缩成默认缩放下看不见的宽度，或者被非等比拉伸。
// 覆盖：空型号回退分支、资源预加载后的 324mm 图尺寸、宽高比与 NotFount 判定。
func TestSmallTorpedoSpriteKeepsMinimumWidth(t *testing.T) {
	img := GetTorpedo("", 324)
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

// TestTorpedoSpritePrefersModelNameAndFallsBackToCaliber 验证具名鱼雷贴图优先，缺图时按口径回退。
// 场景：资源目录同时预加载 Mk48.png 与 533.png，两型鱼雷使用不同画布和不同轮廓；
// 查询时会传入完整弹药名或缺失型号。
// 预期：Mk48 完整弹药名命中独立贴图，与 533 口径回退图不是同一对象；缺失型号回退 533；
// 未知口径返回 NotFount。失败意味着具名鱼雷仍被口径图替代或回退链失效。
// 覆盖：完整名 path.Base 分支、空/缺失型号回退分支、未知口径兜底分支，逐项比较图像指针。
func TestTorpedoSpritePrefersModelNameAndFallsBackToCaliber(t *testing.T) {
	fallback := GetTorpedo("", 533)
	if fallback == NotFount {
		t.Fatal("533mm fallback torpedo sprite is missing")
	}
	named := GetTorpedo("US/TB/533/1972/Mk48", 533)
	if named == NotFount {
		t.Fatal("Mk48 named torpedo sprite is missing")
	}
	if named == fallback {
		t.Fatal("named Mk48 sprite fell back to the generic 533mm sprite")
	}
	if got := GetTorpedo("US/TB/533/2000/MissingModel", 533); got != fallback {
		t.Fatal("missing torpedo model did not fall back to the caliber sprite")
	}
	if got := GetTorpedo("US/TB/999/2000/MissingModel", 999); got != NotFount {
		t.Fatal("unknown torpedo caliber did not return NotFount")
	}
}

// TestNewTorpedoesUseDedicatedSprites 验证新增具名鱼雷都有独立贴图，不靠口径图顶替。
// 场景：资源加载完成后，逐型查询 Mk 44/46/50/54/48、53-65K 与 65-76 的完整弹药名；
// 其中 Mk 44 与 53-65K 分别回退到 324mm / 533mm 口径图，65-76 没有任何 650mm 回退图。
// 预期：七型全部命中 NotFount 以外的贴图；Mk 44、53-65K 贴图分别不同于 324、533 口径图。
// 覆盖：表驱动七型具名查询，并对比拥有口径回退的两型，防止型号名拼写或资源文件缺失。
func TestNewTorpedoesUseDedicatedSprites(t *testing.T) {
	namedNames := []struct {
		name     string
		diameter int
	}{
		{"US/TB/324/1957/Mk44", 324},
		{"US/TB/324/1963/Mk46", 324},
		{"US/TB/324/1991/Mk50", 324},
		{"US/TB/324/2004/Mk54", 324},
		{"US/TB/533/1972/Mk48", 533},
		{"SU/TB/533/1969/53-65K", 533},
		{"SU/TB/650/1976/65-76", 650},
	}
	for _, tc := range namedNames {
		img := GetTorpedo(tc.name, tc.diameter)
		if img == NotFount {
			t.Fatalf("named torpedo %q has no dedicated sprite", tc.name)
		}
		if fallback := GetTorpedo("", tc.diameter); fallback != NotFount && img == fallback {
			t.Fatalf("named torpedo %q fell back to its %dmm caliber sprite", tc.name, tc.diameter)
		}
	}
}
