// Package combatpower 根据单位初始化后的运行时参数计算静态战力。
package combatpower

import (
	"math"
	"sort"

	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

const (
	// 战力评估默认以 60 秒为观察窗口，既能覆盖飞机有限弹药，也能稳定折算持续火力。
	evaluationWindow = 60.0
	// 最小漏伤率下限：减伤接近 100% 时避免除零，并保证结果有限。
	minimumDamageRate = 0.001
	// invulnerableEHP 是完全免疫（水平与垂直减伤均为 100%）单位的有效生存值。
	// 这类单位在 HurtBy 中承受的实际伤害恒为 0，HP 已无法表达其生存能力；
	// 若继续按 HP / 最小漏伤率计算，1 HP 的水滴只能得到 1000，雷达生存轴反而低于普通坦克，
	// 因此改用一个固定的最高档数值。
	invulnerableEHP = 10_000_000
	// 航母航空战力不按满值直接相加，保留 0.7 的折扣是为了避免航空编队把舰体价值完全淹没。
	aviationFactor = 0.7
	// 飞机图鉴统一按 10 架标准编队评估，减少单机小数在过早取整时的信息损失。
	planeFormationSize = 10
	// 舰炮配置以现实公里数填写，初始化时按非线性曲线折算成运行时距离；
	// 展示公里数必须走 unit.RangeCellsToKM 还原，不能再用固定倍率。
	// 飞机内部航程乘这个系数还原成投送距离 km，与 unit.PlaneRangeDisplayScale 同步。
	planeProjectionKilometersPerMapUnit = objUnit.PlaneRangeDisplayScale
	// 对舰口径效能以 127mm 为满值基准：这个口径以上才谈得上稳定破坏舰体结构。
	caliberReference = 127.0
	// 口径效能衰减指数，使 25mm 机炮约 0.03、40mm 约 0.08、76mm 约 0.32、100mm 约 0.59。
	caliberExponent = 2.2
	// 口径效能下限，保证极小口径仍有可比较的近距离压制价值，不会被完全抹平。
	caliberFloor = 0.02
)

type powerAccumulator struct {
	// powerAccumulator 负责把多门炮、多组挂载和多种武器来源汇总成统一的 DPS / 爆发池。
	// 这样可以在最后一步统一换算成战力，避免不同武器在中途各自 round 造成误差放大。
	antiShipDPS        float64
	antiAirDPS         float64
	burstShip          float64
	burstAir           float64
	maxProjectionRange float64
	antiShip           map[string]float64
	antiAir            map[string]float64
	burstToShip        map[string]float64
	burstToAir         map[string]float64
}

func newPowerAccumulator() *powerAccumulator {
	return &powerAccumulator{
		antiShip:    map[string]float64{},
		antiAir:     map[string]float64{},
		burstToShip: map[string]float64{},
		burstToAir:  map[string]float64{},
	}
}

// CalculatePlane 计算飞机标准编队的静态战力。
// 这里输入的是已经完成资源解析的运行时对象，所以不需要再回头查配置或做额外初始化。
func CalculatePlane(plane *objUnit.Plane, bullets map[string]*objBullet.Bullet) objUnit.CombatPowerInfo {
	if plane == nil {
		return objUnit.CombatPowerInfo{}
	}

	acc := newPowerAccumulator()
	for _, gun := range plane.Weapon.Guns {
		if gun.AntiShip {
			effectiveness := gunEffectiveness(gun, bullets, false, true)
			acc.addAntiShip(gun.Name, gunDPS(gun, bullets)*effectiveness, gunBurst(gun, bullets)*effectiveness)
		}
		if gun.AntiAircraft {
			effectiveness := gunEffectiveness(gun, bullets, true, true)
			acc.addAntiAir(gun.Name, gunDPS(gun, bullets)*effectiveness, gunBurst(gun, bullets)*effectiveness)
		}
	}
	for _, releaser := range plane.Weapon.Bombs {
		// 反潜深弹只伤潜艇，不计入对舰战力，避免图鉴虚高。
		if releaser.AntiSubmarine {
			continue
		}
		effectiveness := weaponEffectiveness(
			0.55, 0, releaser.Range, releaser.LeftFiringArc, releaser.RightFiringArc, false,
		)
		acc.addAntiShip(
			releaser.Name, releaserDPS(releaser, bullets)*effectiveness,
			releaserBurst(releaser, bullets)*effectiveness,
		)
	}
	for _, releaser := range plane.Weapon.Torpedoes {
		// 轻型反潜鱼雷只对潜艇有效，不并入飞机的对舰战力。
		if releaser.AntiSubmarine {
			continue
		}
		effectiveness := weaponEffectiveness(
			0.35, 0, releaser.Range, releaser.LeftFiringArc, releaser.RightFiringArc, false,
		)
		acc.addAntiShip(
			releaser.Name, releaserDPS(releaser, bullets)*effectiveness,
			releaserBurst(releaser, bullets)*effectiveness,
		)
	}
	for _, rocket := range plane.Weapon.Rockets {
		dps := planeRocketDPS(rocket, bullets)
		if rocket.AntiShip {
			effectiveness := weaponEffectiveness(
				0.45, rocket.BulletSpread, rocket.Range,
				rocket.LeftFiringArc, rocket.RightFiringArc, false,
			)
			acc.addAntiShip(rocket.Name, dps*effectiveness, planeRocketBurst(rocket, bullets)*effectiveness)
		}
		if rocket.AntiAircraft {
			effectiveness := weaponEffectiveness(
				0.50, rocket.BulletSpread, rocket.Range,
				rocket.LeftFiringArc, rocket.RightFiringArc, true,
			)
			acc.addAntiAir(rocket.Name, dps*effectiveness, planeRocketBurst(rocket, bullets)*effectiveness)
		}
	}
	for _, missile := range plane.Weapon.Missiles {
		if missile == nil {
			continue
		}
		antiShipDamage, antiAirDamage := planeMissileLoadedDamage(missile, bullets)
		if missile.AntiShip && antiShipDamage > 0 {
			effectiveness := weaponEffectiveness(
				0.55, 0, missile.MaxAntiShipRange(),
				missile.LeftFiringArc, missile.RightFiringArc, false,
			)
			acc.addAntiShip(
				missile.Name,
				antiShipDamage/evaluationWindow*effectiveness,
				antiShipDamage*effectiveness,
			)
		}
		if missile.AntiAircraft && antiAirDamage > 0 {
			effectiveness := weaponEffectiveness(
				0.65, 0, missile.MaxAntiAircraftRange(),
				missile.LeftFiringArc, missile.RightFiringArc, true,
			)
			acc.addAntiAir(
				missile.Name,
				antiAirDamage/evaluationWindow*effectiveness,
				antiAirDamage*effectiveness,
			)
		}
	}

	// 战斗机继续只计对空；其他机种按实际武器标记同时保留对舰和对空能力。
	// 该规则只影响图鉴战力，不改动实战目标选择、AI 或伤害逻辑。
	if plane.AttackObjType() == object.TypePlane {
		acc.clearAntiShip()
	}

	ehp := planeEHP(plane)
	mobility := planeMobility(plane)
	result := buildPowerInfo(ehp, mobility, plane.Range, planeFormationSize, acc)
	result.Details.MaxProjectionDistanceKM = plane.Range * planeProjectionKilometersPerMapUnit
	return result
}

// CalculateShip 计算舰船本体以及满编舰载机贡献后的静态战力。
// 舰体和舰载机分别先算，再在这里汇总，是为了保留“舰体价值”和“航空价值”的拆分结果。
func CalculateShip(
	ship *objUnit.BattleShip,
	planes map[string]*objUnit.Plane,
	bullets map[string]*objBullet.Bullet,
) objUnit.CombatPowerInfo {
	if ship == nil {
		return objUnit.CombatPowerInfo{}
	}

	acc := newPowerAccumulator()
	// 反潜火力单独统计：只对下潜潜艇有效，不参与综合战力
	antiSubDPS := 0.0
	for _, guns := range [][]*objUnit.Gun{
		ship.Weapon.MainGuns, ship.Weapon.SecondaryGuns, ship.Weapon.AntiAircraftGuns,
	} {
		for _, gun := range guns {
			if gun.AntiShip {
				effectiveness := gunEffectiveness(gun, bullets, false, false)
				acc.addAntiShip(gun.Name, gunDPS(gun, bullets)*effectiveness, gunBurst(gun, bullets)*effectiveness)
			}
			if gun.AntiAircraft {
				effectiveness := gunEffectiveness(gun, bullets, true, false)
				acc.addAntiAir(gun.Name, gunDPS(gun, bullets)*effectiveness, gunBurst(gun, bullets)*effectiveness)
			}
			acc.maxProjectionRange = max(acc.maxProjectionRange, gun.Range)
		}
	}
	for _, torpedo := range ship.Weapon.Torpedoes {
		effectiveness := weaponEffectiveness(
			0.35, 0, torpedo.Range, torpedo.LeftFiringArc, torpedo.RightFiringArc, false,
		)
		acc.addAntiShip(
			torpedo.Name, torpedoDPS(torpedo, bullets)*effectiveness,
			torpedoBurst(torpedo, bullets)*effectiveness,
		)
		acc.maxProjectionRange = max(acc.maxProjectionRange, torpedo.Range)
		if torpedo.SubmarineLaunched {
			antiSubDPS += torpedoDPS(torpedo, bullets) * effectiveness
		}
	}
	for _, rocket := range ship.Weapon.Rockets {
		dps := shipRocketDPS(rocket, bullets)
		if rocket.AntiShip {
			effectiveness := weaponEffectiveness(
				0.45, rocket.BulletSpread, rocket.Range,
				rocket.LeftFiringArc, rocket.RightFiringArc, false,
			)
			acc.addAntiShip(rocket.Name, dps*effectiveness, shipRocketBurst(rocket, bullets)*effectiveness)
		}
		if rocket.AntiAircraft {
			effectiveness := weaponEffectiveness(
				0.50, rocket.BulletSpread, rocket.Range,
				rocket.LeftFiringArc, rocket.RightFiringArc, true,
			)
			acc.addAntiAir(rocket.Name, dps*effectiveness, shipRocketBurst(rocket, bullets)*effectiveness)
		}
		if rocket.AntiSubmarine {
			effectiveness := weaponEffectiveness(
				0.45, rocket.BulletSpread, rocket.Range,
				rocket.LeftFiringArc, rocket.RightFiringArc, false,
			)
			antiSubDPS += dps * effectiveness
		}
		acc.maxProjectionRange = max(acc.maxProjectionRange, rocket.Range)
	}
	for _, missile := range ship.Weapon.Missiles {
		if missile == nil || missile.ReloadTime <= 0 {
			continue
		}
		// 一个弹仓的导弹全部打完后才进入 ReloadTime 装填；连射阶段还要计入弹间间隔。
		cells := missile.MagazineSize()
		if cells <= 0 {
			continue
		}
		cycle := missile.ReloadTime + float64(cells-1)*missile.ShotInterval
		if cycle <= 0 {
			continue
		}
		// 混装弹仓按弹种用途分别累计整仓伤害，避免把反潜弹或反舰弹的平均伤害算到对空轴上。
		antiShipDamage, antiAirDamage := 0.0, 0.0
		if len(missile.Loadout) > 0 {
			for _, ammo := range missile.Loadout {
				damage := float64(ammo.Count) * expectedDamage(ammo.BulletName, bullets)
				if ammo.AntiShip {
					antiShipDamage += damage
				}
				if ammo.AntiAircraft {
					antiAirDamage += damage
				}
			}
		} else {
			damage := float64(cells) * expectedDamage(missile.BulletName, bullets)
			if missile.AntiShip {
				antiShipDamage = damage
			}
			if missile.AntiAircraft {
				antiAirDamage = damage
			}
		}
		// 对空导弹不靠弹幕覆盖，命中率按制导成功率估；一发起效，故命中率高于高炮。
		if missile.AntiAircraft && antiAirDamage > 0 {
			effectiveness := weaponEffectiveness(
				0.65, 0, missile.MaxAntiAircraftRange(), missile.LeftFiringArc, missile.RightFiringArc, true,
			)
			acc.addAntiAir(
				missile.Name, antiAirDamage/cycle*effectiveness, antiAirDamage*effectiveness,
			)
		}
		if missile.AntiShip && antiShipDamage > 0 {
			effectiveness := weaponEffectiveness(
				0.55, 0, missile.MaxAntiShipRange(), missile.LeftFiringArc, missile.RightFiringArc, false,
			)
			acc.addAntiShip(
				missile.Name, antiShipDamage/cycle*effectiveness, antiShipDamage*effectiveness,
			)
		}
		acc.maxProjectionRange = max(acc.maxProjectionRange, missile.Range)
	}

	hull := buildPowerInfo(shipEHP(ship), shipMobility(ship), acc.maxProjectionRange, 1, acc)
	hull.Details.MaxProjectionDistanceKM = objUnit.RangeCellsToKM(acc.maxProjectionRange)
	hull.Details.AntiSubDPS = antiSubDPS
	result := hull
	result.Hull = hull.Total

	// 航空贡献拆成两套口径：对舰 / 对空轴吃舰载机的火力值，
	// 综合战力吃舰载机的威胁分量，保持“综合含生存、火力轴不含生存”的一致口径。
	aviationAntiShip, aviationAntiAir := 0.0, 0.0
	aviationThreatShip, aviationThreatAir := 0.0, 0.0
	for _, group := range ship.Aircraft.Groups {
		plane, ok := planes[group.Name]
		if !ok || plane == nil || group.MaxCount <= 0 {
			continue
		}
		count := float64(group.MaxCount)
		formationSize := float64(max(1, plane.CombatPower.FormationSize))
		aircraftFactor := count / formationSize * aviationFactor
		aviationAntiShip += float64(plane.CombatPower.AntiShip) * aircraftFactor
		aviationAntiAir += float64(plane.CombatPower.AntiAir) * aircraftFactor
		aviationThreatShip += plane.CombatPower.Details.AntiShipThreat * aircraftFactor
		aviationThreatAir += plane.CombatPower.Details.AntiAirThreat * aircraftFactor
		result.Details.AntiShipDPS += plane.CombatPower.Details.AntiShipDPS * aircraftFactor
		result.Details.AntiAirDPS += plane.CombatPower.Details.AntiAirDPS * aircraftFactor
		result.Details.BurstDamage += plane.CombatPower.Details.BurstDamage * aircraftFactor
		// 航母/两栖舰的舰载机是主要投送手段：先把飞机运行时航程换算成公里，
		// 再用同一条非线性曲线折回舰船投送尺度，避免把飞机尺度直接混进舰炮尺度。
		// 非航母舰艇挂载侦察机时仍只取自身武器射程，避免侦察机航程虚高舰船费用。
		if ship.Type.IsCarrierLike() {
			planeDistanceKM := plane.Range * planeProjectionKilometersPerMapUnit
			if planeDistanceKM > result.Details.MaxProjectionDistanceKM {
				result.Details.MaxProjectionDistanceKM = planeDistanceKM
				result.Details.MaxProjectionRange = objUnit.RangeKMToCells(planeDistanceKM)
			}
		}
		addSortedContribution(
			&result.Details.AntiShipContributions, plane.Name, group.MaxCount,
			plane.CombatPower.Details.AntiShipDPS*aircraftFactor,
		)
		addSortedContribution(
			&result.Details.AntiAirContributions, plane.Name, group.MaxCount,
			plane.CombatPower.Details.AntiAirDPS*aircraftFactor,
		)
		addSortedContribution(
			&result.Details.BurstContributions, plane.Name, group.MaxCount,
			plane.CombatPower.Details.BurstDamage*aircraftFactor,
		)
	}

	result.AntiShip += nonNegativeRound(aviationAntiShip)
	result.AntiAir += nonNegativeRound(aviationAntiAir)
	result.Aviation = weightedTotal(
		nonNegativeRound(aviationThreatShip), nonNegativeRound(aviationThreatAir),
	)
	result.Total = result.Hull + result.Aviation
	result.Projection = projectionScore(result.Details.MaxProjectionRange)
	result.Burst = burstScore(result.Details.BurstDamage)
	return result
}

func (a *powerAccumulator) addAntiShip(name string, dps, burst float64) {
	// 同名武器可能在不同挂载组里出现，先按名称聚合后再排序更适合图鉴展示。
	if dps > 0 {
		a.antiShipDPS += dps
		a.antiShip[name] += dps
	}
	if burst > 0 {
		a.burstShip += burst
		a.burstToShip[name] += burst
	}
}

func (a *powerAccumulator) addAntiAir(name string, dps, burst float64) {
	// 对空池和对舰池分开记账，最终会各自落到雷达图的不同维度。
	if dps > 0 {
		a.antiAirDPS += dps
		a.antiAir[name] += dps
	}
	if burst > 0 {
		a.burstAir += burst
		a.burstToAir[name] += burst
	}
}

func (a *powerAccumulator) clearAntiShip() {
	// 机种限制命中后，直接清空对舰统计，避免错误的跨目标输出污染结果。
	a.antiShipDPS = 0
	a.burstShip = 0
	a.antiShip = map[string]float64{}
	a.burstToShip = map[string]float64{}
}

func (a *powerAccumulator) burst() (float64, []objUnit.CombatPowerContribution) {
	// 爆发值取对舰/对空中更高的一侧，方便图鉴展示“这单位最强的一次齐射”。
	if a.burstAir > a.burstShip {
		return a.burstAir, sortedContributions(a.burstToAir)
	}
	return a.burstShip, sortedContributions(a.burstToShip)
}

func sortedContributions(values map[string]float64) []objUnit.CombatPowerContribution {
	// 贡献列表按数值从高到低输出，便于图鉴 tooltip 直接告诉玩家主要来源。
	result := make([]objUnit.CombatPowerContribution, 0, len(values))
	for name, value := range values {
		if value <= 0 {
			continue
		}
		result = append(result, objUnit.CombatPowerContribution{Name: name, Value: value})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Value == result[j].Value {
			return result[i].Name < result[j].Name
		}
		return result[i].Value > result[j].Value
	})
	return result
}

func addSortedContribution(
	target *[]objUnit.CombatPowerContribution, name string, count int64, value float64,
) {
	// 舰载机贡献会在多组挂载之间重复出现，所以这里需要做累加而不是简单 append。
	if value <= 0 {
		return
	}
	for idx := range *target {
		if (*target)[idx].Name == name {
			(*target)[idx].Count += count
			(*target)[idx].Value += value
			sort.Slice(*target, func(i, j int) bool { return (*target)[i].Value > (*target)[j].Value })
			return
		}
	}
	*target = append(*target, objUnit.CombatPowerContribution{Name: name, Count: count, Value: value})
	sort.Slice(*target, func(i, j int) bool { return (*target)[i].Value > (*target)[j].Value })
}

func buildPowerInfo(
	ehp, mobility, maxProjectionRange float64, formationSize int, acc *powerAccumulator,
) objUnit.CombatPowerInfo {
	// 对舰 / 对空维度只反映武器火力，综合战力才把“存活能力 + 火力 + 机动修正”合并。
	// 任何辅助字段都只保存在 Details 中，方便图鉴和 tooltip 解释来源。
	formationSize = max(1, formationSize)
	formationFactor := float64(formationSize)
	formationEHP := ehp * formationFactor
	antiShipDPS := acc.antiShipDPS * formationFactor
	antiAirDPS := acc.antiAirDPS * formationFactor
	antiShipThreat := threatValue(formationEHP, antiShipDPS, mobility)
	antiAirThreat := threatValue(formationEHP, antiAirDPS, mobility)
	burstDamage, burstContributions := acc.burst()
	burstDamage *= formationFactor
	return objUnit.CombatPowerInfo{
		FormationSize: formationSize,
		Total:         weightedTotal(nonNegativeRound(antiShipThreat), nonNegativeRound(antiAirThreat)),
		AntiShip:      firepowerScore(antiShipDPS),
		AntiAir:       firepowerScore(antiAirDPS),
		Survival:      nonNegativeRound(math.Sqrt(max(0, formationEHP))),
		Mobility:      nonNegativeRound(100 * mobility),
		Projection:    projectionScore(maxProjectionRange),
		Burst:         burstScore(burstDamage),
		Details: objUnit.CombatPowerDetails{
			EffectiveHP:           formationEHP,
			AntiShipDPS:           antiShipDPS,
			AntiAirDPS:            antiAirDPS,
			AntiShipThreat:        antiShipThreat,
			AntiAirThreat:         antiAirThreat,
			MaxProjectionRange:    maxProjectionRange,
			BurstDamage:           burstDamage,
			AntiShipContributions: scaledContributions(sortedContributions(acc.antiShip), formationFactor),
			AntiAirContributions:  scaledContributions(sortedContributions(acc.antiAir), formationFactor),
			BurstContributions:    scaledContributions(burstContributions, formationFactor),
		},
	}
}

func scaledContributions(
	contributions []objUnit.CombatPowerContribution,
	factor float64,
) []objUnit.CombatPowerContribution {
	if factor == 1 {
		return contributions
	}
	for idx := range contributions {
		contributions[idx].Value *= factor
	}
	return contributions
}

func weightedTotal(antiShip, antiAir int) int {
	// 综合战力不是简单平均，而是偏向对舰能力，因为大多数单位的主用途仍然是打舰船。
	total := nonNegativeRound(0.7*float64(antiShip) + 0.3*float64(antiAir))
	if total == 0 && (antiShip > 0 || antiAir > 0) {
		return 1
	}
	return total
}

// threatValue 是综合战力的分量：sqrt(EHP × DPS) 让“更硬”与“更能打”共同抬高分数，
// 但不会被单项极端拉爆。它不参与对舰 / 对空两个火力轴，只用于 Total / Hull / Aviation。
func threatValue(ehp, dps, mobility float64) float64 {
	if ehp <= 0 || dps <= 0 || mobility <= 0 {
		return 0
	}
	return math.Sqrt(ehp*dps) * mobility / 10
}

// firepowerScore 把有效 DPS 折算成图鉴的对舰 / 对空能力值。
// 这里刻意不掺入自身 EHP 与机动：同一种武器在不同舰体上必须得到相同的能力值，
// 生存与机动分别由 Survival、Mobility 两个独立维度表达。
func firepowerScore(dps float64) int {
	if dps <= 0 {
		return 0
	}
	return nonNegativeRound(math.Sqrt(dps))
}

func projectionScore(maxProjectionRange float64) int {
	// 投送距离不直接参与主战斗分数，而是作为图鉴中的独立维度展示。
	return nonNegativeRound(maxProjectionRange * 10)
}

func burstScore(damage float64) int {
	// 爆发值用于表达一次齐射/齐投的体感威胁，不和持续 DPS 混在一起。
	return nonNegativeRound(math.Sqrt(max(0, damage)))
}

func expectedDamage(bulletName string, bullets map[string]*objBullet.Bullet) float64 {
	// 暴击期望按 Damage × (1 + 2.7 × CritRate) 计算。
	// 这样做比只看基础伤害更接近实际战斗表现，但仍然保持可解释性。
	bullet, ok := bullets[bulletName]
	if !ok || bullet == nil || bullet.Damage <= 0 {
		return 0
	}
	return bullet.Damage * (1 + 2.7*bullet.CriticalRate)
}

func gunDPS(gun *objUnit.Gun, bullets map[string]*objBullet.Bullet) float64 {
	// 火炮按“一轮点射总伤害 / 发射周期”折算持续 DPS。
	// 周期取 reloadTime 与点射持续时间（burstInterval × (burstRounds-1)）的较大者，
	// 避免高射速炮的点射还没打完就进入下一轮。
	if gun == nil || gun.BulletCount <= 0 || gun.ReloadTime <= 0 {
		return 0
	}
	rounds := max(1, gun.BurstRounds)
	cycle := gun.ReloadTime
	if burstDuration := float64(rounds-1) * gun.BurstInterval; burstDuration > cycle {
		cycle = burstDuration
	}
	damage := float64(gun.BulletCount*rounds) * expectedDamage(gun.BulletName, bullets)
	return damage / cycle
}

func gunBurst(gun *objUnit.Gun, bullets map[string]*objBullet.Bullet) float64 {
	// 火炮爆发就是一轮点射的总伤害。
	if gun == nil || gun.BulletCount <= 0 {
		return 0
	}
	return float64(gun.BulletCount*max(1, gun.BurstRounds)) * expectedDamage(gun.BulletName, bullets)
}

func torpedoDPS(launcher *objUnit.TorpedoLauncher, bullets map[string]*objBullet.Bullet) float64 {
	// 鱼雷按平均装填时间 + 连发间隔计算完整发射周期。
	// 有快速装填能力的发射管只在前几轮快装，持续输出要用快慢轮次折算后的均值。
	if launcher == nil || launcher.BulletCount <= 0 {
		return 0
	}
	cycle := launcher.EffectiveReloadTime() +
		float64(max(0, launcher.BulletCount-1))*launcher.ShotInterval
	if cycle <= 0 {
		return 0
	}
	return float64(launcher.BulletCount) * expectedDamage(launcher.BulletName, bullets) / cycle
}

func torpedoBurst(launcher *objUnit.TorpedoLauncher, bullets map[string]*objBullet.Bullet) float64 {
	if launcher == nil || launcher.BulletCount <= 0 {
		return 0
	}
	return float64(launcher.BulletCount) * expectedDamage(launcher.BulletName, bullets)
}

func shipRocketDPS(launcher *objUnit.RocketLauncher, bullets map[string]*objBullet.Bullet) float64 {
	// 舰载火箭存在分组发射，所以周期要同时考虑组内连发和组间间隔。
	if launcher == nil || launcher.RocketCount <= 0 {
		return 0
	}
	groupCount := min(max(1, launcher.GroupCount), launcher.RocketCount)
	groupSize := int(math.Ceil(float64(launcher.RocketCount) / float64(groupCount)))
	actualGroups := int(math.Ceil(float64(launcher.RocketCount) / float64(groupSize)))
	cycle := launcher.ReloadTime +
		float64(launcher.RocketCount-actualGroups)*launcher.ShotInterval +
		float64(max(0, actualGroups-1))*launcher.GroupInterval
	if cycle <= 0 {
		return 0
	}
	return float64(launcher.RocketCount) * expectedDamage(launcher.BulletName, bullets) / cycle
}

func shipRocketBurst(launcher *objUnit.RocketLauncher, bullets map[string]*objBullet.Bullet) float64 {
	if launcher == nil || launcher.RocketCount <= 0 {
		return 0
	}
	return float64(launcher.RocketCount) * expectedDamage(launcher.BulletName, bullets)
}

func releaserDPS(releaser *objUnit.Releaser, bullets map[string]*objBullet.Bullet) float64 {
	// 飞机炸弹和鱼雷在图鉴里按 60 秒窗口折算，避免低弹药挂载被高估。
	if releaser == nil {
		return 0
	}
	return expectedDamage(releaser.BulletName, bullets) / evaluationWindow
}

func releaserBurst(releaser *objUnit.Releaser, bullets map[string]*objBullet.Bullet) float64 {
	if releaser == nil {
		return 0
	}
	return expectedDamage(releaser.BulletName, bullets)
}

func planeRocketDPS(launcher *objUnit.PlaneRocketLauncher, bullets map[string]*objBullet.Bullet) float64 {
	// 飞机火箭同样按固定窗口折算，便于与炸弹、鱼雷放在同一战力框架下比较。
	if launcher == nil || launcher.RocketCount <= 0 {
		return 0
	}
	return float64(launcher.RocketCount) * expectedDamage(launcher.BulletName, bullets) / evaluationWindow
}

func planeRocketBurst(launcher *objUnit.PlaneRocketLauncher, bullets map[string]*objBullet.Bullet) float64 {
	if launcher == nil || launcher.RocketCount <= 0 {
		return 0
	}
	return float64(launcher.RocketCount) * expectedDamage(launcher.BulletName, bullets)
}

// planeMissileLoadedDamage 汇总机载导弹整仓待发弹的期望伤害。
// 空射导弹空中不装填，按每次出击的一仓总弹量计入战力，与炸弹/火箭的 60 秒窗口一致。
func planeMissileLoadedDamage(
	launcher *objUnit.MissileLauncher, bullets map[string]*objBullet.Bullet,
) (antiShipDamage, antiAirDamage float64) {
	if launcher == nil || launcher.Unloaded {
		return 0, 0
	}
	if len(launcher.Loadout) > 0 {
		for i := range launcher.Loadout {
			ammo := &launcher.Loadout[i]
			damage := float64(ammo.Loaded+ammo.Spare) * expectedDamage(ammo.BulletName, bullets)
			if ammo.AntiShip {
				antiShipDamage += damage
			}
			if ammo.AntiAircraft {
				antiAirDamage += damage
			}
		}
		return antiShipDamage, antiAirDamage
	}
	damage := float64(launcher.AmmoLeft()) * expectedDamage(launcher.BulletName, bullets)
	if launcher.AntiShip {
		antiShipDamage = damage
	}
	if launcher.AntiAircraft {
		antiAirDamage = damage
	}
	return antiShipDamage, antiAirDamage
}

func gunEffectiveness(
	gun *objUnit.Gun, bullets map[string]*objBullet.Bullet, antiAir, planeShooter bool,
) float64 {
	// 命中系数把基础命中率、散布、射界和射程合在一起，得到一个可比较的有效输出倍率。
	if gun == nil {
		return 0
	}
	hitRate := 0.60
	if antiAir {
		hitRate = 0.11
		if planeShooter {
			hitRate = 0.55
		}
	}
	effectiveness := weaponEffectiveness(
		hitRate, gun.BulletSpread, gun.Range,
		gun.LeftFiringArc, gun.RightFiringArc, antiAir,
	)
	if antiAir {
		return effectiveness
	}
	// 小口径炮弹打不穿舰体装甲，只能压制上层建筑，所以对舰输出还要乘口径效能。
	return effectiveness * caliberEffectiveness(bulletDiameter(gun.BulletName, bullets))
}

// bulletDiameter 返回炮弹口径，查不到时返回 0 表示不做口径折算。
func bulletDiameter(bulletName string, bullets map[string]*objBullet.Bullet) int {
	bullet, ok := bullets[bulletName]
	if !ok || bullet == nil {
		return 0
	}
	return bullet.Diameter
}

// caliberEffectiveness 计算对舰口径效能，以 127mm 为满值基准按幂次衰减。
func caliberEffectiveness(diameter int) float64 {
	if diameter <= 0 {
		return 1
	}
	return clamp(
		math.Pow(float64(diameter)/caliberReference, caliberExponent), caliberFloor, 1,
	)
}

func weaponEffectiveness(
	hitRate float64,
	spread int,
	weaponRange float64,
	leftArc, rightArc objUnit.FiringArc,
	antiAir bool,
) float64 {
	// 对舰与对空使用不同的散布、射程基准，避免大口径舰炮和近程防空炮互相失真。
	spreadRef, rangeRef := 100.0, 10.0
	if antiAir {
		spreadRef, rangeRef = 20, 3
	}
	spreadFactor := clamp(spreadRef/(spreadRef+float64(max(0, spread))), 0.35, 1)
	arcFactor := math.Sqrt(firingArcCoverage(leftArc, rightArc))
	if weaponRange <= 0 {
		return 0
	}
	rangeFactor := clamp(math.Pow(weaponRange/rangeRef, 0.15), 0.8, 1.25)
	return hitRate * spreadFactor * arcFactor * rangeFactor
}

func firingArcCoverage(leftArc, rightArc objUnit.FiringArc) float64 {
	// 射界按并集角度计算，重叠区只算一次。
	intervals := [][2]float64{}
	for _, arc := range []objUnit.FiringArc{leftArc, rightArc} {
		start, end := clamp(arc.Start, 0, 360), clamp(arc.End, 0, 360)
		if end > start {
			intervals = append(intervals, [2]float64{start, end})
		}
	}
	if len(intervals) == 0 {
		return 0
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i][0] < intervals[j][0] })
	total, start, end := 0.0, intervals[0][0], intervals[0][1]
	for _, interval := range intervals[1:] {
		if interval[0] <= end {
			end = max(end, interval[1])
			continue
		}
		total += end - start
		start, end = interval[0], interval[1]
	}
	total += end - start
	return clamp(total/360, 0, 1)
}

func shipEHP(ship *objUnit.BattleShip) float64 {
	// 舰船 EHP 分成水平与垂直两套减伤，按 6:4 加权，近似反映不同武器类型的穿透差异。
	if ship == nil || ship.TotalHP <= 0 {
		return 0
	}
	// 完全免疫单位不吃任何伤害，HP 不再决定其生存能力，统一取最高档有效生存。
	if ship.HorizontalDamageReduction >= 1 && ship.VerticalDamageReduction >= 1 {
		return invulnerableEHP
	}
	horizontal := ship.TotalHP / damageRate(ship.HorizontalDamageReduction)
	vertical := ship.TotalHP / damageRate(ship.VerticalDamageReduction)
	return 0.6*horizontal + 0.4*vertical
}

func planeEHP(plane *objUnit.Plane) float64 {
	// 飞机生存能力完全由 HP 决定；三倍受伤系数把有效生存压回可比较的范围。
	if plane == nil || plane.TotalHP <= 0 {
		return 0
	}
	return plane.TotalHP / 3
}

// damageRate 返回减伤后仍然生效的伤害比例，并用 minimumDamageRate 保证恒大于 0。
func damageRate(reduction float64) float64 {
	return max(minimumDamageRate, 1-reduction)
}

func shipMobility(ship *objUnit.BattleShip) float64 {
	// 舰船机动由速度、转向和加速度共同决定，并限制在一个窄区间内，避免小差异放大。
	if ship == nil {
		return 0.75
	}
	value := math.Pow(nonNegativeRatio(ship.MaxSpeed, 0.05), 0.12) *
		math.Pow(nonNegativeRatio(ship.RotateSpeed, 2), 0.08) *
		math.Pow(nonNegativeRatio(ship.Acceleration, 0.0005), 0.04)
	return clamp(value, 0.75, 1.25)
}

func planeMobility(plane *objUnit.Plane) float64 {
	// 飞机机动比舰船更敏感，所以额外把航程也纳入到机动折算里。
	if plane == nil {
		return 0.75
	}
	// 速度基准跟随非线性速度曲线：旧口径相当于 500 km/h 飞机内部速度的两倍。
	speedReference := 2 * objUnit.PlaneSpeedKMHToInternal(500)
	value := math.Pow(nonNegativeRatio(plane.MaxSpeed, speedReference), 0.12) *
		math.Pow(nonNegativeRatio(plane.RotateSpeed, 12), 0.08) *
		math.Pow(nonNegativeRatio(plane.Acceleration, 0.05), 0.03) *
		math.Pow(nonNegativeRatio(plane.Range, 1500.0/objUnit.PlaneRangeDisplayScale), 0.05)
	return clamp(value, 0.75, 1.30)
}

func nonNegativeRatio(value, reference float64) float64 {
	// 所有比值都先做非负保护，避免非法配置把幂函数输入推成 NaN。
	if value <= 0 || reference <= 0 {
		return 0
	}
	return value / reference
}

func nonNegativeRound(value float64) int {
	// 任何非法或负数结果都压回 0，保证图鉴和测试里不会出现 NaN / Inf 的后续传播。
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return int(math.Round(value))
}

func clamp(value, minimum, maximum float64) float64 {
	// 通用夹取函数，所有经验系数都通过它收口。
	return min(maximum, max(minimum, value))
}
