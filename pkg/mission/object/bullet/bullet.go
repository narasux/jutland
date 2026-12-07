package bullet

import (
	"image"
	"log"
	"math"
	"path"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/object/trail"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/utils/colorx"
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
	// TurnRate 最大转向角速度（度/秒，60 拍基准；运行时按全局速度倍率换算）
	TurnRate float64 `json:"turnRate"`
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
	// DisplayNames 按语言代码的显示名，用于战报/UI；不参与战斗计算。
	// 例如 ASROC: {"zh-Hans": "阿斯洛克", "en": "ASROC"}。
	DisplayNames map[string]string `json:"displayNames"`
	// 防空导弹对空命中率；导弹不按口径推导，0 表示走通用口径逻辑
	AntiAirHitChance float64 `json:"antiAirHitChance"`
	// 伤害数值
	Damage float64 `json:"damage"`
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
	// accel 每拍速度增量（格/拍²）；0 表示匀速
	accel float64
	// 弹道落角参数 0~1：0 平射（危险界不限制、打水平装甲带），1 垂直落下（跨射带最窄、打垂直装甲带）
	Plunge float64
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
	// 核战斗部：对舰导弹按核爆 AoE 结算，并生成核爆专属特效
	Nuclear bool `json:"nuclear"`
	// 制导参数（来自弹药模板，nil 表示无制导）
	Guidance *Guidance `json:"guidance"`
	// Sections 弹体分段（弹头→弹尾的长度比例，和应为 1）；例如 [0.5, 0.5]
	// 表示前段续航弹体、后段助推器。为空表示整弹飞行、不做分离；目前只支持两段。
	Sections []float64 `json:"sections"`
	// TerminalTorpedo 反潜导弹助推段分离后入水变成的鱼雷弹药名（如 ASROC -> 324mm 反潜鱼雷）。
	// 为空表示分离后仍按导弹飞行；非空时分离后的前段会切换成该鱼雷的类型、口径与贴图。
	TerminalTorpedo string `json:"terminalTorpedo"`
	// Fuel 导弹剩余燃料（拍）；<=0 表示旧弹药/不限制燃料。
	// 直飞每拍消耗 1，转弯按转角额外消耗；耗尽后不再制导，只惯性飞行到寿命结束。
	Fuel float64 `json:"-"`
	// 制导目标战舰 uid（仅制导鱼雷）
	TargetShipUid string `json:"-"`
	// 制导目标飞机 uid（仅舰载防空导弹）
	TargetPlaneUid string `json:"-"`
	// 反鱼雷弹药锁定的鱼雷；只有 TargetObjType == TypeTorpedo 的炮弹会用到
	TargetTorpedo *Bullet `json:"-"`
	// AntiTorpedoChance 反鱼雷炮弹的单发引爆概率，发射时由发射舰火控写入；
	// 0 表示未标注（手写测试弹），结算时回落到管理端默认值
	AntiTorpedoChance float64 `json:"-"`
	// 最后一次已知的目标位置；目标消失后按它继续飞行
	GuidePos objPos.MapPos `json:"-"`
	// 离上次留下炮弹或鱼雷尾迹又飞过的距离，单位是地图格
	trailCarry float64
	// 导弹尾迹下一次画尾焰还是灰烟
	missileTrailFlame bool
	// traveled 已飞行距离（地图格）；只有分体导弹累计，用于判定助推段抛离
	traveled float64
	// JettisonDistance 助推段抛离距离（地图格），发射时由起飞加速段算出；0 表示不分离
	JettisonDistance float64 `json:"-"`
	// boosterSpawned 助推段是否已经生成到战场，保证只抛一次
	boosterSpawned bool
	// terminalTorpedoEntered 末端鱼雷是否已经入水，保证转换与水花只发生一次
	terminalTorpedoEntered bool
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

// DisplayName 按语言返回弹药显示名；缺省回退 zh-Hans，再回退型号名。
func DisplayName(name, lang string) string {
	bullet, ok := Map[name]
	if ok && bullet != nil {
		if display := bullet.DisplayNames[lang]; display != "" {
			return display
		}
		if display := bullet.DisplayNames["zh-Hans"]; display != "" {
			return display
		}
	}
	return ModelName(name)
}

// ModelName 返回弹药型号名（配置名最后一段），用于战报显示。
// 例如 US/MSL/1962/RIM-2D -> RIM-2D；空配置返回空串。
func ModelName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	model := path.Base(name)
	if model == "." || model == "/" {
		return ""
	}
	return model
}

func (b *Bullet) IsGuided() bool {
	return b.Guidance != nil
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
	if b.Guidance == nil {
		return
	}
	b.Rotation = turnTowards(b.Rotation, b.CurPos.Angle(target), maxTurn)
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
	return b.BlastRadius > 0 && b.TargetObjType == object.TypePlane
}

// PlungeForRange 由射程百分比换算弹道落角参数。
// 近距离弹道低伸，落角接近 0；远距离落角变陡，0.65R 附近接近垂直落下。
func PlungeForRange(rangePercent float64) float64 {
	progress := (rangePercent - PlungeRangeStart) / (PlungeRangeRef - PlungeRangeStart)
	progress = min(1, max(0, progress))
	// smoothstep：两端斜率为 0，落角与装甲带都不会在某个射程上突然变化
	return progress * progress * (3 - 2*progress)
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

// Forward 弹药前进。
// 所有弹药都沿直线飞行，能否命中由危险界与舰体几何决定；
// 越过瞄准点的吊射弹药由 PassedAim 判定落水。
func (b *Bullet) Forward() {
	// 导弹离架后先慢后快：逐拍加速到巡航速度，避免一发射就是最高速。
	if b.accel > 0 && b.Speed < b.MaxSpeed {
		b.Speed = min(b.MaxSpeed, b.Speed+b.accel)
	}
	nextPos := b.CurPos.Copy()
	nextPos.AddRx(math.Sin(b.Rotation*math.Pi/180) * b.Speed)
	nextPos.SubRy(math.Cos(b.Rotation*math.Pi/180) * b.Speed)
	b.CurPos = nextPos

	// 分体导弹按实际飞行距离判定助推段抛离，不受速度倍率影响
	if len(b.Sections) == 2 {
		b.traveled += b.Speed
	}

	// 修改生命 & 前进周期数
	b.Life--
	b.ForwardAge++
}

// BoostDistance 返回导弹从离架低速加速到巡航速度期间飞过的距离（地图格）。
// 没有加速段时返回 0；导弹一律配置加速段，分体导弹据此在到速的那一拍抛离。
func (b *Bullet) BoostDistance() float64 {
	if b.accel <= 0 || b.MaxSpeed <= b.Speed {
		return 0
	}
	ticks := (b.MaxSpeed - b.Speed) / b.accel
	return (b.Speed + b.MaxSpeed) / 2 * ticks
}

// BoosterJettisoned 尾部助推段是否已经抛离。
// 抛离距离在发射时写入，正好是起飞加速段结束、导弹刚到巡航速度的位置。
func (b *Bullet) BoosterJettisoned() bool {
	return len(b.Sections) == 2 && b.JettisonDistance > 0 &&
		b.traveled >= b.JettisonDistance
}

// MissileBodyRatio 返回当前应绘制的弹体占整张贴图的比例；未分段或尚未抛离时为 1。
func (b *Bullet) MissileBodyRatio() float64 {
	if !b.BoosterJettisoned() {
		return 1
	}
	return b.Sections[0]
}

// MissileBodyImg 返回当前应绘制的导弹贴图；尾部助推段抛离后裁掉弹尾，只保留前段。
func (b *Bullet) MissileBodyImg() *ebiten.Image {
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

// SplashdownTerminalTorpedo 把刚抛离助推段的反潜导弹前段转成普通鱼雷。
// 返回 true 表示本拍刚入水，管理端据此生成入水水花；同一发弹只会转换一次。
func (b *Bullet) SplashdownTerminalTorpedo() bool {
	if b.terminalTorpedoEntered || b.TerminalTorpedo == "" ||
		b.Type != TypeMissile || !b.AntiSubmarine || !b.BoosterJettisoned() {
		return false
	}
	tpl, ok := Map[b.TerminalTorpedo]
	if !ok || tpl == nil || tpl.Type != TypeTorpedo {
		return false
	}

	b.terminalTorpedoEntered = true
	b.Type = tpl.Type
	b.Diameter = tpl.Diameter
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

// TerminalTorpedoDrawScale 返回末端鱼雷本体的额外绘制倍率。
// 324mm 这类细雷的通用贴图只有 1px 宽，默认缩放下几乎不可见；
// 入水后至少按 terminalTorpedoMinBodyWidth 像素宽绘制。未入水返回 1。
func (b *Bullet) TerminalTorpedoDrawScale() float64 {
	if !b.terminalTorpedoEntered {
		return 1
	}
	width := GetImgOf(b).Bounds().Dx()
	if width <= 0 {
		return 1
	}
	return max(1, terminalTorpedoMinBodyWidth/float64(width))
}

const (
	// 炮弹和鱼雷大约每飞过半个地图格留一个尾迹点，一拍最多一个。
	trailSampleDistance = 0.5
	rocketTrailInterval = 3
	// terminalTorpedoMinBodyWidth 末端鱼雷本体的最小绘制宽度（像素）。
	// 324mm 通用鱼雷贴图只有 1px 宽，默认缩放下几乎看不见。
	terminalTorpedoMinBodyWidth = 2.0
	// terminalTorpedoWakeSize 末端鱼雷白色尾迹的最小宽度（像素）。
	// 尾迹宽度同时决定尾迹生命值，1px 宽的尾迹只有 8 拍生命、alpha 不足 4%，
	// 默认缩放下等于没有；至少按 4px 绘制才能看见一条浅浅的水下航迹。
	terminalTorpedoWakeSize = 4.0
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
	size := float64(GetImgWidth(b.Name, b.Type, b.Diameter))
	if b.Type == TypeTorpedo {
		diffusionRate, multipleSizeAsLife, lifeReductionRate = 0.5, 8.0, 3.0
		// 末端鱼雷入水后在水下航行，只能靠白色航迹标出位置：
		// 324mm 贴图太细，按贴图宽度算出的尾迹几乎不可见，单独加宽并延长。
		if b.terminalTorpedoEntered {
			size = max(size, terminalTorpedoWakeSize)
			multipleSizeAsLife = 12.0
		}
	}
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
	b.trailCarry += b.Speed
	if b.trailCarry < missileTrailSampleDistance {
		return nil
	}
	b.trailCarry -= missileTrailSampleDistance

	b.missileTrailFlame = !b.missileTrailFlame
	sinVal := math.Sin(b.Rotation * math.Pi / 180)
	cosVal := math.Cos(b.Rotation * math.Pi / 180)
	pos := b.CurPos.Copy()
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
	// 全局速度倍率放大弹速时，加速度按倍率平方换算，1x/2x 下的空间轨迹保持一致。
	if b.LaunchSpeedRatio > 0 && b.LaunchSpeedRatio < 1 && b.AccelerationTime > 0 {
		multiplier := 1.0
		if config.G != nil && config.G.SpeedMultiplier > 0 {
			multiplier = config.G.SpeedMultiplier
		}
		b.Speed = speed * b.LaunchSpeedRatio
		b.accel = speed * (1 - b.LaunchSpeedRatio) * multiplier /
			(b.AccelerationTime * float64(constants.MaxTPS))
	}
	b.Life = life

	b.Shooter = shooterUid
	b.ShooterObjType = shooterObjType
	b.BelongPlayer = shooterBelongPlayer

	b.CriticalType = CriticalTypeNone
	b.HitObjType = object.TypeNone
	return &b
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
		return bulletImg.GetTorpedo(diameter)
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
