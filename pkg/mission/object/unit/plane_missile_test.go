package unit

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestAirRangeKMToCellsUsesAirCombatScale 验证空射武器使用空战比例尺而不是舰载武器幂律。
// 场景：180 km 空射反舰导弹按 0.25 格/km 应得 45 格；若错用舰载 RangeKMToCells 会得到约 87.8 格，
// 在 76 格靶舰场景中会盖过整个目标距离，让飞机完全不必飞出基地。
// 预期：AirRangeKMToCells(150)=37.5、180=45，且小于同公里数的 RangeKMToCells(180)；0 与负数返回 0。
// 覆盖：空射曲线正常点值、与舰载曲线同输入对照、0/-1 零值分支。
func TestAirRangeKMToCellsUsesAirCombatScale(t *testing.T) {
	for km, want := range map[float64]float64{150: 37.5, 180: 45} {
		if got := AirRangeKMToCells(km); math.Abs(got-want) > 1e-9 {
			t.Fatalf("AirRangeKMToCells(%v) = %v, want %v", km, got, want)
		}
	}
	if air, ship := AirRangeKMToCells(180), RangeKMToCells(180); air >= ship {
		t.Fatalf("air scale %.2f should stay below ship curve %.2f cells", air, ship)
	}
	for _, km := range []float64{0, -1} {
		if got := AirRangeKMToCells(km); got != 0 {
			t.Fatalf("AirRangeKMToCells(%v) = %v, want 0", km, got)
		}
	}
}

// TestPlaneMissileFireConsumesMagazineWithoutAirReload 验证机载导弹一仓两发、发射间隔与弹尽返航。
// 场景：挂载空射反舰导弹的攻击机在 (10,80) 朝北，目标舰在正北 30 格；模板故意预置 SpareAmmo=4，
// 模拟飞机不能把舰船的备用弹仓带到空中。第一发后再立刻发射应被 2 秒间隔拒绝。
// 预期：NewPlaneMissileLauncher 清空备弹，首发生成 1 枚、AmmoLeft=1、MustReturn=false；
// 间隔未满再射 0 枚；到 2 秒后第二发生成 1 枚、AmmoLeft=0、Reloaded=false、MustReturn=true。
// 覆盖：机载构造器、Plane.Fire 导弹循环、ShotInterval、单仓耗尽不装填与 MustReturn 分支。
func TestPlaneMissileFireConsumesMagazineWithoutAirReload(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-air-launch-asm"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           500,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 120},
		LaunchSpeedRatio: 0.99,
		AccelerationTime: 0.01,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	const launcherName = "test-air-launch-asm/2"
	oldLauncher, hadLauncher := PlaneMissileLauncherMap[launcherName]
	PlaneMissileLauncherMap[launcherName] = &MissileLauncher{
		Name: launcherName, BulletName: bulletName, BulletCount: 2,
		ShotInterval: 2, Range: 45, BulletSpeed: 0.075, AntiShip: true,
		LeftFiringArc: FiringArc{Start: 180, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 180},
		SpareAmmo: 4,
	}
	t.Cleanup(func() {
		if hadLauncher {
			PlaneMissileLauncherMap[launcherName] = oldLauncher
		} else {
			delete(PlaneMissileLauncherMap, launcherName)
		}
	})

	launcher := NewPlaneMissileLauncher(
		launcherName, WeaponMountPos{},
		FiringArc{Start: 180, End: 360}, FiringArc{Start: 0, End: 180},
	)
	if launcher.SpareAmmo != 0 {
		t.Fatalf("air launcher spare ammo = %d, want 0", launcher.SpareAmmo)
	}
	plane := &Plane{
		Uid: "missile-test-m", Type: PlaneTypeAttacker, CurHP: 100,
		CurPos: objPos.NewR(10, 80), CurRotation: 0,
		BelongPlayer: faction.HumanAlpha, Range: 550, RemainRange: 550,
		Weapon: PlaneWeapon{Missiles: []*MissileLauncher{launcher}},
	}
	target := &BattleShip{
		Uid: "missile-test-target", Type: ShipTypeCruiser, CurHP: 1000, TotalHP: 1000,
		CurPos: objPos.NewR(10, 50), BelongPlayer: faction.ComputerAlpha,
	}

	SetSimTick(100)
	if !plane.HasUsableOrdnanceFor(target) || plane.MustReturn() {
		t.Fatalf("fresh missile plane unusable or forced home: usable=%v", plane.HasUsableOrdnanceFor(target))
	}
	if shot := plane.Fire(target); len(shot) != 1 {
		t.Fatalf("first missile shot = %d, want 1", len(shot))
	}
	if got := launcher.AmmoLeft(); got != 1 {
		t.Fatalf("ammo after first shot = %d, want 1", got)
	}
	if shot := plane.Fire(target); len(shot) != 0 {
		t.Fatalf("shot before interval elapsed = %d, want 0", len(shot))
	}
	if plane.MustReturn() {
		t.Fatal("plane must return with one missile left")
	}

	SetSimTick(220)
	if shot := plane.Fire(target); len(shot) != 1 {
		t.Fatalf("second missile shot = %d, want 1", len(shot))
	}
	if got := launcher.AmmoLeft(); got != 0 {
		t.Fatalf("ammo after second shot = %d, want 0", got)
	}
	if launcher.Reloaded() {
		t.Fatal("air launcher reloaded from spare ammo")
	}
	if !plane.MustReturn() {
		t.Fatal("plane must return with empty missile magazine")
	}
}

// TestPlaneMixedAirToAirLoadoutFiresInPriorityOrder 验证空射混装按 loadout 顺序打完远程、中距和近距对空弹。
// 场景：F-24 式单发射架混装一仓 AIM-54/AIM-7P Block II/AIM-9X 各 1 发，射程 15/10/6 格，目标飞机在正北 3 格；三型弹的发射间隔共用 1 秒。
// 预期：第 100 拍先发 AIM-54，159 拍仍在间隔内不发；160 拍发 AIM-7P Block II，220 拍发 AIM-9X，280 拍弹仓已空不发射且不空中装填。
// 覆盖：构造三型防空弹与混装模板，逐次调用 Plane.Fire，核对弹名顺序、间隔、待发数从 3 降到 0，以及 LoadedTotal 清零后的 Reloaded 分支。
func TestPlaneMixedAirToAirLoadoutFiresInPriorityOrder(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	const launcherName = "test-air-mixed-aa"
	bulletNames := []string{"test-air-aim-54", "test-air-aim-7p", "test-air-aim-9x"}
	ammoRanges := []float64{15, 10, 6}
	for i, name := range bulletNames {
		oldBullet, hadBullet := objBullet.Map[name]
		objBullet.Map[name] = &objBullet.Bullet{
			Name:             name,
			Type:             objBullet.TypeMissile,
			Damage:           100 + float64(i),
			Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 180},
			LaunchSpeedRatio: 0.99,
			AccelerationTime: 0.01,
		}
		t.Cleanup(func() {
			if hadBullet {
				objBullet.Map[name] = oldBullet
			} else {
				delete(objBullet.Map, name)
			}
		})
	}

	oldLauncher, hadLauncher := PlaneMissileLauncherMap[launcherName]
	PlaneMissileLauncherMap[launcherName] = &MissileLauncher{
		Name: launcherName, ShotInterval: 1, ReloadTime: 0, AntiAircraft: true,
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		RightFiringArc: FiringArc{Start: 0, End: 180},
		Loadout: []MissileAmmo{
			{BulletName: bulletNames[0], Count: 1, Range: ammoRanges[0], BulletSpeed: 0.2, AntiAircraft: true},
			{BulletName: bulletNames[1], Count: 1, Range: ammoRanges[1], BulletSpeed: 0.2, AntiAircraft: true},
			{BulletName: bulletNames[2], Count: 1, Range: ammoRanges[2], BulletSpeed: 0.2, AntiAircraft: true},
		},
	}
	t.Cleanup(func() {
		if hadLauncher {
			PlaneMissileLauncherMap[launcherName] = oldLauncher
		} else {
			delete(PlaneMissileLauncherMap, launcherName)
		}
	})

	launcher := NewPlaneMissileLauncher(
		launcherName, WeaponMountPos{},
		FiringArc{Start: 180, End: 360}, FiringArc{Start: 0, End: 180},
	)
	plane := &Plane{
		Uid: "air-mixed-aa-shooter", Type: PlaneTypeFighter, CurHP: 100,
		CurPos: objPos.NewR(10, 80), CurRotation: 0,
		BelongPlayer: faction.HumanAlpha, Length: 10, Width: 10,
		Weapon: PlaneWeapon{Missiles: []*MissileLauncher{launcher}},
	}
	target := &Plane{
		Uid: "air-mixed-aa-target", Type: PlaneTypeFighter, CurHP: 100, TotalHP: 100,
		CurPos: objPos.NewR(10, 77), BelongPlayer: faction.ComputerAlpha,
	}

	SetSimTick(100)
	shot := plane.Fire(target)
	if len(shot) != 1 || shot[0].Name != bulletNames[0] {
		t.Fatalf("first shot = %v, want %s", bulletNamesOf(shot), bulletNames[0])
	}
	SetSimTick(159)
	if shot := plane.Fire(target); len(shot) != 0 {
		t.Fatalf("shot before interval elapsed = %v, want none", bulletNamesOf(shot))
	}
	SetSimTick(160)
	shot = plane.Fire(target)
	if len(shot) != 1 || shot[0].Name != bulletNames[1] {
		t.Fatalf("second shot = %v, want %s", bulletNamesOf(shot), bulletNames[1])
	}
	SetSimTick(220)
	shot = plane.Fire(target)
	if len(shot) != 1 || shot[0].Name != bulletNames[2] {
		t.Fatalf("third shot = %v, want %s", bulletNamesOf(shot), bulletNames[2])
	}
	if launcher.LoadedTotal != 0 || launcher.AmmoLeft() != 0 {
		t.Fatalf("remaining missile count = %d, want 0", launcher.AmmoLeft())
	}
	SetSimTick(280)
	if shot := plane.Fire(target); len(shot) != 0 {
		t.Fatalf("shot after magazine exhausted = %v, want none", bulletNamesOf(shot))
	}
	if launcher.Reloaded() {
		t.Fatal("air launcher must not reload after mixed loadout is exhausted")
	}
}

func bulletNamesOf(bullets []*objBullet.Bullet) []string {
	names := make([]string, 0, len(bullets))
	for _, bullet := range bullets {
		names = append(names, bullet.Name)
	}
	return names
}

// TestPlaneMissileInheritsAircraftVelocity 验证空射导弹只继承载机初速并回到自身巡航速度。
// 场景：导弹自身 cruise=0.075、离架 50%，载机朝北 0.2 格/拍；再用朝东 0.1 格/拍的载机向正北发射，
// 检查速度矢量不是只把标量加到导弹朝向上。
// 预期：同向时初速 0.2375、巡航上限仍 0.075，航向 0°；侧向时初速 √(0.1²+0.0375²)、巡航上限仍 0.075，
// 航向约 69.44°（从正北偏向正东）；两种初速都在 1 秒（60 拍）内减速回 0.075。
// 舰射导弹不继承舰速，初速保持 0.0375、上限 0.075。失败意味着载机速度被永久加进巡航上限或初速未回落。
// 覆盖：Bullet.InheritLaunchVelocity 的同向/侧向/舰射分支、带符号 accel 与 Forward 减速回巡航。
func TestPlaneMissileInheritsAircraftVelocity(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-inherit-velocity-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           100,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 120},
		LaunchSpeedRatio: 0.5,
		AccelerationTime: 1,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	newLauncher := func() *MissileLauncher {
		return &MissileLauncher{
			Name: "test-inherit-velocity-launcher", BulletName: bulletName, BulletCount: 1,
			ShotInterval: 0, Range: 45, BulletSpeed: 0.075, AntiShip: true,
			LeftFiringArc: FiringArc{Start: 180, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 180},
		}
	}
	target := &BattleShip{
		Uid: "inherit-target", Type: ShipTypeCruiser, CurHP: 1000, TotalHP: 1000,
		CurPos: objPos.NewR(10, 50), BelongPlayer: faction.ComputerAlpha,
	}
	newPlane := func(rotation, speed float64) *Plane {
		return &Plane{
			Uid: "inherit-plane", Type: PlaneTypeAttacker, CurHP: 100,
			CurPos: objPos.NewR(10, 80), CurRotation: rotation, CurSpeed: speed,
			BelongPlayer: faction.HumanAlpha, Range: 550, RemainRange: 550,
			Weapon: PlaneWeapon{Missiles: []*MissileLauncher{newLauncher()}},
		}
	}

	SetSimTick(100)
	shots := newPlane(0, 0.2).Fire(target)
	if len(shots) != 1 {
		t.Fatalf("aligned launch bullets = %d, want 1", len(shots))
	}
	bt := shots[0]
	if math.Abs(bt.Speed-0.2375) > 1e-9 || math.Abs(bt.MaxSpeed-0.075) > 1e-9 {
		t.Fatalf("aligned missile speed/max = %.6f/%.6f, want 0.2375/0.075", bt.Speed, bt.MaxSpeed)
	}
	if math.Abs(bt.Rotation) > 1e-9 {
		t.Fatalf("aligned missile rotation = %.6f, want 0", bt.Rotation)
	}
	for range 60 {
		bt.Forward()
	}
	if math.Abs(bt.Speed-0.075) > 1e-9 {
		t.Fatalf("aligned missile speed after 1s = %.6f, want own cruise 0.075", bt.Speed)
	}

	SetSimTick(100)
	shots = newPlane(90, 0.1).Fire(target)
	if len(shots) != 1 {
		t.Fatalf("cross launch bullets = %d, want 1", len(shots))
	}
	bt = shots[0]
	wantSpeed := math.Hypot(0.1, 0.0375)
	wantRotation := math.Atan2(0.1, 0.0375) * 180 / math.Pi
	if math.Abs(bt.Speed-wantSpeed) > 1e-9 || math.Abs(bt.MaxSpeed-0.075) > 1e-9 {
		t.Fatalf(
			"cross missile speed/max = %.6f/%.6f, want %.6f/0.075",
			bt.Speed, bt.MaxSpeed, wantSpeed,
		)
	}
	if math.Abs(bt.Rotation-wantRotation) > 1e-9 {
		t.Fatalf("cross missile rotation = %.6f, want %.6f", bt.Rotation, wantRotation)
	}
	for range 60 {
		bt.Forward()
	}
	if math.Abs(bt.Speed-0.075) > 1e-9 {
		t.Fatalf("cross missile speed after 1s = %.6f, want own cruise 0.075", bt.Speed)
	}

	ship := &BattleShip{
		Uid: "inherit-ship", Type: ShipTypeCruiser, CurHP: 1000, TotalHP: 1000,
		CurPos: objPos.NewR(10, 80), CurRotation: 90, CurSpeed: 0.1,
		BelongPlayer: faction.HumanAlpha,
	}
	shots = newLauncher().Fire(ship, target)
	if len(shots) != 1 {
		t.Fatalf("ship launch bullets = %d, want 1", len(shots))
	}
	if math.Abs(shots[0].Speed-0.0375) > 1e-9 || math.Abs(shots[0].MaxSpeed-0.075) > 1e-9 {
		t.Fatalf(
			"ship missile speed/max = %.6f/%.6f, want own 0.0375/0.075",
			shots[0].Speed, shots[0].MaxSpeed,
		)
	}
}
