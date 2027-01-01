package unit

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// LandingMode 着舰方式
type LandingMode string

const (
	// LandingModeDeck 甲板回收
	LandingModeDeck LandingMode = "deck"
	// LandingModeSea 舷侧着水回收（水上飞机降落到舰侧水面）
	LandingModeSea LandingMode = "sea"
)

const (
	// defaultApproachLength 是未配置时的最终直线进近段长度（舰长倍数）。
	defaultApproachLength = 3.0
	// minApproachLength 限制最终进近段过短导致着舰动画不可读。
	minApproachLength = 1.0
	// defaultTakeoffRunLength 是未配置时的滑跑距离（舰长倍数）。
	defaultTakeoffRunLength = 0.5
	// maxTakeoffLateralRatio 是起飞点横向比例上限：宽甲板航母的飞行甲板可外伸到舰体投影之外，
	// 允许从舰中线向外一个舰宽，即 ±1.0。
	maxTakeoffLateralRatio = 1.0
)

// Helipad 是航母舰岛后侧可供直升机独立起降的位置。
// Forward 为距舰艏的舰长比例；Lateral 以舰长比例表示（不是舰宽），
// 因为重型航母的飞行甲板/侧体展开宽度远大于船体标称宽度。
type Helipad struct {
	// Forward 起降位距舰艏的舰长比例（0=舰艏，1=舰尾）
	Forward float64 `json:"forward"`
	// Lateral 起降位横向偏移的舰长比例（0=中线，正=右舷）
	Lateral float64 `json:"lateral"`
}

// CarrierDeck 航母起降甲板模板（configs/carrier_decks.json5）。
// 纵向位置使用距舰艏的舰长比例（0=舰艏，1=舰尾）；
// 横向位置使用舰体全宽比例（0=中线，正=右舷；多体舰取 hitHulls 覆盖的总宽）。
type CarrierDeck struct {
	// Name 模板名称
	Name string `json:"name"`
	// TakeoffPoints 起飞点列表（每个点独立冷却；同型波次优先，再按配置顺序选点）
	TakeoffPoints []TakeoffPoint `json:"takeoffPoints"`
	// AdjacentTakeoffGap 同一舰体相邻起飞点的最小弹射间隔（秒）；<=0 时仅阻止同一拍并发
	AdjacentTakeoffGap float64 `json:"adjacentTakeoffGap"`
	// Landing 单滑道降落配置（未配置 landingLanes 时使用）
	Landing LandingConfig `json:"landing"`
	// LandingLanes 多滑道降落配置；非空时替代 Landing，返航飞机按槽位轮换滑道
	LandingLanes []LandingConfig `json:"landingLanes"`
	// Helipads 直升机独立起降位；与固定翼起飞点、着舰点互不共用
	Helipads []Helipad `json:"helipads"`
}

// TakeoffPoint 起飞点（弹射器或滑跑起点）
type TakeoffPoint struct {
	// Forward 滑跑起点距舰艏的舰长比例
	Forward float64 `json:"forward"`
	// Lateral 滑跑起点横向舰宽比例（0=中线，正=右舷；宽甲板外伸可超过 ±0.5，最多 ±1.0）
	Lateral float64 `json:"lateral"`
	// RunLength 滑跑距离（舰长倍数），飞过该距离后升空
	RunLength float64 `json:"runLength"`
	// Catapult 是否为加速弹射起飞点；true 采用短行程快速加速，false 为普通滑跑
	Catapult bool `json:"catapult"`
	// LaunchAngle 弹射航向相对舰体航向的偏转角（度），正=右舷
	LaunchAngle float64 `json:"launchAngle"`
	// PlaneTypes 服务机型白名单（fighter/dive_bomber/level_bomber/torpedo_bomber），空 = 任意机型
	PlaneTypes []PlaneType `json:"planeTypes"`
	// TakeOffTime 该点独立冷却（秒），<=0 时使用舰船的 takeOffTime
	TakeOffTime float64 `json:"takeOffTime"`
	// Hull 弹射点所在舰体标识；相同非空 Hull 内按配置顺序相邻的点受邻接避让约束，不同 Hull 可并行
	Hull string `json:"hull"`
}

// LandingConfig 降落配置
type LandingConfig struct {
	// Mode 着舰方式：deck 甲板 / sea 舷侧水面
	Mode LandingMode `json:"mode"`
	// Forward 着舰回收点距舰艏的舰长比例
	Forward float64 `json:"forward"`
	// Lateral 着舰回收点横向舰宽比例（斜角甲板时偏离中线）
	Lateral float64 `json:"lateral"`
	// ApproachAngle 进近方向相对舰体航向的夹角（度），正=右舷偏转
	ApproachAngle float64 `json:"approachAngle"`
	// ApproachLength 最终直线进近段长度（舰长倍数）
	ApproachLength float64 `json:"approachLength"`
}

// DeckMap 保存按名称索引的甲板模板。
var DeckMap = map[string]*CarrierDeck{}

// Validate 校验并修正模板字段；结构性缺失由加载方 log.Fatal，这里只兜底数值。
func (d *CarrierDeck) Validate() {
	d.validate()
}

// validate 校验并修正模板字段。
func (d *CarrierDeck) validate() {
	for idx := range d.TakeoffPoints {
		point := &d.TakeoffPoints[idx]
		point.Forward = max(0, min(1, point.Forward))
		point.Lateral = max(-maxTakeoffLateralRatio, min(maxTakeoffLateralRatio, point.Lateral))
		if point.RunLength <= 0 {
			point.RunLength = defaultTakeoffRunLength
		}
		point.TakeOffTime = max(0, point.TakeOffTime)
	}
	d.AdjacentTakeoffGap = max(0, d.AdjacentTakeoffGap)
	for idx := range d.Helipads {
		pad := &d.Helipads[idx]
		pad.Forward = max(0, min(1, pad.Forward))
		pad.Lateral = max(-0.5, min(0.5, pad.Lateral))
	}

	if len(d.LandingLanes) > 0 {
		for idx := range d.LandingLanes {
			normalizeLandingConfig(&d.LandingLanes[idx])
		}
	} else {
		normalizeLandingConfig(&d.Landing)
	}
}

// normalizeLandingConfig 兜底修正单个着舰滑道的模式和长度字段。
func normalizeLandingConfig(landing *LandingConfig) {
	if landing.Mode != LandingModeSea {
		landing.Mode = LandingModeDeck
	}
	landing.Forward = max(0, min(1, landing.Forward))
	if landing.ApproachLength <= 0 {
		landing.ApproachLength = defaultApproachLength
	}
	landing.ApproachLength = max(minApproachLength, landing.ApproachLength)
}

// carrierWidthInMapBlocks 将基地横向跨度换算为地图坐标长度。
// 多体舰使用 hitHulls 覆盖的全宽（如三体航母的左右分舰体），普通舰船等同 width。
func carrierWidthInMapBlocks(base AircraftBase) float64 {
	width := base.BaseWidth()
	if ship, ok := base.(*BattleShip); ok {
		width = ship.HullBeam()
	}
	return max(width/constants.MapBlockSize, 0.1)
}

// defaultLandingConfig 返回没有甲板模板时的甲板中线降落配置。
func defaultLandingConfig() LandingConfig {
	return LandingConfig{
		Mode:           LandingModeDeck,
		Forward:        0.5,
		Lateral:        0,
		ApproachAngle:  0,
		ApproachLength: defaultApproachLength,
	}
}

// landingConfigs 返回当前甲板的着舰滑道列表；旧模板的单滑道视为只有一个元素的列表。
func (sa *ShipAircraft) landingConfigs() []LandingConfig {
	if sa.deck == nil {
		return nil
	}
	if len(sa.deck.LandingLanes) > 0 {
		return sa.deck.LandingLanes
	}
	return []LandingConfig{sa.deck.Landing}
}

// landingConfig 返回解析后的首个降落配置；未配置模板时回退到甲板中线降落。
func (sa *ShipAircraft) landingConfig() LandingConfig {
	if lanes := sa.landingConfigs(); len(lanes) > 0 {
		return lanes[0]
	}
	return defaultLandingConfig()
}

// landingOnWater 返回舰船是否使用舷侧着水回收。
func (sa *ShipAircraft) landingOnWater() bool {
	return sa.landingConfig().Mode == LandingModeSea
}

// landingConfigForSlot 返回指定回收槽位的降落配置。
// 着水回收按进近通道左右交替选择舷侧水面；甲板回收仍使用模板原值。
func (sa *ShipAircraft) landingConfigForSlot(slot int) LandingConfig {
	lanes := sa.landingConfigs()
	if len(lanes) == 0 {
		return defaultLandingConfig()
	}
	cfg := lanes[0]
	if len(lanes) > 1 {
		laneIdx, ok := sa.landingLaneBySlot[slot]
		if !ok || laneIdx < 0 || laneIdx >= len(lanes) {
			laneIdx = slot % len(lanes)
			if laneIdx < 0 {
				laneIdx += len(lanes)
			}
		}
		cfg = lanes[laneIdx]
	}
	if cfg.Mode != LandingModeSea {
		return cfg
	}
	offset := math.Abs(cfg.Lateral)
	if offset < 0.5 {
		offset = 1.1
	}
	if landingLaneOffsetRatio(slot) < 0 {
		cfg.Lateral = -offset
	} else {
		cfg.Lateral = offset
	}
	return cfg
}

// takeoffLandingPos 将着舰回收点配置换算为基地局部地图坐标。
// 与进近/待场结构共用同一基准长度（封顶 4 格），保证比例空间换算一致。
func takeoffLandingPos(base AircraftBase, landing LandingConfig) carrierLocalOffset {
	return carrierLocalOffset{
		forward: phaseUnitInMapBlocks(base) * (0.5 - landing.Forward),
		lateral: carrierWidthInMapBlocks(base) * landing.Lateral,
	}
}

// landingApproachTangent 返回进近方向的航母局部单位向量。
func landingApproachTangent(landing LandingConfig) carrierLocalOffset {
	radians := landing.ApproachAngle * math.Pi / 180
	return carrierLocalOffset{forward: math.Cos(radians), lateral: math.Sin(radians)}
}

// HelipadWorldPos 返回直升机起降位的世界坐标。
// 起降位绑定舰体局部坐标系，航母平移或转向时会随舰移动。
func HelipadWorldPos(base AircraftBase, pad Helipad) objPos.MapPos {
	length := carrierLengthInMapBlocks(base)
	return carrierRelativePos2D(
		base,
		length*(0.5-pad.Forward),
		length*pad.Lateral,
	)
}
