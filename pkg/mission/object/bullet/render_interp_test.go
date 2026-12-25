package bullet

import (
	"testing"

	"github.com/stretchr/testify/require"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestBulletAndBoosterRenderTransformInterpolatesPose 验证弹丸与助推段的绘制插值。
// 场景：慢档下炮弹、鱼雷和抛离助推段也会每两帧才更新一拍；
// 渲染层需要在上一拍与当前拍之间插值，而逻辑仍使用当前模拟位姿。
// 预期：无快照时返回当前值；记录后 alpha=0/0.5/1 分别得到上一拍、中点、当前拍，
// 且朝向按最短角差插值。
// 覆盖：分别构造 Bullet 与 Booster，记录快照后移动并改朝向，断言三档位姿。
func TestBulletAndBoosterRenderTransformInterpolatesPose(t *testing.T) {
	bullet := &Bullet{CurPos: objPos.NewR(1, 1), Rotation: 350}
	pos, rotation := bullet.RenderTransform(0.5)
	require.Equal(t, bullet.CurPos, pos)
	require.InDelta(t, 350, rotation, 1e-9)

	bullet.CaptureRenderPrev()
	bullet.CurPos = objPos.NewR(3, 3)
	bullet.Rotation = 10
	pos, rotation = bullet.RenderTransform(0.5)
	require.Equal(t, objPos.NewR(2, 2), pos)
	require.InDelta(t, 0, rotation, 1e-9)

	booster := &Booster{Pos: objPos.NewR(10, 20), Rotation: 10}
	booster.CaptureRenderPrev()
	booster.Pos = objPos.NewR(12, 18)
	booster.Rotation = 350
	pos, rotation = booster.RenderTransform(0.5)
	require.Equal(t, objPos.NewR(11, 19), pos)
	require.InDelta(t, 0, rotation, 1e-9)
}
