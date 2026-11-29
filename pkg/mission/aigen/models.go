package aigen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ModelsEndpoint 由 chat/completions 端点推导同源的 /models 地址。
// 例：https://api.deepseek.com/chat/completions -> https://api.deepseek.com/models；
//
//	https://api.openai.com/v1/chat/completions -> https://api.openai.com/v1/models。
//
// 玩家也可能直接填 base URL（含 /v1）或以 /models 结尾的地址，这里一并兼容。
func ModelsEndpoint(endpoint string) string {
	base := strings.TrimSpace(endpoint)
	if base == "" {
		return ""
	}
	if idx := strings.IndexByte(base, '?'); idx >= 0 {
		base = base[:idx]
	}
	base = strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(base, "/models"):
		return base
	case strings.HasSuffix(base, "/chat/completions"):
		return strings.TrimSuffix(base, "/chat/completions") + "/models"
	case strings.HasSuffix(base, "/completions"):
		return strings.TrimSuffix(base, "/completions") + "/models"
	default:
		return base + "/models"
	}
}

type modelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// ListModels 拉取 OpenAI 兼容服务的模型列表：GET <base>/models，Bearer 鉴权。
// 返回值去重、去掉空 ID 并按字母序排列；只用于界面选择，不会写盘。
func ListModels(ctx context.Context, api APIConfig) ([]string, error) {
	api = api.Normalize()
	if api.Endpoint == "" {
		return nil, errors.New("API endpoint is not set")
	}
	if api.APIKey == "" {
		return nil, errors.New("API key is not set")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ModelsEndpoint(api.Endpoint), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+api.APIKey)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai models request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpStatusError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(body)),
		}
	}
	var parsed modelsResponse
	if err = json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse ai models response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("ai: %s", parsed.Error.Message)
	}
	seen := make(map[string]struct{}, len(parsed.Data))
	models := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	if len(models) == 0 {
		return nil, errors.New("ai returned no models")
	}
	sort.Strings(models)
	return models, nil
}
