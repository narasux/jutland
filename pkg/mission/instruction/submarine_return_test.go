package instruction

import (
	"testing"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestPlaneReturnHoldsWhileSubmergedBase 验证潜艇下潜时返航机在艇位附近盘旋等待。
// 场景：晴岚投完鱼雷返航，伊-400 在它回家途中下潜（DiveStateSubmerged），
// 艇侧水面不能降落；若直接开始待场/进近，飞机会停在一艘完全不露头的艇旁。
// 预期：40 拍内飞行阶段始终是巡航、飞机仍在 Arena.Planes、CurCount 保持 0，
// 与潜艇的距离比返航起点更近，剩余航程有消耗；潜艇改回水面后的下一拍照常进入
// LandingStaging。
// 覆盖：newLandingTestState 造一艘临时潜艇母舰，把返航机放在艇位 12 格外，
// 逐拍执行 PlaneReturn 断言阶段/距离/航程，再切换 DiveStateSurface 断言阶段推进。
func TestPlaneReturnHoldsWhileSubmergedBase(t *testing.T) {
	ms, ship, planes := newLandingTestState(t, "test-submerged-return", 1)
	plane := planes[0]
	ship.Type = objUnit.ShipTypeSubmarine
	ship.Length = 122
	ship.Width = 12
	ship.Submarine.DiveState = objUnit.DiveStateSubmerged
	plane.CurPos = objPos.NewR(50, 62)

	returnInstr := NewPlaneReturn(plane.Uid)
	startDistance := plane.CurPos.Distance(ship.CurPos)
	startRange := plane.RemainRange

	for frame := 0; frame < 40; frame++ {
		execPlaneReturn(t, returnInstr, ms)
		if plane.Flight.Phase != objUnit.PlaneFlightPhaseCruising {
			t.Fatalf("frame %d: phase = %s, want %s while submarine submerged",
				frame, plane.Flight.Phase, objUnit.PlaneFlightPhaseCruising)
		}
		if returnInstr.Executed() {
			t.Fatalf("frame %d: return finished while submarine submerged", frame)
		}
	}

	if _, ok := ms.Arena.Planes[plane.Uid]; !ok {
		t.Fatalf("holding plane left the arena")
	}
	if got := ship.Aircraft.Groups[0].CurCount; got != 0 {
		t.Fatalf("stock = %d, want 0 before recovery", got)
	}
	if distance := plane.CurPos.Distance(ship.CurPos); distance >= startDistance {
		t.Fatalf("holding plane distance = %.2f, want < start %.2f", distance, startDistance)
	}
	if plane.RemainRange >= startRange {
		t.Fatalf("holding plane range = %.2f, want < start %.2f", plane.RemainRange, startRange)
	}

	// 已经开始最后进近时艇又下潜：同样退回盘旋，不把飞机丢进无法降落的水面。
	plane.Flight.Phase = objUnit.PlaneFlightPhaseLandingApproach
	execPlaneReturn(t, returnInstr, ms)
	if plane.Flight.Phase != objUnit.PlaneFlightPhaseCruising {
		t.Fatalf("phase = %s, want %s after aborting final approach",
			plane.Flight.Phase, objUnit.PlaneFlightPhaseCruising)
	}

	ship.Submarine.DiveState = objUnit.DiveStateSurface
	execPlaneReturn(t, returnInstr, ms)
	if plane.Flight.Phase != objUnit.PlaneFlightPhaseLandingStaging {
		t.Fatalf("phase = %s, want %s after surfacing",
			plane.Flight.Phase, objUnit.PlaneFlightPhaseLandingStaging)
	}
}

// TestPlaneReturnHoldsAtZeroFuelUntilSubmergedBaseSurfaces 验证返航机燃油耗尽后仍不会坠海，基地恢复可操作后照常回收。
// 场景：潜艇母舰下潜、艇侧水面不可用，返航机的 RemainRange 被压到 0；这是旧实现中会直接弃机的边界。
// 预期：连续执行返航后飞机仍在 Arena、CurHP>0、指令未完成、库存仍为 0，且仍会消耗航程盘旋等待；
// 潜艇改回水面后下一拍进入 LandingStaging；失败意味着燃油耗尽重新成为坠毁条件，或等待中的飞机会凭空入库。
// 覆盖：PlaneReturn 的不可操作基地分支在零燃油输入下的 HoldNearBase 路径，以及浮航后的进近切换。
func TestPlaneReturnHoldsAtZeroFuelUntilSubmergedBaseSurfaces(t *testing.T) {
	ms, ship, planes := newLandingTestState(t, "test-submerged-zero-fuel", 1)
	plane := planes[0]
	ship.Type = objUnit.ShipTypeSubmarine
	ship.Submarine.DiveState = objUnit.DiveStateSubmerged
	plane.CurPos = objPos.NewR(50, 62)
	plane.RemainRange = 0

	returnInstr := NewPlaneReturn(plane.Uid)
	startDistance := plane.CurPos.Distance(ship.CurPos)
	for frame := 0; frame < 40; frame++ {
		execPlaneReturn(t, returnInstr, ms)
		if plane.CurHP <= 0 {
			t.Fatalf("frame %d: plane HP = %.1f, want > 0 at zero fuel", frame, plane.CurHP)
		}
		if returnInstr.Executed() {
			t.Fatalf("frame %d: zero-fuel plane finished return while base is submerged", frame)
		}
		if plane.Flight.Phase != objUnit.PlaneFlightPhaseCruising {
			t.Fatalf("frame %d: phase = %s, want %s while waiting", frame,
				plane.Flight.Phase, objUnit.PlaneFlightPhaseCruising)
		}
	}
	if _, ok := ms.Arena.Planes[plane.Uid]; !ok {
		t.Fatal("zero-fuel holding plane left the arena")
	}
	if got := ship.Aircraft.Groups[0].CurCount; got != 0 {
		t.Fatalf("stock = %d, want 0 before recovery", got)
	}
	if plane.RemainRange > 0 {
		t.Fatalf("holding plane range = %.2f, want <= 0", plane.RemainRange)
	}
	if distance := plane.CurPos.Distance(ship.CurPos); distance >= startDistance {
		t.Fatalf("holding plane distance = %.2f, want < start %.2f", distance, startDistance)
	}

	ship.Submarine.DiveState = objUnit.DiveStateSurface
	execPlaneReturn(t, returnInstr, ms)
	if plane.Flight.Phase != objUnit.PlaneFlightPhaseLandingStaging {
		t.Fatalf("phase = %s, want %s after surfacing",
			plane.Flight.Phase, objUnit.PlaneFlightPhaseLandingStaging)
	}
	if plane.CurHP <= 0 {
		t.Fatalf("plane HP = %.1f after base surfaced, want > 0", plane.CurHP)
	}
}

// TestPlaneReturnRecoversOnSurfacedSubmarine 验证浮航潜艇能完整走完着水回收。
// 场景：伊-400 一直浮在水面，晴岚投完鱼雷返航，使用水上飞机母舰的舷侧着水甲板；
// 若小尺寸艇体的进近圆弧或着水点算不出来，飞机会一直卡在待场/进近，永远回不了库。
// 预期：2500 拍内指令执行完成，飞机从 Arena.Planes 移除、库存 +1，且全程
// 经过 LandingDeck 阶段（不是在待场或进近阶段凭空消失）。
// 覆盖：ResolveDeck 绑定 sea 着陆配置后逐拍执行 PlaneReturn，断言 Executed、
// CurCount、实体移除与是否到过着水段。
func TestPlaneReturnRecoversOnSurfacedSubmarine(t *testing.T) {
	ms, ship, planes := newLandingTestState(t, "test-submarine-recover", 1)
	ship.Type = objUnit.ShipTypeSubmarine
	ship.Length = 122
	ship.Width = 12
	ship.Submarine.DiveState = objUnit.DiveStateSurface
	ship.Aircraft.ResolveDeck(&objUnit.CarrierDeck{
		Name: "submarine-sea",
		Landing: objUnit.LandingConfig{
			Mode:           objUnit.LandingModeSea,
			Forward:        0.5,
			Lateral:        1.1,
			ApproachLength: 3,
		},
	})

	plane := planes[0]
	plane.CurPos = objPos.NewR(53, 50)
	returnInstr := NewPlaneReturn(plane.Uid)

	reachedDeck := false
	for frame := 0; frame < 2500 && !returnInstr.Executed(); frame++ {
		execPlaneReturn(t, returnInstr, ms)
		if plane.Flight.Phase == objUnit.PlaneFlightPhaseLandingDeck {
			reachedDeck = true
		}
	}
	if !returnInstr.Executed() {
		t.Fatalf("return not finished in 2500 frames, phase = %s", plane.Flight.Phase)
	}
	if !reachedDeck {
		t.Fatalf("plane recovered without reaching the water landing run")
	}
	if got := ship.Aircraft.Groups[0].CurCount; got != 1 {
		t.Fatalf("recovered stock = %d, want 1", got)
	}
	if _, ok := ms.Arena.Planes[plane.Uid]; ok {
		t.Fatalf("plane still in arena after recovery")
	}
}
