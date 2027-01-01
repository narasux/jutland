package initialize

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/yosuke-furukawa/json5/encoding/json5"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
)

// TestOoiTorpedoFanSurvivesNewShipCopy 验证 ooi 经 NewShip 深拷贝后仍保留鱼雷扇面分组与航迹。
// 场景：默认 config.G 下复制 ooi 实例（左右舷各 5 座四联装、共 40 管），向正东 4 格的静止驱逐舰开火；旧实现复制后扇面分组丢失，多发射器会把鱼雷全打向同一点。
// 预期：每座 FanTracks=20、FanStride=5 且组内 FanTrack 唯一，总管数 40；首轮齐射产生 5 个不同角度，并恰有一根落在瞄准线上。
// 覆盖：遍历 Weapon.Torpedoes 校验分组字段与槽位去重，再用 shooter.Fire(target) 收集鱼雷 Rotation 和相对瞄准线偏移。
func TestOoiTorpedoFanSurvivesNewShipCopy(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	generator := objUnit.NewShipUidGenerator(faction.HumanAlpha)
	shooter := objUnit.NewShip(
		generator, "ooi", objPos.NewR(10, 10), 0, faction.HumanAlpha,
	)
	target := &objUnit.BattleShip{
		Uid:          "target",
		Type:         objUnit.ShipTypeDestroyer,
		CurHP:        100,
		TotalHP:      100,
		CurPos:       objPos.NewR(14, 10),
		BelongPlayer: faction.ComputerAlpha,
	}

	totalSlots := 0
	seenTrack := map[string]bool{}
	for _, launcher := range shooter.Weapon.Torpedoes {
		// ooi 左舷 5 座 / 右舷 5 座，每舷 20 根管：同一射界的发射器共用一张扇形，
		// 组内交错分航迹，所以 FanTrack 在组内唯一、组内座数就是 FanStride。
		if launcher.FanTracks != 20 || launcher.FanStride != 5 {
			t.Fatalf("ooi fan group = %d tracks / %d stride, want 20 / 5",
				launcher.FanTracks, launcher.FanStride)
		}
		key := fmt.Sprintf("%v|%v|%d", launcher.LeftFiringArc, launcher.RightFiringArc, launcher.FanTrack)
		if seenTrack[key] {
			t.Fatalf("duplicate ooi fan track %s", key)
		}
		seenTrack[key] = true
		totalSlots += launcher.BulletCount
	}
	if totalSlots != 40 {
		t.Fatalf("ooi torpedo tubes = %d, want 40", totalSlots)
	}

	angles := map[float64]bool{}
	hasAimLine := false
	for _, bullet := range shooter.Fire(target) {
		if bullet.Type != objBullet.TypeTorpedo {
			continue
		}
		angles[bullet.Rotation] = true
		// 扇面是围绕出管位置旋转的，所以相对瞄准线的偏移也要从出管位置量。
		if math.Abs(torpedoOffsetFromAim(bullet, target)) < 1e-6 {
			hasAimLine = true
		}
	}
	if len(angles) != 5 {
		t.Fatalf("ooi starboard fan produced %d unique angles, want 5", len(angles))
	}
	if !hasAimLine {
		t.Fatal("ooi 首发齐射没有落在瞄准线上的那一根")
	}
}

// TestFirstTorpedoVolleyCoversTheAimLine 验证所有带鱼雷模板的首发齐射都覆盖瞄准线且不越过最内侧航迹。
// 场景：遍历 AllShipNames 中有鱼雷的舰船，在艏/右舷/艉/左舷 0°、90°、180°、270° 四个方位向 0.4×射程处的
// 104m×11m 驱逐舰开火；只检查至少有一座鱼雷管射界覆盖目标方位的船位，管射界外的潜艇前半球制导发射由 unit
// 包单独测试。旧实现按 (槽位-(管数-1)/2) 排扇形，porter 2×4 首发为 −12°/+1.71°、maury 右舷为
// −12.03°/+0.8°，正中那根永远空缺。
// 预期：对射界内的齐射，每轮至少一根偏移 <1e-6° 压在瞄准线上，且所有偏移不超过 4.0°×ceil(齐射根数/2)；艏艉鱼雷管方向相反，也必须各自覆盖。
// 覆盖：对每个模板、每个方位调用 NewShip 并过滤无射界覆盖的船位后 Fire(target)，逐根收集鱼雷偏移并断言；
// 潜艇制导鱼雷的离轴前半球发射由 TestSubmarineGuidedTorpedoAttacksFrontHemisphere 覆盖。
func TestFirstTorpedoVolleyCoversTheAimLine(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	checked := 0
	for _, name := range objUnit.AllShipNames {
		ship := objUnit.ShipMap[name]
		if ship == nil || !ship.Weapon.HasTorpedo {
			continue
		}
		// 艏、左右舷、艉各试一次：只有射界覆盖该方位的发射器会开火。
		for _, bearing := range []float64{0, 90, 180, 270} {
			generator := objUnit.NewShipUidGenerator(faction.HumanAlpha)
			shooter := objUnit.NewShip(generator, name, objPos.NewR(0, 0), 0, faction.HumanAlpha)
			distance := 0.4 * shooter.Weapon.Torpedoes[0].Range
			rad := bearing * math.Pi / 180
			target := &objUnit.BattleShip{
				Uid: "target", Type: objUnit.ShipTypeDestroyer,
				CurHP: 100, TotalHP: 100, Length: 104, Width: 11,
				CurPos:       objPos.NewR(math.Sin(rad)*distance, -math.Cos(rad)*distance),
				BelongPlayer: faction.ComputerAlpha,
			}
			relative := math.Mod(shooter.CurPos.Angle(target.CurPos)-shooter.CurRotation+360, 360)
			inArc := false
			for _, launcher := range shooter.Weapon.Torpedoes {
				if launcher.RightFiringArc.Contains(relative) || launcher.LeftFiringArc.Contains(relative) {
					inArc = true
					break
				}
			}
			if !inArc {
				continue
			}

			var offsets []float64
			for _, bullet := range shooter.Fire(target) {
				if bullet.Type != objBullet.TypeTorpedo {
					continue
				}
				offsets = append(offsets, torpedoOffsetFromAim(bullet, target))
			}
			if len(offsets) == 0 {
				continue
			}
			checked++

			hasCenter := false
			for _, offset := range offsets {
				if math.Abs(offset) < 1e-6 {
					hasCenter = true
				}
			}
			if !hasCenter {
				t.Fatalf("%s 朝 %.0f° 的首发齐射 %v 没有瞄准线上的那一根", name, bearing, offsets)
			}
			// 首发是每座的最内侧航迹：不会超出“基础角 x 齐射根数的一半”。
			limit := 4.0 * math.Ceil(float64(len(offsets))/2)
			for _, offset := range offsets {
				if math.Abs(offset) > limit+1e-6 {
					t.Fatalf("%s 朝 %.0f° 的首发偏移 %.2f 超出最内侧航迹 %.2f", name, bearing, offset, limit)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有检查到任何鱼雷齐射")
	}
}

// TestMissionInitShipsStayOnWater 验证所有任务初始舰中心点在水面，舰体压岸只允许出现在珍珠港系泊位。
// 场景：遍历 metadata.AllMissions() 的 InitShips，用 MapCfg.Map.IsLand 检查中心格，
// 并用 HullLandOverlapSamples 采样舰体；与启动期 validateMissionShipPlacement 的硬校验保持一致。
// 预期：每个任务都有地图配置、每艘初始舰都有模板，中心点不得为 ChrCoast/ChrLand；舰体压岸集合只允许 PearlHarbor1941，其余任务出现即失败并打印舰名。
// 覆盖：逐任务逐舰断言模板与中心格，累计 moored 映射后按任务名校验，最后 t.Logf 输出系泊位。
func TestMissionInitShipsStayOnWater(t *testing.T) {
	moored := map[string][]string{}
	for _, mission := range metadata.AllMissions() {
		md := metadata.Get(mission)
		if md.MapCfg == nil {
			t.Fatalf("任务 %q 缺少地图配置", mission)
		}
		for _, initShip := range md.InitShips {
			ship, ok := objUnit.ShipMap[initShip.ShipName]
			if !ok {
				t.Fatalf("任务 %q 初始舰 %q 没有对应模板", mission, initShip.ShipName)
			}
			if md.MapCfg.Map.IsLand(initShip.Pos.MX, initShip.Pos.MY) {
				t.Fatalf(
					"任务 %q 初始舰 %q 中心点落在陆格 (%d,%d)",
					mission, initShip.ShipName, initShip.Pos.MX, initShip.Pos.MY,
				)
			}
			if objUnit.HullLandOverlapSamples(
				md.MapCfg, initShip.Pos, initShip.Rotation, ship.Length,
			) > 0 {
				moored[mission] = append(moored[mission], initShip.ShipName)
			}
		}
	}
	// 珍珠港 1941 的码头泊位是有意贴着岸的，其余任务不应出现舰体压岸
	for mission, ships := range moored {
		if mission != "PearlHarbor1941" {
			t.Fatalf("任务 %q 出现非预期舰体压岸：%v", mission, ships)
		}
	}
	t.Logf("舰体压岸（系泊位）：%v", moored)
}

// torpedoOffsetFromAim 鱼雷相对瞄准线的角度偏移，归一到 (-180, 180]。
// 目标静止时提前量就是目标当前位置，而扇面是围绕出管位置旋转的，所以必须从
// 弹药的出管位置量，不能从舰体中心量（两者对目标的角度差可达几度）。
func torpedoOffsetFromAim(bullet *objBullet.Bullet, target *objUnit.BattleShip) float64 {
	aim := bullet.CurPos.Angle(target.CurPos)
	return math.Mod(bullet.CurPos.Angle(bullet.TargetPos)-aim+540, 360) - 180
}

// TestAllDestroyersHaveAntiSubWeapon 验证所有驱逐舰都至少挂载一种可攻击下潜潜艇的武器。
// 场景：2026-11-21 统一补充按国别的 5 发深弹架后，新增或改版驱逐舰若漏挂深弹，会在反潜遭遇战中只能挨打。
// 预期：ShipMap 中每个 type=destroyer 的模板 HasAntiSubWeapon=true，且 MaxToSubmergedRange≥2 格；
// 失败会列出缺失反潜能力的舰名，避免只凭初始化不报错就认为配置完整。
// 覆盖：遍历 AllShipNames 筛选驱逐舰（不依赖手写名单），断言反潜标记与 2 格射程下限，并检查至少命中 27 艘。
func TestAllDestroyersHaveAntiSubWeapon(t *testing.T) {
	checked := 0
	for _, name := range objUnit.AllShipNames {
		ship, ok := objUnit.ShipMap[name]
		if !ok || ship.Type != objUnit.ShipTypeDestroyer {
			continue
		}
		checked++
		if !ship.Weapon.HasAntiSubWeapon {
			t.Errorf("destroyer %s has no anti-submarine weapon", name)
		}
		if ship.Weapon.MaxToSubmergedRange < 2 {
			t.Errorf("destroyer %s anti-sub range = %v, want >= 2", name, ship.Weapon.MaxToSubmergedRange)
		}
	}
	if checked < 27 {
		t.Fatalf("checked %d destroyers, want at least 27", checked)
	}
}

// TestSubmarineTemplatesDefaultSubmerged 验证所有潜艇模板默认入场即水下。
// 场景：遍历 ShipMap 中 Type=ShipTypeSubmarine 的模板；水面开局必须在配置里显式写 surface。
// 预期：每艘潜艇 DiveState=DiveStateSubmerged，且至少加载到一艘潜艇；
// 失败意味着某艘潜艇未配置 submarine.defaultDiveState 而 ResolveDiveConfig 没有补成水下，或配置误写了 surface。
// 覆盖：按类型过滤全量模板计数，逐艘比较 DiveState 并在末尾检查 count>0。
func TestSubmarineTemplatesDefaultSubmerged(t *testing.T) {
	count := 0
	for name, ship := range objUnit.ShipMap {
		if ship.Type != objUnit.ShipTypeSubmarine {
			continue
		}
		count++
		if ship.Submarine.DiveState != objUnit.DiveStateSubmerged {
			t.Fatalf("submarine %s default dive state = %v, want submerged", name, ship.Submarine.DiveState)
		}
	}
	if count == 0 {
		t.Fatal("no submarine templates loaded")
	}
}

// TestAntiAircraftGunsAreAACapable 验证 AntiAircraftGuns 槽位里只能放真正能对空的炮。
// 场景：antiAircraft=false 的炮放进防空槽后不累计 MaxToPlaneRange，防空射击的类型判定也会跳过它，等于占着挂点却打不到飞机。
// 预期：遍历所有舰船模板的防空炮位，每门 gun.AntiAircraft 都必须为 true；失败会报出舰名与炮名。
// 覆盖：全量 ShipMap × Weapon.AntiAircraftGuns 双重循环，用 t.Errorf 汇总所有违规配置。
func TestAntiAircraftGunsAreAACapable(t *testing.T) {
	for name, ship := range objUnit.ShipMap {
		for _, gun := range ship.Weapon.AntiAircraftGuns {
			if !gun.AntiAircraft {
				t.Errorf("%s 的防空炮位配了不能对空的 %s", name, gun.Name)
			}
		}
	}
}

// TestAllUnitsHaveHistoricalStatus 验证全部舰船与飞机都显式标注合法的历史属性。
// 场景：图鉴新增史实 / 图纸 / 架空徽标，配置漏写或把 fictional 拼错会让徽标显示未知或默认成史实。
// 预期：ShipMap 与 PlaneMap 均非空，且每一项 Historical 都是三个受支持取值之一；失败时输出对象名与原始值。
// 覆盖：遍历初始化后的全量 ShipMap / PlaneMap，调用 HistoricalStatus.IsValid 并统计条目数。
func TestAllUnitsHaveHistoricalStatus(t *testing.T) {
	if len(objUnit.ShipMap) == 0 || len(objUnit.PlaneMap) == 0 {
		t.Fatal("ship or plane map is empty")
	}
	for name, ship := range objUnit.ShipMap {
		if !ship.Historical.IsValid() {
			t.Errorf("ship %s historical status = %q, want real/paper/fictional", name, ship.Historical)
		}
	}
	for name, plane := range objUnit.PlaneMap {
		if !plane.Historical.IsValid() {
			t.Errorf("plane %s historical status = %q, want real/paper/fictional", name, plane.Historical)
		}
	}
}

// TestEveryPlaneHasYear 验证全部飞机都配置了服役年份，供图鉴基础数据展示。
// 场景：planes.json5 曾漏掉 Fulmar 与 Swordfish 的 year，飞机卡片的年份行只能显示 --。
// 预期：PlaneMap 中每一架飞机的 Year 都大于 0；失败会列出缺失年份的机名。
// 覆盖：遍历初始化后的全量 PlaneMap，逐架断言 Year > 0。
func TestEveryPlaneHasYear(t *testing.T) {
	for name, plane := range objUnit.PlaneMap {
		if plane.Year <= 0 {
			t.Errorf("plane %s year = %d, want > 0", name, plane.Year)
		}
	}
}

// TestEveryConfiguredRocketHasDisplayImage 验证 bullets.json5 中每种火箭弹都能取到显示贴图。
// 场景：65 式 250mm 反潜火箭的贴图与刺猬弹同放在 depth_charges/250.png，若 GetImgOf 没有把
// 火箭深弹路由到深弹贴图，drawShotBullets 会画出红色 NotFount 占位图。
// 预期：遍历 BulletMap 的所有 rocket，GetImgOf 都不等于 NotFount。
// 覆盖：以配置驱动全量检查，普通火箭走 rockets/、反潜火箭走 depth_charges/，失败会打印弹药名与口径。
func TestEveryConfiguredRocketHasDisplayImage(t *testing.T) {
	for name, bullet := range objBullet.Map {
		if bullet.Type != objBullet.TypeRocket {
			continue
		}
		if img := objBullet.GetImgOf(bullet); img == bulletImg.NotFount {
			t.Fatalf("rocket %q diameter %d has no image asset", name, bullet.Diameter)
		}
	}
}

// TestEveryConfiguredShellHasImage 验证 bullets.json5 中每种炮弹都有对应口径素材。
// 场景：蒙特雷的 US/GB/254/1890 使用 254mm 口径，而 shellDiameters 曾漏登记 254，
// GetShell 会返回红色 NotFount 占位图；其他配置炮弹也可能后续新增类似口径。
// 预期：遍历 BulletMap 的所有 shell，GetShell(diameter) 都不等于 NotFount。
// 覆盖：以配置驱动全量口径检查，失败会直接打印弹药名与口径。
func TestEveryConfiguredShellHasImage(t *testing.T) {
	for name, bullet := range objBullet.Map {
		if bullet.Type != objBullet.TypeShell {
			continue
		}
		if img := bulletImg.GetShell(bullet.Diameter); img == bulletImg.NotFount {
			t.Fatalf("shell %q diameter %d has no image asset", name, bullet.Diameter)
		}
	}
}

// TestEveryConfiguredMissileHasDisplayImage 验证 bullets.json5 中每种导弹都能按型号名取到显示贴图。
// 场景：导弹贴图按弹药 name 末段（如 RIM-2D）匹配，不再按口径共用；若图片命名写错或漏放，
// drawShotBullets 会画出红色 NotFount 占位图。两个同口径但不同型号的导弹也必须各自有图。
// 预期：遍历 BulletMap 中 type=missile 的弹，GetMissile(bullet.Name) 都不等于 NotFount；
// 当前至少应命中 RIM-2D 的 RIM-2D.png。
// 覆盖：以配置驱动全量检查，失败会打印弹药名；并显式确认 RIM-2奥克兰号已加载。
func TestEveryConfiguredMissileHasDisplayImage(t *testing.T) {
	checked := 0
	for name, bullet := range objBullet.Map {
		if bullet.Type != objBullet.TypeMissile {
			continue
		}
		checked++
		if img := bulletImg.GetMissile(bullet.Name); img == bulletImg.NotFount {
			t.Fatalf("missile %q has no image asset", name)
		}
	}
	if checked == 0 {
		t.Fatal("no missile bullet configured")
	}
	if img := bulletImg.GetMissile("RIM-2D"); img == bulletImg.NotFount {
		t.Fatal("RIM-2D missile image is missing")
	}
}

// TestFiveInchMk12FiresAirburstShell 验证 Mk12 对空开火时写入近炸引信参数。
// 场景：单装 Mk12 全向射界，舰在 (10,10)、敌机在正东 5 格；旧配置无 proximity/blast，
// Gun.applyAirburst 会直接返回，炮弹只能直击命中。
// 预期：至少产出一枚炮弹，TargetObjType=plane、HasAirburst=true、proximity=0.20、blast=0.32；
// 失败意味着配置字段没有传到运行时炮弹，对空又退回直射判定。
// 覆盖：objUnit.NewGun 从 GunMap 复制 Mk12，再走 Gun.Fire 的 applyAirburst 分支。
func TestFiveInchMk12FiresAirburstShell(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	gun := objUnit.NewGun(
		"US/127/38/MK12", objUnit.WeaponMountPos{},
		objUnit.FiringArc{Start: 0, End: 360}, objUnit.FiringArc{Start: 0, End: 360},
	)
	ship := &objUnit.BattleShip{
		Uid: "shooter", CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	plane := &objUnit.Plane{
		Uid: "target", CurPos: objPos.NewR(15, 10), BelongPlayer: faction.ComputerAlpha,
	}

	bullets := gun.Fire(ship, plane)
	if len(bullets) == 0 {
		t.Fatal("Mk12 produced no shell when firing at a plane")
	}
	bt := bullets[0]
	if !bt.HasAirburst() {
		t.Fatalf("shell HasAirburst = false, radius=%v", bt.BlastRadius)
	}
	if math.Abs(bt.ProximityRadius-0.20) > 1e-9 {
		t.Fatalf("shell proximity = %v, want 0.20", bt.ProximityRadius)
	}
	if math.Abs(bt.BlastRadius-0.32) > 1e-9 {
		t.Fatalf("shell blast = %v, want 0.32", bt.BlastRadius)
	}
}

// TestASROCFiresAtSubmergedSubmarine 验证 ASROC 导弹发射器只对潜艇开火，且生成的导弹能命中水下目标。
// 场景：长滩的 ASROC 八联装对 5 格外的下潜潜艇；若按普通火箭处理，会因目标不是水面舰而拒射，
// 或生成的弹药 CanHitSubmerged=false，打中也不结算。
// 预期：Fire 返回 1 枚导弹，TargetUID 指向潜艇，弹药 CanHitSubmerged=true；
// 对同距离的水面舰 Fire 返回 0（纯反潜武器不朝水面舰倾泻）。
// 覆盖：NewMissileLauncher 从 MissileLauncherMap 复制 ASROC、MissileLauncher.Fire 的反潜分支、
// Bullet.CanHitSubmerged 与 Submerged 目标判定。
func TestASROCFiresAtSubmergedSubmarine(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	launcher := objUnit.NewMissileLauncher(
		"US/Mk16/8/ASROC", objUnit.WeaponMountPos{},
		objUnit.FiringArc{Start: 0, End: 360}, objUnit.FiringArc{Start: 0, End: 360},
		24,
	)
	shooter := &objUnit.BattleShip{
		Uid: "long_beach", CurHP: 16600, Length: 220, Width: 22,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	sub := &objUnit.BattleShip{
		Uid: "i_168", Type: objUnit.ShipTypeSubmarine, CurHP: 1000, Length: 100, Width: 8,
		CurPos: objPos.NewR(15, 10), BelongPlayer: faction.ComputerAlpha,
		Submarine: objUnit.SubmarineState{DiveState: objUnit.DiveStateSubmerged},
	}
	bullets := launcher.Fire(shooter, sub)
	if len(bullets) != 1 {
		t.Fatalf("ASROC fired %d missiles at submerged sub, want 1", len(bullets))
	}
	if bullets[0].TargetUID != sub.Uid {
		t.Fatalf("ASROC target = %q, want %q", bullets[0].TargetUID, sub.Uid)
	}
	if !bullets[0].CanHitSubmerged() {
		t.Fatal("ASROC bullet should be able to hit submerged submarines")
	}

	surface := &objUnit.BattleShip{
		Uid: "liberty", Type: objUnit.ShipTypeCargo, CurHP: 1000, Length: 100, Width: 14,
		CurPos: objPos.NewR(15, 10), BelongPlayer: faction.ComputerAlpha,
	}
	if got := launcher.Fire(shooter, surface); len(got) != 0 {
		t.Fatalf("ASROC fired %d missiles at a surface ship, want 0", len(got))
	}
}

// TestChaozhouAntiShipMissilesLaunchBroadside 验证潮州舰两座鹰击-83 从舷侧出管而不是朝舰艏直射。
// 场景：两座发射箱的射界是垂直舰体左右各 5°；曾经被改成前向大夹角，导致两发同向直飞，
// 目标在正前方时也看不出左右舷差别。目标放在舰艏正前方 10 格，两座各分到一个目标。
// 预期：FireAt 返回 2 枚反舰导弹，出管方向一个落在舰体右半侧、一个落在左半侧，
// 且两者离艏艉轴都不小于 45°，即确实按舷侧横向出管后再转向目标。
// 覆盖：用 ShipMap 的 chaozhou 模板 NewShip，直接调用 FireAt 的反舰分支，
// 按 Rotation 归一化后只断言左右侧归属与大体横向，不锁定具体角度数值。
func TestChaozhouAntiShipMissilesLaunchBroadside(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	gen := objUnit.NewShipUidGenerator(faction.HumanAlpha)
	shooter := objUnit.NewShip(gen, "chaozhou", objPos.NewR(20, 20), 0, faction.HumanAlpha)
	target := &objUnit.BattleShip{
		Uid: "target", Type: objUnit.ShipTypeDestroyer, CurHP: 5000, Length: 120, Width: 12,
		CurPos: objPos.NewR(30, 20), BelongPlayer: faction.ComputerAlpha,
	}
	// 目标在舰艏正前方时，两座发射架都只能夹到舷侧射界。
	shooter.CurRotation = shooter.CurPos.Angle(target.CurPos)
	bullets := shooter.FireAt(objUnit.FireTargets{
		AntiShipTargets: []objUnit.Hurtable{target, target},
	})
	if len(bullets) != 2 {
		t.Fatalf("chaozhou fired %d anti-ship missiles, want 2", len(bullets))
	}
	right, left := false, false
	for _, bt := range bullets {
		rel := math.Mod(bt.Rotation-shooter.CurRotation+720, 360)
		switch {
		case rel > 45 && rel < 135:
			right = true
		case rel > 225 && rel < 315:
			left = true
		}
	}
	if !right || !left {
		t.Fatalf("launch bearings right=%v left=%v, want one broadside to each side", right, left)
	}
}

// TestMissileDisplayNamesComeFromReferences 验证导弹展示名直接读 references 图鉴并跟随当前语言。
// 场景：ASROC 的中文必须显示“阿斯洛克”而不是型号 ID；RIM-8G 显示“黄铜骑士”；英文界面的苏/俄制导弹使用北约代号，弹药配置不维护展示名。
// 预期：切到 zh-Hans / en / ja 后 DisplayName 返回图鉴对应语言文案；图鉴里没有的名称返回空串，不再回退型号名。
// 覆盖：表驱动三种语言、五个英文北约代号映射（含 3M80/3M80EBR 的型号后缀）与一个 bullets.json5 不存在的名称，SetLanguage 后断言返回值，Cleanup 复位 zh-Hans。
func TestMissileDisplayNamesComeFromReferences(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(string(i18n.LanguageZhHans)) })

	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"US/MSL/1961/ASROC", i18n.LanguageZhHans, "阿斯洛克"},
		{"US/MSL/1961/ASROC", i18n.LanguageEnglish, "ASROC"},
		{"US/MSL/1961/ASROC", i18n.LanguageJapanese, "アスロック"},
		{"US/MSL/1959/RIM-8G", i18n.LanguageZhHans, "黄铜骑士"},
		{"US/MSL/1962/RIM-2D", i18n.LanguageZhHans, "小猎犬"},
		{"CN/MSL/1981/9M38", i18n.LanguageEnglish, "SA-N-7 Gadfly"},
		{"CN/MSL/2004/9M317", i18n.LanguageEnglish, "SA-N-12 Grizzly"},
		{"CN/MSL/2000/3M80", i18n.LanguageEnglish, "SS-N-22 Sunburn (3M80)"},
		{"CN/MSL/2000/3M80EBR", i18n.LanguageEnglish, "SS-N-22 Sunburn (3M80EBR)"},
		{"CN/MSL/2006/9M311", i18n.LanguageEnglish, "SA-N-11 Grison"},
		{"US/NOT/CONFIGURED", i18n.LanguageZhHans, ""},
	}
	for _, tc := range cases {
		i18n.SetLanguage(string(tc.lang))
		if got := objBullet.DisplayName(tc.name); got != tc.want {
			t.Fatalf("DisplayName(%q) in %s = %q, want %q", tc.name, tc.lang, got, tc.want)
		}
	}
}

// TestNamedTorpedoDisplayNamesComeFromReferences 验证具名鱼雷在界面中显示本地化型号名。
// 场景：Mk 48、53-65K、65-76 与 Mk 46 已配置为独立鱼雷弹药，单位面板按弹药名读取展示名。
// 预期：zh-Hans 显示中文型号名，en/ja/ru 显示对应语言名称，而不是空白或纯口径文本；
// 失败意味着具名鱼雷缺少图鉴条目，面板仍只能显示口径或空行。
// 覆盖：表驱动 zh-Hans、en、ja、ru 四种语言与四型弹药，逐项调用 DisplayName 比较。
func TestNamedTorpedoDisplayNamesComeFromReferences(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(string(i18n.LanguageZhHans)) })

	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"US/TB/533/1972/Mk48", i18n.LanguageZhHans, "Mk 48型鱼雷"},
		{"US/TB/533/1972/Mk48", i18n.LanguageEnglish, "Mk 48 Torpedo"},
		{"US/TB/324/1963/Mk46", i18n.LanguageEnglish, "Mk 46 Torpedo"},
		{"SU/TB/533/1969/53-65K", i18n.LanguageRussian, "53-65K"},
		{"SU/TB/650/1976/65-76", i18n.LanguageJapanese, "65-76 魚雷"},
	}
	for _, tc := range cases {
		i18n.SetLanguage(string(tc.lang))
		if got := objBullet.DisplayName(tc.name); got != tc.want {
			t.Fatalf("torpedo DisplayName(%q) in %s = %q, want %q", tc.name, tc.lang, got, tc.want)
		}
	}
}

// TestBulletDisplayNameOnlyLivesInReferences 验证弹药展示名只存在于 references 图鉴。
// 场景：展示名曾被允许写在 bullets.json5 的 displayNames 里，同一份名称要在弹药配置和图鉴各维护一遍；
// 现在只允许图鉴登记，弹药配置写回会静默失效，必须有测试拦住。
// 预期：bullets.json5 中任何条目都不含 displayNames；切到 zh-Hans/en/ja 查询仍能拿到图鉴里的
// “海红旗-10”“鹰击-83”“小猎犬”“UGM-27A ポラリス A-1”。
// 覆盖：解析 bullets.json5 全量断言无 displayNames，再按语言切换查询 DisplayName 比对图鉴文案。
func TestBulletDisplayNameOnlyLivesInReferences(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(string(i18n.LanguageZhHans)) })

	configDir := filepath.Join("..", "..", "..", "..", "configs")
	data, err := os.ReadFile(filepath.Join(configDir, "bullets.json5"))
	if err != nil {
		t.Fatalf("read bullets.json5: %v", err)
	}
	var configured []struct {
		Name         string            `json:"name"`
		Type         string            `json:"type"`
		DisplayNames map[string]string `json:"displayNames"`
	}
	if err := json5.Unmarshal(data, &configured); err != nil {
		t.Fatalf("parse bullets.json5: %v", err)
	}
	for _, b := range configured {
		if len(b.DisplayNames) != 0 {
			t.Fatalf("bullet %q still configures displayNames in bullets.json5", b.Name)
		}
	}
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"CN/MSL/2013/HQ-10", i18n.LanguageZhHans, "海红旗-10"},
		{"CN/MSL/2013/HQ-10", i18n.LanguageEnglish, "HQ-10"},
		{"CN/MSL/2004/YJ-83", i18n.LanguageZhHans, "鹰击-83"},
		{"CN/MSL/2004/YJ-83", i18n.LanguageEnglish, "YJ-83"},
		{"US/MSL/1962/RIM-2D", i18n.LanguageZhHans, "小猎犬"},
		{"US/MSL/1960/UGM-27A", i18n.LanguageJapanese, "UGM-27A ポラリス A-1"},
	}
	for _, tc := range cases {
		i18n.SetLanguage(string(tc.lang))
		if got := objBullet.DisplayName(tc.name); got != tc.want {
			t.Fatalf("DisplayName(%q) in %s = %q, want %q", tc.name, tc.lang, got, tc.want)
		}
	}
}

// TestMissilesDoNotConfigureCaliber 验证导弹配置不再写 diameter，型号就是唯一身份。
// 场景：VLS 之前导弹专架专用，口径对发射架和弹体都没有配置意义；旧配置把
// 340/720/420/324 这些口径塞进弹名和 diameter，既没有玩法作用，也容易误导。
// 预期：BulletMap 中所有 type=missile 的弹药 Diameter 都是 0；失败说明又给导弹
// 填了口径，应该改用 antiAirHitChance / proximityRadius / blastRadius 等导弹参数。
// 覆盖：遍历 BulletMap 的全部 missile，断言 Diameter==0，覆盖 RIM-2D/8G/ASROC/RAT。
func TestMissilesDoNotConfigureCaliber(t *testing.T) {
	for name, bullet := range objBullet.Map {
		if bullet.Type != objBullet.TypeMissile {
			continue
		}
		if bullet.Diameter != 0 {
			t.Fatalf("missile %q has diameter %d, want 0 (model-only)", name, bullet.Diameter)
		}
	}
}

// TestTorpedoFastReloadRoundsOverride 验证舰船挂载项可以覆盖发射管模板的快装轮数。
// 场景：同一型号九二式四联装在不同舰上可能有/没有次发装填装置；模板默认 1 轮，
// 挂载项写 0 应关闭快装，写 2 应允许两轮备雷，省略则沿用模板默认值。
// 预期：显式 0 → 0；显式 2 → 2；未配置 → 模板默认 1。
// 覆盖：直接调用 torpedoFastReloadRounds，构造 nil/0/2 三种 FastReloadRounds 指针。
func TestTorpedoFastReloadRoundsOverride(t *testing.T) {
	zero, two := 0, 2
	cases := []struct {
		name string
		md   objUnit.WeaponMetadata
		want int
	}{
		{
			name: "explicit zero",
			md:   objUnit.WeaponMetadata{Name: "JP/610/4/Type92Mod4", FastReloadRounds: &zero},
			want: 0,
		},
		{
			name: "explicit two",
			md:   objUnit.WeaponMetadata{Name: "JP/610/4/Type92Mod4", FastReloadRounds: &two},
			want: 2,
		},
		{
			name: "template default",
			md:   objUnit.WeaponMetadata{Name: "JP/610/4/Type92Mod4"},
			want: 1,
		},
	}
	for _, tc := range cases {
		if got := torpedoFastReloadRounds(tc.md); got != tc.want {
			t.Fatalf("%s fast rounds = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestAllMissilesHaveLaunchSpeedRamp 验证所有导弹都配置了必选的起飞速度段。
// 场景：bullets.json5 中任何 type: missile 条目漏写 launchSpeedRatio 或 accelerationTime，
// 都会让导弹一发射就是最高速，之前的起飞加速与到速分离逻辑全部失效。
// 预期：BulletMap 中所有导弹的 launchSpeedRatio 都在 (0,1)、accelerationTime 都为正，
// 且至少统计到一枚导弹；失败意味着仍有导弹可以没有加速阶段。
// 覆盖：遍历初始化后的全量导弹条目，断言两个必填字段并统计数量防止空集合通过。
func TestAllMissilesHaveLaunchSpeedRamp(t *testing.T) {
	count := 0
	for name, b := range objBullet.Map {
		if b.Type != objBullet.TypeMissile {
			continue
		}
		count++
		if b.LaunchSpeedRatio <= 0 || b.LaunchSpeedRatio >= 1 {
			t.Fatalf(
				"missile %q launchSpeedRatio = %v, want in (0,1)",
				name, b.LaunchSpeedRatio,
			)
		}
		if b.AccelerationTime <= 0 {
			t.Fatalf(
				"missile %q accelerationTime = %v, want > 0",
				name, b.AccelerationTime,
			)
		}
	}
	if count == 0 {
		t.Fatal("no missiles loaded from bullets.json5")
	}
}

// TestASROCTerminalTorpedoConfigured 验证 ASROC 配置了入水后的末端鱼雷。
// 场景：ASROC 是火箭助飞鱼雷，助推段分离后前段必须入水变成普通反潜鱼雷；
// 若 terminalTorpedo 漏写或引用错型号，实战里会继续按导弹飞完剩余航程。
// 预期：ASROC 的 terminalTorpedo 非空，指向 type=torpedo、antiSubmarine=true、
// diameter=324 的弹药，且 GetTorpedo(name, 324) 有贴图；失败说明末端鱼雷引用链断了。
// 覆盖：初始化后的 BulletMap 配置、末端鱼雷引用存在性、反潜标记、口径与贴图资源。
func TestASROCTerminalTorpedoConfigured(t *testing.T) {
	asroc := objBullet.Map["US/MSL/1961/ASROC"]
	if asroc == nil {
		t.Fatal("ASROC bullet not loaded")
	}
	if asroc.TerminalTorpedo == "" {
		t.Fatal("ASROC terminalTorpedo is empty; it would keep flying as a missile")
	}
	tpl := objBullet.Map[asroc.TerminalTorpedo]
	if tpl == nil {
		t.Fatalf("ASROC terminalTorpedo %q not loaded", asroc.TerminalTorpedo)
	}
	if tpl.Type != objBullet.TypeTorpedo || !tpl.AntiSubmarine {
		t.Fatalf(
			"ASROC terminalTorpedo %q = type %q antiSub %v, want anti-submarine torpedo",
			asroc.TerminalTorpedo, tpl.Type, tpl.AntiSubmarine,
		)
	}
	if tpl.Diameter != 324 {
		t.Fatalf("ASROC terminalTorpedo diameter = %d, want 324", tpl.Diameter)
	}
	if bulletImg.GetTorpedo(tpl.Name, tpl.Diameter) == bulletImg.NotFount {
		t.Fatalf("ASROC terminalTorpedo %dmm has no image asset", tpl.Diameter)
	}
}
