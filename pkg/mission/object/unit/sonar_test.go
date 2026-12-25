package unit

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestSonarReferenceRangeAndDetectionRange 验证门限 dB 到基准距离及目标噪声探测距离的换算。
// 场景：60 dB 门限舰对 60 dB 基准目标在 7 格发现；显式 57.82 dB 门限舰等效旧 9 格；无门限与沉没舰无探测能力。
// 预期：基准距离 7/约 9 格；目标噪声 +6 dB 时探测距离约翻倍、-6 dB 约减半；沉没或无门限返回 0。
// 覆盖：ResolveSonarConfig 后断言 SonarReferenceRange，并用 50/54/60/66 dB 调用 SonarDetectRange 验证倍率。
func TestSonarReferenceRangeAndDetectionRange(t *testing.T) {
	baseline := &BattleShip{
		Uid: "dd", CurHP: 100, SonarThreshold: 60,
	}
	require.NoError(t, baseline.ResolveSonarConfig())
	require.InDelta(t, 7, baseline.SonarReferenceRange(), 1e-9)
	require.InDelta(t, 7, baseline.SonarDetectRange(60), 1e-9)
	require.InDelta(t, 14, baseline.SonarDetectRange(66), 0.05, "噪声 +6 dB 应使距离约翻倍")
	require.InDelta(t, 3.5, baseline.SonarDetectRange(54), 0.05, "噪声 -6 dB 应使距离约减半")
	require.InDelta(t, 7*math.Pow(10, -0.5), baseline.SonarDetectRange(50), 1e-9)

	overridden := &BattleShip{
		Uid: "cgn", CurHP: 100, SonarThreshold: 57.82,
	}
	require.NoError(t, overridden.ResolveSonarConfig())
	require.InDelta(t, 9, overridden.SonarReferenceRange(), 0.02)

	noSonar := &BattleShip{Uid: "cargo", CurHP: 100, SonarThreshold: 0}
	require.NoError(t, noSonar.ResolveSonarConfig())
	require.Zero(t, noSonar.SonarReferenceRange())
	require.Zero(t, noSonar.SonarDetectRange(60))

	dead := &BattleShip{Uid: "dead", CurHP: 0, SonarThreshold: 60}
	require.NoError(t, dead.ResolveSonarConfig())
	require.Zero(t, dead.SonarReferenceRange())
	require.Zero(t, dead.SonarDetectRange(60))
}

// TestSubmarineNoiseDBSpeedCurve 验证潜艇噪声随当前航速实时变化且不受全局速度档影响。
// 场景：noiseDB=60 的潜艇分别以 6/12/3/0 节航行，config.G.SpeedMultiplier=2 模拟快档。
// 预期：6 节=60 dB、12 节=66 dB、3 节=54 dB；停船按 1 节下限得到 60+6·log2(1/6)；
// 速度档只改变每帧推进拍数，不应改变读数。
// 覆盖：表驱动四个航速，设置基准 CurSpeed 后断言 SubmarineNoiseDB；并验证缺失噪声配置报错。
func TestSubmarineNoiseDBSpeedCurve(t *testing.T) {
	previous := config.G
	t.Cleanup(func() { config.G = previous })
	config.G = &config.GameSettings{SpeedMultiplier: 2}

	ship := &BattleShip{
		Uid: "sub", Type: ShipTypeSubmarine, CurHP: 100,
		Submarine: SubmarineState{NoiseDB: 60, DiveState: DiveStateSubmerged},
	}
	cases := []struct {
		name  string
		knots float64
		want  float64
	}{
		{name: "reference 6 knots", knots: 6, want: 60},
		{name: "double speed", knots: 12, want: 66},
		{name: "half speed", knots: 3, want: 54},
		{name: "stopped floor", knots: 0, want: 60 + 6*math.Log2(1.0/6.0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ship.CurSpeed = tc.knots / ShipSpeedScale
			require.InDelta(t, tc.want, ship.SubmarineNoiseDB(), 1e-9)
		})
	}

	missing := &BattleShip{Name: "missing_noise", Type: ShipTypeSubmarine, CurHP: 100}
	require.Error(t, missing.ResolveSonarConfig())
}

// TestSubmarineDetectionMemory 验证潜艇被声呐点亮后的记忆：到期失效、重复探测刷新位置/时间、可清除。
// 场景：反潜舰探测到潜艇后，即使下一拍失去接触，也应记住最后位置一段时间；到期后不能再看见。
// 预期：MarkDetected 后 UntilTick 前可见；到期不可见；再次探测刷新 LastPos/UntilTick；
// ClearDetection 全部清除。
// 覆盖：对同一艘潜艇依次调用 MarkDetected/DetectedByAny/Detection/ClearDetection 并断言。
func TestSubmarineDetectionMemory(t *testing.T) {
	sub := &BattleShip{Type: ShipTypeSubmarine, CurHP: 100}
	pos := objPos.NewR(3.5, 4.5)

	require.False(t, sub.DetectedByAny(100))
	sub.MarkDetected("CA", 150, pos)
	require.True(t, sub.DetectedByAny(100))
	require.False(t, sub.DetectedByAny(150), "到期后不再算被点亮")

	detection, ok := sub.Detection("CA")
	require.True(t, ok)
	require.Equal(t, pos, detection.LastPos)

	// 同一玩家再次探测只刷新位置与到期时间
	sub.MarkDetected("CA", 200, objPos.NewR(5.5, 6.5))
	detection, _ = sub.Detection("CA")
	require.Equal(t, objPos.NewR(5.5, 6.5), detection.LastPos)
	require.EqualValues(t, 200, detection.UntilTick)

	sub.ClearDetection()
	require.False(t, sub.DetectedByAny(100))
}

// TestSubmergedShipEmitsNoWake 验证水下潜艇不生成尾流。
// 场景：潜艇下潜后仍在移动；若继续画尾流会暴露位置，破坏潜艇隐蔽性。
// 预期：GenTrails 返回 nil。
// 覆盖：构造水下、有速度的潜艇，直接调用 GenTrails。
func TestSubmergedShipEmitsNoWake(t *testing.T) {
	sub := &BattleShip{
		Type: ShipTypeSubmarine, CurHP: 100, CurSpeed: 0.03, MaxSpeed: 0.03,
		Submarine: SubmarineState{DiveState: DiveStateSubmerged},
	}
	require.Nil(t, sub.GenTrails(), "水下不画尾流，避免泄露位置")
}
