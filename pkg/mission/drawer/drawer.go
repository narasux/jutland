package drawer

import (
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/mission/hacker"
	md "github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/state"
	abbrMapImg "github.com/narasux/jutland/pkg/resources/images/abbrmap"
	mapBlockImg "github.com/narasux/jutland/pkg/resources/images/mapblock"
	"github.com/narasux/jutland/pkg/utils/layout"
)

// Drawer 任务运行中图像绘制器
type Drawer struct {
	mission string
	abbrMap *ebiten.Image
	fog     FogImageCache
	// sonarPulseStart 按住 V 首帧的开始时间，供声呐覆盖层的周期波纹计时。
	sonarPulseStart time.Time
	// 详情页击杀筛选结果缓存；战报打开期间日志不变，避免每帧重新过滤。
	eventLogCache struct {
		ms      *state.MissionState
		filter  state.BattleReportEventFilter
		version uint64
		log     []state.BattleLogEntry
	}
}

// NewDrawer ...
func NewDrawer(mission string) *Drawer {
	missionMD := md.Get(mission)
	if err := mapBlockImg.SceneBlockCache.Init(missionMD.MapCfg); err != nil {
		log.Fatal("failed to load map scene blocks: ", err)
	}

	misLayout := layout.NewScreenLayout()
	abbrMap := abbrMapImg.NewComposite(
		missionMD.MapCfg.Source,
		missionMD.MapCfg.Width,
		missionMD.MapCfg.Height,
		misLayout.Height,
	)

	return &Drawer{mission: mission, abbrMap: abbrMap}
}

// AbbrMapSize 返回全屏缩略地图的实际绘制尺寸（宽, 高），
// 供点击换算与绘制使用同一尺寸，保证非正方形地图（如珍珠港 128x192）点击位置准确。
func (d *Drawer) AbbrMapSize() (int, int) {
	return d.abbrMap.Bounds().Dx(), d.abbrMap.Bounds().Dy()
}

// Draw 绘制任务关卡图像
func (d *Drawer) Draw(
	screen *ebiten.Image,
	misState *state.MissionState,
	terminal *hacker.Terminal,
) {
	switch misState.Core.MissionStatus {
	case state.MissionInTerminal:
		// 绘制终端模式，不需要绘制其他对象
		d.drawTerminal(screen, misState, terminal)
	case state.MissionInMap:
		// 全屏展示地图模式，不需要绘制地图外的对象
		d.drawAbbreviationMap(screen, misState)
	case state.MissionInBuilding:
		// 全屏展示增援点模式，不需要绘制其他对象
		d.drawBuildingInterface(screen, misState)
	default:
		// 相机视野
		d.drawCameraView(screen, misState)
		d.drawFog(screen, misState)
		// 地图元素
		d.drawBuildingsInCamera(screen, misState)
		d.drawObjectTrails(screen, misState)
		d.drawSubmarineDiveRipples(screen, misState)
		d.drawSubmarineDiveBubbles(screen, misState)
		d.drawExplosions(screen, misState)
		d.drawHospitalShipHealRange(screen, misState)
		d.drawSonarRanges(screen, misState)
		d.drawBattleShips(screen, misState)
		d.drawDestroyedShips(screen, misState)
		// 导弹和助推段画在舰体之上，否则从垂发出管时会被舰体完全盖住，
		// 看起来像从船底冒出来；飞机仍在导弹之上，保持空袭目标的可见性。
		d.drawShotBullets(screen, misState)
		d.drawSubmarineDecoys(screen, misState)
		d.drawBoosters(screen, misState)
		d.drawFlyingPlanes(screen, misState)
		d.drawDestroyedPlanes(screen, misState)
		// 命中火球压在舰船之上，否则会被舰体完全遮住
		d.drawExplosionsOverShips(screen, misState)
		// 用户行为
		d.drawArrowOnMapWhenHover(screen, misState)
		d.drawSelectedArea(screen, misState)
		d.drawMarks(screen, misState)
		d.drawRallyLine(screen, misState)
		d.drawPauseOverlay(screen, misState)
		d.drawAITakeoverBadge(screen, misState)
		// 调试信息
		d.drawDebugPrint(screen, misState)
	}
}

func (d *Drawer) genDefaultDrawImageOptions() *ebiten.DrawImageOptions {
	return &ebiten.DrawImageOptions{
		// 线性过滤：通过计算周围像素的加权平均值来进行插值，可使得边缘 & 色彩转换更加自然
		Filter: ebiten.FilterLinear,
	}
}
