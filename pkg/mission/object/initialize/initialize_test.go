package initialize

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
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
// 场景：遍历 AllShipNames 中有鱼雷的舰船，在艏/右舷/艉/左舷 0°、90°、180°、270° 四个方位向 0.4×射程处的 104m×11m 驱逐舰开火；旧实现按 (槽位-(管数-1)/2) 排扇形，porter 2×4 首发为 −12°/+1.71°、maury 右舷为 −12.03°/+0.8°，正中那根永远空缺。
// 预期：每轮齐射至少一根偏移 <1e-6° 压在瞄准线上，且所有偏移不超过 4.0°×ceil(齐射根数/2)；艏艉鱼雷管方向相反，也必须各自覆盖。
// 覆盖：对每个模板、每个方位调用 NewShip + Fire(target)，按射界筛选后逐根收集鱼雷偏移并断言。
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
// 场景：遍历 metadata.AllMissions() 的 InitShips，用 MapCfg.Map.IsLand 检查中心格，并用 HullLandOverlapSamples 采样舰体；与启动期 validateMissionShipPlacement 的硬校验保持一致。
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

// TestGuidedTorpedoConfig 验证两款制导鱼雷在配置中显式开启 pursuit 制导，普通鱼雷保持无制导。
// 场景：本期落地的 JP/TB/Kaiten/1944/Type1 与 US/TB/324/1957/Mk44 分别要求 120°/s、150°/s 转向；对照 US/TB/533/1935/Mk15 与 JP/TB/610/1933/Type93Mod1 不得被误加制导。
// 预期：两枚制导鱼雷存在且 IsGuided()、Guidance.Mode=GuidanceModePursuit、TurnRate 精确匹配；两枚普通鱼雷若存在则 IsGuided() 为 false。
// 覆盖：查 objBullet.Map 逐字段断言引导参数，再对普通鱼雷做反例检查。
func TestGuidedTorpedoConfig(t *testing.T) {
	guided := map[string]float64{
		"JP/TB/Kaiten/1944/Type1": 120,
		"US/TB/324/1957/Mk44":     150,
	}
	for name, wantTurnRate := range guided {
		bt := objBullet.Map[name]
		if bt == nil {
			t.Fatalf("bullet %q not found", name)
		}
		if !bt.IsGuided() {
			t.Fatalf("bullet %q is not guided", name)
		}
		if bt.Guidance.Mode != objBullet.GuidanceModePursuit {
			t.Fatalf("bullet %q mode = %q, want pursuit", name, bt.Guidance.Mode)
		}
		if bt.Guidance.TurnRate != wantTurnRate {
			t.Fatalf("bullet %q turnRate = %v, want %v", name, bt.Guidance.TurnRate, wantTurnRate)
		}
	}

	// 普通鱼雷不能被误加制导。
	for _, name := range []string{"US/TB/533/1935/Mk15", "JP/TB/610/1933/Type93Mod1"} {
		if bt := objBullet.Map[name]; bt != nil && bt.IsGuided() {
			t.Fatalf("bullet %q should stay unguided", name)
		}
	}
}

// TestASWWeaponRangesAfterScaling 验证反潜武器射程在初始化 ÷2 后落在拍板格数。
// 场景：美/英深弹架 2 格（4km）、日本 95 式 3 格（6km）、刺猬弹/RBU 4 格（8km）、Mk32 反潜鱼雷 8 格（16km）、长滩 ASROC 10 格（20km）。
// 预期：七艘代表舰的 MaxToSubmergedRange 精确等于 2/2/2/3/4/4/10，且 HasAntiSubWeapon=true；失败通常意味着配置公里数或初始化 Range/=2 换算被改错。
// 覆盖：表驱动查 ShipMap 模板，用 1e-9 容差比较射程并检查反潜标记。
func TestASWWeaponRangesAfterScaling(t *testing.T) {
	cases := []struct {
		ship string
		want float64
	}{
		{"gurkha", 2},      // 英 Mk VII 深弹架：配置 4 km
		{"porter", 2},      // 美 Mk 6 深弹架：配置 4 km
		{"hammann", 2},     // 同上
		{"shimakaze", 3},   // 日 95 式深弹架：配置 6 km
		{"johnston", 4},    // 美 Mk 10 刺猬弹：配置 8 km
		{"jiujiang", 4},    // RBU 反潜火箭：配置 8 km
		{"long_beach", 10}, // ASROC 反潜火箭：配置 20 km（比 Mk32 的 8 格更远）
	}
	for _, tc := range cases {
		ship, ok := objUnit.ShipMap[tc.ship]
		if !ok {
			t.Fatalf("ship template %s missing", tc.ship)
		}
		if math.Abs(ship.Weapon.MaxToSubmergedRange-tc.want) > 1e-9 {
			t.Fatalf("%s MaxToSubmergedRange = %v, want %v", tc.ship, ship.Weapon.MaxToSubmergedRange, tc.want)
		}
		if !ship.Weapon.HasAntiSubWeapon {
			t.Fatalf("%s should be flagged as anti-submarine capable", tc.ship)
		}
	}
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

// TestASWSalvoWeapons 验证反潜齐射只保留刺猬弹与日式 Y 炮，65 式反潜火箭改为逐发投放。
// 场景：65 式五管一度配置成同帧齐投，后按史实改为每枚间隔 1 秒逐发出管；刺猬弹 24 发与
// Y 炮双发仍需在一次发射动作中投出整轮弹药，配置漏写会让齐射退化成逐发。
// 预期：jiujiang 的最大 salvoSize=0（不齐射）；johnston/v/y 为 24；shimakaze/akitsukaze/kirizuki
// 为 2；且所有反潜火箭 salvoSize≤rocketCount。失败意味着 65 式又回到齐射，或齐射配置被改坏。
// 覆盖：从 ShipMap 取七艘代表舰，遍历 AntiSubmarine 火箭取最大 salvoSize 并逐舰断言。
func TestASWSalvoWeapons(t *testing.T) {
	cases := []struct {
		ship string
		want int
	}{
		{"jiujiang", 0},
		{"johnston", 24},
		{"v", 24},
		{"y", 24},
		{"shimakaze", 2},
		{"akitsukaze", 2},
		{"kirizuki", 2},
	}
	for _, tc := range cases {
		ship, ok := objUnit.ShipMap[tc.ship]
		if !ok {
			t.Fatalf("ship template %s missing", tc.ship)
		}
		got := 0
		for _, rocket := range ship.Weapon.Rockets {
			if rocket.AntiSubmarine && rocket.SalvoSize > got {
				got = rocket.SalvoSize
			}
			if rocket.SalvoSize > rocket.RocketCount {
				t.Errorf(
					"%s rocket %s salvoSize=%d > rocketCount=%d",
					tc.ship,
					rocket.Name,
					rocket.SalvoSize,
					rocket.RocketCount,
				)
			}
		}
		if got != tc.want {
			t.Errorf("%s max salvoSize = %d, want %d", tc.ship, got, tc.want)
		}
	}
}

// TestType65PacingAndDispersion 验证 65 式反潜火箭按 1 秒间隔逐发投放，且落点散布大于爆炸半径。
// 场景：65 式一度配置成同帧五连齐射、散布只有 40；散布半径小于爆炸半径时，落点无论怎么飘
// 都仍在杀伤圈内，表现为「几乎必中」。现在取 230 / 0.5 的组合，最远距离单发命中率约 50%。
// 预期：jiujiang 的 CN/250/5/Type65 满足 salvoSize<=1、shotInterval=1、rocketCount=5，
// 且最大有效射程（Range/2 格）处的散布半径大于 blastRadius。失败意味着又回到齐射，
// 或散布被调小到落点必然落在爆炸半径内（命中率回到 100%）。
// 覆盖：从 ShipMap["jiujiang"] 按名字取出该发射器，断言节奏、备弹数，并按
// bulletSpread/MapBlockSize*rangePercent 复算散布半径与 blastRadius 比较。
func TestType65PacingAndDispersion(t *testing.T) {
	ship, ok := objUnit.ShipMap["jiujiang"]
	if !ok {
		t.Fatal("ship template jiujiang missing")
	}
	var launcher *objUnit.RocketLauncher
	for _, rocket := range ship.Weapon.Rockets {
		if rocket.Name == "CN/250/5/Type65" {
			launcher = rocket
			break
		}
	}
	if launcher == nil {
		t.Fatal("jiujiang 应装备 CN/250/5/Type65")
	}
	if launcher.SalvoSize > 1 {
		t.Errorf("salvoSize = %d, want <= 1（65 式应按单发投放，不齐射）", launcher.SalvoSize)
	}
	if math.Abs(launcher.ShotInterval-1.0) > 1e-9 {
		t.Errorf("shotInterval = %v, want 1（每枚间隔 1 秒）", launcher.ShotInterval)
	}
	if launcher.RocketCount != 5 {
		t.Errorf("rocketCount = %d, want 5（一轮 5 发）", launcher.RocketCount)
	}
	// 最大有效交战距离按射程的一半估算，rangePercent 与 RocketLauncher.Fire 的算法一致。
	maxRangeCells := launcher.Range / 2
	rangePercent := maxRangeCells / launcher.Range
	spreadRadius := float64(launcher.BulletSpread) / constants.MapBlockSize * rangePercent
	if spreadRadius <= launcher.BlastRadius {
		t.Errorf(
			"spreadRadius = %.3f 格不应小于等于 blastRadius = %.3f 格（否则落点必然落在杀伤圈内）",
			spreadRadius, launcher.BlastRadius,
		)
	}
}

// TestLateWarDestroyersHaveExtraASW 验证 1943 年后驱逐舰比标准配置多一套反潜挂载。
// 场景：晚期美英驱逐舰常用双滚架，日本驱逐舰另配 Y 炮；若只保留单座 5 发架，晚期舰与早期舰的反潜爆发没有区别。
// 预期：Year>=1943 的驱逐舰至少 2 个 AntiSubmarine 火箭；日本舰至少一个 salvoSize=2 的 Y 炮，其他国家至少 2 座 /DC/5/ 滚架。
// 覆盖：遍历 ShipMap 筛出 8 艘晚期驱逐舰，统计反潜发射器、滚架数与 Y 炮齐射数，逐项断言。
func TestLateWarDestroyersHaveExtraASW(t *testing.T) {
	checked := 0
	for name, ship := range objUnit.ShipMap {
		if ship.Type != objUnit.ShipTypeDestroyer || ship.Year < 1943 {
			continue
		}
		checked++
		antiSub, dcRacks := 0, 0
		yGun := false
		for _, rocket := range ship.Weapon.Rockets {
			if !rocket.AntiSubmarine {
				continue
			}
			antiSub++
			if strings.Contains(rocket.Name, "/DC/5/") {
				dcRacks++
			}
			if rocket.SalvoSize == 2 {
				yGun = true
			}
		}
		if antiSub < 2 {
			t.Errorf("%s has %d anti-submarine launchers, want >= 2", name, antiSub)
		}
		if ship.Nation == objUnit.NationJP {
			if !yGun {
				t.Errorf("%s has no 2-round Y-gun salvo", name)
			}
		} else if dcRacks < 2 {
			t.Errorf("%s has %d five-round depth charge racks, want >= 2", name, dcRacks)
		}
	}
	if checked != 8 {
		t.Fatalf("checked %d late-war destroyers, want 8", checked)
	}
}

// TestSubmarineSubmergedSpeedMatchesHistory 验证三艘潜艇的水下航速符合历史实测值。
// 场景：2026-11-10 采用 Wikipedia 数据：VIIC（u_96）7.6 kn、I-168 8.2 kn、Nautilus 8.0 kn；配置用“水面航速 × submarine.submergedSpeedRatio”表达。
// 预期：MaxSpeed×ShipSpeedScale×Submarine.SubmergedSpeedRatio 还原出的节数与目标值误差 ≤0.1 kn，避免水下航速倍率被误改。
// 覆盖：表驱动查询 ShipMap，逐艘断言模板存在并按 0.1 容差比较。
func TestSubmarineSubmergedSpeedMatchesHistory(t *testing.T) {
	cases := []struct {
		ship string
		want float64
	}{
		{"u_96", 7.6},
		{"i_168", 8.2},
		{"uss_nautilus", 8.0},
	}
	for _, tc := range cases {
		ship, ok := objUnit.ShipMap[tc.ship]
		if !ok {
			t.Fatalf("ship template %s missing", tc.ship)
		}
		// MaxSpeed 初始化时已除以 ShipSpeedScale，这里还原成配置节数。
		kn := ship.MaxSpeed * objUnit.ShipSpeedScale * ship.Submarine.SubmergedSpeedRatio
		if math.Abs(kn-tc.want) > 0.1 {
			t.Fatalf("%s submerged speed = %.2f kn, want %.1f kn", tc.ship, kn, tc.want)
		}
	}
}

// TestSubmarineTemplatesDefaultSubmerged 验证所有潜艇模板默认入场即水下。
// 场景：遍历 ShipMap 中 Type=ShipTypeSubmarine 的模板；水面开局必须在配置里显式写 surface。
// 预期：每艘潜艇 DiveState=DiveStateSubmerged，且至少加载到一艘潜艇；失败意味着某艘潜艇未配置 submarine.defaultDiveState 而 ResolveDiveConfig 没有补成水下，或配置误写了 surface。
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

// TestSpecialPlanesUseDedicatedLongRangeOrdnance 验证彩蛋机 A/B 使用独立远距释放器且史实机射程不变。
// 场景：攻击机 A 的鱼雷、轰炸机 B 的炸弹原先复用 TBF-1/TBD-1-UK 的 US/AST/570/Mk13 与
// SBD-3/SB2C-4 的 US/BB/907/AN-M66；要提高 A/B 投放距离又不想顺带增强史实机，只能给它们
// 各挂一条 SE 专用释放器。若改回共用条，A/B 会退回 3 格 / 1.5 格投放；若直接改共用条，
// TBF-1 / SBD-3 会被一起增强。
// 预期：A 的 4 个鱼雷释放器都是 SE/AST/570/Mk13、Range=6、仍投 US/TB/570/1938/Mk13；
// B 的 4 个炸弹释放器都是 SE/BB/907/AN-M66、Range=4.5、仍投 US/BB/2000/907；
// TBF-1 的 US/AST/570/Mk13 与 SBD-3 的 US/BB/907/AN-M66 保持 3 与 1.5。
// 覆盖：从 PlaneMap 取 A/B/TBF-1/SBD-3，逐挂载断言 Name/Range/BulletName；失败输出实际三元组。
func TestSpecialPlanesUseDedicatedLongRangeOrdnance(t *testing.T) {
	plane := func(name string) *objUnit.Plane {
		t.Helper()
		p, ok := objUnit.PlaneMap[name]
		if !ok {
			t.Fatalf("plane %s missing from PlaneMap", name)
		}
		return p
	}
	findReleaser := func(releasers []*objUnit.Releaser, name string) *objUnit.Releaser {
		for _, r := range releasers {
			if r.Name == name {
				return r
			}
		}
		return nil
	}

	attackPlane := plane("A")
	if len(attackPlane.Weapon.Torpedoes) != 4 {
		t.Fatalf("A torpedoes = %d, want 4", len(attackPlane.Weapon.Torpedoes))
	}
	for _, torpedo := range attackPlane.Weapon.Torpedoes {
		if torpedo.Name != "SE/AST/570/Mk13" ||
			math.Abs(torpedo.Range-6) > 1e-9 ||
			torpedo.BulletName != "US/TB/570/1938/Mk13" {
			t.Errorf(
				"A torpedo = (%s, %.2f, %s), want (SE/AST/570/Mk13, 6.00, US/TB/570/1938/Mk13)",
				torpedo.Name, torpedo.Range, torpedo.BulletName,
			)
		}
	}

	bomber := plane("B")
	if len(bomber.Weapon.Bombs) != 4 {
		t.Fatalf("B bombs = %d, want 4", len(bomber.Weapon.Bombs))
	}
	for _, bomb := range bomber.Weapon.Bombs {
		if bomb.Name != "SE/BB/907/AN-M66" ||
			math.Abs(bomb.Range-4.5) > 1e-9 ||
			bomb.BulletName != "US/BB/2000/907" {
			t.Errorf(
				"B bomb = (%s, %.2f, %s), want (SE/BB/907/AN-M66, 4.50, US/BB/2000/907)",
				bomb.Name, bomb.Range, bomb.BulletName,
			)
		}
	}

	if shared := findReleaser(plane("TBF-1").Weapon.Torpedoes, "US/AST/570/Mk13"); shared == nil {
		t.Error("TBF-1 missing shared torpedo US/AST/570/Mk13")
	} else if math.Abs(shared.Range-3) > 1e-9 {
		t.Errorf("TBF-1 shared torpedo range = %.2f, want 3.00", shared.Range)
	}
	if shared := findReleaser(plane("SBD-3").Weapon.Bombs, "US/BB/907/AN-M66"); shared == nil {
		t.Error("SBD-3 missing shared bomb US/BB/907/AN-M66")
	} else if math.Abs(shared.Range-1.5) > 1e-9 {
		t.Errorf("SBD-3 shared bomb range = %.2f, want 1.50", shared.Range)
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

// TestType65ASWRocketKeepsRocketType 验证 65 式 250mm 反潜火箭保持火箭弹类型、250mm 口径和深弹贴图。
// 场景：该弹曾在反潜改造中被写成 type=depth_charge、diameter=300，导致 250mm 火箭按 300 磅深弹
// 绘制并套用大号水花；现在弹体按 rocket 飞行，但贴图与刺猬弹同放 depth_charges/。
// 预期：BulletMap 中 Type=TypeRocket、Diameter=250、CanHitSubmerged=true，GetImgOf 返回
// depth_charges/250 贴图；RocketLauncherMap 的 CN/250/5/Type65 仍指向该弹且 AntiSubmarine=true。
// 覆盖：读取初始化后的弹药与发射器全局映射，断言类型、口径、反潜能力、贴图路由与弹种引用。
func TestType65ASWRocketKeepsRocketType(t *testing.T) {
	bullet := objBullet.Map["CN/RB/250/1965/Type65"]
	if bullet == nil {
		t.Fatal("CN/RB/250/1965/Type65 missing from BulletMap")
	}
	if bullet.Type != objBullet.TypeRocket {
		t.Fatalf("Type65 bullet type = %q, want %q", bullet.Type, objBullet.TypeRocket)
	}
	if bullet.Diameter != 250 {
		t.Fatalf("Type65 bullet diameter = %d, want 250", bullet.Diameter)
	}
	if !bullet.CanHitSubmerged() {
		t.Fatal("Type65 ASW rocket should hit submerged submarines")
	}
	if img := objBullet.GetImgOf(bullet); img != bulletImg.GetDepthCharge(250) {
		t.Fatal("Type65 ASW rocket should reuse depth_charges/250.png with Hedgehog")
	}

	launcher := objUnit.RocketLauncherMap["CN/250/5/Type65"]
	if launcher == nil {
		t.Fatal("CN/250/5/Type65 missing from RocketLauncherMap")
	}
	if launcher.BulletName != "CN/RB/250/1965/Type65" {
		t.Fatalf("Type65 launcher bullet = %q, want CN/RB/250/1965/Type65", launcher.BulletName)
	}
	if !launcher.AntiSubmarine {
		t.Fatal("Type65 launcher should stay anti-submarine")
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

// TestFritzXGuidedBombConfig 验证 Fritz X 在配置中显式开启 pursuit 制导，普通水平炸弹保持无制导。
// 场景：Do 217 K-2 挂载的 GER/BB/1400/1943 是游戏里第一枚机载制导炸弹，转向率调低以保留规避窗口；对照 GER/BB/1800/1942 不得被误加制导。
// 预期：Fritz X 存在、弹径 852 且有对应贴图、IsGuided()、Guidance.Mode=GuidanceModePursuit、TurnRate=60、CriticalRate=0.30；Do217K 恰好挂 2 枚指向该弹、名为 GER/FritzX/1 的释放器，左右射界为前半球 [270,360]/[0,90]，投放间隔 5 秒；1800kg 炸弹若存在则 IsGuided() 为 false。
// 覆盖：查 objBullet.Map 逐字段断言弹径与制导参数，查 GetBomb 确认 852.png 已加载，遍历 PlaneMap["Do217K"].Weapon.Bombs 统计挂载，并用同国别普通炸弹做反例检查。
func TestFritzXGuidedBombConfig(t *testing.T) {
	bt := objBullet.Map["GER/BB/1400/1943"]
	if bt == nil {
		t.Fatal("bullet \"GER/BB/1400/1943\" not found")
	}
	if bt.Type != objBullet.TypeBomb {
		t.Fatalf("Fritz X type = %q, want bomb", bt.Type)
	}
	if bt.Diameter != 852 {
		t.Fatalf("Fritz X diameter = %d, want 852", bt.Diameter)
	}
	if img := bulletImg.GetBomb(bt.Diameter); img == bulletImg.NotFount {
		t.Fatal("Fritz X diameter 852 has no image asset")
	}
	if !bt.IsGuided() {
		t.Fatal("Fritz X is not guided")
	}
	if bt.Guidance.Mode != objBullet.GuidanceModePursuit {
		t.Fatalf("Fritz X mode = %q, want pursuit", bt.Guidance.Mode)
	}
	if bt.Guidance.TurnRate != 60 {
		t.Fatalf("Fritz X turnRate = %v, want 60", bt.Guidance.TurnRate)
	}
	if bt.CriticalRate != 0.30 {
		t.Fatalf("Fritz X criticalRate = %v, want 0.30", bt.CriticalRate)
	}

	plane := objUnit.PlaneMap["Do217K"]
	if plane == nil {
		t.Fatal("plane Do217K not found")
	}
	carried := 0
	for _, releaser := range plane.Weapon.Bombs {
		if releaser.BulletName != "GER/BB/1400/1943" {
			continue
		}
		carried++
		if releaser.Name != "GER/FritzX/1" {
			t.Fatalf("Do217K releaser name = %q, want GER/FritzX/1", releaser.Name)
		}
		if releaser.RightFiringArc.Start != 0 || releaser.RightFiringArc.End != 90 ||
			releaser.LeftFiringArc.Start != 270 || releaser.LeftFiringArc.End != 360 {
			t.Fatalf(
				"Do217K releaser arcs = right%v left%v, want right[0,90] left[270,360]",
				releaser.RightFiringArc, releaser.LeftFiringArc,
			)
		}
		if bullet := objBullet.Map[releaser.BulletName]; bullet == nil || !bullet.IsGuided() {
			t.Fatalf("Do217K releaser %q points to an unguided bullet", releaser.Name)
		}
	}
	if carried != 2 {
		t.Fatalf("Do217K carries %d Fritz X, want 2", carried)
	}
	if plane.Weapon.ReleaseInterval != 5.0 {
		t.Fatalf("Do217K releaseInterval = %v, want 5.0", plane.Weapon.ReleaseInterval)
	}

	if ordinary := objBullet.Map["GER/BB/1800/1942"]; ordinary != nil && ordinary.IsGuided() {
		t.Fatal("GER/BB/1800/1942 should stay unguided")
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

// TestLongBeachMountsTerrierAndTalosMissiles 验证长滩按俯视图挂 2 座 Mk10 小猎犬、1 座 Mk12 黄铜骑士
// 和 1 座 ASROC 反潜导弹，对空射程取防空导弹最大值，且黄铜骑士战斗部强于小猎犬。
// 场景：ships.json5 的 missiles 漏写、Talos 没进 MissileLauncherMap，或 MaxToPlaneRange 仍停在 18 时，
// 长滩在测试关里不会发射黄铜骑士，或者把它当小猎犬用。
// 预期：HasMissile=true、Missiles 长度 4、MaxToPlaneRange=28（Talos 56/2）、MaxToSubmergedRange=10；
// 对舰射程仍为 9；Mk10 反舰关闭、射程 18、双联装 2 发/15 秒；Mk12 反舰关闭、射程 28、2 发/15 秒；
// RIM-8G damage=220 > RIM-2D 的 120。
// 覆盖：读取 ShipMap["long_beach"]、MissileLauncherMap["US/Mk10/2/RIM-2D"] / ["US/Mk12/2/RIM-8G"]
// 与 BulletMap 的两种导弹模板。
func TestLongBeachMountsTerrierAndTalosMissiles(t *testing.T) {
	ship, ok := objUnit.ShipMap["long_beach"]
	if !ok {
		t.Fatal("long_beach missing from ShipMap")
	}
	if !ship.Weapon.HasMissile {
		t.Fatal("long_beach should be flagged as missile-capable")
	}
	if len(ship.Weapon.Missiles) != 4 {
		t.Fatalf("long_beach missile mounts = %d, want 4", len(ship.Weapon.Missiles))
	}
	if math.Abs(ship.Weapon.MaxToSubmergedRange-10) > 1e-9 {
		t.Fatalf("long_beach MaxToSubmergedRange = %v, want 10 (ASROC)", ship.Weapon.MaxToSubmergedRange)
	}
	if math.Abs(ship.Weapon.MaxToPlaneRange-28) > 1e-9 {
		t.Fatalf("long_beach MaxToPlaneRange = %v, want 28 (Talos Mk12)", ship.Weapon.MaxToPlaneRange)
	}
	if math.Abs(ship.Weapon.MaxToShipRange-9) > 1e-9 {
		t.Fatalf("long_beach MaxToShipRange = %v, want 9 (127mm main gun)", ship.Weapon.MaxToShipRange)
	}

	terrier, ok := objUnit.MissileLauncherMap["US/Mk10/2/RIM-2D"]
	if !ok {
		t.Fatal("US/Mk10/2/RIM-2D missing from MissileLauncherMap")
	}
	if !terrier.AntiAircraft || terrier.AntiShip {
		t.Fatalf("Mk10 antiAircraft=%t antiShip=%t, want anti-air only", terrier.AntiAircraft, terrier.AntiShip)
	}
	if math.Abs(terrier.Range-18) > 1e-9 {
		t.Fatalf("Mk10 range = %v, want 18", terrier.Range)
	}
	if math.Abs(terrier.BulletSpeed-0.25) > 1e-9 {
		t.Fatalf("Mk10 speed = %v, want 0.25", terrier.BulletSpeed)
	}
	if terrier.BulletCount != 2 || math.Abs(terrier.ReloadTime-15) > 1e-9 {
		t.Fatalf(
			"Mk10 magazine/reload = %d/%v, want 2/15",
			terrier.BulletCount, terrier.ReloadTime,
		)
	}

	talos, ok := objUnit.MissileLauncherMap["US/Mk12/2/RIM-8G"]
	if !ok {
		t.Fatal("US/Mk12/2/RIM-8G missing from MissileLauncherMap")
	}
	if !talos.AntiAircraft || talos.AntiShip {
		t.Fatalf("Mk12 antiAircraft=%t antiShip=%t, want anti-air only", talos.AntiAircraft, talos.AntiShip)
	}
	if math.Abs(talos.Range-28) > 1e-9 {
		t.Fatalf("Mk12 range = %v, want 28", talos.Range)
	}
	if talos.BulletCount != 2 || math.Abs(talos.ReloadTime-15) > 1e-9 {
		t.Fatalf(
			"Mk12 magazine/reload = %d/%v, want 2/15",
			talos.BulletCount, talos.ReloadTime,
		)
	}
	if math.Abs(talos.BulletSpeed-0.2125) > 1e-9 {
		t.Fatalf("Mk12 speed = %v, want 0.2125", talos.BulletSpeed)
	}

	terrierBullet := objBullet.Map["US/MSL/1962/RIM-2D"]
	talosBullet := objBullet.Map["US/MSL/1959/RIM-8G"]
	if talosBullet == nil || terrierBullet == nil {
		t.Fatal("RIM-2D / RIM-8G bullet template missing")
	}
	if talosBullet.Damage <= terrierBullet.Damage {
		t.Fatalf(
			"RIM-8G damage = %v, want > RIM-2D %v",
			talosBullet.Damage, terrierBullet.Damage,
		)
	}
}

// TestKentuckyBBGMountsAntiShipMissiles 验证肯塔基 1956 案按俯视图挂满 18 座导弹发射架。
// 场景：ships.json5 的 missiles 漏写、北极星发射架没进 MissileLauncherMap，或
// MaxToShipRange 仍停在主炮射程时，这艘拆光主炮的导弹战列舰在测试关里打不到远处目标。
// 预期：ShipMap 中存在 kentucky_bbg_1956，HasMissile=true、Missiles 共 18 座
// （4 座 Talos + 12 座 Tartar + 2 座北极星），MaxToPlaneRange=28（Talos 56/2），
// MaxToShipRange=1100（北极星 2200/2）；Tartar 射程 18.5、速度 0.155、只防空；
// 北极星射程 1100、速度 0.3、只反舰、单管 8 发备弹；两种弹的 damage 分别为 90 与 20000，
// 北极星还配置了 nuclear=true、blastRadius=3.0、turnRate=45；
// 北极星配置了 sections 两段，靠起飞速度段在到速时自动抛离；
// 起飞速度段 launchSpeedRatio=0.12、accelerationTime=3.3，离架后慢速爬升到巡航速度。
// 覆盖：读取初始化后的 ShipMap、MissileLauncherMap 与 BulletMap，逐座统计发射架类型。
func TestKentuckyBBGMountsAntiShipMissiles(t *testing.T) {
	ship, ok := objUnit.ShipMap["kentucky_bbg_1956"]
	if !ok {
		t.Fatal("kentucky_bbg_1956 missing from ShipMap")
	}
	if !ship.Weapon.HasMissile {
		t.Fatal("kentucky_bbg_1956 should be flagged as missile-capable")
	}
	if len(ship.Weapon.Missiles) != 18 {
		t.Fatalf("kentucky_bbg_1956 missile mounts = %d, want 18", len(ship.Weapon.Missiles))
	}
	if math.Abs(ship.Weapon.MaxToPlaneRange-28) > 1e-9 {
		t.Fatalf("MaxToPlaneRange = %v, want 28 (Talos 56/2)", ship.Weapon.MaxToPlaneRange)
	}
	if math.Abs(ship.Weapon.MaxToShipRange-1100) > 1e-9 {
		t.Fatalf("MaxToShipRange = %v, want 1100 (Polaris 2200/2)", ship.Weapon.MaxToShipRange)
	}

	talos, tartar, polaris := 0, 0, 0
	for _, mount := range ship.Weapon.Missiles {
		switch mount.Name {
		case "US/Mk12/2/RIM-8G":
			talos++
		case "US/Mk13/1/RIM-24":
			tartar++
		case "US/Polaris/1/UGM-27A":
			polaris++
		default:
			t.Fatalf("unexpected mount %q", mount.Name)
		}
	}
	if talos != 4 || tartar != 12 || polaris != 2 {
		t.Fatalf("mounts talos/tartar/polaris = %d/%d/%d, want 4/12/2", talos, tartar, polaris)
	}

	tartarMount, ok := objUnit.MissileLauncherMap["US/Mk13/1/RIM-24"]
	if !ok {
		t.Fatal("US/Mk13/1/RIM-24 missing from MissileLauncherMap")
	}
	if math.Abs(tartarMount.Range-18.5) > 1e-9 || math.Abs(tartarMount.BulletSpeed-0.155) > 1e-9 {
		t.Fatalf("Mk13 range/speed = %v/%v, want 18.5/0.155", tartarMount.Range, tartarMount.BulletSpeed)
	}
	if !tartarMount.AntiAircraft || tartarMount.AntiShip {
		t.Fatalf(
			"Mk13 antiAircraft=%t antiShip=%t, want anti-air only",
			tartarMount.AntiAircraft,
			tartarMount.AntiShip,
		)
	}

	polarisMount, ok := objUnit.MissileLauncherMap["US/Polaris/1/UGM-27A"]
	if !ok {
		t.Fatal("US/Polaris/1/UGM-27A missing from MissileLauncherMap")
	}
	if math.Abs(polarisMount.Range-1100) > 1e-9 || math.Abs(polarisMount.BulletSpeed-0.3) > 1e-9 {
		t.Fatalf("Polaris range/speed = %v/%v, want 1100/0.3", polarisMount.Range, polarisMount.BulletSpeed)
	}
	if polarisMount.AntiAircraft || !polarisMount.AntiShip {
		t.Fatalf(
			"Polaris antiAircraft=%t antiShip=%t, want anti-ship only",
			polarisMount.AntiAircraft, polarisMount.AntiShip,
		)
	}
	if polarisMount.BulletCount != 8 {
		t.Fatalf("Polaris magazine = %d, want 8", polarisMount.BulletCount)
	}

	if b := objBullet.Map["US/MSL/1962/RIM-24"]; b == nil || math.Abs(b.Damage-90) > 1e-9 {
		t.Fatalf("RIM-24 bullet damage missing or != 90")
	}
	polarisBullet := objBullet.Map["US/MSL/1960/UGM-27A"]
	if polarisBullet == nil || math.Abs(polarisBullet.Damage-20000) > 1e-9 {
		t.Fatalf("UGM-27A bullet damage missing or != 20000")
	}
	if !polarisBullet.Nuclear {
		t.Fatal("UGM-27A should be flagged as a nuclear warhead")
	}
	if math.Abs(polarisBullet.BlastRadius-3.0) > 1e-9 {
		t.Fatalf("UGM-27A blastRadius = %v, want 3.0", polarisBullet.BlastRadius)
	}
	if polarisBullet.Guidance == nil || math.Abs(polarisBullet.Guidance.TurnRate-45) > 1e-9 {
		t.Fatalf("UGM-27A guidance turnRate = %v, want 45", polarisBullet.Guidance)
	}
	if len(polarisBullet.Sections) != 2 || math.Abs(polarisBullet.Sections[0]+polarisBullet.Sections[1]-1) > 1e-9 {
		t.Fatalf("UGM-27A sections = %v, want two parts summing to 1", polarisBullet.Sections)
	}
	if math.Abs(polarisBullet.LaunchSpeedRatio-0.12) > 1e-9 ||
		math.Abs(polarisBullet.AccelerationTime-3.3) > 1e-9 {
		t.Fatalf(
			"UGM-27A launchSpeedRatio/accelerationTime = %v/%v, want 0.12/3.3",
			polarisBullet.LaunchSpeedRatio, polarisBullet.AccelerationTime,
		)
	}
}

// TestKentuckyBBGNuclearCost 验证核弹增强后肯塔基的造价与建造时间同步上浮 70%。
// 场景：北极星改为 3 格核爆、伤害 20000 后，若价格仍停在 1860/363，这艘纸面战列舰会明显超模。
// 预期：fundsCost=3162（1860×1.7）、timeCost=617（363×1.7 取整）。
// 覆盖：读取初始化后的 ShipMap["kentucky_bbg_1956"]，断言两个费用字段。
func TestKentuckyBBGNuclearCost(t *testing.T) {
	ship, ok := objUnit.ShipMap["kentucky_bbg_1956"]
	if !ok {
		t.Fatal("kentucky_bbg_1956 missing from ShipMap")
	}
	if ship.FundsCost != 3162 {
		t.Fatalf("kentucky_bbg_1956 fundsCost = %d, want 3162", ship.FundsCost)
	}
	if ship.TimeCost != 617 {
		t.Fatalf("kentucky_bbg_1956 timeCost = %d, want 617", ship.TimeCost)
	}
}

// TestFiveInchMk12HasVTProximityFuze 验证 5"/38 Mk12 单装/双装模板具备对空近炸参数。
// 场景：Mk12 一直是 antiAircraft=true 的高平两用炮，但缺 proximityRadius/blastRadius 时
// Gun.applyAirburst 直接返回，炮弹只能靠直接撞上机身命中，对空几乎打不中。
// 预期：两种模板都保留 antiAircraft=true，proximityRadius=0.20、blastRadius=0.32 且 blast > proximity；
// 失败意味着配置回退成直射命中，或者近炸半径写反。
// 覆盖：读取初始化后的 objUnit.GunMap，逐字段断言单装 US/127/38/MK12 与双装 US/127/38/2/MK12。
func TestFiveInchMk12HasVTProximityFuze(t *testing.T) {
	for _, name := range []string{"US/127/38/MK12", "US/127/38/2/MK12"} {
		t.Run(name, func(t *testing.T) {
			gun, ok := objUnit.GunMap[name]
			if !ok {
				t.Fatalf("%s missing from GunMap", name)
			}
			if !gun.AntiAircraft {
				t.Fatalf("%s antiAircraft = false, want true", name)
			}
			if math.Abs(gun.ProximityRadius-0.20) > 1e-9 {
				t.Fatalf("%s proximityRadius = %v, want 0.20", name, gun.ProximityRadius)
			}
			if math.Abs(gun.BlastRadius-0.32) > 1e-9 {
				t.Fatalf("%s blastRadius = %v, want 0.32", name, gun.BlastRadius)
			}
			if gun.BlastRadius <= gun.ProximityRadius {
				t.Fatalf(
					"%s blastRadius %v must exceed proximityRadius %v",
					name, gun.BlastRadius, gun.ProximityRadius,
				)
			}
		})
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
		"US/127/38/MK12", 0,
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

// TestLongBeachASROCMountAndSonar 验证长滩按俯视图挂 ASROC 八联装、声呐 9 格，
// 反潜射程 10 格，且 ASROC 只反潜不反舰。
// 场景：长滩是 1961 年核动力巡洋舰，声呐应强于二战驱逐舰（7 格）但不能超过
// 自身 ASROC 射程（10 格）；若仍套巡洋舰 4 格基数，反潜导弹还没看到潜艇就先进入射程。
// 预期：NewShip 后 SonarRange=9；Rockets 长度 1；MaxToSubmergedRange=10；
// HasAntiSubWeapon=true；ASROC 发射器 antiSubmarine=true、antiShip=false、Range=10；
// 弹药 CanHitSubmerged=true。
// 覆盖：ShipMap/NewShip 的声呐字段、Weapon.Rockets 与 MaxToSubmergedRange，
// RocketLauncherMap["US/Mk16/8/ASROC"] 及 BulletMap["US/RB/420/1961/ASROC"]。
func TestLongBeachASROCMountAndSonar(t *testing.T) {
	generator := objUnit.NewShipUidGenerator(faction.HumanAlpha)
	ship := objUnit.NewShip(
		generator, "long_beach", objPos.NewR(10, 10), 0, faction.HumanAlpha,
	)
	if math.Abs(ship.SonarRange()-9) > 1e-9 {
		t.Fatalf("long_beach sonar = %v, want 9", ship.SonarRange())
	}
	asrocMounts := 0
	for _, missile := range ship.Weapon.Missiles {
		if missile.AntiSubmarine {
			asrocMounts++
		}
	}
	if asrocMounts != 1 {
		t.Fatalf("long_beach ASROC missile mounts = %d, want 1", asrocMounts)
	}
	if math.Abs(ship.Weapon.MaxToSubmergedRange-10) > 1e-9 {
		t.Fatalf("long_beach MaxToSubmergedRange = %v, want 10", ship.Weapon.MaxToSubmergedRange)
	}
	if !ship.Weapon.HasAntiSubWeapon {
		t.Fatal("long_beach should be flagged as anti-submarine capable")
	}

	asroc, ok := objUnit.MissileLauncherMap["US/Mk16/8/ASROC"]
	if !ok {
		t.Fatal("US/Mk16/8/ASROC missing from MissileLauncherMap")
	}
	if !asroc.AntiSubmarine || asroc.AntiShip || asroc.AntiAircraft {
		t.Fatalf(
			"ASROC antiSub=%t antiShip=%t antiAir=%t, want anti-sub only",
			asroc.AntiSubmarine, asroc.AntiShip, asroc.AntiAircraft,
		)
	}
	if math.Abs(asroc.Range-10) > 1e-9 {
		t.Fatalf("ASROC range = %v, want 10", asroc.Range)
	}
	if asroc.BulletCount != 8 || asroc.ShotInterval <= 0 {
		t.Fatalf(
			"ASROC magazine = %d rounds / interval %v, want 8 / >0",
			asroc.BulletCount, asroc.ShotInterval,
		)
	}
	if math.Abs(asroc.BulletSpeed-0.07875) > 1e-9 {
		t.Fatalf("ASROC speed = %v, want 0.07875", asroc.BulletSpeed)
	}
	if math.Abs(asroc.ReloadTime-60) > 1e-9 {
		t.Fatalf("ASROC reload = %v, want 60", asroc.ReloadTime)
	}
	bullet := objBullet.Map["US/MSL/1961/ASROC"]
	if bullet == nil || bullet.Type != objBullet.TypeMissile || !bullet.CanHitSubmerged() {
		t.Fatal("ASROC should be a missile that can hit submerged submarines")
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
		"US/Mk16/8/ASROC", 0,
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

// TestMissileDisplayNamesComeFromConfig 验证导弹中文/英文/日文显示名来自 bullets.json5 的 displayNames，
// 不在战报代码里按型号写 if。
// 场景：ASROC 的中文必须显示“阿斯洛克”而不是型号代码；RIM-8G 显示“黄铜骑士”。
// 预期：ASROC 在 zh-Hans / en / ja 下分别为“阿斯洛克”/“ASROC”/“アスロック”；
// RIM-8G 在 zh-Hans 下为“黄铜骑士”；未配置语言回退 zh-Hans；未知弹药回退型号名。
// 覆盖：objBullet.DisplayName 的语言键查表、zh-Hans 回退与 ModelName 兜底。
func TestMissileDisplayNamesComeFromConfig(t *testing.T) {
	cases := []struct {
		name string
		lang string
		want string
	}{
		{"US/MSL/1961/ASROC", "zh-Hans", "阿斯洛克"},
		{"US/MSL/1961/ASROC", "en", "ASROC"},
		{"US/MSL/1961/ASROC", "ja", "アスロック"},
		{"US/MSL/1959/RIM-8G", "zh-Hans", "黄铜骑士"},
		{"US/MSL/1962/RIM-2D", "zh-Hans", "小猎犬"},
		{"US/MSL/1961/ASROC", "unknown-lang", "阿斯洛克"},
		{"US/NOT/CONFIGURED", "zh-Hans", "CONFIGURED"},
	}
	for _, tc := range cases {
		if got := objBullet.DisplayName(tc.name, tc.lang); got != tc.want {
			t.Fatalf("DisplayName(%q, %q) = %q, want %q", tc.name, tc.lang, got, tc.want)
		}
	}
}

// TestRATMissileConfig 验证 RAT 是早期反潜导弹，射程/威力低于 ASROC，且只反潜不反舰。
// 场景：奥克兰的 1x2 RAT 是 ASROC 前身；若沿用 10 格 / 900 伤害，会把早期实验武器
// 做成缩小版 ASROC，和史实/RAT-C 的短射程不符。
// 预期：US/MSL/1958/RAT 为 TypeMissile、antiSubmarine=true、damage=600；
// 发射器 antiSubmarine=true、antiShip/antiAircraft=false、Range=6、BulletSpeed=0.075；
// DisplayName= RAT，且 GetMissile("RAT") 有图。
// 覆盖：BulletMap、MissileLauncherMap、GetMissile 与 DisplayName 的配置断言。
func TestRATMissileConfig(t *testing.T) {
	bt := objBullet.Map["US/MSL/1958/RAT"]
	if bt == nil {
		t.Fatal("RAT bullet missing")
	}
	if bt.Type != objBullet.TypeMissile || !bt.CanHitSubmerged() {
		t.Fatalf("RAT type=%q canHitSub=%t, want missile anti-sub", bt.Type, bt.CanHitSubmerged())
	}
	if bt.Damage >= objBullet.Map["US/MSL/1961/ASROC"].Damage {
		t.Fatalf("RAT damage %v should be lower than ASROC", bt.Damage)
	}
	if display := objBullet.DisplayName(bt.Name, "zh-Hans"); display != "RAT" {
		t.Fatalf("RAT display = %q, want RAT", display)
	}
	if img := bulletImg.GetMissile("RAT"); img == bulletImg.NotFount {
		t.Fatal("RAT missile image is missing")
	}

	launcher := objUnit.MissileLauncherMap["US/Mk4/2/RAT"]
	if launcher == nil {
		t.Fatal("RAT launcher missing")
	}
	if !launcher.AntiSubmarine || launcher.AntiShip || launcher.AntiAircraft {
		t.Fatalf(
			"RAT antiSub=%t antiShip=%t antiAir=%t, want anti-sub only",
			launcher.AntiSubmarine, launcher.AntiShip, launcher.AntiAircraft,
		)
	}
	if math.Abs(launcher.Range-6) > 1e-9 {
		t.Fatalf("RAT range = %v, want 6", launcher.Range)
	}
	if math.Abs(launcher.BulletSpeed-0.075) > 1e-9 {
		t.Fatalf("RAT speed = %v, want 0.075", launcher.BulletSpeed)
	}
	if launcher.BulletCount != 2 || launcher.ShotInterval <= 0 {
		t.Fatalf(
			"RAT magazine = %d rounds / interval %v, want 2 / >0",
			launcher.BulletCount, launcher.ShotInterval,
		)
	}
	if math.Abs(launcher.ReloadTime-15) > 1e-9 {
		t.Fatalf("RAT reload = %v, want 15", launcher.ReloadTime)
	}
}

// TestOaklandWeapons 验证奥克兰（长滩级二号舰）按俯视图改为 2 门 5"/54 Mk18、2 座 Terrier + 1 座 RAT，
// 声呐 6 格与 RAT 6 格射程匹配。
// 场景：奥克兰是长滩级二号舰的架空命名，基于 1950 年代驱逐领舰方案，史实武备为 2x1 127mm/54 Mk18、2x2 RIM-2 Terrier、
// 1x2 RAT、2x3 324mm 鱼雷；若沿用 5"/38 或漏挂 RAT，游戏里既没有导弹也没有反潜弹。
// 预期：NewShip 后 MainGuns 长度 2 且都是 Mk18；Missiles 长度 3（2 Mk10 + 1 RAT）；
// Torpedoes 长度 2；SonarRange=6；MaxToSubmergedRange=8（RAT 6 / Mk32 8 取大）；HasAntiSubWeapon=true。
// 覆盖：ShipMap["oakland"] 与 GunMap/MissileLauncherMap 的挂载数量、型号和射程。
func TestOaklandWeapons(t *testing.T) {
	generator := objUnit.NewShipUidGenerator(faction.HumanAlpha)
	ship := objUnit.NewShip(
		generator, "oakland", objPos.NewR(10, 10), 0, faction.HumanAlpha,
	)
	if len(ship.Weapon.MainGuns) != 2 {
		t.Fatalf("D main guns = %d, want 2", len(ship.Weapon.MainGuns))
	}
	for _, gun := range ship.Weapon.MainGuns {
		if gun.Name != "US/127/54/MK18" {
			t.Fatalf("D main gun = %q, want US/127/54/MK18", gun.Name)
		}
	}
	if len(ship.Weapon.Missiles) != 3 {
		t.Fatalf("D missile mounts = %d, want 3", len(ship.Weapon.Missiles))
	}
	terriers, rats := 0, 0
	for _, missile := range ship.Weapon.Missiles {
		switch missile.Name {
		case "US/Mk10/2/RIM-2D":
			terriers++
		case "US/Mk4/2/RAT":
			rats++
		default:
			t.Fatalf("unexpected D missile mount %q", missile.Name)
		}
	}
	if terriers != 2 || rats != 1 {
		t.Fatalf("D Terrier/RAT = %d/%d, want 2/1", terriers, rats)
	}
	if len(ship.Weapon.Torpedoes) != 2 {
		t.Fatalf("D torpedo mounts = %d, want 2", len(ship.Weapon.Torpedoes))
	}
	if math.Abs(ship.SonarRange()-6) > 1e-9 {
		t.Fatalf("D sonar = %v, want 6", ship.SonarRange())
	}
	if math.Abs(ship.Weapon.MaxToSubmergedRange-8) > 1e-9 {
		t.Fatalf("D MaxToSubmergedRange = %v, want 8 (Mk32 torpedo)", ship.Weapon.MaxToSubmergedRange)
	}
	if !ship.Weapon.HasAntiSubWeapon {
		t.Fatal("D should be flagged as anti-submarine capable")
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

// TestTorpedoFastReloadAndMissileAmmoConfig 验证鱼雷快慢装填与导弹备弹配置按舰生效。
// 场景：日本 61cm 鱼雷管分为有次发装填装置（九二式一/二/四型、九〇式三型）和无快装能力
// （九二式三型重雷装、零式五连装岛风、纸面七连装）两类；长滩与奥克兰的导弹架需要有限弹库。
// 预期：九二式一/二/四型 70s 快装 + 140s 慢装 + 1 轮；九〇式 54/108 + 1 轮；
// 无快装型号 fastReloadTime=0、reloadTime=140；岛风/大井/秋津风实例 fastReloadRounds=0；
// 长滩 Terrier 合计 120、Talos 52、ASROC 24（八联装整架装填）；奥克兰 Terrier 合计 80、RAT 20。
// 覆盖：读取 TorpedoLauncherMap / ShipMap 的模板与实例字段，并按导弹型号汇总 AmmoLeft。
func TestTorpedoFastReloadAndMissileAmmoConfig(t *testing.T) {
	torpedoCases := []struct {
		name       string
		reloadTime float64
		fastTime   float64
		fastRounds int
	}{
		{name: "JP/610/4/Type92Mod1", reloadTime: 210, fastTime: 70, fastRounds: 1},
		{name: "JP/610/4/Type92Mod2", reloadTime: 210, fastTime: 70, fastRounds: 1},
		{name: "JP/610/4/Type92Mod4", reloadTime: 210, fastTime: 70, fastRounds: 1},
		{name: "JP/610/3/Type90Mod3", reloadTime: 162, fastTime: 54, fastRounds: 1},
		{name: "JP/610/4/Type92Mod3", reloadTime: 210, fastTime: 0, fastRounds: 0},
		{name: "JP/610/5/Type0Mod5", reloadTime: 210, fastTime: 0, fastRounds: 0},
		{name: "JP/610/7/Paper", reloadTime: 210, fastTime: 0, fastRounds: 0},
	}
	for _, tc := range torpedoCases {
		launcher, ok := objUnit.TorpedoLauncherMap[tc.name]
		if !ok {
			t.Fatalf("%s missing from TorpedoLauncherMap", tc.name)
		}
		if math.Abs(launcher.ReloadTime-tc.reloadTime) > 1e-9 ||
			math.Abs(launcher.FastReloadTime-tc.fastTime) > 1e-9 ||
			launcher.FastReloadRounds != tc.fastRounds {
			t.Fatalf(
				"%s reload/fast/rounds = %v/%v/%d, want %v/%v/%d",
				tc.name, launcher.ReloadTime, launcher.FastReloadTime, launcher.FastReloadRounds,
				tc.reloadTime, tc.fastTime, tc.fastRounds,
			)
		}
	}

	shipRounds := map[string]int{
		"yukikaze":   1,
		"atago":      1,
		"tone":       1,
		"shimakaze":  0,
		"ooi":        0,
		"akitsukaze": 0,
	}
	for shipName, want := range shipRounds {
		ship, ok := objUnit.ShipMap[shipName]
		if !ok {
			t.Fatalf("%s missing from ShipMap", shipName)
		}
		for _, launcher := range ship.Weapon.Torpedoes {
			if launcher.FastReloadRounds != want {
				t.Fatalf(
					"%s %s fast rounds = %d, want %d",
					shipName, launcher.Name, launcher.FastReloadRounds, want,
				)
			}
		}
	}

	missileCases := []struct {
		shipName string
		ammo     map[string]int
	}{
		{
			shipName: "long_beach",
			ammo: map[string]int{
				"US/Mk10/2/RIM-2D": 120,
				"US/Mk12/2/RIM-8G": 52,
				"US/Mk16/8/ASROC":  24,
			},
		},
		{
			shipName: "oakland",
			ammo: map[string]int{
				"US/Mk10/2/RIM-2D": 80,
				"US/Mk4/2/RAT":     20,
			},
		},
	}
	for _, tc := range missileCases {
		ship, ok := objUnit.ShipMap[tc.shipName]
		if !ok {
			t.Fatalf("%s missing from ShipMap", tc.shipName)
		}
		got := map[string]int{}
		for _, launcher := range ship.Weapon.Missiles {
			got[launcher.Name] += launcher.AmmoLeft()
		}
		for name, want := range tc.ammo {
			if got[name] != want {
				t.Fatalf("%s %s ammo = %d, want %d", tc.shipName, name, got[name], want)
			}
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
