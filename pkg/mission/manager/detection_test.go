package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

func newDetectionState(sub, detector *objUnit.BattleShip) *state.MissionState {
	ships := map[string]*objUnit.BattleShip{sub.Uid: sub}
	if detector != nil {
		ships[detector.Uid] = detector
	}
	return &state.MissionState{
		Core:  state.MissionCoreState{SimTick: 100},
		Arena: state.MissionArenaState{Ships: ships},
	}
}

func newSubmergedSub(uid string, noiseDB, speedKnots float64) *objUnit.BattleShip {
	return &objUnit.BattleShip{
		Uid: uid, CurHP: 100, Type: objUnit.ShipTypeSubmarine,
		CurPos:    objPos.NewR(10, 10),
		CurSpeed:  speedKnots / objUnit.ShipSpeedScale,
		Submarine: objUnit.SubmarineState{DiveState: objUnit.DiveStateSubmerged, NoiseDB: noiseDB},
	}
}

// TestSubmarineDetectionByEscortSonar 验证 60 dB 门限驱逐舰对 6 节潜艇的 7 格探测、阵营隔离与 8 秒记忆。
// 场景：SimTick=100，潜艇噪声 60 dB、航速 6 节，在 (10,10)；ComputerAlpha 驱逐舰门限 60 dB，先在 6.9 格、再拉到 10 格。
// 预期：首次探测后仅 ComputerAlpha 可见；拉远后记忆内仍可见，SimTick 超过 untilTick 后重新隐身。
// 覆盖：newDetectionState + 手填门限/噪声，跑 updateSubmarineDetection 后断言 CanSeeShip 两个阵营及记忆到期前后。
func TestSubmarineDetectionByEscortSonar(t *testing.T) {
	sub := newSubmergedSub("sub", 60, 6)
	dd := &objUnit.BattleShip{
		Uid: "dd", CurHP: 100, Type: objUnit.ShipTypeDestroyer,
		BelongPlayer: faction.ComputerAlpha, CurPos: objPos.NewR(16.9, 10),
		SonarThreshold: 60,
	}
	ms := newDetectionState(sub, dd)
	m := &MissionManager{state: ms}

	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "7 格内驱逐舰应点亮潜艇")
	require.False(t, ms.CanSeeShip(faction.HumanAlpha, sub), "另一方不应共享探测")

	// 驱逐舰拉开到 7 格外：记忆期内仍可见，到期后消失
	dd.CurPos = objPos.NewR(20, 10)
	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "8 秒记忆内仍应可见")
	ms.Core.SimTick += objUnit.ReloadTicks(objUnit.SubmarineDetectionMemorySeconds) + 1
	require.False(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "记忆到期应重新隐身")
}

// TestSubmarineDetectionThresholdRange 验证门槛值决定基准探测距离而非固定舰种半径。
// 场景：潜艇噪声 60 dB、6 节在 (10,10)；巡洋舰门限 64.86 dB（等效旧 4 格），先在 6 格、再靠近到 3.9 格。
// 预期：6 格在门限换算距离外不可见；3.9 格进入距离后被 updateSubmarineDetection 点亮。
// 覆盖：newDetectionState 放 sub/ca，两次调用 updateSubmarineDetection 并断言 CanSeeShip 由 false 变 true。
func TestSubmarineDetectionThresholdRange(t *testing.T) {
	sub := newSubmergedSub("sub", 60, 6)
	ca := &objUnit.BattleShip{
		Uid: "ca", CurHP: 100, Type: objUnit.ShipTypeCruiser,
		BelongPlayer: faction.ComputerAlpha, CurPos: objPos.NewR(16, 10),
		SonarThreshold: 64.86,
	}
	ms := newDetectionState(sub, ca)
	m := &MissionManager{state: ms}
	m.updateSubmarineDetection()
	require.False(t, ms.CanSeeShip(faction.ComputerAlpha, sub))

	ca.CurPos = objPos.NewR(13.9, 10)
	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.ComputerAlpha, sub))
}

// TestModernSonarDetectsBeyondLegacyRange 验证门限换算的大距离探测不会被固定 7 格桶半径截断。
// 场景：055 级门限 53.38 dB（等效旧 15 格）的驱逐舰在 14.5 格外；潜艇噪声 60 dB、6 节在 (10,10)。
// 预期：updateSubmarineDetection 查桶半径覆盖 14.5 格并点亮潜艇；失败说明查询半径仍按旧最大 7 格计算。
// 覆盖：newDetectionState 构造 sub/dd，单次探测后断言 ComputerAlpha 可见。
func TestModernSonarDetectsBeyondLegacyRange(t *testing.T) {
	sub := newSubmergedSub("sub", 60, 6)
	dd := &objUnit.BattleShip{
		Uid: "modern_dd", CurHP: 100, Type: objUnit.ShipTypeDestroyer,
		BelongPlayer: faction.ComputerAlpha, CurPos: objPos.NewR(24.5, 10),
		SonarThreshold: 53.38,
	}
	ms := newDetectionState(sub, dd)
	m := &MissionManager{state: ms}
	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "14.5 格应落在 15 格门限的探测范围内")
}

// TestSubmarineDetectionDependsOnSpeed 验证潜艇目标噪声随航速实时变化并影响探测判定。
// 场景：驱逐舰门限 60 dB、距潜艇 5 格；潜艇噪声基准 60 dB，航速从 6 节降到 3 节（噪声 54 dB，探测距离减半到 3.5 格）。
// 预期：6 节时 5 格内被发现；清除记忆后改为 3 节，同样 5 格不再被发现。
// 覆盖：同一艘 sub 只改 CurSpeed，两次 updateSubmarineDetection 前 ClearDetection，断言 CanSeeShip 由 true 变 false。
func TestSubmarineDetectionDependsOnSpeed(t *testing.T) {
	sub := newSubmergedSub("sub", 60, 6)
	dd := &objUnit.BattleShip{
		Uid: "dd", CurHP: 100, Type: objUnit.ShipTypeDestroyer,
		BelongPlayer: faction.ComputerAlpha, CurPos: objPos.NewR(15, 10),
		SonarThreshold: 60,
	}
	ms := newDetectionState(sub, dd)
	m := &MissionManager{state: ms}
	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "6 节时 5 格应能被发现")

	sub.ClearDetection()
	sub.CurSpeed = 3 / objUnit.ShipSpeedScale
	m.updateSubmarineDetection()
	require.False(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "3 节噪声 54 dB 只能探到 3.5 格")
}

// TestSubmarineDetectionByPlaneAndSurfacingClears 验证飞机目视 2 格点亮下潜潜艇，且上浮会清空探测记忆。
// 场景：潜艇在 (10,10) 且无舰船探测者，ComputerAlpha 飞机在 (11.9,10)；随后潜艇改为水面状态。
// 预期：首次探测后飞机方可见潜艇；上浮后再跑探测会清空记忆，DetectedByAny 返回 false。
// 覆盖：手工构造 2 格内的飞机，断言 CanSeeShip(ComputerAlpha) 与 DetectedByAny(SimTick)。
func TestSubmarineDetectionByPlaneAndSurfacingClears(t *testing.T) {
	sub := &objUnit.BattleShip{
		Uid: "sub", CurHP: 100, Type: objUnit.ShipTypeSubmarine,
		Submarine: objUnit.SubmarineState{DiveState: objUnit.DiveStateSubmerged, NoiseDB: 60},
		CurPos:    objPos.NewR(10, 10),
	}
	ms := newDetectionState(sub, nil)
	ms.Arena.Planes = map[string]*objUnit.Plane{
		"p": {
			Uid: "p", CurHP: 10, BelongPlayer: faction.ComputerAlpha,
			CurPos: objPos.NewR(11.9, 10),
		},
	}
	m := &MissionManager{state: ms}
	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.ComputerAlpha, sub), "2 格内飞机目视应点亮")

	// 上浮后清空所有探测记忆
	sub.Submarine.DiveState = objUnit.DiveStateSurface
	m.updateSubmarineDetection()
	require.False(t, sub.DetectedByAny(ms.Core.SimTick))
}
