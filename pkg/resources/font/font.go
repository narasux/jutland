package font

import (
	"log"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/loader"
)

var (
	// Hang 行书字体
	Hang *text.GoTextFaceSource

	// Kai 楷体字体
	Kai *text.GoTextFaceSource

	// OpenSans OpenSans 字体
	OpenSans *text.GoTextFaceSource

	// OpenSansItalic OpenSans 斜体
	OpenSansItalic *text.GoTextFaceSource

	// JetbrainsMono Mono 字体
	JetbrainsMono *text.GoTextFaceSource

	// JetbrainsMonoItalic Mono 斜体
	JetbrainsMonoItalic *text.GoTextFaceSource

	// GolosText 俄语界面字体
	GolosText *text.GoTextFaceSource

	// ZenKakuGothicNew 日语界面字体
	ZenKakuGothicNew *text.GoTextFaceSource

	// OpenHuninn 繁体中文界面字体（jf open 粉圓）
	OpenHuninn *text.GoTextFaceSource
)

var fontStrMap map[*text.GoTextFaceSource]string

// FontToStr 字体转名称字符串
func FontToStr(f *text.GoTextFaceSource) string {
	return fontStrMap[f]
}

// LocalizedUI 返回当前语言应使用的正文界面字体。
func LocalizedUI(chinese *text.GoTextFaceSource) *text.GoTextFaceSource {
	return ForLanguage(i18n.CurrentLanguage(), chinese)
}

// ForLanguage 返回指定语言应使用的界面字体。
func ForLanguage(lang i18n.Language, chinese *text.GoTextFaceSource) *text.GoTextFaceSource {
	switch lang {
	case i18n.LanguageEnglish:
		return JetbrainsMono
	case i18n.LanguageRussian:
		return GolosText
	case i18n.LanguageJapanese:
		return ZenKakuGothicNew
	case i18n.LanguageZhHant:
		return OpenHuninn
	default:
		return chinese
	}
}

// LocalizedTitle 返回当前语言应使用的标题字体。
func LocalizedTitle(chinese *text.GoTextFaceSource) *text.GoTextFaceSource {
	switch i18n.CurrentLanguage() {
	case i18n.LanguageEnglish:
		return OpenSans
	case i18n.LanguageRussian:
		return GolosText
	case i18n.LanguageJapanese:
		return ZenKakuGothicNew
	case i18n.LanguageZhHant:
		return OpenHuninn
	default:
		return chinese
	}
}

// ForText 按实际文本内容选择能覆盖字形的字体。
// CJK 与假名字体本身覆盖常用西里尔字母，因此含汉字或假名时优先用它们，避免整段切换到缺汉字的 GolosText。
func ForText(value string, preferred *text.GoTextFaceSource) *text.GoTextFaceSource {
	hasHan := false
	hasKana := false
	hasCyrillic := false
	for _, r := range value {
		if unicode.In(r, unicode.Cyrillic) {
			hasCyrillic = true
			continue
		}
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			hasKana = true
			continue
		}
		if unicode.In(r, unicode.Han, unicode.Hangul, unicode.Bopomofo) {
			hasHan = true
		}
		// 全角标点（U+FF00–FFEF）不在 Han 区，但英文字体通常没有这些字形；
		// 混排时同样交给 CJK 字体兜底，避免出现豆腐块。
		if r >= 0xFF00 && r <= 0xFFEF {
			hasHan = true
		}
	}
	if hasKana {
		return ZenKakuGothicNew
	}
	if hasHan {
		if i18n.CurrentLanguage() == i18n.LanguageJapanese {
			return ZenKakuGothicNew
		}
		if i18n.CurrentLanguage() == i18n.LanguageZhHant {
			return OpenHuninn
		}
		if preferred == Hang {
			return Hang
		}
		return Kai
	}
	if hasCyrillic {
		return GolosText
	}
	return preferred
}

func init() {
	var err error

	log.Println("loading font resources...")

	fontPath := "/hang.ttf"
	if Hang, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/kai.ttf"
	if Kai, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/open_sans.ttf"
	if OpenSans, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/open_sans_italic.ttf"
	if OpenSansItalic, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/jetbrains_mono.ttf"
	if JetbrainsMono, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/jetbrains_mono_italic.ttf"
	if JetbrainsMonoItalic, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/golos_text.ttf"
	if GolosText, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/zen_kaku_gothic_new_medium.ttf"
	if ZenKakuGothicNew, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontPath = "/jf_open_huninn.ttf"
	if OpenHuninn, err = loader.LoadFont(fontPath); err != nil {
		log.Fatalf("missing %s: %s", fontPath, err)
	}

	fontStrMap = map[*text.GoTextFaceSource]string{
		Hang:                "hang",
		Kai:                 "kai",
		OpenSans:            "open_sans",
		OpenSansItalic:      "open_sans_italic",
		JetbrainsMono:       "jetbrains_mono",
		JetbrainsMonoItalic: "jetbrains_mono_italic",
		GolosText:           "golos_text",
		ZenKakuGothicNew:    "zen_kaku_gothic_new",
		OpenHuninn:          "jf_open_huninn",
	}

	log.Println("font resources loaded")
}
