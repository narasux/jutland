package aigen

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/yosuke-furukawa/json5/encoding/json5"
)

// decodeMissionSpec 把模型文本解析成 missionSpec。
// 模型输出经常出现类型漂移（数字写成字符串、单元素数组、坐标写成 {x,y} 等），
// 这里按字段宽松转换；无法识别的值按零值处理，交给 repairSpec 兜底或触发重试。
func decodeMissionSpec(raw string) (missionSpec, error) {
	body, err := extractJSONObject(raw)
	if err != nil {
		return missionSpec{}, err
	}
	var root any
	if err = json5.Unmarshal([]byte(body), &root); err != nil {
		return missionSpec{}, fmt.Errorf("parse mission json: %w", err)
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return missionSpec{}, fmt.Errorf("mission json root is %T, want object", root)
	}
	spec := missionSpec{
		Name:              anyString(obj["name"]),
		Category:          anyString(obj["category"]),
		DisplayName:       anyString(obj["displayName"]),
		DisplayNameZhHant: anyString(obj["displayNameZhHant"]),
		DisplayNameEn:     anyString(obj["displayNameEn"]),
		DisplayNameRu:     anyString(obj["displayNameRu"]),
		DisplayNameJa:     anyString(obj["displayNameJa"]),
		InitFunds:         anyInt64(obj["initFunds"]),
		InitCameraPos:     anyCameraPos(obj["initCameraPos"]),
		MapName:           anyString(obj["mapName"]),
		MaxShipCount:      int(anyInt64(obj["maxShipCount"])),
		Description:       anyString(obj["description"]),
		DescriptionZhHant: anyString(obj["descriptionZhHant"]),
		DescriptionEn:     anyString(obj["descriptionEn"]),
		DescriptionRu:     anyString(obj["descriptionRu"]),
		DescriptionJa:     anyString(obj["descriptionJa"]),
	}
	for _, item := range anyObjects(obj["initShips"]) {
		spec.InitShips = append(spec.InitShips, shipSpec{
			Name:       anyString(item["name"]),
			Pos:        anyPair(item["pos"]),
			Rotation:   anyFloat(item["rotation"]),
			BelongSide: anyString(item["belongPlayer"]),
		})
	}
	for _, item := range anyObjects(obj["initReinforcePoints"]) {
		spec.InitReinforcePoints = append(spec.InitReinforcePoints, reinforcePointSpec{
			Pos:               anyPair(item["pos"]),
			Rotation:          anyFloat(item["rotation"]),
			RallyPos:          anyPair(item["rallyPos"]),
			BelongSide:        anyString(item["belongPlayer"]),
			MaxOncomingShip:   int(anyInt64(item["maxOncomingShip"])),
			ProvidedShipNames: anyStrings(item["providedShipNames"]),
		})
	}
	for _, item := range anyObjects(obj["initOilPlatforms"]) {
		spec.InitOilPlatforms = append(spec.InitOilPlatforms, oilPlatformSpec{
			Pos:    anyPair(item["pos"]),
			Radius: int(anyInt64(item["radius"])),
			Yield:  int(anyInt64(item["yield"])),
		})
	}
	for _, item := range anyObjects(obj["initAirfields"]) {
		field := airfieldSpec{
			Pos:           anyPair(item["pos"]),
			Rotation:      anyFloat(item["rotation"]),
			RunwayLength:  anyFloat(item["runwayLength"]),
			RunwayWidth:   anyFloat(item["runwayWidth"]),
			BelongSide:    anyString(item["belongPlayer"]),
			TakeOffTime:   anyFloat(item["takeOffTime"]),
			TakeoffPoints: int(anyInt64(item["takeoffPoints"])),
		}
		for _, group := range anyObjects(item["planeGroups"]) {
			field.PlaneGroups = append(field.PlaneGroups, planeGroupSpec{
				Name:      anyString(group["name"]),
				MaxCount:  anyInt64(group["maxCount"]),
				InitCount: anyInt64(group["initCount"]),
			})
		}
		spec.InitAirfields = append(spec.InitAirfields, field)
	}
	return spec, nil
}

// anyScalar 展开单元素数组，兼容模型把标量写成 [90] 的情况。
func anyScalar(v any) (any, bool) {
	for {
		list, ok := v.([]any)
		if !ok || len(list) != 1 {
			return v, true
		}
		v = list[0]
	}
}

// anyFloat 把数字、数字字符串、单元素数组转成 float64；无法识别时返回 0。
func anyFloat(v any) float64 {
	value, ok := anyScalar(v)
	if !ok || value == nil {
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err == nil {
			return number
		}
	case bool:
		if typed {
			return 1
		}
	}
	return 0
}

// anyInt64 基于 anyFloat 四舍五入取整。
func anyInt64(v any) int64 {
	return int64(math.Round(anyFloat(v)))
}

// anyString 把字符串、数字、单元素数组转成字符串。
func anyString(v any) string {
	value, ok := anyScalar(v)
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case bool:
		return strconv.FormatBool(typed)
	}
	return ""
}

// anyPair 把 [x, y]、[[x, y]] 或 {x, y} 转成坐标对。
func anyPair(v any) [2]float64 {
	if v == nil {
		return [2]float64{}
	}
	if list, ok := v.([]any); ok {
		if len(list) >= 2 {
			return [2]float64{anyFloat(list[0]), anyFloat(list[1])}
		}
		if len(list) == 1 {
			return anyPair(list[0])
		}
		return [2]float64{}
	}
	if obj, ok := v.(map[string]any); ok {
		if x, okX := obj["x"]; okX {
			if y, okY := obj["y"]; okY {
				return [2]float64{anyFloat(x), anyFloat(y)}
			}
		}
	}
	return [2]float64{}
}

// isPairShape 判断值看起来像一个坐标对（数组或 {x,y} 对象）。
func isPairShape(v any) bool {
	switch typed := v.(type) {
	case []any:
		return len(typed) >= 2
	case map[string]any:
		_, okX := typed["x"]
		_, okY := typed["y"]
		return okX && okY
	}
	return false
}

// anyCameraPos 兼容 [[x,y],[x,y]]、[x,y]、[x1,y1,x2,y2] 四种相机写法。
func anyCameraPos(v any) [2][2]float64 {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return [2][2]float64{}
	}
	if len(list) == 1 {
		point := anyPair(list[0])
		return [2][2]float64{point, point}
	}
	if isPairShape(list[0]) && len(list) >= 2 && isPairShape(list[1]) {
		return [2][2]float64{anyPair(list[0]), anyPair(list[1])}
	}
	if len(list) >= 4 {
		return [2][2]float64{
			{anyFloat(list[0]), anyFloat(list[1])},
			{anyFloat(list[2]), anyFloat(list[3])},
		}
	}
	point := anyPair(list)
	return [2][2]float64{point, point}
}

// anyObjects 把对象数组（或单个对象）转成 map 列表，非对象项直接跳过。
func anyObjects(v any) []map[string]any {
	switch typed := v.(type) {
	case []any:
		out := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if obj, ok := item.(map[string]any); ok {
				out = append(out, obj)
			}
		}
		return out
	case map[string]any:
		return []map[string]any{typed}
	}
	return nil
}

// anyStrings 把字符串数组（或单个字符串）转成字符串列表，空项跳过。
func anyStrings(v any) []string {
	switch typed := v.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if value := anyString(item); value != "" {
				out = append(out, value)
			}
		}
		return out
	case string:
		if typed = strings.TrimSpace(typed); typed != "" {
			return []string{typed}
		}
	}
	return nil
}
