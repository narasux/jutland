package unit

import (
	"log"
	"math"

	"github.com/mohae/deepcopy"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// MissileLauncher 舰载导弹发射装置：一个弹仓 / 发射箱按待发弹数逐发发射，
// 全部打完后才进入装填；弹药离架后由弹体制导。与火箭炮的区别是无需分组 / 散布。
type MissileLauncher struct {
	// 导弹发射装置名称
	Name string `json:"name"`
	// 导弹名称
	BulletName string `json:"bulletName"`
	// 待发弹数（多联装/弹仓容量）；0 或 1 表示单发，打完就装填
	BulletCount int `json:"bulletCount"`
	// 同一弹仓内相邻两发的发射间隔（单位: s）
	ShotInterval float64 `json:"shotInterval"`
	// 装填时间（单位: s）
	ReloadTime float64 `json:"reloadTime"`
	// 射程
	Range float64 `json:"range"`
	// 导弹巡航速度；离架初速与起飞加速由弹药配置决定
	BulletSpeed float64 `json:"bulletSpeed"`
	// 最远发射距离占标称射程的比例；0 表示用默认 0.9。
	// 留出末段机动余量，避免追到最大射程时燃料已经见底。
	LaunchRangeRatio float64 `json:"launchRangeRatio"`
	// 能否反舰
	AntiShip bool `json:"antiShip"`
	// 能否防空
	AntiAircraft bool `json:"antiAircraft"`
	// 能否反潜（ASROC 这类反潜导弹）
	AntiSubmarine bool `json:"antiSubmarine"`
	// 造价
	FundsCost int64 `json:"fundsCost"`
	// 相对位置
	PosPercent float64
	// 左射界 (180, 360]
	LeftFiringArc FiringArc
	// 右射界 (0, 180]
	RightFiringArc FiringArc

	// 当前发射装置是否可用（如战损 / 禁用）
	Disable bool
	// 本次装填开始时间（拍）
	ReloadStartTick int64
	// 最近一次发射（拍），用于同一弹仓内的发射间隔
	LatestFireTick int64
	// 本次装填周期内已发射数量
	ShotCountBeforeReload int
	// SpareAmmo 弹库中尚未装入发射架的导弹数；必须是弹仓容量的整数倍
	SpareAmmo int
}

var _ AttackWeapon = (*MissileLauncher)(nil)

const (
	// defaultMissileLaunchRangeRatio 目标在射界内时的默认最远发射比例。
	defaultMissileLaunchRangeRatio = 0.9
	// missileOffBoresightRangePenalty 离轴 180° 时额外收紧的射程比例。
	missileOffBoresightRangePenalty = 0.25
	// minMissileLaunchRangeRatio 离轴发射的最低距离比例，避免贴脸才打。
	minMissileLaunchRangeRatio = 0.5
	// maxMissileOffBoresight 超过该离轴角时，只允许近距离应急发射。
	maxMissileOffBoresight = 120.0
	// closeMissileLaunchRangeRatio 大离轴角的应急发射距离比例。
	closeMissileLaunchRangeRatio = 0.5
)

// IsAvailableAntiType 是否能反制该类型
func (m *MissileLauncher) IsAvailableAntiType(objType object.Type) bool {
	if m.AntiAircraft && objType == object.TypePlane {
		return true
	}
	return (m.AntiShip || m.AntiSubmarine) && objType == object.TypeShip
}

// magazineSize 返回弹仓容量；未配置时按单发处理。
func (m *MissileLauncher) magazineSize() int {
	if m.BulletCount > 0 {
		return m.BulletCount
	}
	return 1
}

// MagazineSize 返回弹仓容量，供初始化阶段校验备弹是否为整架装填的整数倍。
func (m *MissileLauncher) MagazineSize() int {
	return m.magazineSize()
}

// AmmoLeft 返回本发射架剩余导弹总数（含管内待发和正在装填的一批）。
func (m *MissileLauncher) AmmoLeft() int {
	return max(0, m.SpareAmmo+m.magazineSize()-m.ShotCountBeforeReload)
}

// startReload 在弹仓打空后从弹库补一整架导弹。
// 备弹按整架装填校验，弹库不足一架时返回 false，发射架保持空仓。
func (m *MissileLauncher) startReload() bool {
	size := m.magazineSize()
	if m.SpareAmmo < size {
		return false
	}
	m.SpareAmmo -= size
	m.ShotCountBeforeReload = 0
	m.ReloadStartTick = m.LatestFireTick
	return true
}

// Reloaded 是否可以发射下一发：弹仓还有待发弹、装填完成、且满足弹仓内发射间隔。
func (m *MissileLauncher) Reloaded() bool {
	if !ticksReady(m.ReloadStartTick, m.ReloadTime) {
		return false
	}
	if !ticksReady(m.LatestFireTick, m.ShotInterval) {
		return false
	}
	return m.ShotCountBeforeReload < m.magazineSize()
}

// InShotRange 是否在射程 / 射界内。
// 注意：导弹发射不再直接用它判定，因为目标在射界外时可以先夹到最近射界边缘发射；
// 该函数保留给需要严格“正对射界”的调用方 / 测试。
func (m *MissileLauncher) InShotRange(shipCurRotation float64, curPos, targetPos objPos.MapPos) bool {
	if curPos.Distance(targetPos) > m.Range {
		return false
	}
	rotation := normalizeAngle(curPos.Angle(targetPos) - shipCurRotation)
	return m.LeftFiringArc.Contains(rotation) || m.RightFiringArc.Contains(rotation)
}

// nearestArcAngle 把目标相对方位夹到最近的可发射射界边缘。
// 返回夹紧后的相对角、离轴角（度）以及是否存在可用射界。
func (m *MissileLauncher) nearestArcAngle(relative float64) (float64, float64, bool) {
	relative = normalizeAngle(relative)
	bestAngle, bestGap, found := 0.0, math.MaxFloat64, false
	check := func(arc FiringArc) {
		if arc.Start == arc.End {
			return
		}
		angle := relative
		gap := 0.0
		if !arc.Contains(relative) {
			gapStart := angleGap(relative, arc.Start)
			gapEnd := angleGap(relative, arc.End)
			if gapStart <= gapEnd {
				angle, gap = arc.Start, gapStart
			} else {
				angle, gap = arc.End, gapEnd
			}
		}
		if gap < bestGap {
			bestAngle, bestGap, found = angle, gap, true
		}
	}
	check(m.LeftFiringArc)
	check(m.RightFiringArc)
	return normalizeAngle(bestAngle), bestGap, found
}

// angleGap 两个方位角之间的最小夹角（0~180）。
func angleGap(a, b float64) float64 {
	gap := math.Mod(math.Abs(a-b), 360)
	if gap > 180 {
		gap = 360 - gap
	}
	return gap
}

// Fire 发射一枚导弹；目标可以是飞机或舰船，离架后由弹体追踪目标。
func (m *MissileLauncher) Fire(shooter Attacker, enemy Hurtable) (bullets []*objBullet.Bullet) {
	if m.Disable || !m.Reloaded() || !m.IsAvailableAntiType(enemy.ObjType()) {
		return nil
	}
	if target, ok := enemy.(*BattleShip); ok {
		// 反潜导弹只打潜艇；普通防空/反舰导弹不主动朝下潜潜艇开火。
		if target.Submerged() && !m.AntiSubmarine {
			return nil
		}
		if m.AntiSubmarine && !m.AntiShip && !m.AntiAircraft && target.Type != ShipTypeSubmarine {
			return nil
		}
	}

	sState, eState := shooter.MovementState(), enemy.MovementState()

	curPos := sState.CurPos.Copy()
	mountOffset := m.PosPercent * shooter.GeometricSize().Length / constants.MapBlockSize / 2
	curPos.AddRx(math.Sin(sState.CurRotation*math.Pi/180) * mountOffset)
	curPos.SubRy(math.Cos(sState.CurRotation*math.Pi/180) * mountOffset)

	bulletSpeed := m.BulletSpeed * config.G.SpeedMultiplier

	// 仍按等速提前量选择发射方向；制导只修正飞行中的偏差，不改变离架朝向。
	_, targetRx, targetRY := geometry.CalcWeaponFireAngle(
		sState.CurPos.RX, sState.CurPos.RY, bulletSpeed,
		eState.CurPos.RX, eState.CurPos.RY, eState.CurSpeed, eState.CurRotation,
	)
	targetPos := objPos.NewR(targetRx, targetRY)

	// 射界只限制发射架，不限制导弹：目标在射界外时，把发射方向夹到最近边缘，
	// 导弹离架后再转向目标。离轴角越大，允许的发射距离越短。
	relative := normalizeAngle(sState.CurPos.Angle(eState.CurPos) - sState.CurRotation)
	// 无制导弹药（ASROC）出管后不会转向，必须正对射界；只有制导弹药才允许夹紧边缘发射。
	unguided := objBullet.Map[m.BulletName] == nil || objBullet.Map[m.BulletName].Guidance == nil
	if unguided && !m.LeftFiringArc.Contains(relative) && !m.RightFiringArc.Contains(relative) {
		return nil
	}
	launchRelative, offBoresight, ok := m.nearestArcAngle(relative)
	if !ok {
		return nil
	}
	launchRatio := m.LaunchRangeRatio
	if launchRatio <= 0 {
		launchRatio = defaultMissileLaunchRangeRatio
	}
	// 每偏离 180° 扣 0.25 的射程余量；超过 120° 且距离仍远时干脆等目标转过来。
	launchRatio -= offBoresight / 180 * missileOffBoresightRangePenalty
	if launchRatio < minMissileLaunchRangeRatio {
		launchRatio = minMissileLaunchRangeRatio
	}
	distance := sState.CurPos.Distance(eState.CurPos)
	if distance > m.Range {
		return nil
	}
	if offBoresight > maxMissileOffBoresight &&
		distance > m.Range*closeMissileLaunchRangeRatio {
		return nil
	}
	if distance > m.Range*launchRatio {
		return nil
	}

	// 导弹绕路追踪，寿命按标称射程放宽，避免追机动目标时中途过期。
	life := int(m.Range/bulletSpeed*homingLifeRatio) + 5

	bt := objBullet.New(
		m.BulletName, curPos, targetPos,
		shooter.ID(), shooter.ObjType(), shooter.Player(),
		enemy.ObjType(), bulletSpeed, life, 0,
	)
	// 初始朝向按发射架边缘角，而不是目标方位；制导会在出管后把弹头转过去。
	bt.Rotation = normalizeAngle(sState.CurRotation + launchRelative)
	bt.Fuel = float64(life)
	bt.WeaponName = m.Name
	bt.TargetUID = enemy.ID()
	bt.FireDistance = curPos.Distance(targetPos)
	if m.Range > 0 {
		bt.FireRangeRatio = bt.FireDistance / m.Range
	}
	// 分体导弹在起飞加速段结束、刚到巡航速度时抛离助推段；
	// 目标很近时可能还没到速就已命中，这时助推器会留在弹体上一起撞上去。
	if len(bt.Sections) == 2 {
		bt.JettisonDistance = bt.BoostDistance()
	}
	if bt.IsGuided() {
		switch enemy.ObjType() {
		case object.TypePlane:
			bt.TargetPlaneUid = enemy.ID()
		case object.TypeShip:
			bt.TargetShipUid = enemy.ID()
		}
		bt.GuidePos = eState.CurPos.Copy()
	}

	// 先消耗一发待发弹；弹仓打空后才开始装填。多联装发射架不能在每发后都装填。
	m.ShotCountBeforeReload++
	m.LatestFireTick = SimTick()
	if m.LatestFireTick == 0 {
		m.LatestFireTick = 1
	}
	if m.ShotCountBeforeReload >= m.magazineSize() {
		m.startReload()
	}
	return []*objBullet.Bullet{bt}
}

// MissileLauncherMap 保存全局导弹发射装置模板。
var MissileLauncherMap = map[string]*MissileLauncher{}

// NewMissileLauncher 基于模板创建带舰体位置与射界的导弹发射装置实例。
// ammo 是该发射架的总备弹（含初始装入的一批），必须是弹仓容量的正整数倍。
func NewMissileLauncher(
	name string, posPercent float64, leftFireArc, rightFireArc FiringArc, ammo int,
) *MissileLauncher {
	launcher, ok := MissileLauncherMap[name]
	if !ok {
		log.Fatalf("missile launcher %s no found", name)
	}
	m := deepcopy.Copy(*launcher).(MissileLauncher)
	m.PosPercent = posPercent
	m.LeftFiringArc = leftFireArc
	m.RightFiringArc = rightFireArc
	size := m.magazineSize()
	if ammo <= 0 || ammo%size != 0 {
		log.Fatalf(
			"missile launcher %s ammo %d must be a positive multiple of %d",
			name, ammo, size,
		)
	}
	m.SpareAmmo = ammo - size
	return &m
}
