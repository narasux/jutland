package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/state"
)

// SetDebugState 绑定或解除局内调试上下文。全局设置传 nil，重置后不显示调试页签。
func (s *UI) SetDebugState(ms *state.MissionState) {
	s.debugState = ms
	s.loadDebugFlags()
}

func (s *UI) loadDebugFlags() {
	if s.debugState == nil {
		s.localDebug = state.DebugFlags{}
		return
	}
	s.localDebug = s.debugState.UI.DebugFlags
}

func (s *UI) applyDebugFlags() {
	if s.debugState != nil {
		s.debugState.UI.DebugFlags = s.localDebug
	}
}

func (s *UI) enableAllDebugFlags() {
	s.localDebug = state.DebugFlags{
		DamageColorByTeam:    true,
		ShowCursorPosObjInfo: true,
		ShowPlaneHP:          true,
		ShowHitBoxes:         true,
		ShowAirfieldRunway:   true,
		CompactPauseHint:     true,
	}
}

func (s *UI) buildDebugRows(rows *widget.Container, labelFace, buttonFace *text.Face) {
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugAll,
			s.footerButton(i18n.MsgSettingsDebugEnableAll, buttonFace, false, s.enableAllDebugFlags),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugDamageColor,
			s.switchControl(&s.localDebug.DamageColorByTeam),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugCursorInfo,
			s.switchControl(&s.localDebug.ShowCursorPosObjInfo),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugPlaneHP,
			s.switchControl(&s.localDebug.ShowPlaneHP),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugHitBoxes,
			s.switchControl(&s.localDebug.ShowHitBoxes),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugAirfieldRunway,
			s.switchControl(&s.localDebug.ShowAirfieldRunway),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugPauseHint,
			s.switchControl(&s.localDebug.CompactPauseHint),
			labelFace,
		),
	)
	rows.AddChild(
		s.settingRow(
			i18n.MsgSettingsDebugDump,
			s.debugDumpButton(buttonFace),
			labelFace,
		),
	)
}

func (s *UI) debugDumpButton(face *text.Face) *widget.Button {
	var button *widget.Button
	button = s.footerButton(i18n.MsgSettingsDebugDumpButton, face, false, func() {
		if s.debugState == nil {
			return
		}
		label := i18n.MsgSettingsDebugDumpDone
		if _, err := dumpMissionState(s.debugState); err != nil {
			log.Printf("[ERROR] Failed to dump mission state: %v", err)
			label = i18n.MsgSettingsDebugDumpFailed
		}
		if button != nil {
			button.SetText(i18n.Text(label))
		}
	})
	return button
}

func dumpMissionState(ms *state.MissionState) (string, error) {
	if ms == nil {
		return "", errors.New("mission state is nil")
	}
	data, err := json.MarshalIndent(ms, "", "  ")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(config.BaseDir, "debug")
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(
		dir,
		fmt.Sprintf("mission-state-%s.json", time.Now().Format(time.RFC3339)),
	)
	if err = os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
