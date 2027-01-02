package unit

import (
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"

	"github.com/mohae/deepcopy"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objRef "github.com/narasux/jutland/pkg/mission/object/reference"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// PlaneType 飞机类型
type PlaneType string

const (
	// PlaneTypeFighter 战斗机
	PlaneTypeFighter PlaneType = "fighter"
	// PlaneTypeMultirole 多用途战斗机：具体任务目标由本次挂载决定。
	PlaneTypeMultirole PlaneType = "multirole"
	// PlaneTypeDiveBomber 俯冲轰炸机
	PlaneTypeDiveBomber PlaneType = "dive_bomber"
	// PlaneTypeLevelBomber 水平轰炸机
	PlaneTypeLevelBomber PlaneType = "level_bomber"
	// PlaneTypeTorpedoBomber 鱼雷轰炸机
	PlaneTypeTorpedoBomber PlaneType = "torpedo_bomber"
	// PlaneTypeAttacker 攻击机。低空对舰扫射/火箭攻击，复用现有对舰攻击流程。
	PlaneTypeAttacker PlaneType = "attacker"
	// PlaneTypeHelicopter 反潜直升机。独立垂直起降、吊放声呐与反潜巡逻。
	PlaneTypeHelicopter PlaneType = "helicopter"
	// PlaneTypeScout 侦察机。从 other 拆出，不参与自动攻击。
	PlaneTypeScout PlaneType = "scout"
	// PlaneTypeOther 其他
	PlaneTypeOther PlaneType = "other"
)

// PlaneVariableSweep 飞机可变后掠翼构型切换条件。
type PlaneVariableSweep struct {
	// SweptAboveSpeedRatio 当空速达到最大速度的该比例时切换为高速后掠构型。
	// 0 表示不使用可变后掠翼；低速与未达到阈值时使用默认展开构型。
	SweptAboveSpeedRatio float64 `json:"sweptAboveSpeedRatio"`
}

// ToDisplay 飞机类型展示用名称。
func (t PlaneType) ToDisplay() string {
	switch t {
	case PlaneTypeFighter:
		return i18n.Text(i18n.MsgPlaneTypeFighter)
	case PlaneTypeMultirole:
		return i18n.Text(i18n.MsgPlaneTypeMultirole)
	case PlaneTypeDiveBomber:
		return i18n.Text(i18n.MsgPlaneTypeDiveBomber)
	case PlaneTypeLevelBomber:
		return i18n.Text(i18n.MsgPlaneTypeLevelBomber)
	case PlaneTypeTorpedoBomber:
		return i18n.Text(i18n.MsgPlaneTypeTorpedoBomber)
	case PlaneTypeAttacker:
		return i18n.Text(i18n.MsgPlaneTypeAttacker)
	case PlaneTypeHelicopter:
		return i18n.Text(i18n.MsgPlaneTypeHelicopter)
	case PlaneTypeScout:
		return i18n.Text(i18n.MsgPlaneTypeScout)
	case PlaneTypeOther:
		return i18n.Text(i18n.MsgPlaneTypeOther)
	default:
		return i18n.Text(i18n.MsgUnknown)
	}
}

// AttacksShips 对舰攻击机种：俯冲/水平轰炸机、鱼雷机与攻击机。
func (t PlaneType) AttacksShips() bool {
	switch t {
	case PlaneTypeDiveBomber, PlaneTypeLevelBomber, PlaneTypeTorpedoBomber, PlaneTypeAttacker:
		return true
	default:
		return false
	}
}

// PlaneLoadoutPerformance 是挂载对机体性能的覆盖项；未设置的字段继承机体基准。
type PlaneLoadoutPerformance struct {
	MaxSpeed          *float64 `json:"maxSpeed"`
	Range             *float64 `json:"range"`
	Acceleration      *float64 `json:"acceleration"`
	RotateSpeed       *float64 `json:"rotateSpeed"`
	FlakVulnerability *float64 `json:"flakVulnerability"`
}

// PlaneLoadout 是一次出击的完整配置：挂什么武器、打什么目标以及该挂载下的飞行性能。
type PlaneLoadout struct {
	// Id 是挂载的稳定标识，用于起飞时选择与图鉴切换。
	Id string `json:"id"`
	// Name 是挂载在配置与界面中的显示名。
	Name string `json:"name"`
	// TargetType 是本次挂载的主要目标类型：plane 或 ship。
	TargetType string `json:"targetType"`
	// Performance 覆盖该挂载下的飞行性能，没有写出的字段继承机体基准。
	Performance PlaneLoadoutPerformance `json:"performance"`
	// Weapon 是该挂载的完整武器配置。
	Weapon PlaneWeapon `json:"weapon"`
}

// PlaneRangeScale 是 planes.json5 中 range 折算为内部航程的除数。
// 出击与返航门槛都按往返计算，所以它同时决定作战半径：
// 内部续航 = range / PlaneRangeScale，往返可达的出击半径 = 内部续航 / 2。
const PlaneRangeScale = 4.0

// PlaneRangeDisplayScale 把内部航程还原成图鉴与战力评估显示的数值。
// 其中 1.8 是图鉴沿用的既有显示口径，改动除数时需同步保持该比例。
const PlaneRangeDisplayScale = PlaneRangeScale * 1.8

// Plane 战机
type Plane struct {
	// 名称
	Name string `json:"name"`
	// 国籍
	Nation Nation `json:"nation"`
	// 类别
	Type PlaneType `json:"type"`
	// 类别缩写
	TypeAbbr string `json:"typeAbbr"`
	// Loadouts 是可选挂载列表；为空时继续使用顶层的 weapon 与飞机类型决定唯一挂载。
	Loadouts []PlaneLoadout `json:"loadouts"`

	// 服役年份
	Year int `json:"year"`
	// 历史属性：史实 / 图纸 / 架空
	Historical HistoricalStatus `json:"historical"`
	// 初始生命值
	TotalHP float64 `json:"totalHP"`
	// 最大速度
	MaxSpeed float64 `json:"maxSpeed"`
	// 加速度
	Acceleration float64 `json:"acceleration"`
	// 转向速度（度）
	RotateSpeed float64 `json:"rotateSpeed"`
	// 总航程
	Range float64 `json:"range"`
	// 视距（地图格）。0 表示按机种默认值。
	SightRange float64 `json:"sightRange"`
	// 对舰射防空火力的脆弱度（命中率乘数）：1 = 常规，<1 更难被打中，>1 更易被打中。
	// 每个机型都在 planes.json5 里显式配置；漏配（0 或负数）按常规 1 处理。
	// 仅影响舰射直射防空（aaHitChance）路径：近炸 / 编程引信弹与空对空都不走该判定。
	FlakVulnerability float64 `json:"flakVulnerability"`
	// DefensiveCannons 现代喷气机把机炮作为近距自卫武器：只对逼近的敌机做短促点射，
	// 不用于攻击舰船/地面，也不会在导弹打空后留在机群里用机炮缠斗。
	DefensiveCannons bool `json:"defensiveCannons"`
	// 战机长度
	Length float64 `json:"length"`
	// 战机宽度
	Width float64 `json:"width"`
	// 造价
	FundsCost int64 `json:"fundsCost"`
	// 耗时
	TimeCost int64 `json:"timeCost"`
	// 吨位
	Tonnage float64 `json:"tonnage"`
	// 武器
	Weapon PlaneWeapon `json:"weapon"`
	// 旋翼配置（仅反潜直升机使用）
	Helicopter HelicopterSpec `json:"helicopter"`
	// 战力评估（配置与武器初始化完成后计算）
	CombatPower CombatPowerInfo `json:"-"`
	// 本次出击挂载的稳定标识；单挂载飞机为空。
	LoadoutId string `json:"-"`
	// 本次出击挂载的主要目标类型，不能再用机体类型推断。
	TargetType object.Type `json:"-"`

	// 唯一标识
	Uid string
	// 当前生命值
	CurHP float64
	// 当前位置
	CurPos objPos.MapPos
	// 当前高度 TODO 是否引入高度概念？
	CurHeight float64
	// 旋转角度
	CurRotation float64
	// 当前速度
	CurSpeed float64
	// 可变后掠翼配置；零值表示机翼构型固定。
	VariableSweep PlaneVariableSweep `json:"variableSweep"`
	// 剩余航程
	RemainRange float64
	// 当前攻击目标 (uid)
	CurAttackTarget string
	// 受到伤害与最近攻击者记录（与战舰共用）
	Damage DamageState
	// 玩家手动派出的侦察。自动侦察为 false。
	ScoutManual bool
	// 侦察任务结束（盘旋完毕或油尽）时置位，下一拍走现有返航。
	// 搜索中的飞机发现可打目标转去攻击时会清掉。
	ForceReturn bool
	// 飞行阶段与阶段进度
	Flight FlightState
	// 滑跑起飞状态
	Takeoff TakeoffState
	// 着舰引导、进近减速与最终刹车状态
	Landing LandingState
	// 所属阵营（玩家）
	BelongPlayer faction.Player
	// 所属基地（uid）：可以是航母，也可以是陆地机场
	BelongShip string

	// 移动策略（根据飞机类型自动设置）
	movementStrategy MovementStrategy
	// 慢档绘制插值快照：上一次模拟拍结束时的位姿；只供绘制读取，不参与逻辑与序列化。
	renderPrevPos      objPos.MapPos
	renderPrevRotation float64
	renderPrevValid    bool
	// 仅供绘制的滚转程度 [-1, 1]：正为向右压坡度（顺时针），由每拍实际转向量平滑得到。
	visualBank float64
	// DippingSonarActive 是否正在吊放声呐；由反潜巡逻逻辑维护
	DippingSonarActive bool `json:"-"`
	// rotor 仅驱动旋翼绘制，不参与探测或伤害
	rotor rotorVisualState
	// 自卫机炮当前点射窗口的截止拍，以及下一轮点射可开始的拍（均为模拟拍）。
	defensiveGunBurstUntilTick int64
	nextDefensiveGunTick       int64
	// 完成起飞滑跑与爬升、进入巡航的模拟拍；用于空射反舰弹的离舰稳定等待。
	airborneAtTick int64
}

var _ Hurtable = (*Plane)(nil)

var _ Attacker = (*Plane)(nil)

// ID 唯一标识
func (p *Plane) ID() string {
	return p.Uid
}

// DetailContext 是调试面板需要的外部上下文，字段都可缺省（零值表示没有该上下文）。
// 用一个结构体而不是多个可空参数，避免调用点排出一串 nil。
type DetailContext struct {
	// Enemy 飞机当前的攻击目标
	Enemy Hurtable
	// Terrain 当前任务地图数据，用于航空鱼雷的陆地阻挡判定
	Terrain *mapcfg.MapData
	// BaseLabel 所属基地的可读标识（例如 carrier akagi(c001) / airfield@(103,156)(af01)）。
	// 基地类型定义在 building 包，unit 不能反向依赖，只能由调用方解析后传入；
	// 空串表示基地已不存在（航母被击沉等），面板会退化成 missing + 裸 uuid。
	BaseLabel string
}

// Detail 详细信息（无外部上下文），供 BattleUnit 接口与调试面板使用。
func (p *Plane) Detail() string {
	return strings.Join(p.DetailLines(DetailContext{}), "\n")
}

// DetailLines 生成调试用的多行信息。
// ctx.Enemy 非空时逐枚释放器给出投放判定，用于定位“为什么不投弹”；
// ctx.Terrain 非空时再追加航空鱼雷的陆地阻挡判定；ctx.BaseLabel 用于把所属基地的
// 裸 uuid 换成可读标识。
//
// 模拟固定为 60 拍/秒，速度档只改变每帧推进的拍数，因此注意这里
// 直接比较基础速度即可。同时打印飞行阶段：起降阶段（滑跑 / 待场 / 进近）
// 的速度是世界系位移，允许高于设计上限，看阶段就能区分。
func (p *Plane) DetailLines(ctx DetailContext) []string {
	maxSpeed := p.MaxSpeed
	lines := []string{fmt.Sprintf(
		"Plane %s(%s): Pos: %s, Rotation: %.2f, Phase: %s, Speed: %.2f/%.2f, HP: %.2f/%.2f, AttackTarget: %s",
		p.Name, p.Uid, p.CurPos.String(), p.CurRotation, p.Flight.Phase,
		p.CurSpeed, maxSpeed, p.CurHP, p.TotalHP, p.CurAttackTarget,
	)}
	lines = append(lines, fmt.Sprintf(
		"  Flight: progress %.2f, elapsed %.1f, height %.2f, cruising %t, onGround %t, sight %t, scout %t, forceReturn %t",
		p.FlightPhaseProgress(),
		p.Flight.Elapsed,
		p.CurHeight,
		p.IsCruising(),
		p.IsOnGround(),
		p.ProvidesSight(),
		p.ScoutManual,
		p.ForceReturn,
	))
	// 剩余航程归零或 ForceReturn 置位时飞机已经/即将返航，MustReturn 是两者的汇总。
	lines = append(lines, fmt.Sprintf(
		"  Fuel: %.2f/%.2f, MustReturn: %t, LandingSlot: %d",
		p.RemainRange, p.Range, p.MustReturn(), p.Landing.Slot,
	))
	// 所属基地单独一行：可读标识带完整 uuid，和 Fuel 挤在一起会折成两行。
	lines = append(lines, "  Base: "+p.baseDetail(ctx.BaseLabel))
	// 投放间隔闸门：Plane.Fire 每拍只放行一次投放，闸门未开时释放器状态再正常也不会投。
	lines = append(lines, fmt.Sprintf(
		"  ReleaseGate: ready %t, interval %.2fs, latestTick %d",
		ticksReady(p.Weapon.LatestReleaseTick, p.Weapon.ReleaseInterval),
		p.Weapon.ReleaseInterval, p.Weapon.LatestReleaseTick,
	))
	lines = append(lines, ordnanceDetailLines("Bombs", p.Weapon.Bombs, p, ctx.Enemy, ctx.Terrain)...)
	lines = append(lines, ordnanceDetailLines("Torpedoes", p.Weapon.Torpedoes, p, ctx.Enemy, ctx.Terrain)...)

	readyGuns := 0
	for _, gun := range p.Weapon.Guns {
		if gun != nil && !gun.Disable && gun.Reloaded() {
			readyGuns++
		}
	}
	lines = append(lines, fmt.Sprintf(
		"  Guns: %d (ready %d), MaxToShipRange: %.2f, MaxToPlaneRange: %.2f",
		len(p.Weapon.Guns), readyGuns, p.Weapon.MaxToShipRange, p.Weapon.MaxToPlaneRange,
	))
	lines = append(lines, planeMissileDetailLines(p.Weapon.Missiles)...)
	if len(p.Weapon.Rockets) > 0 {
		shot, total := 0, 0
		for _, rocket := range p.Weapon.Rockets {
			if rocket == nil {
				continue
			}
			shot += rocket.ShotCount
			total += rocket.RocketCount
		}
		lines = append(lines, fmt.Sprintf("  Rockets: %d/%d fired", shot, total))
	}
	return lines
}

// planeMissileDetailLines 生成机载导弹发射架的调试行：逐座列出配置名与各弹种余弹/容量。
func planeMissileDetailLines(launchers []*MissileLauncher) []string {
	lines := make([]string, 0, len(launchers))
	for _, launcher := range launchers {
		if launcher == nil {
			continue
		}
		parts := make([]string, 0, max(1, len(launcher.Loadout)))
		if len(launcher.Loadout) > 0 {
			for i := range launcher.Loadout {
				ammo := &launcher.Loadout[i]
				parts = append(parts, fmt.Sprintf(
					"%s %d/%d",
					ammo.BulletName,
					max(0, ammo.Loaded+ammo.Spare),
					max(0, ammo.Count),
				))
			}
		} else {
			parts = append(parts, fmt.Sprintf(
				"%s %d/%d",
				launcher.BulletName,
				launcher.AmmoLeft(),
				max(1, launcher.MagazineSize()),
			))
		}
		lines = append(lines, fmt.Sprintf(
			"  Missiles: %s [%s]", launcher.Name, strings.Join(parts, ", "),
		))
	}
	return lines
}

// baseDetail 返回所属基地的调试文本。label 由调用方解析（unit 认不出 building 包的类型）；
// 基地已不存在时退化成 missing + 裸 uuid，顺着这条 uuid 能查到是哪艘航母沉了。
func (p *Plane) baseDetail(label string) string {
	if label != "" {
		return label
	}
	if p.BelongShip == "" {
		return "none"
	}
	return "missing " + p.BelongShip
}

// ordnanceDetailLines 生成一类释放器（炸弹 / 鱼雷）的调试行；未装备时返回空。
//
// 渲染结果完全相同的释放器合并成一组展示（如 8 枚炸弹其实只是同两种弹的重复），
// 否则整舱挂载会把面板撑到半个屏幕高。合并只针对逐字相同的行，因此单枚差异
// （例如某一枚已投放）仍会各自成组，不会丢失信息。
func ordnanceDetailLines(
	label string, releasers []*Releaser, shooter Attacker, enemy Hurtable, terrain *mapcfg.MapData,
) []string {
	if len(releasers) == 0 {
		return nil
	}
	released := 0
	for _, r := range releasers {
		if r != nil && r.Released {
			released++
		}
	}

	type ordnanceGroup struct {
		indices []int
		parts   []string
	}
	var groups []ordnanceGroup
	groupAt := map[string]int{}
	for idx, r := range releasers {
		if r == nil {
			continue
		}
		parts := r.detailLines(shooter, enemy, terrain)
		key := strings.Join(parts, "\n")
		if at, ok := groupAt[key]; ok {
			groups[at].indices = append(groups[at].indices, idx+1)
			continue
		}
		groupAt[key] = len(groups)
		groups = append(groups, ordnanceGroup{indices: []int{idx + 1}, parts: parts})
	}

	lines := []string{fmt.Sprintf("  %s %d/%d released:", label, released, len(releasers))}
	for _, group := range groups {
		lines = append(lines, fmt.Sprintf(
			"    %s %s", formatOrdnanceIndices(group.indices), group.parts[0],
		))
		for _, part := range group.parts[1:] {
			lines = append(lines, "        "+part)
		}
	}
	return lines
}

// formatOrdnanceIndices 把合并展示的释放器序号格式化成 [1,3,5,7]。
func formatOrdnanceIndices(indices []int) string {
	parts := make([]string, 0, len(indices))
	for _, idx := range indices {
		parts = append(parts, strconv.Itoa(idx))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// Player 所属玩家
func (p *Plane) Player() faction.Player {
	return p.BelongPlayer
}

// ObjType 对象类型
func (p *Plane) ObjType() object.Type {
	return object.TypePlane
}

// AttackObjType 攻击对象类型
func (p *Plane) AttackObjType() object.Type {
	if p.TargetType != object.TypeNone {
		return p.TargetType
	}
	if template, ok := PlaneMap[p.Name]; ok {
		if template.TargetType != object.TypeNone {
			return template.TargetType
		}
		return planeTypeTargetObjType(template.Type)
	}
	return planeTypeTargetObjType(p.Type)
}

// MovementState 机动状态（速度，方向，位置等信息）
func (p *Plane) MovementState() UnitMovementState {
	return UnitMovementState{
		CurPos:      p.CurPos.Copy(),
		CurRotation: p.CurRotation,
		CurSpeed:    p.CurSpeed,
	}
}

// CaptureRenderPrev 记录当前位姿，供慢档绘制插值；模拟推进前调用。
func (p *Plane) CaptureRenderPrev() {
	p.renderPrevPos = p.CurPos
	p.renderPrevRotation = p.CurRotation
	p.renderPrevValid = true
}

// 滚转视觉参数：
// planeBankFullTurnRate 是每拍转向达到多少度算满坡度，取典型战斗机满舵转速（配置 rotateSpeed≈12，
// 初始化减半后 6°/tick）。按绝对角速度而不是各机自己的 RotateSpeed 归一化，慢速轰炸机即使满舵，
// 坡度也只与它实际的转弯快慢相称。
// planeBankAttackRate / planeBankReleaseRate 是每拍平滑系数，进入转弯比改平更快，
// 形成压杆后机身先倾、改平后略滞后回正的重量感。
const (
	planeBankFullTurnRate = 6.0
	planeBankAttackRate   = 0.22
	planeBankReleaseRate  = 0.12
)

// UpdateVisualBank 依据上一拍以来的航向变化，推进仅供绘制的滚转状态 visualBank。
// 目标值取本拍实际转角占参考满坡度转速 planeBankFullTurnRate 的比例，直飞时归零，
// 达到参考转速后钳制在 ±1；三角翼 / 重型机转得慢，压出的坡度也浅。
// 单拍转角超过 RotateSpeed 视为归位 / 换阶段的航向跳变，目标置零。
// 每拍须在 CaptureRenderPrev 覆盖上一拍航向之前调用一次。
func (p *Plane) UpdateVisualBank() {
	target := 0.0
	if p.renderPrevValid && p.RotateSpeed > 0 && !p.IsOnGround() {
		delta := math.Mod(p.CurRotation-p.renderPrevRotation+540, 360) - 180
		if math.Abs(delta) <= p.RotateSpeed*1.001 {
			target = math.Max(-1, math.Min(1, delta/planeBankFullTurnRate))
		}
	}
	rate := planeBankReleaseRate
	if math.Abs(target) > math.Abs(p.visualBank) || target*p.visualBank < 0 {
		rate = planeBankAttackRate
	}
	p.visualBank += (target - p.visualBank) * rate
}

// VisualBank 返回仅供绘制的滚转程度 [-1, 1]；幅度越大表示转弯越急、应压得越倾斜。
func (p *Plane) VisualBank() float64 {
	return p.visualBank
}

// RenderTransform 返回绘制用位姿：alpha=0 为上一拍，alpha=1 为当前拍。
func (p *Plane) RenderTransform(alpha float64) (objPos.MapPos, float64) {
	if !p.renderPrevValid {
		return p.CurPos, p.CurRotation
	}
	if alpha <= 0 {
		return p.renderPrevPos, p.renderPrevRotation
	}
	if alpha >= 1 {
		return p.CurPos, p.CurRotation
	}
	return p.renderPrevPos.Interpolate(p.CurPos, alpha),
		geometry.InterpolateAngle(p.renderPrevRotation, p.CurRotation, alpha)
}

// GeometricSize 几何尺寸（长、宽等信息）
func (p *Plane) GeometricSize() UnitGeometricSize {
	return UnitGeometricSize{Length: p.Length, Width: p.Width}
}

// UsesSweptWings 返回飞机当前是否应使用高速后掠翼构型。
func (p *Plane) UsesSweptWings() bool {
	ratio := p.VariableSweep.SweptAboveSpeedRatio
	return ratio > 0 && p.MaxSpeed > 0 && p.CurSpeed >= p.MaxSpeed*ratio
}

const (
	// defensiveGunBurstDurationSeconds 自卫机炮每次遇敌的短点射窗口。
	defensiveGunBurstDurationSeconds = 0.30
	// defensiveGunBurstCooldownSeconds 一次自卫点射结束后的冷却，避免喷气机把机炮当持续猎杀武器。
	defensiveGunBurstCooldownSeconds = 1.0
	// airborneShipMissileDelaySeconds 飞机完成起飞爬升后，至少稳定飞行这么久才可投放反舰导弹。
	airborneShipMissileDelaySeconds = 2.0
)

// fireDefensiveGuns 在自卫机炮的短点射窗口内对逼近的敌机开火。
// 只处理仍在空中的敌机；窗口结束后必须等冷却再开始下一轮，不能追着敌机持续缠斗。
func (p *Plane) fireDefensiveGuns(enemy Hurtable, now int64) []*objBullet.Bullet {
	target, ok := enemy.(*Plane)
	if !ok || target.IsOnGround() {
		return nil
	}
	continuing := p.defensiveGunBurstUntilTick > 0 && now <= p.defensiveGunBurstUntilTick
	if !continuing && now < p.nextDefensiveGunTick {
		return nil
	}
	var shotBullets []*objBullet.Bullet
	for _, gun := range p.Weapon.Guns {
		if gun == nil || gun.Disable || !gun.AntiAircraft {
			continue
		}
		shotBullets = append(shotBullets, gun.Fire(p, enemy)...)
	}
	if len(shotBullets) > 0 && !continuing {
		p.defensiveGunBurstUntilTick = now + ReloadTicks(defensiveGunBurstDurationSeconds)
		p.nextDefensiveGunTick = p.defensiveGunBurstUntilTick + ReloadTicks(defensiveGunBurstCooldownSeconds)
	}
	return shotBullets
}

// airborneShipMissileLaunchReady 返回完成起飞爬升后的反舰导弹离舰稳定期是否已结束。
// 未经滑跑/爬升的运行时或测试实例 airborneAtTick 为 0，视为已在空巡航，不附加静默期。
func (p *Plane) airborneShipMissileLaunchReady(now int64) bool {
	if p.airborneAtTick <= 0 {
		return true
	}
	return now-p.airborneAtTick >= ReloadTicks(airborneShipMissileDelaySeconds)
}

// Fire 向指定目标发射武器
func (p *Plane) Fire(enemy Hurtable) (shotBullets []*objBullet.Bullet) {
	// 如果生命值为 0，那还 Fire 个锤子，直接返回
	if p.CurHP <= 0 {
		return
	}
	// 攻击下潜潜艇时只有深弹可用：机炮、火箭、普通炸弹/鱼雷都不落下
	submergedTarget := false
	if ship, ok := enemy.(*BattleShip); ok && ship.Submerged() {
		submergedTarget = true
	}
	if !submergedTarget {
		now := max(SimTick(), 1)
		// 机炮不用记录射击时间。自卫机炮角色只能通过下面的近距偶发点射路径开火，
		// 不参与常规对舰/对地或持续对空扫射；反导仍允许机炮应急拦截。
		for i := 0; i < len(p.Weapon.Guns); i++ {
			if p.DefensiveCannons && enemy.ObjType() != object.TypeMissile {
				continue
			}
			shotBullets = append(shotBullets, p.Weapon.Guns[i].Fire(p, enemy)...)
		}
		for i := 0; i < len(p.Weapon.Rockets); i++ {
			shotBullets = append(shotBullets, p.Weapon.Rockets[i].Fire(p, enemy)...)
		}
		for i := 0; i < len(p.Weapon.Missiles); i++ {
			if !ticksReady(p.Weapon.LatestMissileFireTick, p.Weapon.MissileInterval) {
				break
			}
			if enemy.ObjType() == object.TypeShip && !p.airborneShipMissileLaunchReady(now) {
				continue
			}
			bullets := p.Weapon.Missiles[i].Fire(p, enemy)
			if len(bullets) == 0 {
				continue
			}
			shotBullets = append(shotBullets, bullets...)
			p.Weapon.LatestMissileFireTick = SimTick()
			if p.Weapon.LatestMissileFireTick == 0 {
				p.Weapon.LatestMissileFireTick = 1
			}
		}
		// 自卫机炮只在导弹没有于本拍发射时做偶发近距还击；打完导弹后由 MustReturn 撤离，
		// 不再留下把机炮当主武器打空战。
		if p.DefensiveCannons && enemy.ObjType() == object.TypePlane && len(shotBullets) == 0 {
			shotBullets = append(shotBullets, p.fireDefensiveGuns(enemy, now)...)
		}
	}
	// 释放器类武器，有最小的释放间隔限制。
	// 炸弹可攻击战舰与地面停放目标；鱼雷只能攻击战舰（无法在陆地使用）。
	canRelease := enemy.ObjType() == object.TypeShip || isGroundHurtable(enemy)
	if canRelease {
		if ticksReady(p.Weapon.LatestReleaseTick, p.Weapon.ReleaseInterval) {
			salvo := max(1, p.Weapon.SalvoSize)
			releasedAny := false
			for _, releasers := range p.releaseGroups(enemy) {
				released := 0
				for i := 0; i < len(releasers) && released < salvo; i++ {
					if bullets := releasers[i].Fire(p, enemy); len(bullets) > 0 {
						shotBullets = append(shotBullets, bullets...)
						released++
						releasedAny = true
					}
				}
			}
			if releasedAny {
				p.Weapon.LatestReleaseTick = SimTick()
				if p.Weapon.LatestReleaseTick == 0 {
					p.Weapon.LatestReleaseTick = 1
				}
			}
		}
	}
	return shotBullets
}

// AttackLeadSpeed 返回当前机载武器计算提前量时应使用的代表弹速。
// 追击移动与实际开火共用该速度，避免机头指向和机炮射界使用不同提前点。
func (p *Plane) AttackLeadSpeed(targetType object.Type) float64 {
	maxSpeed := 0.0
	if targetType == object.TypeShip {
		for _, bomb := range p.Weapon.Bombs {
			if !bomb.Released && bomb.BulletSpeed > maxSpeed {
				maxSpeed = bomb.BulletSpeed
			}
		}
		for _, torpedo := range p.Weapon.Torpedoes {
			if !torpedo.Released && torpedo.BulletSpeed > maxSpeed {
				maxSpeed = torpedo.BulletSpeed
			}
		}
		for _, rocket := range p.Weapon.Rockets {
			if rocket.AntiShip && rocket.BulletSpeed > maxSpeed {
				maxSpeed = rocket.BulletSpeed
			}
		}
		for _, missile := range p.Weapon.Missiles {
			if missile != nil && missile.AntiShip && missile.BulletSpeed > maxSpeed {
				maxSpeed = missile.BulletSpeed
			}
		}
	} else if targetType == object.TypePlane {
		if p.AttackObjType() == object.TypePlane {
			for _, gun := range p.Weapon.Guns {
				if gun.AntiAircraft && gun.BulletSpeed > maxSpeed {
					maxSpeed = gun.BulletSpeed
				}
			}
			for _, rocket := range p.Weapon.Rockets {
				if rocket.AntiAircraft && rocket.BulletSpeed > maxSpeed {
					maxSpeed = rocket.BulletSpeed
				}
			}
			for _, missile := range p.Weapon.Missiles {
				if missile != nil && missile.AntiAircraft && missile.BulletSpeed > maxSpeed {
					maxSpeed = missile.BulletSpeed
				}
			}
		} else {
			// 对舰机攻击地面飞机时优先按炸弹投放射界进场，不能按自卫机枪弹速选进近点。
			for _, bomb := range p.Weapon.Bombs {
				if !bomb.Released && bomb.BulletSpeed > maxSpeed {
					maxSpeed = bomb.BulletSpeed
				}
			}
		}
	}
	if maxSpeed > 0 {
		return maxSpeed
	}
	return p.CurSpeed
}

// releaseGroups 返回当前目标可用的释放器分组：对舰目标为炸弹 + 鱼雷，
// 对地面停放目标仅炸弹（鱼雷入水即毁，不能攻击陆地目标）。
func (p *Plane) releaseGroups(enemy Hurtable) [2][]*Releaser {
	if enemy.ObjType() == object.TypeShip {
		return [2][]*Releaser{p.Weapon.Bombs, p.Weapon.Torpedoes}
	}
	return [2][]*Releaser{p.Weapon.Bombs, nil}
}

// HasUsableOrdnanceFor 返回飞机是否还有能对目标投放的炸弹、鱼雷或火箭。
// 混合挂载时不能只看「还有没有未投弹」：反潜深弹对水面舰、普通炸弹对下潜潜艇
// 都无法投放，这类挂载不应让飞机继续接敌或阻塞返航。
func (p *Plane) HasUsableOrdnanceFor(enemy Hurtable) bool {
	if p == nil || enemy == nil {
		return false
	}
	for _, bomb := range p.Weapon.Bombs {
		if bomb != nil && !bomb.Released && bomb.CanDropOn(enemy) {
			return true
		}
	}
	for _, torpedo := range p.Weapon.Torpedoes {
		if torpedo != nil && !torpedo.Released && torpedo.CanDropOn(enemy) {
			return true
		}
	}
	// 机炮/火箭打不到完全下潜的潜艇；反舰/防空火箭按目标类型筛。
	if ship, ok := enemy.(*BattleShip); ok && ship.Submerged() {
		return false
	}
	for _, rocket := range p.Weapon.Rockets {
		if rocket != nil && !rocket.Exhausted() && rocket.IsAvailableAntiType(enemy.ObjType()) {
			return true
		}
	}
	for _, missile := range p.Weapon.Missiles {
		if missile == nil {
			continue
		}
		if enemy.ObjType() == object.TypeShip && missile.HasLoadedAntiShip() {
			return true
		}
		if enemy.ObjType() == object.TypePlane && missile.HasLoadedAntiAircraft() {
			return true
		}
	}
	return false
}

// HasAntiSubWeapon 是否挂载了可攻击下潜潜艇的深水炸弹。
func (p *Plane) HasAntiSubWeapon() bool {
	for _, bomb := range p.Weapon.Bombs {
		if bomb != nil && bomb.AntiSubmarine {
			return true
		}
	}
	for _, torpedo := range p.Weapon.Torpedoes {
		if torpedo != nil && torpedo.AntiSubmarine {
			return true
		}
	}
	return false
}

// isGroundHurtable 判断目标是否为地面飞机（停放或滑行中，可被炸弹攻击的地面目标）。
func isGroundHurtable(enemy Hurtable) bool {
	plane, ok := enemy.(*Plane)
	return ok && plane.IsOnGround()
}

// TorpedoPathCrossesLand 返回当前可投放的航空鱼雷航迹是否经过陆地。
func (p *Plane) TorpedoPathCrossesLand(enemy Hurtable, terrain *mapcfg.MapData) bool {
	if p.CurHP <= 0 || enemy.ObjType() != object.TypeShip {
		return false
	}
	for _, torpedo := range p.Weapon.Torpedoes {
		if torpedo.pathCrossesLand(p, enemy, terrain) {
			return true
		}
	}
	return false
}

// HurtBy 受到伤害
func (p *Plane) HurtBy(bullet *objBullet.Bullet) {
	realDamage := bullet.Damage
	if bullet.ShooterObjType == object.TypeShip {
		// 舰对空：舰炮弹丸对飞机以破片/近炸毁伤为主，单发毁伤有上限
		// （约六成血量），避免驱逐舰一发 127mm 舰炮弹直接击落满血重型轰炸机；
		// 暴击代表直击要害（油箱/弹药舱），不受此限制。
		// 撞击是整舰动能命中、导弹是大型战斗部，都跳过该上限，不算空对空加成。
		if bullet.Type != objBullet.TypeRam && bullet.Type != objBullet.TypeMissile {
			realDamage = min(realDamage, p.TotalHP*0.6)
		}
	} else if bullet.Type != objBullet.TypeBomb {
		// 空对空：飞机比较脆，所以伤害要再额外乘以 3。
		// 航空炸弹本身就是反舰弹药，炸到飞机上按基础伤害结算，不能套空对空倍率，
		// 否则 500kg / 2000kg 炸弹会打出上千点伤害，战报与伤害统计都会失真。
		realDamage *= 3
	}

	// 暴击伤害的机制，一发大口径可能直接起飞，支持多段暴击
	criticalType := objBullet.CriticalTypeNone
	randVal := RandFloat64()
	if randVal < bullet.CriticalRate/10 {
		realDamage *= 10
		criticalType = objBullet.CriticalTypeTenTimes
	} else if randVal < bullet.CriticalRate {
		realDamage *= 3
		criticalType = objBullet.CriticalTypeThreeTimes
	}

	// 计算生命值 & 累计伤害
	p.CurHP = max(0, p.CurHP-realDamage)
	// 弹药是可以造成重复伤害的，这里需要计算累计值，暴击类型统计，只统计最高倍数
	bullet.RealDamage += realDamage
	bullet.CriticalType = max(criticalType, bullet.CriticalType)
}

// MoveTo 移动到指定位置
// 参数:
//   - mapCfg: 地图配置
//   - targetPos: 目标位置（提前量位置）
//   - enemyPos: 敌人当前位置（用于战斗机计算追踪距离）
//   - targetSpeed: 目标速度（用于战斗机追踪时调整自身速度，默认为0表示不调整）
func (p *Plane) MoveTo(mapCfg *mapcfg.MapCfg, targetPos, enemyPos objPos.MapPos, targetSpeed float64) {
	// 委托给移动策略处理
	p.movementStrategy.MoveTo(p, mapCfg, targetPos, enemyPos, targetSpeed)
}

const (
	// recoveryHoldRadius 是返航飞机在基地附近等待回收的盘旋半径（地图格）。
	// 取 2 格：贴着潜艇上浮位置绕圈，又不会和艇体重叠。
	recoveryHoldRadius = 2.0
	// recoveryHoldApproachSpan 是「先飞向基地再盘旋」的判定距离，取盘旋半径的两倍。
	recoveryHoldApproachSpan = recoveryHoldRadius * 2
	// recoveryHoldLookahead 是盘旋瞄准点在切向前方的距离（地图格）。
	recoveryHoldLookahead = 1.0
	// recoveryHoldRadialGain 把盘旋半径误差折算成瞄准点的外向/内向偏移比例。
	recoveryHoldRadialGain = 0.8
)

// HoldNearBase 让返航飞机在基地附近盘旋等待回收。
// 潜艇下潜时艇侧水面不能降落，返航机只能绕艇位等待上浮；盘旋照常消耗航程，
// 但燃油耗尽不会坠毁，基地恢复可操作后仍会照常进近回收。离基地还远时先直飞基地。
func (p *Plane) HoldNearBase(mapCfg *mapcfg.MapCfg, base AircraftBase) {
	// 退回到巡航：艇重新上浮后由返航指令重新分配回收槽位，从待场引导重来。
	p.Flight.Phase = PlaneFlightPhaseCruising
	center := base.BasePos()
	if p.CurPos.Distance(center) > recoveryHoldApproachSpan {
		p.MoveTo(mapCfg, center, p.CurPos, 0)
		return
	}
	p.OrbitAround(mapCfg, center, recoveryHoldRadius)
}

// OrbitAround 让飞机绕着 center 以 radius 为半径盘旋。
// 瞄准点由顺时针切向分量与半径误差的径向修正合成：半径偏小时朝外偏、偏大时朝内偏，
// 飞机按自身转向与速度自然收敛到一条圆航线，而不是在圆心原地悬停。
func (p *Plane) OrbitAround(mapCfg *mapcfg.MapCfg, center objPos.MapPos, radius float64) {
	dx, dy := p.CurPos.RX-center.RX, p.CurPos.RY-center.RY
	distance := math.Hypot(dx, dy)
	if distance < 1e-6 {
		// 正好压在圆心上时方位角没有意义，先朝正北飞出去，下一拍自然进入圆周。
		dx, dy, distance = 0, -1, 1
	}
	// 单位径向（圆心 -> 飞机）与顺时针切向（地图坐标 y 向下）。
	radialX, radialY := dx/distance, dy/distance
	tangentX, tangentY := -radialY, radialX
	radialCorrection := recoveryHoldRadialGain * (radius - distance)
	p.MoveTo(
		mapCfg,
		objPos.NewR(
			p.CurPos.RX+recoveryHoldLookahead*(tangentX+radialCorrection*radialX),
			p.CurPos.RY+recoveryHoldLookahead*(tangentY+radialCorrection*radialY),
		),
		p.CurPos,
		0,
	)
}

// MustReturn 必须返航
func (p *Plane) MustReturn() bool {
	if p.ForceReturn || p.RemainRange <= 0 {
		return true
	}
	if p.IsHelicopter() {
		// 直升机的返航由反潜巡逻按燃油与航母状态决定，不能因为两枚鱼雷耗尽就
		// 自动离开警戒阵位。
		return false
	}
	// 轰炸机 / 鱼雷机，只要没有进攻武器了，就返航（我滴任务完成啦！）
	if p.AttackObjType() == object.TypeShip {
		for _, r := range p.Weapon.Bombs {
			if !r.Released {
				return false
			}
		}
		for _, r := range p.Weapon.Torpedoes {
			if !r.Released {
				return false
			}
		}
		for _, r := range p.Weapon.Rockets {
			if !r.Exhausted() {
				return false
			}
		}
		for _, r := range p.Weapon.Missiles {
			if r == nil {
				continue
			}
			// 自卫机炮喷气机的对舰任务是打完反舰导弹就撤；剩余空对空自卫弹
			// 不应让飞机继续留在目标空域用机炮缠斗。
			if p.DefensiveCannons {
				if r.HasLoadedAntiShip() {
					return false
				}
				continue
			}
			if r.AmmoLeft() > 0 {
				return false
			}
		}
		return true
	}
	// 自卫机炮喷气机不留下缠斗；对空任务中只挂空空导弹、没有机炮或对空火箭的飞机，
	// 导弹打空后也无法继续近距空战。两者都在导弹打空即返航，避免继续尾随敌机吃自卫机枪。
	if p.DefensiveCannons ||
		(p.AttackObjType() == object.TypePlane &&
			p.Weapon.hasAirCombatLoadout() &&
			!p.Weapon.hasUsableCloseAirCombatWeapon()) {
		return !p.Weapon.HasLoadedAntiAircraftMissile()
	}
	// 战斗机只能是到没燃油才返航
	return false
}

// PlaneMap 保存按配置名称索引的飞机模板。
var PlaneMap = map[string]*Plane{}

// PlaneLoadoutMap 保存每个有多挂载的飞机对应的运行时模板，顺序与配置一致。
var PlaneLoadoutMap = map[string][]*Plane{}

// AllPlaneNames 保存可用飞机模板名称，顺序由配置初始化过程确定。
var AllPlaneNames = []string{}

// NewPlane 生成飞机
func NewPlane(
	name string,
	curPos objPos.MapPos,
	rotation float64,
	shipUid string,
	player faction.Player,
) *Plane {
	plane, ok := PlaneMap[name]
	if !ok {
		log.Fatalf("plane %s no found", name)
	}
	return newPlaneFromTemplate(plane, curPos, rotation, shipUid, player)
}

// NewPlaneWithLoadout 生成指定挂载的飞机；空 loadoutId 使用该机型的默认模板。
func NewPlaneWithLoadout(
	name, loadoutId string,
	curPos objPos.MapPos,
	rotation float64,
	shipUid string,
	player faction.Player,
) *Plane {
	plane, ok := PlaneMap[name]
	if !ok {
		log.Fatalf("plane %s no found", name)
	}
	if loadoutId != "" {
		found := false
		for _, variant := range PlaneLoadoutMap[name] {
			if variant.LoadoutId == loadoutId {
				plane = variant
				found = true
				break
			}
		}
		if !found {
			log.Fatalf("plane %s loadout %s no found", name, loadoutId)
		}
	}
	return newPlaneFromTemplate(plane, curPos, rotation, shipUid, player)
}

// newPlaneFromTemplate 从已经初始化好的运行时模板复制出一架飞机实例。
func newPlaneFromTemplate(
	plane *Plane,
	curPos objPos.MapPos,
	rotation float64,
	shipUid string,
	player faction.Player,
) *Plane {
	p := deepcopy.Copy(*plane).(Plane)

	p.Uid = NextPlaneUID()
	p.CurSpeed = p.MaxSpeed
	p.CurPos = curPos
	p.CurRotation = rotation
	p.BelongPlayer = player
	p.BelongShip = shipUid
	p.Flight.Phase = PlaneFlightPhaseCruising
	p.Flight.VisualScaleStart = 1
	p.Flight.VisualScaleEnd = 1
	p.Landing.Slot = -1

	// 按本次挂载的主要目标类型初始化移动策略。
	p.movementStrategy = newPlaneMovementStrategy(&p)
	p.CaptureRenderPrev()

	return &p
}

// planeTypeTargetObjType 返回只由平台类型决定的旧式默认目标类型。
// 多用途机的目标类型由实际挂载决定，不能使用这个回退。
func planeTypeTargetObjType(planeType PlaneType) object.Type {
	switch planeType {
	case PlaneTypeFighter:
		return object.TypePlane
	case PlaneTypeDiveBomber, PlaneTypeLevelBomber, PlaneTypeTorpedoBomber, PlaneTypeAttacker:
		return object.TypeShip
	default:
		return object.TypeNone
	}
}

// GetPlaneTargetObjType 获取飞机默认挂载的攻击目标类型。
// 多用途机有多个目标类型，调度时应使用 GetPlaneLoadoutForTarget 按具体挂载查询。
func GetPlaneTargetObjType(name string) object.Type {
	plane, ok := PlaneMap[name]
	if !ok {
		log.Fatalf("plane %s no found", name)
	}
	return plane.AttackObjType()
}

// GetPlaneTargetObjTypes 返回该机型所有挂载可出击的目标类型，顺序与配置顺序一致。
func GetPlaneTargetObjTypes(name string) []object.Type {
	if variants := PlaneLoadoutMap[name]; len(variants) > 0 {
		targetTypes := make([]object.Type, 0, len(variants))
		seen := map[object.Type]bool{}
		for _, variant := range variants {
			if variant == nil || variant.TargetType == object.TypeNone || seen[variant.TargetType] {
				continue
			}
			seen[variant.TargetType] = true
			targetTypes = append(targetTypes, variant.TargetType)
		}
		return targetTypes
	}
	plane, ok := PlaneMap[name]
	if !ok || plane.AttackObjType() == object.TypeNone {
		return nil
	}
	return []object.Type{plane.AttackObjType()}
}

// GetPlaneLoadoutForTarget 返回该机型适合目标的挂载模板；同类型只能命中配置中的第一个。
func GetPlaneLoadoutForTarget(name string, targetType object.Type) (*Plane, bool) {
	if variants := PlaneLoadoutMap[name]; len(variants) > 0 {
		for _, variant := range variants {
			if variant != nil && variant.TargetType == targetType {
				return variant, true
			}
		}
		return nil, false
	}
	plane, ok := PlaneMap[name]
	if !ok || plane.AttackObjType() != targetType {
		return nil, false
	}
	return plane, true
}

// GetPlaneDisplayName 获取战机展示用名称
func GetPlaneDisplayName(name string) string {
	if ref := objRef.GetReference(name); ref != nil {
		return ref.DisplayName
	}
	return name
}

// GetPlaneTitle 获取战机图鉴标题，统一拼成“昵称（编号）”，例如“无畏（SBD-3）”。
// 昵称里已经包含编号时不再追加括号，避免“腓特烈港 FF.33e（FF33E）”这类重复。
// 英文 / 俄文使用 ASCII 括号：这两套字体没有全角括号字形，直接拼“（”会显示成豆腐块。
// 雷达图、编队列表等窄栏仍应使用 GetPlaneDisplayName，避免标题被挤爆。
func GetPlaneTitle(name string) string {
	ref := objRef.GetReference(name)
	if ref == nil {
		return name
	}
	// 单字母条目（如测试用的 F / B / A）只是占位名称，不参与拼接
	if len(name) <= 1 || ref.DisplayName == "" {
		return ref.DisplayName
	}
	if containsPlaneCode(ref.DisplayName, name) {
		return ref.DisplayName
	}
	open, close := "（", "）"
	if lang := i18n.CurrentLanguage(); lang == i18n.LanguageEnglish || lang == i18n.LanguageRussian {
		open, close = " (", ")"
	}
	return ref.DisplayName + open + planeTitleCode(name) + close
}

// planeTitleCode 返回图鉴标题里的型号写法；F/A 系列在内部 ID 中省略斜杠，标题按正式型号显示。
func planeTitleCode(name string) string {
	if strings.HasPrefix(name, "FA-") {
		return "F/A-" + strings.TrimPrefix(name, "FA-")
	}
	return name
}

// containsPlaneCode 判断展示名是否已经包含编号，忽略大小写、空格、连字符和点。
func containsPlaneCode(displayName, code string) bool {
	normalize := func(value string) string {
		value = strings.NewReplacer(" ", "", "-", "", ".", "", "/", "").Replace(value)
		return strings.ToLower(value)
	}
	return strings.Contains(normalize(displayName), normalize(code))
}

// GetPlaneCost 获取飞机成本
func GetPlaneCost(name string) (fundsCost int64, timeCost int64) {
	plane, ok := PlaneMap[name]
	if !ok {
		return 0, 0
	}
	return plane.FundsCost, plane.TimeCost
}
