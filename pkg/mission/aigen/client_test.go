package aigen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAPIConfigNormalize 验证端点/Key/模型去空白，空模型回退默认值。
// 场景：玩家从剪贴板粘贴时常带首尾空格；模型输入框可能被清空。
// 预期：端点与 Key 去掉首尾空白；空模型回退 DefaultModel；失败意味着请求会带空格或空模型发给服务商。
// 覆盖：构造带空白的 APIConfig 调用 Normalize，逐字段断言。
func TestAPIConfigNormalize(t *testing.T) {
	got := APIConfig{
		Endpoint: " https://proxy.example/v1/chat/completions ",
		APIKey:   " sk-test ",
		Model:    "  ",
	}.Normalize()
	require.Equal(t, "https://proxy.example/v1/chat/completions", got.Endpoint)
	require.Equal(t, "sk-test", got.APIKey)
	require.Equal(t, DefaultModel, got.Model)
}

// TestChatCompletionRequiresEndpointAndKey 验证端点或 Key 为空时本地直接报错，不发请求。
// 场景：玩家清空端点或 API Key 就点生成；请求不应带着空 Authorization 发到网络。
// 预期：端点缺失时报 endpoint，Key 缺失时报 API key；失败意味着会发出必然 401 的请求。
// 覆盖：表驱动只缺端点、只缺 Key 两种配置，断言错误信息包含对应字段。
func TestChatCompletionRequiresEndpointAndKey(t *testing.T) {
	_, _, err := chatCompletion(context.Background(), APIConfig{APIKey: "k"}, nil, 0.6, 100)
	require.ErrorContains(t, err, "endpoint")

	_, _, err = chatCompletion(
		context.Background(), APIConfig{Endpoint: "https://example.com"}, nil, 0.6, 100,
	)
	require.ErrorContains(t, err, "API key")
}

// TestChatCompletionFallsBackWhenJSONModeRejected 验证不支持 response_format 的兼容服务会自动降级重试。
// 场景：部分 OpenAI 兼容实现（自建网关、部分本地服务）对 response_format=json_object 返回 400，
// 但普通文本补全可用；解析层本来就会清理 markdown 与多余文字。
// 预期：第一次请求带 json_object 被拒绝后，去掉该字段重试成功；model 与 Bearer key 在两次请求中保持不变。
// 覆盖：httptest 记录两次请求体，断言第一次有 response_format、第二次没有，最终返回 ok 且请求数为 2。
func TestChatCompletionFallsBackWhenJSONModeRejected(t *testing.T) {
	requests := 0
	formats := make([]string, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		require.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		var req chatRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, "my-model", req.Model)
		if req.ResponseFormat != nil {
			formats = append(formats, req.ResponseFormat.Type)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unknown parameter: response_format"}}`))
			return
		}
		formats = append(formats, "")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": "ok"}}},
		})
	}))
	defer server.Close()

	content, usage, err := chatCompletion(
		context.Background(),
		APIConfig{Endpoint: server.URL, APIKey: "sk-test", Model: "my-model"},
		[]chatMessage{{Role: "user", Content: "hi"}}, 0.6, 100,
	)
	require.NoError(t, err)
	require.Equal(t, "ok", content)
	require.Equal(t, Usage{}, usage)
	require.Equal(t, 2, requests)
	require.Equal(t, []string{"json_object", ""}, formats)
}
