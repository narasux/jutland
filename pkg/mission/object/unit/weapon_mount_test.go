package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestWeaponMetadataMountPosOverridesPosPercent 验证 pos 显式挂点完全覆盖旧的 posPercent。
// 场景：老配置只写 posPercent；新配置用 pos 同时给出 percent 与舷侧 lateral，
// 两套字段同时存在时不能把纵向位置取错或把横向偏移丢掉。
// 预期：Pos 非空时 MountPos 返回 Pos 的 percent/lateral；Pos 为空时回退到 PosPercent 且 lateral=0。
// 覆盖：两个表驱动输入，分别断言有/无 pos 的返回结构，防止初始化把 pos 当成 posPercent 的累加。
func TestWeaponMetadataMountPosOverridesPosPercent(t *testing.T) {
	cases := []struct {
		name string
		md   WeaponMetadata
		want WeaponMountPos
	}{
		{
			name: "explicit pos overrides",
			md: WeaponMetadata{
				PosPercent: 0.3,
				Pos:        &WeaponMountPos{Percent: -0.2, Lateral: 0.25},
			},
			want: WeaponMountPos{Percent: -0.2, Lateral: 0.25},
		},
		{
			name: "fallback to posPercent",
			md:   WeaponMetadata{PosPercent: -0.5},
			want: WeaponMountPos{Percent: -0.5},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.md.MountPos())
		})
	}
}

// TestWeaponMountOffsetRotatesWithHeading 验证纵向百分比与横向米偏移按舰体航向一起旋转。
// 场景：舰长 128 m（1 格）、全宽 25.6 m（0.2 格），纵向 percent 0.5（半舰长 = 0.25 格），
// 横向比例 0.5（舷边 = 0.1 格，右舷为正）；航向 0 时舰艏朝 -Y、右舷朝 +X，航向 90 时舰艏朝 +X、右舷朝 +Y。
// 预期：航向 0 偏移 (0.1,-0.25)；航向 90 偏移 (0.25,0.1)；失败说明横向比例没有按全宽换算，
// 或横向偏移没有随航向旋转。
// 覆盖：两次 weaponMountOffset 调用，分别断言 dx/dy 的浮点结果。
func TestWeaponMountOffsetRotatesWithHeading(t *testing.T) {
	dx, dy := weaponMountOffset(0, 128, 25.6, 0.5, 0.5)
	require.InDelta(t, 0.1, dx, 1e-9)
	require.InDelta(t, -0.25, dy, 1e-9)

	dx, dy = weaponMountOffset(90, 128, 25.6, 0.5, 0.5)
	require.InDelta(t, 0.25, dx, 1e-9)
	require.InDelta(t, 0.1, dy, 1e-9)
}

// TestGunFireSpawnsAtLateralMount 验证火炮从舷侧挂点而不是舰体中线出膛。
// 场景：舰长 128 m、全宽 25.6 m，航向 0，炮塔纵向 0、右舷横向比例 0.5（舷边 = 0.1 格）；
// 目标在舰心右前方，开火后炮弹起点应落在舰体右侧，而不是 (10,10) 中线。
// 预期：炮弹 CurPos.RX≈10.1、RY≈10；失败说明挂点横向比例没有进入实际 Fire 流程。
// 覆盖：构造测试炮弹模板与 AntiShip 火炮，设置 config/SimTick 后调用 Gun.Fire，断言首发生成位置。
func TestGunFireSpawnsAtLateralMount(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	SetSimTick(1)
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	const bulletName = "test/lateral-mount-shell"
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Name: bulletName, Type: objBullet.TypeShell, Diameter: 127, Damage: 10,
	}
	t.Cleanup(func() { delete(objBullet.Map, bulletName) })

	gun := &Gun{
		Name: "TestGun", BulletName: bulletName, BulletCount: 1, Range: 15,
		BulletSpeed: 0.2, AntiShip: true, PosPercent: 0, PosLateral: 0.5,
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		RightFiringArc: FiringArc{Start: 0, End: 180},
	}
	shooter := &BattleShip{
		Uid: "shooter", Length: 128, Width: 25.6,
		CurPos: objPos.NewR(10, 10), CurRotation: 0,
		BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid: "target", Length: 128, Width: 12.8,
		CurPos: objPos.NewR(15, 10), CurRotation: 0,
		BelongPlayer: faction.ComputerAlpha,
	}

	bullets := gun.Fire(shooter, target)
	require.Len(t, bullets, 1)
	require.InDelta(t, 10.1, bullets[0].CurPos.RX, 1e-9)
	require.InDelta(t, 10, bullets[0].CurPos.RY, 1e-9)
}

// TestGunInShotRangeUsesShipBearingForSideMount 验证舷侧挂点不会把正前方目标挤出射界。
// 场景：舰体在 (0,0) 朝北，右舷挂点在 (0.3,0)，目标正前方 (0,-5)，右射界 [0,150]；
// 若用挂点自身位置算方位，目标会偏到约 356°，既不在 [0,150] 也不在 [360,360]。
// 预期：InShotRange 以舰体中心判方位，返回 true；射程仍按挂点到目标的距离 5.01 格判断。
// 覆盖：同一目标分别以舰心、挂点作为方位点调用 InShotRange，断言舷侧挂点仍能对正前方开火。
func TestGunInShotRangeUsesShipBearingForSideMount(t *testing.T) {
	gun := &Gun{
		Range:          10,
		AntiShip:       true,
		LeftFiringArc:  FiringArc{Start: 360, End: 360},
		RightFiringArc: FiringArc{Start: 0, End: 150},
	}
	shipPos := objPos.NewR(0, 0)
	mountPos := objPos.NewR(0.3, 0)
	targetPos := objPos.NewR(0, -5)

	require.True(t, gun.InShotRange(0, shipPos, mountPos, targetPos))
	// 同一个挂点如果被误当作方位基准，就会落在右射界之外。
	require.False(t, gun.InShotRange(0, mountPos, mountPos, targetPos))
}

// TestUnloadedMissileLauncherKeepsCapacityButCannotFire 验证空 VLS 只保留容量、不能发射。
// 场景：8×9 通用垂发在弹种确定前以 unloaded 模板挂载，容量 72 格，但没有弹种和备弹。
// 预期：MagazineSize 返回 72、AmmoLeft 为 0、Reloaded 为 false、PrimaryBulletName 为空，
// MountStatus 显示容量 72 且 Empty=true，Fire 返回 nil。
// 覆盖：直接构造 Unloaded 发射架，逐项断言容量/空仓/不可发射，避免空发射架被当成满弹井。
func TestUnloadedMissileLauncherKeepsCapacityButCannotFire(t *testing.T) {
	launcher := &MissileLauncher{
		Name:        "empty-vls",
		DisplayName: "Mk41 VLS",
		BulletCount: 72,
		Unloaded:    true,
		ReloadTime:  0,
	}

	require.Equal(t, 72, launcher.MagazineSize())
	require.Equal(t, 0, launcher.AmmoLeft())
	require.False(t, launcher.Reloaded())
	require.Empty(t, launcher.PrimaryBulletName())
	require.Nil(t, launcher.Fire(nil, nil))

	status := launcher.MountStatus(0)
	require.Equal(t, 72, status.Capacity)
	require.True(t, status.Empty)
	require.False(t, status.Ready)
	require.Equal(t, 0, status.Ammo)
}
