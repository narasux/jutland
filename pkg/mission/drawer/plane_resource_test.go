package drawer

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/state"
)

// TestPlaneResourceSelectsSweptSprite 验证绘制选图会按构型切换 F-24 贴图并保留普通机型回退。
// 场景：以默认缩放读取 F-24 的展开与后掠两种资源，并以同一缩放读取没有后掠贴图的 F8F-2。
// 预期：F-24 两张贴图高度相同且展开翼展更宽；F8F-2 在 swept=true 时仍返回与展开构型相同的素材。
// 覆盖：对比 planeResource 返回图像的 Bounds 宽高，覆盖可变后掠分支与无备选贴图的回退分支。
func TestPlaneResourceSelectsSweptSprite(t *testing.T) {
	zoom := state.DefaultZoom()
	extended, _ := planeResource("F-24", zoom, false)
	swept, _ := planeResource("F-24", zoom, true)
	if extended == nil || swept == nil {
		t.Fatal("F-24 的展开或后掠贴图未加载")
	}
	if extended.Bounds().Dy() != swept.Bounds().Dy() {
		t.Fatalf(
			"构型贴图高度不一致: extended=%d swept=%d",
			extended.Bounds().Dy(), swept.Bounds().Dy(),
		)
	}
	if extended.Bounds().Dx() <= swept.Bounds().Dx() {
		t.Fatalf(
			"展开翼展 %d 应大于后掠翼展 %d",
			extended.Bounds().Dx(), swept.Bounds().Dx(),
		)
	}

	f8fExtended, _ := planeResource("F8F-2", zoom, false)
	f8fSwept, _ := planeResource("F8F-2", zoom, true)
	if f8fExtended == nil || f8fSwept == nil {
		t.Fatal("F8F-2 的贴图未加载")
	}
	if f8fExtended.Bounds() != f8fSwept.Bounds() {
		t.Fatalf(
			"无后掠贴图的 F8F-2 不应改变素材: extended=%v swept=%v",
			f8fExtended.Bounds(), f8fSwept.Bounds(),
		)
	}
}
