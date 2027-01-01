package bullet

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// SubmarineDecoy 潜艇从艇尾释放的自航式声诱饵。
// 它只作为移动假目标和视觉对象：被诱走的鱼雷持续追踪它的当前位置，
// 不参与伤害与碰撞结算。Life 归零后停止移动并从 Arena.Decoys 移除，
// 鱼雷继续飞向最后一次记录的位置。
type SubmarineDecoy struct {
	// Pos 当前位置
	Pos objPos.MapPos
	// Rotation 航向（度）；释放时指向艇尾
	Rotation float64
	// Speed 每拍前进距离（地图格）
	Speed float64
	// Life 剩余航行拍数
	Life int
	// BelongPlayer 所属玩家，迷雾下据此决定是否绘制
	BelongPlayer faction.Player
	// 慢档绘制插值快照：只供绘制读取，不参与逻辑
	renderPrevPos      objPos.MapPos
	renderPrevRotation float64
	renderPrevValid    bool
}

// Update 沿释放方向前进一拍并消耗航行时间。
func (d *SubmarineDecoy) Update() {
	if d == nil || d.Life <= 0 {
		return
	}
	rad := d.Rotation * math.Pi / 180
	d.Pos.AddRx(math.Sin(rad) * d.Speed)
	d.Pos.SubRy(math.Cos(rad) * d.Speed)
	d.Life--
}

// Img 返回诱饵贴图：复用 324mm 轻型鱼雷的小尺寸轮廓，绘制时再叠加醒目黄色。
func (d *SubmarineDecoy) Img() *ebiten.Image {
	return bulletImg.GetTorpedo("", 324)
}

// CaptureRenderPrev 记录当前位姿，供慢档绘制插值。
func (d *SubmarineDecoy) CaptureRenderPrev() {
	d.renderPrevPos = d.Pos
	d.renderPrevRotation = d.Rotation
	d.renderPrevValid = true
}

// RenderTransform 返回绘制用位姿；alpha 为两拍之间的插值比例。
func (d *SubmarineDecoy) RenderTransform(alpha float64) (objPos.MapPos, float64) {
	if !d.renderPrevValid {
		return d.Pos, d.Rotation
	}
	if alpha <= 0 {
		return d.renderPrevPos, d.renderPrevRotation
	}
	if alpha >= 1 {
		return d.Pos, d.Rotation
	}
	return d.renderPrevPos.Interpolate(d.Pos, alpha),
		geometry.InterpolateAngle(d.renderPrevRotation, d.Rotation, alpha)
}
