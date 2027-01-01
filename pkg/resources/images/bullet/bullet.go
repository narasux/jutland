package bullet

import (
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/loader"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/ebutil"
)

// shellDiameters 支持的炮弹口径列表
var shellDiameters = []int{
	1024, 510, 508, 500, 460, 457, 456, 410, 406, 381, 380, 356, 343, 340, 330, 320, 305,
	283, 280, 254, 253, 250, 220, 203, 200, 180, 178, 155, 152, 150, 140, 139, 135, 133, 130, 127,
	120, 114, 105, 102, 100, 90, 88, 76, 75, 65, 57, 47, 45, 40, 37, 30, 28, 25, 23, 20,
	13, 8, 1,
}

// shells 炮弹图片映射表
var shells = make(map[int]*ebiten.Image)

// torpedoes 鱼雷图片映射表（Key: 型号名或口径数字，如 Mk48 / 533）
var torpedoes = make(map[string]*ebiten.Image)

// bombDiameters 支持的炸弹直径列表
var bombDiameters = []int{1100, 852, 850, 800, 660, 610, 470, 450, 380, 360, 350, 280, 250, 220, 200, 70}

// bombs 炸弹图片映射表
var bombs = make(map[int]*ebiten.Image)

// depthChargeDiameters 支持的深水炸弹/反潜火箭弹体列表（30 = 刺猬弹，240 = 87式反潜火箭，250 = 65 式反潜火箭）
var depthChargeDiameters = []int{30, 200, 240, 250, 300}

// depthCharges 深水炸弹图片映射表
var depthCharges = make(map[int]*ebiten.Image)

// rocketDiameters 支持的火箭弹直径列表
var rocketDiameters = []int{55, 70, 82, 100, 120, 122, 127, 132, 200}

// rockets 火箭弹图片映射表
var rockets = make(map[int]*ebiten.Image)

// missiles 导弹图片映射表（Key: 型号名，即弹药 name 的最后一段，如 RIM-2D）
// 导弹外形每个型号都不同，不能像炮弹 / 鱼雷那样按口径共用贴图。
var missiles = make(map[string]*ebiten.Image)

// init 预加载弹药图片资源
func init() {
	// 加载炮弹图片（图片尺寸是实际显示的4倍，加载时按1/4缩放）
	for _, diameter := range shellDiameters {
		path := fmt.Sprintf("/bullets/shells/%d.png", diameter)
		img, err := loader.LoadImage(path)
		if err != nil {
			log.Fatalf("missing %s: %s", path, err)
		}
		// 缩放到原图的 1/4
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(0.25, 0.25)
		width := max(1, img.Bounds().Dx()/4)
		height := max(1, img.Bounds().Dy()/4)
		zoomImg := ebiten.NewImage(width, height)
		zoomImg.DrawImage(img, opts)
		shells[diameter] = zoomImg
	}

	// 加载鱼雷图片：目录内每个 PNG 以文件名（不含扩展名）为键，
	// Mk48.png 供具名鱼雷使用，533.png 保留为口径回退贴图。
	loadTorpedoImages()

	// 加载炸弹图片（图片尺寸是实际显示的4倍，加载时按1/4缩放）
	for _, diameter := range bombDiameters {
		path := fmt.Sprintf("/bullets/bombs/%d.png", diameter)
		img, err := loader.LoadImage(path)
		if err != nil {
			log.Fatalf("missing %s: %s", path, err)
		}
		// 缩放到原图的 1/4
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(0.25, 0.25)
		zoomImg := ebiten.NewImage(img.Bounds().Dx()/4, img.Bounds().Dy()/4)
		zoomImg.DrawImage(img, opts)
		bombs[diameter] = zoomImg
	}

	// 加载深水炸弹图片（图片尺寸是实际显示的4倍）
	for _, diameter := range depthChargeDiameters {
		path := fmt.Sprintf("/bullets/depth_charges/%d.png", diameter)
		img, err := loader.LoadImage(path)
		if err != nil {
			log.Fatalf("missing %s: %s", path, err)
		}
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(0.25, 0.25)
		zoomImg := ebiten.NewImage(img.Bounds().Dx()/4, img.Bounds().Dy()/4)
		zoomImg.DrawImage(img, opts)
		depthCharges[diameter] = zoomImg
	}

	// 加载火箭弹图片（由 TGA 预先转换为透明底 PNG，加载时按1/4缩放）
	for _, diameter := range rocketDiameters {
		path := fmt.Sprintf("/bullets/rockets/%d.png", diameter)
		img, err := loader.LoadImage(path)
		if err != nil {
			log.Fatalf("missing %s: %s", path, err)
		}
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(0.25, 0.25)
		zoomImg := ebiten.NewImage(img.Bounds().Dx()/4, img.Bounds().Dy()/4)
		zoomImg.DrawImage(img, opts)
		rockets[diameter] = zoomImg
	}

	// 加载导弹图片：目录内每个 PNG 以文件名（不含扩展名）为型号键，
	// 例如 bullets/missiles/RIM-2D.png -> RIM-2D。新增型号只需放图，不用改代码。
	loadMissileImages()
}

// loadMissileImages 扫描导弹贴图目录；透明底 PNG 按 1/4 缩放，与炮弹 / 火箭弹同档。
func loadMissileImages() {
	dir := filepath.Join(config.ImgResBaseDir, "bullets", "missiles")
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Fatalf("failed to read missile image dir %s: %s", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".png") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".png")
		imgPath := fmt.Sprintf("/bullets/missiles/%s", entry.Name())
		img, err := loader.LoadImage(imgPath)
		if err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(0.25, 0.25)
		zoomImg := ebiten.NewImage(img.Bounds().Dx()/4, img.Bounds().Dy()/4)
		zoomImg.DrawImage(img, opts)
		missiles[name] = zoomImg
	}
}

// loadTorpedoImages 扫描鱼雷贴图目录。鱼雷缓存尺寸沿用原图的 1/5；
// 324mm 原图只有 9px 宽，/5 后只剩 1px，对这类过细贴图改为按至少 3px 宽等比缩放。
func loadTorpedoImages() {
	dir := filepath.Join(config.ImgResBaseDir, "bullets", "torpedoes")
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Fatalf("failed to read torpedo image dir %s: %s", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".png") {
			continue
		}
		key := strings.TrimSuffix(entry.Name(), ".png")
		imgPath := fmt.Sprintf("/bullets/torpedoes/%s", entry.Name())
		img, err := loader.LoadImage(imgPath)
		if err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(0.25, 0.25)
		width, height := img.Bounds().Dx()/5, img.Bounds().Dy()/5
		if width < 3 {
			scale := 3.0 / float64(img.Bounds().Dx())
			opts.GeoM.Reset()
			opts.GeoM.Scale(scale, scale)
			width = 3
			height = max(1, int(float64(img.Bounds().Dy())*scale))
		}
		zoomImg := ebiten.NewImage(width, height)
		zoomImg.DrawImage(img, opts)
		torpedoes[key] = zoomImg
	}
}

var laser50 = ebutil.NewImageWithColor(2, 1000, colorx.Green)

var NotFount = ebutil.NewImageWithColor(10, 20, colorx.Red)

// GetShell 获取炮弹弹药图片
func GetShell(diameter int) *ebiten.Image {
	if img, ok := shells[diameter]; ok {
		return img
	}
	// 找不到就暴露出来
	return NotFount
}

// GetTorpedo 获取鱼雷弹药图片；优先按弹药型号取图，缺失时回退到口径贴图。
func GetTorpedo(name string, diameter int) *ebiten.Image {
	if name != "" {
		if img, ok := torpedoes[path.Base(name)]; ok {
			return img
		}
	}
	if img, ok := torpedoes[fmt.Sprintf("%d", diameter)]; ok {
		return img
	}
	// 找不到就暴露出来
	return NotFount
}

// GetBomb 获取炸弹弹药图片
func GetBomb(diameter int) *ebiten.Image {
	if img, ok := bombs[diameter]; ok {
		return img
	}
	// 找不到就暴露出来
	return NotFount
}

// GetDepthCharge 获取深水炸弹图片
func GetDepthCharge(diameter int) *ebiten.Image {
	if img, ok := depthCharges[diameter]; ok {
		return img
	}
	// 找不到就暴露出来
	return NotFount
}

// GetRocket 获取火箭弹图片
func GetRocket(diameter int) *ebiten.Image {
	if img, ok := rockets[diameter]; ok {
		return img
	}
	// 找不到就暴露出来
	return NotFount
}

// GetMissile 按导弹型号名获取图片；传入完整弹药名时取最后一段（如 US/MSL/1962/RIM-2D -> RIM-2D）。
func GetMissile(name string) *ebiten.Image {
	if img, ok := missiles[path.Base(name)]; ok {
		return img
	}
	// 找不到就暴露出来
	return NotFount
}

// GetLaser 获取镭射弹药图片
func GetLaser(diameter int) *ebiten.Image {
	switch diameter {
	case 50:
		return laser50
	}
	// 找不到就暴露出来
	return NotFount
}
