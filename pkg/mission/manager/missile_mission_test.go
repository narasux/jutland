package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/observer"
)

// missileMissionObserver 只统计导弹发射与击落，供测试关冒烟用。
type missileMissionObserver struct {
	shots int
	kills int
}

func (o *missileMissionObserver) OnShot(shot observer.Shot) {
	if shot.AmmoType == string(objBullet.TypeMissile) {
		o.shots++
	}
}

func (o *missileMissionObserver) OnHit(hit observer.Hit) {
	if hit.AmmoType == string(objBullet.TypeMissile) && hit.Killed {
		o.kills++
	}
}

func (o *missileMissionObserver) OnSink(observer.Sink) {}
func (o *missileMissionObserver) OnLoss(observer.Loss) {}

// TestMissileTestMissionFiresAndKillsPlanes 验证导弹测试关能完整跑通：
// 威克岛机场起飞 D3A1/B5N2，两艘长滩用 RIM-2D / RIM-8G 拦截，导弹确实击落飞机。
// 场景：加载 MissileTest（P1），注入 SimClockMillis 让机场起飞冷却按模拟拍推进，
// 跑 1800 拍（30 秒）——固定墙钟会让机场永远停在第一波，这是无头模拟的常见坑。
// 预期：每拍 Update 无错误；观测到至少 1 枚导弹发射、至少 1 架飞机被导弹击落；
// 两艘长滩至少还有 1 艘存活（首波不会瞬间全灭）。
// 覆盖：整关 New/Update、机场警戒起飞、shipFireTargets 导弹目标分配、
// missile 制导/近炸伤害与 observer 事件链。
func TestMissileTestMissionFiresAndKillsPlanes(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	restoreClock := objUnit.SetNowMillis(objUnit.SimClockMillis(0))
	t.Cleanup(restoreClock)

	m := New("MissileTest", faction.SideP1)
	m.Resize(1280, 720)
	m.headless = true
	recorder := &missileMissionObserver{}
	m.SetObserver(recorder)

	for range 1800 {
		_, err := m.Update()
		require.NoError(t, err)
	}

	require.Greater(t, recorder.shots, 0, "整场没有导弹发射，长滩的导弹没有接战")
	require.Greater(t, recorder.kills, 0, "导弹没有击落任何飞机")

	alive := 0
	for _, ship := range m.state.Arena.Ships {
		if ship.BelongPlayer == faction.HumanAlpha && ship.Type == objUnit.ShipTypeCruiser && ship.CurHP > 0 {
			alive++
		}
	}
	require.Greater(t, alive, 0, "两艘长滩在首波空袭中全灭")
}
