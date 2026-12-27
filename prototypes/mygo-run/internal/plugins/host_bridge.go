package plugins

import (
	"context"
	"errors"

	"github.com/LLLin000/AsterLab/pluginsdk"
)

// HostCallbacks connects AsterLab's Shell, Editor, Vault, and AsterNous runtime
// to the versioned pluginsdk.Host capability interface.
type HostCallbacks struct {
	HostVersion          func() string
	WorkspaceKey         func() string
	ActiveTheme          func() pluginsdk.ThemeInfo
	InsertAtCursor       func(text string) error
	OpenExternalMarkdown func(absPath string) error
	CopyToWorkspaceData  func(srcPath, suggestedName string) (string, error)
	OpenSystemPath       func(pathOrURL string) error
	ResolveModelRole     func(role string) string
	TranslateText        func(ctx context.Context, text string) (string, error)
	OpenQuickSwitcher    func(initialTab, initialQuery string) error
	OpenSettingsCategory func(categoryID string) error
	OpenPluginSidebar    func(pluginID string) error
	Notify               func(msg string)
	EmitStateChanged     func()
}

// HostBridge adapts HostCallbacks to pluginsdk.Host.
type HostBridge struct {
	cb HostCallbacks
}

// NewHostBridge constructs a pluginsdk.Host backed by cb.
func NewHostBridge(cb HostCallbacks) *HostBridge {
	return &HostBridge{cb: cb}
}

func (b *HostBridge) HostVersion() string {
	if b != nil && b.cb.HostVersion != nil {
		return b.cb.HostVersion()
	}
	return "0.9.0"
}

func (b *HostBridge) WorkspaceKey() string {
	if b != nil && b.cb.WorkspaceKey != nil {
		return b.cb.WorkspaceKey()
	}
	return ""
}

func (b *HostBridge) ActiveTheme() pluginsdk.ThemeInfo {
	if b != nil && b.cb.ActiveTheme != nil {
		return b.cb.ActiveTheme()
	}
	return pluginsdk.ThemeInfo{}
}

func (b *HostBridge) InsertAtCursor(text string) error {
	if b != nil && b.cb.InsertAtCursor != nil {
		return b.cb.InsertAtCursor(text)
	}
	return errors.New("当前没有可编辑的文档标签页")
}

func (b *HostBridge) OpenExternalMarkdown(absPath string) error {
	if b != nil && b.cb.OpenExternalMarkdown != nil {
		return b.cb.OpenExternalMarkdown(absPath)
	}
	return errors.New("宿主尚未启用外部 Markdown 标签页")
}

func (b *HostBridge) CopyToWorkspaceData(srcPath, suggestedName string) (string, error) {
	if b != nil && b.cb.CopyToWorkspaceData != nil {
		return b.cb.CopyToWorkspaceData(srcPath, suggestedName)
	}
	return "", errors.New("当前未打开工作区")
}

func (b *HostBridge) OpenSystemPath(pathOrURL string) error {
	if b != nil && b.cb.OpenSystemPath != nil {
		return b.cb.OpenSystemPath(pathOrURL)
	}
	return nil
}

func (b *HostBridge) ResolveModelRole(role string) string {
	if b != nil && b.cb.ResolveModelRole != nil {
		return b.cb.ResolveModelRole(role)
	}
	return ""
}

func (b *HostBridge) TranslateText(ctx context.Context, text string) (string, error) {
	if b != nil && b.cb.TranslateText != nil {
		return b.cb.TranslateText(ctx, text)
	}
	return "", errors.New("未配置划词翻译模型")
}

func (b *HostBridge) OpenQuickSwitcher(initialTab, initialQuery string) error {
	if b != nil && b.cb.OpenQuickSwitcher != nil {
		return b.cb.OpenQuickSwitcher(initialTab, initialQuery)
	}
	return nil
}

func (b *HostBridge) OpenSettingsCategory(categoryID string) error {
	if b != nil && b.cb.OpenSettingsCategory != nil {
		return b.cb.OpenSettingsCategory(categoryID)
	}
	return nil
}

func (b *HostBridge) OpenPluginSidebar(pluginID string) error {
	if b != nil && b.cb.OpenPluginSidebar != nil {
		return b.cb.OpenPluginSidebar(pluginID)
	}
	return nil
}

func (b *HostBridge) Notify(msg string) {
	if b != nil && b.cb.Notify != nil {
		b.cb.Notify(msg)
	}
}

func (b *HostBridge) EmitStateChanged() {
	if b != nil && b.cb.EmitStateChanged != nil {
		b.cb.EmitStateChanged()
	}
}
