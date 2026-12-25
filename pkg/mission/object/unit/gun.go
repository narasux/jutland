package unit

import (
	"log"
	"math"

	"github.com/mohae/deepcopy"
	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// Gun 火炮
type Gun struct {
	// 火炮名称
	Name string `json:"name"`
	// 炮弹类型
	BulletName string `json:"bulletName"`
	// 单次抛射炮弹数量（多联装炮管数）；省略时按单管 1 发处理
	BulletCount int `json:"bulletCount"`
	// 单轮点射的发数；0/1 表示一次发射只打一发（多联装仍按 BulletCount 同拍齐射）
	BurstRounds int `json:"burstRounds"`
	// 点射内相邻两发的间隔（单位: s）；仅 BurstRounds > 1 时生效，0 表示同拍打完
	BurstInterval float64 `json:"burstInterval"`
	// 装填时间（单位: s）
	ReloadTime float64 `json:"reloadTime"`
	// 射程
	Range float64 `json:"range"`
	// 造价
	FundsCost int64 `json:"fundsCost"`
	// 炮弹散布
	BulletSpread int `json:"bulletSpread"`
	// 炮弹速度
	BulletSpeed float64 `json:"bulletSpeed"`
	// 能否反舰
	AntiShip bool `json:"antiShip"`
	// 能否防空
	AntiAircraft bool `json:"antiAircraft"`
	// 舰载防空炮对飞机开火的有效射程系数；0 或省略按 1（完整射程）处理。
	// 仅影响舰炮对飞机的开火距离，不改变对舰、反导、展示射程与飞机航炮。
	AntiAircraftRangeFactor float64 `json:"antiAircraftRangeFactor"`
	// 舰射 VT 近炸炮弹每片破片的命中概率；0 或省略按默认 0.55 处理。
	VTFragmentChance float64 `json:"vtFragmentChance"`
	// 近防炮（CIWS）：初始化时在非线性射程换算后再乘 pointDefenseRangeFactor，
	// 对空/对舰/反导射程统一缩短 1/3；历史现实射程仍按 range 公里数填写。
	PointDefense bool `json:"pointDefense"`
	// 目标优先级：空 / 海 / 潜 / 陆，留空表示按默认顺序（先舰后机）。
	// 目前用于主炮：例如 76mm 双用途炮配 "air"，有飞机进入自身对空射程时先打飞机。
	Priority string `json:"priority"`
	// 能否拦截航行中的鱼雷。小口径自动炮由初始化阶段按口径推导，不写进配置。
	AntiTorpedo bool `json:"-"`
	// 对空近炸触发半径（地图格）；0 表示二战式直射命中
	ProximityRadius float64 `json:"proximityRadius"`
	// 对空爆炸伤害半径（地图格）；仅对空编程弹药使用
	BlastRadius float64 `json:"blastRadius"`
	// 相对位置
	// 0.35 -> 从中心往舰首 0.35 × 半舰长
	// -0.3 -> 从中心往舰尾 0.3 × 半舰长
	PosPercent float64
	// 挂点横向比例（0 中线，0.5 右舷边缘，-0.5 左舷边缘）
	PosLateral float64
	// 左射界 (180, 360]
	LeftFiringArc FiringArc
	// 右射界 (0, 180]
	RightFiringArc FiringArc

	// 当前火炮是否可用（如战损 / 禁用）
	Disable bool
	// 装填开始的游戏拍。0 表示还没开过火，视为已装填。
	ReloadStartTick int64
	// 本轮点射已发射的发数；0 表示没有进行中的点射
	BurstFired int `json:"-"`
}

// 火炮目标优先级取值。
const (
	// GunPriorityNone 未指定，按默认顺序（先舰后机）。
	GunPriorityNone = ""
	// GunPriorityAir 优先打飞机。
	GunPriorityAir = "air"
	// GunPriorityShip 优先打水面舰船。
	GunPriorityShip = "ship"
	// GunPrioritySubmarine 优先打潜艇（炮只能打浮航/过渡态，下潜目标由反潜武器处理）。
	GunPrioritySubmarine = "submarine"
	// GunPriorityLand 优先打陆上目标（预留，目前没有对陆目标源）。
	GunPriorityLand = "land"
)

// ValidGunPriority 判断配置的目标优先级是否合法。
func ValidGunPriority(priority string) bool {
	switch priority {
	case GunPriorityNone, GunPriorityAir, GunPriorityShip, GunPrioritySubmarine, GunPriorityLand:
		return true
	}
	return false
}

var _ AttackWeapon = (*Gun)(nil)

// IsAvailableAntiType 是否能反制该类型
func (g *Gun) IsAvailableAntiType(objType object.Type) bool {
	if g.AntiAircraft && (objType == object.TypePlane || objType == object.TypeMissile) {
		return true
	}
	if g.AntiShip && objType == object.TypeShip {
		return true
	}
	if g.AntiTorpedo && objType == object.TypeTorpedo {
		return true
	}
	return false
}

// Reloaded 是否已装填完成。点射进行中按点射间隔判断，而不是等整轮装填。
func (g *Gun) Reloaded() bool {
	if g.BurstRounds > 1 && g.BurstFired > 0 {
		return g.dueBurstRounds(SimTick()) > 0
	}
	return ticksReady(g.ReloadStartTick, g.ReloadTime)
}

// dueBurstRounds 返回本轮点射到 now 拍为止应发射、但还没发射的发数。
// BurstInterval 按秒配置，换算成拍后可能小于 1，允许同一拍出膛多发以保持平均射速。
func (g *Gun) dueBurstRounds(now int64) int {
	if g.BurstRounds <= 1 || g.BurstFired >= g.BurstRounds {
		return 0
	}
	remaining := g.BurstRounds - g.BurstFired
	if g.BurstInterval <= 0 {
		return remaining
	}
	intervalTicks := burstIntervalTicks(g.BurstInterval)
	if intervalTicks <= 0 {
		return remaining
	}
	due := int(math.Floor(float64(now-g.ReloadStartTick)/intervalTicks)) + 1 - g.BurstFired
	// 目标短暂离开射界 / 射程时 ReloadStartTick 仍在走，欠账不能在一拍内补射：
	// 单拍最多交付一个点射间隔能覆盖的发数，其余按正常节奏继续，避免出现霰弹团。
	perTickCap := max(1, int(math.Ceil(1/intervalTicks)))
	return max(0, min(min(due, remaining), perTickCap))
}

// burstIntervalTicks 把点射间隔（秒）换算成拍数；单拍时长固定，不随速度档变化。
func burstIntervalTicks(seconds float64) float64 {
	return seconds * float64(constants.MaxTPS)
}

// InShotRange 是否在射程 / 射界内。射程按挂点量，射界按舰体中心量。
func (g *Gun) InShotRange(
	shipCurRotation float64, shipPos, mountPos, targetPos objPos.MapPos,
) bool {
	if mountPos.Distance(targetPos) > g.Range {
		return false
	}
	return inFiringArc(shipCurRotation, shipPos, targetPos, g.LeftFiringArc, g.RightFiringArc)
}

// Fire 发射
func (g *Gun) Fire(shooter Attacker, enemy Hurtable) (bullets []*objBullet.Bullet) {
	// 未启用 / 重新装填中 / 对象类型不匹配，不可发射
	if g.Disable || !g.Reloaded() || !g.IsAvailableAntiType(enemy.ObjType()) {
		return
	}

	sState, eState := shooter.MovementState(), enemy.MovementState()

	curPos := sState.CurPos.Copy()
	// 炮塔挂点：纵向按半舰长百分比，横向按舷侧偏移（右舷为正）。
	mountX, mountY := weaponMountOffset(
		sState.CurRotation, shooter.GeometricSize().Length, shooterHullBeam(shooter),
		g.PosPercent, g.PosLateral,
	)
	curPos.AddRx(mountX)
	curPos.AddRy(mountY)

	bulletSpeed := g.BulletSpeed

	// 考虑提前量（依赖敌舰速度，角度）
	_, targetRx, targetRY := geometry.CalcWeaponFireAngle(
		sState.CurPos.RX, sState.CurPos.RY, bulletSpeed,
		eState.CurPos.RX, eState.CurPos.RY, eState.CurSpeed, eState.CurRotation,
	)
	targetPos := objPos.NewR(targetRx, targetRY)

	maxRange := g.Range
	if enemy.ObjType() == object.TypePlane && g.AntiAircraft && !g.PointDefense &&
		shooter.ObjType() == object.TypeShip && g.AntiAircraftRangeFactor > 0 {
		maxRange *= g.AntiAircraftRangeFactor
	}
	if curPos.Distance(targetPos) > maxRange ||
		!inFiringArc(sState.CurRotation, sState.CurPos, targetPos, g.LeftFiringArc, g.RightFiringArc) {
		return
	}
	now := SimTick()
	if now == 0 {
		now = 1
	}
	rounds := 1
	if g.BurstRounds > 1 {
		if g.BurstFired <= 0 {
			g.BurstFired = 0
			g.ReloadStartTick = now
		}
		rounds = g.dueBurstRounds(now)
		if rounds <= 0 {
			return nil
		}
	} else {
		g.ReloadStartTick = now
	}

	distance := curPos.Distance(targetPos)
	// 火炮炮弹生命值与目标距离相关，15 对于 0.4 速度的炮弹来说，相当于 6 格地图，在大多数火炮散布范围之内
	life := int(distance/bulletSpeed) + 15
	// 炮弹散布的半径，散布应该随着距离减小而减小
	rangePercent := distance / maxRange
	radius := float64(g.BulletSpread) / constants.MapBlockSize * rangePercent
	// 弹道落角随射程连续变陡：近距离平射（危险界不限制），远距离吊射（只保留跨射带），
	// 不再按口径 / 射程阈值切换直射与曲射。
	plunge := objBullet.PlungeForRange(rangePercent)
	// 点射内同一拍会交付多发：按每发的计划时刻把它沿弹道往前放相应距离，
	// 相当于把亚拍的出膛时刻插值出来。否则同拍多发自枪口重叠，弹链间距被拍率
	// 锁死在 1 拍上，1130 这种高射速炮看不出比 730 更密。
	intervalTicks := 0.0
	if g.BurstRounds > 1 && g.BurstInterval > 0 {
		intervalTicks = burstIntervalTicks(g.BurstInterval)
	}
	deltaTicks := float64(now - g.ReloadStartTick)
	radians := curPos.Angle(targetPos) * math.Pi / 180

	for r := 0; r < rounds; r++ {
		spawnPos := curPos
		if intervalTicks > 0 {
			// 该发计划出膛的拍数相对当前拍的滞后；最多补 1 拍，避免中断后的欠账被甩到远处。
			ageTicks := deltaTicks - float64(g.BurstFired)*intervalTicks
			ageTicks = min(max(ageTicks, 0), 1)
			if ageTicks > 0 {
				spawnPos = curPos.Copy()
				spawnPos.AddRx(math.Sin(radians) * ageTicks * bulletSpeed)
				spawnPos.SubRy(math.Cos(radians) * ageTicks * bulletSpeed)
			}
		}
		for i := 0; i < g.BulletCount; i++ {
			pos := targetPos.Copy()
			// RandIntn(3) - 1 算方向，RandFloat64() 算距离
			pos.AddRx(float64(RandIntn(3)-1) * RandFloat64() * radius)
			pos.AddRy(float64(RandIntn(3)-1) * RandFloat64() * radius)
			bt := objBullet.New(
				g.BulletName, spawnPos, pos,
				shooter.ID(), shooter.ObjType(), shooter.Player(),
				enemy.ObjType(), bulletSpeed, life, plunge,
			)
			bt.WeaponName = g.Name
			bt.TargetUID = enemy.ID()
			assignMissileTarget(bt, enemy)
			bt.FireDistance = distance
			bt.FireRangeRatio = rangePercent
			g.applyAirburst(bt, enemy.ObjType())
			// 反鱼雷炮弹直接记住目标鱼雷，命中结算时不需要再遍历全场弹药。
			if torpedo, ok := enemy.(*TorpedoTarget); ok {
				bt.TargetTorpedo = torpedo.Bullet
			}
			bullets = append(bullets, bt)
		}
		if g.BurstRounds > 1 {
			g.BurstFired++
			if g.BurstFired >= g.BurstRounds {
				g.BurstFired = 0
			}
		}
	}

	return bullets
}

// applyAirburst 对空/反导编程弹药挂上近炸与破片半径，对海仍走直射。
func (g *Gun) applyAirburst(bt *objBullet.Bullet, target object.Type) {
	if (target != object.TypePlane && target != object.TypeMissile) ||
		g.ProximityRadius <= 0 || g.BlastRadius <= 0 {
		return
	}
	bt.ProximityRadius = g.ProximityRadius
	bt.BlastRadius = g.BlastRadius
	bt.VTFragmentChance = g.VTFragmentChance
}

// GunMap 保存按配置名称索引的火炮模板；构造实例时会执行深拷贝。
var GunMap = map[string]*Gun{}

// NewGun 从模板创建舰船挂载使用的独立火炮实例，并设置安装位置和左右射界。
func NewGun(name string, pos WeaponMountPos, leftFireArc, rightFireArc FiringArc) *Gun {
	gun, ok := GunMap[name]
	if !ok {
		log.Fatalf("gun %s no found", name)
	}
	g := deepcopy.Copy(*gun).(Gun)
	g.PosPercent, g.PosLateral = pos.Percent, pos.Lateral
	g.LeftFiringArc = leftFireArc
	g.RightFiringArc = rightFireArc
	return &g
}
