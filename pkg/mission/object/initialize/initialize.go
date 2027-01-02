package initialize

import (
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path"
	"path/filepath"

	"github.com/mohae/deepcopy"
	"github.com/yosuke-furukawa/json5/encoding/json5"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	"github.com/narasux/jutland/pkg/mission/object/combatpower"
	ObjRef "github.com/narasux/jutland/pkg/mission/object/reference"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
)

// 规定初始化顺序，避免出现多个 init() 顺序问题
func init() {
	initBulletMap()
	initGunMap()
	initTorpedoLauncherMap()
	initRocketLauncherMap()
	initMissileLauncherMap()
	initPlaneMissileLauncherMap()
	initPlaneRocketLauncherMap()
	initReleaserMap()
	initCarrierDeckMap()
	initPlaneMap()
	initShipMap()
	validateMissionAircraftOverrides()
	initReferenceMap()
	initCombatPower()
	validateMissionShipPlacement()
}

// validateMissionAircraftOverrides 校验任务级舰载机编组覆盖引用的舰载机与载机舰模板。
// 允许替换同一载机舰上的机队，但不凭空给没有起降甲板的舰船增加飞机。
func validateMissionAircraftOverrides() {
	for _, mission := range metadata.AllMissions() {
		md := metadata.Get(mission)
		for _, initShip := range md.InitShips {
			if len(initShip.AircraftGroups) == 0 {
				continue
			}
			template, ok := objUnit.ShipMap[initShip.ShipName]
			if !ok {
				log.Fatalf("mission %q aircraft override ship %q not found", mission, initShip.ShipName)
			}
			if !template.Aircraft.HasPlane {
				log.Fatalf(
					"mission %q ship %q declares aircraftGroups but its template has no aircraft deck",
					mission, initShip.ShipName,
				)
			}
			for _, group := range initShip.AircraftGroups {
				if _, ok := objUnit.PlaneMap[group.Name]; !ok {
					log.Fatalf(
						"mission %q ship %q aircraftGroups references unknown plane %q",
						mission, initShip.ShipName, group.Name,
					)
				}
				if group.MaxCount <= 0 {
					log.Fatalf(
						"mission %q ship %q aircraftGroups plane %q maxCount must be positive",
						mission, initShip.ShipName, group.Name,
					)
				}
			}
		}
	}
}

// validateMissionShipPlacement 启动期校验各任务初始舰位：中心点落在陆格上直接报错，
// 舰体压岸只告警（系泊位是有意为之，例如珍珠港 1941 的码头泊位）。
// 与 validateAirfieldMetadata 一样，把配置错误挡在启动阶段，而不是等玩家点进去才发现。
func validateMissionShipPlacement() {
	for _, mission := range metadata.AllMissions() {
		md := metadata.Get(mission)
		if md.MapCfg == nil {
			continue
		}
		for _, initShip := range md.InitShips {
			ship, ok := objUnit.ShipMap[initShip.ShipName]
			if !ok {
				log.Fatalf("mission %q init ship %q not found", mission, initShip.ShipName)
			}
			if md.MapCfg.Map.IsLand(initShip.Pos.MX, initShip.Pos.MY) {
				log.Fatalf(
					"mission %q init ship %q pos (%d,%d) is on land in map %s",
					mission, initShip.ShipName, initShip.Pos.MX, initShip.Pos.MY, md.MapCfg.Name,
				)
			}
			if objUnit.HullLandOverlapSamples(md.MapCfg, initShip.Pos, initShip.Rotation, ship.Length) > 0 {
				log.Printf(
					"[WARN] mission %q init ship %q pos (%d,%d) rot %.0f: hull overlaps land (moored?)",
					mission, initShip.ShipName, initShip.Pos.MX, initShip.Pos.MY, initShip.Rotation,
				)
			}
		}
	}
}

// shipHitHullError 校验多体舰命中框：宽度不能为负，前后缘必须形成正跨度。
// front/back 同时省略（0/0）表示整舰默认矩形，合法。
func shipHitHullError(s objUnit.BattleShip) error {
	for i, hull := range s.HitHulls {
		if hull.Width < 0 {
			return fmt.Errorf("ship %q hitHulls[%d].width must be >= 0", s.Name, i)
		}
		if hull.Front == 0 && hull.Back == 0 {
			continue
		}
		if hull.Front <= hull.Back {
			return fmt.Errorf(
				"ship %q hitHulls[%d] front %.3f must be > back %.3f",
				s.Name, i, hull.Front, hull.Back,
			)
		}
	}
	return nil
}

func initBulletMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "bullets.json5"))
	if err != nil {
		log.Fatal("failed to open bullets.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var bullets []objBullet.Bullet
	if err = json5.Unmarshal(bytes, &bullets); err != nil {
		log.Fatal("failed to unmarshal bullets.json5: ", err)
	}

	for _, b := range bullets {
		validateBulletGuidance(b)
		validateMissileSprite(b)
		validateMissileDeployedSprite(b)
		validateMissileSections(b)
		validateMissileAcceleration(b)
		validateMissileBoosterBurnTime(b)
		validateMissileTerminalSprint(b)
		objBullet.Map[b.Name] = &b
	}
	// 末端鱼雷 / MIRV 分弹头引用可能指向文件里靠后定义的弹药，全部装入 Map 后再校验。
	for _, b := range bullets {
		validateTerminalTorpedo(b)
		validateMissileMIRV(b)
	}
	log.Println("bullets data loaded from json5 file")
}

// validateMissileSprite 启动期校验导弹贴图：导弹按型号名取图，漏放会在飞行中
// 画出红色 NotFount 占位图，必须在启动阶段直接报错。
func validateMissileSprite(b objBullet.Bullet) {
	if b.Type != objBullet.TypeMissile {
		return
	}
	if bulletImg.GetMissile(b.Name) == bulletImg.NotFount {
		log.Fatalf("missile %q missing sprite bullets/missiles/%s.png", b.Name, path.Base(b.Name))
	}
}

// validateBulletGuidance 启动期校验制导参数：拼错模式或漏写转向速度会静默退化成
// 普通弹药，必须在启动阶段直接报错，而不是等实战里发现鱼雷不拐弯。
func validateBulletGuidance(b objBullet.Bullet) {
	if b.Guidance == nil {
		return
	}
	if b.Guidance.Mode != objBullet.GuidanceModePursuit {
		log.Fatalf("bullet %q has unknown guidance mode %q", b.Name, b.Guidance.Mode)
	}
	if b.Guidance.TurnRate <= 0 {
		log.Fatalf("bullet %q guidance turnRate must be positive", b.Name)
	}
}

// validateMissileDeployedSprite 启动期校验分体导弹的展开贴图：
// 只有抛掉助推段后才切换，所以必须配置 sections，且贴图文件必须存在。
func validateMissileDeployedSprite(b objBullet.Bullet) {
	if b.DeployedSprite == "" {
		return
	}
	if b.Type != objBullet.TypeMissile {
		log.Fatalf("bullet %q has deployedSprite but type is %q", b.Name, b.Type)
	}
	if len(b.Sections) < 2 {
		log.Fatalf("bullet %q has deployedSprite but no sections", b.Name)
	}
	if bulletImg.GetMissile(b.DeployedSprite) == bulletImg.NotFount {
		log.Fatalf("missile %q missing deployed sprite bullets/missiles/%s.png",
			b.Name, path.Base(b.DeployedSprite))
	}
}

// validateMissileSections 启动期校验导弹分体配置：支持“弹头 + 一至三级助推器”，
// 即 2~4 段；比例必须为正且相加为 1，分离顺序从弹尾到弹头。
// 配错会在飞行中裁出空贴图或永远不分离，必须在启动阶段直接报错。
func validateMissileSections(b objBullet.Bullet) {
	if len(b.Sections) == 0 {
		return
	}
	if b.Type != objBullet.TypeMissile {
		log.Fatalf("bullet %q has sections but type is %q", b.Name, b.Type)
	}
	if len(b.Sections) < 2 || len(b.Sections) > 4 {
		log.Fatalf("bullet %q sections must have 2 to 4 parts, got %d", b.Name, len(b.Sections))
	}
	sum := 0.0
	for _, ratio := range b.Sections {
		if ratio <= 0 {
			log.Fatalf("bullet %q section ratios must be positive, got %v", b.Name, b.Sections)
		}
		sum += ratio
	}
	if math.Abs(sum-1) > 0.01 {
		log.Fatalf("bullet %q section ratios must sum to 1, got %v", b.Name, b.Sections)
	}
}

// validateTerminalTorpedo 启动期校验反潜导弹的末端鱼雷：整弹飞行与分体反潜导弹都能配置，
// 引用必须是存在、有贴图的反潜鱼雷。配错会让导弹入水后画红块或继续按导弹结算。
func validateTerminalTorpedo(b objBullet.Bullet) {
	if b.TerminalTorpedo == "" {
		return
	}
	if b.Type != objBullet.TypeMissile || !b.AntiSubmarine {
		log.Fatalf("bullet %q has terminalTorpedo but is not an anti-submarine missile", b.Name)
	}
	tpl, ok := objBullet.Map[b.TerminalTorpedo]
	if !ok || tpl == nil {
		log.Fatalf("bullet %q terminalTorpedo %q not found", b.Name, b.TerminalTorpedo)
	}
	if tpl.Type != objBullet.TypeTorpedo || !tpl.AntiSubmarine {
		log.Fatalf(
			"bullet %q terminalTorpedo %q must be an anti-submarine torpedo",
			b.Name, b.TerminalTorpedo,
		)
	}
	if bulletImg.GetTorpedo(tpl.Name, tpl.Diameter) == bulletImg.NotFount {
		log.Fatalf(
			"terminal torpedo %q missing sprite bullets/torpedoes/%s.png or %d.png",
			b.TerminalTorpedo, path.Base(tpl.Name), tpl.Diameter,
		)
	}
}

// validateMissileMIRV 启动期校验分弹头：数量、释放半径、散布必须合法，
// 且分弹头必须是已装入、带核战斗部的导弹，避免母弹释放出一堆普通弹或空引用。
func validateMissileMIRV(b objBullet.Bullet) {
	if b.MIRV == nil {
		return
	}
	if b.Type != objBullet.TypeMissile {
		log.Fatalf("bullet %q has mirv but type is %q", b.Name, b.Type)
	}
	if b.MIRV.Count <= 0 {
		log.Fatalf("bullet %q mirv.count must be positive", b.Name)
	}
	if b.MIRV.ReleaseRadius <= 0 {
		log.Fatalf("bullet %q mirv.releaseRadius must be positive", b.Name)
	}
	if b.MIRV.Spread < 0 {
		log.Fatalf("bullet %q mirv.spread must be >= 0", b.Name)
	}
	warhead, ok := objBullet.Map[b.MIRV.Warhead]
	if !ok || warhead == nil {
		log.Fatalf("bullet %q mirv.warhead %q not found", b.Name, b.MIRV.Warhead)
	}
	if warhead.Type != objBullet.TypeMissile || !warhead.Nuclear {
		log.Fatalf("bullet %q mirv.warhead %q must be a nuclear missile", b.Name, b.MIRV.Warhead)
	}
}

// validateMissileAcceleration 启动期校验导弹起飞速度段：所有导弹都必须配置，
// launchSpeedRatio 必须落在 (0,1)，accelerationTime 必须为正；非导弹不得配置。
// 导弹没有加速段会一发射就是最高速，必须在启动阶段报错。
func validateMissileAcceleration(b objBullet.Bullet) {
	if b.Type != objBullet.TypeMissile {
		if b.LaunchSpeedRatio != 0 || b.AccelerationTime != 0 {
			log.Fatalf("bullet %q has missile acceleration fields but type is %q", b.Name, b.Type)
		}
		return
	}
	if b.LaunchSpeedRatio <= 0 || b.LaunchSpeedRatio >= 1 {
		log.Fatalf(
			"bullet %q launchSpeedRatio must be in (0,1), got %v",
			b.Name, b.LaunchSpeedRatio,
		)
	}
	if b.AccelerationTime <= 0 {
		log.Fatalf(
			"bullet %q accelerationTime must be positive, got %v",
			b.Name, b.AccelerationTime,
		)
	}
}

// validateMissileBoosterBurnTime 校验按时间抛离的尾部助推器。
// 当前只支持两段弹体，避免多级导弹与按时间抛离混用时出现未定义的级序。
func validateMissileBoosterBurnTime(b objBullet.Bullet) {
	if b.Type != objBullet.TypeMissile {
		if b.BoosterBurnTime != 0 {
			log.Fatalf("bullet %q has boosterBurnTime but type is %q", b.Name, b.Type)
		}
		return
	}
	if b.BoosterBurnTime < 0 {
		log.Fatalf("bullet %q boosterBurnTime must be >= 0, got %v", b.Name, b.BoosterBurnTime)
	}
	if b.BoosterBurnTime > 0 && len(b.Sections) != 2 {
		log.Fatalf(
			"bullet %q boosterBurnTime requires a two-part missile, got %d sections",
			b.Name, len(b.Sections),
		)
	}
}

// validateMissileTerminalSprint 校验末段冲刺配置：必须依赖两段弹体和按时间
// 抛离的发射助推器，数值范围与终段贴图都要在启动阶段检查，避免飞行中才失效。
func validateMissileTerminalSprint(b objBullet.Bullet) {
	cfg := b.TerminalSprint
	if cfg == nil {
		return
	}
	if b.Type != objBullet.TypeMissile {
		log.Fatalf("bullet %q has terminalSprint but type is %q", b.Name, b.Type)
	}
	if b.BoosterBurnTime <= 0 || len(b.Sections) != 2 {
		log.Fatalf("bullet %q terminalSprint requires a timed two-part booster", b.Name)
	}
	if b.Guidance == nil {
		log.Fatalf("bullet %q terminalSprint requires guidance", b.Name)
	}
	if cfg.EntryRangeRatio <= 0 || cfg.EntryRangeRatio >= 1 {
		log.Fatalf(
			"bullet %q terminalSprint.entryRangeRatio must be in (0,1), got %v",
			b.Name, cfg.EntryRangeRatio,
		)
	}
	if cfg.SpeedRatio <= 1 {
		log.Fatalf("bullet %q terminalSprint.speedRatio must be > 1, got %v", b.Name, cfg.SpeedRatio)
	}
	if cfg.AccelerationTime <= 0 {
		log.Fatalf(
			"bullet %q terminalSprint.accelerationTime must be positive, got %v",
			b.Name, cfg.AccelerationTime,
		)
	}
	if cfg.TurnRate <= 0 {
		log.Fatalf("bullet %q terminalSprint.turnRate must be positive", b.Name)
	}
	if cfg.WeaveAngleMin < 0 || cfg.WeaveAngleMax < cfg.WeaveAngleMin || cfg.WeaveAngleMax >= 90 {
		log.Fatalf(
			"bullet %q terminalSprint weave angle range must satisfy 0 <= min <= max < 90, got [%v,%v]",
			b.Name, cfg.WeaveAngleMin, cfg.WeaveAngleMax,
		)
	}
	if cfg.WeaveTurns < 0 {
		log.Fatalf(
			"bullet %q terminalSprint.weaveTurns must be >= 0, got %d",
			b.Name, cfg.WeaveTurns,
		)
	}
	if cfg.WeaveEndRatio <= 0 || cfg.WeaveEndRatio > 1 {
		log.Fatalf(
			"bullet %q terminalSprint.weaveEndRatio must be in (0,1], got %v",
			b.Name, cfg.WeaveEndRatio,
		)
	}
	if cfg.Sprite == "" {
		log.Fatalf("bullet %q terminalSprint.sprite is required", b.Name)
	}
	if bulletImg.GetMissile(cfg.Sprite) == bulletImg.NotFount {
		log.Fatalf(
			"bullet %q missing terminal sprite bullets/missiles/%s.png",
			b.Name, path.Base(cfg.Sprite),
		)
	}
	if cfg.JettisonSprite == "" {
		log.Fatalf("bullet %q terminalSprint.jettisonSprite is required", b.Name)
	}
	if bulletImg.GetMissile(cfg.JettisonSprite) == bulletImg.NotFount {
		log.Fatalf(
			"bullet %q missing jettisoned cruise-stage sprite bullets/missiles/%s.png",
			b.Name, path.Base(cfg.JettisonSprite),
		)
	}
}

// antiTorpedoMaxCaliber 可参与反鱼雷的最大口径（mm）。
// 只有小口径自动炮具备足够的射速与俯角去扫射贴近水面的鱼雷。
const antiTorpedoMaxCaliber = 40

func initGunMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "guns.json5"))
	if err != nil {
		log.Fatal("failed to open guns.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var guns []objUnit.Gun
	if err = json5.Unmarshal(bytes, &guns); err != nil {
		log.Fatal("failed to unmarshal guns.json5: ", err)
	}

	for _, g := range guns {
		if !objUnit.ValidGunPriority(g.Priority) {
			log.Fatalf("gun %s has invalid priority %q", g.Name, g.Priority)
		}
		// 省略 bulletCount 的单管炮按 1 发处理，配置里只需要写 burstRounds。
		if g.BulletCount <= 0 {
			g.BulletCount = 1
		}
		g.Range = objUnit.RangeKMToCells(g.Range)
		if g.PointDefense {
			g.Range *= objUnit.PointDefenseRangeFactor
		}
		g.BulletSpeed /= 4000
		// 反鱼雷能力由「对空 + 小口径」推导，不新增配置字段。
		if b, ok := objBullet.Map[g.BulletName]; ok {
			g.AntiTorpedo = g.AntiAircraft && b.Diameter <= antiTorpedoMaxCaliber
		}
		objUnit.GunMap[g.Name] = &g
	}
	log.Println("guns data loaded from json5 file")
}

func initTorpedoLauncherMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "torpedo_launchers.json5"))
	if err != nil {
		log.Fatal("failed to open torpedo_launchers.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var torpedoLaunchers []objUnit.TorpedoLauncher
	if err = json5.Unmarshal(bytes, &torpedoLaunchers); err != nil {
		log.Fatal("failed to unmarshal torpedo_launchers.json5: ", err)
	}

	for _, lc := range torpedoLaunchers {
		lc.Range = objUnit.RangeKMToCells(lc.Range)
		lc.BulletSpeed /= 600
		if lc.FastReloadTime < 0 || lc.FastReloadRounds < 0 {
			log.Fatalf("torpedo launcher %s has negative fast reload config", lc.Name)
		}
		if lc.FastReloadTime > 0 && lc.FastReloadTime >= lc.ReloadTime {
			log.Fatalf(
				"torpedo launcher %s fast reload %v must be shorter than reload %v",
				lc.Name, lc.FastReloadTime, lc.ReloadTime,
			)
		}
		// 弹药本身是反潜鱼雷（Mk44 等）：水面舰也能攻击下潜潜艇
		lc.AntiSubmarine = objBullet.CanHitSubmergedByName(lc.BulletName)
		objUnit.TorpedoLauncherMap[lc.Name] = &lc
	}
	log.Println("torpedo launchers data loaded from json5 file")
}

func initRocketLauncherMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "rocket_launchers.json5"))
	if err != nil {
		log.Fatal("failed to open rocket_launchers.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var rocketLaunchers []objUnit.RocketLauncher
	if err = json5.Unmarshal(bytes, &rocketLaunchers); err != nil {
		log.Fatal("failed to unmarshal rocket_launchers.json5: ", err)
	}

	for _, lc := range rocketLaunchers {
		lc.Range = objUnit.RangeKMToCells(lc.Range)
		lc.BulletSpeed /= 4000
		objUnit.RocketLauncherMap[lc.Name] = &lc
	}
	log.Println("rocket launchers data loaded from json5 file")
}

func initMissileLauncherMap() {
	initMissileLauncherMapFromFile(
		"missile_launchers.json5", objUnit.RangeKMToCells, objUnit.MissileLauncherMap,
	)
}

// initPlaneMissileLauncherMap 读取机载空射导弹发射架配置。
// 空射射程使用空战比例尺 AirRangeKMToCells，不能套用舰载武器的非线性换算。
func initPlaneMissileLauncherMap() {
	initMissileLauncherMapFromFile(
		"plane_missile_launchers.json5",
		objUnit.AirRangeKMToCells,
		objUnit.PlaneMissileLauncherMap,
	)
}

func initMissileLauncherMapFromFile(
	filename string,
	convertRange func(float64) float64,
	target map[string]*objUnit.MissileLauncher,
) {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, filename))
	if err != nil {
		log.Fatalf("failed to open %s: %v", filename, err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var missileLaunchers []objUnit.MissileLauncher
	if err = json5.Unmarshal(bytes, &missileLaunchers); err != nil {
		log.Fatalf("failed to unmarshal %s: %v", filename, err)
	}

	for _, lc := range missileLaunchers {
		if lc.Range > 0 {
			lc.Range = convertRange(lc.Range)
		}
		if len(lc.Loadout) > 0 {
			for i := range lc.Loadout {
				ammo := &lc.Loadout[i]
				if ammo.Count <= 0 {
					log.Fatalf("missile launcher %s has non-positive ammo count", lc.Name)
				}
				b, ok := objBullet.Map[ammo.BulletName]
				if !ok || b.Type != objBullet.TypeMissile {
					log.Fatalf(
						"missile launcher %s ammo %q is not a missile",
						lc.Name, ammo.BulletName,
					)
				}
				if !ammo.AntiShip && !ammo.AntiAircraft && !ammo.AntiSubmarine {
					log.Fatalf("missile launcher %s ammo %q has no target role", lc.Name, ammo.BulletName)
				}
				if ammo.Range <= 0 || ammo.BulletSpeed <= 0 {
					log.Fatalf("missile launcher %s ammo %q needs range and bulletSpeed", lc.Name, ammo.BulletName)
				}
				ammo.Range = convertRange(ammo.Range)
				ammo.BulletSpeed /= 4000
				lc.Range = max(lc.Range, ammo.Range)
				lc.BulletSpeed = max(lc.BulletSpeed, ammo.BulletSpeed)
				lc.AntiShip = lc.AntiShip || ammo.AntiShip
				lc.AntiAircraft = lc.AntiAircraft || ammo.AntiAircraft
				lc.AntiSubmarine = lc.AntiSubmarine || ammo.AntiSubmarine
			}
		} else {
			lc.BulletSpeed /= 4000
		}
		if lc.CellCount > 0 {
			if len(lc.Loadout) > 1 {
				log.Fatalf("missile launcher %s cellCount only supports single-type launchers", lc.Name)
			}
			if size := lc.MagazineSize(); lc.CellCount > size || size%lc.CellCount != 0 {
				log.Fatalf(
					"missile launcher %s cellCount %d must divide magazine size %d",
					lc.Name, lc.CellCount, size,
				)
			}
		}
		target[lc.Name] = &lc
	}
	log.Printf("%s missile launchers loaded from json5 file", filename)
}

func initPlaneRocketLauncherMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "plane_rocket_launchers.json5"))
	if err != nil {
		log.Fatal("failed to open plane_rocket_launchers.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var rocketLaunchers []objUnit.PlaneRocketLauncher
	if err = json5.Unmarshal(bytes, &rocketLaunchers); err != nil {
		log.Fatal("failed to unmarshal plane_rocket_launchers.json5: ", err)
	}

	for _, lc := range rocketLaunchers {
		lc.Range = objUnit.RangeKMToCells(lc.Range)
		lc.BulletSpeed /= 4000
		objUnit.PlaneRocketLauncherMap[lc.Name] = &lc
	}
	log.Println("plane rocket launchers data loaded from json5 file")
}

func initReleaserMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "releasers.json5"))
	if err != nil {
		log.Fatal("failed to open releasers.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var releasers []objUnit.Releaser
	if err = json5.Unmarshal(bytes, &releasers); err != nil {
		log.Fatal("failed to unmarshal releasers.json5: ", err)
	}

	for _, r := range releasers {
		r.BulletSpeed /= 600
		objUnit.ReleaserMap[r.Name] = &r
	}
	log.Println("releasers data loaded from json5 file")
}

func initCarrierDeckMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "carrier_decks.json5"))
	if err != nil {
		log.Fatal("failed to open carrier_decks.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var decks []objUnit.CarrierDeck
	if err = json5.Unmarshal(bytes, &decks); err != nil {
		log.Fatal("failed to unmarshal carrier_decks.json5: ", err)
	}

	for _, deck := range decks {
		if deck.Name == "" {
			log.Fatal("carrier deck name is required in carrier_decks.json5")
		}
		if _, exists := objUnit.DeckMap[deck.Name]; exists {
			log.Fatal("duplicated carrier deck name in carrier_decks.json5: ", deck.Name)
		}
		if len(deck.TakeoffPoints) == 0 && len(deck.Helipads) == 0 {
			log.Fatal("carrier deck must define at least one takeoff point or helipad: ", deck.Name)
		}
		deck.Validate()
		objUnit.DeckMap[deck.Name] = &deck
	}
	log.Println("carrier decks data loaded from json5 file")
}

func initPlaneMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "planes.json5"))
	if err != nil {
		log.Fatal("failed to open planes.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var planes []objUnit.Plane
	if err = json5.Unmarshal(bytes, &planes); err != nil {
		log.Fatal("failed to unmarshal planes.json5: ", err)
	}

	for _, p := range planes {
		if !p.Historical.IsValid() {
			log.Fatalf("plane %q has invalid historical status %q", p.Name, p.Historical)
		}
		if ratio := p.VariableSweep.SweptAboveSpeedRatio; ratio < 0 || ratio > 1 {
			log.Fatalf(
				"plane %q variable sweep speed ratio must be in [0, 1], got %v",
				p.Name, ratio,
			)
		}
		if len(p.Loadouts) > 0 {
			initPlaneLoadouts(p)
			continue
		}
		if p.Type == objUnit.PlaneTypeMultirole {
			log.Fatalf("plane %q is multirole but has no loadouts", p.Name)
		}
		if p.TargetType == object.TypeNone {
			p.TargetType = p.AttackObjType()
		}
		preparePlaneForRuntime(&p)
		objUnit.PlaneMap[p.Name] = &p
		objUnit.AllPlaneNames = append(objUnit.AllPlaneNames, p.Name)
	}
	log.Println("planes data loaded from json5 file")
}

// initPlaneLoadouts 为多挂载飞机生成每份挂载独立的运行时模板。
func initPlaneLoadouts(base objUnit.Plane) {
	if planeHasWeaponMetadata(base.Weapon) {
		log.Fatalf("plane %q defines both weapon and loadouts", base.Name)
	}
	variants := make([]*objUnit.Plane, 0, len(base.Loadouts))
	seenIds := map[string]bool{}
	for _, loadout := range base.Loadouts {
		if loadout.Id == "" || loadout.Name == "" {
			log.Fatalf("plane %q has a loadout without id or name", base.Name)
		}
		if seenIds[loadout.Id] {
			log.Fatalf("plane %q has duplicated loadout id %q", base.Name, loadout.Id)
		}
		seenIds[loadout.Id] = true
		targetType := planeLoadoutTargetType(base.Name, loadout.Id, loadout.TargetType)
		if !planeHasWeaponMetadata(loadout.Weapon) {
			log.Fatalf("plane %q loadout %q has no weapons", base.Name, loadout.Id)
		}
		variant := base
		variant.Loadouts = nil
		variant.LoadoutId = loadout.Id
		variant.TargetType = targetType
		variant.Weapon = loadout.Weapon
		applyPlaneLoadoutPerformance(&variant, loadout)
		preparePlaneForRuntime(&variant)
		variants = append(variants, &variant)
	}
	objUnit.PlaneLoadoutMap[base.Name] = variants
	objUnit.PlaneMap[base.Name] = variants[0]
	objUnit.AllPlaneNames = append(objUnit.AllPlaneNames, base.Name)
}

// planeLoadoutTargetType 将配置中的目标类型名称转换为运行时枚举。
func planeLoadoutTargetType(planeName, loadoutId, raw string) object.Type {
	switch raw {
	case "plane":
		return object.TypePlane
	case "ship":
		return object.TypeShip
	default:
		log.Fatalf("plane %q loadout %q has invalid targetType %q", planeName, loadoutId, raw)
		return object.TypeNone
	}
}

// applyPlaneLoadoutPerformance 在单位换算前用挂载覆盖项改写机体基准性能。
func applyPlaneLoadoutPerformance(plane *objUnit.Plane, loadout objUnit.PlaneLoadout) {
	perf := loadout.Performance
	if perf.MaxSpeed != nil {
		plane.MaxSpeed = *perf.MaxSpeed
	}
	if perf.Range != nil {
		plane.Range = *perf.Range
	}
	if perf.Acceleration != nil {
		plane.Acceleration = *perf.Acceleration
	}
	if perf.RotateSpeed != nil {
		plane.RotateSpeed = *perf.RotateSpeed
	}
	if perf.FlakVulnerability != nil {
		plane.FlakVulnerability = *perf.FlakVulnerability
	}
}

// planeHasWeaponMetadata 判断武器配置是否至少声明了一项挂载。
func planeHasWeaponMetadata(weapon objUnit.PlaneWeapon) bool {
	return len(weapon.GunsMD) > 0 || len(weapon.BombsMD) > 0 ||
		len(weapon.TorpedoesMD) > 0 || len(weapon.RocketsMD) > 0 ||
		len(weapon.MissilesMD) > 0
}

// preparePlaneForRuntime 把一份原始飞机配置转换成可出击的运行时模板。
func preparePlaneForRuntime(p *objUnit.Plane) {
	// 机关炮
	for _, gunMD := range p.Weapon.GunsMD {
		p.Weapon.Guns = append(p.Weapon.Guns, objUnit.NewGun(
			gunMD.Name, gunMD.MountPos(),
			objUnit.FiringArc{Start: gunMD.LeftFiringArc[0], End: gunMD.LeftFiringArc[1]},
			objUnit.FiringArc{Start: gunMD.RightFiringArc[0], End: gunMD.RightFiringArc[1]},
		))
	}
	// 炸弹
	for _, bombMD := range p.Weapon.BombsMD {
		p.Weapon.Bombs = append(p.Weapon.Bombs, objUnit.NewReleaser(
			bombMD.Name, bombMD.PosPercent,
			objUnit.FiringArc{Start: bombMD.LeftFiringArc[0], End: bombMD.LeftFiringArc[1]},
			objUnit.FiringArc{Start: bombMD.RightFiringArc[0], End: bombMD.RightFiringArc[1]},
		))
	}
	// 鱼雷
	for _, torpedoMD := range p.Weapon.TorpedoesMD {
		p.Weapon.Torpedoes = append(p.Weapon.Torpedoes, objUnit.NewReleaser(
			torpedoMD.Name, torpedoMD.PosPercent,
			objUnit.FiringArc{Start: torpedoMD.LeftFiringArc[0], End: torpedoMD.LeftFiringArc[1]},
			objUnit.FiringArc{Start: torpedoMD.RightFiringArc[0], End: torpedoMD.RightFiringArc[1]},
		))
	}
	// 火箭弹
	for _, rocketMD := range p.Weapon.RocketsMD {
		p.Weapon.Rockets = append(p.Weapon.Rockets, objUnit.NewPlaneRocketLauncher(
			rocketMD.Name, rocketMD.MountPos(),
			objUnit.FiringArc{Start: rocketMD.LeftFiringArc[0], End: rocketMD.LeftFiringArc[1]},
			objUnit.FiringArc{Start: rocketMD.RightFiringArc[0], End: rocketMD.RightFiringArc[1]},
		))
	}
	// 空射导弹：模板已按空战比例尺换算，飞机只挂一仓弹，空中不再装填。
	for _, missileMD := range p.Weapon.MissilesMD {
		launcher, ok := objUnit.PlaneMissileLauncherMap[missileMD.Name]
		if !ok {
			log.Fatalf("plane %q missile launcher %s no found", p.Name, missileMD.Name)
		}
		if missileMD.Ammo != nil && *missileMD.Ammo != launcher.MagazineSize() {
			log.Fatalf(
				"plane %q missile %s ammo %d must match one magazine %d (no in-flight reload)",
				p.Name, missileMD.Name, *missileMD.Ammo, launcher.MagazineSize(),
			)
		}
		p.Weapon.Missiles = append(p.Weapon.Missiles, objUnit.NewPlaneMissileLauncher(
			missileMD.Name, missileMD.MountPos(),
			objUnit.FiringArc{Start: missileMD.LeftFiringArc[0], End: missileMD.LeftFiringArc[1]},
			objUnit.FiringArc{Start: missileMD.RightFiringArc[0], End: missileMD.RightFiringArc[1]},
		))
	}
	// 计算最大射程
	for _, gun := range p.Weapon.Guns {
		if gun.AntiShip {
			p.Weapon.MaxToShipRange = max(p.Weapon.MaxToShipRange, gun.Range)
		}
		if gun.AntiAircraft {
			p.Weapon.MaxToPlaneRange = max(p.Weapon.MaxToPlaneRange, gun.Range)
		}
	}
	for _, bomb := range p.Weapon.Bombs {
		p.Weapon.MaxToShipRange = max(p.Weapon.MaxToShipRange, bomb.Range)
	}
	for _, torpedo := range p.Weapon.Torpedoes {
		p.Weapon.MaxToShipRange = max(p.Weapon.MaxToShipRange, torpedo.Range)
	}
	for _, rocket := range p.Weapon.Rockets {
		if p.TargetType == object.TypePlane {
			p.Weapon.MaxToPlaneRange = max(p.Weapon.MaxToPlaneRange, rocket.Range)
		} else if p.TargetType == object.TypeShip {
			p.Weapon.MaxToShipRange = max(p.Weapon.MaxToShipRange, rocket.Range)
		}
	}
	for _, missile := range p.Weapon.Missiles {
		p.Weapon.MaxToShipRange = max(p.Weapon.MaxToShipRange, missile.MaxAntiShipRange())
		p.Weapon.MaxToPlaneRange = max(p.Weapon.MaxToPlaneRange, missile.MaxAntiAircraftRange())
	}

	// 当前生命值
	p.CurHP = p.TotalHP
	// 折算移动速度：与战舰低速段一致的线性折算，高速段按幂函数压缩，保证现实速度排序
	p.MaxSpeed = objUnit.PlaneSpeedKMHToInternal(p.MaxSpeed)
	// 折算总航程。出击与返航门槛按往返计算，系数越小续航越长。
	p.Range /= objUnit.PlaneRangeScale
	// 剩余航程
	p.RemainRange = p.Range
	p.SightRange = objUnit.ResolvePlaneSight(p.Type, p.SightRange)
	// 折算加速度
	p.Acceleration /= 600 * 2
	// 折算转向速度
	p.RotateSpeed /= 2
}

func initShipMap() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "ships.json5"))
	if err != nil {
		log.Fatal("failed to open ships.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	var ships []objUnit.BattleShip
	if err = json5.Unmarshal(bytes, &ships); err != nil {
		log.Fatal("failed to unmarshal ships.json5: ", err)
	}

	for _, s := range ships {
		if !s.Historical.IsValid() {
			log.Fatalf("ship %q has invalid historical status %q", s.Name, s.Historical)
		}
		// 撞击：显式配置优先；未配置的普通战舰按舰种 / 吨位 / 装甲推导默认能力。
		// 默认能力仍受游戏设置开关控制，特殊单位用 ram.alwaysOn 绕过。
		if s.Ram.Damage < 0 {
			log.Fatalf("ship %q ram.damage must be >= 0", s.Name)
		}
		// 命中框配错会让多体舰出现打不中的空洞，必须在启动阶段直接报错。
		if err := shipHitHullError(s); err != nil {
			log.Fatal(err)
		}
		if !s.Ram.Enabled() {
			if profile, ok := objUnit.DefaultRamProfile(
				s.Type, s.TotalHP, s.HorizontalDamageReduction, s.VerticalDamageReduction,
			); ok {
				s.Ram = profile
			}
		}
		s.Ram.Normalize()
		// 主炮
		for _, gunMD := range s.Weapon.MainGunsMD {
			s.Weapon.MainGuns = append(s.Weapon.MainGuns, objUnit.NewGun(
				gunMD.Name, gunMD.MountPos(),
				objUnit.FiringArc{Start: gunMD.LeftFiringArc[0], End: gunMD.LeftFiringArc[1]},
				objUnit.FiringArc{Start: gunMD.RightFiringArc[0], End: gunMD.RightFiringArc[1]},
			))
		}
		s.Weapon.HasMainGun = len(s.Weapon.MainGuns) > 0
		// 副炮
		for _, gunMD := range s.Weapon.SecondaryGunsMD {
			s.Weapon.SecondaryGuns = append(s.Weapon.SecondaryGuns, objUnit.NewGun(
				gunMD.Name, gunMD.MountPos(),
				objUnit.FiringArc{Start: gunMD.LeftFiringArc[0], End: gunMD.LeftFiringArc[1]},
				objUnit.FiringArc{Start: gunMD.RightFiringArc[0], End: gunMD.RightFiringArc[1]},
			))
		}
		s.Weapon.HasSecondaryGun = len(s.Weapon.SecondaryGuns) > 0
		// 防空炮
		for _, gunMD := range s.Weapon.AntiAircraftGunsMD {
			s.Weapon.AntiAircraftGuns = append(s.Weapon.AntiAircraftGuns, objUnit.NewGun(
				gunMD.Name, gunMD.MountPos(),
				objUnit.FiringArc{Start: gunMD.LeftFiringArc[0], End: gunMD.LeftFiringArc[1]},
				objUnit.FiringArc{Start: gunMD.RightFiringArc[0], End: gunMD.RightFiringArc[1]},
			))
		}
		s.Weapon.HasAntiAircraftGun = len(s.Weapon.AntiAircraftGuns) > 0
		// 鱼雷发射器：按舷别分组共用扇形，每组的扇面中心都是瞄准线，
		// 侧舷齐射不会有一半鱼雷打到反侧。
		s.Weapon.Torpedoes = newTorpedoLaunchers(s.Weapon.TorpedoesMD)
		s.Weapon.HasTorpedo = len(s.Weapon.Torpedoes) > 0
		if s.Weapon.TorpedoSalvo.Size < 0 {
			log.Fatalf("ship %q torpedoSalvo.size must be >= 0", s.Name)
		}
		if s.Weapon.TorpedoSalvo.Interval < 0 ||
			(s.Weapon.TorpedoSalvo.Size > 1 && s.Weapon.TorpedoSalvo.Interval <= 0) {
			log.Fatalf(
				"ship %q torpedoSalvo.interval must be >= 0 and > 0 when torpedoSalvo.size > 1",
				s.Name,
			)
		}
		// 火箭炮
		for _, rocketMD := range s.Weapon.RocketsMD {
			s.Weapon.Rockets = append(s.Weapon.Rockets, objUnit.NewRocketLauncher(
				rocketMD.Name, rocketMD.MountPos(),
				objUnit.FiringArc{Start: rocketMD.LeftFiringArc[0], End: rocketMD.LeftFiringArc[1]},
				objUnit.FiringArc{Start: rocketMD.RightFiringArc[0], End: rocketMD.RightFiringArc[1]},
			))
		}
		s.Weapon.HasRocket = len(s.Weapon.Rockets) > 0
		// 导弹发射装置
		for _, missileMD := range s.Weapon.MissilesMD {
			launcher, ok := objUnit.MissileLauncherMap[missileMD.Name]
			if !ok {
				log.Fatalf("missile launcher %s no found", missileMD.Name)
			}
			ammo := 0
			if missileMD.Ammo != nil {
				ammo = *missileMD.Ammo
			}
			// 空发射架只提供容量，不要求 ammo；装弹发射架仍必须写对备弹。
			if !launcher.Unloaded {
				if missileMD.Ammo == nil {
					log.Fatalf("ship %q missile %s ammo is required", s.Name, missileMD.Name)
				}
				if size := launcher.MagazineSize(); ammo <= 0 || ammo%size != 0 {
					log.Fatalf(
						"ship %q missile %s ammo %d must be a positive multiple of %d",
						s.Name, missileMD.Name, ammo, size,
					)
				}
			}
			s.Weapon.Missiles = append(s.Weapon.Missiles, objUnit.NewMissileLauncher(
				missileMD.Name, missileMD.MountPos(),
				objUnit.FiringArc{Start: missileMD.LeftFiringArc[0], End: missileMD.LeftFiringArc[1]},
				objUnit.FiringArc{Start: missileMD.RightFiringArc[0], End: missileMD.RightFiringArc[1]},
				ammo,
			))
		}
		s.Weapon.HasMissile = len(s.Weapon.Missiles) > 0
		// 计算最大射程
		for _, guns := range [][]*objUnit.Gun{
			s.Weapon.MainGuns, s.Weapon.SecondaryGuns, s.Weapon.AntiAircraftGuns,
		} {
			for _, gun := range guns {
				if gun.AntiShip {
					s.Weapon.MaxToShipRange = max(s.Weapon.MaxToShipRange, gun.Range)
				}
				if gun.AntiAircraft {
					s.Weapon.MaxToPlaneRange = max(s.Weapon.MaxToPlaneRange, gun.Range)
				}
				if gun.AntiTorpedo {
					s.Weapon.MaxToTorpedoRange = max(s.Weapon.MaxToTorpedoRange, gun.Range)
				}
			}
		}
		// 潜艇的鱼雷管发射的鱼雷可以攻击下潜潜艇（D13/D18）
		if s.Type == objUnit.ShipTypeSubmarine {
			for _, torpedo := range s.Weapon.Torpedoes {
				torpedo.SubmarineLaunched = true
			}
		}
		for _, torpedo := range s.Weapon.Torpedoes {
			s.Weapon.MaxToShipRange = max(s.Weapon.MaxToShipRange, torpedo.Range)
			if torpedo.SubmarineLaunched || torpedo.AntiSubmarine {
				s.Weapon.MaxToSubmergedRange = max(s.Weapon.MaxToSubmergedRange, torpedo.Range)
				s.Weapon.HasAntiSubWeapon = true
			}
		}
		for _, rocket := range s.Weapon.Rockets {
			if rocket.AntiShip {
				s.Weapon.MaxToShipRange = max(s.Weapon.MaxToShipRange, rocket.Range)
			}
			if rocket.AntiAircraft {
				s.Weapon.MaxToPlaneRange = max(s.Weapon.MaxToPlaneRange, rocket.Range)
			}
			if rocket.AntiSubmarine {
				s.Weapon.MaxToSubmergedRange = max(s.Weapon.MaxToSubmergedRange, rocket.Range)
				s.Weapon.HasAntiSubWeapon = true
			}
		}
		for _, missile := range s.Weapon.Missiles {
			// 混装弹仓按弹种分别取射程：反舰弹的超远射程不能算成防空 / 反潜射程，
			// 否则 AI 会在远超弹药实际射程的距离上锁定目标。
			s.Weapon.MaxToShipRange = max(s.Weapon.MaxToShipRange, missile.MaxAntiShipRange())
			s.Weapon.MaxToPlaneRange = max(s.Weapon.MaxToPlaneRange, missile.MaxAntiAircraftRange())
			if r := missile.MaxAntiSubmarineRange(); r > 0 {
				s.Weapon.MaxToSubmergedRange = max(s.Weapon.MaxToSubmergedRange, r)
				s.Weapon.HasAntiSubWeapon = true
			}
			if r := missile.MaxAntiSubmarineSurfaceRange(); r > 0 {
				s.Weapon.MaxToCloseSurfaceRange = max(s.Weapon.MaxToCloseSurfaceRange, r)
			}
		}
		mainGunRange := 0.0
		for _, gun := range s.Weapon.MainGuns {
			if gun != nil && gun.AntiShip {
				mainGunRange = max(mainGunRange, gun.Range)
			}
		}
		// 撞击是接触武器，但需要让 AI 的目标筛选覆盖到「贴脸」距离；
		// 舰长折算成格再加半格余量，避免 AI 把撞击舰当成没有对舰手段。
		if s.Ram.Enabled() {
			s.Weapon.MaxToShipRange = max(
				s.Weapon.MaxToShipRange, s.Length/constants.MapBlockSize+0.5,
			)
		}
		// 视距在武器折算之后定，主炮射程已经是地图格。
		s.SightRange = objUnit.ResolveShipSight(s.Type, s.SightRange, mainGunRange)
		// 潜艇下潜配置：补默认值、解析入场深度状态（非潜艇直接跳过）
		if err := s.ResolveDiveConfig(); err != nil {
			log.Fatal(err)
		}
		// 声呐门限换算成缓存距离，并校验潜艇噪声配置。
		if err := s.ResolveSonarConfig(); err != nil {
			log.Fatal(err)
		}
		if err := s.ResolveTorpedoDefenseConfig(); err != nil {
			log.Fatal(err)
		}
		// 飞机相关状态
		s.Aircraft.HasPlane = len(s.Aircraft.Groups) > 0
		for i := 0; i < len(s.Aircraft.Groups); i++ {
			// 初始化飞机数量
			s.Aircraft.Groups[i].CurCount = s.Aircraft.Groups[i].MaxCount
			// 根据飞机名称，设置飞机目标类型
			s.Aircraft.Groups[i].TargetType = objUnit.GetPlaneTargetObjType(s.Aircraft.Groups[i].Name)
		}
		// 解析起降甲板模板；搭载舰载机的舰船必须显式配置 deck，缺失直接报错
		if s.Aircraft.HasPlane {
			deck, ok := objUnit.DeckMap[s.Aircraft.Deck]
			if !ok {
				log.Fatalf(
					"ship %q has aircraft but deck %q not found in carrier_decks.json5",
					s.Name, s.Aircraft.Deck,
				)
			}
			// 模板只读共享，舰船实例各持有一份拷贝，起飞点冷却等运行期状态互相隔离
			resolved := deepcopy.Copy(*deck).(objUnit.CarrierDeck)
			s.Aircraft.ResolveDeck(&resolved)
		}
		// 初始化当前生命值
		s.CurHP = s.TotalHP
		// 计算吨位（即最大生命值）
		s.Tonnage = s.TotalHP
		// 折算移动速度
		s.MaxSpeed /= objUnit.ShipSpeedScale
		// 折算加速度
		s.Acceleration /= 600 * 2
		// 折算转向速度
		s.RotateSpeed /= 2
		// 检查伤害减免值不能超过 1
		s.HorizontalDamageReduction = min(1, s.HorizontalDamageReduction)
		s.VerticalDamageReduction = min(1, s.VerticalDamageReduction)
		// 补齐潜艇下潜配置并解析入场深度
		if err := s.ResolveDiveConfig(); err != nil {
			log.Fatal(err)
		}

		objUnit.ShipMap[s.Name] = &s
		objUnit.AllShipNames = append(objUnit.AllShipNames, s.Name)
	}
	log.Println("ships data loaded from json5 file")
}

// 鱼雷扇形的舷别分组：能覆盖的舷别相同的发射器先归到同一舷。
// 中轴（两舷都能打）、只打右舷、只打左舷各成一类；同舷内再按射界是否重叠拆分，
// 艏艉鱼雷管方向相反，不能共用一张扇面。
// 同舷且同向的分组只能粗不能细：射界略有宽窄（如 shimakaze 的三座中轴五联装）
// 也必须共用一张扇面，否则每座各排一张扇面，齐射会退化成几根鱼雷重叠在同一角度。
const (
	// torpedoFanSideBoth 两舷都能打的发射器（中轴 / 全向）
	torpedoFanSideBoth = iota
	// torpedoFanSideStarboard 只能打右舷的发射器
	torpedoFanSideStarboard
	// torpedoFanSidePort 只能打左舷的发射器
	torpedoFanSidePort
)

// torpedoFanSideOf 按左右射界判断发射器属于哪一舷。
// FiringArc 用 Start == End 表示该舷没有射界。
func torpedoFanSideOf(md objUnit.WeaponMetadata) int {
	right := md.RightFiringArc[0] != md.RightFiringArc[1]
	left := md.LeftFiringArc[0] != md.LeftFiringArc[1]
	switch {
	case left && right:
		return torpedoFanSideBoth
	case right:
		return torpedoFanSideStarboard
	case left:
		return torpedoFanSidePort
	default:
		// 两舷射界都写没了（配置错误）：按中轴处理。
		return torpedoFanSideBoth
	}
}

// torpedoFanArcsOverlap 判断两座鱼雷发射器的射界是否存在共同方位。
// 只有能同时转向同一目标的发射器才该共用一张扇面；射界用 [Start, End] 表示，
// Start == End 视为该侧没有射界，鱼雷射界都不跨 360°，直接按闭区间求交即可。
func torpedoFanArcsOverlap(a, b objUnit.WeaponMetadata) bool {
	overlaps := func(x, y [2]float64) bool {
		return x[0] != x[1] && y[0] != y[1] && x[0] <= y[1] && y[0] <= x[1]
	}
	return overlaps(a.LeftFiringArc, b.LeftFiringArc) ||
		overlaps(a.LeftFiringArc, b.RightFiringArc) ||
		overlaps(a.RightFiringArc, b.LeftFiringArc) ||
		overlaps(a.RightFiringArc, b.RightFiringArc)
}

// newTorpedoLaunchers 按舷别和射界把鱼雷发射器分组，再为每座分配组内航迹。
// 同一舷且能同时开火的发射器共用一张以瞄准线为中心的扇面：组内第 0 座每轮都压在
// 瞄准线上，其余各座依次消费外侧航迹，于是每一轮齐射都从瞄准线往外放宽一档，
// 正头对进的目标不会因为后几轮全部落在瞄准线外侧而漏掉。
//
// 艏艉鱼雷管（如潜艇）射界相反，必须各成一组：否则艏管占据组内靠前的航迹，
// 朝正后方开火时只有艉管在射界内，整轮齐射都落在瞄准线外侧，正后方空出一大块。
func newTorpedoLaunchers(mds []objUnit.WeaponMetadata) []*objUnit.TorpedoLauncher {
	type fanGroup struct {
		// head 组内首座发射器的配置，用来判断后续发射器是否与它同向
		head objUnit.WeaponMetadata
		// launchers 组内发射器在 mds 中的下标，按配置顺序
		launchers []int
		// tracks 组内鱼雷管总数
		tracks int
	}

	groups := map[int][]*fanGroup{}
	var order []*fanGroup
	for idx, md := range mds {
		launcher, ok := objUnit.TorpedoLauncherMap[md.Name]
		if !ok {
			log.Fatalf("torpedo launcher %s no found", md.Name)
		}
		side := torpedoFanSideOf(md)
		var group *fanGroup
		for _, candidate := range groups[side] {
			if torpedoFanArcsOverlap(candidate.head, md) {
				group = candidate
				break
			}
		}
		if group == nil {
			group = &fanGroup{head: md}
			groups[side] = append(groups[side], group)
			order = append(order, group)
		}
		group.launchers = append(group.launchers, idx)
		group.tracks += launcher.BulletCount
	}

	out := make([]*objUnit.TorpedoLauncher, len(mds))
	for _, group := range order {
		for track, idx := range group.launchers {
			md := mds[idx]
			out[idx] = objUnit.NewTorpedoLauncher(
				md.Name, md.MountPos(),
				objUnit.FiringArc{Start: md.LeftFiringArc[0], End: md.LeftFiringArc[1]},
				objUnit.FiringArc{Start: md.RightFiringArc[0], End: md.RightFiringArc[1]},
				track, len(group.launchers), group.tracks,
				torpedoFastReloadRounds(md),
			)
		}
	}
	return out
}

// torpedoFastReloadRounds 返回这座发射器实际可快速装填的轮数：
// 挂载项显式配置时优先，否则沿用发射管模板默认值。
func torpedoFastReloadRounds(md objUnit.WeaponMetadata) int {
	launcher, ok := objUnit.TorpedoLauncherMap[md.Name]
	if !ok {
		log.Fatalf("torpedo launcher %s no found", md.Name)
	}
	if md.FastReloadRounds == nil {
		return launcher.FastReloadRounds
	}
	if *md.FastReloadRounds < 0 {
		log.Fatalf("torpedo launcher %s fastReloadRounds must be >= 0", md.Name)
	}
	return *md.FastReloadRounds
}

func initCombatPower() {
	for _, plane := range objUnit.PlaneMap {
		plane.CombatPower = combatpower.CalculatePlane(plane, objBullet.Map)
	}
	for _, variants := range objUnit.PlaneLoadoutMap {
		for _, plane := range variants {
			plane.CombatPower = combatpower.CalculatePlane(plane, objBullet.Map)
		}
	}
	for _, ship := range objUnit.ShipMap {
		ship.CombatPower = combatpower.CalculateShip(ship, objUnit.PlaneMap, objBullet.Map)
	}
	log.Println("combat power calculated for planes and ships")
}

func initReferenceMap() {
	locales := []struct {
		Language i18n.Language
		Filename string
	}{
		{i18n.LanguageZhHans, "references.json5"},
		{i18n.LanguageZhHant, "references.zh-Hant.json5"},
		{i18n.LanguageEnglish, "references.en.json5"},
		{i18n.LanguageRussian, "references.ru.json5"},
		{i18n.LanguageJapanese, "references.ja.json5"},
	}
	loaded := make(map[i18n.Language][]ObjRef.Reference, len(locales))
	for _, locale := range locales {
		references, err := ObjRef.Load(filepath.Join(config.ConfigBaseDir, locale.Filename))
		if err != nil {
			log.Fatalf("failed to load %s: %s", locale.Filename, err)
		}
		loaded[locale.Language] = references
	}
	if err := ObjRef.ValidateLocales(loaded); err != nil {
		log.Fatal("invalid localized references: ", err)
	}
	for lang, references := range loaded {
		for idx := range references {
			ref := &references[idx]
			ObjRef.SetReference(lang, ref.Name, ref)
		}
	}
	validateMissileReferences(loaded[i18n.LanguageZhHans])
	log.Println("localized references data loaded from json5 files")
}

// validateMissileReferences 校验每型导弹都在图鉴中登记了展示名。
// 弹药展示名直接读图鉴，bullets.json5 不再维护；缺条目时界面和战报只能显示空串，
// 所以把这种配置错误挡在启动阶段。各语言对象集合已由 ValidateLocales 校验一致，这里只查基准中文。
func validateMissileReferences(references []ObjRef.Reference) {
	byName := make(map[string]struct{}, len(references))
	for _, ref := range references {
		byName[ref.Name] = struct{}{}
	}
	for name, bullet := range objBullet.Map {
		if bullet.Type != objBullet.TypeMissile {
			continue
		}
		if _, ok := byName[name]; !ok {
			log.Fatalf("missile bullet %q has no reference display name", name)
		}
	}
}
