package bullet

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

const (
	// boosterMinVeerDeg / boosterMaxVeerDeg 抛离瞬间相对弹道的偏转角范围（度）：
	// 只给一个很小的夹角，助推器基本沿导弹方向落海，不会画出一条夸张的大弧线。
	boosterMinVeerDeg = 2.0
	boosterMaxVeerDeg = 8.0
	// boosterVeerStepDeg 夹角的散列精度：2.0~8.0 按 0.1° 分档，避免调用随机源。
	boosterVeerStepDeg = 0.1
	// boosterVeerSteps 夹角档位数（2.0~8.0 含两端共 61 档）
	boosterVeerSteps = 61
	// boosterDrag 每拍速度衰减：分离发生在燃料耗尽之后，助推器没有动力，很快掉速。
	boosterDrag = 0.90
	// boosterFallTicks 抛离后到落水的拍数（约 0.33 秒），加快坠海节奏。
	boosterFallTicks = 20
	// terminalStageFallTicks / terminalStageDrag 抛离的巡航级按脱离瞬间的航向和速度
	// 直直坠海，不再减速：约 0.5 秒后落水，避免减速到近乎 0 后原地停顿的观感。
	terminalStageFallTicks = 30
	terminalStageDrag      = 1.0
)

// Booster 被抛离的导弹级（助推段或巡航级）：保留分离时的速度，沿弹道方向
// 偏转或直坠，然后落水。只做表现，不参与命中与伤害结算，也不再产生尾迹。
type Booster struct {
	// MissileName 所属导弹弹药名，用于按型号取整弹贴图
	MissileName string
	// SpriteName 非空时直接用该完整贴图画分离件，不再从所属导弹整弹贴图裁切
	SpriteName string
	// Pos 当前位置（助推段中心）
	Pos objPos.MapPos
	// Rotation 当前朝向（度）
	Rotation float64
	// Speed 当前速度（格/拍）
	Speed float64
	// Life 剩余拍数；减到 0 表示落水
	Life int
	// Drag 每拍速度衰减系数；0 表示沿用默认助推段衰减 boosterDrag，1 表示不减速
	Drag float64
	// FrontRatio 被抛离段在整弹贴图上的起点（弹头→弹尾比例）
	FrontRatio float64
	// BackRatio 被抛离段在整弹贴图上的终点（弹头→弹尾比例）；0 表示到弹尾
	BackRatio float64
	// BelongPlayer 归属玩家，迷雾下据此决定是否绘制
	BelongPlayer faction.Player
	// 慢档绘制插值快照：上一次模拟拍结束时的位姿；只供绘制读取，不参与逻辑与序列化。
	renderPrevPos      objPos.MapPos
	renderPrevRotation float64
	renderPrevValid    bool
}

// TakeJettisonedBooster 返回本拍刚抛离的助推段；每次只抛当前剩余弹体的尾级。
// 由管理端在弹药前进后循环调用，三级导弹会依次生成三个助推段。
func (b *Bullet) TakeJettisonedBooster() *Booster {
	if len(b.Sections) < 2 || b.jettisonedStages >= len(b.Sections)-1 {
		return nil
	}
	index := b.jettisonedStages
	if b.BoosterBurnTime > 0 {
		if index != 0 || !b.boosterBurnElapsed() {
			return nil
		}
	} else if index >= len(b.JettisonDistances) || b.traveled < b.JettisonDistances[index] {
		return nil
	}
	// 当前要抛掉的是剩余弹体的最后一段；cropStart/cropEnd 是它在整弹贴图上的位置。
	tail := len(b.Sections) - 1 - index
	cropStart, cropEnd := 0.0, 0.0
	for i := 0; i < tail; i++ {
		cropStart += b.Sections[i]
	}
	cropEnd = cropStart + b.Sections[tail]
	b.jettisonedStages++
	return b.jettisonedBooster(cropStart, cropEnd, index)
}

// TakeTerminalJettisonedStage 在进入末段后返回刚抛离的整个巡航级，供绘制独立落体。
// 巡航级贴图仍从整弹原图裁出（含已抛掉了尾部助推器的剩余部分），主弹体则切到终段贴图。
func (b *Bullet) TakeTerminalJettisonedStage() *Booster {
	if !b.terminalEntered || b.TerminalSprint == nil || b.terminalStageJettisoned || len(b.Sections) < 2 {
		return nil
	}
	b.terminalStageJettisoned = true
	cropStart, cropEnd := 0.0, 0.0
	for i := 0; i < len(b.Sections)-1; i++ {
		cropEnd += b.Sections[i]
	}
	stage := b.jettisonedBooster(cropStart, cropEnd, len(b.Sections))
	stage.SpriteName = b.TerminalSprint.JettisonSprite
	// 巡航级脱离后不拐弯、不减速，保持分离瞬间的航向直直坠海。
	stage.Rotation = b.Rotation
	stage.Life = terminalStageFallTicks
	stage.Drag = terminalStageDrag
	return stage
}

// jettisonedBooster 按整弹贴图上的区间构造一个不再制导、不再造成伤害的分离件。
func (b *Bullet) jettisonedBooster(cropStart, cropEnd float64, index int) *Booster {
	// 抛离段中心相对整弹中心向后偏移，避免助推段凭空向前跳。
	// 贴图已按 1/4 缩放，除以 MapBlockSize 才是地图格。
	spriteH := float64(GetImgOf(b).Bounds().Dy()) / constants.MapBlockSize
	offset := (cropStart+cropEnd)/2*spriteH - spriteH/2
	rad := b.Rotation * math.Pi / 180
	pos := b.CurPos.Copy()
	pos.SubRx(math.Sin(rad) * offset)
	pos.AddRy(math.Cos(rad) * offset)

	// 左/右与夹角共用一次位置散列：不消耗战斗随机数，同一发弹的结果可复现。
	// 加上级数，避免同一拍抛出的两个助推段完全重叠。
	hash := int(math.Abs(b.CurPos.RX*11 + b.CurPos.RY*7 + float64(b.ForwardAge)*3 + float64(index)*13))
	veer := 1.0
	if hash%2 == 0 {
		veer = -1
	}
	angle := boosterMinVeerDeg + float64((hash/2)%boosterVeerSteps)*boosterVeerStepDeg
	booster := &Booster{
		MissileName:  b.Name,
		Pos:          pos,
		Rotation:     math.Mod(b.Rotation+veer*angle+360, 360),
		Speed:        b.Speed,
		Life:         boosterFallTicks,
		FrontRatio:   cropStart,
		BackRatio:    cropEnd,
		BelongPlayer: b.BelongPlayer,
	}
	booster.CaptureRenderPrev()
	return booster
}

// CaptureRenderPrev 记录当前位姿，供慢档绘制插值；模拟推进前调用。
func (b *Booster) CaptureRenderPrev() {
	b.renderPrevPos = b.Pos
	b.renderPrevRotation = b.Rotation
	b.renderPrevValid = true
}

// RenderTransform 返回绘制用位姿：alpha=0 为上一拍，alpha=1 为当前拍。
func (b *Booster) RenderTransform(alpha float64) (objPos.MapPos, float64) {
	if !b.renderPrevValid {
		return b.Pos, b.Rotation
	}
	if alpha <= 0 {
		return b.renderPrevPos, b.renderPrevRotation
	}
	if alpha >= 1 {
		return b.Pos, b.Rotation
	}
	return b.renderPrevPos.Interpolate(b.Pos, alpha),
		geometry.InterpolateAngle(b.renderPrevRotation, b.Rotation, alpha)
}

// Update 推进助推段：沿抛出方向前进并按 Drag 减速（Drag=1 匀速）；Life 减到 0 即落水。
func (b *Booster) Update() {
	rad := b.Rotation * math.Pi / 180
	b.Pos.AddRx(math.Sin(rad) * b.Speed)
	b.Pos.SubRy(math.Cos(rad) * b.Speed)
	drag := b.Drag
	if drag <= 0 || drag > 1 {
		drag = boosterDrag
	}
	b.Speed *= drag
	b.Life--
}

// Img 返回助推段贴图：按 FrontRatio / BackRatio 裁出被抛离的那一段。
func (b *Booster) Img() *ebiten.Image {
	imgName := b.MissileName
	if b.SpriteName != "" {
		imgName = b.SpriteName
	}
	img := bulletImg.GetMissile(imgName)
	if b.SpriteName != "" {
		return img
	}
	bounds := img.Bounds()
	start := bounds.Min.Y + int(math.Round(float64(bounds.Dy())*b.FrontRatio))
	endRatio := b.BackRatio
	if endRatio <= 0 || endRatio > 1 {
		endRatio = 1
	}
	end := bounds.Min.Y + int(math.Round(float64(bounds.Dy())*endRatio))
	start = max(bounds.Min.Y, min(start, bounds.Max.Y))
	end = max(start, min(end, bounds.Max.Y))
	sub, ok := img.SubImage(image.Rect(bounds.Min.X, start, bounds.Max.X, end)).(*ebiten.Image)
	if !ok {
		return img
	}
	return sub
}
