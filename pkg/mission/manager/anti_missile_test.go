package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// newAntiMissileTestBullet 造一枚在飞、正按直线飞向目标的测试反舰导弹。
func newAntiMissileTestBullet(
	name string, pos objPos.MapPos, targetUID string, speed float64,
) *objBullet.Bullet {
	bt := objBullet.New(
		name, pos, objPos.NewR(10, 10),
		"enemy-shooter", object.TypeShip, faction.ComputerAlpha,
		object.TypeShip, speed, 500, 0,
	)
	bt.TargetUID = targetUID
	bt.TargetShipUid = targetUID
	bt.GuidePos = objPos.NewR(10, 10)
	bt.Guidance = nil
	return bt
}

// TestBuildAntiMissileTargetsSortsThreatByImpactTime 验证反导择敌会保护友舰并按预计命中时间排序。
// 场景：本舰与友舰均无迷雾遮蔽；mSlow 从 (10,20) 飞向本舰（每秒 0.1 格，预计 100 秒），mFast 从 (20,12) 飞向友舰（每秒 0.2 格，预计 40 秒），另有一枚飞向敌舰的导弹不应被拦。
// 预期：目标列表长度为 2，第一枚是威胁友舰的 mFast，第二枚是 mSlow；失败意味着只护本舰、按距离而非命中时间排序或误拦非威胁导弹。
// 覆盖：rebuildAntiMissileCandidates、missileThreatPos 的友舰保护、buildAntiMissileTargets 的时间排序与非威胁过滤。
func TestBuildAntiMissileTargetsSortsThreatByImpactTime(t *testing.T) {
	self := &objUnit.BattleShip{
		Uid: "self", CurHP: 1000, CurPos: objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha, SightRange: 30,
	}
	ally := &objUnit.BattleShip{
		Uid: "ally", CurHP: 1000, CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.HumanAlpha, SightRange: 30,
	}
	enemy := &objUnit.BattleShip{
		Uid: "enemy", CurHP: 1000, CurPos: objPos.NewR(30, 30),
		BelongPlayer: faction.ComputerAlpha,
	}
	mSlow := newAntiMissileTestBullet("CN/MSL/2025/YJ-20", objPos.NewR(10, 20), self.Uid, 0.1)
	mFast := newAntiMissileTestBullet("CN/MSL/2004/YJ-83", objPos.NewR(20, 12), ally.Uid, 0.2)
	notThreat := newAntiMissileTestBullet("CN/MSL/2004/YJ-83", objPos.NewR(25, 12), enemy.Uid, 0.2)

	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{self.Uid: self, ally.Uid: ally, enemy.Uid: enemy},
			ForwardingBullets: []*objBullet.Bullet{mSlow, mFast, notThreat},
		},
	}}
	m.rebuildAntiMissileCandidates()

	targets := m.buildAntiMissileTargets(self.CurPos, faction.HumanAlpha, 30)
	if len(targets) != 2 {
		t.Fatalf("anti-missile targets = %d, want 2 (self + friendly, ignoring enemy-targeted)", len(targets))
	}
	if got := targets[0].(*objUnit.MissileTarget).Bullet; got != mFast {
		t.Fatalf("first target = %s, want faster threat to friendly mFast", got.Name)
	}
	if got := targets[1].(*objUnit.MissileTarget).Bullet; got != mSlow {
		t.Fatalf("second target = %s, want mSlow", got.Name)
	}
}

// TestShipFireAtSplitsAntiMissileTargetsAcrossMounts 验证单目标全炮集火、多目标逐炮分摊。
// 场景：测试舰两座高射速防空炮都能覆盖全向；先给一枚来袭导弹，再给两枚来袭导弹各跑一次 FireAt。
// 预期：单目标时两座炮的两发炮弹 TargetMissile 都指向同一枚导弹；双目标时两发分别指向两枚不同导弹。
// 覆盖：BattleShip.FireAt 的反导优先入口、fireAntiMissile 的游标轮转与 fireGunAtMissile 的重试。
func TestShipFireAtSplitsAntiMissileTargetsAcrossMounts(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	newGun := func() *objUnit.Gun {
		return &objUnit.Gun{
			Name: "test-aa-gun", BulletName: "CN/GB/30/2010", BulletCount: 1,
			Range: 50, BulletSpeed: 0.2, AntiAircraft: true,
			LeftFiringArc:  objUnit.FiringArc{Start: 0, End: 360},
			RightFiringArc: objUnit.FiringArc{Start: 0, End: 360},
		}
	}
	newShip := func() *objUnit.BattleShip {
		return &objUnit.BattleShip{
			Uid: "aa-ship", CurHP: 1000, CurPos: objPos.NewR(10, 10),
			BelongPlayer: faction.HumanAlpha,
			Weapon: objUnit.ShipWeapon{
				AntiAircraftGuns: []*objUnit.Gun{newGun(), newGun()},
			},
		}
	}
	m1 := newAntiMissileTestBullet("CN/MSL/2004/YJ-83", objPos.NewR(10, 15), "aa-ship", 0.1)
	m2 := newAntiMissileTestBullet("CN/MSL/2004/YJ-83", objPos.NewR(15, 10), "aa-ship", 0.1)
	wrap := func(bt *objBullet.Bullet) objUnit.Hurtable {
		return &objUnit.MissileTarget{Bullet: bt}
	}

	focusShip := newShip()
	focus := focusShip.FireAt(objUnit.FireTargets{AntiMissiles: []objUnit.Hurtable{wrap(m1)}})
	if len(focus) != 2 {
		t.Fatalf("single target fired %d shells, want 2 from both mounts", len(focus))
	}
	for i, bt := range focus {
		if bt.TargetMissile != m1 {
			t.Fatalf("single-target shell %d targets %v, want m1", i, bt.TargetMissile)
		}
	}

	splitShip := newShip()
	split := splitShip.FireAt(objUnit.FireTargets{AntiMissiles: []objUnit.Hurtable{wrap(m1), wrap(m2)}})
	if len(split) != 2 {
		t.Fatalf("two targets fired %d shells, want 2", len(split))
	}
	if split[0].TargetMissile == split[1].TargetMissile {
		t.Fatalf("both mounts targeted the same missile %s, want split", split[0].TargetMissile.Name)
	}
}

// TestResolveMissileInterceptionsKillsTargetAndLogs 验证防空导弹命中即毁、目标退出飞行并写战报。
// 场景：HP 40 的来袭导弹在 (10,10) 朝北，海红旗-10 拦截弹在其 0.1 格内、命中率 100%、正处于同一拍结算前。
// 预期：导弹 CurHP=0、HitObjType=TypeMissile，拦截弹 HitObjType=TypeMissile；战报一条 MissileShotDown、TargetIsMissile=true、ActorName
// 为发射舰名；特效包含击落空中爆炸。
// 覆盖：resolveMissileInterceptions 的近炸分支、TakeInterceptDamage 的一发击毁、hurtMissile 的战报与战果特效。
func TestResolveMissileInterceptionsKillsTargetAndLogs(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	target := newAntiMissileTestBullet("CN/MSL/2004/YJ-83", objPos.NewR(10, 10), "ship-1", 0.075)
	interceptor := &objBullet.Bullet{
		Name: "CN/MSL/2013/HQ-10", Type: objBullet.TypeMissile,
		Damage: 130, AntiAirHitChance: 1,
		TargetObjType: object.TypeMissile, TargetMissile: target,
		Shooter: "ship-1", ShooterName: "055", ShooterType: "destroyer",
		WeaponName: "CN/HQ-10/24", BelongPlayer: faction.HumanAlpha,
		CurPos: objPos.NewR(10, 10.1), Rotation: 180, Speed: 0.2, Life: 100,
		ProximityRadius: 0.3, BlastRadius: 0.35,
	}
	m := &MissionManager{headless: true, state: &state.MissionState{
		Arena: state.MissionArenaState{
			ForwardingBullets: []*objBullet.Bullet{interceptor, target},
		},
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}}},
	}}
	m.state.UI.GameOpts.DisplayHitEffects = true

	m.resolveMissileInterceptions()

	if target.CurHP != 0 || target.HitObjType != object.TypeMissile {
		t.Fatalf("target HP=%v hit=%v, want destroyed as missile", target.CurHP, target.HitObjType)
	}
	if interceptor.HitObjType != object.TypeMissile {
		t.Fatalf("interceptor hit type = %v, want TypeMissile", interceptor.HitObjType)
	}
	if len(m.state.Stats.BattleLog) != 1 {
		t.Fatalf("battle log entries = %d, want 1", len(m.state.Stats.BattleLog))
	}
	entry := m.state.Stats.BattleLog[0]
	if entry.Action != state.BattleLogMissileShotDown || !entry.TargetIsMissile ||
		entry.ActorName != "055" || entry.TargetName != target.Name {
		t.Fatalf("battle log = %+v, want missile shot down attributed to 055", entry)
	}
	foundExplosion := false
	for _, effect := range m.state.Arena.Explosions {
		if effect.Kind == objExplosion.KindRocketAirburst {
			foundExplosion = true
		}
	}
	if !foundExplosion {
		t.Fatal("missile kill should spawn an airburst explosion")
	}
}

// TestMissileDetectionRespectsStealthFactor 验证低可探测导弹需要更近才被发现。
// 场景：即使未开启迷雾显示，己方舰在 (10,10)、视距 10 格；普通导弹与 LRASM（stealth=0.5）都在正北 8 格处。
// 预期：普通导弹被发现；同位置的 LRASM 距离超过 10×0.5=5 格因此不可发现；把 LRASM 推到 4 格后被发现。
// 覆盖：missileDetected 的无条件探测圈校验、StealthFactor 分支与 detectedWithinSight 的友舰视距缩放。
func TestMissileDetectionRespectsStealthFactor(t *testing.T) {
	ship := &objUnit.BattleShip{
		Uid: "friendly", CurHP: 1000, CurPos: objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha, SightRange: 10,
	}
	m := &MissionManager{state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships: map[string]*objUnit.BattleShip{ship.Uid: ship},
		},
	}}
	normal := &objBullet.Bullet{Name: "normal", Type: objBullet.TypeMissile, CurPos: objPos.NewR(10, 18)}
	stealth := &objBullet.Bullet{
		Name: "stealth", Type: objBullet.TypeMissile, Stealth: 0.5, CurPos: objPos.NewR(10, 18),
	}
	if !m.missileDetected(faction.HumanAlpha, normal) {
		t.Fatal("normal missile inside friendly sight range should be detected")
	}
	if m.missileDetected(faction.HumanAlpha, stealth) {
		t.Fatal("stealth missile at 8 cells should not be detected with 5-cell stealth sight")
	}
	stealth.CurPos = objPos.NewR(10, 14)
	if !m.missileDetected(faction.HumanAlpha, stealth) {
		t.Fatal("stealth missile at 4 cells should be detected")
	}
}

// TestCIWSInterceptsLightMissileBeforeImpact 验证完整链路：1130 近防炮自动开火并击落轻型反舰导弹。
// 场景：测试舰在 (10,10) 装一座真实 CN/30/70/11/PJ11（射程由非线性换算得到），一枚 HP 40 的鹰击-83 从正北 7.5 格外无制导直飞本舰，逐拍运行开火与弹药结算。
// 预期：期间产生 TargetObjType=TypeMissile 的近防炮弹；来袭导弹在本舰掉血前被击落（CurHP=0、HitObjType=TypeMissile），不再结算对舰伤害。
// 覆盖：updateShipWeaponFire 重建候选与 Boss 目标分发、BattleShip.FireAt 反导射击、updateShotBullets 的相对运动碰撞与 HP 扣减。
func TestCIWSInterceptsLightMissileBeforeImpact(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	gun := objUnit.NewGun(
		"CN/30/70/11/PJ11",
		objUnit.WeaponMountPos{},
		objUnit.FiringArc{Start: 0, End: 360},
		objUnit.FiringArc{Start: 0, End: 360},
	)
	ship := &objUnit.BattleShip{
		Uid: "ciws-ship", Name: "055", CurHP: 1000, CurPos: objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha, SightRange: 30,
		Weapon: objUnit.ShipWeapon{
			AntiAircraftGuns:   []*objUnit.Gun{gun},
			MaxToPlaneRange:    gun.Range,
			HasAntiAircraftGun: true,
		},
	}
	missile := newAntiMissileTestBullet(
		"CN/MSL/2004/YJ-83", objPos.NewR(10, 17.5), ship.Uid, 0.075,
	)
	missile.TargetPos = ship.CurPos
	m := &MissionManager{headless: true, state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{ship.Uid: ship},
			ForwardingBullets: []*objBullet.Bullet{missile},
		},
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}}},
	}}
	sawInterceptor := false
	for tick := int64(1); tick <= 300 && missile.HitObjType == object.TypeNone; tick++ {
		objUnit.SetSimTick(tick)
		m.updateShipWeaponFire()
		for _, bt := range m.state.Arena.ForwardingBullets {
			if bt != missile && bt.TargetObjType == object.TypeMissile &&
				bt.TargetMissile == missile {
				sawInterceptor = true
			}
		}
		m.updateShotBullets()
	}
	if !sawInterceptor {
		t.Fatal("CIWS never fired an interceptor shell at the incoming missile")
	}
	if missile.HitObjType != object.TypeMissile || missile.CurHP != 0 {
		t.Fatalf("missile hit=%v HP=%v, want intercepted before impact", missile.HitObjType, missile.CurHP)
	}
	if ship.CurHP != 1000 {
		t.Fatalf("ship HP = %v, want 1000; missile should be destroyed before hitting the ship", ship.CurHP)
	}
}

// TestHQ10InterceptsIncomingMissile 验证舰空导弹自动拦截来袭反舰导弹。
// 场景：测试舰在 (10,10) 装一座海红旗-10（射程 10 格、已装填一枚、测试中把命中率临时设为 100%），一枚鹰击-83 从正北 8 格外直飞本舰；逐拍运行开火、制导与结算。
// 预期：拦截弹以 TargetObjType=TypeMissile 发射并追踪，来袭导弹被击落（CurHP=0、HitObjType=TypeMissile），本舰不掉血。
// 覆盖：MissileLauncher 对 TypeMissile 的目标匹配/发射、guideBullet 的 TargetMissile 分支与 resolveMissileInterceptions 的近炸命中率结算。
func TestHQ10InterceptsIncomingMissile(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	hq10 := objBullet.Map["CN/MSL/2013/HQ-10"]
	oldChance := hq10.AntiAirHitChance
	hq10.AntiAirHitChance = 1
	t.Cleanup(func() { hq10.AntiAirHitChance = oldChance })

	launcher := &objUnit.MissileLauncher{
		Name: "CN/HQ-10/8", BulletName: "CN/MSL/2013/HQ-10",
		BulletCount: 1, ReloadTime: 0, ShotInterval: 0,
		Range: 10, BulletSpeed: 858.0 / 4000,
		AntiAircraft: true, PointDefense: true,
		LeftFiringArc:  objUnit.FiringArc{Start: 0, End: 360},
		RightFiringArc: objUnit.FiringArc{Start: 0, End: 360},
	}
	launcher.LoadedTotal = 1
	ship := &objUnit.BattleShip{
		Uid: "hq10-ship", Name: "056", CurHP: 1000, CurPos: objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha, SightRange: 30,
		Weapon: objUnit.ShipWeapon{
			Missiles:        []*objUnit.MissileLauncher{launcher},
			MaxToPlaneRange: 10,
		},
	}
	missile := newAntiMissileTestBullet(
		"CN/MSL/2004/YJ-83", objPos.NewR(10, 18), ship.Uid, 0.075,
	)
	missile.TargetPos = ship.CurPos
	m := &MissionManager{headless: true, state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{ship.Uid: ship},
			ForwardingBullets: []*objBullet.Bullet{missile},
		},
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}}},
	}}
	sawAAM := false
	for tick := int64(1); tick <= 400 && missile.HitObjType == object.TypeNone; tick++ {
		objUnit.SetSimTick(tick)
		m.updateShipWeaponFire()
		for _, bt := range m.state.Arena.ForwardingBullets {
			if bt != missile && bt.Type == objBullet.TypeMissile &&
				bt.TargetObjType == object.TypeMissile && bt.TargetMissile == missile {
				sawAAM = true
			}
		}
		m.updateShotBullets()
	}
	if !sawAAM {
		t.Fatal("HQ-10 never launched an anti-missile shot")
	}
	if missile.HitObjType != object.TypeMissile || missile.CurHP != 0 {
		t.Fatalf("missile hit=%v HP=%v, want intercepted by HQ-10", missile.HitObjType, missile.CurHP)
	}
	if ship.CurHP != 1000 {
		t.Fatalf("ship HP = %v, want 1000", ship.CurHP)
	}
}

// TestPlaneAntiAircraftGunInterceptsMissile 验证机载防空武器也能自动拦截来袭导弹。
// 场景：F6F-3 在 (10,10) 朝北，友舰在 (10,2)，一枚鹰击-83 从 (10,6) 飞向该友舰（正前方 4 格内）；跑一帧 updatePlaneWeaponFire。
// 预期：ForwardingBullets 至少有一发由该机发射、TargetObjType=TypeMissile 且 TargetMissile 指向来袭弹的拦截弹。
// 覆盖：updatePlaneWeaponFire 的反导优先分支、firePlaneAntiMissile 的目标构建与 Plane.Fire/Gun.Fire 的 TypeMissile 分支。
func TestPlaneAntiAircraftGunInterceptsMissile(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	fighter := objUnit.NewPlane("F6F-3", objPos.NewR(10, 10), 0, "", faction.HumanAlpha)
	ship := &objUnit.BattleShip{
		Uid: "friendly-ship", CurHP: 1000, CurPos: objPos.NewR(10, 2),
		BelongPlayer: faction.HumanAlpha, SightRange: 20,
	}
	missile := newAntiMissileTestBullet(
		"CN/MSL/2004/YJ-83", objPos.NewR(10, 6), ship.Uid, 0.075,
	)
	m := &MissionManager{headless: true, state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{ship.Uid: ship},
			Planes:            map[string]*objUnit.Plane{fighter.Uid: fighter},
			ForwardingBullets: []*objBullet.Bullet{missile},
		},
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}}},
	}}
	m.updatePlaneWeaponFire()
	found := false
	for _, bt := range m.state.Arena.ForwardingBullets {
		if bt != missile && bt.Shooter == fighter.Uid &&
			bt.TargetObjType == object.TypeMissile && bt.TargetMissile == missile {
			found = true
		}
	}
	if !found {
		t.Fatal("fighter should fire an anti-aircraft gun at the incoming missile")
	}
}

// TestPlaneAntiAircraftGunSkipsAirToAirMissile 验证飞机机炮不会把瞄准本机的空对空导弹当作反导目标。
// 场景：F6F-3 在 (10,10)，一枚 AIM-54 从正北 4 格处朝它飞来，TargetObjType=TypePlane、TargetUID 指向该机；跑一帧 updatePlaneWeaponFire。
// 预期：不会生成 TargetObjType=TypeMissile 的机炮拦截弹，antiMissileCandidates 为空，来袭 AIM-54 仍保持未命中且未被击落；失败意味着二战机炮又能扫掉现代空对空导弹。
// 覆盖：构造真实的 AIM-54 空对空导弹与目标飞机，调用 updatePlaneWeaponFire/rebuildAntiMissileCandidates，检查候选列表和 ForwardingBullets 中是否出现反导开火。
func TestPlaneAntiAircraftGunSkipsAirToAirMissile(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	fighter := objUnit.NewPlane("F6F-3", objPos.NewR(10, 10), 0, "", faction.HumanAlpha)
	missile := objBullet.New(
		"US/MSL/1974/AIM-54", objPos.NewR(10, 6), fighter.CurPos,
		"enemy-fighter", object.TypePlane, faction.ComputerAlpha,
		object.TypePlane, 0.2, 100, 0,
	)
	missile.TargetUID = fighter.Uid
	missile.GuidePos = fighter.CurPos
	m := &MissionManager{headless: true, state: &state.MissionState{
		Arena: state.MissionArenaState{
			Planes:            map[string]*objUnit.Plane{fighter.Uid: fighter},
			ForwardingBullets: []*objBullet.Bullet{missile},
		},
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}}},
	}}

	m.updatePlaneWeaponFire()
	if len(m.antiMissileCandidates) != 0 {
		t.Fatalf("air-to-air missile entered gun anti-missile candidates: %d", len(m.antiMissileCandidates))
	}
	for _, bt := range m.state.Arena.ForwardingBullets {
		if bt != missile && bt.Shooter == fighter.Uid &&
			bt.TargetObjType == object.TypeMissile && bt.TargetMissile == missile {
			t.Fatal("fighter should not fire an anti-aircraft gun at an air-to-air missile")
		}
	}
	if missile.HitObjType != object.TypeNone || missile.CurHP <= 0 {
		t.Fatalf("AIM-54 hit=%v HP=%v, want still in flight and not intercepted", missile.HitObjType, missile.CurHP)
	}
}

// TestInterceptedStrategicMissileDoesNotDetonateOrRelease 验证战略核弹与 MIRV 母弹被拦截后安全销毁。
// 场景：本舰在 (10,10)；一枚北极星核弹停在距舰 0.5 格处、一枚三叉戟母弹停在 (20,10) 且尚未到达释放点，两者各被一枚 100% 命中的拦截弹锁定；跑一拍 updateShotBullets。
// 预期：两枚战略弹都被击落且不再留在 ForwardingBullets；本舰 HP 保持 1000；Explosions 中没有 KindNuclearBlast；场上不出现 MIRV 分弹头。
// 覆盖：resolveMissileInterceptions 先于核爆/MIRV 结算、最终循环的 HitObjType 优先跳过分支与战略导弹 hp 初始化。
func TestInterceptedStrategicMissileDoesNotDetonateOrRelease(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	ship := &objUnit.BattleShip{
		Uid: "ship", CurHP: 1000, CurPos: objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha, SightRange: 30,
	}
	nuclear := objBullet.New(
		"US/MSL/1960/UGM-27A", objPos.NewR(10, 9.5), ship.CurPos,
		"enemy", object.TypeShip, faction.ComputerAlpha, object.TypeShip, 0, 100, 0,
	)
	nuclear.TargetUID = ship.Uid
	nuclear.TargetShipUid = ship.Uid
	nuclear.GuidePos = ship.CurPos
	mirv := objBullet.New(
		"US/MSL/2030/UGM-133A", objPos.NewR(20, 10), objPos.NewR(20, 0),
		"enemy", object.TypeShip, faction.ComputerAlpha, object.TypeShip, 0, 100, 0,
	)
	mirv.TargetUID = ship.Uid
	mirv.TargetShipUid = ship.Uid
	mirv.GuidePos = objPos.NewR(20, 0)
	interceptor := func(target *objBullet.Bullet) *objBullet.Bullet {
		return &objBullet.Bullet{
			Name: "CN/MSL/2013/HQ-10", Type: objBullet.TypeMissile,
			Damage: 130, AntiAirHitChance: 1,
			TargetObjType: object.TypeMissile, TargetMissile: target,
			Shooter: "ship", ShooterName: "055", ShooterType: "destroyer",
			WeaponName: "CN/HQ-10/24", BelongPlayer: faction.HumanAlpha,
			CurPos: target.CurPos, Speed: 0, Life: 10,
			ProximityRadius: 0.3, BlastRadius: 0.35,
		}
	}
	m := &MissionManager{headless: true, state: &state.MissionState{
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{ship.Uid: ship},
			ForwardingBullets: []*objBullet.Bullet{nuclear, mirv, interceptor(nuclear), interceptor(mirv)},
		},
		Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}}},
	}}
	m.state.UI.GameOpts.DisplayHitEffects = true

	m.updateShotBullets()

	if len(m.state.Arena.ForwardingBullets) != 0 {
		t.Fatalf(
			"forwarding bullets = %d, want 0 after both strategic missiles intercepted",
			len(m.state.Arena.ForwardingBullets),
		)
	}
	if nuclear.HitObjType != object.TypeMissile || mirv.HitObjType != object.TypeMissile {
		t.Fatalf("strategic missiles hit=%v/%v, want both TypeMissile", nuclear.HitObjType, mirv.HitObjType)
	}
	if mirv.MIRVSpent() {
		t.Fatal("intercepted MIRV carrier must not release warheads")
	}
	if ship.CurHP != 1000 {
		t.Fatalf("ship HP = %v, want 1000 (intercepted nuclear warhead must not detonate)", ship.CurHP)
	}
	for _, effect := range m.state.Arena.Explosions {
		if effect.Kind == objExplosion.KindNuclearBlast {
			t.Fatal("intercepted strategic missile must not spawn a nuclear blast")
		}
	}
}
