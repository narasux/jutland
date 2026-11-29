package aigen

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/metadata"
)

// 首次生成 + 一次带错误反馈的重试。
const maxAttempts = 2

// Generate 调用 DeepSeek 生成关卡并完成解析、修复与本地校验。
// 返回的 Result 尚未注册到 metadata，由游戏在主线程注册；这样生成过程不会并发修改全局注册表。
func Generate(ctx context.Context, opts Options) (Result, error) {
	prompt, err := buildUserPrompt(opts)
	if err != nil {
		return Result{}, err
	}
	artifactDir := newArtifactDir(opts)
	_ = os.WriteFile(filepath.Join(artifactDir, "prompt.md"), []byte(prompt), 0o644)

	messages := []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: prompt},
	}
	startedAt := time.Now()
	var lastErr error
	var lastFixes []string
	var usage Usage
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		content, gotUsage, chatErr := chatCompletion(ctx, opts.API, messages, 0.6, 8192)
		if chatErr != nil {
			return Result{}, chatErr
		}
		usage = gotUsage
		responsePath := filepath.Join(artifactDir, fmt.Sprintf("response-%d.txt", attempt))
		_ = os.WriteFile(responsePath, []byte(content), 0o644)

		spec, parseErr := decodeMissionSpec(content)
		if parseErr != nil {
			lastErr = parseErr
			recordValidation(artifactDir, attempt, nil, parseErr)
			messages = appendCorrection(messages, content, parseErr)
			continue
		}
		fixes, repairErr := repairSpec(&spec, opts)
		if repairErr != nil {
			lastErr = repairErr
			recordValidation(artifactDir, attempt, fixes, repairErr)
			messages = appendCorrection(messages, content, repairErr)
			continue
		}
		lastFixes = fixes
		data, jsonErr := specToJSON(spec)
		if jsonErr != nil {
			lastErr = jsonErr
			recordValidation(artifactDir, attempt, fixes, jsonErr)
			messages = appendCorrection(messages, content, jsonErr)
			continue
		}
		missions, issues := metadata.ParseMissions(data)
		if len(issues) > 0 {
			lastErr = issues[0]
			recordValidation(artifactDir, attempt, fixes, issues[0])
			messages = appendCorrection(messages, content, issues[0])
			continue
		}
		md := missions[0]
		_ = os.WriteFile(filepath.Join(artifactDir, "mission.json5"), data, 0o644)
		writeArtifactMeta(artifactDir, attempt, startedAt, opts.API.Normalize().Model, usage, fixes, nil)

		return Result{
			Mission:     md.Name,
			DisplayName: md.DisplayName,
			Metadata:    md,
			JSON:        data,
			Fixes:       fixes,
			Attempts:    attempt,
			Usage:       usage,
			GeneratedAt: startedAt,
		}, nil
	}
	writeArtifactMeta(artifactDir, maxAttempts, startedAt, opts.API.Normalize().Model, usage, lastFixes, lastErr)
	return Result{}, fmt.Errorf("模型输出未通过校验（已重试 %d 次）：%w", maxAttempts-1, lastErr)
}

func appendCorrection(messages []chatMessage, content string, cause error) []chatMessage {
	return append(
		messages,
		chatMessage{Role: "assistant", Content: content},
		chatMessage{
			Role: "user",
			Content: fmt.Sprintf(
				"上一次输出未通过校验：%v。请修正这些问题，仍然只输出一个完整的 JSON 对象；"+
					"所有数值字段必须是数字（不要写成字符串或数组），坐标必须是 [x, y] 两元素数组。", cause,
			),
		},
	)
}

// newArtifactDir 创建第次生成的留档目录：reports/ai-missions/<时间>_<地图>。
func newArtifactDir(opts Options) string {
	name := time.Now().Format("20060102-150405") + "_" + opts.MapName
	dir := filepath.Join(config.BaseDir, "reports", "ai-missions", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		// 留档失败不应阻断生成；退回到系统临时目录。
		dir = filepath.Join(os.TempDir(), "jutland-ai-missions", name)
		_ = os.MkdirAll(dir, 0o755)
	}
	return dir
}

func recordValidation(dir string, attempt int, fixes []string, err error) {
	payload := map[string]any{
		"attempt": attempt,
		"fixes":   fixes,
		"error":   err.Error(),
	}
	data, marshalErr := json.MarshalIndent(payload, "", "  ")
	if marshalErr != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("validation-%d.json", attempt)), data, 0o644)
}

// writeArtifactMeta 记录本次生成的模型、耗时与用量；端点与 API key 属于敏感信息，不写入留档。
func writeArtifactMeta(
	dir string, attempt int, startedAt time.Time, model string, usage Usage, fixes []string, err error,
) {
	payload := map[string]any{
		"model":      model,
		"attempts":   attempt,
		"startedAt":  startedAt.Format(time.RFC3339),
		"durationMs": time.Since(startedAt).Milliseconds(),
		"usage":      usage,
		"fixes":      fixes,
		"error":      errorString(err),
	}
	data, marshalErr := json.MarshalIndent(payload, "", "  ")
	if marshalErr != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "meta.json"), data, 0o644)
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
