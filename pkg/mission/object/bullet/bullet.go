package bullet

import (
	"image"
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objRef "github.com/narasux/jutland/pkg/mission/object/reference"
	"github.com/narasux/jutland/pkg/mission/object/trail"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// Type 弹药类型
type Type string

const (
	// TypeShell 火炮炮弹
	TypeShell Type = "shell"
	// TypeTorpedo 鱼雷
	TypeTorpedo Type = "torpedo"
	// TypeBomb 炸弹
	TypeBomb Type = "bomb"
	// TypeRocket 火箭弹
	TypeRocket Type = "rocket"
	// TypeMissile 导弹（制导，可追踪舰船或飞机）
	TypeMissile Type = "missile"
	// TypeLaser 镭射
	TypeLaser Type = "laser"
	// TypeRam 撞击事件载体：不飞行，只用于复用伤害结算与战报链路
	TypeRam Type = "ram"
	// TypeDepthCharge 深水炸弹：落点 AoE，只伤潜艇
	TypeDepthCharge Type = "depth_charge"
)

// GuidanceMode 制导模式
type GuidanceMode string

const (
	// GuidanceModePursuit 纯追踪（追尾）：每拍把弹头转向目标当前位置
	GuidanceModePursuit GuidanceMode = "pursuit"
)

// Guidance 制导弹药的配置参数；缺省（nil）表示普通弹药。
type Guidance struct {
	// Mode 制导模式
	Mode GuidanceMode `json:"mode"`
	// TurnRate 最大转向角速度（度/秒，按固定 60 拍/秒换算）
	TurnRate float64 `json:"turnRate"`
}

// TerminalSprintConfig 末段冲刺配置：按发射时锁定的航程比例进入，
// 抛离巡航级后加速并按飞行距离进行蛇形机动。
type TerminalSprintConfig struct {
	// EntryRangeRatio 剩余距离占发射时 FireDistance 的比例上限，范围 (0,1)
	EntryRangeRatio float64 `json:"entryRangeRatio"`
	// SpeedRatio 末段最高速度相对巡航最高速度的倍率，必须大于 1
	SpeedRatio float64 `json:"speedRatio"`
	// AccelerationTime 从进入末段时的速度加速到末段最高速度的时间（秒）
	AccelerationTime float64 `json:"accelerationTime"`
	// TurnRate 末段转向角速度（度/秒，按固定 60 拍/秒换算）
	TurnRate float64 `json:"turnRate"`
	// WeaveAngleMin / WeaveAngleMax 每次转弯的航向偏角范围（度）；每个转向独立随机取值
	WeaveAngleMin float64 `json:"weaveAngleMin"`
	WeaveAngleMax float64 `json:"weaveAngleMax"`
	// WeaveTurns 左右交替的转弯次数（半个 S 波算一次）；必须为非负整数
	WeaveTurns int `json:"weaveTurns"`
	// WeaveEndRatio S 机动在末段进度达到该比例后收直，最后留出追踪修正余量；范围 (0,1]
	WeaveEndRatio float64 `json:"weaveEndRatio"`
	// Sprite 抛掉巡航级后的终段弹体贴图名（bullets/missiles/<name>.png）
	Sprite string `json:"sprite"`
	// JettisonSprite 抛离的无弹头巡航级贴图名；与整弹素材分开，避免掉落的巡航级仍画着弹头
	JettisonSprite string `json:"jettisonSprite"`
}

type CriticalType int

const (
	// CriticalTypeNone 没有暴击
	CriticalTypeNone CriticalType = iota
	// CriticalTypeThreeTimes 三倍暴击
	CriticalTypeThreeTimes
	// CriticalTypeTenTimes 十倍暴击
	CriticalTypeTenTimes
)

// 弹道落角参数：0 表示完全平射，1 表示垂直落下。
// 开火时由射程百分比连续算出，同时决定命中判定、危险界与装甲带，
// 避免在某个固定射程上硬切换直射 / 曲射。
const (
	// PlungeRangeStart 平射阶段的上界（射程百分比）：更近的射击一律按平射处理
	PlungeRangeStart = 0.50
	// PlungeRangeRef 落角达到参考值的射程百分比
	PlungeRangeRef = 0.65
	// dangerHeight 目标有效高度（地图格，约 26 m）：跨射带宽度由它除以落角正切得到
	dangerHeight = 0.20
	// dangerTanRef 参考落角的正切（约 35°）
	dangerTanRef = 0.70
)

// MIRVConfig 核导弹分弹头释放配置。
// 母弹飞到制导点 ReleaseRadius 内（或越过制导点）时释放 Count 枚 Warhead 弹药，
// 弹头落点在制导点周围按 Spread 半径不均匀散开。
type MIRVConfig struct {
	// 分弹头数量
	Count int `json:"count"`
	// 分弹头弹药名（必须是 bullets.json5 中带核战斗部的 missile）
	Warhead string `json:"warhead"`
	// 释放半径（地图格）：母弹离制导点小于该距离时释放
	ReleaseRadius float64 `json:"releaseRadius"`
	// 散布半径（地图格）：分弹头落点围绕制导点分布
	Spread float64 `json:"spread"`
}

// 火炮 / 鱼雷弹药
type Bullet struct {
	// 弹药名称
	Name string `json:"name"`
	// 弹药类型
	Type Type `json:"type"`
	// 口径（炮弹/鱼雷/深弹用；导弹不配置口径，按型号专用）
	Diameter int `json:"diameter"`
	// PenetrationMM 运行时穿深，默认由口径折算；穿甲开关关闭时不参与伤害。
	PenetrationMM float64 `json:"-"`
	// 防空导弹对空／反导命中率；导弹不按口径推导，0 表示走通用口径逻辑
	AntiAirHitChance float64 `json:"antiAirHitChance"`
	// 伤害数值
	Damage float64 `json:"damage"`
	// HP 导弹拦截生命值；仅 TypeMissile 生效。对舰/对地导弹必须填写，0 会被任意防空火力命中即毁；
	// 空对空导弹不进入炮射反导，但仍配置 hp，避免以后开放专用反导武器时回退成 1 点。
	HP float64 `json:"hp"`
	// Stealth 低可探测系数：被发现的距离 = 探测单位视距 × StealthFactor，省略为 1
	Stealth float64 `json:"stealth"`
	// 暴击概率（理论上口径越大越容易被暴击，但是暴击率不应该太高）
	CriticalRate float64 `json:"criticalRate"`
	// 生命（前进太多要消亡）
	Life int

	// 当前位置
	CurPos objPos.MapPos
	// 目标位置
	TargetPos objPos.MapPos
	// 旋转角度
	Rotation float64
	// 速度（当前值，格/拍）
	Speed float64
	// MaxSpeed 巡航速度（格/拍），导弹加速到该值后不再提升
	MaxSpeed float64 `json:"-"`
	// LaunchSpeedRatio 离架速度占巡航速度的比例；导弹必填，范围 (0,1)
	LaunchSpeedRatio float64 `json:"launchSpeedRatio"`
	// AccelerationTime 从离架速度加速到巡航速度所需时间（秒）；导弹必填且为正
	AccelerationTime float64 `json:"accelerationTime"`
	// BoosterBurnTime 尾部助推器按时间抛离的燃烧时间（秒）；0 表示沿用按飞行距离分离
	BoosterBurnTime float64 `json:"boosterBurnTime"`
	// TerminalSprint 末段冲刺配置；nil 表示全程按巡航速度飞行
	TerminalSprint *TerminalSprintConfig `json:"terminalSprint"`
	// accel 每拍速度增量（格/拍²）；可为负（继承高速后减速回自身巡航），0 表示匀速
	accel float64
	// 弹道落角参数 0~1：0 平射（危险界不限制、打水平装甲带），1 垂直落下（跨射带最窄、打垂直装甲带）
	Plunge float64
	// ArmorPlunge 命中减伤带使用的落角 0~1，只影响伤害结算（减伤带与穿甲角），
	// 不影响危险界、PassedAim 与制导；0 表示跟随 Plunge。
	// 末段俯冲攻顶的导弹（如 YJ-20）弹道仍按平射处理，但用本字段走甲板带。
	ArmorPlunge float64 `json:"armorPlunge"`
	// 目标对象类型
	TargetObjType object.Type
	// 前进周期数
	ForwardAge int

	// 所属战舰/战机
	Shooter string
	// 发射者配置名与类型，发射瞬间记录，避免单位已离场后战报只能显示「—」
	ShooterName string
	ShooterType string
	// 发射武器名称，供 observer / 报告按武器归因
	WeaponName string
	// 目标 UID（发射瞬间记录），用于 AoE 时区分被动目标与瞄准目标
	TargetUID string
	// 发射瞬间到提前量落点的距离与射程比例
	FireDistance   float64
	FireRangeRatio float64
	// 本次命中类型：空 = direct，blast / depth_charge / airburst 由结算路径写入
	HitKind string
	// 所属对象类型
	ShooterObjType object.Type
	// 所属阵营（玩家）
	BelongPlayer faction.Player

	// 实际造成的伤害
	RealDamage float64
	// 造成暴击类型
	CriticalType CriticalType
	// 击中的对象类型
	HitObjType object.Type
	// 近炸触发半径，火箭弹与对空编程炮弹使用
	ProximityRadius float64
	// 反潜弹药：鱼雷 / 火箭深弹专用标记，可命中水下潜艇
	AntiSubmarine bool `json:"antiSubmarine"`
	// 由潜艇发射的鱼雷（水面舰普通鱼雷打不到下潜潜艇）
	SubmarineLaunched bool `json:"-"`
	// 爆炸伤害半径，火箭弹与对空编程炮弹使用
	BlastRadius float64
	// 舰射 VT 炮弹的破片命中概率；由发射炮按配置写入，0 表示沿用管理器默认值
	VTFragmentChance float64 `json:"-"`
	// 核战斗部：对舰导弹按核爆 AoE 结算，并生成核爆专属特效
	Nuclear bool `json:"nuclear"`
	// 制导参数（来自弹药模板，nil 表示无制导）
	Guidance *Guidance `json:"guidance"`
	// Sections 弹体分段（弹头→弹尾的长度比例，和应为 1）；例如 [0.5, 0.5]
	// 表示前段续航弹体、后段助推器；支持 2~4 段（弹头 + 1~3 级助推器）。
	Sections []float64 `json:"sections"`
	// DeployedSprite 全部分离后切换的贴图名（如 LRASM 展开弹翼）；空表示继续用原贴图裁切。
	DeployedSprite string `json:"deployedSprite"`
	// MIRV 分弹头配置；nil 表示单弹头。母弹释放后自身不再结算伤害。
	MIRV *MIRVConfig `json:"mirv"`
	// MIRVSource 是释放该分弹头的母弹配置名；普通弹药为空，用于战报标注来源导弹。
	MIRVSource string `json:"-"`
	// mirvReleased 分弹头是否已经释放，保证只释放一次
	mirvReleased bool
	// TerminalTorpedo 反潜导弹飞到目标附近入水后变成的鱼雷弹药名（如 ASROC -> 324mm 反潜鱼雷）。
	// 为空表示全程按导弹飞行；非空时整弹（或抛掉助推段后的前段）飞到目标附近才切换成
	// 该鱼雷的类型、口径与贴图。
	TerminalTorpedo string `json:"terminalTorpedo"`
	// Fuel 导弹剩余燃料（拍）；<=0 表示旧弹药/不限制燃料。
	// 直飞每拍消耗 1，转弯按转角额外消耗；耗尽后不再制导，只惯性飞行到寿命结束。
	Fuel float64 `json:"-"`
	// 制导目标战舰 uid（仅制导鱼雷）
	TargetShipUid string `json:"-"`
	// 制导目标飞机 uid（仅舰载防空导弹）
	TargetPlaneUid string `json:"-"`
	// TargetMissile 反导武器锁定的来袭导弹；只有 TargetObjType == TypeMissile 的弹药使用
	TargetMissile *Bullet `json:"-"`
	// 反鱼雷弹药锁定的鱼雷；只有 TargetObjType == TypeTorpedo 的炮弹会用到
	TargetTorpedo *Bullet `json:"-"`
	// CurHP 导弹当前拦截生命值
	CurHP float64 `json:"-"`
	// Damaged 导弹是否被近防炮打伤但仍存活（用于冒烟尾迹）
	Damaged bool `json:"-"`
	// InterceptDamageTaken 导弹累计承受的拦截伤害
	InterceptDamageTaken float64 `json:"-"`
	// AntiTorpedoChance 反鱼雷炮弹的单发引爆概率，发射时由发射舰火控写入；
	// 0 表示未标注（手写测试弹），结算时回落到管理端默认值
	AntiTorpedoChance float64 `json:"-"`
	// 最后一次已知的目标位置；目标消失后按它继续飞行
	GuidePos objPos.MapPos `json:"-"`
	// Decoyed 是否已被潜艇声诱饵吸走，转去追踪自航诱饵
	Decoyed bool `json:"-"`
	// DecoyTargetUID 投放诱饵的潜艇 UID；鱼雷虽改追诱饵，也不应再命中这艘潜艇
	DecoyTargetUID string `json:"-"`
	// Decoy 被诱走鱼雷追踪的自航诱饵；诱饵消失后保留最后记录的位置
	Decoy *SubmarineDecoy `json:"-"`
	// 离上次留下炮弹或鱼雷尾迹又飞过的距离，单位是地图格
	trailCarry float64
	// 导弹尾迹下一次画尾焰还是灰烟
	missileTrailFlame bool
	// traveled 已飞行距离（地图格）；只有分体导弹累计，用于判定助推段抛离
	traveled float64
	// JettisonDistances 各级助推段抛离距离（地图格，从尾级到头级）；空表示不分离
	JettisonDistances []float64 `json:"-"`
	// jettisonedStages 已抛离的助推级数
	jettisonedStages int
	// terminalEntered 是否已经按航程比例进入末段冲刺；进入后只进不退
	terminalEntered bool
	// terminalStageJettisoned 巡航级是否已经作为独立落体抛离
	terminalStageJettisoned bool
	// terminalEntryDistance 进入末段时到制导点的距离，用作蛇形机动的进度基准
	terminalEntryDistance float64
	// terminalTraveled 进入末段后飞过的距离（地图格）
	terminalTraveled float64
	// terminalTurnAngles 每半个 S 波的带方向航向偏角，进入末段时逐次随机抽取
	terminalTurnAngles []float64
	// terminalTorpedoEntered 末端鱼雷是否已经入水，保证转换与水花只发生一次
	terminalTorpedoEntered bool
	// 慢档绘制插值快照：上一次模拟拍结束时的位姿；只供绘制读取，不参与逻辑与序列化。
	renderPrevPos      objPos.MapPos
	renderPrevRotation float64
	renderPrevValid    bool
}

// CanHitSubmerged 能否命中完全下潜的潜艇。
// 深弹恒真；火箭深弹与鱼雷看反潜标记，潜艇自身鱼雷恒真；其余弹药一律打不到水下。
func (b *Bullet) CanHitSubmerged() bool {
	switch b.Type {
	case TypeDepthCharge:
		return true
	case TypeRocket:
		return b.AntiSubmarine
	case TypeTorpedo:
		return b.AntiSubmarine || b.SubmarineLaunched
	case TypeMissile:
		return b.AntiSubmarine
	default:
		return false
	}
}

// IsASWRocket 是否为火箭深弹（反潜火箭）：按火箭弹飞行并画尾迹，落点按深弹 AoE 结算。
func (b *Bullet) IsASWRocket() bool {
	return b.Type == TypeRocket && b.AntiSubmarine
}

// IsGuided 是否制导弹药
func (b *Bullet) IsGuided() bool {
	return b.Guidance != nil
}

// DisplayName 返回弹药在当前语言下的图鉴显示名。
// 显示名只在 references 图鉴里维护，bullets.json5 不配置；启动期会校验每型导弹都有图鉴条目，
// 这里不再回退型号名，避免把内部 ID 当成展示文案。
func DisplayName(name string) string {
	if ref := objRef.GetReference(name); ref != nil {
		return ref.DisplayName
	}
	return ""
}

const (
	// torpedoDetonationRefDamage 鱼雷诱爆系数的基准战斗部伤害。
	torpedoDetonationRefDamage = 4500.0
	// torpedoDetonationFactorMin/Max 诱爆系数的上下限，避免极端战斗部把
	// 反鱼雷概率放大到必中或压到归零。
	torpedoDetonationFactorMin = 0.45
	torpedoDetonationFactorMax = 2.2
	// torpedoAirDropFactor 空中投放鱼雷的诱爆修正：入水姿态不稳、航速低于同代
	// 舰载雷、航迹更长，自卫火控的拦截窗口也更大，因此比同战斗部的舰载雷好拦。
	torpedoAirDropFactor = 1.5
)

// TorpedoDetonationFactor 返回鱼雷被单发机炮诱爆的相对难易（1 为基准）。
// 战斗部越大，鱼雷越难被一发小口径弹引爆：轻型反潜雷明显好拦，610mm 氧气雷
// 与回天这类重雷更难；航空鱼雷在同战斗部的基础上再乘 torpedoAirDropFactor。
// 只用于反鱼雷结算。
func (b *Bullet) TorpedoDetonationFactor() float64 {
	if b.Damage <= 0 {
		return 1
	}
	factor := torpedoDetonationRefDamage / b.Damage
	if b.ShooterObjType == object.TypePlane {
		factor *= torpedoAirDropFactor
	}
	return min(torpedoDetonationFactorMax, max(torpedoDetonationFactorMin, factor))
}

// SteerTowards 把弹头朝目标方向转一个受限制的角度（纯追踪）。
// maxTurn 是这一拍允许的最大转角（度），<=0 表示直接对准。
func (b *Bullet) SteerTowards(target objPos.MapPos, maxTurn float64) {
	b.SteerTowardsOffset(target, maxTurn, 0)
}

// SteerTowardsOffset 朝目标方位加一个航向偏角转向；偏角只用于末段蛇形机动，
// 仍受最大转角限制，避免为了摆出 S 形而瞬间折返。
func (b *Bullet) SteerTowardsOffset(target objPos.MapPos, maxTurn, offset float64) {
	if b.Guidance == nil {
		return
	}
	b.Rotation = turnTowards(b.Rotation, b.CurPos.Angle(target)+offset, maxTurn)
}

// turnTowards 沿最短方向把 current 转向 target，单次最多转 maxDelta 度。
func turnTowards(current, target, maxDelta float64) float64 {
	delta := math.Mod(target-current+540, 360) - 180
	if maxDelta > 0 {
		delta = max(-maxDelta, min(maxDelta, delta))
	}
	return math.Mod(current+delta+360, 360)
}

// HasAirburst 对空近炸破片：火箭弹及编程引信炮弹共用结算。
func (b *Bullet) HasAirburst() bool {
	return b.BlastRadius > 0 &&
		(b.TargetObjType == object.TypePlane || b.TargetObjType == object.TypeMissile)
}

// PlungeForRange 由射程百分比换算弹道落角参数。
// 近距离弹道低伸，落角接近 0；远距离落角变陡，0.65R 附近接近垂直落下。
func PlungeForRange(rangePercent float64) float64 {
	progress := (rangePercent - PlungeRangeStart) / (PlungeRangeRef - PlungeRangeStart)
	progress = min(1, max(0, progress))
	// smoothstep：两端斜率为 0，落角与装甲带都不会在某个射程上突然变化
	return progress * progress * (3 - 2*progress)
}

// EffectiveArmorPlunge 返回命中减伤带使用的落角。
// 未单独配置 armorPlunge 时跟随弹道落角，让炮弹、炸弹与核爆沿用原来的减伤带。
func (b *Bullet) EffectiveArmorPlunge() float64 {
	if b.ArmorPlunge > 0 {
		return b.ArmorPlunge
	}
	return b.Plunge
}

// DangerSpace 沿弹道方向的命中容差（地图格）。
// 平射时弹道低伸，炮弹总能从舰体上扫过，返回 +Inf 表示不限制；
// 落角越陡，危险界越窄，打远 / 打近就会脱靶。
func (b *Bullet) DangerSpace() float64 {
	if b.Plunge <= 0 {
		return math.Inf(1)
	}
	return dangerHeight / (b.Plunge * dangerTanRef)
}

// PassedAim 沿弹道方向是否已经越过瞄准点一个危险界的距离。
// 平射弹药永不成立（会一直飞到寿命结束），吊射弹药据此判定落水。
func (b *Bullet) PassedAim() bool {
	radians := b.Rotation * math.Pi / 180
	along := (b.CurPos.RX-b.TargetPos.RX)*math.Sin(radians) -
		(b.CurPos.RY-b.TargetPos.RY)*math.Cos(radians)
	return along > b.DangerSpace()
}

// CaptureRenderPrev 记录当前位姿，供慢档绘制插值；模拟推进前调用。
func (b *Bullet) CaptureRenderPrev() {
	b.renderPrevPos = b.CurPos
	b.renderPrevRotation = b.Rotation
	b.renderPrevValid = true
}

// RenderTransform 返回绘制用位姿：alpha=0 为上一拍，alpha=1 为当前拍。
func (b *Bullet) RenderTransform(alpha float64) (objPos.MapPos, float64) {
	if !b.renderPrevValid {
		return b.CurPos, b.Rotation
	}
	if alpha <= 0 {
		return b.renderPrevPos, b.renderPrevRotation
	}
	if alpha >= 1 {
		return b.CurPos, b.Rotation
	}
	return b.renderPrevPos.Interpolate(b.CurPos, alpha),
		geometry.InterpolateAngle(b.renderPrevRotation, b.Rotation, alpha)
}

// Forward 弹药前进。
// 所有弹药都沿直线飞行，能否命中由危险界与舰体几何决定；
// 越过瞄准点的吊射弹药由 PassedAim 判定落水。
func (b *Bullet) Forward() {
	// 导弹离架后逐拍向自身巡航速度调整：低速时加速，继承来的高速在阻力下减速。
	if b.accel > 0 && b.Speed < b.MaxSpeed {
		b.Speed = min(b.MaxSpeed, b.Speed+b.accel)
	} else if b.accel < 0 && b.Speed > b.MaxSpeed {
		b.Speed = max(b.MaxSpeed, b.Speed+b.accel)
	}
	nextPos := b.CurPos.Copy()
	nextPos.AddRx(math.Sin(b.Rotation*math.Pi/180) * b.Speed)
	nextPos.SubRy(math.Cos(b.Rotation*math.Pi/180) * b.Speed)
	b.CurPos = nextPos

	// 分体导弹按实际飞行距离判定助推段抛离，与速度档无关
	if len(b.Sections) >= 2 {
		b.traveled += b.Speed
	}
	if b.terminalEntered {
		b.terminalTraveled += b.Speed
	}

	// 修改生命 & 前进周期数
	b.Life--
	b.ForwardAge++
}

// BoostDistance 返回导弹从离架速度过渡到自身巡航速度期间飞过的距离（地图格）。
// 加速与继承高速后的减速都按同一段过渡时间计算；没有过渡时返回 0。
// 分体导弹据此在速度回到巡航的那一拍抛离。
func (b *Bullet) BoostDistance() float64 {
	if b.accel == 0 || b.MaxSpeed == b.Speed {
		return 0
	}
	ticks := math.Abs(b.MaxSpeed-b.Speed) / math.Abs(b.accel)
	return (b.Speed + b.MaxSpeed) / 2 * ticks
}

// separatedStages 返回按飞行距离已经到点的助推级数。
// 它只看距离，不依赖管理端是否已经生成助推段，绘制与入水判定才能和飞行同步。
func (b *Bullet) separatedStages() int {
	count := 0
	for _, distance := range b.JettisonDistances {
		if b.traveled < distance {
			break
		}
		count++
	}
	return count
}

// BoosterJettisoned 所有发射助推级是否都已抛离（按距离或按时间）。
// 对两段弹而言就是尾部助推段已分离；对三级导弹则要等第三级也分离。
func (b *Bullet) BoosterJettisoned() bool {
	return len(b.Sections) >= 2 && b.jettisonedStageCount() >= len(b.Sections)-1
}

// JettisonedStages 返回已经抛离的助推级数。
func (b *Bullet) JettisonedStages() int {
	return b.jettisonedStages
}

// jettisonedStageCount 返回当前已抛离的级数：按时间分离的导弹以实际抛离事件为准，
// 其余导弹仍按飞行距离推导，保持原有绘制/入水判定在管理端生成分离件之前就能生效。
func (b *Bullet) jettisonedStageCount() int {
	if b.BoosterBurnTime > 0 {
		return b.jettisonedStages
	}
	return b.separatedStages()
}

// AssignJettisonDistances 按起飞加速段和剩余航程分配各级抛离距离。
// 第一级在到速时抛离；后续级沿航程均匀铺开，最后一级留在 MIRV 释放半径之前。
// FireDistance 为 0（手写测试弹）时退化为第一级距离，不额外铺开。
func (b *Bullet) AssignJettisonDistances() {
	stages := len(b.Sections) - 1
	b.JettisonDistances = b.JettisonDistances[:0]
	if stages <= 0 {
		return
	}
	if b.BoosterBurnTime > 0 {
		return
	}
	first := b.BoostDistance()
	if stages == 1 || b.FireDistance <= 0 {
		b.JettisonDistances = append(b.JettisonDistances, first)
		return
	}
	end := b.FireDistance - 1
	if b.MIRV != nil {
		release := b.MIRV.ReleaseRadius
		if release <= 0 {
			release = 1.5
		}
		end = b.FireDistance - release - 1
	}
	if end < 1 {
		end = 1
	}
	// 目标很近时，起飞加速段可能已经越过释放点；压到航程前段，保证三级都能在释放前分离。
	if first <= 0 || first > end*0.4 {
		first = end * 0.4
	}
	if first < 0.1 {
		first = 0.1
	}
	b.JettisonDistances = append(b.JettisonDistances, first)
	for i := 1; i < stages; i++ {
		frac := float64(i) / float64(stages-1)
		b.JettisonDistances = append(b.JettisonDistances, first+(end-first)*frac)
	}
}

// boosterBurnElapsed 返回按时间抛离的尾部助推器是否已经燃尽。
func (b *Bullet) boosterBurnElapsed() bool {
	if b.BoosterBurnTime <= 0 {
		return false
	}
	burnTicks := b.BoosterBurnTime * float64(constants.MaxTPS)
	return float64(b.ForwardAge)+1e-9 >= burnTicks
}

// UpdateTerminalSprint 在距离进入“发射时航程 × 比例”以内时启动末段冲刺。
// 必须等尾部助推器按时间抛离后才判断；进入状态后只置位一次，不会因目标再次拉开而退回巡航。
// random 提供 [0,1) 战斗随机数；进入时抽取首摆方向和每次转弯的独立偏角。
func (b *Bullet) UpdateTerminalSprint(random func() float64) bool {
	cfg := b.TerminalSprint
	if cfg == nil || b.terminalEntered || !b.BoosterJettisoned() || b.FireDistance <= 0 {
		return false
	}
	remaining := b.CurPos.Distance(b.GuidePos)
	if remaining > b.FireDistance*cfg.EntryRangeRatio {
		return false
	}
	b.terminalEntered = true
	b.terminalEntryDistance = remaining
	b.terminalTraveled = 0
	b.terminalStageJettisoned = false
	b.terminalTurnAngles = b.terminalTurnAngles[:0]
	if cfg.WeaveTurns > 0 && cfg.WeaveAngleMax > 0 {
		if random == nil {
			random = func() float64 { return 0.5 }
		}
		direction := -1.0
		if random() >= 0.5 {
			direction = 1
		}
		spread := cfg.WeaveAngleMax - cfg.WeaveAngleMin
		for i := 0; i < cfg.WeaveTurns; i++ {
			amplitude := cfg.WeaveAngleMin + random()*spread
			b.terminalTurnAngles = append(b.terminalTurnAngles, direction*amplitude)
			direction = -direction
		}
	}

	newMaxSpeed := b.MaxSpeed * cfg.SpeedRatio
	b.MaxSpeed = newMaxSpeed
	if cfg.AccelerationTime > 0 && b.Speed < newMaxSpeed {
		b.accel = (newMaxSpeed - b.Speed) /
			(cfg.AccelerationTime * float64(constants.MaxTPS))
	} else {
		b.Speed = newMaxSpeed
		b.accel = 0
	}
	return true
}

// TerminalSprintActive 返回是否已经进入末段冲刺。
func (b *Bullet) TerminalSprintActive() bool {
	return b.TerminalSprint != nil && b.terminalEntered
}

// TerminalWeaveOffset 返回当前末段航向偏角。进度按进入末段后飞过的距离占
// 入段时剩余距离的比例计算；偏角在起点与收直点都回到 0，weaveEndRatio 之后
// 保持 0，留出末段高速转向的修正余量。
func (b *Bullet) TerminalWeaveOffset() float64 {
	cfg := b.TerminalSprint
	if cfg == nil || !b.terminalEntered || len(b.terminalTurnAngles) == 0 || cfg.WeaveEndRatio <= 0 {
		return 0
	}
	if b.terminalEntryDistance <= 0 || b.terminalTraveled >= b.terminalEntryDistance {
		return 0
	}
	progress := max(0, min(1, b.terminalTraveled/b.terminalEntryDistance))
	waveProgress := progress / cfg.WeaveEndRatio
	if waveProgress >= 1 {
		return 0
	}
	turnProgress := waveProgress * float64(len(b.terminalTurnAngles))
	turn := int(turnProgress)
	if turn >= len(b.terminalTurnAngles) {
		return 0
	}
	return b.terminalTurnAngles[turn] * math.Sin(math.Pi*(turnProgress-float64(turn)))
}

// TerminalTurnRate 返回当前阶段使用的最大转向角速度配置值（度/秒）。
func (b *Bullet) TerminalTurnRate() float64 {
	if b.TerminalSprintActive() {
		return b.TerminalSprint.TurnRate
	}
	if b.Guidance == nil {
		return 0
	}
	return b.Guidance.TurnRate
}

// MissileBodyRatio 返回当前弹体占整张贴图的比例；未分段或尚未抛离时为 1。
// 每抛一级，就从弹尾裁掉一段；剩余弹体 = 弹头 + 尚未抛离的级。
func (b *Bullet) MissileBodyRatio() float64 {
	if b.DeployedSprite != "" && b.BoosterJettisoned() {
		return 1
	}
	separated := b.jettisonedStageCount()
	if len(b.Sections) < 2 || separated <= 0 {
		return 1
	}
	remaining := len(b.Sections) - separated
	if remaining < 1 {
		remaining = 1
	}
	ratio := 0.0
	for i := 0; i < remaining; i++ {
		ratio += b.Sections[i]
	}
	if ratio <= 0 {
		return 1
	}
	return ratio
}

// MissileBodyImg 返回当前应绘制的导弹贴图；尾部助推段抛离后裁掉弹尾，只保留前段。
func (b *Bullet) MissileBodyImg() *ebiten.Image {
	if b.TerminalSprintActive() && b.TerminalSprint.Sprite != "" {
		return bulletImg.GetMissile(b.TerminalSprint.Sprite)
	}
	if b.DeployedSprite != "" && b.BoosterJettisoned() {
		return bulletImg.GetMissile(b.DeployedSprite)
	}
	img := GetImgOf(b)
	ratio := b.MissileBodyRatio()
	if ratio >= 1 {
		return img
	}
	bounds := img.Bounds()
	cut := bounds.Min.Y + int(math.Round(float64(bounds.Dy())*ratio))
	cut = max(bounds.Min.Y, min(cut, bounds.Max.Y))
	sub, ok := img.SubImage(image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, cut)).(*ebiten.Image)
	if !ok {
		return img
	}
	return sub
}

const (
	// terminalTorpedoEntryRadiusCells 末端鱼雷的入水半径（地图格）。
	// 反潜导弹的助推段在到速时就抛离，但前段要一直按导弹飞到目标附近才入水，
	// 否则画面上会在半路落水，看不到它飞向目标。
	terminalTorpedoEntryRadiusCells = 2.0
)

// terminalTorpedoEntryAim 返回末端鱼雷的入水参考点：优先用制导跟踪点（目标当前位置），
// 没有跟踪点的旧弹药退回发射瞬间的瞄准点。
func (b *Bullet) terminalTorpedoEntryAim() objPos.MapPos {
	if b.GuidePos.RX != 0 || b.GuidePos.RY != 0 {
		return b.GuidePos
	}
	return b.TargetPos
}

// SplashdownTerminalTorpedo 把飞到目标附近的反潜导弹转成普通鱼雷。
// 整弹飞行的反潜导弹（没有 sections）直接整弹入水；分体导弹要等助推段抛离后，用剩下的前段入水。
// 返回 true 表示本拍刚入水，管理端据此生成入水水花；同一发弹只会转换一次。
func (b *Bullet) SplashdownTerminalTorpedo() bool {
	if b.terminalTorpedoEntered || b.TerminalTorpedo == "" ||
		b.Type != TypeMissile || !b.AntiSubmarine ||
		(len(b.Sections) >= 2 && !b.BoosterJettisoned()) ||
		!b.CurPos.Near(b.terminalTorpedoEntryAim(), terminalTorpedoEntryRadiusCells) {
		return false
	}
	tpl, ok := Map[b.TerminalTorpedo]
	if !ok || tpl == nil || tpl.Type != TypeTorpedo {
		return false
	}

	b.terminalTorpedoEntered = true
	// 入水后按鱼雷模板结算：型号、口径、战斗部与暴击都换成末端鱼雷自己的，
	// 不同反潜导弹才能带不同的末端雷，而不是全部沿用导弹阶段的伤害。
	b.Name = b.TerminalTorpedo
	b.Type = tpl.Type
	b.Diameter = tpl.Diameter
	b.Damage = tpl.Damage
	b.CriticalRate = tpl.CriticalRate
	// 入水后按鱼雷口径折算穿深，与普通鱼雷一致。
	b.PenetrationMM = float64(b.Diameter) * 1.5
	// 入水后按鱼雷模板的转向能力追踪；模板没写制导时保留导弹段的制导，
	// 避免末端鱼雷退化成直航雷。
	if tpl.Guidance != nil {
		b.Guidance = tpl.Guidance
	}
	// 入水后不再有火箭加速与助推段；燃料逻辑也切回普通鱼雷（不受燃料限制）。
	b.accel = 0
	b.MaxSpeed = b.Speed
	b.Fuel = 0
	b.Sections = nil
	return true
}

// MIRVSpent 返回母弹是否已经释放分弹头。释放后的母弹不再参与命中、伤害和特效。
func (b *Bullet) MIRVSpent() bool {
	return b.mirvReleased
}

// TakeReleasedWarheads 在母弹进入释放半径 / 越过制导点 / 寿命耗尽时生成分弹头。
// 返回的弹头已经具备独立的落点与飞行参数；同一发母弹只会释放一次。
func (b *Bullet) TakeReleasedWarheads() []*Bullet {
	if b.MIRV == nil || b.mirvReleased || b.Type != TypeMissile {
		return nil
	}
	aim := b.GuidePos
	if aim.RX == 0 && aim.RY == 0 {
		aim = b.TargetPos
	}
	releaseRadius := b.MIRV.ReleaseRadius
	if releaseRadius <= 0 {
		releaseRadius = 1.5
	}
	distance := b.CurPos.Distance(aim)
	radians := b.Rotation * math.Pi / 180
	// 与核导弹引爆口径一致：目标方向点积 <= 0 表示已经越过制导点。
	along := math.Sin(radians)*(aim.RX-b.CurPos.RX) - math.Cos(radians)*(aim.RY-b.CurPos.RY)
	if b.Life > 0 && distance > releaseRadius && along > 0 {
		return nil
	}
	b.mirvReleased = true
	if b.MIRV.Warhead == "" {
		return nil
	}
	tpl, ok := Map[b.MIRV.Warhead]
	if !ok || tpl == nil || tpl.Type != TypeMissile || !tpl.Nuclear {
		return nil
	}

	count := max(1, b.MIRV.Count)
	spread := b.MIRV.Spread
	if spread <= 0 {
		spread = 2.5
	}
	points := mirvAimPoints(aim, count, spread, b.CurPos.RX, b.CurPos.RY, b.ForwardAge)
	warheads := make([]*Bullet, 0, count)
	speed := max(b.Speed, 0.35)
	for i := 0; i < count; i++ {
		w := *tpl
		w.CurPos = b.CurPos.Copy()
		w.TargetPos = points[i]
		w.GuidePos = points[i]
		w.Rotation = w.CurPos.Angle(points[i])
		w.Speed = speed
		w.MaxSpeed = speed
		w.Life = int(math.Ceil(w.CurPos.Distance(points[i])/speed)) + 5
		w.TargetObjType = object.TypeShip
		w.HitKind = ""
		w.HitObjType = object.TypeNone
		w.RealDamage = 0
		w.TargetUID = b.TargetUID
		w.Shooter = b.Shooter
		w.ShooterName = b.ShooterName
		w.ShooterType = b.ShooterType
		w.ShooterObjType = b.ShooterObjType
		w.WeaponName = b.WeaponName
		w.BelongPlayer = b.BelongPlayer
		w.TargetShipUid = ""
		w.TargetPlaneUid = ""
		w.TargetMissile = nil
		w.TargetTorpedo = nil
		w.MIRVSource = b.Name
		w.FireDistance = b.FireDistance
		w.FireRangeRatio = b.FireRangeRatio
		w.MIRV = nil
		w.Sections = nil
		w.Guidance = nil
		w.TerminalTorpedo = ""
		w.initInterceptHP()
		w.Fuel = 0
		w.accel = 0
		w.Plunge = 1
		w.ArmorPlunge = 1
		w.ForwardAge = 0
		w.traveled = 0
		w.trailCarry = 0
		w.JettisonDistances = nil
		w.jettisonedStages = 0
		w.terminalTorpedoEntered = false
		w.mirvReleased = false
		w.CaptureRenderPrev()
		warheads = append(warheads, &w)
	}
	return warheads
}

// mirvAimPoints 生成分弹头落点：1 个中心点 + count-1 个环向点，每枚弹头独立落点。
// 中心点保证目标本体一定吃到伤害，环向点按角度 / 半径确定性抖动，避免均匀圆环。
func mirvAimPoints(
	aim objPos.MapPos, count int, spread, seedX, seedY float64, age int,
) []objPos.MapPos {
	unique := max(1, count)
	ringUnique := max(1, unique-1)
	seed := uint32(math.Abs(seedX*97 + seedY*53 + float64(age)*11))
	points := make([]objPos.MapPos, 0, count)
	for i := 0; i < count; i++ {
		slot := i % unique
		if slot == 0 {
			// 中心点由一枚弹头命中，保证目标本体一定吃到伤害。
			points = append(points, objPos.NewR(aim.RX, aim.RY))
			continue
		}
		ringIndex := slot - 1
		angleJitter := float64(int((seed>>uint(slot*3))&7)-3) * 0.04
		radiusJitter := float64((seed>>uint(slot*5+2))&15) / 15
		angle := 2*math.Pi*float64(ringIndex)/float64(ringUnique) + angleJitter
		radius := spread * (0.55 + 0.45*radiusJitter)
		points = append(points, objPos.NewR(
			aim.RX+math.Cos(angle)*radius,
			aim.RY+math.Sin(angle)*radius,
		))
	}
	return points
}

const (
	// 炮弹和鱼雷大约每飞过半个地图格留一个尾迹点，一拍最多一个。
	trailSampleDistance = 0.5
	rocketTrailInterval = 3
)

// GenTrails 生成尾流
func (b *Bullet) GenTrails() []*trail.Trail {
	// 已经命中的没有尾流
	if b.HitObjType != object.TypeNone {
		return nil
	}
	if b.Type == TypeMissile {
		return b.genMissileTrails()
	}
	if b.Type == TypeRocket {
		return b.genRocketTrails()
	}
	// 深水炸弹没有尾迹，避免在海上画出投弹落点
	if b.Type == TypeDepthCharge {
		return nil
	}
	// 刚刚发射的不添加尾流，镭射也没有尾流
	if b.ForwardAge <= 10 || b.Type == TypeLaser {
		return nil
	}
	b.trailCarry += b.Speed
	if b.trailCarry < trailSampleDistance {
		return nil
	}
	b.trailCarry -= trailSampleDistance

	// 不同类型的尾流特性不同
	diffusionRate, multipleSizeAsLife, lifeReductionRate := 0.1, 7.0, 2.0
	if b.Type == TypeTorpedo {
		diffusionRate, multipleSizeAsLife, lifeReductionRate = 0.5, 8.0, 3.0
	}
	size := float64(GetImgWidth(b.Name, b.Type, b.Diameter))
	return []*trail.Trail{
		trail.New(
			b.CurPos, textureImg.TrailShapeRect,
			size, diffusionRate,
			size*multipleSizeAsLife, lifeReductionRate,
			0, b.Rotation, nil,
		),
	}
}

// genMissileTrails 导弹按飞行距离采样尾迹，避免高速导弹每 3 拍才留一个点、
// 看起来几乎没有尾焰；0.2 格约等于 ASROC 的 3 拍，同时让小猎犬/黄铜骑士每拍都能留下尾焰。
func (b *Bullet) genMissileTrails() []*trail.Trail {
	const missileTrailSampleDistance = 0.2
	if b.ForwardAge <= 1 {
		return nil
	}
	sampleDistance := missileTrailSampleDistance
	if b.Damaged {
		// 受伤导弹拉更密的黑烟，玩家能看出它已经被近防炮咬住但还没坠毁。
		sampleDistance = 0.12
	}
	b.trailCarry += b.Speed
	if b.trailCarry < sampleDistance {
		return nil
	}
	b.trailCarry -= sampleDistance

	sinVal := math.Sin(b.Rotation * math.Pi / 180)
	cosVal := math.Cos(b.Rotation * math.Pi / 180)
	pos := b.CurPos.Copy()
	if b.Damaged {
		pos.SubRx(sinVal * b.Speed * 1.1)
		pos.AddRy(cosVal * b.Speed * 1.1)
		return []*trail.Trail{
			trail.New(
				pos, textureImg.TrailShapeCircle,
				6.8, 0.16,
				125, 3.2,
				0, 0, colorx.DarkSilver,
			),
		}
	}

	b.missileTrailFlame = !b.missileTrailFlame
	if b.missileTrailFlame {
		pos.SubRx(sinVal * b.Speed * 0.9)
		pos.AddRy(cosVal * b.Speed * 0.9)
		return []*trail.Trail{
			trail.New(
				pos, textureImg.TrailShapeCircle,
				3.8, 0.18,
				120, 7.5,
				0, 0, colorx.Orange,
			),
		}
	}

	pos.SubRx(sinVal * b.Speed * 1.5)
	pos.AddRy(cosVal * b.Speed * 1.5)
	return []*trail.Trail{
		trail.New(
			pos, textureImg.TrailShapeCircle,
			5.5, 0.10,
			105, 3.0,
			0, 0, colorx.DarkSilver,
		),
	}
}

// genRocketTrails 每 3 拍留一个圆点，尾焰和灰烟交替；普通火箭弹共用该表现。
func (b *Bullet) genRocketTrails() []*trail.Trail {
	if b.ForwardAge <= 1 || b.ForwardAge%rocketTrailInterval != 0 {
		return nil
	}

	sinVal := math.Sin(b.Rotation * math.Pi / 180)
	cosVal := math.Cos(b.Rotation * math.Pi / 180)
	pos := b.CurPos.Copy()
	if (b.ForwardAge/rocketTrailInterval)%2 == 1 {
		pos.SubRx(sinVal * b.Speed * 0.9)
		pos.AddRy(cosVal * b.Speed * 0.9)
		return []*trail.Trail{
			trail.New(
				pos, textureImg.TrailShapeCircle,
				3.2, 0.18,
				120, 7.5,
				0, 0, colorx.Orange,
			),
		}
	}

	pos.SubRx(sinVal * b.Speed * 1.5)
	pos.AddRy(cosVal * b.Speed * 1.5)
	return []*trail.Trail{
		trail.New(
			pos, textureImg.TrailShapeCircle,
			5.5, 0.10,
			105, 3.0,
			0, 0, colorx.DarkSilver,
		),
	}
}

// Map 弹药表
var Map = map[string]*Bullet{}

// New 新建弹药
func New(
	name string,
	curPos, targetPos objPos.MapPos,
	shooterUid string,
	shooterObjType object.Type,
	shooterBelongPlayer faction.Player,
	targetObjectType object.Type,
	speed float64,
	life int,
	plunge float64,
) *Bullet {
	tpl, ok := Map[name]
	if !ok {
		log.Fatalf("bullet %s no found", name)
	}
	b := *tpl

	b.CurPos = curPos
	b.TargetPos = targetPos
	b.Plunge = plunge
	b.TargetObjType = targetObjectType
	if b.PenetrationMM <= 0 {
		b.PenetrationMM = float64(b.Diameter) * 1.5
	}

	b.Rotation = curPos.Angle(targetPos)
	b.Speed = speed
	b.MaxSpeed = speed
	// 起飞速度段：离架先按比例低速飞行，再在设定秒数内加速到发射架给出的巡航速度。
	// 模拟固定步长，速度档不再改变弹速或加速度。
	if b.LaunchSpeedRatio > 0 && b.LaunchSpeedRatio < 1 && b.AccelerationTime > 0 {
		b.Speed = speed * b.LaunchSpeedRatio
		b.accel = speed * (1 - b.LaunchSpeedRatio) /
			(b.AccelerationTime * float64(constants.MaxTPS))
	}
	b.Life = life
	b.initInterceptHP()

	b.Shooter = shooterUid
	b.ShooterObjType = shooterObjType
	b.BelongPlayer = shooterBelongPlayer

	b.CriticalType = CriticalTypeNone
	b.HitObjType = object.TypeNone
	b.CaptureRenderPrev()
	return &b
}

// InheritLaunchVelocity 把发射平台的平移速度向量叠加到弹药离架初速上。
// 只影响离架瞬间：导弹自身的 MaxSpeed 仍是最终巡航速度，初速高于巡航时按
// AccelerationTime 减速回巡航，低于时加速。载机速度不会永久抬高导弹的巡航上限。
// speed <= 0 或方向无速度时不做修改。
func (b *Bullet) InheritLaunchVelocity(speed, rotation float64) {
	if b == nil || speed <= 0 {
		return
	}
	shooterRad := rotation * math.Pi / 180
	shooterVX, shooterVY := math.Sin(shooterRad)*speed, -math.Cos(shooterRad)*speed
	missileRad := b.Rotation * math.Pi / 180
	dirX, dirY := math.Sin(missileRad), -math.Cos(missileRad)

	launchVX, launchVY := dirX*b.Speed+shooterVX, dirY*b.Speed+shooterVY
	newSpeed := math.Hypot(launchVX, launchVY)
	if newSpeed <= 0 {
		return
	}

	b.Speed = newSpeed
	b.Rotation = math.Atan2(launchVX, -launchVY) * 180 / math.Pi
	if b.Rotation < 0 {
		b.Rotation += 360
	}
	// 初速可能因继承载机速度而高于或低于自身巡航速度；两种情况都在原加速时间内
	// 过渡回自身巡航速度，用带符号的 accel 表示加速(+)或减速(-)。
	if ticks := b.AccelerationTime * float64(constants.MaxTPS); ticks > 0 {
		b.accel = (b.MaxSpeed - b.Speed) / ticks
	}
}

// GetType 获取弹药类型
func GetType(name string) Type {
	b, ok := Map[name]
	if !ok {
		log.Fatalf("bullet %s no found", name)
	}
	return b.Type
}

// CanHitSubmergedByName 该名称的弹药能否命中下潜潜艇；供发射器初始化时缓存。
func CanHitSubmergedByName(name string) bool {
	if b, ok := Map[name]; ok {
		return b.CanHitSubmerged()
	}
	return false
}

// GetImg 获取弹药图片；导弹按型号名取图，其余类型按口径共用。
func GetImg(btType Type, btName string, diameter int) *ebiten.Image {
	switch btType {
	case TypeShell:
		return bulletImg.GetShell(diameter)
	case TypeTorpedo:
		return bulletImg.GetTorpedo(btName, diameter)
	case TypeBomb:
		return bulletImg.GetBomb(diameter)
	case TypeRocket:
		return bulletImg.GetRocket(diameter)
	case TypeMissile:
		return bulletImg.GetMissile(btName)
	case TypeDepthCharge:
		return bulletImg.GetDepthCharge(diameter)
	case TypeLaser:
		return bulletImg.GetLaser(diameter)
	}
	return bulletImg.NotFount
}

// GetImgOf 获取弹药显示图片；火箭深弹与刺猬弹等深弹共用 depth_charges 贴图目录。
func GetImgOf(b *Bullet) *ebiten.Image {
	if b.IsASWRocket() {
		return bulletImg.GetDepthCharge(b.Diameter)
	}
	return GetImg(b.Type, b.Name, b.Diameter)
}

var BulletImgWidthMap = map[string]int{}

// GetImgWidth 获取弹药图片宽度（虽然可能价值不大，总之先加一点缓存 :）
func GetImgWidth(btName string, btType Type, diameter int) int {
	if width, ok := BulletImgWidthMap[btName]; ok {
		return width
	}
	width := GetImg(btType, btName, diameter).Bounds().Dx()
	BulletImgWidthMap[btName] = width
	return width
}
