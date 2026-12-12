package manager

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objDamage "github.com/narasux/jutland/pkg/mission/object/damage"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// ramContactCellSize 撞击接触检测的网格边长（地图格）。
// 舰体通常只有 1~2 格长，用炮弹的 8 格桶会把大量不相邻的船放进同一候选集。
const ramContactCellSize = 2.0

// maxContactSeparation 敌舰单舰单拍的最大分离位移（地图格）。
// 深穿透时分多拍推开，避免把船瞬间弹到另一侧。
const maxContactSeparation = 0.5

// friendlyContactSeparation 友军软分离单舰单拍的最大位移（地图格）。
// 友军不掉速、不结算撞击，只把重叠的舰体轻轻推开；上限取敌舰的 1/5，
// 避免编队行军时被分离位移横拖出明显的滑步。
const friendlyContactSeparation = 0.1

const (
	// friendlyBumpPauseTicks 友军碰撞后撞上去的一方暂停的拍数（约 0.5 秒）。
	friendlyBumpPauseTicks = 30
	// friendlyBumpPassTicks 暂停结束后允许穿越友军的拍数（约 1.5 秒）。
	// 没有这段放行窗口，暂停结束会立刻再次撞上同一艘船，变成反复点头。
	friendlyBumpPassTicks = 90
	// friendlyBumpMinClosingKnots 判定“主动撞上去”的最小接近速度（节）。
	friendlyBumpMinClosingKnots = 4.0
	// friendlyPauseMinKnots 只要有一方在航行，重叠就由应让行的一方暂停。
	friendlyPauseMinKnots = 1.5
	// friendlySeparatingKnots 已经在互相远离超过该速度时不再处理，避免干扰脱离接触。
	friendlySeparatingKnots = 1.0
	// friendlyFollowLookahead 前向跟距检测距离（格）：只对正前方这个范围内的友军限速。
	friendlyFollowLookahead = 3.0
	// friendlyFollowGap 期望的船体净距（格）：小于该值时后船开始降速。
	// 1 格净距会让港口队列拉得过长、通过变慢，0.35 格仍能保证不接触。
	friendlyFollowGap = 0.35
	// friendlyFollowMinGap 最小船体净距（格）：小于该值时后船停车。
	friendlyFollowMinGap = 0.05
	// friendlyFollowLateral 跟距锥形半宽余量（格）：并排但不在船尾方向的友军不触发。
	friendlyFollowLateral = 0.35
	// friendlyFollowSameHeadingDot 只对同向航行的友军做跟距；对向/大角度交叉交给让行。
	// cos(60°)=0.5，航向差超过 60° 不触发。
	friendlyFollowSameHeadingDot = 0.5
	// friendlyFollowBlockedTicks 连续被挡多少拍后忽略跟距（约 0.75 秒）。
	friendlyFollowBlockedTicks = 45
	// friendlyFollowIgnoreTicks 忽略跟距的持续时间（约 1.5 秒），让后船有机会通过。
	friendlyFollowIgnoreTicks = 90
)

// contactSpeedKeep 舰艏正撞后保留的航速比例：正撞几乎停船，擦碰只掉少量航速。
// 同时作为接触期间允许的最高航速比例，避免横向擦碰时舰体被分离位移以满速拖走。
const contactSpeedKeep = 0.2

// updateShipContacts 检测舰船之间的接触：敌方结算撞击伤害，并做碰撞分离与掉速；
// 友军航行中重叠时由应让行的一方短暂停船让行，停船重叠时才做软分离（不掉速、不结算撞击）。
// 舰体碰撞始终开启；enableRamming 只控制撞击伤害，关闭时舰船仍会互相阻挡。
func (m *MissionManager) updateShipContacts() {
	ships := m.state.Arena.OrderedShips()
	if len(ships) == 0 {
		return
	}
	ramActive := m.anyRamActive(ships)
	// 每艘舰每拍只处理一次分离，避免同一艘船被多对接触连续推走。
	separated := make(map[string]struct{}, 8)

	buckets := make(map[uint64][]*objUnit.BattleShip, len(ships))
	maxHalf, maxMove := 0.0, 0.0
	for _, ship := range ships {
		if !contactShipAlive(ship) {
			continue
		}
		half := math.Hypot(ship.Length, ship.Width) / 2 / constants.MapBlockSize
		maxHalf = max(maxHalf, half)
		maxMove = max(maxMove, ship.CurSpeed)
		key := ramBucketKey(ramBucket(ship.CurPos.RX), ramBucket(ship.CurPos.RY))
		buckets[key] = append(buckets[key], ship)
	}
	for _, a := range ships {
		if !contactShipAlive(a) {
			continue
		}
		halfA := math.Hypot(a.Length, a.Width) / 2 / constants.MapBlockSize
		rings := int(math.Ceil((halfA + maxHalf + maxMove) / ramContactCellSize))
		bx, by := ramBucket(a.CurPos.RX), ramBucket(a.CurPos.RY)
		for iy := by - rings; iy <= by+rings; iy++ {
			for ix := bx - rings; ix <= bx+rings; ix++ {
				for _, b := range buckets[ramBucketKey(ix, iy)] {
					if b.Uid <= a.Uid {
						continue
					}
					if !contactShipAlive(b) {
						continue
					}
					ct, ok := contactBetweenShips(a, b)
					if !ok {
						continue
					}
					samePlayer := a.BelongPlayer == b.BelongPlayer
					if ramActive && !samePlayer {
						// 先按撞击瞬间的航速结算伤害，再掉速 / 分离；
						// 否则正撞会先把自己减到最低速，低于 minSpeed 而漏掉伤害。
						// 接触开始标记只服务撞击伤害：碰撞掉速每拍都要施加，否则顶着对方会重新加速。
						beganA := a.RamContactBegan(b.Uid)
						beganB := b.RamContactBegan(a.Uid)
						m.tryRamShip(a, b, ct.PointX, ct.PointY, ct.NormalX, ct.NormalY, beganA)
						m.tryRamShip(b, a, ct.PointX, ct.PointY, -ct.NormalX, -ct.NormalY, beganB)
					}
					if a.CurHP > 0 && b.CurHP > 0 {
						if samePlayer {
							m.resolveFriendlyContact(a, b, separated)
						} else {
							m.resolveShipContact(a, b, ct, separated)
						}
					}
				}
			}
		}
	}

	if ramActive {
		m.updateShipPlaneContacts(ships)
	}
}

// updateShipPlaneContacts 处理 canHitPlanes 特殊单位（水滴）的撞机。
func (m *MissionManager) updateShipPlaneContacts(ships []*objUnit.BattleShip) {
	for _, ship := range ships {
		if !contactShipAlive(ship) || !ship.Ram.CanHitPlanes || !ramSettingActive(ship) {
			continue
		}
		for _, plane := range m.state.Arena.OrderedPlanes() {
			if plane.CurHP <= 0 || plane.BelongPlayer == ship.BelongPlayer {
				continue
			}
			ct, ok := contactBetweenShipPlane(ship, plane)
			if !ok {
				continue
			}
			m.tryRamPlane(ship, plane, ct.PointX, ct.PointY, ct.NormalX, ct.NormalY)
		}
	}
}

// ramSweepMinSpeed 超过该内部速度（地图格/拍）的舰船需要做路径扫掠，
// 否则水滴这类 1000 节单位会在一拍内直接穿过目标。
const ramSweepMinSpeed = 0.05

// contactBetweenShips 返回从 B 指向 A 的接触信息。
// 快速移动的一方按本拍位移做子步采样，避免单点 OBB 检测漏掉高速穿透。
func contactBetweenShips(a, b *objUnit.BattleShip) (geometry.RectContact, bool) {
	if a.CurSpeed >= b.CurSpeed && a.CurSpeed > ramSweepMinSpeed {
		return sweptShipContact(a, b)
	}
	if b.CurSpeed > ramSweepMinSpeed {
		ct, ok := sweptShipContact(b, a)
		if ok {
			ct.NormalX, ct.NormalY = -ct.NormalX, -ct.NormalY
		}
		return ct, ok
	}
	ct := shipRectContactAt(a, a.CurPos.RX, a.CurPos.RY, b)
	return ct, ct.OK
}

func contactBetweenShipPlane(ship *objUnit.BattleShip, plane *objUnit.Plane) (geometry.RectContact, bool) {
	if ship.CurSpeed <= ramSweepMinSpeed {
		ct := shipPlaneRectContactAt(ship, ship.CurPos.RX, ship.CurPos.RY, plane)
		return ct, ct.OK
	}
	dist := ship.CurSpeed
	step := max(0.03, min(ship.Width, plane.Width)/constants.MapBlockSize)
	n := min(int(math.Ceil(dist/step)), 64)
	if n <= 1 {
		ct := shipPlaneRectContactAt(ship, ship.CurPos.RX, ship.CurPos.RY, plane)
		return ct, ct.OK
	}
	s, c := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	startX := ship.CurPos.RX - s*dist
	startY := ship.CurPos.RY + c*dist
	for k := 1; k <= n; k++ {
		t := float64(k) / float64(n)
		x := startX + (ship.CurPos.RX-startX)*t
		y := startY + (ship.CurPos.RY-startY)*t
		ct := shipPlaneRectContactAt(ship, x, y, plane)
		if ct.OK {
			return ct, true
		}
	}
	return geometry.RectContact{}, false
}

// sweptShipContact 让 mover 沿本拍位移（当前位置减去航向×速度）采样，
// 返回从 other 指向 mover 的接触信息。
func sweptShipContact(mover, other *objUnit.BattleShip) (geometry.RectContact, bool) {
	dist := mover.CurSpeed
	step := max(0.03, min(mover.Width, other.Width)/constants.MapBlockSize)
	n := min(int(math.Ceil(dist/step)), 64)
	if n <= 1 {
		ct := shipRectContactAt(mover, mover.CurPos.RX, mover.CurPos.RY, other)
		return ct, ct.OK
	}
	s, c := math.Sin(mover.CurRotation*math.Pi/180), math.Cos(mover.CurRotation*math.Pi/180)
	startX := mover.CurPos.RX - s*dist
	startY := mover.CurPos.RY + c*dist
	for k := 1; k <= n; k++ {
		t := float64(k) / float64(n)
		x := startX + (mover.CurPos.RX-startX)*t
		y := startY + (mover.CurPos.RY-startY)*t
		ct := shipRectContactAt(mover, x, y, other)
		if ct.OK {
			return ct, true
		}
	}
	return geometry.RectContact{}, false
}

func shipRectContactAt(
	mover *objUnit.BattleShip, x, y float64, other *objUnit.BattleShip,
) geometry.RectContact {
	return geometry.RotatedRectContact(
		x, y,
		mover.Length/constants.MapBlockSize, mover.Width/constants.MapBlockSize, mover.CurRotation,
		other.CurPos.RX, other.CurPos.RY,
		other.Length/constants.MapBlockSize, other.Width/constants.MapBlockSize, other.CurRotation,
	)
}

func shipPlaneRectContactAt(
	ship *objUnit.BattleShip, x, y float64, plane *objUnit.Plane,
) geometry.RectContact {
	return geometry.RotatedRectContact(
		x, y,
		ship.Length/constants.MapBlockSize, ship.Width/constants.MapBlockSize, ship.CurRotation,
		plane.CurPos.RX, plane.CurPos.RY,
		plane.Length/constants.MapBlockSize, plane.Width/constants.MapBlockSize, plane.CurRotation,
	)
}

func contactShipAlive(ship *objUnit.BattleShip) bool {
	return ship != nil && ship.CurHP > 0 && !ship.Submerged()
}

// ramSettingActive 普通战舰受游戏设置开关控制；配置 alwaysOn 的特殊单位不受影响。
func ramSettingActive(ship *objUnit.BattleShip) bool {
	if ship == nil || !ship.Ram.Enabled() {
		return false
	}
	if ship.Ram.AlwaysOn {
		return true
	}
	return config.G != nil && config.G.EnableRamming
}

// anyRamActive 本拍是否存在可结算撞击的舰船；用于跳过无关的接触/撞机遍历。
func (m *MissionManager) anyRamActive(ships []*objUnit.BattleShip) bool {
	for _, ship := range ships {
		if contactShipAlive(ship) && ramSettingActive(ship) {
			return true
		}
	}
	return false
}

// resolveShipContact 处理一次接触的物理响应：掉速 + 按吨位分离。
// 掉速每拍都施加：顶着对方时如果只在接触首拍结算，推进器会立刻把航速加回满速，
// 面板显示 100% 却根本推不动，碰撞分离的横向位移还会把尾流拖成两条横向痕迹。
// 持续接触时航速会很快掉到接近 0，这正是两舰互相顶住时应有的状态。
func (m *MissionManager) resolveShipContact(
	a, b *objUnit.BattleShip, ct geometry.RectContact,
	separated map[string]struct{},
) {
	a.MarkContact()
	b.MarkContact()
	applyContactSpeedLoss(a, ct.NormalX, ct.NormalY)
	applyContactSpeedLoss(b, -ct.NormalX, -ct.NormalY)
	m.trySeparateShips(a, b, separated, maxContactSeparation)
}

// updateFriendlyFollowCaps 每拍为每艘航行中的舰计算前方友军跟距限速。
// 只对本舰正前方锥形内的同阵营舰生效：前方船体净距小于期望值时按比例降速，
// 小于最小净距时完全停车。这样航行中的队列会在进入船尾前减速，而不是叠上后
// 才靠位置修正横推。
func (m *MissionManager) updateFriendlyFollowCaps() {
	now := objUnit.SimTick()
	ships := m.state.Arena.OrderedShips()
	for _, ship := range ships {
		ship.FriendlyFollowCapActive = false
		ship.FriendlyFollowCap = 0
		if ship.FriendlyFollowIgnoreUntil > now {
			ship.FriendlyFollowBlockedTicks = 0
		}
	}
	for _, self := range ships {
		if !contactShipAlive(self) || self.CurSpeed <= 0 {
			continue
		}
		if self.FriendlyFollowIgnoreUntil > now {
			continue
		}
		sin, cos := math.Sin(self.CurRotation*math.Pi/180), math.Cos(self.CurRotation*math.Pi/180)
		fx, fy := sin, -cos
		rx, ry := cos, sin
		cap := math.Inf(1)
		for _, other := range ships {
			if other == self || other.BelongPlayer != self.BelongPlayer || !contactShipAlive(other) {
				continue
			}
			or := other.CurRotation * math.Pi / 180
			if math.Sin(or)*fx+(-math.Cos(or))*fy < friendlyFollowSameHeadingDot {
				continue
			}
			dx := other.CurPos.RX - self.CurPos.RX
			dy := other.CurPos.RY - self.CurPos.RY
			ahead := dx*fx + dy*fy
			if ahead <= 0 || ahead > friendlyFollowLookahead {
				continue
			}
			lateral := math.Abs(dx*rx + dy*ry)
			if lateral > (self.Width+other.Width)/2/constants.MapBlockSize+friendlyFollowLateral {
				continue
			}
			gap := math.Hypot(dx, dy) - (self.Length+other.Length)/2/constants.MapBlockSize
			if gap <= friendlyFollowMinGap {
				cap = 0
				break
			}
			if gap < friendlyFollowGap {
				ratio := (gap - friendlyFollowMinGap) / (friendlyFollowGap - friendlyFollowMinGap)
				cap = min(cap, other.CurSpeed*ratio)
			}
		}
		if math.IsInf(cap, 1) {
			self.FriendlyFollowBlockedTicks = 0
			continue
		}
		if cap <= 0 {
			self.FriendlyFollowBlockedTicks++
			if self.FriendlyFollowBlockedTicks >= friendlyFollowBlockedTicks {
				// 前方友军长时间不动：短暂忽略跟距，让后船靠近后由让行/软分离处理，
				// 而不是整条出港队列一起死等。
				self.FriendlyFollowIgnoreUntil = now + friendlyFollowIgnoreTicks
				self.FriendlyFollowBlockedTicks = 0
				continue
			}
		} else {
			self.FriendlyFollowBlockedTicks = 0
		}
		self.FriendlyFollowCap = max(0, cap)
		self.FriendlyFollowCapActive = true
	}
}

// resolveFriendlyContact 处理一次友军接触。
// 航行中的友军也持续做软分离，否则同向同速的纵队会一直叠着走；真正朝对方
// 撞过去的舰先短暂停船，暂停结束后进入放行窗口，窗口内只分离、不再重复暂停。
// 不掉速是关键：编队行军时友军擦碰很频繁，套用敌舰的 contactSpeedKeep 会把
// 整支舰队压到 20% 航速；不调用 MarkContact 也是同理，友军软分离不改变自航，
// 继续画尾流才能看出舰船仍在前进。
func (m *MissionManager) resolveFriendlyContact(
	a, b *objUnit.BattleShip, separated map[string]struct{},
) {
	now := objUnit.SimTick()
	if a.FriendlyBumpPauseUntil > now || b.FriendlyBumpPauseUntil > now {
		return
	}
	if a.FriendlyBumpPassUntil > now || b.FriendlyBumpPassUntil > now {
		return
	}
	closing, ux, uy := friendlyRelativeClosing(a, b)
	// 已经在脱离接触：不再暂停或横推，让它们自然分开。
	if closing < -friendlySeparatingKnots {
		return
	}
	// 航行中的重叠由应让行的一方暂停，避免位置硬推造成“闪到旁边”。
	if a.CurSpeedKnots() > friendlyPauseMinKnots || b.CurSpeedKnots() > friendlyPauseMinKnots {
		if yielder := friendlyYielder(a, b, closing, ux, uy); yielder != nil {
			yielder.FriendlyBumpPauseUntil = now + friendlyBumpPauseTicks
			yielder.FriendlyBumpPassUntil = now + friendlyBumpPauseTicks + friendlyBumpPassTicks
			yielder.CurSpeed = 0
			return
		}
	}
	// 双方都停住才做位置软分离，处理停泊堆叠。
	m.trySeparateShips(a, b, separated, friendlyContactSeparation)
}

// friendlyRelativeClosing 返回相对速度沿两舰中心连线的投影（节）与单位方向。
// 不能用 SAT 接触法线：同轴追尾时最小穿透轴是舰宽，法线会指向正侧方。
func friendlyRelativeClosing(a, b *objUnit.BattleShip) (closing, ux, uy float64) {
	dx := b.CurPos.RX - a.CurPos.RX
	dy := b.CurPos.RY - a.CurPos.RY
	dist := math.Hypot(dx, dy)
	if dist < 1e-9 {
		return 0, 0, 0
	}
	ux, uy = dx/dist, dy/dist
	avx, avy := shipVelocity(a)
	bvx, bvy := shipVelocity(b)
	return (avx-bvx)*ux + (avy-bvy)*uy, ux, uy
}

// friendlyYielder 返回重叠时应暂停让行的一方。
// 迎面/追尾接近时由撞上去的一方让；同向同速时由后船让；速度不同时由快的让。
func friendlyYielder(a, b *objUnit.BattleShip, closing, ux, uy float64) *objUnit.BattleShip {
	avx, avy := shipVelocity(a)
	bvx, bvy := shipVelocity(b)
	aToward := avx*ux + avy*uy
	bToward := -(bvx*ux + bvy*uy)
	if closing >= friendlyBumpMinClosingKnots {
		if aToward >= bToward {
			return a
		}
		return b
	}
	if a.CurSpeedKnots() > b.CurSpeedKnots()+0.5 {
		return a
	}
	if b.CurSpeedKnots() > a.CurSpeedKnots()+0.5 {
		return b
	}
	// 同速：按两舰平均航向判断谁在后。
	radA, radB := a.CurRotation*math.Pi/180, b.CurRotation*math.Pi/180
	hx, hy := math.Sin(radA)+math.Sin(radB), -(math.Cos(radA) + math.Cos(radB))
	if hlen := math.Hypot(hx, hy); hlen > 1e-9 {
		hx, hy = hx/hlen, hy/hlen
		if proj := (b.CurPos.RX-a.CurPos.RX)*hx + (b.CurPos.RY-a.CurPos.RY)*hy; proj > 0 {
			return a
		} else if proj < 0 {
			return b
		}
	}
	return a
}

// applyContactSpeedLoss 吃掉舰船朝对方运动的那部分航速。
// 正撞（运动方向与接触法线几乎相反）保留 contactSpeedKeep，擦碰只损失少量航速。
// 横向擦碰没有"朝对方"的速度分量，但舰体仍被分离位移推着走；接触时统一把航速
// 压到 contactSpeedKeep 以下，避免面板显示 100% 而舰体在侧滑。
func applyContactSpeedLoss(ship *objUnit.BattleShip, nx, ny float64) {
	if ship.CurSpeed <= 0 {
		return
	}
	sin, cos := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	into := sin*(-nx) + (-cos)*(-ny)
	if into > 0 {
		into = min(into, 1)
		ship.CurSpeed *= 1 - (1-contactSpeedKeep)*into
	}
	ship.CurSpeed = min(ship.CurSpeed, ship.CruiseSpeed()*contactSpeedKeep)
}

// trySeparateShips 对一对接触舰船做一次位置分离。
// 同一艘舰每拍只分离一次，余下的接触留到下一拍处理，避免多对接触叠加推挤。
func (m *MissionManager) trySeparateShips(
	a, b *objUnit.BattleShip, separated map[string]struct{}, maxShift float64,
) {
	if _, done := separated[a.Uid]; done {
		return
	}
	if _, done := separated[b.Uid]; done {
		return
	}
	if !m.separateShips(a, b, maxShift) {
		return
	}
	separated[a.Uid] = struct{}{}
	separated[b.Uid] = struct{}{}
}

// separateShips 用当前重叠深度沿接触法线把双方推开，位移按吨位反比分配。
// 只修正位置，不结算伤害；掉速在 resolveShipContact 里单独处理。
// 某一边会被推上岸时只放弃该舰的位移，另一边仍可正常分开。
func (m *MissionManager) separateShips(a, b *objUnit.BattleShip, maxShift float64) bool {
	ct := shipRectContactAt(a, a.CurPos.RX, a.CurPos.RY, b)
	if !ct.OK || ct.Depth <= 0 || math.IsNaN(ct.Depth) {
		return false
	}
	massA, massB := shipCollisionMass(a), shipCollisionMass(b)
	totalMass := massA + massB
	if totalMass <= 0 {
		return false
	}
	// 法线从 B 指向 A：A 沿法线推出，B 沿反方向推出；大舰的位移更小。
	shiftA := min(ct.Depth*massB/totalMass, maxShift)
	shiftB := min(ct.Depth*massA/totalMass, maxShift)

	mapCfg := m.state.Core.MissionMD.MapCfg
	moved := false
	if nextA, ok := a.CollisionShiftTarget(mapCfg, ct.NormalX*shiftA, ct.NormalY*shiftA); ok {
		dx, dy := nextA.RX-a.CurPos.RX, nextA.RY-a.CurPos.RY
		// 边界夹取可能把位移方向改反；只接受真正朝远离对方方向的位移。
		if dx*ct.NormalX+dy*ct.NormalY > 0 {
			a.ApplyCollisionShift(dx, dy)
			moved = true
		}
	}
	if nextB, ok := b.CollisionShiftTarget(mapCfg, -ct.NormalX*shiftB, -ct.NormalY*shiftB); ok {
		dx, dy := nextB.RX-b.CurPos.RX, nextB.RY-b.CurPos.RY
		if dx*(-ct.NormalX)+dy*(-ct.NormalY) > 0 {
			b.ApplyCollisionShift(dx, dy)
			moved = true
		}
	}
	return moved
}

// shipCollisionMass 返回分离用的质量代理：优先用 Tonnage，缺失时回退 TotalHP。
func shipCollisionMass(ship *objUnit.BattleShip) float64 {
	mass := ship.Tonnage
	if mass <= 0 || math.IsNaN(mass) || math.IsInf(mass, 0) {
		mass = ship.TotalHP
	}
	if mass <= 0 || math.IsNaN(mass) || math.IsInf(mass, 0) {
		mass = 1
	}
	return mass
}

// tryRamShip 对单个方向做舰艏、角度、接近速度与冷却判定，通过后结算撞击。
// began 表示本拍是该次接触的第一拍：持续重叠不再重复掉血。
func (m *MissionManager) tryRamShip(
	attacker, target *objUnit.BattleShip, px, py, nx, ny float64, began bool,
) {
	if !ramSettingActive(attacker) || target.CurHP <= 0 || target.Submerged() {
		return
	}
	originX, originY := ramContactOrigin(attacker)
	if !contactInBow(attacker, originX, originY, px, py) {
		return
	}
	bearing := ramBearing(attacker, originX, originY, target.CurPos.RX, target.CurPos.RY)
	if bearing > attacker.Ram.BowArc {
		return
	}
	closing := ramClosingSpeed(attacker, target, nx, ny)
	if !began || closing < attacker.Ram.MinSpeed || !attacker.RamReady(target.Uid) {
		return
	}
	res := objDamage.ResolveRam(
		attacker.Ram.Damage, closing, attacker.MaxSpeedKnots(), bearing,
		attacker.Ram.SelfDamageRatio, attacker.Tonnage, target.Tonnage,
		target.HorizontalDamageReduction,
	)
	if res.TargetDamage <= 0 {
		return
	}
	attacker.MarkRamHit(target.Uid)
	ix, iy := ramImpactPoint(attacker, px, py)
	bt := m.newRamBullet(attacker, target.Uid, object.TypeShip, ix, iy, res.BaseDamage, "ram")
	m.hurtShip(target, bt)
	bt.HitObjType = object.TypeShip
	m.recordRamHit(bt, target.TotalHP)
	m.applyRamSelfDamage(attacker, res.SelfDamage)
}

// tryRamPlane 处理特殊单位的撞机；飞机按基础伤害结算，直接使用 ResolveRam 的 BaseDamage。
func (m *MissionManager) tryRamPlane(
	attacker *objUnit.BattleShip, plane *objUnit.Plane, px, py, nx, ny float64,
) {
	if !ramSettingActive(attacker) || plane.CurHP <= 0 {
		return
	}
	if !attacker.RamContactBegan(plane.Uid) {
		return
	}
	originX, originY := ramContactOrigin(attacker)
	if !contactInBow(attacker, originX, originY, px, py) {
		return
	}
	bearing := ramBearing(attacker, originX, originY, plane.CurPos.RX, plane.CurPos.RY)
	if bearing > attacker.Ram.BowArc {
		return
	}
	closing := ramPlaneClosingSpeed(attacker, plane, nx, ny)
	if closing < attacker.Ram.MinSpeed || !attacker.RamReady(plane.Uid) {
		return
	}
	res := objDamage.ResolveRam(
		attacker.Ram.Damage, closing, attacker.MaxSpeedKnots(), bearing,
		attacker.Ram.SelfDamageRatio, attacker.Tonnage, 0, 0,
	)
	if res.TargetDamage <= 0 {
		return
	}
	attacker.MarkRamHit(plane.Uid)
	ix, iy := ramImpactPoint(attacker, px, py)
	bt := m.newRamBullet(attacker, plane.Uid, object.TypePlane, ix, iy, res.BaseDamage, "ram")
	m.hurtPlane(plane, bt)
	bt.HitObjType = object.TypePlane
	m.recordRamHit(bt, plane.TotalHP)
	m.applyRamSelfDamage(attacker, res.SelfDamage)
}

func (m *MissionManager) newRamBullet(
	attacker *objUnit.BattleShip, targetUID string, targetType object.Type,
	px, py, baseDamage float64, hitKind string,
) *objBullet.Bullet {
	pos := objPos.NewR(px, py)
	return &objBullet.Bullet{
		Name: "Ram", Type: objBullet.TypeRam,
		CurPos: pos, TargetPos: pos, Rotation: attacker.CurRotation,
		Damage: baseDamage, Plunge: 0, CriticalRate: 0, PenetrationMM: 0,
		Shooter: attacker.Uid, ShooterName: attacker.Name, ShooterType: string(attacker.Type),
		ShooterObjType: object.TypeShip, BelongPlayer: attacker.BelongPlayer,
		TargetObjType: targetType, TargetUID: targetUID,
		WeaponName: "Ram", HitKind: hitKind,
	}
}

// recordRamHit 记录伤害统计并生成撞击表现。
func (m *MissionManager) recordRamHit(bt *objBullet.Bullet, targetMaxHP float64) {
	m.state.Stats.RecordDamage(bt.BelongPlayer, bt.RealDamage)
	m.spawnRamDamageNumber(bt, targetMaxHP)
	m.spawnRamEffect(bt)
	if !m.headless && m.state.View.Camera.Contains(bt.CurPos) {
		m.weaponFirePlayer.PlayRamImpact()
	}
}

func (m *MissionManager) spawnRamDamageNumber(bt *objBullet.Bullet, targetMaxHP float64) {
	if m.headless || !m.state.UI.GameOpts.DisplayDamageNumber || bt.RealDamage <= 0 {
		return
	}
	ratio := 1.0
	if targetMaxHP > 0 {
		ratio = bt.RealDamage / targetMaxHP
	}
	fontSize, clr := 16.0, colorx.White
	switch {
	case ratio >= 0.15:
		fontSize, clr = 24, colorx.Red
	case ratio >= 0.05:
		fontSize, clr = 20, colorx.Yellow
	}
	mark := objMark.NewText(bt.CurPos, objMark.DamageFlagText(bt.RealDamage), fontSize, clr, 20)
	m.state.UI.GameMarks[mark.ID] = mark
}

func (m *MissionManager) spawnRamEffect(bt *objBullet.Bullet) {
	if m.headless || !m.state.UI.GameOpts.DisplayHitEffects ||
		len(m.state.Arena.Explosions) >= maxLiveEffects {
		return
	}
	kind, size, life, ok := hitEffect(bt)
	if !ok {
		return
	}
	m.effectSeq++
	m.state.Arena.Explosions = append(m.state.Arena.Explosions, objExplosion.NewHitEffect(
		kind, bt.CurPos, bt.Rotation, size, life, m.effectSeq, bt.BelongPlayer,
	))
}

// applyRamSelfDamage 结算撞击方的反作用伤害，并写入一条「自伤」战况。
// 自伤不是对敌伤害，不增加 DamageDealt，但必须进入 DamageTaken 与详情列表。
func (m *MissionManager) applyRamSelfDamage(attacker *objUnit.BattleShip, selfDamage float64) {
	if selfDamage <= 0 {
		return
	}
	attacker.CurHP = max(0, attacker.CurHP-selfDamage)
	attacker.Damage.DamageTaken += selfDamage
	attacker.Damage.LastHit = objUnit.HitInfo{WeaponType: "ram", Damage: selfDamage}
	tick := objUnit.SimTick()
	m.state.Stats.RecordDamageTaken(
		state.BattleCombatant{
			Player: attacker.BelongPlayer, UID: attacker.Uid,
			Name: attacker.Name, Type: string(attacker.Type),
		},
		attacker.Damage.DamageTaken, tick,
	)
	m.state.Stats.RecordBattleLog(state.BattleLogEntry{
		Tick:         tick,
		ActorPlayer:  attacker.BelongPlayer,
		ActorName:    attacker.Name,
		ActorType:    string(attacker.Type),
		TargetPlayer: attacker.BelongPlayer,
		TargetName:   attacker.Name,
		TargetType:   string(attacker.Type),
		Action:       state.BattleLogShipSelfHit,
		Hit:          attacker.Damage.LastHit,
	})
}

// ramContactOrigin 返回判定撞击时的参考舰体中心。
// 高速舰的接触点在对齐路径上可能已经落到当前舰体后方，用本拍起点做参考，
// 否则 1000 节的水滴会被判定成「舰艉撞人」而漏掉伤害。
func ramContactOrigin(ship *objUnit.BattleShip) (float64, float64) {
	if ship.CurSpeed <= ramSweepMinSpeed {
		return ship.CurPos.RX, ship.CurPos.RY
	}
	s, c := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	return ship.CurPos.RX - s*ship.CurSpeed, ship.CurPos.RY + c*ship.CurSpeed
}

// contactInBow 接触点是否落在参考中心前方 25% 舰长内。
func contactInBow(ship *objUnit.BattleShip, originX, originY, px, py float64) bool {
	s, c := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	forward := (px-originX)*s + (py-originY)*-c
	return forward > ship.Length/constants.MapBlockSize*0.25
}

// ramImpactPoint 把撞击表现锚点夹到撞击舰的舰艏。
// SAT 接触点在深穿透或高速扫掠后会落到舰体中段甚至目标中心，
// 按原坐标画闪光 / 伤害数字会看起来「没撞上」；这里保留接触点的横向偏移，
// 纵向固定在舰艏内 90% 半长处。
func ramImpactPoint(ship *objUnit.BattleShip, px, py float64) (float64, float64) {
	s, c := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	dx, dy := px-ship.CurPos.RX, py-ship.CurPos.RY
	halfLen := ship.Length / constants.MapBlockSize / 2
	halfWid := ship.Width / constants.MapBlockSize / 2
	lateral := min(max(dx*c+dy*s, -halfWid), halfWid)
	return ship.CurPos.RX + s*halfLen*0.9 + c*lateral,
		ship.CurPos.RY - c*halfLen*0.9 + s*lateral
}

// ramBearing 返回撞击舰航向与「参考中心 -> 目标」方位的夹角（度）。
func ramBearing(ship *objUnit.BattleShip, originX, originY, tx, ty float64) float64 {
	dx, dy := tx-originX, ty-originY
	dist := math.Hypot(dx, dy)
	if dist < 1e-9 {
		return 0
	}
	s, c := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	cosBearing := (dx*s + dy*-c) / dist
	cosBearing = min(max(cosBearing, -1), 1)
	return math.Acos(cosBearing) * 180 / math.Pi
}

// ramClosingSpeed 沿接触法线（从目标指向撞击舰）计算接近速度，单位节。
func ramClosingSpeed(attacker, target *objUnit.BattleShip, nx, ny float64) float64 {
	avx, avy := shipVelocity(attacker)
	tvx, tvy := shipVelocity(target)
	return (avx-tvx)*-nx + (avy-tvy)*-ny
}

// ramPlaneClosingSpeed 撞机只计入舰体自身的接近速度：飞机航速用 km/h 口径，
// 与舰船的节混算会把速度系数顶到上限，直接按舰速投影到接触法线更稳定。
func ramPlaneClosingSpeed(attacker *objUnit.BattleShip, _ *objUnit.Plane, nx, ny float64) float64 {
	avx, avy := shipVelocity(attacker)
	return avx*-nx + avy*-ny
}

func shipVelocity(ship *objUnit.BattleShip) (float64, float64) {
	s, c := math.Sin(ship.CurRotation*math.Pi/180), math.Cos(ship.CurRotation*math.Pi/180)
	speed := ship.CurSpeedKnots()
	return s * speed, -c * speed
}

func ramBucket(v float64) int {
	return int(math.Floor(v / ramContactCellSize))
}

func ramBucketKey(x, y int) uint64 {
	return uint64(uint32(int32(x)))<<32 | uint64(uint32(int32(y)))
}
