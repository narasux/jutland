package unit

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// PlaneFlightPhase 表示飞机在局内的起降 / 巡航阶段。
// 阶段只描述飞机当前允许执行的行为；具体着舰几何由 landing_geometry.go 负责。
type PlaneFlightPhase string

const (
	// PlaneFlightPhaseTakingOff 起飞直线爬升阶段（跑道/甲板滑跑 + 离地爬升）。
	PlaneFlightPhaseTakingOff PlaneFlightPhase = "taking_off"
	// PlaneFlightPhaseCruising 巡航 / 交战阶段。
	PlaneFlightPhaseCruising PlaneFlightPhase = "cruising"
	// PlaneFlightPhaseLandingStaging 飞向舰尾直线待进近通道的阶段。
	PlaneFlightPhaseLandingStaging PlaneFlightPhase = "landing_staging"
	// PlaneFlightPhaseLandingApproach 沿定半径圆弧汇入舰尾中线的阶段。
	PlaneFlightPhaseLandingApproach PlaneFlightPhase = "landing_approach"
	// PlaneFlightPhaseLandingDeck 最终直线进近与甲板回收阶段。
	PlaneFlightPhaseLandingDeck PlaneFlightPhase = "landing_deck"
	// PlaneFlightPhaseLandingHelipad 直升机在独立起降位上垂直降落与降转阶段。
	PlaneFlightPhaseLandingHelipad PlaneFlightPhase = "landing_helipad"
)

const (
	// 低空 0.5 倍乘在常规飞机的 2 倍绘制比例上，视觉结果与舰船同级。
	planeLowAltitudeVisualScale = 0.5
	// landingDeckScaleDistanceRatio 是飞机缩放到最小时已完成的着舰路程比例。
	landingDeckScaleDistanceRatio = 0.8

	// takeoffInitialSpeedRatio 是静止基地上飞机的初始滑跑速度相对最大速度的比例。
	takeoffInitialSpeedRatio = 0.04
	// takeoffLiftoffSpeedRatio 是滑跑离舰时的目标速度相对最大速度的比例；
	// 剩余速度留到爬升段缓慢补满，避免起飞瞬间就逼近全速。
	takeoffLiftoffSpeedRatio = 0.45
	// takeoffAccelerationFrames 是滑跑段 S 曲线加速持续的模拟帧数。
	takeoffAccelerationFrames = 120.0
	// takeoffCatapultAccelerationFrames 是弹射行程近似匀加速达到全速的模拟帧数；
	// 弹射距离通常不足这一时长就走完，因此离舰时已获得明显高于普通滑跑的速度。
	takeoffCatapultAccelerationFrames = 30.0
	// takeoffCatapultClimbSpeedStepRate 是弹射离舰后每帧补满剩余速度的比例，
	// 比普通滑跑起飞更快达到巡航速度。
	takeoffCatapultClimbSpeedStepRate = 0.04
	// takeoffClimbSpeedStepRate 是爬升段每帧加速相对最大速度的比例，
	// 让离舰后的剩余速度在数十帧内均匀补满。
	takeoffClimbSpeedStepRate = 0.02
	// takeoffClimbLength 是从滑跑起点到转入巡航的总距离（基准长倍数），
	// 包含滑跑与离舰后的直线爬升段，视觉高度在整段距离内渐升到巡航高度。
	takeoffClimbLength = 2.0

	// phaseSpeedStepFallbackRate 是机型未配置加速度时的单帧保底变速比例。
	phaseSpeedStepFallbackRate = 0.04
	// phaseSpeedStepMaxRate 限制单帧速度变化，防止阶段切换时速度突跳。
	phaseSpeedStepMaxRate = 0.08

	// maxPhaseUnitLength 起飞滑跑与进近待场几何的基准长度上限（地图格）。
	// 既有航母舰长都在 4 格以内（最长约 3.85 格），按舰长缩放的几何不受影响；
	// 陆地机场跑道长达十余格，若直接按跑道长度缩放待场点（舰尾后 5.5 个基准
	// 长）、最终进近段（3 个基准长）等结构，会把它们放大到地图之外。
	maxPhaseUnitLength = 4.0
)

// FlightState 飞机当前飞行阶段及其进度插值状态。
type FlightState struct {
	// Phase 当前飞行阶段（起飞 / 巡航 / 降落）
	Phase PlaneFlightPhase
	// StartPos 当前阶段起点
	StartPos objPos.MapPos
	// EndPos 当前阶段终点
	EndPos objPos.MapPos
	// Elapsed 当前阶段已经经过的模拟帧数
	Elapsed float64
	// StartSpeed 当前阶段开始时的速度
	StartSpeed float64
	// Progress 当前阶段进度
	Progress float64
	// VisualScaleStart 当前阶段起始视觉倍率（相对常规飞机 2 倍绘制）
	VisualScaleStart float64
	// VisualScaleEnd 当前阶段结束视觉倍率（相对常规飞机 2 倍绘制）
	VisualScaleEnd float64
}

// carrierLengthInMapBlocks 将基地长度换算为地图坐标长度，并避免零长度参与比例计算。
// 返回值是基地的物理长度（如跑道/甲板的实际跨度），用于起飞点等物理位置绑定。
func carrierLengthInMapBlocks(base AircraftBase) float64 {
	return max(base.BaseLength()/constants.MapBlockSize, 0.1)
}

// phaseUnitInMapBlocks 返回起降阶段几何使用的基准长度（地图格）：
// 基地物理长度与封顶值取小。滑跑距离、进近/待场结构按该基准缩放；
// 跑道起点等物理位置仍按真实长度计算。
func phaseUnitInMapBlocks(base AircraftBase) float64 {
	return min(carrierLengthInMapBlocks(base), maxPhaseUnitLength)
}

// takeoffStartPos 返回起飞点滑跑起点的地图坐标。
func takeoffStartPos(base AircraftBase, point TakeoffPoint) objPos.MapPos {
	// 配置纵向为距舰艏比例，内部以舰中为原点（正方向朝舰艏）
	return carrierRelativePos2D(
		base,
		carrierLengthInMapBlocks(base)*(0.5-point.Forward),
		carrierWidthInMapBlocks(base)*point.Lateral,
	)
}

// takeoffRunPos 返回滑跑段绑定甲板的飞机位置：起飞点沿弹射方向前进 distance。
// 弹射航向在基地局部坐标系的单位向量为 (cos, sin)，位置每帧从基地当前姿态
// 重新映射，航母移动或转向时滑跑轨迹仍与甲板保持对齐。
func takeoffRunPos(base AircraftBase, point TakeoffPoint, distance float64) objPos.MapPos {
	radians := point.LaunchAngle * math.Pi / 180
	return carrierRelativePos2D(
		base,
		carrierLengthInMapBlocks(base)*(0.5-point.Forward)+math.Cos(radians)*distance,
		carrierWidthInMapBlocks(base)*point.Lateral+math.Sin(radians)*distance,
	)
}

// TakeoffState 飞机滑跑起飞阶段的状态。
type TakeoffState struct {
	// runLength 滑跑段长度（地图坐标）；滑跑结束后进入直线爬升段
	runLength float64
	// point 弹射点配置副本：滑跑段绑定甲板推进，每帧按舰体当前姿态重算滑跑线
	point TakeoffPoint
	// totalLength 起飞阶段计划总距离（滑跑 + 爬升，地图坐标）
	totalLength float64
	// distance 已飞行距离（地图坐标）
	distance float64
	// climbHeading 离舰瞬间合成的世界速度航向，爬升段机头以转向速率平滑过渡到该航向
	climbHeading float64
}

// StartTakeoff 从指定起飞点滑跑起飞，弹射航向 = 基地航向 + 偏转角。
// 滑跑起点绑定基地真实长度的跑道端头；滑跑与爬升距离按基准长度（封顶 4 格）
// 缩放，超长跑道不必以 45% 巡航速度爬完整条跑道，离地段之后沿跑道方向爬升。
func (p *Plane) StartTakeoff(base AircraftBase, point TakeoffPoint) {
	unit := phaseUnitInMapBlocks(base)
	launchRotation := normalizeAngle(base.BaseRotation() + point.LaunchAngle)
	p.Takeoff.point = point
	p.Takeoff.runLength = unit * point.RunLength
	p.Takeoff.totalLength = unit * max(point.RunLength, takeoffClimbLength)
	p.Takeoff.distance = 0
	p.Takeoff.climbHeading = launchRotation

	p.CurPos = takeoffStartPos(base, point)
	p.CurRotation = launchRotation
	p.Flight.Phase = PlaneFlightPhaseTakingOff
	p.Flight.StartPos = p.CurPos.Copy()
	p.Flight.Elapsed = 0
	p.Flight.Progress = 0
	p.Flight.VisualScaleStart = planeLowAltitudeVisualScale
	p.Flight.VisualScaleEnd = 1
	p.CurSpeed = max(base.BaseSpeed(), p.MaxSpeed*takeoffInitialSpeedRatio)
	p.Flight.StartSpeed = p.CurSpeed
}

// IsCruising 返回飞机是否处于可正常接敌 / 开火的巡航阶段。
func (p *Plane) IsCruising() bool {
	return p.Flight.Phase == "" || p.Flight.Phase == PlaneFlightPhaseCruising
}

// FinishTakeoff 切换到巡航阶段。
func (p *Plane) FinishTakeoff() {
	p.Flight.Phase = PlaneFlightPhaseCruising
	p.Flight.Progress = 1
	p.Flight.VisualScaleStart = 1
	p.Flight.VisualScaleEnd = 1
	// 记录离舰稳定飞行的起点；空射反舰导弹要等飞行姿态稳定后再放，不能出甲板就丢。
	p.airborneAtTick = max(SimTick(), 1)
}

// IsOnGround 返回飞机是否还在跑道 / 甲板上滑跑，可被投弹等地面攻击。
// 离舰后的爬升段已经在空中，不再算地面；手工构造的实例没有滑跑长度时按地面处理。
func (p *Plane) IsOnGround() bool {
	if p.Flight.Phase != PlaneFlightPhaseTakingOff {
		return false
	}
	return p.Takeoff.runLength <= 0 || p.Takeoff.distance < p.Takeoff.runLength
}

// UpdateTakeoff 分两段推进：滑跑段绑定甲板沿弹射线加速，基地移动或转向时
// 轨迹始终与甲板对齐；离舰时合成基地平移速度与相对滑跑速度作为爬升初速，
// 爬升段沿当前航向直线飞行，机头以转向速率平滑过渡到合成航向，飞完爬升
// 距离后进入巡航。载舰缺失（已被击沉等）时退化为自由直线飞行。
func (p *Plane) UpdateTakeoff(mapCfg *mapcfg.MapCfg, base AircraftBase) bool {
	if p.Flight.Phase != PlaneFlightPhaseTakingOff {
		return p.IsCruising()
	}
	if p.CurHP <= 0 {
		return false
	}

	maxSpeed := p.MaxSpeed
	startSpeed := min(p.Flight.StartSpeed, maxSpeed)
	if p.Takeoff.distance < p.Takeoff.runLength {
		// 滑跑段：弹射器近似匀加速迅速提速；普通跑道保留平缓的 S 曲线起步。
		p.Flight.Elapsed += 1
		var runSpeed float64
		if p.Takeoff.point.Catapult {
			timeProgress := clamp01(p.Flight.Elapsed / takeoffCatapultAccelerationFrames)
			runSpeed = startSpeed + (maxSpeed-startSpeed)*timeProgress
		} else {
			timeProgress := clamp01(p.Flight.Elapsed / takeoffAccelerationFrames)
			runSpeed = startSpeed +
				(maxSpeed*takeoffLiftoffSpeedRatio-startSpeed)*smoothstep(timeProgress)
		}
		p.Takeoff.distance += runSpeed
		if isBaseMissing(base) {
			p.forward(mapCfg, p.CurRotation, runSpeed)
		} else {
			nextPos := takeoffRunPos(base, p.Takeoff.point, p.Takeoff.distance)
			// 显示速度取世界系位移，与巡航阶段的速度语义保持一致
			distance := p.CurPos.Distance(nextPos)
			p.CurPos = nextPos
			p.CurSpeed = distance
			p.CurRotation = normalizeAngle(base.BaseRotation() + p.Takeoff.point.LaunchAngle)
			p.RemainRange -= distance
			if p.Takeoff.distance >= p.Takeoff.runLength {
				p.liftoff(base, runSpeed)
			}
		}
	} else {
		// 爬升段：沿当前航向直线爬升，剩余速度均匀补满
		stepRate := takeoffClimbSpeedStepRate
		if p.Takeoff.point.Catapult {
			stepRate = takeoffCatapultClimbSpeedStepRate
		}
		p.CurSpeed = moveSpeedToward(
			p.CurSpeed, maxSpeed, maxSpeed*stepRate,
		)
		p.CurRotation = rotateAngleToward(
			p.CurRotation, p.Takeoff.climbHeading, p.RotateSpeed,
		)
		p.forward(mapCfg, p.CurRotation, p.CurSpeed)
		p.Takeoff.distance += p.CurSpeed
	}
	p.Flight.Progress = clamp01(p.Takeoff.distance / max(p.Takeoff.totalLength, 0.001))
	if p.Flight.Progress >= 1 {
		p.FinishTakeoff()
		return true
	}
	return false
}

// liftoff 在滑跑结束时合成离舰世界速度：基地平移速度 + 沿弹射方向的相对滑跑
// 速度。合成在基地局部坐标系进行，基地速度沿航向方向 (CurSpeed, 0)，相对速度
// 沿弹射方向 (cos, sin)；爬升段机头从弹射航向以转向速率过渡到合成航向，
// 保证离舰瞬间速度大小与方向都不发生突跳。
func (p *Plane) liftoff(base AircraftBase, runSpeed float64) {
	launchRadians := p.Takeoff.point.LaunchAngle * math.Pi / 180
	velocity := carrierLocalOffset{
		forward: base.BaseSpeed() + math.Cos(launchRadians)*runSpeed,
		lateral: math.Sin(launchRadians) * runSpeed,
	}
	p.CurSpeed = math.Hypot(velocity.forward, velocity.lateral)
	p.Takeoff.climbHeading = normalizeAngle(
		base.BaseRotation() + math.Atan2(velocity.lateral, velocity.forward)*180/math.Pi,
	)
}

// landingScaleCompleteAt 返回直线进近段降到最低视觉倍率时的路程比例。
func (p *Plane) landingScaleCompleteAt() float64 {
	if p.Landing.scaleCompleteRatio > 0 {
		return p.Landing.scaleCompleteRatio
	}
	return landingDeckScaleDistanceRatio
}

// VisualScaleMultiplier 返回当前起降阶段相对常规飞机绘制比例的倍率。
func (p *Plane) VisualScaleMultiplier() float64 {
	if p.IsCruising() {
		return 1
	}
	if p.Flight.VisualScaleStart <= 0 && p.Flight.VisualScaleEnd <= 0 {
		return 1
	}
	progress := p.FlightPhaseProgress()
	if p.Flight.Phase == PlaneFlightPhaseTakingOff {
		// 滑跑段仍贴着甲板，固定低空倍率；离舰后的爬升段才过渡到巡航倍率。
		if p.IsOnGround() {
			progress = 0
		} else {
			runProgress := clamp01(p.Takeoff.runLength / max(p.Takeoff.totalLength, 0.001))
			progress = clamp01((progress - runProgress) / max(1-runProgress, 0.001))
		}
	}
	if p.Flight.Phase == PlaneFlightPhaseLandingDeck {
		// 着舰段按实际滑跑路程缩放：到达触舰/触水路程后降到最低视觉倍率
		progress = smoothstep(clamp01(progress / p.landingScaleCompleteAt()))
	}
	return p.Flight.VisualScaleStart + (p.Flight.VisualScaleEnd-p.Flight.VisualScaleStart)*progress
}

// FlightPhaseProgress 返回当前阶段进度，范围 [0, 1]。
// 各飞行阶段由各自推进逻辑按实际飞行距离 / 时间维护进度值。
func (p *Plane) FlightPhaseProgress() float64 {
	return clamp01(p.Flight.Progress)
}

// approachSpeed 将当前速度向目标速度推进一步，并复用统一的单帧变速限制。
func (p *Plane) approachSpeed(targetSpeed float64) float64 {
	return moveSpeedToward(p.CurSpeed, targetSpeed, p.phaseSpeedStep(targetSpeed))
}

// phaseSpeedStep 限制单帧速度变化；未配置加速度时使用与最大速度成比例的保底值。
func (p *Plane) phaseSpeedStep(targetSpeed float64) float64 {
	maxSpeed := max(p.MaxSpeed, targetSpeed)
	if maxSpeed <= 0 {
		return 0
	}
	step := p.Acceleration
	if step <= 0 {
		step = maxSpeed * phaseSpeedStepFallbackRate
	}
	return min(step, maxSpeed*phaseSpeedStepMaxRate)
}

// moveSpeedToward 在不越过目标值的前提下，将速度增加或减少 step。
func moveSpeedToward(curSpeed, targetSpeed, step float64) float64 {
	if step <= 0 {
		return targetSpeed
	}
	if curSpeed < targetSpeed {
		return min(targetSpeed, curSpeed+step)
	}
	return max(targetSpeed, curSpeed-step)
}

// forward 按游戏角度约定推进飞机，并在提供地图配置时限制到有效边界。
func (p *Plane) forward(mapCfg *mapcfg.MapCfg, rotation, speed float64) {
	nextPos := p.CurPos.Copy()
	nextPos.AddRx(math.Sin(rotation*math.Pi/180) * speed)
	nextPos.SubRy(math.Cos(rotation*math.Pi/180) * speed)
	if mapCfg != nil {
		nextPos.EnsureBorder(float64(mapCfg.Width-2), float64(mapCfg.Height-2))
	}
	p.CurPos = nextPos
	p.CurSpeed = speed
	p.RemainRange -= speed
}

// smoothstep 返回端点一阶导数为 0 的 S 曲线插值进度。
func smoothstep(progress float64) float64 {
	progress = clamp01(progress)
	return progress * progress * (3 - 2*progress)
}

// lerp 在 start 和 end 之间执行线性插值。
func lerp(start, end, progress float64) float64 {
	return start + (end-start)*progress
}

// clamp01 将插值进度限制在 [0, 1]。
func clamp01(value float64) float64 {
	return max(0, min(1, value))
}

// normalizeRadians 将弧度角归一化到 [-pi, pi)。
func normalizeRadians(angle float64) float64 {
	return math.Mod(angle+3*math.Pi, 2*math.Pi) - math.Pi
}

// angleDifferenceDegrees 返回两个角度之间的最小绝对夹角，单位为度。
func angleDifferenceDegrees(left, right float64) float64 {
	return math.Abs(math.Mod(left-right+540, 360) - 180)
}

// rotateAngleToward 沿最短方向转向目标角度，并限制本次最大转角。
func rotateAngleToward(current, target, maxDelta float64) float64 {
	if maxDelta <= 0 {
		return normalizeAngle(target)
	}
	delta := math.Mod(target-current+540, 360) - 180
	return normalizeAngle(current + max(-maxDelta, min(maxDelta, delta)))
}

// normalizeAngle 将角度归一化到 [0, 360)。
func normalizeAngle(angle float64) float64 {
	return math.Mod(angle+360, 360)
}
