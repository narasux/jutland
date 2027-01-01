package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	"github.com/narasux/jutland/pkg/mission/observer"
	"github.com/narasux/jutland/pkg/mission/state"
)

// planeMissileMissionObserver 记录机载导弹第一次发射的位置与命中情况。
type planeMissileMissionObserver struct {
	manager            *MissionManager
	planeShots         int
	planeHits          int
	firstShotTick      int64
	firstFireDistance  float64
	firstPlaneDistance float64
	minFireDistance    float64
}

func (o *planeMissileMissionObserver) OnShot(shot observer.Shot) {
	if !shot.ShooterIsPlane || shot.AmmoType != string(objBullet.TypeMissile) {
		return
	}
	if o.planeShots == 0 {
		o.firstShotTick = shot.Tick
		o.firstFireDistance = shot.FireDistance
		if plane := o.manager.state.Arena.Planes[shot.ShooterUID]; plane != nil {
			for _, airfield := range o.manager.state.Arena.Airfields {
				o.firstPlaneDistance = plane.CurPos.Distance(airfield.BasePos())
				break
			}
		}
	}
	if o.minFireDistance == 0 || shot.FireDistance < o.minFireDistance {
		o.minFireDistance = shot.FireDistance
	}
	o.planeShots++
}

func (o *planeMissileMissionObserver) OnHit(hit observer.Hit) {
	if hit.ShooterIsPlane && hit.AmmoType == string(objBullet.TypeMissile) {
		o.planeHits++
	}
}

func (o *planeMissileMissionObserver) OnSink(observer.Sink) {}
func (o *planeMissileMissionObserver) OnLoss(observer.Loss) {}

// TestPlaneMissileTestMissionFliesOutBeforeLaunch 验证试射关的机载导弹先飞出去再发射。
// 场景：PlaneMissileTest 的特殊攻击机 A 在 (161,166) 机场，P2 的樫野运输舰在正北 76 格；
// 导弹 180 km 按空战比例尺是 45 格，飞机作战半径 512.5 格。运行 3600 拍（60 秒）。
// 预期：观测到至少 2 枚机载导弹发射和至少 1 次命中；第一次发射距离目标 ≤ 43 格（95% 发射窗口约 42.75 格），
// 当时飞机离机场至少 10 格且首发射击发生在开局 1 秒以后，说明不是甲板/基地附近立即发射。
// 六枚导弹以 0.5 秒快速点射，所有机载导弹发射时距目标都大于 20 格（没有飞到目标上空）；
// 同时任务应以击沉靶舰成功结束。
// 覆盖：整关加载、机场警戒起飞、PlaneAttack 追踪、updatePlaneWeaponFire 发射、导弹制导与命中事件链。
func TestPlaneMissileTestMissionFliesOutBeforeLaunch(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	m := New("PlaneMissileTest", faction.SideP1)
	m.Resize(1280, 720)
	m.headless = true
	recorder := &planeMissileMissionObserver{manager: m}
	m.SetObserver(recorder)

	for range 3600 {
		_, err := m.Update()
		require.NoError(t, err)
	}

	t.Logf(
		"first plane missile: tick=%d planeFromBase=%.1f fireDistance=%.1f minFireDistance=%.1f shots=%d hits=%d",
		recorder.firstShotTick, recorder.firstPlaneDistance, recorder.firstFireDistance,
		recorder.minFireDistance, recorder.planeShots, recorder.planeHits,
	)
	require.GreaterOrEqual(t, recorder.planeShots, 2, "整场没有足够的机载导弹发射")
	require.Greater(t, recorder.planeHits, 0, "机载导弹没有命中运输舰")
	require.Greater(t, recorder.firstShotTick, int64(60), "机载导弹在 1 秒内就发射了")
	require.Less(t, recorder.firstFireDistance, 43.0, "反舰导弹应在 95% 发射窗口内才开火")
	require.Greater(t, recorder.firstPlaneDistance, 10.0, "飞机在基地附近就发射了导弹")
	require.Greater(t, recorder.minFireDistance, 20.0, "飞机飞到目标上空才发射")
	require.Equal(t, state.MissionSuccess, m.state.Core.MissionStatus, "试射关没有以击沉靶舰结束")
}
