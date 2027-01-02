package drawer

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objTrail "github.com/narasux/jutland/pkg/mission/object/trail"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/font"
	diveImg "github.com/narasux/jutland/pkg/resources/images/dive"
	planeImg "github.com/narasux/jutland/pkg/resources/images/plane"
	shipImg "github.com/narasux/jutland/pkg/resources/images/ship"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	weaponImg "github.com/narasux/jutland/pkg/resources/images/weapon"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

// weaponIconBaseSize 武器图标在 1x（zoom=4）下的显示边长，
// 与 resources/images/weapons 的 16px 资源档一致，用于计算整行图标宽度
const weaponIconBaseSize = 16.0

const (
	// submarineSubmergedAlpha 完全下潜后的舰体透明度
	submarineSubmergedAlpha = 0.55
	// submarineSubmergedScale 完全下潜后的舰体缩放，配合淡出表现下沉
	submarineSubmergedScale = 0.86
)

// closestResourceZoom 选择最接近目标显示倍率的资源档位。
// 这样可以优先复用已有缓存图片，再用少量 GeoM 缩放补齐剩余比例
func closestResourceZoom(target float64, candidates []int) int {
	best := candidates[0]
	bestDiff := math.Abs(target - float64(best))
	for _, candidate := range candidates[1:] {
		diff := math.Abs(target - float64(candidate))
		if diff < bestDiff {
			best = candidate
			bestDiff = diff
		}
	}
	return best
}

// shipResource 返回战舰图片和残余绘制缩放比例。
// 普通战舰按最接近档位取图，特殊默认素材只取原图并完全依赖场景缩放
func shipResource(name string, sceneZoom int) (*ebiten.Image, float64) {
	target := float64(state.NormalizeZoom(sceneZoom)) / float64(state.DefaultZoom())
	if name == "duck" || name == "waterdrop" || name == "molamola" {
		return shipImg.GetTop(name, 1), target
	}
	resourceZoom := closestResourceZoom(target, []int{1, 2, 4})
	return shipImg.GetTop(name, resourceZoom), target / float64(resourceZoom)
}

// planeResource 返回飞机图片和残余绘制缩放比例；swept 指定使用可变后掠翼的高速构型。
// 飞机保留旧实现中比战舰大一档的视觉效果，再匹配最接近的飞机资源档位
func planeResource(name string, sceneZoom int, swept bool) (*ebiten.Image, float64) {
	// 飞机沿用原来的视觉意图：默认比战舰大一档。
	resourceZoom, scale := planeResourceTuning(sceneZoom)
	img := planeImg.Get(name, resourceZoom)
	if swept {
		if sweptImg := planeImg.GetSwept(name, resourceZoom); sweptImg != nil {
			img = sweptImg
		}
	}
	return img, scale
}

// planeResourceTuning 返回飞机当前应取的缩放资源档和剩余绘制倍率。
// 反潜直升机的机体层也走同一组档位，保证旋翼叠加时坐标一致。
func planeResourceTuning(sceneZoom int) (int, float64) {
	target := float64(state.NormalizeZoom(sceneZoom)) / float64(state.DefaultZoom()) * 2
	resourceZoom := closestResourceZoom(target, []int{1, 2, 4, 8, 10})
	return resourceZoom, target / float64(resourceZoom)
}

// planeBankMaxWingSquash / planeBankSquashExponent 决定滚转程度到翼展压缩的映射：
// 满坡度时缩放系数 1-0.42=0.58，约等于滚转 55° 的 cos 投影；指数大于 1 让小幅修正航向
// 保持轻微、接近满坡度时才明显收窄。继续往 65° 以上压，顶视正交投影下翼面会被挤成
// 细条而失去机翼细节，观感更像贴图被压扁，所以战斗机视觉上限也停在 55° 左右。
// 滚转程度本身由实际角速度决定（见 unit.Plane.UpdateVisualBank），慢速轰炸机达不到满坡度。
const (
	planeBankMaxWingSquash  = 0.42
	planeBankSquashExponent = 1.4
)

// weaponResource 返回武器状态图标和残余绘制缩放比例。
// 它把场景 zoom 转成资源档位，避免把新的场景缩放值直接传给旧资源接口
func weaponResource(
	weapon weaponImg.WeaponType, status weaponImg.WeaponStatus, sceneZoom int,
) (*ebiten.Image, float64) {
	target := float64(state.NormalizeZoom(sceneZoom)) / float64(state.DefaultZoom())
	resourceZoom := closestResourceZoom(target, []int{1, 2, 4})
	return weaponImg.Get(weapon, status, resourceZoom), target / float64(resourceZoom)
}

// rocketKindPresent 判断舰上是否有反潜火箭（antiSub=true）或普通火箭（antiSub=false）。
func rocketKindPresent(rockets []*objUnit.RocketLauncher, antiSub bool) bool {
	for _, rocket := range rockets {
		if rocket.AntiSubmarine == antiSub {
			return true
		}
	}
	return false
}

// rocketKindReloaded 判断该类火箭是否至少有一座已装填。
func rocketKindReloaded(rockets []*objUnit.RocketLauncher, antiSub bool) bool {
	for _, rocket := range rockets {
		if rocket.AntiSubmarine == antiSub && rocket.Reloaded() {
			return true
		}
	}
	return false
}

// diveResource 返回潜航状态图标、水下青色图标、过渡金色图标和残余绘制缩放比例。
func diveResource(
	diveState diveImg.State, sceneZoom int,
) (icon, underwater, transition *ebiten.Image, scale float64) {
	target := float64(state.NormalizeZoom(sceneZoom)) / float64(state.DefaultZoom())
	resourceZoom := closestResourceZoom(target, []int{1, 2, 4})
	return diveImg.Get(diveState, resourceZoom),
		diveImg.GetUnderwater(diveState, resourceZoom),
		diveImg.GetTransition(diveState, resourceZoom),
		target / float64(resourceZoom)
}

// rotatedRectangleCorners 返回以屏幕坐标为中心、长度沿 Y 轴的旋转矩形四角。
func rotatedRectangleCorners(centerX, centerY, length, width, rotation float64) [4][2]float64 {
	halfLength, halfWidth := length/2, width/2
	corners := [4][2]float64{
		{-halfWidth, -halfLength},
		{halfWidth, -halfLength},
		{halfWidth, halfLength},
		{-halfWidth, halfLength},
	}

	sinA, cosA := math.Sincos(rotation * degToRad)
	for idx, corner := range corners {
		x, y := corner[0], corner[1]
		corners[idx] = [2]float64{
			centerX + x*cosA - y*sinA,
			centerY + x*sinA + y*cosA,
		}
	}
	return corners
}

// drawUnitHitBox 按伤害判定使用的各船体中心、长宽和朝向绘制单位受打击范围。
// 多体舰逐船体绘制，调试框与实际命中判定保持一致。
func drawUnitHitBox(screen *ebiten.Image, ms *state.MissionState, battleUnit objUnit.BattleUnit) {
	clr := color.RGBA{R: 255, A: 80}
	if battleUnit.Player() == ms.Player.CurPlayer {
		clr = color.RGBA{G: 255, A: 80}
	}
	if ship, ok := battleUnit.(*objUnit.BattleShip); ok {
		blockSize := ms.MapBlockDisplaySize()
		for _, hull := range ship.ResolvedHitHulls() {
			cx, cy, length, width, rotation := ship.HitHullRect(hull)
			centerX, centerY := ms.CameraPosToScreen(objPos.NewR(cx, cy))
			drawRotatedHitBox(
				screen, centerX, centerY,
				length*blockSize, width*blockSize, rotation, clr,
			)
		}
		return
	}
	movementState := battleUnit.MovementState()
	geometricSize := battleUnit.GeometricSize()
	centerX, centerY := ms.CameraPosToScreen(movementState.CurPos)
	blockSize := ms.MapBlockDisplaySize()
	drawRotatedHitBox(
		screen,
		centerX,
		centerY,
		geometricSize.Length/constants.MapBlockSize*blockSize,
		geometricSize.Width/constants.MapBlockSize*blockSize,
		movementState.CurRotation,
		clr,
	)
}

// drawRotatedHitBox 绘制一个以屏幕坐标为中心、长度沿 Y 轴的旋转矩形。
func drawRotatedHitBox(
	screen *ebiten.Image, centerX, centerY, length, width, rotation float64, clr color.RGBA,
) {
	corners := rotatedRectangleCorners(centerX, centerY, length, width, rotation)
	for idx, corner := range corners {
		nextCorner := corners[(idx+1)%len(corners)]
		vector.StrokeLine(
			screen,
			float32(corner[0]), float32(corner[1]),
			float32(nextCorner[0]), float32(nextCorner[1]),
			1, clr, false,
		)
	}
}

// drawSubmarineRevealBox 调试秘籍：用红色舰体框标注敌方潜艇，只做表现。
func drawSubmarineRevealBox(screen *ebiten.Image, ms *state.MissionState, ship *objUnit.BattleShip) {
	x, y := ms.CameraPosToScreen(ship.CurPos)
	blockSize := ms.MapBlockDisplaySize()
	corners := rotatedRectangleCorners(
		x, y,
		ship.Length/constants.MapBlockSize*blockSize,
		ship.Width/constants.MapBlockSize*blockSize,
		ship.CurRotation,
	)
	clr := color.RGBA{R: 255, G: 64, B: 64, A: 230}
	for idx, corner := range corners {
		next := corners[(idx+1)%len(corners)]
		vector.StrokeLine(
			screen,
			float32(corner[0]), float32(corner[1]),
			float32(next[0]), float32(next[1]),
			2, clr, false,
		)
	}
}

// submarineDepthVisual 按潜航进度返回舰体透明度与缩放：0=水面，1=完全水下。
func submarineDepthVisual(ship *objUnit.BattleShip) (alpha, scale float64) {
	progress := ship.DiveProgress()
	return 1 - (1-submarineSubmergedAlpha)*progress, 1 - (1-submarineSubmergedScale)*progress
}

// diveBadgeLayout 潜航状态图标、过渡进度与尺寸；
// 绘制和武器图标行居中共用同一份结果，避免两处算法漂移。
type diveBadgeLayout struct {
	visible  bool
	state    diveImg.State
	width    float64
	scale    float64
	progress float64
}

// diveStateIcon 把潜艇深度状态映射到对应图标。
func diveStateIcon(diveState objUnit.DiveState) diveImg.State {
	switch diveState {
	case objUnit.DiveStateDiving:
		return diveImg.Diving
	case objUnit.DiveStateSubmerged:
		return diveImg.Submerged
	case objUnit.DiveStateSurfacing:
		return diveImg.Surfacing
	default:
		return diveImg.Surface
	}
}

// newDiveBadgeLayout 为潜艇生成潜航状态图标；非潜艇不显示。
// 水面状态也保留图标，供选中/常显状态行使用。
func newDiveBadgeLayout(ms *state.MissionState, ship *objUnit.BattleShip) diveBadgeLayout {
	if ship == nil || ship.Type != objUnit.ShipTypeSubmarine {
		return diveBadgeLayout{}
	}
	scale := ms.ZoomScale()
	return diveBadgeLayout{
		visible: true,
		state:   diveStateIcon(ship.Submarine.DiveState),
		// 与武器图标同尺寸，方便并排放在同一条状态行里
		width:    weaponIconBaseSize * scale,
		scale:    scale,
		progress: ship.DiveProgress(),
	}
}

// drawDiveBadge 绘制潜航状态图标：
// 下潜时金色底图被青色从下往上覆盖，上浮时金色底图被绿色从上往下覆盖；
// 水下稳定态为青色，水面稳定态为绿色。
func drawDiveBadge(screen *ebiten.Image, layout diveBadgeLayout, x, y float64, sceneZoom int) {
	if !layout.visible {
		return
	}
	icon, underwater, transition, iconScale := diveResource(layout.state, sceneZoom)
	switch layout.state {
	case diveImg.Submerged:
		drawImageAtScale(screen, underwater, x, y, iconScale)
	case diveImg.Diving:
		// 入水：青色从底部往上覆盖整个金色图标
		drawImageAtScale(screen, transition, x, y, iconScale)
		drawDiveOverlayBottom(screen, underwater, layout.progress, x, y, iconScale)
	case diveImg.Surfacing:
		// 出水：绿色从顶部往下覆盖整个金色图标
		drawImageAtScale(screen, transition, x, y, iconScale)
		drawDiveOverlayTop(screen, icon, 1-layout.progress, x, y, iconScale)
	default:
		drawImageAtScale(screen, icon, x, y, iconScale)
	}
}

// drawDiveOverlayBottom 把覆盖层底部按进度高度贴到图标底部，形成从下往上的填充。
func drawDiveOverlayBottom(
	screen, overlay *ebiten.Image, progress, x, y, scale float64,
) {
	if overlay == nil {
		return
	}
	progress = min(1, max(0, progress))
	bounds := overlay.Bounds()
	height := bounds.Dy()
	fillRows := int(math.Ceil(progress * float64(height)))
	if fillRows <= 0 {
		return
	}
	fillRows = min(fillRows, height)

	sub := overlay.SubImage(image.Rect(
		bounds.Min.X, bounds.Min.Y+height-fillRows, bounds.Max.X, bounds.Max.Y,
	)).(*ebiten.Image)
	drawImageAtScale(screen, sub, x, y+float64(height-fillRows)*scale, scale)
}

// drawDiveOverlayTop 把覆盖层顶部按进度高度贴到图标顶部，形成从上往下的填充。
func drawDiveOverlayTop(
	screen, overlay *ebiten.Image, progress, x, y, scale float64,
) {
	if overlay == nil {
		return
	}
	progress = min(1, max(0, progress))
	bounds := overlay.Bounds()
	height := bounds.Dy()
	fillRows := int(math.Ceil(progress * float64(height)))
	if fillRows <= 0 {
		return
	}
	fillRows = min(fillRows, height)

	sub := overlay.SubImage(image.Rect(
		bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Min.Y+fillRows,
	)).(*ebiten.Image)
	drawImageAtScale(screen, sub, x, y, scale)
}

// sonarPathOptions 返回声呐轮廓的描边参数。
// vector.StrokePath 的零值 ColorScale 是白色，必须显式染成 SonarCyan。
func sonarPathOptions() *vector.DrawPathOptions {
	return sonarPathOptionsForColor(colorx.SonarCyan)
}

func sonarPathOptionsForColor(c color.RGBA) *vector.DrawPathOptions {
	opts := &vector.DrawPathOptions{AntiAlias: true}
	opts.ColorScale.ScaleWithColor(c)
	return opts
}

// drawSonarRanges 绘制选中己方舰船的声呐/水听器与正在吊放声呐的己方反潜直升机分层覆盖范围
// （仅表现，不参与判定）。
// 默认不绘制：只有按住 V 时才临时显示，松开即隐藏。
// 每一层对应目标噪声门限；多选时按层画所有探测圆的并集外轮廓，避免圆叠成一团。
func (d *Drawer) drawSonarRanges(screen *ebiten.Image, ms *state.MissionState) {
	if !ms.UI.ShowSonarRanges {
		d.sonarPulseStart = time.Time{}
		return
	}
	screenW, screenH := float64(ms.View.Layout.Width), float64(ms.View.Layout.Height)
	selected := selectedShipSet(ms.Interaction.SelectedShips)
	selectedShips := make([]*objUnit.BattleShip, 0, len(selected))
	for _, ship := range ms.Arena.OrderedShips() {
		if ship.CurHP <= 0 || ship.BelongPlayer != ms.Player.CurPlayer {
			continue
		}
		if _, ok := selected[ship.Uid]; !ok {
			continue
		}
		if ship.SonarReferenceRange() <= 0 {
			continue
		}
		selectedShips = append(selectedShips, ship)
	}
	if len(selectedShips) == 0 && !hasActiveDippingHelicopter(ms) {
		d.sonarPulseStart = time.Time{}
		return
	}
	if d.sonarPulseStart.IsZero() {
		d.sonarPulseStart = time.Now()
	}
	pulseProgress, pulseActive := sonarPulseProgress(time.Since(d.sonarPulseStart))
	disks := make([]sonarDisk, 0, len(selectedShips))
	for tierIndex, tier := range sonarOverlayTiers {
		disks = disks[:0]
		for _, ship := range selectedShips {
			radius := ship.SonarDetectRange(tier.db)
			if radius <= 0 {
				continue
			}
			x, y := ms.CameraPosToScreen(ship.CurPos)
			radiusPx := radius * ms.MapBlockDisplaySize()
			// 完全在屏幕外的圆不参与绘制，但仍在屏幕内的圆要保留，
			// 否则它会漏掉对相邻圆内部弧段的遮挡，并集边界会出现缺口。
			if x+radiusPx < 0 || x-radiusPx > screenW ||
				y+radiusPx < 0 || y-radiusPx > screenH {
				continue
			}
			disks = append(disks, sonarDisk{x: x, y: y, radius: radiusPx})
		}
		disks = append(disks, activeDippingSonarDisks(ms, tier.db, screenW, screenH)...)
		pulseStrength := 0.0
		if pulseActive {
			pulseStrength = sonarTierPulseStrength(pulseProgress, tierIndex, len(sonarOverlayTiers))
		}
		strokeSonarArcs(screen, sonarCoverageArcs(disks), tier, pulseStrength)
	}
	d.drawSonarTierLegend(screen, ms)
}

// strokeSonarArcs 用指定层级的颜色/线宽描出并集边界弧。
func strokeSonarArcs(screen *ebiten.Image, arcs []sonarArc, tier sonarOverlayTier, pulse float64) {
	if len(arcs) == 0 {
		return
	}
	var path vector.Path
	for _, arc := range arcs {
		startX := arc.x + arc.radius*math.Cos(arc.startAngle)
		startY := arc.y + arc.radius*math.Sin(arc.startAngle)
		path.MoveTo(float32(startX), float32(startY))
		path.Arc(
			float32(arc.x), float32(arc.y), float32(arc.radius),
			float32(arc.startAngle), float32(arc.endAngle),
			vector.Clockwise,
		)
	}
	lineColor := tier.color
	width := tier.width
	if pulse > 0 {
		alpha := float64(tier.color.A) + (sonarPulsePeakAlpha-float64(tier.color.A))*pulse
		lineColor.A = uint8(min(255, math.Round(alpha)))
		width += float32(sonarPulseWidthBoost * pulse)
	}
	vector.StrokePath(
		screen, &path,
		&vector.StrokeOptions{
			Width:    width,
			LineCap:  vector.LineCapRound,
			LineJoin: vector.LineJoinRound,
		},
		sonarPathOptionsForColor(lineColor),
	)
}

// drawSonarTierLegend 在按住 V 时展示各目标噪声层级的颜色/线型图例。
func (d *Drawer) drawSonarTierLegend(screen *ebiten.Image, ms *state.MissionState) {
	if screen == nil {
		return
	}
	const (
		fontSize = 13.0
		lineH    = 18.0
		pad      = 8.0
		swatchW  = 22.0
		gap      = 6.0
		titleH   = 18.0
	)
	face := font.LocalizedUI(font.Kai)
	textFace := &text.GoTextFace{Source: face, Size: fontSize}
	title := i18n.Text(i18n.MsgSonarTierLegend)
	titleW, _ := text.Measure(title, textFace, 0)
	entryW := 0.0
	labels := make([]string, len(sonarOverlayTiers))
	for i, tier := range sonarOverlayTiers {
		labels[i] = fmt.Sprintf("%.0f dB", tier.db)
		w, _ := text.Measure(labels[i], textFace, 0)
		entryW = max(entryW, w)
	}
	panelW := max(titleW, swatchW+gap+entryW) + pad*2
	panelH := pad*2 + titleH + float64(len(sonarOverlayTiers))*lineH
	x := 12.0
	y := float64(ms.View.Layout.Height) - panelH - 12.0
	if y < 12 {
		y = 12
	}
	vector.FillRect(
		screen, float32(x), float32(y), float32(panelW), float32(panelH),
		color.RGBA{R: 3, G: 12, B: 20, A: 190}, false,
	)
	d.drawText(screen, title, x+pad, y+pad, fontSize, face, colorx.White)
	rowY := y + pad + titleH
	for i, tier := range sonarOverlayTiers {
		sy := rowY + lineH/2
		vector.StrokeLine(
			screen,
			float32(x+pad), float32(sy),
			float32(x+pad+swatchW), float32(sy),
			tier.width, tier.color, true,
		)
		d.drawText(screen, labels[i], x+pad+swatchW+gap, rowY, fontSize, face, colorx.White)
		rowY += lineH
	}
}

// 绘制支援舰治疗范围圈（仅在选中己方医疗船或维修船时显示）
func (d *Drawer) drawHospitalShipHealRange(screen *ebiten.Image, ms *state.MissionState) {
	selected := selectedShipSet(ms.Interaction.SelectedShips)
	for _, ship := range ms.Arena.Ships {
		// 只绘制己方存活的医疗船或维修船
		if (ship.Type != objUnit.ShipTypeHospital && ship.Type != objUnit.ShipTypeRepair) ||
			ship.BelongPlayer != ms.Player.CurPlayer || ship.CurHP <= 0 {
			continue
		}
		// 检查是否被选中
		if _, ok := selected[ship.Uid]; !ok {
			continue
		}
		// 只有在屏幕中的才渲染
		if !ms.View.Camera.Contains(ship.CurPos) {
			continue
		}
		x, y := ms.CameraPosToScreen(ship.CurPos)
		cx := float32(x)
		cy := float32(y)
		// 计算半径像素值
		radius := float32(objUnit.HospitalShipEffectRange * ms.MapBlockDisplaySize())
		// 绘制半透明浅绿色实线圆
		vector.StrokeCircle(screen, cx, cy, radius, 1, colorx.LightGreen, false)
	}
}

// trailHiddenByFog 判断这条尾流要不要被当前玩家的迷雾藏起来。
// 尾流不带归属（旧数据或测试造的对象）时照旧渲染。
func trailHiddenByFog(ms *state.MissionState, trail *objTrail.Trail) bool {
	if trail.BelongPlayer == "" {
		return false
	}
	// 潜艇下潜后连旧尾流也不能泄露位置；能看见本舰时才按迷雾规则处理。
	if owner, ok := ms.Arena.Ships[trail.OwnerUid]; ok {
		if owner.Submerged() || !ms.CanSeeShip(ms.Player.CurPlayer, owner) {
			return true
		}
	}
	return ms.ConcealsEnemy(trail.BelongPlayer, trail.Pos.MX, trail.Pos.MY)
}

// 绘制尾流（战舰，鱼雷，炮弹）
func (d *Drawer) drawObjectTrails(screen *ebiten.Image, ms *state.MissionState) {
	for _, trail := range ms.Arena.Trails {
		// 只有在屏幕中，且不处于延迟/消亡的尾流才渲染
		if !(ms.View.Camera.Contains(trail.Pos) && trail.IsActive()) {
			continue
		}
		// 敌舰尾流同样受迷雾遮挡，否则顺着尾流就能看出敌方舰队在哪
		if trailHiddenByFog(ms, trail) {
			continue
		}

		trailImg := textureImg.TrailImage(trail.Shape)
		scale := textureImg.TrailDrawScale(trail.Shape, trail.CurSize) * ms.ZoomScale()
		x, y := ms.CameraPosToScreen(trail.Pos)
		red, green, blue, alpha := textureImg.TrailColorScale(trail.Color, trail.CurLife)
		// AlphaScale 是舰船尾流的浓度设置；普通炮弹/鱼雷尾流默认为 1。
		alphaScale := trail.AlphaScale
		if alphaScale <= 0 {
			alphaScale = 1
		}
		if alphaScale != 1 {
			alpha = min(alpha*float32(alphaScale), 1)
			red = min(red*float32(alphaScale), alpha)
			green = min(green*float32(alphaScale), alpha)
			blue = min(blue*float32(alphaScale), alpha)
		}
		drawImageCenteredColored(screen, trailImg, x, y, trail.Rotation, scale, red, green, blue, alpha)
	}
}

// 潜艇下潜/上浮时的水面波纹：周期与同时可见的波纹环数。
const (
	submarineDiveRipplePeriodTicks = 120
	submarineDiveRippleCount       = 1
	// 同时飘散的泡沫气泡与水汽团数量。
	submarineDiveBubbleCount = 8
	submarineDiveVaporCount  = 6
)

// submarineDiveEffectVisible 返回潜艇下潜/上浮特效是否应在当前画面绘制。
func submarineDiveEffectVisible(ms *state.MissionState, ship *objUnit.BattleShip) bool {
	return ship.Type == objUnit.ShipTypeSubmarine && ship.DiveTransitioning() && !ship.InContact() &&
		ms.View.Camera.Contains(ship.CurPos) && ms.CanSeeShip(ms.Player.CurPlayer, ship)
}

// drawSubmarineDiveRipples 给下潜/上浮过渡中的潜艇绘制沿舰体方向拉长的水面波纹。
// 一圈淡蓝水纹从舰体水线缓慢扩散并淡出；不依赖航速，慢速漂移也能看到。
// 只做表现，不改动战斗状态。
func (d *Drawer) drawSubmarineDiveRipples(screen *ebiten.Image, ms *state.MissionState) {
	ring := textureImg.EffectRing()
	if ring == nil {
		return
	}
	// 模板峰值环位于 0.80 半径处，缩放时按峰值对应的半边长换算。
	ringPeakHalf := float64(textureImg.EffectRingDiameter) * textureImg.EffectRingPeakRatio / 2
	for _, ship := range ms.Arena.OrderedShips() {
		if !submarineDiveEffectVisible(ms, ship) {
			continue
		}
		x, y := ms.CameraPosToScreen(ship.CurPos)
		zoom := ms.ZoomScale()
		halfLength, halfWidth := ship.Length*zoom/2, ship.Width*zoom/2
		if halfLength <= 0 || halfWidth <= 0 {
			continue
		}
		phase := float64(ship.DiveTransitionElapsedTicks()%submarineDiveRipplePeriodTicks) /
			float64(submarineDiveRipplePeriodTicks)
		for i := 0; i < submarineDiveRippleCount; i++ {
			t := math.Mod(phase+float64(i)/float64(submarineDiveRippleCount), 1)
			// 刚生成的环快速淡入，随后随扩散逐渐淡出。
			fade := math.Min(1, t/0.05) * math.Pow(1-t, 1.5)
			if fade <= 0.01 {
				continue
			}
			radiusX := halfWidth * (1 + 2.2*t)
			radiusY := halfLength * (0.92 + 0.20*t)
			alpha := float32(0.26 * fade)
			drawImageCenteredScaledColored(
				screen, ring, x, y, ship.CurRotation,
				radiusX/ringPeakHalf, radiusY/ringPeakHalf,
				0.78*alpha, 0.90*alpha, alpha, alpha,
			)
		}
	}
}

// drawSubmarineDiveBubbles 给下潜/上浮过渡中的潜艇绘制沿两舷冒出的泡沫气泡与上升水汽。
// 气泡与水汽的位置/周期由舰船 Uid 和序号确定性派生，按 SimTick 循环；暂停时冻结、
// 不依赖航速，也不分配粒子对象。水汽是柔和白团，气泡是更亮的小白泡，随生命向上飘散淡出。
func (d *Drawer) drawSubmarineDiveBubbles(screen *ebiten.Image, ms *state.MissionState) {
	softCircle := textureImg.EffectCircle()
	bubbleImg := textureImg.TrailImage(textureImg.TrailShapeCircle)
	if softCircle == nil || bubbleImg == nil {
		return
	}
	tick := objUnit.SimTick()
	for _, ship := range ms.Arena.OrderedShips() {
		if !submarineDiveEffectVisible(ms, ship) {
			continue
		}
		x, y := ms.CameraPosToScreen(ship.CurPos)
		zoom := ms.ZoomScale()
		halfLength, halfWidth := ship.Length*zoom/2, ship.Width*zoom/2
		if halfLength <= 0 || halfWidth <= 0 {
			continue
		}
		sinVal, cosVal := math.Sincos(ship.CurRotation * degToRad)
		seed := diveEffectSeed(ship.Uid)

		// 水汽：贴着两舷缓慢升起并扩散的淡白雾团，先画在气泡下面。
		for i := 0; i < submarineDiveVaporCount; i++ {
			idx := uint32(i)
			period := int64(90 + 48*diveEffectRand(seed, idx, 1))
			age := (tick + int64(float64(period)*diveEffectRand(seed, idx, 2))) % period
			t := float64(age) / float64(period)
			fade := math.Sin(math.Pi * t)
			if fade <= 0.02 {
				continue
			}
			along := (diveEffectRand(seed, idx, 3)*2 - 1) * halfLength * 1.05
			side := 1.0
			if diveEffectRand(seed, idx, 4) < 0.5 {
				side = -1
			}
			lateral := side * halfWidth * (0.7 + 1.4*diveEffectRand(seed, idx, 5))
			px := x + sinVal*along + cosVal*lateral + (diveEffectRand(seed, idx, 6)*2-1)*5*zoom*t
			py := y - cosVal*along + sinVal*lateral - (8+14*diveEffectRand(seed, idx, 7))*zoom*t
			diameter := (8 + 10*diveEffectRand(seed, idx, 8)) * zoom * (0.8 + 0.6*t)
			alpha := fade * (0.06 + 0.06*diveEffectRand(seed, idx, 9))
			a := float32(alpha)
			drawImageCenteredColored(
				screen, softCircle, px, py, 0, diameter/float64(textureImg.EffectCircleDiameter),
				0.92*a, 0.97*a, a, a,
			)
		}

		// 泡沫气泡：更亮、更小，从水线冒出后向上漂并轻轻左右摆动。
		for i := 0; i < submarineDiveBubbleCount; i++ {
			idx := uint32(i)
			period := int64(66 + 54*diveEffectRand(seed, idx, 11))
			age := (tick + int64(float64(period)*diveEffectRand(seed, idx, 12))) % period
			t := float64(age) / float64(period)
			fade := math.Min(1, t/0.15) * math.Pow(1-t, 0.9)
			if fade <= 0.03 {
				continue
			}
			along := (diveEffectRand(seed, idx, 13)*2 - 1) * halfLength * 1.12
			side := 1.0
			if diveEffectRand(seed, idx, 14) < 0.5 {
				side = -1
			}
			lateral := side * halfWidth * (0.75 + 1.7*diveEffectRand(seed, idx, 15))
			sway := math.Sin(
				math.Pi*2*(t+diveEffectRand(seed, idx, 16)),
			) * (1.5 + 2.5*diveEffectRand(seed, idx, 17)) * zoom
			px := x + sinVal*along + cosVal*lateral + sway
			py := y - cosVal*along + sinVal*lateral - (5+15*diveEffectRand(seed, idx, 18))*zoom*t
			diameter := (1.9 + 2.6*diveEffectRand(seed, idx, 19)) * zoom * (0.75 + 0.4*t)
			alpha := float64(0.48) * fade
			a := float32(alpha)
			drawImageCenteredColored(
				screen, bubbleImg, px, py, 0, diameter/float64(textureImg.TrailCircleDiameter),
				0.88*a, 0.96*a, a, a,
			)
		}
	}
}

// diveEffectSeed 由舰船 Uid 派生确定性的 FNV-1a 种子。
func diveEffectSeed(uid string) uint32 {
	seed := uint32(2166136261)
	for i := 0; i < len(uid); i++ {
		seed ^= uint32(uid[i])
		seed *= 16777619
	}
	if seed == 0 {
		seed = 1
	}
	return seed
}

// diveEffectRand 由种子、序号与用途派生 0..1 的确定性伪随机数。
func diveEffectRand(seed, index, salt uint32) float64 {
	value := seed + index*2654435761 + salt*2246822519
	value ^= value >> 15
	value *= 2246822519
	value ^= value >> 13
	return float64(value%10000) / 10000
}

// drawExplosions 绘制舰船之下的局部爆炸效果（水花 / 尘土 / 火箭空爆）
func (d *Drawer) drawExplosions(screen *ebiten.Image, ms *state.MissionState) {
	d.drawExplosionLayer(screen, ms, false)
}

// drawExplosionsOverShips 绘制压在舰船之上的命中火球：命中点就在舰体上，
// 若与舰船同层会被舰体完全遮住。
func (d *Drawer) drawExplosionsOverShips(screen *ebiten.Image, ms *state.MissionState) {
	d.drawExplosionLayer(screen, ms, true)
}

// drawExplosionLayer 按种类把特效分到舰船下 / 舰船上两层绘制。
func (d *Drawer) drawExplosionLayer(screen *ebiten.Image, ms *state.MissionState, overShips bool) {
	for _, explosion := range ms.Arena.Explosions {
		if explosion.Kind.OverShips() != overShips {
			continue
		}
		if ms.ConcealsEnemy(explosion.BelongPlayer, explosion.Pos.MX, explosion.Pos.MY) {
			continue
		}
		// 核爆半径远大于普通命中，中心刚出屏时边缘仍应可见。
		if explosion.Kind == objExplosion.KindNuclearBlast {
			margin := int(math.Ceil(explosion.Size/2)) + 1
			if !ms.View.Camera.ContainsMargin(explosion.Pos, margin) {
				continue
			}
			x, y := ms.CameraPosToScreen(explosion.Pos)
			d.drawNuclearBlast(screen, explosion, x, y, ms.ZoomScale())
			continue
		}
		if !ms.View.Camera.Contains(explosion.Pos) {
			continue
		}
		x, y := ms.CameraPosToScreen(explosion.Pos)
		if explosion.Kind == objExplosion.KindRocketAirburst {
			frame := textureImg.MaxPlaneExplodeState - 1 - explosion.Frame()
			explodeImg := textureImg.GetPlaneExplode(float64(max(frame, 0)))
			scale := explosion.Size * constants.MapBlockSize / planeExplodeImageSize * ms.ZoomScale()
			drawImageCentered(screen, explodeImg, x, y, explosion.Rotation, scale)
			continue
		}
		drawEffectParticles(screen, explosion, x, y, ms.ZoomScale())
	}
}

// planeExplodeImageSize 飞机爆炸序列帧压到 1/4 后的边长。
const planeExplodeImageSize = 64

// 命中特效粒子：位置 = 中心 + 极坐标(angle, distance × 扩散进度)，尺寸与透明度随进度演化。
// 与尾流同一套做法（白色柔圆 + ColorScale 缩放），只是把"每 tick 发射"换成了
// "一次爆开的一组粒子"。
type effectParticle struct {
	angle float64
	// distance 相对特效直径的比例（扩散到位时）
	distance float64
	// size 相对特效直径的比例
	size float64
	// sizeGrow 尺寸随进度增减的比例（负值表示收缩）
	sizeGrow float64
	// alpha 峰值透明度
	alpha float64
	// alphaPow 衰减指数
	alphaPow float64
	// rise 为 true 时先涨后落（烟），否则从 0 时刻就按衰减曲线走（水花 / 尘土 / 火星）
	rise bool
	// delay 进度小于该值时不显示（用于"先闪后烟"）
	delay float64
	// lean 沿弹道反方向的偏移（相对特效直径的比例）：烟往弹道后方拖，轮廓不再居中对称
	lean float64
	r    float32
	g    float32
	b    float32
}

// maxEffectParticles 单次命中特效的粒子上限。
const maxEffectParticles = 24

// effectRand 由种子与索引派生的确定性伪随机（0..1）。
// 刻意不用全局 rand：命中特效不能挪动战斗随机序列，否则散布与暴击结果会变。
func effectRand(seed uint32, index, salt uint32) float64 {
	value := seed*1664525 + index*1013904223 + salt*2654435761
	value ^= value >> 15
	value *= 2246822519
	value ^= value >> 13
	return float64(value%100000) / 100000
}

// effectParticles 按特效种类生成粒子（写入调用方提供的缓冲区，避免每帧分配）。
func effectParticles(e *objExplosion.Explosion, buf []effectParticle) []effectParticle {
	seed := e.Seed
	n := 0
	add := func(p effectParticle) {
		if n < len(buf) {
			buf[n] = p
			n++
		}
	}
	switch e.Kind {
	case objExplosion.KindSplash, objExplosion.KindTorpedoPlume:
		plume := e.Kind == objExplosion.KindTorpedoPlume
		foam := 9
		spread, alphaScale := 0.45, 1.0
		if plume {
			foam, spread, alphaScale = 12, 0.6, 1.25
		}
		// 中心泡沫：水花的心，压暗压小
		add(effectParticle{size: 0.34, sizeGrow: 0.4, alpha: 0.4 * alphaScale, alphaPow: 1.2, r: 0.88, g: 0.94, b: 1})
		// 周围的泡沫团：贴着中心散开，不再往外甩"雪花"
		for i := 0; i < foam; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 1) * 2 * math.Pi,
				distance: 0.12 + spread*effectRand(seed, uint32(i), 2),
				size:     0.2 + 0.22*effectRand(seed, uint32(i), 3),
				sizeGrow: 0.25 + 0.4*effectRand(seed, uint32(i), 4),
				alpha:    (0.18 + 0.2*effectRand(seed, uint32(i), 5)) * alphaScale,
				alphaPow: 1.1,
				r:        0.8, g: 0.9, b: 1,
			})
		}
	case objExplosion.KindFlakBurst:
		// VT 引信靠破片杀伤，表现上只有一小团灰白硝烟和几粒暗色破片，
		// 不画橙色亮核，避免连续空爆看起来像核爆。
		add(effectParticle{
			size: 0.26, sizeGrow: 0.7, alpha: 0.30, alphaPow: 1.4, rise: true,
			r: 0.78, g: 0.78, b: 0.76,
		})
		for i := 0; i < 7; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 71) * 2 * math.Pi,
				distance: 0.15 + 0.45*effectRand(seed, uint32(i), 72),
				size:     0.18 + 0.18*effectRand(seed, uint32(i), 73),
				sizeGrow: 0.8 + 0.7*effectRand(seed, uint32(i), 74),
				alpha:    0.16 + 0.12*effectRand(seed, uint32(i), 75),
				alphaPow: 1.2,
				rise:     true,
				r:        0.64, g: 0.64, b: 0.62,
			})
		}
		for i := 0; i < 4; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 81) * 2 * math.Pi,
				distance: 0.3 + 0.4*effectRand(seed, uint32(i), 82),
				size:     0.05 + 0.03*effectRand(seed, uint32(i), 83),
				sizeGrow: 0,
				alpha:    0.4 + 0.2*effectRand(seed, uint32(i), 84),
				alphaPow: 2.6,
				r:        0.4, g: 0.4, b: 0.38,
			})
		}
	case objExplosion.KindDust:
		for i := 0; i < 10; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 21) * 2 * math.Pi,
				distance: 0.1 + 0.5*effectRand(seed, uint32(i), 22),
				size:     0.28 + 0.42*effectRand(seed, uint32(i), 23),
				sizeGrow: 0.5 + 0.6*effectRand(seed, uint32(i), 24),
				alpha:    0.2 + 0.28*effectRand(seed, uint32(i), 25),
				alphaPow: 0.9,
				rise:     true,
				r:        0.82, g: 0.72, b: 0.56,
			})
		}
		for i := 0; i < 5; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 31) * 2 * math.Pi,
				distance: 0.3 + 0.7*effectRand(seed, uint32(i), 32),
				size:     0.09 + 0.1*effectRand(seed, uint32(i), 33),
				sizeGrow: -0.02,
				alpha:    0.5 + 0.4*effectRand(seed, uint32(i), 34),
				alphaPow: 1.6,
				r:        0.55, g: 0.46, b: 0.33,
			})
		}
	default: // KindFlash：命中爆炸 = 短促亮核 + 破片火星 + 拖尾硝烟
		// 硝烟是主体：颜色压暗（比海面还暗），轮廓靠随机距离拉开，不能是同心圆
		for i := 0; i < 9; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 41) * 2 * math.Pi,
				distance: 0.2 + 0.9*effectRand(seed, uint32(i), 42),
				size:     0.28 + 0.5*effectRand(seed, uint32(i), 43),
				sizeGrow: 0.7 + 1.0*effectRand(seed, uint32(i), 44),
				alpha:    0.3 + 0.3*effectRand(seed, uint32(i), 45),
				alphaPow: 0.7,
				rise:     true,
				lean:     0.1 + 0.35*effectRand(seed, uint32(i), 46),
				r:        0.2, g: 0.2, b: 0.21,
			})
		}
		// 亮核：一闪而过，不留光晕
		for i := 0; i < 2; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 51) * 2 * math.Pi,
				distance: 0.08 * effectRand(seed, uint32(i), 52),
				size:     0.45 + 0.3*effectRand(seed, uint32(i), 53),
				sizeGrow: 0.5,
				alpha:    0.95,
				alphaPow: 3.2,
				r:        1, g: 0.84, b: 0.56,
			})
		}
		// 白热中心：只有最初两帧
		add(effectParticle{size: 0.22, sizeGrow: 0.3, alpha: 0.9, alphaPow: 3.6, r: 1, g: 0.96, b: 0.86})
		// 破片火星：贴着亮核飞一小段就消失（飞太远会变成一圈小点，像撒了一把火星）
		for i := 0; i < 8; i++ {
			add(effectParticle{
				angle:    effectRand(seed, uint32(i), 61) * 2 * math.Pi,
				distance: 0.25 + 0.5*effectRand(seed, uint32(i), 62),
				size:     0.07 + 0.08*effectRand(seed, uint32(i), 63),
				sizeGrow: -0.03,
				alpha:    0.65 + 0.35*effectRand(seed, uint32(i), 64),
				alphaPow: 3.2,
				r:        1, g: 0.72, b: 0.32,
			})
		}
	}
	return buf[:n]
}

// drawEffectParticles 按当前进度绘制一次命中特效的所有粒子。
func drawEffectParticles(screen *ebiten.Image, e *objExplosion.Explosion, x, y, zoomScale float64) {
	t := float64(e.Age) / float64(e.Life)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	sizePx := e.Size * constants.MapBlockSize * zoomScale
	if sizePx <= 0 {
		return
	}
	circle := textureImg.EffectCircle()
	imgScale := 1 / float64(textureImg.EffectCircleDiameter)

	var buf [maxEffectParticles]effectParticle
	for _, p := range effectParticles(e, buf[:]) {
		if t < p.delay {
			continue
		}
		env := 1.0
		if p.alphaPow > 0 {
			env = math.Pow(1-t, p.alphaPow)
		}
		if p.rise {
			env *= math.Min(1, t/0.15)
		}
		alpha := p.alpha * env
		if alpha <= 0.004 {
			continue
		}
		// 扩散：从中心向外铺开，进度越大越远越大
		dist := p.distance * sizePx * 0.5 * (0.35 + 0.65*t)
		particleSize := p.size * sizePx * (1 + p.sizeGrow*t)
		if particleSize <= 0 {
			continue
		}
		px := x + math.Cos(p.angle)*dist
		py := y + math.Sin(p.angle)*dist
		if p.lean > 0 {
			// 弹道方向是 (sin, -cos)；烟往反方向拖
			rad := e.Rotation * math.Pi / 180
			back := p.lean * sizePx * math.Min(1, t/0.5)
			px -= math.Sin(rad) * back
			py += math.Cos(rad) * back
		}
		// ColorScale 需要预乘 alpha，和尾流一致
		drawImageCenteredColored(
			screen, circle, px, py, 0, particleSize*imgScale,
			p.r*float32(alpha), p.g*float32(alpha), p.b*float32(alpha), float32(alpha),
		)
	}
}

// drawNuclearBlast 绘制核爆的四层：冲击波环、火球、烟环、闪白。
// 所有尺寸都从 Explosion.Size 派生，改杀伤半径时不需要再改绘制参数。
func (d *Drawer) drawNuclearBlast(
	screen *ebiten.Image, e *objExplosion.Explosion, x, y, zoomScale float64,
) {
	sizePx := e.Size * constants.MapBlockSize * zoomScale
	if sizePx <= 0 {
		return
	}
	half := sizePx / 2
	age := e.Age

	// 1. 冲击波环：0.1~0.9 秒从 0.15R 扩到 1.0R，先快后慢。
	const (
		ringStart = 6
		ringTicks = 48
	)
	if age >= ringStart && age < ringStart+ringTicks {
		progress := float64(age-ringStart) / ringTicks
		ease := 1 - (1-progress)*(1-progress)
		radius := half * (0.15 + 0.85*ease)
		fadeIn := math.Min(1, float64(age-ringStart)/6)
		alpha := 0.40 * fadeIn * math.Pow(1-progress, 1.5)
		ring := textureImg.EffectRing()
		scale := 2 * radius / (float64(textureImg.EffectRingDiameter) * textureImg.EffectRingPeakRatio)
		drawImageCenteredColored(
			screen, ring, x, y, 0, scale,
			float32(alpha), float32(0.95*alpha), float32(0.88*alpha), float32(alpha),
		)
	}

	// 2. 火球：前 3 秒完整播放 explo_2 的 0~32 帧，最后 10 tick 淡出。
	const fireballTicks = 180
	if age < fireballTicks {
		frame := float64(age) / fireballTicks * float64(textureImg.MaxNuclearFireballState)
		alpha := 1.0
		if age > 170 {
			alpha = 1 - float64(age-170)/10
		}
		fireballPx := sizePx * 0.55
		img := textureImg.GetNuclearFireball(frame)
		scale := fireballPx / float64(img.Bounds().Dx())
		drawImageCenteredColored(screen, img, x, y, 0, scale, 1, 1, 1, float32(alpha))
	}

	// 3. 烟环：0.6 秒后出现，慢速膨胀到约 0.9R，中心留洞，随 8 秒寿命淡出。
	const smokeStart = 36
	if age >= smokeStart && e.Life > smokeStart {
		progress := float64(age-smokeStart) / float64(e.Life-smokeStart)
		if progress > 1 {
			progress = 1
		}
		radius := half * (0.28 + 0.62*math.Sqrt(progress))
		fadeIn := math.Min(1, float64(age-smokeStart)/6)
		alpha := 0.75 * fadeIn * math.Pow(1-progress, 0.55)
		drawNuclearSmoke(screen, e, x, y, radius, sizePx, alpha)
	}

	// 4. 闪白：最前面 6 tick 盖在火球上，做一次过曝。
	const flashTicks = 6
	if age < flashTicks {
		alpha := 0.9 * (1 - float64(age)/flashTicks)
		circle := textureImg.EffectCircle()
		scale := sizePx * 0.55 / float64(textureImg.EffectCircleDiameter)
		drawImageCenteredColored(
			screen, circle, x, y, 0, scale,
			float32(alpha), float32(alpha), float32(alpha), float32(alpha),
		)
	}
}

// drawNuclearSmoke 绘制核爆烟环：外圈 36 团、内圈 20 团，中心只留薄雾，
// 让俯视下的烟环读成「蘑菇云帽」，而不是一整块实心烟。
func drawNuclearSmoke(
	screen *ebiten.Image, e *objExplosion.Explosion,
	x, y, radius, sizePx, alpha float64,
) {
	if alpha <= 0.004 || radius <= 0 {
		return
	}
	circle := textureImg.EffectCircle()
	imgScale := 1 / float64(textureImg.EffectCircleDiameter)
	puff := func(angle, dist, diameter, r, g, b, a float64) {
		if a <= 0.004 {
			return
		}
		px := x + math.Cos(angle)*dist
		py := y + math.Sin(angle)*dist
		drawImageCenteredColored(
			screen, circle, px, py, 0, diameter*imgScale,
			float32(r*a), float32(g*a), float32(b*a), float32(a),
		)
	}
	// 外圈：亮灰烟团，轮廓由确定性抖动拉开，避免同心圆。
	for i := 0; i < 36; i++ {
		index := uint32(i)
		angle := 2*math.Pi*float64(i)/36 + (effectRand(e.Seed, index, 71)-0.5)*0.18
		dist := radius * (0.88 + 0.22*effectRand(e.Seed, index, 72))
		diameter := sizePx * (0.14 + 0.06*effectRand(e.Seed, index, 73))
		shade := 0.36 + 0.22*effectRand(e.Seed, index, 74)
		puff(
			angle, dist, diameter,
			shade, shade-0.02, shade-0.04,
			alpha*(0.55+0.35*effectRand(e.Seed, index, 75)),
		)
	}
	// 内圈：更暗、更小，把中心留出一个洞。
	for i := 0; i < 20; i++ {
		index := uint32(i)
		angle := 2*math.Pi*float64(i)/20 + (effectRand(e.Seed, index, 81)-0.5)*0.2
		dist := radius * (0.55 + 0.15*effectRand(e.Seed, index, 82))
		diameter := sizePx * (0.10 + 0.05*effectRand(e.Seed, index, 83))
		shade := 0.22 + 0.14*effectRand(e.Seed, index, 84)
		puff(
			angle, dist, diameter,
			shade, shade-0.02, shade-0.03,
			alpha*(0.40+0.25*effectRand(e.Seed, index, 85)),
		)
	}
	// 中心薄雾：不要完全空，否则像甜甜圈而不是云。
	puff(0, 0, radius*0.70, 0.18, 0.19, 0.20, alpha*0.16)
	// 早期余烬：只在前 2 秒出现。
	if e.Age < 120 {
		fade := 1 - float64(e.Age)/120
		for i := 0; i < 6; i++ {
			angle := 2*math.Pi*float64(i)/6 + effectRand(e.Seed, uint32(i), 91)*0.5
			puff(angle, radius*0.28, sizePx*0.03, 1, 0.45, 0.12, alpha*0.25*fade)
		}
	}
}

// planeIconStatus 决定舰载机图标颜色：
// 绿=甲板有备机可以起飞，黄=甲板已空但飞机仍在空中/返航，灰=起飞被关闭或已无机可用。
func planeIconStatus(aircraft *objUnit.ShipAircraft, airborne int) weaponImg.WeaponStatus {
	if aircraft.Disable {
		return weaponImg.WeaponStatusDisabled
	}
	if aircraft.StandbyCount() > 0 {
		return weaponImg.WeaponStatusLoaded
	}
	if airborne > 0 {
		return weaponImg.WeaponStatusReloading
	}
	return weaponImg.WeaponStatusDisabled
}

// airbornePlaneCounts 统计每艘战舰当前仍在空中的飞机数量。
// 飞机回收入库后会从 Arena.Planes 移除，因此集合里的飞机都属于「已离舰」状态。
func airbornePlaneCounts(planes map[string]*objUnit.Plane) map[string]int {
	counts := make(map[string]int, len(planes))
	for _, plane := range planes {
		if plane == nil {
			continue
		}
		counts[plane.BelongShip]++
	}
	return counts
}

// shipDrawOrder 返回舰船的绘制顺序：下潜潜艇全部排在前面。
// OrderedShips 只按 UID 排序，不区分水深层级；若不单独提出下潜潜艇，
// 潜艇会因为 UID 排在后面而画在水面舰之上，看起来像浮在水面上。
// 同一层级内保持入参顺序（UID 顺序），保证绘制稳定不闪烁。
func shipDrawOrder(ships []*objUnit.BattleShip) []*objUnit.BattleShip {
	ordered := make([]*objUnit.BattleShip, 0, len(ships))
	for _, s := range ships {
		if s.Submerged() {
			ordered = append(ordered, s)
		}
	}
	for _, s := range ships {
		if !s.Submerged() {
			ordered = append(ordered, s)
		}
	}
	return ordered
}

// 绘制战舰
func (d *Drawer) drawBattleShips(screen *ebiten.Image, ms *state.MissionState) {
	selected := selectedShipSet(ms.Interaction.SelectedShips)
	// 各舰仍在空中的飞机数（含出击、作战与返航）一次性统计，避免逐舰遍历飞机表
	airbornePlaneCnt := airbornePlaneCounts(ms.Arena.Planes)
	for _, s := range shipDrawOrder(ms.Arena.OrderedShips()) {
		if !ms.View.Camera.Contains(s.CurPos) {
			continue
		}
		visible := ms.CanSeeShip(ms.Player.CurPlayer, s)
		if !visible {
			// 调试秘籍：未探测到的敌方潜艇只画红框，不画舰体
			if ms.RevealsSubmarine(ms.Player.CurPlayer, s) {
				drawSubmarineRevealBox(screen, ms, s)
			}
			continue
		}

		sImg, sImgScale := shipResource(s.CurrentTopImageName(), ms.UI.GameOpts.Zoom)
		shipX, shipY := ms.CameraPosToScreen(s.CurPos)
		if ms.Player.RevealSubmarines && s.BelongPlayer != ms.Player.CurPlayer &&
			s.Type == objUnit.ShipTypeSubmarine {
			drawSubmarineRevealBox(screen, ms, s)
		}
		if s.BelongPlayer == ms.Player.CurPlayer && s.Type == objUnit.ShipTypeSubmarine {
			// 己方潜艇：随潜航进度淡出并轻微缩小，避免状态切换过于突兀
			alpha, depthScale := submarineDepthVisual(s)
			drawImageCenteredColored(
				screen, sImg, shipX, shipY, s.CurRotation, sImgScale*depthScale,
				1, 1, 1, float32(alpha),
			)
		} else {
			drawImageCentered(screen, sImg, shipX, shipY, s.CurRotation, sImgScale)
			// 被本方声呐点亮、但仍在水下的敌潜艇：加一圈接触提示
			if s.BelongPlayer != ms.Player.CurPlayer && s.Submerged() {
				vector.StrokeCircle(
					screen, float32(shipX), float32(shipY),
					float32(9*ms.ZoomScale()), 1.4, color.RGBA{R: 255, G: 96, B: 96, A: 220}, false,
				)
			}
		}
		if ms.UI.DebugFlags.ShowHitBoxes {
			drawUnitHitBox(screen, ms, s)
		}

		// 如果战舰被选中 或 全局启用状态展示，则需要绘制 HP、武器与潜航状态
		isShipSelected := false
		if _, ok := selected[s.Uid]; ok {
			isShipSelected = true
		}
		var diveBadge diveBadgeLayout
		if s.BelongPlayer == ms.Player.CurPlayer && s.Type == objUnit.ShipTypeSubmarine {
			diveBadge = newDiveBadgeLayout(ms, s)
		}
		showStatusRow := (ms.UI.GameOpts.ForceDisplayState || isShipSelected) &&
			s.BelongPlayer == ms.Player.CurPlayer
		if showStatusRow {
			sceneScale := ms.ZoomScale()
			// 绘制当前生命值
			hpImg := textureImg.GetHP(s.CurHP, s.TotalHP)
			drawImageAtScale(screen, hpImg, shipX-25*sceneScale, shipY-30*sceneScale, sceneScale)

			if isShipSelected {
				drawImageAtScale(screen, textureImg.ShipSelected, shipX-60*sceneScale, shipY-40*sceneScale, sceneScale)
			}

			// 渲染武器状态时候的 X 方向间隙大小
			var weaponInterstitialSpacing float64
			hasPlane := s.Aircraft.HasPlane
			hasASWRocket := rocketKindPresent(s.Weapon.Rockets, true)
			hasRegularRocket := rocketKindPresent(s.Weapon.Rockets, false)
			weaponCnt := len(lo.Filter(
				[]bool{
					s.Weapon.HasMainGun,
					s.Weapon.HasSecondaryGun,
					s.Weapon.HasAntiAircraftGun,
					s.Weapon.HasTorpedo,
					hasASWRocket,
					hasRegularRocket,
					hasPlane,
				},
				func(b bool, _ int) bool {
					return b
				},
			))
			switch weaponCnt {
			case 7:
				weaponInterstitialSpacing = 8.0
			case 6, 5:
				weaponInterstitialSpacing = 12.0
			case 4:
				weaponInterstitialSpacing = 15.0
			case 3:
				weaponInterstitialSpacing = 20.0
			default:
				weaponInterstitialSpacing = 35.0
			}
			// 武器图标与潜航状态图标共用一行，按原宽度整体居中。
			// 潜航图标占用原主炮位置，武器整体右移一格，给左上角编队号让出空间。
			iconStep := weaponInterstitialSpacing * sceneScale
			iconWidth := 0.0
			if weaponCnt > 0 {
				iconWidth = float64(weaponCnt-1)*iconStep + weaponIconBaseSize*sceneScale
			}
			rowWidth := iconWidth
			diveSlot := 0.0
			if diveBadge.visible {
				diveSlot = diveBadge.width + 6*sceneScale
				rowWidth += diveSlot
			}
			weaponX := shipX - rowWidth/2
			if diveBadge.visible {
				// 空出原潜航图标槽位，使图标落到主炮位置，武器再整体右移一格
				weaponX += diveSlot
				drawDiveBadge(screen, diveBadge, weaponX, shipY-60*sceneScale, ms.UI.GameOpts.Zoom)
				weaponX += diveSlot
			}

			// drawWeaponIcon 在游标处绘制一张图标，然后统一右移一个间距，
			// 保证武器图标在潜航图标之后按固定间距依次排列。
			drawWeaponIcon := func(weaponIcon *ebiten.Image, weaponScale float64) {
				drawImageAtScale(screen, weaponIcon, weaponX, shipY-60*sceneScale, weaponScale)
				weaponX += iconStep
			}

			// 绘制主炮状态
			if s.Weapon.HasMainGun {
				status := weaponImg.WeaponStatusReloading
				if s.Weapon.MainGunDisabled {
					status = weaponImg.WeaponStatusDisabled
				} else if s.Weapon.MainGunReloaded() {
					status = weaponImg.WeaponStatusLoaded
				}

				weaponIcon, weaponScale := weaponResource(weaponImg.WeaponTypeMainGun, status, ms.UI.GameOpts.Zoom)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制副炮状态
			if s.Weapon.HasSecondaryGun {
				status := weaponImg.WeaponStatusReloading
				if s.Weapon.SecondaryGunDisabled {
					status = weaponImg.WeaponStatusDisabled
				} else if s.Weapon.SecondaryGunReloaded() {
					status = weaponImg.WeaponStatusLoaded
				}

				weaponIcon, weaponScale := weaponResource(
					weaponImg.WeaponTypeSecondaryGun,
					status,
					ms.UI.GameOpts.Zoom,
				)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制防空炮状态（注：由于防空炮装填速度很快，所以不需要绘制装填中的状态，即只有红绿两种）
			if s.Weapon.HasAntiAircraftGun {
				status := weaponImg.WeaponStatusLoaded
				if s.Weapon.AntiAircraftGunDisabled {
					status = weaponImg.WeaponStatusDisabled
				}

				weaponIcon, weaponScale := weaponResource(
					weaponImg.WeaponTypeAntiAircraftGun,
					status,
					ms.UI.GameOpts.Zoom,
				)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制鱼雷发射器状态
			if s.Weapon.HasTorpedo {
				status := weaponImg.WeaponStatusReloading
				if s.Weapon.TorpedoDisabled {
					status = weaponImg.WeaponStatusDisabled
				} else if s.Weapon.TorpedoLauncherReloaded() {
					status = weaponImg.WeaponStatusLoaded
				}

				weaponIcon, weaponScale := weaponResource(weaponImg.WeaponTypeTorpedo, status, ms.UI.GameOpts.Zoom)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制普通火箭发射器状态
			if hasRegularRocket {
				status := weaponImg.WeaponStatusReloading
				if s.Weapon.RocketDisabled {
					status = weaponImg.WeaponStatusDisabled
				} else if rocketKindReloaded(s.Weapon.Rockets, false) {
					status = weaponImg.WeaponStatusLoaded
				}

				weaponIcon, weaponScale := weaponResource(weaponImg.WeaponTypeRocket, status, ms.UI.GameOpts.Zoom)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制导弹发射装置状态
			if s.Weapon.HasMissile {
				status := weaponImg.WeaponStatusReloading
				if s.Weapon.MissileDisabled || s.Weapon.MissileAmmoLeft() == 0 {
					status = weaponImg.WeaponStatusDisabled
				} else if s.Weapon.MissileLauncherReloaded() {
					status = weaponImg.WeaponStatusLoaded
				}

				weaponIcon, weaponScale := weaponResource(weaponImg.WeaponTypeMissile, status, ms.UI.GameOpts.Zoom)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制反潜深弹状态；与普通火箭分开计数，避免深弹显示成火箭图标
			if hasASWRocket {
				status := weaponImg.WeaponStatusReloading
				if s.Weapon.RocketDisabled {
					status = weaponImg.WeaponStatusDisabled
				} else if rocketKindReloaded(s.Weapon.Rockets, true) {
					status = weaponImg.WeaponStatusLoaded
				}

				weaponIcon, weaponScale := weaponResource(
					weaponImg.WeaponTypeDepthCharge, status, ms.UI.GameOpts.Zoom,
				)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 绘制舰载机状态：绿=甲板有备机，黄=甲板已空但飞机仍在空中/返航，
			// 灰=起飞被关闭或飞机已全部损失。不展示数量，精确数量交给航空面板。
			if hasPlane {
				status := planeIconStatus(&s.Aircraft, airbornePlaneCnt[s.Uid])
				weaponIcon, weaponScale := weaponResource(weaponImg.WeaponTypePlane, status, ms.UI.GameOpts.Zoom)
				drawWeaponIcon(weaponIcon, weaponScale)
			}

			// 如果被编组，需要标记出来
			if s.GroupID != object.GroupIDNone {
				textStr, fontSize := strconv.Itoa(int(s.GroupID)), float64(30)*sceneScale
				posX := shipX - 55*sceneScale
				posY := shipY - 85*sceneScale
				d.drawText(screen, textStr, posX, posY, fontSize, font.Hang, colorx.White)
			}
		}
		// 常显状态关闭时，己方潜艇也常驻深度图标（水面与过渡态都显示），
		// 图标跟随最后一次下潜/上浮指令，避免下潜后找不到自己的艇。
		if !showStatusRow && diveBadge.visible {
			drawDiveBadge(
				screen, diveBadge, shipX-diveBadge.width/2, shipY-44*ms.ZoomScale(),
				ms.UI.GameOpts.Zoom,
			)
		}

		// 如果全局启用状态展示，则敌方战舰也要绘制 HP 值
		if ms.UI.GameOpts.ForceDisplayState && s.BelongPlayer != ms.Player.CurPlayer {
			sceneScale := ms.ZoomScale()
			hpImg := textureImg.GetEnemyHP(s.CurHP, s.TotalHP)
			drawImageAtScale(screen, hpImg, shipX-25*sceneScale, shipY-30*sceneScale, sceneScale)
		}

		// TODO 绘制战损情况，开火情况
	}
}

// 绘制消亡中的战舰
func (d *Drawer) drawDestroyedShips(screen *ebiten.Image, ms *state.MissionState) {
	for _, s := range ms.Arena.DestroyedShips {
		if !ms.View.Camera.Contains(s.CurPos) || !ms.CanSeeShip(ms.Player.CurPlayer, s) {
			continue
		}

		sImg, sImgScale := shipResource(s.CurrentTopImageName(), ms.UI.GameOpts.Zoom)
		shipX, shipY := ms.CameraPosToScreen(s.CurPos)
		if ms.Player.RevealSubmarines && s.BelongPlayer != ms.Player.CurPlayer &&
			s.Type == objUnit.ShipTypeSubmarine {
			drawSubmarineRevealBox(screen, ms, s)
		}
		if s.BelongPlayer == ms.Player.CurPlayer && s.Type == objUnit.ShipTypeSubmarine {
			// 己方潜艇：沿用潜航进度淡出与缩放
			alpha, depthScale := submarineDepthVisual(s)
			drawImageCenteredColored(
				screen, sImg, shipX, shipY, s.CurRotation, sImgScale*depthScale,
				1, 1, 1, float32(alpha),
			)
		} else {
			drawImageCentered(screen, sImg, shipX, shipY, s.CurRotation, sImgScale)
			// 被本方声呐点亮、但仍在水下的敌潜艇：加一圈接触提示
			if s.BelongPlayer != ms.Player.CurPlayer && s.Submerged() {
				vector.StrokeCircle(
					screen, float32(shipX), float32(shipY),
					float32(9*ms.ZoomScale()), 1.4, color.RGBA{R: 255, G: 96, B: 96, A: 220}, false,
				)
			}
		}

		// 绘制爆炸效果
		explodeImg := textureImg.GetShipExplode(s.CurHP)
		drawImageCentered(screen, explodeImg, shipX, shipY-30*ms.ZoomScale(), s.CurRotation, ms.ZoomScale())
	}
}

func selectedShipSet(ids []string) map[string]struct{} {
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

// 绘制飞机
func (d *Drawer) drawFlyingPlanes(screen *ebiten.Image, ms *state.MissionState) {
	for _, p := range ms.Arena.OrderedPlanes() {
		if !ms.View.Camera.Contains(p.CurPos) || ms.ConcealsEnemy(p.BelongPlayer, p.CurPos.MX, p.CurPos.MY) {
			continue
		}

		pImg, pImgScale := planeResource(
			p.Name, ms.UI.GameOpts.Zoom, p.UsesSweptWings(),
		)
		pImgScale *= p.VisualScaleMultiplier()
		planeX, planeY := ms.CameraPosToScreen(p.CurPos)
		if !(p.IsHelicopter() && drawHelicopterPlane(screen, ms.UI.GameOpts.Zoom, p, planeX, planeY)) {
			// 俯视下滚转的机翼投影会缩短：急转时沿翼展压扁贴图，改平后回弹。
			bank := math.Abs(p.VisualBank())
			wingSquash := 1 - planeBankMaxWingSquash*math.Pow(bank, planeBankSquashExponent)
			drawImageCenteredSquashed(screen, pImg, planeX, planeY, p.CurRotation, pImgScale, wingSquash)
		}
		if ms.UI.DebugFlags.ShowHitBoxes {
			drawUnitHitBox(screen, ms, p)
		}

		// DEBUG: 如果启用了调试显示飞机 HP，则在飞机上部显示生命值
		if ms.UI.DebugFlags.ShowPlaneHP {
			// 格式：当前 HP / 总 HP（例如：85.0/100.0）
			hpText := fmt.Sprintf("%.1f/%.1f", p.CurHP, p.TotalHP)
			fontSize := float64(14) * ms.ZoomScale()
			// 计算文本位置（飞机图片上方居中）
			textWidth := float64(len(hpText)) * fontSize * 0.6 // 估算文本宽度
			posX := planeX - textWidth/2
			posY := planeY - float64(pImg.Bounds().Dy())*pImgScale/2 - 20*ms.ZoomScale()
			// 根据阵营选择颜色：友军绿色，敌军红色
			textColor := colorx.Green
			if p.BelongPlayer != ms.Player.CurPlayer {
				textColor = colorx.Red
			}
			d.drawText(screen, hpText, posX, posY, fontSize, font.Hang, textColor)
		}
	}
}

// 绘制消亡中的战机
func (d *Drawer) drawDestroyedPlanes(screen *ebiten.Image, ms *state.MissionState) {
	for _, p := range ms.Arena.DestroyedPlanes {
		if !ms.View.Camera.Contains(p.CurPos) || ms.ConcealsEnemy(p.BelongPlayer, p.CurPos.MX, p.CurPos.MY) {
			continue
		}

		pImg, pImgScale := planeResource(
			p.Name, ms.UI.GameOpts.Zoom, p.UsesSweptWings(),
		)
		planeX, planeY := ms.CameraPosToScreen(p.CurPos)
		drawImageCentered(screen, pImg, planeX, planeY, p.CurRotation, pImgScale)

		// 绘制爆炸效果，还会额外添加火焰+黑烟尾流来表现坠落拉烟效果
		explodeImg := textureImg.GetPlaneExplode(p.CurHP)
		drawImageCentered(screen, explodeImg, planeX, planeY, p.CurRotation, ms.ZoomScale())
	}
}

// drawBoosters 绘制被抛离、正在坠海的助推段。
func (d *Drawer) drawBoosters(screen *ebiten.Image, ms *state.MissionState) {
	for _, booster := range ms.Arena.Boosters {
		if !ms.View.Camera.ContainsMargin(booster.Pos, shotBulletViewMargin) ||
			ms.ConcealsEnemy(booster.BelongPlayer, booster.Pos.MX, booster.Pos.MY) {
			continue
		}
		x, y := ms.CameraPosToScreen(booster.Pos)
		drawImageCentered(screen, booster.Img(), x, y, booster.Rotation, ms.ZoomScale())
	}
}

// drawSubmarineDecoys 绘制现代潜艇释放的自航式声诱饵。
// 诱饵复用 324mm 鱼雷的小尺寸轮廓并染成醒目的琥珀色，让玩家能看清它从艇尾离开。
func (d *Drawer) drawSubmarineDecoys(screen *ebiten.Image, ms *state.MissionState) {
	for _, decoy := range ms.Arena.Decoys {
		if decoy == nil ||
			!ms.View.Camera.ContainsMargin(decoy.Pos, shotBulletViewMargin) ||
			ms.ConcealsEnemy(decoy.BelongPlayer, decoy.Pos.MX, decoy.Pos.MY) {
			continue
		}
		x, y := ms.CameraPosToScreen(decoy.Pos)
		drawImageCenteredColored(
			screen, decoy.Img(), x, y, decoy.Rotation, ms.ZoomScale(),
			1.0, 0.78, 0.28, 1.0,
		)
	}
}

const (
	// 炮弹贴图小于一格，外扩一格避免贴边被切掉。
	shotBulletViewMargin = 1
	// 激光贴图高 1000 像素，约 7.82 个地图格，沿射击方向整段伸出。
	laserViewMargin = 8
	// 伤害数字和地图标识都很小。
	markViewMargin = 1
)

// 绘制已发射的弹丸
func (d *Drawer) drawShotBullets(screen *ebiten.Image, ms *state.MissionState) {
	for _, b := range ms.Arena.ForwardingBullets {
		margin := shotBulletViewMargin
		if b.Type == objBullet.TypeLaser {
			margin = laserViewMargin
		}
		if !ms.View.Camera.ContainsMargin(b.CurPos, margin) ||
			ms.ConcealsEnemy(b.BelongPlayer, b.CurPos.MX, b.CurPos.MY) {
			continue
		}

		img := objBullet.GetImgOf(b)

		rotation := b.Rotation
		offsetX, offsetY := 0.0, 0.0
		// 分体导弹抛掉助推段后只剩前段：贴图裁到前段，绘制中心沿弹道前移，
		// 让弹头位置保持不变、弹尾缩短，否则整枚导弹会突然向前跳半截。
		if b.Type == objBullet.TypeMissile {
			ratio := b.MissileBodyRatio()
			img = b.MissileBodyImg()
			if ratio < 1 {
				fullH := float64(objBullet.GetImgOf(b).Bounds().Dy())
				shift := fullH * (1 - ratio) * ms.ZoomScale() / 2
				offsetX += shift * math.Sin(rotation*math.Pi/180)
				offsetY -= shift * math.Cos(rotation*math.Pi/180)
			}
		}
		// 激光弹丸：图片以中心旋转绘制，弹丸位置对应图片中心，
		// 导致一半光束向前（射击方向）、一半光束向后（反方向光线）。
		// 修复：将中心向射击方向前移 h/2，使图片尾部对齐弹丸，
		// 光束仅向射击正方向延伸。
		if b.Type == objBullet.TypeLaser {
			halfH := float64(img.Bounds().Dy()) * ms.ZoomScale() / 2.0
			offsetX = halfH * math.Sin(rotation*math.Pi/180)
			offsetY = -halfH * math.Cos(rotation*math.Pi/180)
		}
		x, y := ms.CameraPosToScreen(b.CurPos)
		drawImageCentered(screen, img, x+offsetX, y+offsetY, rotation, ms.ZoomScale())
	}
}
