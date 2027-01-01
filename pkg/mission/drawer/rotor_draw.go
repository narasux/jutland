package drawer

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	planeImg "github.com/narasux/jutland/pkg/resources/images/plane"
)

const rotorBladeTextureHeight = 256.0

var rotorTextureCache struct {
	once  sync.Once
	disc  *ebiten.Image
	blade *ebiten.Image
	hub   *ebiten.Image
}

// ensureRotorTextures 只生成一次旋翼的透明扫掠盘、桨叶剪影和桨毂盖。
// 运行时每架机只复用这些纹理做变换，不在绘制循环里重建图片或画矢量路径。
func ensureRotorTextures() {
	rotorTextureCache.once.Do(func() {
		disc := ebiten.NewImage(128, 128)
		// 直接写预乘 RGBA：旋翼盘必须非常淡，压在机体上只能像一层高速旋转的灰雾。
		// 用不透明矢量圆反复叠色会把盘面推成实心白圆，直接盖住机身。
		const discSize = 128
		discPixels := make([]byte, discSize*discSize*4)
		for y := range discSize {
			for x := range discSize {
				dx := (float64(x) + 0.5 - discSize/2.0) / (discSize / 2.0)
				dy := (float64(y) + 0.5 - discSize/2.0) / (discSize / 2.0)
				r := math.Hypot(dx, dy)
				if r >= 1 {
					continue
				}
				edge := max(0, min(1, (1-r)/0.24))
				feather := edge * edge * (3 - 2*edge)
				alpha := 56 * feather * (1 - 0.30*r*r)
				a := uint8(alpha)
				base := uint8(185 * alpha / 255)
				offset := (y*discSize + x) * 4
				discPixels[offset] = base
				discPixels[offset+1] = base
				discPixels[offset+2] = base
				discPixels[offset+3] = a
			}
		}
		disc.WritePixels(discPixels)
		rotorTextureCache.disc = disc

		blade := ebiten.NewImage(32, 256)
		bodyPath := &vector.Path{}
		bodyPath.MoveTo(8, 256)
		bodyPath.LineTo(25, 256)
		bodyPath.LineTo(22, 70)
		bodyPath.LineTo(19, 28)
		bodyPath.LineTo(16, 18)
		bodyPath.LineTo(13, 28)
		bodyPath.LineTo(10, 70)
		bodyPath.Close()
		// 深灰桨叶和红色桨尖沿用用户提供素材的主识别色。
		fillPathWithColor(blade, bodyPath, color.RGBA{R: 68, G: 70, B: 74, A: 255})
		strokeOpts := &vector.StrokeOptions{Width: 1.4, LineJoin: vector.LineJoinRound}
		strokeDrawOpts := &vector.DrawPathOptions{AntiAlias: true}
		strokeDrawOpts.ColorScale.ScaleWithColor(color.RGBA{R: 32, G: 34, B: 38, A: 255})
		vector.StrokePath(blade, bodyPath, strokeOpts, strokeDrawOpts)
		tip := &vector.Path{}
		tip.MoveTo(12, 58)
		tip.LineTo(14, 20)
		tip.LineTo(18, 20)
		tip.LineTo(21, 58)
		tip.Close()
		fillPathWithColor(blade, tip, color.RGBA{R: 218, G: 34, B: 30, A: 255})
		rotorTextureCache.blade = blade

		hub := ebiten.NewImage(48, 48)
		vector.FillCircle(hub, 24, 24, 13, color.RGBA{R: 52, G: 54, B: 58, A: 240}, true)
		vector.FillCircle(hub, 24, 24, 8, color.RGBA{R: 94, G: 98, B: 104, A: 255}, true)
		vector.FillCircle(hub, 24, 24, 4, color.RGBA{R: 36, G: 38, B: 42, A: 255}, true)
		rotorTextureCache.hub = hub
	})
}

func fillPathWithColor(dst *ebiten.Image, path *vector.Path, clr color.Color) {
	opts := &vector.DrawPathOptions{AntiAlias: true}
	opts.ColorScale.ScaleWithColor(clr)
	vector.FillPath(dst, path, &vector.FillOptions{}, opts)
}

// drawHelicopterPlane 绘制无机翼桨叶的机体并叠加动态主旋翼。
// 没有拆件资源时返回 false，调用方继续使用普通整机贴图绘制。
func drawHelicopterPlane(screen *ebiten.Image, zoom int, p *objUnit.Plane, centerX, centerY float64) bool {
	if p == nil || !p.IsHelicopter() {
		return false
	}
	resourceZoom, baseScale := planeResourceTuning(zoom)
	body, ok := planeImg.GetBody(p.Name, resourceZoom)
	if !ok || body == nil {
		return false
	}
	scale := baseScale * p.VisualScaleMultiplier()
	drawImageCentered(screen, body, centerX, centerY, p.CurRotation, scale)
	drawHelicopterMainRotor(screen, p, resourceZoom, body.Bounds(), centerX, centerY, scale)
	return true
}

func drawHelicopterMainRotor(
	screen *ebiten.Image,
	p *objUnit.Plane,
	resourceZoom int,
	bodyBounds image.Rectangle,
	centerX, centerY, scale float64,
) {
	spec := p.Helicopter.MainRotor
	bodyWidth, bodyHeight := float64(bodyBounds.Dx()), float64(bodyBounds.Dy())
	if spec.RadiusPercent <= 0 || bodyWidth <= 0 || bodyHeight <= 0 {
		return
	}
	rpm := p.RotorRPM()
	if rpm <= 0.001 {
		return
	}
	radius := spec.RadiusPercent * bodyHeight * scale
	if radius < 1.5 {
		return
	}
	ensureRotorTextures()

	// 将归一化桨毂位置从机体图片局部坐标转换到屏幕坐标；缩放必须在旋转前应用。
	localX := (spec.XPercent - 0.5) * bodyWidth * scale
	localY := (spec.YPercent - 0.5) * bodyHeight * scale
	rotationRad := p.CurRotation * degToRad
	sinR, cosR := math.Sin(rotationRad), math.Cos(rotationRad)
	hubX := centerX + localX*cosR - localY*sinR
	hubY := centerY + localX*sinR + localY*cosR

	blur := smoothstep01((rpm - 0.28) / 0.48)
	if blur > 0 {
		discScale := radius * 2 / float64(rotorTextureCache.disc.Bounds().Dx())
		drawImageCenteredColored(
			screen, rotorTextureCache.disc, hubX, hubY, 0, discScale,
			1, 1, 1, float32(blur*0.9),
		)
	}

	blades := max(2, spec.Blades)
	phase := p.RotorPhase()
	if rotor := planeImg.GetRotor(p.Name, resourceZoom); rotor != nil {
		// 机体与主旋翼拆件来自同一画布：枢轴随舰体旋转，残影再叠加半个桨叶间隔。
		if blur > 0 {
			drawRotorTextureLayer(
				screen, rotor, hubX, hubY, localX, localY,
				p.CurRotation, phase, scale, float32(blur*0.28),
			)
			drawRotorTextureLayer(
				screen, rotor, hubX, hubY, localX, localY,
				p.CurRotation, phase-0.5/float64(blades), scale, float32(blur*0.11),
			)
		}
		crisp := (1 - blur) * min(1, rpm*4)
		if crisp > 0.01 {
			drawRotorTextureLayer(
				screen, rotor, hubX, hubY, localX, localY,
				p.CurRotation, phase, scale, float32(crisp*0.88),
			)
		}
		hubSize := max(radius*0.32, 3.0)
		hubScale := hubSize / float64(rotorTextureCache.hub.Bounds().Dx())
		drawImageCentered(screen, rotorTextureCache.hub, hubX, hubY, 0, hubScale)
		return
	}
	ghosts := 2
	if radius < 8 {
		ghosts = 1
	}
	for ghost := 0; ghost < ghosts; ghost++ {
		// 只保留主相位和“错开半个桨叶间隔”的第二组桨叶：4 叶时是 0°/45°，
		// 5 叶时是 0°/36°。第二组更淡，让盘面读成旋转的模糊层，而不是
		// 把 4 片桨叶密铺成一圈细辐条；真实相位仍连续前进，避免逐帧频闪。
		trailOffset := float64(ghost) * 0.5 / float64(blades)
		alpha := float32(blur * 0.11)
		if ghost == 0 {
			alpha = float32(blur * 0.28)
		}
		drawRotorBladeRing(screen, hubX, hubY, radius, p.CurRotation, phase-trailOffset, blades, alpha)
	}
	crisp := (1 - blur) * min(1, rpm*4)
	if crisp > 0.01 {
		drawRotorBladeRing(screen, hubX, hubY, radius, p.CurRotation, phase, blades, float32(crisp*0.88))
	}
	hubSize := max(radius*0.32, 3.0)
	hubScale := hubSize / float64(rotorTextureCache.hub.Bounds().Dx())
	drawImageCentered(screen, rotorTextureCache.hub, hubX, hubY, 0, hubScale)
}

// drawRotorTextureLayer 以桨毂为枢轴绘制主旋翼拆件层；贴图与机体共用画布坐标。
func drawRotorTextureLayer(
	screen *ebiten.Image,
	rotor *ebiten.Image,
	hubX, hubY, localHubX, localHubY, bodyRotation, phase, scale float64,
	alpha float32,
) {
	if rotor == nil || alpha <= 0.001 {
		return
	}
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Translate(-float64(rotor.Bounds().Dx())/2, -float64(rotor.Bounds().Dy())/2)
	opts.GeoM.Translate(-localHubX, -localHubY)
	opts.GeoM.Rotate((bodyRotation + phase*360) * degToRad)
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(hubX, hubY)
	opts.ColorScale.ScaleAlpha(alpha)
	screen.DrawImage(rotor, opts)
}

func drawRotorBladeRing(
	screen *ebiten.Image,
	hubX, hubY, radius, bodyRotation, phase float64,
	blades int,
	alpha float32,
) {
	if alpha <= 0.001 {
		return
	}
	bladeScale := radius / (rotorBladeTextureHeight - 8)
	for i := 0; i < blades; i++ {
		angle := (bodyRotation + (phase+float64(i)/float64(blades))*360) * degToRad
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Translate(-16, -rotorBladeTextureHeight)
		opts.GeoM.Scale(bladeScale, bladeScale)
		opts.GeoM.Rotate(angle)
		opts.GeoM.Translate(hubX, hubY)
		opts.ColorScale.ScaleAlpha(alpha)
		screen.DrawImage(rotorTextureCache.blade, opts)
	}
}

func smoothstep01(value float64) float64 {
	value = max(0, min(1, value))
	return value * value * (3 - 2*value)
}
