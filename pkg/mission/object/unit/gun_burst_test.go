package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// newBurstTestGun 构造一座正前方全射界的测试炮，并注册测试炮弹。
// 副作用：写入 objBullet.Map 与 config.G，调用方负责在测试结束时恢复。
func newBurstTestGun(
	t *testing.T,
	bulletCount int,
	burstRounds int,
	burstInterval, reloadTime float64,
) (*Gun, *BattleShip, *BattleShip) {
	t.Helper()
	const bulletName = "test-burst-shell"
	previous, had := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{Name: bulletName, Type: objBullet.TypeShell, Damage: 1}
	t.Cleanup(func() {
		if had {
			objBullet.Map[bulletName] = previous
			return
		}
		delete(objBullet.Map, bulletName)
	})

	gun := &Gun{
		Name: "test-burst-gun", BulletName: bulletName,
		BulletCount: bulletCount, BurstRounds: burstRounds,
		BurstInterval: burstInterval, ReloadTime: reloadTime,
		Range: 10, BulletSpeed: 0.1, AntiShip: true,
		LeftFiringArc: FiringArc{Start: 180, End: 360}, RightFiringArc: FiringArc{Start: 0, End: 180},
	}
	shooter := &BattleShip{
		Uid: "shooter", Type: ShipTypeDestroyer, Name: "test-dd",
		CurHP: 100, CurPos: objPos.NewR(10, 10), CurRotation: 90,
		BelongPlayer: faction.HumanAlpha, Length: 100, Width: 10,
	}
	target := &BattleShip{
		Uid: "target", Type: ShipTypeDestroyer, Name: "test-target",
		CurHP: 100, CurPos: objPos.NewR(12, 10),
		BelongPlayer: faction.ComputerAlpha,
	}
	return gun, shooter, target
}

// TestGunBurstFiresRoundsAcrossTicks 验证点射按 burstInterval 分拍出膛，而不是同拍齐射。
// 场景：730 这类高射速炮用 burstRounds=4、burstInterval=0.01（0.6 拍）模拟连发；
// 若仍按 bulletCount 同拍打完，单拍会同时出现 4 发，观感和命中方差都偏大。
// 预期：第 1 拍出 1 发，同拍重复调用为 0；第 2 拍 1 发，第 3 拍 2 发后本轮结束；
// 装填 0.1 秒（6 拍）内不再出弹，第 7 拍开始下一轮。
// 覆盖：注册测试炮弹，逐拍调用 Gun.Fire 统计返回弹数，覆盖点射间隔与整轮装填两条分支。
func TestGunBurstFiresRoundsAcrossTicks(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	gun, shooter, target := newBurstTestGun(t, 1, 4, 0.01, 0.1)

	SetSimTick(1)
	require.Len(t, gun.Fire(shooter, target), 1, "点射首拍应出 1 发")
	require.Empty(t, gun.Fire(shooter, target), "同拍内不应重复出弹")

	SetSimTick(2)
	require.Len(t, gun.Fire(shooter, target), 1, "第二拍按间隔再出 1 发")

	SetSimTick(3)
	require.Len(t, gun.Fire(shooter, target), 2, "第三拍补齐本轮剩余 2 发")

	for tick := int64(4); tick <= 6; tick++ {
		SetSimTick(tick)
		require.Empty(t, gun.Fire(shooter, target), "整轮打完后应等待 reloadTime")
	}

	SetSimTick(7)
	require.Len(t, gun.Fire(shooter, target), 1, "装填完成后应开始下一轮点射")
}

// TestGunWithoutBurstKeepsSameTickSalvo 验证未配置点射时保持原来的同拍齐射行为。
// 场景：双联装等传统多管炮只写 bulletCount，没有 burstRounds/burstInterval。
// 预期：一次 Fire 同时返回 bulletCount 发，紧接着同拍再调用返回空；失败意味着点射改造破坏了旧配置。
// 覆盖：bulletCount=2、burstRounds=0 的 Gun，连续两次 Fire 断言弹数与装填状态。
func TestGunWithoutBurstKeepsSameTickSalvo(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	gun, shooter, target := newBurstTestGun(t, 2, 0, 0, 1)

	SetSimTick(1)
	require.Len(t, gun.Fire(shooter, target), 2, "未配置点射时应同拍打出全部炮管")
	require.Empty(t, gun.Fire(shooter, target), "同拍再次调用应处于装填")
}

// TestGunBurstDoesNotDumpInterruptedRounds 验证点射被打断后不会把欠账一次性补射。
// 场景：1130 这类 0.0055 秒间隔的炮在目标短暂转出射程后重新入界；若按点射起始拍
// 累计欠账，恢复后的第一拍会同时甩出十几发，观感像霰弹枪而不是连续弹链。
// 预期：恢复射界后的单拍出弹不超过一个正常拍的量（0.0055 秒间隔约 3~4 发），
// 而不是把中断期间的欠账全部补上。
// 覆盖：burstRounds=20、burstInterval=0.0055，先正常打两拍，再让目标离程 8 拍，
// 回到射程后断言单拍发数不超过 4。
func TestGunBurstDoesNotDumpInterruptedRounds(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	gun, shooter, target := newBurstTestGun(t, 1, 20, 0.0055, 1)

	SetSimTick(1)
	require.Len(t, gun.Fire(shooter, target), 1, "点射首拍应出 1 发")
	SetSimTick(2)
	require.Len(t, gun.Fire(shooter, target), 3, "第二拍应按 0.33 拍间隔出 3 发")

	farPos := target.CurPos
	target.CurPos = objPos.NewR(100, 100)
	for tick := int64(3); tick <= 10; tick++ {
		SetSimTick(tick)
		require.Empty(t, gun.Fire(shooter, target), "目标离程期间不应出弹")
	}

	target.CurPos = farPos
	SetSimTick(11)
	require.LessOrEqual(t, len(gun.Fire(shooter, target)), 4, "恢复射界后不应补射中断期间的欠账")
}

// TestGunBurstSpreadsSameTickRoundsAlongTrajectory 验证同一拍交付的点射按亚拍时刻拉开间距。
// 场景：60 拍/秒下 0.0055 秒间隔的炮一拍要出 3 发；若都从炮口原点生成，它们完全重叠，
// 弹链可见间距被锁死在 1 拍上，1130 看起来会和 730 一样稀。
// 预期：同一拍 3 发沿弹道依次相隔 intervalTicks × bulletSpeed（约 297 个坐标单位），
// 首发射在炮口、末发最靠近炮口，而不是三发同点。
// 覆盖：burstRounds=10、burstInterval=0.0055、bulletSpeed=900，打两拍后取第二拍 3 发，
// 断言相邻两发的 RX 差约为 0.33 × 900 且依次递减。
func TestGunBurstSpreadsSameTickRoundsAlongTrajectory(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		SetSimTick(oldTick)
	})

	gun, shooter, target := newBurstTestGun(t, 1, 10, 0.0055, 1)
	gun.BulletSpeed = 900

	SetSimTick(1)
	require.Len(t, gun.Fire(shooter, target), 1, "点射首拍应出 1 发")
	SetSimTick(2)
	bullets := gun.Fire(shooter, target)
	require.Len(t, bullets, 3, "第二拍应出 3 发")

	spacing := 0.33 * 900
	for i := 1; i < len(bullets); i++ {
		got := bullets[i-1].CurPos.RX - bullets[i].CurPos.RX
		require.InDelta(t, spacing, got, 2, "同拍两发应沿弹道相隔一个亚拍的距离")
	}
	require.Greater(t, bullets[0].CurPos.RX, bullets[len(bullets)-1].CurPos.RX, "先到的弹应更靠近目标")
}
