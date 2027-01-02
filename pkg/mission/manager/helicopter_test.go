package manager

import (
	"fmt"
	"math"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// newHelicopterMissionTest 创建 TestHelicopterASW 的无头管理器并返回美利坚号与鹦鹉螺号。
func newHelicopterMissionTest(t *testing.T) (*MissionManager, *objUnit.BattleShip, *objUnit.BattleShip) {
	t.Helper()
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	ms := state.NewMissionState("TestHelicopterASW", faction.SideP1)
	m := NewWithState(ms)
	m.SetSimulationOptions(SimulationOptions{Headless: true, SyncTargeting: true, SkipCommands: true})
	var carrier, sub *objUnit.BattleShip
	for _, ship := range ms.Arena.Ships {
		switch ship.Name {
		case "america":
			carrier = ship
		case "uss_nautilus":
			sub = ship
		}
	}
	require.NotNil(t, carrier)
	require.NotNil(t, sub)
	return m, carrier, sub
}

func heloTestLocalPolar(base objUnit.AircraftBase, pos objPos.MapPos) (radius, bearing float64) {
	center := base.BasePos()
	radians := base.BaseRotation() * math.Pi / 180
	dx, dy := pos.RX-center.RX, pos.RY-center.RY
	forward := dx*math.Sin(radians) - dy*math.Cos(radians)
	lateral := dx*math.Cos(radians) + dy*math.Sin(radians)
	return math.Hypot(forward, lateral), math.Atan2(lateral, forward) * 180 / math.Pi
}

func heloTestAngleDelta(left, right float64) float64 {
	return math.Abs(math.Mod(left-right+540, 360) - 180)
}

func heloTestZoneCounts(plan []heloZone) map[heloZone]int {
	counts := map[heloZone]int{}
	for _, zone := range plan {
		counts[zone]++
	}
	return counts
}

// TestHeloPatrolPlanMatchesAmericaWingAndSmallFleets 验证美利坚号 24 架的四象限远近配额，以及 0~2 架机队的退化分区。
// 场景：满编 24 架 SH-60B 生成 24 个槽位；另传入 0、1、2 架的机队规模，并检查 2 架槽位跨轮回绕。
// 预期：24 架得到前向 4 近 + 4 远、右舷 3+3、后向 2+2、左舷 3+3；0 架无计划；1 架只负责整圈；2 架分别为前半球和后半球，槽位 2 回到前半球。
// 覆盖：heloPatrolPlan 的 24 架配额、0/1/2 架分支与 heloZoneForSlot 的回绕；失败意味着前向比重、后向覆盖或小机队退回规则漂移。
func TestHeloPatrolPlanMatchesAmericaWingAndSmallFleets(t *testing.T) {
	plan := heloPatrolPlan(24)
	require.Len(t, plan, 24)
	require.Equal(t, map[heloZone]int{
		heloZoneForwardNear:   4,
		heloZoneForwardFar:    4,
		heloZoneStarboardNear: 3,
		heloZoneStarboardFar:  3,
		heloZoneAftNear:       2,
		heloZoneAftFar:        2,
		heloZonePortNear:      3,
		heloZonePortFar:       3,
	}, heloTestZoneCounts(plan))

	require.Nil(t, heloPatrolPlan(0))
	require.Equal(t, []heloZone{heloZoneFullOrbit}, heloPatrolPlan(1))
	require.Equal(t, []heloZone{heloZoneForwardHemisphere, heloZoneAftHemisphere}, heloPatrolPlan(2))
	require.Equal(t, heloZoneForwardHemisphere, heloZoneForSlot(heloPatrolPlan(2), 0))
	require.Equal(t, heloZoneAftHemisphere, heloZoneForSlot(heloPatrolPlan(2), 1))
	require.Equal(t, heloZoneForwardHemisphere, heloZoneForSlot(heloPatrolPlan(2), 2))
	require.Equal(t, heloZoneFullOrbit, heloZoneForSlot(nil, 0))
}

// TestHeloPatrolPlanWeightsForwardForSmallerWings 验证未满编时仍按前向高权重分扇区，并在各扇区内先近后远。
// 场景：用 12 架的机队规模生成巡逻计划，对应半个中队的规模。
// 预期：前向共 4 架、右舷 3 架、后向 2 架、左舷 3 架；每区从近层开始交替，得到近层 7 架、远层 5 架及对应各分区数量。
// 覆盖：非 24 架的加权整数分配、近远交替规则与 12 架具体配额；失败意味着算法退化为只服务满编或前向权重丢失。
func TestHeloPatrolPlanWeightsForwardForSmallerWings(t *testing.T) {
	plan := heloPatrolPlan(12)
	require.Len(t, plan, 12)
	counts := heloTestZoneCounts(plan)
	require.Equal(t, map[heloZone]int{
		heloZoneForwardNear:   2,
		heloZoneForwardFar:    2,
		heloZoneStarboardNear: 2,
		heloZoneStarboardFar:  1,
		heloZoneAftNear:       1,
		heloZoneAftFar:        1,
		heloZonePortNear:      2,
		heloZonePortFar:       1,
	}, counts)
	require.Equal(t, 4, counts[heloZoneForwardNear]+counts[heloZoneForwardFar])
	require.Equal(t, 3, counts[heloZoneStarboardNear]+counts[heloZoneStarboardFar])
	require.Equal(t, 2, counts[heloZoneAftNear]+counts[heloZoneAftFar])
	require.Equal(t, 3, counts[heloZonePortNear]+counts[heloZonePortFar])
	near := counts[heloZoneForwardNear] + counts[heloZoneStarboardNear] +
		counts[heloZoneAftNear] + counts[heloZonePortNear]
	require.Equal(t, 7, near)
	require.Equal(t, 12-near, counts[heloZoneForwardFar]+counts[heloZoneStarboardFar]+
		counts[heloZoneAftFar]+counts[heloZonePortFar])
}

// TestHeloPatrolZoneWaypointsRespectQuadrantsAndBands 验证八个象限远近分区的航点落在各自 90° 扇区和正确半径，并沿双弧闭合。
// 场景：遍历前向、右舷、后向、左舷的近层与远层共八个分区，读取每区 6 个航点相对美利坚号舰艏的极坐标。
// 预期：前三点的半径等于外层，后三点等于内层；外弧从分区左界扫到右界，内弧从右界反向收回；所有点距本区中心不超过 45°。
// 覆盖：heloZoneWaypoint 的四个象限、近远两套半径、内外弧顺序与首尾角；失败意味着某分区越界、半径错层或方向反转。
func TestHeloPatrolZoneWaypointsRespectQuadrantsAndBands(t *testing.T) {
	_, carrier, _ := newHelicopterMissionTest(t)
	for zone := heloZoneForwardNear; zone <= heloZonePortFar; zone++ {
		spec := heloPatrolSpecFor(carrier, zone)
		require.Equal(t, heloQuadrantArcPoints*2, heloZoneWaypointCount(zone))
		radii := make([]float64, 0, heloQuadrantArcPoints*2)
		bearings := make([]float64, 0, heloQuadrantArcPoints*2)
		for index := range heloQuadrantArcPoints * 2 {
			radius, bearing := heloTestLocalPolar(carrier, heloZoneWaypoint(carrier, zone, index))
			radii = append(radii, radius)
			bearings = append(bearings, bearing)
			wantRadius := spec.innerRadius
			if index < spec.arcPoints {
				wantRadius = spec.outerRadius
			}
			require.InDelta(t, wantRadius, radius, 1e-9, "分区 %d 航点 %d 层次半径", zone, index)
			require.LessOrEqual(t, heloTestAngleDelta(bearing, spec.centerDeg), spec.halfWidthDeg+1e-9,
				"分区 %d 航点 %d 越出 90° 象限", zone, index)
		}
		require.InDelta(t, spec.outerRadius, radii[0], 1e-9)
		require.InDelta(t, spec.innerRadius, radii[spec.arcPoints], 1e-9)
		require.LessOrEqual(t, heloTestAngleDelta(bearings[0], spec.centerDeg-spec.halfWidthDeg), 1e-9,
			"外弧应从分区左界出发")
		require.LessOrEqual(t, heloTestAngleDelta(bearings[spec.arcPoints-1], spec.centerDeg+spec.halfWidthDeg), 1e-9,
			"外弧应到分区右界折返")
		require.LessOrEqual(t, heloTestAngleDelta(bearings[spec.arcPoints], spec.centerDeg+spec.halfWidthDeg), 1e-9,
			"内弧应从分区右界返回")
		require.LessOrEqual(t, heloTestAngleDelta(bearings[len(bearings)-1], spec.centerDeg-spec.halfWidthDeg), 1e-9,
			"内弧应回到分区左界")
	}
}

// TestHeloSmallWingWaypointsCoverFullOrbitAndHemispheres 验证 1 架整圈和 2 架前后半球的小机队航点覆盖。
// 场景：读取整圈 8 个航点、前半球与后半球各 5 个航点，换算为相对舰艏的极坐标。
// 预期：整圈航点半径均为 20 格且方位每 45° 一点；前半球覆盖 -90°~90°，后半球覆盖 90°~270°，每点半径均为 20 格。
// 覆盖：heloZoneWaypoint 的整圈分支与前/后半球分支、航点数量及角度步长；失败意味着单机不会绕舰或双机无法分别守前后半球。
func TestHeloSmallWingWaypointsCoverFullOrbitAndHemispheres(t *testing.T) {
	_, carrier, _ := newHelicopterMissionTest(t)
	require.Equal(t, heloOrbitWaypoints, heloZoneWaypointCount(heloZoneFullOrbit))
	for index := range heloOrbitWaypoints {
		radius, bearing := heloTestLocalPolar(carrier, heloZoneWaypoint(carrier, heloZoneFullOrbit, index))
		require.InDelta(t, heloNearOuterRadiusCells, radius, 1e-9)
		require.LessOrEqual(t, heloTestAngleDelta(bearing, float64(index)*360/float64(heloOrbitWaypoints)), 1e-9)
	}
	for _, zone := range []heloZone{heloZoneForwardHemisphere, heloZoneAftHemisphere} {
		spec := heloPatrolSpecs[zone]
		require.Equal(t, heloHemisphereArcPoints, heloZoneWaypointCount(zone))
		stride := 2 * spec.halfWidthDeg / float64(heloHemisphereArcPoints-1)
		for index := 0; index < heloHemisphereArcPoints; index++ {
			radius, bearing := heloTestLocalPolar(carrier, heloZoneWaypoint(carrier, zone, index))
			require.InDelta(t, heloNearOuterRadiusCells, radius, 1e-9)
			require.LessOrEqual(t, heloTestAngleDelta(
				bearing, spec.centerDeg-spec.halfWidthDeg+float64(index)*stride,
			), 1e-9,
				"半球分区 %d 的航点 %d 方位", zone, index)
		}
	}
}

// TestHeloPatrolRingsShiftOutsideShipSonar 验证巡逻圈避开 V 键最外层 65 dB 声呐圈，单环与半球圈落入外圈外 2 格。
// 场景：合成无声呐、弱声呐（阈值 67.36 dB）、中声呐（55 dB）与强声呐（53.38、50 dB）四类母舰，读取整圈、半球和象限内外弧航点相对舰体的极径。
// 预期：弱/无声呐保持 14/20/28/34 格基准；有声呐时象限图案外移 max(0, R65+2-14)，单环/半球取 max(20, R65+2)，所有巡逻航点至少位于 65 dB 声呐圈外 2 格。
// 覆盖：heloPatrolOffsetCells 的无声呐与不同阈值输入、heloZoneWaypoint 的整圈/半球/象限内外弧分支；只断言平台航点在外层声呐圈外，不断言 9 格吊放声呐覆盖圈与舰体声呐完全不重叠。
func TestHeloPatrolRingsShiftOutsideShipSonar(t *testing.T) {
	cases := []struct {
		name      string
		threshold float64
	}{
		{name: "no-sonar", threshold: 0},
		{name: "weak-sonar", threshold: 67.36},
		{name: "medium-sonar", threshold: 55},
		{name: "strong-sonar", threshold: 53.38},
		{name: "very-strong-sonar", threshold: 50},
	}
	checks := []struct {
		name       string
		zone       heloZone
		index      int
		baseRadius float64
		orbit      bool
	}{
		{name: "full-orbit", zone: heloZoneFullOrbit, index: 0, baseRadius: heloNearOuterRadiusCells, orbit: true},
		{
			name:       "forward-hemisphere",
			zone:       heloZoneForwardHemisphere,
			index:      0,
			baseRadius: heloNearOuterRadiusCells,
			orbit:      true,
		},
		{
			name:       "aft-hemisphere",
			zone:       heloZoneAftHemisphere,
			index:      0,
			baseRadius: heloNearOuterRadiusCells,
			orbit:      true,
		},
		{name: "near-outer-arc", zone: heloZoneForwardNear, index: 0, baseRadius: heloNearOuterRadiusCells},
		{
			name:       "near-inner-arc",
			zone:       heloZoneForwardNear,
			index:      heloQuadrantArcPoints,
			baseRadius: heloNearInnerRadiusCells,
		},
		{name: "far-outer-arc", zone: heloZoneForwardFar, index: 0, baseRadius: heloFarOuterRadiusCells},
		{
			name:       "far-inner-arc",
			zone:       heloZoneForwardFar,
			index:      heloQuadrantArcPoints,
			baseRadius: heloFarInnerRadiusCells,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := &objUnit.BattleShip{
				CurHP: 100, Length: 180, Width: 22,
				CurPos: objPos.NewR(100, 100), SonarThreshold: tc.threshold,
			}
			outerSonarRange := base.SonarDetectRange(heloPatrolSonarTierDB)
			wantOffset := max(0, outerSonarRange+heloSonarPatrolClearanceCells-heloNearInnerRadiusCells)
			require.InDelta(t, wantOffset, heloPatrolOffsetCells(outerSonarRange), 1e-9)
			orbitRadius := max(heloNearOuterRadiusCells, outerSonarRange+heloSonarPatrolClearanceCells)
			for _, check := range checks {
				radius, _ := heloTestLocalPolar(base, heloZoneWaypoint(base, check.zone, check.index))
				wantRadius := check.baseRadius + wantOffset
				if check.orbit {
					wantRadius = orbitRadius
				}
				require.InDelta(t, wantRadius, radius, 1e-9,
					"%s 的 %s 应随母舰声呐整体外移", check.name, tc.name)
			}

			nearInnerRadius := heloNearInnerRadiusCells + wantOffset
			require.GreaterOrEqual(t, nearInnerRadius+1e-9, outerSonarRange+heloSonarPatrolClearanceCells)
			require.GreaterOrEqual(t, orbitRadius+1e-9, outerSonarRange+heloSonarPatrolClearanceCells,
				"单环/半球圈应位于最外层声呐圈外")
		})
	}
}

// TestHelicopterAgentsGetAmericaPatrolPlan 验证真实起飞链路按美利坚号机队规模给 24 架直升机分配分区。
// 场景：把演示关潜艇移到远处后运行无头任务，直到 24 架 SH-60B 全部放飞；逐个读取 heloAgents 的分区并按槽位对照计划。
// 预期：24 架全部在岗，机队规模识别为 24；分区计数为前向 4+4、右舷 3+3、后向 2+2、左舷 3+3，且每个 agent.zone 与计划槽位一致。
// 覆盖：heloWingSize、launchAutomaticHelicopters 的槽位到分区映射、24 架真实起飞链路；失败意味着计划只存在于纯函数而没有接到自动调度。
func TestHelicopterAgentsGetAmericaPatrolPlan(t *testing.T) {
	m, carrier, sub := newHelicopterMissionTest(t)
	sub.CurPos = objPos.New(220, 230)
	sub.ClearDetection()
	for tick := 0; tick < 3000 && len(m.heloAgents) < 24; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
	}
	require.Len(t, m.heloAgents, 24)
	require.Equal(t, 24, heloWingSize(&carrier.Aircraft))

	plan := heloPatrolPlan(24)
	counts := map[heloZone]int{}
	for _, agent := range m.heloAgents {
		require.NotNil(t, agent)
		require.Equal(t, heloZoneForSlot(plan, agent.slot), agent.zone, "槽位 %d 的分区与计划不一致", agent.slot)
		counts[agent.zone]++
	}
	require.Equal(t, map[heloZone]int{
		heloZoneForwardNear:   4,
		heloZoneForwardFar:    4,
		heloZoneStarboardNear: 3,
		heloZoneStarboardFar:  3,
		heloZoneAftNear:       2,
		heloZoneAftFar:        2,
		heloZonePortNear:      3,
		heloZonePortFar:       3,
	}, counts)
}

// TestHeloNextZoneRefillsVacantQuota 验证在岗机减少后，新机优先补回缺额分区而不是机械顺着槽位偏科。
// 场景：用 24 架计划构造 24 个在岗 agent/plane，四项配额全部填满；随后移除一架后向远层直升机。
// 预期：全部满额时 nextHeloZone 回退到游标槽位对应的分区；出现缺额后，即使游标从 1 号槽位开始，也返回缺额的后向远层而不是占满的前向或左右分区。
// 覆盖：nextHeloZone 的计划配额统计、在岗机过滤、缺口扫描与全满回退；失败意味着长期轮换后四象限数量会漂移或补不回缺额。
func TestHeloNextZoneRefillsVacantQuota(t *testing.T) {
	plan := heloPatrolPlan(24)
	ms := &state.MissionState{}
	ms.Arena.Planes = map[string]*objUnit.Plane{}
	m := &MissionManager{state: ms, heloAgents: map[string]*heloAgent{}}
	missingUID := ""
	for slot, zone := range plan {
		uid := fmt.Sprintf("helo-slot-%02d", slot)
		ms.Arena.Planes[uid] = &objUnit.Plane{Uid: uid, BelongShip: "carrier-a", CurHP: 100}
		m.heloAgents[uid] = &heloAgent{zone: zone, slot: slot}
		if zone == heloZoneAftFar {
			missingUID = uid
		}
	}
	require.NotEmpty(t, missingUID)
	require.Equal(t, heloZoneForSlot(plan, 1), m.nextHeloZone("carrier-a", plan, 1))

	delete(ms.Arena.Planes, missingUID)
	delete(m.heloAgents, missingUID)
	require.Equal(t, heloZoneAftFar, m.nextHeloZone("carrier-a", plan, 1))
	ms.Arena.Planes["other-carrier-helo"] = &objUnit.Plane{
		Uid: "other-carrier-helo", BelongShip: "carrier-b", CurHP: 100,
	}
	m.heloAgents["other-carrier-helo"] = &heloAgent{zone: heloZoneAftFar}
	require.Equal(t, heloZoneAftFar, m.nextHeloZone("carrier-a", plan, 1),
		"其他航母上的直升机不应占用本舰的配额")
}

// TestHelicopterSmallWingLaunchAssignments 验证单机和双机配置在真实起飞后分别得到整圈与前后半球巡逻。
// 场景：分别把美利坚号的 SH-60B 编组改成 MaxCount=CurCount=1 和 2，并把潜艇移远；运行无头任务直到对应数量的直升机放飞。
// 预期：单机时唯一 agent.zone 是整圈分区；双机时两架分别进入前半球和后半球，不落入四象限方案。
// 覆盖：heloWingSize 对 1/2 架编制的识别、自动起飞时槽位到分区的映射、整圈/半球分区的实际启用。
func TestHelicopterSmallWingLaunchAssignments(t *testing.T) {
	for _, tc := range []struct {
		count int
		want  []heloZone
	}{
		{count: 1, want: []heloZone{heloZoneFullOrbit}},
		{count: 2, want: []heloZone{heloZoneForwardHemisphere, heloZoneAftHemisphere}},
	} {
		t.Run(fmt.Sprintf("%d-helicopter", tc.count), func(t *testing.T) {
			m, carrier, sub := newHelicopterMissionTest(t)
			sub.CurPos = objPos.New(220, 230)
			sub.ClearDetection()
			groupIdx := -1
			for idx, group := range carrier.Aircraft.Groups {
				if group.Name == "SH-60B" {
					groupIdx = idx
					break
				}
			}
			require.GreaterOrEqual(t, groupIdx, 0)
			group := carrier.Aircraft.Groups[groupIdx]
			group.MaxCount = int64(tc.count)
			group.CurCount = int64(tc.count)
			carrier.Aircraft.Groups = []objUnit.PlaneGroup{group}

			for tick := 0; tick < 600 && len(m.heloAgents) < tc.count; tick++ {
				_, err := m.UpdateHeadless()
				require.NoError(t, err)
			}
			require.Len(t, m.heloAgents, tc.count)
			zones := make([]heloZone, 0, tc.count)
			for _, agent := range m.heloAgents {
				zones = append(zones, agent.zone)
			}
			require.ElementsMatch(t, tc.want, zones)
		})
	}
}

// TestHelicopterDippingSonarDetectsQuietSubOnlyWhileActive 验证吊放声呐只在直升机主动吊放时点亮静默潜艇。
// 场景：40dB、1 节的下潜潜艇在 (10,10)，直升机位于 7.9 格外，固定翼/舰艇均在探测距离外；静默目标按被动曲线会缩到约 1 格。
// 预期：未吊放时不可见；开启吊放后在 8 格基准距离内可见；拉开到 8.1 格即使仍吊放也不可见。
// 覆盖：updateSubmarineDetection 的三次调用，分别覆盖关闭吊放、主动吊放的基准距离下限和超出基准半径分支。
func TestHelicopterDippingSonarDetectsQuietSubOnlyWhileActive(t *testing.T) {
	sub := newSubmergedSub("sub", 40, 1)
	helo := &objUnit.Plane{
		Uid: "helo", Name: "SH-60B", Type: objUnit.PlaneTypeHelicopter,
		BelongPlayer: faction.HumanAlpha,
		CurHP:        100, CurPos: objPos.NewR(17.9, 10),
		Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
	ms := newDetectionState(sub, nil)
	ms.Arena.Planes = map[string]*objUnit.Plane{helo.Uid: helo}
	m := &MissionManager{state: ms}

	m.updateSubmarineDetection()
	require.False(t, ms.CanSeeShip(faction.HumanAlpha, sub), "未吊放时不应触发吊放声呐")

	helo.DippingSonarActive = true
	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.HumanAlpha, sub), "主动吊放应对静默潜艇保留 8 格基准探测距离")

	sub.ClearDetection()
	helo.CurPos = objPos.NewR(18.1, 10)
	m.updateSubmarineDetection()
	require.False(t, ms.CanSeeShip(faction.HumanAlpha, sub), "超出主动吊放基准半径后不应点亮")
}

// TestHelicopterDippingSonarUsesPerPlaneRange 验证吊放声呐按机型配置的基准半径工作，而不是所有反潜直升机共用 8 格。
// 场景：40 dB / 1 节静默潜艇在 (10,10)，构造配置 9 格吊放声呐的 Z-20F；分别放在距艇 8.9 格与 9.1 格并开启吊放。
// 预期：8.9 格时能被点亮，9.1 格时即使仍在吊放也不可见；失败说明检测仍写死全局 8 格或未读取机型字段。
// 覆盖：以 HelicopterSpec{DippingSonarReferenceRange: 9} 构造测试机，在基准半径内、外各调用一次 updateSubmarineDetection；默认 8 格回退由既有 SH-60B 用例覆盖。
func TestHelicopterDippingSonarUsesPerPlaneRange(t *testing.T) {
	sub := newSubmergedSub("sub", 40, 1)
	helo := &objUnit.Plane{
		Uid: "helo-z20f", Name: "Z-20F", Type: objUnit.PlaneTypeHelicopter,
		BelongPlayer: faction.HumanAlpha, CurHP: 100,
		CurPos:             objPos.NewR(18.9, 10),
		DippingSonarActive: true,
		Flight:             objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		Helicopter:         objUnit.HelicopterSpec{DippingSonarReferenceRange: 9},
	}
	ms := newDetectionState(sub, nil)
	ms.Arena.Planes = map[string]*objUnit.Plane{helo.Uid: helo}
	m := &MissionManager{state: ms}

	m.updateSubmarineDetection()
	require.True(t, ms.CanSeeShip(faction.HumanAlpha, sub), "9 格配置应在 8.9 格点亮静默潜艇")

	sub.ClearDetection()
	helo.CurPos = objPos.NewR(19.1, 10)
	m.updateSubmarineDetection()
	require.False(t, ms.CanSeeShip(faction.HumanAlpha, sub), "超过机型配置的 9 格后不应再点亮")
}

// TestHelicopterASWMissionMovingSearchSinksFarSub 验证试验场把潜艇全部放在静态巡逻圈之外，移动航母后 SH-60B 机队能沿路搜索并击沉远距目标。
// 场景：美利坚号在 (165,230)，任务里的 16 艘潜艇距舰 80 格以上，远于 34 格远层加 8 格基准吊放声呐的 42 格静态搜索半径；跳过 AI/输入指令使潜艇保持原位，并给航母下达驶近北侧鹦鹉螺号的 ShipMovePath。
// 预期：美利坚号四个武器分组和 16 艘潜艇的鱼雷分组初始均为禁用；移动后至少 6 架不同机体陆续起飞、同时在空不少于 6 架并进入吊放；出现潜艇点亮；至少一架负责过鹦鹉螺号的直升机两枚鱼雷都已投放；8000 拍内鹦鹉螺号生命归零。
// 覆盖：先遍历全部潜艇断言初始距离大于远层半径加基准吊放半径，再遍历美利坚号四类武器与潜艇鱼雷禁用标记；固定随机源排除 Mk 46 暴击一发击沉的偶发结果，用真实任务状态、无头管理器、移动指令和 8000 拍上限统计机体数量、吊放数、可见性，并记录目标为鹦鹉螺号的攻击机及其两枚鱼雷投放状态。
func TestHelicopterASWMissionMovingSearchSinksFarSub(t *testing.T) {
	restoreRand := objUnit.SetRandSource(rand.New(rand.NewSource(1)))
	t.Cleanup(restoreRand)
	m, carrier, sub := newHelicopterMissionTest(t)
	for _, ship := range m.state.Arena.Ships {
		if ship.Type == objUnit.ShipTypeSubmarine {
			require.Greater(t, ship.CurPos.Distance(carrier.CurPos),
				heloFarOuterRadiusCells+objUnit.HelicopterDippingSonarReferenceRange,
				"潜艇 %s 应在初始静态搜索圈之外", ship.Name)
		}
	}
	require.True(t, carrier.Weapon.MainGunDisabled, "美利坚号主炮应默认禁用")
	require.True(t, carrier.Weapon.SecondaryGunDisabled, "美利坚号副炮应默认禁用")
	require.True(t, carrier.Weapon.AntiAircraftGunDisabled, "美利坚号防空炮应默认禁用")
	require.True(t, carrier.Weapon.MissileDisabled, "美利坚号导弹应默认禁用")
	for _, ship := range m.state.Arena.Ships {
		if ship.Type != objUnit.ShipTypeSubmarine {
			continue
		}
		require.True(t, ship.Weapon.TorpedoDisabled, "潜艇 %s 的鱼雷应默认禁用", ship.Name)
	}
	m.instructionSet.Add(instr.NewShipMovePath(
		carrier.Uid, carrier.CurPos,
		objPos.NewR(sub.CurPos.RX+10, sub.CurPos.RY), carrier.CruiseSpeed(),
	))
	seenUIDs := map[string]bool{}
	subAttackers := map[string]bool{}
	maxHelos, maxDipping := 0, 0
	sawVisibleSub := false
	subAttackerReleasedBoth := false
	ticks := 0
	for ; ticks < 8000 && sub.CurHP > 0; ticks++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		helos, dipping := 0, 0
		for _, plane := range m.state.Arena.Planes {
			if !plane.IsHelicopter() {
				continue
			}
			helos++
			seenUIDs[plane.Uid] = true
			if plane.DippingSonarActive {
				dipping++
			}
		}
		maxHelos = max(maxHelos, helos)
		maxDipping = max(maxDipping, dipping)
		if m.state.CanSeeShip(faction.HumanAlpha, sub) {
			sawVisibleSub = true
		}
		for uid, agent := range m.heloAgents {
			if agent != nil && agent.targetUID == sub.Uid {
				subAttackers[uid] = true
			}
		}
		for uid := range subAttackers {
			plane := m.state.Arena.Planes[uid]
			if plane == nil {
				continue
			}
			released := 0
			for _, torpedo := range plane.Weapon.Torpedoes {
				if torpedo.Released {
					released++
				}
			}
			if len(plane.Weapon.Torpedoes) > 0 && released == len(plane.Weapon.Torpedoes) {
				subAttackerReleasedBoth = true
			}
		}
	}

	require.Less(t, ticks, 8000, "移动航母靠近后，鹦鹉螺号应在 8000 拍内被击沉")
	require.GreaterOrEqual(t, len(seenUIDs), 6, "应轮换起飞至少 6 架不同机体")
	require.GreaterOrEqual(t, maxHelos, 6, "两个起降位不应把同时在空数量限制在 2 架")
	require.Greater(t, maxDipping, 0, "应进入悬停吊放状态")
	require.True(t, sawVisibleSub, "吊放后应点亮下潜潜艇")
	require.True(t, subAttackerReleasedBoth, "攻击鹦鹉螺号的直升机应把两枚鱼雷都投放")
	require.LessOrEqual(t, sub.CurHP, 0.0, "两枚 Mk 46 应能击沉鹦鹉螺号")
}

// TestHelicopterAutoReturnRearmsAndRelaunches 验证直升机燃油不足后返航、垂直降落、入库补弹并再次出动。
// 场景：把演示关潜艇移到远处避免交战；先等待两个中队 24 架全部放飞，再把离舰最远的一架燃油设为距舰距离加 3 格，它必须飞回舰尾起降位完成降落再以新机体补位。
// 预期：返航机依次进入 landing / spool_down，机体被回收后新 UID 的直升机出现在战场并重新补回机队。
// 覆盖：真实任务的自动调度、stepHeloReturn/Landing/SpoolDown 与 Recovery 链路；不依赖打击命中。
func TestHelicopterAutoReturnRearmsAndRelaunches(t *testing.T) {
	m, carrier, sub := newHelicopterMissionTest(t)
	sub.CurPos = objPos.New(220, 230)
	sub.ClearDetection()
	oldUIDs := map[string]bool{}
	for tick := 0; tick < 3000 && len(oldUIDs) < 24; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		for uid, plane := range m.state.Arena.Planes {
			if plane.IsHelicopter() {
				oldUIDs[uid] = true
			}
		}
	}
	require.Len(t, oldUIDs, 24, "两个中队的 24 架应全部放飞")
	var returningUID string
	farthest := 0.0
	for uid, plane := range m.state.Arena.Planes {
		if !plane.IsHelicopter() {
			continue
		}
		oldUIDs[uid] = true
		if distance := plane.CurPos.Distance(carrier.CurPos); distance > farthest {
			returningUID = uid
			farthest = distance
		}
	}
	farthestHelo := m.state.Arena.Planes[returningUID]
	require.NotNil(t, farthestHelo)
	farthestHelo.RemainRange = farthest + 3

	sawLanding, sawSpoolDown, sawReplacement := false, false, false
	for tick := 0; tick < 1800; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		if agent := m.heloAgents[returningUID]; agent != nil {
			sawLanding = sawLanding || agent.mode == heloModeLanding
			sawSpoolDown = sawSpoolDown || agent.mode == heloModeSpoolDown
		}
		for uid, plane := range m.state.Arena.Planes {
			if plane.IsHelicopter() && !oldUIDs[uid] {
				sawReplacement = true
			}
		}
		if sawLanding && sawSpoolDown && sawReplacement {
			break
		}
	}
	require.True(t, sawLanding, "低燃油直升机应进入舰尾起降位垂直降落")
	require.True(t, sawSpoolDown, "触地后应降转再回收入库")
	require.True(t, sawReplacement, "回收补弹后应重新放飞新的直升机")
}

// TestCarrierASWContactOnlyLaunchesAntiSubmarinePlanes 验证下潜潜艇接触只会派反潜能力机型，不会弹射普通固定翼。
// 场景：TestHelicopterASW 的鹦鹉螺号保持下潜并对玩家可见，美利坚号同时有 SH-60B 反潜直升机和固定翼战斗机/攻击机。
// 预期：自动对海筛选和显式 AttackTarget=sub 的直接攻击两条路径都不产生非直升机，并且 SH-60B 仍正常起飞；修复前按基地 HasAntiSubAircraft 放行后 TakeOff 会先选普通固定翼。
// 覆盖：先保持 AttackTarget 为空推进 30 拍，再设 carrier.AttackTarget=sub.Uid 推进 30 拍；逐拍遍历 Arena.Planes 断言没有非直升机，并记录出现过的 SH-60B。
func TestCarrierASWContactOnlyLaunchesAntiSubmarinePlanes(t *testing.T) {
	m, carrier, sub := newHelicopterMissionTest(t)
	require.True(t, sub.Submerged())
	carrier.AttackTarget = ""
	sub.MarkDetected(faction.HumanAlpha, m.SimulationTick()+36000, sub.CurPos)

	sawHelicopter := false
	assertNoFixedWing := func(stage string) {
		t.Helper()
		for _, plane := range m.state.Arena.Planes {
			if plane == nil || plane.IsHelicopter() {
				if plane != nil && plane.IsHelicopter() {
					sawHelicopter = true
				}
				continue
			}
			require.Failf(t, "unexpected fixed-wing launch", "stage=%s plane=%s target=%s", stage, plane.Name, sub.Uid)
		}
	}
	for tick := 0; tick < 30; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		assertNoFixedWing("auto-target")
	}

	carrier.AttackTarget = sub.Uid
	for tick := 0; tick < 30; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		assertNoFixedWing("direct-target")
	}
	require.True(t, sawHelicopter, "限制普通固定翼后，SH-60B 仍应正常起飞")
}

// TestHelicopterReturnLandsWithAllHelipadsBusy 验证两座起降位都在冷却时返航直升机仍直接着陆，不在舰外排队耗尽燃油。
// 场景：TestHelicopterASW 先让 4 架 SH-60B 升空，再把 TakeOffTime 改为 60 秒并把两个起降位都标记为刚占用，使 FreeHelipadIndex 在整个断言窗口内保持 -1；随后把全部在空直升机燃油压到距舰直线距离加 5 格，低于返航保留阈值但仍足以回舰。
// 预期：每架在空直升机都能在 900 拍内进入 heloModeLanding，多机允许重叠使用起降位；修复前只接受空闲位，飞机会停在等待点直到燃油耗尽而不会进入 landing。
// 覆盖：走真实自动起飞与返航链路，调用 MarkHelipadUsed(0/1) 维持无空位，逐拍检查 heloAgents 的 mode，并断言在无空位条件下全部在空机都进入着陆。
func TestHelicopterReturnLandsWithAllHelipadsBusy(t *testing.T) {
	m, carrier, _ := newHelicopterMissionTest(t)
	for tick := 0; tick < 400 && len(m.heloAgents) < 3; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
	}
	require.GreaterOrEqual(t, len(m.heloAgents), 3)

	carrier.Aircraft.TakeOffTime = 60
	require.True(t, carrier.Aircraft.MarkHelipadUsed(0))
	require.True(t, carrier.Aircraft.MarkHelipadUsed(1))
	require.Equal(t, -1, carrier.Aircraft.FreeHelipadIndex())
	anyTakeoff := func() bool {
		for _, agent := range m.heloAgents {
			if agent != nil && agent.mode == heloModeTakeoff {
				return true
			}
		}
		return false
	}
	for range 300 {
		if !anyTakeoff() {
			break
		}
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
	}
	require.False(t, anyTakeoff(), "在压低燃油前，已放飞的直升机应完成起飞动画")

	active := map[string]*objUnit.Plane{}
	for uid, plane := range m.state.Arena.Planes {
		if plane != nil && plane.IsHelicopter() && plane.CurHP > 0 {
			active[uid] = plane
			plane.RemainRange = plane.CurPos.Distance(carrier.CurPos) + 5
		}
	}
	require.GreaterOrEqual(t, len(active), 3)

	landing := map[string]bool{}
	for tick := 0; tick < 900 && len(landing) < len(active); tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		for uid := range active {
			if agent := m.heloAgents[uid]; agent != nil && agent.mode == heloModeLanding {
				landing[uid] = true
			}
		}
	}
	require.Equal(t, -1, carrier.Aircraft.FreeHelipadIndex(), "起降位应持续无空位，排除等待空位后才降落的可能")
	require.Len(t, landing, len(active), "所有返航直升机都应在无空位时直接进入着陆")
}
