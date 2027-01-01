package unit

import (
	"log"
	"math"

	"github.com/mohae/deepcopy"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// torpedoFireRangeRatio 预留 10% 最大射程作为敌舰规避缓冲，避免极限距离发射。
const torpedoFireRangeRatio = 0.9

// homingLifeRatio 制导弹药转弯会绕路，寿命按标称射程放宽，否则追不上目标就会中途过期。
const homingLifeRatio = 1.5

// guidedSubmarineFrontHalfArc 潜艇制导鱼雷可由艇艏前半球攻击的最大方位角（度）。
// 发射管本身的射界仍决定出管方向；前半球内、管射界外的目标沿最近射界边缘出管后再转向。
const guidedSubmarineFrontHalfArc = 90.0

const (
	// 鱼雷扇形按目标类型使用不同的基础角度和整舰最大跨度。
	torpedoFanBaseAngleFast    = 4.0
	torpedoFanBaseAngleCruiser = 3.0
	torpedoFanBaseAngleCapital = 2.0

	torpedoFanMaxSpanFast    = 24.0
	torpedoFanMaxSpanCruiser = 18.0
	torpedoFanMaxSpanCapital = 12.0

	// torpedoSpreadRatio 相邻两条航迹在目标处的横向间距，按目标长度取值。
	// 取 1/2：横穿的目标一定会被两条相邻航迹夹住，直行的目标由中路那根负责。
	torpedoSpreadRatio = 0.5
)

// TorpedoLauncher 表示舰船鱼雷发射器的配置和局内装填状态。
type TorpedoLauncher struct {
	// 发射器名称
	Name string `json:"name"`
	// 鱼雷类型
	BulletName string `json:"bulletName"`
	// 鱼雷数量
	BulletCount int `json:"bulletCount"`
	// 发射间隔（单位: s）
	ShotInterval float64 `json:"shotInterval"`
	// 装填时间（单位: s）；没有快速装填能力时，每一轮都按这个时间装填。
	ReloadTime float64 `json:"reloadTime"`
	// 快速装填时间（单位: s）；0 表示没有快速装填能力。
	FastReloadTime float64 `json:"fastReloadTime"`
	// 快速装填轮数：模板默认值，舰船装配时可在挂载项里覆盖。
	FastReloadRounds int `json:"fastReloadRounds"`
	// 射程
	Range float64 `json:"range"`
	// 鱼雷速度
	BulletSpeed float64 `json:"bulletSpeed"`
	// 造价
	FundsCost int64 `json:"fundsCost"`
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

	// 动态参数
	// 当前鱼雷是否可用（如战损 / 禁用）
	Disable         bool
	ReloadStartTick int64
	// 最近发射的游戏拍
	LatestFireTick int64
	// 本次装填鱼雷已发射数量
	ShotCountBeforeReload int
	// 已经开始的装填轮次（从 1 开始），用于判断本轮走快速还是正常装填
	ReloadRound int

	// FanTrack 本发射器在所属扇形组里的序号（组内第几座发射器）
	FanTrack int `json:"-"`
	// FanStride 所属扇形组内的发射器数量。同一组的发射器共用一张扇面：
	// 第 0 座每轮都压在瞄准线上，其余各座按顺序消费外侧航迹，使每轮齐射都从
	// 瞄准线往外放宽一档。
	FanStride int `json:"-"`
	// FanTracks 所属扇形组的鱼雷管总数，决定扇面步长与最大跨度。
	FanTracks int `json:"-"`
	// SubmarineLaunched 本发射器属于潜艇：发射的鱼雷可以攻击下潜潜艇
	SubmarineLaunched bool `json:"-"`
	// AntiSubmarine 弹药本身是反潜鱼雷（如 Mk44）：水面舰也能攻击下潜潜艇
	AntiSubmarine bool `json:"-"`
}

var _ AttackWeapon = (*TorpedoLauncher)(nil)

// reloadSeconds 返回当前这一轮装填应使用的时间。
// 第 1..FastReloadRounds 轮使用快速装填，之后回落到 ReloadTime（正常/慢装填）。
func (lc *TorpedoLauncher) reloadSeconds() float64 {
	if lc.FastReloadTime > 0 && lc.ReloadRound <= lc.FastReloadRounds {
		return lc.FastReloadTime
	}
	return lc.ReloadTime
}

// EffectiveReloadTime 返回持续输出评估用的平均装填时间：
// 按“FastReloadRounds 轮快速 + 其后每轮慢速”折算，避免只取快速时间高估持续火力。
func (lc *TorpedoLauncher) EffectiveReloadTime() float64 {
	if lc.FastReloadTime <= 0 || lc.FastReloadRounds <= 0 {
		return lc.ReloadTime
	}
	rounds := float64(lc.FastReloadRounds)
	return (lc.FastReloadTime*rounds + lc.ReloadTime) / (rounds + 1)
}

// Reloaded 是否在重新装填 / 发射间隔
func (lc *TorpedoLauncher) Reloaded() bool {
	if !ticksReady(lc.ReloadStartTick, lc.reloadSeconds()) {
		return false
	}
	if !ticksReady(lc.LatestFireTick, lc.ShotInterval) {
		return false
	}
	return lc.ShotCountBeforeReload < lc.BulletCount
}

// InShotRange 是否在射程 & 射界内。射程按发射管挂点量，射界按舰体中心量。
func (lc *TorpedoLauncher) InShotRange(
	shipCurRotation float64, shipPos, mountPos, targetPos objPos.MapPos,
) bool {
	if mountPos.Distance(targetPos) > lc.Range*torpedoFireRangeRatio {
		return false
	}
	return inFiringArc(shipCurRotation, shipPos, targetPos, lc.LeftFiringArc, lc.RightFiringArc)
}

// Fire 发射
func (lc *TorpedoLauncher) Fire(shooter Attacker, enemy Hurtable) (bullets []*objBullet.Bullet) {
	// 未启用 / 装填中 / 对象不是战舰，不可发射
	if lc.Disable || !lc.Reloaded() || enemy.ObjType() != object.TypeShip {
		return
	}

	sState, eState := shooter.MovementState(), enemy.MovementState()

	curPos := sState.CurPos.Copy()
	// 发射管挂点：纵向按半舰长百分比，横向按舷侧偏移（右舷为正）。
	mountX, mountY := weaponMountOffset(
		sState.CurRotation, shooter.GeometricSize().Length, shooterHullBeam(shooter),
		lc.PosPercent, lc.PosLateral,
	)
	curPos.AddRx(mountX)
	curPos.AddRy(mountY)

	bulletSpeed := lc.BulletSpeed

	// 考虑提前量
	// 鱼雷慢、飞行时间长，目标的航速在这段时间里往往还在变化：刚接到命令的舰船
	// 正在起步加速，AI 每次换航路也会重排一次速度。只取发射瞬间的航速会把落点
	// 算近，整条扇面甩在目标身后——直行的目标反而永远打不到。这里按"目标继续以
	// 当前加速度加速、最多到巡航速度"预测，并从发射管位置量距离。
	targetPos, ok := torpedoLeadPoint(curPos, enemy, bulletSpeed, lc.Range/bulletSpeed)
	if !ok {
		// 目标不是战舰（正常不会走到这里）：退回通用的等速提前量算法。
		_, targetRx, targetRY := geometry.CalcWeaponFireAngle(
			curPos.RX, curPos.RY, bulletSpeed,
			eState.CurPos.RX, eState.CurPos.RY, eState.CurSpeed, eState.CurRotation,
		)
		targetPos = objPos.NewR(targetRx, targetRY)
	}

	aimPos := targetPos
	launchPos := aimPos
	if !lc.InShotRange(sState.CurRotation, sState.CurPos, curPos, aimPos) {
		// 潜艇制导鱼雷可攻击艇艏前半球内的目标：管射界只决定出管方向，
		// 前半球内、管射界外的目标先沿最近射界边缘出管，再由制导转向真正目标。
		if !lc.SubmarineLaunched || !torpedoIsGuided(lc.BulletName) {
			return
		}
		// InShotRange 同时检查射程和射界；离轴出管只放宽射界，射程仍按原门限。
		if curPos.Distance(aimPos) > lc.Range*torpedoFireRangeRatio {
			return
		}
		relative := normalizeAngle(sState.CurPos.Angle(aimPos) - sState.CurRotation)
		if relative > guidedSubmarineFrontHalfArc &&
			relative < 360-guidedSubmarineFrontHalfArc {
			return
		}
		launchRelative, _, found := nearestFiringArcAngle(
			relative, lc.LeftFiringArc, lc.RightFiringArc,
		)
		if !found {
			return
		}
		launchAngle := normalizeAngle(sState.CurRotation + launchRelative)
		radians := launchAngle * math.Pi / 180
		distance := curPos.Distance(aimPos)
		launchPos = objPos.NewR(
			curPos.RX+math.Sin(radians)*distance,
			curPos.RY-math.Cos(radians)*distance,
		)
	}
	// 水面舰普通鱼雷打不到下潜潜艇；潜艇自身鱼雷与反潜鱼雷可以
	if target, ok := enemy.(*BattleShip); ok && target.Submerged() &&
		!lc.SubmarineLaunched && !lc.AntiSubmarine {
		return
	}

	targetType := ShipTypeDefault
	targetLengthCells := 0.0
	if target, ok := enemy.(*BattleShip); ok {
		targetType = target.Type
		targetLengthCells = target.Length / constants.MapBlockSize
	}
	// 发射点到预计命中点的距离：扇面的横向间距就是在这一段距离上折算成角度的。
	aimDistance := curPos.Distance(aimPos)
	fanAngleOffset := lc.fanAngleOffset(targetType, aimDistance, targetLengthCells)

	// 鱼雷不是齐射的，是一个一个来的
	lc.ShotCountBeforeReload++

	lc.LatestFireTick = SimTick()
	if lc.LatestFireTick == 0 {
		lc.LatestFireTick = 1
	}
	// 弹药打完了，重新装填
	if lc.ShotCountBeforeReload >= lc.BulletCount {
		lc.ShotCountBeforeReload = 0
		lc.ReloadRound++
		lc.ReloadStartTick = lc.LatestFireTick
	}

	// 鱼雷的生命值就是最大射程（+5 预留）
	life := int(lc.Range/bulletSpeed) + 5

	launchPos = rotateTargetPos(curPos, launchPos, fanAngleOffset)

	// 注：鱼雷只有直射的情况，哪来的曲射？
	bt := objBullet.New(
		lc.BulletName, curPos, launchPos,
		shooter.ID(), shooter.ObjType(), shooter.Player(),
		enemy.ObjType(), bulletSpeed, life, 0,
	)
	bt.SubmarineLaunched = lc.SubmarineLaunched
	// 制导弹药记录目标身份与初始追踪点，寿命按绕路系数放宽。
	if bt.IsGuided() {
		bt.TargetShipUid = enemy.ID()
		bt.GuidePos = aimPos
		bt.Life = int(lc.Range/bulletSpeed*homingLifeRatio) + 5
	}
	return []*objBullet.Bullet{bt}
}

// torpedoIsGuided 返回该鱼雷弹药模板是否配置了制导。
func torpedoIsGuided(name string) bool {
	tpl, ok := objBullet.Map[name]
	return ok && tpl != nil && tpl.Guidance != nil
}

// torpedoLeadPoint 计算鱼雷的提前量落点：目标保持当前航向、从当前航速继续加速
// （最多到巡航速度）时，鱼雷从 origin 出发、以 bulletSpeed 飞行，两者相遇的位置。
// maxTicks 是鱼雷的寿命拍数；目标比鱼雷快、追不上时退回目标当前位置。
func torpedoLeadPoint(
	origin objPos.MapPos, enemy Hurtable, bulletSpeed, maxTicks float64,
) (objPos.MapPos, bool) {
	target, ok := enemy.(*BattleShip)
	if !ok || bulletSpeed <= 0 {
		return objPos.MapPos{}, false
	}

	ticks := 0.0
	for i := 0; i < 64; i++ {
		next := origin.Distance(target.LeadPosAt(ticks)) / bulletSpeed
		if maxTicks > 0 && next >= maxTicks {
			return target.CurPos, true
		}
		if math.Abs(next-ticks) < 1e-4 {
			ticks = next
			break
		}
		ticks = next
	}
	return target.LeadPosAt(ticks), true
}

// torpedoFanProfile 返回目标类型对应的鱼雷扇形基础步长和最大总跨度。
func torpedoFanProfile(targetType ShipType) (float64, float64) {
	switch targetType {
	case ShipTypeDestroyer, ShipTypeFrigate, ShipTypeTorpedoBoat, ShipTypeSubmarine:
		return torpedoFanBaseAngleFast, torpedoFanMaxSpanFast
	case ShipTypeBattleShip, ShipTypeAircraftCarrier, ShipTypeAmphibs,
		ShipTypeCargo, ShipTypeRepair, ShipTypeHospital:
		return torpedoFanBaseAngleCapital, torpedoFanMaxSpanCapital
	case ShipTypeCruiser, ShipTypeDefault:
		return torpedoFanBaseAngleCruiser, torpedoFanMaxSpanCruiser
	default:
		return torpedoFanBaseAngleCruiser, torpedoFanMaxSpanCruiser
	}
}

// fanAngleOffset 返回这一根鱼雷相对瞄准线的角度偏移。
//
// 航迹从中路往外排（倍数 0, +1, -1, +2, -2, …），编号 0 的航迹就是瞄准线本身，
// 所以不论管数奇偶，瞄准线上总有鱼雷。
//
// 单座组：整组只有这一条发射器，鱼雷按 0, +1, -1, +2, … 逐根向外放，一轮齐射
// 就是一张对称扇面。
//
// 多座组：一轮齐射同时出好几根。若仍按整组航迹顺次外扩，从第二轮起这一轮的几根
// 全落在上一轮外侧，瞄准线上只剩第一轮那一根，正头对进的目标会从后面几轮的缺口
// 里穿过去。所以组内第 0 座每轮都压在瞄准线上，其余各座依次消费 +1, -1, +2, -2, …
// 的航迹，每轮向外放宽一档。
//
// 步长取三者较小：目标类型的基础角、扇面最大跨度预算、以及“目标处的航迹间距为
// 半个目标长度”对应的角度。目标越远角度越小，扇面不会在远距离散成一片。
func (lc *TorpedoLauncher) fanAngleOffset(
	targetType ShipType, aimDistance, targetLengthCells float64,
) float64 {
	if lc.FanTracks <= 1 {
		return 0
	}

	baseStep, maxSpan := torpedoFanProfile(targetType)
	outermost := lc.fanOutermost()
	if outermost <= 0 {
		return 0
	}
	step := min(baseStep, maxSpan/(2*outermost))
	if aimDistance > 0 && targetLengthCells > 0 {
		interval := targetLengthCells * torpedoSpreadRatio
		step = min(step, math.Atan2(interval, aimDistance)*180/math.Pi)
	}

	return fanTrackMultiplier(lc.fanTrackIndex()) * step
}

// fanTrackIndex 本座这一根鱼雷走组内第几号航迹。
//
// 单座组逐根向外走；多座组固定第 0 座压瞄准线，其余各座按 +1, -1, +2, -2, …
// 的顺序消费航迹，于是每一轮齐射都从瞄准线往外放宽一档。
func (lc *TorpedoLauncher) fanTrackIndex() int {
	shot := max(lc.ShotCountBeforeReload, 0)
	if lc.FanStride <= 1 {
		return shot
	}
	if lc.FanTrack <= 0 {
		return 0
	}
	return 1 + shot*(lc.FanStride-1) + (lc.FanTrack - 1)
}

// fanOutermost 本组扇形最外缘航迹的倍数绝对值，用来把整张扇面收进跨度预算。
func (lc *TorpedoLauncher) fanOutermost() float64 {
	if lc.FanStride <= 1 {
		return float64(maxFanTrackMultiplier(lc.FanTracks))
	}
	// 多座组：除压瞄准线的那一座，其余 (座数-1) 座每轮各消费一根航迹。
	volleys := max(lc.FanTracks/lc.FanStride, 1)
	return math.Ceil(float64(volleys*(lc.FanStride-1)) / 2)
}

// fanTrackMultiplier 航迹序号 → 以瞄准线为 0 的倍数：0, +1, -1, +2, -2, …
func fanTrackMultiplier(track int) float64 {
	if track <= 0 {
		return 0
	}
	magnitude := float64((track + 1) / 2)
	if track%2 == 1 {
		return magnitude
	}
	return -magnitude
}

// maxFanTrackMultiplier 组内最外缘航迹的倍数绝对值。
func maxFanTrackMultiplier(tracks int) int {
	if tracks <= 1 {
		return 0
	}
	return tracks / 2
}

// rotateTargetPos 以 origin 为中心旋转目标方向，保持原预计命中距离不变。
func rotateTargetPos(origin, target objPos.MapPos, degrees float64) objPos.MapPos {
	if degrees == 0 {
		return target
	}

	distance := origin.Distance(target)
	angle := math.Mod(origin.Angle(target)+degrees+360, 360)
	radians := angle * math.Pi / 180
	return objPos.NewR(
		origin.RX+math.Sin(radians)*distance,
		origin.RY-math.Cos(radians)*distance,
	)
}

// TorpedoTarget 把航行中的鱼雷包装成武器可选中的目标。
// 反鱼雷机炮复用 Gun.Fire 的提前量、射程与射界计算，无需为鱼雷另写一套弹道。
type TorpedoTarget struct {
	Bullet *objBullet.Bullet
}

var _ Hurtable = (*TorpedoTarget)(nil)

// ID 鱼雷没有独立 UID，反鱼雷弹按 TargetTorpedo 指针结算，这里仅满足接口。
func (t *TorpedoTarget) ID() string {
	return "torpedo"
}

// Detail 调试信息。
func (t *TorpedoTarget) Detail() string {
	return "torpedo " + t.Bullet.Name
}

// Player 鱼雷所属阵营。
func (t *TorpedoTarget) Player() faction.Player {
	return t.Bullet.BelongPlayer
}

// MovementState 鱼雷的直线航迹，供提前量计算。
func (t *TorpedoTarget) MovementState() UnitMovementState {
	return UnitMovementState{
		CurPos:      t.Bullet.CurPos.Copy(),
		CurRotation: t.Bullet.Rotation,
		CurSpeed:    t.Bullet.Speed,
	}
}

// GeometricSize 鱼雷不作为舰体命中框使用，返回零值。
func (t *TorpedoTarget) GeometricSize() UnitGeometricSize {
	return UnitGeometricSize{}
}

// ObjType 鱼雷目标类型。
func (t *TorpedoTarget) ObjType() object.Type {
	return object.TypeTorpedo
}

// HurtBy 标记鱼雷被击毁。
func (t *TorpedoTarget) HurtBy(_ *objBullet.Bullet) {
	t.Bullet.HitObjType = object.TypeTorpedo
}

// TorpedoLauncherMap 保存按配置名称索引的鱼雷发射器模板。
var TorpedoLauncherMap = map[string]*TorpedoLauncher{}

// NewTorpedoLauncher 从模板创建独立发射器实例，并设置安装位置、左右射界和所属扇形组。
// fanTrack / fanStride / fanTracks 由初始化阶段按舷别分组后给出：同一舷的发射器共用
// 一张以瞄准线为中心的扇面，中轴、左舷、右舷各自成组。
// fastReloadRounds 是这艘舰实际装配时的快速装填轮数，会覆盖模板默认值。
func NewTorpedoLauncher(
	name string, pos WeaponMountPos,
	leftFireArc, rightFireArc FiringArc,
	fanTrack, fanStride, fanTracks, fastReloadRounds int,
) *TorpedoLauncher {
	launcher, ok := TorpedoLauncherMap[name]
	if !ok {
		log.Fatalf("torpedo launcher %s no found", name)
	}
	lc := deepcopy.Copy(*launcher).(TorpedoLauncher)
	lc.PosPercent, lc.PosLateral = pos.Percent, pos.Lateral
	lc.LeftFiringArc = leftFireArc
	lc.RightFiringArc = rightFireArc
	lc.FanTrack = max(fanTrack, 0)
	lc.FanStride = max(fanStride, 1)
	lc.FanTracks = max(fanTracks, 1)
	lc.FastReloadRounds = max(fastReloadRounds, 0)
	return &lc
}
