// Package aigen 负责用大模型生成 Jutland 任务关卡：组装素材目录与提示词、
// 调用 OpenAI 兼容端点、解析并修复模型输出、落盘到独立配置文件，以及生成前的冒烟验证。
// 实现流程与系统提示词见 docs/ai-generation/README.md。
package aigen

import (
	"time"

	"github.com/narasux/jutland/pkg/mission/metadata"
)

// Scale 生成关卡的舰队规模。
type Scale string

const (
	ScaleSmall  Scale = "small"
	ScaleMedium Scale = "medium"
	ScaleLarge  Scale = "large"
)

// ScaleOptions 返回规模的中文展示名与每方舰船数量范围。
func ScaleOptions() []Scale {
	return []Scale{ScaleSmall, ScaleMedium, ScaleLarge}
}

// ShipRange 返回该规模下每方初始舰船的建议数量区间。
func (s Scale) ShipRange() (int, int) {
	switch s {
	case ScaleSmall:
		return 4, 8
	case ScaleLarge:
		return 20, 32
	default:
		return 10, 18
	}
}

// Valid 判断规模是否是已支持的取值（缺省按中等处理）。
func (s Scale) Valid() bool {
	switch s {
	case ScaleSmall, ScaleMedium, ScaleLarge:
		return true
	default:
		return false
	}
}

// Options 描述一次生成请求。
type Options struct {
	// MapName 玩家选定的地图。
	MapName string
	// AllyNation 玩家阵营（P1）使用的国家。
	AllyNation string
	// EnemyNation 敌方阵营（P2）使用的国家。
	EnemyNation string
	// Scale 舰队规模。
	Scale Scale
	// Prompt 玩家补充说明（可为空）。
	Prompt string
	// API 本次生成使用的 OpenAI 兼容端点；来自界面输入，只在内存里传递。
	API APIConfig
}

// Result 是生成并通过校验后的关卡。
type Result struct {
	// Mission 内部任务名（ASCII，已注册到 metadata）。
	Mission string
	// DisplayName 当前语言的展示名。
	DisplayName string
	// Metadata 已注册的任务元数据，可直接用于开局的冒烟验证。
	Metadata metadata.MissionMetadata
	// JSON 规范化后的任务 JSON（数组形式，可直接写入 missions_ai.json5）。
	JSON []byte
	// Fixes 自动修复记录，用于界面提示。
	Fixes []string
	// Attempts 实际请求模型的次数。
	Attempts int
	// Usage token 统计。
	Usage Usage
	// GeneratedAt 生成时间。
	GeneratedAt time.Time
}
