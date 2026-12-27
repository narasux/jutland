package manager

import (
	"math"
	"sort"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

const (
	// missileHitLengthCells / missileHitWidthCells 是本作导弹的拦截命中框（地图格）。
	// 导弹贴图远小于舰船，命中框按小目标矩形处理；近防炮逐发炮弹与旋转矩形求交。
	missileHitLengthCells = 0.24
	missileHitWidthCells  = 0.08
	// defaultAntiMissileSAMChance 未配置 antiAirHitChance 的防空导弹兜底命中率。
	defaultAntiMissileSAMChance = 0.7
	// missileOverkillRatio 在飞拦截期望伤害超过剩余 HP 的这个倍数时，多目标间转火。
	missileOverkillRatio = 1.15
	// missileKillEffectLife 击落反舰导弹的空中爆炸持续拍数。
	missileKillEffectLife = 24
)

type antiMissileThreat struct {
	target       *objBullet.Bullet
	timeToImpact float64
}

// rebuildAntiMissileCandidates 每拍收集仍在飞行的对舰/对地导弹并计算在飞拦截期望伤害。
// 空对空导弹不进入炮射反导：否则小口径机炮也能以默认 1 点拦截 HP 扫掉 AIM-54/AIM-9X。
// 只扫描一次 ForwardingBullets，逐舰/逐机择敌时复用小列表。
func (m *MissionManager) rebuildAntiMissileCandidates() {
	m.antiMissileCandidates = m.antiMissileCandidates[:0]
	if m.missileIncomingDamage == nil {
		m.missileIncomingDamage = map[*objBullet.Bullet]float64{}
	} else {
		clear(m.missileIncomingDamage)
	}
	for _, bt := range m.state.Arena.ForwardingBullets {
		if bt.Type == objBullet.TypeMissile &&
			bt.HitObjType == object.TypeNone && bt.Life > 0 &&
			bt.TargetObjType != object.TypePlane {
			m.antiMissileCandidates = append(m.antiMissileCandidates, bt)
		}
		if bt.TargetMissile == nil || bt.TargetObjType != object.TypeMissile {
			continue
		}
		target := bt.TargetMissile
		if target.HitObjType != object.TypeNone || target.CurHP <= 0 {
			continue
		}
		if bt.Type == objBullet.TypeMissile {
			chance := bt.AntiAirHitChance
			if chance <= 0 {
				chance = defaultAntiMissileSAMChance
			}
			m.missileIncomingDamage[target] += target.CurHP * chance
			continue
		}
		m.missileIncomingDamage[target] += bt.Damage * aaHitChance(bt.Diameter, 1)
	}
}

// missileDetected 判断敌方导弹是否已被该玩家发现。
// 无论迷雾显示是否开启，反导锁敌都要求导弹进入任意友舰 / 在空飞机 / 机场的
// 探测圈；LRASM 等低可探测导弹的发现距离按 StealthFactor 缩短。
func (m *MissionManager) missileDetected(player faction.Player, bt *objBullet.Bullet) bool {
	if m.state == nil {
		return false
	}
	return m.detectedWithinSight(player, bt.CurPos, bt.StealthFactor())
}

// detectedWithinSight 检查目标位置是否落在本阵营任一舰船 / 在空飞机 /
// 机场的探测圈内；factor 是导弹低可探测系数（发现距离倍率）。
func (m *MissionManager) detectedWithinSight(
	player faction.Player, pos objPos.MapPos, factor float64,
) bool {
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship.BelongPlayer != player || ship.CurHP <= 0 || ship.SightRange <= 0 {
			continue
		}
		radius := ship.SightRange
		if ship.Submerged() {
			radius = ship.SonarReferenceRange()
		}
		if pos.Distance(ship.CurPos) <= radius*factor {
			return true
		}
	}
	for _, plane := range m.state.Arena.OrderedPlanes() {
		if plane.BelongPlayer != player || plane.CurHP <= 0 ||
			!plane.ProvidesSight() || plane.SightRange <= 0 {
			continue
		}
		if pos.Distance(plane.CurPos) <= plane.SightRange*factor {
			return true
		}
	}
	for _, airfield := range m.state.Arena.OrderedAirfields() {
		if airfield.BelongPlayer != player {
			continue
		}
		if pos.Distance(airfield.Pos) <= objUnit.SightRangeAirfield*factor {
			return true
		}
	}
	return false
}

// missileThreatPos 返回这枚导弹正威胁的本阵营单位位置。
// 有目标 UID 时按归属判断（不把飞向敌舰的导弹当成威胁）；
// 目标已从战场消失时退回直线航迹预测，避免分弹头 / 失锁导弹被漏拦。
func (m *MissionManager) missileThreatPos(
	bt *objBullet.Bullet, player faction.Player,
) (objPos.MapPos, bool) {
	if bt == nil || bt.Type != objBullet.TypeMissile ||
		bt.HitObjType != object.TypeNone || bt.BelongPlayer == player {
		return objPos.MapPos{}, false
	}
	switch bt.TargetObjType {
	case object.TypeShip:
		if bt.TargetUID != "" {
			if ship := m.state.Arena.Ships[bt.TargetUID]; ship != nil {
				if ship.BelongPlayer == player && ship.CurHP > 0 {
					return ship.CurPos, true
				}
				return objPos.MapPos{}, false
			}
		}
		return m.missileWillHitFriendlyShip(bt, player)
	case object.TypePlane:
		if plane := m.state.Arena.Planes[bt.TargetUID]; plane != nil {
			if plane.BelongPlayer == player && plane.CurHP > 0 {
				return plane.CurPos, true
			}
		}
	}
	return objPos.MapPos{}, false
}

// missileWillHitFriendlyShip 是目标 UID 缺失时的兜底：按当前航向做直线预测，
// 命中半径覆盖舰体与少量引信误差。
func (m *MissionManager) missileWillHitFriendlyShip(
	bt *objBullet.Bullet, player faction.Player,
) (objPos.MapPos, bool) {
	radians := bt.Rotation * math.Pi / 180
	dirX, dirY := math.Sin(radians), -math.Cos(radians)
	best := math.MaxFloat64
	var bestPos objPos.MapPos
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship.BelongPlayer != player || ship.CurHP <= 0 || ship.Submerged() {
			continue
		}
		relX := ship.CurPos.RX - bt.CurPos.RX
		relY := ship.CurPos.RY - bt.CurPos.RY
		along := relX*dirX + relY*dirY
		if along < 0 {
			continue
		}
		perp := math.Abs(relX*dirY - relY*dirX)
		if perp > ship.HitHullRadius()+0.35 {
			continue
		}
		ttI := math.Hypot(relX, relY) / max(bt.Speed, 1e-6)
		if ttI < best {
			best = ttI
			bestPos = ship.CurPos
		}
	}
	if best == math.MaxFloat64 {
		return objPos.MapPos{}, false
	}
	return bestPos, true
}

// buildAntiMissileTargets 为某个防空单位构建按预计命中时间排序的反导目标列表。
// 只收录本阵营已发现、且正威胁本阵营舰船/飞机的敌方导弹，并尽量避开已被在飞
// 火力覆盖到足够的导弹，把后续炮座转去下一枚。
func (m *MissionManager) buildAntiMissileTargets(
	origin objPos.MapPos, player faction.Player, maxRange float64,
) []objUnit.Hurtable {
	if maxRange <= 0 || len(m.antiMissileCandidates) == 0 {
		return nil
	}
	m.antiMissileScratch = m.antiMissileScratch[:0]
	for _, bt := range m.antiMissileCandidates {
		if bt.CurPos.Distance(origin) > maxRange {
			continue
		}
		threatPos, ok := m.missileThreatPos(bt, player)
		if !ok || !m.missileDetected(player, bt) {
			continue
		}
		ttI := bt.CurPos.Distance(threatPos) / max(bt.Speed, 1e-6)
		m.antiMissileScratch = append(m.antiMissileScratch, antiMissileThreat{
			target: bt, timeToImpact: ttI,
		})
	}
	if len(m.antiMissileScratch) == 0 {
		return nil
	}
	sort.SliceStable(m.antiMissileScratch, func(i, j int) bool {
		return m.antiMissileScratch[i].timeToImpact < m.antiMissileScratch[j].timeToImpact
	})

	selected := m.antiMissileScratch
	if len(m.antiMissileScratch) > 1 {
		m.antiMissileSelected = m.antiMissileSelected[:0]
		for _, candidate := range m.antiMissileScratch {
			incoming := m.missileIncomingDamage[candidate.target]
			if incoming >= candidate.target.CurHP*missileOverkillRatio {
				continue
			}
			m.antiMissileSelected = append(m.antiMissileSelected, candidate)
		}
		if len(m.antiMissileSelected) > 0 {
			selected = m.antiMissileSelected
		}
	}

	for len(m.antiMissileTargetPool) < len(selected) {
		m.antiMissileTargetPool = append(m.antiMissileTargetPool, objUnit.MissileTarget{})
	}
	if cap(m.antiMissileHurtable) < len(selected) {
		m.antiMissileHurtable = make([]objUnit.Hurtable, len(selected))
	} else {
		m.antiMissileHurtable = m.antiMissileHurtable[:len(selected)]
	}
	for i, candidate := range selected {
		m.antiMissileTargetPool[i].Bullet = candidate.target
		m.antiMissileHurtable[i] = &m.antiMissileTargetPool[i]
	}
	return m.antiMissileHurtable
}

// firePlaneAntiMissile 让在空飞机用机载防空武器尝试拦截威胁导弹。
// 与舰船相同：按预计命中时间尝试目标，第一架能开火的武器发射成功即可。
func (m *MissionManager) firePlaneAntiMissile(plane *objUnit.Plane) []*objBullet.Bullet {
	if plane == nil || plane.Weapon.MaxToPlaneRange <= 0 || !plane.Weapon.AnyReloaded() {
		return nil
	}
	targets := m.buildAntiMissileTargets(
		plane.CurPos, plane.BelongPlayer, plane.Weapon.MaxToPlaneRange,
	)
	for _, target := range targets {
		if bullets := plane.Fire(target); len(bullets) > 0 {
			return bullets
		}
	}
	return nil
}

// resolveMissileInterceptions 在舰船/飞机命中结算之前统一处理反导命中。
// 先结算拦截再结算导弹对舰/对机伤害，保证同一拍里即使来袭导弹本来会撞上舰体，
// 只要拦截弹已在这拍命中它，导弹就不会继续造成伤害。
func (m *MissionManager) resolveMissileInterceptions() {
	for _, bt := range m.state.Arena.ForwardingBullets {
		if bt.HitObjType != object.TypeNone || bt.TargetMissile == nil ||
			bt.TargetObjType != object.TypeMissile {
			continue
		}
		if bt.Type != objBullet.TypeShell && bt.Type != objBullet.TypeMissile &&
			bt.Type != objBullet.TypeRocket {
			continue
		}
		target := bt.TargetMissile
		if target.HitObjType != object.TypeNone || target.CurHP <= 0 || target.Life <= 0 {
			continue
		}
		if !m.state.UI.GameOpts.FriendlyFire && bt.BelongPlayer == target.BelongPlayer {
			continue
		}
		x1, y1, x2, y2 := relativeSegment(bt, target)
		if bt.Type == objBullet.TypeMissile || bt.HasAirburst() {
			radius := max(bt.ProximityRadius, missileHitWidthCells/2)
			if segmentPointDistanceSq(x1, y1, x2, y2) > radius*radius {
				continue
			}
			// 近炸引信起爆后拦截弹即消耗；是否击落由单发命中率决定。
			bt.HitObjType = object.TypeMissile
			bt.HitKind = "airburst"
			chance := bt.AntiAirHitChance
			if bt.Type != objBullet.TypeMissile || chance <= 0 {
				chance = aaHitChance(bt.Diameter, 1)
			}
			if chance <= 0 {
				chance = defaultAntiMissileSAMChance
			}
			if objUnit.RandFloat64() < chance {
				m.hurtMissile(target, bt)
			} else {
				m.spawnAntiMissileFlakBurst(bt.CurPos, bt.BelongPlayer)
			}
			continue
		}
		// 直射炮弹：相对运动轨迹与导弹小矩形求交，命中后每发只掷一次命中率。
		if !geometry.IsSegmentIntersectRotatedRectangle(
			x1, y1, x2, y2, 0, 0,
			missileHitLengthCells, missileHitWidthCells, target.Rotation,
		) {
			continue
		}
		// 一发炮弹可能连续多拍压在导弹上，和反鱼雷一样只掷一次骰。
		bt.TargetMissile = nil
		if objUnit.RandFloat64() >= aaHitChance(bt.Diameter, 1) {
			continue
		}
		bt.HitObjType = object.TypeMissile
		m.hurtMissile(target, bt)
	}
}

// relativeSegment 返回拦截弹相对目标导弹在上一拍末到本拍末的位移线段。
// 直接拿两段绝对轨迹求交会漏掉迎头高速交汇，换算到目标坐标系后等价于
// 静止目标被一条相对速度线段穿过。
func relativeSegment(interceptor, target *objBullet.Bullet) (x1, y1, x2, y2 float64) {
	intRad := interceptor.Rotation * math.Pi / 180
	intPrevX := interceptor.CurPos.RX - math.Sin(intRad)*interceptor.Speed
	intPrevY := interceptor.CurPos.RY + math.Cos(intRad)*interceptor.Speed
	tgtRad := target.Rotation * math.Pi / 180
	tgtPrevX := target.CurPos.RX - math.Sin(tgtRad)*target.Speed
	tgtPrevY := target.CurPos.RY + math.Cos(tgtRad)*target.Speed
	return intPrevX - tgtPrevX, intPrevY - tgtPrevY,
		interceptor.CurPos.RX - target.CurPos.RX,
		interceptor.CurPos.RY - target.CurPos.RY
}

// segmentPointDistanceSq 返回线段 (x1,y1)-(x2,y2) 到原点的最短距离平方。
func segmentPointDistanceSq(x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	lenSq := dx*dx + dy*dy
	if lenSq <= 0 {
		return x1*x1 + y1*y1
	}
	t := -(x1*dx + y1*dy) / lenSq
	t = min(1, max(0, t))
	px, py := x1+t*dx, y1+t*dy
	return px*px + py*py
}

// hurtMissile 结算防空火力对导弹的一次命中、反馈与击落战报。
func (m *MissionManager) hurtMissile(target, interceptor *objBullet.Bullet) {
	if target == nil || interceptor == nil {
		return
	}
	applied, killed := target.TakeInterceptDamage(interceptor)
	if applied <= 0 && !killed {
		return
	}
	interceptor.RealDamage += applied
	if !killed {
		// 受伤尾迹通过 Bullet.Damaged 在后续帧持续冒烟，这里再补一团命中硝烟。
		m.spawnAntiMissileFlakBurst(target.CurPos, interceptor.BelongPlayer)
		return
	}
	m.spawnMissileKillExplosion(target, interceptor)
	name, actorType, isPlane := m.combatantInfo(interceptor)
	info := bulletHitInfo(interceptor)
	info.Damage = applied
	m.state.Stats.RecordBattleLog(state.BattleLogEntry{
		Tick:            objUnit.SimTick(),
		ActorPlayer:     interceptor.BelongPlayer,
		ActorName:       name,
		ActorType:       actorType,
		ActorIsPlane:    isPlane,
		TargetPlayer:    target.BelongPlayer,
		TargetName:      target.Name,
		TargetType:      "missile",
		TargetIsMissile: true,
		Action:          state.BattleLogMissileShotDown,
		Count:           1,
		Hit:             info,
		TotalDamage:     target.InterceptDamageTaken,
	})
}

// spawnAntiMissileFlakBurst 生成命中导弹时的破片硝烟；受显示特效开关和同屏上限约束。
func (m *MissionManager) spawnAntiMissileFlakBurst(pos objPos.MapPos, owner faction.Player) {
	if !m.state.UI.GameOpts.DisplayHitEffects ||
		len(m.state.Arena.Explosions) >= maxLiveEffects {
		return
	}
	m.effectSeq++
	m.state.Arena.Explosions = append(m.state.Arena.Explosions,
		objExplosion.NewFlakBurst(pos.Copy(), 0, owner, m.effectSeq))
}

// spawnMissileKillExplosion 生成反舰导弹被击落时的空中爆炸。
func (m *MissionManager) spawnMissileKillExplosion(target, interceptor *objBullet.Bullet) {
	if !m.state.UI.GameOpts.DisplayHitEffects ||
		len(m.state.Arena.Explosions) >= maxLiveEffects {
		return
	}
	m.effectSeq++
	// 重型弹体被击落时爆炸略大，轻型弹保持小而清楚，避免遮住其它来袭导弹。
	size := 0.5 + 0.2*min(target.MaxInterceptHP()/240, 1)
	m.state.Arena.Explosions = append(m.state.Arena.Explosions,
		objExplosion.NewHitEffect(
			objExplosion.KindRocketAirburst,
			target.CurPos.Copy(),
			target.Rotation,
			size,
			missileKillEffectLife,
			m.effectSeq,
			interceptor.BelongPlayer,
		))
}
