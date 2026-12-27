package drawer

import (
	"github.com/hajimehoshi/ebiten/v2"

	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/state"
)

// degToRad 将角度转换为弧度，供 Ebiten GeoM.Rotate 使用。
const degToRad = 0.017453292519943295

// drawImageAtScale 在指定屏幕左上角绘制缩放图片。
// 这里直接在 GeoM 中缩放并平移，供 HP、武器图标等非中心锚点元素复用
func drawImageAtScale(screen *ebiten.Image, img *ebiten.Image, x, y, scale float64) {
	if img == nil {
		return
	}
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(x, y)
	screen.DrawImage(img, opts)
}

// drawImageCentered 以指定屏幕坐标为中心绘制缩放和旋转后的图片。
// 实现上先把图片原点移到中心，再旋转、缩放并移动到目标屏幕位置
func drawImageCentered(
	screen *ebiten.Image, img *ebiten.Image, centerX, centerY, rotation, scale float64,
) {
	drawImageCenteredSquashed(screen, img, centerX, centerY, rotation, scale, 1)
}

// drawImageCenteredSquashed 同 drawImageCentered，但沿贴图局部 X 轴额外压缩 wingSquash 倍。
// 压缩放在旋转之前，所以压缩方向跟随贴图自身（飞机贴图机头朝上时 X 轴即翼展方向），
// 而不是屏幕横向；用于俯视视角下表现飞机转弯时的滚转投影。
func drawImageCenteredSquashed(
	screen *ebiten.Image, img *ebiten.Image, centerX, centerY, rotation, scale, wingSquash float64,
) {
	if img == nil {
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Translate(-float64(w)/2, -float64(h)/2)
	opts.GeoM.Scale(wingSquash, 1)
	opts.GeoM.Rotate(rotation * degToRad)
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(centerX, centerY)
	screen.DrawImage(img, opts)
}

// drawImageCenteredColored 以指定屏幕坐标为中心绘制，并用 ColorScale 上色。
func drawImageCenteredColored(
	screen *ebiten.Image, img *ebiten.Image, centerX, centerY, rotation, scale float64,
	red, green, blue, alpha float32,
) {
	if img == nil {
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Translate(-float64(w)/2, -float64(h)/2)
	opts.GeoM.Rotate(rotation * degToRad)
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(centerX, centerY)
	opts.ColorScale.Scale(red, green, blue, alpha)
	screen.DrawImage(img, opts)
}

// drawImageCenteredScaledColored 以指定屏幕坐标为中心，按横向/纵向不同倍率缩放并旋转绘制。
// 用于把圆形模板压成沿舰体方向拉长的椭圆水波。
func drawImageCenteredScaledColored(
	screen *ebiten.Image, img *ebiten.Image, centerX, centerY, rotation, scaleX, scaleY float64,
	red, green, blue, alpha float32,
) {
	if img == nil {
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Translate(-float64(w)/2, -float64(h)/2)
	opts.GeoM.Scale(scaleX, scaleY)
	opts.GeoM.Rotate(rotation * degToRad)
	opts.GeoM.Translate(centerX, centerY)
	opts.ColorScale.Scale(red, green, blue, alpha)
	screen.DrawImage(img, opts)
}

// drawImageCenteredAtMapPos 以地图坐标为中心绘制图片。
// 它先通过任务视图换算得到屏幕坐标，再复用中心绘制逻辑
func drawImageCenteredAtMapPos(
	screen *ebiten.Image, ms *state.MissionState, img *ebiten.Image, pos objPos.MapPos, rotation, scale float64,
) {
	x, y := ms.CameraPosToScreen(pos)
	drawImageCentered(screen, img, x, y, rotation, scale)
}
