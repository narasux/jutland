package unit

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
)

// WeaponReloadStatus 汇总一种舰载武器在指定时刻的装填与启停状态。
// Progress 表示下一座武器可发射前的进度，取值范围为 [0, 1]。
// Ammo 为剩余备弹总数，-1 表示不适用；Empty 表示该组武器已没有可装填弹药。
type WeaponReloadStatus struct {
	Equipped        int
	Ready           int
	Progress        float64
	RemainingMillis int64
	Disabled        bool
	Ammo            int
	Empty           bool
}

type reloadGate struct {
	startAt   int64
	duration  int64
	tickClock bool
	// empty 表示该发射架没有备弹可装填，不参与就绪/倒计时统计。
	empty bool
}

func (g reloadGate) readyAt() int64 {
	return g.startAt + g.duration
}

func (g reloadGate) remainingAt(now int64) int64 {
	return max(0, g.readyAt()-now)
}

func (g reloadGate) remainingMillis(now int64) int64 {
	left := g.remainingAt(now)
	if g.tickClock {
		return left * 1000 / constants.MaxTPS
	}
	return left
}

func (g reloadGate) progressAt(now int64) float64 {
	if g.duration <= 0 || now >= g.readyAt() {
		return 1
	}
	return min(1, max(0, float64(now-g.startAt)/float64(g.duration)))
}

func laterReloadGate(a, b reloadGate) reloadGate {
	if b.readyAt() > a.readyAt() {
		return b
	}
	return a
}

func gunReloadGate(g *Gun) reloadGate {
	if g.ReloadStartTick > 0 {
		return reloadGate{startAt: g.ReloadStartTick, duration: ReloadTicks(g.ReloadTime), tickClock: true}
	}
	if g.ReloadStartAt > 0 {
		return reloadGate{startAt: g.ReloadStartAt, duration: int64(g.ReloadTime * 1e3)}
	}
	return reloadGate{}
}

func torpedoReloadGate(launcher *TorpedoLauncher) reloadGate {
	if launcher.ReloadStartTick > 0 || launcher.LatestFireTick > 0 {
		reload := reloadGate{tickClock: true}
		if launcher.ReloadStartTick > 0 {
			reload = reloadGate{
				startAt:   launcher.ReloadStartTick,
				duration:  ReloadTicks(launcher.reloadSeconds()),
				tickClock: true,
			}
		}
		interval := reloadGate{
			startAt:   launcher.LatestFireTick,
			duration:  ReloadTicks(launcher.ShotInterval),
			tickClock: true,
		}
		return laterReloadGate(reload, interval)
	}
	// 时间戳为 0 表示这根鱼雷管还没发射过：没有待装填的计时，不能当成
	// “从 0 号时刻开始装填”，否则面板会凭空显示一段 ReloadTime 倒计时，
	// 而且它按拍递减（1 拍 = 1/60 秒）却按毫秒显示，看起来就是每秒只走 0.06 秒。
	reload := reloadGate{}
	if launcher.ReloadStartAt > 0 {
		reload = reloadGate{
			startAt:  launcher.ReloadStartAt,
			duration: int64(launcher.reloadSeconds() * 1e3),
		}
	}
	interval := reloadGate{}
	if launcher.LatestFireAt > 0 {
		interval = reloadGate{
			startAt:  launcher.LatestFireAt,
			duration: int64(launcher.ShotInterval * 1e3),
		}
	}
	return laterReloadGate(reload, interval)
}

// rocketFullReloadGate 返回整轮装填的计时：打空一轮后重新装填整座发射器。
// 与同一轮内的发射间隔分开，面板需要区分“还有几发待发”和“整座在装填”。
func rocketFullReloadGate(launcher *RocketLauncher) reloadGate {
	if launcher.ReloadStartTick > 0 {
		return reloadGate{
			startAt:   launcher.ReloadStartTick,
			duration:  ReloadTicks(launcher.ReloadTime),
			tickClock: true,
		}
	}
	if launcher.ReloadStartAt > 0 {
		return reloadGate{
			startAt:  launcher.ReloadStartAt,
			duration: int64(launcher.ReloadTime * 1e3),
		}
	}
	return reloadGate{}
}

// rocketIntervalGate 返回本轮齐射内相邻两发/两组之间的等待计时。
// ShotCountBeforeReload 为 0 时没有待发的下一发，不需要间隔门。
func rocketIntervalGate(launcher *RocketLauncher) reloadGate {
	if launcher.ShotCountBeforeReload <= 0 {
		return reloadGate{}
	}
	intervalSeconds := launcher.ShotInterval
	if launcher.ShotCountBeforeReload%launcher.groupSize() == 0 {
		intervalSeconds = launcher.GroupInterval
	}
	if launcher.LatestFireTick > 0 {
		return reloadGate{
			startAt:   launcher.LatestFireTick,
			duration:  ReloadTicks(intervalSeconds),
			tickClock: true,
		}
	}
	if launcher.LatestFireAt > 0 {
		return reloadGate{
			startAt:  launcher.LatestFireAt,
			duration: int64(intervalSeconds * 1e3),
		}
	}
	return reloadGate{}
}

func rocketReloadGate(launcher *RocketLauncher) reloadGate {
	return laterReloadGate(rocketFullReloadGate(launcher), rocketIntervalGate(launcher))
}

func missileReloadGate(launcher *MissileLauncher) reloadGate {
	// 备弹打完后，发射架不会再进入装填；不要把上一次装填的旧计时当成“就绪”。
	if launcher.AmmoLeft() <= 0 {
		return reloadGate{empty: true}
	}
	if launcher.ReloadStartTick > 0 {
		return reloadGate{
			startAt:   launcher.ReloadStartTick,
			duration:  ReloadTicks(launcher.ReloadTime),
			tickClock: true,
		}
	}
	return reloadGate{}
}

func aggregateReloadStatus(disabled bool, gates []reloadGate, now int64) WeaponReloadStatus {
	status := WeaponReloadStatus{
		Equipped: len(gates),
		Progress: 1,
		Disabled: disabled,
		Ammo:     -1,
	}
	if len(gates) == 0 {
		return status
	}

	nextRemaining := int64(math.MaxInt64)
	for _, gate := range gates {
		if gate.empty {
			status.Empty = true
			continue
		}
		remaining := gate.remainingMillis(now)
		if remaining == 0 {
			status.Ready++
			continue
		}
		if remaining < nextRemaining {
			nextRemaining = remaining
			status.RemainingMillis = remaining
			status.Progress = gate.progressAt(now)
		}
	}
	return status
}

// ReloadStatus 返回指定武器类型在 nowMillis 时刻的装填汇总。
// WeaponTypeAll 仅用于总开关，不对应装填进度，因此返回零装备状态。
func (w *ShipWeapon) ReloadStatus(weaponType WeaponType, nowMillis int64) WeaponReloadStatus {
	switch weaponType {
	case WeaponTypeMainGun:
		gates := make([]reloadGate, 0, len(w.MainGuns))
		for _, gun := range w.MainGuns {
			gates = append(gates, gunReloadGate(gun))
		}
		return aggregateReloadStatus(w.MainGunDisabled, gates, nowMillis)
	case WeaponTypeSecondaryGun:
		gates := make([]reloadGate, 0, len(w.SecondaryGuns))
		for _, gun := range w.SecondaryGuns {
			gates = append(gates, gunReloadGate(gun))
		}
		return aggregateReloadStatus(w.SecondaryGunDisabled, gates, nowMillis)
	case WeaponTypeAntiAircraftGun:
		gates := make([]reloadGate, 0, len(w.AntiAircraftGuns))
		for _, gun := range w.AntiAircraftGuns {
			gates = append(gates, gunReloadGate(gun))
		}
		return aggregateReloadStatus(w.AntiAircraftGunDisabled, gates, nowMillis)
	case WeaponTypeTorpedo:
		gates := make([]reloadGate, 0, len(w.Torpedoes))
		for _, launcher := range w.Torpedoes {
			gates = append(gates, torpedoReloadGate(launcher))
		}
		return aggregateReloadStatus(w.TorpedoDisabled, gates, nowMillis)
	case WeaponTypeRocket:
		gates := make([]reloadGate, 0, len(w.Rockets))
		for _, launcher := range w.Rockets {
			gates = append(gates, rocketReloadGate(launcher))
		}
		return aggregateReloadStatus(w.RocketDisabled, gates, nowMillis)
	case WeaponTypeMissile:
		gates := make([]reloadGate, 0, len(w.Missiles))
		for _, launcher := range w.Missiles {
			gates = append(gates, missileReloadGate(launcher))
		}
		status := aggregateReloadStatus(w.MissileDisabled, gates, nowMillis)
		status.Ammo = w.MissileAmmoLeft()
		return status
	default:
		return WeaponReloadStatus{Ammo: -1}
	}
}

// MountReloadStatus 是单个炮位在某一时刻的装填快照。
// Progress 表示下一发装填进度，取值 [0, 1]；Ready 为 true 时恒为 1。
type MountReloadStatus struct {
	Ready    bool
	Progress float64
}

// mountReloadStatus 把装填 gate 换算成单炮位展示状态。
func mountReloadStatus(gate reloadGate, now int64) MountReloadStatus {
	if gate.remainingAt(now) <= 0 {
		return MountReloadStatus{Ready: true, Progress: 1}
	}
	return MountReloadStatus{Progress: gate.progressAt(now)}
}

// MountStatus 返回单门火炮在 now 时刻的装填状态。
// now 与 ReloadStatus 使用同一时钟：有 ReloadStartTick 时是游戏拍，否则是毫秒时间戳。
func (g *Gun) MountStatus(now int64) MountReloadStatus {
	return mountReloadStatus(gunReloadGate(g), now)
}

// MissileMountStatus 是单座导弹发射装置的装填与弹仓快照。
// RoundsLeft 为弹仓剩余待发弹；弹仓打空后的整仓装填期间为 0。
// Ammo 为发射架剩余导弹总数（含弹仓待发弹与弹库备弹）；Empty 表示已无弹可装填。
type MissileMountStatus struct {
	Ready      bool
	Progress   float64
	RoundsLeft int
	Capacity   int
	Ammo       int
	Empty      bool
}

// MountStatus 返回单座导弹发射装置在 now 时刻的装填与余弹状态。
// 弹仓内两发之间按 ShotInterval 计时；整仓装填按 ReloadTime 计时。
func (m *MissileLauncher) MountStatus(now int64) MissileMountStatus {
	capacity := m.magazineSize()
	status := MissileMountStatus{Capacity: capacity, Ammo: m.AmmoLeft()}
	// 备弹打空后发射架不再装填，保持空仓，等待补给或本局结束。
	if status.Ammo <= 0 {
		status.Empty = true
		return status
	}
	// 整仓装填中：弹仓视为全空，进度即整仓装填进度。
	if m.ReloadStartTick > 0 {
		reload := reloadGate{
			startAt:   m.ReloadStartTick,
			duration:  ReloadTicks(m.ReloadTime),
			tickClock: true,
		}
		if reload.remainingAt(now) > 0 {
			status.Progress = reload.progressAt(now)
			return status
		}
	}
	if len(m.Loadout) > 0 {
		status.RoundsLeft = m.LoadedTotal
	} else if rounds := capacity - m.ShotCountBeforeReload; rounds > 0 {
		status.RoundsLeft = rounds
	}
	// 同一弹仓内相邻两发之间的发射间隔。
	if m.LatestFireTick > 0 && m.ShotInterval > 0 {
		interval := reloadGate{
			startAt:   m.LatestFireTick,
			duration:  ReloadTicks(m.ShotInterval),
			tickClock: true,
		}
		if interval.remainingAt(now) > 0 {
			status.Progress = interval.progressAt(now)
			return status
		}
	}
	status.Ready = status.RoundsLeft > 0
	status.Progress = 1
	return status
}

// TorpedoMountStatus 是单座鱼雷发射管的装填与待发鱼雷快照。
// Rounds 为当前这轮装填里还能发射的鱼雷数；整轮装填期间为 0。
type TorpedoMountStatus struct {
	Ready    bool
	Progress float64
	Rounds   int
	Capacity int
}

// MountStatus 返回单座鱼雷发射管在 now 时刻的装填与待发鱼雷数。
// 同一轮内的发射间隔与整轮装填分开计时：前者不影响剩余待发雷数量。
func (lc *TorpedoLauncher) MountStatus(now int64) TorpedoMountStatus {
	status := TorpedoMountStatus{Capacity: max(0, lc.BulletCount)}
	if lc.ReloadStartTick > 0 {
		reload := reloadGate{
			startAt:   lc.ReloadStartTick,
			duration:  ReloadTicks(lc.reloadSeconds()),
			tickClock: true,
		}
		if reload.remainingAt(now) > 0 {
			status.Progress = reload.progressAt(now)
			return status
		}
	}
	if rounds := status.Capacity - lc.ShotCountBeforeReload; rounds > 0 {
		status.Rounds = rounds
	}
	if lc.LatestFireTick > 0 && lc.ShotInterval > 0 {
		interval := reloadGate{
			startAt:   lc.LatestFireTick,
			duration:  ReloadTicks(lc.ShotInterval),
			tickClock: true,
		}
		if interval.remainingAt(now) > 0 {
			status.Progress = interval.progressAt(now)
			return status
		}
	}
	status.Ready = status.Rounds > 0
	status.Progress = 1
	return status
}

// RocketMountStatus 是单座火箭发射器的装填与本轮待发弹快照。
// Rounds 为当前这一轮里还能发射的火箭数；整轮装填期间为 0，齐射间隔期间保留剩余数。
type RocketMountStatus struct {
	Ready    bool
	Progress float64
	Rounds   int
	Capacity int
}

// MountStatus 返回单座火箭发射器在 now 时刻的装填与本轮余弹状态。
// 整轮装填与齐射间隔分开计时：前者把整座视为空仓，后者不影响剩余待发弹。
func (r *RocketLauncher) MountStatus(now int64) RocketMountStatus {
	status := RocketMountStatus{Capacity: max(0, r.RocketCount)}
	if reload := rocketFullReloadGate(r); reload.remainingAt(now) > 0 {
		status.Progress = reload.progressAt(now)
		return status
	}
	if rounds := status.Capacity - r.ShotCountBeforeReload; rounds > 0 {
		status.Rounds = rounds
	}
	if interval := rocketIntervalGate(r); interval.remainingAt(now) > 0 {
		status.Progress = interval.progressAt(now)
		return status
	}
	status.Ready = status.Rounds > 0
	status.Progress = 1
	return status
}
