package bullet

import (
	"image/color"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/mission/object/trail"
	bulletImg "github.com/narasux/jutland/pkg/resources/images/bullet"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

// TestHasAirburst 验证对空近炸只在有爆炸半径且目标为飞机时启用。
// 场景：BlastRadius=0.32 的弹药依次把目标设为 plane、ship，再在 plane 下把半径清零。
// 预期：仅 (0.32, plane) 返回 true，ship 与零半径均 false；失败意味着对舰炮弹误触发空爆。
// 覆盖：三次调用 HasAirburst，锁死半径大于 0 与目标类型两个条件的与逻辑。
func TestHasAirburst(t *testing.T) {
	bt := &Bullet{BlastRadius: 0.32, TargetObjType: object.TypePlane}
	assert.True(t, bt.HasAirburst())

	bt.TargetObjType = object.TypeShip
	assert.False(t, bt.HasAirburst())

	bt.TargetObjType = object.TypePlane
	bt.BlastRadius = 0
	assert.False(t, bt.HasAirburst())
}

// TestNewCopiesTemplateByValue 验证 New 按值拷贝弹药模板，实例修改不回写全局 Map。
// 场景：注册 Damage=42、Diameter=127 模板，从 (3,4) 向 (5,6) 发射后把实例 Damage 改为 99。
// 预期：模板仍为 42；实例保留 Name/Type/Diameter，CurPos、Plunge、Speed、Life、阵营取发射参数。
// 覆盖：Cleanup 恢复 Map；断言模板与实例 10 处字段，防共享指针串改同型弹药。
func TestNewCopiesTemplateByValue(t *testing.T) {
	const name = "test/shallow-copy"
	original, existed := Map[name]
	t.Cleanup(func() {
		if existed {
			Map[name] = original
			return
		}
		delete(Map, name)
	})

	Map[name] = &Bullet{
		Name:     name,
		Type:     TypeShell,
		Diameter: 127,
		Damage:   42,
		CurPos:   objPos.NewR(99, 99),
	}

	b := New(
		name,
		objPos.NewR(3, 4),
		objPos.NewR(5, 6),
		"shooter",
		object.TypeShip,
		faction.HumanAlpha,
		object.TypeShip,
		1.5,
		20,
		0.4,
	)
	b.Damage = 99

	assert.Equal(t, 42.0, Map[name].Damage)
	assert.Equal(t, name, b.Name)
	assert.Equal(t, TypeShell, b.Type)
	assert.Equal(t, 127, b.Diameter)
	assert.Equal(t, 3.0, b.CurPos.RX)
	assert.Equal(t, 4.0, b.CurPos.RY)
	assert.Equal(t, 0.4, b.Plunge)
	assert.Equal(t, 1.5, b.Speed)
	assert.Equal(t, 20, b.Life)
	assert.Equal(t, faction.HumanAlpha, b.BelongPlayer)
}

// TestNewMissileAcceleratesFromLaunchSpeed 验证导弹从离架低速逐拍加速、封顶巡逻速度，且速度档不改变加速过程。
// 场景：弹药模板 launchSpeedRatio=0.2、accelerationTime=1，分别把 SpeedMultiplier 设为
// 慢/标准/快，所有档位都以 0.3 格/拍巡航；旧实现 New 直接把 Speed 设为巡航速度，导弹没有起飞段。
// 预期：三档离架都是 0.06 格/拍、每拍 +0.004，60 拍后封顶 0.3；BoostDistance 都是 10.8 格，
// 速度档只影响每帧推进拍数，不应改变单拍加速或起飞段长度。
// 覆盖：New 的起飞速度与加速度换算、Forward 的加速/封顶分支；普通弹药配置不加速时保持匀速。
func TestNewMissileAcceleratesFromLaunchSpeed(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const missileName = "test/accelerating-missile"
	oldMissile, hadMissile := Map[missileName]
	Map[missileName] = &Bullet{
		Name:             missileName,
		Type:             TypeMissile,
		LaunchSpeedRatio: 0.2,
		AccelerationTime: 1,
	}
	t.Cleanup(func() {
		if hadMissile {
			Map[missileName] = oldMissile
		} else {
			delete(Map, missileName)
		}
	})

	cases := []struct {
		name          string
		multiplier    float64
		speed         float64
		wantLaunch    float64
		wantAccel     float64
		ticksToCruise int
	}{
		{"slow", config.SpeedSlowMultiplier, 0.3, 0.06, 0.004, 60},
		{"standard", config.SpeedStandardMultiplier, 0.3, 0.06, 0.004, 60},
		{"fast", config.SpeedFastMultiplier, 0.3, 0.06, 0.004, 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config.G.SpeedMultiplier = tc.multiplier
			bt := New(
				missileName,
				objPos.NewR(0, 0), objPos.NewR(0, 10),
				"shooter", object.TypeShip, faction.HumanAlpha, object.TypeShip,
				tc.speed, 100, 0,
			)

			assert.InDelta(t, tc.speed, bt.MaxSpeed, 1e-9)
			assert.InDelta(t, tc.wantLaunch, bt.Speed, 1e-9)
			assert.InDelta(t, 10.8, bt.BoostDistance(), 1e-9)

			bt.Forward()
			assert.InDelta(t, tc.wantLaunch+tc.wantAccel, bt.Speed, 1e-9)
			for i := 1; i < tc.ticksToCruise; i++ {
				bt.Forward()
			}
			assert.InDelta(t, tc.speed, bt.Speed, 1e-9)

			bt.Forward()
			assert.InDelta(t, tc.speed, bt.Speed, 1e-9, "speed must not exceed cruise speed")
		})
	}

	t.Run("unconfigured ammo stays steady", func(t *testing.T) {
		const shellName = "test/steady-shell"
		oldShell, hadShell := Map[shellName]
		Map[shellName] = &Bullet{Name: shellName, Type: TypeShell}
		t.Cleanup(func() {
			if hadShell {
				Map[shellName] = oldShell
			} else {
				delete(Map, shellName)
			}
		})

		bt := New(
			shellName,
			objPos.NewR(0, 0), objPos.NewR(0, 10),
			"shooter", object.TypeShip, faction.HumanAlpha, object.TypeShip,
			0.25, 100, 0,
		)
		for i := 0; i < 10; i++ {
			bt.Forward()
		}
		assert.InDelta(t, 0.25, bt.Speed, 1e-9)
		assert.Zero(t, bt.BoostDistance())
	})
}

// TestPlungeForRangeIsMonotonic 验证落角随射程百分比单调不减，近距离为平射。
// 场景：炮弹按射程从近到远计算落角；若出现回落，弹道会在中段突然变平，命中/危险界计算随之跳变。
// 预期：射程 0 与 PlungeRangeStart 落角为 0；射程 1 为 1；0..1 采样全程不减且在 [0,1]。
// 覆盖：断言三个端点，再以 0.02 步长遍历并比较相邻值。
func TestPlungeForRangeIsMonotonic(t *testing.T) {
	if got := PlungeForRange(0); got != 0 {
		t.Fatalf("plunge at 0 range = %v, want 0", got)
	}
	if got := PlungeForRange(PlungeRangeStart); got != 0 {
		t.Fatalf("plunge at start range = %v, want 0", got)
	}
	if got := PlungeForRange(1); got != 1 {
		t.Fatalf("plunge at max range = %v, want 1", got)
	}
	prev := -1.0
	for p := 0.0; p <= 1.0; p += 0.02 {
		got := PlungeForRange(p)
		if got < prev {
			t.Fatalf("plunge decreases at rangePercent=%v: %v < %v", p, got, prev)
		}
		if got < 0 || got > 1 {
			t.Fatalf("plunge out of range at %v: %v", p, got)
		}
		prev = got
	}
}

// TestDangerSpaceShrinksWithPlunge 验证危险界随落角增大而收窄：平射无限，垂直吊射最小。
// 场景：平射炮弹沿瞄准线有很长危险界；大落角炮弹只在一个短区间内可命中，超过即落水。
// 预期：Plunge=0 返回 +Inf；Plunge=1 返回 dangerHeight/dangerTanRef；中等落角大于垂直落角。
// 覆盖：构造三颗不同 Plunge 的 Bullet，调用 DangerSpace 断言端点与单调性。
func TestDangerSpaceShrinksWithPlunge(t *testing.T) {
	flat := &Bullet{Plunge: 0}
	if !math.IsInf(flat.DangerSpace(), 1) {
		t.Fatalf("flat danger space = %v, want +Inf", flat.DangerSpace())
	}
	steep := &Bullet{Plunge: 1}
	if got, want := steep.DangerSpace(), dangerHeight/dangerTanRef; math.Abs(got-want) > 1e-9 {
		t.Fatalf("steep danger space = %v, want %v", got, want)
	}
	mid := &Bullet{Plunge: PlungeForRange(0.55)}
	if mid.DangerSpace() <= steep.DangerSpace() {
		t.Fatalf("mid danger space = %v, want larger than steep %v", mid.DangerSpace(), steep.DangerSpace())
	}
}

// TestPassedAimOnlyForPlunging 验证只有吊射弹药会在越过瞄准点一个危险界后判定落水。
// 场景：平射炮弹沿地面飞行，不应“越过”瞄准点；大落角炮弹在瞄准点后方一个危险界即落水。
// 预期：Plunge=0 永远 false；Plunge=1 在瞄准点后方 9 格为 true；距瞄准点 0.01 格时为 false。
// 覆盖：构造三颗 Bullet，设置 TargetPos/CurPos，调用 PassedAim 断言。
func TestPassedAimOnlyForPlunging(t *testing.T) {
	flat := &Bullet{Plunge: 0, Rotation: 0, TargetPos: objPos.NewR(10, 10), CurPos: objPos.NewR(10, 1)}
	if flat.PassedAim() {
		t.Fatal("flat bullet should never pass its aim point")
	}
	steep := &Bullet{Plunge: 1, Rotation: 0, TargetPos: objPos.NewR(10, 10), CurPos: objPos.NewR(10, 1)}
	if !steep.PassedAim() {
		t.Fatal("steep bullet should pass its aim point after a danger space")
	}
	near := &Bullet{Plunge: 1, Rotation: 0, TargetPos: objPos.NewR(10, 10), CurPos: objPos.NewR(10, 9.99)}
	if near.PassedAim() {
		t.Fatal("steep bullet at the aim point should not have passed it yet")
	}
}

// TestShellTrailWaitsForHalfCell 验证炮弹尾迹按累计 0.5 格采样且前 10 拍不生成。
// 场景：TypeShell、Speed=0.2、ForwardAge=11；连续三次调用 GenTrails，不推进年龄。
// 预期：前两次累计 0.2/0.4 格返回 nil，第三次 0.6 格生成 1 条矩形尾迹，余量 0.1。
// 覆盖：断言前两次长度为 0、第三次长度为 1 且 Shape=TrailShapeRect。
func TestShellTrailWaitsForHalfCell(t *testing.T) {
	bt := &Bullet{
		Type:       TypeShell,
		ForwardAge: 11,
		Speed:      0.2,
		HitObjType: object.TypeNone,
	}
	if trails := bt.GenTrails(); trails != nil {
		t.Fatalf("first step trails = %d, want 0", len(trails))
	}
	if trails := bt.GenTrails(); trails != nil {
		t.Fatalf("second step trails = %d, want 0", len(trails))
	}
	trails := bt.GenTrails()
	if len(trails) != 1 {
		t.Fatalf("third step trails = %d, want 1", len(trails))
	}
	if trails[0].Shape != textureImg.TrailShapeRect {
		t.Fatalf("shape = %v, want rect", trails[0].Shape)
	}
}

// TestRocketTrailAlternatesEveryThirdTick 验证火箭尾迹每 3 拍一个圆点并交替尾焰/灰烟。
// 场景：TypeRocket、Speed=0.4、CurPos=(1,1)，把 ForwardAge 依次设为 2/3/4/6 调用 GenTrails。
// 预期：2、4 拍无尾迹；3 拍为 1 个 Orange 尾焰；6 拍为 1 个 DarkSilver 烟点。
// 覆盖：断言数量与颜色，覆盖模 3 取点和奇偶颜色分支。
func TestRocketTrailAlternatesEveryThirdTick(t *testing.T) {
	bt := &Bullet{
		Type:       TypeRocket,
		Speed:      0.4,
		HitObjType: object.TypeNone,
		CurPos:     objPos.NewR(1, 1),
	}
	bt.ForwardAge = 2
	if trails := bt.GenTrails(); trails != nil {
		t.Fatalf("age 2 trails = %d, want 0", len(trails))
	}
	bt.ForwardAge = 3
	flame := bt.GenTrails()
	if len(flame) != 1 || flame[0].Color != colorx.Orange {
		t.Fatalf("age 3 trails = %d color %v, want one orange flame", len(flame), colorOf(flame))
	}
	bt.ForwardAge = 4
	if trails := bt.GenTrails(); trails != nil {
		t.Fatalf("age 4 trails = %d, want 0", len(trails))
	}
	bt.ForwardAge = 6
	smoke := bt.GenTrails()
	if len(smoke) != 1 || smoke[0].Color != colorx.DarkSilver {
		t.Fatalf("age 6 trails = %d color %v, want one smoke puff", len(smoke), colorOf(smoke))
	}
}

func colorOf(trails []*trail.Trail) color.Color {
	if len(trails) == 0 {
		return nil
	}
	return trails[0].Color
}

// TestTurnTowardsTakesShortestArc 验证转向走最短弧并受单帧最大转角限制。
// 场景：炮弹/鱼雷从 350° 追 10° 时，应向右 +20° 而不是向左 -340°；大角度差要按 maxDelta 分帧转。
// 预期：顺时针跨 0° 得 355；逆时针得 5；0→90 且 maxDelta=2 得 2；maxDelta 足够时到 90；maxDelta=0 直指目标。
// 覆盖：表驱动五组 (current,target,maxDelta)，调用 turnTowards 断言结果。
func TestTurnTowardsTakesShortestArc(t *testing.T) {
	testCases := []struct {
		name     string
		current  float64
		target   float64
		maxDelta float64
		want     float64
	}{
		{name: "clockwise wrap", current: 350, target: 10, maxDelta: 5, want: 355},
		{name: "counter-clockwise wrap", current: 10, target: 350, maxDelta: 5, want: 5},
		{name: "clamp to max delta", current: 0, target: 90, maxDelta: 2, want: 2},
		{name: "reaches target when allowed", current: 0, target: 90, maxDelta: 200, want: 90},
		{name: "zero delta aims directly", current: 0, target: 90, maxDelta: 0, want: 90},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := turnTowards(testCase.current, testCase.target, testCase.maxDelta)
			if math.Abs(got-testCase.want) > 1e-9 {
				t.Fatalf("turnTowards(%v, %v, %v) = %v, want %v",
					testCase.current, testCase.target, testCase.maxDelta, got, testCase.want)
			}
		})
	}
}

// TestSteerTowardsRequiresGuidance 验证没有 Guidance 的普通弹药不会被转向，有制导才按最大转角转向。
// 场景：普通炮弹/炸弹应保持发射朝向；制导鱼雷/导弹才允许朝目标修正。
// 预期：无 Guidance 时 Rotation 保持 0；加 Pursuit/TurnRate=180 后朝 (10,0) 转到 10°。
// 覆盖：同一颗 Bullet 先无制导调用一次，再加 Guidance 调用一次，分别断言 Rotation。
func TestSteerTowardsRequiresGuidance(t *testing.T) {
	bt := &Bullet{CurPos: objPos.NewR(0, 0), Rotation: 0}
	bt.SteerTowards(objPos.NewR(10, 0), 10)
	if bt.Rotation != 0 {
		t.Fatalf("unguided rotation = %v, want 0", bt.Rotation)
	}

	bt.Guidance = &Guidance{Mode: GuidanceModePursuit, TurnRate: 180}
	bt.SteerTowards(objPos.NewR(10, 0), 10)
	if math.Abs(bt.Rotation-10) > 1e-9 {
		t.Fatalf("guided rotation = %v, want 10", bt.Rotation)
	}
}

// TestCanHitSubmergedByAmmoType 验证能否命中下潜潜艇由弹药类型与反潜标记决定。
// 场景：表驱动 8 组：深弹、反潜鱼雷、潜艇鱼雷、普通鱼雷、炮弹、炸弹、普通火箭、反潜火箭。
// 预期：深弹、反潜鱼雷、潜艇鱼雷、反潜火箭返回 true，其余 false；失败意味着反潜火箭失效或普通火箭误伤水下目标。
// 覆盖：逐项 assert.Equal 覆盖 Type 分支与 AntiSubmarine/SubmarineLaunched 两个标记。
func TestCanHitSubmergedByAmmoType(t *testing.T) {
	cases := []struct {
		name string
		bt   Bullet
		want bool
	}{
		{"depth charge", Bullet{Type: TypeDepthCharge}, true},
		{"anti-submarine torpedo", Bullet{Type: TypeTorpedo, AntiSubmarine: true}, true},
		{"submarine torpedo", Bullet{Type: TypeTorpedo, SubmarineLaunched: true}, true},
		{"surface torpedo", Bullet{Type: TypeTorpedo}, false},
		{"shell", Bullet{Type: TypeShell}, false},
		{"bomb", Bullet{Type: TypeBomb}, false},
		{"regular rocket", Bullet{Type: TypeRocket}, false},
		{"anti-submarine rocket", Bullet{Type: TypeRocket, AntiSubmarine: true}, true},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, tc.bt.CanHitSubmerged(), tc.name)
	}
}

// TestTorpedoDetonationFactor 验证鱼雷诱爆系数随战斗部变重而下降、航空雷再乘投放修正，并夹在上下限内。
// 场景：表驱动航空雷 3400 伤害、基准 4500、重雷 6250、回天 24233、超轻 1000、零伤害，
// 其中 3400 / 4800 / 1000 / 回天 / 零伤害各加一组飞机投放的对照。
// 预期：舰载档 3400 → 1.32、4500 → 1、6250 → 0.72、24233 与 1000 分别夹到 0.45 与 2.2，
// 零伤害回落 1；同为 4800 伤害时飞机投放 1.40625 高于舰载 0.9375，飞机投放的 3400 为 1.985，
// 飞机投放的 1000 与回天仍落在上下限；失败意味着航空雷不再比同战斗部舰载雷更好拦截，
// 或投放修正在夹紧之后才生效导致上限被突破。
// 覆盖：TorpedoDetonationFactor 的比值分支、ShooterObjType==TypePlane 乘 1.5 的分支、
// Damage<=0 早退分支与 min/max 夹紧。
func TestTorpedoDetonationFactor(t *testing.T) {
	cases := []struct {
		name   string
		damage float64
		plane  bool
		want   float64
	}{
		{"air torpedo 3400", 3400, false, 1.3235294117647058},
		{"air dropped 3400", 3400, true, 1.9852941176470587},
		{"reference 4500", 4500, false, 1},
		{"ship mk15 4800", 4800, false, 0.9375},
		{"air mk13 4800", 4800, true, 1.40625},
		{"heavy type 93", 6250, false, 0.72},
		{"kaiten clamps low", 24233, false, torpedoDetonationFactorMin},
		{"kaiten air clamps low", 24233, true, torpedoDetonationFactorMin},
		{"tiny clamps high", 1000, false, torpedoDetonationFactorMax},
		{"tiny air clamps high", 1000, true, torpedoDetonationFactorMax},
		{"unknown damage", 0, false, 1},
		{"unknown damage air", 0, true, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bt := &Bullet{Type: TypeTorpedo, Damage: tc.damage}
			if tc.plane {
				bt.ShooterObjType = object.TypePlane
			}
			assert.InDelta(t, tc.want, bt.TorpedoDetonationFactor(), 1e-9)
		})
	}
}

// TestMissileTrailSamplesByDistance 验证导弹尾迹按 0.2 格距离采样，而不是固定每 3 拍。
// 场景：小猎犬/黄铜骑士速度 0.25/0.2125 格/拍，固定 3 拍会拉出 0.6~0.75 格的空隙，
// 高速导弹看起来几乎没有尾焰；ASROC 速度 0.07875，仍应约每 3 拍留一点。
// 预期：速度 0.25 连续两次 GenTrails 各生成 1 条，颜色 Orange → DarkSilver；
// 速度 0.07875 前两次返回 nil，第三次生成 1 条（累计 0.236 格）。
// 覆盖：genMissileTrails 的距离累计、0.2 格门限、尾焰/灰烟交替与慢速 ASROC 分支。
func TestMissileTrailSamplesByDistance(t *testing.T) {
	fast := &Bullet{
		Type:       TypeMissile,
		Speed:      0.25,
		ForwardAge: 2,
		CurPos:     objPos.NewR(1, 1),
	}
	flame := fast.GenTrails()
	if len(flame) != 1 || flame[0].Color != colorx.Orange {
		t.Fatalf("fast missile first trail = %d color %v, want orange", len(flame), colorOf(flame))
	}
	smoke := fast.GenTrails()
	if len(smoke) != 1 || smoke[0].Color != colorx.DarkSilver {
		t.Fatalf("fast missile second trail = %d color %v, want smoke", len(smoke), colorOf(smoke))
	}

	slow := &Bullet{
		Type:       TypeMissile,
		Speed:      0.07875,
		ForwardAge: 2,
		CurPos:     objPos.NewR(1, 1),
	}
	if trails := slow.GenTrails(); trails != nil {
		t.Fatalf("slow missile first step trails = %d, want 0", len(trails))
	}
	if trails := slow.GenTrails(); trails != nil {
		t.Fatalf("slow missile second step trails = %d, want 0", len(trails))
	}
	if trails := slow.GenTrails(); len(trails) != 1 {
		t.Fatalf("slow missile third step trails = %d, want 1", len(trails))
	}
}

// TestMissileBoosterJettisonByDistance 验证分体导弹按发射装置算出的抛离距离抛离，并生成只抛一次的助推段。
// 场景：两段 [0.5,0.5]、JettisonDistances=2 格、Speed=0.25 格/拍的导弹连续前进，
// 第 7 拍累计 1.75 格尚未到 2 格阈值，第 8 拍刚好越线；弹头朝向正北，无需目标对象。
// 预期：第 7 拍 BoosterJettisoned=false、MissileBodyRatio=1；第 8 拍翻转为 true/0.5，
// TakeJettisonedBooster 首次返回速度 0.25、后段比例 0.5、朝向偏 2~8° 的助推段，第二次返回 nil；
// 失败意味着分离时机、前段比例或“只抛一次”算错，会出现重复助推段或裁错贴图。
// 覆盖：跨阈值前后两个分支、生成与去重两个分支，断言 6 个字段。
func TestMissileBoosterJettisonByDistance(t *testing.T) {
	bt := &Bullet{
		Name:              "test/booster",
		Type:              TypeMissile,
		Sections:          []float64{0.5, 0.5},
		JettisonDistances: []float64{2},
		Speed:             0.25,
		CurPos:            objPos.NewR(0, 0),
	}
	for i := 0; i < 7; i++ {
		bt.Forward()
	}
	assert.False(t, bt.BoosterJettisoned())
	assert.Equal(t, 1.0, bt.MissileBodyRatio())

	bt.Forward()
	assert.True(t, bt.BoosterJettisoned())
	assert.Equal(t, 0.5, bt.MissileBodyRatio())

	booster := bt.TakeJettisonedBooster()
	require.NotNil(t, booster)
	assert.Nil(t, bt.TakeJettisonedBooster())
	assert.InDelta(t, 0.25, booster.Speed, 1e-9)
	assert.InDelta(t, 0.5, booster.FrontRatio, 1e-9)
	assert.Equal(t, boosterFallTicks, booster.Life)
	deviation := math.Abs(math.Mod(booster.Rotation-bt.Rotation+540, 360) - 180)
	assert.GreaterOrEqual(t, deviation, boosterMinVeerDeg)
	assert.LessOrEqual(t, deviation, boosterMaxVeerDeg)
	assert.Equal(t, bt.BelongPlayer, booster.BelongPlayer)
}

// TestAssignJettisonDistancesKeepsLastStageBeforeMIRV 验证三级助推的抛离距离依次递增，
// 且最后一级留在 MIRV 释放半径之前。
// 场景：Sections=[0.10,0.16,0.24,0.50]、FireDistance=100 格、MIRV releaseRadius=2.5；
// 巡航速度已到（BoostDistance=0），没有真实发射架数据。
// 预期：JettisonDistances 长度为 3、严格递增，最后一级 < 97.5（100-2.5），
// 保证第三级先分离、母弹再进入释放半径；失败意味着末级可能和弹头一起消失。
// 覆盖：AssignJettisonDistances 的三级铺开、MIRV 释放半径扣减与近程 first 回退分支。
func TestAssignJettisonDistancesKeepsLastStageBeforeMIRV(t *testing.T) {
	bt := &Bullet{
		Type:         TypeMissile,
		Sections:     []float64{0.10, 0.16, 0.24, 0.50},
		FireDistance: 100,
		Speed:        0.25,
		MaxSpeed:     0.25,
		MIRV:         &MIRVConfig{Count: 7, ReleaseRadius: 2.5},
	}
	bt.AssignJettisonDistances()
	require.Len(t, bt.JettisonDistances, 3)
	for i := 1; i < len(bt.JettisonDistances); i++ {
		require.Greater(t, bt.JettisonDistances[i], bt.JettisonDistances[i-1])
	}
	require.Less(t, bt.JettisonDistances[2], 97.5)
}

// TestMissileThreeStageJettisonSequence 验证弹头 + 三级助推的导弹按距离依次抛离三个尾级。
// 场景：Sections=[0.10,0.16,0.24,0.50]（弹头、第三级、第二级、第一级），
// JettisonDistances=[0.5,1.0,1.5]，Speed=0.25；前进 3 拍越过第一级、再 2 拍越过第二级、再 2 拍越过第三级。
// 预期：每级只生成一个 Booster，裁切区间依次为 [0.50,1.00]、[0.26,0.50]、[0.10,0.26]；
// 弹体比例依次为 0.50、0.26、0.10，三级都抛完后 BoosterJettisoned=true，第四次返回 nil。
// 失败意味着多级分离顺序、裁切区间或弹体缩短算错，会重复抛级或把弹头也裁掉。
// 覆盖：TakeJettisonedBooster 的三次尾级分离、JettisonedStages 计数与 MissileBodyRatio 的累计比例。
func TestMissileThreeStageJettisonSequence(t *testing.T) {
	bt := &Bullet{
		Name:              "test/three-stage",
		Type:              TypeMissile,
		Sections:          []float64{0.10, 0.16, 0.24, 0.50},
		JettisonDistances: []float64{0.5, 1.0, 1.5},
		Speed:             0.25,
		CurPos:            objPos.NewR(0, 0),
	}
	for i := 0; i < 3; i++ {
		bt.Forward()
	}
	first := bt.TakeJettisonedBooster()
	require.NotNil(t, first)
	assert.InDelta(t, 0.50, first.FrontRatio, 1e-9)
	assert.InDelta(t, 1.00, first.BackRatio, 1e-9)
	assert.InDelta(t, 0.50, bt.MissileBodyRatio(), 1e-9)

	for i := 0; i < 2; i++ {
		bt.Forward()
	}
	second := bt.TakeJettisonedBooster()
	require.NotNil(t, second)
	assert.InDelta(t, 0.26, second.FrontRatio, 1e-9)
	assert.InDelta(t, 0.50, second.BackRatio, 1e-9)
	assert.InDelta(t, 0.26, bt.MissileBodyRatio(), 1e-9)

	for i := 0; i < 2; i++ {
		bt.Forward()
	}
	third := bt.TakeJettisonedBooster()
	require.NotNil(t, third)
	assert.InDelta(t, 0.10, third.FrontRatio, 1e-9)
	assert.InDelta(t, 0.26, third.BackRatio, 1e-9)
	assert.InDelta(t, 0.10, bt.MissileBodyRatio(), 1e-9)
	assert.Equal(t, 3, bt.JettisonedStages())
	assert.True(t, bt.BoosterJettisoned())
	assert.Nil(t, bt.TakeJettisonedBooster())
}

// TestLRASMDeployedSpriteAfterBooster 验证 LRASM 抛掉助推段后从折叠弹翼贴图切换到展开弹翼贴图。
// 场景：US/MSL/2018/AGM-158C、Sections=[0.741,0.259]、JettisonDistances=[1]；分离前 traveled=0，
// 手动把 traveled 推到 2 格越过助推段。贴图由资源初始化加载。
// 预期：分离前 MissileBodyImg 返回折叠弹翼整图；分离后 BoosterJettisoned=true、MissileBodyRatio=1，
// MissileBodyImg 返回 AGM-158C_deployed 的尺寸，且与折叠图不同；失败意味着仍画着带助推段的旧图。
// 覆盖：DeployedSprite 的分离门槛、MissileBodyRatio 的返回 1 分支与 MissileBodyImg 的换图分支。
func TestLRASMDeployedSpriteAfterBooster(t *testing.T) {
	bt := &Bullet{
		Name:              "US/MSL/2018/AGM-158C",
		Type:              TypeMissile,
		Sections:          []float64{0.741, 0.259},
		DeployedSprite:    "AGM-158C_deployed",
		JettisonDistances: []float64{1},
		Speed:             0.25,
		CurPos:            objPos.NewR(0, 0),
	}
	folded := bt.MissileBodyImg()
	assert.Equal(t, bulletImg.GetMissile("AGM-158C").Bounds(), folded.Bounds())
	assert.False(t, bt.BoosterJettisoned())

	bt.traveled = 2
	assert.True(t, bt.BoosterJettisoned())
	assert.Equal(t, 1.0, bt.MissileBodyRatio())
	deployed := bt.MissileBodyImg()
	assert.Equal(t, bulletImg.GetMissile("AGM-158C_deployed").Bounds(), deployed.Bounds())
	assert.NotEqual(t, folded.Bounds(), deployed.Bounds())
}

// TestASROCTerminalTorpedoEntersWaterNearTarget 验证 ASROC 助推段分离后仍按导弹飞行，飞到目标附近才入水转成鱼雷。
// 场景：注册一个 324mm 反潜鱼雷模板（Damage=1400、CriticalRate=0.02），构造 ASROC 测试弹：
// TypeMissile、AntiSubmarine、Damage=900、Sections [0.662,0.338]、JettisonDistances=0.5、
// Speed=0.25、TerminalTorpedo=模板名、Fuel=100，从 (0,0) 向 3 格外的目标飞行，
// 先推进到抛离点，再继续推进到离目标 2 格以内。
// 预期：分离前与刚分离时（仍在 2 格外）调用都返回 false、保持 TypeMissile，不会在半路入水；
// 进入 2 格内首次返回 true，Name 换成末端鱼雷、Type 变成 torpedo、Diameter=324、PenetrationMM=486、
// Sections=nil、Fuel=0、Damage 从导弹的 900 换成模板的 1400、CriticalRate 换成模板的 0.02、
// Guidance 切到鱼雷模板的 turnRate，CanHitSubmerged 仍为 true；
// 再次调用返回 false，不会重复入水；入水后 GenTrails 走普通 TypeTorpedo 的白色矩形尾迹，
// 宽度等于 324mm 通用贴图宽度、生命等于宽度 × 8，不再有末端鱼雷专属的放大参数。
// 失败意味着 ASROC 助推段一分离就按鱼雷落水（旧 bug：发射后很快入水），入水转换重复触发，
// 或反潜导弹入水后仍沿用导弹阶段的伤害。
// 覆盖：BoosterJettisoned + 入水半径两道门槛、terminalTorpedoEntered 去重、
// 模板 Type/Diameter/Damage/CriticalRate/Guidance 复制、Name 切换、鱼雷口径穿深折算、
// TypeTorpedo 的白色尾迹分支与标准尾迹参数。
func TestASROCTerminalTorpedoEntersWaterNearTarget(t *testing.T) {
	const terminalName = "test/terminal-torpedo"
	oldTorpedo, hadTorpedo := Map[terminalName]
	Map[terminalName] = &Bullet{
		Name: terminalName, Type: TypeTorpedo, Diameter: 324, AntiSubmarine: true,
		Damage: 1400, CriticalRate: 0.02,
		Guidance: &Guidance{Mode: GuidanceModePursuit, TurnRate: 150},
	}
	t.Cleanup(func() {
		if hadTorpedo {
			Map[terminalName] = oldTorpedo
		} else {
			delete(Map, terminalName)
		}
	})

	bt := &Bullet{
		Name:              "US/MSL/1961/ASROC",
		Type:              TypeMissile,
		AntiSubmarine:     true,
		Sections:          []float64{0.662, 0.338},
		JettisonDistances: []float64{0.5},
		Speed:             0.25,
		MaxSpeed:          0.25,
		Fuel:              100,
		Life:              100,
		Damage:            900,
		TerminalTorpedo:   terminalName,
		CurPos:            objPos.NewR(0, 0),
		GuidePos:          objPos.NewR(0, 3),
		Rotation:          180,
	}

	for !bt.BoosterJettisoned() {
		assert.False(t, bt.SplashdownTerminalTorpedo(), "must not splash down before booster separation")
		bt.Forward()
	}
	assert.Equal(t, TypeMissile, bt.Type)
	// 刚分离时离目标还有 2.5 格，旧实现会在这一拍直接入水。
	assert.False(t, bt.SplashdownTerminalTorpedo(), "must keep flying as a missile until near the target")
	for bt.CurPos.Distance(bt.GuidePos) > terminalTorpedoEntryRadiusCells {
		bt.Forward()
	}
	assert.True(t, bt.SplashdownTerminalTorpedo())
	assert.Equal(t, terminalName, bt.Name)
	assert.Equal(t, TypeTorpedo, bt.Type)
	assert.Equal(t, 324, bt.Diameter)
	assert.Equal(t, 1400.0, bt.Damage)
	assert.Equal(t, 0.02, bt.CriticalRate)
	assert.InDelta(t, 324*1.5, bt.PenetrationMM, 1e-9)
	assert.Nil(t, bt.Sections)
	assert.Zero(t, bt.Fuel)
	assert.Zero(t, bt.accel)
	assert.InDelta(t, bt.Speed, bt.MaxSpeed, 1e-9)
	require.NotNil(t, bt.Guidance)
	assert.Equal(t, 150.0, bt.Guidance.TurnRate)
	assert.True(t, bt.CanHitSubmerged())
	assert.False(t, bt.SplashdownTerminalTorpedo(), "terminal torpedo must enter water only once")

	// 入水后走 TypeTorpedo 的通用尾迹分支：白色（Color=nil）矩形水痕，
	// 尺寸与生命按 324mm 通用贴图宽度计算，和普通鱼雷完全一致。
	bt.ForwardAge = 11
	bt.Speed = 0.5
	bt.trailCarry = 0
	trails := bt.GenTrails()
	require.Len(t, trails, 1)
	assert.Equal(t, textureImg.TrailShapeRect, trails[0].Shape)
	assert.Nil(t, trails[0].Color)
	torpedoWidth := float64(GetImgWidth(bt.Name, bt.Type, bt.Diameter))
	assert.Equal(t, torpedoWidth, trails[0].CurSize)
	assert.Equal(t, torpedoWidth*8, trails[0].CurLife)
}

// TestUnsplitASWMissileSplashesDownAsWholeBody 验证没有 sections 的反潜导弹整弹飞到目标附近入水，全程不生成助推段。
// 场景：注册 324mm 末端鱼雷模板，构造 Sections=nil、TerminalTorpedo=模板名的反潜导弹，
// Speed=0.25、Fuel=100，从 (0,0) 朝 3 格外目标飞行；长缨-11 / 15 就是这种整弹入水配置。
// 预期：入水前每拍 BoosterJettisoned=false、TakeJettisonedBooster 返回 nil、MissileBodyRatio 恒为 1；
// 进入 2 格内 SplashdownTerminalTorpedo 首次返回 true，Name 换成末端鱼雷、Type 变为 torpedo、
// Damage 换成模板值，再次调用返回 false。失败意味着整弹反潜导弹的入水仍绑在“助推段已分离”上
// （旧实现永远不入水），或整弹贴图被错误裁切、入水重复触发。
// 覆盖：无 sections 分支的入水门槛、整弹贴图比例、末端鱼雷模板切换与 terminalTorpedoEntered 去重。
func TestUnsplitASWMissileSplashesDownAsWholeBody(t *testing.T) {
	const terminalName = "test/whole-body-terminal-torpedo"
	oldTorpedo, hadTorpedo := Map[terminalName]
	Map[terminalName] = &Bullet{
		Name: terminalName, Type: TypeTorpedo, Diameter: 324, AntiSubmarine: true,
		Damage: 1500, CriticalRate: 0.03,
	}
	t.Cleanup(func() {
		if hadTorpedo {
			Map[terminalName] = oldTorpedo
		} else {
			delete(Map, terminalName)
		}
	})

	bt := &Bullet{
		Name:            "CN/MSL/2015/CY-11",
		Type:            TypeMissile,
		AntiSubmarine:   true,
		Speed:           0.25,
		MaxSpeed:        0.25,
		Fuel:            100,
		Life:            100,
		Damage:          2600,
		TerminalTorpedo: terminalName,
		CurPos:          objPos.NewR(0, 0),
		GuidePos:        objPos.NewR(0, 3),
		Rotation:        180,
	}

	for bt.CurPos.Distance(bt.GuidePos) > terminalTorpedoEntryRadiusCells {
		assert.False(t, bt.BoosterJettisoned(), "whole-body missile must never jettison a booster")
		assert.Nil(t, bt.TakeJettisonedBooster())
		assert.Equal(t, 1.0, bt.MissileBodyRatio(), "whole-body missile keeps the full sprite")
		bt.Forward()
	}
	assert.True(t, bt.SplashdownTerminalTorpedo())
	assert.Equal(t, terminalName, bt.Name)
	assert.Equal(t, TypeTorpedo, bt.Type)
	assert.Equal(t, 1500.0, bt.Damage)
	assert.False(t, bt.SplashdownTerminalTorpedo(), "terminal torpedo must enter water only once")
}

// TestBoosterFallsAlongHeading 验证被抛离的助推段沿抛出方向直线减速坠海，不再持续转向。
// 场景：朝正东（Rotation=90）、速度 0.25 格/拍、Life=2 的助推段推进两拍。
// 预期：第一拍后 Life=1、速度衰减为 0.25*boosterDrag、朝向保持 90°、x 前进且 y 不变；
// 第二拍后 Life=0，管理端据此生成水花并移除；失败意味着又出现转弯弧线或落水判定错。
// 覆盖：Update 的位移、减速、Life-- 三个分支，断言朝向不会被改写。
func TestBoosterFallsAlongHeading(t *testing.T) {
	booster := &Booster{
		Pos:      objPos.NewR(5, 5),
		Rotation: 90,
		Speed:    0.25,
		Life:     2,
	}

	booster.Update()

	assert.Equal(t, 1, booster.Life)
	assert.Equal(t, 90.0, booster.Rotation)
	assert.InDelta(t, 0.25*boosterDrag, booster.Speed, 1e-9)
	assert.Greater(t, booster.Pos.RX, 5.0)
	assert.InDelta(t, 5.0, booster.Pos.RY, 1e-9)

	booster.Update()
	assert.Equal(t, 0, booster.Life)
}

// TestMissileBodyRatioWithoutJettison 验证没有可分离配置的弹药始终按整张贴图绘制。
// 场景：普通炮弹没有 Sections；手写测试导弹有 Sections，但 JettisonDistances 为空，
// 模拟未走发射流程、没算出抛离距离的弹药；两者各前进 20 拍。
// 预期：BoosterJettisoned 均为 false，MissileBodyRatio 恒为 1；
// 失败意味着缺少抛离距离的旧弹药/测试弹会被误判为已分离而裁掉半截。
// 覆盖：len(Sections)<2 与 JettisonDistances 为空两条提前返回分支，各断言一次。
func TestMissileBodyRatioWithoutJettison(t *testing.T) {
	shell := &Bullet{Type: TypeShell, Speed: 0.25, CurPos: objPos.NewR(0, 0)}
	missile := &Bullet{
		Type:     TypeMissile,
		Sections: []float64{0.5, 0.5},
		Speed:    0.25,
		CurPos:   objPos.NewR(0, 0),
	}
	for i := 0; i < 20; i++ {
		shell.Forward()
		missile.Forward()
	}
	assert.False(t, shell.BoosterJettisoned())
	assert.Equal(t, 1.0, shell.MissileBodyRatio())
	assert.False(t, missile.BoosterJettisoned())
	assert.Equal(t, 1.0, missile.MissileBodyRatio())
}

// TestMissileAndBoosterBodyCropsComplement 验证前段与助推段按同一断口裁切，高度互补。
// 场景：0.53 断口、已过抛离点的分体导弹，以及用同一断口构造的助推段，共用占位贴图。
// 预期：前段高度 + 助推段高度 = 整弹高度，且前段高度约等于整弹高度 * 0.53（±1 像素）；
// 失败意味着两处 SubImage 取整不一致，分离瞬间会重叠或露出空隙。
// 覆盖：MissileBodyImg 与 Booster.Img 两条裁切路径的断口换算。
func TestMissileAndBoosterBodyCropsComplement(t *testing.T) {
	bt := &Bullet{
		Name:              "test/crop",
		Type:              TypeMissile,
		Sections:          []float64{0.53, 0.47},
		JettisonDistances: []float64{2},
		traveled:          5,
	}
	front := bt.MissileBodyImg()
	booster := (&Booster{MissileName: bt.Name, FrontRatio: 0.53}).Img()

	fullH := GetImgOf(bt).Bounds().Dy()
	assert.Equal(t, fullH, front.Bounds().Dy()+booster.Bounds().Dy())
	assert.InDelta(t, float64(fullH)*0.53, float64(front.Bounds().Dy()), 1)
}

// TestBoosterJettisonAngleVariesByPosition 验证抛离夹角在 2~8° 内且随位置散列变化，不是固定值。
// 场景：四枚已过抛离点、位置 x=1..4、前进周期数相同的导弹各生成一个助推段。
// 预期：四个朝向偏差都落在 [boosterMinVeerDeg, boosterMaxVeerDeg]，且至少出现 3 个不同夹角；
// 失败意味着夹角被写死，或位置散列退化到同一个值。
// 覆盖：TakeJettisonedBooster 里 hash→左右方向与夹角的换算，用四个位置采样。
func TestBoosterJettisonAngleVariesByPosition(t *testing.T) {
	angles := map[float64]bool{}
	for x := 1.0; x <= 4; x++ {
		bt := &Bullet{
			Name:              "test/booster-angle",
			Type:              TypeMissile,
			Sections:          []float64{0.5, 0.5},
			JettisonDistances: []float64{1},
			Speed:             0.25,
			CurPos:            objPos.NewR(x, 0),
			ForwardAge:        10,
			traveled:          2,
		}
		booster := bt.TakeJettisonedBooster()
		require.NotNil(t, booster)

		deviation := math.Abs(math.Mod(booster.Rotation-bt.Rotation+540, 360) - 180)
		assert.GreaterOrEqual(t, deviation, boosterMinVeerDeg)
		assert.LessOrEqual(t, deviation, boosterMaxVeerDeg)
		angles[deviation] = true
	}
	assert.GreaterOrEqual(t, len(angles), 3)
}

// TestEffectiveArmorPlungeFallsBackToPlunge 验证未配置 armorPlunge 时沿用弹道落角，配置后以配置值为准。
// 场景：平射炮弹 Plunge=0、吊射炮弹 Plunge=0.65、垂直落下的炸弹 Plunge=1 都未配 armorPlunge；
// YJ-20 这类攻顶导弹 Plunge=0 但 armorPlunge=1。
// 预期：前三者返回 0/0.65/1，导弹返回 1；失败意味着原有弹药会被误换到另一条减伤带。
// 覆盖：表驱动 (Plunge, ArmorPlunge) 四组，断言 EffectiveArmorPlunge 返回值。
func TestEffectiveArmorPlungeFallsBackToPlunge(t *testing.T) {
	cases := []struct {
		name        string
		plunge      float64
		armorPlunge float64
		want        float64
	}{
		{"flat shell", 0, 0, 0},
		{"plunging shell", 0.65, 0, 0.65},
		{"bomb", 1, 0, 1},
		{"top attack missile", 0, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bt := &Bullet{Plunge: tc.plunge, ArmorPlunge: tc.armorPlunge}
			require.Equal(t, tc.want, bt.EffectiveArmorPlunge())
		})
	}
}

// TestBoosterBurnTimeDropsOnSchedule 验证按时间抛离的发射助推器不被距离、是否到速或速度档影响。
// 场景：两段导弹 BoosterBurnTime=1s、Sections=[0.86,0.14]，Speed=0.05 低于 MaxSpeed=0.2，
// 分别在慢/标准/快全局倍率下每拍 Forward 并尝试取回抛离件。
// 预期：三个档位都在第 60 拍之前为 nil、第 60 拍抛出整段尾部 0.86~1.0；
// 三者速度都未到 0.2 仍按时间分离，抛出的 Booster 保留 0.05 速度且只抛一次。
// 覆盖：ForwardAge 计时、BoosterBurnTime 的基准拍换算与 TakeJettisonedBooster 的时间分支。
func TestBoosterBurnTimeDropsOnSchedule(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	cases := []struct {
		name       string
		multiplier float64
		dropTick   int
	}{
		{"slow", config.SpeedSlowMultiplier, 60},
		{"standard", config.SpeedStandardMultiplier, 60},
		{"fast", config.SpeedFastMultiplier, 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config.G.SpeedMultiplier = tc.multiplier
			bt := &Bullet{
				Name:            "US/MSL/1961/ASROC",
				Type:            TypeMissile,
				Sections:        []float64{0.86, 0.14},
				BoosterBurnTime: 1,
				Speed:           0.05,
				MaxSpeed:        0.2,
				Life:            200,
			}

			var booster *Booster
			for tick := 1; tick <= tc.dropTick; tick++ {
				bt.Forward()
				booster = bt.TakeJettisonedBooster()
				if tick < tc.dropTick {
					require.Nil(t, booster, "dropped early at tick %d", tick)
				}
			}
			require.NotNil(t, booster)
			assert.InDelta(t, 0.86, booster.FrontRatio, 1e-9)
			assert.Equal(t, 1.0, booster.BackRatio)
			assert.Equal(t, 0.05, booster.Speed)
			assert.True(t, bt.BoosterJettisoned())
			assert.Nil(t, bt.TakeJettisonedBooster())
		})
	}
}

// TestTerminalSprintUsesLaunchRangeShareAndLatches 验证末段入口按发射时距离的比例计算且只触发一次。
// 场景：FireDistance=100、入口比例 0.2、两段弹体已到 60 拍；目标先距 20.01 再进入 20，
// 进入后把目标拉到 80 格，同时初始状态在助推器未抛时也把目标放在 20 格内。
// 预期：助推器未抛或距离 20.01 时都不进入；20.0 时进入且 MaxSpeed 从 0.2 乘到 0.6、
// 剩余加速按 0.5 秒配置计算；之后目标拉到 80 格仍保持末段，不再次乘速。
// 覆盖：UpdateTerminalSprint 的 BoosterJettisoned/FireDistance 比例门槛、加速换算与单向锁存。
func TestTerminalSprintUsesLaunchRangeShareAndLatches(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	cfg := &TerminalSprintConfig{
		EntryRangeRatio:  0.2,
		SpeedRatio:       3,
		AccelerationTime: 0.5,
		TurnRate:         180,
		WeaveAngleMin:    25,
		WeaveAngleMax:    25,
		WeaveTurns:       4,
		WeaveEndRatio:    0.8,
		Sprite:           "YJ-18A-terminal",
		JettisonSprite:   "YJ-18A-cruise-stage",
	}
	bt := &Bullet{
		Name:             "CN/MSL/2015/YJ-18A",
		Type:             TypeMissile,
		Guidance:         &Guidance{Mode: GuidanceModePursuit, TurnRate: 120},
		Sections:         []float64{0.86, 0.14},
		BoosterBurnTime:  1,
		TerminalSprint:   cfg,
		CurPos:           objPos.NewR(0, 0),
		GuidePos:         objPos.NewR(0, 20),
		FireDistance:     100,
		Speed:            0.15,
		MaxSpeed:         0.2,
		Life:             200,
		ForwardAge:       0,
		jettisonedStages: 0,
	}
	rng := func() float64 { return 0.75 }

	assert.False(t, bt.UpdateTerminalSprint(rng), "must wait until the timed booster drops")
	bt.ForwardAge = 60
	require.NotNil(t, bt.TakeJettisonedBooster())
	bt.GuidePos = objPos.NewR(0, 20.01)
	assert.False(t, bt.UpdateTerminalSprint(rng))

	bt.GuidePos = objPos.NewR(0, 20)
	assert.True(t, bt.UpdateTerminalSprint(rng))
	assert.True(t, bt.TerminalSprintActive())
	require.Len(t, bt.terminalTurnAngles, 4)
	assert.InDelta(t, 0.6, bt.MaxSpeed, 1e-12)
	wantAccel := (0.6 - 0.15) / (0.5 * float64(constants.MaxTPS))
	assert.InDelta(t, wantAccel, bt.accel, 1e-12)

	bt.GuidePos = objPos.NewR(0, 80)
	assert.False(t, bt.UpdateTerminalSprint(rng))
	assert.InDelta(t, 0.6, bt.MaxSpeed, 1e-12)
	assert.True(t, bt.TerminalSprintActive())
}

// TestTerminalSprintWeaveUsesPerTurnAngles 验证每次左右转弯使用独立幅度并在一拍波边界归零。
// 场景：末段入段距离 100、四次转弯、WeaveEndRatio=1，预设带方向偏角 [30,-25,20,-30]，
// 依次把 terminalTraveled 设为 0、12.5、25、37.5、50、62.5、75、87.5、100、120。
// 预期：波峰依次为 30、-25、20、-30，转弯边界和收直后均为 0；超过入段距离仍为 0。
// 覆盖：TerminalWeaveOffset 的逐次幅度索引、正负交替、进度换算与超界保护。
func TestTerminalSprintWeaveUsesPerTurnAngles(t *testing.T) {
	cfg := &TerminalSprintConfig{WeaveTurns: 4, WeaveEndRatio: 1}
	bt := &Bullet{
		TerminalSprint:        cfg,
		terminalEntered:       true,
		terminalEntryDistance: 100,
		terminalTurnAngles:    []float64{30, -25, 20, -30},
	}
	cases := []struct {
		traveled float64
		want     float64
	}{
		{0, 0},
		{12.5, 30},
		{25, 0},
		{37.5, -25},
		{50, 0},
		{62.5, 20},
		{75, 0},
		{87.5, -30},
		{100, 0},
		{120, 0},
	}
	for _, tc := range cases {
		bt.terminalTraveled = tc.traveled
		assert.InDelta(t, tc.want, bt.TerminalWeaveOffset(), 1e-9, "traveled=%v", tc.traveled)
	}
}

// TestTerminalSprintWeaveConvergesOnTarget 验证末段 S 偏角配合有限转向最终仍能收敛到目标。
// 场景：YJ-18A 从 (0,0) 朝南飞向 (0,20)，在余程 20 格处进入末段，四次转弯都用上限偏角 32°、
// 末段 180°/s，逐拍用 TerminalWeaveOffset 叠加到目标方位后 Forward，最多 300 拍。
// 预期：命中前横向位置同时到过航线两侧（最小 x<-0.5、最大 x>0.2），且在 300 拍内距目标 <0.25 格；
// 失败意味着机动只向一侧漂移、越摆越远或临近目标仍无法收回。
// 覆盖：UpdateTerminalSprint→TerminalWeaveOffset→SteerTowardsOffset→Forward 的完整几何链路。
func TestTerminalSprintWeaveConvergesOnTarget(t *testing.T) {
	bt := &Bullet{
		Name:            "CN/MSL/2015/YJ-18A",
		Type:            TypeMissile,
		Guidance:        &Guidance{Mode: GuidanceModePursuit, TurnRate: 120},
		Sections:        []float64{0.862, 0.138},
		BoosterBurnTime: 1,
		TerminalSprint: &TerminalSprintConfig{
			EntryRangeRatio:  0.2,
			SpeedRatio:       3.6,
			AccelerationTime: 0.8,
			TurnRate:         180,
			WeaveAngleMin:    32,
			WeaveAngleMax:    32,
			WeaveTurns:       4,
			WeaveEndRatio:    0.8,
			Sprite:           "YJ-18A-terminal",
			JettisonSprite:   "YJ-18A-cruise-stage",
		},
		CurPos:           objPos.NewR(0, 0),
		GuidePos:         objPos.NewR(0, 20),
		Rotation:         180,
		Speed:            0.075,
		MaxSpeed:         0.075,
		FireDistance:     100,
		Life:             500,
		jettisonedStages: 1,
	}
	require.True(t, bt.UpdateTerminalSprint(func() float64 { return 0.9 }))

	minX, maxX, ticks := 0.0, 0.0, 0
	for ; ticks < 300 && bt.CurPos.Distance(bt.GuidePos) >= 0.25; ticks++ {
		turnPerTick := bt.TerminalTurnRate() / float64(constants.MaxTPS)
		bt.SteerTowardsOffset(bt.GuidePos, turnPerTick, bt.TerminalWeaveOffset())
		bt.Forward()
		minX = min(minX, bt.CurPos.RX)
		maxX = max(maxX, bt.CurPos.RX)
	}
	require.Less(t, ticks, 300, "weaving missile did not converge, pos=%v", bt.CurPos.String())
	assert.Less(t, minX, -0.5)
	assert.Greater(t, maxX, 0.2)
	assert.Less(t, bt.CurPos.Distance(bt.GuidePos), 0.25)
}

// TestUpdateTerminalSprintRandomizesDirectionAndTurnAngles 验证首摆方向和每次转弯偏角逐发随机。
// 场景：两次同位置、同目标、偏角范围 [20,30]、四次转弯的 YJ-18A 进入末段；首枚随机序列
// [0.8,0.0,0.5,0.999,0.25] 首摆向右，第二枚只把首个方向抽到 0.2 来首摆向左，其余四抽相同。
// 预期：首枚偏角为 [+20,-25,+29.99,-22.5]，第二枚为 [-20,+25,-29.99,+22.5]；即方向翻面、
// 每个转弯角度独立取值且都在配置范围内，不再出现所有导弹同角同向。
// 覆盖：UpdateTerminalSprint 的方向随机、逐转弯抽值和左右交替，消耗可注入的确定性随机源。
func TestUpdateTerminalSprintRandomizesDirectionAndTurnAngles(t *testing.T) {
	cfg := &TerminalSprintConfig{
		EntryRangeRatio:  0.2,
		SpeedRatio:       3.6,
		AccelerationTime: 0.8,
		TurnRate:         180,
		WeaveAngleMin:    20,
		WeaveAngleMax:    30,
		WeaveTurns:       4,
		WeaveEndRatio:    0.8,
		Sprite:           "YJ-18A-terminal",
		JettisonSprite:   "YJ-18A-cruise-stage",
	}
	newBullet := func() *Bullet {
		return &Bullet{
			Name:             "CN/MSL/2015/YJ-18A",
			Type:             TypeMissile,
			Guidance:         &Guidance{Mode: GuidanceModePursuit, TurnRate: 120},
			Sections:         []float64{0.862, 0.138},
			BoosterBurnTime:  1,
			TerminalSprint:   cfg,
			CurPos:           objPos.NewR(0, 0),
			GuidePos:         objPos.NewR(0, 20),
			FireDistance:     100,
			Speed:            0.075,
			MaxSpeed:         0.075,
			Life:             500,
			jettisonedStages: 1,
		}
	}
	sequence := func(values ...float64) func() float64 {
		next := 0
		return func() float64 {
			if next >= len(values) {
				return 0
			}
			value := values[next]
			next++
			return value
		}
	}

	right := newBullet()
	require.True(t, right.UpdateTerminalSprint(sequence(0.8, 0.0, 0.5, 0.999, 0.25)))
	left := newBullet()
	require.True(t, left.UpdateTerminalSprint(sequence(0.2, 0.0, 0.5, 0.999, 0.25)))

	rightAngles := []float64{20, -25, 29.99, -22.5}
	leftAngles := []float64{-20, 25, -29.99, 22.5}
	require.Len(t, right.terminalTurnAngles, len(rightAngles))
	require.Len(t, left.terminalTurnAngles, len(leftAngles))
	for i := range rightAngles {
		assert.InDelta(t, rightAngles[i], right.terminalTurnAngles[i], 1e-9)
		assert.InDelta(t, leftAngles[i], left.terminalTurnAngles[i], 1e-9)
	}
}

// TestTerminalSprintSwitchesSpriteAndDropsCruiseStage 验证进入末段后主弹体用终段贴图，巡航级只抛一次。
// 场景：两段 YJ-18A 弹体已抛掉尾部助推器、terminalEntered=true、终段贴图为 YJ-18A-terminal，
// 抛离巡航级单独使用无弹头的 YJ-18A-cruise-stage 贴图；
// 先保持末段关闭取巡航裁剪图，再打开末段取主弹贴图并连续两次尝试取回巡航分离件。
// 预期：巡航图是完整弹体裁掉 0.14 助推后的高度，终段图尺寸等于资源 YJ-18A-terminal；
// 第一次抛出的阶段 Front=0、Back=0.86、使用 YJ-18A-cruise-stage 而不是带弹头的巡航裁剪，
// 且速度沿用弹速，第二次为 nil。
// 覆盖：MissileBodyImg 的终段换图分支、TakeTerminalJettisonedStage 的无弹头分离贴图与去重。
func TestTerminalSprintSwitchesSpriteAndDropsCruiseStage(t *testing.T) {
	cfg := &TerminalSprintConfig{
		WeaveEndRatio:  1,
		Sprite:         "YJ-18A-terminal",
		JettisonSprite: "YJ-18A-cruise-stage",
	}
	bt := &Bullet{
		Name:                    "CN/MSL/2015/YJ-18A",
		Type:                    TypeMissile,
		Sections:                []float64{0.86, 0.14},
		BoosterBurnTime:         1,
		TerminalSprint:          cfg,
		Speed:                   0.2,
		jettisonedStages:        1,
		terminalEntered:         false,
		terminalStageJettisoned: false,
	}
	cruise := bt.MissileBodyImg()
	assert.Equal(t, cruise.Bounds().Dy(), int(math.Round(float64(GetImgOf(bt).Bounds().Dy())*0.86)))

	bt.terminalEntered = true
	terminal := bt.MissileBodyImg()
	assert.Equal(t, bulletImg.GetMissile("YJ-18A-terminal").Bounds(), terminal.Bounds())
	assert.NotSame(t, cruise, terminal)

	stage := bt.TakeTerminalJettisonedStage()
	require.NotNil(t, stage)
	assert.Equal(t, 0.0, stage.FrontRatio)
	assert.InDelta(t, 0.86, stage.BackRatio, 1e-9)
	assert.Equal(t, 0.2, stage.Speed)
	assert.Equal(t, "YJ-18A-cruise-stage", stage.SpriteName)
	assert.Same(t, bulletImg.GetMissile("YJ-18A-cruise-stage"), stage.Img())
	assert.NotSame(t, cruise, stage.Img())
	assert.Nil(t, bt.TakeTerminalJettisonedStage())
}

// TestTerminalJettisonedStageFallsStraightWithoutDecelerating 验证抛掉的巡航级直直匀速坠海。
// 场景：巡航级以 0.075 格/拍、朝东旋转 90° 从整弹抛离，连续更新 20 拍后仍未到落水时长，再更新 10 拍到 Life=0。
// 预期：分离后朝向保持 90°（不带随机偏转）、Speed 每拍保持 0.075 不衰减；20 拍后仍存活且沿正东前进超过 1 格、占比 30 拍总距离的 2/3；第 30 拍 Life 归零。
// 覆盖：TakeTerminalJettisonedStage 的直航/不减速/30 拍设置与 Booster.Update 对 Drag=1 的匀速分支。
func TestTerminalJettisonedStageFallsStraightWithoutDecelerating(t *testing.T) {
	bt := &Bullet{
		Name:            "CN/MSL/2015/YJ-18A",
		Type:            TypeMissile,
		Sections:        []float64{0.862, 0.138},
		TerminalSprint:  &TerminalSprintConfig{JettisonSprite: "YJ-18A-cruise-stage"},
		CurPos:          objPos.NewR(10, 10),
		Rotation:        90,
		Speed:           0.075,
		terminalEntered: true,
	}
	stage := bt.TakeTerminalJettisonedStage()
	require.NotNil(t, stage)
	assert.Equal(t, 90.0, stage.Rotation)
	assert.InDelta(t, 0.075, stage.Speed, 1e-9)
	assert.Equal(t, terminalStageFallTicks, stage.Life)
	start := stage.Pos
	for i := 0; i < 20; i++ {
		stage.Update()
	}

	assert.Greater(t, stage.Life, 0)
	assert.Greater(t, stage.Pos.Distance(start), 1.0)
	assert.Greater(t, stage.Pos.RX, start.RX)
	assert.InDelta(t, 0.075, stage.Speed, 1e-9, "cruise stage must not decelerate")
	assert.InDelta(t, 90.0, stage.Rotation, 1e-9, "cruise stage must fall straight along its heading")
	assert.InDelta(t, 0.0, stage.Pos.RY-start.RY, 1e-9)
	for i := 0; i < 10; i++ {
		stage.Update()
	}
	assert.Equal(t, 0, stage.Life)
}
