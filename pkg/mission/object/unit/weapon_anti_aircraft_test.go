package unit

import "testing"

// TestPlaneWeaponAntiAircraftReadyIncludesLoadedMissiles 验证对舰攻击机的自卫判定会识别待发空对空导弹。
// 场景：只挂混合导弹仓而不带机炮的对舰攻击机，分别装入仅对舰、对空待发、对空打空与禁用的发射架。
// 预期：对空弹仍有待发弹时为 true，仅对舰或对空打空/禁用时为 false；失败意味着攻击机不会用空对空导弹自卫。
// 覆盖：四个表驱动构造分别覆盖仅对舰、对空可用、对空 Loaded 清零与 Disabled 分支，均直接调用 AntiAircraftReady。
func TestPlaneWeaponAntiAircraftReadyIncludesLoadedMissiles(t *testing.T) {
	cases := []struct {
		name    string
		missile *MissileLauncher
		want    bool
	}{
		{
			name: "anti-ship-only",
			missile: &MissileLauncher{
				AntiShip: true, LoadedTotal: 1,
				Loadout: []MissileAmmo{{AntiShip: true, Count: 1, Loaded: 1}},
			},
		},
		{
			name: "anti-air-air-ready",
			missile: &MissileLauncher{
				AntiAircraft: true, LoadedTotal: 1,
				Loadout: []MissileAmmo{{AntiAircraft: true, Count: 1, Loaded: 1}},
			},
			want: true,
		},
		{
			name: "anti-air-air-empty",
			missile: &MissileLauncher{
				AntiAircraft: true,
				Loadout:      []MissileAmmo{{AntiAircraft: true, Count: 1, Loaded: 0}},
			},
		},
		{
			name: "anti-air-disabled",
			missile: &MissileLauncher{
				AntiAircraft: true, LoadedTotal: 1, Disable: true,
				Loadout: []MissileAmmo{{AntiAircraft: true, Count: 1, Loaded: 1}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			weapon := &PlaneWeapon{Missiles: []*MissileLauncher{tc.missile}}
			if got := weapon.AntiAircraftReady(); got != tc.want {
				t.Fatalf("AntiAircraftReady() = %v, want %v", got, tc.want)
			}
		})
	}
}
