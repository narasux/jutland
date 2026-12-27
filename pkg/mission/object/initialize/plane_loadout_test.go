package initialize

import (
	"testing"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/stretchr/testify/require"
)

// TestApplyPlaneLoadoutPerformanceOverridesFields 验证挂载性能覆盖项会按字段改写机体基准。
// 场景：同一机体的挂载可分别写 maxSpeed、range、acceleration、rotateSpeed 与 flakVulnerability 覆盖值。
// 预期：五项目标字段都使用覆盖值，未填写的字段保持机体基准，避免只有武器换装而飞行性能不变。
// 覆盖：构造一台填满基准值的 Plane 与一份五项均有值的 PlaneLoadoutPerformance，调用 applyPlaneLoadoutPerformance 后逐项断言。
func TestApplyPlaneLoadoutPerformanceOverridesFields(t *testing.T) {
	plane := objUnit.Plane{
		MaxSpeed: 2000, Range: 3000, Acceleration: 60,
		RotateSpeed: 16, FlakVulnerability: 0.98,
	}
	maxSpeed, planeRange := 1700.0, 2400.0
	acceleration, rotateSpeed, flakVulnerability := 48.0, 12.0, 1.05
	applyPlaneLoadoutPerformance(&plane, objUnit.PlaneLoadout{Performance: objUnit.PlaneLoadoutPerformance{
		MaxSpeed: &maxSpeed, Range: &planeRange, Acceleration: &acceleration,
		RotateSpeed: &rotateSpeed, FlakVulnerability: &flakVulnerability,
	}})
	require.Equal(t, 1700.0, plane.MaxSpeed)
	require.Equal(t, 2400.0, plane.Range)
	require.Equal(t, 48.0, plane.Acceleration)
	require.Equal(t, 12.0, plane.RotateSpeed)
	require.Equal(t, 1.05, plane.FlakVulnerability)
}
