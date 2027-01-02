package initialize

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
)

// TestShipWeaponPosAppliesLateralMount 验证 pos 的横向偏移传到运行时武器挂点并覆盖 posPercent。
// 场景：america 的主炮按标注页写入 pos { percent: -0.25, lateral: 0.464 }；
// 其他舰船仍只写 posPercent，应保持中线出膛。
// 预期：america 第一门主炮 PosPercent≈-0.25、PosLateral≈0.464（舰体全宽比例）；midway 第一门主炮 PosLateral=0。
// 覆盖：从 ShipMap 取两艘舰的主炮实例，断言初始化阶段把 MountPos 的 percent/lateral 写入运行时字段。
func TestShipWeaponPosAppliesLateralMount(t *testing.T) {
	america, ok := objUnit.ShipMap["america"]
	require.True(t, ok, "america not found in ShipMap")
	require.NotEmpty(t, america.Weapon.MainGuns)

	require.InDelta(t, -0.25, america.Weapon.MainGuns[0].PosPercent, 1e-9)
	require.InDelta(t, 0.464, america.Weapon.MainGuns[0].PosLateral, 1e-9)

	midway, ok := objUnit.ShipMap["midway"]
	require.True(t, ok, "midway not found in ShipMap")
	require.NotEmpty(t, midway.Weapon.MainGuns)
	require.Equal(t, 0.0, midway.Weapon.MainGuns[0].PosLateral,
		"legacy posPercent-only config must stay on the centreline")
}

// TestAmericaVLSMountsUseSingleTypePerModule 验证美国号每个 Mk41 单元只装一种弹并保持左右舷对称。
// 场景：america 的舰艉每舷 3 个 72 格 Mk41 区；旧配置把 ESSM/ASROC、LRASM/ASROC 混在同一区，
// 现在要求一个单元尽可能只装一种弹，左右舷同位置挂同名发射架。
// 预期：8 个 Mk41 区每个只解析出一种导弹型号（Loadout 为空或只有 1 项），
// 左右舷侧挂载区按“名称 + 纵向位置”计数完全一致；失败说明混装或单舷挂载被改回来。
// 覆盖：从 ShipMap 取 america，遍历 Missiles 统计 Mk41 挂载数；Loadout 非空时断言只有 1 项，
// 单型区取 PrimaryBulletName；按 PosLateral 分左右舷并比较 3 组“名称 + percent”键。
func TestAmericaVLSMountsUseSingleTypePerModule(t *testing.T) {
	ship, ok := objUnit.ShipMap["america"]
	require.True(t, ok, "america not found in ShipMap")

	type mountKey struct {
		name    string
		percent float64
	}
	port, starboard := map[mountKey]int{}, map[mountKey]int{}
	vlsMounts := 0
	for _, launcher := range ship.Weapon.Missiles {
		require.False(t, launcher.Unloaded, "no unloaded VLS should remain")
		if !strings.HasPrefix(launcher.Name, "US/Mk41/") {
			continue
		}
		vlsMounts++
		bullet := launcher.PrimaryBulletName()
		if len(launcher.Loadout) > 0 {
			require.Len(t, launcher.Loadout, 1,
				"launcher %s must hold a single missile type", launcher.Name)
			bullet = launcher.Loadout[0].BulletName
		}
		require.NotEmpty(t, bullet, "launcher %s has no missile type", launcher.Name)
		key := mountKey{name: launcher.Name, percent: launcher.PosPercent}
		switch {
		case launcher.PosLateral < -0.05:
			port[key]++
		case launcher.PosLateral > 0.05:
			starboard[key]++
		}
	}

	require.Equal(t, 8, vlsMounts)
	require.Len(t, port, 3, "each side should have 3 Mk41 mounts")
	require.Equal(t, port, starboard, "port and starboard Mk41 mounts must mirror each other")
}

// TestAmericaCarriesModernAirWings 验证美国号初始化后同时搭载 144 架固定翼舰载机和 24 架 SH-60B，并绑定六弹射点三体甲板。
// 场景：ships.json5 的 america 航空编组依次为 F-24（24）、F-35C（36）、FA-18E（48）、FA-70（36）与 SH-60B（24），deck=CVX100America。
// 预期：HasPlane=true、Deck=CVX100America、五组库存全部初始化为满编且合计 168；F-35C、FA-18E 与 FA-70 同时具备对空和对海目标类型，F-24 仅有对空，SH-60B 无固定翼目标类型；失败意味着固定翼或反潜直升机中队丢失。
// 覆盖：从 ShipMap 取 america，检查编组数量、每组名称与库存、合计数量、各机型的可选目标类型及甲板绑定结果。
func TestAmericaCarriesModernAirWings(t *testing.T) {
	ship, ok := objUnit.ShipMap["america"]
	require.True(t, ok, "america not found in ShipMap")
	require.True(t, ship.Aircraft.HasPlane)
	require.Equal(t, "CVX100America", ship.Aircraft.Deck)
	require.Len(t, ship.Aircraft.Groups, 5)

	f24 := ship.Aircraft.Groups[0]
	require.Equal(t, "F-24", f24.Name)
	require.EqualValues(t, 24, f24.MaxCount)
	require.EqualValues(t, 24, f24.CurCount)
	require.Equal(t, []object.Type{object.TypePlane}, objUnit.GetPlaneTargetObjTypes(f24.Name))

	f35c := ship.Aircraft.Groups[1]
	require.Equal(t, "F-35C", f35c.Name)
	require.EqualValues(t, 36, f35c.MaxCount)
	require.EqualValues(t, 36, f35c.CurCount)
	require.Equal(t, []object.Type{object.TypePlane, object.TypeShip}, objUnit.GetPlaneTargetObjTypes(f35c.Name))

	fa18e := ship.Aircraft.Groups[2]
	require.Equal(t, "FA-18E", fa18e.Name)
	require.EqualValues(t, 48, fa18e.MaxCount)
	require.EqualValues(t, 48, fa18e.CurCount)
	require.Equal(t, []object.Type{object.TypePlane, object.TypeShip}, objUnit.GetPlaneTargetObjTypes(fa18e.Name))

	fa70 := ship.Aircraft.Groups[3]
	require.Equal(t, "FA-70", fa70.Name)
	require.EqualValues(t, 36, fa70.MaxCount)
	require.EqualValues(t, 36, fa70.CurCount)
	require.Equal(t, []object.Type{object.TypePlane, object.TypeShip}, objUnit.GetPlaneTargetObjTypes(fa70.Name))

	sh60b := ship.Aircraft.Groups[4]
	require.Equal(t, "SH-60B", sh60b.Name)
	require.EqualValues(t, 24, sh60b.MaxCount)
	require.EqualValues(t, 24, sh60b.CurCount)
	require.Empty(t, objUnit.GetPlaneTargetObjTypes(sh60b.Name))

	total := 0
	for _, group := range ship.Aircraft.Groups {
		total += int(group.CurCount)
	}
	require.Equal(t, 168, total)
}

// TestAmericaDeckDefinesSixCatapultsAcrossThreeHulls 验证美国号绑定手工标注的六弹射点三体甲板与左右侧体纵向着舰滑道。
// 场景：carrier_decks.json5 的 CVX100America 使用标注页面导出的六个弹射位置，邻接间隔1.5s、单点冷却3s；主舰体不着舰；舰岛后侧另有两个直升机起降位。
// 预期：america 引用 CVX100America；六点按 C/L/R 各2点落在标注坐标，launchAngle 全为0、catapult 全为 true 且不限制机型；两条 landingLanes 仅位于左右分舰体（|lateral|≈0.36），从舰尾朝舰艏进近（approachAngle=0），在侧体弹射位后方拦停（forward=0.64 > L/R 的≈0.585）；两个 helipads 为用户手动标注后对称吸附、保留两位小数的 (forward 0.96, lateral -0.06) 与 (forward 0.96, lateral 0.06)；失败意味着标注位置、弹射朝向、降落安排或直升机起降位未写回。
// 覆盖：从 DeckMap 读取模板核对六点 hull/forward/lateral/冷却/滑跑/白名单与两条滑道的横向位置、纵向落点、进近角、模式及两个直升机起降位坐标，再验证 ShipMap 的甲板引用。
func TestAmericaDeckDefinesSixCatapultsAcrossThreeHulls(t *testing.T) {
	deck, ok := objUnit.DeckMap["CVX100America"]
	require.True(t, ok, "CVX100America deck not found in DeckMap")
	require.Len(t, deck.TakeoffPoints, 6)
	require.InDelta(t, 1.5, deck.AdjacentTakeoffGap, 1e-9)

	hulls := map[string]int{}
	wantPoints := []struct {
		hull             string
		forward, lateral float64
	}{
		{hull: "center", forward: 0.310822, lateral: -0.042118},
		{hull: "center", forward: 0.310822, lateral: 0.041137},
		{hull: "port", forward: 0.584594, lateral: -0.389216},
		{hull: "port", forward: 0.585198, lateral: -0.343539},
		{hull: "starboard", forward: 0.584594, lateral: 0.340912},
		{hull: "starboard", forward: 0.584594, lateral: 0.385412},
	}
	for idx, point := range deck.TakeoffPoints {
		hulls[point.Hull]++
		require.Equal(t, wantPoints[idx].hull, point.Hull)
		require.InDelta(t, wantPoints[idx].forward, point.Forward, 1e-6)
		require.InDelta(t, wantPoints[idx].lateral, point.Lateral, 1e-6)
		require.InDelta(t, 3.0, point.TakeOffTime, 1e-9)
		require.InDelta(t, 0.35, point.RunLength, 1e-9)
		require.Zero(t, point.LaunchAngle)
		require.True(t, point.Catapult)
		require.Empty(t, point.PlaneTypes)
	}
	require.Equal(t, map[string]int{"center": 2, "port": 2, "starboard": 2}, hulls)

	require.Empty(t, deck.Landing.Mode)
	require.Len(t, deck.LandingLanes, 2)
	wantLanes := []struct {
		forward float64
		lateral float64
		angle   float64
	}{
		{forward: 0.64, lateral: -0.3664, angle: 0},
		{forward: 0.64, lateral: 0.3632, angle: 0},
	}
	for idx, lane := range deck.LandingLanes {
		require.Equal(t, "deck", string(lane.Mode))
		require.InDelta(t, wantLanes[idx].forward, lane.Forward, 1e-9)
		require.InDelta(t, wantLanes[idx].lateral, lane.Lateral, 1e-9)
		require.InDelta(t, wantLanes[idx].angle, lane.ApproachAngle, 1e-9)
		require.InDelta(t, 1.0, lane.ApproachLength, 1e-9)
	}
	for _, point := range deck.TakeoffPoints[2:] {
		require.Less(t, point.Forward, deck.LandingLanes[0].Forward,
			"side-hull landing must stop aft of the side catapults")
	}

	ship, ok := objUnit.ShipMap["america"]
	require.True(t, ok, "america not found in ShipMap")
	require.Equal(t, "CVX100America", ship.Aircraft.Deck)
	require.InDelta(t, 255.0, ship.HullBeam(), 1e-9)
	require.Len(t, deck.Helipads, 2, "six-catapult deck must keep two independent helicopter pads")
	require.InDelta(t, 0.96, deck.Helipads[0].Forward, 1e-9)
	require.InDelta(t, -0.06, deck.Helipads[0].Lateral, 1e-9)
	require.InDelta(t, 0.96, deck.Helipads[1].Forward, 1e-9)
	require.InDelta(t, 0.06, deck.Helipads[1].Lateral, 1e-9)
}

// TestClemenceauPA28UsesStraightDeckWithoutCatapult 验证克莱蒙梭 PA28 改用无弹射器直通甲板直接起飞。
// 场景：ships.json5 的 clemenceau_pa28 原引用 modernCatapult，现应绑定 StraightDeckNoCatapult，普通平甲板起飞不需要弹射器。
// 预期：ShipMap 中 clemenceau_pa28 的 deck 名为 StraightDeckNoCatapult，模板只有1个起飞点、runLength=0.6 且 catapult=false；
// 失败意味着仍会按弹射器快速加速或使用旧弹射甲板。
// 覆盖：从 ShipMap 与 DeckMap 读取实际初始化结果，检查甲板引用、起飞点数量、滑跑距离和非弹射标记。
func TestClemenceauPA28UsesStraightDeckWithoutCatapult(t *testing.T) {
	ship, ok := objUnit.ShipMap["clemenceau_pa28"]
	require.True(t, ok, "clemenceau_pa28 not found in ShipMap")
	require.Equal(t, "StraightDeckNoCatapult", ship.Aircraft.Deck)
	deck, ok := objUnit.DeckMap["StraightDeckNoCatapult"]
	require.True(t, ok, "StraightDeckNoCatapult deck not found in DeckMap")
	require.Len(t, deck.TakeoffPoints, 1)
	require.InDelta(t, 0.6, deck.TakeoffPoints[0].RunLength, 1e-9)
	require.False(t, deck.TakeoffPoints[0].Catapult)
}

// TestF24UsesMixedAirToAirMissileLoadout 验证 F-24 初始化后使用 4+2+2 的空对空导弹混合挂载且不再带对空火箭。
// 场景：planes.json5 的 F-24 挂载 US/F-24/AIR/8，模板内含 AIM-54、AIM-7P Block II、AIM-9X 三个 loadout 条目，并内置 US/AIR/20/M61A1 机炮。
// 预期：有一门 M61A1 前向机炮和一个导弹发射架；三种弹依次为 4/2/2 发、总容量 8，均为对空弹且不可对舰、空中不装填；武器池不包含火箭。
// 覆盖：从 PlaneMap 取 F-24，核对机炮模板名称、实例挂载数、Loadout 顺序/数量/弹名、弹仓容量和目标能力，覆盖混装配置的初始化分支。
func TestF24UsesMixedAirToAirMissileLoadout(t *testing.T) {
	plane, ok := objUnit.PlaneMap["F-24"]
	require.True(t, ok, "F-24 not found in PlaneMap")
	require.Len(t, plane.Weapon.Guns, 1)
	require.Equal(t, "US/AIR/20/M61A1", plane.Weapon.Guns[0].Name)
	require.Empty(t, plane.Weapon.Rockets)
	require.Len(t, plane.Weapon.Missiles, 1)

	launcher := plane.Weapon.Missiles[0]
	require.Equal(t, "US/F-24/AIR/8", launcher.Name)
	require.Equal(t, 8, launcher.MagazineSize())
	require.True(t, launcher.AntiAircraft)
	require.False(t, launcher.AntiShip)
	require.Zero(t, launcher.ReloadTime)

	want := []struct {
		bulletName string
		count      int
	}{
		{bulletName: "US/MSL/1974/AIM-54", count: 4},
		{bulletName: "US/MSL/1991/AIM-7P", count: 2},
		{bulletName: "US/MSL/2003/AIM-9X", count: 2},
	}
	require.Len(t, launcher.Loadout, len(want))
	for i, item := range want {
		ammo := launcher.Loadout[i]
		require.Equal(t, item.bulletName, ammo.BulletName)
		require.Equal(t, item.count, ammo.Count)
		require.Equal(t, item.count, ammo.Loaded)
		require.True(t, ammo.AntiAircraft)
		require.False(t, ammo.AntiShip)
	}
	require.Equal(t, launcher.Range, plane.Weapon.MaxToPlaneRange)
}

// TestF35CUsesMixedAntiShipAndAirDefenseLoadout 验证 F-35C 同时拥有对空与对海两套可选挂载。
// 场景：planes.json5 的 F-35C 为 multirole，air_to_air 挂 4 枚 AIM-120 与 2 枚 AIM-9X，anti_ship 挂 2 枚 AGM-154、2 枚 AIM-120 与 2 枚
// AIM-9X；两套都带 GPU-8/A 机炮吊舱。
// 预期：两份模板 ID、目标类型与机炮一致；对空模板的 6 枚导弹全为对空、对海模板含 2 枚对舰弹，两个发射架均不空中再装填，默认挂载目标为飞机。
// 覆盖：从 PlaneLoadoutMap 取 F-35C，核对两套挂载的发射架/弹药顺序/数量/目标标志、初始装填与射程，并检查 GetPlaneTargetObjTypes 的两个目标类型。
func TestF35CUsesMixedAntiShipAndAirDefenseLoadout(t *testing.T) {
	variants, ok := objUnit.PlaneLoadoutMap["F-35C"]
	require.True(t, ok, "F-35C loadouts not found")
	require.Len(t, variants, 2)
	require.Equal(t, "air_to_air", variants[0].LoadoutId)
	require.Equal(t, "anti_ship", variants[1].LoadoutId)
	require.Equal(t, objUnit.PlaneTypeMultirole, variants[0].Type)
	require.Equal(t, []object.Type{object.TypePlane, object.TypeShip}, objUnit.GetPlaneTargetObjTypes("F-35C"))
	for _, plane := range variants {
		require.Len(t, plane.Weapon.Guns, 1)
		require.Equal(t, "US/AIR/25/GAU22A", plane.Weapon.Guns[0].Name)
		require.True(t, plane.Weapon.Guns[0].AntiShip)
		require.True(t, plane.Weapon.Guns[0].AntiAircraft)
		require.Len(t, plane.Weapon.Missiles, 1)
	}

	airLauncher := variants[0].Weapon.Missiles[0]
	require.Equal(t, "US/F-35C/AIR/6-AA", airLauncher.Name)
	require.Equal(t, 6, airLauncher.MagazineSize())
	require.False(t, airLauncher.AntiShip)
	require.True(t, airLauncher.AntiAircraft)
	require.Zero(t, airLauncher.ReloadTime)
	for i, want := range []struct {
		bulletName string
		count      int
	}{{"US/MSL/1991/AIM-120", 4}, {"US/MSL/2003/AIM-9X", 2}} {
		ammo := airLauncher.Loadout[i]
		require.Equal(t, want.bulletName, ammo.BulletName)
		require.Equal(t, want.count, ammo.Count)
		require.Equal(t, want.count, ammo.Loaded)
		require.False(t, ammo.AntiShip)
		require.True(t, ammo.AntiAircraft)
	}
	require.Greater(t, variants[0].Weapon.MaxToPlaneRange, 0.0)
	require.True(t, variants[0].Weapon.AntiAircraftReady())

	shipLauncher := variants[1].Weapon.Missiles[0]
	require.Equal(t, "US/F-35C/AIR/6", shipLauncher.Name)
	require.Equal(t, 6, shipLauncher.MagazineSize())
	require.True(t, shipLauncher.AntiShip)
	require.True(t, shipLauncher.AntiAircraft)
	require.Zero(t, shipLauncher.ReloadTime)
	for i, want := range []struct {
		bulletName string
		count      int
		antiShip   bool
	}{{"US/MSL/1999/AGM-154", 2, true}, {"US/MSL/1991/AIM-120", 2, false}, {"US/MSL/2003/AIM-9X", 2, false}} {
		ammo := shipLauncher.Loadout[i]
		require.Equal(t, want.bulletName, ammo.BulletName)
		require.Equal(t, want.count, ammo.Count)
		require.Equal(t, want.count, ammo.Loaded)
		require.Equal(t, want.antiShip, ammo.AntiShip)
	}
	require.Greater(t, variants[1].Weapon.MaxToShipRange, 0.0)
	require.True(t, variants[1].Weapon.AntiAircraftReady())
	require.Equal(t, object.TypePlane, objUnit.GetPlaneTargetObjType("F-35C"))
}

// TestFA18EUsesCannonLRASMAndSidewinders 验证 F/A-18E 同时拥有对空与对海两套可选挂载。
// 场景：planes.json5 的 FA-18E 为 multirole，air_to_air 挂 6 枚 AIM-120 与 2 枚 AIM-9X，anti_ship 挂 4 枚空射型 LRASM 与 2 枚 AIM-9X；
// 两套都带 M61A2 机炮。
// 预期：两份模板的 ID、目标类型与机炮一致；对空模板为 6 枚 AIM-120 与 2 枚 AIM-9X，对海模板为 4 枚 LRASM 与 2 枚 AIM-9X，初始装填且不空中再装填，默认挂载目标为飞机。
// 覆盖：从 PlaneLoadoutMap 取 FA-18E 的两套挂载，核对机炮名称、发射架/弹药顺序数量、初始装填、射程、AntiAircraftReady 和 GetPlaneTargetObjTypes。
func TestFA18EUsesCannonLRASMAndSidewinders(t *testing.T) {
	variants, ok := objUnit.PlaneLoadoutMap["FA-18E"]
	require.True(t, ok, "FA-18E loadouts not found")
	require.Len(t, variants, 2)
	require.Equal(t, "air_to_air", variants[0].LoadoutId)
	require.Equal(t, "anti_ship", variants[1].LoadoutId)
	require.Equal(t, objUnit.PlaneTypeMultirole, variants[0].Type)
	require.Equal(t, []object.Type{object.TypePlane, object.TypeShip}, objUnit.GetPlaneTargetObjTypes("FA-18E"))
	for _, plane := range variants {
		require.Len(t, plane.Weapon.Guns, 1)
		require.Equal(t, "US/AIR/20/M61A2", plane.Weapon.Guns[0].Name)
		require.Empty(t, plane.Weapon.Rockets)
		require.Len(t, plane.Weapon.Missiles, 1)
	}

	airLauncher := variants[0].Weapon.Missiles[0]
	require.Equal(t, "US/FA-18E/AIR/8-AA", airLauncher.Name)
	require.Equal(t, 8, airLauncher.MagazineSize())
	require.False(t, airLauncher.AntiShip)
	require.True(t, airLauncher.AntiAircraft)
	require.Zero(t, airLauncher.ReloadTime)
	for i, want := range []struct {
		bulletName string
		count      int
	}{{"US/MSL/1991/AIM-120", 6}, {"US/MSL/2003/AIM-9X", 2}} {
		ammo := airLauncher.Loadout[i]
		require.Equal(t, want.bulletName, ammo.BulletName)
		require.Equal(t, want.count, ammo.Count)
		require.Equal(t, want.count, ammo.Loaded)
		require.False(t, ammo.AntiShip)
		require.True(t, ammo.AntiAircraft)
	}
	require.Greater(t, variants[0].Weapon.MaxToPlaneRange, 0.0)
	require.True(t, variants[0].Weapon.AntiAircraftReady())

	shipLauncher := variants[1].Weapon.Missiles[0]
	require.Equal(t, "US/FA-18E/AIR/6", shipLauncher.Name)
	require.Equal(t, 6, shipLauncher.MagazineSize())
	require.True(t, shipLauncher.AntiShip)
	require.True(t, shipLauncher.AntiAircraft)
	require.Zero(t, shipLauncher.ReloadTime)
	for i, want := range []struct {
		bulletName string
		count      int
		antiShip   bool
	}{{"US/MSL/2018/AGM-158C-AIR", 4, true}, {"US/MSL/2003/AIM-9X", 2, false}} {
		ammo := shipLauncher.Loadout[i]
		require.Equal(t, want.bulletName, ammo.BulletName)
		require.Equal(t, want.count, ammo.Count)
		require.Equal(t, want.count, ammo.Loaded)
		require.Equal(t, want.antiShip, ammo.AntiShip)
	}
	require.Greater(t, variants[1].Weapon.MaxToShipRange, 0.0)
	require.True(t, variants[1].Weapon.AntiAircraftReady())
	require.Equal(t, object.TypePlane, objUnit.GetPlaneTargetObjType("FA-18E"))
}

// TestAirLaunchedLRASMHasNoBoosterAndStartsWithDeployedWings 验证 F/A-18E 使用的空射 LRASM 不带助推段，离架即直接绘制展开弹翼。
// 场景：初始化后从 objBullet.Map 取空射型 US/MSL/2018/AGM-158C-AIR 与舰射型 US/MSL/2018/AGM-158C，前者应无 Sections/DeployedSprite。
// 预期：舰射型仍有两段助推结构；空射型 BoosterJettisoned=false、MissileBodyRatio=1，MissileBodyImg 直接等于 AGM-158C-AIR（展开弹翼）的尺寸，
// 且不同于舰射型带助推段和折叠弹翼的贴图。
// 覆盖：比较两型模板的分段与换图字段，调用 BoosterJettisoned/MissileBodyRatio/MissileBodyImg 并比较 bulletImg 的 Bounds，覆盖无助推器时的整弹绘制分支。
func TestAirLaunchedLRASMHasNoBoosterAndStartsWithDeployedWings(t *testing.T) {
	air, ok := objBullet.Map["US/MSL/2018/AGM-158C-AIR"]
	require.True(t, ok, "air-launched LRASM missing")
	ship, ok := objBullet.Map["US/MSL/2018/AGM-158C"]
	require.True(t, ok, "ship-launched LRASM missing")

	require.Empty(t, air.Sections)
	require.Empty(t, air.DeployedSprite)
	require.NotEmpty(t, ship.Sections)
	require.False(t, air.BoosterJettisoned())
	require.Equal(t, 1.0, air.MissileBodyRatio())

	deployed := bulletImg.GetMissile("AGM-158C-AIR")
	require.Equal(t, bulletImg.GetMissile("AGM-158C_deployed").Bounds(), deployed.Bounds())
	require.Equal(t, deployed.Bounds(), air.MissileBodyImg().Bounds())
	require.NotEqual(t, bulletImg.GetMissile("AGM-158C").Bounds(), air.MissileBodyImg().Bounds())
}

// TestFA70UsesSelectableLoadouts 验证 F/A-70 的对空、对海挂载各自生成独立飞机模板。
// 场景：planes.json5 的 FA-70 为 multirole，带 air_to_air 与 anti_ship 两个挂载；两套挂载都内置两门 GAU-40，但导弹与主要目标类型不同。
// 预期：默认模板取第一份对空挂载，对空挂载为 8 枚 AIM-120 加 2 枚 AIM-9X 且只打飞机；对海挂载为 6 枚 AGM-154、2 枚 AIM-120、2 枚 AIM-9X 且主要打舰船。
// 覆盖：从 PlaneLoadoutMap 取两份运行时模板，核对 ID、目标类型、双机炮、导弹架名称与容量、Loadout 顺序、初始装填、射程汇总和 AntiAircraftReady。
func TestFA70UsesSelectableLoadouts(t *testing.T) {
	plane, ok := objUnit.PlaneMap["FA-70"]
	require.True(t, ok, "FA-70 not found in PlaneMap")
	require.Equal(t, objUnit.PlaneTypeMultirole, plane.Type)
	variants, ok := objUnit.PlaneLoadoutMap["FA-70"]
	require.True(t, ok, "FA-70 loadouts not found")
	require.Len(t, variants, 2)
	require.Equal(t, "air_to_air", variants[0].LoadoutId)
	require.Equal(t, "anti_ship", variants[1].LoadoutId)
	require.Equal(t, object.TypePlane, variants[0].AttackObjType())
	require.Equal(t, object.TypeShip, variants[1].AttackObjType())
	require.Equal(t, object.TypePlane, objUnit.GetPlaneTargetObjType("FA-70"))
	require.Equal(t, []object.Type{object.TypePlane, object.TypeShip}, objUnit.GetPlaneTargetObjTypes("FA-70"))

	airToAir := variants[0]
	require.Len(t, airToAir.Weapon.Guns, 2)
	for _, gun := range airToAir.Weapon.Guns {
		require.Equal(t, "US/AIR/30/GAU40", gun.Name)
		require.True(t, gun.AntiShip)
		require.True(t, gun.AntiAircraft)
	}
	require.Empty(t, airToAir.Weapon.Rockets)
	require.Len(t, airToAir.Weapon.Missiles, 1)
	airLauncher := airToAir.Weapon.Missiles[0]
	require.Equal(t, "US/FA-70/AIR/10", airLauncher.Name)
	require.Equal(t, 10, airLauncher.MagazineSize())
	require.False(t, airLauncher.AntiShip)
	require.True(t, airLauncher.AntiAircraft)
	require.Zero(t, airLauncher.ReloadTime)
	wantAir := []struct {
		bulletName   string
		count        int
		antiShip     bool
		antiAircraft bool
	}{
		{bulletName: "US/MSL/1991/AIM-120", count: 8, antiAircraft: true},
		{bulletName: "US/MSL/2003/AIM-9X", count: 2, antiAircraft: true},
	}
	require.Len(t, airLauncher.Loadout, len(wantAir))
	for i, item := range wantAir {
		ammo := airLauncher.Loadout[i]
		require.Equal(t, item.bulletName, ammo.BulletName)
		require.Equal(t, item.count, ammo.Count)
		require.Equal(t, item.count, ammo.Loaded)
		require.Equal(t, item.antiShip, ammo.AntiShip)
		require.Equal(t, item.antiAircraft, ammo.AntiAircraft)
	}
	require.Greater(t, airToAir.Weapon.MaxToPlaneRange, 0.0)
	require.True(t, airToAir.Weapon.AntiAircraftReady())

	antiShip := variants[1]
	require.Len(t, antiShip.Weapon.Guns, 2)
	require.Len(t, antiShip.Weapon.Missiles, 1)
	shipLauncher := antiShip.Weapon.Missiles[0]
	require.Equal(t, "US/FA-70/AIR/10-AS", shipLauncher.Name)
	require.Equal(t, 10, shipLauncher.MagazineSize())
	require.True(t, shipLauncher.AntiShip)
	require.True(t, shipLauncher.AntiAircraft)
	wantShip := []struct {
		bulletName string
		count      int
		antiShip   bool
	}{
		{bulletName: "US/MSL/1999/AGM-154", count: 6, antiShip: true},
		{bulletName: "US/MSL/1991/AIM-120", count: 2},
		{bulletName: "US/MSL/2003/AIM-9X", count: 2},
	}
	require.Len(t, shipLauncher.Loadout, len(wantShip))
	for i, item := range wantShip {
		ammo := shipLauncher.Loadout[i]
		require.Equal(t, item.bulletName, ammo.BulletName)
		require.Equal(t, item.count, ammo.Count)
		require.Equal(t, item.count, ammo.Loaded)
		require.Equal(t, item.antiShip, ammo.AntiShip)
	}
	require.Greater(t, antiShip.Weapon.MaxToShipRange, 0.0)
	require.True(t, antiShip.Weapon.MaxToPlaneRange > 0.0)
	require.True(t, antiShip.Weapon.AntiAircraftReady())
}

// TestChineseMultiroleJetsReturnAfterAntiShipMissilesExhausted 验证中国制海战机打空反舰弹后立即返航，不被剩余自卫空空弹留在目标空域。
// 场景：J-15 制海挂载（4 枚鹰击-83 + 2 枚霹雳-8，单仓混装）与 J-15T 制海挂载（3 个单枚鹰击-15 挂架 + 2 个单枚霹雳-10 挂架）；
// 将全部反舰弹清零，保留自卫空空弹。
// 预期：反舰弹未打空时 MustReturn 为 false；反舰弹清零后 HasLoadedAntiShipMissile 为 false、
// HasLoadedAntiAircraftMissile 仍为 true，但 MustReturn 必须为 true，否则飞机会在目标附近盘旋。
// 覆盖：从 PlaneLoadoutMap 取两型实际 anti_ship 模板并经 NewPlaneWithLoadout 复制；分别覆盖混装弹仓与单型弹仓的余弹判定。
func TestChineseMultiroleJetsReturnAfterAntiShipMissilesExhausted(t *testing.T) {
	for _, name := range []string{"J-15", "J-15T"} {
		t.Run(name, func(t *testing.T) {
			plane := objUnit.NewPlaneWithLoadout(
				name, "anti_ship", objPos.NewR(0, 0), 0, "", faction.HumanAlpha,
			)
			require.True(t, plane.DefensiveCannons, "现代对海机型应启用自卫机炮规则")
			require.False(t, plane.MustReturn(), "反舰弹未打空时不应提前返航")

			for _, launcher := range plane.Weapon.Missiles {
				if !launcher.AntiShip {
					continue
				}
				if len(launcher.Loadout) > 0 {
					for i := range launcher.Loadout {
						if launcher.Loadout[i].AntiShip {
							launcher.Loadout[i].Loaded = 0
							launcher.Loadout[i].Spare = 0
						}
					}
					continue
				}
				launcher.ShotCountBeforeReload = launcher.MagazineSize()
			}

			require.False(t, plane.Weapon.HasLoadedAntiShipMissile(), "反舰弹应已全部打空")
			require.True(t, plane.Weapon.HasLoadedAntiAircraftMissile(), "测试应保留自卫空空弹")
			require.True(t, plane.MustReturn(), "反舰弹打空后应立即返航，即使仍有自卫空空弹")
		})
	}
}

// TestFujianBowCatapultsShareHullForStaggeredLaunches 验证福建舰舰艏两条同向弹射器共享相邻避让组，不能同拍弹射。
// 场景：福建舰按飞行甲板外廓宽度建模；CNCatapult_fujian 配置三个电磁弹射点，前两个是舰艏弹射器，第三个是独立舰腰弹射器。
// 预期：相邻间隔大于 0，前两点属于同一个非空 hull，第三点使用不同 hull；三点均为 catapult；
// 右舷舰艏点向内收拢、前向角为负，其余两点前向角为 0；HullBeam 与 width 一致且 width 明显大于 40m 水线舰宽。
// 覆盖：从 DeckMap/ShipMap 读取初始化后的福建舰对象，断言间隔、hull 分组、弹射/朝向字段和甲板宽度。
func TestFujianBowCatapultsShareHullForStaggeredLaunches(t *testing.T) {
	ship, ok := objUnit.ShipMap["fujian"]
	require.True(t, ok, "fujian not found in ShipMap")
	require.Greater(t, ship.Width, 40.0, "Fujian width should use the flight-deck beam, not the 40m waterline beam")
	require.InDelta(t, ship.Width, ship.HullBeam(), 1e-9)

	deck, ok := objUnit.DeckMap["CNCatapult_fujian"]
	require.True(t, ok, "CNCatapult_fujian deck not found in DeckMap")
	require.Len(t, deck.TakeoffPoints, 3)
	require.Greater(t, deck.AdjacentTakeoffGap, 0.0)
	require.NotEmpty(t, deck.TakeoffPoints[0].Hull)
	require.Equal(t, deck.TakeoffPoints[0].Hull, deck.TakeoffPoints[1].Hull)
	require.NotEqual(t, deck.TakeoffPoints[0].Hull, deck.TakeoffPoints[2].Hull)
	require.True(t, deck.TakeoffPoints[0].Catapult)
	require.True(t, deck.TakeoffPoints[1].Catapult)
	require.True(t, deck.TakeoffPoints[2].Catapult)
	require.Less(t, deck.TakeoffPoints[0].LaunchAngle, 0.0)
	require.Zero(t, deck.TakeoffPoints[1].LaunchAngle)
	require.Zero(t, deck.TakeoffPoints[2].LaunchAngle)
}

// TestChineseWarshipsCarryZ20FHelicopters 验证漯河舰与南昌舰只靠舰尾直升机起降位即可放飞直-20F，并按编制轮换。
// 场景：ships.json5 给漯河编 1 架、南昌编 2 架 Z-20F，均绑定只含一个起降位的 CNHelipad_* 甲板模板（没有固定翼起飞点）。
// 预期：两舰初始化后均带 Z-20F 编组与 1 个起降位；同一拍第二架起飞被起降位占用拒绝，冷却到期后南昌能放第二架、漯河因单机库存不能再放。
// 覆盖：按舰名表驱动两型舰的编组和起降位结构，调用 TakeOffHelicopter 检查首架进入垂直起飞、冷却前拒绝与冷却到期后的库存分支。
func TestChineseWarshipsCarryZ20FHelicopters(t *testing.T) {
	oldTick := objUnit.SimTick()
	t.Cleanup(func() { objUnit.SetSimTick(oldTick) })

	cases := []struct {
		name      string
		deckName  string
		wantCount int64
	}{
		{name: "luohe", deckName: "CNHelipad_luohe", wantCount: 1},
		{name: "nanchang", deckName: "CNHelipad_nanchang", wantCount: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			objUnit.SetSimTick(100)
			ship := objUnit.NewShip(
				objUnit.NewShipUidGenerator(faction.HumanAlpha),
				tc.name,
				objPos.NewR(100, 100),
				0,
				faction.HumanAlpha,
			)
			require.True(t, ship.Aircraft.HasPlane)
			require.Equal(t, tc.deckName, ship.Aircraft.Deck)
			require.Equal(t, 1, ship.Aircraft.HelipadCount())
			require.Empty(t, objUnit.DeckMap[tc.deckName].TakeoffPoints)
			require.Len(t, ship.Aircraft.Groups, 1)
			require.Equal(t, "Z-20F", ship.Aircraft.Groups[0].Name)
			require.EqualValues(t, tc.wantCount, ship.Aircraft.Groups[0].CurCount)

			first, pad, ok := ship.Aircraft.TakeOffHelicopter(ship)
			require.True(t, ok)
			require.Equal(t, 0, pad)
			require.Equal(t, "Z-20F", first.Name)
			require.Equal(t, objUnit.PlaneFlightPhaseTakingOff, first.Flight.Phase)
			require.EqualValues(t, tc.wantCount-1, ship.Aircraft.Groups[0].CurCount)

			second, _, ok := ship.Aircraft.TakeOffHelicopter(ship)
			require.False(t, ok, "单一起降位仍在冷却时不能再放飞")
			require.Nil(t, second)

			objUnit.SetSimTick(100 + objUnit.ReloadTicks(ship.Aircraft.TakeOffTime))
			second, pad, ok = ship.Aircraft.TakeOffHelicopter(ship)
			if tc.wantCount == 1 {
				require.False(t, ok, "漯河舰只有 1 架直-20F，冷却到期后也不应再起飞")
				require.Nil(t, second)
				return
			}
			require.True(t, ok, "南昌舰第 2 架直-20F 应在起降位冷却后放飞")
			require.Equal(t, 0, pad)
			require.Equal(t, "Z-20F", second.Name)
			require.Zero(t, ship.Aircraft.Groups[0].CurCount)
		})
	}
}

// TestFujianCarriesZ20FHelicoptersOnDeck 验证福建舰编入 6 架直-20F，并能从 5 个甲板起降位轮换放飞。
// 场景：ships.json5 给福建舰 Z-20F×6，CNCatapult_fujian 在三个弹射点和一条着舰滑道之外登记 5 个 helipads；SimTick=100 时连续放飞。
// 预期：初始化后起降位 5 个、直-20F 库存 6；同一拍可放飞 5 架并占满 5 个位（pad 0~4），第 6 架因冷却被拒；推进一个起降冷却后可放第 6 架且库存归零。
// 覆盖：NewShip 构建真实福建舰，经 TakeOffHelicopter 检查多起降位并发占用、Z-20F 库存扣减与冷却到期分支；不验证绘制位置或像素。
func TestFujianCarriesZ20FHelicoptersOnDeck(t *testing.T) {
	oldTick := objUnit.SimTick()
	t.Cleanup(func() { objUnit.SetSimTick(oldTick) })
	objUnit.SetSimTick(100)

	ship := objUnit.NewShip(
		objUnit.NewShipUidGenerator(faction.HumanAlpha),
		"fujian",
		objPos.NewR(100, 100),
		0,
		faction.HumanAlpha,
	)
	require.Equal(t, 5, ship.Aircraft.HelipadCount())
	z20Index := -1
	for idx, group := range ship.Aircraft.Groups {
		if group.Name == "Z-20F" {
			z20Index = idx
			break
		}
	}
	require.GreaterOrEqual(t, z20Index, 0, "福建舰应编入 Z-20F")
	require.EqualValues(t, 6, ship.Aircraft.Groups[z20Index].CurCount)

	for idx := range 5 {
		plane, pad, ok := ship.Aircraft.TakeOffHelicopter(ship)
		require.True(t, ok, "第 %d 架直-20F 应有空闲起降位", idx+1)
		require.Equal(t, idx, pad)
		require.Equal(t, "Z-20F", plane.Name)
		require.Equal(t, objUnit.PlaneFlightPhaseTakingOff, plane.Flight.Phase)
	}
	sixth, _, ok := ship.Aircraft.TakeOffHelicopter(ship)
	require.False(t, ok, "5 个起降位都在冷却时第 6 架不能放飞")
	require.Nil(t, sixth)
	require.EqualValues(t, 1, ship.Aircraft.Groups[z20Index].CurCount)

	objUnit.SetSimTick(100 + objUnit.ReloadTicks(ship.Aircraft.TakeOffTime))
	sixth, pad, ok := ship.Aircraft.TakeOffHelicopter(ship)
	require.True(t, ok, "起降位冷却到期后应能放飞第 6 架")
	require.Equal(t, 0, pad)
	require.Equal(t, "Z-20F", sixth.Name)
	require.Zero(t, ship.Aircraft.Groups[z20Index].CurCount)
}
