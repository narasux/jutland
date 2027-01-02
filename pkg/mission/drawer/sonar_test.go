package drawer

import (
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/layout"
)

func totalArcAngle(arcs []sonarArc) float64 {
	total := 0.0
	for _, arc := range arcs {
		total += arc.endAngle - arc.startAngle
	}
	return total
}

// TestSonarCoverageSingleDisk 验证单个探测圆输出为一段 0–2π 完整圆弧，并保留圆心与半径。
// 场景：只选中一艘反潜舰，其声呐覆盖形成一个圆，绘制层需要整圆轮廓。
// 预期：arcs 长度 1，x=10、y=20、radius=30，总角度 2π；失败意味着单圆被裁剪或角度归一化出错。
// 覆盖：sonarCoverageArcs 传入 1 个 sonarDisk{10,20,30}，用 totalArcAngle 累加 end-start 断言。
func TestSonarCoverageSingleDisk(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{{x: 10, y: 20, radius: 30}})
	require.Len(t, arcs, 1)
	assert.InDelta(t, 10, arcs[0].x, 1e-9)
	assert.InDelta(t, 20, arcs[0].y, 1e-9)
	assert.InDelta(t, 30, arcs[0].radius, 1e-9)
	assert.InDelta(t, 2*math.Pi, totalArcAngle(arcs), 1e-9)
}

// TestSonarCoverageSeparateDisks 验证互不相交的两个探测圆各自保留完整圆周，不互相吞掉。
// 场景：两艘选中舰相距 100 像素、半径各 10，覆盖范围完全分离；并集轮廓应是两个整圆。
// 预期：arcs 长度 2，总角度 4π；失败意味着距离判定把独立圆误判为包含或隐藏。
// 覆盖：两个 sonarDisk（0,0,r10 与 100,0,r10），断言弧段数量与总角度。
func TestSonarCoverageSeparateDisks(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{
		{x: 0, y: 0, radius: 10},
		{x: 100, y: 0, radius: 10},
	})
	require.Len(t, arcs, 2)
	assert.InDelta(t, 4*math.Pi, totalArcAngle(arcs), 1e-9)
}

// TestSonarCoverageContainedAndIdenticalDisks 验证被包含的小圆与完全重合的圆只保留一份外轮廓。
// 场景：第一组 (100,100,r50) 内套同心 (100,100,r10) 与偏移 10 的 (110,100,r10)，圆心距都不超过 |50-10|；第二组是两个圆心与半径完全相同的 (5,5,r20)。
// 预期：两组都只剩 1 段弧；第一组半径 50（只画大圆），第二组半径 20（distance==0 且 ri==rj 时只隐藏后一个）；失败意味着内部圆重复描边或重合圆画两遍。
// 覆盖：两次 sonarCoverageArcs 调用，分别断言 Len 1 + 半径 50 与 Len 1 + 半径 20（1e-9 容差）。
func TestSonarCoverageContainedAndIdenticalDisks(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{
		{x: 100, y: 100, radius: 50},
		{x: 100, y: 100, radius: 10},
		{x: 110, y: 100, radius: 10},
	})
	require.Len(t, arcs, 1)
	assert.InDelta(t, 50, arcs[0].radius, 1e-9)

	arcs = sonarCoverageArcs([]sonarDisk{
		{x: 5, y: 5, radius: 20},
		{x: 5, y: 5, radius: 20},
	})
	require.Len(t, arcs, 1)
	assert.InDelta(t, 20, arcs[0].radius, 1e-9)
}

// TestSonarCoverageOverlappingDisks 验证两圆相交时只保留各自未被对方覆盖的外侧弧。
// 场景：(0,0,r50) 与 (50,0,r50) 圆心距 50，交点对应半角 beta=acos(0.5)=60°，每个圆各被盖住 120°。
// 预期：每个圆只贡献 240°（4π/3）外轮廓，总弧角 8π/3；失败意味着内部重叠弧也被画出，声呐圈出现交叉线。
// 覆盖：sonarCoverageArcs 返回非空后，用 totalArcAngle 汇总 end-start，按 1e-6 容差断言 8π/3。
func TestSonarCoverageOverlappingDisks(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{
		{x: 0, y: 0, radius: 50},
		{x: 50, y: 0, radius: 50},
	})
	require.NotEmpty(t, arcs)
	assert.InDelta(t, 8*math.Pi/3, totalArcAngle(arcs), 1e-6)
}

// TestSonarCoverageDifferentRadii 验证不同半径的圆相交时，各圆剩余弧角按余弦定理算出。
// 场景：(0,0,r100) 与 (90,0,r20) 圆心距 90，小圆未被大圆完全包含（90 > |100-20|=80）；大圆只被小圆盖住 2·bigBeta≈20.9°，小圆则大半被大圆盖住。
// 预期：剩余弧角 = (2π-2·bigBeta) + (2π-2·smallBeta)，其中 bigBeta=acos((90²+100²-20²)/(2·90·100))、
// smallBeta=acos((90²+20²-100²)/(2·90·20))；失败意味着半径差参与了距离判定却算错。
// 覆盖：sonarCoverageArcs 返回非空后，测试内复算两个 beta 拼出期望值，用 totalArcAngle 按 1e-9 容差比较。
func TestSonarCoverageDifferentRadii(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{
		{x: 0, y: 0, radius: 100},
		{x: 90, y: 0, radius: 20},
	})
	require.NotEmpty(t, arcs)
	bigBeta := math.Acos(float64(90*90+100*100-20*20) / float64(2*90*100))
	smallBeta := math.Acos(float64(90*90+20*20-100*100) / float64(2*90*20))
	want := (2*math.Pi - 2*bigBeta) + (2*math.Pi - 2*smallBeta)
	assert.InDelta(t, want, totalArcAngle(arcs), 1e-9)
}

// TestSonarCoverageKeepsHoleBoundary 验证三圆围合时中心空洞的内边界也要输出，不能只画外轮廓。
// 场景：半径 95 的三个圆圆心为 (100,0)、(-50,86.6025)、(-50,-86.6025)，构成外接圆半径 100 的正三角形（边长 173.2）；三圆两两相交并围住原点，中心留有未被覆盖的空洞，内边界距原点最近约
// 5 像素。
// 预期：arcs 非空，且存在弧段中点落在半径 95 以内（math.Hypot(px,py)<95），说明朝内的圆弧被画到；失败意味着只描外圈，空洞边界漏画。
// 覆盖：sonarCoverageArcs 后遍历每段弧，取 (start+end)/2 角度算中点坐标，foundInner 为真则断言通过。
func TestSonarCoverageKeepsHoleBoundary(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{
		{x: 100, y: 0, radius: 95},
		{x: -50, y: 86.6025, radius: 95},
		{x: -50, y: -86.6025, radius: 95},
	})
	require.NotEmpty(t, arcs)
	foundInner := false
	for _, arc := range arcs {
		mid := (arc.startAngle + arc.endAngle) / 2
		px := arc.x + arc.radius*math.Cos(mid)
		py := arc.y + arc.radius*math.Sin(mid)
		if math.Hypot(px, py) < 95 {
			foundInner = true
		}
	}
	assert.True(t, foundInner, "three overlapping circles should leave a hole boundary")
}

// TestSonarCoverageUnionCoversSmallDisk 验证小圆边界被两圆并集完整覆盖时，不再输出小圆轮廓。
// 场景：(0,0,r5) 与 (±8,0,r10) 两圆相交；原点小圆与每个大圆的圆心距 8 落在 (|10-5|, 10+5) 内，没有被任何单圆完全包含。
// 预期：返回的 arcs 非空，但不存在 arc.radius==5，即小圆整圈已被并集盖住；失败意味着声呐圈中心多出一圈多余轮廓。
// 覆盖：sonarCoverageArcs 后遍历全部弧段，用 assert.NotEqual 断言半径不等于 5.0。
func TestSonarCoverageUnionCoversSmallDisk(t *testing.T) {
	arcs := sonarCoverageArcs([]sonarDisk{
		{x: 0, y: 0, radius: 5},
		{x: -8, y: 0, radius: 10},
		{x: 8, y: 0, radius: 10},
	})
	require.NotEmpty(t, arcs)
	for _, arc := range arcs {
		assert.NotEqual(t, 5.0, arc.radius)
	}
}

// TestSonarPulseProgress 验证声呐脉冲按 5 秒周期重置，并在 3 秒后进入静默段。
// 场景：按住 V 后经过负时间、0、travel/2、travel、period-1ns 和 period；覆盖脉冲刚启动、推进中、结束、周期末尾静默与下一周期重启。
// 预期：负时间按 0 处理；0 时进度 0；travel/2 时进度 0.5；travel 与周期末尾没有脉冲；period 时进度重新为 0。
// 覆盖：直接调用 sonarPulseProgress，断言可见性、进度值与周期取模；不涉及绘制。
func TestSonarPulseProgress(t *testing.T) {
	progress, ok := sonarPulseProgress(-time.Second)
	require.True(t, ok)
	assert.InDelta(t, 0, progress, 1e-9)
	progress, ok = sonarPulseProgress(0)
	require.True(t, ok)
	assert.InDelta(t, 0, progress, 1e-9)
	progress, ok = sonarPulseProgress(sonarPulseTravel / 2)
	require.True(t, ok)
	assert.InDelta(t, 0.5, progress, 1e-9)
	_, ok = sonarPulseProgress(sonarPulseTravel)
	require.False(t, ok)
	_, ok = sonarPulseProgress(sonarPulsePeriod - time.Nanosecond)
	require.False(t, ok)
	progress, ok = sonarPulseProgress(sonarPulsePeriod)
	require.True(t, ok)
	assert.InDelta(t, 0, progress, 1e-9)
}

// TestSonarTierPulseStrength 验证脉冲按层依次增亮，且同一时刻只亮一层轮廓。
// 场景：三层轮廓下 pulseProgress 取各层窗口中点 1/6、1/2、5/6，另有周期端点 0、1 和越界层索引。
// 预期：0 和 1 时所有轮廓权重为 0；三个窗口中点分别只有第 0、1、2 层为满权重，其余层为 0；越界层索引权重为 0。
// 覆盖：直接调用 sonarTierPulseStrength 遍历全部层索引，断言层间互斥、窗口端点与索引边界。
func TestSonarTierPulseStrength(t *testing.T) {
	for _, progress := range []float64{0, 1} {
		for tierIndex := range sonarOverlayTiers {
			assert.Zero(t, sonarTierPulseStrength(progress, tierIndex, len(sonarOverlayTiers)))
		}
	}
	for _, tc := range []struct {
		progress float64
		active   int
	}{
		{progress: 1.0 / 6, active: 0},
		{progress: 0.5, active: 1},
		{progress: 5.0 / 6, active: 2},
	} {
		for tierIndex := range sonarOverlayTiers {
			strength := sonarTierPulseStrength(tc.progress, tierIndex, len(sonarOverlayTiers))
			if tierIndex == tc.active {
				assert.InDelta(t, 1, strength, 1e-9)
			} else {
				assert.Zero(t, strength)
			}
		}
	}
	assert.Zero(t, sonarTierPulseStrength(0.1, -1, len(sonarOverlayTiers)))
	assert.Zero(t, sonarTierPulseStrength(0.1, len(sonarOverlayTiers), len(sonarOverlayTiers)))
}

// TestDippingSonarRadiusMatchesDetectionFormula 验证 V 覆盖层中的吊放声呐半径沿用真实探测公式，并按机型基准半径换算。
// 场景：取声呐覆盖层 50/60/65 dB 三个目标噪声档，分别代入 SH-60B 的 8 格与 Z-20F 的 9 格吊放基准半径。
// 预期：8/9 格基准在 50/60 dB 均保持原基准，65 dB 按 10^(5/20) 放大；9 格基准的半径始终是 8 格的 9/8 倍；失败意味着 V 圈会低估或高估实际探测范围。
// 覆盖：dippingSonarRadiusCells(baseRange, db) 的 8/9 基准与三档噪声、1.0 静默下限与 SonarSignatureRangeFactor 倍率；只断言半径换算，不检查像素。
func TestDippingSonarRadiusMatchesDetectionFormula(t *testing.T) {
	require.InDelta(t, 8.0, dippingSonarRadiusCells(8, 50), 1e-9)
	require.InDelta(t, 8.0, dippingSonarRadiusCells(8, 60), 1e-9)
	require.InDelta(t, 9.0, dippingSonarRadiusCells(9, 50), 1e-9)
	require.InDelta(t, 9.0, dippingSonarRadiusCells(9, 60), 1e-9)
	wantLoud := 8.0 * objUnit.SonarSignatureRangeFactor(65)
	require.InDelta(t, wantLoud, dippingSonarRadiusCells(8, 65), 1e-9)
	require.InDelta(t, wantLoud*9.0/8.0, dippingSonarRadiusCells(9, 65), 1e-9)
	require.Greater(t, dippingSonarRadiusCells(8, 65), dippingSonarRadiusCells(8, 60))
}

// TestActiveDippingSonarDisksOnlyShowsOwnDippingHelicopters 验证 V 覆盖层只为己方正在吊放声呐的直升机生成覆盖圆。
// 场景：800×600 屏幕、1 倍地图缩放；己方正在吊放的直升机 (3,3)、己方空中巡航但未吊放的直升机 (5,5)、
// 敌方正在吊放的直升机 (6,6) 同时在镜头内。
// 预期：只返回己方吊放机一个圆，圆心为 (96,96)，半径 8×32=256 像素；移动/巡航中的己方机不能画圈，
// 失败意味着 V 会让玩家误以为未吊放的直升机也具备当前探测范围，或换算比例错误再次误导范围。
// 覆盖：activeDippingSonarDisks 的过滤条件（IsHelicopter/Owner/HP/DippingSonarActive）、屏幕坐标换算、
// MapBlockDisplaySize 与基准半径。
func TestActiveDippingSonarDisksOnlyShowsOwnDippingHelicopters(t *testing.T) {
	ms := &state.MissionState{
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha},
		UI:     state.MissionUIState{GameOpts: state.GameOptions{Zoom: 1}},
	}
	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "own-dipping", Type: objUnit.PlaneTypeHelicopter, BelongPlayer: faction.HumanAlpha,
		CurHP: 10, CurPos: objPos.New(3, 3),
		Flight:             objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		DippingSonarActive: true,
	})
	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "own-cruising", Type: objUnit.PlaneTypeHelicopter, BelongPlayer: faction.HumanAlpha,
		CurHP: 10, CurPos: objPos.New(5, 5),
		Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	})
	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "enemy-dipping", Type: objUnit.PlaneTypeHelicopter, BelongPlayer: faction.ComputerAlpha,
		CurHP: 10, CurPos: objPos.New(6, 6),
		Flight:             objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		DippingSonarActive: true,
	})

	disks := activeDippingSonarDisks(ms, 60, 800, 600)
	require.Len(t, disks, 1)
	require.InDelta(t, float64(3*ms.MapBlockDisplaySize()), disks[0].x, 1e-9)
	require.InDelta(t, float64(3*ms.MapBlockDisplaySize()), disks[0].y, 1e-9)
	require.InDelta(t, objUnit.HelicopterDippingSonarReferenceRange*ms.MapBlockDisplaySize(),
		disks[0].radius, 1e-9)
}

// TestActiveDippingSonarDisksUsePerAircraftRange 验证 V 覆盖层按每架直升机配置的吊放基准半径分别生成不同半径的覆盖圆。
// 场景：800×600 屏幕、1 倍地图；己方两架正在吊放的直升机分别在 (3,3) 与 (4,4)，基准半径配置为默认 8 格与 Z-20F 的 9 格，目标噪声 60 dB。
// 预期：返回两个圆，圆心分别对应两机位置，半径分别为 8 格和 9 格换算的像素值；失败意味着覆盖层仍把所有机型统一按 8 格绘制。
// 覆盖：activeDippingSonarDisks 逐机读取 DippingSonarReferenceRange 的分支，按圆心匹配断言各自半径；不检查像素。
func TestActiveDippingSonarDisksUsePerAircraftRange(t *testing.T) {
	ms := &state.MissionState{
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha},
		UI:     state.MissionUIState{GameOpts: state.GameOptions{Zoom: 1}},
	}
	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "default-dipping", Type: objUnit.PlaneTypeHelicopter, BelongPlayer: faction.HumanAlpha,
		CurHP: 10, CurPos: objPos.New(3, 3),
		Flight:             objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		DippingSonarActive: true,
	})
	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "z20f-dipping", Type: objUnit.PlaneTypeHelicopter, BelongPlayer: faction.HumanAlpha,
		CurHP: 10, CurPos: objPos.New(4, 4),
		Flight:             objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		DippingSonarActive: true,
		Helicopter:         objUnit.HelicopterSpec{DippingSonarReferenceRange: 9},
	})

	scale := ms.MapBlockDisplaySize()
	disks := activeDippingSonarDisks(ms, 60, 800, 600)
	require.Len(t, disks, 2)
	for _, disk := range disks {
		switch {
		case math.Abs(disk.x-3*scale) < 1e-9:
			require.InDelta(t, 8*scale, disk.radius, 1e-9)
		case math.Abs(disk.x-4*scale) < 1e-9:
			require.InDelta(t, 9*scale, disk.radius, 1e-9)
		default:
			t.Fatalf("unexpected dipping sonar disk at x=%v", disk.x)
		}
	}
}

func newSonarDrawState(selectedCount int) *state.MissionState {
	ms := &state.MissionState{
		View: state.MissionViewState{
			Layout: layout.ScreenLayout{Width: 400, Height: 300},
			Camera: state.Camera{Width: 20, Height: 20},
		},
		UI: state.MissionUIState{
			ShowSonarRanges: true,
			GameOpts:        state.GameOptions{Zoom: state.DefaultZoom()},
		},
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha},
		Arena:  state.MissionArenaState{Ships: map[string]*objUnit.BattleShip{}},
	}
	for i := 0; i < selectedCount; i++ {
		ship := &objUnit.BattleShip{
			Uid: string(rune('a' + i)), BelongPlayer: faction.HumanAlpha,
			CurHP: 100, TotalHP: 100, Type: objUnit.ShipTypeDestroyer,
			CurPos: objPos.NewR(5+float64(i)*3, 5), Length: 64, Width: 8,
			SonarThreshold: 60,
		}
		ms.Arena.PutShip(ship)
		ms.Interaction.SelectedShips = append(ms.Interaction.SelectedShips, ship.Uid)
	}
	return ms
}

// TestDrawSonarRangesWithOnlyDippingHelicopterDoesNotPanic 验证没有选中舰船时，己方吊放声呐的直升机也会让 V 覆盖层照常绘制。
// 场景：400×300 屏幕、没有 SelectedShips、只有一架己方 SH-60B 正在吊放声呐，ShowSonarRanges=true。
// 预期：drawSonarRanges 不因“没有选中舰船”提前返回或 panic；本测试只验证不 panic，不验证像素，
// 因为测试进程不能在 Ebiten 游戏循环中读回画面；覆盖圆内容由 activeDippingSonarDisks 的行为测试负责。
// 覆盖：drawSonarRanges 的 hasActiveDippingHelicopter 分支、三档圆并集描边与图例绘制。
func TestDrawSonarRangesWithOnlyDippingHelicopterDoesNotPanic(t *testing.T) {
	ms := newSonarDrawState(0)
	ms.UI.GameOpts.Zoom = 1
	ms.Arena.PutPlane(&objUnit.Plane{
		Uid: "helo", Name: "SH-60B", Type: objUnit.PlaneTypeHelicopter, BelongPlayer: faction.HumanAlpha,
		CurHP: 10, CurPos: objPos.New(2, 2),
		Flight:             objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		DippingSonarActive: true,
	})
	screen := ebiten.NewImage(400, 300)
	assert.NotPanics(t, func() {
		(&Drawer{}).drawSonarRanges(screen, ms)
	})
}

// TestSonarPathUsesCyan 验证声呐轮廓显式染成 SonarCyan 并开启抗锯齿，避免默认白色。
// 场景：多选声呐并集用 vector.StrokePath 绘制；DrawPathOptions 零值 ColorScale 是白色，漏染色会画成白圈。
// 预期：AntiAlias=true，ColorScale 的 RGBA 分别等于 SonarCyan/255；失败意味着声呐圈与主题色不一致。
// 覆盖：调用 sonarPathOptions()，按 1e-6 容差逐通道对比 colorx.SonarCyan。
func TestSonarPathUsesCyan(t *testing.T) {
	opts := sonarPathOptions()
	require.True(t, opts.AntiAlias)
	c := colorx.SonarCyan
	assert.InDelta(t, float64(c.R)/255, float64(opts.ColorScale.R()), 1e-6)
	assert.InDelta(t, float64(c.G)/255, float64(opts.ColorScale.G()), 1e-6)
	assert.InDelta(t, float64(c.B)/255, float64(opts.ColorScale.B()), 1e-6)
	assert.InDelta(t, float64(c.A)/255, float64(opts.ColorScale.A()), 1e-6)
}

// TestDrawSonarRangesDoesNotPanic 验证单舰圆与多舰并集两条绘制分支都不会因裁剪/合并越界 panic。
// 场景：400×300 屏幕边缘显示 1 艘或 2 艘相交声呐圈；单圆走裁剪，多圆走并集轮廓。
// 预期：drawSonarRanges 两种输入都正常返回；失败意味着圆弧裁剪/并集在边缘坐标产生非法路径。
// 覆盖：表驱动 newSonarDrawState(1)/newSonarDrawState(2)，各自在 400×300 图像上 assert.NotPanics。
func TestDrawSonarRangesDoesNotPanic(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ships int
	}{
		{name: "single ship", ships: 1},
		{name: "merged ships", ships: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := ebiten.NewImage(400, 300)
			assert.NotPanics(t, func() {
				(&Drawer{}).drawSonarRanges(screen, newSonarDrawState(tc.ships))
			})
		})
	}
}
