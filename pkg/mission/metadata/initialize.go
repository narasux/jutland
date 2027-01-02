package metadata

import (
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"

	"github.com/yosuke-furukawa/json5/encoding/json5"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

type rawMissionMetadata struct {
	Name                string                          `json:"name"`
	DisplayName         string                          `json:"displayName"`
	Category            string                          `json:"category"`
	TutorialScript      string                          `json:"tutorialScript"`
	DisplayNameEn       string                          `json:"displayNameEn"`
	DisplayNameRu       string                          `json:"displayNameRu"`
	DisplayNameJa       string                          `json:"displayNameJa"`
	DisplayNameZhHant   string                          `json:"displayNameZhHant"`
	InitFunds           int64                           `json:"initFunds"`
	InitCameraPos       [2][2]int                       `json:"initCameraPos"`
	MapName             string                          `json:"mapName"`
	MaxShipCount        int                             `json:"maxShipCount"`
	DisableAllWeapons   bool                            `json:"disableAllWeapons"`
	DisableAllAircraft  bool                            `json:"disableAllAircraft"`
	Description         string                          `json:"description"`
	DescriptionEn       string                          `json:"descriptionEn"`
	DescriptionRu       string                          `json:"descriptionRu"`
	DescriptionJa       string                          `json:"descriptionJa"`
	DescriptionZhHant   string                          `json:"descriptionZhHant"`
	InitShips           []rawInitShipMetadata           `json:"initShips"`
	InitReinforcePoints []rawInitReinforcePointMetadata `json:"initReinforcePoints"`
	InitOilPlatforms    []rawInitOilPlatformMetadata    `json:"initOilPlatforms"`
	InitAirfields       []rawInitAirfieldMetadata       `json:"initAirfields"`
}

func normalizeMissionCategory(raw string) (MissionCategory, error) {
	category := MissionCategory(raw)
	if category == "" {
		return MissionCategoryClassic, nil
	}
	switch category {
	case MissionCategoryClassic, MissionCategoryTutorial, MissionCategoryTest, MissionCategoryAI:
		return category, nil
	default:
		return "", fmt.Errorf("unknown mission category %q", raw)
	}
}

type rawInitShipMetadata struct {
	Name           string                         `json:"name"`
	Pos            [2]int                         `json:"pos"`
	Rotation       int                            `json:"rotation"`
	BelongSide     string                         `json:"belongPlayer"`
	AircraftGroups []rawInitAircraftGroupMetadata `json:"aircraftGroups"`
}

type rawInitAircraftGroupMetadata struct {
	Name     string `json:"name"`
	MaxCount int64  `json:"maxCount"`
}

type rawInitReinforcePointMetadata struct {
	Pos               [2]int   `json:"pos"`
	Rotation          int      `json:"rotation"`
	RallyPos          [2]int   `json:"rallyPos"`
	BelongSide        string   `json:"belongPlayer"`
	MaxOncomingShip   int      `json:"maxOncomingShip"`
	ProvidedShipNames []string `json:"providedShipNames"`
}

type rawInitOilPlatformMetadata struct {
	Pos    [2]int `json:"pos"`
	Radius int    `json:"radius"`
	Yield  int    `json:"yield"`
}

type rawInitAirfieldMetadata struct {
	// Pos 机场中心浮点格坐标（如 [52.4, 66.3]），对齐地图素材时不再受整数取整限制
	Pos          [2]float64 `json:"pos"`
	Rotation     int        `json:"rotation"`
	RunwayLength float64    `json:"runwayLength"`
	RunwayWidth  float64    `json:"runwayWidth"`
	BelongSide   string     `json:"belongPlayer"`
	// Enabled 配置级开关，缺省 true；false 时该机场不生成
	Enabled     *bool   `json:"enabled"`
	TakeOffTime float64 `json:"takeOffTime"`
	// TakeoffPoints 跑道起飞点数：<=0 缺省（双点并行），1 = 单机串行，
	// >=2 = 双机并行（缺省值）。用于重轰炸机单架间隔起飞。
	TakeoffPoints int                            `json:"takeoffPoints"`
	PlaneGroups   []rawInitAirfieldGroupMetadata `json:"planeGroups"`
}

type rawInitAirfieldGroupMetadata struct {
	Name     string `json:"name"`
	MaxCount int64  `json:"maxCount"`
	// InitCount 初始停放数量，<=0 时缺省为 maxCount
	InitCount int64 `json:"initCount"`
}

// ParseIssue 描述任务数组中某一条配置的解析错误。
type ParseIssue struct {
	// Index 该任务在数组中的下标；-1 表示整个数组无法解析。
	Index int
	Name  string
	Err   error
}

func (p ParseIssue) Error() string {
	if p.Index < 0 {
		return p.Err.Error()
	}
	return fmt.Sprintf("mission #%d %q: %v", p.Index, p.Name, p.Err)
}

// parseMissionSide 校验任务配置中的阵营。
func parseMissionSide(raw string) (faction.Side, error) {
	side := faction.Side(raw)
	if !side.IsValid() {
		return "", fmt.Errorf("invalid belongPlayer %q", raw)
	}
	return side, nil
}

// validateAirfieldMetadata 校验机场配置：位置必须落在陆地格、跑道长度为正、
// 机队配置合法且跑道两端不越出地图边界。
func validateAirfieldMetadata(mapCfg *mapcfg.MapCfg, afMD rawInitAirfieldMetadata) error {
	if mapCfg == nil {
		return fmt.Errorf("airfield pos %v: mission map not found", afMD.Pos)
	}
	// 浮点坐标落格判断取包含该点的格（向下取整）
	cellX, cellY := int(math.Floor(afMD.Pos[0])), int(math.Floor(afMD.Pos[1]))
	if !mapCfg.Map.IsLand(cellX, cellY) {
		return fmt.Errorf(
			"airfield pos (%.2f, %.2f) is not on land in map %s",
			afMD.Pos[0], afMD.Pos[1], mapCfg.Name,
		)
	}
	if afMD.RunwayLength <= 0 {
		return fmt.Errorf("airfield runwayLength must be positive, got %f", afMD.RunwayLength)
	}
	if afMD.RunwayWidth <= 0 {
		return fmt.Errorf("airfield runwayWidth must be positive, got %f", afMD.RunwayWidth)
	}
	if afMD.TakeoffPoints < 0 {
		return fmt.Errorf("airfield takeoffPoints must be >= 0, got %d", afMD.TakeoffPoints)
	}
	if len(afMD.PlaneGroups) == 0 {
		return fmt.Errorf("airfield at %v must have at least one plane group", afMD.Pos)
	}
	for _, g := range afMD.PlaneGroups {
		if g.Name == "" {
			return fmt.Errorf("airfield at %v has a plane group with empty name", afMD.Pos)
		}
		if g.MaxCount <= 0 {
			return fmt.Errorf("airfield plane group %s maxCount must be positive", g.Name)
		}
		if g.InitCount > g.MaxCount {
			return fmt.Errorf(
				"airfield plane group %s initCount %d exceeds maxCount %d",
				g.Name, g.InitCount, g.MaxCount,
			)
		}
	}
	// 跑道两端不得越出地图边界（网格坐标范围 [0, width-1] x [0, height-1]）
	halfLength := afMD.RunwayLength / 2
	radians := float64(afMD.Rotation) * math.Pi / 180
	for _, sign := range [][2]float64{{1, 1}, {-1, -1}} {
		endX := afMD.Pos[0] + math.Sin(radians)*halfLength*sign[0]
		endY := afMD.Pos[1] - math.Cos(radians)*halfLength*sign[1]
		if endX < 0 || endY < 0 ||
			endX > float64(mapCfg.Width-1) || endY > float64(mapCfg.Height-1) {
			return fmt.Errorf(
				"airfield runway at %v (rotation %d, length %.2f) is out of map bounds",
				afMD.Pos, afMD.Rotation, afMD.RunwayLength,
			)
		}
	}
	return nil
}

// buildMissionMetadata 把一条原始任务配置转换为运行期元数据。
func buildMissionMetadata(md rawMissionMetadata) (MissionMetadata, error) {
	if md.Name == "" {
		return MissionMetadata{}, fmt.Errorf("mission name is required")
	}
	category, err := normalizeMissionCategory(md.Category)
	if err != nil {
		return MissionMetadata{}, fmt.Errorf("invalid category: %w", err)
	}
	mapCfg := mapcfg.GetByName(md.MapName)
	if mapCfg == nil {
		return MissionMetadata{}, fmt.Errorf("map %q not found", md.MapName)
	}
	// 战舰
	initShips := []InitShipMetadata{}
	for _, shipMD := range md.InitShips {
		side, sideErr := parseMissionSide(shipMD.BelongSide)
		if sideErr != nil {
			return MissionMetadata{}, sideErr
		}
		aircraftGroups := make([]InitAircraftGroupMetadata, 0, len(shipMD.AircraftGroups))
		seenAircraft := make(map[string]struct{}, len(shipMD.AircraftGroups))
		for _, groupMD := range shipMD.AircraftGroups {
			if groupMD.Name == "" {
				return MissionMetadata{}, fmt.Errorf("ship %q has an aircraft group with empty name", shipMD.Name)
			}
			if groupMD.MaxCount <= 0 {
				return MissionMetadata{}, fmt.Errorf(
					"ship %q aircraft group %q maxCount must be positive", shipMD.Name, groupMD.Name,
				)
			}
			if _, exists := seenAircraft[groupMD.Name]; exists {
				return MissionMetadata{}, fmt.Errorf(
					"ship %q has duplicate aircraft group %q", shipMD.Name, groupMD.Name,
				)
			}
			seenAircraft[groupMD.Name] = struct{}{}
			aircraftGroups = append(aircraftGroups, InitAircraftGroupMetadata{
				Name:     groupMD.Name,
				MaxCount: groupMD.MaxCount,
			})
		}
		initShips = append(initShips, InitShipMetadata{
			ShipName:       shipMD.Name,
			Pos:            objPos.New(shipMD.Pos[0], shipMD.Pos[1]),
			Rotation:       float64(shipMD.Rotation),
			BelongSide:     side,
			AircraftGroups: aircraftGroups,
		})
	}
	// 增援点
	initReinforcePoints := []InitReinforcePointMetadata{}
	for _, rpMD := range md.InitReinforcePoints {
		side, sideErr := parseMissionSide(rpMD.BelongSide)
		if sideErr != nil {
			return MissionMetadata{}, sideErr
		}
		initReinforcePoints = append(initReinforcePoints, InitReinforcePointMetadata{
			Pos:               objPos.New(rpMD.Pos[0], rpMD.Pos[1]),
			Rotation:          float64(rpMD.Rotation),
			RallyPos:          objPos.New(rpMD.RallyPos[0], rpMD.RallyPos[1]),
			BelongSide:        side,
			MaxOncomingShip:   rpMD.MaxOncomingShip,
			ProvidedShipNames: rpMD.ProvidedShipNames,
		})
	}
	// 油井
	initOilPlatforms := []InitOilPlatformMetadata{}
	for _, opMD := range md.InitOilPlatforms {
		initOilPlatforms = append(initOilPlatforms, InitOilPlatformMetadata{
			Pos:    objPos.New(opMD.Pos[0], opMD.Pos[1]),
			Radius: opMD.Radius,
			Yield:  opMD.Yield,
		})
	}
	// 陆地机场（配置级开关 enabled 缺省 true，false 时不生成）
	initAirfields := []InitAirfieldMetadata{}
	for _, afMD := range md.InitAirfields {
		if afMD.Enabled != nil && !*afMD.Enabled {
			continue
		}
		if err := validateAirfieldMetadata(mapCfg, afMD); err != nil {
			return MissionMetadata{}, err
		}
		side, sideErr := parseMissionSide(afMD.BelongSide)
		if sideErr != nil {
			return MissionMetadata{}, sideErr
		}
		groups := []InitAirfieldGroupMetadata{}
		for _, gMD := range afMD.PlaneGroups {
			initCount := gMD.InitCount
			if initCount <= 0 {
				initCount = gMD.MaxCount
			}
			groups = append(groups, InitAirfieldGroupMetadata{
				Name: gMD.Name, MaxCount: gMD.MaxCount, InitCount: initCount,
			})
		}
		initAirfields = append(initAirfields, InitAirfieldMetadata{
			Pos:           objPos.NewR(afMD.Pos[0], afMD.Pos[1]),
			Rotation:      float64(afMD.Rotation),
			RunwayLength:  afMD.RunwayLength,
			RunwayWidth:   afMD.RunwayWidth,
			BelongSide:    side,
			TakeOffTime:   afMD.TakeOffTime,
			TakeoffPoints: afMD.TakeoffPoints,
			PlaneGroups:   groups,
		})
	}
	// 分阵营统计
	sideStats := map[faction.Side]MissionSideStats{}
	presentSides := map[faction.Side]bool{}
	for _, s := range initShips {
		stats := sideStats[s.BelongSide]
		stats.ShipCount++
		sideStats[s.BelongSide] = stats
		presentSides[s.BelongSide] = true
	}
	totalSlots := 0
	for _, rp := range initReinforcePoints {
		stats := sideStats[rp.BelongSide]
		stats.ReinforceCount++
		sideStats[rp.BelongSide] = stats
		presentSides[rp.BelongSide] = true
		totalSlots += rp.MaxOncomingShip
	}
	for _, af := range initAirfields {
		presentSides[af.BelongSide] = true
	}
	playerSides := make([]faction.Side, 0, 2)
	for _, side := range []faction.Side{faction.SideP1, faction.SideP2} {
		if presentSides[side] {
			playerSides = append(playerSides, side)
		}
	}
	initCameraPositions := map[faction.Side]objPos.MapPos{
		faction.SideP1: objPos.New(md.InitCameraPos[0][0], md.InitCameraPos[0][1]),
		faction.SideP2: objPos.New(md.InitCameraPos[1][0], md.InitCameraPos[1][1]),
	}
	return MissionMetadata{
		Name:                md.Name,
		DisplayName:         md.DisplayName,
		Category:            category,
		TutorialScript:      md.TutorialScript,
		InitCameraPositions: initCameraPositions,
		displayNames: map[i18n.Language]string{
			i18n.LanguageZhHans:   md.DisplayName,
			i18n.LanguageZhHant:   md.DisplayNameZhHant,
			i18n.LanguageEnglish:  md.DisplayNameEn,
			i18n.LanguageRussian:  md.DisplayNameRu,
			i18n.LanguageJapanese: md.DisplayNameJa,
		},
		MaxShipCount:       md.MaxShipCount,
		InitFunds:          md.InitFunds,
		DisableAllWeapons:  md.DisableAllWeapons,
		DisableAllAircraft: md.DisableAllAircraft,
		MapCfg:             mapCfg,
		Description:        md.Description,
		descriptions: map[i18n.Language]string{
			i18n.LanguageZhHans:   md.Description,
			i18n.LanguageZhHant:   md.DescriptionZhHant,
			i18n.LanguageEnglish:  md.DescriptionEn,
			i18n.LanguageRussian:  md.DescriptionRu,
			i18n.LanguageJapanese: md.DescriptionJa,
		},
		PlayerSides:         playerSides,
		SideStats:           sideStats,
		OilPlatformCount:    len(initOilPlatforms),
		TotalReinforceSlots: totalSlots,
		InitShips:           initShips,
		InitReinforcePoints: initReinforcePoints,
		InitOilPlatforms:    initOilPlatforms,
		InitAirfields:       initAirfields,
	}, nil
}

// ParseMissions 解析任务数组，逐条返回成功结果与失败原因。
// 手写 missions.json5 与 AI 生成的 missions_ai.json5 共用同一套解析与校验逻辑。
func ParseMissions(data []byte) ([]MissionMetadata, []ParseIssue) {
	var raws []rawMissionMetadata
	if err := json5.Unmarshal(data, &raws); err != nil {
		return nil, []ParseIssue{{Index: -1, Err: err}}
	}
	missions := make([]MissionMetadata, 0, len(raws))
	issues := []ParseIssue{}
	seen := map[string]bool{}
	for idx, raw := range raws {
		md, err := buildMissionMetadata(raw)
		if err != nil {
			issues = append(issues, ParseIssue{Index: idx, Name: raw.Name, Err: err})
			continue
		}
		if seen[md.Name] {
			issues = append(issues, ParseIssue{
				Index: idx, Name: raw.Name, Err: fmt.Errorf("duplicate mission name"),
			})
			continue
		}
		seen[md.Name] = true
		missions = append(missions, md)
	}
	return missions, issues
}

func init() {
	file, err := os.Open(filepath.Join(config.ConfigBaseDir, "missions.json5"))
	if err != nil {
		log.Fatal("failed to open missions.json5: ", err)
	}
	defer file.Close()

	bytes, _ := io.ReadAll(file)

	missions, issues := ParseMissions(bytes)
	for _, issue := range issues {
		log.Fatal(issue)
	}

	missionMetadata = make(map[string]MissionMetadata, len(missions))
	missionOrder = make([]string, 0, len(missions))
	for _, md := range missions {
		missionMetadata[md.Name] = md
		missionOrder = append(missionOrder, md.Name)
	}
}
