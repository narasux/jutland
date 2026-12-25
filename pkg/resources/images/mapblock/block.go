package mapblock

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"image"
	"log"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/pkg/errors"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/loader"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

const (
	// 海洋地图块数量
	seaBlockCount = 7
	// 深海地图块数量
	deepSeaBlockCount = 3
)

var (
	blocks     map[string]*ebiten.Image
	zoomBlocks map[int]map[string]*ebiten.Image
)

// supportedZooms 是地图块缓存支持的主战场缩放档位。
var supportedZooms = []int{1, 2, 4, 8, 16}

func init() {
	var err error

	log.Println("loading map block image resources...")

	blocks = make(map[string]*ebiten.Image)

	// 海洋地图块（浅海）
	for i := 0; i < seaBlockCount; i++ {
		imgName := fmt.Sprintf("%d_%d", constants.MapBlockSize, i)
		imgPath := fmt.Sprintf("/map/blocks/sea/%s.png", imgName)
		if blocks["sea_"+imgName], err = loader.LoadImage(imgPath); err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
	}

	// 深海地图块（浅海）
	for i := 0; i < deepSeaBlockCount; i++ {
		imgName := fmt.Sprintf("%d_%d", constants.MapBlockSize, i)
		imgPath := fmt.Sprintf("/map/blocks/deep_sea/%s.png", imgName)
		if blocks["deep_sea_"+imgName], err = loader.LoadImage(imgPath); err != nil {
			log.Fatalf("missing %s: %s", imgPath, err)
		}
	}

	// 空白地图块
	imgPath := "/map/blocks/common/white.png"
	if blocks["blank"], err = loader.LoadImage(imgPath); err != nil {
		log.Fatalf("missing %s: %s", imgPath, err)
	}
	// S 符号块（调试用）
	imgPath = "/map/blocks/common/char_s.png"
	if blocks["char_s"], err = loader.LoadImage(imgPath); err != nil {
		log.Fatalf("missing %s: %s", imgPath, err)
	}
	// C 符号块（调试用）
	imgPath = "/map/blocks/common/char_c.png"
	if blocks["char_c"], err = loader.LoadImage(imgPath); err != nil {
		log.Fatalf("missing %s: %s", imgPath, err)
	}

	zoomBlocks = genZoomBlockMap(blocks)
	indexWaterImages()

	log.Println("map block image resources loaded")
}

var (
	seaByZoom     = map[int][seaBlockCount]*ebiten.Image{}
	deepSeaByZoom = map[int][deepSeaBlockCount]*ebiten.Image{}
)

// indexWaterImages 把浅海、深海按缩放档放进下标，绘制时不再拼图片名。
func indexWaterImages() {
	for _, zoom := range supportedZooms {
		var sea [seaBlockCount]*ebiten.Image
		var deep [deepSeaBlockCount]*ebiten.Image
		for i := 0; i < seaBlockCount; i++ {
			key := fmt.Sprintf("sea_%d_%d", constants.MapBlockSize, i)
			sea[i] = zoomBlocks[zoom][key]
			if sea[i] == nil {
				log.Fatalf("missing zoomed sea block %s at zoom %d", key, zoom)
			}
		}
		for i := 0; i < deepSeaBlockCount; i++ {
			key := fmt.Sprintf("deep_sea_%d_%d", constants.MapBlockSize, i)
			deep[i] = zoomBlocks[zoom][key]
			if deep[i] == nil {
				log.Fatalf("missing zoomed deep sea block %s at zoom %d", key, zoom)
			}
		}
		seaByZoom[zoom] = sea
		deepSeaByZoom[zoom] = deep
	}
}

type sceneBlockCache struct {
	mapName       string
	data          map[uint64]*ebiten.Image
	zoomData      map[int]map[uint64]*ebiten.Image
	prewarmJobs   []sceneBlockPrewarmJob
	prewarmQueued map[uint64]bool
	waterVariants []byte
	variantWidth  int
	variantHeight int
}

type sceneBlockPrewarmJob struct {
	x, y int
	zoom int
}

// DrawBlock 是地图块绘制层，Scale 用于缺少预热缓存时临时缩放原始场景块。
type DrawBlock struct {
	Image *ebiten.Image
	Scale float64
}

// SceneBlockCache 场景地图块缓存
var SceneBlockCache = sceneBlockCache{}

// Init 加载地图贴图数据
// 注：不要使用 ebiten.Image.SubImage() 来裁剪图片，有性能问题
func (c *sceneBlockCache) Init(cfg *mapcfg.MapCfg) error {
	// 避免重复加载
	if c.mapName == cfg.Name {
		log.Println("reuse scene blocks cache of map", cfg.Name)
		return nil
	}
	c.mapName = cfg.Name
	// 丢弃上一个关卡的地图贴图数据
	c.data = map[uint64]*ebiten.Image{}
	c.zoomData = map[int]map[uint64]*ebiten.Image{}
	c.prewarmJobs = nil
	c.prewarmQueued = map[uint64]bool{}
	c.initWaterVariants(cfg.Width, cfg.Height)

	imgPath := fmt.Sprintf("/map/abbrs/%s.png", cfg.Source)
	imgData, err := os.ReadFile(config.ImgResBaseDir + imgPath)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(bytes.NewReader(imgData))
	if err != nil {
		return err
	}
	missionImg, ok := img.(*image.NRGBA)
	if !ok {
		return errors.New("mission map image isn't image.NRGBA type")
	}

	imgWidth, imgHeight := missionImg.Bounds().Dx(), missionImg.Bounds().Dy()
	if imgWidth%cfg.Width != 0 || imgHeight%cfg.Height != 0 {
		return fmt.Errorf(
			"mission map image size %dx%d is not divisible by map grid %dx%d",
			imgWidth, imgHeight, cfg.Width, cfg.Height,
		)
	}
	blockSize := imgWidth / cfg.Width
	if imgHeight/cfg.Height != blockSize {
		return fmt.Errorf("mission map image cells are not square: %dx%d", imgWidth/cfg.Width, imgHeight/cfg.Height)
	}
	for x := 0; x < cfg.Width; x++ {
		for y := 0; y < cfg.Height; y++ {
			// 纯海洋（不含浅滩）不需要贴图，可以跳过
			chr := cfg.Map.Get(x, y)
			if chr == mapcfg.ChrSea || chr == mapcfg.ChrDeepSea {
				continue
			}
			topLeftX, topLeftY := x*blockSize, y*blockSize
			cropRect := image.Rect(topLeftX, topLeftY, topLeftX+blockSize, topLeftY+blockSize)
			subImg := missionImg.SubImage(cropRect)
			// 计算缩放比例
			scaleX := float64(constants.MapBlockSize) / float64(blockSize)
			scaleY := float64(constants.MapBlockSize) / float64(blockSize)
			// 生成地图块
			blockImg := ebiten.NewImage(constants.MapBlockSize, constants.MapBlockSize)
			opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
			opts.GeoM.Scale(scaleX, scaleY)
			blockImg.DrawImage(ebiten.NewImageFromImage(subImg), opts)

			c.data[cellKey(x, y)] = blockImg
		}
	}
	log.Printf("mission %s map scene blocks loaded, total size: %d\n", cfg.Name, len(c.data))
	return nil
}

// Get 根据坐标获取地图块
func (c *sceneBlockCache) Get(x, y int) *ebiten.Image {
	return c.data[cellKey(x, y)]
}

// GetZoom 根据坐标和缩放档位获取已缓存的场景地图块
func (c *sceneBlockCache) GetZoom(x, y int, zoom int) *ebiten.Image {
	zoom = normalizeZoom(zoom)

	zoomMap := c.zoomData[zoom]
	if zoomMap == nil {
		return nil
	}
	return zoomMap[cellKey(x, y)]
}

// GetZoomDrawBlock 获取场景地图块绘制层；缓存未就绪时返回原始图和临时缩放比例。
func (c *sceneBlockCache) GetZoomDrawBlock(x, y int, zoom int) DrawBlock {
	zoom = normalizeZoom(zoom)
	if img := c.GetZoom(x, y, zoom); img != nil {
		return DrawBlock{Image: img, Scale: 1}
	}
	baseImg := c.Get(x, y)
	if baseImg == nil {
		return DrawBlock{}
	}
	return DrawBlock{
		Image: baseImg,
		Scale: float64(zoomedBlockSize(zoom)+1) / float64(constants.MapBlockSize),
	}
}

// SchedulePrewarmAround 把相机附近的场景地图块加入预热队列；已缓存或已排队的块会被跳过。
func (c *sceneBlockCache) SchedulePrewarmAround(minX, minY, width, height int, zooms []int, margin int) {
	if c.zoomData == nil {
		c.zoomData = map[int]map[uint64]*ebiten.Image{}
	}
	if c.prewarmQueued == nil {
		c.prewarmQueued = map[uint64]bool{}
	}
	for _, zoom := range zooms {
		zoom = normalizeZoom(zoom)
		zoomMap := c.zoomData[zoom]
		if zoomMap == nil {
			zoomMap = map[uint64]*ebiten.Image{}
			c.zoomData[zoom] = zoomMap
		}
		for x := minX - margin; x <= minX+width+margin; x++ {
			for y := minY - margin; y <= minY+height+margin; y++ {
				key := cellKey(x, y)
				if c.data[key] == nil || zoomMap[key] != nil {
					continue
				}
				queued := queueKey(x, y, zoom)
				if c.prewarmQueued[queued] {
					continue
				}
				c.prewarmQueued[queued] = true
				c.prewarmJobs = append(c.prewarmJobs, sceneBlockPrewarmJob{x: x, y: y, zoom: zoom})
			}
		}
	}
}

// HasMissingAround 判断相机附近是否仍有指定 zoom 的场景地图块缓存缺口。
func (c *sceneBlockCache) HasMissingAround(minX, minY, width, height int, zoom int, margin int) bool {
	zoom = normalizeZoom(zoom)
	zoomMap := c.zoomData[zoom]
	if zoomMap == nil {
		return true
	}
	for x := minX - margin; x <= minX+width+margin; x++ {
		for y := minY - margin; y <= minY+height+margin; y++ {
			key := cellKey(x, y)
			if c.data[key] != nil && zoomMap[key] == nil {
				return true
			}
		}
	}
	return false
}

// ResetPrewarmQueue 丢弃待预热队列里不属于 keepZooms 的任务。
// 缩放变更后旧档位的排队任务已无意义；但相邻档预热排进来的当前档位任务
// 是现成成果，全部清空会让"首次缩放"总是从冷缓存开始。
func (c *sceneBlockCache) ResetPrewarmQueue(keepZooms ...int) {
	keep := make(map[int]bool, len(keepZooms))
	for _, zoom := range keepZooms {
		keep[normalizeZoom(zoom)] = true
	}
	kept := c.prewarmJobs[:0]
	for _, job := range c.prewarmJobs {
		if keep[job.zoom] {
			kept = append(kept, job)
			continue
		}
		delete(c.prewarmQueued, queueKey(job.x, job.y, job.zoom))
	}
	c.prewarmJobs = kept
}

// PrewarmQueueLen 返回还没生成缩放缓存的任务数。
func (c *sceneBlockCache) PrewarmQueueLen() int {
	return len(c.prewarmJobs)
}

// Clear 丢掉当前关卡的陆地块、海面变体和预热队列。
func (c *sceneBlockCache) Clear() {
	*c = sceneBlockCache{}
}

// PutBaseBlock 放入一块陆地原图，测试用来制造尚未预热的缺口。
func (c *sceneBlockCache) PutBaseBlock(x, y int, img *ebiten.Image) {
	if c.data == nil {
		c.data = map[uint64]*ebiten.Image{}
	}
	c.data[cellKey(x, y)] = img
}

// StepPrewarm 按张数、像素面积和时间片生成场景地图块缩放缓存，避免在单帧集中创建过多图片。
// 张数预算限制低倍档的贴图数量；像素预算限制高倍档的大贴图总面积，防止单拍上传过多纹理。
// 时间片兜底纹理创建变慢的场景（如显存压力较大时），不让单帧开销失控。
// 返回本次实际生成的贴图张数和像素面积，调用方可以跨当前/相邻视野共享剩余预算。
func (c *sceneBlockCache) StepPrewarm(budget, pixelBudget int, timeSlice time.Duration) (int, int) {
	deadline := time.Now().Add(timeSlice)
	processed := 0
	pixelsUsed := 0
	for budget > 0 && len(c.prewarmJobs) > 0 {
		job := c.prewarmJobs[0]
		cell := cellKey(job.x, job.y)
		baseImg := c.data[cell]
		if baseImg == nil {
			c.dropPrewarmJob()
			continue
		}
		zoomMap := c.zoomData[job.zoom]
		if zoomMap != nil && zoomMap[cell] != nil {
			c.dropPrewarmJob()
			continue
		}

		cost := prewarmTilePixels(job.zoom)
		if processed > 0 && pixelBudget > 0 && pixelsUsed+cost > pixelBudget {
			break
		}
		c.dropPrewarmJob()
		if zoomMap == nil {
			zoomMap = map[uint64]*ebiten.Image{}
			c.zoomData[job.zoom] = zoomMap
		}
		zoomMap[cell] = genZoomBlock(baseImg, job.zoom)
		budget--
		processed++
		pixelsUsed += cost
		if time.Now().After(deadline) {
			break
		}
	}
	return processed, pixelsUsed
}

// dropPrewarmJob 弹出队首任务并解除排队标记。
func (c *sceneBlockCache) dropPrewarmJob() {
	job := c.prewarmJobs[0]
	c.prewarmJobs = c.prewarmJobs[1:]
	delete(c.prewarmQueued, queueKey(job.x, job.y, job.zoom))
}

// prewarmTilePixels 返回指定档位生成一张缓存图所占的像素面积（含 1px 边缘）。
func prewarmTilePixels(zoom int) int {
	size := zoomedBlockSize(zoom) + 1
	return size * size
}

// cellKey 把坐标收成整数。x、y 各占 32 位，负坐标不会和正坐标撞在一起。
func cellKey(x, y int) uint64 {
	return uint64(uint32(int32(x)))<<32 | uint64(uint32(int32(y)))
}

// queueKey 高 8 位是缩放档，x、y 各占 28 位。地图和视野外扩都在这个范围里。
func queueKey(x, y, zoom int) uint64 {
	const coordMask = (uint64(1) << 28) - 1
	return uint64(uint8(zoom))<<56 |
		(uint64(uint32(int32(x)))&coordMask)<<28 |
		(uint64(uint32(int32(y))) & coordMask)
}

// waterVariantByte 是海面花纹用的那一字节，算法和原来每帧现算的 MD5 相同。
func waterVariantByte(x, y int) byte {
	hash := md5.Sum([]byte(fmt.Sprintf("%d:%d", x, y)))
	return hash[0]
}

func (c *sceneBlockCache) initWaterVariants(width, height int) {
	if width <= 0 || height <= 0 {
		c.waterVariants = nil
		c.variantWidth = 0
		c.variantHeight = 0
		return
	}
	variants := make([]byte, width*height)
	for y := 0; y < height; y++ {
		row := y * width
		for x := 0; x < width; x++ {
			variants[row+x] = waterVariantByte(x, y)
		}
	}
	c.waterVariants = variants
	c.variantWidth = width
	c.variantHeight = height
}

func (c *sceneBlockCache) waterVariant(x, y int) byte {
	if c.waterVariants == nil || x < 0 || y < 0 || x >= c.variantWidth || y >= c.variantHeight {
		return waterVariantByte(x, y)
	}
	return c.waterVariants[y*c.variantWidth+x]
}

func seaDrawImage(x, y, zoom int) *ebiten.Image {
	zoom = normalizeZoom(zoom)
	index := int(SceneBlockCache.waterVariant(x, y)) % seaBlockCount
	return seaByZoom[zoom][index]
}

func deepSeaDrawImage(x, y, zoom int) *ebiten.Image {
	zoom = normalizeZoom(zoom)
	index := int(SceneBlockCache.waterVariant(x, y)) % deepSeaBlockCount
	return deepSeaByZoom[zoom][index]
}

// GetByCharAndPos 根据指定字符 & 坐标，获取地图块资源
func GetByCharAndPos(c rune, x, y int) []*ebiten.Image {
	return GetByCharAndPosZoom(c, x, y, 4)
}

// GetByCharAndPosZoom 根据指定字符、坐标和缩放档位获取地图块资源
func GetByCharAndPosZoom(c rune, x, y int, zoom int) []*ebiten.Image {
	zoom = normalizeZoom(zoom)

	posBlocks := []*ebiten.Image{}
	// 字符映射关系：. 浅海 O 深海 L 陆地
	switch c {
	case mapcfg.ChrSea:
		posBlocks = append(posBlocks, seaDrawImage(x, y, zoom))
	case mapcfg.ChrDeepSea:
		posBlocks = append(posBlocks, deepSeaDrawImage(x, y, zoom))
	case mapcfg.ChrLand:
		posBlocks = append(posBlocks, SceneBlockCache.GetZoom(x, y, zoom))
	case mapcfg.ChrShallow:
		fallthrough
	case mapcfg.ChrCoast:
		// 浅滩/海岸需要现有海洋贴图，再贴陆地/沙滩贴图
		posBlocks = append(posBlocks, seaDrawImage(x, y, zoom), SceneBlockCache.GetZoom(x, y, zoom))
	}

	return posBlocks
}

// GetDrawBlocksByCharAndPosZoom 根据指定字符、坐标和缩放档位获取可绘制地图块层。
func GetDrawBlocksByCharAndPosZoom(c rune, x, y int, zoom int) []DrawBlock {
	zoom = normalizeZoom(zoom)

	switch c {
	case mapcfg.ChrSea:
		return []DrawBlock{{Image: seaDrawImage(x, y, zoom), Scale: 1}}
	case mapcfg.ChrDeepSea:
		return []DrawBlock{{Image: deepSeaDrawImage(x, y, zoom), Scale: 1}}
	case mapcfg.ChrLand:
		return []DrawBlock{SceneBlockCache.GetZoomDrawBlock(x, y, zoom)}
	case mapcfg.ChrShallow:
		fallthrough
	case mapcfg.ChrCoast:
		return []DrawBlock{
			{Image: seaDrawImage(x, y, zoom), Scale: 1},
			SceneBlockCache.GetZoomDrawBlock(x, y, zoom),
		}
	}

	return nil
}

// ForDrawBlocksByCharAndPosZoom 遍历指定格要绘制的地图块层。
// 回调式接口让绘制方免掉每帧每格的切片分配，主战场热路径用它。
func ForDrawBlocksByCharAndPosZoom(
	c rune, x, y int, zoom int, draw func(img *ebiten.Image, scale float64),
) {
	zoom = normalizeZoom(zoom)

	switch c {
	case mapcfg.ChrSea:
		draw(seaDrawImage(x, y, zoom), 1)
	case mapcfg.ChrDeepSea:
		draw(deepSeaDrawImage(x, y, zoom), 1)
	case mapcfg.ChrLand:
		forDrawBlock(SceneBlockCache.GetZoomDrawBlock(x, y, zoom), draw)
	case mapcfg.ChrShallow:
		fallthrough
	case mapcfg.ChrCoast:
		draw(seaDrawImage(x, y, zoom), 1)
		forDrawBlock(SceneBlockCache.GetZoomDrawBlock(x, y, zoom), draw)
	}
}

func forDrawBlock(b DrawBlock, draw func(img *ebiten.Image, scale float64)) {
	if b.Image != nil {
		draw(b.Image, b.Scale)
	}
}

// genZoomBlockMap 为一组地图块生成所有支持缩放档位的缓存。
// 它只用于通用海面等少量资源；关卡陆地块走按需缓存以缩短加载时间
func genZoomBlockMap(source map[string]*ebiten.Image) map[int]map[string]*ebiten.Image {
	target := make(map[int]map[string]*ebiten.Image, len(supportedZooms))
	for _, zoom := range supportedZooms {
		zoomMap := make(map[string]*ebiten.Image, len(source))
		for key, img := range source {
			zoomMap[key] = genZoomBlock(img, zoom)
		}
		target[zoom] = zoomMap
	}
	return target
}

// genZoomBlock 生成单张地图块在指定 zoom 下的缓存图。
// 缓存图使用最近邻缩放，并额外保留 1px 覆盖边缘以减少 tile 缝隙
func genZoomBlock(img *ebiten.Image, zoom int) *ebiten.Image {
	// 缩放后的 tile 多保留 1px 覆盖边缘，避免子像素相机位置下露出背景缝。
	size := zoomedBlockSize(zoom) + 1
	zoomImg := ebiten.NewImage(size, size)
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	scale := float64(size) / float64(constants.MapBlockSize)
	opts.GeoM.Scale(scale, scale)
	zoomImg.DrawImage(img, opts)
	return zoomImg
}

// normalizeZoom 将地图块缩放值修正为受支持档位。
// 非法值回到默认 4，保持与任务主战场的默认 1x 语义一致
func normalizeZoom(zoom int) int {
	for _, supportedZoom := range supportedZooms {
		if zoom == supportedZoom {
			return zoom
		}
	}
	return 4
}

// zoomedBlockSize 返回指定 zoom 下地图块的目标边长。
// zoom 使用“倍率 * 4”的整数语义，因此 4 对应原始 MapBlockSize
func zoomedBlockSize(zoom int) int {
	return max(1, constants.MapBlockSize*normalizeZoom(zoom)/4)
}
