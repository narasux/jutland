package unit

import (
	"log"
	"math"

	"github.com/mohae/deepcopy"

	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// MissileAmmo 混装发射器中的一型导弹：装填数量与飞行参数按型号分别配置。
type MissileAmmo struct {
	// 导弹名称
	BulletName string `json:"bulletName"`
	// 装填数量（该型在弹仓内的待发弹数；混装时也是该型的总备弹）
	Count int `json:"count"`
	// 该型导弹射程（配置值为现实公里，初始化时按非线性曲线折算为地图格数）
	Range float64 `json:"range"`
	// 该型导弹巡航速度（配置值 ÷4000 = 格/拍）
	BulletSpeed float64 `json:"bulletSpeed"`
	// 能否反舰
	AntiShip bool `json:"antiShip"`
	// 能否防空
	AntiAircraft bool `json:"antiAircraft"`
	// 能否反潜
	AntiSubmarine bool `json:"antiSubmarine"`

	// 当前待发弹数
	Loaded int `json:"-"`
	// 弹库备弹数（仅单型混装支持海上再装填）
	Spare int `json:"-"`
}

// MissileLauncher 舰载导弹发射装置：一个弹仓 / 发射箱按待发弹数逐发发射，
// 全部打完后才进入装填；弹药离架后由弹体制导。与火箭炮的区别是无需分组 / 散布。
// 单型发射架用 bulletName / bulletCount；多型混装（垂发）用 loadout 列表。
type MissileLauncher struct {
	// 导弹发射装置名称
	Name string `json:"name"`
	// 单型发射架的导弹名称；配置 loadout 时忽略
	BulletName string `json:"bulletName"`
	// 单型发射架的待发弹数（多联装/弹仓容量）；配置 loadout 时忽略
	BulletCount int `json:"bulletCount"`
	// 物理发射单元数（如 Mk41 72 格）；0 或省略表示一弹一格。
	// 仅单型发射架支持多弹共坑（如 ESSM 一坑四弹），弹仓容量必须是它的整数倍。
	CellCount int `json:"cellCount"`
	// 多型混装弹药列表；非空时按列表逐型计弹，弹仓容量为各型 count 之和。
	// 列表顺序同时是同一拍的目标优先级：排在前面的弹种先打对应目标。
	Loadout []MissileAmmo `json:"loadout"`
	// 同一弹仓内相邻两发的发射间隔（单位: s）
	ShotInterval float64 `json:"shotInterval"`
	// 装填时间（单位: s）
	ReloadTime float64 `json:"reloadTime"`
	// 射程
	Range float64 `json:"range"`
	// 导弹巡航速度；离架初速与起飞加速由弹药配置决定
	BulletSpeed float64 `json:"bulletSpeed"`
	// 最远发射距离占标称射程的比例；0 表示用默认值 0.9。
	// 留出末段机动余量，避免追到最大射程时燃料已经见底。
	LaunchRangeRatio float64 `json:"launchRangeRatio"`
	// MinLaunchRangeRatio 最近发射距离占标称射程的比例；0 表示不设下限。
	// 仅空射反舰导弹启用：迫使飞机在进入近距防空圈前完成投放，不能贴脸才打。
	MinLaunchRangeRatio float64 `json:"minLaunchRangeRatio"`
	// 能否反舰
	AntiShip bool `json:"antiShip"`
	// 能否防空
	AntiAircraft bool `json:"antiAircraft"`
	// 能否反潜（ASROC 这类反潜导弹）
	AntiSubmarine bool `json:"antiSubmarine"`
	// 近防导弹发射架：仅影响单位面板排序，排在所有其他导弹之后
	PointDefense bool `json:"pointDefense"`
	// 造价
	FundsCost int64 `json:"fundsCost"`
	// Unloaded 只保留发射架容量、尚未装弹：不能发射，也不计入战力与射程。
	Unloaded bool `json:"unloaded"`
	// DisplayName 未装弹/容量型发射架在单位面板的显示名；空则回退到弹种名。
	DisplayName string `json:"displayName"`
	// 相对位置
	PosPercent float64
	// 挂点横向比例（0 中线，0.5 右舷边缘，-0.5 左舷边缘）
	PosLateral float64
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
	// LoadedTotal 混装发射架当前待发弹总数
	LoadedTotal int `json:"-"`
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
	// aswSurfaceFallbackRangeRatio 反潜弹应急对舰的最远距离占该弹射程的比例。
	aswSurfaceFallbackRangeRatio = 0.5
	// aswSurfaceFallbackReserveRatio 反潜弹应急对舰前必须保留给反潜的弹量比例。
	aswSurfaceFallbackReserveRatio = 0.5
)

// ammoMatchesType 该型弹药是否可攻击该目标类型。
func ammoMatchesType(ammo *MissileAmmo, objType object.Type) bool {
	if ammo.AntiAircraft && (objType == object.TypePlane || objType == object.TypeMissile) {
		return true
	}
	return (ammo.AntiShip || ammo.AntiSubmarine) && objType == object.TypeShip
}

// missileTargetRole 混装发射架可攻击的目标类别，按 loadout 顺序决定同一拍内的发射优先级。
type missileTargetRole uint8

const (
	// missileTargetRoleAntiSubmarine 反潜
	missileTargetRoleAntiSubmarine missileTargetRole = iota
	// missileTargetRoleAntiShip 反舰
	missileTargetRoleAntiShip
	// missileTargetRoleAntiAircraft 防空
	missileTargetRoleAntiAircraft
	// missileTargetRoleAntiShipFallback 反潜弹近程应急对舰；排在反舰之后，不是常规优先级
	missileTargetRoleAntiShipFallback
)

// fireRoles 按 loadout 顺序填充同一拍的目标优先级，返回有效个数。
// 同一类别只保留第一次出现；没有 loadout 的单型发射架按 反潜 → 反舰 → 防空 排列。
// 同时装有反舰弹和反潜弹时，在反舰之后插入“反潜弹应急对舰”角色：它只在反舰弹
// 全部打完、无潜艇接触且仍保留一半反潜弹时生效，不会被当成优先反舰手段。
func (m *MissileLauncher) fireRoles(roles *[4]missileTargetRole) int {
	count := 0
	if len(m.Loadout) == 0 {
		if m.AntiSubmarine {
			count = appendMissileRole(roles, count, missileTargetRoleAntiSubmarine)
		}
		if m.AntiShip {
			count = appendMissileRole(roles, count, missileTargetRoleAntiShip)
		}
		if m.AntiAircraft {
			count = appendMissileRole(roles, count, missileTargetRoleAntiAircraft)
		}
	} else {
		for i := range m.Loadout {
			ammo := &m.Loadout[i]
			if ammo.AntiSubmarine {
				count = appendMissileRole(roles, count, missileTargetRoleAntiSubmarine)
			}
			if ammo.AntiShip {
				count = appendMissileRole(roles, count, missileTargetRoleAntiShip)
			}
			if ammo.AntiAircraft {
				count = appendMissileRole(roles, count, missileTargetRoleAntiAircraft)
			}
		}
	}
	if m.AntiShip && m.AntiSubmarine {
		count = insertMissileRoleAfter(
			roles, count, missileTargetRoleAntiShip, missileTargetRoleAntiShipFallback,
		)
	}
	return count
}

// appendMissileRole 把目标类别追加到优先级数组，重复类别不重复添加。
func appendMissileRole(roles *[4]missileTargetRole, count int, role missileTargetRole) int {
	for i := 0; i < count; i++ {
		if roles[i] == role {
			return count
		}
	}
	if count >= len(roles) {
		return count
	}
	roles[count] = role
	return count + 1
}

// insertMissileRoleAfter 把目标类别插到 after 之后；after 不存在时追加到末尾。
func insertMissileRoleAfter(
	roles *[4]missileTargetRole, count int, after, role missileTargetRole,
) int {
	if count >= len(roles) {
		return count
	}
	insertAt := count
	for i := 0; i < count; i++ {
		if roles[i] == after {
			insertAt = i + 1
			break
		}
	}
	copy(roles[insertAt+1:count+1], roles[insertAt:count])
	roles[insertAt] = role
	return count + 1
}

// MaxAntiSubmarineSurfaceRange 返回反潜弹可用于近程应急对舰的最大距离。
// 只有同时装有反舰弹和反潜弹的混装发射架才有这个能力；0 表示不支持。
func (m *MissileLauncher) MaxAntiSubmarineSurfaceRange() float64 {
	if len(m.Loadout) == 0 || !m.AntiShip || !m.AntiSubmarine {
		return 0
	}
	return m.MaxAntiSubmarineRange() * aswSurfaceFallbackRangeRatio
}

// AntiShipAmmoExhausted 返回反舰弹是否已全部打完（含备用弹）。
// 没有反舰弹的发射架返回 false；调用方应先确认它同时具备反舰和反潜能力。
func (m *MissileLauncher) AntiShipAmmoExhausted() bool {
	found := false
	for i := range m.Loadout {
		ammo := &m.Loadout[i]
		if !ammo.AntiShip {
			continue
		}
		found = true
		if ammo.Loaded+ammo.Spare > 0 {
			return false
		}
	}
	return found
}

// CanUseAntiSubmarineAgainstSurface 判断当前是否还能抽出一发反潜弹用于近程对舰。
// 只有反舰弹全部打完后才会启用；反潜弹还必须仍高于保留线（默认一半）。
func (m *MissileLauncher) CanUseAntiSubmarineAgainstSurface() bool {
	return m.MaxAntiSubmarineSurfaceRange() > 0 &&
		m.AntiShipAmmoExhausted() &&
		m.pickAntiSubmarineFallbackAmmo() != nil
}

// pickAntiSubmarineFallbackAmmo 返回可用于应急对舰的反潜弹；低于保留线时返回 nil。
func (m *MissileLauncher) pickAntiSubmarineFallbackAmmo() *MissileAmmo {
	for i := range m.Loadout {
		ammo := &m.Loadout[i]
		if ammo.AntiSubmarine &&
			float64(ammo.Loaded) > float64(ammo.Count)*aswSurfaceFallbackReserveRatio {
			return ammo
		}
	}
	return nil
}

// IsAvailableAntiType 是否能反制该类型
func (m *MissileLauncher) IsAvailableAntiType(objType object.Type) bool {
	if len(m.Loadout) > 0 {
		for i := range m.Loadout {
			if ammoMatchesType(&m.Loadout[i], objType) {
				return true
			}
		}
		return false
	}
	if m.AntiAircraft && (objType == object.TypePlane || objType == object.TypeMissile) {
		return true
	}
	return (m.AntiShip || m.AntiSubmarine) && objType == object.TypeShip
}

// cells 返回混装发射架的弹仓容量（各型装填数之和）。
func (m *MissileLauncher) cells() int {
	total := 0
	for i := range m.Loadout {
		total += m.Loadout[i].Count
	}
	return total
}

// magazineSize 返回弹仓容量；未配置时按单发处理。
func (m *MissileLauncher) magazineSize() int {
	if len(m.Loadout) > 0 {
		return m.cells()
	}
	if m.BulletCount > 0 {
		return m.BulletCount
	}
	return 1
}

// MagazineSize 返回弹仓容量，供初始化阶段校验备弹是否为整架装填的整数倍。
func (m *MissileLauncher) MagazineSize() int {
	if m.Unloaded {
		return max(m.BulletCount, 0)
	}
	return m.magazineSize()
}

// AmmoLeft 返回本发射架剩余导弹总数（含管内待发和正在装填的一批）。
func (m *MissileLauncher) AmmoLeft() int {
	if m.Unloaded {
		return 0
	}
	if len(m.Loadout) > 0 {
		total := 0
		for i := range m.Loadout {
			total += max(0, m.Loadout[i].Loaded+m.Loadout[i].Spare)
		}
		return total
	}
	return max(0, m.SpareAmmo+m.magazineSize()-m.ShotCountBeforeReload)
}

// startReload 在弹仓打空后从弹库补一整架导弹。
// 备弹按整架装填校验，弹库不足一架时返回 false，发射架保持空仓。
func (m *MissileLauncher) startReload() bool {
	if len(m.Loadout) > 0 {
		for i := range m.Loadout {
			if m.Loadout[i].Spare < m.Loadout[i].Count {
				return false
			}
		}
		for i := range m.Loadout {
			ammo := &m.Loadout[i]
			ammo.Loaded = ammo.Count
			ammo.Spare -= ammo.Count
		}
		m.LoadedTotal = m.cells()
		m.ReloadStartTick = m.LatestFireTick
		return true
	}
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
	if m.Unloaded {
		return false
	}
	if !ticksReady(m.ReloadStartTick, m.ReloadTime) {
		return false
	}
	if !ticksReady(m.LatestFireTick, m.ShotInterval) {
		return false
	}
	if len(m.Loadout) > 0 {
		return m.LoadedTotal > 0
	}
	return m.ShotCountBeforeReload < m.magazineSize()
}

// PrimaryBulletName 返回装填量最大的一型弹药名；单型发射架直接返回 bulletName。
func (m *MissileLauncher) PrimaryBulletName() string {
	if m.Unloaded {
		return ""
	}
	if len(m.Loadout) == 0 {
		return m.BulletName
	}
	name, count := "", -1
	for i := range m.Loadout {
		if m.Loadout[i].Count > count {
			name, count = m.Loadout[i].BulletName, m.Loadout[i].Count
		}
	}
	return name
}

// maxRangeFor 返回发射架对某一类目标的最大有效射程。
// 混装弹仓各型弹药射程相差很大（如反舰弹与反潜弹），必须按弹种分别取最大值；
// 否则反舰弹的超远射程会被当成防空/反潜射程，AI 会在远超弹药实际射程的距离上寻找目标。
func (m *MissileLauncher) maxRangeFor(enabled bool, match func(ammo *MissileAmmo) bool) float64 {
	if !enabled {
		return 0
	}
	if len(m.Loadout) == 0 {
		return m.Range
	}
	best := 0.0
	for i := range m.Loadout {
		if match(&m.Loadout[i]) {
			best = max(best, m.Loadout[i].Range)
		}
	}
	return best
}

// MaxAntiShipRange 返回对舰最大射程（混装弹仓取反舰弹的最大值）。
func (m *MissileLauncher) MaxAntiShipRange() float64 {
	return m.maxRangeFor(m.AntiShip, func(ammo *MissileAmmo) bool { return ammo.AntiShip })
}

// MaxAntiAircraftRange 返回对空最大射程（混装弹仓取防空弹的最大值）。
func (m *MissileLauncher) MaxAntiAircraftRange() float64 {
	return m.maxRangeFor(m.AntiAircraft, func(ammo *MissileAmmo) bool { return ammo.AntiAircraft })
}

// MaxAntiSubmarineRange 返回对潜最大射程（混装弹仓取反潜弹的最大值）。
func (m *MissileLauncher) MaxAntiSubmarineRange() float64 {
	return m.maxRangeFor(m.AntiSubmarine, func(ammo *MissileAmmo) bool { return ammo.AntiSubmarine })
}

// hasLoadedAmmo 返回弹仓内是否还有符合条件的待发弹；单型发射架按发射架自身角色判断。
func (m *MissileLauncher) hasLoadedAmmo(match func(ammo *MissileAmmo) bool) bool {
	if len(m.Loadout) == 0 {
		return true
	}
	for i := range m.Loadout {
		if m.Loadout[i].Loaded > 0 && match(&m.Loadout[i]) {
			return true
		}
	}
	return false
}

// IsStrategicAntiShip 是否为核/战略反舰导弹。
// 这类发射架在普通反舰弹把同一目标的名额占满后，仍应能对主目标发射，
// 否则三叉戟会一直等不到目标，整场只用 LRASM。
func (m *MissileLauncher) IsStrategicAntiShip() bool {
	if m.Unloaded || !m.AntiShip {
		return false
	}
	tpl, ok := objBullet.Map[m.PrimaryBulletName()]
	return ok && tpl != nil && tpl.Nuclear
}

// HasLoadedAntiShip 返回弹仓内是否还有待发的反舰弹。
func (m *MissileLauncher) HasLoadedAntiShip() bool {
	return m.AntiShip && m.hasLoadedAmmo(func(ammo *MissileAmmo) bool { return ammo.AntiShip })
}

// HasLoadedAntiAircraft 返回弹仓内是否还有待发的防空弹。
func (m *MissileLauncher) HasLoadedAntiAircraft() bool {
	return m.AntiAircraft && m.hasLoadedAmmo(func(ammo *MissileAmmo) bool { return ammo.AntiAircraft })
}

// loadedAntiShipLaunchStatus 返回是否还有待发反舰弹，以及按最近发射距离检查后
// 至少一型待发反舰弹是否能在当前距离发射。混装时逐型使用各自的射程。
func (m *MissileLauncher) loadedAntiShipLaunchStatus(distance float64) (loaded, launchable bool) {
	if m == nil || m.Disable || m.Unloaded {
		return false, false
	}
	ratio := min(max(m.MinLaunchRangeRatio, 0), 1)
	if len(m.Loadout) > 0 {
		for i := range m.Loadout {
			ammo := &m.Loadout[i]
			if ammo.Loaded <= 0 || !ammo.AntiShip {
				continue
			}
			loaded = true
			if distance >= ammo.Range*ratio {
				launchable = true
			}
		}
		return loaded, launchable
	}
	if m.AntiShip && m.AmmoLeft() > 0 {
		loaded = true
		launchable = distance >= m.Range*ratio
	}
	return loaded, launchable
}

// HasLoadedAntiSubmarine 返回弹仓内是否还有待发的反潜弹。
func (m *MissileLauncher) HasLoadedAntiSubmarine() bool {
	return m.AntiSubmarine && m.hasLoadedAmmo(func(ammo *MissileAmmo) bool { return ammo.AntiSubmarine })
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
func (m *MissileLauncher) Fire(shooter Attacker, enemy Hurtable) []*objBullet.Bullet {
	if m.Unloaded || m.Disable || !m.Reloaded() {
		return nil
	}
	if len(m.Loadout) > 0 {
		ammo := m.pickAmmo(enemy)
		if ammo == nil {
			return nil
		}
		return m.fireAmmo(shooter, enemy, ammo)
	}
	if !m.IsAvailableAntiType(enemy.ObjType()) {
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
	bullets := m.launch(shooter, enemy, m.BulletName, m.Range, m.BulletSpeed)
	if len(bullets) == 0 {
		return nil
	}
	// 先消耗一发待发弹；弹仓打空后才开始装填。多联装发射架不能在每发后都装填。
	m.ShotCountBeforeReload++
	m.markFired()
	if m.ShotCountBeforeReload >= m.magazineSize() {
		m.startReload()
	}
	return bullets
}

// FireAntiShipFallback 用反潜弹近程应急攻击水面舰。
// 与 Fire 的区别是允许反潜弹打非潜艇目标；只由 FireAt 在反舰弹全部打完、
// 无潜艇接触且反潜弹仍高于保留线时调用。
func (m *MissileLauncher) FireAntiShipFallback(shooter Attacker, enemy Hurtable) []*objBullet.Bullet {
	if m.Unloaded || m.Disable || !m.Reloaded() {
		return nil
	}
	target, ok := enemy.(*BattleShip)
	if !ok || target.Submerged() || target.Type == ShipTypeSubmarine {
		return nil
	}
	if !m.AntiShipAmmoExhausted() {
		return nil
	}
	ammo := m.pickAntiSubmarineFallbackAmmo()
	if ammo == nil {
		return nil
	}
	sState, eState := shooter.MovementState(), enemy.MovementState()
	if sState.CurPos.Distance(eState.CurPos) > ammo.Range*aswSurfaceFallbackRangeRatio {
		return nil
	}
	return m.fireAmmo(shooter, enemy, ammo)
}

// fireAmmo 按指定弹种发射并扣减待发弹；弹仓打空后进入装填。
func (m *MissileLauncher) fireAmmo(
	shooter Attacker, enemy Hurtable, ammo *MissileAmmo,
) []*objBullet.Bullet {
	bullets := m.launch(shooter, enemy, ammo.BulletName, ammo.Range, ammo.BulletSpeed)
	if len(bullets) == 0 {
		return nil
	}
	ammo.Loaded--
	m.LoadedTotal--
	m.markFired()
	if m.LoadedTotal <= 0 {
		m.startReload()
	}
	return bullets
}

// pickAmmo 按目标类型挑一型还有待发弹的弹药；反潜型只打潜艇。
func (m *MissileLauncher) pickAmmo(enemy Hurtable) *MissileAmmo {
	for i := range m.Loadout {
		ammo := &m.Loadout[i]
		if ammo.Loaded <= 0 || !ammoMatchesType(ammo, enemy.ObjType()) {
			continue
		}
		if target, ok := enemy.(*BattleShip); ok {
			if target.Submerged() && !ammo.AntiSubmarine {
				continue
			}
			if ammo.AntiSubmarine && !ammo.AntiShip && !ammo.AntiAircraft &&
				target.Type != ShipTypeSubmarine {
				continue
			}
		}
		return ammo
	}
	return nil
}

// markFired 记录最近发射拍，供同一弹仓内的发射间隔使用。
func (m *MissileLauncher) markFired() {
	m.LatestFireTick = SimTick()
	if m.LatestFireTick == 0 {
		m.LatestFireTick = 1
	}
}

// launch 按指定弹种与射程/速度参数发射一枚导弹；不修改发射架计数。
func (m *MissileLauncher) launch(
	shooter Attacker, enemy Hurtable, bulletName string, missileRange, missileSpeed float64,
) []*objBullet.Bullet {
	sState, eState := shooter.MovementState(), enemy.MovementState()

	curPos := sState.CurPos.Copy()
	mountX, mountY := weaponMountOffset(
		sState.CurRotation, shooter.GeometricSize().Length, shooterHullBeam(shooter),
		m.PosPercent, m.PosLateral,
	)
	curPos.AddRx(mountX)
	curPos.AddRy(mountY)

	bulletSpeed := missileSpeed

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
	unguided := objBullet.Map[bulletName] == nil || objBullet.Map[bulletName].Guidance == nil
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
	if distance > missileRange {
		return nil
	}
	// 空射反舰弹有最近发射距离：低于该距离说明已冲进近防圈，宁可脱靶返航也不能贴脸投放。
	if enemy.ObjType() == object.TypeShip && m.MinLaunchRangeRatio > 0 {
		minRatio := min(m.MinLaunchRangeRatio, 1.0)
		if distance < missileRange*minRatio {
			return nil
		}
	}
	if offBoresight > maxMissileOffBoresight &&
		distance > missileRange*closeMissileLaunchRangeRatio {
		return nil
	}
	if distance > missileRange*launchRatio {
		return nil
	}

	// 导弹绕路追踪，寿命按标称射程放宽，避免追机动目标时中途过期。
	life := int(missileRange/bulletSpeed*homingLifeRatio) + 5

	bt := objBullet.New(
		bulletName, curPos, targetPos,
		shooter.ID(), shooter.ObjType(), shooter.Player(),
		enemy.ObjType(), bulletSpeed, life, 0,
	)
	// 初始朝向按发射架边缘角，而不是目标方位；制导会在出管后把弹头转过去。
	bt.Rotation = normalizeAngle(sState.CurRotation + launchRelative)
	if shooter.ObjType() == object.TypePlane {
		// 空射导弹继承载机速度，避免高速载机把低速起步的导弹甩在身后。
		bt.InheritLaunchVelocity(sState.CurSpeed, sState.CurRotation)
	}
	bt.Fuel = float64(life)
	bt.WeaponName = m.Name
	bt.TargetUID = enemy.ID()
	bt.FireDistance = curPos.Distance(targetPos)
	if missileRange > 0 {
		bt.FireRangeRatio = bt.FireDistance / missileRange
	}
	// 分体导弹按起飞加速段与剩余航程分配各级抛离距离；
	// 第一级到速即抛，后续级依次铺开，最后一级留在 MIRV 释放半径之前。
	if len(bt.Sections) >= 2 {
		bt.AssignJettisonDistances()
	}
	assignMissileTarget(bt, enemy)
	if bt.IsGuided() {
		switch enemy.ObjType() {
		case object.TypePlane:
			bt.TargetPlaneUid = enemy.ID()
		case object.TypeShip:
			bt.TargetShipUid = enemy.ID()
		}
		bt.GuidePos = eState.CurPos.Copy()
	}
	return []*objBullet.Bullet{bt}
}

// MissileLauncherMap 保存全局导弹发射装置模板。
var MissileLauncherMap = map[string]*MissileLauncher{}

// PlaneMissileLauncherMap 保存机载空射导弹发射装置模板。
// 它与舰载 MissileLauncherMap 分开，射程使用空战比例尺 AirRangeKMToCells；
// 机载发射架在起飞时只装一仓弹，空中不补充备用弹。
var PlaneMissileLauncherMap = map[string]*MissileLauncher{}

// NewMissileLauncher 基于模板创建带舰体位置与射界的导弹发射装置实例。
// ammo 是该发射架的总备弹（含初始装入的一批），必须是弹仓容量的正整数倍。
func NewMissileLauncher(
	name string, pos WeaponMountPos, leftFireArc, rightFireArc FiringArc, ammo int,
) *MissileLauncher {
	launcher, ok := MissileLauncherMap[name]
	if !ok {
		log.Fatalf("missile launcher %s no found", name)
	}
	m := deepcopy.Copy(*launcher).(MissileLauncher)
	m.PosPercent, m.PosLateral = pos.Percent, pos.Lateral
	m.LeftFiringArc = leftFireArc
	m.RightFiringArc = rightFireArc
	if m.Unloaded {
		m.LoadedTotal = 0
		m.SpareAmmo = 0
		return &m
	}
	if len(m.Loadout) > 0 {
		size := m.cells()
		if ammo <= 0 || ammo < size {
			log.Fatalf("missile launcher %s ammo %d is less than %d cells", name, ammo, size)
		}
		// 混装弹仓不支持按型分配备弹：多型混装时 ammo 必须正好等于总格数；
		// 单型混装仍可带备用弹，按整仓装填。
		if len(m.Loadout) > 1 && ammo != size {
			log.Fatalf(
				"missile launcher %s mixed loadout needs ammo == %d cells, got %d",
				name, size, ammo,
			)
		}
		for i := range m.Loadout {
			m.Loadout[i].Loaded = m.Loadout[i].Count
		}
		if len(m.Loadout) == 1 {
			m.Loadout[0].Spare = ammo - size
		}
		m.LoadedTotal = size
		return &m
	}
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

// NewPlaneMissileLauncher 基于机载模板创建挂在飞机上的导弹发射装置实例。
// 只装一仓待发弹，SpareAmmo/Spare 保持 0；打空后不会在空中再装填，飞机应返航。
func NewPlaneMissileLauncher(
	name string, pos WeaponMountPos, leftFireArc, rightFireArc FiringArc,
) *MissileLauncher {
	launcher, ok := PlaneMissileLauncherMap[name]
	if !ok {
		log.Fatalf("plane missile launcher %s no found", name)
	}
	m := deepcopy.Copy(*launcher).(MissileLauncher)
	m.PosPercent, m.PosLateral = pos.Percent, pos.Lateral
	m.LeftFiringArc = leftFireArc
	m.RightFiringArc = rightFireArc
	if m.Unloaded {
		log.Fatalf("plane missile launcher %s cannot be unloaded", name)
	}
	m.SpareAmmo = 0
	m.ShotCountBeforeReload = 0
	m.ReloadStartTick = 0
	m.LatestFireTick = 0
	if len(m.Loadout) > 0 {
		for i := range m.Loadout {
			m.Loadout[i].Loaded = m.Loadout[i].Count
			m.Loadout[i].Spare = 0
		}
		m.LoadedTotal = m.cells()
	}
	return &m
}
