package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestHeloReturnReserveCoversMovingCarrier 验证返航预留会按母舰相对远离速度增加，而不是只按静止距离计算。
// 场景：SH-60B 位于距美利坚号 34 格处，机体按 270 km/h 折算且返航用 80% 速度；分别让母舰静止、以 34 节全速远离和迎面驶来，燃油容量为 834/4=208.5。
// 预期：母舰静止时 46 格油不返航、45 格返航；全速远离时 80 格油必须返航、85 格才不返航（旧公式阈值约 45.5，会把 80 格油误判为还能留场）；迎面时仍只需静止基准，50 格不返、45 格返。
// 覆盖：heloShouldReturn 的距离基准 1.25、返航速度 0.8、母舰速度方向投影、1.10 闭合安全余量与 3 格保底；全速远离用例直接覆盖旧阈值不足导致返航追不上而坠海的回归。
func TestHeloReturnReserveCoversMovingCarrier(t *testing.T) {
	const distance = 34.0
	newRig := func(knots float64, ahead bool) (*objUnit.Plane, *objUnit.BattleShip) {
		carrier := &objUnit.BattleShip{
			CurPos:      objPos.NewR(50, 50),
			CurRotation: 90,
			CurSpeed:    knots / objUnit.ShipSpeedScale,
		}
		forward := -distance
		if ahead {
			forward = distance
		}
		plane := &objUnit.Plane{
			MaxSpeed: objUnit.PlaneSpeedKMHToInternal(270),
			CurPos:   heloCarrierLocal(carrier, forward, 0),
		}
		return plane, carrier
	}
	manager := &MissionManager{}

	plane, carrier := newRig(0, false)
	plane.RemainRange = 46
	require.False(t, manager.heloShouldReturn(plane, carrier), "静止母舰：46 格油仍高于旧基准阈值")
	plane.RemainRange = 45
	require.True(t, manager.heloShouldReturn(plane, carrier), "静止母舰：45 格油应触发返航")

	plane, carrier = newRig(34, false)
	plane.RemainRange = 80
	require.True(t, manager.heloShouldReturn(plane, carrier),
		"母舰全速远离：旧阈值约 45.5 会放过 80 格油，追不上而耗尽燃油")
	plane.RemainRange = 85
	require.False(t, manager.heloShouldReturn(plane, carrier), "母舰全速远离：85 格油仍在安全余量内")

	plane, carrier = newRig(34, true)
	plane.RemainRange = 50
	require.False(t, manager.heloShouldReturn(plane, carrier), "母舰迎面驶来：不应按远离场景提前返航")
	plane.RemainRange = 45
	require.True(t, manager.heloShouldReturn(plane, carrier), "母舰迎面驶来：45 格油仍应触发基准返航")
}
