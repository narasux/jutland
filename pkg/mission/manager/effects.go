package manager

import (
	"math"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	"github.com/narasux/jutland/pkg/mission/object/trail"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	audioRes "github.com/narasux/jutland/pkg/resources/audio"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

const (
	// stoppedShipWakeFadeFrames 停船后原地不动时，旧尾迹的淡出帧数。
	stoppedShipWakeFadeFrames = 30
	// stoppedShipTurningWakeFadeFrames 停船后原地转向时，旧尾迹必须更快淡出：
	// 舰体绕中心旋转会把舰艉甩开，几十帧前留下的笔直尾迹会悬在舷侧，
	// 看起来像一条与舰体脱节的白色药丸，而不是航迹。
	stoppedShipTurningWakeFadeFrames = 12
	// stoppedShipTurningFadeDegrees 停船后航向变化超过该角度即视为原地转向。
	stoppedShipTurningFadeDegrees = 8
)

// 更新尾流状态（战舰，鱼雷，炮弹）
func (m *MissionManager) updateObjectTrails() {
	// 停船并原地转向的舰船需要加快旧尾迹淡出；记录每艘停船舰的淡出帧数。
	// map 跨拍复用，每拍先清空；否则上一拍的停船舰仍会命中新生成的尾流。
	if m.stationaryShipFadeFrames == nil {
		m.stationaryShipFadeFrames = make(map[string]float64, len(m.state.Arena.Ships))
	}
	stationaryShips := m.stationaryShipFadeFrames
	clear(stationaryShips)
	for uid, ship := range m.state.Arena.Ships {
		turning := ship.ObserveWakeRest(stoppedShipTurningFadeDegrees)
		if ship.CurSpeed > 0 {
			continue
		}
		frames := float64(stoppedShipWakeFadeFrames)
		if turning {
			frames = stoppedShipTurningWakeFadeFrames
		}
		stationaryShips[uid] = frames
	}
	for i := 0; i < len(m.state.Arena.Trails); i++ {
		trail := m.state.Arena.Trails[i]
		if trail.OwnerUid != "" {
			if frames, exists := stationaryShips[trail.OwnerUid]; exists {
				trail.BeginStopFade(frames)
			} else if _, exists := m.state.Arena.Ships[trail.OwnerUid]; !exists {
				trail.BeginStopFade(stoppedShipWakeFadeFrames)
			}
		}
		m.state.Arena.Trails[i].Update()
	}
	// 生命周期结束的放回对象池，不再留在战场列表里
	trails := m.state.Arena.Trails[:0]
	for _, t := range m.state.Arena.Trails {
		if t.IsAlive() {
			trails = append(trails, t)
			continue
		}
		trail.Release(t)
	}
	m.state.Arena.Trails = trails
	for _, ship := range m.state.Arena.Ships {
		if trails := ship.GenTrails(); trails != nil {
			m.state.Arena.Trails = append(m.state.Arena.Trails, ownTrails(trails, ship.BelongPlayer)...)
		}
	}
	for _, bt := range m.state.Arena.ForwardingBullets {
		// 炸弹目前没有尾流
		if bt.Type == objBullet.TypeBomb {
			continue
		}
		if trails := bt.GenTrails(); trails != nil {
			m.state.Arena.Trails = append(m.state.Arena.Trails, ownTrails(trails, bt.BelongPlayer)...)
		}
	}
	// 着水滑跑中的水上飞机产生水面尾流（泡沫 + 水痕）
	for _, plane := range m.state.Arena.Planes {
		if trails := plane.GenWaterWakeTrails(); trails != nil {
			m.state.Arena.Trails = append(m.state.Arena.Trails, ownTrails(trails, plane.BelongPlayer)...)
		}
	}
	// 消亡中的飞机生成火焰 + 黑烟尾流（拉烟效果）
	for _, plane := range m.state.Arena.DestroyedPlanes {
		if plane.CurSpeed <= 0 {
			continue
		}
		// 计算飞机尾部位置（相对飞机朝向的后方偏移）
		tailPos := plane.CurPos.Copy()
		sinVal := math.Sin(plane.CurRotation * math.Pi / 180)
		cosVal := math.Cos(plane.CurRotation * math.Pi / 180)
		tailOffset := plane.Length / constants.MapBlockSize * 0.3
		tailPos.SubRx(sinVal * tailOffset)
		tailPos.AddRy(cosVal * tailOffset)

		// 火焰尾流（橙红色，较小，扩散快，生命短）
		flame := trail.New(
			tailPos, textureImg.TrailShapeCircle,
			3.0, 0.8, // 初始尺寸 3，扩散速度 0.8
			80, 3.0, // 生命值 80，衰减速度 3.0
			0, 0,
			colorx.Orange,
		)
		// 黑烟尾流（深灰色，较大，扩散慢，生命长）
		smoke := trail.New(
			tailPos, textureImg.TrailShapeCircle,
			2.0, 0.5, // 初始尺寸 2，扩散速度 0.5
			120, 2.0, // 生命值 120，衰减速度 2.0
			2, 0, // 延迟 2 帧出现（略慢于火焰）
			colorx.DarkSilver,
		)
		flame.BelongPlayer, smoke.BelongPlayer = plane.BelongPlayer, plane.BelongPlayer
		m.state.Arena.Trails = append(m.state.Arena.Trails, flame, smoke)
	}
}

// ownTrails 给刚生成的尾流标上归属玩家，迷雾下据此决定遮挡。
func ownTrails(trails []*trail.Trail, player faction.Player) []*trail.Trail {
	for _, t := range trails {
		t.BelongPlayer = player
	}
	return trails
}

// 助推段落水水花：比整枚导弹小一圈。
const (
	boosterSplashCells = 0.45
	boosterSplashLife  = 45
)

// updateBoosters 推进被抛离的助推段与巡航级；落水时补一圈水花并移除。
func (m *MissionManager) updateBoosters() {
	if len(m.state.Arena.Boosters) == 0 {
		return
	}
	alive := m.state.Arena.Boosters[:0]
	for _, booster := range m.state.Arena.Boosters {
		booster.Update()
		if booster.Life > 0 {
			alive = append(alive, booster)
			continue
		}
		if !m.state.UI.GameOpts.DisplayHitEffects {
			continue
		}
		// 落在陆地上就不该画水花；近岸反潜时助推段可能真的掉在岸上。
		kind := objExplosion.KindSplash
		if mapCfg := m.state.Core.MissionMD.MapCfg; mapCfg != nil &&
			mapCfg.Map.IsLand(booster.Pos.MX, booster.Pos.MY) {
			kind = objExplosion.KindDust
		}
		m.effectSeq++
		m.state.Arena.Explosions = append(m.state.Arena.Explosions, objExplosion.NewHitEffect(
			kind, booster.Pos.Copy(), booster.Rotation,
			boosterSplashCells, boosterSplashLife, m.effectSeq, booster.BelongPlayer,
		))
	}
	m.state.Arena.Boosters = alive
}

// updateExplosions 推进并清理短生命周期的局部爆炸效果
func (m *MissionManager) updateExplosions() {
	for i := 0; i < len(m.state.Arena.Explosions); i++ {
		m.state.Arena.Explosions[i].Update()
	}

	explosions := m.state.Arena.Explosions[:0]
	for _, e := range m.state.Arena.Explosions {
		if e.IsAlive() {
			explosions = append(explosions, e)
		}
	}
	m.state.Arena.Explosions = explosions
}

// 更新局内战舰
func (m *MissionManager) updateMissionShips() {
	audioPlayQuota := 2
	// 如果战舰 HP 为 0，则需要走消亡流程。
	// 按 UID 遍历；先记账再统一 RemoveShip，避免在有序切片上边遍历边删除。
	var removeUIDs []string
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship.CurHP <= 0 {
			m.markTargetingDirty()
			// 在战舰离场前记账：残骸动画结束、机库清空后无法再反推真实损失
			planesLost := 0
			for idx := range ship.Aircraft.Groups {
				if count := int(ship.Aircraft.Groups[idx].CurCount); count > 0 {
					planesLost += count
				}
			}
			m.state.Stats.RecordShipLost(ship)
			m.observeSink(ship, planesLost)
			// 这里做了取巧，复用 CurHP 用于后续渲染爆炸效果
			ship.CurHP = textureImg.MaxShipExplodeState

			if !m.headless && audioPlayQuota > 0 && m.state.View.Camera.Contains(ship.CurPos) {
				audio.PlayAudioToEnd(audioRes.NewShipExplode())
				audioPlayQuota--
			}

			m.state.Arena.DestroyedShips = append(m.state.Arena.DestroyedShips, ship)
			removeUIDs = append(removeUIDs, ship.Uid)
		}
	}
	for _, uid := range removeUIDs {
		m.state.Arena.RemoveShip(uid)
	}

	// 消亡中的战舰会逐渐掉血到 0
	for _, ship := range m.state.Arena.DestroyedShips {
		ship.CurHP -= 0.5
		// 支持逐渐减速的效果，而不是直接就变成 0
		ship.CurSpeed = max(0, ship.CurSpeed-ship.MaxSpeed/30)
	}

	// 移除已经完全消亡的战舰
	destroyedShips := m.state.Arena.DestroyedShips[:0]
	for _, ship := range m.state.Arena.DestroyedShips {
		if ship.CurHP > 0 {
			destroyedShips = append(destroyedShips, ship)
		}
	}
	m.state.Arena.DestroyedShips = destroyedShips
}

// 更新局内战机
func (m *MissionManager) updateMissionPlanes() {
	// 如果战机 HP 为 0，则需要走消亡流程。
	// 与战舰相同：按 UID 遍历，先记账再统一 RemovePlane。
	var removeUIDs []string
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.CurHP <= 0 {
			m.markTargetingDirty()
			m.state.Stats.RecordPlaneLost(plane)
			m.observeLoss(plane)
			if base, ok := m.state.FindAircraftBase(plane.BelongShip); ok {
				// 机场飞机损失：库存已在起飞时扣减，这里仅累计损失统计
				if af, isAirfield := base.(*objBuilding.Airfield); isAirfield {
					af.RecordLoss(plane.Name)
				}
				base.BaseAircraft().CancelLanding(plane.Uid)
			}
			// 这里做了取巧，复用 CurHP 用于后续渲染爆炸效果
			plane.CurHP = textureImg.MaxPlaneExplodeState

			// 随机决定坠落偏转方向和幅度，存储在 RemainRange 中（借用该字段）
			// 范围 [-0.5, 0.5]，正值右偏，负值左偏
			plane.RemainRange = objUnit.RandFloat64() - 0.5

			m.state.Arena.DestroyedPlanes = append(m.state.Arena.DestroyedPlanes, plane)
			removeUIDs = append(removeUIDs, plane.Uid)
		}
	}
	for _, uid := range removeUIDs {
		m.state.Arena.RemovePlane(uid)
	}

	mapCfg := m.state.Core.MissionMD.MapCfg
	for _, plane := range m.state.Arena.DestroyedPlanes {
		// 消亡中的战机会逐渐掉血到 0
		plane.CurHP -= 1
		// 模拟被击落效果：逐渐减速（比战舰更缓）并保持惯性前进
		plane.CurSpeed = max(0, plane.CurSpeed-plane.MaxSpeed/60)
		// 模拟失控螺旋：每帧添加微小旋转偏转（借用 RemainRange 存储偏转方向）
		plane.CurRotation += plane.RemainRange
		if plane.CurSpeed > 0 {
			nextPos := plane.CurPos.Copy()
			nextPos.AddRx(math.Sin(plane.CurRotation*math.Pi/180) * plane.CurSpeed)
			nextPos.SubRy(math.Cos(plane.CurRotation*math.Pi/180) * plane.CurSpeed)
			nextPos.EnsureBorder(float64(mapCfg.Width-2), float64(mapCfg.Height-2))
			plane.CurPos = nextPos
		}
	}

	// 移除已经完全消亡的战舰
	destroyedPlanes := m.state.Arena.DestroyedPlanes[:0]
	for _, plane := range m.state.Arena.DestroyedPlanes {
		if plane.CurHP > 0 {
			destroyedPlanes = append(destroyedPlanes, plane)
		}
	}
	m.state.Arena.DestroyedPlanes = destroyedPlanes
}
