package unit

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/config"
)

// TestShipWeaponReloadStatusUsesNextReadyMount 验证主炮装填状态取“最快就绪的那门”，并正确报告禁用。
// 场景：3 门主炮装填进度不同，单位面板要显示最近可开火的一门及倒计时，而不是第一门/平均值。
// 预期：Equipped=3、Ready=1、RemainingMillis=1000、Progress=0.5、Disabled=true。
// 覆盖：构造 3 门不同 ReloadStartTick 的主炮，调用 ReloadStatus(nowTick=600) 断言字段。
func TestShipWeaponReloadStatusUsesNextReadyMount(t *testing.T) {
	oldSettings := config.G
	config.G = &config.GameSettings{SpeedMultiplier: 1}
	t.Cleanup(func() { config.G = oldSettings })

	now := int64(600)
	weapon := ShipWeapon{
		MainGunDisabled: true,
		MainGuns: []*Gun{
			{ReloadStartTick: 0, ReloadTime: 1},
			{ReloadStartTick: 540, ReloadTime: 2},
			{ReloadStartTick: 480, ReloadTime: 4},
		},
	}

	status := weapon.ReloadStatus(WeaponTypeMainGun, now)
	if status.Equipped != 3 || status.Ready != 1 {
		t.Fatalf("equipment status = %+v, want 1/3 ready", status)
	}
	if status.RemainingMillis != 1_000 {
		t.Fatalf("remaining = %d, want 1000", status.RemainingMillis)
	}
	if math.Abs(status.Progress-0.5) > 1e-9 {
		t.Fatalf("progress = %v, want 0.5", status.Progress)
	}
	if !status.Disabled {
		t.Fatal("disabled weapon category reported as enabled")
	}
}

// TestTorpedoReloadStatusAccountsForShotIntervalAndReload 验证鱼雷装填状态同时考虑发射间隔与整管装填。
// 场景：一座发射器刚打完 4 根进入间隔，另一座在整管装填；面板应显示最近可再发射的时间。
// 预期：Ready=0、RemainingMillis=500、Progress=0.5。
// 覆盖：构造两座不同 LatestFireTick/ReloadStartTick 的发射器，调用 ReloadStatus(nowTick=600)。
func TestTorpedoReloadStatusAccountsForShotIntervalAndReload(t *testing.T) {
	oldSettings := config.G
	config.G = &config.GameSettings{SpeedMultiplier: 1}
	t.Cleanup(func() { config.G = oldSettings })

	now := int64(600)
	weapon := ShipWeapon{Torpedoes: []*TorpedoLauncher{
		{
			ReloadTime:     2,
			LatestFireTick: 570,
			ShotInterval:   1,
			BulletCount:    4,
		},
		{
			ReloadStartTick: 540,
			ReloadTime:      5,
			ShotInterval:    1,
			BulletCount:     4,
		},
	}}

	status := weapon.ReloadStatus(WeaponTypeTorpedo, now)
	if status.Ready != 0 || status.RemainingMillis != 500 {
		t.Fatalf("status = %+v, want next launcher in 500ms", status)
	}
	if math.Abs(status.Progress-0.5) > 1e-9 {
		t.Fatalf("progress = %v, want 0.5", status.Progress)
	}
}

// TestRocketReloadStatusUsesGroupInterval 验证火箭炮按“组间隔”而不是单发间隔计算下一次可发射时间。
// 场景：6 发 3 组、组间隔 4 秒、已打 2 发；面板应显示下一组剩余 3 秒，而不是 0.5 秒单发间隔。
// 预期：RemainingMillis=3000、Progress=0.25。
// 覆盖：构造带 ShotInterval/GroupInterval 的 RocketLauncher，调用 ReloadStatus(nowTick=600)。
func TestRocketReloadStatusUsesGroupInterval(t *testing.T) {
	oldSettings := config.G
	config.G = &config.GameSettings{SpeedMultiplier: 1}
	t.Cleanup(func() { config.G = oldSettings })

	weapon := ShipWeapon{Rockets: []*RocketLauncher{{
		RocketCount:           6,
		GroupCount:            3,
		ShotInterval:          0.5,
		GroupInterval:         4,
		ReloadTime:            8,
		LatestFireTick:        540,
		ShotCountBeforeReload: 2,
	}}}
	status := weapon.ReloadStatus(WeaponTypeRocket, 600)
	if status.RemainingMillis != 3_000 {
		t.Fatalf("remaining = %d, want 3000", status.RemainingMillis)
	}
	if math.Abs(status.Progress-0.25) > 1e-9 {
		t.Fatalf("progress = %v, want 0.25", status.Progress)
	}
}

// TestRocketMountStatusTracksSalvoAndReload 验证单座火箭发射器把“本轮余弹”和“整轮装填”分开计算。
// 场景：六联装火箭打完 2 发、发射间隔 1s、now=130（间隔过半）；另一座从 tick 100 开始整轮装填 45s、now=1450（过半）。
// 预期：未开火 6/6 就绪；齐射中途 4/6、进度 0.5、未就绪；整轮装填 0/6、进度 0.5、未就绪；失败意味着整轮装填仍显示满弹或把齐射间隔当成整轮。
// 覆盖：三种状态直接调用 MountStatus，断言 Rounds/Capacity/Ready/Progress，覆盖齐射间隔门与整轮装填门两条分支。
func TestRocketMountStatusTracksSalvoAndReload(t *testing.T) {
	previous := config.G
	config.G = &config.GameSettings{SpeedMultiplier: 1}
	t.Cleanup(func() { config.G = previous })

	full := &RocketLauncher{RocketCount: 6, GroupCount: 1, ShotInterval: 1, ReloadTime: 45}
	status := full.MountStatus(0)
	if !status.Ready || status.Rounds != 6 || status.Capacity != 6 || status.Progress != 1 {
		t.Fatalf("loaded status = %+v, want 6/6 ready", status)
	}

	midSalvo := &RocketLauncher{
		RocketCount: 6, GroupCount: 1, ShotInterval: 1, ReloadTime: 45,
		ShotCountBeforeReload: 2, LatestFireTick: 100,
	}
	status = midSalvo.MountStatus(130)
	if status.Ready || status.Rounds != 4 || status.Capacity != 6 || math.Abs(status.Progress-0.5) > 1e-9 {
		t.Fatalf("mid-salvo status = %+v, want 4/6 at half interval", status)
	}

	reloading := &RocketLauncher{
		RocketCount: 6, GroupCount: 1, ShotInterval: 1, ReloadTime: 45,
		ReloadStartTick: 100,
	}
	status = reloading.MountStatus(1450)
	if status.Ready || status.Rounds != 0 || status.Capacity != 6 || math.Abs(status.Progress-0.5) > 1e-9 {
		t.Fatalf("reloading status = %+v, want 0/6 at half reload", status)
	}
}

// TestReloadStatusAllReady 验证全部武器就绪时状态为满进度、零倒计时。
// 场景：副炮刚装填完/从未开火，面板应显示 1/1、100%、无倒计时，而不是残余进度。
// 预期：Ready=1、Progress=1、RemainingMillis=0。
// 覆盖：构造单门 ReloadStartTick=0/ReloadTime=1 的副炮，调用 ReloadStatus(nowTick=600)。
func TestReloadStatusAllReady(t *testing.T) {
	weapon := ShipWeapon{SecondaryGuns: []*Gun{{ReloadStartTick: 0, ReloadTime: 1}}}
	status := weapon.ReloadStatus(WeaponTypeSecondaryGun, 600)
	if status.Ready != 1 || status.Progress != 1 || status.RemainingMillis != 0 {
		t.Fatalf("status = %+v, want fully ready", status)
	}
}

// TestGunMountStatusTracksReloadProgress 验证单门炮的装填状态随游戏拍推进，装填完成后就绪。
// 场景：一门炮 tick 100 开火、ReloadTime=1s（60 拍），分别在 100/130/160 拍查询；另一门从未开火。
// 预期：100 拍 Progress=0、130 拍 Progress=0.5 且未就绪、160 拍 Ready=true 且 Progress=1；未开火炮始终就绪。
// 覆盖：显式 now 调用 Gun.MountStatus，断言 Ready 分支与 Progress 浮点容差，覆盖装填中/完成/未开火三条路径。
func TestGunMountStatusTracksReloadProgress(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	gun := &Gun{ReloadStartTick: 100, ReloadTime: 1}
	if status := gun.MountStatus(100); status.Ready || status.Progress != 0 {
		t.Fatalf("just fired status = %+v, want progress 0", status)
	}
	status := gun.MountStatus(130)
	if status.Ready || math.Abs(status.Progress-0.5) > 1e-9 {
		t.Fatalf("mid reload status = %+v, want 0.5 progress", status)
	}
	if status := gun.MountStatus(160); !status.Ready || status.Progress != 1 {
		t.Fatalf("finished status = %+v, want ready", status)
	}
	if status := (&Gun{ReloadTime: 3}).MountStatus(10_000); !status.Ready || status.Progress != 1 {
		t.Fatalf("unfired gun status = %+v, want ready", status)
	}
}

// TestMissileMountStatusReportsRoundsAndReload 验证导弹单座状态区分整仓装填、弹仓发射间隔与待发余弹。
// 场景：8 联装 ASROC 打空后 tick 100 开始 60s 整仓装填；双联装 RIM-2D 已打 1 发、tick 100 发射后 1s 间隔中。
// 预期：ASROC 在 130 拍 rounds=0 且未就绪；RIM-2D 在 130 拍 rounds=1、未就绪，160 拍间隔结束变就绪；满仓未发射时 rounds=capacity。
// 覆盖：三种发射器状态，断言 RoundsLeft/Capacity/Ready/Progress，覆盖 reload 与 shot interval 两个 gate。
func TestMissileMountStatusReportsRoundsAndReload(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	asroc := &MissileLauncher{
		BulletCount: 8, ShotInterval: 1, ReloadTime: 60,
		ReloadStartTick: 100, LatestFireTick: 100,
	}
	if status := asroc.MountStatus(130); status.Ready || status.RoundsLeft != 0 || status.Capacity != 8 {
		t.Fatalf("empty ASROC = %+v, want 0/8 reloading", status)
	}
	rim := &MissileLauncher{
		BulletCount: 2, ShotInterval: 1, ReloadTime: 15,
		LatestFireTick: 100, ShotCountBeforeReload: 1,
	}
	if status := rim.MountStatus(130); status.Ready || status.RoundsLeft != 1 {
		t.Fatalf("interval RIM-2D = %+v, want 1 round not ready", status)
	}
	if status := rim.MountStatus(160); !status.Ready || status.RoundsLeft != 1 {
		t.Fatalf("ready RIM-2D = %+v, want 1 round ready", status)
	}
	full := &MissileLauncher{BulletCount: 2, ReloadTime: 15}
	if status := full.MountStatus(100); !status.Ready || status.RoundsLeft != 2 {
		t.Fatalf("full launcher = %+v, want 2/2 ready", status)
	}
}

// TestMissileMountStatusReportsFiniteAmmoAndEmpty 验证有限备弹下余弹正确，打空后发射架保持空仓。
// 场景：双联装发射架弹库剩 4 发、本批已打 1 发；另一座在整仓装填；第三座弹库为 0 且本批已打光。
// 预期：有弹时 Ammo=5、RoundsLeft=1、Ready；整仓装填时 Progress=0.5、Ammo=4；
// 空弹时 Empty=true、Ready=false、Progress=0、Ammo=0；失败意味着有限备弹被当成无限弹或空仓仍显示就绪。
// 覆盖：三种 SpareAmmo/ShotCountBeforeReload/ReloadStartTick 组合，调用 MissileLauncher.MountStatus 断言新字段。
func TestMissileMountStatusReportsFiniteAmmoAndEmpty(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	partial := &MissileLauncher{
		BulletCount: 2, SpareAmmo: 4, ShotCountBeforeReload: 1,
	}
	if status := partial.MountStatus(100); !status.Ready || status.RoundsLeft != 1 || status.Ammo != 5 {
		t.Fatalf("partial launcher = %+v, want ready 1/2 with ammo 5", status)
	}
	reloading := &MissileLauncher{
		BulletCount: 2, ReloadTime: 1, ReloadStartTick: 100, SpareAmmo: 2,
	}
	status := reloading.MountStatus(130)
	if status.Ready || status.RoundsLeft != 0 || status.Ammo != 4 ||
		math.Abs(status.Progress-0.5) > 1e-9 {
		t.Fatalf("reloading launcher = %+v, want 0 rounds, ammo 4, progress 0.5", status)
	}
	empty := &MissileLauncher{
		BulletCount: 2, LatestFireTick: 100, ShotCountBeforeReload: 2,
	}
	status = empty.MountStatus(200)
	if !status.Empty || status.Ready || status.Progress != 0 || status.Ammo != 0 {
		t.Fatalf("empty launcher = %+v, want empty and not ready", status)
	}
}

// TestAnyReloadedSkipsDisabledAndReloadingGuns 验证 AnyReloaded 只为“未禁用且已装填”的炮返回 true。
// 场景：AI/玩家按下开火键时先问 AnyReloaded；若把装填中或整组禁用的炮算作可开火，会空放/绕过禁用。
// 预期：装填中 false；MainGunDisabled=true false；就绪且未禁用 true。
// 覆盖：固定 SimTick=10，分别构造三种 ShipWeapon 调用 AnyReloaded。
func TestAnyReloadedSkipsDisabledAndReloadingGuns(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	SetSimTick(10)
	reloading := &Gun{ReloadTime: 100, ReloadStartTick: 10, AntiShip: true}
	if (&ShipWeapon{MainGuns: []*Gun{reloading}}).AnyReloaded() {
		t.Fatal("reloading gun reported ready")
	}
	ready := &Gun{ReloadTime: 0, ReloadStartTick: 0, AntiShip: true}
	if (&ShipWeapon{MainGunDisabled: true, MainGuns: []*Gun{ready}}).AnyReloaded() {
		t.Fatal("disabled group reported ready")
	}
	if !(&ShipWeapon{MainGuns: []*Gun{ready}}).AnyReloaded() {
		t.Fatal("ready gun was skipped")
	}
}

// TestTorpedoReloadStatusKeepsUnfiredTubesReady 验证从未发射过的鱼雷管按“已就绪”处理，
// 不按 0 号游戏拍算出一段虚假装填倒计时。
// 场景：3 根鱼雷管，前两根从未发射（ReloadStartTick/LatestFireTick 均为 0），
// 第三根在 tick 600 发射并进入 ReloadTime=25s 的整管装填；面板传入的是拍（tick 时钟），
// 若把 0 号游戏拍当装填起点，会得到一段虚假的装填倒计时。
// 预期：now=660 拍时 Equipped=3、Ready=2、第三根剩余 1440 拍=24,000ms、Progress=0.04；
// now=1200 拍时剩余 15,000ms；now=2100 拍时 3 根全部就绪、Progress=1。
// 覆盖：构造三根鱼雷管，分别以 660/1200/2100 调用 ReloadStatus(WeaponTypeTorpedo)，断言 Ready/剩余时间/进度。
func TestTorpedoReloadStatusKeepsUnfiredTubesReady(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	weapon := ShipWeapon{Torpedoes: []*TorpedoLauncher{
		{ReloadTime: 25, ShotInterval: 1, BulletCount: 1},
		{ReloadTime: 25, ShotInterval: 1, BulletCount: 1},
		{ReloadTime: 25, ShotInterval: 1, BulletCount: 1, ReloadStartTick: 600, LatestFireTick: 600},
	}}

	status := weapon.ReloadStatus(WeaponTypeTorpedo, 660)
	if status.Ready != 2 || status.Equipped != 3 {
		t.Fatalf("status = %+v, want 2/3 ready", status)
	}
	if status.RemainingMillis != 24_000 {
		t.Fatalf("remaining = %dms, want 24000", status.RemainingMillis)
	}
	if math.Abs(status.Progress-0.04) > 1e-9 {
		t.Fatalf("progress = %v, want 0.04", status.Progress)
	}

	status = weapon.ReloadStatus(WeaponTypeTorpedo, 1_200)
	if status.RemainingMillis != 15_000 {
		t.Fatalf("remaining = %dms, want 15000", status.RemainingMillis)
	}

	status = weapon.ReloadStatus(WeaponTypeTorpedo, 2_100)
	if status.Ready != 3 || status.RemainingMillis != 0 || status.Progress != 1 {
		t.Fatalf("status = %+v, want all tubes ready", status)
	}
}

// TestRocketReloadStatusKeepsUnfiredLaunchersReady 验证未发射的火箭发射器按“已就绪”处理，
// 同样不应显示装填倒计时。
// 场景：1 座火箭发射器（6 发分 3 组、单发间隔 0.5s、组间隔 4s、整座装填 8s），
// 但 ReloadStartTick/LatestFireTick/ShotCountBeforeReload 全为 0，表示一发都没打过。
// 预期：ReloadStatus(WeaponTypeRocket, 120) 返回 Ready=1、RemainingMillis=0、Progress=1，
// 而不是凭空显示 8s 的整座装填进度。
// 覆盖：构造未发射的 RocketLauncher，调用一次 ReloadStatus 并断言三个字段。
func TestRocketReloadStatusKeepsUnfiredLaunchersReady(t *testing.T) {
	weapon := ShipWeapon{Rockets: []*RocketLauncher{{
		RocketCount:   6,
		GroupCount:    3,
		ShotInterval:  0.5,
		GroupInterval: 4,
		ReloadTime:    8,
	}}}

	status := weapon.ReloadStatus(WeaponTypeRocket, 120)
	if status.Ready != 1 || status.RemainingMillis != 0 || status.Progress != 1 {
		t.Fatalf("status = %+v, want ready launcher", status)
	}
}

// TestTorpedoReloadStatusUsesCurrentRoundDuration 验证鱼雷面板的进度和倒计时
// 使用当前装填轮次的时长：第一轮是快速装填，备雷用完后切到慢装填。
// 场景：同一座发射器先处于第 1 轮（快装 10s）的 50%，再进入第 2 轮（慢装 40s）的 50%；
// 面板若始终用 ReloadTime，会把第二轮 20 秒的等待显示成 5 秒。
// 预期：第 1 轮 Progress=0.5、RemainingMillis=5000；第 2 轮 Progress=0.5、RemainingMillis=20000。
// 覆盖：构造 ReloadRound=1/2、FastReloadTime=10、ReloadTime=40 的发射器，
// 分别调用 ReloadStatus 并断言聚合后的进度与剩余毫秒。
func TestTorpedoReloadStatusUsesCurrentRoundDuration(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	launcher := &TorpedoLauncher{
		ReloadStartTick: 1_000, LatestFireTick: 1_000, ShotInterval: 0,
		ReloadTime: 40, FastReloadTime: 10, FastReloadRounds: 1,
		ReloadRound: 1, BulletCount: 4,
	}
	weapon := ShipWeapon{Torpedoes: []*TorpedoLauncher{launcher}}

	fast := weapon.ReloadStatus(WeaponTypeTorpedo, 1_000+ReloadTicks(5))
	if math.Abs(fast.Progress-0.5) > 1e-9 || fast.RemainingMillis != 5_000 {
		t.Fatalf("fast round status = %+v, want progress 0.5 / remaining 5000", fast)
	}

	launcher.ReloadRound = 2
	slow := weapon.ReloadStatus(WeaponTypeTorpedo, 1_000+ReloadTicks(20))
	if math.Abs(slow.Progress-0.5) > 1e-9 || slow.RemainingMillis != 20_000 {
		t.Fatalf("slow round status = %+v, want progress 0.5 / remaining 20000", slow)
	}
}

// TestTorpedoMountStatusTracksSalvoAndReload 验证鱼雷管逐发与整轮装填的余雷/就绪状态。
// 场景：三联装鱼雷管在 1 秒发射间隔内已打 1 发；另一时刻进入 10 秒整轮装填；装填完成后。
// 预期：间隔内 rounds=2、Ready=false；整轮装填 rounds=0、Progress=0.1、Ready=false；
// 装填完成 rounds=3、Ready=true；失败意味着把发射间隔误当整轮装填，或余雷数不随装填清零。
// 覆盖：MountStatus 的 LatestFireTick/ShotInterval、ReloadStartTick 和完成分支。
func TestTorpedoMountStatusTracksSalvoAndReload(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	launcher := &TorpedoLauncher{
		BulletCount: 3, ShotInterval: 1, ReloadTime: 10,
		LatestFireTick: 90, ShotCountBeforeReload: 1,
	}
	status := launcher.MountStatus(100)
	if status.Rounds != 2 || status.Ready {
		t.Fatalf("salvo interval status = %+v, want 2 rounds not ready", status)
	}

	launcher = &TorpedoLauncher{
		BulletCount: 3, ShotInterval: 1, ReloadTime: 10,
		ReloadStartTick: 100, LatestFireTick: 100,
	}
	status = launcher.MountStatus(100 + ReloadTicks(1))
	if status.Rounds != 0 || status.Ready || math.Abs(status.Progress-0.1) > 1e-9 {
		t.Fatalf("reloading status = %+v, want 0 rounds / 0.1 progress", status)
	}

	status = launcher.MountStatus(100 + ReloadTicks(10))
	if status.Rounds != 3 || !status.Ready {
		t.Fatalf("reloaded status = %+v, want 3/3 ready", status)
	}
}
