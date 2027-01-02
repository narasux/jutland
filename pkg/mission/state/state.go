package state

import (
	"sort"

	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objTrail "github.com/narasux/jutland/pkg/mission/object/trail"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/utils/layout"
)

type MissionStatus string

const (
	// MissionRunning 任务进行中
	MissionRunning MissionStatus = "running"
	// MissionSuccess 任务成功
	MissionSuccess MissionStatus = "success"
	// MissionFailed 任务失败
	MissionFailed MissionStatus = "failed"
	// MissionPaused 任务暂停
	MissionPaused MissionStatus = "paused"
	// MissionInMap 任务地图
	MissionInMap MissionStatus = "inMap"
	// MissionInTerminal 任务终端
	MissionInTerminal MissionStatus = "inTerminal"
	// MissionInBuilding 任务建筑（增援点等）
	MissionInBuilding MissionStatus = "inBuilding"
)

// MissionCoreState 任务核心状态
type MissionCoreState struct {
	Mission string
	// 玩家在任务配置中选择的阵营（P1/P2，归一化后）
	PlayerSide faction.Side
	// 任务关卡状态
	MissionStatus MissionStatus
	// 是否正在确认放弃任务
	ConfirmQuitMission bool
	// 任务关卡元数据
	MissionMD metadata.MissionMetadata
	// 当前游戏拍。武器装填、起飞冷却、机场生产、治疗、增援与油井计时都读这一拍，不读墙钟。
	SimTick int64
	// 本局是否启用迷雾，开局从游戏设置拷贝，任务内设置页保存后由 SyncDisplayOptions 重新同步。关闭时不建视野图。
	FogOfWar bool
	// PlayerAIControl 玩家侧是否交由电脑 AI 托管。
	// 由 Hacker 终端秘籍翻转；MissionManager 每拍据此创建/丢弃玩家侧 AI 处理器。
	PlayerAIControl bool
}

// MissionViewState 任务视图状态
type MissionViewState struct {
	// 屏幕布局
	Layout layout.ScreenLayout
	// 相机
	Camera Camera
}

// MissionPlayerState 任务玩家状态
type MissionPlayerState struct {
	// 当前玩家
	CurPlayer faction.Player
	// 当前资金
	CurFunds int64
	// 当前敌人
	// TODO 支持多个敌对势力
	CurEnemy faction.Player
	// 当前玩家本局忽略迷雾。只由 black sheep wall 置位，不改游戏设置。
	IgnoreFog bool
	// 仅调试用：在地图上用红框暴露所有潜艇位置。
	// 只影响绘制，不改变探测/锁敌等战斗逻辑。
	RevealSubmarines bool
	// 各玩家的已探索和可见。迷雾关闭时保持 nil。
	Visions map[faction.Player]*FactionVision
}

// MissionInteractionState 任务交互状态
type MissionInteractionState struct {
	// 是否正在选择区域
	IsAreaSelecting bool
	// 是否正在编组
	IsGrouping bool

	// 被选中的增援点
	SelectedReinforcePointUid string
	// 被选中的增援战舰名称
	SelectedSummonShipName string
	// 被选中的陆地机场（Uid）：选中后在主地图展示跑道方位线（局内调试设置）
	SelectedAirfieldUid string
	// 被选中的战舰信息（Uid）
	SelectedShips []string
	// 当前在单位面板中聚焦的战舰 Uid；多选时与 SelectedShips 分离维护。
	FocusedShipUid string
	// 当前被选中的编组
	SelectedGroupID object.GroupID
}

// MissionArenaState 任务战场对象状态
type MissionArenaState struct {
	// 增援点信息
	ReinforcePoints map[string]*objBuilding.ReinforcePoint
	// 油井信息
	OilPlatforms map[string]*objBuilding.OilPlatform
	// 陆地机场信息
	Airfields map[string]*objBuilding.Airfield
	// 战舰信息（Key: Uid）
	Ships map[string]*objUnit.BattleShip
	// 战舰 Uid 生成器
	ShipUidGenerators map[faction.Player]*objUnit.ShipUidGenerator
	// 被摧毁的战舰
	DestroyedShips []*objUnit.BattleShip
	// 被摧毁的战机
	DestroyedPlanes []*objUnit.Plane
	// 战舰尾流
	Trails []*objTrail.Trail
	// 火箭弹等局部爆炸效果
	Explosions []*objExplosion.Explosion
	// 飞机
	Planes map[string]*objUnit.Plane
	// 按 UID 排好的绘制名单。只在增删时更新。
	orderedShips           []*objUnit.BattleShip
	orderedPlanes          []*objUnit.Plane
	orderedReinforcePoints []*objBuilding.ReinforcePoint
	orderedOilPlatforms    []*objBuilding.OilPlatform
	orderedAirfields       []*objBuilding.Airfield
	// 正在前进的弹药信息（炮弹 / 鱼雷）
	ForwardingBullets []*objBullet.Bullet
	// 被抛离的导弹助推段（只做表现，不参与伤害结算）
	Boosters []*objBullet.Booster
	// 现代潜艇释放的自航式声诱饵（移动假目标，不参与伤害结算）
	Decoys []*objBullet.SubmarineDecoy
}

// MissionUIState 任务界面状态
type MissionUIState struct {
	// 游戏标识
	GameMarks map[objMark.ID]*objMark.Mark
	// 右侧任务侧栏是否展开
	SidebarExpanded bool
	// OpenSettingsRequested 表示玩家在右侧战术面板点击了设置入口。
	// 由游戏层读取后清除，并在关闭设置页时回到当前任务。
	OpenSettingsRequested bool
	// 教学步骤卡是否收起成底部窄条（点把手切换，避免遮挡增援 / 全图等界面）
	TutorialCardCollapsed bool
	// 任一任务 UI 本帧是否占用鼠标输入
	UIConsumesCursor bool
	// 是否临时显示选中舰船的声呐/水听器覆盖范围（按住 V 时由输入层置位）。
	// 只影响绘制，不改变探测判定。
	ShowSonarRanges bool
	// 显示集结线的增援点 Uid（游戏主地图中点击增援点时设置）
	ShowRallyLinePointUid string
	// 集结点设置失败计数器（用于短暂闪烁提示）
	RallySetFailedTick int
	// 暂停时是否显示实时战报（Tab 切换）
	PauseStats bool
	// 战报当前页（总览 / 舰艇明细 / 飞机明细 / 战况记录）
	BattleReportPage BattleReportPage
	// 战况记录页当前滚动偏移（0 为最新）
	BattleReportEventScroll int
	// 战况记录页筛选（全部 / 击杀）
	BattleReportEventFilter BattleReportEventFilter
	// 舰艇 / 飞机明细页左右两侧列表的滚动偏移（按行）
	BattleReportDetailScroll [2]int
	// 趋势页展示模式（当前兵力 / 累计建造与损失）
	BattleReportTrendMode BattleReportTrendMode
	// 当前正在拖动的战报滚动条，以及按下时相对滑块顶部的偏移
	BattleReportScrollDrag       int
	BattleReportScrollDragOffset float64
	// 游戏选项
	GameOpts GameOptions
	// DebugFlags 调试标识
	DebugFlags DebugFlags
}

// MissionState 任务状态（包含地图，资源，进度，对象等）
type MissionState struct {
	Core        MissionCoreState
	View        MissionViewState
	Player      MissionPlayerState
	Interaction MissionInteractionState
	Arena       MissionArenaState
	UI          MissionUIState
	// Stats 本局战果累计，在事件发生点写入，结算页只读
	Stats BattleStats
}

// fogOfWarFromSettings 开局拷贝设置。配置还没加载时视为关闭，避免任务里碰到空指针。
func fogOfWarFromSettings() bool {
	return config.G != nil && config.G.EnableFogOfWar
}

// minimapFromSettings 开局是否展开战术面板展示小地图。小地图默认打开，
// 配置还没加载时同样按打开处理。
func minimapFromSettings() bool {
	return config.G == nil || config.G.EnableMinimap
}

// displayStateFromSettings 是否常显战舰状态。显示类开关默认打开，
// 配置还没加载时同样按打开处理。
func displayStateFromSettings() bool {
	return config.G == nil || config.G.ForceDisplayState
}

// damageNumberFromSettings 是否显示命中伤害数值。默认打开。
func damageNumberFromSettings() bool {
	return config.G == nil || config.G.DisplayDamageNumber
}

// hitEffectsFromSettings 是否显示命中特效。默认打开。
func hitEffectsFromSettings() bool {
	return config.G == nil || config.G.DisplayHitEffects
}

// SyncDisplayOptions 把游戏设置里的显示类开关重新同步到运行中的任务。
// 开局只在 GameOpts 里拷贝一次；从任务内设置页（侧栏齿轮）返回后必须重新读取，
// 否则关掉常显战舰状态后血条与武器图标仍会按旧快照继续绘制。
func (s *MissionState) SyncDisplayOptions() {
	s.UI.GameOpts.ForceDisplayState = displayStateFromSettings()
	s.UI.GameOpts.DisplayDamageNumber = damageNumberFromSettings()
	s.UI.GameOpts.DisplayHitEffects = hitEffectsFromSettings()
	s.syncFogOfWar()
}

// syncFogOfWar 把设置里的迷雾总开关同步到运行中的任务。
// 关闭时释放视野图；重新开启时按当前地图尺寸重建，探索进度从头开始。
func (s *MissionState) syncFogOfWar() {
	want := fogOfWarFromSettings()
	if s.Core.FogOfWar == want {
		return
	}
	if !want {
		s.Core.FogOfWar = false
		s.Player.Visions = nil
		return
	}
	// 没有地图数据时保持关闭，避免开启后没有任何视野图导致全图单位都不可见。
	mapCfg := s.Core.MissionMD.MapCfg
	if mapCfg == nil {
		return
	}
	s.Core.FogOfWar = true
	s.allocateVisions(mapCfg.Width, mapCfg.Height)
}

// UsesFog 该玩家这一拍要不要跑迷雾。
// 热路径先调用它：返回 false 时保持全图可见，不分配视野图，也不扫描单位。
func (s *MissionState) UsesFog(player faction.Player) bool {
	if !s.Core.FogOfWar {
		return false
	}
	// 秘籍只揭开当前玩家，电脑仍按迷雾决策。
	if player == s.Player.CurPlayer && s.Player.IgnoreFog {
		return false
	}
	return true
}

// allocateVisions 只在本局开启迷雾时为双方建图。关闭时保持 nil，热路径不再扫描。
// 只有当前玩家的视野要生成迷雾蒙层（RendersShade），电脑侧只算逻辑格。
func (s *MissionState) allocateVisions(width, height int) {
	if !s.Core.FogOfWar || width <= 0 || height <= 0 {
		return
	}
	s.Player.Visions = map[faction.Player]*FactionVision{
		faction.HumanAlpha:    NewFactionVision(width, height),
		faction.ComputerAlpha: NewFactionVision(width, height),
	}
	// 只有当前玩家的蒙层会被绘制；电脑侧跳过蒙层合成的每拍开销。
	for player, vision := range s.Player.Visions {
		vision.RendersShade = player == s.Player.CurPlayer
	}
}

// CameraPosBorder 获取相机视野边界
func (s *MissionState) CameraPosBorder() (w float64, h float64) {
	w = float64(s.Core.MissionMD.MapCfg.Width - s.View.Camera.Width - 1)
	h = float64(s.Core.MissionMD.MapCfg.Height - s.View.Camera.Height - 1)
	return w, h
}

// FindAircraftBase 按 舰船 → 陆地机场 的顺序解析飞机所属基地（BelongShip）。
// 返回的基地可作为起降几何计算的统一入参；基地不存在（航母被击沉）时返回 false。
func (s *MissionState) FindAircraftBase(uid string) (objUnit.AircraftBase, bool) {
	if ship, ok := s.Arena.Ships[uid]; ok {
		return ship, true
	}
	if airfield, ok := s.Arena.Airfields[uid]; ok {
		return airfield, true
	}
	return nil, false
}

// Fleet 按阵营统计舰队编成，不做可见性过滤。
func (s *MissionState) Fleet(player faction.Player) Fleet {
	ships := lo.Filter(lo.Values(s.Arena.Ships), func(ship *objUnit.BattleShip, _ int) bool {
		return ship.BelongPlayer == player
	})
	return fleetFrom(player, ships)
}

// ContactFleet 返回当前玩家能确认的某方舰队编成。
// 迷雾关闭时与 Fleet 等价；开启时只统计 CanSeeShip 通过的舰船，
// 因此视野外的水面舰与未被探测的下潜潜艇都不会出现在编成里。
func (s *MissionState) ContactFleet(owner faction.Player) Fleet {
	ships := lo.Filter(lo.Values(s.Arena.Ships), func(ship *objUnit.BattleShip, _ int) bool {
		return ship.BelongPlayer == owner && s.CanSeeShip(s.Player.CurPlayer, ship)
	})
	return fleetFrom(owner, ships)
}

// fleetFrom 把舰船列表按舰级聚合为舰队编成，并按吨位从大到小排序。
func fleetFrom(player faction.Player, ships []*objUnit.BattleShip) Fleet {
	classMap := map[string]ShipClass{}
	for _, ship := range ships {
		if cls, ok := classMap[ship.Name]; ok {
			cls.Total++
			classMap[ship.Name] = cls
		} else {
			classMap[ship.Name] = ShipClass{Total: 1, Kind: ship}
		}
	}

	classes := lo.Values(classMap)
	// 按照吨位从大到小排列
	sort.Slice(classes, func(i, j int) bool {
		return classes[i].Kind.Tonnage > classes[j].Kind.Tonnage
	})
	return Fleet{Player: player, Total: len(ships), Classes: classes}
}

// NewMissionState 创建任务状态，并把配置层 P1/P2 映射为运行时 HA/CA。
func NewMissionState(mission string, playerSide faction.Side) *MissionState {
	return newMissionState(mission, metadata.Get(mission), playerSide)
}

// NewMissionStateWithMetadata 用给定元数据创建任务状态。
// 供运行时生成、尚未或无需写入全局注册表的关卡（如 AI 生成关卡的冒烟验证）使用。
func NewMissionStateWithMetadata(missionMD metadata.MissionMetadata, playerSide faction.Side) *MissionState {
	return newMissionState(missionMD.Name, missionMD, playerSide)
}

func newMissionState(mission string, missionMD metadata.MissionMetadata, playerSide faction.Side) *MissionState {
	playerSide = missionMD.NormalizePlayerSide(playerSide)
	misLayout := layout.NewScreenLayout()
	// 初始化战舰 Uid 生成器
	shipUidGenerators := map[faction.Player]*objUnit.ShipUidGenerator{
		faction.HumanAlpha:    objUnit.NewShipUidGenerator(faction.HumanAlpha),
		faction.ComputerAlpha: objUnit.NewShipUidGenerator(faction.ComputerAlpha),
	}
	// 初始化战舰
	ships := map[string]*objUnit.BattleShip{}
	for _, md := range missionMD.InitShips {
		runtimePlayer := md.BelongSide.RuntimePlayer(playerSide)
		ship := objUnit.NewShip(
			shipUidGenerators[runtimePlayer],
			md.ShipName,
			md.Pos,
			md.Rotation,
			runtimePlayer,
		)
		if len(md.AircraftGroups) > 0 {
			// 任务级航空编制覆盖只作用于本局实例；舰船模板仍保持原始机队。
			ship.Aircraft.Groups = make([]objUnit.PlaneGroup, 0, len(md.AircraftGroups))
			for _, group := range md.AircraftGroups {
				ship.Aircraft.Groups = append(ship.Aircraft.Groups, objUnit.PlaneGroup{
					Name:       group.Name,
					MaxCount:   group.MaxCount,
					CurCount:   group.MaxCount,
					TargetType: objUnit.GetPlaneTargetObjType(group.Name),
				})
			}
			ship.Aircraft.HasPlane = len(ship.Aircraft.Groups) > 0
		}
		if missionMD.DisableAllWeapons {
			ship.DisableWeapon(objUnit.WeaponTypeAll)
		}
		if missionMD.DisableAllAircraft {
			ship.Aircraft.Disable = true
		}
		ships[ship.Uid] = ship
	}
	// 初始化增援点
	selectedReinforcePointUid := ""
	reinforcePoints := map[string]*objBuilding.ReinforcePoint{}
	for _, md := range missionMD.InitReinforcePoints {
		runtimePlayer := md.BelongSide.RuntimePlayer(playerSide)
		rp := objBuilding.NewReinforcePoint(
			md.Pos,
			md.Rotation,
			md.RallyPos,
			runtimePlayer,
			md.MaxOncomingShip,
			md.ProvidedShipNames,
		)
		reinforcePoints[rp.Uid] = rp
		if md.BelongSide == playerSide {
			selectedReinforcePointUid = rp.Uid
		}
	}
	// 初始化油井
	oilPlatforms := map[string]*objBuilding.OilPlatform{}
	for _, md := range missionMD.InitOilPlatforms {
		op := objBuilding.NewOilPlatform(md.Pos, md.Radius, md.Yield)
		oilPlatforms[op.Uid] = op
	}
	// 初始化陆地机场与初始机库库存（全局功能开关关闭时不生成）
	airfields := map[string]*objBuilding.Airfield{}
	if config.G == nil || config.G.EnableLandAirfield {
		for _, md := range missionMD.InitAirfields {
			runtimePlayer := md.BelongSide.RuntimePlayer(playerSide)
			groups := make([]objUnit.PlaneGroup, 0, len(md.PlaneGroups))
			for _, g := range md.PlaneGroups {
				groups = append(groups, objUnit.PlaneGroup{
					Name:     g.Name,
					MaxCount: g.MaxCount,
					CurCount: 0,
				})
			}
			af := objBuilding.NewAirfield(
				md.Pos,
				md.Rotation,
				md.RunwayLength,
				md.RunwayWidth,
				runtimePlayer,
				md.TakeOffTime,
				groups,
			)
			airfields[af.Uid] = af
			// 按配置重建跑道起飞点数（1 = 单机串行，用于重轰炸机间隔起飞）
			if md.TakeoffPoints > 0 {
				af.SetTakeoffPoints(md.TakeoffPoints)
			}
			// 初始库存（initCount，缺省为 maxCount）：飞机待命于机库，
			// 起飞时直接在跑道起点刷新
			for _, g := range md.PlaneGroups {
				for i := int64(0); i < g.InitCount; i++ {
					af.StockPlane(g.Name)
				}
			}
			if missionMD.DisableAllAircraft {
				af.Disabled = true
				af.Aircraft.Disable = true
			}
		}
	}

	ms := &MissionState{
		Core: MissionCoreState{
			Mission:            mission,
			PlayerSide:         playerSide,
			MissionStatus:      MissionRunning,
			ConfirmQuitMission: false,
			MissionMD:          missionMD,
			FogOfWar:           fogOfWarFromSettings(),
		},
		View: MissionViewState{
			Layout: misLayout,
			Camera: Camera{
				Pos: missionMD.CameraPosForPlayerSide(playerSide),
				// 地图资源，多展示一行 & 列，避免出现黑边
				Width:  misLayout.Width/constants.MapBlockSize + 1,
				Height: misLayout.Height/constants.MapBlockSize + 1,
				// 默认移动速度
				BaseMoveSpeed: 0.25,
			},
		},
		Player: MissionPlayerState{
			CurPlayer: faction.HumanAlpha,
			CurFunds:  missionMD.InitFunds,
			CurEnemy:  faction.ComputerAlpha,
		},
		Interaction: MissionInteractionState{
			IsAreaSelecting:           false,
			IsGrouping:                false,
			SelectedReinforcePointUid: selectedReinforcePointUid,
			SelectedSummonShipName:    "",
			SelectedAirfieldUid:       "",
			SelectedShips:             []string{},
			FocusedShipUid:            "",
			SelectedGroupID:           object.GroupIDNone,
		},
		Arena: MissionArenaState{
			ReinforcePoints:   reinforcePoints,
			OilPlatforms:      oilPlatforms,
			Airfields:         airfields,
			ShipUidGenerators: shipUidGenerators,
			Ships:             ships,
			DestroyedShips:    []*objUnit.BattleShip{},
			DestroyedPlanes:   []*objUnit.Plane{},
			Trails:            []*objTrail.Trail{},
			Explosions:        []*objExplosion.Explosion{},
			ForwardingBullets: []*objBullet.Bullet{},
			Boosters:          []*objBullet.Booster{},
			Decoys:            []*objBullet.SubmarineDecoy{},
			Planes:            map[string]*objUnit.Plane{},
		},
		UI: MissionUIState{
			GameMarks:             map[objMark.ID]*objMark.Mark{},
			SidebarExpanded:       minimapFromSettings(), // 小地图默认打开：开局直接展开右上战术面板
			UIConsumesCursor:      false,
			ShowRallyLinePointUid: "",
			RallySetFailedTick:    0,
			GameOpts: GameOptions{
				// 显示类开关初值来自游戏设置；任务内设置页返回时由 SyncDisplayOptions 重新同步
				ForceDisplayState:   displayStateFromSettings(),
				DisplayDamageNumber: damageNumberFromSettings(),
				DisplayHitEffects:   hitEffectsFromSettings(),
				// TODO 后续允许设置开启友军伤害，游戏性 up！但是如何解决敌人打死自己人？
				FriendlyFire: false,
				// 默认缩放 1 倍
				Zoom: DefaultZoom(),
			},
		},
	}
	ms.recordInitialBattleStats()
	ms.RefreshCameraSize()
	if missionMD.MapCfg != nil {
		ms.allocateVisions(missionMD.MapCfg.Width, missionMD.MapCfg.Height)
	}
	return ms
}
