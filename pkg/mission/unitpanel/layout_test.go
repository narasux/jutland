package unitpanel

import (
	"testing"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// TestVerticalSectionsStackInsideRegion 验证单舰的 Header/Visual/Info/Systems 自上而下堆叠、不重叠且不越宽。
// 场景：右侧单位面板只有 280px 宽，战列舰同时有侧视图、基础信息与系统区三块内容。
// 预期：Header.X≥0 且右缘≤280，各非空分区 Y≥上一分区底、X 在界内，contentHeight>0；失败意味着分区重叠或溢出。
// 覆盖：region(100,50,280,420)、bismarck（1000/900）选中聚焦，updateWithPointer + calcLayout 后遍历四分区。
func TestVerticalSectionsStackInsideRegion(t *testing.T) {
	region := Rect{X: 100, Y: 50, W: 280, H: 420}
	ms := &state.MissionState{
		Core: state.MissionCoreState{MissionStatus: state.MissionRunning},
		View: state.MissionViewState{Layout: layout.ScreenLayout{Width: 1280, Height: 720}},
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				"ship": {Uid: "ship", Name: "bismarck", Type: objUnit.ShipTypeBattleShip, TotalHP: 1000, CurHP: 900},
			},
			Planes: map[string]*objUnit.Plane{},
		},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
	}
	panel := New()
	panel.updateWithPointer(ms, region, 0, pointerInput{})
	panel.layout = panel.calcLayout(ms, region, 0)

	if panel.layout.Header.X < 0 || panel.layout.Header.X+panel.layout.Header.W > region.W {
		t.Fatalf("header overflows region width: %+v", panel.layout.Header)
	}
	// 分区自上而下堆叠，不应重叠，也不应超出视口宽度。
	var prev float64 = -1
	for _, s := range []Rect{panel.layout.Header, panel.layout.Visual, panel.layout.Info, panel.layout.Systems} {
		if s.H == 0 {
			continue
		}
		if s.Y < prev {
			t.Fatalf("sections overlap: prev bottom %v, section %+v", prev, s)
		}
		prev = s.Y + s.H
		if s.X < 0 || s.X+s.W > region.W {
			t.Fatalf("section %+v overflows region width %v", s, region.W)
		}
	}
	if panel.layout.contentHeight <= 0 {
		t.Fatalf("content height = %v, want positive", panel.layout.contentHeight)
	}
}

// TestScrollOffsetShiftsSections 验证滚动偏移会把整个内容区上移，Header/Visual 都会移出视口顶部。
// 场景：region(0,0,280,360)、scrollY=80，singleShipState 选中并聚焦 bismarck（战列舰，带视图区与基础信息）。
// 预期：Header.Y=contentPad(14)-80=-66，Visual.Y 在其下方继续上移，两者都小于 0，说明 -scrollY 统一作用到所有分区；失败意味着滚动只移动部分分区或完全没生效。
// 覆盖：直接 calcLayout(ms, region, 80)（绕过 ensureLayout 缓存），断言两分区 Y<0。
func TestScrollOffsetShiftsSections(t *testing.T) {
	region := Rect{X: 0, Y: 0, W: 280, H: 360}
	ms := singleShipState()
	panel := New()
	panel.layout = panel.calcLayout(ms, region, 80)
	if panel.layout.Header.Y >= 0 {
		t.Fatalf("header did not shift up by scroll: Y=%v", panel.layout.Header.Y)
	}
	if panel.layout.Visual.Y >= 0 {
		t.Fatalf("visual did not shift up by scroll: Y=%v", panel.layout.Visual.Y)
	}
}

// TestFiveWeaponRowsFitSystemsColumn 验证装备全部 5 种武器的战列舰，每行武器开关都落在 Systems 分区内。
// 场景：Bismarck 同时有主炮/副炮/防空/鱼雷/火箭共 5 行；高度算错时最后一行会越界点不到。
// 预期：index 0–4 的 weaponToggleRect 均被 layout.Systems 包含；失败意味着武器开关越界、命中检测失效。
// 覆盖：fullWeaponState 五类武器各 1 门，region(0,0,280,480)，循环 5 行用 assertRectInside 检查四边。
func TestFiveWeaponRowsFitSystemsColumn(t *testing.T) {
	ms := fullWeaponState()
	panel := New()
	region := Rect{X: 0, Y: 0, W: 280, H: 480}
	panel.updateWithPointer(ms, region, 0, pointerInput{})
	panel.layout = panel.calcLayout(ms, region, 0)
	for index := range len(panel.weaponGroups) {
		assertRectInside(t, panel.weaponToggleRect(index), panel.layout.Systems)
	}
}

func assertRectInside(t *testing.T, inner, outer Rect) {
	t.Helper()
	if inner.X < outer.X || inner.Y < outer.Y ||
		inner.X+inner.W > outer.X+outer.W || inner.Y+inner.H > outer.Y+outer.H {
		t.Fatalf("rect %+v is outside %+v", inner, outer)
	}
}

// TestSystemsTabsInsetAndEmptyTextBelowTabs 验证系统分区的页签不贴卡片边界，空状态文案落在页签下方。
// 场景：航母未搭载舰载机（航空页无数据行）与无武装战列舰（武器页无数据行），系统分区只有页签条和空状态文案；旧的纵向居中会把文案画到页签上。
// 预期：两个页签左右/上边距均不小于 systemTabPad，页签底边不高于 systemsBodyRect 顶边；空状态区域高度为正且整体在 Systems 内；失败意味着页签压住描边或文案再次与页签重叠。
// 覆盖：表驱动「航母空航空」「战列舰空武器」两种状态，updateWithPointer 后断言 tabRects 与 systemsBodyRect 的四边关系。
func TestSystemsTabsInsetAndEmptyTextBelowTabs(t *testing.T) {
	cases := []struct {
		name string
		ship *objUnit.BattleShip
	}{
		{"carrier-empty-aircraft", &objUnit.BattleShip{
			Uid: "ship", Name: "essex", Type: objUnit.ShipTypeAircraftCarrier,
			TotalHP: 1000, CurHP: 1000,
		}},
		{"battleship-empty-weapons", &objUnit.BattleShip{
			Uid: "ship", Name: "bismarck", Type: objUnit.ShipTypeBattleShip,
			TotalHP: 1000, CurHP: 1000,
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ms := &state.MissionState{
				Core: state.MissionCoreState{MissionStatus: state.MissionRunning},
				View: state.MissionViewState{Layout: layout.ScreenLayout{Width: 1280, Height: 720}},
				Arena: state.MissionArenaState{
					Ships:  map[string]*objUnit.BattleShip{"ship": testCase.ship},
					Planes: map[string]*objUnit.Plane{},
				},
				Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
			}
			panel := New()
			panel.updateWithPointer(ms, Rect{X: 0, Y: 0, W: 280, H: 420}, 0, pointerInput{})

			systems := panel.layout.Systems
			body := panel.systemsBodyRect()
			if body.H <= 0 || body.Y+body.H > systems.Y+systems.H {
				t.Fatalf("empty body %+v is outside systems %+v", body, systems)
			}
			weaponTab, aircraftTab := panel.tabRects()
			for _, tab := range []Rect{weaponTab, aircraftTab} {
				assertRectInside(t, tab, systems)
				if tab.X < systems.X+systemTabPad || tab.Y < systems.Y+systemTabPad {
					t.Fatalf("tab %+v is flush with systems border %+v", tab, systems)
				}
				if tab.Y+tab.H > body.Y {
					t.Fatalf("tab %+v overlaps empty body %+v", tab, body)
				}
			}
		})
	}
}

// TestInfoGroupsFitInfoColumn 验证单舰信息分组只压成一节、行高可读，且「→」居中按钮落在 Info 分区内。
// 场景：bismarck 选中并聚焦，TotalHP 10000/CurHP 8200、MaxSpeed 0.05、CurSpeed 0.035、航向 65°、AttackTarget=target；信息行需与右侧目标按钮共处在
// 280×420 面板。
// 预期：shipGroups 只返回 1 个紧凑分组；infoGroupLayout 的 lineH 落在 [10,24]（实际 infoLineH=17）；hasTarget=true 且 targetButtonRect
// 完全包含在 layout.Info 内，按钮高度不超过单行高度减 2（旧实现 20px 高会顶到上下两行）；失败意味着行高被压扁、按钮越界点不到或箭头再次压到相邻数字。
// 覆盖：updateWithPointer + calcLayout 后断言分组数、行高区间、hasTarget 与按钮高度，再用 assertRectInside 检查按钮四边。
func TestInfoGroupsFitInfoColumn(t *testing.T) {
	ms := &state.MissionState{
		Core: state.MissionCoreState{MissionStatus: state.MissionRunning},
		View: state.MissionViewState{Layout: layout.ScreenLayout{Width: 1280, Height: 720}},
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				"ship": {
					Uid: "ship", Name: "bismarck", Type: objUnit.ShipTypeBattleShip,
					TotalHP: 10_000, CurHP: 8_200, MaxSpeed: 0.05, CurSpeed: 0.035,
					CurRotation: 65, AttackTarget: "target",
				},
				"target": {Uid: "target", Name: "hood", CurHP: 1},
			},
			Planes: map[string]*objUnit.Plane{},
		},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
	}
	panel := New()
	region := Rect{X: 0, Y: 0, W: 280, H: 420}
	panel.updateWithPointer(ms, region, 0, pointerInput{})
	panel.layout = panel.calcLayout(ms, region, 0)

	groups := panel.shipGroups(ms, ms.Arena.Ships["ship"])
	if len(groups) != 1 {
		t.Fatalf("single-ship info groups = %d, want 1 compact section", len(groups))
	}
	content := panel.infoGroupLayout(panel.layout.Info, groups)
	if content.lineH < 10 || content.lineH > 24 {
		t.Fatalf("info line height = %.1f, want within [10,24]", content.lineH)
	}

	if !panel.hasTarget {
		t.Fatal("attack-target ship should expose the center-target button")
	}
	button := panel.targetButtonRect()
	assertRectInside(t, button, panel.layout.Info)
	if button.H > content.lineH-2 {
		t.Fatalf("target button height = %.1f, want <= %.1f to stay inside one row", button.H, content.lineH-2)
	}
}

// TestFleetGroupIsSingleSection 验证多选舰队只汇总成一个分组节，便于阅读。
// 场景：选中 bismarck 与 essex 两艘、聚焦 bismarck；buildInfoGroups 在 len(ships)>1 时走 fleetGroup 汇总卡，而不是逐舰展开。
// 预期：只返回 1 个分组，items 恰 4 项（名称、总数、平均 HP、平均航速）；失败意味着舰队信息被拆成多节或汇总字段丢失。
// 覆盖：构造两舰 Arena 并选中后，直接调用 buildInfoGroups(ms, [a,b])，断言分组数与 items 长度。
func TestFleetGroupIsSingleSection(t *testing.T) {
	ms := &state.MissionState{
		Core: state.MissionCoreState{MissionStatus: state.MissionRunning},
		View: state.MissionViewState{Layout: layout.ScreenLayout{Width: 1280, Height: 720}},
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				"a": {Uid: "a", Name: "bismarck", Type: objUnit.ShipTypeBattleShip, TotalHP: 100, CurHP: 80},
				"b": {Uid: "b", Name: "essex", Type: objUnit.ShipTypeAircraftCarrier, TotalHP: 100, CurHP: 90},
			},
			Planes: map[string]*objUnit.Plane{},
		},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"a", "b"}, FocusedShipUid: "a"},
	}
	panel := New()
	panel.updateWithPointer(ms, Rect{X: 0, Y: 0, W: 280, H: 480}, 0, pointerInput{})
	groups := panel.buildInfoGroups(ms, []*objUnit.BattleShip{ms.Arena.Ships["a"], ms.Arena.Ships["b"]})
	if len(groups) != 1 {
		t.Fatalf("fleet info groups = %d, want 1 summary section", len(groups))
	}
	if len(groups[0].items) != 4 {
		t.Fatalf("fleet summary items = %d, want 4", len(groups[0].items))
	}
}

// singleShipState 返回一艘选中单舰的测试状态。
func singleShipState() *state.MissionState {
	return &state.MissionState{
		Core:        state.MissionCoreState{MissionStatus: state.MissionRunning},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{
				"ship": {
					Uid:     "ship",
					Name:    "bismarck",
					Type:    objUnit.ShipTypeBattleShip,
					TotalHP: 10_000,
					CurHP:   8_200,
				},
			},
			Planes: map[string]*objUnit.Plane{},
		},
	}
}

// TestMainGunGroupUsesModelRowHeight 验证同型号主炮合并为一条型号行并计入布局高度。
// 场景：3 门同型号双舷主炮（战列舰常见布局），应合并为一行并画竖直装填条。
// 预期：MountCount=1、sideCount=1，weaponGroupHeight = weaponGroupHeaderH + weaponGunRowH；
// 失败意味着主炮仍按多门各占一行或高度没有为型号行留出空间。
// 覆盖：用 3 门同型号同射界主炮构造单选状态，updateWithPointer 后取主炮分组断言行数与高度。
func TestMainGunGroupUsesModelRowHeight(t *testing.T) {
	seat := objUnit.FiringArc{Start: 180, End: 360}
	star := objUnit.FiringArc{Start: 0, End: 180}
	gun := func(pos float64) *objUnit.Gun {
		return &objUnit.Gun{
			Name: "GER/380/52/2/SKC34", PosPercent: pos,
			LeftFiringArc: seat, RightFiringArc: star,
		}
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "bismarck", Type: objUnit.ShipTypeBattleShip,
		TotalHP: 1000, CurHP: 900,
		Weapon: objUnit.ShipWeapon{
			MainGuns: []*objUnit.Gun{gun(0.55), gun(0.4), gun(-0.55)},
		},
	}
	ms := &state.MissionState{
		Core:        state.MissionCoreState{MissionStatus: state.MissionRunning},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{"ship": ship},
			Planes: map[string]*objUnit.Plane{},
		},
	}
	panel := New()
	panel.updateWithPointer(ms, Rect{X: 0, Y: 0, W: 280, H: 480}, 0, pointerInput{})
	group := panel.weaponGroups[0]
	if group.MountCount != 1 || group.sideCount != 1 {
		t.Fatalf("group = %+v, want one row on one side", group)
	}
	want := weaponGroupHeaderH + weaponGunRowH
	if got := panel.weaponGroupHeight(group); got != want {
		t.Fatalf("group height = %.1f, want %.1f", got, want)
	}
}

// TestRocketGroupHeightAddsOneRowPerModel 验证火箭炮按型号行计高，而不是继续沿用 34px 汇总行。
// 场景：九江式 5 座 50 管对舰火箭 + 2 座 5 发反潜火箭，两种型号各占一行；
// 若高度仍按汇总行算，第二行会画到下一个武器分组上。
// 预期：weaponGroupHeight = weaponGroupHeaderH + 2×weaponRocketRowH（22+36=58）；
// 失败意味着布局高度与 drawRocketTypeRows 的行数不一致。
// 覆盖：构造两种型号的火箭，buildWeaponSnapshot 后取火箭组，断言 weaponGroupHeight 的具体值。
func TestRocketGroupHeightAddsOneRowPerModel(t *testing.T) {
	rockets := make([]*objUnit.RocketLauncher, 0, 7)
	for range 5 {
		rockets = append(rockets, &objUnit.RocketLauncher{
			Name: "CN/122/50", RocketCount: 50, AntiShip: true,
		})
	}
	for range 2 {
		rockets = append(rockets, &objUnit.RocketLauncher{
			Name: "CN/250/5/Type65", RocketCount: 5, AntiSubmarine: true,
		})
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "jiujiang", CurHP: 1,
		Weapon: objUnit.ShipWeapon{Rockets: rockets},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 0)

	group := panel.weaponGroups[0]
	if group.MountCount != 2 {
		t.Fatalf("rocket model rows = %d, want 2", group.MountCount)
	}
	want := weaponGroupHeaderH + 2*weaponRocketRowH
	if got := panel.weaponGroupHeight(group); got != want {
		t.Fatalf("rocket group height = %.1f, want %.1f", got, want)
	}
}

// TestDetailedWeaponGroupsFitSystemsColumn 验证逐炮位/逐发射架展开后，每个分组标题和内容都在 Systems 分区内。
// 场景：一艘舰装备 4 门左右分舷主炮、14 门左右分舷副炮、22 门防空炮、4 座导弹，面板宽 280。
// 预期：主炮/副炮/导弹组 detail=true、防空组保持汇总；所有分组开关 rect 含于 Systems，且分区高度等于 weaponsHeight；失败意味着高度算短或明细越界。
// 覆盖：fullDetailWeaponState 构造五类武器（含分舷射界与导弹角色），updateWithPointer 后遍历分组断言。
func TestDetailedWeaponGroupsFitSystemsColumn(t *testing.T) {
	ms := fullDetailWeaponState()
	panel := New()
	region := Rect{X: 0, Y: 0, W: 280, H: 560}
	panel.updateWithPointer(ms, region, 0, pointerInput{})

	if len(panel.weaponGroups) != 4 {
		t.Fatalf("groups = %d, want 4", len(panel.weaponGroups))
	}
	for index, group := range panel.weaponGroups {
		// 主炮/副炮/防空炮（按型号）/导弹都展开明细；本用例未装备鱼雷/火箭。
		if !group.detail {
			t.Fatalf("group %v detail = false, want detail rows", group.Type)
		}
		assertRectInside(t, panel.weaponToggleRect(index), panel.layout.Systems)
		top := panel.weaponGroupTop(index)
		bottom := top + panel.weaponGroupHeight(group)
		if bottom > panel.layout.Systems.Y+panel.layout.Systems.H {
			t.Fatalf(
				"group %v bottom %.1f outside systems bottom %.1f",
				group.Type,
				bottom,
				panel.layout.Systems.Y+panel.layout.Systems.H,
			)
		}
	}
	if got, want := panel.layout.Systems.H, panel.weaponsHeight(); got != want {
		t.Fatalf("systems height = %.1f, want %.1f", got, want)
	}
}

// TestMultiSelectWeaponSectionIsCompact 验证多选舰队时武器区只排开关网格，不再为装填进度留高度。
// 场景：选中两艘舰（多选不展示装填进度），主炮/副炮/防空/鱼雷/导弹应压成开关网格，
// 280 宽面板按中文短标签应能排成至少 2 列，而不是每类占一整行。
// 预期：分组全部 switchOnly；列数 ≥2 且每格开关矩形互不重叠、都在 Systems 内；
// Systems 高度 = 页签 + 全部武器行 + 网格行数高度；失败意味着还在按单列/汇总行留高度。
// 覆盖：两艘带多种武器的舰，updateWithPointer 后断言 switchOnly、weaponSwitchColumns、
// weaponSwitchGridHeight 高度公式，以及各分组 weaponToggleRect 的落点与不重叠。
func TestMultiSelectWeaponSectionIsCompact(t *testing.T) {
	first := &objUnit.BattleShip{
		Uid: "a", Name: "bismarck", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			MainGuns:         []*objUnit.Gun{{ReloadTime: 3}},
			SecondaryGuns:    []*objUnit.Gun{{ReloadTime: 3}},
			AntiAircraftGuns: []*objUnit.Gun{{ReloadTime: 1}},
			Torpedoes:        []*objUnit.TorpedoLauncher{{ReloadTime: 10}},
			Missiles:         []*objUnit.MissileLauncher{{BulletCount: 2, AntiAircraft: true}},
		},
	}
	second := &objUnit.BattleShip{
		Uid: "b", Name: "essex", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			MainGuns:         []*objUnit.Gun{{ReloadTime: 3}},
			AntiAircraftGuns: []*objUnit.Gun{{ReloadTime: 1}},
		},
	}
	ms := &state.MissionState{
		Core:        state.MissionCoreState{MissionStatus: state.MissionRunning},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"a", "b"}, FocusedShipUid: "a"},
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{"a": first, "b": second},
			Planes: map[string]*objUnit.Plane{},
		},
	}
	panel := New()
	panel.updateWithPointer(ms, Rect{X: 0, Y: 0, W: 280, H: 480}, 0, pointerInput{})

	if len(panel.weaponGroups) != 5 {
		t.Fatalf("groups = %d, want 5", len(panel.weaponGroups))
	}
	for _, group := range panel.weaponGroups {
		if !group.switchOnly {
			t.Fatalf("group %v switchOnly = false, want true for multi-select", group.Type)
		}
	}
	columns := panel.weaponSwitchColumns(panel.layout.Systems.W)
	if columns < 1 || columns > 3 {
		t.Fatalf("columns = %d, want 1..3", columns)
	}
	if rows := (len(panel.weaponGroups) + columns - 1) / columns; columns > 1 && rows >= len(panel.weaponGroups) {
		t.Fatalf("columns = %d, rows = %d, grid did not compress groups", columns, rows)
	}
	if narrow := panel.weaponSwitchColumns(60); narrow != 1 {
		t.Fatalf("narrow columns = %d, want 1", narrow)
	}
	rows := (len(panel.weaponGroups) + columns - 1) / columns
	want := systemTabPad + systemTabH + weaponListTop + weaponSwitchGridHeight(rows) + weaponListBottomPad
	if got := panel.layout.Systems.H; got != want {
		t.Fatalf("systems height = %.1f, want %.1f (columns=%d rows=%d)", got, want, columns, rows)
	}
	systems := panel.layout.Systems
	seen := make([]Rect, 0, len(panel.weaponGroups))
	for index := range panel.weaponGroups {
		toggle := panel.weaponToggleRect(index)
		if toggle.X < systems.X || toggle.Y < systems.Y ||
			toggle.X+toggle.W > systems.X+systems.W || toggle.Y+toggle.H > systems.Y+systems.H {
			t.Fatalf("toggle %d = %+v outside systems %+v", index, toggle, systems)
		}
		for _, other := range seen {
			if toggle.X < other.X+other.W && other.X < toggle.X+toggle.W &&
				toggle.Y < other.Y+other.H && other.Y < toggle.Y+toggle.H {
				t.Fatalf("toggle %d = %+v overlaps %+v", index, toggle, other)
			}
		}
		seen = append(seen, toggle)
	}
}

// fullDetailWeaponState 返回一艘同时装备主炮/副炮/防空炮/导弹的战舰，用于验证明细分组的布局。
func fullDetailWeaponState() *state.MissionState {
	port := objUnit.FiringArc{Start: 180, End: 360}
	star := objUnit.FiringArc{Start: 0, End: 180}
	empty := objUnit.FiringArc{}
	gun := func(pos float64, left, right objUnit.FiringArc) *objUnit.Gun {
		return &objUnit.Gun{PosPercent: pos, LeftFiringArc: left, RightFiringArc: right, ReloadTime: 3}
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "bismarck", Type: objUnit.ShipTypeBattleShip,
		TotalHP: 10_000, CurHP: 9_000,
		Weapon: objUnit.ShipWeapon{
			MainGuns: []*objUnit.Gun{
				gun(0.55, port, empty), gun(0.4, port, empty),
				gun(-0.45, empty, star), gun(-0.6, empty, star),
			},
			SecondaryGuns: []*objUnit.Gun{
				gun(0.23, port, empty), gun(0.23, empty, star),
				gun(0.15, port, empty), gun(0.15, empty, star),
				gun(0.05, port, empty), gun(0.05, empty, star),
				gun(-0.05, port, empty), gun(-0.05, empty, star),
				gun(-0.12, port, empty), gun(-0.12, empty, star),
				gun(-0.2, port, empty), gun(-0.2, empty, star),
				gun(-0.25, port, empty), gun(-0.25, empty, star),
			},
			AntiAircraftGuns: []*objUnit.Gun{gun(0.1, port, star), gun(-0.1, port, star)},
			Missiles: []*objUnit.MissileLauncher{
				{BulletName: "US/MSL/1962/RIM-2D", BulletCount: 2, AntiAircraft: true, PosPercent: 0.4},
				{BulletName: "US/MSL/1959/RIM-8G", BulletCount: 2, AntiAircraft: true, PosPercent: -0.6},
				{BulletName: "US/MSL/1961/ASROC", BulletCount: 8, AntiSubmarine: true, PosPercent: 0},
			},
		},
	}
	return &state.MissionState{
		Core:        state.MissionCoreState{MissionStatus: state.MissionRunning},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{"ship": ship},
			Planes: map[string]*objUnit.Plane{},
		},
	}
}

// fullWeaponState 返回装备全部五种武器类型的战舰状态，用于验证武器行都在系统分区内。
func fullWeaponState() *state.MissionState {
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "bismarck", Type: objUnit.ShipTypeBattleShip,
		TotalHP: 10_000, CurHP: 9_000,
		Weapon: objUnit.ShipWeapon{
			MainGuns:         []*objUnit.Gun{{ReloadTime: 1}},
			SecondaryGuns:    []*objUnit.Gun{{ReloadTime: 1}},
			AntiAircraftGuns: []*objUnit.Gun{{ReloadTime: 1}},
			Torpedoes:        []*objUnit.TorpedoLauncher{{ReloadTime: 1}},
			Rockets:          []*objUnit.RocketLauncher{{ReloadTime: 1}},
		},
	}
	return &state.MissionState{
		Core:        state.MissionCoreState{MissionStatus: state.MissionRunning},
		Interaction: state.MissionInteractionState{SelectedShips: []string{"ship"}, FocusedShipUid: "ship"},
		UI:          state.MissionUIState{},
		Arena: state.MissionArenaState{
			Ships:  map[string]*objUnit.BattleShip{"ship": ship},
			Planes: map[string]*objUnit.Plane{},
		},
	}
}

// TestMissileMountHeightWrapsSixteenPipsPerRow 验证弹仓明细行按每行 16 格（两个八联装单元）换行。
// 场景：054A 的 32 单元 VLS 沿用单行行高时，32 个格子会挤成一条长条并压到型号文字；
// 改成每行 16 格后，9–16 格的弹仓也要把格子排到文字下方另起一行，行高必须随行数增长，
// 否则格子会画到下一座发射架的行里。混装垂发要在总余弹行下方逐型分组（每型一行），
// 格子再整体下移，行高必须算上这些分组行。
// 预期：8 格及以下沿用 19px 单行；9/16 格一行 = 20+11；17/24/32 格两行 = 20+22；
// 128 格八行 = 20+88；56 格混装三型 = 20+3×13+4×11。
// 覆盖：对 2/8/9/16/17/24/32/128 八种容量与 56 格三型混装直接调用 missileMountHeight，
// 断言具体行高，并覆盖 8→9 格（单行转多行）、16→17 格（一行转两行）与混装分组三个边界。
func TestMissileMountHeightWrapsSixteenPipsPerRow(t *testing.T) {
	cases := []struct {
		name  string
		mount weaponMountRow
		want  float64
	}{
		{"2", weaponMountRow{capacity: 2}, weaponMissileRowH},
		{"8", weaponMountRow{capacity: 8}, weaponMissileRowH},
		{"9", weaponMountRow{capacity: 9}, missilePipTextH + missilePipPitchY},
		{"16", weaponMountRow{capacity: 16}, missilePipTextH + missilePipPitchY},
		{"17", weaponMountRow{capacity: 17}, missilePipTextH + 2*missilePipPitchY},
		{"24", weaponMountRow{capacity: 24}, missilePipTextH + 2*missilePipPitchY},
		{"32", weaponMountRow{capacity: 32}, missilePipTextH + 2*missilePipPitchY},
		{"128", weaponMountRow{capacity: 128}, missilePipTextH + 8*missilePipPitchY},
		{
			"56-mixed",
			weaponMountRow{capacity: 56, loadout: make([]missileLoadoutRow, 3)},
			missilePipTextH + 3*missileLoadoutLineH + 4*missilePipPitchY,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := missileMountHeight(tc.mount); got != tc.want {
				t.Fatalf("missileMountHeight(%s) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

// TestMissileMountHeightCountsPhysicalCells 验证一坑多弹按物理单元数而不是弹药数决定格子行数。
// 场景：ESSM 弹仓容量 288 发、配置 72 个物理单元（每格 4 发），旧逻辑按 288 个格子排 18 行，面板被无谓撑高；
// 未配置 cellCount 的发射架仍按一弹一格。
// 预期：capacity=288、cellCount=72 时 pipCells()=72、行高 20+5×11；capacity=288、cellCount=0 时 pipCells()=288、行高 20+18×11；
// 失败意味着格子仍按弹药数绘制或物理单元数被忽略。
// 覆盖：直接调用 weaponMountRow.pipCells 与 missileMountHeight，对比配置和省略 cellCount 两种排版。
func TestMissileMountHeightCountsPhysicalCells(t *testing.T) {
	packed := weaponMountRow{capacity: 288, cellCount: 72}
	if got := packed.pipCells(); got != 72 {
		t.Fatalf("packed pipCells = %d, want 72", got)
	}
	if got, want := missileMountHeight(packed), missilePipTextH+5*missilePipPitchY; got != want {
		t.Fatalf("packed height = %v, want %v", got, want)
	}
	plain := weaponMountRow{capacity: 288}
	if got := plain.pipCells(); got != 288 {
		t.Fatalf("plain pipCells = %d, want 288", got)
	}
	if got, want := missileMountHeight(plain), missilePipTextH+18*missilePipPitchY; got != want {
		t.Fatalf("plain height = %v, want %v", got, want)
	}
}

// TestMissilePipGroupGapSplitsEveryEightCells 验证弹仓格子每行 16 格、两个八联装单元之间空出一格。
// 场景：格子按固定步距排布，若组间不留空，16 格会连成一条长条，玩家分不清两个装填单元；
// 组间距必须比常规格距多出正好一格（missilePipPitchX），行宽也按此计算才能和余弹文本右对齐。
// 预期：第 7 格偏移 7 个步距，第 8 格偏移 8 个步距再加一格空位；16 格行宽等于最后一格右缘，
// 即 missilePipOffsetX(15)+missilePipW。
// 覆盖：断言 offset(7)、offset(8) 与 gap 的具体数值，以及 missilePipRowWidth(16) 与右缘一致。
func TestMissilePipGroupGapSplitsEveryEightCells(t *testing.T) {
	if missilePipGroupGap != missilePipPitchX {
		t.Fatalf("missilePipGroupGap = %v, want one cell %v", missilePipGroupGap, missilePipPitchX)
	}
	if got, want := missilePipOffsetX(7), 7*missilePipPitchX; got != want {
		t.Fatalf("missilePipOffsetX(7) = %v, want %v", got, want)
	}
	if got, want := missilePipOffsetX(8), 8*missilePipPitchX+missilePipGroupGap; got != want {
		t.Fatalf("missilePipOffsetX(8) = %v, want %v", got, want)
	}
	if got, want := missilePipRowWidth(16), missilePipOffsetX(15)+missilePipW; got != want {
		t.Fatalf("missilePipRowWidth(16) = %v, want %v", got, want)
	}
}
