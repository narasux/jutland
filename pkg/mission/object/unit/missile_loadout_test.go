package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestMissileLoadoutPicksAmmoByTargetType 验证混装发射架按目标类型选弹并各自计弹。
// 场景：发射架装 2 发防空弹 + 1 发反潜弹；先打飞机、再打水下潜艇，最后弹仓打空。
// 预期：打飞机只消耗防空弹，打潜艇只消耗反潜弹；三发后 AmmoLeft 归零、Reloaded 为 false。
// 覆盖：pickAmmo 的角色筛选、ammo.Loaded/LoadedTotal 扣减、startReload 无备弹时的空仓分支。
func TestMissileLoadoutPicksAmmoByTargetType(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-loadout-aa", false)
	registerLoadoutBullet(t, "test-loadout-asw", true)

	launcher := &MissileLauncher{
		Name: "test-loadout", Loadout: []MissileAmmo{
			{
				BulletName: "test-loadout-aa", Count: 2, Range: 10, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
			{
				BulletName: "test-loadout-asw", Count: 1, Range: 10, BulletSpeed: 0.3,
				AntiSubmarine: true, Loaded: 1,
			},
		},
		LoadedTotal: 3, ShotInterval: 0, ReloadTime: 5, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	plane := &Plane{
		Uid: "plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}
	sub := &BattleShip{
		Uid: "sub", Type: ShipTypeSubmarine, CurHP: 100,
		CurPos: objPos.NewR(11, 10), BelongPlayer: faction.ComputerAlpha,
	}
	sub.Submarine.DiveState = DiveStateSubmerged

	SetSimTick(1)
	aaBullets := launcher.Fire(shooter, plane)
	require.Len(t, aaBullets, 1)
	require.Equal(t, "test-loadout-aa", aaBullets[0].Name, "打飞机应选防空弹")
	require.Equal(t, 1, launcher.Loadout[0].Loaded)
	require.Equal(t, 2, launcher.LoadedTotal)

	aswBullets := launcher.Fire(shooter, sub)
	require.Len(t, aswBullets, 1)
	require.Equal(t, "test-loadout-asw", aswBullets[0].Name, "打潜艇应选反潜弹")
	require.Zero(t, launcher.Loadout[1].Loaded)
	require.Equal(t, 1, launcher.LoadedTotal)

	aaBullets = launcher.Fire(shooter, plane)
	require.Len(t, aaBullets, 1)
	require.Zero(t, launcher.AmmoLeft(), "三发打完后混装弹仓应为空")
	require.False(t, launcher.Reloaded(), "没有备用弹时不应再装填")
}

// TestMissileLoadoutSingleTypeReloadsFromSpare 验证单型 loadout 仍可按弹仓装填备用弹。
// 场景：单型混装弹仓容量 2、总备弹 4；连打两发后进入装填，装填结束再打两发。
// 预期：第一次两发后 Reloaded 为 false，推进装填时间后恢复；总共能打出 4 发后空仓。
// 覆盖：loadout 单型 Spare 扣减、ReloadStartTick 门限与 LoadedTotal 重置。
func TestMissileLoadoutSingleTypeReloadsFromSpare(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-loadout-single", false)

	launcher := &MissileLauncher{
		Name: "test-loadout-single", Loadout: []MissileAmmo{
			{
				BulletName: "test-loadout-single", Count: 2, Range: 10, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2, Spare: 2,
			},
		},
		LoadedTotal: 2, ShotInterval: 0, ReloadTime: 1, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	plane := &Plane{
		Uid: "plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}

	SetSimTick(1)
	require.Len(t, launcher.Fire(shooter, plane), 1)
	SetSimTick(2)
	require.Len(t, launcher.Fire(shooter, plane), 1)
	require.False(t, launcher.Reloaded(), "弹仓打空后应等待装填")
	require.Equal(t, 2, launcher.AmmoLeft(), "弹库应还剩一整仓备弹")

	SetSimTick(70)
	require.True(t, launcher.Reloaded(), "装填完成后应恢复")
	require.Len(t, launcher.Fire(shooter, plane), 1)
	SetSimTick(71)
	require.Len(t, launcher.Fire(shooter, plane), 1)
	require.Zero(t, launcher.AmmoLeft(), "备弹打完后应为空")
	require.False(t, launcher.Reloaded())
}

// registerLoadoutBullet 注册一枚测试导弹并登记清理。
func registerLoadoutBullet(t *testing.T, name string, antiSubmarine bool) {
	t.Helper()
	old, had := objBullet.Map[name]
	objBullet.Map[name] = &objBullet.Bullet{
		Name: name, Type: objBullet.TypeMissile, Damage: 10, AntiSubmarine: antiSubmarine,
	}
	t.Cleanup(func() {
		if had {
			objBullet.Map[name] = old
			return
		}
		delete(objBullet.Map, name)
	})
}

// TestMissileLoadoutReportsRangePerTargetRole 验证混装发射架按弹种分别上报对舰/对空/对潜射程。
// 场景：同一弹仓装反舰弹（60 格）、防空弹（20 格）与反潜弹（15 格），反舰弹射程最远；
// 舰船初始化用这些射程决定 AI 的搜索半径。
// 预期：MaxAntiShipRange=60、MaxAntiAircraftRange=20、MaxAntiSubmarineRange=15；
// 单型发射架按自身角色返回 Range，其他角色返回 0；失败意味着反舰弹的远射程被算进防空/反潜射程。
// 覆盖：三型混装弹仓断言三个角色射程，再用单型防空发射架断言非本角色返回 0。
func TestMissileLoadoutReportsRangePerTargetRole(t *testing.T) {
	mixed := &MissileLauncher{
		Name: "test-role-range",
		Loadout: []MissileAmmo{
			{BulletName: "as", Count: 8, Range: 60, AntiShip: true},
			{BulletName: "aa", Count: 8, Range: 20, AntiAircraft: true},
			{BulletName: "asw", Count: 8, Range: 15, AntiSubmarine: true},
		},
		Range: 60, AntiShip: true, AntiAircraft: true, AntiSubmarine: true,
	}
	require.Equal(t, 60.0, mixed.MaxAntiShipRange())
	require.Equal(t, 20.0, mixed.MaxAntiAircraftRange())
	require.Equal(t, 15.0, mixed.MaxAntiSubmarineRange())

	single := &MissileLauncher{Name: "test-aa-range", Range: 30, AntiAircraft: true}
	require.Equal(t, 30.0, single.MaxAntiAircraftRange())
	require.Zero(t, single.MaxAntiShipRange())
	require.Zero(t, single.MaxAntiSubmarineRange())
}

// TestDualRoleMissileLauncherFiresAntiShipRound 验证防空/反舰混装发射架仍能向舰船发射反舰弹。
// 场景：一座 055 式混装垂发同时装防空弹与反舰弹，本拍没有飞机目标，只有反舰目标；
// 旧逻辑把“能防空”的发射架整体排除在反舰目标分配之外，混装垂发的反舰弹会永远打不出去。
// 预期：FireAt 用该发射架打出 1 发反舰弹（test-dual-as），防空弹数量不变；
// 失败意味着混装发射架被对空过滤器挡住，鹰击-20 这类弹无法出管。
// 覆盖：构造带 loadout 的发射架与敌舰，调用 BattleShip.FireAt 后断言弹名与两种弹的剩余量。
func TestDualRoleMissileLauncherFiresAntiShipRound(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-dual-aa", false)
	registerLoadoutBullet(t, "test-dual-as", false)

	launcher := &MissileLauncher{
		Name: "test-dual", Loadout: []MissileAmmo{
			{
				BulletName: "test-dual-aa", Count: 2, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
			{
				BulletName: "test-dual-as", Count: 2, Range: 60, BulletSpeed: 0.3,
				AntiShip: true, Loaded: 2,
			},
		},
		LoadedTotal: 4, AntiAircraft: true, AntiShip: true, Range: 60,
		ReloadTime: 1, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "dual", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	shooter.Weapon.Missiles = []*MissileLauncher{launcher}
	enemy := &BattleShip{
		Uid: "enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(15, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}

	SetSimTick(1)
	bullets := shooter.FireAt(FireTargets{AntiShipTargets: []Hurtable{enemy}})
	require.Len(t, bullets, 1, "混装发射架应能打出反舰弹")
	require.Equal(t, "test-dual-as", bullets[0].Name)
	require.Equal(t, 2, launcher.Loadout[0].Loaded, "防空弹不应被消耗")
	require.Equal(t, 1, launcher.Loadout[1].Loaded)
}

// newOrderTestLauncher 造一座按 反潜 → 反舰 → 防空 装填的混装发射架。
// 三型各 2 发、射界全向，供 loadout 顺序测试复用。
func newOrderTestLauncher() *MissileLauncher {
	return &MissileLauncher{
		Name: "test-order",
		Loadout: []MissileAmmo{
			{
				BulletName: "test-order-asw", Count: 2, Range: 20, BulletSpeed: 0.3,
				AntiSubmarine: true, Loaded: 2,
			},
			{
				BulletName: "test-order-as", Count: 2, Range: 30, BulletSpeed: 0.3,
				AntiShip: true, Loaded: 2,
			},
			{
				BulletName: "test-order-aa", Count: 2, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
		},
		LoadedTotal: 6, Range: 30, AntiSubmarine: true, AntiShip: true, AntiAircraft: true,
		ReloadTime: 1, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
}

// newOrderTestShooter 造一艘只带指定导弹发射架的测试舰。
func newOrderTestShooter(launcher *MissileLauncher) *BattleShip {
	shooter := &BattleShip{
		Uid: "order-shooter", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), CurRotation: 90, BelongPlayer: faction.HumanAlpha,
		Length: 100, Width: 10,
	}
	shooter.Weapon.Missiles = []*MissileLauncher{launcher}
	return shooter
}

// TestMixedLauncherFiresInLoadoutOrder 验证混装发射架按 loadout 顺序决定同拍目标优先级。
// 场景：发射架按 反潜 → 反舰 → 防空 装填，同拍同时存在潜艇、敌舰与敌机；
// 旧实现按 反潜 → 防空 → 反舰 的固定循环，后部垂发的防空弹会先占掉发射通道，反舰弹被推迟。
// 预期：有潜艇时先打长缨-15；没有潜艇但有敌舰时打鹰击-20；只剩敌机时才打海红旗-9C。
// 覆盖：三个子场景分别构造 潜艇+敌舰+敌机 / 敌舰+敌机 / 敌机，断言首发弹名与三种弹的剩余量。
func TestMixedLauncherFiresInLoadoutOrder(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-order-asw", true)
	registerLoadoutBullet(t, "test-order-as", false)
	registerLoadoutBullet(t, "test-order-aa", false)

	plane := &Plane{
		Uid: "order-plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}
	enemy := &BattleShip{
		Uid: "order-enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(15, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}
	sub := &BattleShip{
		Uid: "order-sub", Type: ShipTypeSubmarine, CurHP: 100,
		CurPos: objPos.NewR(11, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}
	sub.Submarine.DiveState = DiveStateSubmerged

	allTargets := FireTargets{
		AntiSubmarine: sub, AntiSubmarineMissileTarget: sub,
		AntiShipTargets: []Hurtable{enemy}, MissileTargets: []Hurtable{plane},
	}
	surfaceTargets := FireTargets{
		AntiShipTargets: []Hurtable{enemy}, MissileTargets: []Hurtable{plane},
	}
	airTargets := FireTargets{MissileTargets: []Hurtable{plane}}

	tests := []struct {
		name       string
		targets    FireTargets
		wantBullet string
		wantLoaded [3]int
	}{
		{
			name: "有潜艇时先反潜", targets: allTargets,
			wantBullet: "test-order-asw", wantLoaded: [3]int{1, 2, 2},
		},
		{
			name: "无潜艇时反舰优先于防空", targets: surfaceTargets,
			wantBullet: "test-order-as", wantLoaded: [3]int{2, 1, 2},
		},
		{
			name: "只剩敌机时打防空弹", targets: airTargets,
			wantBullet: "test-order-aa", wantLoaded: [3]int{2, 2, 1},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			launcher := newOrderTestLauncher()
			shooter := newOrderTestShooter(launcher)
			SetSimTick(1)
			bullets := shooter.FireAt(test.targets)
			require.Len(t, bullets, 1)
			require.Equal(t, test.wantBullet, bullets[0].Name)
			require.Equal(t, test.wantLoaded, [3]int{
				launcher.Loadout[0].Loaded,
				launcher.Loadout[1].Loaded,
				launcher.Loadout[2].Loaded,
			})
		})
	}
}

// TestMixedLauncherHonorsReverseLoadoutOrder 验证优先级来自 loadout 顺序而不是写死的反舰优先。
// 场景：同一具混装架把防空弹排在反舰弹前面，同拍同时存在敌舰与敌机。
// 预期：先打防空弹（test-reverse-aa），反舰弹不消耗；失败意味着实现把反舰弹写死成最高优先级。
// 覆盖：loadout [防空, 反舰] + MissileTargets/AntiShipTargets 同时非空，断言首发弹名与余弹。
func TestMixedLauncherHonorsReverseLoadoutOrder(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-reverse-aa", false)
	registerLoadoutBullet(t, "test-reverse-as", false)

	launcher := &MissileLauncher{
		Name: "test-reverse",
		Loadout: []MissileAmmo{
			{
				BulletName: "test-reverse-aa", Count: 2, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
			{
				BulletName: "test-reverse-as", Count: 2, Range: 30, BulletSpeed: 0.3,
				AntiShip: true, Loaded: 2,
			},
		},
		LoadedTotal: 4, Range: 30, AntiAircraft: true, AntiShip: true,
		ReloadTime: 1, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := newOrderTestShooter(launcher)
	plane := &Plane{
		Uid: "reverse-plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}
	enemy := &BattleShip{
		Uid: "reverse-enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(15, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}

	SetSimTick(1)
	bullets := shooter.FireAt(FireTargets{
		AntiShipTargets: []Hurtable{enemy}, MissileTargets: []Hurtable{plane},
	})
	require.Len(t, bullets, 1)
	require.Equal(t, "test-reverse-aa", bullets[0].Name)
	require.Equal(t, 1, launcher.Loadout[0].Loaded)
	require.Equal(t, 2, launcher.Loadout[1].Loaded)
}

// TestPureAntiAircraftLauncherKeepsAirPriority 验证纯防空发射架即使同拍有反舰目标也先打飞机。
// 场景：前部垂发只装海红旗-9C，同拍同时存在敌舰与敌机；前部没有反舰弹，loadout 顺序只有防空。
// 预期：FireAt 打出防空弹，反舰目标不消耗该架；失败意味着混装优先级改动误伤了纯防空架。
// 覆盖：单型 loadout 发射架 + MissileTargets/AntiShipTargets 同时非空，断言弹名与防空弹余量。
func TestPureAntiAircraftLauncherKeepsAirPriority(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-pure-aa", false)

	launcher := &MissileLauncher{
		Name: "test-pure-aa",
		Loadout: []MissileAmmo{
			{
				BulletName: "test-pure-aa", Count: 2, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 2,
			},
		},
		LoadedTotal: 2, Range: 20, AntiAircraft: true,
		ReloadTime: 1, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := newOrderTestShooter(launcher)
	plane := &Plane{
		Uid: "pure-plane", CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha, CurHP: 100,
	}
	enemy := &BattleShip{
		Uid: "pure-enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(15, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}

	SetSimTick(1)
	bullets := shooter.FireAt(FireTargets{
		AntiShipTargets: []Hurtable{enemy}, MissileTargets: []Hurtable{plane},
	})
	require.Len(t, bullets, 1)
	require.Equal(t, "test-pure-aa", bullets[0].Name)
	require.Equal(t, 1, launcher.Loadout[0].Loaded)
}

// newASWSurfaceTestLauncher 造一座 反潜 → 反舰 → 防空 的混装发射架。
// 反潜弹 16 发、反舰弹 24 发、防空弹 16 发，可按用例指定前两类弹的当前待发数。
func newASWSurfaceTestLauncher(aswLoaded, asmLoaded int) *MissileLauncher {
	return &MissileLauncher{
		Name: "test-asw-surface",
		Loadout: []MissileAmmo{
			{
				BulletName: "test-asw-surface-asw", Count: 16, Range: 20, BulletSpeed: 0.3,
				AntiSubmarine: true, Loaded: aswLoaded,
			},
			{
				BulletName: "test-asw-surface-as", Count: 24, Range: 100, BulletSpeed: 0.3,
				AntiShip: true, Loaded: asmLoaded,
			},
			{
				BulletName: "test-asw-surface-aa", Count: 16, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 16,
			},
		},
		LoadedTotal: aswLoaded + asmLoaded + 16,
		Range:       100, AntiSubmarine: true, AntiShip: true, AntiAircraft: true,
		ReloadTime: 1, LaunchRangeRatio: [2]float64{0, 0.9},
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
}

// TestASWSurfaceFallbackRule 验证反潜弹近程应急对舰的触发条件。
// 场景：055 式混装垂发按 反潜 → 反舰 → 防空 装填；用例覆盖反舰弹打光/未打完且无目标、
// 反潜弹只剩一半、敌舰超出半射程、有潜艇接触、应急目标本身是潜艇等组合。
// 预期：只有反舰弹全部打完、无潜艇在反潜射程、敌舰在反潜弹半射程内且反潜弹仍高于
// 一半时，才用长缨-15 对舰；反舰弹还有弹时始终不打长缨-15，保留量不足或距离过远时不打。
// 覆盖：FireAt 的 fallback 分支、CanUseAntiSubmarineAgainstSurface 的保留量判定、
// FireAntiShipFallback 的距离/目标类型过滤，以及反潜目标优先于水面补刀。
func TestASWSurfaceFallbackRule(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-asw-surface-asw", true)
	registerLoadoutBullet(t, "test-asw-surface-as", false)
	registerLoadoutBullet(t, "test-asw-surface-aa", false)

	enemy := &BattleShip{
		Uid: "close-enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(15, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}
	farEnemy := &BattleShip{
		Uid: "far-enemy", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 23), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}
	sub := &BattleShip{
		Uid: "close-sub", Type: ShipTypeSubmarine, CurHP: 100,
		CurPos: objPos.NewR(12, 10), CurRotation: 90, BelongPlayer: faction.ComputerAlpha,
		Length: 100, Width: 10,
	}
	sub.Submarine.DiveState = DiveStateSubmerged

	tests := []struct {
		name          string
		aswLoaded     int
		asmLoaded     int
		targets       FireTargets
		wantBullet    string
		wantTargetUID string
		wantASW       int
		wantASM       int
	}{
		{
			name: "反舰弹打光时长缨-15补刀", aswLoaded: 16, asmLoaded: 0,
			targets: FireTargets{
				AntiShipTargets: []Hurtable{enemy}, CloseSurface: enemy,
			},
			wantBullet: "test-asw-surface-asw", wantTargetUID: "close-enemy", wantASW: 15, wantASM: 0,
		},
		{
			name: "反舰弹可用时先打反舰弹", aswLoaded: 16, asmLoaded: 24,
			targets: FireTargets{
				AntiShipTargets: []Hurtable{enemy}, CloseSurface: enemy,
			},
			wantBullet: "test-asw-surface-as", wantTargetUID: "close-enemy", wantASW: 16, wantASM: 23,
		},
		{
			name: "反舰弹未打完时无目标也不补刀", aswLoaded: 16, asmLoaded: 24,
			targets:    FireTargets{CloseSurface: enemy},
			wantBullet: "", wantASW: 16, wantASM: 24,
		},
		{
			name: "反潜弹只剩一半时保留", aswLoaded: 8, asmLoaded: 0,
			targets: FireTargets{
				AntiShipTargets: []Hurtable{enemy}, CloseSurface: enemy,
			},
			wantBullet: "", wantASW: 8, wantASM: 0,
		},
		{
			name: "超出半射程不补刀", aswLoaded: 16, asmLoaded: 0,
			targets: FireTargets{
				AntiShipTargets: []Hurtable{farEnemy}, CloseSurface: farEnemy,
			},
			wantBullet: "", wantASW: 16, wantASM: 0,
		},
		{
			name: "潜艇目标优先", aswLoaded: 16, asmLoaded: 0,
			targets: FireTargets{
				AntiSubmarine: sub, AntiSubmarineMissileTarget: sub,
				AntiShipTargets: []Hurtable{enemy}, CloseSurface: enemy,
			},
			wantBullet: "test-asw-surface-asw", wantTargetUID: "close-sub", wantASW: 15, wantASM: 0,
		},
		{
			name: "应急目标不能是潜艇", aswLoaded: 16, asmLoaded: 0,
			targets:    FireTargets{CloseSurface: sub},
			wantBullet: "", wantASW: 16, wantASM: 0,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			launcher := newASWSurfaceTestLauncher(test.aswLoaded, test.asmLoaded)
			shooter := newOrderTestShooter(launcher)
			SetSimTick(1)
			bullets := shooter.FireAt(test.targets)
			if test.wantBullet == "" {
				require.Empty(t, bullets)
			} else {
				require.Len(t, bullets, 1)
				require.Equal(t, test.wantBullet, bullets[0].Name)
				if test.wantTargetUID != "" {
					require.Equal(t, test.wantTargetUID, bullets[0].TargetUID)
				}
			}
			require.Equal(t, test.wantASW, launcher.Loadout[0].Loaded)
			require.Equal(t, test.wantASM, launcher.Loadout[1].Loaded)
		})
	}
}

// TestAntiShipAmmoExhaustedIncludesSpare 验证反舰弹备用弹未打完时不算“全部打完”。
// 场景：混装发射架的反舰弹 Loaded=0、Spare=1，正在等待装填；另一个同为 0/0。
// 预期：前者 false、后者 true；失败意味着长缨-15 会在反舰弹还在弹库时提前补刀。
// 覆盖：AntiShipAmmoExhausted 的 Loaded+Spare 判定，以及无备弹时的空仓分支。
func TestAntiShipAmmoExhaustedIncludesSpare(t *testing.T) {
	withSpare := &MissileLauncher{
		Loadout: []MissileAmmo{
			{BulletName: "test-spare-as", Count: 2, AntiShip: true, Loaded: 0, Spare: 1},
		},
	}
	require.False(t, withSpare.AntiShipAmmoExhausted())

	empty := &MissileLauncher{
		Loadout: []MissileAmmo{
			{BulletName: "test-spare-as", Count: 2, AntiShip: true, Loaded: 0, Spare: 0},
		},
	}
	require.True(t, empty.AntiShipAmmoExhausted())
}
