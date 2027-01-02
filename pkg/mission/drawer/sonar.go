package drawer

import (
	"image/color"
	"math"
	"slices"
	"time"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

const (
	sonarTwoPi    = 2 * math.Pi
	sonarAngleEps = 1e-9

	// 声呐覆盖层的探测脉冲：按住 V 后立即开始，每 5 秒自内向外扫一轮。
	// 脉冲不画额外的圆，只让现有三层轮廓轮流增亮、变粗；同一时刻只亮一层。
	sonarPulsePeriod     = 5 * time.Second
	sonarPulseTravel     = 3 * time.Second
	sonarPulsePeakAlpha  = 220.0
	sonarPulseWidthBoost = 1.4
)

// sonarPulseProgress 返回当前脉冲在 age 时的进度 0..1；处于周期静默段时返回 false。
func sonarPulseProgress(age time.Duration) (float64, bool) {
	if age < 0 {
		age = 0
	}
	phase := age % sonarPulsePeriod
	if phase >= sonarPulseTravel {
		return 0, false
	}
	return float64(phase) / float64(sonarPulseTravel), true
}

// sonarTierPulseStrength 返回 pulseProgress 对第 tierIndex 层轮廓的增亮权重 0..1。
// 总时长均分给所有层，当前时段只属于一层；窗口内用 sin 包络淡入淡出。
func sonarTierPulseStrength(pulseProgress float64, tierIndex, tierCount int) float64 {
	if pulseProgress < 0 || pulseProgress >= 1 ||
		tierCount <= 0 || tierIndex < 0 || tierIndex >= tierCount {
		return 0
	}
	phase := pulseProgress*float64(tierCount) - float64(tierIndex)
	if phase < 0 || phase >= 1 {
		return 0
	}
	return math.Sin(math.Pi * phase)
}

// sonarOverlayTier 是按住 V 时显示的一个目标噪声门限层。
type sonarOverlayTier struct {
	db    float64
	color color.RGBA
	width float32
}

// sonarOverlayTiers 按目标噪声从低到高排列：50 dB 静默目标、60 dB 基准目标、
// 65 dB 高速/高噪目标。去掉 55 dB 中间层，保留安静/常规/高噪三个主要梯度。
var sonarOverlayTiers = []sonarOverlayTier{
	{db: 50, color: color.RGBA{R: 130, G: 235, B: 235, A: 52}, width: 1},
	{db: 60, color: colorx.SonarCyan, width: 2},
	{db: 65, color: color.RGBA{R: 170, G: 245, B: 245, A: 68}, width: 1},
}

// dippingSonarRadiusCells 返回指定基准半径的吊放声呐对目标噪声的覆盖半径。
// 主动吊放声呐以机型基准半径保底，再按与真实探测相同的噪声倍率放大；安静目标不会低于基准。
func dippingSonarRadiusCells(baseRange, db float64) float64 {
	if baseRange <= 0 {
		return 0
	}
	return baseRange * max(1.0, objUnit.SonarSignatureRangeFactor(db))
}

// activeDippingSonarDisks 返回按住 V 时己方正在吊放声呐的反潜直升机覆盖圆（屏幕坐标）。
// 判定与正式探测一致：只在 DippingSonarActive 为真时显示，巡航、转场、攻击和返航都不画圈。
func activeDippingSonarDisks(
	ms *state.MissionState, tierDB, screenW, screenH float64,
) []sonarDisk {
	if ms == nil {
		return nil
	}
	var disks []sonarDisk
	for _, plane := range ms.Arena.OrderedPlanes() {
		if plane == nil || !plane.IsHelicopter() || plane.CurHP <= 0 ||
			plane.BelongPlayer != ms.Player.CurPlayer || !plane.DippingSonarActive {
			continue
		}
		radius := dippingSonarRadiusCells(plane.DippingSonarReferenceRange(), tierDB)
		if radius <= 0 {
			continue
		}
		radiusPx := radius * ms.MapBlockDisplaySize()
		x, y := ms.CameraPosToScreen(plane.CurPos)
		if x+radiusPx < 0 || x-radiusPx > screenW ||
			y+radiusPx < 0 || y-radiusPx > screenH {
			continue
		}
		disks = append(disks, sonarDisk{x: x, y: y, radius: radiusPx})
	}
	return disks
}

// hasActiveDippingHelicopter 判断当前是否存在正在吊放声呐的己方反潜直升机。
func hasActiveDippingHelicopter(ms *state.MissionState) bool {
	if ms == nil {
		return false
	}
	for _, plane := range ms.Arena.Planes {
		if plane != nil && plane.IsHelicopter() && plane.CurHP > 0 &&
			plane.BelongPlayer == ms.Player.CurPlayer && plane.DippingSonarActive {
			return true
		}
	}
	return false
}

// sonarDisk 是屏幕坐标系下的一个声呐覆盖圆。
type sonarDisk struct {
	x, y, radius float64
}

// sonarArc 是并集边界上的一段圆弧，角度单位为弧度，按屏幕顺时针方向从
// startAngle 画到 endAngle。
type sonarArc struct {
	x, y, radius         float64
	startAngle, endAngle float64
}

// angleRange 是圆周上被其他圆覆盖的角度区间。
type angleRange struct {
	start, end float64
}

// sonarCoverageArcs 返回一组圆的并集外轮廓。
// 只保留未被其他圆覆盖的圆周片段，重叠圆的内部弧不会重复绘制。
func sonarCoverageArcs(disks []sonarDisk) []sonarArc {
	if len(disks) == 0 {
		return nil
	}
	covered := make([][]angleRange, len(disks))
	hidden := make([]bool, len(disks))

	for i := range disks {
		for j := range disks {
			if i == j || hidden[i] {
				continue
			}
			di, dj := disks[i], disks[j]
			dx, dy := dj.x-di.x, dj.y-di.y
			distance := math.Hypot(dx, dy)
			ri, rj := di.radius, dj.radius

			if distance >= ri+rj {
				continue
			}
			if distance <= math.Abs(ri-rj) {
				if distance == 0 && ri == rj {
					// 完全重合的圆只保留一个
					if j > i {
						hidden[i] = true
					}
					continue
				}
				if ri <= rj {
					hidden[i] = true
				}
				continue
			}

			// 两圆相交：i 的圆周落在 j 内的角度区间以 i→j 方向为中心。
			alpha := math.Atan2(dy, dx)
			cosBeta := (distance*distance + ri*ri - rj*rj) / (2 * distance * ri)
			cosBeta = math.Max(-1, math.Min(1, cosBeta))
			beta := math.Acos(cosBeta)
			if beta >= math.Pi-sonarAngleEps {
				hidden[i] = true
				continue
			}
			addAngleRange(&covered[i], alpha-beta, alpha+beta)
		}
	}

	arcs := make([]sonarArc, 0, len(disks))
	for i, disk := range disks {
		if hidden[i] {
			continue
		}
		arcs = append(arcs, diskUncoveredArcs(disk, covered[i])...)
	}
	return arcs
}

// addAngleRange 把一个可能跨过 0/2π 的覆盖区间拆成至多两段。
func addAngleRange(ranges *[]angleRange, start, end float64) {
	start = normalizeSonarAngle(start)
	end = normalizeSonarAngle(end)
	if start < end {
		*ranges = append(*ranges, angleRange{start: start, end: end})
		return
	}
	if start > end {
		*ranges = append(
			*ranges,
			angleRange{start: start, end: sonarTwoPi},
			angleRange{start: 0, end: end},
		)
	}
}

func normalizeSonarAngle(angle float64) float64 {
	angle = math.Mod(angle, sonarTwoPi)
	if angle < 0 {
		angle += sonarTwoPi
	}
	return angle
}

// diskUncoveredArcs 合并覆盖区间，返回该圆仍暴露在并集边界上的弧段。
func diskUncoveredArcs(disk sonarDisk, ranges []angleRange) []sonarArc {
	if len(ranges) == 0 {
		return []sonarArc{{
			x: disk.x, y: disk.y, radius: disk.radius,
			startAngle: 0, endAngle: sonarTwoPi,
		}}
	}
	slices.SortFunc(ranges, func(a, b angleRange) int {
		switch {
		case a.start < b.start:
			return -1
		case a.start > b.start:
			return 1
		default:
			return 0
		}
	})
	merged := ranges[:0]
	for _, r := range ranges {
		if len(merged) == 0 || r.start > merged[len(merged)-1].end+sonarAngleEps {
			merged = append(merged, r)
			continue
		}
		if r.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = r.end
		}
	}

	arcs := make([]sonarArc, 0, len(merged)+1)
	start := 0.0
	for _, r := range merged {
		if r.start > start+sonarAngleEps {
			arcs = append(arcs, sonarArc{
				x: disk.x, y: disk.y, radius: disk.radius,
				startAngle: start, endAngle: r.start,
			})
		}
		if r.end > start {
			start = r.end
		}
	}
	if start < sonarTwoPi-sonarAngleEps {
		arcs = append(arcs, sonarArc{
			x: disk.x, y: disk.y, radius: disk.radius,
			startAngle: start, endAngle: sonarTwoPi,
		})
	}
	return arcs
}
