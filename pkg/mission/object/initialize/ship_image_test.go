package initialize

import (
	"testing"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	shipImg "github.com/narasux/jutland/pkg/resources/images/ship"
)

// TestEveryConfiguredShipHasTopAndSideSprites 验证配置里的每艘战舰都能按 name 取到俯视图和侧视图。
// 场景：战舰改名（如 long_beach_scheme_D → oakland）但漏改贴图文件名时，
// 贴图缓存仍按旧名字登记，单位面板的视觉区和战场绘制会拿到 nil 并留空。
// 预期：遍历 ShipMap 的全部舰名，GetTop(name,4) 与 GetSide(name,4) 均非 nil；
// 失败会打印缺失贴图的舰名，提示配置与 resources/images/ships 的命名不一致。
// 覆盖：配置驱动全量检查所有舰种（含 oakland）；只验证贴图存在，不校验像素内容。
func TestEveryConfiguredShipHasTopAndSideSprites(t *testing.T) {
	if len(objUnit.ShipMap) == 0 {
		t.Fatal("ship map is empty")
	}
	for name := range objUnit.ShipMap {
		if shipImg.GetTop(name, 4) == nil {
			t.Fatalf("ship %q has no top sprite", name)
		}
		if shipImg.GetSide(name, 4) == nil {
			t.Fatalf("ship %q has no side sprite", name)
		}
	}
}
