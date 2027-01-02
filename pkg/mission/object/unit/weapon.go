package unit

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// FiringArc 火炮射界
type FiringArc struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Contains 是否在射界内
func (f *FiringArc) Contains(angle float64) bool {
	// 排除 [0, 0], [360, 360] 的情况
	if f.Start == f.End {
		return false
	}
	return f.Start <= angle && angle <= f.End
}

// WeaponType 武器类型
type WeaponType string

const (
	// WeaponTypeAll 所有
	WeaponTypeAll WeaponType = "all"
	// WeaponTypeMainGun 主炮
	WeaponTypeMainGun WeaponType = "mainGun"
	// WeaponTypeSecondaryGun 副炮
	WeaponTypeSecondaryGun WeaponType = "secondaryGun"
	// WeaponTypeAntiAircraftGun 防空炮
	WeaponTypeAntiAircraftGun WeaponType = "antiAircraftGun"
	// WeaponTypeTorpedo 鱼雷
	WeaponTypeTorpedo WeaponType = "torpedo"
	// WeaponTypeRocket 火箭炮
	WeaponTypeRocket WeaponType = "rocket"
	// WeaponTypeMissile 导弹
	WeaponTypeMissile WeaponType = "missile"
)

// WeaponMountPos 武器挂点：纵向百分比 + 横向比例。
// Percent 与 posPercent 同口径（1.0 = 舰艏，-1.0 = 舰艉）。
// Lateral 是舰体全宽比例：0 = 中线，0.5 = 右舷边缘，-0.5 = 左舷边缘；不再使用米。
type WeaponMountPos struct {
	Percent float64 `json:"percent"`
	Lateral float64 `json:"lateral"`
}

// WeaponMetadata 武器元数据
type WeaponMetadata struct {
	Name string `json:"name"`
	// 相对位置
	// 0.35 -> 从中心往舰首 0.35 × 半舰长
	// -0.3 -> 从中心往舰尾 0.3 × 半舰长
	PosPercent float64 `json:"posPercent"`
	// Pos 显式挂点，存在时完全覆盖 PosPercent；用于把武器从甲板中线移到舷侧。
	Pos *WeaponMountPos `json:"pos"`
	// 左射界
	LeftFiringArc [2]float64 `json:"leftFiringArc"`
	// 右射界
	RightFiringArc [2]float64 `json:"rightFiringArc"`
	// FastReloadRounds 快速装填轮数（仅鱼雷发射管使用）：0 表示没有快速装填能力，
	// 1/2 表示可快速装填的轮数；省略时使用发射管模板的默认值。
	FastReloadRounds *int `json:"fastReloadRounds"`
	// Ammo 总备弹数（仅导弹发射装置使用，含管内待发弹）；必填，且必须是弹仓容量的正整数倍。
	Ammo *int `json:"ammo"`
}

// MountPos 返回实际生效的武器挂点：显式 pos 优先，否则回退到旧的 posPercent 中线挂点。
func (m WeaponMetadata) MountPos() WeaponMountPos {
	if m.Pos != nil {
		return *m.Pos
	}
	return WeaponMountPos{Percent: m.PosPercent}
}

// weaponMountOffset 把挂点参数换算成相对舰体中心的世界坐标偏移（地图格）。
// 纵向按半舰长百分比；横向按舰体全宽比例（0.5 = 舷侧边缘），随舰体航向一起旋转。
func weaponMountOffset(
	curRotation, shipLength, shipBeam, posPercent, lateral float64,
) (dx, dy float64) {
	forward := posPercent * shipLength / constants.MapBlockSize / 2
	lateralCells := lateral * shipBeam / constants.MapBlockSize
	radians := curRotation * math.Pi / 180
	sinVal, cosVal := math.Sin(radians), math.Cos(radians)
	return sinVal*forward + cosVal*lateralCells,
		-cosVal*forward + sinVal*lateralCells
}

// inFiringArc 判断目标相对舰体航向的方位是否落在左右射界内。
// 方位必须用舰体中心计算：舷侧挂点若用自己的位置算，正前方目标会偏向另一舷，
// 本来对准的目标会被 [0, 150] 这类窄射界拒之门外。
func inFiringArc(
	shipCurRotation float64, shipPos, targetPos objPos.MapPos, left, right FiringArc,
) bool {
	rotation := math.Mod(shipPos.Angle(targetPos)-shipCurRotation+360, 360)
	return left.Contains(rotation) || right.Contains(rotation)
}

// nearestFiringArcAngle 把目标相对方位夹到最近的可发射射界边缘。
// 返回夹紧后的相对角、离轴角（度）以及是否存在可用射界。
func nearestFiringArcAngle(
	relative float64, left, right FiringArc,
) (float64, float64, bool) {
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
	check(left)
	check(right)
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

// shooterHullBeam 返回攻击者用于横向挂点的舰体/机体总宽。
// 舰船优先用 hitHulls 覆盖的全宽，飞机直接用自身 width。
func shooterHullBeam(shooter Attacker) float64 {
	if ship, ok := shooter.(*BattleShip); ok {
		return ship.HullBeam()
	}
	return shooter.GeometricSize().Width
}

// TorpedoSalvoConfig 现代潜艇的鱼雷齐射节拍配置。
type TorpedoSalvoConfig struct {
	// Size 单轮鱼雷齐射最多发射数量；0 表示不限制（旧行为）。
	Size int `json:"size"`
	// Interval 同一轮齐射内相邻两枚鱼雷的补发间隔（秒）。
	Interval float64 `json:"interval"`
}

// torpedoSalvoState 单舰鱼雷齐射的运行时状态。它属于武器系统，与潜艇下潜状态无关，
// 因此挂在 ShipWeapon 下而不是 SubmarineState 里。
type torpedoSalvoState struct {
	// shots 本轮已发射数量
	shots int
	// nextShotTick 本轮下一枚补发的最早拍
	nextShotTick int64
	// cooldownTick 本轮首管装填完成、可开始下一轮的拍
	cooldownTick int64
	// cursor 下一次轮转在 order 中的位置
	cursor int
	// order 按鱼雷型号分组后的发射顺序；每组拆成前后两半，分属相邻两轮
	order []int
}

// ShipWeapon 战舰武器系统
type ShipWeapon struct {
	// 主炮元数据
	MainGunsMD []WeaponMetadata `json:"mainGuns"`
	// 副炮元数据
	SecondaryGunsMD []WeaponMetadata `json:"secondaryGuns"`
	// 防空炮元数据
	AntiAircraftGunsMD []WeaponMetadata `json:"antiAircraftGuns"`
	// 鱼雷元数据
	TorpedoesMD []WeaponMetadata `json:"torpedoes"`
	// TorpedoSalvo 现代潜艇的鱼雷齐射节拍配置。
	TorpedoSalvo TorpedoSalvoConfig `json:"torpedoSalvo"`
	// 火箭炮元数据
	RocketsMD []WeaponMetadata `json:"rockets"`
	// 导弹元数据
	MissilesMD []WeaponMetadata `json:"missiles"`
	// 释放器元数据
	ReleasersMD []WeaponMetadata `json:"releasers"`
	// 主炮
	MainGuns []*Gun
	// 副炮
	SecondaryGuns []*Gun
	// 防空炮
	AntiAircraftGuns []*Gun
	// 鱼雷
	Torpedoes []*TorpedoLauncher
	// 火箭炮
	Rockets []*RocketLauncher
	// 导弹
	Missiles []*MissileLauncher
	// 最大射程（各类武器射程最大值）
	MaxToShipRange  float64
	MaxToPlaneRange float64
	// 对航行中鱼雷的最大射程（小口径自动炮）
	MaxToTorpedoRange float64
	// 对水下潜艇的最大射程（反潜鱼雷 / 潜艇自身鱼雷）
	MaxToSubmergedRange float64
	// 反潜弹近程应急对舰的最大距离；0 表示该舰没有这种能力
	MaxToCloseSurfaceRange float64
	// 是否装备可攻击水下潜艇的武器
	HasAntiSubWeapon bool
	// 拥有的武器情况
	HasMainGun         bool
	HasSecondaryGun    bool
	HasAntiAircraftGun bool
	HasTorpedo         bool
	HasRocket          bool
	HasMissile         bool
	// 武器禁用情况
	MainGunDisabled         bool
	SecondaryGunDisabled    bool
	AntiAircraftGunDisabled bool
	TorpedoDisabled         bool
	RocketDisabled          bool
	MissileDisabled         bool
	// salvo 运行时鱼雷齐射节拍；只在本舰内使用，不参与配置序列化
	salvo torpedoSalvoState
}

// MainGunReloaded 主炮是否已装填
func (w *ShipWeapon) MainGunReloaded() bool {
	for _, g := range w.MainGuns {
		if g.Reloaded() {
			return true
		}
	}
	return false
}

// SecondaryGunReloaded 副炮是否已装填
func (w *ShipWeapon) SecondaryGunReloaded() bool {
	for _, g := range w.SecondaryGuns {
		if g.Reloaded() {
			return true
		}
	}
	return false
}

// TorpedoLauncherReloaded 鱼雷是否已装填
func (w *ShipWeapon) TorpedoLauncherReloaded() bool {
	for _, t := range w.Torpedoes {
		if t.Reloaded() {
			return true
		}
	}
	return false
}

// RocketLauncherReloaded 火箭炮是否已装填并可发射下一组
func (w *ShipWeapon) RocketLauncherReloaded() bool {
	for _, r := range w.Rockets {
		if r.Reloaded() {
			return true
		}
	}
	return false
}

// MissileLauncherReloaded 导弹发射装置是否已装填
func (w *ShipWeapon) MissileLauncherReloaded() bool {
	for _, m := range w.Missiles {
		if m.Reloaded() {
			return true
		}
	}
	return false
}

// MissilesReadyCount 返回已装填且未被单独禁用的导弹发射装置数量。
func (w *ShipWeapon) MissilesReadyCount() int {
	if w.MissileDisabled {
		return 0
	}
	ready := 0
	for _, m := range w.Missiles {
		if m != nil && !m.Disable && m.Reloaded() {
			ready++
		}
	}
	return ready
}

// AntiAircraftMissilesReadyCount 返回还有待发防空弹的已装填发射架数量；
// ASROC 这类反潜导弹不能占用对空目标名额，混装弹仓打光防空弹后也不再计数。
// 混装发射架实际可能按 loadout 顺序先打反潜/反舰，这里只是对空目标分配的上限。
func (w *ShipWeapon) AntiAircraftMissilesReadyCount() int {
	if w.MissileDisabled {
		return 0
	}
	ready := 0
	for _, m := range w.Missiles {
		if m != nil && m.HasLoadedAntiAircraft() && !m.Disable && m.Reloaded() {
			ready++
		}
	}
	return ready
}

// MissileAmmoLeft 返回全舰导弹剩余备弹总数。
func (w *ShipWeapon) MissileAmmoLeft() int {
	total := 0
	for _, m := range w.Missiles {
		if m == nil {
			continue
		}
		total += m.AmmoLeft()
	}
	return total
}

// AntiShipMissilesReadyCount 返回还有待发反舰弹的已装填发射架数量；
// 混装弹仓只要还有反舰弹就参与对舰目标分配，具体先打哪类目标由 loadout 顺序决定。
func (w *ShipWeapon) AntiShipMissilesReadyCount() int {
	if w.MissileDisabled {
		return 0
	}
	ready := 0
	for _, m := range w.Missiles {
		if m != nil && m.HasLoadedAntiShip() && !m.Disable && m.Reloaded() {
			ready++
		}
	}
	return ready
}

// AnyReloaded 是否还有一门没被禁用、并且已经能开火的武器。
func (w *ShipWeapon) AnyReloaded() bool {
	return gunsReady(w.MainGunDisabled, w.MainGuns) ||
		gunsReady(w.SecondaryGunDisabled, w.SecondaryGuns) ||
		gunsReady(w.AntiAircraftGunDisabled, w.AntiAircraftGuns) ||
		torpedoesReady(w.TorpedoDisabled, w.Torpedoes) ||
		rocketsReady(w.RocketDisabled, w.Rockets) ||
		missilesReady(w.MissileDisabled, w.Missiles)
}

func gunsReady(groupDisabled bool, guns []*Gun) bool {
	if groupDisabled {
		return false
	}
	for _, gun := range guns {
		if gun != nil && !gun.Disable && gun.Reloaded() {
			return true
		}
	}
	return false
}

func torpedoesReady(groupDisabled bool, launchers []*TorpedoLauncher) bool {
	if groupDisabled {
		return false
	}
	for _, launcher := range launchers {
		if launcher != nil && !launcher.Disable && launcher.Reloaded() {
			return true
		}
	}
	return false
}

func rocketsReady(groupDisabled bool, launchers []*RocketLauncher) bool {
	if groupDisabled {
		return false
	}
	for _, launcher := range launchers {
		if launcher != nil && !launcher.Disable && launcher.Reloaded() {
			return true
		}
	}
	return false
}

func missilesReady(groupDisabled bool, launchers []*MissileLauncher) bool {
	if groupDisabled {
		return false
	}
	for _, launcher := range launchers {
		if launcher != nil && !launcher.Disable && launcher.Reloaded() {
			return true
		}
	}
	return false
}

// PlaneWeapon 战机武器系统
type PlaneWeapon struct {
	// 机炮元数据
	GunsMD []WeaponMetadata `json:"guns"`
	// 炸弹元数据
	BombsMD []WeaponMetadata `json:"bombs"`
	// 鱼雷元数据
	TorpedoesMD []WeaponMetadata `json:"torpedoes"`
	// 火箭弹元数据
	RocketsMD []WeaponMetadata `json:"rockets"`
	// 机载导弹元数据
	MissilesMD []WeaponMetadata `json:"missiles"`
	// 最小释放间隔（秒）
	ReleaseInterval float64 `json:"releaseInterval"`
	// 同一架飞机相邻两发空射导弹的最小间隔（秒，跨挂架生效）；<=0 时只按各发射架自身的 shotInterval
	MissileInterval float64 `json:"missileInterval"`
	// SalvoSize 单次释放动作每组最多投放的挂载数；0/1 表示每次一枚。
	// 小型攻击机/俯冲轰炸机可用 2 缩短暴露在防空火力中的通场次数。
	SalvoSize int `json:"salvoSize"`
	// 最近释放时间
	LatestReleaseTick int64
	LatestReleaseAt   int64
	// 最近一次空射导弹发射拍
	LatestMissileFireTick int64
	// 固定机炮
	Guns []*Gun
	// 炸弹
	Bombs []*Releaser
	// 鱼雷
	Torpedoes []*Releaser
	// 火箭弹
	Rockets []*PlaneRocketLauncher
	// 空射导弹（一仓打完即空，空中不装填）
	Missiles []*MissileLauncher
	// 最大射程（各类武器射程最大值）
	MaxToShipRange  float64
	MaxToPlaneRange float64
	// 对水下潜艇的最大射程（反潜鱼雷 / 潜艇自身鱼雷）
	MaxToSubmergedRange float64
	// 是否装备可攻击水下潜艇的武器
	HasAntiSubWeapon bool
}

// AnyReloaded 是否还有机炮、未投放的炸弹或鱼雷、或能发射的火箭。
func (w *PlaneWeapon) AnyReloaded() bool {
	for _, gun := range w.Guns {
		if gun != nil && !gun.Disable && gun.Reloaded() {
			return true
		}
	}
	if w.hasUnreleasedOrdnance() {
		return true
	}
	for _, rocket := range w.Rockets {
		if rocket != nil && rocket.Reloaded() {
			return true
		}
	}
	for _, missile := range w.Missiles {
		if missile != nil && !missile.Disable && missile.Reloaded() {
			return true
		}
	}
	return false
}

// AntiAircraftReady 是否还有能对空开火的机炮、火箭或待发空对空导弹。
func (w *PlaneWeapon) AntiAircraftReady() bool {
	for _, gun := range w.Guns {
		if gun != nil && !gun.Disable && gun.AntiAircraft && gun.Reloaded() {
			return true
		}
	}
	for _, rocket := range w.Rockets {
		if rocket != nil && rocket.AntiAircraft && rocket.Reloaded() {
			return true
		}
	}
	for _, missile := range w.Missiles {
		if missile != nil && !missile.Disable && missile.Reloaded() &&
			missile.HasLoadedAntiAircraft() {
			return true
		}
	}
	return false
}

// hasUsableCloseAirCombatWeapon 返回除导弹外是否还带有机炮或可对空的火箭。
// 机炮只排除显式禁用的挂载，不看瞬时装填；火箭需能对空且尚未打完。
func (w *PlaneWeapon) hasUsableCloseAirCombatWeapon() bool {
	for _, gun := range w.Guns {
		if gun != nil && !gun.Disable {
			return true
		}
	}
	for _, rocket := range w.Rockets {
		if rocket != nil && rocket.AntiAircraft && !rocket.Exhausted() {
			return true
		}
	}
	return false
}

// HasLoadedAntiAircraftMissile 返回机上是否还有待发的空对空导弹（含混装弹仓）。
func (w *PlaneWeapon) HasLoadedAntiAircraftMissile() bool {
	for _, missile := range w.Missiles {
		if missile == nil || missile.Disable || missile.Unloaded {
			continue
		}
		if len(missile.Loadout) == 0 {
			if missile.AntiAircraft && missile.AmmoLeft() > 0 {
				return true
			}
			continue
		}
		if missile.HasLoadedAntiAircraft() {
			return true
		}
	}
	return false
}

// hasAirCombatLoadout 返回是否配置过对空任务使用的机炮、火箭或空对空导弹（不看可用状态与余量）。
func (w *PlaneWeapon) hasAirCombatLoadout() bool {
	for _, gun := range w.Guns {
		if gun != nil {
			return true
		}
	}
	for _, rocket := range w.Rockets {
		if rocket != nil && rocket.AntiAircraft {
			return true
		}
	}
	for _, missile := range w.Missiles {
		if missile != nil && missile.AntiAircraft {
			return true
		}
	}
	return false
}

// HasLoadedAntiShipMissile 返回机上是否还有待发的反舰导弹（含混装弹仓）。
func (w *PlaneWeapon) HasLoadedAntiShipMissile() bool {
	for _, missile := range w.Missiles {
		if missile == nil || missile.Disable || missile.Unloaded {
			continue
		}
		if len(missile.Loadout) == 0 {
			if missile.AntiShip && missile.AmmoLeft() > 0 {
				return true
			}
			continue
		}
		if missile.HasLoadedAntiShip() {
			return true
		}
	}
	return false
}

func (w *PlaneWeapon) hasUnreleasedOrdnance() bool {
	for _, bomb := range w.Bombs {
		if bomb != nil && !bomb.Released {
			return true
		}
	}
	for _, torpedo := range w.Torpedoes {
		if torpedo != nil && !torpedo.Released {
			return true
		}
	}
	return false
}

// PlaneGroup 飞机分组
type PlaneGroup struct {
	// Name 战机名称
	Name string `json:"name"`
	// MaxCount 总数量
	MaxCount int64 `json:"maxCount"`
	// TargetType 目标类型（战斗机制空，轰炸机、鱼雷机对地）
	TargetType object.Type `json:"targetType"`
	// CurCount 当前数量（起飞 -1，回收 +1）
	CurCount int64 `json:"curCount"`
}
