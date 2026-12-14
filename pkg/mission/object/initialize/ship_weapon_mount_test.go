package initialize

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestShipWeaponPosAppliesLateralMount 验证 pos 的横向偏移传到运行时武器挂点并覆盖 posPercent。
// 场景：america 的主炮按标注页写入 pos { percent: -0.25, lateral: 0.464 }；
// 其他舰船仍只写 posPercent，应保持中线出膛。
// 预期：america 第一门主炮 PosPercent≈-0.25、PosLateral≈0.464（舰体全宽比例）；midway 第一门主炮 PosLateral=0。
// 覆盖：从 ShipMap 取两艘舰的主炮实例，断言初始化阶段把 MountPos 的 percent/lateral 写入运行时字段。
func TestShipWeaponPosAppliesLateralMount(t *testing.T) {
	america, ok := objUnit.ShipMap["america"]
	require.True(t, ok, "america not found in ShipMap")
	require.NotEmpty(t, america.Weapon.MainGuns)

	require.InDelta(t, -0.25, america.Weapon.MainGuns[0].PosPercent, 1e-9)
	require.InDelta(t, 0.464, america.Weapon.MainGuns[0].PosLateral, 1e-9)

	midway, ok := objUnit.ShipMap["midway"]
	require.True(t, ok, "midway not found in ShipMap")
	require.NotEmpty(t, midway.Weapon.MainGuns)
	require.Equal(t, 0.0, midway.Weapon.MainGuns[0].PosLateral,
		"legacy posPercent-only config must stay on the centreline")
}

// TestAmericaVLSMountsUseSingleTypePerModule 验证美国号每个 Mk41 单元只装一种弹并保持左右舷对称。
// 场景：america 的舰艉每舷 3 个 72 格 Mk41 区；旧配置把 ESSM/ASROC、LRASM/ASROC 混在同一区，
// 现在要求一个单元尽可能只装一种弹，左右舷同位置挂同名发射架。
// 预期：8 个 Mk41 区每个只解析出一种导弹型号（Loadout 为空或只有 1 项），
// 左右舷侧挂载区按“名称 + 纵向位置”计数完全一致；失败说明混装或单舷挂载被改回来。
// 覆盖：从 ShipMap 取 america，遍历 Missiles 统计 Mk41 挂载数；Loadout 非空时断言只有 1 项，
// 单型区取 PrimaryBulletName；按 PosLateral 分左右舷并比较 3 组“名称 + percent”键。
func TestAmericaVLSMountsUseSingleTypePerModule(t *testing.T) {
	ship, ok := objUnit.ShipMap["america"]
	require.True(t, ok, "america not found in ShipMap")

	type mountKey struct {
		name    string
		percent float64
	}
	port, starboard := map[mountKey]int{}, map[mountKey]int{}
	vlsMounts := 0
	for _, launcher := range ship.Weapon.Missiles {
		require.False(t, launcher.Unloaded, "no unloaded VLS should remain")
		if !strings.HasPrefix(launcher.Name, "US/Mk41/") {
			continue
		}
		vlsMounts++
		bullet := launcher.PrimaryBulletName()
		if len(launcher.Loadout) > 0 {
			require.Len(t, launcher.Loadout, 1,
				"launcher %s must hold a single missile type", launcher.Name)
			bullet = launcher.Loadout[0].BulletName
		}
		require.NotEmpty(t, bullet, "launcher %s has no missile type", launcher.Name)
		key := mountKey{name: launcher.Name, percent: launcher.PosPercent}
		switch {
		case launcher.PosLateral < -0.05:
			port[key]++
		case launcher.PosLateral > 0.05:
			starboard[key]++
		}
	}

	require.Equal(t, 8, vlsMounts)
	require.Len(t, port, 3, "each side should have 3 Mk41 mounts")
	require.Equal(t, port, starboard, "port and starboard Mk41 mounts must mirror each other")
}
