package bullet

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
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
)

// Booster 被抛离的导弹助推段：保留离架速度，沿弹道方向轻微偏转、减速，然后落水。
// 只做表现，不参与命中与伤害结算；燃料已耗尽，因此不产生尾迹。
type Booster struct {
	// MissileName 所属导弹弹药名，用于按型号取整弹贴图
	MissileName string
	// Pos 当前位置（助推段中心）
	Pos objPos.MapPos
	// Rotation 当前朝向（度）
	Rotation float64
	// Speed 当前速度（格/拍）
	Speed float64
	// Life 剩余拍数；减到 0 表示落水
	Life int
	// FrontRatio 被抛离段在整弹贴图上的起点（弹头→弹尾比例）
	FrontRatio float64
	// BackRatio 被抛离段在整弹贴图上的终点（弹头→弹尾比例）；0 表示到弹尾
	BackRatio float64
	// BelongPlayer 归属玩家，迷雾下据此决定是否绘制
	BelongPlayer faction.Player
}

// TakeJettisonedBooster 返回本拍刚抛离的助推段；每次只抛当前剩余弹体的尾级。
// 由管理端在弹药前进后循环调用，三级导弹会依次生成三个助推段。
func (b *Bullet) TakeJettisonedBooster() *Booster {
	if len(b.Sections) < 2 || b.jettisonedStages >= len(b.Sections)-1 {
		return nil
	}
	index := b.jettisonedStages
	if index >= len(b.JettisonDistances) || b.traveled < b.JettisonDistances[index] {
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
	return &Booster{
		MissileName:  b.Name,
		Pos:          pos,
		Rotation:     math.Mod(b.Rotation+veer*angle+360, 360),
		Speed:        b.Speed,
		Life:         boosterFallTicks,
		FrontRatio:   cropStart,
		BackRatio:    cropEnd,
		BelongPlayer: b.BelongPlayer,
	}
}

// Update 推进助推段：沿抛出方向前进并减速；Life 减到 0 即落水。
func (b *Booster) Update() {
	rad := b.Rotation * math.Pi / 180
	b.Pos.AddRx(math.Sin(rad) * b.Speed)
	b.Pos.SubRy(math.Cos(rad) * b.Speed)
	b.Speed *= boosterDrag
	b.Life--
}

// Img 返回助推段贴图：按 FrontRatio / BackRatio 裁出被抛离的那一段。
func (b *Booster) Img() *ebiten.Image {
	img := bulletImg.GetMissile(b.MissileName)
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
