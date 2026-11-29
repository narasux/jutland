package aigen

import (
	"fmt"
	"strings"
)

// extractJSONObject 从模型输出中截取第一个完整的 JSON 对象。
// 兼容 ```json 代码块、前后解释文字和字符串里的花括号。
func extractJSONObject(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	start := strings.IndexByte(text, '{')
	if start < 0 {
		return "", fmt.Errorf("model response contains no JSON object")
	}
	depth := 0
	inString := false
	escaped := false
	for idx := start; idx < len(text); idx++ {
		chr := text[idx]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch chr {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		switch chr {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[start : idx+1], nil
			}
		}
	}
	return "", fmt.Errorf("model response has an unterminated JSON object")
}
