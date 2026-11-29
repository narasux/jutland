package aigen

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestGenerateRetriesAfterInvalidResponse 验证模型返回非法 JSON 时会带错误反馈重试一次。
// 场景：DeepSeek 第一次返回纯文本，第二次返回合法关卡；玩家选择珍珠港、美国对日本、小规模。
// 预期：Generate 返回 Attempts=2 的合法关卡，任务名以 AI_ 开头，项目目录里留下 prompt 与两次响应。
// 覆盖：httptest 模拟 OpenAI 兼容服务，断言请求带 Bearer key、自定义 model、response_format=json_object、
// 第二次请求包含"未通过校验"反馈；meta.json 只记录 model 不记录端点与 key；BaseDir 指向临时目录。
func TestGenerateRetriesAfterInvalidResponse(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	secondX, secondY := findSecondSeaCell(t, cfg, seaX, seaY)
	usShip := firstShipOfNation(t, objUnit.NationUS)
	jpShip := firstShipOfNation(t, objUnit.NationJP)
	valid := map[string]any{
		"name": "ai_pearl", "category": "ai", "mapName": "pearl_harbor",
		"displayName": "珍珠港夜战", "displayNameZhHant": "珍珠港夜戰",
		"displayNameEn": "Pearl Harbor Night", "displayNameRu": "Ночной Пёрл-Харбор",
		"displayNameJa": "真珠湾夜戦",
		"description":   "夜间遭遇战。", "descriptionZhHant": "夜間遭遇戰。",
		"descriptionEn": "A night engagement.", "descriptionRu": "Ночной бой.",
		"descriptionJa": "夜間の遭遇戦。",
		"initFunds":     6000, "maxShipCount": 2,
		"initCameraPos": [][2]int{{seaX, seaY}, {secondX, secondY}},
		"initShips": []map[string]any{
			{"name": usShip.Name, "pos": [2]int{seaX, seaY}, "rotation": 90, "belongPlayer": "P1"},
			{"name": jpShip.Name, "pos": [2]int{secondX, secondY}, "rotation": 270, "belongPlayer": "P2"},
		},
	}
	validJSON, err := json.Marshal([]any{valid})
	require.NoError(t, err)
	// metadata.ParseMissions 接受数组；模型只返回对象，这里返回单个对象。
	validObject := strings.TrimSuffix(strings.TrimPrefix(string(validJSON), "["), "]")

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		var req chatRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, "custom-model", req.Model)
		require.Equal(t, "json_object", req.ResponseFormat.Type)
		content := validObject
		if requests == 1 {
			content = "抱歉，我先说明一下设计思路。"
		} else {
			// 第二次请求必须带上第一次的失败反馈。
			require.Contains(t, req.Messages[len(req.Messages)-1].Content, "未通过校验")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
			"usage":   map[string]any{"prompt_tokens": 100, "completion_tokens": 50, "total_tokens": 150},
		})
	}))
	defer server.Close()

	oldBaseDir := config.BaseDir
	config.BaseDir = t.TempDir()
	t.Cleanup(func() { config.BaseDir = oldBaseDir })

	result, err := Generate(context.Background(), Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
		API: APIConfig{Endpoint: server.URL, APIKey: "test-key", Model: "custom-model"},
	})
	require.NoError(t, err)
	require.Equal(t, 2, requests)
	require.Equal(t, 2, result.Attempts)
	require.True(t, strings.HasPrefix(result.Mission, "AI_"))
	require.Equal(t, "珍珠港夜战", result.DisplayName)
	require.Equal(t, 150, result.Usage.TotalTokens)
	require.NotEmpty(t, result.JSON)

	entries, err := os.ReadDir(config.BaseDir + "/reports/ai-missions")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	metaPath := filepath.Join(config.BaseDir, "reports", "ai-missions", entries[0].Name(), "meta.json")
	meta, err := os.ReadFile(metaPath)
	require.NoError(t, err)
	require.Contains(t, string(meta), `"model": "custom-model"`)
	// 留档不能带出敏感信息：端点与 API key 都不允许出现。
	require.NotContains(t, string(meta), server.URL)
	require.NotContains(t, string(meta), "test-key")
}

// TestGenerateToleratesDriftingFieldTypes 验证模型把数字写成字符串/单元素数组时仍能一次生成成功。
// 场景：复杂需求下模型偶尔输出 "initFunds": "6000"、"maxShipCount": [2]、"rotation": "90" 这类类型漂移；
// 旧实现会在 decode 阶段整次失败，只能靠重试碰运气。
// 预期：Generate 不重试（HTTP 请求 1 次），返回 Attempts=1 的合法关卡，任务名仍是系统生成的 AI_ 前缀。
// 覆盖：httptest 返回带类型漂移的珍珠港关卡（美日各一艘舰），BaseDir 指向临时目录，断言错误、请求次数与结果字段。
func TestGenerateToleratesDriftingFieldTypes(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	secondX, secondY := findSecondSeaCell(t, cfg, seaX, seaY)
	usShip := firstShipOfNation(t, objUnit.NationUS)
	jpShip := firstShipOfNation(t, objUnit.NationJP)
	drifted := map[string]any{
		"name": "ai_drift", "category": "ai", "mapName": "pearl_harbor",
		"displayName": "类型漂移测试", "displayNameZhHant": "類型漂移測試",
		"displayNameEn": "Drift Test", "displayNameRu": "Тест", "displayNameJa": "テスト",
		"description": "漂移字段", "descriptionZhHant": "漂移欄位", "descriptionEn": "Drift",
		"descriptionRu": "Дрейф", "descriptionJa": "ドリフト",
		"initFunds": "6000", "maxShipCount": []any{2},
		"initCameraPos": [][2]any{{seaX, seaY}, {secondX, secondY}},
		"initShips": []any{
			map[string]any{
				"name": usShip.Name, "pos": []any{fmt.Sprint(seaX), fmt.Sprint(seaY)},
				"rotation": "90", "belongPlayer": "P1",
			},
			map[string]any{
				"name": jpShip.Name, "pos": []any{secondX, secondY},
				"rotation": 270, "belongPlayer": "P2",
			},
		},
	}
	payload, err := json.Marshal(drifted)
	require.NoError(t, err)

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": string(payload)}}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	defer server.Close()

	oldBaseDir := config.BaseDir
	config.BaseDir = t.TempDir()
	t.Cleanup(func() { config.BaseDir = oldBaseDir })

	result, err := Generate(context.Background(), Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
		API: APIConfig{Endpoint: server.URL, APIKey: "test-key", Model: "custom-model"},
	})
	require.NoError(t, err)
	require.Equal(t, 1, requests)
	require.Equal(t, 1, result.Attempts)
	require.True(t, strings.HasPrefix(result.Mission, "AI_"))
}
