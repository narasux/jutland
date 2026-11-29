package aigen

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/yosuke-furukawa/json5/encoding/json5"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/metadata"
)

// savedMissionsFile 是 AI 生成关卡的独立配置文件，避免重写手写 missions.json5 时丢失注释。
const savedMissionsFile = "missions_ai.json5"

const savedFileHeader = `// AI 生成关卡（游戏内「AI 生成」功能写入，可手动编辑）
// 与 configs/missions.json5 分开保存，避免覆盖手写关卡及其注释。
`

// SavedMissionsPath 返回 AI 关卡配置文件路径。
func SavedMissionsPath() string {
	return filepath.Join(config.ConfigBaseDir, savedMissionsFile)
}

// Save 把生成的关卡写入 configs/missions_ai.json5；同名关卡会被覆盖。
func Save(result Result) error {
	missions, issues := metadata.ParseMissions(result.JSON)
	if len(issues) > 0 {
		return issues[0]
	}
	md := missions[0]
	if md.Name != result.Mission {
		return fmt.Errorf("saved mission name mismatch: %q != %q", md.Name, result.Mission)
	}
	path := SavedMissionsPath()
	entries, err := readSavedEntries(path)
	if err != nil {
		return err
	}
	var rawEntries []json5.RawMessage
	if err = json5.Unmarshal(result.JSON, &rawEntries); err != nil {
		return fmt.Errorf("encode mission: %w", err)
	}
	var incoming json5.RawMessage
	if len(rawEntries) == 0 {
		return fmt.Errorf("generated mission json is empty")
	}
	incoming = rawEntries[0]
	replaced := false
	for idx, entry := range entries {
		var header struct {
			Name string `json:"name"`
		}
		if unmarshalErr := json5.Unmarshal(entry, &header); unmarshalErr != nil {
			return fmt.Errorf("invalid existing mission entry: %w", unmarshalErr)
		}
		if header.Name == md.Name {
			entries[idx] = incoming
			replaced = true
			break
		}
	}
	if !replaced {
		entries = append(entries, incoming)
	}
	return writeSavedEntries(path, entries)
}

// DeleteSaved 从 missions_ai.json5 中删除指定关卡；文件不存在或没有该关卡时返回 nil。
func DeleteSaved(name string) error {
	path := SavedMissionsPath()
	entries, err := readSavedEntries(path)
	if err != nil || entries == nil {
		return err
	}
	kept := make([]json5.RawMessage, 0, len(entries))
	for _, entry := range entries {
		var header struct {
			Name string `json:"name"`
		}
		if unmarshalErr := json5.Unmarshal(entry, &header); unmarshalErr != nil {
			return fmt.Errorf("invalid existing mission entry: %w", unmarshalErr)
		}
		if header.Name != name {
			kept = append(kept, entry)
		}
	}
	return writeSavedEntries(path, kept)
}

func readSavedEntries(path string) ([]json5.RawMessage, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []json5.RawMessage
	if err = json5.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse %s: %w", savedMissionsFile, err)
	}
	return entries, nil
}

func writeSavedEntries(path string, entries []json5.RawMessage) error {
	data, err := json5.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		data = []byte("[]")
	}
	content := append([]byte(savedFileHeader), data...)
	content = append(content, '\n')
	tempPath := path + ".tmp"
	if err = os.WriteFile(tempPath, content, 0o644); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
