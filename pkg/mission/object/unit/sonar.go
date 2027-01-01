package unit

import (
	"fmt"
	"math"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

const (
	// SonarReferenceDistance 声呐门限配置的参考距离（地图格）。
	SonarReferenceDistance = 7.0
	// SonarReferenceTargetDB 声呐换算使用的基准目标噪声（dB）。
	SonarReferenceTargetDB = 60.0
	// SonarReferenceSpeedKnots 潜艇噪声配置 noiseDB 对应的参考航速（节）。
	SonarReferenceSpeedKnots = 6.0
	// SonarSpeedGainDBPerDoubling 航速每翻一倍，目标噪声增加的分贝数。
	SonarSpeedGainDBPerDoubling = 6.0
	// SonarSpreadDBPerDecade 距离每扩大十倍，声呐门限抬高的分贝数。
	SonarSpreadDBPerDecade = 20.0
	// sonarMinSpeedKnots 停船时的最低计算航速，避免 log2(0)。
	sonarMinSpeedKnots = 1.0
	// PlaneSonarRange 飞机目视探测下潜潜艇的半径（独立的目视通道）。
	PlaneSonarRange = 2.0
	// HelicopterDippingSonarReferenceRange 吊放声呐对 60dB / 6 节基准潜艇的探测半径。
	// 与舰艇声呐共用噪声距离倍率；只有直升机正在悬停吊放时才参与探测。
	// 搜索扇环外弧在 20 格外，8 格半径让外弧探测越过美利坚号约 18 格的 ASROC 实射距离。
	HelicopterDippingSonarReferenceRange = 8.0
	// SubmarineDetectionMemorySeconds 失去探测后仍被点亮的时间
	SubmarineDetectionMemorySeconds = 8.0
)

// ShipDetection 某个玩家最近一次探测到潜艇的记录。
type ShipDetection struct {
	// UntilTick 记忆到期拍；到期前全队仍可看见、可锁定
	UntilTick int64
	// LastPos 最后一次探测到的位置，供 AI 反潜搜索
	LastPos objPos.MapPos
}

// ResolveSonarConfig 校验声呐与潜艇噪声配置，并缓存 60 dB 基准目标的探测距离。
func (s *BattleShip) ResolveSonarConfig() error {
	if s.SonarThreshold != 0 {
		if math.IsNaN(s.SonarThreshold) || math.IsInf(s.SonarThreshold, 0) {
			return fmt.Errorf("ship %q has invalid sonarThreshold %v", s.Name, s.SonarThreshold)
		}
		s.sonarRefRange = SonarReferenceRangeFromThreshold(s.SonarThreshold)
	} else {
		s.sonarRefRange = 0
	}
	if s.Type == ShipTypeSubmarine {
		if s.Submarine.NoiseDB == 0 {
			return fmt.Errorf("ship %q missing submarine.noiseDB", s.Name)
		}
		if math.IsNaN(s.Submarine.NoiseDB) || math.IsInf(s.Submarine.NoiseDB, 0) {
			return fmt.Errorf("ship %q has invalid submarine.noiseDB %v", s.Name, s.Submarine.NoiseDB)
		}
	}
	return nil
}

// SonarReferenceRangeFromThreshold 把参考距离 7 格处的门限 dB 换算为
// 60 dB 基准目标的探测距离；0 表示没有声呐。
func SonarReferenceRangeFromThreshold(thresholdDB float64) float64 {
	if thresholdDB == 0 {
		return 0
	}
	return SonarReferenceDistance * math.Pow(
		10, (SonarReferenceTargetDB-thresholdDB)/SonarSpreadDBPerDecade,
	)
}

// SonarReferenceRange 返回本舰对 60 dB 基准目标的探测距离；0 表示没有声呐或已沉没。
func (s *BattleShip) SonarReferenceRange() float64 {
	if s == nil || s.CurHP <= 0 || s.SonarThreshold == 0 {
		return 0
	}
	if s.sonarRefRange > 0 {
		return s.sonarRefRange
	}
	return SonarReferenceRangeFromThreshold(s.SonarThreshold)
}

// SonarSignatureRangeFactor 返回目标噪声为 signatureDB 时的距离倍率（相对 60 dB 基准目标）。
func SonarSignatureRangeFactor(signatureDB float64) float64 {
	return math.Pow(10, (signatureDB-SonarReferenceTargetDB)/SonarSpreadDBPerDecade)
}

// SonarDetectRange 返回本舰对给定目标噪声的探测距离；0 表示没有声呐。
func (s *BattleShip) SonarDetectRange(signatureDB float64) float64 {
	refRange := s.SonarReferenceRange()
	if refRange <= 0 {
		return 0
	}
	return refRange * SonarSignatureRangeFactor(signatureDB)
}

// SubmarineNoiseDB 返回潜艇当前航速下的目标噪声；6 节时等于配置的 noiseDB，
// 航速每翻一倍增加 6 dB，停船时按 1 节下限计算。
func (s *BattleShip) SubmarineNoiseDB() float64 {
	speed := s.CurSpeedKnots()
	if speed < sonarMinSpeedKnots {
		speed = sonarMinSpeedKnots
	}
	return s.Submarine.NoiseDB + SonarSpeedGainDBPerDoubling*math.Log2(
		speed/SonarReferenceSpeedKnots,
	)
}

// Detection 返回指定玩家对本体（潜艇）的探测记录。
func (s *BattleShip) Detection(player faction.Player) (ShipDetection, bool) {
	if len(s.Submarine.DetectedBy) == 0 {
		return ShipDetection{}, false
	}
	d, ok := s.Submarine.DetectedBy[player]
	return d, ok
}

// MarkDetected 记录一次探测；同一玩家重复探测只刷新到期时间与位置。
func (s *BattleShip) MarkDetected(player faction.Player, untilTick int64, pos objPos.MapPos) {
	if s.Submarine.DetectedBy == nil {
		s.Submarine.DetectedBy = map[faction.Player]ShipDetection{}
	}
	s.Submarine.DetectedBy[player] = ShipDetection{UntilTick: untilTick, LastPos: pos}
}

// ClearDetection 清空所有探测记忆（上浮 / 过渡态时调用）。
func (s *BattleShip) ClearDetection() {
	if len(s.Submarine.DetectedBy) == 0 {
		return
	}
	clear(s.Submarine.DetectedBy)
}

// DetectedByAny 是否有任一玩家在当前拍点亮本艇。
func (s *BattleShip) DetectedByAny(now int64) bool {
	for _, d := range s.Submarine.DetectedBy {
		if d.UntilTick > now {
			return true
		}
	}
	return false
}
