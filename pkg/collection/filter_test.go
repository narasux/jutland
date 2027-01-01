package collection

import (
	"image"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// withTestShipCatalog 临时替换全局舰船表，返回后恢复，避免污染其他图鉴测试。
func withTestShipCatalog(t *testing.T) {
	t.Helper()
	previousMap, previousNames := objUnit.ShipMap, objUnit.AllShipNames
	objUnit.ShipMap = map[string]*objUnit.BattleShip{
		"us-bb": {Name: "us-bb", Nation: objUnit.NationUS, Type: objUnit.ShipTypeBattleShip, Year: 1945},
		"us-cv": {Name: "us-cv", Nation: objUnit.NationUS, Type: objUnit.ShipTypeAircraftCarrier, Year: 1944},
		"jp-bb": {Name: "jp-bb", Nation: objUnit.NationJP, Type: objUnit.ShipTypeBattleShip, Year: 1941},
	}
	objUnit.AllShipNames = []string{"us-bb", "us-cv", "jp-bb"}
	t.Cleanup(func() {
		objUnit.ShipMap, objUnit.AllShipNames = previousMap, previousNames
	})
}

// TestFilteredShipsMatchesNationAndClass 验证图鉴列表同时按国籍和舰种过滤，顺序保持配置顺序。
// 场景：玩家在收藏页选择 US + 战列舰、JP + 全部、全部 + 全部；列表不能混入其他国籍或舰种。
// 预期：US/Battleship → [us-bb]；JP/Battleship → [jp-bb]；All/All → [us-bb, us-cv, jp-bb]。
// 覆盖：替换 ShipMap/AllShipNames 后设置 CollectionUI 的 shipNation/shipClass，调用 filteredShips 比对名称。
func TestFilteredShipsMatchesNationAndClass(t *testing.T) {
	withTestShipCatalog(t)

	cases := []struct {
		name   string
		nation objUnit.Nation
		class  shipClassFilter
		want   []string
	}{
		{name: "US battleship", nation: objUnit.NationUS, class: shipClassBattleship, want: []string{"us-bb"}},
		{name: "JP battleship", nation: objUnit.NationJP, class: shipClassBattleship, want: []string{"jp-bb"}},
		{name: "all ships", nation: objUnit.NationAll, class: shipClassAll, want: []string{"us-bb", "us-cv", "jp-bb"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ui := &CollectionUI{shipNation: tc.nation, shipClass: tc.class}
			got := ui.filteredShips()
			names := make([]string, len(got))
			for i, ship := range got {
				names[i] = ship.Name
			}
			require.Equal(t, tc.want, names)
		})
	}
}

// TestMoveShipWrapsWithinFilteredList 验证左右切换在当前筛选结果内循环，并跳过不在列表中的当前舰。
// 场景：当前 us-bb，按右键到 us-cv、再按右键回到 us-bb；筛选切到 JP 后当前舰不在列表，
// 导航应从列表第一艘重新开始，而不是越界或停在空卡片。
// 预期：moveShip(1)/moveShip(1) 在 US 列表循环；切到 JP 后 moveShip(1) 落到 jp-bb；
// 空列表直接返回，curShip 保持原值。
// 覆盖：复用测试舰船表，直接调用 moveShip 并断言 curShip 与 pendingRebuild。
func TestMoveShipWrapsWithinFilteredList(t *testing.T) {
	withTestShipCatalog(t)
	ui := &CollectionUI{shipNation: objUnit.NationUS, shipClass: shipClassAll, curShip: "us-bb"}

	ui.moveShip(1)
	require.Equal(t, "us-cv", ui.curShip)
	ui.moveShip(1)
	require.Equal(t, "us-bb", ui.curShip)
	require.True(t, ui.pendingRebuild)

	ui.shipNation = objUnit.NationJP
	ui.moveShip(1)
	require.Equal(t, "jp-bb", ui.curShip)

	empty := &CollectionUI{shipNation: objUnit.NationUS, shipClass: shipClassSubmarine}
	empty.curShip = "us-bb"
	empty.moveShip(1)
	require.Equal(t, "us-bb", empty.curShip, "empty filtered list should keep the current ship")
}

// TestFilteredListsMatchHalfOpenYearRange 验证舰船与飞机列表按 [start, end) 左闭右开年份区间过滤。
// 场景：测试舰船年份为 1941/1944/1945，飞机年份为 1939/1945/2024；
// 分别设置 [1944,1945)、[1944,1946)、[1945,1946) 与零值区间（全部）。
// 预期：[1944,1945) 排除 1945 年条目；[1944,1946) 包含 1944 与 1945；[1945,1946) 只含 1945；零值返回全部。
// 覆盖：filteredShips 使用 shipYears，filteredPlanes 使用 planeYears，表驱动断言名称顺序与开区间边界。
func TestFilteredListsMatchHalfOpenYearRange(t *testing.T) {
	withTestShipCatalog(t)
	previousPlaneMap, previousPlaneNames := objUnit.PlaneMap, objUnit.AllPlaneNames
	objUnit.PlaneMap = map[string]*objUnit.Plane{
		"old-plane": {
			Name: "old-plane", Nation: objUnit.NationUS,
			Type: objUnit.PlaneTypeFighter, Year: 1939,
		},
		"ww2-plane": {
			Name: "ww2-plane", Nation: objUnit.NationUS,
			Type: objUnit.PlaneTypeFighter, Year: 1945,
		},
		"future-plane": {
			Name: "future-plane", Nation: objUnit.NationUS,
			Type: objUnit.PlaneTypeFighter, Year: 2024,
		},
	}
	objUnit.AllPlaneNames = []string{"old-plane", "ww2-plane", "future-plane"}
	t.Cleanup(func() { objUnit.PlaneMap, objUnit.AllPlaneNames = previousPlaneMap, previousPlaneNames })

	cases := []struct {
		name       string
		years      yearRange
		wantShips  []string
		wantPlanes []string
	}{
		{"1944-1945 open end", yearRange{1944, 1945}, []string{"us-cv"}, []string{}},
		{"1944-1946", yearRange{1944, 1946}, []string{"us-bb", "us-cv"}, []string{"ww2-plane"}},
		{"1945 only", yearRange{1945, 1946}, []string{"us-bb"}, []string{"ww2-plane"}},
		{"all zero range", yearRange{}, []string{"us-bb", "us-cv", "jp-bb"}, []string{
			"old-plane", "ww2-plane", "future-plane",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ui := &CollectionUI{
				shipNation:  objUnit.NationAll,
				shipClass:   shipClassAll,
				shipYears:   tc.years,
				planeNation: objUnit.NationAll,
				planeType:   planeTypeAll,
				planeYears:  tc.years,
			}
			ships := ui.filteredShips()
			shipNames := make([]string, len(ships))
			for i, ship := range ships {
				shipNames[i] = ship.Name
			}
			planes := ui.filteredPlanes()
			planeNames := make([]string, len(planes))
			for i, plane := range planes {
				planeNames[i] = plane.Name
			}
			require.Equal(t, tc.wantShips, shipNames)
			require.Equal(t, tc.wantPlanes, planeNames)
		})
	}
}

// TestYearRangeClampAndSelectorGeometry 验证年份区间保持左闭右开且拖动手柄按轴向年份映射。
// 场景：数据年份轴为 [1893, 2031)；构造区间 [1941, 1946)、越界区间 [1800, 3000) 和倒置区间 [1950, 1940)。
// 预期：越界被裁剪到轴内，倒置区间修正为至少 1 年的 [1950, 1951) 非空区间；
// 手柄 x 坐标与年份往返映射一致，界面文案显示自然的起止年份或“全部”。
// 覆盖：clampYearRange、yearSelectorGeometry.xForYear/yearAtX、yearRangeIsFull 与 collectionYearRangeLabel。
func TestYearRangeClampAndSelectorGeometry(t *testing.T) {
	const axisMin, axisMax = 1893, 2031
	require.Equal(t, yearRange{1941, 1946}, clampYearRange(1941, 1946, axisMin, axisMax))
	require.Equal(t, yearRange{1893, 2031}, clampYearRange(1800, 3000, axisMin, axisMax))
	require.Equal(t, yearRange{1950, 1951}, clampYearRange(1950, 1940, axisMin, axisMax))
	require.True(t, yearRangeIsFull(yearRange{1893, 2031}, axisMin, axisMax))
	require.True(t, yearRangeIsFull(yearRange{}, axisMin, axisMax))
	require.False(t, yearRangeIsFull(yearRange{1941, 1946}, axisMin, axisMax))

	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })
	require.Equal(t, "年份: 全部", collectionYearRangeLabel(yearRange{}, axisMin, axisMax))
	require.Equal(t, "年份: 1941-1945", collectionYearRangeLabel(yearRange{1941, 1946}, axisMin, axisMax))
	require.Equal(t, "年份: 1945", collectionYearRangeLabel(yearRange{1945, 1946}, axisMin, axisMax))

	geometry := newYearSelectorGeometry(image.Rect(10, 20, 200, 54), 1)
	require.Equal(t, geometry.trackX0, geometry.xForYear(axisMin, axisMin, axisMax))
	require.Equal(t, geometry.trackX1, geometry.xForYear(axisMax, axisMin, axisMax))
	for _, year := range []int{1893, 1941, 1945, 1946, 2030, 2031} {
		x := geometry.xForYear(year, axisMin, axisMax)
		require.Equal(t, year, geometry.yearAtX(x, axisMin, axisMax))
	}
}

// TestFilteredListsMatchHistoricalStatus 验证图鉴历史属性筛选支持全部状态并按类别提供选项。
// 场景：舰船与飞机各放入 real/incomplete/prototype/limited/paper/fictional 六种历史属性；
// 分别按空值、全部与各单一属性筛选。
// 预期：空值与 all 返回全部；real 只保留史实；prototype 只保留仅试验机；
// 舰船筛选不提供仅试验机/少量生产，飞机筛选不提供未完工；失败意味着仅史实对比池仍会混入非史实单位。
// 覆盖：历史属性筛选表驱动 8 组输入，断言 filteredShips/filteredPlanes 的名称顺序；
// 另断言舰船选项为 5 项且不含仅试验机/少量生产，飞机选项为 6 项且不含未完工。
func TestFilteredListsMatchHistoricalStatus(t *testing.T) {
	statuses := []objUnit.HistoricalStatus{
		objUnit.HistoricalStatusReal,
		objUnit.HistoricalStatusIncomplete,
		objUnit.HistoricalStatusPrototype,
		objUnit.HistoricalStatusLimited,
		objUnit.HistoricalStatusPaper,
		objUnit.HistoricalStatusFictional,
	}
	previousShipMap, previousShipNames := objUnit.ShipMap, objUnit.AllShipNames
	previousPlaneMap, previousPlaneNames := objUnit.PlaneMap, objUnit.AllPlaneNames
	objUnit.ShipMap = map[string]*objUnit.BattleShip{}
	objUnit.PlaneMap = map[string]*objUnit.Plane{}
	shipNames := make([]string, 0, len(statuses))
	planeNames := make([]string, 0, len(statuses))
	for _, status := range statuses {
		shipName := string(status) + "-ship"
		planeName := string(status) + "-plane"
		objUnit.ShipMap[shipName] = &objUnit.BattleShip{
			Name: shipName, Nation: objUnit.NationUS, Type: objUnit.ShipTypeBattleShip,
			Year: 1944, Historical: status,
		}
		objUnit.PlaneMap[planeName] = &objUnit.Plane{
			Name: planeName, Nation: objUnit.NationUS, Type: objUnit.PlaneTypeFighter,
			Year: 1944, Historical: status,
		}
		shipNames = append(shipNames, shipName)
		planeNames = append(planeNames, planeName)
	}
	objUnit.AllShipNames, objUnit.AllPlaneNames = append(
		[]string(nil),
		shipNames...,
	), append(
		[]string(nil),
		planeNames...,
	)
	t.Cleanup(func() {
		objUnit.ShipMap, objUnit.AllShipNames = previousShipMap, previousShipNames
		objUnit.PlaneMap, objUnit.AllPlaneNames = previousPlaneMap, previousPlaneNames
	})
	cases := []struct {
		name       string
		filter     historicalFilter
		wantShips  []string
		wantPlanes []string
	}{
		{"zero value", "", append([]string(nil), shipNames...), append([]string(nil), planeNames...)},
		{"all", historicalFilterAll, append([]string(nil), shipNames...), append([]string(nil), planeNames...)},
		{"real", historicalFilterReal, []string{"real-ship"}, []string{"real-plane"}},
		{"incomplete", historicalFilterIncomplete, []string{"incomplete-ship"}, []string{"incomplete-plane"}},
		{"prototype", historicalFilterPrototype, []string{"prototype-ship"}, []string{"prototype-plane"}},
		{"limited", historicalFilterLimited, []string{"limited-ship"}, []string{"limited-plane"}},
		{"paper", historicalFilterPaper, []string{"paper-ship"}, []string{"paper-plane"}},
		{"fictional", historicalFilterFictional, []string{"fictional-ship"}, []string{"fictional-plane"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ui := &CollectionUI{
				shipNation: objUnit.NationAll, shipClass: shipClassAll, shipHistorical: tc.filter,
				planeNation: objUnit.NationAll, planeType: planeTypeAll, planeHistorical: tc.filter,
			}
			shipNames := make([]string, 0, len(tc.wantShips))
			for _, ship := range ui.filteredShips() {
				shipNames = append(shipNames, ship.Name)
			}
			planeNames := make([]string, 0, len(tc.wantPlanes))
			for _, plane := range ui.filteredPlanes() {
				planeNames = append(planeNames, plane.Name)
			}
			require.Equal(t, tc.wantShips, shipNames)
			require.Equal(t, tc.wantPlanes, planeNames)
		})
	}
	for _, filter := range []historicalFilter{
		historicalFilterAll, historicalFilterReal, historicalFilterPrototype,
		historicalFilterLimited, historicalFilterPaper, historicalFilterFictional,
	} {
		require.Contains(t, planeHistoricalFilters, filter)
	}
	require.Len(t, planeHistoricalFilters, 6)
	require.NotContains(t, planeHistoricalFilters, historicalFilterIncomplete)
	for _, filter := range []historicalFilter{
		historicalFilterAll, historicalFilterReal, historicalFilterIncomplete,
		historicalFilterPaper, historicalFilterFictional,
	} {
		require.Contains(t, shipHistoricalFilters, filter)
	}
	require.Len(t, shipHistoricalFilters, 5)
	require.NotContains(t, shipHistoricalFilters, historicalFilterPrototype)
	require.NotContains(t, shipHistoricalFilters, historicalFilterLimited)
}
