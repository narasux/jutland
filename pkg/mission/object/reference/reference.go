package reference

import "github.com/narasux/jutland/pkg/i18n"

// Link 链接信息
type Link struct {
	// 名称
	Name string `json:"name"`
	// 链接
	URL string `json:"url"`
}

// InfoItem 图鉴展示信息项
type InfoItem struct {
	// 标签
	Label string `json:"label"`
	// 内容
	Value string `json:"value"`
	// 所属挂载 ID；为空时对该机型的全部挂载生效。
	LoadoutId string `json:"loadoutId,omitempty"`
	// 是否为核武器条目；图鉴在武装数值前绘制辐射标志。
	Nuclear bool `json:"nuclear,omitempty"`
}

// Reference 对象引用信息
type Reference struct {
	// 名称
	Name string `json:"name"`
	// 展示用名称
	DisplayName string `json:"displayName"`
	// 舰种名称，用于保留“重巡洋舰”“装甲航空母舰”等精细分类。
	// 缩写、排水量、速度、费用和减伤等数据统一从舰船配置读取。
	Type string `json:"type"`
	// 图鉴武装摘要
	Armaments []InfoItem `json:"armaments"`
	// 描述
	Description string `json:"description"`
	// 原作者
	Author string `json:"author"`
	// 链接
	Links []Link `json:"links"`
}

var referencesByLanguage = map[i18n.Language]map[string]*Reference{}

// GetReference 获取当前语言下的对象引用；缺失时按语言回退链查找（最终回退 zh-Hans）。
func GetReference(name string) *Reference {
	for _, lang := range i18n.FallbackLanguages(i18n.CurrentLanguage()) {
		if ref := referencesByLanguage[lang][name]; ref != nil {
			return ref
		}
	}
	return nil
}

// SetReference 设置对象引用（供初始化使用）
func SetReference(lang i18n.Language, name string, ref *Reference) {
	if referencesByLanguage[lang] == nil {
		referencesByLanguage[lang] = map[string]*Reference{}
	}
	referencesByLanguage[lang][name] = ref
}
