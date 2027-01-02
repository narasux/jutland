package unit

import "math"

// RotorSpec 描述一个旋翼在俯视图上的位置、大小与桨叶数。
// xPercent/yPercent 以机体图片像素归一化（0～1）；radiusPercent 为旋翼半径
// 相对图片高度的比例，便于同一机型的高清图和游戏内缩放图共用一套数据。
type RotorSpec struct {
	XPercent      float64 `json:"xPercent"`
	YPercent      float64 `json:"yPercent"`
	RadiusPercent float64 `json:"radiusPercent"`
	Blades        int     `json:"blades"`
}

// HelicopterSpec 是反潜直升机的旋翼拆件配置。
type HelicopterSpec struct {
	MainRotor RotorSpec  `json:"mainRotor"`
	TailRotor *RotorSpec `json:"tailRotor"`
	// DippingSonarReferenceRange 主动吊放声呐对 60 dB / 6 节基准潜艇的探测半径（格）。
	// 0 或负数时回退到 HelicopterDippingSonarReferenceRange。
	DippingSonarReferenceRange float64 `json:"dippingSonarReferenceRange"`
}

// rotorVisualState 只服务绘制。rpm 为 0～1，phase 为 0～1 圈。
type rotorVisualState struct {
	rpm       float64
	targetRPM float64
	phase     float64
}

// IsHelicopter 判断是否为旋翼机平台。任务角色仍由机型、挂载与专用反潜逻辑决定。
func (p *Plane) IsHelicopter() bool {
	return p != nil && p.Type == PlaneTypeHelicopter
}

// DippingSonarReferenceRange 返回本机主动吊放声呐对 60 dB / 6 节基准潜艇的探测半径。
// 非直升机返回 0；未配置的旧机型回退到默认基准半径，避免改变既有直升机行为。
func (p *Plane) DippingSonarReferenceRange() float64 {
	if p == nil || !p.IsHelicopter() {
		return 0
	}
	if p.Helicopter.DippingSonarReferenceRange > 0 {
		return p.Helicopter.DippingSonarReferenceRange
	}
	return HelicopterDippingSonarReferenceRange
}

// SetRotorTargetRPM 设置旋翼目标转速，范围 0～1。
func (p *Plane) SetRotorTargetRPM(rpm float64) {
	if p == nil {
		return
	}
	p.rotor.targetRPM = max(0, min(1, rpm))
}

// RotorRPM 返回当前旋翼转速，范围 0～1。
func (p *Plane) RotorRPM() float64 {
	if p == nil {
		return 0
	}
	return p.rotor.rpm
}

// RotorPhase 返回旋翼当前视觉相位（0～1 圈）。
func (p *Plane) RotorPhase() float64 {
	if p == nil {
		return 0
	}
	return p.rotor.phase
}

// UpdateRotorVisual 推进仅用于绘制的旋翼转速与相位。
// 它在每个模拟拍前调用，因此暂停时冻结、速度档改变相位推进速度但不会影响玩法。
func (p *Plane) UpdateRotorVisual() {
	if !p.IsHelicopter() {
		return
	}
	const rpmStep = 0.025
	if p.rotor.rpm < p.rotor.targetRPM {
		p.rotor.rpm = min(p.rotor.targetRPM, p.rotor.rpm+rpmStep)
	} else if p.rotor.rpm > p.rotor.targetRPM {
		p.rotor.rpm = max(p.rotor.targetRPM, p.rotor.rpm-rpmStep)
	}
	if p.rotor.rpm <= 0 {
		return
	}
	// 低速起转时桨叶能数清；满转后用多份错相位残影表现扫掠，不追求真实 RPM。
	// 这个相位只让观感可读：满转约 1.8 圈/秒，远低于真实主旋翼，避免 60 帧下
	// 每帧跨过大半个桨叶间隔而出现倒转/频闪。
	p.rotor.phase = math.Mod(p.rotor.phase+0.004+0.026*p.rotor.rpm, 1)
}

// StartHelicopterTakeoff 从起降位开始垂直起飞：机体先放大、旋翼由巡逻逻辑起转。
func (p *Plane) StartHelicopterTakeoff() {
	p.CurSpeed = 0
	p.Flight = FlightState{
		Phase:            PlaneFlightPhaseTakingOff,
		StartPos:         p.CurPos,
		EndPos:           p.CurPos,
		Progress:         0,
		VisualScaleStart: 0.62,
		VisualScaleEnd:   1,
	}
}

// StartHelicopterLanding 切到直升机起降位垂直降落阶段。
func (p *Plane) StartHelicopterLanding(base AircraftBase) {
	p.Flight.Phase = PlaneFlightPhaseLandingHelipad
	p.Flight.Progress = 0
	p.Flight.Elapsed = 0
	p.Flight.StartSpeed = 0
	p.Flight.VisualScaleStart = 1
	p.Flight.VisualScaleEnd = 0.62
	p.Flight.EndPos = p.CurPos
	p.CurSpeed = 0
	p.CurRotation = base.BaseRotation()
}
