package initialize

import (
	"testing"

	"github.com/stretchr/testify/require"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	shipImg "github.com/narasux/jutland/pkg/resources/images/ship"
)

// TestSpecialShipFootprintMatchesTopSprite 验证特殊单位（鸭子 / 水滴 / 翻车鱼）的碰撞长宽与顶视贴图一致。
// 场景：这三类单位只有一张顶视贴图、不按缩放分档，贴图 1px 对应 1m；若配置 length/width 小于贴图尺寸，
// 舰船会从贴图可见的舰鳍/身体里直接穿过去（翻车鱼 width 280 vs 贴图宽 483 就是该问题）。
// 预期：length 等于贴图高度、width 等于贴图宽度；失败说明碰撞体积比可见美术小，会出现穿模。
// 覆盖：遍历 duck / waterdrop / molamola，读取共享顶视贴图尺寸并与 ShipMap 的 Length/Width 比较。
func TestSpecialShipFootprintMatchesTopSprite(t *testing.T) {
	for _, name := range []string{"duck", "waterdrop", "molamola"} {
		ship := objUnit.ShipMap[name]
		require.NotNil(t, ship, "missing special ship %q", name)
		img := shipImg.GetTop(name, 1)
		require.NotNil(t, img, "missing top sprite for %q", name)
		require.Equal(t, float64(img.Bounds().Dy()), ship.Length, "%s length must match sprite height", name)
		require.Equal(t, float64(img.Bounds().Dx()), ship.Width, "%s width must match sprite width", name)
	}
}
