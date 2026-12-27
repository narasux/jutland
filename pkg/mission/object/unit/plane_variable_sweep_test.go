package unit

import "testing"

// TestPlaneUsesSweptWingsAtHighSpeed 验证可变后掠翼按空速比例切换高速构型。
// 场景：阈值为 0.75、最大速度为 100 时，速度取 74、75、100 三个边界；另取未配置阈值的高速飞机和最大速度为零的飞机。
// 预期：74 与未配置/最大速度为零时返回 false（展开构型），75 与 100 时返回 true（后掠构型）；失败意味着低速无法展开或高速无法收起。
// 覆盖：表驱动五个输入，分别断言阈值下沿、阈值边界、全速、关闭功能及除零保护分支。
func TestPlaneUsesSweptWingsAtHighSpeed(t *testing.T) {
	cases := []struct {
		name          string
		maxSpeed      float64
		curSpeed      float64
		sweepRatio    float64
		wantSweptWing bool
	}{
		{name: "below-threshold-extended", maxSpeed: 100, curSpeed: 74, sweepRatio: 0.75},
		{name: "at-threshold-swept", maxSpeed: 100, curSpeed: 75, sweepRatio: 0.75, wantSweptWing: true},
		{name: "full-speed-swept", maxSpeed: 100, curSpeed: 100, sweepRatio: 0.75, wantSweptWing: true},
		{name: "feature-disabled", maxSpeed: 100, curSpeed: 100},
		{name: "zero-max-speed", maxSpeed: 0, curSpeed: 100, sweepRatio: 0.75},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plane := &Plane{
				MaxSpeed:      tc.maxSpeed,
				CurSpeed:      tc.curSpeed,
				VariableSweep: PlaneVariableSweep{SweptAboveSpeedRatio: tc.sweepRatio},
			}
			if got := plane.UsesSweptWings(); got != tc.wantSweptWing {
				t.Fatalf("UsesSweptWings() = %v, want %v", got, tc.wantSweptWing)
			}
		})
	}
}
