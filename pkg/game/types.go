package game

type GameMode int

const (
	// 游戏开始
	GameModeStart = iota
	// 菜单选择
	GameModeMenuSelect = iota
	// 任务选择
	GameModeMissionSelect
	// 任务加载
	GameModeMissionLoading
	// 任务进行中
	GameModeMissionRunning
	// 任务结束 - 成功
	GameModeMissionSuccess
	// 任务结束 - 失败
	GameModeMissionFailed
	// 任务结束 - 战役总结
	GameModeMissionReport
	// 游戏图鉴
	GameModeCollection
	// 游戏设置
	GameModeGameSetting
	// AI 生成关卡
	GameModeAIGenerate
	// 游戏结束
	GameModeEnd
)

const (
	// 音频采样率
	SampleRate = 48000
)
