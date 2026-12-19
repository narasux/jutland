package unitpanel

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestWeaponGroupsHideUnequippedAndReportMixedState 验证武器分组只为实际装备的类型生成，并按启用/禁用给出混合态。
// 场景：两舰都装主炮但 b 关闭主炮；只有 a 装鱼雷且已关闭；未装备的类型不应出现在控制列表。
// 预期：仅主炮、鱼雷 2 组，Toggle 分别为 mixed、disabled；失败意味着未装备类型混入或状态判断错。
// 覆盖：panelTestState 构造 a（主炮+禁用鱼雷）、b（主炮+禁用主炮），buildWeaponSnapshot 断言行与状态。
func TestWeaponGroupsHideUnequippedAndReportMixedState(t *testing.T) {
	first := &objUnit.BattleShip{
		Uid: "a",
		Weapon: objUnit.ShipWeapon{
			MainGuns:        []*objUnit.Gun{{ReloadStartTick: 0, ReloadTime: 1}},
			Torpedoes:       []*objUnit.TorpedoLauncher{{ReloadStartTick: 0, ReloadTime: 1}},
			TorpedoDisabled: true,
		},
		CurHP: 1,
	}
	second := &objUnit.BattleShip{
		Uid: "b",
		Weapon: objUnit.ShipWeapon{
			MainGuns:        []*objUnit.Gun{{ReloadStartTick: 0, ReloadTime: 1}},
			MainGunDisabled: true,
		},
		CurHP: 1,
	}
	missionState := panelTestState(first, second)
	panel := New()
	panel.buildWeaponSnapshot(missionState, 10_000)

	groups := panel.weaponGroups
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want only main guns and torpedoes", len(groups))
	}
	if groups[0].Type != objUnit.WeaponTypeMainGun || groups[0].Toggle != toggleMixed {
		t.Fatalf("main gun group = %+v", groups[0])
	}
	if groups[1].Type != objUnit.WeaponTypeTorpedo || groups[1].Toggle != toggleDisabled {
		t.Fatalf("torpedo group = %+v", groups[1])
	}
	if groups[0].detail || groups[1].detail {
		t.Fatal("multi-ship selection must stay on summary rows")
	}
	for _, group := range groups {
		if !group.switchOnly {
			t.Fatalf("multi-ship group %v = %+v, want switch-only row", group.Type, group)
		}
	}
}

// TestWeaponMountSidesAndSteps 验证单舰主炮按型号与舷别聚合成行，并把装填进度量化为 8 档。
// 场景：4 门同型号主炮，2 门只能射左舷、2 门只能射右舷；左舷一门开火后装填到一半（tick 100 开火、装填 1s、now=130）。
// 预期：detail=true、MountCount=2、sideCount=2，先左舷后右舷；两行 capacity=2，左舷 rounds=1、ready=false、steps=4，
// 右舷 rounds=2、ready=true、steps=8，型号名显示为短标签「380mm×2 SKC34」；
// 行内保留逐炮位装填档位（左舷 [8,4]、右舷 [8,8]）；失败意味着舷别/型号合并、进度量化或逐炮位档位丢失。
// 覆盖：构造四门带名称、不同射界/ReloadStartTick 的主炮，buildWeaponSnapshot 后断言行顺序、容量、就绪数、steps 与 weaponLoads。
func TestWeaponMountSidesAndSteps(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	portArc := objUnit.FiringArc{Start: 180, End: 360}
	starArc := objUnit.FiringArc{Start: 0, End: 180}
	emptyArc := objUnit.FiringArc{Start: 0, End: 0}
	gun := func(pos float64, left, right objUnit.FiringArc, startTick int64) *objUnit.Gun {
		return &objUnit.Gun{
			Name: "GER/380/52/2/SKC34", PosPercent: pos,
			LeftFiringArc: left, RightFiringArc: right,
			ReloadStartTick: startTick, ReloadTime: 1,
		}
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "bismarck", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			MainGuns: []*objUnit.Gun{
				gun(0.5, portArc, emptyArc, 0),
				gun(0.3, portArc, emptyArc, 100),
				gun(0.4, emptyArc, starArc, 0),
				gun(0.2, emptyArc, starArc, 0),
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 130)

	group := panel.weaponGroups[0]
	if !group.detail || group.MountCount != 2 || group.sideCount != 2 {
		t.Fatalf("group = %+v, want 2 detail model rows on 2 sides", group)
	}
	if group.Ready != 3 || group.Equipped != 4 {
		t.Fatalf("ready/equipped = %d/%d, want 3/4", group.Ready, group.Equipped)
	}
	rows := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	if rows[0].side != mountSidePort || rows[1].side != mountSideStarboard {
		t.Fatalf("rows = %+v, want port then starboard", rows)
	}
	if rows[0].name != "380mm×2 SKC34" || rows[0].capacity != 2 || rows[0].rounds != 1 ||
		rows[0].ready || rows[0].steps != 4 || rows[0].loadCount != 2 {
		t.Fatalf("port row = %+v, want 1/2 reloading at steps=4", rows[0])
	}
	if rows[1].capacity != 2 || rows[1].rounds != 2 || !rows[1].ready || rows[1].steps != 8 ||
		rows[1].loadCount != 2 {
		t.Fatalf("starboard row = %+v, want 2/2 ready", rows[1])
	}
	portLoads := panel.weaponLoads[rows[0].loadStart : rows[0].loadStart+rows[0].loadCount]
	if len(portLoads) != 2 || portLoads[0] != 8 || portLoads[1] != 4 {
		t.Fatalf("port per-mount loads = %v, want [8 4]", portLoads)
	}
	starboardLoads := panel.weaponLoads[rows[1].loadStart : rows[1].loadStart+rows[1].loadCount]
	if len(starboardLoads) != 2 || starboardLoads[0] != 8 || starboardLoads[1] != 8 {
		t.Fatalf("starboard per-mount loads = %v, want [8 8]", starboardLoads)
	}
}

// TestGunRowsAggregateByModelAndSide 验证副炮按型号与舷别合并成行，不同型号不会混在一行。
// 场景：5 门副炮：左舷 2 门 US/127/38/MK12 + 1 门 US/40/56/4，右舷 2 门 US/127/38/MK12，全部就绪。
// 预期：detail=true、MountCount=3、Ready/Equipped=5/5、sideCount=2；行顺序为左舷 127mm、左舷 40mm、右舷 127mm，
// 容量/就绪数分别为 2/2、1/1、2/2，型号名显示为「127mm MK12」与「40mm×4」，每行逐炮位档位均为 8；
// 失败意味着按舷别或型号合并错误、或逐炮位装填档位没有跟随行。
// 覆盖：构造两种型号 5 门副炮，buildWeaponSnapshot 后断言行数、侧别顺序、容量/就绪数、side、name 与 weaponLoads。
func TestGunRowsAggregateByModelAndSide(t *testing.T) {
	port := objUnit.FiringArc{Start: 180, End: 360}
	star := objUnit.FiringArc{Start: 0, End: 180}
	empty := objUnit.FiringArc{}
	mount := func(name string, pos float64, left, right objUnit.FiringArc) *objUnit.Gun {
		return &objUnit.Gun{
			Name: name, PosPercent: pos,
			LeftFiringArc: left, RightFiringArc: right, ReloadTime: 3,
		}
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "test", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			SecondaryGuns: []*objUnit.Gun{
				mount("US/127/38/MK12", 0.3, port, empty),
				mount("US/127/38/MK12", 0.2, port, empty),
				mount("US/40/56/4", 0.1, port, empty),
				mount("US/127/38/MK12", 0.3, empty, star),
				mount("US/127/38/MK12", 0.2, empty, star),
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	if !group.detail || group.MountCount != 3 || group.sideCount != 2 {
		t.Fatalf("group = %+v, want 3 model rows on 2 sides", group)
	}
	if group.Ready != 5 || group.Equipped != 5 {
		t.Fatalf("ready/equipped = %d/%d, want 5/5", group.Ready, group.Equipped)
	}
	rows := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	type wantRow struct {
		name     string
		side     weaponMountSide
		capacity int
		rounds   int
	}
	want := []wantRow{
		{"127mm MK12", mountSidePort, 2, 2},
		{"40mm×4", mountSidePort, 1, 1},
		{"127mm MK12", mountSideStarboard, 2, 2},
	}
	for index, expected := range want {
		row := rows[index]
		if row.name != expected.name || row.side != expected.side ||
			row.capacity != expected.capacity || row.rounds != expected.rounds || !row.ready {
			t.Fatalf("row %d = %+v, want %+v ready", index, row, expected)
		}
		if row.loadCount != expected.capacity {
			t.Fatalf("row %d loadCount = %d, want %d", index, row.loadCount, expected.capacity)
		}
		for _, steps := range panel.weaponLoads[row.loadStart : row.loadStart+row.loadCount] {
			if steps != 8 {
				t.Fatalf("row %d load steps = %d, want 8", index, steps)
			}
		}
	}
}

// TestAATypeRowsAggregateByGunModel 验证防空炮按型号聚合成一行，不再是一条长进度条。
// 场景：3 座 25mm×3 高炮（2 座就绪、1 座装填到一半）+ 2 座 127mm×2 双联高炮（全部就绪）。
// 预期：防空组 detail=true、只有 2 个型号行；25mm 行 2/3 就绪且 steps=4，127mm 行 2/2 就绪且 steps=8。
// 覆盖：构造同型号混合装填状态，buildWeaponSnapshot 后断言型号标签、容量/就绪数与量化档位。
func TestAATypeRowsAggregateByGunModel(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	mount := func(name string, startTick int64) *objUnit.Gun {
		return &objUnit.Gun{Name: name, ReloadTime: 1, ReloadStartTick: startTick}
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "yamato", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			AntiAircraftGuns: []*objUnit.Gun{
				mount("JP/25/60/3/Type96", 0),
				mount("JP/25/60/3/Type96", 0),
				mount("JP/25/60/3/Type96", 100),
				mount("JP/127/40/2/Type89/DP", 0),
				mount("JP/127/40/2/Type89/DP", 0),
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 130)

	group := panel.weaponGroups[0]
	if !group.detail || group.MountCount != 2 {
		t.Fatalf("AA group = %+v, want 2 model rows", group)
	}
	if group.Ready != 4 || group.Equipped != 5 {
		t.Fatalf("AA totals = %d/%d, want 4/5", group.Ready, group.Equipped)
	}
	rows := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	if rows[0].name != "25mm×3 Type96" || rows[0].capacity != 3 || rows[0].rounds != 2 {
		t.Fatalf("25mm row = %+v, want 2/3", rows[0])
	}
	if rows[0].ready || rows[0].steps != 4 {
		t.Fatalf("25mm row = %+v, want reloading at 4/8", rows[0])
	}
	if rows[1].name != "127mm×2 Type89" || rows[1].capacity != 2 || rows[1].rounds != 2 || !rows[1].ready {
		t.Fatalf("127mm row = %+v, want 2/2 ready", rows[1])
	}
}

// TestRocketTypeRowsAggregateByLauncherModel 验证十二座同型喷进炮合并成一行，混装的另一种火箭单独成行。
// 场景：信浓式 12 座 21 联装对空火箭（9 座就绪、2 座整轮装填、1 座齐射中途）+ 2 座 5 发反潜火箭全部就绪；
// 逐座展开会产生 14 行，按型号聚合应只有 2 行。
// 预期：detail=true、MountCount=2、组就绪/总数=11/14；对空行 9/12、本轮余弹 200、steps=4；
// 反潜行 2/2、余弹 10、steps=8；失败意味着同型号没有合并、整轮装填仍算满弹或齐射余弹丢失。
// 覆盖：构造 12+2 座不同 Name/RocketCount/装填状态的发射器，buildWeaponSnapshot 后断言两个型号行的
// role/salvo/ready/equipped/rounds/steps 与组汇总值。
func TestRocketTypeRowsAggregateByLauncherModel(t *testing.T) {
	previous := config.G
	config.G = &config.GameSettings{SpeedMultiplier: 1}
	t.Cleanup(func() { config.G = previous })

	aa := func() *objUnit.RocketLauncher {
		return &objUnit.RocketLauncher{
			Name: "JP/120/21/Type4/AA", RocketCount: 21, GroupCount: 3,
			ShotInterval: 1, GroupInterval: 2, ReloadTime: 90,
			AntiAircraft: true,
		}
	}
	rockets := make([]*objUnit.RocketLauncher, 0, 14)
	for range 9 {
		rockets = append(rockets, aa())
	}
	for range 2 {
		launcher := aa()
		launcher.ReloadStartTick = 100
		rockets = append(rockets, launcher)
	}
	midSalvo := aa()
	midSalvo.ShotCountBeforeReload = 10
	midSalvo.LatestFireTick = 170
	rockets = append(rockets, midSalvo)
	for range 2 {
		rockets = append(rockets, &objUnit.RocketLauncher{
			Name: "CN/250/5/Type65", RocketCount: 5, GroupCount: 1,
			ReloadTime: 45, AntiSubmarine: true,
		})
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "shinano", CurHP: 1,
		Weapon: objUnit.ShipWeapon{Rockets: rockets},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 200)

	group := panel.weaponGroups[0]
	if !group.detail || group.MountCount != 2 || group.Ready != 11 || group.Equipped != 14 {
		t.Fatalf("rocket group = %+v, want 2 model rows and 11/14 ready", group)
	}
	rows := panel.rocketRows[group.MountStart : group.MountStart+group.MountCount]
	if rows[0].role != missileRoleAntiAircraft || rows[0].salvo != 21 ||
		rows[0].ready != 9 || rows[0].equipped != 12 || rows[0].rounds != 200 || rows[0].steps != 4 {
		t.Fatalf("AA rocket row = %+v, want 9/12 with 200 rounds at 4/8", rows[0])
	}
	if rows[1].role != missileRoleAntiSubmarine || rows[1].salvo != 5 ||
		rows[1].ready != 2 || rows[1].equipped != 2 || rows[1].rounds != 10 || rows[1].steps != 8 {
		t.Fatalf("ASW rocket row = %+v, want 2/2 with 10 rounds ready", rows[1])
	}
}

// TestGunTypeLabelParsesConfigName 验证从武器配置名提取型号短标签，兼容有/无联装数与 DP 后缀。
// 场景：防空炮配置名格式不统一：有的带联装数和型号，有的只有口径/倍径，双用途炮带 /DP 后缀。
// 预期：JP/25/60/3/Type96 → 25mm×3 Type96；US/40/56/4 → 40mm×4；UK/20/70 → 20mm；JP/127/40/2/Type89/DP → 127mm×2 Type89；空名返回空串。
// 覆盖：表驱动 5 个配置名，断言 gunTypeLabel 输出。
func TestGunTypeLabelParsesConfigName(t *testing.T) {
	cases := map[string]string{
		"JP/25/60/3/Type96":     "25mm×3 Type96",
		"US/40/56/4":            "40mm×4",
		"UK/20/70":              "20mm",
		"JP/127/40/2/Type89/DP": "127mm×2 Type89",
		"":                      "",
	}
	for name, want := range cases {
		if got := gunTypeLabel(name); got != want {
			t.Fatalf("gunTypeLabel(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestGunMountSideFromFiringArcs 验证舷别只看射界是否为空，不按覆盖角度猜。
// 场景：配置里单舷炮一侧射界为 [0,0]/[360,360]，双舷炮两侧都有角度。
// 预期：空右射界→左舷，空左射界→右舷，两侧都有→双舷；失败意味着分舷展示会把左右舷搞反。
// 覆盖：表驱动三种射界组合，直接调用 gunMountSide。
func TestGunMountSideFromFiringArcs(t *testing.T) {
	cases := []struct {
		name  string
		left  objUnit.FiringArc
		right objUnit.FiringArc
		want  weaponMountSide
	}{
		{"port", objUnit.FiringArc{Start: 180, End: 360}, objUnit.FiringArc{}, mountSidePort},
		{"starboard", objUnit.FiringArc{}, objUnit.FiringArc{Start: 0, End: 180}, mountSideStarboard},
		{"both", objUnit.FiringArc{Start: 200, End: 360}, objUnit.FiringArc{Start: 0, End: 160}, mountSideBoth},
	}
	for _, testCase := range cases {
		gun := &objUnit.Gun{LeftFiringArc: testCase.left, RightFiringArc: testCase.right}
		if got := gunMountSide(gun); got != testCase.want {
			t.Fatalf("%s: side = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// TestMissileMountsExposeRoleAndRounds 验证导弹按用途排序并显示弹仓余弹。
// 场景：一艘舰同时有舰空导弹（弹仓 2 发、刚打空在整仓装填）与反潜导弹（8 发满仓待发）。
// 预期：detail=true，舰空在前、反潜在后；舰空 rounds=0、未就绪，反潜 rounds=8、就绪；失败意味着导弹行仍被合并或余弹算错。
// 覆盖：构造两座不同 AntiAircraft/AntiSubmarine 的 MissileLauncher，buildWeaponSnapshot 后断言 role/rounds/ready。
func TestMissileMountsExposeRoleAndRounds(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "long_beach", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			Missiles: []*objUnit.MissileLauncher{
				{
					Name: "US/Mk10/2/RIM-2D", BulletName: "US/MSL/1962/RIM-2D",
					BulletCount: 2, AntiAircraft: true, ReloadStartTick: 100, ReloadTime: 15,
				},
				{
					Name: "US/Mk16/8/ASROC", BulletName: "US/MSL/1961/ASROC",
					BulletCount: 8, AntiSubmarine: true,
				},
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 130)

	group := panel.weaponGroups[0]
	if !group.detail || group.MountCount != 2 {
		t.Fatalf("group = %+v, want 2 missile detail rows", group)
	}
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	if mounts[0].role != missileRoleAntiAircraft || mounts[1].role != missileRoleAntiSubmarine {
		t.Fatalf("roles = %v/%v, want AA then ASW", mounts[0].role, mounts[1].role)
	}
	if mounts[0].rounds != 0 || mounts[0].ready {
		t.Fatalf("empty AA mount = %+v, want 0 rounds and reloading", mounts[0])
	}
	if mounts[1].rounds != 8 || !mounts[1].ready {
		t.Fatalf("ASW mount = %+v, want 8/8 ready", mounts[1])
	}
}

// TestMissileMountCellCountKeepsLargeMagazine 验证一坑四弹的弹仓容量不会被面板截断到 255，并把物理单元数带到明细行。
// 场景：ESSM 72 格、每格 4 发共 288 发，当前剩 280 发；旧实现把 capacity/rounds 存成 uint8 并 min(255)，
// 面板容量会显示成 255，剩弹降到 255 之前格子不动。
// 预期：mount.capacity=288、rounds=280、cellCount=72、pipCells()=72；失败意味着容量仍被截断或物理单元数丢失。
// 覆盖：构造 CellCount=72、单型 loadout Count=288、LoadedTotal=280 的发射架，buildWeaponSnapshot 后断言 mount 字段。
func TestMissileMountCellCountKeepsLargeMagazine(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "america", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			Missiles: []*objUnit.MissileLauncher{
				{
					Name: "US/Mk41/72/ESSM", CellCount: 72,
					Loadout: []objUnit.MissileAmmo{
						{BulletName: "US/MSL/2004/RIM-162", Count: 288, Loaded: 280, AntiAircraft: true},
					},
					LoadedTotal: 280, AntiAircraft: true,
					ShotInterval: 0.5, ReloadTime: 30,
				},
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	mount := panel.weaponMounts[group.MountStart]
	if mount.capacity != 288 || mount.rounds != 280 || mount.cellCount != 72 || mount.pipCells() != 72 {
		t.Fatalf("ESSM mount = %+v, want capacity 288 rounds 280 cells 72", mount)
	}
}

// TestMissileGroupAggregatesAmmoAndMarksEmptyMounts 验证导弹组汇总剩余弹量并把打空的发射架标成不可用。
// 场景：一艘舰两座舰空导弹：一座弹库剩 4 发、本批已打 1 发（合计 5 发），另一座弹库为 0 且本批已打光。
// 预期：group.Ammo=5、Ready=1/2；空弹发射架 empty=true、ready=false；失败意味着面板仍按无限弹显示或空弹仍算就绪。
// 覆盖：两座 SpareAmmo/ShotCountBeforeReload 不同的 MissileLauncher，buildWeaponSnapshot 后断言聚合值与 mount 字段。
func TestMissileGroupAggregatesAmmoAndMarksEmptyMounts(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "long_beach", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			Missiles: []*objUnit.MissileLauncher{
				{
					Name: "US/Mk10/2/RIM-2D", BulletName: "US/MSL/1962/RIM-2D",
					BulletCount: 2, AntiAircraft: true, SpareAmmo: 4, ShotCountBeforeReload: 1,
				},
				{
					Name: "US/Mk10/2/RIM-2D", BulletName: "US/MSL/1962/RIM-2D",
					BulletCount: 2, AntiAircraft: true, LatestFireTick: 100, ShotCountBeforeReload: 2,
				},
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 200)

	group := panel.weaponGroups[0]
	if group.Ammo != 5 || group.Ready != 1 || group.Equipped != 2 {
		t.Fatalf("group = %+v, want 1/2 ready with ammo 5", group)
	}
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	emptyMounts := 0
	for _, mount := range mounts {
		if mount.empty {
			emptyMounts++
			if mount.ready || mount.steps != 0 {
				t.Fatalf("empty mount = %+v, want not ready and no progress", mount)
			}
		}
	}
	if emptyMounts != 1 {
		t.Fatalf("empty mounts = %d, want 1", emptyMounts)
	}
}

// TestMixedMissileMountListsEveryLoadoutType 验证混装垂发按用途逐型分组展示，而不是只显示主弹种。
// 场景：南昌后部 48 单元垂发一仓混装鹰击-20 / 长缨-15 / 海红旗-9C；只取装填量最大的
// PrimaryBulletName 时，长缨-15 与另一型防空弹在面板上完全看不到，且用途会误标成「多能」。
// 预期：混装发射架 role=missileRoleVLS，loadout 恰好 3 型，逐型余弹 20/10/6、装填数 24/16/16，
// 用途依次反舰/反潜/舰空；单型海红旗-10 的 loadout 为空、role 仍是舰空；
// 失败意味着混装仓又退化成只显示一型，或逐型余弹取了配置数而不是当前待发数。
// 覆盖：构造一座 3 型 Loadout（Loaded 20/10/6）的 MissileLauncher 与一座单型海红旗-10，
// buildWeaponSnapshot 后按容量取出行，断言 role、loadout 条数、逐型 rounds/capacity/role。
func TestMixedMissileMountListsEveryLoadoutType(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "nanchang", CurHP: 1,
		Weapon: objUnit.ShipWeapon{Missiles: []*objUnit.MissileLauncher{
			{
				Name: "CN/HT-1/48/055/B",
				Loadout: []objUnit.MissileAmmo{
					{BulletName: "CN/MSL/2025/YJ-20", Count: 24, Loaded: 20, AntiShip: true},
					{BulletName: "CN/MSL/2006/CY-8", Count: 16, Loaded: 10, AntiSubmarine: true},
					{BulletName: "CN/MSL/2025/HHQ-9C", Count: 16, Loaded: 6, AntiAircraft: true},
				},
				ShotInterval: 0.1, ReloadTime: 20, LoadedTotal: 36,
			},
			{
				Name: "CN/HQ-10/24", BulletName: "CN/MSL/2013/HQ-10",
				BulletCount: 24, AntiAircraft: true,
			},
		}},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	var mixed, single *weaponMountRow
	for index := range mounts {
		if mounts[index].capacity == 56 {
			mixed = &mounts[index]
			continue
		}
		single = &mounts[index]
	}
	if mixed == nil || single == nil {
		t.Fatalf("mounts = %+v, want one 56-cell mixed mount and one single mount", mounts)
	}
	if mixed.role != missileRoleVLS {
		t.Fatalf("mixed role = %v, want VLS", mixed.role)
	}
	if len(mixed.loadout) != 3 {
		t.Fatalf("mixed loadout rows = %d, want 3", len(mixed.loadout))
	}
	wantRoles := []missileRole{missileRoleAntiShip, missileRoleAntiSubmarine, missileRoleAntiAircraft}
	for index, want := range []struct {
		rounds   int
		capacity int
	}{
		{20, 24},
		{10, 16},
		{6, 16},
	} {
		entry := mixed.loadout[index]
		if entry.rounds != want.rounds || entry.capacity != want.capacity {
			t.Fatalf(
				"loadout[%d] = %d/%d, want %d/%d",
				index,
				entry.rounds,
				entry.capacity,
				want.rounds,
				want.capacity,
			)
		}
		if entry.role != wantRoles[index] {
			t.Fatalf("loadout[%d] role = %v, want %v", index, entry.role, wantRoles[index])
		}
	}
	if single.loadout != nil || single.role != missileRoleAntiAircraft {
		t.Fatalf("single mount = %+v, want AA role and no loadout rows", single)
	}
}

// TestWeaponActionEnablesMixedSelectionAndIgnoresUnequipped 验证批量武器动作只作用于装备该武器的舰。
// 场景：a 主炮开、b 主炮关、c 无武器；点击主炮开关时存在禁用，应整体转为启用。
// 预期：Enable=true，ShipUids 为 [a,b] 共 2 个（不含 c）；失败意味着给无武器舰发指令或开关方向反了。
// 覆盖：panelTestState(a,b,c)，New().weaponAction(ms,WeaponTypeMainGun)，断言 Enable 与 ShipUids 长度。
func TestWeaponActionEnablesMixedSelectionAndIgnoresUnequipped(t *testing.T) {
	first := &objUnit.BattleShip{Uid: "a", CurHP: 1, Weapon: objUnit.ShipWeapon{MainGuns: []*objUnit.Gun{{}}}}
	second := &objUnit.BattleShip{
		Uid:    "b",
		CurHP:  1,
		Weapon: objUnit.ShipWeapon{MainGuns: []*objUnit.Gun{{}}, MainGunDisabled: true},
	}
	third := &objUnit.BattleShip{Uid: "c", CurHP: 1}
	missionState := panelTestState(first, second, third)

	action := New().weaponAction(missionState, objUnit.WeaponTypeMainGun)
	if !action.Enable || len(action.ShipUids) != 2 {
		t.Fatalf("action = %+v, want enable for two equipped ships", action)
	}
}

func panelTestState(ships ...*objUnit.BattleShip) *state.MissionState {
	byUID := make(map[string]*objUnit.BattleShip, len(ships))
	selected := make([]string, 0, len(ships))
	for _, ship := range ships {
		byUID[ship.Uid] = ship
		selected = append(selected, ship.Uid)
	}
	return &state.MissionState{
		Interaction: state.MissionInteractionState{SelectedShips: selected},
		Arena:       state.MissionArenaState{Ships: byUID, Planes: map[string]*objUnit.Plane{}},
	}
}

// TestShipSpeedRowUsesCurrentDiveStateLimit 验证单位面板航速行的上限跟随当前深度状态。
// 场景：config.G.SpeedMultiplier=2；潜艇 U-2323 水面 9.7 节、Submarine.SubmergedSpeedRatio=1.29，CurSpeed 是世界系速度（已乘全局倍率），旧实现会让水下更快的潜艇显示「当前航速 > 最大航速」。
// 预期：潜航时航速行显示 "12.5 / 12.5"（9.7×1.29 四舍五入），切回水面显示 "9.7 / 9.7"；失败意味着上限仍按水面 MaxSpeed 计算，读数自相矛盾。
// 覆盖：临时设置 config.G 并 Cleanup 恢复；panelTestState + New().shipGroups 取 speedRowValue，两态比较，CurSpeedKnots 会抵消全局倍率。
func TestShipSpeedRowUsesCurrentDiveStateLimit(t *testing.T) {
	previous := config.G
	t.Cleanup(func() { config.G = previous })
	config.G = &config.GameSettings{SpeedMultiplier: 2}

	// U-2323：水面 9.7 节，水下倍率 1.29（约 12.5 节）。
	ship := &objUnit.BattleShip{
		Uid:      "sub",
		Type:     objUnit.ShipTypeSubmarine,
		TotalHP:  100,
		CurHP:    100,
		MaxSpeed: 9.7 / objUnit.ShipSpeedScale,
		Submarine: objUnit.SubmarineState{
			SubmergedSpeedRatio: 1.29,
			DiveState:           objUnit.DiveStateSubmerged,
		},
		// CurSpeed 是世界系速度，已乘全局倍率。
		CurSpeed: 9.7 * 1.29 / objUnit.ShipSpeedScale * 2,
	}
	ms := panelTestState(ship)
	if got := speedRowValue(t, New().shipGroups(ms, ship)); got != "12.5 / 12.5" {
		t.Fatalf("submerged speed row = %q, want submerged cruise limit", got)
	}

	ship.Submarine.DiveState = objUnit.DiveStateSurface
	ship.CurSpeed = 9.7 / objUnit.ShipSpeedScale * 2
	if got := speedRowValue(t, New().shipGroups(ms, ship)); got != "9.7 / 9.7" {
		t.Fatalf("surface speed row = %q, want surface speed", got)
	}
}

func speedRowValue(t *testing.T, groups []infoGroup) string {
	t.Helper()
	label := i18n.Text(i18n.MsgUnitPanelSpeed)
	for _, group := range groups {
		for _, item := range group.items {
			if item.label == label {
				return item.value
			}
		}
	}
	t.Fatalf("speed row %q not found", label)
	return ""
}

// BenchmarkBuildWeaponSnapshot 量化逐炮位武器快照的每帧构建成本。
// 数据在 Panel 上复用切片，目标是稳态下只有选中舰/武器类型列表的少量分配。
func BenchmarkBuildWeaponSnapshot(b *testing.B) {
	port := objUnit.FiringArc{Start: 180, End: 360}
	star := objUnit.FiringArc{Start: 0, End: 180}
	empty := objUnit.FiringArc{}
	gun := func(pos float64, left, right objUnit.FiringArc) *objUnit.Gun {
		return &objUnit.Gun{PosPercent: pos, LeftFiringArc: left, RightFiringArc: right, ReloadTime: 3}
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "bismarck", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			MainGuns: []*objUnit.Gun{
				gun(0.55, port, star), gun(0.4, port, star), gun(-0.45, port, star), gun(-0.6, port, star),
			},
			AntiAircraftGuns: []*objUnit.Gun{
				gun(0.1, port, star), gun(-0.1, port, star),
			},
			Missiles: []*objUnit.MissileLauncher{
				{BulletName: "US/MSL/1962/RIM-2D", BulletCount: 2, AntiAircraft: true},
				{BulletName: "US/MSL/1961/ASROC", BulletCount: 8, AntiSubmarine: true},
			},
		},
	}
	for range 7 {
		ship.Weapon.SecondaryGuns = append(
			ship.Weapon.SecondaryGuns,
			gun(0.2, port, empty), gun(0.2, empty, star),
			gun(0.1, port, empty), gun(0.1, empty, star),
			gun(0.0, port, empty), gun(0.0, empty, star),
			gun(-0.1, port, empty), gun(-0.1, empty, star),
			gun(-0.2, port, empty), gun(-0.2, empty, star),
			gun(-0.3, port, empty), gun(-0.3, empty, star),
			gun(-0.4, port, empty), gun(-0.4, empty, star),
		)
	}
	ms := panelTestState(ship)
	panel := New()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		panel.buildWeaponSnapshot(ms, 10_000)
	}
}

// BenchmarkRefreshWeaponSnapshotCached 验证同拍内重复刷新直接命中缓存。
// 布局测量/命中/绘制同拍会多次调用刷新，缓存命中路径应接近零成本、零分配。
func BenchmarkRefreshWeaponSnapshotCached(b *testing.B) {
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "bismarck", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			MainGuns: []*objUnit.Gun{{PosPercent: 0.5, ReloadTime: 3}},
		},
	}
	ms := panelTestState(ship)
	panel := New()
	panel.refreshWeaponSnapshot(ms)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		panel.refreshWeaponSnapshot(ms)
	}
}

// TestTorpedoMountsExposeSideAndRounds 验证鱼雷按发射管展开并显示舷别与待发雷数。
// 场景：南昌两座三联装鱼雷管，左舷满雷待发，右舷已打一发且仍在 1 秒发射间隔内。
// 预期：鱼雷组 detail=true、2 行，先左舷后右舷；左舷 3/3 就绪，右舷 2/3 未就绪；
// 组高度按标题 + 两行鱼雷行计算；失败意味着鱼雷仍被压成一行汇总，或舷别/余雷算错。
// 覆盖：appendWeaponMounts 的鱼雷分支、torpedoMountSide 舷别判断、MountStatus 的
// ShotCountBeforeReload/LatestFireTick 分支，以及 weaponGroupHeight 的鱼雷行高。
func TestTorpedoMountsExposeSideAndRounds(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	emptyArc := objUnit.FiringArc{}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "nanchang", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			Torpedoes: []*objUnit.TorpedoLauncher{
				{
					BulletName: "CN/TB/324/2005/Yu7", BulletCount: 3,
					ShotInterval: 1, ReloadTime: 10,
					PosPercent:     -0.46,
					LeftFiringArc:  objUnit.FiringArc{Start: 360, End: 360},
					RightFiringArc: objUnit.FiringArc{Start: 10, End: 170},
					LatestFireTick: 90, ShotCountBeforeReload: 1,
				},
				{
					BulletName: "CN/TB/324/2005/Yu7", BulletCount: 3,
					ShotInterval: 1, ReloadTime: 10,
					PosPercent:     -0.46,
					LeftFiringArc:  objUnit.FiringArc{Start: 190, End: 350},
					RightFiringArc: emptyArc,
				},
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	if group.Type != objUnit.WeaponTypeTorpedo || !group.detail || group.MountCount != 2 {
		t.Fatalf("torpedo group = %+v, want detail with 2 tubes", group)
	}
	if group.Ready != 1 || group.Equipped != 2 {
		t.Fatalf("torpedo ready = %d/%d, want 1/2", group.Ready, group.Equipped)
	}
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	if mounts[0].side != mountSidePort || mounts[0].rounds != 3 || mounts[0].capacity != 3 ||
		!mounts[0].ready {
		t.Fatalf("port tube = %+v, want 3/3 ready", mounts[0])
	}
	if mounts[1].side != mountSideStarboard || mounts[1].rounds != 2 || mounts[1].capacity != 3 ||
		mounts[1].ready {
		t.Fatalf("starboard tube = %+v, want 2/3 reloading", mounts[1])
	}
	if got, want := panel.weaponGroupHeight(group), weaponGroupHeaderH+2*weaponTorpedoRowH; got != want {
		t.Fatalf("torpedo group height = %.1f, want %.1f", got, want)
	}
}

// TestTorpedoMountSideFromFiringArcs 验证鱼雷管按射界区分前向/后向与左舷/右舷/双舷。
// 场景：艏管射界 [350,360]+[0,10]、单侧艏管 [0,30]、顶点 [0,45] 艏管；艉管 [180,190]+[170,180]、
// 单侧艉管 [180,225]；舷侧管 [210,330]、[30,150]、两侧都有，以及右射界 [0,90] 的宽舷侧管。
// 预期：艏前 ±45° 内→前向、艉后 ±45° 内→后向，其余沿用单舷/双舷：左舷、右舷、双舷、右舷；
// 失败意味着艏艉固定管仍被标成双舷，或前后方向与舷别分类混淆。
// 覆盖：表驱动 10 组射界调用 torpedoMountSide，逐条比较返回值，包含空射界与绕 0°/180° 的边界。
func TestTorpedoMountSideFromFiringArcs(t *testing.T) {
	emptyArc := objUnit.FiringArc{}
	cases := []struct {
		name        string
		left, right objUnit.FiringArc
		want        weaponMountSide
	}{
		{
			name:  "bow both arcs",
			left:  objUnit.FiringArc{Start: 350, End: 360},
			right: objUnit.FiringArc{Start: 0, End: 10},
			want:  mountSideForward,
		},
		{
			name:  "bow single right arc",
			left:  emptyArc,
			right: objUnit.FiringArc{Start: 0, End: 30},
			want:  mountSideForward,
		},
		{
			name:  "bow right boundary",
			left:  emptyArc,
			right: objUnit.FiringArc{Start: 0, End: 45},
			want:  mountSideForward,
		},
		{
			name:  "stern both arcs",
			left:  objUnit.FiringArc{Start: 180, End: 190},
			right: objUnit.FiringArc{Start: 170, End: 180},
			want:  mountSideAft,
		},
		{
			name:  "stern single left arc",
			left:  objUnit.FiringArc{Start: 180, End: 225},
			right: emptyArc,
			want:  mountSideAft,
		},
		{
			name:  "port trainable launcher",
			left:  objUnit.FiringArc{Start: 210, End: 330},
			right: emptyArc,
			want:  mountSidePort,
		},
		{
			name:  "starboard trainable launcher",
			left:  emptyArc,
			right: objUnit.FiringArc{Start: 30, End: 150},
			want:  mountSideStarboard,
		},
		{
			name:  "both sides trainable launcher",
			left:  objUnit.FiringArc{Start: 210, End: 330},
			right: objUnit.FiringArc{Start: 30, End: 150},
			want:  mountSideBoth,
		},
		{
			name:  "wide right arc stays starboard",
			left:  emptyArc,
			right: objUnit.FiringArc{Start: 0, End: 90},
			want:  mountSideStarboard,
		},
		{
			name:  "empty arcs stay both sides",
			left:  emptyArc,
			right: emptyArc,
			want:  mountSideBoth,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := torpedoMountSide(&objUnit.TorpedoLauncher{
				LeftFiringArc:  tc.left,
				RightFiringArc: tc.right,
			})
			if got != tc.want {
				t.Fatalf("torpedoMountSide=%v, want %v", got, tc.want)
			}
		})
	}
}

// TestTorpedoMountsDistinguishForwardAndAft 验证艏艉固定鱼雷管显示前向/后向，并按前向→后向、艏→艉排序。
// 场景：构造潜艇式三座单管：艏管 pos=0.74/0.70（射界 350..360+0..10）、艉管 pos=-0.93（180..190+170..180），
// 装配顺序故意打乱；改动前两侧射界都有角度，三管会全部标成「双舷」。
// 预期：组内 3 行 side 依次为前向、前向、后向且 pos 为 0.74、0.70、-0.93；weaponSideLabel 输出「前向」「后向」；
// 失败意味着艏艉管仍被标成双舷、前后未排在两侧之前或文案缺失。
// 覆盖：appendWeaponMounts 鱼雷分支调用方向判定、weaponMountOrder 的新排序与 weaponSideLabel 两个新增分支。
func TestTorpedoMountsDistinguishForwardAndAft(t *testing.T) {
	oldLang := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(oldLang)) })
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "sub", CurHP: 1,
		Weapon: objUnit.ShipWeapon{
			Torpedoes: []*objUnit.TorpedoLauncher{
				{
					BulletName: "GER/533/1/C35", BulletCount: 1,
					ShotInterval: 1, ReloadTime: 10,
					PosPercent:     0.74,
					LeftFiringArc:  objUnit.FiringArc{Start: 350, End: 360},
					RightFiringArc: objUnit.FiringArc{Start: 0, End: 10},
				},
				{
					BulletName: "GER/533/1/C35", BulletCount: 1,
					ShotInterval: 1, ReloadTime: 10,
					PosPercent:     -0.93,
					LeftFiringArc:  objUnit.FiringArc{Start: 180, End: 190},
					RightFiringArc: objUnit.FiringArc{Start: 170, End: 180},
				},
				{
					BulletName: "GER/533/1/C35", BulletCount: 1,
					ShotInterval: 1, ReloadTime: 10,
					PosPercent:     0.70,
					LeftFiringArc:  objUnit.FiringArc{Start: 350, End: 360},
					RightFiringArc: objUnit.FiringArc{Start: 0, End: 10},
				},
			},
		},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	if group.Type != objUnit.WeaponTypeTorpedo || !group.detail || group.MountCount != 3 {
		t.Fatalf("torpedo group = %+v, want detail with 3 tubes", group)
	}
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	wantSides := [3]weaponMountSide{mountSideForward, mountSideForward, mountSideAft}
	wantPos := [3]float64{0.74, 0.70, -0.93}
	wantLabels := [3]string{"前向", "前向", "后向"}
	for i, mount := range mounts {
		if mount.side != wantSides[i] || mount.pos != wantPos[i] {
			t.Fatalf("tube[%d] side=%v pos=%v, want side=%v pos=%v",
				i, mount.side, mount.pos, wantSides[i], wantPos[i])
		}
		if label := weaponSideLabel(mount.side); label != wantLabels[i] {
			t.Fatalf("tube[%d] label=%q, want %q", i, label, wantLabels[i])
		}
	}
}

// TestMissileOrderPutsVLSFirstAndHQ10Last 验证导弹明细按垂发优先、弹仓从大到小排列。
// 场景：南昌前部 64 格单型垂发（128 发）、后部 48 格混装垂发（56 发）与海红旗-10（24 发）
// 在 ships 配置里按前、后、HQ-10 的装配顺序排列。
// 预期：面板顺序为 前垂发 128 → 后垂发 56 → 海红旗-10 24；前垂发 role=垂发且没有逐型行，
// 后垂发 role=垂发且有 3 条逐型行；失败意味着前垂发仍被标成舰空，或 HQ-10 排到了前面。
// 覆盖：appendWeaponMounts 的单型 Loadout 垂发角色、missileMountOrder 的
// 垂发优先/容量降序分支，以及混装逐型行保留。
func TestMissileOrderPutsVLSFirstAndHQ10Last(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "nanchang", CurHP: 1,
		Weapon: objUnit.ShipWeapon{Missiles: []*objUnit.MissileLauncher{
			{
				Name: "CN/HT-1/64/055/A",
				Loadout: []objUnit.MissileAmmo{
					{BulletName: "CN/MSL/2025/HHQ-9C", Count: 128, Loaded: 111, AntiAircraft: true},
				},
				LoadedTotal: 111, AntiAircraft: true, ShotInterval: 1, ReloadTime: 15,
			},
			{
				Name: "CN/HT-1/48/055/B",
				Loadout: []objUnit.MissileAmmo{
					{BulletName: "CN/MSL/2025/YJ-20", Count: 24, Loaded: 8, AntiShip: true},
					{BulletName: "CN/MSL/2006/CY-8", Count: 16, Loaded: 16, AntiSubmarine: true},
					{BulletName: "CN/MSL/2025/HHQ-9C", Count: 16, Loaded: 16, AntiAircraft: true},
				},
				LoadedTotal: 40, AntiAircraft: true, AntiShip: true, AntiSubmarine: true,
				ShotInterval: 1, ReloadTime: 20,
			},
			{
				Name: "CN/HQ-10/24", BulletName: "CN/MSL/2013/HQ-10",
				BulletCount: 24, AntiAircraft: true, PointDefense: true,
				ShotInterval: 0.5, ReloadTime: 40,
			},
		}},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	if group.Type != objUnit.WeaponTypeMissile || group.MountCount != 3 {
		t.Fatalf("missile group = %+v, want 3 mounts", group)
	}
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	if mounts[0].role != missileRoleVLS || mounts[0].capacity != 128 || mounts[0].loadout != nil {
		t.Fatalf("front VLS = %+v, want VLS 128 without loadout rows", mounts[0])
	}
	if mounts[1].role != missileRoleVLS || mounts[1].capacity != 56 || len(mounts[1].loadout) != 3 {
		t.Fatalf("rear VLS = %+v, want VLS 56 with 3 loadout rows", mounts[1])
	}
	if mounts[2].role != missileRoleAntiAircraft || mounts[2].capacity != 24 {
		t.Fatalf("HQ-10 = %+v, want AA 24 last", mounts[2])
	}
}

// TestPointDefenseMountSortsAfterOtherMissiles 验证近防导弹即使后装配也排在普通导弹之后。
// 场景：056 式两座鹰击-83 反舰箱 + 海红旗-10 近防箱，HQ-10 在 ships 配置里最后装配。
// 预期：导弹行顺序为先两座反舰箱、后海红旗-10；失败意味着按用途排序会把 HQ-10 排到反舰弹前面。
// 覆盖：weaponMountRow.pointDefense 标记、missileMountOrder 的近防后置分支。
func TestPointDefenseMountSortsAfterOtherMissiles(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	ship := &objUnit.BattleShip{
		Uid: "ship", Name: "chaozhou", CurHP: 1,
		Weapon: objUnit.ShipWeapon{Missiles: []*objUnit.MissileLauncher{
			{
				Name: "CN/YJ-83/2", BulletName: "CN/MSL/2004/YJ-83",
				BulletCount: 2, AntiShip: true, PosPercent: 0.05,
			},
			{
				Name: "CN/YJ-83/2", BulletName: "CN/MSL/2004/YJ-83",
				BulletCount: 2, AntiShip: true, PosPercent: 0.02,
			},
			{
				Name: "CN/HQ-10/8", BulletName: "CN/MSL/2013/HQ-10",
				BulletCount: 8, AntiAircraft: true, PointDefense: true,
				PosPercent: -0.43,
			},
		}},
	}
	panel := New()
	panel.buildWeaponSnapshot(panelTestState(ship), 100)

	group := panel.weaponGroups[0]
	mounts := panel.weaponMounts[group.MountStart : group.MountStart+group.MountCount]
	if len(mounts) != 3 {
		t.Fatalf("missile mounts = %d, want 3", len(mounts))
	}
	for index := 0; index < 2; index++ {
		if mounts[index].role != missileRoleAntiShip || mounts[index].pointDefense {
			t.Fatalf("mount[%d] = %+v, want ordinary anti-ship mount", index, mounts[index])
		}
	}
	if mounts[2].role != missileRoleAntiAircraft || !mounts[2].pointDefense ||
		mounts[2].capacity != 8 {
		t.Fatalf("HQ-10 = %+v, want point-defense mount last", mounts[2])
	}
}
