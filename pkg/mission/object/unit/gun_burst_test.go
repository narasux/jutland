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
