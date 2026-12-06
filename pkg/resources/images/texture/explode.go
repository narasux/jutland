package texture

import (
	"fmt"
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/loader"
	"github.com/narasux/jutland/pkg/resources/images/utils"
)

const (
	// MaxShipExplodeState 最大爆炸图片状态
	MaxShipExplodeState = 60

	// MaxPlaneExplodeState 最大飞机爆炸图片状态
	MaxPlaneExplodeState = 39

	// MaxNuclearFireballState 核爆火球使用的序列帧数。完整播放 explo_2 的 0~32 帧，
	// 后段星芒作为火球收尾，由绘制层在最后 0.5 秒淡出。
	MaxNuclearFireballState = 33
)

var shipExplodeImgMap, planeExplodeImgMap, nuclearFireballImgMap map[int]*ebiten.Image

func init() {
	var err error
	var img *ebiten.Image

	log.Println("loading explode image resources...")

	// 加载战舰爆炸图片
	shipExplodeImgMap = map[int]*ebiten.Image{}
	for hp := 0; hp < MaxShipExplodeState; hp++ {
		// TODO explo_1 太亮太短，和整体画面不协调，暂不使用（命中闪光另用 effects/flash 合成）；
		// explo_2 的 0~32 帧用于核爆火球，后段星芒由绘制层淡出。
		imgPath := fmt.Sprintf("/textures/explode/explo_0_%d.png", hp)
		if img, err = loader.LoadImage(imgPath); err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
		shipExplodeImgMap[hp] = img
	}

	// 加载飞机爆炸图片
	planeExplodeImgMap = map[int]*ebiten.Image{}
	for hp := 0; hp < MaxPlaneExplodeState; hp++ {
		imgPath := fmt.Sprintf("/textures/explode/explo_3_%d.png", hp)
		if img, err = loader.LoadImage(imgPath); err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
		planeExplodeImgMap[hp] = img
	}

	// 加载核爆火球图片
	nuclearFireballImgMap = map[int]*ebiten.Image{}
	for hp := 0; hp < MaxNuclearFireballState; hp++ {
		imgPath := fmt.Sprintf("/textures/explode/explo_2_%d.png", hp)
		if img, err = loader.LoadImage(imgPath); err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
		nuclearFireballImgMap[hp] = img
	}

	// FIXME 飞机爆炸图片需要压缩成 1/4
	planeExplodeImgMap = utils.GenZoomImages(planeExplodeImgMap, 4)

	log.Println("explode image resources loaded")
}

// GetShipExplode 根据残留的生命值，获取爆炸图片
func GetShipExplode(curHp float64) *ebiten.Image {
	return shipExplodeImgMap[int(math.Floor(curHp))]
}

// 根据残留的生命值，获取飞机爆炸图片
func GetPlaneExplode(curHp float64) *ebiten.Image {
	return planeExplodeImgMap[int(math.Floor(curHp))]
}

// GetNuclearFireball 返回核爆火球序列帧；帧号越界时夹到有效范围。
func GetNuclearFireball(frame float64) *ebiten.Image {
	idx := int(math.Floor(frame))
	if idx < 0 {
		idx = 0
	}
	if idx >= MaxNuclearFireballState {
		idx = MaxNuclearFireballState - 1
	}
	return nuclearFireballImgMap[idx]
}
