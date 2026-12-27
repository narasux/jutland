package unit

import (
	"math"
	"testing"
)

// TestPlaneUpdateVisualBank 验证飞机滚转视觉状态由每拍实际角速度驱动并平滑起落。
// 场景：RotateSpeed=7 的巡航战斗机先连续满舵右转、改平、再连续满舵左转，另测半坡度转速、
// RotateSpeed=1.5 的慢速轰炸机满舵、航向跳变、未记录上一拍位姿、RotateSpeed 非正与贴地滑跑；
// 这些是机动、改平、归位、不同机种和起降时视觉层的全部输入形态。
// 预期：战斗机满舵逐拍逼近 +1 或 -1 且改平按释放系数衰减；每拍转 3° 稳定在 0.5；
// 轰炸机满舵只到 0.25，视觉坡度与实际角速度相称；跳变、无上一拍位姿、RotateSpeed=0 或滑跑时
// 目标为 0，不会误压坡度。
// 覆盖：手工按拍推进 CurRotation、UpdateVisualBank 与 CaptureRenderPrev 序列，
// 断言进入、保持、改平、反向、中速、慢速机种、跳变及地面保护各分支的数值与符号。
func TestPlaneUpdateVisualBank(t *testing.T) {
	const rotateSpeed = 7.0
	newCruising := func() *Plane {
		p := &Plane{RotateSpeed: rotateSpeed}
		p.CaptureRenderPrev()
		return p
	}
	// step 把航向推进 delta 度后刷新一次滚转状态并记录本拍位姿，模拟一个模拟拍的收尾。
	step := func(p *Plane, delta float64) float64 {
		p.CurRotation = normalizeAngle(p.CurRotation + delta)
		p.UpdateVisualBank()
		p.CaptureRenderPrev()
		return p.visualBank
	}

	p := newCruising()
	if got := step(p, rotateSpeed); math.Abs(got-planeBankAttackRate) > 1e-9 {
		t.Fatalf("满舵第一拍 bank = %v, want %v", got, planeBankAttackRate)
	}
	for i := 0; i < 30; i++ {
		step(p, rotateSpeed)
	}
	if math.Abs(p.VisualBank()-1) > 1e-3 {
		t.Fatalf("持续满舵右转 bank = %v, want 趋近 1", p.VisualBank())
	}
	before := p.visualBank
	got := step(p, 0)
	wantLevel := before * (1 - planeBankReleaseRate)
	if math.Abs(got-wantLevel) > 1e-9 || got >= before {
		t.Fatalf("改平第一拍 bank = %v, want %v", got, wantLevel)
	}
	for i := 0; i < 40; i++ {
		step(p, -rotateSpeed)
	}
	if p.VisualBank() > -0.999 {
		t.Fatalf("持续满舵左转 bank = %v, want 趋近 -1", p.VisualBank())
	}

	q := newCruising()
	for i := 0; i < 60; i++ {
		step(q, planeBankFullTurnRate/2)
	}
	if math.Abs(q.VisualBank()-0.5) > 1e-3 {
		t.Fatalf("每拍转 %.1f° 时 bank = %v, want 0.5", planeBankFullTurnRate/2, q.VisualBank())
	}

	bomber := &Plane{RotateSpeed: 1.5}
	bomber.CaptureRenderPrev()
	for i := 0; i < 120; i++ {
		step(bomber, 1.5)
	}
	if math.Abs(bomber.VisualBank()-0.25) > 1e-3 {
		t.Fatalf("慢速轰炸机满舵 bank = %v, want 0.25", bomber.VisualBank())
	}

	jump := newCruising()
	if got := step(jump, 90); math.Abs(got) > 1e-12 {
		t.Fatalf("航向跳变后 bank = %v, want 0", got)
	}

	noPrev := &Plane{RotateSpeed: rotateSpeed, visualBank: 0.8}
	noPrev.UpdateVisualBank()
	if noPrev.VisualBank() >= 0.8 {
		t.Fatalf("无上一拍位姿时 bank 未衰减：%v", noPrev.VisualBank())
	}
	zeroRot := newCruising()
	zeroRot.RotateSpeed = 0
	if got := step(zeroRot, rotateSpeed); got != 0 {
		t.Fatalf("RotateSpeed=0 时 bank = %v, want 0", got)
	}
	ground := newCruising()
	ground.Flight.Phase = PlaneFlightPhaseTakingOff
	ground.Takeoff.runLength = 1
	ground.Takeoff.distance = 0.5
	if got := step(ground, rotateSpeed); got != 0 {
		t.Fatalf("滑跑阶段 bank = %v, want 0", got)
	}
}
