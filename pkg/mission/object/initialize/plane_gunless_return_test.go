package initialize

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestJ35WithdrawsWhenAirMissilesExhausted 验证实际 J-35 配置在空空导弹打空后返航，不再尾随敌机。
// 场景：planes.json5 的 J-35 仅挂内置弹舱 6 枚霹雳-15，没有机炮、对空火箭或自卫机炮标记；
// 从初始化后的真实模板生成飞机，再把全部空空导弹清零。
// 预期：导弹未打空时 MustReturn=false；清零后 HasLoadedAntiAircraftMissile=false 且 MustReturn=true；
// 失败说明 J-35 仍会落入“只凭燃油返航”的老式战斗机分支，继续追着敌机吃自卫机枪。
// 覆盖：从 PlaneMap 取实际 J-35 模板，断言挂载特征，并沿导弹待发到打空两种状态调用 MustReturn。
func TestJ35WithdrawsWhenAirMissilesExhausted(t *testing.T) {
	plane := objUnit.NewPlane(
		"J-35", objPos.NewR(0, 0), 0, "", faction.HumanAlpha,
	)
	require.NotEmpty(t, plane.Weapon.Missiles, "J-35 应挂有霹雳-15")
	require.Empty(t, plane.Weapon.Guns, "J-35 没有机炮")
	require.Empty(t, plane.Weapon.Rockets, "J-35 没有对空火箭")
	require.False(t, plane.DefensiveCannons, "J-35 没有自卫机炮")
	require.False(t, plane.MustReturn(), "空空导弹未打空时应继续接敌")

	for _, launcher := range plane.Weapon.Missiles {
		if launcher == nil {
			continue
		}
		if len(launcher.Loadout) > 0 {
			for i := range launcher.Loadout {
				launcher.Loadout[i].Loaded = 0
				launcher.Loadout[i].Spare = 0
			}
			continue
		}
		launcher.ShotCountBeforeReload = launcher.MagazineSize()
	}

	require.False(t, plane.Weapon.HasLoadedAntiAircraftMissile(), "测试应打空全部空空导弹")
	require.True(t, plane.MustReturn(), "没有机炮的 J-35 打空导弹后应返航")
}
