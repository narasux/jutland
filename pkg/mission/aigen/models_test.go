package aigen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestModelsEndpointDerivesModelsURL 验证 /models 地址能从各种端点写法推导出来。
// 场景：玩家可能填完整 chat/completions、只填 base URL（含 /v1）、或直接填 /models，还可能带查询参数与尾斜杠。
// 预期：完整端点剥掉 /chat/completions 后补 /models；base URL 直接补；已是 /models 的原样返回；空串返回空。
// 覆盖：表驱动 7 种输入，逐个断言推导结果；失败意味着拉取模型会请求到错误路径。
func TestModelsEndpointDerivesModelsURL(t *testing.T) {
	cases := []struct{ endpoint, want string }{
		{"https://api.deepseek.com/chat/completions", "https://api.deepseek.com/models"},
		{"https://api.openai.com/v1/chat/completions", "https://api.openai.com/v1/models"},
		{"https://api.deepseek.com", "https://api.deepseek.com/models"},
		{"https://proxy.example/v1", "https://proxy.example/v1/models"},
		{"https://proxy.example/v1/models/", "https://proxy.example/v1/models"},
		{" https://proxy.example/v1/chat/completions?x=1 ", "https://proxy.example/v1/models"},
		{"", ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, ModelsEndpoint(tc.endpoint), tc.endpoint)
	}
}

// TestListModelsParsesAndSortsIDs 验证模型列表请求的路径、鉴权与结果清洗。
// 场景：服务端返回重复、空 ID 与乱序的模型，和 OpenAI 兼容的 {"object":"list","data":[...]} 结构。
// 预期：GET 请求 /models 且带 Bearer key；返回按字母序去重后的 ["a","b"]；失败意味着下拉列表会出现空项或重复项。
// 覆盖：httptest 检查方法/路径/Authorization，返回 4 条数据，断言解析结果与请求数。
func TestListModelsParsesAndSortsIDs(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/models", r.URL.Path)
		require.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data": []any{
				map[string]any{"id": "b-model"},
				map[string]any{"id": "a-model"},
				map[string]any{"id": "b-model"},
				map[string]any{"id": ""},
			},
		})
	}))
	defer server.Close()

	models, err := ListModels(
		context.Background(), APIConfig{Endpoint: server.URL + "/chat/completions", APIKey: "sk-test"},
	)
	require.NoError(t, err)
	require.Equal(t, []string{"a-model", "b-model"}, models)
	require.Equal(t, 1, requests)
}

// TestListModelsRequiresKey 验证缺少 Key 时不会发请求。
// 场景：玩家没填环境变量也没填输入框就点拉取。
// 预期：直接返回 API key 错误；失败意味着会带着空 Authorization 请求服务端。
// 覆盖：只给端点不给 Key，断言错误信息包含 API key。
func TestListModelsRequiresKey(t *testing.T) {
	_, err := ListModels(context.Background(), APIConfig{Endpoint: "https://example.com"})
	require.ErrorContains(t, err, "API key")
}

// TestListModelsReportsHTTPErrorAndEmptyList 验证服务端报错与空列表都返回可读错误。
// 场景：未授权的中转返回 401，或服务端返回空 data 数组。
// 预期：401 错误带状态码；空列表返回 no models；失败意味着界面会把失败当成成功打开空下拉。
// 覆盖：httptest 分别返回 401 与空 data，断言错误文本。
func TestListModelsReportsHTTPErrorAndEmptyList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
	}))
	defer server.Close()
	_, err := ListModels(context.Background(), APIConfig{Endpoint: server.URL, APIKey: "k"})
	require.ErrorContains(t, err, "401")

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
	}))
	defer empty.Close()
	_, err = ListModels(context.Background(), APIConfig{Endpoint: empty.URL, APIKey: "k"})
	require.ErrorContains(t, err, "no models")
}
