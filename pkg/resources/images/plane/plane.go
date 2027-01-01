package ship

import (
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/yosuke-furukawa/json5/encoding/json5"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/loader"
	"github.com/narasux/jutland/pkg/resources/images/utils"
)

// 战机图片（各类缩放尺寸）
var (
	planeZoomImgMaps      map[int]map[string]*ebiten.Image
	planeSweptZoomImgMaps map[int]map[string]*ebiten.Image
	planeBodyZoomImgMaps  map[int]map[string]*ebiten.Image
	planeRotorZoomImgMaps map[int]map[string]*ebiten.Image
	planeOriginalImgMap   map[string]*ebiten.Image
	planeDisplayScaleMap  map[string]float64
)

// sweptPlaneImageSuffix 是可变后掠翼高速构型贴图的后缀；贴图与展开构型同目录，
// 文件名前缀仍是飞机 name，只作为运行时备选图，不单独算作一架飞机。
const sweptPlaneImageSuffix = "_swept"

type planeImageSize struct {
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
}

// Get 获取战机（顶部）图片
func Get(name string, zoom int) *ebiten.Image {
	if cache, ok := planeZoomImgMaps[zoom]; ok {
		return cache[name]
	}
	return planeZoomImgMaps[10][name]
}

// GetSwept 获取可变后掠翼高速构型贴图；没有独立贴图时返回 nil，由调用方回退到 Get。
func GetSwept(name string, zoom int) *ebiten.Image {
	if cache, ok := planeSweptZoomImgMaps[zoom]; ok {
		return cache[name]
	}
	return planeSweptZoomImgMaps[10][name]
}

// GetOriginal 获取未归一化尺寸的原始战机图片，用于图鉴等高清展示场景。
func GetOriginal(name string) *ebiten.Image {
	return planeOriginalImgMap[name]
}

// GetBody 获取去掉主旋翼叶片的机体层，与同名的整机顶视图共用画布和缩放档位。
// 没有拆件资源的普通固定翼返回 false，由调用方继续走原绘制路径。
func GetBody(name string, zoom int) (*ebiten.Image, bool) {
	if cache, ok := planeBodyZoomImgMaps[zoom]; ok {
		img, exists := cache[name]
		return img, exists
	}
	img, exists := planeBodyZoomImgMaps[10][name]
	return img, exists
}

// GetRotor 获取与机体同画布的主旋翼层；没有拆件资源时返回 nil，由调用方回退到程序化桨叶。
func GetRotor(name string, zoom int) *ebiten.Image {
	if cache, ok := planeRotorZoomImgMaps[zoom]; ok {
		return cache[name]
	}
	return planeRotorZoomImgMaps[10][name]
}

// GetDisplayScale 返回原始战机图片缩放到配置尺寸（10px/米）的比例。
func GetDisplayScale(name string) float64 {
	if scale, ok := planeDisplayScaleMap[name]; ok && scale > 0 {
		return scale
	}
	return 1
}

// planeTypes 战机图片的机型目录，与 planes.json5 的 type 取值一一对应。
// 新增机型时这里和资源目录要一起加，否则图鉴和绘制会取不到图片。
var planeTypes = []string{
	"fighter",
	"multirole",
	"dive_bomber",
	"level_bomber",
	"torpedo_bomber",
	"helicopter",
	"attacker",
	"scout",
	"other",
}

func init() {
	log.Println("loading plane image resources...")

	planeOriginalImgMap = map[string]*ebiten.Image{}
	planeDisplayScaleMap = map[string]float64{}
	basePlaneImgMap := map[string]*ebiten.Image{}
	baseSweptPlaneImgMap := map[string]*ebiten.Image{}
	loadPlaneImages(basePlaneImgMap, baseSweptPlaneImgMap, planeTypes)
	planeZoomImgMaps = map[int]map[string]*ebiten.Image{
		10: basePlaneImgMap,
		8:  utils.GenZoomImages(basePlaneImgMap, 1.25),
		4:  utils.GenZoomImages(basePlaneImgMap, 2.5),
		2:  utils.GenZoomImages(basePlaneImgMap, 5),
		1:  utils.GenZoomImages(basePlaneImgMap, 10),
	}
	planeSweptZoomImgMaps = map[int]map[string]*ebiten.Image{
		10: baseSweptPlaneImgMap,
		8:  utils.GenZoomImages(baseSweptPlaneImgMap, 1.25),
		4:  utils.GenZoomImages(baseSweptPlaneImgMap, 2.5),
		2:  utils.GenZoomImages(baseSweptPlaneImgMap, 5),
		1:  utils.GenZoomImages(baseSweptPlaneImgMap, 10),
	}
	planeBodyZoomImgMaps = loadPlanePartImages(basePlaneImgMap, "body")
	planeRotorZoomImgMaps = loadPlanePartImages(basePlaneImgMap, "rotor")

	log.Println("plane image resources loaded")
}

// loadPlanePartImages 加载可选的直升机拆件层（helicopter/parts/<name>_<part>.png）。
// 拆件必须与整机顶视图使用同一显示缩放并规整到完全相同的画布尺寸，运行时按
// 该画布上的归一化位置叠加。普通固定翼没有拆件，不报错也不增加内存。
func loadPlanePartImages(
	basePlaneImgMap map[string]*ebiten.Image,
	part string,
) map[int]map[string]*ebiten.Image {
	basePartImgMap := map[string]*ebiten.Image{}
	for name, full := range basePlaneImgMap {
		imgPath := fmt.Sprintf("/planes/helicopter/parts/%s_%s.png", name, part)
		img, err := loader.LoadImage(imgPath)
		if err != nil {
			continue
		}
		partImg := normalizePlaneImageSize(img, planeDisplayScaleMap[name])
		wantWidth, wantHeight := full.Bounds().Dx(), full.Bounds().Dy()
		if partImg.Bounds().Dx() != wantWidth || partImg.Bounds().Dy() != wantHeight {
			opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
			opts.GeoM.Scale(
				float64(wantWidth)/float64(partImg.Bounds().Dx()),
				float64(wantHeight)/float64(partImg.Bounds().Dy()),
			)
			resized := ebiten.NewImage(wantWidth, wantHeight)
			resized.DrawImage(partImg, opts)
			partImg = resized
		}
		basePartImgMap[name] = partImg
	}
	zoomMaps := map[int]map[string]*ebiten.Image{10: basePartImgMap}
	if len(basePartImgMap) == 0 {
		return zoomMaps
	}
	for zoom, factor := range map[int]float64{8: 1.25, 4: 2.5, 2: 5, 1: 10} {
		zoomMaps[zoom] = utils.GenZoomImages(basePartImgMap, factor)
	}
	return zoomMaps
}

func loadPlaneImages(
	cache, sweptCache map[string]*ebiten.Image, planeTypes []string,
) {
	sizeByName := loadConfiguredPlaneImageSizes()
	for _, planeType := range planeTypes {
		entries, err := os.ReadDir(filepath.Join(config.ImgResBaseDir, "planes", planeType))
		if err != nil {
			log.Fatal(err)
		}
		for _, entry := range entries {
			// 限制原始图片必须是 PNG 格式
			if !strings.HasSuffix(entry.Name(), ".png") {
				continue
			}
			imgPath := fmt.Sprintf("/planes/%s/%s", planeType, entry.Name())
			shipImg, loadImgErr := loader.LoadImage(imgPath)
			if loadImgErr != nil {
				log.Fatalf("missing %s: %s", imgPath, loadImgErr)
			}
			name := strings.TrimSuffix(entry.Name(), ".png")
			targetCache := cache
			isSwept := strings.HasSuffix(name, sweptPlaneImageSuffix)
			if isSwept {
				name = strings.TrimSuffix(name, sweptPlaneImageSuffix)
				targetCache = sweptCache
			}
			displayScale := configuredPlaneDisplayScale(name, shipImg, sizeByName)
			targetCache[name] = normalizePlaneImageSize(shipImg, displayScale)
			if !isSwept {
				planeOriginalImgMap[name] = shipImg
				planeDisplayScaleMap[name] = displayScale
			}
		}
	}
}

func loadConfiguredPlaneImageSizes() map[string]planeImageSize {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "planes.json5"))
	if err != nil {
		log.Fatal("failed to open planes.json5 for plane image sizing: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)
	var planes []struct {
		Name   string  `json:"name"`
		Length float64 `json:"length"`
		Width  float64 `json:"width"`
	}
	if err = json5.Unmarshal(bytes, &planes); err != nil {
		log.Fatal("failed to unmarshal planes.json5 for plane image sizing: ", err)
	}

	sizeByName := make(map[string]planeImageSize, len(planes))
	for _, plane := range planes {
		sizeByName[plane.Name] = planeImageSize{Length: plane.Length, Width: plane.Width}
	}
	return sizeByName
}

func configuredPlaneDisplayScale(name string, img *ebiten.Image, sizeByName map[string]planeImageSize) float64 {
	size, ok := sizeByName[name]
	if !ok || size.Length <= 0 || size.Width <= 0 {
		return 1
	}

	targetW := int(math.Round(size.Width * 10))
	targetH := int(math.Round(size.Length * 10))
	if targetW <= 0 || targetH <= 0 {
		return 1
	}

	return min(
		float64(targetW)/float64(img.Bounds().Dx()),
		float64(targetH)/float64(img.Bounds().Dy()),
	)
}

func normalizePlaneImageSize(img *ebiten.Image, displayScale float64) *ebiten.Image {
	if displayScale <= 0 || displayScale >= 1 {
		return img
	}

	targetW := int(math.Round(float64(img.Bounds().Dx()) * displayScale))
	targetH := int(math.Round(float64(img.Bounds().Dy()) * displayScale))
	if targetW <= 0 || targetH <= 0 {
		return img
	}

	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Scale(displayScale, displayScale)
	normalized := ebiten.NewImage(targetW, targetH)
	normalized.DrawImage(img, opts)
	return normalized
}
