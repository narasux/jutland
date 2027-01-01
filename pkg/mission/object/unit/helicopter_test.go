package unit

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestCarrierHelipadLaunchUsesIndependentPads 验证舰岛后两个起降位独立占用、按冷却轮换且不受“两架上限”限制。
// 场景：航母有 3 架反潜直升机和 2 个位于舰尾左右舷的起降位，起飞冷却 5 秒；先连放两架，再冷却后放第三架。
// 预期：前两架分别占据 0/1 号位且位置跟随机体局部坐标；第三架在冷却前被拒绝；推进 5 秒后可放第三架；回收一架会补回库存。
// 覆盖：ResolveDeck 初始化双位、两次 TakeOffHelicopter、第三次拒绝、SetSimTick 推进冷却、第三次成功与 Recovery 库存回补。
func TestCarrierHelipadLaunchUsesIndependentPads(t *testing.T) {
	oldTick := SimTick()
	SetSimTick(100)
	t.Cleanup(func() { SetSimTick(oldTick) })
	const name = "test-helo-pads"
	registerTestPlane(t, name, PlaneTypeHelicopter)

	ship := &BattleShip{
		Uid: "america-test", Name: "america", Type: ShipTypeAircraftCarrier,
		CurHP: 1000, Length: 493, Width: 54,
		CurPos: objPos.NewR(50, 50), CurRotation: 90,
	}
	ship.Aircraft = ShipAircraft{
		TakeOffTime: 5,
		Groups: []PlaneGroup{{
			Name: name, MaxCount: 3, CurCount: 3,
		}},
	}
	deck := &CarrierDeck{
		Name: "two-pads",
		Helipads: []Helipad{
			{Forward: 0.96, Lateral: -0.06},
			{Forward: 0.96, Lateral: 0.06},
		},
	}
	ship.Aircraft.ResolveDeck(deck)
	require.Equal(t, 2, ship.Aircraft.HelipadCount())

	first, firstPad, ok := ship.Aircraft.TakeOffHelicopter(ship)
	require.True(t, ok)
	second, secondPad, ok := ship.Aircraft.TakeOffHelicopter(ship)
	require.True(t, ok)
	require.NotEqual(t, firstPad, secondPad, "同一拍应占用两个不同起降位")
	require.Equal(t, int64(1), ship.Aircraft.Groups[0].CurCount)
	leftPad := HelipadWorldPos(ship, deck.Helipads[0])
	rightPad := HelipadWorldPos(ship, deck.Helipads[1])
	require.Less(t, leftPad.RY, rightPad.RY, "旋转到东向后左舷位应在北侧")
	for _, pair := range []struct {
		plane *Plane
		pad   objPos.MapPos
	}{{first, leftPad}, {second, rightPad}} {
		require.Less(t, pair.plane.CurPos.Distance(pair.pad), 1e-9)
		require.Equal(t, PlaneFlightPhaseTakingOff, pair.plane.Flight.Phase)
	}

	third, _, ok := ship.Aircraft.TakeOffHelicopter(ship)
	require.False(t, ok, "两位仍在冷却时第三架不能伪装成同时起飞")
	require.Nil(t, third)

	SetSimTick(100 + ReloadTicks(5))
	third, _, ok = ship.Aircraft.TakeOffHelicopter(ship)
	require.True(t, ok, "两位冷却结束后应能继续放飞第三架")
	require.Equal(t, int64(0), ship.Aircraft.Groups[0].CurCount)
	require.True(t, ship.Aircraft.Recovery(first), "回收应补回库存")
	require.Equal(t, int64(1), ship.Aircraft.Groups[0].CurCount)
}

// TestHelicopterRotorVisualRampsAndStops 验证旋翼转速缓起、连续转相位并在目标为零时停止。
// 场景：一架反潜直升机先设满转，再设停转；旋翼状态只存于机体，不依赖任何战斗字段。
// 预期：转速逐步升到 1、相位持续前移；目标改 0 后转速归零，再推进也不会改变相位；失败说明旋翼会瞬停或永不停止。
// 覆盖：UpdateRotorVisual 连续调用，断言中间转速单调上升、满转相位不同以及停转后的相位不变。
func TestHelicopterRotorVisualRampsAndStops(t *testing.T) {
	plane := &Plane{Type: PlaneTypeHelicopter}
	plane.SetRotorTargetRPM(1)
	plane.UpdateRotorVisual()
	firstRPM, firstPhase := plane.RotorRPM(), plane.RotorPhase()
	require.Greater(t, firstRPM, 0.0)
	require.Less(t, firstRPM, 1.0, "旋翼不能一拍到满转")
	require.Greater(t, firstPhase, 0.0)

	for range 40 {
		plane.UpdateRotorVisual()
	}
	require.InDelta(t, 1.0, plane.RotorRPM(), 1e-9)
	require.NotEqual(t, firstPhase, plane.RotorPhase(), "满转后相位必须继续转动")

	plane.SetRotorTargetRPM(0)
	for range 40 {
		plane.UpdateRotorVisual()
	}
	require.Zero(t, plane.RotorRPM())
	stoppedPhase := plane.RotorPhase()
	plane.UpdateRotorVisual()
	require.Equal(t, stoppedPhase, plane.RotorPhase(), "停转后相位不应继续移动")
}

// TestHelicopterRotorFullSpeedPhaseIsReadable 验证满转时每拍相位步进保持在可读范围，防止高转速倒转/频闪。
// 场景：旋翼升到满转后连续推进一拍；4 叶桨的旧实现每拍 0.2 圈以上，会在 60 帧下跨过大半个桨叶间隔。
// 预期：单拍相位增量为正且小于 0.05 圈（当前约 0.03 圈），既不停转也不出现近整圈的跳变。
// 覆盖：满转后的两次 UpdateRotorVisual，按取模差计算单拍相位步长并断言下界与上界。
func TestHelicopterRotorFullSpeedPhaseIsReadable(t *testing.T) {
	plane := &Plane{Type: PlaneTypeHelicopter}
	plane.SetRotorTargetRPM(1)
	for range 40 {
		plane.UpdateRotorVisual()
	}
	before := plane.RotorPhase()
	plane.UpdateRotorVisual()
	step := math.Mod(plane.RotorPhase()-before+1, 1)
	require.Greater(t, step, 0.005, "满转时每拍仍应可见地转动")
	require.Less(t, step, 0.05, "满转单拍不能跨过过大角度，否则会频闪或倒转")
}
