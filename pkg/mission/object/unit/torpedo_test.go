package unit

import (
	"math"
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestTorpedoFanProfiles 验证不同舰种的鱼雷扇面步长/最大跨度配置。
// 场景：驱逐/护卫/鱼雷艇用宽扇面，巡洋居中，战列/航母/辅助用窄扇面；配置错误会让鱼雷覆盖范围失衡。
// 预期：各舰型返回预期 (step,maxSpan)；ShipTypeDefault 回退默认 (3,18)。
// 覆盖：表驱动遍历 10 种舰型，逐项断言 torpedoFanProfile。
func TestTorpedoFanProfiles(t *testing.T) {
	testCases := []struct {
		name     string
		shipType ShipType
		step     float64
		maxSpan  float64
	}{
		{name: "destroyer", shipType: ShipTypeDestroyer, step: 4, maxSpan: 24},
		{name: "frigate", shipType: ShipTypeFrigate, step: 4, maxSpan: 24},
		{name: "torpedo boat", shipType: ShipTypeTorpedoBoat, step: 4, maxSpan: 24},
		{name: "cruiser", shipType: ShipTypeCruiser, step: 3, maxSpan: 18},
		{name: "battleship", shipType: ShipTypeBattleShip, step: 2, maxSpan: 12},
		{name: "carrier", shipType: ShipTypeAircraftCarrier, step: 2, maxSpan: 12},
		{name: "cargo", shipType: ShipTypeCargo, step: 2, maxSpan: 12},
		{name: "repair", shipType: ShipTypeRepair, step: 2, maxSpan: 12},
		{name: "hospital", shipType: ShipTypeHospital, step: 2, maxSpan: 12},
		{name: "default", shipType: ShipTypeDefault, step: 3, maxSpan: 18},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			step, maxSpan := torpedoFanProfile(testCase.shipType)
			if step != testCase.step || maxSpan != testCase.maxSpan {
				t.Fatalf(
					"profile = (%v, %v), want (%v, %v)",
					step, maxSpan, testCase.step, testCase.maxSpan,
				)
			}
		})
	}
}

// TestTorpedoFanFiresFromTheAimLineOutwards 验证单座发射器逐根发射时航迹从瞄准线往外走：0, +1, -1, +2, …
// 场景：单座 4 管发射器（FanTrack=0、FanStride=1、FanTracks=4）对驱逐舰连续逐根发射，
// 没有目标尺寸/距离信息，步长取驱逐舰基础角 torpedoFanBaseAngleFast=4°。
// 预期：4 根鱼雷相对瞄准线的偏移依次为 0、+4、-4、+8（倍率 0,+1,-1,+2 乘步长），瞄准线本身由第一根覆盖。
// 覆盖：逐发设置 ShotCountBeforeReload=0..3，调用 fanAngleOffset(ShipTypeDestroyer, 0, 0) 与 {0,4,-4,8} 比较。
func TestTorpedoFanFiresFromTheAimLineOutwards(t *testing.T) {
	launcher := &TorpedoLauncher{FanTrack: 0, FanStride: 1, FanTracks: 4}
	want := []float64{0, 4, -4, 8}

	for shot, wantOffset := range want {
		launcher.ShotCountBeforeReload = shot
		if got := launcher.fanAngleOffset(ShipTypeDestroyer, 0, 0); math.Abs(got-wantOffset) > 1e-9 {
			t.Fatalf("shot %d offset = %v, want %v", shot, got, wantOffset)
		}
	}
}

// TestTorpedoFanFirstVolleyCoversTheAimLine 验证每拍齐射（每座出一根）必须有一根压在瞄准线上。
// 场景：1–5 座发射器 × 1–5 管的全部组合，每座 FanTrack=座号、FanStride=座数、FanTracks=座数×管数；
// 回归：旧实现按 (槽位 - (n-1)/2) 排扇形，偶数管数只有 ±半步，正中那根永远空缺。
// 预期：每种组合的首轮齐射偏移里都存在 0，即瞄准线上不缺口。
// 覆盖：双重循环 mounts/tubes 1..5，各座调用 fanAngleOffset(ShipTypeDestroyer, 0, 0)，
// 检查首轮里 |offset| < 1e-9。
func TestTorpedoFanFirstVolleyCoversTheAimLine(t *testing.T) {
	for mounts := 1; mounts <= 5; mounts++ {
		for tubes := 1; tubes <= 5; tubes++ {
			first := []float64{}
			for mount := 0; mount < mounts; mount++ {
				launcher := &TorpedoLauncher{
					FanTrack: mount, FanStride: mounts, FanTracks: mounts * tubes,
				}
				first = append(first, launcher.fanAngleOffset(ShipTypeDestroyer, 0, 0))
			}
			hasCenter := false
			for _, offset := range first {
				if math.Abs(offset) < 1e-9 {
					hasCenter = true
				}
			}
			if !hasCenter {
				t.Fatalf("%d 座 x %d 管的首发齐射 %v 没有瞄准线上的那一根", mounts, tubes, first)
			}
		}
	}
}

// TestTorpedoFanEveryVolleyCoversTheAimLine 验证每一轮齐射（每座出一根）都有一根压在瞄准线上，
// 且同一轮里各座航迹不重复。
// 场景：2–5 座 × 1–5 管，逐轮 shot=0..tubes-1 模拟每轮齐射；单座组跳过（只有逐根外扩）。
// 回归：旧实现按整组航迹顺次外扩，第二轮起全落在上一轮外侧，瞄准线上只剩第一轮那一根，
// 正头对进的目标会从后面几轮的缺口里穿过去。
// 预期：每一轮都存在 0 偏移，且同一轮内各座 fanAngleOffset 不重复。
// 覆盖：对每种组合的每一轮，用不同 FanTrack 构造发射器并设置 ShotCountBeforeReload=shot，
// 收集偏移后检查 0 与去重。
func TestTorpedoFanEveryVolleyCoversTheAimLine(t *testing.T) {
	for mounts := 1; mounts <= 5; mounts++ {
		for tubes := 1; tubes <= 5; tubes++ {
			if mounts == 1 {
				// 单座组只有逐根外扩，瞄准线由第一根负责。
				continue
			}
			for shot := 0; shot < tubes; shot++ {
				offsets := []float64{}
				seen := map[float64]bool{}
				for mount := 0; mount < mounts; mount++ {
					launcher := &TorpedoLauncher{
						FanTrack: mount, FanStride: mounts, FanTracks: mounts * tubes,
						ShotCountBeforeReload: shot,
					}
					offset := launcher.fanAngleOffset(ShipTypeDestroyer, 0, 0)
					if seen[offset] {
						t.Fatalf("%d 座 x %d 管第 %d 轮航迹重复: %v", mounts, tubes, shot, offsets)
					}
					seen[offset] = true
					offsets = append(offsets, offset)
				}
				hasCenter := false
				for _, offset := range offsets {
					if math.Abs(offset) < 1e-9 {
						hasCenter = true
					}
				}
				if !hasCenter {
					t.Fatalf("%d 座 x %d 管第 %d 轮齐射 %v 没有瞄准线上的那一根",
						mounts, tubes, shot, offsets)
				}
			}
		}
	}
}

// TestTorpedoFanTracksStayWithinSpan 验证整组航迹跨度不超过该目标类型的扇面预算，且扇面随轮次向外放宽。
// 场景：2 座 × 4 管驱逐舰扇面（FanTrack=0/1、FanStride=2、FanTracks=8），逐轮记录每轮偏移的外缘绝对值；
// 驱逐舰预算为 torpedoFanMaxSpanFast=24°。
// 预期：整组 high-low 跨度 ≤ 24° 且 > 0（确实形成散布）；每轮外缘不比上一轮窄
// （偶数座数时左右交替，允许连续两轮同宽）。
// 覆盖：双重循环 shot 0..3、mount 0..1 调用 fanAngleOffset(ShipTypeDestroyer, 0, 0)，
// 汇总 min/max 与每轮 edge 后断言跨度与单调性。
func TestTorpedoFanTracksStayWithinSpan(t *testing.T) {
	const mounts, tubes = 2, 4
	offsets := []float64{}
	volleyEdge := []float64{}
	for shot := 0; shot < tubes; shot++ {
		edge := 0.0
		for mount := 0; mount < mounts; mount++ {
			launcher := &TorpedoLauncher{
				FanTrack: mount, FanStride: mounts, FanTracks: mounts * tubes,
				ShotCountBeforeReload: shot,
			}
			offset := launcher.fanAngleOffset(ShipTypeDestroyer, 0, 0)
			offsets = append(offsets, offset)
			edge = math.Max(edge, math.Abs(offset))
		}
		volleyEdge = append(volleyEdge, edge)
	}

	low, high := offsets[0], offsets[0]
	for _, offset := range offsets {
		low, high = math.Min(low, offset), math.Max(high, offset)
	}
	if high-low > torpedoFanMaxSpanFast+1e-9 {
		t.Fatalf("destroyer fan span = %v, exceeds %v", high-low, torpedoFanMaxSpanFast)
	}
	if high-low <= 0 {
		t.Fatalf("fan span = %v, want a real spread", high-low)
	}
	// 每一轮的外缘只会比上一轮更宽（偶数座数时左右交替，可能连续两轮同宽）。
	for i := 1; i < len(volleyEdge); i++ {
		if volleyEdge[i] < volleyEdge[i-1] {
			t.Fatalf("扇面随轮次收窄: %v", volleyEdge)
		}
	}
}

// TestTorpedoFanSpacingShrinksWithDistance 验证目标处的航迹间距按半个目标长度折算成角度，距离越远扇面越窄；
// 没有目标尺寸/距离信息时退回目标类型的基础角。
// 场景：单座 3 管、ShotCountBeforeReload=1（第 2 根鱼雷走外侧第 1 号航迹），目标为驱逐舰；
// 无目标信息时用基础角 torpedoFanBaseAngleFast=4°；有目标时取距离 20 格、目标长度 0.8 格，
// 相邻航迹间距 = 0.8×torpedoSpreadRatio(0.5)=0.4 格。
// 预期：无目标信息时偏移恰为 4°；距离 20 格时偏移 = atan2(0.4, 20)×180/π ≈ 1.15°，严格小于 4°。
// 覆盖：两次调用 fanAngleOffset(ShipTypeDestroyer, 0/20, 0/0.8)，断言基础角与 atan2 公式，并比较远近大小。
func TestTorpedoFanSpacingShrinksWithDistance(t *testing.T) {
	// 单座 3 管：第 2 根鱼雷走外侧第 1 号航迹，便于单独观察间距规则。
	launcher := &TorpedoLauncher{FanTrack: 0, FanStride: 1, FanTracks: 3, ShotCountBeforeReload: 1}

	near := launcher.fanAngleOffset(ShipTypeDestroyer, 0, 0)
	if math.Abs(near-torpedoFanBaseAngleFast) > 1e-9 {
		t.Fatalf("缺少目标信息时应退回基础角 %v, got %v", torpedoFanBaseAngleFast, near)
	}

	const distance, targetLength = 20.0, 0.8
	far := launcher.fanAngleOffset(ShipTypeDestroyer, distance, targetLength)
	want := math.Atan2(targetLength*torpedoSpreadRatio, distance) * 180 / math.Pi
	if math.Abs(far-want) > 1e-9 {
		t.Fatalf("%v 格外间距 = %v, want %v", distance, far, want)
	}
	if far >= near {
		t.Fatalf("远距离扇面应该更窄: %v >= %v", far, near)
	}
}

// TestTorpedoFireAppliesSequentialFanAndKeepsReload 验证单座发射器逐根发射时按 0,+1,-1,+2 航迹偏移，
// 并在装填期拒绝开火。
// 场景：4 管发射器对同一目标连续开火；玩家期望鱼雷从瞄准线向外铺开，打完后进入装填而不是无限发射。
// 预期：4 发角度依次为 base+0/+4/-4/+8；第 5 次 Fire 返回 0 发。
// 覆盖：固定 SimTick/配置，循环 Fire 4 次断言 TargetPos 角度，再 Fire 一次断言装填拦截。
func TestTorpedoFireAppliesSequentialFanAndKeepsReload(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	// 装填 / 发射间隔按拍计算，固定 SimTick 免得依赖其他用例留下的时钟。
	oldTick := SimTick()
	SetSimTick(100)
	t.Cleanup(func() { SetSimTick(oldTick) })

	const bulletName = "test-fan-torpedo"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{
		Type: objBullet.TypeTorpedo,
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	shooter := &BattleShip{
		Uid:          "shooter",
		CurHP:        100,
		Length:       128,
		Width:        12.8,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid:          "target",
		Type:         ShipTypeDestroyer,
		CurHP:        100,
		CurPos:       objPos.NewR(10, 4),
		BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &TorpedoLauncher{
		BulletName:     bulletName,
		BulletCount:    4,
		ReloadTime:     1,
		Range:          20,
		BulletSpeed:    1,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		FanTrack:       0,
		FanStride:      1,
		FanTracks:      4,
	}

	baseAngle := shooter.CurPos.Angle(target.CurPos)
	wantOffsets := []float64{0, 4, -4, 8}
	for shot, wantOffset := range wantOffsets {
		bullets := launcher.Fire(shooter, target)
		if len(bullets) != 1 {
			t.Fatalf("shot %d produced %d bullets, want 1", shot, len(bullets))
		}
		gotAngle := shooter.CurPos.Angle(bullets[0].TargetPos)
		wantAngle := math.Mod(baseAngle+wantOffset+360, 360)
		if math.Abs(gotAngle-wantAngle) > 1e-6 {
			t.Fatalf("shot %d angle = %.6f, want %.6f", shot, gotAngle, wantAngle)
		}
	}

	if bullets := launcher.Fire(shooter, target); len(bullets) != 0 {
		t.Fatalf("launcher fired during reload: %d bullets", len(bullets))
	}
}

// TestTorpedoLeadFollowsAcceleration 验证鱼雷提前量按目标加速过程预测：停泊舰不提前，起步舰算进加速。
// 场景：停泊舰（MaxSpeed=0.03、Acceleration=0.001、CurSpeed=0）与起步舰（同参数、CurSpeed=0.001）；
// 鱼雷慢、飞行时间长，目标的航速在这段时间里往往还在变化，只取发射瞬间航速会把落点算近。
// 预期：停泊舰 LeadPosAt(200) 位移为 0；起步舰 LeadPosAt(600) 位移等于
// 0.001×29 + 0.5×0.001×29² + 0.03×(600-29)（rampTicks=(0.03-0.001)/0.001=29），
// 且大于匀速 0.001×600；SpeedMultiplier=2 时 CruiseSpeed 仍为 0.03。
// 覆盖：构造两艘舰调用 LeadPosAt 与 CruiseSpeed，按加速公式断言位移、匀速下限与巡航速度不受档位影响。
func TestTorpedoLeadFollowsAcceleration(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	parked := &BattleShip{
		CurPos: objPos.NewR(10, 10), CurRotation: 0,
		MaxSpeed: 0.03, Acceleration: 0.001, CurSpeed: 0,
	}
	if got := parked.LeadPosAt(200); got.Distance(parked.CurPos) > 1e-9 {
		t.Fatalf("停泊目标被提前了 %.4f 格", got.Distance(parked.CurPos))
	}

	starting := &BattleShip{
		CurPos: objPos.NewR(10, 10), CurRotation: 0,
		MaxSpeed: 0.03, Acceleration: 0.001, CurSpeed: 0.001,
	}
	lead := starting.LeadPosAt(600)
	travelled := starting.CurPos.Distance(lead)
	rampTicks := (0.03 - 0.001) / 0.001
	want := 0.001*rampTicks + 0.5*0.001*rampTicks*rampTicks + 0.03*(600-rampTicks)
	if math.Abs(travelled-want) > 1e-6 {
		t.Fatalf("起步目标位移 %.4f, want %.4f", travelled, want)
	}
	if travelled <= 0.001*600 {
		t.Fatalf("起步目标的位移 %.4f 没有算进加速（匀速只有 %.4f）", travelled, 0.001*600)
	}

	// 速度档只改变每帧推进拍数，巡航速度必须保持基准值。
	config.G.SpeedMultiplier = 2
	if got := starting.CruiseSpeed(); math.Abs(got-0.03) > 1e-9 {
		t.Fatalf("快档时巡航速度 = %v, want 0.03", got)
	}
}

// TestTorpedoFireRecordsHomingTargetOnlyForGuidedAmmo 验证制导弹药发射时记录目标身份与初始追踪点、
// 寿命按绕路系数放宽；普通弹药保持原寿命与空目标，行为完全不变。
// 场景：两种鱼雷——制导型（Guidance 模式 GuidanceModePursuit、TurnRate=180）与普通型；
// 发射器均为 1 管、射程 20、弹速 1、射界 0–180/180–360，目标是 6 格外的驱逐舰。
// 预期：制导弹 IsGuided=true、TargetShipUid=目标 uid、GuidePos=发射瞬间瞄准点、
// Life=int(20/1×homingLifeRatio 1.5)+5=35；普通弹 IsGuided=false、TargetShipUid=""、Life=int(20/1)+5=25。
// 覆盖：注册制导/普通两种弹药模板，各构造 1 管发射器 Fire 一次，断言制导标志/目标/追踪点/寿命。
func TestTorpedoFireRecordsHomingTargetOnlyForGuidedAmmo(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	const guidedName, plainName = "test-guided-torpedo", "test-plain-torpedo"
	oldGuided, hadGuided := objBullet.Map[guidedName]
	oldPlain, hadPlain := objBullet.Map[plainName]
	objBullet.Map[guidedName] = &objBullet.Bullet{
		Type:     objBullet.TypeTorpedo,
		Guidance: &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 180},
	}
	objBullet.Map[plainName] = &objBullet.Bullet{Type: objBullet.TypeTorpedo}
	t.Cleanup(func() {
		if hadGuided {
			objBullet.Map[guidedName] = oldGuided
		} else {
			delete(objBullet.Map, guidedName)
		}
		if hadPlain {
			objBullet.Map[plainName] = oldPlain
		} else {
			delete(objBullet.Map, plainName)
		}
	})

	shooter := &BattleShip{
		Uid:          "shooter",
		CurHP:        100,
		Length:       128,
		Width:        12.8,
		CurPos:       objPos.NewR(10, 10),
		BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid:          "target",
		Type:         ShipTypeDestroyer,
		CurHP:        100,
		CurPos:       objPos.NewR(10, 4),
		BelongPlayer: faction.ComputerAlpha,
	}
	newLauncher := func(name string) *TorpedoLauncher {
		return &TorpedoLauncher{
			BulletName:     name,
			BulletCount:    1,
			Range:          20,
			BulletSpeed:    1,
			RightFiringArc: FiringArc{Start: 0, End: 180},
			LeftFiringArc:  FiringArc{Start: 180, End: 360},
			FanStride:      1,
			FanTracks:      1,
		}
	}

	guided := newLauncher(guidedName).Fire(shooter, target)
	if len(guided) != 1 {
		t.Fatalf("guided launcher fired %d bullets, want 1", len(guided))
	}
	if !guided[0].IsGuided() || guided[0].TargetShipUid != target.Uid {
		t.Fatalf("guided bullet target = %q, want %q", guided[0].TargetShipUid, target.Uid)
	}
	if guided[0].GuidePos != guided[0].TargetPos {
		t.Fatalf("guide pos = %v, want launch aim point %v", guided[0].GuidePos, guided[0].TargetPos)
	}
	if wantLife := int(20/1.0*homingLifeRatio) + 5; guided[0].Life != wantLife {
		t.Fatalf("guided life = %d, want %d", guided[0].Life, wantLife)
	}

	plain := newLauncher(plainName).Fire(shooter, target)
	if len(plain) != 1 {
		t.Fatalf("plain launcher fired %d bullets, want 1", len(plain))
	}
	if plain[0].IsGuided() || plain[0].TargetShipUid != "" {
		t.Fatalf("plain bullet should stay unguided, got uid %q", plain[0].TargetShipUid)
	}
	if wantLife := int(20/1.0) + 5; plain[0].Life != wantLife {
		t.Fatalf("plain life = %d, want %d", plain[0].Life, wantLife)
	}
}

// TestTorpedoReloadUsesFastRoundsThenNormal 验证鱼雷发射管先按快速装填轮数装填，
// 用完后回落到 ReloadTime（正常/慢装填），而不是永远按快速时间循环。
// 场景：4 管发射器配置 ReloadTime=40s、FastReloadTime=10s、FastReloadRounds=1；
// 历史上带次发装填装置的日本鱼雷管只有一轮备雷，之后海上再装填应明显更慢。
// 预期：第 1 轮装填 10 秒完成，第 2、3 轮都要 40 秒；失败说明快装轮次没有被消耗，
// 或慢装填仍然走了快速时间。
// 覆盖：固定 SimTick 连续打空 3 轮，逐轮断言 ReloadRound、装填前最后一拍仍不可发射、
// 装填完成时 Reloaded=true，并用 reloadSeconds 核对当前轮时长。
func TestTorpedoReloadUsesFastRoundsThenNormal(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	const bulletName = "test-fast-reload-torpedo"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{Type: objBullet.TypeTorpedo}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid: "target", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 4), BelongPlayer: faction.ComputerAlpha,
	}
	launcher := &TorpedoLauncher{
		BulletName: bulletName, BulletCount: 2,
		ReloadTime: 40, FastReloadTime: 10, FastReloadRounds: 1,
		Range: 20, BulletSpeed: 1,
		RightFiringArc: FiringArc{Start: 0, End: 180},
		LeftFiringArc:  FiringArc{Start: 180, End: 360},
		FanStride:      1, FanTracks: 2,
	}

	fastTicks := ReloadTicks(10)
	slowTicks := ReloadTicks(40)
	cases := []struct {
		round      int
		wantTicks  int64
		wantSecond float64
	}{
		{round: 1, wantTicks: fastTicks, wantSecond: 10},
		{round: 2, wantTicks: slowTicks, wantSecond: 40},
		{round: 3, wantTicks: slowTicks, wantSecond: 40},
	}
	tick := int64(100)
	SetSimTick(tick)
	for _, tc := range cases {
		for shot := 0; shot < launcher.BulletCount; shot++ {
			if got := launcher.Fire(shooter, target); len(got) != 1 {
				t.Fatalf("round %d shot %d fired %d bullets, want 1", tc.round, shot+1, len(got))
			}
		}
		if launcher.ReloadRound != tc.round {
			t.Fatalf("reload round = %d, want %d", launcher.ReloadRound, tc.round)
		}
		if got := launcher.reloadSeconds(); math.Abs(got-tc.wantSecond) > 1e-9 {
			t.Fatalf("round %d reload seconds = %v, want %v", tc.round, got, tc.wantSecond)
		}
		SetSimTick(tick + tc.wantTicks - 1)
		if launcher.Reloaded() {
			t.Fatalf("round %d reloaded one tick early", tc.round)
		}
		SetSimTick(tick + tc.wantTicks)
		if !launcher.Reloaded() {
			t.Fatalf("round %d still reloading after %d ticks", tc.round, tc.wantTicks)
		}
		tick += tc.wantTicks
	}
}

// TestTorpedoReloadWithoutFastCapabilityUsesNormalTime 验证没有快速装填能力时，
// 每一轮都按 ReloadTime 装填，不会因为配置了快装轮数或残留在字段里就误走快速时间。
// 场景：两种旧配置——FastReloadTime=0（未配置快装时间）和 FastReloadRounds=0（显式无快装轮数）。
// 预期：打空后 5 秒仍不可发射，10 秒才恢复；失败说明零值快装能力被当成可用。
// 覆盖：表驱动两种配置，各打空一轮并断言 reloadSeconds/Reloaded 的 5s、10s 边界。
func TestTorpedoReloadWithoutFastCapabilityUsesNormalTime(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := SimTick()
	t.Cleanup(func() { SetSimTick(oldTick) })

	const bulletName = "test-slow-only-torpedo"
	oldBullet, hadBullet := objBullet.Map[bulletName]
	objBullet.Map[bulletName] = &objBullet.Bullet{Type: objBullet.TypeTorpedo}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[bulletName] = oldBullet
		} else {
			delete(objBullet.Map, bulletName)
		}
	})

	shooter := &BattleShip{
		Uid: "shooter", CurHP: 100, Length: 128, Width: 12.8,
		CurPos: objPos.NewR(10, 10), BelongPlayer: faction.HumanAlpha,
	}
	target := &BattleShip{
		Uid: "target", Type: ShipTypeDestroyer, CurHP: 100,
		CurPos: objPos.NewR(10, 4), BelongPlayer: faction.ComputerAlpha,
	}
	cases := []struct {
		name       string
		fastTime   float64
		fastRounds int
	}{
		{name: "no fast time", fastTime: 0, fastRounds: 1},
		{name: "zero fast rounds", fastTime: 5, fastRounds: 0},
	}
	for _, tc := range cases {
		SetSimTick(100)
		launcher := &TorpedoLauncher{
			BulletName: bulletName, BulletCount: 2,
			ReloadTime: 10, FastReloadTime: tc.fastTime, FastReloadRounds: tc.fastRounds,
			Range: 20, BulletSpeed: 1,
			RightFiringArc: FiringArc{Start: 0, End: 180},
			LeftFiringArc:  FiringArc{Start: 180, End: 360},
			FanStride:      1, FanTracks: 2,
		}
		for shot := 0; shot < launcher.BulletCount; shot++ {
			if got := launcher.Fire(shooter, target); len(got) != 1 {
				t.Fatalf("%s shot %d fired %d bullets, want 1", tc.name, shot+1, len(got))
			}
		}
		if got := launcher.reloadSeconds(); math.Abs(got-10) > 1e-9 {
			t.Fatalf("%s reload seconds = %v, want 10", tc.name, got)
		}
		SetSimTick(100 + ReloadTicks(5))
		if launcher.Reloaded() {
			t.Fatalf("%s reloaded before the normal reload time", tc.name)
		}
		SetSimTick(100 + ReloadTicks(10))
		if !launcher.Reloaded() {
			t.Fatalf("%s did not reload after the normal reload time", tc.name)
		}
	}
}

// TestTorpedoEffectiveReloadTimeAveragesFastAndSlowRounds 验证战力估算使用的平均装填时间：
// 有快速轮时按“快装轮数 + 其后慢装”折算，没有快速能力时取 ReloadTime。
// 场景：持续输出评估不能只看快速时间，否则带一轮备雷的发射管仍会被当成无限快装。
// 预期：10/40s、1 轮 → 25s；2 轮 → 20s；0 轮或 fastTime=0 → 40s；失败说明平均装填口径错误。
// 覆盖：表驱动 4 组快慢参数，直接断言 EffectiveReloadTime 的浮点结果。
func TestTorpedoEffectiveReloadTimeAveragesFastAndSlowRounds(t *testing.T) {
	cases := []struct {
		name       string
		fastTime   float64
		fastRounds int
		want       float64
	}{
		{name: "one fast round", fastTime: 10, fastRounds: 1, want: 25},
		{name: "two fast rounds", fastTime: 10, fastRounds: 2, want: 20},
		{name: "zero fast rounds", fastTime: 10, fastRounds: 0, want: 40},
		{name: "no fast time", fastTime: 0, fastRounds: 1, want: 40},
	}
	for _, tc := range cases {
		launcher := &TorpedoLauncher{
			ReloadTime:       40,
			FastReloadTime:   tc.fastTime,
			FastReloadRounds: tc.fastRounds,
		}
		if got := launcher.EffectiveReloadTime(); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("%s effective reload = %v, want %v", tc.name, got, tc.want)
		}
	}
}
