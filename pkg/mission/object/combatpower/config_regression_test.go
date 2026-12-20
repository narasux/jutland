package combatpower_test

import (
	"testing"

	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	"github.com/narasux/jutland/pkg/mission/object/combatpower"
	// 注册初始化顺序，用真实 configs 校验战力结果。
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

const (
	// autocannonDiameter 视为“机炮”的最大口径。
	autocannonDiameter = 45
	// minCheckedShips 保证回归用例真的覆盖到成规模的舰船样本。
	minCheckedShips = 100
)

// TestAntiShipTopContributionIsNotAutocannon 验证机炮不会再主导对舰输出。
// 场景：遍历 objUnit.AllShipNames/ShipMap，只看仍有非机炮对舰手段（主炮、副炮、鱼雷、舰载机）的舰船；
// 口径 ≤45mm（autocannonDiameter）且能在 GunMap/BulletMap 中解析到弹丸的武器视为机炮。
// 预期：每艘入选舰的 AntiShipContributions[0] 都不是机炮；入选样本不得少于 100 艘（minCheckedShips）。
// 覆盖：按真实 configs 计算出的贡献排序第一项 + 样本量下限，防止机炮重新占据榜首。
func TestAntiShipTopContributionIsNotAutocannon(t *testing.T) {
	checked := 0
	for _, name := range objUnit.AllShipNames {
		ship := objUnit.ShipMap[name]
		if ship == nil {
			continue
		}
		contributions := ship.CombatPower.Details.AntiShipContributions
		if len(contributions) == 0 || !hasNonAutocannonContribution(contributions) {
			continue
		}
		checked++
		if top := contributions[0]; isAutocannon(top.Name) {
			t.Fatalf(
				"ship %s top anti-ship contribution is %s (%.1f): autocannon must not lead anti-ship output",
				name, top.Name, top.Value,
			)
		}
	}
	if checked < minCheckedShips {
		t.Fatalf("only %d ships checked, want at least %d", checked, minCheckedShips)
	}
}

// TestWaterDropAndSwordfishRamProfilesDifferInAntiAir 验证特殊撞击单位的撞机标记不会进入对舰/对空战力。
// 场景：waterdrop（1HP、水平/垂直免伤 100%）与 swordfish（100000HP、无减伤）都配置了
// 撞击（水滴 10000000、剑鱼 300000，均 2s 冷却、alwaysOn），但只有水滴 canHitPlanes=true。
// 预期：两舰的 Ram 标记保留且 CanHitPlanes 不同；但 AntiShip、AntiAir、Burst 均为 0，
// 三份贡献明细均不含 "Ram"；水滴生存值仍高于只有高 HP 的剑鱼。
// 覆盖：ShipMap 的 ram 配置位、CombatPower 对舰/对空/Burst 轴、三份贡献明细和 Survival 排序。
func TestWaterDropAndSwordfishRamProfilesDifferInAntiAir(t *testing.T) {
	waterdrop, swordfish := objUnit.ShipMap["waterdrop"], objUnit.ShipMap["swordfish"]
	if waterdrop == nil || swordfish == nil {
		t.Fatal("waterdrop or swordfish not found")
	}
	if !waterdrop.Ram.Enabled() || !swordfish.Ram.Enabled() {
		t.Fatalf("both special ships need ram enabled: %+v / %+v", waterdrop.Ram, swordfish.Ram)
	}
	if !waterdrop.Ram.AlwaysOn || !swordfish.Ram.AlwaysOn {
		t.Fatalf("special ram must ignore the game setting: %+v / %+v", waterdrop.Ram, swordfish.Ram)
	}
	if !waterdrop.Ram.CanHitPlanes || swordfish.Ram.CanHitPlanes {
		t.Fatalf("only waterdrop can ram planes: %+v / %+v", waterdrop.Ram, swordfish.Ram)
	}

	if waterdrop.CombatPower.AntiShip != 0 || waterdrop.CombatPower.AntiAir != 0 ||
		waterdrop.CombatPower.Burst != 0 {
		t.Fatalf("waterdrop ram must not enter firepower: %+v", waterdrop.CombatPower)
	}
	if swordfish.CombatPower.AntiShip != 0 || swordfish.CombatPower.AntiAir != 0 ||
		swordfish.CombatPower.Burst != 0 {
		t.Fatalf("swordfish ram must not enter firepower: %+v", swordfish.CombatPower)
	}
	for _, ship := range []*objUnit.BattleShip{waterdrop, swordfish} {
		for _, contributions := range [][]objUnit.CombatPowerContribution{
			ship.CombatPower.Details.AntiShipContributions,
			ship.CombatPower.Details.AntiAirContributions,
			ship.CombatPower.Details.BurstContributions,
		} {
			for _, contribution := range contributions {
				if contribution.Name == "Ram" {
					t.Fatalf("%s ram must not appear in combat-power contributions: %+v", ship.Name, contribution)
				}
			}
		}
	}
	if waterdrop.CombatPower.Survival <= swordfish.CombatPower.Survival {
		t.Fatalf(
			"invulnerable hull must keep higher survival: waterdrop = %+v, swordfish = %+v",
			waterdrop.CombatPower, swordfish.CombatPower,
		)
	}
}

func hasNonAutocannonContribution(contributions []objUnit.CombatPowerContribution) bool {
	for _, c := range contributions {
		if diameter := gunBulletDiameter(c.Name); diameter == 0 || diameter > autocannonDiameter {
			return true
		}
	}
	return false
}

func isAutocannon(gunName string) bool {
	diameter := gunBulletDiameter(gunName)
	return diameter > 0 && diameter <= autocannonDiameter
}

func gunBulletDiameter(gunName string) int {
	gun, ok := objUnit.GunMap[gunName]
	if !ok || gun == nil {
		return 0
	}
	bullet, ok := objBullet.Map[gun.BulletName]
	if !ok || bullet == nil {
		return 0
	}
	return bullet.Diameter
}

// TestModernChineseMainGunOutranksCIWS 验证现代中国驱护舰主炮的对舰贡献高于同舰全部机炮合计。
// 场景：逐条读取南昌、昆明、兰州、广州、漯河、湘潭、黄山 CombatPower.Details.AntiShipContributions。
// 预期：每艘舰的主炮名贡献都大于该舰口径 ≤45mm 机炮的贡献合计；失败说明主炮又被近防炮合计压过。
// 覆盖：按 GunMap 的弹丸口径分类汇总贡献，比较主炮合计与机炮合计，约束 7 艘现代中国驱护舰。
func TestModernChineseMainGunOutranksCIWS(t *testing.T) {
	for _, name := range []string{
		"nanchang", "kunming", "lanzhou", "guangzhou", "luohe", "xiangtan", "huangshan",
	} {
		ship := objUnit.ShipMap[name]
		if ship == nil {
			t.Fatalf("ship %q not found", name)
		}
		if len(ship.Weapon.MainGuns) == 0 {
			t.Fatalf("ship %q has no main guns", name)
		}
		contributions := ship.CombatPower.Details.AntiShipContributions
		byName := map[string]float64{}
		autocannon := 0.0
		for _, contribution := range contributions {
			byName[contribution.Name] += contribution.Value
			if isAutocannon(contribution.Name) {
				autocannon += contribution.Value
			}
		}
		mainGun := 0.0
		for _, gun := range ship.Weapon.MainGuns {
			mainGun += byName[gun.Name]
		}
		if mainGun <= autocannon {
			t.Fatalf(
				"ship %s main-gun anti-ship contribution %.1f must exceed CIWS total %.1f",
				name, mainGun, autocannon,
			)
		}
	}
}

// TestRamDoesNotEnterCombatPower 验证显式撞击与推导撞击都不会进入对舰/对空/爆发战力或贡献明细。
// 场景：ships.json5 中 yamato 已显式配置 ram（Derived=false）；再复制一份 yamato，
// 分别替换成 DefaultRamProfile 推导值（Derived=true）和零 ram，其余配置完全相同。
// 预期：三份 CombatPower 的贡献明细均不含 "Ram"，且 AntiShip、AntiAir、Burst、Total 相同；
// 失败说明撞击重新污染了火力估值或 AI 造价。
// 覆盖：显式、Derived=true、零 ram 三份副本，检查三份贡献列表的名称并比较四个战力字段。
func TestRamDoesNotEnterCombatPower(t *testing.T) {
	yamato := objUnit.ShipMap["yamato"]
	if yamato == nil {
		t.Fatal("yamato not found")
	}
	if yamato.Ram.Derived || yamato.Ram.Damage <= 0 {
		t.Fatalf("yamato should have explicit ram config: %+v", yamato.Ram)
	}
	hasRam := func(info objUnit.CombatPowerInfo) bool {
		for _, contributions := range [][]objUnit.CombatPowerContribution{
			info.Details.AntiShipContributions,
			info.Details.AntiAirContributions,
			info.Details.BurstContributions,
		} {
			for _, contribution := range contributions {
				if contribution.Name == "Ram" {
					return true
				}
			}
		}
		return false
	}
	if hasRam(yamato.CombatPower) {
		t.Fatal("explicit ram must not enter combat power")
	}

	derived := *yamato
	profile, ok := objUnit.DefaultRamProfile(
		derived.Type, derived.TotalHP,
		derived.HorizontalDamageReduction, derived.VerticalDamageReduction,
	)
	if !ok {
		t.Fatal("yamato type should have a derived ram profile")
	}
	derived.Ram = profile
	derivedPower := combatpower.CalculateShip(&derived, objUnit.PlaneMap, objBullet.Map)
	if hasRam(derivedPower) {
		t.Fatalf("derived ram must not enter combat power: %+v", derived.Ram)
	}
	zero := *yamato
	zero.Ram = objUnit.RamConfig{}
	zeroPower := combatpower.CalculateShip(&zero, objUnit.PlaneMap, objBullet.Map)
	for _, tc := range []struct {
		name  string
		power objUnit.CombatPowerInfo
	}{
		{"explicit", yamato.CombatPower},
		{"derived", derivedPower},
		{"zero", zeroPower},
	} {
		if tc.power.AntiShip != zeroPower.AntiShip || tc.power.AntiAir != zeroPower.AntiAir ||
			tc.power.Burst != zeroPower.Burst || tc.power.Total != zeroPower.Total {
			t.Fatalf("%s ram changed combat power: %+v, want %+v", tc.name, tc.power, zeroPower)
		}
	}
}
