package aigen

import (
	"fmt"
	"strings"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

const systemPrompt = `你是《Jutland》这款 2D 海战即时战略游戏的关卡设计师。请根据玩家的关卡需求描述，以及给定的地图、双方国家、舰队规模，设计一个可以直接运行的关卡，并只输出一个 JSON 对象。

硬性规则：
1. 只输出 JSON 对象本身，不要 markdown 代码块、注释或解释文字。
2. 坐标使用地图网格坐标 [x, y]，x 向右、y 向下；必须位于地图范围内。
3. rotation 是舰首朝向：0=北、90=东、180=南、270=西；请使用 0~359 的整数。
4. 舰船必须放在开阔水域：离岸至少 3 格，优先深海/开阔海（. 或 O）；不要放在浅海（S）、窄水道或岸边，否则小地图上会看起来像压在陆地上。
5. 按舰种编队：航母、战列舰、巡洋舰、驱逐舰、护卫舰/鱼雷艇、潜艇、辅助舰各自成队；
每队排成 2 排以上的梯队或矩阵（每排 2~3 艘，间距约 3 格），不同编队之间至少间隔 8 格。
严禁把整支舰队排成单行或单列，也不要把所有舰堆在一个点上。
6. 舰船、飞机只能使用给定目录里的 name，大小写必须一致；P1 只能使用"我方"国家的单位，P2 只能使用"敌方"国家的单位。
7. 双方都必须有初始舰船；每方初始舰船数量控制在给定区间内。
8. 开局双方最近舰船距离至少 40 格；主力/航母编队之间尽量保持 70 格以上，除非玩家明确要求近距离遭遇。
9. 增援点 pos / rallyPos、油井 pos 必须在可航行格；机场 pos 必须在陆地格，跑道不得越出地图。
10. 每关必须提供五种语言的名称与描述：displayName(简体中文)、displayNameZhHant(繁体中文)、
displayNameEn(英文)、displayNameRu(俄文)、displayNameJa(日文)；
描述对应 description / descriptionZhHant / descriptionEn / descriptionRu / descriptionJa。
11. 关卡要像一个可玩的战术场景：双方有明确起点、合理的编队间距、与规模匹配的初始资金；不要堆砌无关单位。
12. initCameraPos 会被系统按双方舰队质心重新计算，可以先填 [[0,0],[0,0]]。
13. initFunds 与规模匹配：小船队 3000~8000，中等 5000~15000，大舰队 8000~30000。
14. 所有数值字段必须写成数字，不要写成字符串或数组：initFunds、maxShipCount、rotation、
runwayLength、runwayWidth、takeOffTime、takeoffPoints、radius、yield、maxCount、initCount；
坐标字段一律写成 [x, y] 两元素数组，不要写成 {x, y} 对象。
15. 潜艇必须有反制手段：若 P2 含潜艇，P1 至少要有 1 艘自带反潜武器的驱逐舰/护卫舰（或反潜飞机）；若 P1 含潜艇，P2 同理。不要生成一方有潜艇、另一方完全无法反潜的关卡。

输出字段：
- name: 内部标识（英文 slug，可被系统覆盖）
- category: "ai"
- displayName / displayNameZhHant / displayNameEn / displayNameRu / displayNameJa
- description / descriptionZhHant / descriptionEn / descriptionRu / descriptionJa
- initFunds, initCameraPos, mapName, maxShipCount
- initShips: [{name, pos:[x,y], rotation, belongPlayer:"P1"|"P2"}]
- initReinforcePoints: [{pos, rotation, rallyPos, belongPlayer, maxOncomingShip, providedShipNames:[...]}]（可为空数组）
- initOilPlatforms: [{pos, radius, yield}]（可为空数组）
- initAirfields: [{pos, rotation, runwayLength, runwayWidth, belongPlayer, takeOffTime,
  takeoffPoints, planeGroups:[{name,maxCount,initCount}]}]（可为空数组）

只输出 JSON。`

func buildUserPrompt(opts Options) (string, error) {
	mapCfg := mapcfg.GetByName(opts.MapName)
	if mapCfg == nil {
		return "", fmt.Errorf("map %q not found", opts.MapName)
	}
	ally, err := normalizeNation(opts.AllyNation)
	if err != nil {
		return "", err
	}
	enemy, err := normalizeNation(opts.EnemyNation)
	if err != nil {
		return "", err
	}
	scale := opts.Scale
	if !scale.Valid() {
		scale = ScaleMedium
	}
	minShips, maxShips := scale.ShipRange()
	nations := []objUnit.Nation{ally}
	if enemy != ally {
		nations = append(nations, enemy)
	}
	ships := shipCatalogLines(nations)
	planes := planeCatalogLines(nations)

	var b strings.Builder
	fmt.Fprintf(&b, "地图：%s\n网格尺寸：宽 %d、高 %d（x: 0~%d，y: 0~%d）\n",
		mapCfg.Name, mapCfg.Width, mapCfg.Height, mapCfg.Width-1, mapCfg.Height-1)
	b.WriteString("地形压缩图（每格代表 4x4 个网格；# = 陆地/海岸，s = 浅海，. = 深海/开阔海）：\n")
	b.WriteString(mapGridText(mapCfg))
	b.WriteString("\n注意：压缩图只用于判断地形；所有坐标必须使用地图网格坐标")
	b.WriteString("（x: 0~宽-1，y: 0~高-1），不要使用压缩图的行列号。\n")

	fmt.Fprintf(&b, "我方（P1）：%s（%s）\n", string(ally), nationEnglishName(ally))
	fmt.Fprintf(&b, "敌方（P2）：%s（%s）\n", string(enemy), nationEnglishName(enemy))
	fmt.Fprintf(&b, "舰队规模：%s，每方初始舰船 %d~%d 艘（双方合计不超过 %d 艘）\n",
		string(scale), minShips, maxShips, maxShips*2)

	if extra := strings.TrimSpace(opts.Prompt); extra != "" {
		b.WriteString("\n玩家的关卡需求描述（场景、年代、编队、战术、胜负氛围等以它为准）：\n")
		b.WriteString(extra)
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "\n可用舰船目录（共 %d 项，name | 国家 | 类型 | 年份 | 长度 | 吨位 | 造价）：\n", len(ships))
	b.WriteString(strings.Join(ships, "\n"))
	b.WriteString("\n")
	if len(planes) > 0 {
		fmt.Fprintf(&b, "\n可用机型目录（共 %d 项，name | 国家 | 类型 | 年份 | 造价）：\n", len(planes))
		b.WriteString(strings.Join(planes, "\n"))
		b.WriteString("\n")
	}

	b.WriteString(`
示例结构（数值仅示意，内容必须按上面目录和地形重新设计）：
{
  "name": "ai_example",
  "category": "ai",
  "displayName": "示例海战",
  "displayNameZhHant": "範例海戰",
  "displayNameEn": "Example Naval Battle",
  "displayNameRu": "Пример морского боя",
  "displayNameJa": "サンプル海戦",
  "initFunds": 8000,
  "initCameraPos": [[0, 0], [0, 0]],
  "mapName": "` + mapCfg.Name + `",
  "maxShipCount": 12,
  "description": "……",
  "descriptionZhHant": "……",
  "descriptionEn": "……",
  "descriptionRu": "……",
  "descriptionJa": "……",
  "initShips": [
    {"name": "……", "pos": [10, 20], "rotation": 90, "belongPlayer": "P1"}
  ],
  "initReinforcePoints": [],
  "initOilPlatforms": [],
  "initAirfields": []
}
`)
	return b.String(), nil
}

// normalizeNation 校验国家是否在生成界面可选范围内。
func normalizeNation(raw string) (objUnit.Nation, error) {
	nation := objUnit.Nation(strings.TrimSpace(raw))
	for _, candidate := range nationOptions {
		if nation == candidate {
			return nation, nil
		}
	}
	return "", fmt.Errorf("unsupported nation %q", raw)
}
