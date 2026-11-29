package aigen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultEndpoint 与 DefaultModel 是 DeepSeek 官方的 OpenAI 兼容端点与模型，界面据此预填。
const (
	DefaultEndpoint = "https://api.deepseek.com/chat/completions"
	DefaultModel    = "deepseek-chat"
)

// APIConfig 是一次生成使用的 OpenAI 兼容端点配置。
// 只存在于内存和单次请求里：不写 game_settings.json5，不写留档，也不打日志。
type APIConfig struct {
	// Endpoint 完整的 chat/completions 地址。
	Endpoint string
	// APIKey 用于 Authorization: Bearer。
	APIKey string
	// Model 服务商的模型 ID；为空时回退 DefaultModel。
	Model string
}

// Normalize 去掉首尾空白，并为空模型补上默认值。
func (c APIConfig) Normalize() APIConfig {
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Model = strings.TrimSpace(c.Model)
	if c.Model == "" {
		c.Model = DefaultModel
	}
	return c
}

// Usage 是一次模型调用的 token 统计。
type Usage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Temperature    float64       `json:"temperature"`
	MaxTokens      int           `json:"max_tokens,omitempty"`
	Stream         bool          `json:"stream"`
	ResponseFormat *chatFormat   `json:"response_format,omitempty"`
}

type chatFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// httpStatusError 保留非 2xx 的状态码与响应体，便于判断能否降级重试。
type httpStatusError struct {
	StatusCode int
	Body       string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("ai HTTP %d: %s", e.StatusCode, e.Body)
}

// chatCompletion 调用 OpenAI 兼容的 chat/completions 接口，返回文本内容与 token 统计。
// 部分兼容实现不支持 response_format=json_object，遇到明确的参数拒绝时去掉该字段重试一次；
// 解析层本来就会清理 markdown 围栏和多余文字，所以纯文本输出仍可用。
func chatCompletion(
	ctx context.Context, api APIConfig, messages []chatMessage, temperature float64, maxTokens int,
) (string, Usage, error) {
	api = api.Normalize()
	if api.Endpoint == "" {
		return "", Usage{}, errors.New("API endpoint is not set")
	}
	if api.APIKey == "" {
		return "", Usage{}, errors.New("API key is not set")
	}
	content, usage, err := requestChatCompletion(ctx, api, messages, temperature, maxTokens, true)
	if err == nil {
		return content, usage, nil
	}
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) && rejectsJSONMode(statusErr) {
		return requestChatCompletion(ctx, api, messages, temperature, maxTokens, false)
	}
	return "", Usage{}, err
}

// rejectsJSONMode 判断失败是否来自不支持的 response_format / json_object 参数。
func rejectsJSONMode(err *httpStatusError) bool {
	if err.StatusCode != http.StatusBadRequest &&
		err.StatusCode != http.StatusUnprocessableEntity &&
		err.StatusCode != http.StatusNotImplemented {
		return false
	}
	body := strings.ToLower(err.Body)
	return strings.Contains(body, "response_format") || strings.Contains(body, "json_object")
}

func requestChatCompletion(
	ctx context.Context, api APIConfig, messages []chatMessage,
	temperature float64, maxTokens int, jsonMode bool,
) (string, Usage, error) {
	reqBody := chatRequest{
		Model:       api.Model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
		Stream:      false,
	}
	if jsonMode {
		// JSON 输出模式：模型仍可能夹带 markdown，解析阶段会兜底。
		reqBody.ResponseFormat = &chatFormat{Type: "json_object"}
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+api.APIKey)

	client := &http.Client{Timeout: 240 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", Usage{}, fmt.Errorf("ai request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", Usage{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", Usage{}, &httpStatusError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(body)),
		}
	}
	var parsed chatResponse
	if err = json.Unmarshal(body, &parsed); err != nil {
		return "", Usage{}, fmt.Errorf("parse ai response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", Usage{}, fmt.Errorf("ai: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", Usage{}, errors.New("ai returned no choices")
	}
	usage := Usage{
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
		TotalTokens:      parsed.Usage.TotalTokens,
	}
	return parsed.Choices[0].Message.Content, usage, nil
}
