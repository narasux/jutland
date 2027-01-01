package manager

import (
	"math"
	"sort"
	"strings"

	"github.com/narasux/jutland/pkg/common/constants"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// bombBlastRadius 炸弹/曲射炮弹落点的爆炸波及半径（地图格）：
// 半径内的地面飞机（停放与滑行中）都会受到伤害，而不是要求落点
// 精确落在机身矩形内。
const bombBlastRadius = 1.0

// nuclearMissileFuseRadius 核导弹的贴脸引信半径（地图格）：进入该距离立即引爆，
// 更远时等飞到离追踪点最近的一拍再引爆，避免在杀伤圈边缘提前炸开。
const nuclearMissileFuseRadius = 0.35

// missilePlaneCandidate 逐舰择敌时暂存的敌机与距离，用于按距离分配给导弹发射架。
type missilePlaneCandidate struct {
	plane    *objUnit.Plane
	distance float64
}

// missileShipCandidate 逐舰择敌时暂存的敌舰与距离，用于按距离分配给反舰导弹发射架。
type missileShipCandidate struct {
	ship     *objUnit.BattleShip
	distance float64
}

// antiSubmarineWeaponTargetCap 同一艘潜艇同时最多被几发在飞反潜武器（导弹/鱼雷）盯上。
// 反潜导弹单发伤害远高于二战潜艇血量，且发射架在命中前会按 shotInterval 继续补射；
// 不封顶时一艘 055 会在第一发命中前把 4~5 发反潜弹 全部砸向同一艘潜艇。
// 留两发余量：第一发丢失探测或未命中时不必重新组织一次完整攻击。
const antiSubmarineWeaponTargetCap = 2

// putLaunchedPlane 将刚起飞的飞机登记到战场，并累计该阵营和机型的出击次数。
func (m *MissionManager) putLaunchedPlane(plane *objUnit.Plane) {
	if plane == nil {
		return
	}
	m.state.Arena.PutPlane(plane)
	m.state.Stats.RecordPlaneSortie(plane)
}

// shipAttackerOverkillFactor 单个基地对一艘敌舰允许分配的理论伤害上限（目标当前 HP 的倍数）。
// 飞机可能被击落、投弹也可能 miss，只按残血派机往往打不完；但也不能无限堆，
// 超过两倍残血就不再派机，让飞机优先去别的目标或返航。
// 预算按基地独立计算：否则先起飞的几艘航母会把全场额度占满，
// 后面航母即使甲板满载俯冲/鱼雷机也一架都派不出去。
const shipAttackerOverkillFactor = 2.0

// shipAttackerGlobalOverkillFactor 多个基地同时集火同一艘敌舰时的全局硬上限。
// 等于两倍单基地预算，最多允许两个基地把一艘舰打满两波；再多就该换目标，
// 避免几十艘航母把全部飞机堆到同一艘船上。
const shipAttackerGlobalOverkillFactor = 2 * shipAttackerOverkillFactor

// maxAirAttackersPerTarget 同一架敌机同时最多被几架飞机追击。
// 敌机在迷雾下常常只有一两架可见，没有名额限制时一个基地的整个 CAP
// 都会扑向同一架飞机（例如 4 艘航母各派 10 架零式围殴一架手动侦察机）。
// 但名额过小时，大机群交战里可见敌机会被瞬间占满，剩下的 CAP 在敌机旁边
// 也领不到目标：50 艘航母规模的关卡实测「47 架可见敌机 × 2 名额 = 94 架接战」
// 之后，另有 115 架战斗机在可见敌机 22 格内盘旋却全程不接敌。
// 放宽到 4 后同样局面可接战约 188 架，仍保留「不整队围殴一架」的初衷。
const maxAirAttackersPerTarget = 4

// 常备 CAP 配额：历史上航母不会把整个战斗机编制同时放在空中，
// 通常只留 25%–35% 的战斗机在舰队上空轮换，其余在甲板待命或执行护航。
// 当前没有完整的 AirCommander，这里先用「每基地战斗机编制的 25%」限制
// 无目标时转入巡逻的架数，避免几十架战斗机长期绕舰队盘旋。
const (
	capPatrolRatio = 0.25
	minCapPatrol   = 4
	maxCapPatrol   = 12
)

// VT 近炸炮弹的伤害模型常数。VT 引信能显著提高命中概率，但不是进入爆炸半径
// 就必中：破片是否命中机体仍是一个概率，且随爆心距衰减。如果按满伤全概率结算，
// 几艘 Atlanta 的 5"/38 会变成必中弹幕，Fritz X 测试场这类密集编队会被瞬间清空。
const (
	// defaultVTFragmentChance 未配置炮级 vtFragmentChance 时，爆心附近破片命中机体的概率。
	// 现代 PFF/VT 炮与二战旧式炮默认都沿用此值，避免老式驱逐舰失去基本对空还手能力。
	defaultVTFragmentChance = 0.55
	// vtBlastCoreRatio 破片满概率核心区占爆炸半径的比例。
	vtBlastCoreRatio = 0.3
	// vtBlastEdgeFactor 爆炸边缘保留的概率比例。
	vtBlastEdgeFactor = 0.35
	// vtFragmentBaseVulnerability 破片伤害中不随 FlakVulnerability 缩放的固定比例。
	// 近炸本身已经把破片送到机体附近，防护决定剩余伤害，避免低脆弱度目标完全免疫 VT。
	vtFragmentBaseVulnerability = 0.35
)

// vtFragmentDamageFactor 返回破片命中后按飞机 FlakVulnerability 折算的伤害系数。
// 0.35 表示 35% 伤害固定、65% 随防护缩放；0.25 的 Do217K 最终吃 51.25% 破片伤害，
// 常规 1.0 的飞机吃满额，破片伤害不再绕过机型防护。
func vtFragmentDamageFactor(vulnerability float64) float64 {
	if vulnerability <= 0 {
		vulnerability = 1
	}
	return vtFragmentBaseVulnerability + (1-vtFragmentBaseVulnerability)*vulnerability
}

// vtShellBlastFactor 返回舰射 VT 炮弹在爆心距 distance 处的破片命中系数：
// 核心区为 1，向外线性衰减到边缘的 vtBlastEdgeFactor。
func vtShellBlastFactor(distance, radius float64) float64 {
	if radius <= 0 || !(distance > 0) {
		return 1
	}
	t := distance / radius
	if t >= 1 {
		return vtBlastEdgeFactor
	}
	if t <= vtBlastCoreRatio {
		return 1
	}
	fall := (t - vtBlastCoreRatio) / (1 - vtBlastCoreRatio)
	return 1 - (1-vtBlastEdgeFactor)*fall
}

// 舰对空弹药的单发命中率（每结算帧独立判定，数值为平衡用常数）：
//   - 小口径速射防空炮（≤40mm）：弹幕密集，命中率最高；
//   - 中口径高平两用炮（≤155mm）：76~155mm 弹靠少量直击与近炸破片；
//   - 大口径舰炮（>155mm）：弹丸散布远大于机体，直击概率极低。
//
// 机种 / 机型之间的差异由 Plane.FlakVulnerability 表达，取值见 planes.json5。
// 调用点只在本文件的舰射分支，因此本判定不影响近炸 / 编程引信弹（走 HasAirburst）与空对空。
func aaHitChance(diameter int, vulnerability float64) float64 {
	var chance float64
	switch {
	case diameter <= 40:
		chance = 1.0 / 5
	case diameter <= 155:
		chance = 1.0 / 9
	default:
		chance = 1.0 / 14
	}
	// 未解析默认值的手工构造实例（vulnerability 为零值）按常规处理，
	// 避免退化成"永远打不中"。
	if vulnerability <= 0 {
		vulnerability = 1
	}
	return chance * vulnerability
}

// airToAirGunHitChance 近似表现高速目标对空战机炮的规避能力：
// 只有目标的最大速度高于射手时才有衰减，速度差越大越难命中；
// 同速或更慢的目标维持 1，不改变原有空战炮击节奏。空对空导弹不走该判定。
func airToAirGunHitChance(shooter, target *objUnit.Plane) float64 {
	if shooter == nil || target == nil || shooter.MaxSpeed <= 0 || target.MaxSpeed <= shooter.MaxSpeed {
		return 1
	}
	// 机动速度在地图上被压缩换算过，命中修正应按配置的真实 km/h 速度差计算。
	ratio := objUnit.PlaneSpeedInternalToKMH(shooter.MaxSpeed) /
		objUnit.PlaneSpeedInternalToKMH(target.MaxSpeed)
	return max(0.05, ratio*ratio)
}

const (
	// antiTorpedoBaseHitChance 未标注火控质量的手写炮弹使用的单发引爆概率。
	// 正常射击由发射舰按舰种写入 AntiTorpedoChance（见 unit.DefaultAntiTorpedoProfile）。
	antiTorpedoBaseHitChance = 0.05
	// 鱼雷命中框（地图格）：约 10m × 4m，比舰体小一个数量级。
	torpedoHitLengthCells = 0.08
	torpedoHitWidthCells  = 0.03
)

// damageGroundPlanesNear 落点爆炸波及范围内的地面飞机结算伤害，
// excludeUid 用于排除已被直接命中的目标；返回是否造成伤害。
func (m *MissionManager) damageGroundPlanesNear(bt *objBullet.Bullet, excludeUid string) bool {
	m.rebuildCombatBuckets()
	bt.HitKind = "blast"
	hit := false
	m.combatBuckets.eachPlane(bt.CurPos.RX, bt.CurPos.RY, bombBlastRadius, func(plane *objUnit.Plane) bool {
		if plane.Uid == excludeUid || !plane.IsOnGround() {
			return false
		}
		if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == plane.BelongPlayer {
			return false
		}
		if bt.CurPos.Distance(plane.CurPos) <= bombBlastRadius {
			m.hurtPlane(plane, bt)
			hit = true
		}
		return false
	})
	return hit
}

// damageGroundPlanesFromShipHit 炸弹命中舰体时结算正在起飞的飞机：
// 本舰甲板上的飞机不论滑跑到哪一段都会被爆炸掀翻，邻近舰船的滑跑飞机
// 按 bombBlastRadius 波及。这是历史交战里最典型的飞机损失来源。
func (m *MissionManager) damageGroundPlanesFromShipHit(bt *objBullet.Bullet, ship *objUnit.BattleShip) bool {
	if ship == nil || bt.Type != objBullet.TypeBomb || ship.Submerged() {
		return false
	}
	bt.HitKind = "blast"
	hit := false
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.CurHP <= 0 || !plane.IsOnGround() {
			continue
		}
		if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == plane.BelongPlayer {
			continue
		}
		// 本舰甲板上的飞机整条甲板都算命中；其他舰船上的飞机只吃 1 格爆炸半径。
		if plane.BelongShip != ship.Uid && bt.CurPos.Distance(plane.CurPos) > bombBlastRadius {
			continue
		}
		m.hurtPlane(plane, bt)
		hit = true
	}
	return hit
}

// 更新战舰武器开火相关状态
func (m *MissionManager) updateShipWeaponFire() {
	m.rebuildCombatBuckets()
	m.rebuildAntiTorpedoCandidates()
	m.rebuildAntiMissileCandidates()
	if m.antiSubmarineWeaponReservations == nil {
		m.antiSubmarineWeaponReservations = map[string]int{}
	}
	clear(m.antiSubmarineWeaponReservations)
	for _, bt := range m.state.Arena.ForwardingBullets {
		// 反潜武器入水后会从导弹转成鱼雷，仍按同一目标占用名额，直到命中或失效。
		if bt.AntiSubmarine && bt.TargetShipUid != "" {
			m.antiSubmarineWeaponReservations[bt.TargetShipUid]++
		}
	}
	maxBulletDiameter := 0
	isTorpedoLaunched := false
	isRocketLaunched := false

	for _, ship := range m.state.Arena.OrderedShips() {
		if !ship.Weapon.AnyReloaded() {
			continue
		}
		bullets := ship.FireAt(m.shipFireTargets(ship))
		if len(bullets) == 0 {
			continue
		}
		markBulletShooter(bullets, ship.Name, string(ship.Type))
		// 镜头内的才统计
		if m.state.View.Camera.Contains(ship.CurPos) {
			for _, bt := range bullets {
				if bt.Type == objBullet.TypeTorpedo {
					isTorpedoLaunched = true
				} else if bt.Type == objBullet.TypeRocket || bt.Type == objBullet.TypeDepthCharge ||
					bt.Type == objBullet.TypeMissile {
					// 深弹 / 导弹按火箭发射音处理，不参与炮弹口径统计
					isRocketLaunched = true
				} else {
					// 只有炮弹才计算口径，鱼雷发射都是一个声音
					maxBulletDiameter = max(maxBulletDiameter, bt.Diameter)
				}
			}
		}
		m.observeShots(bullets)
		m.state.Arena.ForwardingBullets = append(m.state.Arena.ForwardingBullets, bullets...)
	}

	if !m.headless {
		m.weaponFirePlayer.PlayShipFire(maxBulletDiameter, isTorpedoLaunched, isRocketLaunched)
	}
}

// shipFireTargets 按武器类别分层选敌：主炮 / 鱼雷 / 火箭集火射程内
// 「舰种价值高且血量比例低」的敌舰，副炮打最近的敌舰，防空炮打最近的敌机。
// 有明确 AttackTarget 指令且该目标有效时主 / 副炮尊重该目标；防空炮始终独立
// 搜索空袭目标，避免点名对舰时整舰防空哑火。
func (m *MissionManager) shipFireTargets(ship *objUnit.BattleShip) objUnit.FireTargets {
	var primary, nearest, antiSubmarine, gunTarget *objUnit.BattleShip
	nearestDistance := math.MaxFloat64
	antiSubDistance := math.MaxFloat64
	mainGunRange := ship.MainGunRange()
	takeShipTarget := func(enemy *objUnit.BattleShip) {
		if primary == nil || betterPrimaryTarget(enemy, primary) {
			primary = enemy
		}
		distance := ship.CurPos.Distance(enemy.CurPos)
		if mainGunRange > 0 && distance <= mainGunRange {
			if gunTarget == nil || betterPrimaryTarget(enemy, gunTarget) {
				gunTarget = enemy
			}
		}
		if distance < nearestDistance {
			nearest, nearestDistance = enemy, distance
		}
		if enemy.Type == objUnit.ShipTypeSubmarine && distance <= ship.Weapon.MaxToSubmergedRange {
			if antiSubmarine == nil || distance < antiSubDistance {
				antiSubmarine, antiSubDistance = enemy, distance
			}
		}
	}

	target := m.state.Arena.Ships[ship.AttackTarget]
	// 锁定目标要在射程内，且当前看得见（水下潜艇只有被声呐点亮才可见）。
	if target != nil &&
		ship.CurPos.Distance(target.CurPos) < shipEngageRange(ship, target) &&
		m.state.CanSeeShip(ship.BelongPlayer, target) {
		takeShipTarget(target)
	} else {
		queryRange := max(ship.Weapon.MaxToShipRange, ship.Weapon.MaxToSubmergedRange)
		m.combatBuckets.eachShip(
			ship.CurPos.RX, ship.CurPos.RY, queryRange,
			func(enemy *objUnit.BattleShip) bool {
				if ship.BelongPlayer == enemy.BelongPlayer {
					return false
				}
				if ship.CurPos.Distance(enemy.CurPos) > shipEngageRange(ship, enemy) {
					return false
				}
				if !m.state.CanSeeShip(ship.BelongPlayer, enemy) {
					return false
				}
				takeShipTarget(enemy)
				return false
			},
		)
	}

	// 近程应急对舰：反舰弹全部打完后，反潜弹才补刀。目标限制在水面舰、
	// 反潜弹半射程内，避免把反潜弹浪费在远处目标上。
	var closeSurface *objUnit.BattleShip
	if closeRange := ship.Weapon.MaxToCloseSurfaceRange; closeRange > 0 {
		closeDistance := math.MaxFloat64
		m.combatBuckets.eachShip(
			ship.CurPos.RX, ship.CurPos.RY, closeRange,
			func(enemy *objUnit.BattleShip) bool {
				if ship.BelongPlayer == enemy.BelongPlayer || enemy.Submerged() ||
					enemy.Type == objUnit.ShipTypeSubmarine ||
					!m.state.CanSeeShip(ship.BelongPlayer, enemy) {
					return false
				}
				distance := ship.CurPos.Distance(enemy.CurPos)
				if distance <= closeRange && distance < closeDistance {
					closeSurface, closeDistance = enemy, distance
				}
				return false
			},
		)
	}

	// 反潜接触独立搜索：舰船按命令集火水面舰（或主扫描没选中潜艇）时，
	// 反潜武器仍要能打最近的水下目标，否则舰炮一开火深弹架就整个闲置。
	if antiSubmarine == nil && ship.Weapon.MaxToSubmergedRange > 0 {
		m.combatBuckets.eachShip(
			ship.CurPos.RX, ship.CurPos.RY, ship.Weapon.MaxToSubmergedRange,
			func(enemy *objUnit.BattleShip) bool {
				if enemy.Type != objUnit.ShipTypeSubmarine || ship.BelongPlayer == enemy.BelongPlayer {
					return false
				}
				distance := ship.CurPos.Distance(enemy.CurPos)
				if distance > ship.Weapon.MaxToSubmergedRange ||
					!m.state.CanSeeShip(ship.BelongPlayer, enemy) {
					return false
				}
				if antiSubmarine == nil || distance < antiSubDistance {
					antiSubmarine, antiSubDistance = enemy, distance
				}
				return false
			},
		)
	}

	var antiAircraft *objUnit.Plane
	antiAircraftDistance := math.MaxFloat64
	m.missileCandidates = m.missileCandidates[:0]
	m.combatBuckets.eachPlane(
		ship.CurPos.RX, ship.CurPos.RY, ship.Weapon.MaxToPlaneRange,
		func(enemy *objUnit.Plane) bool {
			if ship.BelongPlayer == enemy.BelongPlayer {
				return false
			}
			if ship.CurPos.Distance(enemy.CurPos) > ship.Weapon.MaxToPlaneRange {
				return false
			}
			if !m.state.SeenBy(ship.BelongPlayer, enemy.CurPos.MX, enemy.CurPos.MY) {
				return false
			}
			distance := ship.CurPos.Distance(enemy.CurPos)
			if distance < antiAircraftDistance {
				antiAircraft, antiAircraftDistance = enemy, distance
			}
			// 各舰独立分配对空导弹目标：其他友舰已有导弹在飞，不阻止本舰拦截。
			if len(ship.Weapon.Missiles) > 0 {
				m.missileCandidates = append(m.missileCandidates, missilePlaneCandidate{
					plane: enemy, distance: distance,
				})
			}
			return false
		},
	)

	targets := objUnit.FireTargets{}
	if primary != nil {
		targets.Primary = primary
	}
	if gunTarget != nil {
		targets.GunTarget = gunTarget
	}
	if nearest != nil {
		targets.Secondary = nearest
	}
	if antiAircraft != nil {
		targets.AntiAircraft = antiAircraft
	}
	if antiSubmarine != nil {
		// 火炮 / 火箭仍可打这艘潜艇；只有导弹发射架受在飞武器名额限制。
		targets.AntiSubmarine = antiSubmarine
		if m.antiSubmarineWeaponReservations == nil {
			m.antiSubmarineWeaponReservations = map[string]int{}
		}
		if m.antiSubmarineWeaponReservations[antiSubmarine.Uid] < antiSubmarineWeaponTargetCap {
			m.antiSubmarineWeaponReservations[antiSubmarine.Uid]++
			targets.AntiSubmarineMissileTarget = antiSubmarine
		}
	}
	if closeSurface != nil {
		targets.CloseSurface = closeSurface
	}
	// 导弹逐座分配目标：按距离从近到远，本舰本拍最多给 "已装填发射架数量" 架
	// 不同飞机各分一个目标。跨舰不去重：远射程导弹在飞时，近程舰仍须独立拦截。
	if ready := ship.Weapon.AntiAircraftMissilesReadyCount(); ready > 0 && len(m.missileCandidates) > 0 {
		sort.Slice(m.missileCandidates, func(i, j int) bool {
			if m.missileCandidates[i].distance != m.missileCandidates[j].distance {
				return m.missileCandidates[i].distance < m.missileCandidates[j].distance
			}
			return m.missileCandidates[i].plane.Uid < m.missileCandidates[j].plane.Uid
		})
		m.missileTargets = m.missileTargets[:0]
		for _, candidate := range m.missileCandidates {
			if len(m.missileTargets) >= ready {
				break
			}
			m.missileTargets = append(m.missileTargets, candidate.plane)
		}
		targets.MissileTargets = m.missileTargets
	}
	// 反舰导弹逐座分配目标：按距离从近到远轮转，每座就绪发射架各拿一个目标。
	// 不为同一目标设置在飞名额：多打出的导弹即使命中已注定被击沉的目标，也只是
	// 伤害被剩余血量截断后浪费，不会转给别的舰，更不该挡住其他就绪发射架开火。
	if ready := ship.Weapon.AntiShipMissilesReadyCount(); ready > 0 {
		m.antiShipCandidates = m.antiShipCandidates[:0]
		m.combatBuckets.eachShip(
			ship.CurPos.RX, ship.CurPos.RY, ship.Weapon.MaxToShipRange,
			func(enemy *objUnit.BattleShip) bool {
				if ship.BelongPlayer == enemy.BelongPlayer {
					return false
				}
				distance := ship.CurPos.Distance(enemy.CurPos)
				if distance > ship.Weapon.MaxToShipRange {
					return false
				}
				if !m.state.CanSeeShip(ship.BelongPlayer, enemy) {
					return false
				}
				// 反舰导弹打不到下潜潜艇，只选水面舰。
				if enemy.Submerged() {
					return false
				}
				m.antiShipCandidates = append(m.antiShipCandidates, missileShipCandidate{
					ship: enemy, distance: distance,
				})
				return false
			},
		)
		if len(m.antiShipCandidates) > 0 {
			sort.Slice(m.antiShipCandidates, func(i, j int) bool {
				if m.antiShipCandidates[i].distance != m.antiShipCandidates[j].distance {
					return m.antiShipCandidates[i].distance < m.antiShipCandidates[j].distance
				}
				return m.antiShipCandidates[i].ship.Uid < m.antiShipCandidates[j].ship.Uid
			})
			m.antiShipTargets = m.antiShipTargets[:0]
			for len(m.antiShipTargets) < ready {
				for _, candidate := range m.antiShipCandidates {
					if len(m.antiShipTargets) >= ready {
						break
					}
					m.antiShipTargets = append(m.antiShipTargets, candidate.ship)
				}
			}
			if len(m.antiShipTargets) > 0 {
				targets.AntiShipTargets = m.antiShipTargets
			}
		}
	}
	if ship.AntiTorpedoReady() {
		if torpedo := m.nearestEnemyTorpedo(ship); torpedo != nil {
			m.antiTorpedoTarget.Bullet = torpedo
			targets.AntiTorpedo = &m.antiTorpedoTarget
		}
	}
	if ship.Weapon.MaxToPlaneRange > 0 {
		targets.AntiMissiles = m.buildAntiMissileTargets(
			ship.CurPos, ship.BelongPlayer, ship.Weapon.MaxToPlaneRange,
		)
	}
	return targets
}

// rebuildAntiTorpedoCandidates 收集本拍仍在航行的鱼雷。
// 每拍只遍历一次全部弹药，逐舰择敌时只在这份小列表里查找。
func (m *MissionManager) rebuildAntiTorpedoCandidates() {
	m.antiTorpedoCandidates = m.antiTorpedoCandidates[:0]
	for _, bt := range m.state.Arena.ForwardingBullets {
		if bt.Type != objBullet.TypeTorpedo ||
			bt.HitObjType != object.TypeNone || bt.Life <= 0 {
			continue
		}
		m.antiTorpedoCandidates = append(m.antiTorpedoCandidates, bt)
	}
}

// nearestEnemyTorpedo 返回本舰反鱼雷射程内最近的敌方鱼雷。
//
// 不再判断「航迹是否穿过本舰」：机炮手看到贴水鱼雷就打，不再区分这枚雷是冲
// 自己还是冲旁边的友舰。于是护航舰会顺手替主力舰挡雷，驱逐舰转向规避时也不会
// 因为航迹偏离本舰而突然停火。代价只是一次拦截机会可能打在一枚本来擦身而过
// 的鱼雷上。
func (m *MissionManager) nearestEnemyTorpedo(ship *objUnit.BattleShip) *objBullet.Bullet {
	maxRange := ship.Weapon.MaxToTorpedoRange
	if maxRange <= 0 || len(m.antiTorpedoCandidates) == 0 {
		return nil
	}

	var nearest *objBullet.Bullet
	nearestDistanceSq := maxRange * maxRange
	for _, torpedo := range m.antiTorpedoCandidates {
		if torpedo.BelongPlayer == ship.BelongPlayer {
			continue
		}
		dx, dy := ship.CurPos.RX-torpedo.CurPos.RX, ship.CurPos.RY-torpedo.CurPos.RY
		distanceSq := dx*dx + dy*dy
		if distanceSq > nearestDistanceSq {
			continue
		}
		// 射界都转不过去的雷不打：否则最近的那枚会把火控卡住，
		// 直到它自己漂出射程才轮到真正冲本舰来的鱼雷。
		if !ship.CanBearAntiTorpedo(torpedo.CurPos) {
			continue
		}
		nearest, nearestDistanceSq = torpedo, distanceSq
	}
	return nearest
}

// shipEngageRange 返回本舰对目标可用的最大射程：水下目标只算反潜武器与潜艇鱼雷。
func shipEngageRange(ship, target *objUnit.BattleShip) float64 {
	if target.Submerged() {
		return ship.Weapon.MaxToSubmergedRange
	}
	return ship.Weapon.MaxToShipRange
}

// betterPrimaryTarget 判断 candidate 是否比 current 更适合作为主炮 / 鱼雷的集火目标：
// 先比集火评分，再比舰种价值，最后比舰体大小与剩余血量，保证结果稳定可复现。
func betterPrimaryTarget(candidate, current *objUnit.BattleShip) bool {
	candidateScore, currentScore := primaryTargetScore(candidate), primaryTargetScore(current)
	if candidateScore != currentScore {
		return candidateScore > currentScore
	}
	candidateValue, currentValue := shipTargetingValue(candidate), shipTargetingValue(current)
	if candidateValue != currentValue {
		return candidateValue > currentValue
	}
	if candidate.TotalHP != current.TotalHP {
		return candidate.TotalHP > current.TotalHP
	}
	return candidate.CurHP < current.CurHP
}

// primaryTargetScore 主炮 / 鱼雷的集火评分：舰种价值越高、已损失血量比例越大，
// 分数越高。满血目标分数为 0，所以同等条件下优先收掉残血目标；全场满血时靠
// 舰种价值选出「射程内最大」的目标，对应「最大的、生命值比例最少」。
func primaryTargetScore(ship *objUnit.BattleShip) float64 {
	value := shipTargetingValue(ship)
	if ship.TotalHP <= 0 {
		return value
	}
	return value * (1 - ship.CurHP/ship.TotalHP)
}

// capPatrolLimit 返回单个基地常备 CAP 的战斗机上限。
// 按战斗机编制（TargetType=Plane 的机库编组）的 25% 估算，并夹在 minCapPatrol..maxCapPatrol；
// 基地已经不存在时给最小配额，让失去母舰的飞机由返航流程处理。
func (m *MissionManager) capPatrolLimit(baseUID string) int {
	base, ok := m.state.FindAircraftBase(baseUID)
	if !ok {
		return minCapPatrol
	}
	fighters := int64(0)
	for _, group := range base.BaseAircraft().Groups {
		if _, ok := objUnit.GetPlaneLoadoutForTarget(group.Name, object.TypePlane); ok {
			fighters += group.MaxCount
		}
	}
	if fighters <= 0 {
		return minCapPatrol
	}
	limit := int(math.Ceil(float64(fighters) * capPatrolRatio))
	return min(maxCapPatrol, max(minCapPatrol, limit))
}

// updatePlaneAttackOrReturn 负责飞机出动、目标重分配和返航决策。
// 出动机型由基地队列决定；已经锁定有效目标的飞机保持目标粘性。
func (m *MissionManager) updatePlaneAttackOrReturn() {
	// 目标占用：空中目标受 maxAirAttackersPerTarget 限制，水面舰艇按
	// 「已分配伤害 / 两倍残血」判断再加一架会不会超预算；在出动、改派和下面拆超编三处共用。
	loads := m.targetAttackerLoads()
	m.releaseSurplusAirAttackers(loads)

	// 无目标时转入 CAP 的战斗机按基地配额限制；AI 托管 / 电脑侧生效，
	// 玩家手动控制时保持原行为，避免把玩家刻意拉起的战斗机强行收回。
	patrolCounts := map[string]int{}
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane == nil || plane.CurHP <= 0 {
			continue
		}
		if m.instructionSet.Exists(instr.GenInstrUid(instr.NamePlanePatrol, plane.Uid)) {
			patrolCounts[plane.BelongShip]++
		}
	}
	patrolLimits := map[string]int{}
	capLimitFor := func(baseUID string) int {
		if limit, ok := patrolLimits[baseUID]; ok {
			return limit
		}
		limit := m.capPatrolLimit(baseUID)
		patrolLimits[baseUID] = limit
		return limit
	}

	for _, ship := range m.state.Arena.OrderedShips() {
		// 战舰上没有飞机的，跳过
		if !ship.Aircraft.HasPlane {
			continue
		}
		// 潜艇没浮出水面时弹射器在水下，本拍不派机，省掉一次目标筛选。
		if !objUnit.CanOperateAircraft(ship) {
			continue
		}

		if target := m.state.Arena.Ships[ship.AttackTarget]; target != nil &&
			m.state.CanSeeShip(ship.BelongPlayer, target) &&
			m.targetHasSlotFor(
				ship.Uid, object.TypeShip, target.ID(), loads,
				maxGroupPayloadDamage(&ship.Aircraft, object.TypeShip),
			) {
			// 下潜潜艇只派挂载反潜武器的机型；战斗机/普通攻击机不会因潜艇接触而起飞。
			var plane *objUnit.Plane
			if target.Submerged() {
				plane = ship.Aircraft.TakeOffASW(ship, object.TypeShip)
			} else {
				plane = ship.Aircraft.TakeOff(ship, object.TypeShip)
			}
			// 对海目标这一拍派不出飞机时，继续尝试该基地的其它目标类型，
			// 不能因为对海编组不可用而连对空拦截也不起飞。
			if plane != nil {
				// 加入到对局飞机数据集中
				m.putLaunchedPlane(plane)
				// 先写入目标，下一阶段重算名额时能看到这架刚起飞的飞机
				plane.CurAttackTarget = target.ID()
				// 给飞机下达攻击指令
				m.instructionSet.Add(instr.NewPlaneAttack(plane.Uid, object.TypeShip, target.ID()))
				addAttackerLoad(loads, target.ID(), ship.Uid, payloadDamage(plane))
				continue
			}
		}

		plane, targetType, targetUID, ok := m.takeOffFromBase(ship, loads)
		if ok {
			m.putLaunchedPlane(plane)
			plane.CurAttackTarget = targetUID
			m.instructionSet.Add(instr.NewPlaneAttack(plane.Uid, targetType, targetUID))
			addAttackerLoad(loads, targetUID, ship.Uid, payloadDamage(plane))
		}
	}

	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.IsHelicopter() {
			continue
		}
		if !plane.IsCruising() {
			continue
		}
		// 侦察 / 搜索中的飞机本来就没有攻击指令，不能当成「没目标」叫它回家。
		scoutUid := instr.GenInstrUid(instr.NamePlaneScout, plane.Uid)
		scouting := false
		if scout := m.instructionSet.Get(scoutUid); scout != nil && !scout.Executed() {
			scouting = true
		}
		// 正在战斗巡逻（CAP）的飞机同样没有攻击指令，保持盘旋。
		patrolUid := instr.GenInstrUid(instr.NamePlanePatrol, plane.Uid)
		patrolling := false
		if patrol := m.instructionSet.Get(patrolUid); patrol != nil && !patrol.Executed() {
			patrolling = true
		}
		// 剩余燃料为 0，需要返航
		if plane.MustReturn() {
			// 添加返航指令
			m.instructionSet.Add(instr.NewPlaneReturn(plane.Uid))
			continue
		}
		// 已在返航的飞机不再重新接敌或转巡逻，否则会被 CAP 配额反复拉起。
		if m.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneReturn, plane.Uid)) {
			continue
		}
		instrUid := instr.GenInstrUid(instr.NamePlaneAttack, plane.Uid)
		targetType := plane.AttackObjType()
		if plane.CurAttackTarget != "" && !m.targetReachableByPlane(plane, plane.CurAttackTarget, targetType) {
			m.instructionSet.Remove(instrUid)
			removeAttackerLoad(loads, plane.CurAttackTarget, plane.BelongShip, payloadDamage(plane))
			plane.CurAttackTarget = ""
			m.markTargetingDirty()
		}
		// 如果战机已经有攻击目标，则跳过
		if m.instructionSet.Exists(instrUid) {
			continue
		}

		targetUID, ok := m.nextTargetUIDForPlane(plane, loads)
		if !ok {
			// 搜索中的飞机没找到目标是正常的，让它继续搜索；其余飞机返航。
			if scouting {
				continue
			}
			// 战斗机没有可打的目标时留在基地 / 舰队上空巡逻：目标随时会出现，
			// 整个 CAP 直接降落待命等于把制空权让出去；但 AI 侧只保留配额内的常备 CAP，
			// 多出的飞机返航待命，避免整个战斗机编制长期在空中盘旋。
			if targetType == object.TypePlane {
				aiControlled := m.headless || m.state.Core.PlayerAIControl ||
					plane.BelongPlayer != m.state.Player.CurPlayer
				if !aiControlled {
					if !patrolling {
						m.instructionSet.Add(instr.NewPlanePatrol(plane.Uid))
					}
					continue
				}
				baseUID := plane.BelongShip
				limit := capLimitFor(baseUID)
				if patrolling {
					if patrolCounts[baseUID] > limit {
						m.instructionSet.Remove(patrolUid)
						patrolCounts[baseUID]--
						m.instructionSet.Add(instr.NewPlaneReturn(plane.Uid))
					}
					continue
				}
				if patrolCounts[baseUID] < limit {
					m.instructionSet.Add(instr.NewPlanePatrol(plane.Uid))
					patrolCounts[baseUID]++
					continue
				}
				m.instructionSet.Add(instr.NewPlaneReturn(plane.Uid))
				continue
			}
			// 没有可攻击对象，返航
			m.instructionSet.Add(instr.NewPlaneReturn(plane.Uid))
			continue
		}
		// 搜索机一旦发现能打的敌人，立刻结束搜索转去攻击。
		if scouting {
			m.instructionSet.Remove(scoutUid)
			// 手动侦察身份一并结束，否则玩家再点侦察会同时挂上攻击和侦察两条指令。
			plane.ScoutManual = false
		}
		// 巡逻中的飞机接到新目标就脱离巡逻。
		if patrolling {
			m.instructionSet.Remove(patrolUid)
			if patrolCounts[plane.BelongShip] > 0 {
				patrolCounts[plane.BelongShip]--
			}
		}
		plane.CurAttackTarget = targetUID
		m.instructionSet.Add(instr.NewPlaneAttack(plane.Uid, targetType, targetUID))
		addAttackerLoad(loads, targetUID, plane.BelongShip, payloadDamage(plane))
	}
}

// targetAttackerLoads 统计每个目标已被多少架飞机锁定、这些飞机还能投放多少伤害。
// 滑跑中的飞机已经认领目标，也计入名额，避免同一目标在起飞几秒里被反复超额分配。
// 对舰目标按基地分别累计，避免先起飞的航母占满全局额度、后续航母无目标可打。
func (m *MissionManager) targetAttackerLoads() map[string]targetLoad {
	if m.attackerLoads == nil {
		m.attackerLoads = make(map[string]targetLoad)
	}
	loads := m.attackerLoads
	for uid, load := range loads {
		clear(load.byBase)
		load.planes = 0
		load.damage = 0
		loads[uid] = load
	}
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.CurHP <= 0 || plane.CurAttackTarget == "" {
			continue
		}
		addAttackerLoad(loads, plane.CurAttackTarget, plane.BelongShip, payloadDamage(plane))
	}
	for uid, load := range loads {
		if load.planes == 0 {
			delete(loads, uid)
		}
	}
	return loads
}

// addAttackerLoad 把一架飞机的剩余载弹记到目标头上，并单独记录所属基地。
// 总架数用于空中目标上限，基地伤害用于各航母的独立出击预算。
func addAttackerLoad(loads map[string]targetLoad, targetUID, baseUID string, payload float64) {
	load := loads[targetUID]
	load.planes++
	load.damage += payload
	if load.byBase == nil {
		load.byBase = map[string]targetBaseLoad{}
	}
	baseLoad := load.byBase[baseUID]
	baseLoad.planes++
	baseLoad.damage += payload
	load.byBase[baseUID] = baseLoad
	loads[targetUID] = load
}

// removeAttackerLoad 把一架飞机从目标的已分配火力里扣掉，避免改派后旧目标
// 还占着伤害额度，导致新目标少派飞机。没有记录时安全返回。
func removeAttackerLoad(loads map[string]targetLoad, targetUID, baseUID string, payload float64) {
	load, ok := loads[targetUID]
	if !ok {
		return
	}
	load.planes--
	load.damage = max(load.damage-payload, 0)
	if baseLoad, exists := load.byBase[baseUID]; exists {
		baseLoad.planes--
		baseLoad.damage = max(baseLoad.damage-payload, 0)
		if baseLoad.planes <= 0 {
			delete(load.byBase, baseUID)
		} else {
			load.byBase[baseUID] = baseLoad
		}
	}
	if load.planes <= 0 {
		delete(loads, targetUID)
		return
	}
	loads[targetUID] = load
}

// releaseSurplusAirAttackers 拆掉同一架敌机上超编的追击。
// 名额按当前在空飞机统计，多出来的飞机放掉锁定目标，交给
// updatePlaneAttackOrReturn 重新分配：有别的敌机就改派，没有就转去巡逻。
// 仍在滑跑（起飞阶段）的飞机不拆：updatePlaneAttackOrReturn 只处理巡航机，
// 拆掉之后没有任何指令会再调用 UpdateTakeoff，飞机会永远停在跑道上不动
// （实测 900 帧后仍停在跑道、速度为 0）。它们离地后由下一拍回收名额。
func (m *MissionManager) releaseSurplusAirAttackers(loads map[string]targetLoad) {
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.CurHP <= 0 || plane.CurAttackTarget == "" || !plane.IsCruising() {
			continue
		}
		if plane.AttackObjType() != object.TypePlane {
			continue
		}
		targetUID := plane.CurAttackTarget
		if loads[targetUID].planes <= maxAirAttackersPerTarget {
			continue
		}
		m.instructionSet.Remove(instr.GenInstrUid(instr.NamePlaneAttack, plane.Uid))
		removeAttackerLoad(loads, targetUID, plane.BelongShip, payloadDamage(plane))
		plane.CurAttackTarget = ""
	}
}

// updateAirfieldAlertLaunch 机场警戒起飞：不设警戒范围，从异步目标计划中
// 消费对空 / 对舰基地队列。无计划时保持待命，不在主循环扫描全场敌人。
func (m *MissionManager) updateAirfieldAlertLaunch() {
	loads := m.targetAttackerLoads()
	for _, af := range m.state.Arena.OrderedAirfields() {
		if !af.CanAlertLaunch() {
			continue
		}
		for range 2 {
			plane, targetType, targetUID, ok := m.takeOffFromBase(af, loads)
			if !ok {
				break
			}
			m.putLaunchedPlane(plane)
			plane.CurAttackTarget = targetUID
			m.instructionSet.Add(instr.NewPlaneAttack(plane.Uid, targetType, targetUID))
			addAttackerLoad(loads, targetUID, af.Uid, payloadDamage(plane))
		}
	}
}

// 更新战机武器开火相关状态
func (m *MissionManager) updatePlaneWeaponFire() {
	m.rebuildCombatBuckets()
	m.rebuildAntiMissileCandidates()
	bombReleased, rocketLaunched, torpedoLaunched := false, false, false

	// 主目标武器与自卫武器共用同一混装发射架：先处理主目标对舰弹，避免每 1 秒的
	// 自卫空空弹发射占用发射间隔，把反舰弹拖到飞进目标近防圈才放出来。
	firePrimary := func(plane *objUnit.Plane) []*objBullet.Bullet {
		enemy := m.planeFireTarget(plane)
		if enemy == nil {
			return nil
		}
		// 投放前检查飞机到预计命中点的航迹，只有陆地真正挡在
		// 鱼雷与目标之间时才放弃本次投放。
		if plane.Type == objUnit.PlaneTypeTorpedoBomber &&
			plane.TorpedoPathCrossesLand(enemy, &m.state.Core.MissionMD.MapCfg.Map) {
			m.retargetTorpedoBomber(plane, enemy.ID())
			return nil
		}
		return plane.Fire(enemy)
	}

	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.IsHelicopter() {
			// 反潜直升机由 updateHelicopterASW 统一调度，不进入固定翼的
			// 对舰/对空择敌、巡逻容量和返航判定。
			continue
		}
		if !plane.IsCruising() {
			continue
		}
		// 来袭导弹威胁优先：飞机上的防空机炮/火箭先尝试反导，成功开火后
		// 本拍不再执行对舰投放或对空自卫射击。
		if bullets := m.firePlaneAntiMissile(plane); len(bullets) > 0 {
			markBulletShooter(bullets, plane.Name, string(plane.Type))
			m.observeShots(bullets)
			if m.state.View.Camera.Contains(plane.CurPos) {
				for _, bt := range bullets {
					if bt.Type == objBullet.TypeRocket {
						rocketLaunched = true
						break
					}
				}
			}
			m.state.Arena.ForwardingBullets = append(m.state.Arena.ForwardingBullets, bullets...)
			continue
		}
		// 现代对舰喷气机先打主目标的空射反舰弹；主目标本拍没开火时才做自卫射击。
		// 其余飞机保持先自卫后主目标的旧顺序。
		primaryFirst := plane.DefensiveCannons && plane.AttackObjType() == object.TypeShip
		if !primaryFirst {
			// 对舰机型飞行途中的自卫防空火力（与主目标攻击互不影响）
			m.updatePlaneDefensiveFire(plane)
		}

		bullets := firePrimary(plane)
		if len(bullets) == 0 {
			if primaryFirst {
				m.updatePlaneDefensiveFire(plane)
			}
			continue
		}
		{
			markBulletShooter(bullets, plane.Name, string(plane.Type))
			m.observeShots(bullets)
			// 镜头内的才统计
			if m.state.View.Camera.Contains(plane.CurPos) {
				for _, bt := range bullets {
					// 统计一个就好，不要吵吵
					if bombReleased || rocketLaunched || torpedoLaunched {
						break
					}
					if bt.Type == objBullet.TypeBomb || bt.Type == objBullet.TypeDepthCharge {
						bombReleased = true
					} else if bt.Type == objBullet.TypeRocket {
						rocketLaunched = true
					} else if bt.Type == objBullet.TypeTorpedo {
						torpedoLaunched = true
					}
				}
			}
			m.state.Arena.ForwardingBullets = append(m.state.Arena.ForwardingBullets, bullets...)
		}
	}

	if !m.headless {
		m.weaponFirePlayer.PlayPlaneFire(bombReleased, rocketLaunched, torpedoLaunched)
	}
}

// planeFireTarget 优先返回飞机当前追击目标；目标不在射程内或缺失时再选择其他候选。
// 这样战斗机不会因为随机切目标而把机头对准射界外的敌人。
func (m *MissionManager) planeFireTarget(plane *objUnit.Plane) objUnit.Hurtable {
	// 空射导弹按任务目标发射，不拿路过的敌人当机会目标；否则长射程武器会在
	// 起飞后把第一枚弹打给射程内最随机的敌人，也破坏“先飞出去再发射”的出击节奏。
	if len(plane.Weapon.Missiles) > 0 {
		return m.preferredPlaneFireTarget(plane)
	}
	if target := m.preferredPlaneFireTarget(plane); target != nil {
		return target
	}
	candidates := m.planeFireCandidates(plane)
	if len(candidates) == 0 {
		return nil
	}
	return candidates[objUnit.RandIntn(len(candidates))]
}

// preferredPlaneFireTarget 优先返回当前追击目标，前提是目标有效且位于武器最大射程内。
func (m *MissionManager) preferredPlaneFireTarget(plane *objUnit.Plane) objUnit.Hurtable {
	if plane.CurAttackTarget == "" {
		return nil
	}
	if target := m.state.Arena.Planes[plane.CurAttackTarget]; target != nil && m.canPlaneFireAtTarget(plane, target) {
		return target
	}
	if target := m.state.Arena.Ships[plane.CurAttackTarget]; target != nil && m.canPlaneFireAtTarget(plane, target) {
		return target
	}
	return nil
}

// planeFireCandidates 收集飞机当前最大射程内、且类型符合攻击模式的敌我目标。
func (m *MissionManager) planeFireCandidates(plane *objUnit.Plane) []objUnit.Hurtable {
	if !plane.Weapon.AnyReloaded() {
		return nil
	}
	candidates := []objUnit.Hurtable{}
	switch plane.AttackObjType() {
	case object.TypePlane:
		m.combatBuckets.eachPlane(
			plane.CurPos.RX, plane.CurPos.RY, plane.Weapon.MaxToPlaneRange,
			func(enemy *objUnit.Plane) bool {
				if m.canPlaneFireAtTarget(plane, enemy) {
					candidates = append(candidates, enemy)
				}
				return false
			},
		)
	case object.TypeShip:
		m.combatBuckets.eachShip(
			plane.CurPos.RX, plane.CurPos.RY, plane.Weapon.MaxToShipRange,
			func(enemy *objUnit.BattleShip) bool {
				if m.canPlaneFireAtTarget(plane, enemy) {
					candidates = append(candidates, enemy)
				}
				return false
			},
		)
		m.combatBuckets.eachPlane(
			plane.CurPos.RX, plane.CurPos.RY, plane.Weapon.MaxToShipRange,
			func(enemy *objUnit.Plane) bool {
				if m.canPlaneFireAtTarget(plane, enemy) {
					candidates = append(candidates, enemy)
				}
				return false
			},
		)
	}
	return candidates
}

// canPlaneFireAtTarget 判断目标是否敌方、类型是否匹配，以及是否在对应武器最大射程内。
// 射界与装填仍由具体武器在 Fire 阶段检查。
func (m *MissionManager) canPlaneFireAtTarget(plane *objUnit.Plane, target objUnit.Hurtable) bool {
	if target == nil || target.Player() == plane.Player() {
		return false
	}
	switch plane.AttackObjType() {
	case object.TypePlane:
		return target.ObjType() == object.TypePlane &&
			plane.CurPos.Distance(target.MovementState().CurPos) <= plane.Weapon.MaxToPlaneRange
	case object.TypeShip:
		switch enemy := target.(type) {
		case *objUnit.BattleShip:
			// 被派去攻击的敌舰必须当前可见（水下潜艇只有被点亮才可见）
			if !m.state.CanSeeShip(plane.BelongPlayer, enemy) {
				return false
			}
			// 下潜潜艇只有带深弹的机型能打，普通轰炸机不会被派去俯冲
			if enemy.Submerged() {
				return plane.HasAntiSubWeapon() &&
					plane.CurPos.Distance(enemy.CurPos) <= plane.Weapon.MaxToShipRange
			}
			return plane.CurPos.Distance(enemy.CurPos) <= plane.Weapon.MaxToShipRange
		case *objUnit.Plane:
			return plane.Type != objUnit.PlaneTypeTorpedoBomber && enemy.IsOnGround() &&
				plane.CurPos.Distance(enemy.CurPos) <= plane.Weapon.MaxToShipRange
		}
	}
	return false
}

// updatePlaneDefensiveFire 对舰机型（轰炸机/鱼雷机）飞行途中的自卫防空火力：
// 以往对空开火目标只来自 AttackObjType（对舰机型只会打敌舰与地面目标），
// 导致轰炸机在空中被战斗机咬住时炮塔全程哑火、纯挨打。这里扫描射程内的
// 空中敌机并还击，具体能否开火由武器自行过滤——Gun.Fire 只响应
// antiAircraft 武器且要求目标在射界/射程内，炸弹/鱼雷释放器不会对空中
// 目标投放，因此自卫火力不会误投弹药，也不打断既定的对舰攻击节奏。
// 每帧至多集火一个自卫目标：一次开火后相关炮塔即进入装填，其余炮塔
// 等下一帧再对其他目标开火，与 updateShipWeaponFire 等一帧一目标的
// 择敌模式保持一致。
func (m *MissionManager) updatePlaneDefensiveFire(plane *objUnit.Plane) {
	// 战斗机的对空交战由主目标逻辑负责；无对空武力的机型 MaxToPlaneRange 为 0
	if plane.AttackObjType() != object.TypeShip || plane.Weapon.MaxToPlaneRange <= 0 {
		return
	}
	if !plane.Weapon.AntiAircraftReady() {
		return
	}
	m.combatBuckets.eachPlane(
		plane.CurPos.RX, plane.CurPos.RY, plane.Weapon.MaxToPlaneRange,
		func(enemy *objUnit.Plane) bool {
			// 只还击空中敌机：起飞/降落中的地面目标由对舰投放逻辑处理
			if enemy.BelongPlayer == plane.BelongPlayer || !enemy.IsCruising() {
				return false
			}
			if plane.CurPos.Distance(enemy.CurPos) > plane.Weapon.MaxToPlaneRange {
				return false
			}
			bullets := plane.Fire(enemy)
			if len(bullets) == 0 {
				return false
			}
			markBulletShooter(bullets, plane.Name, string(plane.Type))
			m.observeShots(bullets)
			m.state.Arena.ForwardingBullets = append(m.state.Arena.ForwardingBullets, bullets...)
			return true
		},
	)
}

// retargetTorpedoBomber 让鱼雷机放弃当前不安全的投放对象，改为追踪其他敌舰。
// 若没有其他敌舰，则保留原指令，等飞离陆地后再尝试投放。
func (m *MissionManager) retargetTorpedoBomber(plane *objUnit.Plane, skippedTargetUid string) {
	targets := []objUnit.Hurtable{}
	for _, enemy := range m.state.Arena.OrderedShips() {
		if plane.BelongPlayer == enemy.BelongPlayer || enemy.Uid == skippedTargetUid {
			continue
		}
		targets = append(targets, enemy)
	}
	if len(targets) == 0 {
		return
	}

	enemy := targets[objUnit.RandIntn(len(targets))]
	plane.CurAttackTarget = enemy.ID()
	m.instructionSet.Add(instr.NewPlaneAttack(plane.Uid, enemy.ObjType(), enemy.ID()))
}

// targetHitRadius 返回目标矩形中心到角点的距离，单位是地图格。
// 半长不够：弹道擦过舷侧角点时，到舰心的距离可以大于舰长的一半。
func targetHitRadius(length, width float64) float64 {
	return 0.5 * math.Hypot(length, width) / constants.MapBlockSize
}

// beyondHitReach 用距离平方判断这一拍是否不可能相交。
func beyondHitReach(bx, by, tx, ty, reach float64) bool {
	dx := bx - tx
	dy := by - ty
	return dx*dx+dy*dy > reach*reach
}

// depthChargeShouldExplode 深弹 / 火箭深弹到瞄准点附近 / 越过瞄准点 / 寿命耗尽 / 直接砸中舰体时引爆。
func (m *MissionManager) depthChargeShouldExplode(bt *objBullet.Bullet) bool {
	if bt.Life <= 0 {
		return true
	}
	if bt.ProximityRadius > 0 && bt.CurPos.Near(bt.TargetPos, bt.ProximityRadius) {
		return true
	}
	radians := bt.Rotation * math.Pi / 180
	along := (bt.CurPos.RX-bt.TargetPos.RX)*math.Sin(radians) -
		(bt.CurPos.RY-bt.TargetPos.RY)*math.Cos(radians)
	if along >= 0 {
		return true
	}
	// 深弹从投弹舰舰尾投放，起点就在本方舰体内；不能把自己当成「直接砸中舰体」。
	// 火箭深弹从发射器前方出管，也不靠砸中舰体引爆，交给近炸 / 越过瞄准点 / 寿命判定。
	if bt.Type != objBullet.TypeDepthCharge {
		return false
	}
	return m.insideAnyHull(bt.CurPos, bt.Shooter)
}

// 深弹 / 火箭深弹落点的距离衰减：爆心满额，向外线性递减。
const (
	// depthChargeBlastCoreRatio 全额伤害核心区的半径占比。半径 30% 以内按满额结算，
	// 对应"潜艇几乎就坐在深弹上"的情况。
	depthChargeBlastCoreRatio = 0.3
	// depthChargeBlastMinFactor 爆炸边缘（半径处）保留的伤害比例。取 0.35 而不是 0，
	// 让擦边的潜艇仍吃得到伤害，也避免"刚好在半径内 / 外"出现伤害跳变。
	depthChargeBlastMinFactor = 0.35
)

// depthChargeBlastFactor 返回爆心距 distance（地图格）处的伤害系数。
// 核心区（distance <= radius*core）满额；核心区外线性衰减到半径处的 minFactor。
// radius 非法时按满额处理，避免异常数据把伤害静默清零。
func depthChargeBlastFactor(distance, radius float64) float64 {
	if radius <= 0 || math.IsNaN(radius) || math.IsInf(radius, 0) {
		return 1
	}
	// 负数距离或 NaN 都按爆心处理，不让脏数据算出 NaN 伤害。
	if !(distance > 0) {
		return 1
	}
	t := distance / radius
	if t <= depthChargeBlastCoreRatio {
		return 1
	}
	if t >= 1 {
		return depthChargeBlastMinFactor
	}
	fall := (t - depthChargeBlastCoreRatio) / (1 - depthChargeBlastCoreRatio)
	return 1 - (1-depthChargeBlastMinFactor)*fall
}

// resolveDepthChargeDamage 深弹 / 火箭深弹落点 AoE：只结算潜艇。
// 水面 / 过渡态潜艇按水面规则结算；完全下潜的还要求仍被本方探测到（盲炸无效）。
// 走 hurtShip 而不是直接 HurtBy，保证战报能记下投弹方、武器与伤害。
func (m *MissionManager) resolveDepthChargeDamage(bt *objBullet.Bullet) {
	hit := false
	bt.HitKind = "depth_charge"
	// HurtBy 按 bt.Damage 结算，这里按爆心距临时缩放，让同一枚深弹对距离不同的潜艇
	// 造成不同伤害；结算完必须还原，避免污染弹体后续的战报与统计。
	baseDamage := bt.Damage
	m.combatBuckets.eachShip(
		bt.CurPos.RX, bt.CurPos.RY, bt.BlastRadius,
		func(ship *objUnit.BattleShip) bool {
			if ship.CurHP <= 0 || ship.Type != objUnit.ShipTypeSubmarine {
				return false
			}
			if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == ship.BelongPlayer {
				return false
			}
			if ship.Submerged() && !m.state.CanSeeShip(bt.BelongPlayer, ship) {
				return false
			}
			distance := ship.CurPos.Distance(bt.CurPos)
			if distance > bt.BlastRadius {
				return false
			}
			bt.Damage = baseDamage * depthChargeBlastFactor(distance, bt.BlastRadius)
			m.hurtShip(ship, bt)
			hit = true
			return false
		},
	)
	bt.Damage = baseDamage
	if hit {
		bt.HitObjType = object.TypeShip
	} else {
		bt.HitObjType = object.TypeWater
	}
}

// nuclearMissileShouldDetonate 判断核导弹是否应在这一拍引爆。
// 核弹头不要求直击舰体：进入杀伤半径后，等飞到离追踪点最近的一拍再引爆，
// 避免在杀伤圈边缘提前炸开导致目标只吃最低伤害。追踪点使用 GuidePos，
// 不用发射瞬间的 TargetPos——后者是提前量点，目标机动后已经过期。
func (m *MissionManager) nuclearMissileShouldDetonate(bt *objBullet.Bullet) bool {
	if !bt.Nuclear || bt.BlastRadius <= 0 {
		return false
	}
	// 寿命耗尽：原地引爆，核弹不会无声消失。弹道导弹会飞越陆地，
	// 不能把「当前在地图上空」当成撞地，否则会在半路提前炸开。
	if bt.Life <= 0 {
		return true
	}
	guide := bt.GuidePos
	distance := bt.CurPos.Distance(guide)
	// 贴脸：立即引爆，保证直击 / 极近距离一定结算。
	if distance <= nuclearMissileFuseRadius {
		return true
	}
	if distance > bt.BlastRadius {
		return false
	}
	// 已经飞过最近点：速度方向 (sin, -cos) 与「弹 -> 追踪点」方向的点积 <= 0。
	radians := bt.Rotation * math.Pi / 180
	sinR, cosR := math.Sin(radians), math.Cos(radians)
	dx, dy := guide.RX-bt.CurPos.RX, guide.RY-bt.CurPos.RY
	return sinR*dx-cosR*dy <= 0
}

// resolveNuclearDamage 结算核爆 AoE：杀伤半径内所有水面舰船与飞机按爆心距衰减受伤。
// 核爆从上方压下，装甲按垂直带结算；结算期间临时改写 bt.Damage / bt.Plunge，
// 结束后还原，避免污染弹体后续的战报与统计。
func (m *MissionManager) resolveNuclearDamage(bt *objBullet.Bullet) {
	bt.HitKind = "nuclear_blast"
	baseDamage, basePlunge := bt.Damage, bt.Plunge
	bt.Plunge = 1
	hitShip, hitPlane := false, false
	m.combatBuckets.eachShip(
		bt.CurPos.RX, bt.CurPos.RY, bt.BlastRadius,
		func(ship *objUnit.BattleShip) bool {
			if ship.CurHP <= 0 || ship.Submerged() {
				return false
			}
			if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == ship.BelongPlayer {
				return false
			}
			distance := ship.CurPos.Distance(bt.CurPos)
			if distance > bt.BlastRadius {
				return false
			}
			// 沿用深弹的线性衰减：核心 30% 满额，边缘保留 35%。
			bt.Damage = baseDamage * depthChargeBlastFactor(distance, bt.BlastRadius)
			m.hurtShip(ship, bt)
			hitShip = true
			return false
		},
	)
	m.combatBuckets.eachPlane(
		bt.CurPos.RX, bt.CurPos.RY, bt.BlastRadius,
		func(plane *objUnit.Plane) bool {
			if plane.CurHP <= 0 {
				return false
			}
			if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == plane.BelongPlayer {
				return false
			}
			distance := plane.CurPos.Distance(bt.CurPos)
			if distance > bt.BlastRadius {
				return false
			}
			bt.Damage = baseDamage * depthChargeBlastFactor(distance, bt.BlastRadius)
			m.hurtPlane(plane, bt)
			hitPlane = true
			return false
		},
	)
	bt.Damage, bt.Plunge = baseDamage, basePlunge
	switch {
	case hitShip:
		bt.HitObjType = object.TypeShip
	case hitPlane:
		bt.HitObjType = object.TypePlane
	default:
		bt.HitObjType = m.bulletFallObjType(bt)
	}
}

// 更新弹药状态
func (m *MissionManager) updateShotBullets() {
	m.updateSubmarineDecoys()
	m.updateSubmarineTorpedoDefense()
	releasedWarheads := []*objBullet.Bullet{}
	for i := 0; i < len(m.state.Arena.ForwardingBullets); i++ {
		bt := m.state.Arena.ForwardingBullets[i]
		m.guideBullet(bt)
		bt.Forward()
		// 分体导弹飞到抛离点后，把当前尾级作为独立物体加入战场；
		// 三级导弹可能在同一拍或连续几拍抛出多个助推段。
		for {
			booster := bt.TakeJettisonedBooster()
			if booster == nil {
				break
			}
			m.state.Arena.Boosters = append(m.state.Arena.Boosters, booster)
		}
		// 发射助推器按时间抛离后才判断末段；进入后抛掉巡航级，主弹体切到终段贴图。
		bt.UpdateTerminalSprint(objUnit.RandFloat64)
		if stage := bt.TakeTerminalJettisonedStage(); stage != nil {
			m.state.Arena.Boosters = append(m.state.Arena.Boosters, stage)
		}
		// 三叉戟母弹飞到目标附近后释放 7 枚分弹头；母弹随后退出结算。
		if warheads := bt.TakeReleasedWarheads(); len(warheads) > 0 {
			releasedWarheads = append(releasedWarheads, warheads...)
		}
		// 反潜导弹飞到目标附近后入水（整弹，或抛掉助推段后的前段），
		// 按普通反潜鱼雷继续追踪目标。
		if bt.SplashdownTerminalTorpedo() {
			m.spawnTorpedoEntrySplash(bt)
		}
	}
	// 分弹头在母弹之后加入本拍列表：不额外推进一拍，下一拍开始飞向各自落点。
	if len(releasedWarheads) > 0 {
		m.state.Arena.ForwardingBullets = append(m.state.Arena.ForwardingBullets, releasedWarheads...)
	}
	m.rebuildCombatBuckets()
	// 先结算本拍所有反导命中，避免同一拍内本来会撞上舰体的导弹先造成伤害。
	m.resolveMissileInterceptions()

	// 结算伤害
	resolveDamage := func(bt *objBullet.Bullet) bool {
		// 这一拍的飞行方向只算一次，粗筛和精确相交共用。
		sinR := math.Sin(bt.Rotation * math.Pi / 180)
		cosR := math.Cos(bt.Rotation * math.Pi / 180)
		prevRX := bt.CurPos.RX - sinR*bt.Speed
		prevRY := bt.CurPos.RY + cosR*bt.Speed
		// 查询半径要盖住舰体对角线，不能只按弹速，否则桶边缘的船会被漏掉。
		shipQuery := bt.Speed + maxHullHitRadius

		switch bt.TargetObjType {
		case object.TypeShip:
			m.combatBuckets.eachShip(bt.CurPos.RX, bt.CurPos.RY, shipQuery, func(ship *objUnit.BattleShip) bool {
				if bt.Shooter == ship.Uid {
					return false
				}
				// 被这艘潜艇的声诱饵吸走的鱼雷只追自航诱饵，不再命中原艇。
				if bt.DecoyTargetUID == ship.Uid {
					return false
				}
				if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == ship.BelongPlayer {
					return false
				}
				// 下潜潜艇：只有反潜弹药能命中，并且必须仍被本方探测到（盲射不结算）
				if ship.Submerged() {
					if !bt.CanHitSubmerged() || !m.state.CanSeeShip(bt.BelongPlayer, ship) {
						return false
					}
				}

				reach := ship.HitHullRadius() + bt.Speed
				if beyondHitReach(bt.CurPos.RX, bt.CurPos.RY, ship.CurPos.RX, ship.CurPos.RY, reach) {
					return false
				}
				// 危险界：舰心沿弹道方向离瞄准点太远就是打远 / 打近了。
				// 平射时弹道低伸、危险界不限制，吊射时危险界只有几十米，
				// 于是"附近落水也算跨射命中"，而"打远一个舰身"就真的脱靶。
				along := (ship.CurPos.RX-bt.TargetPos.RX)*sinR - (ship.CurPos.RY-bt.TargetPos.RY)*cosR
				if math.Abs(along) > bt.DangerSpace() {
					return false
				}
				// 多体舰逐命中矩形做线段相交：三体舰的侧体与中间区域由整宽矩形覆盖，
				// 覆盖范围之外不会误判为命中。
				if !ship.HitHullIntersectsSegment(
					prevRX, prevRY,
					bt.CurPos.RX, bt.CurPos.RY,
				) {
					return false
				}
				// 现代潜艇的末段闪避：已经撞上舰体时也要先过一次概率门。
				if bt.Type == objBullet.TypeTorpedo && ship.TryEvadeTorpedo() {
					bt.HitKind = torpedoEvadedHitKind
					bt.HitObjType = object.TypeWater
					return true
				}
				m.hurtShip(ship, bt)
				bt.HitObjType = object.TypeShip
				// 炸弹在舰体上爆炸：甲板上正在起飞的飞机同样会被掀翻。
				m.damageGroundPlanesFromShipHit(bt, ship)
				return true
			})
		case object.TypePlane:
			m.combatBuckets.eachPlane(
				bt.CurPos.RX, bt.CurPos.RY, bt.Speed+maxHullHitRadius,
				func(plane *objUnit.Plane) bool {
					if bt.Shooter == plane.Uid {
						return false
					}
					if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == plane.BelongPlayer {
						return false
					}
					// 航空炸弹只炸还在地面滑跑的飞机；投弹后目标已经离舰爬升就落空。
					if bt.Type == objBullet.TypeBomb && !plane.IsOnGround() {
						return false
					}
					if bt.ShooterObjType == object.TypeShip {
						hitChance := aaHitChance(bt.Diameter, plane.FlakVulnerability)
						if bt.Type == objBullet.TypeMissile && bt.AntiAirHitChance > 0 {
							vulnerability := plane.FlakVulnerability
							if vulnerability <= 0 {
								vulnerability = 1
							}
							hitChance = bt.AntiAirHitChance * vulnerability
						}
						if objUnit.RandFloat64() >= hitChance {
							return false
						}
					}
					reach := targetHitRadius(plane.Length, plane.Width) + bt.Speed
					if beyondHitReach(bt.CurPos.RX, bt.CurPos.RY, plane.CurPos.RX, plane.CurPos.RY, reach) {
						return false
					}
					if geometry.IsSegmentIntersectRotatedRectangle(
						prevRX, prevRY,
						bt.CurPos.RX, bt.CurPos.RY,
						plane.CurPos.RX, plane.CurPos.RY,
						plane.Length/constants.MapBlockSize,
						plane.Width/constants.MapBlockSize,
						plane.CurRotation,
					) {
						if bt.ShooterObjType == object.TypePlane && bt.Type == objBullet.TypeShell &&
							!plane.IsOnGround() {
							shooter := m.state.Arena.Planes[bt.Shooter]
							if shooter != nil && !shooter.IsOnGround() {
								chance := airToAirGunHitChance(shooter, plane)
								if chance < 1 && objUnit.RandFloat64() >= chance {
									return false
								}
							}
						}
						m.hurtPlane(plane, bt)
						bt.HitObjType = object.TypePlane
						if bt.Plunge > 0 {
							m.damageGroundPlanesNear(bt, plane.Uid)
						}
						return true
					}
					return false
				},
			)
		case object.TypeTorpedo:
			torpedo := bt.TargetTorpedo
			if torpedo == nil || torpedo == bt ||
				torpedo.HitObjType != object.TypeNone || torpedo.Life <= 0 {
				return false
			}
			if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == torpedo.BelongPlayer {
				return false
			}
			reach := bt.Speed + torpedo.Speed +
				0.5*math.Hypot(torpedoHitLengthCells, torpedoHitWidthCells)
			if beyondHitReach(bt.CurPos.RX, bt.CurPos.RY, torpedo.CurPos.RX, torpedo.CurPos.RY, reach) {
				return false
			}
			if !geometry.IsSegmentIntersectRotatedRectangle(
				prevRX, prevRY,
				bt.CurPos.RX, bt.CurPos.RY,
				torpedo.CurPos.RX, torpedo.CurPos.RY,
				torpedoHitLengthCells, torpedoHitWidthCells,
				torpedo.Rotation,
			) {
				return false
			}
			// 弹丸扫过航迹只代表「有机会」，是否引爆由单发概率决定：
			// 发射舰火控质量（按舰种） × 鱼雷战斗部诱爆系数（轻雷好打、重雷难打）。
			chance := bt.AntiTorpedoChance
			if chance <= 0 {
				chance = antiTorpedoBaseHitChance
			}
			// 一发炮弹只掷一次骰：命中框只有 0.08 格长，同一发弹可能在连续两拍
			// 都压在同一条鱼雷上，重复掷骰会让实际概率翻倍，也让调参失真。
			bt.TargetTorpedo = nil
			if objUnit.RandFloat64() >= chance*torpedo.TorpedoDetonationFactor() {
				return false
			}
			torpedo.HitObjType = object.TypeTorpedo
			bt.HitObjType = object.TypeTorpedo
			return true
		default:
			return false
		}
		return bt.HitObjType != object.TypeNone
	}

	rocketShouldExplode := func(bt *objBullet.Bullet) bool {
		// 制导弹药的瞄准点是发射瞬间的提前量，追踪后已无意义；只按寿命与
		// 与飞机的实际距离引爆，避免在旧瞄准点提前空爆。
		// 反导近炸已在 resolveMissileInterceptions 中先判定；未命中的拦截弹
		// 只在寿命耗尽时自然消失，不能拿飞机近炸条件来触发。
		if bt.TargetObjType == object.TypeMissile {
			if bt.TargetMissile != nil && bt.TargetMissile.HitObjType != object.TypeNone {
				return true
			}
			return bt.Life <= 0
		}
		if bt.Life <= 0 || (!bt.IsGuided() && bt.CurPos.Near(bt.TargetPos, bt.ProximityRadius)) {
			return true
		}
		found := false
		m.combatBuckets.eachPlane(bt.CurPos.RX, bt.CurPos.RY, bt.ProximityRadius, func(plane *objUnit.Plane) bool {
			if bt.Shooter == plane.Uid {
				return false
			}
			if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == plane.BelongPlayer {
				return false
			}
			if bt.CurPos.Distance(plane.CurPos) <= bt.ProximityRadius {
				found = true
				return true
			}
			return false
		})
		return found
	}

	// resolveRocketDamage 处理火箭及对空编程炮弹的近炸破片范围伤害。
	resolveRocketDamage := func(bt *objBullet.Bullet) {
		bt.HitKind = "airburst"
		if bt.TargetObjType == object.TypeMissile {
			// 针对导弹的拦截弹已在预结算中判定过命中；这里只剩寿命耗尽，
			// 不应再拿破片去波及附近飞机。
			bt.HitObjType = object.TypeWater
			return
		}
		baseDamage := bt.Damage
		m.combatBuckets.eachPlane(bt.CurPos.RX, bt.CurPos.RY, bt.BlastRadius, func(plane *objUnit.Plane) bool {
			if bt.Shooter == plane.Uid {
				return false
			}
			if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == plane.BelongPlayer {
				return false
			}
			distance := bt.CurPos.Distance(plane.CurPos)
			if distance > bt.BlastRadius {
				return false
			}
			// 舰射 VT 炮弹按爆心距掷一次破片命中概率；火箭/导弹保持原结算。
			// 破片命中后，伤害还要过飞机自身的 FlakVulnerability，VT 不能绕过机型防护。
			if bt.Type == objBullet.TypeShell && bt.ShooterObjType == object.TypeShip {
				chance := bt.VTFragmentChance
				if chance <= 0 {
					chance = defaultVTFragmentChance
				}
				chance *= vtShellBlastFactor(distance, bt.BlastRadius)
				if objUnit.RandFloat64() >= chance {
					return false
				}
				bt.Damage = baseDamage * vtFragmentDamageFactor(plane.FlakVulnerability)
			}
			m.hurtPlane(plane, bt)
			bt.Damage = baseDamage
			bt.HitObjType = object.TypePlane
			return false
		})
		if bt.HitObjType == object.TypeNone {
			bt.HitObjType = object.TypeWater
		}
		// VT 引信炮弹只有破片，没有火箭 / 炸弹那种明显火球；用单独的小硝烟效果，
		// 避免一轮防空弹幕在天空叠出一片“核爆”。
		if bt.Type == objBullet.TypeShell {
			m.effectSeq++
			m.state.Arena.Explosions = append(
				m.state.Arena.Explosions,
				objExplosion.NewFlakBurst(
					bt.CurPos.Copy(), bt.Rotation, bt.BelongPlayer, m.effectSeq,
				),
			)
		} else {
			m.state.Arena.Explosions = append(
				m.state.Arena.Explosions,
				objExplosion.NewRocket(bt.CurPos.Copy(), bt.Rotation, bt.BelongPlayer),
			)
		}
		if !m.headless && m.state.View.Camera.Contains(bt.CurPos) {
			m.weaponFirePlayer.PlayRocketExplode()
		}
	}

	arrivedBullets, forwardingBullets := []*objBullet.Bullet{}, []*objBullet.Bullet{}
	for _, bt := range m.state.Arena.ForwardingBullets {
		// 分弹头已释放的母弹：不参与命中、伤害和特效，本拍直接从列表消失。
		if bt.MIRVSpent() {
			continue
		}
		// 已被其他弹药摧毁的目标（如被机炮拦下的鱼雷或反导击落的导弹）
		// 直接进入到达列表，不能继续推进，也不能触发 MIRV 释放或核爆。
		if bt.HitObjType != object.TypeNone {
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		// 尚未释放的 MIRV 母弹只负责飞到释放点，不按普通导弹直击。
		if bt.MIRV != nil {
			forwardingBullets = append(forwardingBullets, bt)
			continue
		}
		// 核导弹：进入杀伤半径后按最近点 / 引信引爆，不走直击几何。
		if bt.Nuclear && bt.Type == objBullet.TypeMissile &&
			bt.TargetObjType == object.TypeShip && bt.BlastRadius > 0 {
			if m.nuclearMissileShouldDetonate(bt) {
				m.resolveNuclearDamage(bt)
				arrivedBullets = append(arrivedBullets, bt)
			} else {
				forwardingBullets = append(forwardingBullets, bt)
			}
			continue
		}
		// 被声诱饵骗走的鱼雷追到自航诱饵或它的最后位置后自毁，不进入普通舰体命中。
		if bt.Decoyed && bt.CurPos.Distance(bt.GuidePos) <= max(0.35, bt.Speed) {
			if bt.Decoy != nil {
				bt.Decoy.Life = 0
			}
			bt.HitKind = torpedoDecoyHitKind
			bt.HitObjType = object.TypeWater
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		// 深水炸弹 / 火箭深弹：独立引爆分支，不走通用命中结算（只伤潜艇）
		if bt.Type == objBullet.TypeDepthCharge || bt.IsASWRocket() {
			if m.depthChargeShouldExplode(bt) {
				m.resolveDepthChargeDamage(bt)
				arrivedBullets = append(arrivedBullets, bt)
			} else {
				forwardingBullets = append(forwardingBullets, bt)
			}
			continue
		}
		if bt.HasAirburst() {
			if rocketShouldExplode(bt) {
				resolveRocketDamage(bt)
				arrivedBullets = append(arrivedBullets, bt)
			} else {
				forwardingBullets = append(forwardingBullets, bt)
			}
			continue
		}
		// 迷失的弹药，要及时消亡（如鱼雷没命中）
		if bt.Life <= 0 {
			bt.HitObjType = m.bulletFallObjType(bt)
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		// 鱼雷碰撞到陆地，应该不再前进
		if bt.Type == objBullet.TypeTorpedo && m.state.Core.MissionMD.MapCfg.Map.IsLand(bt.CurPos.MX, bt.CurPos.MY) {
			bt.HitObjType = object.TypeLand
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		// 平射弹药碰到就爆炸，吊射弹药在瞄准点附近结算跨射
		if resolveDamage(bt) {
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		// 越过瞄准点的吊射弹药落水：结算落点爆炸，不再前进（平射弹药 DangerSpace 无限，永不触发）
		if bt.PassedAim() {
			if !m.damageGroundPlanesNear(bt, "") {
				bt.HitObjType = m.bulletFallObjType(bt)
			}
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		forwardingBullets = append(forwardingBullets, bt)
	}

	// 反鱼雷炮弹可能在鱼雷已经推进过本拍之后才命中它：这里统一把本拍
	// 新标记为已命中的弹药移入到达列表，避免被拦截的鱼雷再存活一帧。
	keptBullets := forwardingBullets[:0]
	for _, bt := range forwardingBullets {
		if bt.HitObjType != object.TypeNone {
			arrivedBullets = append(arrivedBullets, bt)
			continue
		}
		keptBullets = append(keptBullets, bt)
	}

	// 继续塔塔开的，保留
	m.state.Arena.ForwardingBullets = keptBullets
	// 到达弹药只结算一次：把本发弹药累计的实际伤害记到开火方，
	// 包括暴击、溢出伤害与落点范围伤害。已到达弹药不会再飞，不会重复记账。
	for _, bt := range arrivedBullets {
		m.state.Stats.RecordDamage(bt.BelongPlayer, bt.RealDamage)
	}
	// 已经到达目标地点的，转换成爆炸 & 伤害数值
	for _, bt := range arrivedBullets {
		// 击中的是战舰 / 飞机，才会有伤害数值
		if bt.HitObjType != object.TypeShip && bt.HitObjType != object.TypePlane {
			continue
		}

		if m.state.UI.GameOpts.DisplayDamageNumber {
			fontSize, clr := 0.0, colorx.White
			switch bt.CriticalType {
			case objBullet.CriticalTypeNone:
				fontSize, clr = float64(16), colorx.White
			case objBullet.CriticalTypeThreeTimes:
				fontSize, clr = float64(20), colorx.Yellow
			case objBullet.CriticalTypeTenTimes:
				fontSize, clr = float64(24), colorx.Red
			}
			// DEBUG: 调试用逻辑，区分敌我伤害
			if m.state.UI.DebugFlags.DamageColorByTeam {
				if bt.BelongPlayer == m.state.Player.CurPlayer {
					clr = colorx.Cyan
				} else {
					clr = colorx.DarkRed
				}
			}
			flagText := objMark.DamageFlagText(bt.RealDamage)
			mark := objMark.NewText(bt.CurPos, flagText, fontSize, clr, 20)
			m.state.UI.GameMarks[mark.ID] = mark
		}
	}

	// 命中特效：与伤害数字同一批到达弹药，但落水 / 落陆也要出效果，故单独一段
	if !m.state.UI.GameOpts.DisplayHitEffects {
		return
	}
	spawned := 0
	// 同一帧内落点挨得很近的命中合并成一个：一轮齐射打在同一条船上，
	// 叠十几个相同的闪光只会糊成一团大亮斑。
	spawnedPos := make([]objPos.MapPos, 0, maxHitEffectsPerFrame)
	for _, bt := range arrivedBullets {
		if spawned >= maxHitEffectsPerFrame || len(m.state.Arena.Explosions) >= maxLiveEffects {
			break
		}
		kind, scale, life, ok := hitEffect(bt)
		if !ok {
			continue
		}
		// 落在舰体内的"落水"不画水花：炮弹在命中判定前一 tick 寿命耗尽、
		// 或吊射越过瞄准点（而瞄准点就是目标舰）时都会落到舰体上，
		// 这时候泛一圈白沫看着就像水花浮在舰上。
		// 反潜导弹命中潜艇时水花就在潜艇当前位置；不能因为落在潜艇舰体内就跳过。
		antiSubMissileHit := bt.Type == objBullet.TypeMissile &&
			bt.AntiSubmarine && bt.HitObjType == object.TypeShip
		if (kind == objExplosion.KindSplash || kind == objExplosion.KindDust) &&
			!antiSubMissileHit && m.insideAnyHull(bt.CurPos, "") {
			continue
		}
		duplicated := false
		for _, pos := range spawnedPos {
			if hitEffectMerged(pos, bt.CurPos) {
				duplicated = true
				break
			}
		}
		if duplicated {
			continue
		}
		m.effectSeq++
		m.state.Arena.Explosions = append(m.state.Arena.Explosions, objExplosion.NewHitEffect(
			kind, bt.CurPos.Copy(), bt.Rotation, scale, life, m.effectSeq, bt.BelongPlayer,
		))
		spawnedPos = append(spawnedPos, bt.CurPos)
		spawned++
	}
}

// spawnTorpedoEntrySplash 在反潜导弹的末端鱼雷入水点补一圈海面水花。
// 与命中特效一样受 DisplayHitEffects 控制；落在陆地时改画尘土。
func (m *MissionManager) spawnTorpedoEntrySplash(bt *objBullet.Bullet) {
	if !m.state.UI.GameOpts.DisplayHitEffects {
		return
	}
	kind := objExplosion.KindSplash
	if mapCfg := m.state.Core.MissionMD.MapCfg; mapCfg != nil &&
		mapCfg.Map.IsLand(bt.CurPos.MX, bt.CurPos.MY) {
		kind = objExplosion.KindDust
	}
	m.effectSeq++
	m.state.Arena.Explosions = append(m.state.Arena.Explosions, objExplosion.NewHitEffect(
		kind, bt.CurPos.Copy(), bt.Rotation,
		asrocSplashCells, asrocSplashLife, m.effectSeq, bt.BelongPlayer,
	))
}

// guideBullet 推进制导弹药的纯追踪：把弹头转向目标当前位置。
// 目标被击沉 / 移除后保留最后一次已知位置，弹药继续朝该点飞行直到寿命结束。
func (m *MissionManager) guideBullet(bt *objBullet.Bullet) {
	// 无制导参数或没有记录目标（如尚未接入的机载制导）时保持直线飞行。
	if !bt.IsGuided() ||
		(bt.TargetShipUid == "" && bt.TargetPlaneUid == "" && bt.TargetMissile == nil && !bt.Decoyed) {
		return
	}
	switch {
	case bt.Decoy != nil && bt.Decoy.Life > 0:
		// 自航声诱饵持续移动，被诱走的鱼雷逐拍刷新追踪点；诱饵消失后留在最后位置。
		bt.GuidePos = bt.Decoy.Pos
	case bt.TargetMissile != nil:
		target := bt.TargetMissile
		// 目标还活着且仍被发现时持续更新追踪点；被击落后飞向最后已知点。
		if target.HitObjType == object.TypeNone && target.Life > 0 &&
			m.missileDetected(bt.BelongPlayer, target) {
			bt.GuidePos = target.CurPos
		}
	case bt.TargetShipUid != "":
		if target, ok := m.state.Arena.Ships[bt.TargetShipUid]; ok && target != nil {
			// 失去探测后只飞最后已知点，不再读真实位置（否则会从航迹泄露潜艇位置）
			if m.state.CanSeeShip(bt.BelongPlayer, target) {
				bt.GuidePos = target.CurPos
			}
		}
	case bt.TargetPlaneUid != "":
		if target, ok := m.state.Arena.Planes[bt.TargetPlaneUid]; ok && target != nil {
			// 飞机没有「下潜」语义，但仍受迷雾约束：看不见就飞最后已知点。
			if m.state.SeenBy(bt.BelongPlayer, target.CurPos.MX, target.CurPos.MY) {
				bt.GuidePos = target.CurPos
			}
		}
	}
	// 制导炸弹的落点判定仍参考 TargetPos；目标机动后必须把瞄准点跟到当前追踪点，
	// 否则旧的提前量落点会让「越过瞄准点」提前成立，炸弹在追上目标前就落水。
	if bt.Type == objBullet.TypeBomb {
		bt.TargetPos = bt.GuidePos
	}
	before := bt.Rotation
	maxTurn := homingTurnPerTick(bt.TerminalTurnRate())
	bt.SteerTowardsOffset(bt.GuidePos, maxTurn, bt.TerminalWeaveOffset())
	if bt.Fuel > 0 {
		// 直飞消耗 1 拍燃料；转弯按本拍实际转角 / 最大转角额外消耗。
		// 燃料耗尽后保留惯性飞行，但不再制导，避免无限追机动目标。
		turned := math.Abs(math.Mod(bt.Rotation-before+540, 360) - 180)
		burn := 1.0
		if maxTurn > 0 {
			burn += missileTurnFuelPenalty * turned / maxTurn
		}
		bt.Fuel -= burn
		if bt.Fuel <= 0 {
			bt.Fuel = 0
			bt.Guidance = nil
		}
	}
}

// missileTurnFuelPenalty 导弹满舵转弯时额外消耗的燃料比例：直飞 1，满舵 1.5。
const missileTurnFuelPenalty = 0.5

// homingTurnPerTick 把配置的「度/秒」换算成「度/拍」。
// 模拟固定为 60 拍/秒，速度档只改变每帧推进的拍数，不改变单拍转角。
func homingTurnPerTick(turnRate float64) float64 {
	return turnRate / float64(constants.MaxTPS)
}

// hitEffectMerged 判断两个落点是否近到可以合并成一个特效（同帧齐射）。
func hitEffectMerged(a, b objPos.MapPos) bool {
	dx, dy := a.RX-b.RX, a.RY-b.RY
	return dx*dx+dy*dy < hitEffectMergeDistance*hitEffectMergeDistance
}

// insideAnyHull 返回落点是否落在某条舰的舰体内，ignoreUID 用于排除指定的舰（如投弹者自己）。
func (m *MissionManager) insideAnyHull(pos objPos.MapPos, ignoreUID string) bool {
	inside := false
	m.combatBuckets.eachShip(pos.RX, pos.RY, maxHullHitRadius, func(ship *objUnit.BattleShip) bool {
		if ship.Uid == ignoreUID {
			return false
		}
		// 多体舰按各船体矩形判断，落点落在船体之间的空隙不算入舰。
		if ship.HitHullContainsPoint(pos.RX, pos.RY) {
			inside = true
			return true
		}
		return false
	})
	return inside
}

const (
	// 命中特效的口径分档沿用对空命中率的三档：≤40mm / 41-155mm / >155mm
	smallCaliberDiameter = 40
	heavyCaliberDiameter = 155

	// 命中爆炸的目标直径（地图格）：够看清是"打中了"，但远小于舰身
	// （战舰身长约 2-3 格），不会像早期那样盖住整条船
	smallHitCells  = 0.22
	mediumHitCells = 0.34
	heavyHitCells  = 0.5

	// 命中爆炸的持续 tick 数（60 tick = 1 秒）：亮核只占前段，硝烟铺满整段
	smallHitLife  = 20
	mediumHitLife = 26
	heavyHitLife  = 32

	// 炸弹命中舰体：比最大口径炮弹更明显，但仍远小于舰身
	bombHitCells = 0.7
	bombHitLife  = 40

	// 深水炸弹落点：水柱要明显大于普通炮弹，才能看出"这一片被炸过"
	depthChargePlumeCells  = 1.6
	depthChargePlumeLife   = 50
	depthChargeSplashCells = 2.4
	depthChargeSplashLife  = 46

	// 刺猬弹 24 发同帧齐投；若每发都画 2.4 格深弹水花，整片海面会糊成白色。
	// 命中水柱和水花都明显缩小、缩短，保留落点覆盖感即可。
	hedgehogPlumeCells  = 0.8
	hedgehogPlumeLife   = 26
	hedgehogSplashCells = 0.55
	hedgehogSplashLife  = 20

	// 250mm 65 式火箭深弹：弹体是火箭，战斗部比 300 磅深弹小，落点效果取两者之间
	aswRocketPlumeCells  = 1.0
	aswRocketPlumeLife   = 40
	aswRocketSplashCells = 1.2
	aswRocketSplashLife  = 40

	// 落水水花 / 落陆尘土的目标直径（地图格）按口径档位索引，见下方 splashCells / dustCells
	// 炸弹落点比同口径炮弹更铺开
	bombSplashCells = 0.8
	// 鱼雷命中舰体：水下爆炸水柱
	torpedoPlumeCells = 0.7
	// 反鱼雷机炮击毁鱼雷：海面小水花
	interceptSplashCells = 0.5
	interceptSplashLife  = 30
	// 反舰导弹命中舰体：半穿甲战斗部当量远超同口径炮弹，火球比重磅炸弹更大、亮得更久
	missileHitCells = 1.0
	missileHitLife  = 40
	// 导弹燃料耗尽 / 脱靶落水：弹体大，水花要明显大于普通炮弹
	missileSplashCells = 0.9
	missileSplashLife  = 50
	// ASROC 弹体入水：飞到目标附近鱼雷入水、近距离未分离直接命中潜艇，
	// 海面水花都要比普通脱靶导弹更大
	asrocSplashCells = 1.1
	asrocSplashLife  = 55
	// 撞击命中：整舰动能冲击，闪光要明显大于普通大口径炮弹
	ramHitCells = 1.4
	ramHitLife  = 36

	// 核爆：整片海域的空爆。视觉直径 = 2 × 杀伤半径 + 0.8 格，让冲击波环和烟环
	// 略微超出杀伤圈；8 秒生命周期给完整火球序列和慢速烟环足够的播放时间。
	nuclearBlastPaddingCells = 0.8
	nuclearBlastLife         = 480

	// 水花 / 尘土 / 水柱每帧停留 3 tick，20 帧播满约 1 秒 —— 水面涟漪散开得比闪光慢得多
	// 炸弹落点 / 鱼雷水柱的播放 tick 数
	bombSplashLife   = 60
	torpedoPlumeLife = 60

	// maxLiveEffects 同时存在的特效上限
	maxLiveEffects = 200
	// maxHitEffectsPerFrame 单帧最多生成的特效数
	maxHitEffectsPerFrame = 10
	// hitEffectMergeDistance 同一帧内落点间距小于该值（地图格）的命中合并成一个特效
	hitEffectMergeDistance = 0.25
)

// 按口径档位（0 小 / 1 中 / 2 大）索引的尺寸与帧数：
// 水花与尘土的小口径档为 0，表示不生成。
var (
	hitEffectCells = [3]float64{smallHitCells, mediumHitCells, heavyHitCells}
	hitEffectLives = [3]int{smallHitLife, mediumHitLife, heavyHitLife}
	splashCells    = [3]float64{0, 0.28, 0.45}
	dustCells      = [3]float64{0, 0.4, 0.75}
	splashLives    = [3]int{0, 60, 60}
	dustLives      = [3]int{0, 60, 60}
)

// hitEffectTier 返回口径档位：0 小口径 / 1 中口径 / 2 大口径。
func hitEffectTier(diameter int) int {
	switch {
	case diameter > heavyCaliberDiameter:
		return 2
	case diameter > smallCaliberDiameter:
		return 1
	default:
		return 0
	}
}

// isHedgehogDepthCharge 判断是否为刺猬弹；战报和特效都按发射器名区分。
func isHedgehogDepthCharge(bt *objBullet.Bullet) bool {
	return bt.Type == objBullet.TypeDepthCharge &&
		(strings.Contains(bt.WeaponName, "Hedgehog") || strings.Contains(bt.WeaponName, "Mk10"))
}

// hitEffect 返回到达弹药的命中特效参数；该弹种与落点没有对应表现时返回 false。
// 纯函数，只读弹药类型、口径与落点，便于单测。
func hitEffect(bt *objBullet.Bullet) (objExplosion.Kind, float64, int, bool) {
	// 核爆：不论命中舰船、飞机还是落水 / 落陆都要出专属多层特效。
	if bt.HitKind == "nuclear_blast" {
		return objExplosion.KindNuclearBlast, bt.BlastRadius*2 + nuclearBlastPaddingCells, nuclearBlastLife, true
	}
	// 现代潜艇的声诱饵 / 末段闪避：鱼雷在自航诱饵或规避点落水，出小水花。
	if bt.Type == objBullet.TypeTorpedo &&
		(bt.HitKind == torpedoEvadedHitKind || bt.HitKind == torpedoDecoyHitKind) {
		return objExplosion.KindSplash, interceptSplashCells, interceptSplashLife, true
	}
	// VT 引信炮弹在空爆点已经生成了专门的破片硝烟，不再补落水 / 落陆水花，
	// 否则同一个空爆点会同时出现“灰烟 + 白色水花”，仍然显得杂乱。
	if bt.Type == objBullet.TypeShell && bt.HasAirburst() {
		return objExplosion.KindFlash, 0, 0, false
	}
	// 深水炸弹：命中潜艇用水下爆炸水柱，落水给一圈更大的水花
	if bt.Type == objBullet.TypeDepthCharge {
		if isHedgehogDepthCharge(bt) {
			if bt.HitObjType == object.TypeShip {
				return objExplosion.KindTorpedoPlume, hedgehogPlumeCells, hedgehogPlumeLife, true
			}
			return objExplosion.KindSplash, hedgehogSplashCells, hedgehogSplashLife, true
		}
		if bt.HitObjType == object.TypeShip {
			return objExplosion.KindTorpedoPlume, depthChargePlumeCells, depthChargePlumeLife, true
		}
		return objExplosion.KindSplash, depthChargeSplashCells, depthChargeSplashLife, true
	}
	// 火箭深弹：飞行和尾迹按火箭弹，落点仍是深弹水柱 / 水花，但不套用 300 磅深弹的尺寸
	if bt.IsASWRocket() {
		if bt.HitObjType == object.TypeShip {
			return objExplosion.KindTorpedoPlume, aswRocketPlumeCells, aswRocketPlumeLife, true
		}
		return objExplosion.KindSplash, aswRocketSplashCells, aswRocketSplashLife, true
	}
	// 导弹燃料耗尽后落水 / 落陆：补一个明显的弹体入水水花 / 尘土。
	// 对舰 / 对空命中仍由目标自身的爆炸或空爆效果表现，避免重复叠特效。
	if bt.Type == objBullet.TypeMissile {
		// 反潜导弹还没入水就命中潜艇（近距离直击，没等到 2 格入水点）：
		// 弹体入水，在潜艇位置补一圈海面水花。已经入水转成 TypeTorpedo 的弹体
		// 走下面的鱼雷水柱分支。
		if bt.AntiSubmarine && bt.HitObjType == object.TypeShip {
			return objExplosion.KindSplash, asrocSplashCells, asrocSplashLife, true
		}
		switch bt.HitObjType {
		case object.TypeShip:
			// 反舰导弹战斗部当量大，命中舰体必须出火球；交给舰船沉没动画只会让未沉目标的命中毫无反馈。
			return objExplosion.KindFlash, missileHitCells, missileHitLife, true
		case object.TypeWater:
			return objExplosion.KindSplash, missileSplashCells, missileSplashLife, true
		case object.TypeLand:
			return objExplosion.KindDust, missileSplashCells, missileSplashLife, true
		default:
			return objExplosion.KindFlash, 0, 0, false
		}
	}
	// 火箭弹空爆在发射阶段已有自己的效果，不重复生成
	if bt.Type == objBullet.TypeRocket {
		return objExplosion.KindFlash, 0, 0, false
	}
	// 撞击：整舰冲击的大闪光
	if bt.Type == objBullet.TypeRam {
		return objExplosion.KindFlash, ramHitCells, ramHitLife, true
	}
	tier := hitEffectTier(bt.Diameter)

	switch bt.HitObjType {
	case object.TypeTorpedo:
		// 被机炮拦截的鱼雷只在水面炸出一团小水花
		return objExplosion.KindSplash, interceptSplashCells, interceptSplashLife, true
	case object.TypeShip, object.TypePlane:
		// 鱼雷命中：水下爆炸水柱，不画水面火花
		if bt.Type == objBullet.TypeTorpedo {
			return objExplosion.KindTorpedoPlume, torpedoPlumeCells, torpedoPlumeLife, true
		}
		// 命中飞机不出特效：防空弹幕命中太频繁，飞机被击落时本来就有自己的爆炸动画，
		// 再叠一层火光只会把空战画面糊住
		if bt.HitObjType == object.TypePlane {
			return objExplosion.KindFlash, 0, 0, false
		}
		cells, life := hitEffectCells[tier], hitEffectLives[tier]
		if bt.Type == objBullet.TypeBomb {
			cells, life = bombHitCells, bombHitLife
		}
		return objExplosion.KindFlash, cells, life, true
	case object.TypeWater, object.TypeLand:
		// 小口径防空弹落水 / 落陆不出效果：防空弹幕每秒可达数百次
		if tier == 0 {
			return objExplosion.KindFlash, 0, 0, false
		}
		kind, cells, life := objExplosion.KindSplash, splashCells[tier], splashLives[tier]
		if bt.HitObjType == object.TypeLand {
			kind, cells, life = objExplosion.KindDust, dustCells[tier], dustLives[tier]
		}
		if bt.Type == objBullet.TypeBomb {
			cells, life = bombSplashCells, bombSplashLife
		}
		return kind, cells, life, true
	}
	return objExplosion.KindFlash, 0, 0, false
}

// bulletFallObjType 返回弹药落点的对象类型：落在海岸/陆地记 TypeLand，其余记 TypeWater。
// 只有鱼雷会在飞行途中撞岸，炮弹与炸弹都是飞到寿命耗尽或越过瞄准点后按落点格判定，
// 表现层据此区分水花与尘土。
func (m *MissionManager) bulletFallObjType(bt *objBullet.Bullet) object.Type {
	mapCfg := m.state.Core.MissionMD.MapCfg
	if mapCfg != nil && mapCfg.Map.IsLand(bt.CurPos.MX, bt.CurPos.MY) {
		return object.TypeLand
	}
	return object.TypeWater
}
