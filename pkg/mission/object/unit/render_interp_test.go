package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestShipAndPlaneRenderTransformInterpolatesPose 验证舰船与飞机的绘制插值按最短角差补间。
// 场景：慢档每两帧推进一拍，绘制层要在上一拍与当前拍之间取中间位姿；
// 舰船和飞机都用 CurPos/CurRotation，方向跨过 350°→10° 时不能绕 340° 反向转。
// 预期：未记录快照时返回当前位姿；记录后 alpha=0 返回上一拍、alpha=0.5 返回中点且朝向为 0°、
// alpha=1 返回当前拍。
// 覆盖：分别构造舰船与飞机，记录快照后修改位置/朝向，断言三个 alpha 的坐标与角度。
func TestShipAndPlaneRenderTransformInterpolatesPose(t *testing.T) {
	t.Run("ship", func(t *testing.T) {
		ship := &BattleShip{CurPos: objPos.NewR(1.5, 2.5), CurRotation: 350}
		pos, rotation := ship.RenderTransform(0.5)
		require.Equal(t, ship.CurPos, pos)
		require.InDelta(t, 350, rotation, 1e-9)

		ship.CaptureRenderPrev()
		ship.CurPos = objPos.NewR(3.5, 4.5)
		ship.CurRotation = 10

		pos, rotation = ship.RenderTransform(0)
		require.Equal(t, objPos.NewR(1.5, 2.5), pos)
		require.InDelta(t, 350, rotation, 1e-9)

		pos, rotation = ship.RenderTransform(0.5)
		require.Equal(t, objPos.NewR(2.5, 3.5), pos)
		require.InDelta(t, 0, rotation, 1e-9)

		pos, rotation = ship.RenderTransform(1)
		require.Equal(t, ship.CurPos, pos)
		require.InDelta(t, 10, rotation, 1e-9)
	})

	t.Run("plane", func(t *testing.T) {
		plane := &Plane{CurPos: objPos.NewR(10, 20), CurRotation: 10}
		plane.CaptureRenderPrev()
		plane.CurPos = objPos.NewR(12, 18)
		plane.CurRotation = 350

		pos, rotation := plane.RenderTransform(0.5)
		require.Equal(t, objPos.NewR(11, 19), pos)
		require.InDelta(t, 0, rotation, 1e-9)
	})
}
