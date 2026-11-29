package aigen

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/yosuke-furukawa/json5/encoding/json5"
)

// missionSpec 是模型输出的宽松表示：坐标允许浮点，阵营/分类等字符串按原样接收，
// 修复阶段再统一归一化。字段与 configs/missions.json5 对齐。
type missionSpec struct {
	Name              string        `json:"name"`
	Category          string        `json:"category"`
	DisplayName       string        `json:"displayName"`
	DisplayNameZhHant string        `json:"displayNameZhHant"`
	DisplayNameEn     string        `json:"displayNameEn"`
	DisplayNameRu     string        `json:"displayNameRu"`
	DisplayNameJa     string        `json:"displayNameJa"`
	InitFunds         int64         `json:"initFunds"`
	InitCameraPos     [2][2]float64 `json:"initCameraPos"`
	MapName           string        `json:"mapName"`
	MaxShipCount      int           `json:"maxShipCount"`
	Description       string        `json:"description"`
	DescriptionZhHant string        `json:"descriptionZhHant"`
	DescriptionEn     string        `json:"descriptionEn"`
	DescriptionRu     string        `json:"descriptionRu"`
	DescriptionJa     string        `json:"descriptionJa"`

	InitShips           []shipSpec           `json:"initShips"`
	InitReinforcePoints []reinforcePointSpec `json:"initReinforcePoints"`
	InitOilPlatforms    []oilPlatformSpec    `json:"initOilPlatforms"`
	InitAirfields       []airfieldSpec       `json:"initAirfields"`
}

type shipSpec struct {
	Name       string     `json:"name"`
	Pos        [2]float64 `json:"pos"`
	Rotation   float64    `json:"rotation"`
	BelongSide string     `json:"belongPlayer"`
}

type reinforcePointSpec struct {
	Pos               [2]float64 `json:"pos"`
	Rotation          float64    `json:"rotation"`
	RallyPos          [2]float64 `json:"rallyPos"`
	BelongSide        string     `json:"belongPlayer"`
	MaxOncomingShip   int        `json:"maxOncomingShip"`
	ProvidedShipNames []string   `json:"providedShipNames"`
}

type oilPlatformSpec struct {
	Pos    [2]float64 `json:"pos"`
	Radius int        `json:"radius"`
	Yield  int        `json:"yield"`
}

type airfieldSpec struct {
	Pos           [2]float64       `json:"pos"`
	Rotation      float64          `json:"rotation"`
	RunwayLength  float64          `json:"runwayLength"`
	RunwayWidth   float64          `json:"runwayWidth"`
	BelongSide    string           `json:"belongPlayer"`
	TakeOffTime   float64          `json:"takeOffTime"`
	TakeoffPoints int              `json:"takeoffPoints"`
	PlaneGroups   []planeGroupSpec `json:"planeGroups"`
}

type planeGroupSpec struct {
	Name     string `json:"name"`
	MaxCount int64  `json:"maxCount"`
	// InitCount 缺省为 maxCount。
	InitCount int64 `json:"initCount"`
}

// missionJSON 是写回配置文件的规范形式：整数坐标、整型朝向。
type missionJSON struct {
	Name              string    `json:"name"`
	Category          string    `json:"category"`
	DisplayName       string    `json:"displayName"`
	DisplayNameZhHant string    `json:"displayNameZhHant"`
	DisplayNameEn     string    `json:"displayNameEn"`
	DisplayNameRu     string    `json:"displayNameRu"`
	DisplayNameJa     string    `json:"displayNameJa"`
	InitFunds         int64     `json:"initFunds"`
	InitCameraPos     [2][2]int `json:"initCameraPos"`
	MapName           string    `json:"mapName"`
	MaxShipCount      int       `json:"maxShipCount"`
	Description       string    `json:"description"`
	DescriptionZhHant string    `json:"descriptionZhHant"`
	DescriptionEn     string    `json:"descriptionEn"`
	DescriptionRu     string    `json:"descriptionRu"`
	DescriptionJa     string    `json:"descriptionJa"`

	InitShips           []shipJSON           `json:"initShips"`
	InitReinforcePoints []reinforcePointJSON `json:"initReinforcePoints"`
	InitOilPlatforms    []oilPlatformJSON    `json:"initOilPlatforms"`
	InitAirfields       []airfieldJSON       `json:"initAirfields"`
}

type shipJSON struct {
	Name       string `json:"name"`
	Pos        [2]int `json:"pos"`
	Rotation   int    `json:"rotation"`
	BelongSide string `json:"belongPlayer"`
}

type reinforcePointJSON struct {
	Pos               [2]int   `json:"pos"`
	Rotation          int      `json:"rotation"`
	RallyPos          [2]int   `json:"rallyPos"`
	BelongSide        string   `json:"belongPlayer"`
	MaxOncomingShip   int      `json:"maxOncomingShip"`
	ProvidedShipNames []string `json:"providedShipNames"`
}

type oilPlatformJSON struct {
	Pos    [2]int `json:"pos"`
	Radius int    `json:"radius"`
	Yield  int    `json:"yield"`
}

type airfieldJSON struct {
	Pos           [2]float64       `json:"pos"`
	Rotation      int              `json:"rotation"`
	RunwayLength  float64          `json:"runwayLength"`
	RunwayWidth   float64          `json:"runwayWidth"`
	BelongSide    string           `json:"belongPlayer"`
	TakeOffTime   float64          `json:"takeOffTime"`
	TakeoffPoints int              `json:"takeoffPoints"`
	PlaneGroups   []planeGroupJSON `json:"planeGroups"`
}

type planeGroupJSON struct {
	Name      string `json:"name"`
	MaxCount  int64  `json:"maxCount"`
	InitCount int64  `json:"initCount"`
}

// specToJSON 把修复后的 spec 转成 missionJSON 数组（单关），供 metadata.ParseMissions 和落盘复用。
func specToJSON(spec missionSpec) ([]byte, error) {
	out := missionJSON{
		Name:              spec.Name,
		Category:          spec.Category,
		DisplayName:       spec.DisplayName,
		DisplayNameZhHant: spec.DisplayNameZhHant,
		DisplayNameEn:     spec.DisplayNameEn,
		DisplayNameRu:     spec.DisplayNameRu,
		DisplayNameJa:     spec.DisplayNameJa,
		InitFunds:         spec.InitFunds,
		InitCameraPos:     [2][2]int{toIntPair(spec.InitCameraPos[0]), toIntPair(spec.InitCameraPos[1])},
		MapName:           spec.MapName,
		MaxShipCount:      spec.MaxShipCount,
		Description:       spec.Description,
		DescriptionZhHant: spec.DescriptionZhHant,
		DescriptionEn:     spec.DescriptionEn,
		DescriptionRu:     spec.DescriptionRu,
		DescriptionJa:     spec.DescriptionJa,
	}
	for _, s := range spec.InitShips {
		out.InitShips = append(out.InitShips, shipJSON{
			Name: s.Name, Pos: toIntPair(s.Pos), Rotation: int(math.Round(s.Rotation)),
			BelongSide: s.BelongSide,
		})
	}
	for _, rp := range spec.InitReinforcePoints {
		out.InitReinforcePoints = append(out.InitReinforcePoints, reinforcePointJSON{
			Pos: toIntPair(rp.Pos), Rotation: int(math.Round(rp.Rotation)),
			RallyPos: toIntPair(rp.RallyPos), BelongSide: rp.BelongSide,
			MaxOncomingShip: rp.MaxOncomingShip, ProvidedShipNames: rp.ProvidedShipNames,
		})
	}
	for _, op := range spec.InitOilPlatforms {
		out.InitOilPlatforms = append(out.InitOilPlatforms, oilPlatformJSON{
			Pos: toIntPair(op.Pos), Radius: op.Radius, Yield: op.Yield,
		})
	}
	for _, af := range spec.InitAirfields {
		item := airfieldJSON{
			Pos: af.Pos, Rotation: int(math.Round(af.Rotation)),
			RunwayLength: af.RunwayLength, RunwayWidth: af.RunwayWidth,
			BelongSide: af.BelongSide, TakeOffTime: af.TakeOffTime, TakeoffPoints: af.TakeoffPoints,
		}
		for _, g := range af.PlaneGroups {
			item.PlaneGroups = append(item.PlaneGroups, planeGroupJSON{
				Name: g.Name, MaxCount: g.MaxCount, InitCount: g.InitCount,
			})
		}
		out.InitAirfields = append(out.InitAirfields, item)
	}
	return json.MarshalIndent([]missionJSON{out}, "", "  ")
}

func toIntPair(p [2]float64) [2]int {
	return [2]int{int(math.Round(p[0])), int(math.Round(p[1]))}
}

// decodeMissionSpec 把模型文本解析成 missionSpec：兼容 ```json 代码块和前后解释文字。
func decodeMissionSpec(raw string) (missionSpec, error) {
	body, err := extractJSONObject(raw)
	if err != nil {
		return missionSpec{}, err
	}
	var spec missionSpec
	if err = json5.Unmarshal([]byte(body), &spec); err != nil {
		return missionSpec{}, fmt.Errorf("parse mission json: %w", err)
	}
	return spec, nil
}
