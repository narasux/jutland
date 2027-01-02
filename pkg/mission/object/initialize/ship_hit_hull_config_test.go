package initialize

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/common/constants"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestAllShipHitHullsAreValid 验证 ships.json5 中所有命中船体配置都能启动并通过解析。
// 场景：多体舰用 hitHulls 描述中央舰体与侧体，前后缘写反或宽度为负会让该船体被静默跳过，
// 实战表现就是"打在侧体上却不掉血"。
// 预期：初始化后的每艘舰 shipHitHullError 均为 nil，且 ResolvedHitHulls 至少返回 1 块矩形。
// 覆盖：遍历 AllShipNames 与 ShipMap 全量舰船，断言配置校验与解析结果；样本量下限 200。
func TestAllShipHitHullsAreValid(t *testing.T) {
	checked := 0
	for _, name := range objUnit.AllShipNames {
		ship := objUnit.ShipMap[name]
		if ship == nil {
			continue
		}
		checked++
		if err := shipHitHullError(*ship); err != nil {
			t.Errorf("ship %q invalid hit hull: %v", name, err)
		}
		if len(ship.ResolvedHitHulls()) == 0 {
			t.Errorf("ship %q resolved to zero hit hulls", name)
		}
	}
	if checked < 200 {
		t.Fatalf("checked %d ships, want at least 200", checked)
	}
}

// TestShipHitHullErrorRejectsInvertedEdges 验证命中船体前后缘写反时会在启动期报错。
// 场景：配置 front -0.2 / back 0.1，跨度变成负值，矩形没有可命中面积。
// 预期：shipHitHullError 返回错误；合法的整舰默认 0/0 配置不报错。
// 覆盖：两个表驱动输入，断言 shipHitHullError 返回是否为 nil，并让合法的 0/0 配置走继续分支。
func TestShipHitHullErrorRejectsInvertedEdges(t *testing.T) {
	cases := []struct {
		name    string
		hulls   []objUnit.HitHull
		wantErr bool
	}{
		{
			name:    "inverted edges",
			hulls:   []objUnit.HitHull{{Width: 50, Front: -0.2, Back: 0.1}},
			wantErr: true,
		},
		{
			name:    "default full hull",
			hulls:   []objUnit.HitHull{{Width: 50}},
			wantErr: false,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := shipHitHullError(objUnit.BattleShip{Name: "test", HitHulls: tt.hulls})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestAmericaHasTrimaranHitHulls 验证美国号用两块命中矩形覆盖三体舰。
// 场景：ships.json5 中 america 是三体舰，中央舰体 54 m 贯穿全长，左右侧体与中间区域由一块 255 m 宽的短矩形覆盖；
// 旧配置用 4 块矩形（中央、左右侧体、舰尾整宽甲板），侧体之间中段空隙不判命中。
// 预期：ResolvedHitHulls 恰好 2 块；右侧体中线 93.5/128 格与中段 60/128 格都命中，
// 超出 255 m 总宽的 130/128 格不命中；HitHullRadius 大于同长宽的单矩形。
// 覆盖：从 ShipMap 取 america 实例，断言命中框数量、三个横向采样点与半径比较；
// 失败说明两块覆盖配置丢失、仍按四块/单矩形判定，或宽矩形范围不对。
func TestAmericaHasTrimaranHitHulls(t *testing.T) {
	ship, ok := objUnit.ShipMap["america"]
	if !ok {
		t.Fatal("america not found in ShipMap")
	}
	if got := len(ship.ResolvedHitHulls()); got != 2 {
		t.Fatalf("america hit hulls = %d, want 2", got)
	}
	lateralCells := 93.5 / constants.MapBlockSize
	gapCells := 60.0 / constants.MapBlockSize
	outsideCells := 130.0 / constants.MapBlockSize
	if !ship.HitHullContainsPoint(lateralCells, 0) {
		t.Fatal("point on the right outrigger centreline should be inside a hit hull")
	}
	if !ship.HitHullContainsPoint(gapCells, 0) {
		t.Fatal("point between centre hull and outrigger should be covered by the wide hit hull")
	}
	if ship.HitHullContainsPoint(outsideCells, 0) {
		t.Fatal("point beyond the 255 m beam should not be inside a hit hull")
	}
	singleRadius := math.Hypot(ship.Length/2, ship.Width/2) / constants.MapBlockSize
	if ship.HitHullRadius() <= singleRadius {
		t.Fatalf("hit radius %.6f should exceed single-rect radius %.6f",
			ship.HitHullRadius(), singleRadius)
	}
}

// TestMolamolaHasTwoRectangleHitHulls 验证翻车鱼由横向胸鳍与纵向身体两块命中矩形组成。
// 场景：molamola 顶视图 483x373 的整幅单矩形会命中四角空白；现配置为全宽胸鳍带（y≈200–270）
// 与全高纵身带（宽 230m）的并集，命中框必须与翻车鱼轮廓的十字形一致。
// 预期：ResolvedHitHulls 恰有 2 块；中心、上下鳍、左右胸鳍点命中，四角与胸鳍外下角不命中；
// 旧单矩形会命中的左上角空白必须为 false。失败说明分块未生效或像素到地图坐标换算有误。
// 覆盖：按图片像素换算查询 8 个边界/内部点，并断言矩形数量；验证两块矩形的并集与空隙。
func TestMolamolaHasTwoRectangleHitHulls(t *testing.T) {
	ship, ok := objUnit.ShipMap["molamola"]
	if !ok {
		t.Fatal("molamola not found in ShipMap")
	}
	if got := len(ship.ResolvedHitHulls()); got != 2 {
		t.Fatalf("molamola hit hulls = %d, want 2", got)
	}
	toMap := func(px, py float64) (float64, float64) {
		return (px - ship.Width/2) / constants.MapBlockSize,
			(py - ship.Length/2) / constants.MapBlockSize
	}
	cases := []struct {
		name    string
		px, py  float64
		wantHit bool
	}{
		{"center", 241, 186, true},
		{"top dorsal fin", 241, 20, true},
		{"bottom anal fin", 241, 350, true},
		{"left pectoral fin", 20, 235, true},
		{"right pectoral fin", 465, 242, true},
		{"top-left empty corner", 20, 30, false},
		{"bottom-left empty corner", 20, 345, false},
		{"pectoral outer corner", 10, 280, false},
	}
	for _, tc := range cases {
		x, y := toMap(tc.px, tc.py)
		if got := ship.HitHullContainsPoint(x, y); got != tc.wantHit {
			t.Errorf("%s (%.0f,%.0f): HitHullContainsPoint = %v, want %v",
				tc.name, tc.px, tc.py, got, tc.wantHit)
		}
	}
}

// TestFujianHasTwoRectangleHitHulls 验证福建舰用中段整宽与全长窄条两块命中矩形排除四角海面。
// 场景：fujian 旧配置按整舰 316m × width 单矩形命中，舰艏/舰艉收窄处的四角海面也会被判定受伤；
// 现配置一块沿用舰宽、覆盖中段的宽矩形，加一块贯穿全长、宽 40m 的窄矩形，两者在舰体中部相交。
// 预期：ResolvedHitHulls 恰有 2 块；舰心、宽甲板舷侧、舰艏与舰艉窄条命中；
// 舰艏/舰艉收窄处的舷外海面不命中。失败说明两块矩形没有生效，或旧单矩形误伤海面的行为回归。
// 覆盖：按舰长比例与横向米数换算 7 个查询点，其中两个舷外点位于旧单矩形内、新并集外，逐点断言并集结果。
func TestFujianHasTwoRectangleHitHulls(t *testing.T) {
	ship, ok := objUnit.ShipMap["fujian"]
	if !ok {
		t.Fatal("fujian not found in ShipMap")
	}
	if got := len(ship.ResolvedHitHulls()); got != 2 {
		t.Fatalf("fujian hit hulls = %d, want 2", got)
	}
	toMap := func(forward, lateral float64) (float64, float64) {
		return lateral / constants.MapBlockSize,
			-forward * ship.Length / constants.MapBlockSize
	}
	wideDeckLateral := ship.Width * 0.42
	cases := []struct {
		name             string
		forward, lateral float64
		wantHit          bool
	}{
		{"center overlap", 0, 0, true},
		{"wide midship deck", 0, wideDeckLateral, true},
		{"narrow bow strip", 0.4, 2, true},
		{"narrow stern strip", -0.47, 2, true},
		{"bow outside narrow strip", 0.4, 30, false},
		{"stern outside narrow strip", -0.47, 30, false},
		{"beyond stern", -0.51, 0, false},
	}
	for _, tc := range cases {
		x, y := toMap(tc.forward, tc.lateral)
		if got := ship.HitHullContainsPoint(x, y); got != tc.wantHit {
			t.Errorf("%s (forward %.2f, lateral %.1fm): HitHullContainsPoint = %v, want %v",
				tc.name, tc.forward, tc.lateral, got, tc.wantHit)
		}
	}
}
