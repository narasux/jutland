package manager

import (
	"math"
	"testing"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestAaHitChanceCaliberTiers 验证舰对空命中率按弹药口径分三档，且 40/155/156mm 边界归属正确。
// 场景：固定 FlakVulnerability=1，比较 20mm、127mm、203mm，再逐个检查 40、41/127/155、156mm 的档位。
// 预期：20mm=1/5、127mm=1/9、203mm=1/14 且严格递减；40mm 仍小口径，41~155mm 中口径，156mm 起大口径。
// 覆盖：aaHitChance 的 ≤40/≤155/>155 分支与三个命中率常数，精确比较浮点值而不只比大小。
func TestAaHitChanceCaliberTiers(t *testing.T) {
	small := aaHitChance(20, 1)
	medium := aaHitChance(127, 1)
	large := aaHitChance(203, 1)

	if !(small > medium && medium > large) {
		t.Fatalf(
			"hit chance should decrease with caliber: small=%.4f medium=%.4f large=%.4f",
			small,
			medium,
			large,
		)
	}
	if small != 1.0/5 {
		t.Fatalf("small caliber (<=40mm) hit chance = %.4f, want %.4f", small, 1.0/5)
	}
	if medium != 1.0/9 {
		t.Fatalf("medium caliber (<=155mm) hit chance = %.4f, want %.4f", medium, 1.0/9)
	}
	if large != 1.0/14 {
		t.Fatalf("large caliber (>155mm) hit chance = %.4f, want %.4f", large, 1.0/14)
	}
	// 边界值：40mm 归小口径，155mm 归中口径，156mm 起归大口径。
	if aaHitChance(40, 1) != small {
		t.Fatal("40mm should use the small caliber tier")
	}
	for _, diameter := range []int{41, 127, 155} {
		if aaHitChance(diameter, 1) != medium {
			t.Fatalf("%dmm should use the medium caliber tier", diameter)
		}
	}
	if aaHitChance(156, 1) != large {
		t.Fatal("156mm should use the large caliber tier")
	}
}

// TestVTShellBlastFactorFallsOffWithDistance 验证舰射 VT 炮弹的破片命中系数随爆心距衰减。
// 场景：爆炸半径 0.32 格，取爆心 0、核心区 0.096（0.3×0.32）、核心区外 0.21、边缘 0.32，
// 以及半径外 0.4；VT 引信不能保证进入爆炸半径就必中，距离越远破片命中概率越低。
// 预期：爆心与核心区系数为 1；0.21 处介于 vtBlastEdgeFactor=0.35 与 1 之间且低于核心区；
// 边缘为 0.35；半径外仍返回边缘系数；失败意味着 VT 仍按全概率满伤结算，防空会重新变成必中弹幕。
// 覆盖：vtShellBlastFactor 的 distance<=0、t<=core、core<t<1、t>=1 四个分支。
func TestVTShellBlastFactorFallsOffWithDistance(t *testing.T) {
	const radius = 0.32
	if got := vtShellBlastFactor(0, radius); got != 1 {
		t.Fatalf("爆心系数 = %v, want 1", got)
	}
	if got := vtShellBlastFactor(radius*vtBlastCoreRatio, radius); got != 1 {
		t.Fatalf("核心区边缘系数 = %v, want 1", got)
	}
	mid := vtShellBlastFactor(0.21, radius)
	if !(mid > vtBlastEdgeFactor && mid < 1) {
		t.Fatalf("核心区外系数 = %v, want between %v and 1", mid, vtBlastEdgeFactor)
	}
	if got := vtShellBlastFactor(radius, radius); got != vtBlastEdgeFactor {
		t.Fatalf("爆炸边缘系数 = %v, want %v", got, vtBlastEdgeFactor)
	}
	if got := vtShellBlastFactor(radius*1.25, radius); got != vtBlastEdgeFactor {
		t.Fatalf("半径外系数 = %v, want %v", got, vtBlastEdgeFactor)
	}
}

// TestVTFragmentDamageFactorScalesWithVulnerability 验证 VT 破片伤害会计入飞机 FlakVulnerability。
// 场景：vtFragmentBaseVulnerability=0.35，取 Do217K 的 0.25、常规 1，以及 0 和负值；
// VT 近炸不能只对直射命中生效、对破片伤害完全无视机型防护。
// 预期：0.25 折算为 0.5125、1 折算为 1；0 与负数回退常规并按 1 计算。
// 覆盖：vtFragmentDamageFactor 的固定比例 + 缩放项，以及 vulnerability<=0 的兜底分支。
func TestVTFragmentDamageFactorScalesWithVulnerability(t *testing.T) {
	if got := vtFragmentDamageFactor(0.25); got != 0.5125 {
		t.Fatalf("0.25 vulnerability factor = %v, want 0.5125", got)
	}
	if got := vtFragmentDamageFactor(1); got != 1 {
		t.Fatalf("1.0 vulnerability factor = %v, want 1", got)
	}
	for _, vulnerability := range []float64{0, -0.5} {
		if got := vtFragmentDamageFactor(vulnerability); got != 1 {
			t.Fatalf("vulnerability %v should fall back to 1, got %v", vulnerability, got)
		}
	}
}

// TestAaHitChanceScalesWithVulnerability 验证命中率对飞机 FlakVulnerability 线性缩放，零值与负值回退常规。
// 场景：以 127mm、脆弱度 1 的 1/9 为基准，分别取 1/3、2、0、-0.5 计算 aaHitChance。
// 预期：1/3 精确等于 base/3，2 精确翻倍；0 与 -0.5 都回退成 base，避免手工构造实例永远打不中。
// 覆盖：aaHitChance 的 vulnerability<=0 兜底与 chance*vulnerability 乘法路径，逐值断言。
func TestAaHitChanceScalesWithVulnerability(t *testing.T) {
	base := aaHitChance(127, 1)

	if got := aaHitChance(127, 1.0/3); got != base/3 {
		t.Fatalf("vulnerability 1/3 hit chance = %.6f, want base/3 = %.6f", got, base/3)
	}
	if got := aaHitChance(127, 2); got != base*2 {
		t.Fatalf("vulnerability 2 hit chance = %.6f, want base*2 = %.6f", got, base*2)
	}
	for _, vulnerability := range []float64{0, -0.5} {
		if got := aaHitChance(127, vulnerability); got != base {
			t.Fatalf(
				"vulnerability %v should fall back to normal, got %.6f want %.6f",
				vulnerability, got, base,
			)
		}
	}
}

// TestAirToAirGunHitChanceUsesSpeedAdvantage 验证空战机炮对速度更高的目标会降低命中概率，并把极端差距钳制在下限。
// 场景：用 100、200、1000 km/h 的真实速度换算 MaxSpeed 后，分别计算射手快于目标、慢于目标、目标速度为零和极端速度差四种输入。
// 预期：快射手或目标速度为 0 时命中概率为 1；慢射手打 2 倍速目标时为 0.25；极端速度差钳制到 0.05；失败意味着速度差对机炮仍然没有意义。
// 覆盖：airToAirGunHitChance 的 shooter.MaxSpeed<=target.MaxSpeed、平方衰减、0.05 下限和零速度兜底分支。
func TestAirToAirGunHitChanceUsesSpeedAdvantage(t *testing.T) {
	slow := &objUnit.Plane{MaxSpeed: objUnit.PlaneSpeedKMHToInternal(100)}
	fast := &objUnit.Plane{MaxSpeed: objUnit.PlaneSpeedKMHToInternal(200)}
	veryFast := &objUnit.Plane{MaxSpeed: objUnit.PlaneSpeedKMHToInternal(1000)}

	if got := airToAirGunHitChance(fast, slow); got != 1 {
		t.Fatalf("fast shooter vs slow target hit chance = %v, want 1", got)
	}
	if got := airToAirGunHitChance(slow, fast); math.Abs(got-0.25) > 1e-9 {
		t.Fatalf("slow shooter vs 2x faster target hit chance = %v, want 0.25", got)
	}
	if got := airToAirGunHitChance(slow, veryFast); got != 0.05 {
		t.Fatalf("extreme speed gap hit chance = %v, want floor 0.05", got)
	}
	if got := airToAirGunHitChance(slow, &objUnit.Plane{}); got != 1 {
		t.Fatalf("target with zero max speed hit chance = %v, want 1", got)
	}
}
