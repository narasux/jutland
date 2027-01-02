package unit

import (
	"fmt"
	"math"
	"strings"

	"github.com/mohae/deepcopy"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objDamage "github.com/narasux/jutland/pkg/mission/object/damage"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objRef "github.com/narasux/jutland/pkg/mission/object/reference"
	objTrail "github.com/narasux/jutland/pkg/mission/object/trail"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// ShipType 战舰类型
type ShipType string

const (
	// ShipTypeDefault 默认
	ShipTypeDefault ShipType = "default"
	// ShipTypeAircraftCarrier 航空母舰
	ShipTypeAircraftCarrier ShipType = "aircraft_carrier"
	// ShipTypeAmphibs 两栖战舰（LHA/LHD/LPD/LSD）：平甲板载机舰，当前沿用航母的视距、声呐与旗舰待遇
	ShipTypeAmphibs ShipType = "amphibs"
	// ShipTypeBattleShip 战列舰
	ShipTypeBattleShip ShipType = "battleship"
	// ShipTypeCruiser 巡洋舰
	ShipTypeCruiser ShipType = "cruiser"
	// ShipTypeDestroyer 驱逐舰
	ShipTypeDestroyer ShipType = "destroyer"
	// ShipTypeFrigate 护卫舰
	ShipTypeFrigate ShipType = "frigate"
	// ShipTypeTorpedoBoat 鱼雷艇
	ShipTypeTorpedoBoat ShipType = "torpedo_boat"
	// ShipTypeSubmarine 潜艇：水面 / 水下两状态舰艇
	ShipTypeSubmarine ShipType = "submarine"
	// ShipTypeCargo 货轮
	ShipTypeCargo ShipType = "cargo"
	// ShipTypeRepair 维修船
	ShipTypeRepair ShipType = "repair"
	// ShipTypeHospital 医疗船
	ShipTypeHospital ShipType = "hospital"
)

// ToDisplay 舰船类型展示用名称
func (t ShipType) ToDisplay() string {
	switch t {
	case ShipTypeAircraftCarrier:
		return i18n.Text(i18n.MsgShipTypeCarrier)
	case ShipTypeAmphibs:
		return i18n.Text(i18n.MsgShipTypeAmphibs)
	case ShipTypeBattleShip:
		return i18n.Text(i18n.MsgShipTypeBattleship)
	case ShipTypeCruiser:
		return i18n.Text(i18n.MsgShipTypeCruiser)
	case ShipTypeDestroyer:
		return i18n.Text(i18n.MsgShipTypeDestroyer)
	case ShipTypeFrigate:
		return i18n.Text(i18n.MsgShipTypeFrigate)
	case ShipTypeHospital:
		return i18n.Text(i18n.MsgShipTypeHospital)
	case ShipTypeCargo:
		return i18n.Text(i18n.MsgShipTypeCargo)
	case ShipTypeRepair:
		return i18n.Text(i18n.MsgShipTypeRepair)
	case ShipTypeTorpedoBoat:
		return i18n.Text(i18n.MsgShipTypeTorpedoBoat)
	case ShipTypeSubmarine:
		return i18n.Text(i18n.MsgShipTypeSubmarine)
	case ShipTypeDefault:
		return i18n.Text(i18n.MsgShipTypeDefault)
	}
	return i18n.Text(i18n.MsgShipTypeDefault)
}

// IsCarrierLike 是否为平甲板载机舰。航空母舰与两栖战舰共用航母的视距、
// 声呐、反鱼雷、侦察机上限与旗舰待遇；图鉴分类与舰种名仍各自独立。
func (t ShipType) IsCarrierLike() bool {
	return t == ShipTypeAircraftCarrier || t == ShipTypeAmphibs
}

// HospitalShipEffectRange 医疗船和维修船效果范围（地图三格）
const HospitalShipEffectRange = 3

// ShipSpeedScale 是 ships.json5 中 maxSpeed（节）折算为内部速度的线性除数，
// 图鉴档案、编队补充卡与单位信息面板都用它把内部速度还原回配置的节数。
// 所有舰船（含 waterdrop 等特殊高速单位）都沿用它；飞机的高速幂函数曲线见 speed.go。
const ShipSpeedScale = 600 * 2

// BattleShip 战舰
type BattleShip struct {
	// 名称
	Name string `json:"name"`
	// 国籍
	Nation Nation `json:"nation"`
	// 类别
	Type ShipType `json:"type"`
	// 类别缩写
	TypeAbbr string `json:"typeAbbr"`
	// 年份
	Year int `json:"year"`
	// 历史属性：史实 / 图纸 / 架空
	Historical HistoricalStatus `json:"historical"`

	// 初始生命值
	TotalHP float64 `json:"totalHP"`
	// 水平伤害减免（0.7 -> 仅受到击中的 70% 伤害)
	HorizontalDamageReduction float64 `json:"horizontalDamageReduction"`
	// 垂直伤害减免
	VerticalDamageReduction float64 `json:"verticalDamageReduction"`
	// ArmorMM 运行时装甲厚度，默认由水平/垂直减伤折算；穿甲开关关闭时不参与伤害。
	ArmorMM float64 `json:"-"`
	// 最大速度
	MaxSpeed float64 `json:"maxSpeed"`
	// 加速度
	Acceleration float64 `json:"acceleration"`
	// 转向速度（度）
	RotateSpeed float64 `json:"rotateSpeed"`
	// 潜艇专属配置与状态；其他舰种保持零值
	Submarine SubmarineState `json:"submarine"`
	// 战舰长度
	Length float64 `json:"length"`
	// 战舰宽度
	Width float64 `json:"width"`
	// 图鉴展示宽度（米）；0 或未填时沿用 Width。玩法仍使用 Width。
	DisplayWidth float64 `json:"displayWidth"`
	// 视距（地图格）。0 表示按舰种默认值，初始化时再封顶到主炮射程。
	SightRange float64 `json:"sightRange"`
	// 声呐门限（dB）：参考距离 7 格处，目标噪声至少达到该值才能被发现。
	// 0 表示没有对潜声呐；门限随距离按 20 dB/十倍距离抬高。
	SonarThreshold float64 `json:"sonarThreshold"`
	// sonarRefRange 初始化时按 SonarThreshold 缓存：60 dB 基准目标的探测距离。
	sonarRefRange float64 `json:"-"`
	// 尾流船体；空则只在中线按舰宽生成舰艏/舰艉两点
	WakeHulls []WakeHull `json:"wakeHulls"`
	// 生成时算好的尾流船体，尾流每拍只读这一份
	cachedWakeHulls []WakeHull `json:"-"`
	// 命中船体；空则退化为覆盖整舰的单矩形（Length × Width）
	HitHulls []HitHull `json:"hitHulls"`
	// 生成时算好的命中船体，命中判定每拍只读这一份
	cachedHitHulls []HitHull `json:"-"`
	// 舰体费（不含舰载机）
	FundsCost int64 `json:"fundsCost"`
	// 耗时
	TimeCost int64 `json:"timeCost"`
	// 吨位
	Tonnage float64 `json:"tonnage"`
	// 冲角 / 撞击能力；零值表示不能撞击
	Ram RamConfig `json:"ram"`
	// 武器
	Weapon ShipWeapon `json:"weapon"`
	// 舰载机联队
	Aircraft ShipAircraft `json:"aircraft"`
	// 舰船动画
	Animation ShipAnimation `json:"animation"`
	// 战力评估（配置与武器初始化完成后计算）
	CombatPower CombatPowerInfo `json:"-"`

	// 唯一标识
	Uid string
	// 当前生命值
	CurHP float64
	// 当前位置
	CurPos objPos.MapPos
	// 旋转角度
	CurRotation float64
	// 当前速度
	CurSpeed float64
	// 动画累计模拟帧
	AnimationAge float64
	// 上一次生成专用尾流时的采样步，用于避免每帧重复堆叠
	LastTrailAnimationStep int
	// 上一次生成普通水面尾流时的舰体位置
	lastWakeEmitPos objPos.MapPos
	// contactTick / contactSeen 记录最近一次舰体接触 / 分离的模拟拍，用于判断尾流是否应暂停。
	// 单独用 bool 标记，避免 SimTick=0 时的零值歧义。
	contactTick int64
	contactSeen bool
	// FriendlyBumpPauseUntil 友军碰撞后的短暂停船截止拍；移动层在此前保持静止。
	FriendlyBumpPauseUntil int64
	// FriendlyBumpPassUntil 停船结束后允许穿越友军的截止拍，避免同一对舰反复触发暂停。
	FriendlyBumpPassUntil int64
	// FriendlyFollowCap 本拍友军前向跟距限速（格/拍）；Active 为 false 时不限速。
	FriendlyFollowCap       float64
	FriendlyFollowCapActive bool
	// FriendlyFollowBlockedTicks 连续被前向友军挡住的拍数；超过阈值后短暂忽略跟距，
	// 避免前方停船把整条队列永久锁死。
	FriendlyFollowBlockedTicks int
	// FriendlyFollowIgnoreUntil 忽略跟距的截止拍。
	FriendlyFollowIgnoreUntil int64
	// 是否已经记录过普通水面尾流位置
	wakeTrailInitialized bool
	// 停船后旧尾流淡出的状态：用于识别原地转向并加快淡出
	wakeResting bool
	// 停船开始淡出时的航向（度）
	wakeRestRotation float64
	// 分组ID
	GroupID object.GroupID
	// 攻击目标（敌舰 Uid）
	AttackTarget string
	// antiTorpedoReadyTick 整舰反鱼雷火控下一次可组织拦截的拍
	antiTorpedoReadyTick int64

	// 所属阵营（玩家）
	BelongPlayer faction.Player
	// 上次治疗的模拟拍，用于计算固定间隔（医疗船和维修船使用）；0 表示尚未治疗过
	LastHealTick int64
	// 受到伤害与最近攻击者记录（与飞机共用）
	Damage DamageState
	// 撞击冷却：目标 UID -> 可再次结算的游戏拍
	ramCooldownUntil map[string]int64
	// 接触记录：目标 UID -> 最近一次检测到接触的游戏拍。
	// 用于保证「一次持续接触只结算一次撞击」，而不是按冷却反复掉血。
	ramContactTick map[string]int64
	// 慢档绘制插值快照：上一次模拟拍结束时的位姿；只供绘制读取，不参与逻辑与序列化。
	renderPrevPos      objPos.MapPos
	renderPrevRotation float64
	renderPrevValid    bool
}

var _ Hurtable = (*BattleShip)(nil)

var _ Attacker = (*BattleShip)(nil)

// ID 唯一标识
func (s *BattleShip) ID() string {
	return s.Uid
}

// Detail 详细信息（供 BattleUnit 接口与调试面板使用）。
func (s *BattleShip) Detail() string {
	return strings.Join(s.DetailLines(), "\n")
}

// DetailLines 生成调试用的多行信息：身份 / 归属与攻击目标，以及各类武器的
// 就绪数与下一座装填进度（口径与单位面板一致，都读 SimTick）。
// CurSpeed 已包含当前深度状态，上限也必须同口径，避免面板把水下更快的
// 潜艇显示成超速。
func (s *BattleShip) DetailLines() []string {
	maxSpeed := s.CruiseSpeed()
	lines := []string{fmt.Sprintf(
		"Ship %s(%s): Pos: %s, Rotation: %.2f, Speed: %.2f/%.2f, HP: %.2f/%.2f",
		s.Name, s.Uid, s.CurPos.String(), s.CurRotation, s.CurSpeed, maxSpeed, s.CurHP, s.TotalHP,
	)}
	lines = append(lines, fmt.Sprintf(
		"  Player: %s, GroupID: %d, AttackTarget: %s", s.BelongPlayer, s.GroupID, s.AttackTarget,
	))
	if s.Type == ShipTypeSubmarine {
		lines = append(lines, fmt.Sprintf(
			"  Dive: %s, speedRatio: %.2f, ticksLeft: %d",
			diveStateName(s.Submarine.DiveState), s.DiveSpeedRatio(), s.Submarine.diveTicksLeft,
		))
		lines = append(lines, fmt.Sprintf(
			"  SonarThreshold: %.1f dB, Noise: %.1f dB, detected: %t",
			s.SonarThreshold, s.SubmarineNoiseDB(), s.DetectedByAny(SimTick()),
		))
	}
	now := SimTick()
	for _, weaponType := range []WeaponType{
		WeaponTypeMainGun, WeaponTypeSecondaryGun, WeaponTypeAntiAircraftGun,
		WeaponTypeTorpedo, WeaponTypeRocket, WeaponTypeMissile,
	} {
		status := s.Weapon.ReloadStatus(weaponType, now)
		if status.Equipped == 0 {
			continue
		}
		// RemainingMillis 是下一座可发射武器的剩余时间，配百分比更直观。
		// 下潜锁定与玩家主动禁用是两件事，调试面板要能区分
		lock := ""
		if s.Submerged() && (weaponType == WeaponTypeMainGun ||
			weaponType == WeaponTypeSecondaryGun ||
			weaponType == WeaponTypeAntiAircraftGun) {
			lock = ", dive-locked"
		}
		lines = append(lines, fmt.Sprintf(
			"  %s: ready %d/%d, next %.2fs (%.0f%%), disabled %t%s",
			weaponType, status.Ready, status.Equipped,
			float64(status.RemainingMillis)/1000, status.Progress*100, status.Disabled, lock,
		))
	}
	return lines
}

// Player 所属玩家
func (s *BattleShip) Player() faction.Player {
	return s.BelongPlayer
}

// ObjType 对象类型
func (s *BattleShip) ObjType() object.Type {
	return object.TypeShip
}

// MovementState 机动状态（速度，方向，位置等信息）
func (s *BattleShip) MovementState() UnitMovementState {
	return UnitMovementState{
		CurPos:      s.CurPos.Copy(),
		CurRotation: s.CurRotation,
		CurSpeed:    s.CurSpeed,
	}
}

// CaptureRenderPrev 记录当前位姿，供慢档绘制插值；模拟推进前调用。
func (s *BattleShip) CaptureRenderPrev() {
	s.renderPrevPos = s.CurPos
	s.renderPrevRotation = s.CurRotation
	s.renderPrevValid = true
}

// RenderTransform 返回绘制用位姿：alpha=0 为上一拍，alpha=1 为当前拍。
func (s *BattleShip) RenderTransform(alpha float64) (objPos.MapPos, float64) {
	if !s.renderPrevValid {
		return s.CurPos, s.CurRotation
	}
	if alpha <= 0 {
		return s.renderPrevPos, s.renderPrevRotation
	}
	if alpha >= 1 {
		return s.CurPos, s.CurRotation
	}
	return s.renderPrevPos.Interpolate(s.CurPos, alpha),
		geometry.InterpolateAngle(s.renderPrevRotation, s.CurRotation, alpha)
}

// GeometricSize 几何尺寸（长、宽等信息）
func (s *BattleShip) GeometricSize() UnitGeometricSize {
	return UnitGeometricSize{Length: s.Length, Width: s.Width}
}

// DisableWeapon 禁用武器
func (s *BattleShip) DisableWeapon(t WeaponType) {
	if t == WeaponTypeAll || t == WeaponTypeMainGun {
		for i := 0; i < len(s.Weapon.MainGuns); i++ {
			s.Weapon.MainGuns[i].Disable = true
		}
		s.Weapon.MainGunDisabled = true
	}
	if t == WeaponTypeAll || t == WeaponTypeSecondaryGun {
		for i := 0; i < len(s.Weapon.SecondaryGuns); i++ {
			s.Weapon.SecondaryGuns[i].Disable = true
		}
		s.Weapon.SecondaryGunDisabled = true
	}
	if t == WeaponTypeAll || t == WeaponTypeAntiAircraftGun {
		for i := 0; i < len(s.Weapon.AntiAircraftGuns); i++ {
			s.Weapon.AntiAircraftGuns[i].Disable = true
		}
		s.Weapon.AntiAircraftGunDisabled = true
	}
	if t == WeaponTypeAll || t == WeaponTypeTorpedo {
		for i := 0; i < len(s.Weapon.Torpedoes); i++ {
			s.Weapon.Torpedoes[i].Disable = true
		}
		s.Weapon.TorpedoDisabled = true
	}
	if t == WeaponTypeAll || t == WeaponTypeRocket {
		for i := 0; i < len(s.Weapon.Rockets); i++ {
			s.Weapon.Rockets[i].Disable = true
		}
		s.Weapon.RocketDisabled = true
	}
	if t == WeaponTypeAll || t == WeaponTypeMissile {
		for i := 0; i < len(s.Weapon.Missiles); i++ {
			s.Weapon.Missiles[i].Disable = true
		}
		s.Weapon.MissileDisabled = true
	}
}

// EnableWeapon 启用武器
func (s *BattleShip) EnableWeapon(t WeaponType) {
	if t == WeaponTypeAll || t == WeaponTypeMainGun {
		for i := 0; i < len(s.Weapon.MainGuns); i++ {
			s.Weapon.MainGuns[i].Disable = false
		}
		s.Weapon.MainGunDisabled = false
	}
	if t == WeaponTypeAll || t == WeaponTypeSecondaryGun {
		for i := 0; i < len(s.Weapon.SecondaryGuns); i++ {
			s.Weapon.SecondaryGuns[i].Disable = false
		}
		s.Weapon.SecondaryGunDisabled = false
	}
	if t == WeaponTypeAll || t == WeaponTypeAntiAircraftGun {
		for i := 0; i < len(s.Weapon.AntiAircraftGuns); i++ {
			s.Weapon.AntiAircraftGuns[i].Disable = false
		}
		s.Weapon.AntiAircraftGunDisabled = false
	}
	if t == WeaponTypeAll || t == WeaponTypeTorpedo {
		for i := 0; i < len(s.Weapon.Torpedoes); i++ {
			s.Weapon.Torpedoes[i].Disable = false
		}
		s.Weapon.TorpedoDisabled = false
	}
	if t == WeaponTypeAll || t == WeaponTypeRocket {
		for i := 0; i < len(s.Weapon.Rockets); i++ {
			s.Weapon.Rockets[i].Disable = false
		}
		s.Weapon.RocketDisabled = false
	}
	if t == WeaponTypeAll || t == WeaponTypeMissile {
		for i := 0; i < len(s.Weapon.Missiles); i++ {
			s.Weapon.Missiles[i].Disable = false
		}
		s.Weapon.MissileDisabled = false
	}
}

// Attack 攻击指定目标
func (s *BattleShip) Attack(shipUid string) {
	s.AttackTarget = shipUid
}

// FireTargets 是战舰当拍各类武器各自选定的目标。字段为空表示该类武器本拍
// 没有可用敌人，对应类别整类跳过。
type FireTargets struct {
	// Primary 主炮 / 鱼雷 / 火箭的集火目标（整舰对舰射程内最大且血量比例最低，
	// 可能只有导弹够得着；主炮要按 GunTarget 打）
	Primary Hurtable
	// GunTarget 主炮真正能打到的集火目标（主炮射程和射界以内）；没有时为 nil
	GunTarget Hurtable
	// Secondary 副炮目标（射程内最近）
	Secondary Hurtable
	// AntiAircraft 防空炮目标（射程内最近的敌机）
	AntiAircraft Hurtable
	// AntiMissiles 来袭导弹按预计命中时间排序后的拦截目标列表；
	// 单目标时全舰防空武器集火，多目标时逐次开火自动轮转分摊。
	AntiMissiles []Hurtable
	// MissileTargets 本舰防空导弹发射装置逐座分配的不同目标；不同舰可各自拦截同一架敌机。
	MissileTargets []Hurtable
	// AntiShipTargets 反舰导弹发射装置逐座分配的目标；同一敌舰同时最多被两发导弹瞄准。
	AntiShipTargets []Hurtable
	// AntiSubmarine 本舰反潜目标（下潜/水面潜艇）；火炮 / 火箭 / 导弹共用
	AntiSubmarine Hurtable
	// AntiSubmarineMissileTarget 反潜导弹发射架的目标；该潜艇已有足够在飞反潜武器时为空，
	// 火炮 / 火箭仍可用 AntiSubmarine 继续攻击。
	AntiSubmarineMissileTarget Hurtable
	// CloseSurface 近程应急对舰目标：反舰弹全部打完时，用反潜弹补刀的水面舰
	CloseSurface Hurtable
	// AntiTorpedo 反鱼雷目标（来袭航迹会穿过本舰的鱼雷）
	AntiTorpedo Hurtable
}

// AntiTorpedoReady 整舰反鱼雷火控是否已冷却完毕。
// 间隔由舰种决定（见 DefaultAntiTorpedoProfile），不是单炮装填：炮座越多
// 不代表能同时扫更多鱼雷，否则战列舰的防空炮数量会直接变成鱼雷免疫。
func (s *BattleShip) AntiTorpedoReady() bool {
	return SimTick() >= s.antiTorpedoReadyTick
}

// Fire 向单一目标发射全部武器（Attacker 接口要求）。
func (s *BattleShip) Fire(enemy Hurtable) []*objBullet.Bullet {
	return s.FireAt(FireTargets{Primary: enemy, Secondary: enemy, AntiAircraft: enemy})
}

// MainGunRange 返回主炮里对舰射程最远的一门（停用炮不计），
// 用于挑选主炮真正够得着的集火目标。
func (s *BattleShip) MainGunRange() float64 {
	best := 0.0
	for _, gun := range s.Weapon.MainGuns {
		if gun == nil || gun.Disable || !gun.AntiShip {
			continue
		}
		best = max(best, gun.Range)
	}
	return best
}

// mainGunPriority 返回主炮的目标优先级；多座主炮混装时取第一门显式配置。
// 留空的主炮不参与优先级改写，保持原来的对舰优先顺序。
func (s *BattleShip) mainGunPriority() string {
	for _, gun := range s.Weapon.MainGuns {
		if gun == nil || gun.Disable {
			continue
		}
		if gun.Priority != GunPriorityNone {
			return gun.Priority
		}
	}
	return GunPriorityNone
}

// mainGunPriorityRange 返回指定优先级主炮的最远射程（停用炮不计）。
// 对空优先级只统计真正能对空的主炮，避免把纯对舰炮算进来。
func (s *BattleShip) mainGunPriorityRange(priority string) float64 {
	best := 0.0
	for _, gun := range s.Weapon.MainGuns {
		if gun == nil || gun.Disable || gun.Priority != priority {
			continue
		}
		if priority == GunPriorityAir && !gun.AntiAircraft {
			continue
		}
		best = max(best, gun.Range)
	}
	return best
}

// FireAt 按武器类别向各自目标发射武器。
// 高平两用炮保留跨类别回退：没有舰目标时主炮 / 副炮转打敌机，没有敌机时
// 防空炮转打舰船；某门炮实际能否开火仍由武器自身按目标类型 / 射程 / 射界过滤。
func (s *BattleShip) FireAt(targets FireTargets) (shotBullets []*objBullet.Bullet) {
	// 如果生命值为 0，那还 Fire 个锤子，直接返回
	if s.CurHP <= 0 {
		return
	}

	// 水下只剩鱼雷：甲板炮/防空炮整类跳过，但不改玩家的 Disable 开关。
	gunsBlocked := s.Submerged()
	// 火炮打不到完全下潜的潜艇（深弹走独立结算分支）。
	gunCannotHit := func(target Hurtable) bool {
		if enemy, ok := target.(*BattleShip); ok {
			return enemy.Submerged()
		}
		return false
	}

	// 威胁导弹最优先：所有带对空能力的武器先尝试反导，成功开火的武器
	// 会进入装填，后续对舰/对空/反鱼雷流程自然无法再次使用它。
	if !gunsBlocked && len(targets.AntiMissiles) > 0 {
		shotBullets = append(shotBullets, s.fireAntiMissile(targets.AntiMissiles)...)
	}

	// 反鱼雷优先：能拦鱼雷的小口径炮先消耗本拍装填，再轮到舰船 / 飞机。
	// 整舰按舰种的火控间隔组织拦截，且一次只动用一座炮：否则战列舰十几座
	// 防空炮会轮流扫同一条鱼雷，反鱼雷效率随炮座数量线性膨胀，等于给大舰发
	// 鱼雷免疫。打不了鱼雷的炮在 IsAvailableAntiType 处直接返回，不影响后续目标。
	if torpedoTarget := targets.AntiTorpedo; torpedoTarget != nil && !gunsBlocked &&
		s.AntiTorpedoReady() {
		profile := DefaultAntiTorpedoProfile(s.Type)
		fireOneMount := func(guns []*Gun) bool {
			for _, gun := range guns {
				bullets := gun.Fire(s, torpedoTarget)
				if len(bullets) > 0 {
					// 火控质量烙在炮弹上：命中结算只看炮弹与鱼雷，
					// 不再回头查发射舰（此时发射舰可能已被击沉）。
					for _, bt := range bullets {
						bt.AntiTorpedoChance = profile.HitChance
					}
					shotBullets = append(shotBullets, bullets...)
					return true
				}
			}
			return false
		}
		fired := fireOneMount(s.Weapon.AntiAircraftGuns)
		if !fired {
			fired = fireOneMount(s.Weapon.SecondaryGuns)
		}
		if !fired {
			fired = fireOneMount(s.Weapon.MainGuns)
		}
		if fired {
			next := max(SimTick(), 1)
			s.antiTorpedoReadyTick = next + ReloadTicks(profile.FireInterval)
		}
	}

	// 主炮目标优先级：双用途主炮先处理进入自身对空射程的飞机，再打 GunTarget
	// （主炮射程内的水面目标），最后才是整舰集火目标。优先打飞机时本拍不再对舰，
	// 避免舰队交战中 76mm 这类炮只顾对舰、完全不防空。
	var mainCandidates [4]Hurtable
	mainCount := 0
	appendMainCandidate := func(target Hurtable) {
		if target == nil || mainCount >= len(mainCandidates) {
			return
		}
		for idx := 0; idx < mainCount; idx++ {
			if mainCandidates[idx] == target {
				return
			}
		}
		mainCandidates[mainCount] = target
		mainCount++
	}
	switch s.mainGunPriority() {
	case GunPriorityAir:
		if antiAir := targets.AntiAircraft; antiAir != nil {
			if antiAirRange := s.mainGunPriorityRange(GunPriorityAir); antiAirRange > 0 &&
				s.CurPos.Distance(antiAir.MovementState().CurPos) <= antiAirRange {
				appendMainCandidate(antiAir)
			}
		}
	case GunPrioritySubmarine:
		appendMainCandidate(targets.AntiSubmarine)
	case GunPriorityShip, GunPriorityLand:
		// 海/陆目标已经包含在下面的 GunTarget / Primary 顺序里；
		// 对陆目标源目前不存在，land 保持默认顺序。
	}
	appendMainCandidate(targets.GunTarget)
	appendMainCandidate(targets.Primary)
	appendMainCandidate(targets.AntiAircraft)

	mainFired := false
	for idx := 0; idx < mainCount; idx++ {
		target := mainCandidates[idx]
		if gunsBlocked || gunCannotHit(target) {
			continue
		}
		for _, gun := range s.Weapon.MainGuns {
			fired := gun.Fire(s, target)
			if len(fired) > 0 {
				mainFired = true
			}
			shotBullets = append(shotBullets, fired...)
		}
		if mainFired {
			break
		}
	}

	secondaryTarget := targets.Secondary
	if secondaryTarget == nil {
		secondaryTarget = targets.AntiAircraft
	}
	if secondaryTarget != nil && !gunsBlocked && !gunCannotHit(secondaryTarget) {
		for _, gun := range s.Weapon.SecondaryGuns {
			shotBullets = append(shotBullets, gun.Fire(s, secondaryTarget)...)
		}
	}

	antiAircraftTarget := targets.AntiAircraft
	if antiAircraftTarget == nil {
		antiAircraftTarget = targets.Primary
	}
	if antiAircraftTarget != nil && !gunsBlocked && !gunCannotHit(antiAircraftTarget) {
		for _, gun := range s.Weapon.AntiAircraftGuns {
			shotBullets = append(shotBullets, gun.Fire(s, antiAircraftTarget)...)
		}
	}
	// 导弹逐座发射，每座每拍最多一发：混装垂发按 loadout 顺序决定目标优先级
	// （055 后部：反潜 → 反舰 → 防空），前部纯防空垂发仍然先打飞机。
	// 高优先级目标不可打时再尝试下一类；否则同一座发射架会被防空目标占住发射通道，
	// 混装垂发里的反舰弹永远轮不到。
	if !gunsBlocked {
		aaTargetIdx, shipTargetIdx := 0, 0
		closeSurfaceFired := false
		var roles [4]missileTargetRole
		for _, missile := range s.Weapon.Missiles {
			if missile.Disable || !missile.Reloaded() {
				continue
			}
			roleCount := missile.fireRoles(&roles)
			for i := 0; i < roleCount; i++ {
				var target Hurtable
				usedShipTarget := false
				switch roles[i] {
				case missileTargetRoleAntiSubmarine:
					if targets.AntiSubmarineMissileTarget == nil || !missile.HasLoadedAntiSubmarine() {
						continue
					}
					target = targets.AntiSubmarineMissileTarget
				case missileTargetRoleAntiShip:
					if !missile.HasLoadedAntiShip() {
						continue
					}
					if shipTargetIdx < len(targets.AntiShipTargets) {
						target = targets.AntiShipTargets[shipTargetIdx]
						usedShipTarget = true
					} else if missile.IsStrategicAntiShip() {
						// 普通反舰弹已占满目标名额时，核/战略反舰弹仍打主目标。
						primaryShip, ok := targets.Primary.(*BattleShip)
						if !ok || primaryShip.Submerged() {
							continue
						}
						target = primaryShip
					} else {
						continue
					}
				case missileTargetRoleAntiShipFallback:
					// 反潜弹只在反舰弹全部打完、没有潜艇在反潜射程内、且仍保留
					// 一半反潜弹时，才用于近程水面舰补刀；每拍最多补一发。
					if closeSurfaceFired || targets.CloseSurface == nil ||
						targets.AntiSubmarine != nil ||
						!missile.CanUseAntiSubmarineAgainstSurface() {
						continue
					}
					target = targets.CloseSurface
				case missileTargetRoleAntiAircraft:
					if aaTargetIdx >= len(targets.MissileTargets) || !missile.HasLoadedAntiAircraft() {
						continue
					}
					target = targets.MissileTargets[aaTargetIdx]
				}
				var fired []*objBullet.Bullet
				if roles[i] == missileTargetRoleAntiShipFallback {
					fired = missile.FireAntiShipFallback(s, target)
				} else {
					fired = missile.Fire(s, target)
				}
				if len(fired) == 0 {
					continue
				}
				shotBullets = append(shotBullets, fired...)
				switch roles[i] {
				case missileTargetRoleAntiShip:
					if usedShipTarget {
						shipTargetIdx++
					}
				case missileTargetRoleAntiShipFallback:
					closeSurfaceFired = true
				case missileTargetRoleAntiAircraft:
					aaTargetIdx++
				}
				break
			}
		}
	}

	// 鱼雷只能对舰，没有舰目标时整类跳过。
	if targets.Primary != nil {
		shotBullets = s.fireTorpedoes(targets.Primary, shotBullets)
	}
	// 纯反潜火箭优先打被声呐点亮的潜艇：舰船对舰交火时深弹架不该闲着。
	// 混装火箭（既反舰又反潜）仍跟随 Primary，避免抢走对舰目标。
	if !s.Submerged() {
		for _, rocket := range s.Weapon.Rockets {
			rocketTarget := targets.Primary
			if rocket.AntiSubmarine && !rocket.AntiShip && targets.AntiSubmarine != nil {
				rocketTarget = targets.AntiSubmarine
			}
			if rocketTarget == nil {
				continue
			}
			shotBullets = append(shotBullets, rocket.Fire(s, rocketTarget)...)
		}
	}
	return shotBullets
}

// fireTorpedoes 发射鱼雷。TorpedoSalvo.Size=0 时保持旧行为：所有就绪发射管同拍开火。
// 配置上限后每次只发一枚，按 torpedoSalvoFireOrder 的顺序轮转；同一轮内按
// TorpedoSalvo.Interval 逐枚补发，达到上限后等待本轮首管装填完成再开始下一轮。
func (s *BattleShip) fireTorpedoes(
	target Hurtable, bullets []*objBullet.Bullet,
) []*objBullet.Bullet {
	limit := s.Weapon.TorpedoSalvo.Size
	if limit <= 0 {
		for _, tp := range s.Weapon.Torpedoes {
			bullets = append(bullets, tp.Fire(s, target)...)
		}
		return bullets
	}

	now := max(SimTick(), int64(1))
	salvo := &s.Weapon.salvo
	if salvo.shots > 0 {
		if now >= salvo.cooldownTick {
			salvo.shots = 0
		} else if now < salvo.nextShotTick || salvo.shots >= limit {
			return bullets
		}
	}

	order := s.torpedoSalvoFireOrder()
	mountCount := len(order)
	for offset := 0; offset < mountCount; offset++ {
		pos := (salvo.cursor + offset) % mountCount
		idx := order[pos]
		tp := s.Weapon.Torpedoes[idx]
		fired := tp.Fire(s, target)
		if len(fired) == 0 {
			continue
		}
		salvo.cursor = (pos + 1) % mountCount
		salvo.shots++
		if salvo.shots == 1 {
			cooldown := max(tp.reloadSeconds(), s.Weapon.TorpedoSalvo.Interval)
			salvo.cooldownTick = now + ReloadTicks(cooldown)
		}
		if salvo.shots < limit {
			salvo.nextShotTick = now + ReloadTicks(s.Weapon.TorpedoSalvo.Interval)
		} else {
			salvo.nextShotTick = salvo.cooldownTick
		}
		return append(bullets, fired...)
	}
	return bullets
}

// torpedoSalvoFireOrder 返回现代潜艇的逐管轮转顺序并缓存。
// 同型号鱼雷按配置顺序成组；每组拆成前后两半，偶数管正好一轮一半，
// 下一轮用另一半。这样 4×533 + 4×650 的混合艇每轮是 2+2，
// 而不是先连续打完 4 根 533 再换 650。顺序只随发射管配置变化，首次齐射时构建一次。
func (s *BattleShip) torpedoSalvoFireOrder() []int {
	mounts := s.Weapon.Torpedoes
	salvo := &s.Weapon.salvo
	if len(salvo.order) == len(mounts) {
		return salvo.order
	}
	order := make([]int, 0, len(mounts))
	groups := make([][]int, 0, len(mounts))
	groupByBullet := make(map[string]int, len(mounts))
	for idx, tp := range mounts {
		key := tp.BulletName
		groupIdx, found := groupByBullet[key]
		if !found {
			groupIdx = len(groups)
			groupByBullet[key] = groupIdx
			groups = append(groups, nil)
		}
		groups[groupIdx] = append(groups[groupIdx], idx)
	}
	for round := 0; round < 2; round++ {
		for _, group := range groups {
			start, end := 0, (len(group)+1)/2
			if round == 1 {
				start, end = end, len(group)
			}
			order = append(order, group[start:end]...)
		}
	}
	salvo.order = order
	return order
}

// HurtBy 受到伤害
func (s *BattleShip) HurtBy(bullet *objBullet.Bullet) {
	// 平射打水平装甲带，吊射打垂直装甲带；按弹道落角连续过渡，
	// 避免在某条固定射程上装甲带与伤害系数突变。
	// 导弹可用 armorPlunge 单独指定命中带（如末段俯冲攻顶），不改变弹道落角。
	armorPlunge := bullet.EffectiveArmorPlunge()
	realDamage, criticalMultiplier := objDamage.ResolveShip(
		bullet.Damage,
		s.HorizontalDamageReduction, s.VerticalDamageReduction,
		armorPlunge, bullet.CriticalRate, RandFloat64(),
	)
	if config.G != nil && config.G.EnablePenetration && bullet.PenetrationMM > 0 && s.ArmorMM > 0 {
		pen := objDamage.ResolvePenetration(bullet.PenetrationMM, s.ArmorMM, armorPlunge*60)
		realDamage *= objDamage.PenetrationMultiplier(pen.Ratio)
	}
	criticalType := objBullet.CriticalTypeNone
	switch criticalMultiplier {
	case 10:
		criticalType = objBullet.CriticalTypeTenTimes
	case 3:
		criticalType = objBullet.CriticalTypeThreeTimes
	}

	// 计算生命值 & 累计伤害
	s.CurHP = max(0, s.CurHP-realDamage)
	// 弹药是可以造成重复伤害的，这里需要计算累计值，暴击类型统计，只统计最高倍数
	bullet.RealDamage += realDamage
	bullet.CriticalType = max(criticalType, bullet.CriticalType)
}

// GenTrails 生成尾流
func (s *BattleShip) GenTrails() []*objTrail.Trail {
	// 水下不画尾流：尾流会直接泄露潜艇位置。
	if s.Submerged() {
		return nil
	}
	if s.StationaryDiveTransitioning() {
		// 停船时普通尾流不生成；静止潜艇下潜/上浮用舷侧泡沫补足水面反馈。
		return s.genStationaryDiveFoam()
	}
	if s.CurSpeed <= 0 {
		return nil
	}
	// 接触期间舰体可能被分离位移横向拖动，这不是航行：所有舰体尾流都暂停，
	// 否则会在舷侧拖出两条与舰体垂直的痕迹。
	if s.InContact() {
		return nil
	}
	// 水滴应该是特殊的尾流（蓝色光尾流，负扩散）
	if s.TypeAbbr == "WaterDrop" {
		return []*objTrail.Trail{
			objTrail.New(
				s.CurPos, textureImg.TrailShapeRect,
				(0.4+(s.CurSpeed/s.MaxSpeed))*s.Width*0.5, -2,
				s.Length/6+150*s.baseCurSpeed(), 5,
				0, s.CurRotation, colorx.SkyBlue,
			),
		}
	} else if s.TypeAbbr == "Swordfish" {
		return s.genSwordfishTrails()
	} else if s.TypeAbbr == "Molamola" {
		// 翻车鱼暂时不提供尾流
		return []*objTrail.Trail{}
	}

	// 濒临停船时不再按位移补点，避免在舰艉叠出高亮白泡。
	if s.CurSpeed < s.MaxSpeed*wakeMinSpeedRatio {
		return nil
	}

	sinVal := math.Sin(s.CurRotation * math.Pi / 180)
	cosVal := math.Cos(s.CurRotation * math.Pi / 180)
	hulls := s.resolvedWakeHulls()
	wake := resolvedWakeTrail()
	if !s.shouldEmitHullWake(hulls, wake.Width) {
		return nil
	}
	trails := make([]*objTrail.Trail, 0, len(hulls)*2)
	for _, hull := range hulls {
		trails = append(trails, s.emitHullWake(hull, sinVal, cosVal, wake)...)
	}
	return trails
}

// WakeHull 一条用于生成水面尾流的船体中心线。
type WakeHull struct {
	// 距舰体中线的横向偏移（米），右舷为正
	Lateral float64 `json:"lateral"`
	// 该船体尾流宽度（米）；0 则使用舰 width
	Width float64 `json:"width"`
	// 舰艏采样点：中点向前的舰长比例，默认 0.25
	Front float64 `json:"front"`
	// 舰艉采样点：中点向后的舰长比例，默认 -0.20
	Back float64 `json:"back"`
}

func (s *BattleShip) resolvedWakeHulls() []WakeHull {
	if s.cachedWakeHulls != nil {
		return s.cachedWakeHulls
	}
	if len(s.WakeHulls) == 0 {
		s.cachedWakeHulls = []WakeHull{{Width: s.Width, Front: 0.25, Back: -0.20}}
		return s.cachedWakeHulls
	}
	hulls := make([]WakeHull, len(s.WakeHulls))
	for i, hull := range s.WakeHulls {
		if hull.Width <= 0 {
			hull.Width = s.Width
		}
		if hull.Front == 0 {
			hull.Front = 0.25
		}
		if hull.Back == 0 {
			hull.Back = -0.20
		}
		hulls[i] = hull
	}
	s.cachedWakeHulls = hulls
	return s.cachedWakeHulls
}

func (s *BattleShip) hullWakeLength(hull WakeHull) float64 {
	// 单船体仍按整舰长度，避免改掉现有舰的尾流寿命。
	if len(s.WakeHulls) <= 1 {
		return s.Length
	}
	span := hull.Front - hull.Back
	if span <= 0 {
		return s.Length
	}
	return s.Length * span
}

// HitHull 一条参与弹道命中判定的船体矩形。
// 多体舰（如三体航母）用它分别描述中央舰体与侧体；未配置时整舰按 Length × Width 单矩形结算。
type HitHull struct {
	// 该船体中心线距舰体中线的横向偏移（米），右舷为正
	Lateral float64 `json:"lateral"`
	// 该船体宽度（米）；0 则使用舰 width
	Width float64 `json:"width"`
	// 船体前缘：中点向前的舰长比例，默认 0.5（舰艏）
	Front float64 `json:"front"`
	// 船体后缘：中点向后的舰长比例，默认 -0.5（舰艉）
	Back float64 `json:"back"`
}

// ResolvedHitHulls 返回实际生效的命中船体。
// 配置缺失或全部非法时回退为覆盖整舰的单矩形，保证任何舰都有可命中的舰体。
func (s *BattleShip) ResolvedHitHulls() []HitHull {
	if s.cachedHitHulls != nil {
		return s.cachedHitHulls
	}
	hulls := make([]HitHull, 0, len(s.HitHulls))
	for _, hull := range s.HitHulls {
		if hull.Width <= 0 {
			hull.Width = s.Width
		}
		if hull.Front == 0 && hull.Back == 0 {
			hull.Front, hull.Back = 0.5, -0.5
		}
		// 零长度或前后缘颠倒的配置没有可命中的面积，跳过而不是生成退化矩形。
		if hull.Width <= 0 || hull.Front <= hull.Back {
			continue
		}
		hulls = append(hulls, hull)
	}
	if len(hulls) == 0 {
		hulls = append(hulls, HitHull{
			Width: s.Width,
			Front: 0.5,
			Back:  -0.5,
		})
	}
	s.cachedHitHulls = hulls
	return s.cachedHitHulls
}

// HullBeam 返回舰体命中框覆盖的总宽（米）。
// 多体舰取最外侧船体外缘（如三体航母的侧体或整宽矩形），没有 hitHulls 时回退到 width。
// 武器挂点的 lateral 比例用它做分母，缩放舰体时不需要重算挂点。
func (s *BattleShip) HullBeam() float64 {
	maxHalf := s.Width / 2
	for _, hull := range s.ResolvedHitHulls() {
		maxHalf = max(maxHalf, math.Abs(hull.Lateral)+hull.Width/2)
	}
	return maxHalf * 2
}

// HitHullRadius 返回舰体中心到最远命中船体角点的距离（地图格）。
// 用于命中粗筛：多体舰的侧体可能比 Length × Width 对角线更靠外，不能只按中心矩形估。
func (s *BattleShip) HitHullRadius() float64 {
	maxLateral, maxForward := 0.0, 0.0
	for _, hull := range s.ResolvedHitHulls() {
		maxLateral = max(maxLateral, math.Abs(hull.Lateral)+hull.Width/2)
		maxForward = max(maxForward, math.Abs(hull.Front), math.Abs(hull.Back))
	}
	return math.Hypot(maxLateral, maxForward*s.Length) / constants.MapBlockSize
}

// HitHullRect 返回一条命中船体在世界坐标中的中心、长度、宽度（地图格）与朝向。
func (s *BattleShip) HitHullRect(hull HitHull) (cx, cy, length, width, rotation float64) {
	radians := s.CurRotation * math.Pi / 180
	cx, cy, length, width = s.hitHullRectAt(hull, math.Sin(radians), math.Cos(radians))
	return cx, cy, length, width, s.CurRotation
}

// hitHullRectAt 在给定航向三角值时换算船体矩形，避免逐船体重复求 sin/cos。
func (s *BattleShip) hitHullRectAt(
	hull HitHull, sinVal, cosVal float64,
) (cx, cy, length, width float64) {
	lengthCells := s.Length / constants.MapBlockSize
	lateralCells := hull.Lateral / constants.MapBlockSize
	midForward := (hull.Front + hull.Back) / 2

	length = (hull.Front - hull.Back) * lengthCells
	width = hull.Width / constants.MapBlockSize
	cx = s.CurPos.RX + sinVal*lengthCells*midForward + cosVal*lateralCells
	cy = s.CurPos.RY - cosVal*lengthCells*midForward + sinVal*lateralCells
	return cx, cy, length, width
}

// HitHullContainsPoint 判断地图坐标点是否落在任意一条命中船体内。
func (s *BattleShip) HitHullContainsPoint(x, y float64) bool {
	radians := s.CurRotation * math.Pi / 180
	sinVal, cosVal := math.Sin(radians), math.Cos(radians)
	for _, hull := range s.ResolvedHitHulls() {
		cx, cy, length, width := s.hitHullRectAt(hull, sinVal, cosVal)
		if geometry.IsPointInRotatedRectangle(x, y, cx, cy, length, width, s.CurRotation) {
			return true
		}
	}
	return false
}

// HitHullIntersectsSegment 判断线段是否扫过任意一条命中船体。
func (s *BattleShip) HitHullIntersectsSegment(x1, y1, x2, y2 float64) bool {
	radians := s.CurRotation * math.Pi / 180
	sinVal, cosVal := math.Sin(radians), math.Cos(radians)
	for _, hull := range s.ResolvedHitHulls() {
		cx, cy, length, width := s.hitHullRectAt(hull, sinVal, cosVal)
		if geometry.IsSegmentIntersectRotatedRectangle(
			x1, y1, x2, y2, cx, cy, length, width, s.CurRotation,
		) {
			return true
		}
	}
	return false
}

// MarkContact 记录本拍舰体与敌舰发生了接触或分离位移。
func (s *BattleShip) MarkContact() {
	s.contactTick = SimTick()
	s.contactSeen = true
}

// InContact 返回舰体本拍或上一拍是否刚发生过接触。
// 接触中被分离位移横拖的舰体不应再补尾流点。
func (s *BattleShip) InContact() bool {
	if !s.contactSeen {
		return false
	}
	return SimTick()-s.contactTick <= 1
}

// ObserveWakeRest 在每拍尾流更新时记录停船起始航向，并返回舰体是否已原地转向超过 threshold 度。
// 重新航行后停船状态会清除，下一次停船重新取航向；供管理器在转向时加快旧尾迹淡出。
func (s *BattleShip) ObserveWakeRest(threshold float64) bool {
	if s.CurSpeed > 0 {
		s.wakeResting = false
		return false
	}
	if !s.wakeResting {
		s.wakeResting = true
		s.wakeRestRotation = s.CurRotation
	}
	return angleDifferenceDegrees(s.wakeRestRotation, s.CurRotation) > threshold
}

// shouldEmitHullWake 按实际航程控制普通水面尾流采样频率。
// 低速时舰体每帧只移动非常短的距离，若仍逐帧生成舰艏、舰艉圆点，
// 会在舰尾叠成两个高亮白点；这里至少移动半个最小尾流圆半径才重新采样。
func (s *BattleShip) shouldEmitHullWake(hulls []WakeHull, widthScale float64) bool {
	if len(hulls) == 0 {
		return false
	}
	if !s.wakeTrailInitialized {
		// 首次只记录起点，不发点；必须等舰体真正离开起点后才开始尾流。
		s.lastWakeEmitPos = s.CurPos.Copy()
		s.wakeTrailInitialized = true
		return false
	}

	spacing := math.MaxFloat64
	for _, hull := range hulls {
		spacing = min(
			spacing,
			hull.Width*bowWakeStartWidth*widthScale/(2*constants.MapBlockSize),
		)
	}
	if s.CurPos.Distance(s.lastWakeEmitPos) < spacing {
		return false
	}
	s.lastWakeEmitPos = s.CurPos.Copy()
	return true
}

// baseCurSpeed 返回当前航速，用于生成尾流寿命；模拟固定步长下它不再需要
// 按速度档还原。
func (s *BattleShip) baseCurSpeed() float64 {
	return s.CurSpeed
}

// resolvedWakeTrail 返回当前生效的尾流参数；配置未加载时保持原始观感。
func resolvedWakeTrail() config.WakeTrailSettings {
	return config.G.ResolvedWakeTrail()
}

// 战舰水面尾流的几何与寿命参数。
// 尾流点的寿命 / 透明度衰减 / 尺寸扩散都由“期望航迹长度 ÷ 每帧航程”折算，
// 而不是按帧数硬编码，这样内部速度单位（ShipSpeedScale）与尾流参数变化时，
// 尾迹在屏幕上的长度都不变；低速时尾迹等比缩短变淡，不会糊成又白又圆的泡沫团。
const (
	// bowWakeTrailRatio / sternWakeTrailRatio 尾流点的设计航迹长度（舰长比例）。
	// 舰艏点在舰体投影前方 0.25 舰长、舰艉点在后方 0.20 舰长，
	// 分别要后退 0.75 / 0.30 舰长才能露出舰体，之后还要在舰艉后方留下可见尾迹。
	bowWakeTrailRatio   = 1.35
	sternWakeTrailRatio = 0.9
	// maxWakeFrames 尾流点最长存活帧数：低速航行时尾迹按此上限缩短，而不是无限拖长。
	maxWakeFrames = 130
	// wakeMinSpeedRatio 低于最大航速的该比例时不再生成普通舰体尾流：
	// 停船、以及被碰撞分离横向推挤时的位移都不算航行，不应该拖出尾迹。
	wakeMinSpeedRatio = 0.05
	// wakeAlpha 尾迹完全展开时尾流点的初始透明度（life 兼透明度，随寿命线性衰减到 0）。
	wakeAlpha = 100
	// 尾流点尺寸：舰艏点从 0.6 舰宽扩散到 2.0 舰宽，舰艉点从 1.0 舰宽扩散到 1.6 舰宽。
	// 舰艏点扩散更快，尾迹向后才会明显变宽。
	bowWakeStartWidth   = 0.6
	bowWakeEndWidth     = 2
	sternWakeStartWidth = 1
	sternWakeEndWidth   = 1.6
)

// hullWakeParams 由设计航迹长度反推尾流点的 (初始寿命, 寿命衰减速度, 尺寸扩散速度)。
// 三个量都按航迹长度折算：透明度与尺寸在走完整条尾迹时刚好到 0 / 目标宽度，
// 因此既不受速度档影响，也不会在低速时出现又白又圆的泡沫团。
func hullWakeParams(trailLength, width, startWidthRatio, endWidthRatio, speed float64) (
	life, lifeReduction, diffusion float64,
) {
	trailFrames := trailLength / constants.MapBlockSize / speed
	if trailFrames <= 0 || math.IsInf(trailFrames, 0) {
		return 0, 1, 0
	}
	// 每帧衰减量固定，等价于“每单位航程的透明度衰减固定”；
	// 低速时只缩短寿命，尾迹随之更短更淡。
	lifeReduction = wakeAlpha / trailFrames
	life = lifeReduction * min(trailFrames, maxWakeFrames)
	diffusion = width * (endWidthRatio - startWidthRatio) / trailFrames
	return life, lifeReduction, diffusion
}

func (s *BattleShip) emitHullWake(
	hull WakeHull, sinVal, cosVal float64, wake config.WakeTrailSettings,
) []*objTrail.Trail {
	lengthCells := s.Length / constants.MapBlockSize
	lateralCells := hull.Lateral / constants.MapBlockSize

	frontPos := s.CurPos.Copy()
	frontPos.AddRx(sinVal*lengthCells*hull.Front + cosVal*lateralCells)
	frontPos.SubRy(cosVal*lengthCells*hull.Front - sinVal*lateralCells)

	backPos := s.CurPos.Copy()
	backPos.AddRx(sinVal*lengthCells*hull.Back + cosVal*lateralCells)
	backPos.SubRy(cosVal*lengthCells*hull.Back - sinVal*lateralCells)

	wakeLength := s.hullWakeLength(hull) * wake.Length
	// 用最大航速作为统一寿命基准，保证低速起步点不会因为寿命过长而
	// 被高速航行甩在原地；实际航迹长度仍自然随当前航速缩短。
	referenceSpeed := s.MaxSpeed
	if referenceSpeed <= 0 {
		referenceSpeed = s.baseCurSpeed()
	}
	bowStartWidth := bowWakeStartWidth * wake.Width
	bowEndWidth := bowWakeEndWidth * wake.Width
	sternStartWidth := sternWakeStartWidth * wake.Width
	sternEndWidth := sternWakeEndWidth * wake.Width
	bowLife, bowLifeReduction, bowDiffusion := hullWakeParams(
		wakeLength*bowWakeTrailRatio, hull.Width, bowStartWidth, bowEndWidth, referenceSpeed,
	)
	sternLife, sternLifeReduction, sternDiffusion := hullWakeParams(
		wakeLength*sternWakeTrailRatio, hull.Width, sternStartWidth, sternEndWidth, referenceSpeed,
	)

	trails := []*objTrail.Trail{
		objTrail.New(
			frontPos, textureImg.TrailShapeCircle,
			hull.Width*bowStartWidth, bowDiffusion,
			bowLife, bowLifeReduction,
			0, 0, nil,
		),
		objTrail.New(
			backPos, textureImg.TrailShapeCircle,
			hull.Width*sternStartWidth, sternDiffusion,
			sternLife, sternLifeReduction,
			0, 0, nil,
		),
	}
	for _, trail := range trails {
		trail.OwnerUid = s.Uid
		trail.AlphaScale = wake.Opacity
	}
	return trails
}

// genSwordfishTrails 模拟鲔形游动在尾鳍后方形成的水体扰动与涡流。
// 剑鱼前部躯干相对稳定，主要由后段身体和新月形尾鳍左右摆动推进，
// 因此尾流只从当前动画帧对应的尾尖位置产生，而不覆盖整个鱼身。
func (s *BattleShip) genSwordfishTrails() []*objTrail.Trail {
	frameCount := len(s.Animation.TopFrames)
	frameTicks := s.Animation.FrameTicks
	if frameCount == 0 || frameTicks <= 0 {
		return nil
	}

	// 每个动画帧采样三次，使水迹连续但仍保留尾摆形成的蛇形路径。
	trailStepDuration := max(1.0, frameTicks/3)
	trailStep := int(s.AnimationAge / trailStepDuration)
	if trailStep == s.LastTrailAnimationStep {
		return nil
	}
	s.LastTrailAnimationStep = trailStep

	cycleTicks := frameTicks * float64(frameCount)
	// 动画从左摆极限开始，半个周期后到达右摆极限。
	phase := -math.Cos(2 * math.Pi * s.AnimationAge / cycleTicks)

	speedRatio := 0.0
	if s.MaxSpeed > 0 {
		speedRatio = max(0, min(1, s.CurSpeed/s.MaxSpeed))
	}
	sinVal := math.Sin(s.CurRotation * math.Pi / 180)
	cosVal := math.Cos(s.CurRotation * math.Pi / 180)

	tailPos := s.CurPos.Copy()
	rearOffset := s.Length / constants.MapBlockSize * 0.48
	tailPos.SubRx(sinVal * rearOffset)
	tailPos.AddRy(cosVal * rearOffset)
	lateralOffset := phase * s.Width / constants.MapBlockSize * 0.48
	tailPos.AddRx(cosVal * lateralOffset)
	tailPos.AddRy(sinVal * lateralOffset)

	foamPos := tailPos.Copy()
	foamRearOffset := s.Length / constants.MapBlockSize * 0.025
	foamPos.SubRx(sinVal * foamRearOffset)
	foamPos.AddRy(cosVal * foamRearOffset)
	foamLateralOffset := -phase * s.Width / constants.MapBlockSize * 0.06
	foamPos.AddRx(cosVal * foamLateralOffset)
	foamPos.AddRy(sinVal * foamLateralOffset)

	return []*objTrail.Trail{
		// 低透明度水涡从尾尖扩散，沿尾摆轨迹形成断续的蛇形水迹。
		objTrail.New(
			tailPos, textureImg.TrailShapeCircle,
			3.5+speedRatio*2.5, 0.45+speedRatio*0.2,
			24+speedRatio*24, 4,
			0, 0, colorx.SkyBlue,
		),
		// 少量白色泡沫与主涡错开，表现尾鳍拍水而不是发光推进器。
		objTrail.New(
			foamPos, textureImg.TrailShapeCircle,
			1.5+speedRatio*2, 0.25,
			18+speedRatio*18, 4,
			0, 0, colorx.White,
		),
	}
}

// CanOnLand 能在陆地上
func (s *BattleShip) CanOnLand() bool {
	return s.TypeAbbr == "WaterDrop"
}

// hullSampleCount 舰体中心线的单侧采样点数（合计 2*count+1 个采样点）。
const hullSampleCount = 4

// HullLandOverlapSamples 沿给定舰体（长度 lengthM）的中心线采样，
// 返回压进陆格的采样点数（0 表示舰体完全在水面）。舰体细长，中线采样
// 足以判断“舰艏/舰艉是否已经压上岸”；启动期配置校验与运行期阻挡判定共用这一份实现。
func HullLandOverlapSamples(mapCfg *mapcfg.MapCfg, pos objPos.MapPos, rotation, lengthM float64) int {
	halfLengthCells := lengthM / constants.MapBlockSize / 2
	sinVal := math.Sin(rotation * math.Pi / 180)
	cosVal := math.Cos(rotation * math.Pi / 180)
	overlap := 0
	for i := -hullSampleCount; i <= hullSampleCount; i++ {
		t := float64(i) / hullSampleCount
		px := pos.RX + sinVal*halfLengthCells*t
		py := pos.RY - cosVal*halfLengthCells*t
		if mapCfg.Map.IsLand(int(math.Floor(px)), int(math.Floor(py))) {
			overlap++
		}
	}
	return overlap
}

// hullLandOverlap 沿本舰中心线采样，返回压进陆格的采样点数。
func (s *BattleShip) hullLandOverlap(mapCfg *mapcfg.MapCfg, pos objPos.MapPos, rotation float64) int {
	return HullLandOverlapSamples(mapCfg, pos, rotation, s.Length)
}

// CollisionShiftTarget 返回舰体沿 (dx, dy) 平移后的候选位置。
// 候选位置会夹到地图边界；非水陆两栖舰不允许把压岸程度变得更深。
// 碰撞分离先对双方调用本函数校验，再一起应用，避免只推开一方。
func (s *BattleShip) CollisionShiftTarget(
	mapCfg *mapcfg.MapCfg, dx, dy float64,
) (objPos.MapPos, bool) {
	if math.IsNaN(dx) || math.IsNaN(dy) {
		return objPos.MapPos{}, false
	}
	next := s.CurPos.Copy()
	next.AssignRxy(next.RX+dx, next.RY+dy)
	if mapCfg == nil || mapCfg.Width <= 0 || mapCfg.Height <= 0 {
		return next, true
	}
	next.EnsureBorder(float64(mapCfg.Width)-0.5, float64(mapCfg.Height)-0.5)
	if !s.CanOnLand() &&
		s.hullLandOverlap(mapCfg, next, s.CurRotation) >
			s.hullLandOverlap(mapCfg, s.CurPos, s.CurRotation) {
		return objPos.MapPos{}, false
	}
	return next, true
}

// ApplyCollisionShift 应用一次已校验的碰撞位移。
// 尾流采样位置同步平移：碰撞推挤不是本舰航行，不能在舷侧盖出横向尾迹。
func (s *BattleShip) ApplyCollisionShift(dx, dy float64) {
	if dx == 0 && dy == 0 {
		return
	}
	s.CurPos.AssignRxy(s.CurPos.RX+dx, s.CurPos.RY+dy)
	if s.wakeTrailInitialized {
		s.lastWakeEmitPos.AssignRxy(s.lastWakeEmitPos.RX+dx, s.lastWakeEmitPos.RY+dy)
	}
}

// CruiseSpeed 返回当前深度状态下的巡航速度，也就是舰船加速的上限。
// 速度档不再改变单拍内的速度，所有基准都直接使用这个值。
func (s *BattleShip) CruiseSpeed() float64 {
	return s.MaxSpeed * s.DiveSpeedRatio()
}

// MaxSpeedKnots 水面最大航速（节），即 ships.json5 中配置的 maxSpeed。
func (s *BattleShip) MaxSpeedKnots() float64 {
	return s.MaxSpeed * ShipSpeedScale
}

// CruiseSpeedKnots 当前深度状态下的最大航速（节）。
// 水下航速快于水面的潜艇（如 XXI 型）在水下时上限高于水面航速，
// 面板必须用这个值做上限，否则会出现“当前航速超过最大航速”。
func (s *BattleShip) CruiseSpeedKnots() float64 {
	return s.MaxSpeed * s.DiveSpeedRatio() * ShipSpeedScale
}

// CurSpeedKnots 当前航速（节），与配置和图鉴采用同一口径。
func (s *BattleShip) CurSpeedKnots() float64 {
	return s.baseCurSpeed() * ShipSpeedScale
}

// cruiseAcceleration 返回舰船加速度。
func (s *BattleShip) cruiseAcceleration() float64 {
	return s.Acceleration
}

// travelDistance 按"从当前航速继续匀加速、最多到巡航速度"估算 ticks 拍后的位移。
// 舰船的 CurSpeed 会随加速 / 换航路不断变化，鱼雷这类慢速弹药的提前量必须算上
// 这段加速，否则刚起步的目标会被整条扇面甩在身后。
// 停着的舰船（CurSpeed 为 0：待命 / 已到阵位）不假设它会自己加速，位移按 0 算。
func (s *BattleShip) travelDistance(ticks float64) float64 {
	if ticks <= 0 || s.CurSpeed <= 0 {
		return 0
	}
	speed, acceleration := s.CurSpeed, s.cruiseAcceleration()
	cruise := s.CruiseSpeed()
	if speed >= cruise || acceleration <= 0 {
		return speed * ticks
	}
	rampTicks := (cruise - speed) / acceleration
	if ticks <= rampTicks {
		return speed*ticks + 0.5*acceleration*ticks*ticks
	}
	rampDistance := speed*rampTicks + 0.5*acceleration*rampTicks*rampTicks
	return rampDistance + cruise*(ticks-rampTicks)
}

// LeadPosAt 目标保持当前航向、从当前航速继续加速时，ticks 拍之后的位置。
// 用于慢速弹药的提前量：只取发射瞬间的航速会把落点算近。
func (s *BattleShip) LeadPosAt(ticks float64) objPos.MapPos {
	radians := s.CurRotation * math.Pi / 180
	travelled := s.travelDistance(ticks)
	return objPos.NewR(
		s.CurPos.RX+math.Sin(radians)*travelled,
		s.CurPos.RY-math.Cos(radians)*travelled,
	)
}

// shipMapBorder 返回舰船中心可抵达的地图坐标上界：最后一格的格心。
// 寻路网格的航点就落在格心（Width-0.5），若像旧实现那样把上界设成 Width-2，
// 最后一列 / 行永远到不了：舰船会被夹取逻辑弹回上一格，顶着边缘空转。
func shipMapBorder(mapCfg *mapcfg.MapCfg) (float64, float64) {
	return float64(mapCfg.Width) - 0.5, float64(mapCfg.Height) - 0.5
}

// MoveTo 移动到指定位置。
// arrive 表示已到达目标附近；blocked 表示下一步会踏进海岸/陆地格被拦停，
// 需要上层从当前位置重新规划，调用方不应把 blocked 当作到达处理。
func (s *BattleShip) MoveTo(mapCfg *mapcfg.MapCfg, targetPos objPos.MapPos, nearGoal bool) (arrive, blocked bool) {
	// 如果生命值为 0，肯定是走不动，直接返回
	if s.CurHP <= 0 {
		return true, false
	}
	// 友军碰撞后的短暂停船：保持航速为 0 且不转向，等待计时结束再恢复原指令。
	if s.FriendlyBumpPauseUntil > SimTick() {
		s.CurSpeed = 0
		return false, false
	}
	// 先把目标夹到地图内，保证界外 / 贴边的点击也有可达的终点可判定 arrival。
	borderX, borderY := shipMapBorder(mapCfg)
	targetPos.EnsureBorder(borderX, borderY)
	// 差不多到目标位置即可，不要强求准确，否则需要微调，视觉效果不佳。
	// 搁浅舰即使离目标够近也不能算到达：它必须继续挪回水面，否则会停在陆格上。
	if s.CurPos.Near(targetPos, 0.6) &&
		(s.CanOnLand() || !mapCfg.Map.IsLand(s.CurPos.MX, s.CurPos.MY)) {
		s.CurSpeed = 0
		return true, false
	}

	maxSpeed := s.CruiseSpeed()
	acceleration := s.cruiseAcceleration()
	rotateSpeed := s.RotateSpeed

	// 下潜 / 上浮期间按“过渡时长 + 速度差”逐拍逼近目标航速，不使用配置加速度。
	if s.DiveTransitioning() && s.Submarine.diveSpeedStep > 0 {
		s.CurSpeed = moveSpeedToward(s.CurSpeed, maxSpeed, s.Submarine.diveSpeedStep)
	} else {
		// 非过渡状态：巡航速度下降时显式减速到新的上限，避免长期超速。
		if s.CurSpeed > maxSpeed {
			slowdown := acceleration * 10
			if slowdown <= 0 {
				s.CurSpeed = maxSpeed
			} else {
				s.CurSpeed = max(maxSpeed, s.CurSpeed-slowdown)
			}
		}
		// 未到达目标位置，逐渐加速
		if s.CurSpeed < maxSpeed {
			s.CurSpeed = min(maxSpeed, s.CurSpeed+acceleration)
		}
		// 巡航速度骤降时，超速必须主动减速，否则会一直保留变化前的航速。
		if s.CurSpeed > maxSpeed {
			s.CurSpeed = max(maxSpeed, s.CurSpeed-acceleration)
		}
	}
	// 最后一段航点按剩余距离制动：把速度压到恰好能在终点前缓缓停下的上限
	// sqrt(2×加速度×剩余距离)，避免到点前先刹到一个固定低速再长时间爬行。
	// 途经航点不触发；加速度为 0 的测试/特殊单位保持原速。
	if nearGoal && acceleration > 0 {
		brakingSpeed := math.Sqrt(2 * acceleration * s.CurPos.Distance(targetPos))
		if s.CurSpeed > brakingSpeed {
			s.CurSpeed = brakingSpeed
		}
	}
	// 前方友军跟距限速：在进入对方船尾前就降速，而不是叠上后再做位置修正。
	if s.FriendlyFollowCapActive && s.CurSpeed > s.FriendlyFollowCap {
		s.CurSpeed = s.FriendlyFollowCap
	}
	targetRotation := s.CurPos.Angle(targetPos)
	// 逐渐转向：沿最短方向转，单帧最多转 rotateSpeed 度
	if s.CurRotation != targetRotation {
		s.CurRotation = rotateAngleToward(s.CurRotation, targetRotation, rotateSpeed)
		// 如果距离太近，则原地旋转到差不多角度，才开始移动
		if s.CurPos.Near(targetPos, 4) && angleDifferenceDegrees(s.CurRotation, targetRotation) > 1 {
			s.CurSpeed = 0
		}
	}
	nextPos := s.CurPos.Copy()
	// 修改位置
	nextPos.AddRx(math.Sin(s.CurRotation*math.Pi/180) * s.CurSpeed)
	nextPos.SubRy(math.Cos(s.CurRotation*math.Pi/180) * s.CurSpeed)
	// 这一步是否让舰体更靠近目标。必须在边界夹取之前判断，
	// 否则贴边地图上夹取产生的假位移会把“向目标靠近”误判成远离。
	approachingTarget := nextPos.Distance(targetPos) < s.CurPos.Distance(targetPos)
	// 防止出边界；上界与寻路航点一致，最后一格仍可正常抵达
	nextPos.EnsureBorder(borderX, borderY)
	// 普通舰船撞岸即停：中心点还在水里时，不允许下一步踏进海岸/陆地格，
	// 否则寻路只认中心点，一旦压进海岸格就再也寻不出路（搁浅锁死）。
	// 特殊船舶（飞起来的那些）不受限制。
	if !s.CanOnLand() && !mapCfg.Map.IsLand(s.CurPos.MX, s.CurPos.MY) &&
		mapCfg.Map.IsLand(nextPos.MX, nextPos.MY) {
		s.CurSpeed = 0
		return false, true
	}
	// 中心点已经压在陆格上的搁浅舰：允许移动，但只允许向目标点靠近。
	// 转向不受限制，舰船可以原地转到位再退出来；限制位移方向是为了避免
	// 舰体在陆地上横向漂移，甚至漂进另一片不连通的港湾，之后再怎么寻路都失败。
	if !s.CanOnLand() && mapCfg.Map.IsLand(s.CurPos.MX, s.CurPos.MY) && !approachingTarget {
		s.CurSpeed = 0
		return false, true
	}
	// 舰体已经压上岸的舰船（系泊位、擦岸）：不允许把压岸程度进一步加深，
	// 但仍允许平移与退出，避免把系泊中的舰船锁死在岸边。
	// 只在贴岸一格内才做舰体采样，开阔水域直接跳过。
	if !s.CanOnLand() && !mapCfg.Map.IsLand(s.CurPos.MX, s.CurPos.MY) &&
		mapCfg.ClearanceAt(s.CurPos.MX, s.CurPos.MY) <= 1 {
		if overlap := s.hullLandOverlap(mapCfg, s.CurPos, s.CurRotation); overlap > 0 &&
			s.hullLandOverlap(mapCfg, nextPos, s.CurRotation) > overlap {
			s.CurSpeed = 0
			return false, true
		}
	}
	// 移动到新位置
	s.CurPos = nextPos

	return false, false
}

// ShipMap 保存按配置名称索引的舰船模板。
var ShipMap = map[string]*BattleShip{}

// AllShipNames 保存可用舰船模板名称，顺序由配置初始化过程确定。
var AllShipNames = []string{}

// NewShip 新建战舰
func NewShip(
	uidGenerator *ShipUidGenerator, name string, pos objPos.MapPos, rotation float64, player faction.Player,
) *BattleShip {
	s := deepcopy.Copy(*ShipMap[name]).(BattleShip)
	s.Uid = uidGenerator.Gen(s.TypeAbbr)
	s.CurPos = pos
	s.CurRotation = rotation
	s.ArmorMM = 100 + 300*max(s.HorizontalDamageReduction, s.VerticalDamageReduction)
	s.LastTrailAnimationStep = -1
	s.ramCooldownUntil = nil
	s.ramContactTick = nil
	s.BelongPlayer = player
	// 战舰默认不编组
	s.GroupID = object.GroupIDNone
	// deepcopy 不复制未导出字段，新舰的鱼雷齐射状态必须从零开始。
	s.Weapon.salvo = torpedoSalvoState{}
	s.Submarine.TorpedoDecoyChargesLeft = s.Submarine.TorpedoDecoyCharges
	s.Submarine.torpedoDecoyReadyTick = 0
	// deepcopy 不会拷贝未导出字段，复制后的舰船需要重新绑定起降甲板模板；
	// 模板在 init 阶段已校验过 deck 引用，这里查不到时保持未绑定即可
	if s.Aircraft.HasPlane {
		if deck, ok := DeckMap[s.Aircraft.Deck]; ok {
			s.Aircraft.ResolveDeck(deck)
		}
	}
	s.resolvedWakeHulls()
	s.ResolvedHitHulls()
	s.CaptureRenderPrev()
	return &s
}

// GetShipDisplayName 获取战舰展示用名称
func GetShipDisplayName(name string) string {
	if ref := objRef.GetReference(name); ref != nil {
		return ref.DisplayName
	}
	return name
}

// TypeDisplayName 返回舰种展示名：优先使用图鉴里的类型文案（如「两栖攻击舰」），
// 保证单位面板与图鉴对同一艘舰的叫法一致；没有图鉴条目时回退舰种默认翻译。
func (s *BattleShip) TypeDisplayName() string {
	if ref := objRef.GetReference(s.Name); ref != nil {
		if value := strings.TrimSpace(ref.Type); value != "" {
			return value
		}
	}
	return s.Type.ToDisplay()
}

// GetShipCost 获取战舰成本（舰体费 + 舰载机费）。
func GetShipCost(name string) (fundsCost int64, timeCost int64) {
	ship, ok := ShipMap[name]
	if !ok {
		return 0, 0
	}
	aircraftCost := int64(0)
	for _, group := range ship.Aircraft.Groups {
		if plane, ok := PlaneMap[group.Name]; ok {
			aircraftCost += group.MaxCount * plane.FundsCost
		}
	}
	return ship.FundsCost + aircraftCost, ship.TimeCost
}

// GetShipHullCost 获取战舰舰体成本（不含舰载机）。
func GetShipHullCost(name string) (fundsCost int64, timeCost int64) {
	ship, ok := ShipMap[name]
	if !ok {
		return 0, 0
	}
	return ship.FundsCost, ship.TimeCost
}

// ShipUidGenerator 按玩家和舰种缩写生成局内稳定递增的舰船 UID。
type ShipUidGenerator struct {
	player  faction.Player
	counter map[string]int
}

// NewShipUidGenerator 创建指定玩家独立使用的舰船 UID 生成器。
func NewShipUidGenerator(player faction.Player) *ShipUidGenerator {
	return &ShipUidGenerator{
		player:  player,
		counter: map[string]int{},
	}
}

// Gen 生成战舰 Uid
func (g *ShipUidGenerator) Gen(typeAbbr string) string {
	if _, ok := g.counter[typeAbbr]; !ok {
		g.counter[typeAbbr] = 1
	} else {
		g.counter[typeAbbr]++
	}
	return fmt.Sprintf("%s/%s-%d", g.player, typeAbbr, g.counter[typeAbbr])
}
