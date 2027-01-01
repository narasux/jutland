package unit

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestMissileLauncherFireRecordsPlaneTarget 验证防空导弹发射时记录飞机目标与追踪点，
// 且一次装填只发射一枚。
// 场景：导弹发射装置射程 18、弹速 0.2、装填 20s，目标是正北 6 格外沿 180° 航向迎面飞来的飞机；
// 弹药模板带 pursuit 制导。
// 预期：首发生成 1 枚弹，TargetObjType=plane、TargetPlaneUid=飞机 Uid、GuidePos=飞机当前位置、
// Life=int(18/0.2×1.5)+5=140；未装填完前再次 Fire 返回 0 枚。
// 覆盖：MissileLauncher.Fire 的目标类型分支、制导字段写入、寿命折算与 Reloaded 门槛。
func TestMissileLauncherFireRecordsPlaneTarget(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-aa-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           120,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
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

	shooter := &BattleShip{
		Uid:          "shooter",
		CurHP:        100,
		Length:       128,
		Width:        12.8,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha,
	}
	target := &Plane{
		Uid:          "target-plane",
		CurHP:        40,
		TotalHP:      40,
		Length:       10,
		Width:        10,
		CurPos:       objPos.NewR(10, 4),
		CurRotation:  180,
		CurSpeed:     0.06,
		BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &MissileLauncher{
		Name:           "test-launcher",
		BulletName:     bulletName,
		ReloadTime:     20,
		Range:          18,
		BulletSpeed:    0.2,
		AntiAircraft:   true,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		SpareAmmo:      1,
	}

	bullets := launcher.Fire(shooter, target)
	if len(bullets) != 1 {
		t.Fatalf("fired %d bullets, want 1", len(bullets))
	}
	bt := bullets[0]
	if bt.TargetObjType != object.TypePlane || bt.TargetPlaneUid != target.Uid {
		t.Fatalf("target plane uid = %q, want %q", bt.TargetPlaneUid, target.Uid)
	}
	if bt.GuidePos != target.CurPos {
		t.Fatalf("guide pos = %v, want %v", bt.GuidePos, target.CurPos)
	}
	if wantLife := int(18/0.2*homingLifeRatio) + 5; bt.Life != wantLife {
		t.Fatalf("life = %d, want %d", bt.Life, wantLife)
	}
	if bt.WeaponName != launcher.Name {
		t.Fatalf("weapon name = %q, want %q", bt.WeaponName, launcher.Name)
	}
	if again := launcher.Fire(shooter, target); len(again) != 0 {
		t.Fatalf("reloaded too early: fired %d bullets, want 0", len(again))
	}
}

// TestMissileLauncherRejectsShipTargetWhenAntiAircraftOnly 验证只防空不反舰的发射装置
// 不会朝舰船开火。
// 场景：同一座 AntiAircraft=true、AntiShip=false 的发射装置，目标换成射程内的驱逐舰。
// 预期：Fire 返回 0 枚，且不消耗装填（随后对飞机仍可立即发射）。
// 覆盖：MissileLauncher.IsAvailableAntiType 的舰船分支。
func TestMissileLauncherRejectsShipTargetWhenAntiAircraftOnly(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-aa-only-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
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

	shooter := &BattleShip{Uid: "shooter", CurPos: objPos.NewR(10, 10), Length: 128}
	enemyShip := &BattleShip{Uid: "enemy", CurPos: objPos.NewR(10, 16), BelongPlayer: faction.ComputerAlpha}
	launcher := &MissileLauncher{
		BulletName:     bulletName,
		ReloadTime:     20,
		Range:          18,
		BulletSpeed:    0.2,
		AntiAircraft:   true,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		SpareAmmo:      1,
	}

	if got := launcher.Fire(shooter, enemyShip); len(got) != 0 {
		t.Fatalf("anti-air-only launcher fired at a ship: %d bullets", len(got))
	}
	if !launcher.Reloaded() {
		t.Fatalf("rejected shot consumed reload")
	}
}

// TestMissileLauncherClampsLaunchBearingToArc 验证目标在射界外时，发射架把初始朝向夹到最近射界边缘，
// 导弹仍会出管并锁定目标，而不是直接拒射。
// 场景：舰朝北、飞机在正北 6 格；发射架只有左射界 [90,180]（东到南），正北完全在射界外。
// 预期：Fire 仍返回 1 枚弹，弹初始 Rotation 夹到 90°，TargetPlaneUid 仍指向该飞机；
// 失败意味着目标在射界外仍然被直接拒射，或导弹朝目标而不是射界边缘出管。
// 覆盖：nearestArcAngle 的最近边缘选择、Fire 的夹紧发射分支与 90% 射程门限。
func TestMissileLauncherClampsLaunchBearingToArc(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-clamp-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           120,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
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

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &Plane{
		Uid: "target-plane", CurHP: 40, TotalHP: 40, Length: 10, Width: 10,
		CurPos: objPos.NewR(10, 4), BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &MissileLauncher{
		Name: "test-clamp-launcher", BulletName: bulletName,
		ReloadTime: 20, Range: 18, BulletSpeed: 0.2, AntiAircraft: true,
		RightFiringArc: FiringArc{Start: 0, End: 0},
		LeftFiringArc:  FiringArc{Start: 90, End: 180},
		SpareAmmo:      1,
	}

	bullets := launcher.Fire(shooter, target)
	if len(bullets) != 1 {
		t.Fatalf("fired %d bullets, want 1", len(bullets))
	}
	if math.Abs(bullets[0].Rotation-90) > 1e-9 {
		t.Fatalf("launch rotation = %v, want 90 (nearest arc edge)", bullets[0].Rotation)
	}
	if bullets[0].TargetPlaneUid != target.Uid {
		t.Fatalf("target plane uid = %q, want %q", bullets[0].TargetPlaneUid, target.Uid)
	}
}

// TestMissileLauncherWaitsForNinetyPercentRange 验证防空导弹保持 90% 标称射程门槛。
// 场景：射程 18 格；飞机先从正北 17 格（94%）靠近到 10 格（56%），发射架全向。
// 预期：17 格时 Fire 返回 0；10 格时返回 1 枚；失败意味着防空导弹误用了 95% 门槛或仍在最大射程边缘打光燃料。
// 覆盖：Fire 对空中目标使用 0.9 门槛的判别点、距离边界与全向射界；反舰/反潜 0.95 由 TestMissileLaunchRangeThresholdsByTargetType 覆盖。
func TestMissileLauncherWaitsForNinetyPercentRange(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-envelope-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           120,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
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

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &Plane{
		Uid: "target-plane", CurHP: 40, TotalHP: 40, Length: 10, Width: 10,
		CurPos: objPos.NewR(10, -7), BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &MissileLauncher{
		Name: "test-envelope-launcher", BulletName: bulletName,
		ReloadTime: 20, Range: 18, BulletSpeed: 0.2, AntiAircraft: true,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		SpareAmmo:      1,
	}

	if bullets := launcher.Fire(shooter, target); len(bullets) != 0 {
		t.Fatalf("fired %d bullets at 94%% range, want 0", len(bullets))
	}
	target.CurPos = objPos.NewR(10, 0)
	if bullets := launcher.Fire(shooter, target); len(bullets) != 1 {
		t.Fatalf("fired %d bullets at 56%% range, want 1", len(bullets))
	}
}

// TestMissileLaunchRangeThresholdsByTargetType 验证同一混装发射架按目标类别使用 95%/90% 发射门槛。
// 场景：混装防空、反舰、反潜弹各 3 发且射程都是 20 格；分别对飞机 18.1/17.9 格、军舰 18.9/19.1 格、下潜潜艇 18.9/19.1 格开火。
// 预期：防空在 18.1 格拒绝、17.9 格发射；反舰与反潜位于旧 90% 门槛外但仍在 95% 内的 18.9 格发射，19.1 格拒绝；失败意味着防空被放宽到 95% 或对舰/反潜仍停在 90%。
// 覆盖：Loadout 混装下 Fire 按目标类别选弹与取门槛、各弹种余弹未因拒射减少；修复前发射架只有一个 0.9 比例，反舰/反潜在 18.9 格会被错误压火。
func TestMissileLaunchRangeThresholdsByTargetType(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})
	registerLoadoutBullet(t, "test-ratio-aa", false)
	registerLoadoutBullet(t, "test-ratio-as", false)
	registerLoadoutBullet(t, "test-ratio-asw", true)

	launcher := &MissileLauncher{
		Name: "test-ratio-launcher",
		Loadout: []MissileAmmo{
			{
				BulletName: "test-ratio-aa", Count: 3, Range: 20, BulletSpeed: 0.3,
				AntiAircraft: true, Loaded: 3,
			},
			{
				BulletName: "test-ratio-as", Count: 3, Range: 20, BulletSpeed: 0.3,
				AntiShip: true, Loaded: 3,
			},
			{
				BulletName: "test-ratio-asw", Count: 3, Range: 20, BulletSpeed: 0.3,
				AntiSubmarine: true, Loaded: 3,
			},
		},
		LoadedTotal: 9, ReloadTime: 0,
		AntiAircraft: true, AntiShip: true, AntiSubmarine: true, Range: 20,
		LeftFiringArc: FiringArc{Start: 0, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 360},
	}
	shooter := &BattleShip{
		Uid: "threshold-shooter", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	plane := &Plane{
		Uid: "threshold-plane", CurHP: 100, BelongPlayer: faction.ComputerAlpha,
	}
	enemy := &BattleShip{
		Uid: "threshold-ship", Type: ShipTypeDestroyer, CurHP: 100,
		BelongPlayer: faction.ComputerAlpha,
	}
	sub := &BattleShip{
		Uid: "threshold-sub", Type: ShipTypeSubmarine, CurHP: 100,
		BelongPlayer: faction.ComputerAlpha,
	}
	sub.Submarine.DiveState = DiveStateSubmerged

	SetSimTick(100)
	plane.CurPos = objPos.NewR(28.1, 10)
	require.Empty(t, launcher.Fire(shooter, plane), "防空目标超过 90% 射程应拒绝发射")
	SetSimTick(101)
	plane.CurPos = objPos.NewR(27.9, 10)
	bullets := launcher.Fire(shooter, plane)
	require.Len(t, bullets, 1, "防空目标进入 90% 射程应正常发射")
	require.Equal(t, "test-ratio-aa", bullets[0].Name)

	SetSimTick(102)
	enemy.CurPos = objPos.NewR(28.9, 10)
	bullets = launcher.Fire(shooter, enemy)
	require.Len(t, bullets, 1, "反舰导弹在旧的 90% 门槛外、95% 门槛内仍应发射")
	require.Equal(t, "test-ratio-as", bullets[0].Name)
	SetSimTick(103)
	enemy.CurPos = objPos.NewR(29.1, 10)
	require.Empty(t, launcher.Fire(shooter, enemy), "反舰目标超过 95% 射程应拒绝发射")

	SetSimTick(104)
	sub.CurPos = objPos.NewR(28.9, 10)
	bullets = launcher.Fire(shooter, sub)
	require.Len(t, bullets, 1, "反潜导弹在旧的 90% 门槛外、95% 门槛内仍应发射")
	require.Equal(t, "test-ratio-asw", bullets[0].Name)
	SetSimTick(105)
	sub.CurPos = objPos.NewR(29.1, 10)
	require.Empty(t, launcher.Fire(shooter, sub), "反潜目标超过 95% 射程应拒绝发射")

	require.EqualValues(t, 2, launcher.Loadout[0].Loaded)
	require.EqualValues(t, 2, launcher.Loadout[1].Loaded)
	require.EqualValues(t, 2, launcher.Loadout[2].Loaded)
}

// TestMissileLauncherMagazineFiresAllBeforeReload 验证多联装导弹发射架会先打空整个弹仓，
// 再进入 reloadTime 装填，而不是每发都重新装填。
// 场景：弹仓容量 8（ASROC）和 2（RAT 双联装），同一拍/同一次装填内连续发射；
// 旧行为每发后 ReloadStartTick 立即置位，第二发要等 20~30 秒。
// 预期：容量 8 时连续 8 次 Fire 都返回 1 枚；第 8 发后 Reloaded=false、
// ShotCountBeforeReload 归零且 ReloadStartTick 指向第 8 发；装填时间走完前仍 false，
// 走完后 true；容量 2 时第 2 发后才进入装填。
// 覆盖：表驱动 8/2 两种容量、Fire 的 ShotCount 增量与满仓重置、Reloaded 的
// 装填门槛和弹仓剩余弹判定。
func TestMissileLauncherMagazineFiresAllBeforeReload(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	const bulletName = "test-magazine-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           120,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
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

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &Plane{
		Uid: "target-plane", CurHP: 40, TotalHP: 40, Length: 10, Width: 10,
		CurPos: objPos.NewR(10, 4), BelongPlayer: faction.ComputerAlpha,
	}

	for _, capacity := range []int{8, 2} {
		SetSimTick(100)
		launcher := &MissileLauncher{
			Name: "test-magazine", BulletName: bulletName,
			BulletCount: capacity, ShotInterval: 0, ReloadTime: 30,
			Range: 18, BulletSpeed: 0.2, AntiAircraft: true,
			RightFiringArc: FiringArc{Start: 0, End: 180},
			LeftFiringArc:  FiringArc{Start: 180, End: 360},
			SpareAmmo:      capacity,
		}
		for i := 0; i < capacity; i++ {
			if got := launcher.Fire(shooter, target); len(got) != 1 {
				t.Fatalf("capacity %d shot %d fired %d, want 1", capacity, i+1, len(got))
			}
			if i < capacity-1 && !launcher.Reloaded() {
				t.Fatalf("capacity %d reloaded before magazine empty at shot %d", capacity, i+1)
			}
		}
		if launcher.Reloaded() {
			t.Fatalf("capacity %d still ready after empty magazine", capacity)
		}
		if launcher.ShotCountBeforeReload != 0 {
			t.Fatalf(
				"capacity %d shot count = %d, want 0 after reload start",
				capacity,
				launcher.ShotCountBeforeReload,
			)
		}
		if launcher.ReloadStartTick != 100 {
			t.Fatalf("capacity %d reload start = %d, want 100", capacity, launcher.ReloadStartTick)
		}
		SetSimTick(100 + ReloadTicks(30) - 1)
		if launcher.Reloaded() {
			t.Fatalf("capacity %d reloaded one tick early", capacity)
		}
		SetSimTick(100 + ReloadTicks(30))
		if !launcher.Reloaded() {
			t.Fatalf("capacity %d not reloaded after full reload time", capacity)
		}
	}
}

// TestMissileLauncherFiniteAmmoStopsAfterLastBatch 验证导弹发射架的有限备弹：
// 每轮从弹库补满一整架，弹库耗尽后不再装填。
// 场景：双联装发射架总备弹 6 发（初始 2 发 + 弹库 4 发），打空三轮后弹库归零；
// 旧实现每次打空都按 2 发无限装填，导弹巡洋舰的弹库永远不会见底。
// 预期：三轮各发射 2 发，AmmoLeft 依次为 6→4→2→0；最后一发后 Reloaded=false，
// 再 Fire 返回 0 发，ReloadStatus 报 Ammo=0、Empty=true。
// 覆盖：Fixed SimTick 驱动 Fire 的整架补弹、AmmoLeft、Reloaded 与 ReloadStatus 的
// 有限备弹聚合。
func TestMissileLauncherFiniteAmmoStopsAfterLastBatch(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	const bulletName = "test-finite-ammo-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           120,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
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

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid: "target", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 4), BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &MissileLauncher{
		Name: "test-finite", BulletName: bulletName,
		BulletCount: 2, ShotInterval: 0, ReloadTime: 5,
		Range: 18, BulletSpeed: 0.2, AntiShip: true,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		SpareAmmo:      4,
	}

	SetSimTick(100)
	if got := launcher.AmmoLeft(); got != 6 {
		t.Fatalf("initial ammo = %d, want 6", got)
	}
	for cycle := 0; cycle < 3; cycle++ {
		for shot := 0; shot < 2; shot++ {
			if got := launcher.Fire(shooter, target); len(got) != 1 {
				t.Fatalf("cycle %d shot %d fired %d, want 1", cycle, shot+1, len(got))
			}
		}
		if cycle < 2 {
			if launcher.Reloaded() {
				t.Fatalf("cycle %d ready before the reload finished", cycle)
			}
			if got := launcher.AmmoLeft(); got != 6-(cycle+1)*2 {
				t.Fatalf("cycle %d ammo = %d, want %d", cycle, got, 6-(cycle+1)*2)
			}
			SetSimTick(100 + int64(cycle+1)*ReloadTicks(5))
			if !launcher.Reloaded() {
				t.Fatalf("cycle %d did not reload the next batch", cycle)
			}
		}
	}
	if launcher.Reloaded() {
		t.Fatal("launcher ready after the last batch with an empty magazine")
	}
	if got := launcher.AmmoLeft(); got != 0 {
		t.Fatalf("ammo after last batch = %d, want 0", got)
	}
	if got := launcher.Fire(shooter, target); len(got) != 0 {
		t.Fatalf("launcher fired %d rounds with empty magazine", len(got))
	}

	status := (&ShipWeapon{Missiles: []*MissileLauncher{launcher}}).ReloadStatus(
		WeaponTypeMissile, SimTick(),
	)
	if status.Ammo != 0 || !status.Empty || status.Ready != 0 {
		t.Fatalf("empty status = %+v, want ammo=0 empty=true ready=0", status)
	}
}

// TestMissileLauncherJettisonsBoosterAtCruiseSpeed 验证分体导弹的助推段恰好在到速那一拍抛离。
// 场景：弹药模板 launchSpeedRatio=0.5、accelerationTime=0.5、sections=[0.5,0.5]；
// 发射架巡航速度 0.25 格/拍，向 6 格外的飞机发射，导弹沿直线飞行。
// 预期：JettisonDistances 等于 BoostDistance≈5.625 格（平均速度 0.1875 × 30 拍）；
// 分离前一拍 Speed < MaxSpeed 且尚未抛离，分离那一拍 Speed 正好升到 0.25 并 BoosterJettisoned；
// 失败意味着 JettisonDistances 没有取 BoostDistance，或者到速与分离错开，看不到“到速瞬间掉一级”。
// 覆盖：MissileLauncher.Fire 的 BoostDistance 分支、Forward 加速与 BoosterJettisoned 距离门槛的同拍判定。
func TestMissileLauncherJettisonsBoosterAtCruiseSpeed(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test-ramp-booster-missile"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Damage:           120,
		Guidance:         &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 240},
		Sections:         []float64{0.5, 0.5},
		LaunchSpeedRatio: 0.5,
		AccelerationTime: 0.5,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	shooter := &BattleShip{
		Uid:          "shooter",
		CurHP:        100,
		Length:       128,
		Width:        12.8,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha,
	}
	target := &Plane{
		Uid:          "target-plane",
		CurHP:        40,
		TotalHP:      40,
		Length:       10,
		Width:        10,
		CurPos:       objPos.NewR(10, 4),
		CurRotation:  180,
		CurSpeed:     0.06,
		BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &MissileLauncher{
		Name:           "test-launcher",
		BulletName:     bulletName,
		ReloadTime:     20,
		Range:          18,
		BulletSpeed:    0.25,
		AntiAircraft:   true,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		SpareAmmo:      1,
	}

	bullets := launcher.Fire(shooter, target)
	if len(bullets) != 1 {
		t.Fatalf("fired %d bullets, want 1", len(bullets))
	}
	bt := bullets[0]
	if want := bt.BoostDistance(); math.Abs(bt.JettisonDistances[0]-want) > 1e-9 {
		t.Fatalf("jettison distance = %v, want BoostDistance %v", bt.JettisonDistances[0], want)
	}
	if math.Abs(bt.JettisonDistances[0]-5.625) > 1e-9 {
		t.Fatalf("jettison distance = %v, want 5.625", bt.JettisonDistances[0])
	}

	ticks := 0
	for ; ticks < 200; ticks++ {
		if bt.BoosterJettisoned() {
			break
		}
		bt.Forward()
		if bt.BoosterJettisoned() {
			if math.Abs(bt.Speed-bt.MaxSpeed) > 1e-9 {
				t.Fatalf("separated at speed %v, want cruise %v", bt.Speed, bt.MaxSpeed)
			}
			continue
		}
		if bt.Speed >= bt.MaxSpeed {
			t.Fatalf("reached cruise speed before booster separation at tick %d", ticks)
		}
	}
	if !bt.BoosterJettisoned() {
		t.Fatal("booster never separated")
	}
	if ticks != 30 {
		t.Fatalf("separation took %d ticks, want 30", ticks)
	}
}

// TestStrategicAntiShipFiresWithoutAllocatedTarget 验证普通反舰目标名额耗尽时，
// 核/战略反舰发射架仍会回头打主目标，而不是整场闲置。
// 场景：一艘舰只有一座核反舰发射架，FireTargets 只给 Primary、不给 AntiShipTargets，
// 模拟 LRASM 等在飞导弹已把同一敌舰的两发目标名额占满。
// 预期：FireAt 仍返回 1 枚核导弹；失败意味着三叉戟这类战略反舰弹会被普通反舰弹饿死。
// 覆盖：IsStrategicAntiShip 的 Nuclear 判定与 AntiShip 目标回退到 Primary 的分支。
func TestStrategicAntiShipFiresWithoutAllocatedTarget(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const bulletName = "test/strategic-anti-ship"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type:             objBullet.TypeMissile,
		Nuclear:          true,
		LaunchSpeedRatio: 0.5,
		AccelerationTime: 0.5,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid: "target", CurHP: 1000, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 2), BelongPlayer: faction.ComputerAlpha,
	}
	shooter.Weapon.Missiles = []*MissileLauncher{{
		Name: "test-strategic", BulletName: bulletName,
		BulletCount: 16, ShotInterval: 0, ReloadTime: 0,
		Range: 100, BulletSpeed: 0.25, AntiShip: true,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		SpareAmmo:      16,
	}}

	bullets := shooter.FireAt(FireTargets{Primary: target})
	require.Len(t, bullets, 1)
}
