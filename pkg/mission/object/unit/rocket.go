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

// RocketLauncher 火箭/深弹发射器，按分组抛出大量直射弹药；
// SalvoSize > 1 时同一次发射动作会齐投多枚。
type RocketLauncher struct {
	// 火箭炮名称
	Name string `json:"name"`
	// 火箭弹名称
	BulletName string `json:"bulletName"`
	// 单轮装填火箭弹数量
	RocketCount int `json:"rocketCount"`
	// 单次齐射投放数量；0/1 表示每次一枚
	SalvoSize int `json:"salvoSize"`
	// 分组数量
	GroupCount int `json:"groupCount"`
	// 组内单发发射间隔（单位: s）
	ShotInterval float64 `json:"shotInterval"`
	// 分组发射间隔（单位: s）
	GroupInterval float64 `json:"groupInterval"`
	// 装填时间（单位: s）
	ReloadTime float64 `json:"reloadTime"`
	// 射程
	Range float64 `json:"range"`
	// 火箭弹散布
	BulletSpread int `json:"bulletSpread"`
	// 火箭弹速度
	BulletSpeed float64 `json:"bulletSpeed"`
	// 能否反舰
	AntiShip bool `json:"antiShip"`
	// 能否防空
	AntiAircraft bool `json:"antiAircraft"`
	// 能否攻击水下潜艇（深水炸弹 / 反潜火箭）
	AntiSubmarine bool `json:"antiSubmarine"`
	// 近炸触发半径
	ProximityRadius float64 `json:"proximityRadius"`
	// 造价
	FundsCost int64 `json:"fundsCost"`
	// 爆炸伤害半径
	BlastRadius float64 `json:"blastRadius"`
	// 相对位置
	PosPercent float64
	// 挂点横向比例（0 中线，0.5 右舷边缘，-0.5 左舷边缘）
	PosLateral float64
	// 左射界 (180, 360]
	LeftFiringArc FiringArc
	// 右射界 (0, 180]
	RightFiringArc FiringArc

	// 当前火箭炮是否可用（如战损 / 禁用）
	Disable         bool
	ReloadStartTick int64
	// 装填开始时间（毫秒时间戳）
	ReloadStartAt int64
	// 最近发射的游戏拍
	LatestFireTick int64
	// 最近发射时间（毫秒时间戳）
	LatestFireAt int64
	// 本次装填已发射数量
	ShotCountBeforeReload int
}

var _ AttackWeapon = (*RocketLauncher)(nil)

// IsAvailableAntiType 是否能反制该类型
func (r *RocketLauncher) IsAvailableAntiType(objType object.Type) bool {
	if r.AntiAircraft && objType == object.TypePlane {
		return true
	}
	if (r.AntiShip || r.AntiSubmarine) && objType == object.TypeShip {
		return true
	}
	return false
}

// Reloaded 是否已装填并满足下一枚火箭弹的发射间隔
func (r *RocketLauncher) Reloaded() bool {
	if !ticksReady(r.ReloadStartTick, r.ReloadTime) {
		return false
	}
	if r.ShotCountBeforeReload <= 0 {
		return true
	}
	groupSize := r.groupSize()
	interval := r.ShotInterval
	if r.ShotCountBeforeReload%groupSize == 0 {
		interval = r.GroupInterval
	}
	if !ticksReady(r.LatestFireTick, interval) {
		return false
	}
	return r.ShotCountBeforeReload < r.RocketCount
}

// groupSize 返回每组火箭弹数量，最后一组由剩余数量自然截断
func (r *RocketLauncher) groupSize() int {
	return max(1, int(math.Ceil(float64(r.RocketCount)/float64(max(1, r.GroupCount)))))
}

// InShotRange 是否在射程 / 射界内。射程按挂点量，射界按舰体中心量。
func (r *RocketLauncher) InShotRange(
	shipCurRotation float64, shipPos, mountPos, targetPos objPos.MapPos,
) bool {
	if mountPos.Distance(targetPos) > r.Range {
		return false
	}
	return inFiringArc(shipCurRotation, shipPos, targetPos, r.LeftFiringArc, r.RightFiringArc)
}

// Fire 发射一次火箭弹；SalvoSize > 1 时同一次调用齐投多枚，否则逐发打完
func (r *RocketLauncher) Fire(shooter Attacker, enemy Hurtable) (bullets []*objBullet.Bullet) {
	if r.Disable || !r.Reloaded() || !r.IsAvailableAntiType(enemy.ObjType()) {
		return nil
	}
	// 齐投数量受本次装填剩余弹数限制，默认 0/1 保持逐发发射。
	salvo := max(1, r.SalvoSize)
	if remain := r.RocketCount - r.ShotCountBeforeReload; salvo > remain {
		salvo = remain
	}
	if salvo <= 0 {
		return nil
	}

	sState, eState := shooter.MovementState(), enemy.MovementState()
	curPos := sState.CurPos.Copy()
	mountX, mountY := weaponMountOffset(
		sState.CurRotation, shooter.GeometricSize().Length, shooterHullBeam(shooter),
		r.PosPercent, r.PosLateral,
	)
	curPos.AddRx(mountX)
	curPos.AddRy(mountY)

	bulletSpeed := r.BulletSpeed * config.G.SpeedMultiplier
	_, targetRx, targetRY := geometry.CalcWeaponFireAngle(
		sState.CurPos.RX, sState.CurPos.RY, bulletSpeed,
		eState.CurPos.RX, eState.CurPos.RY, eState.CurSpeed, eState.CurRotation,
	)
	targetPos := objPos.NewR(targetRx, targetRY)
	if !r.InShotRange(sState.CurRotation, sState.CurPos, curPos, targetPos) {
		return nil
	}
	if target, ok := enemy.(*BattleShip); ok {
		// 普通火箭打不到下潜潜艇；深弹架 / 反潜火箭才行
		if target.Submerged() && !r.AntiSubmarine {
			return nil
		}
		// 纯反潜武器（深弹架 / 反潜火箭）只打潜艇，不朝水面舰倾泻
		if r.AntiSubmarine && !r.AntiShip && target.Type != ShipTypeSubmarine {
			return nil
		}
	}

	distance := curPos.Distance(targetPos)
	life := int(r.Range/bulletSpeed) + 5
	rangePercent := distance / r.Range
	radius := float64(r.BulletSpread) / constants.MapBlockSize * rangePercent

	for i := 0; i < salvo; i++ {
		pos := targetPos.Copy()
		pos.AddRx(float64(RandIntn(3)-1) * RandFloat64() * radius)
		pos.AddRy(float64(RandIntn(3)-1) * RandFloat64() * radius)
		bt := objBullet.New(
			r.BulletName, curPos, pos,
			shooter.ID(), shooter.ObjType(), shooter.Player(),
			enemy.ObjType(), bulletSpeed, life, 0,
		)
		bt.WeaponName = r.Name
		bt.TargetUID = enemy.ID()
		bt.FireDistance = distance
		bt.FireRangeRatio = rangePercent
		bt.ProximityRadius = r.ProximityRadius
		bt.BlastRadius = r.BlastRadius
		bullets = append(bullets, bt)
	}

	r.ShotCountBeforeReload += salvo
	r.LatestFireTick = SimTick()
	if r.LatestFireTick == 0 {
		r.LatestFireTick = 1
	}
	if r.ShotCountBeforeReload >= r.RocketCount {
		r.ShotCountBeforeReload = 0
		r.ReloadStartTick = r.LatestFireTick
	}

	return bullets
}

// RocketLauncherMap 保存全局火箭炮模板。
var RocketLauncherMap = map[string]*RocketLauncher{}

// IsASWRocketLauncher 该发射器是否为反潜火箭深弹发射器。
// 战报等只有 WeaponName 的路径用它区分「反潜火箭」与普通火箭弹。
func IsASWRocketLauncher(name string) bool {
	launcher, ok := RocketLauncherMap[name]
	return ok && launcher.AntiSubmarine
}

// NewRocketLauncher 基于模板创建带舰体位置与射界的火箭炮实例
func NewRocketLauncher(name string, pos WeaponMountPos, leftFireArc, rightFireArc FiringArc) *RocketLauncher {
	launcher, ok := RocketLauncherMap[name]
	if !ok {
		log.Fatalf("rocket launcher %s no found", name)
	}
	r := deepcopy.Copy(*launcher).(RocketLauncher)
	r.PosPercent, r.PosLateral = pos.Percent, pos.Lateral
	r.LeftFiringArc = leftFireArc
	r.RightFiringArc = rightFireArc
	return &r
}
