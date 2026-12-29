package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	asterlink "github.com/LLLin000/AsterLink"
	"github.com/LLLin000/AsterUI/icons/lucide"
	pfplugin "github.com/LLLin000/PaperForge-Desktop/plugin"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// PaperForgePluginID is the canonical reverse-DNS plugin identifier for PaperForge.
const PaperForgePluginID = "com.asterlab.paperforge"

// PaperForgeOptions configures PaperForgePlugin instantiation.
type PaperForgeOptions struct {
	// VaultDir overrides `~/.paperforge` (used by tests to isolate plugin data).
	VaultDir string
	// DemoStore optionally supplies a pre-seeded offline store for deterministic UI tests.
	DemoStore *pfplugin.Store
}

// PaperForgePlugin adapts the public `github.com/LLLin000/PaperForge-Desktop/plugin`
// module to AsterLab's versioned AsterPlugin v1 protocol (`pluginsdk`).
type PaperForgePlugin struct {
	opts     PaperForgeOptions
	host     pluginsdk.Host
	store    *pfplugin.Store
	searcher pfplugin.SearchProvider

	mu         sync.Mutex
	refreshed  bool
	lastEnvSig string
}

// Compile-time interface assertions for all declared capabilities.
var (
	_ pluginsdk.Plugin            = (*PaperForgePlugin)(nil)
	_ pluginsdk.SidebarProvider   = (*PaperForgePlugin)(nil)
	_ pluginsdk.SettingsProvider  = (*PaperForgePlugin)(nil)
	_ pluginsdk.SearchProvider    = (*PaperForgePlugin)(nil)
	_ pluginsdk.CommandProvider   = (*PaperForgePlugin)(nil)
	_ pluginsdk.URIHandler        = (*PaperForgePlugin)(nil)
	_ pluginsdk.WorkspaceObserver = (*PaperForgePlugin)(nil)
	_ pluginsdk.ResourceReader    = (*PaperForgePlugin)(nil)
	_ pluginsdk.ReferenceProvider = (*PaperForgePlugin)(nil)
)

// NewPaperForgePlugin constructs an uninitialized PaperForgePlugin.
// Zero goroutines and zero child processes are created until enabled.
func NewPaperForgePlugin(opts PaperForgeOptions) *PaperForgePlugin {
	return &PaperForgePlugin{opts: opts}
}

// Store exposes the underlying PaperForge reactive store for diagnostics and tests.
func (p *PaperForgePlugin) Store() *pfplugin.Store {
	if p == nil {
		return nil
	}
	return p.store
}

// Manifest returns PaperForge's canonical AsterPlugin v1 declarative manifest.
func (p *PaperForgePlugin) Manifest() pluginsdk.Manifest {
	return pluginsdk.Manifest{
		ProtocolVersion:  pluginsdk.ProtocolVersion,
		ID:               PaperForgePluginID,
		Name:             "PaperForge 文献工作台",
		Version:          "0.1.1",
		Author:           "AsterLab / PaperForge",
		Description:      "本地文献合集、Zotero 只读同步、Darkline 独立 PDF 阅读批注与全局 Ctrl+O 检索，独立存于 ~/.paperforge，零工作区污染。",
		Homepage:         "https://github.com/LLLin000/PaperForge-Desktop",
		License:          "Apache-2.0",
		Category:         pluginsdk.CategoryLiterature,
		Runtime:          pluginsdk.RuntimeNativeGo,
		DormantByDefault: true,
		Permissions: []pluginsdk.Permission{
			pluginsdk.PermWorkspaceRead,
			pluginsdk.PermEditorInsert,
			pluginsdk.PermExternalTabOpen,
			pluginsdk.PermWorkspaceImport,
			pluginsdk.PermSystemOpen,
			pluginsdk.PermModelRoleRead,
			pluginsdk.PermModelTranslate,
			pluginsdk.PermSearchContribute,
			pluginsdk.PermCommandPalette,
			pluginsdk.PermURIScheme,
			pluginsdk.PermToast,
			pluginsdk.PermSubprocess,
			pluginsdk.PermSettingsNav,
		},
		Contributions: pluginsdk.Contributions{
			Sidebar: &pluginsdk.SidebarContribution{
				Title: "PaperForge 文献",
				Icon:  "book-open",
			},
			Settings: &pluginsdk.SettingsContribution{
				Title:       "PaperForge 文献工作台",
				Description: "文献库、云端 OCR、Zotero 只读同步与 PDF 阅读器设置",
				Keywords:    []string{"paperforge", "paper", "pdf", "zotero", "ocr", "doi", "bibtex", "文献", "引文", "批注"},
			},
			Search: &pluginsdk.SearchContribution{
				TabKey:       "papers",
				TabLabel:     "文献",
				Placeholder:  "搜索文献标题、作者、CiteKey、正文批注，或粘贴 DOI…",
				AllModeLimit: 3,
			},
			Commands: []pluginsdk.CommandContribution{
				{ID: "open-sidebar", Title: "PaperForge: 打开文献侧边栏", Subtitle: "在右侧栏展开本地文献合集与 Zotero 书架"},
				{ID: "search-papers", Title: "PaperForge: 检索文献与批注", Subtitle: "打开全局快速切换并定位到文献分区"},
				{ID: "import-paper", Title: "PaperForge: 导入文献 (DOI / BibTeX / PDF)", Subtitle: "在文献侧边栏展开多格式快速导入面板"},
				{ID: "open-reader", Title: "PaperForge: 打开独立 PDF 阅读批注器", Subtitle: "打开 Darkline 原生弹窗阅读当前或最新文献"},
				{ID: "sync-zotero", Title: "PaperForge: 同步 Zotero 文献库", Subtitle: "无锁只读增量同步 Zotero 分类与条目"},
			},
			URISchemes: []string{"paper"},
		},
	}
}

// Init wires the scoped pluginsdk.Host into PaperForge's HostCallbacks.
// If PaperForge is not installed/enabled, zero child processes or goroutines start.
func (p *PaperForgePlugin) Init(host pluginsdk.Host) error {
	p.host = host
	cb := pfplugin.HostCallbacks{
		WorkspaceKey: func() string {
			if p.host == nil {
				return ""
			}
			return p.host.WorkspaceKey()
		},
		InsertCitation: func(citeText string) {
			if p.host == nil {
				return
			}
			if err := p.host.InsertAtCursor(citeText); err != nil {
				pfplugin.CopyText(citeText)
				p.host.Notify("已复制引文（" + err.Error() + "）")
			}
		},
		OpenMarkdownFile: func(absPath string) {
			if p.host == nil {
				return
			}
			if err := p.host.OpenExternalMarkdown(absPath); err != nil {
				p.host.Notify("打开外部笔记失败：" + err.Error())
			}
		},
		CopyToWorkspace: func(srcPath, suggestedName string) error {
			if p.host == nil {
				return fmt.Errorf("宿主未就绪")
			}
			_, err := p.host.CopyToWorkspaceData(srcPath, suggestedName)
			return err
		},
		OpenSystemPath: func(pathOrURL string) {
			if p.host != nil {
				_ = p.host.OpenSystemPath(pathOrURL)
			}
		},
		OpenModelRolesSettings: func() {
			if p.host != nil {
				_ = p.host.OpenSettingsCategory("asternous")
			}
		},
		ResolveModelRole: func(role string) string {
			if p.host == nil {
				return ""
			}
			return p.host.ResolveModelRole(role)
		},
		TranslateText: func(ctx context.Context, text string) (string, error) {
			if p.host == nil {
				return "", fmt.Errorf("翻译服务未就绪")
			}
			return p.host.TranslateText(ctx, text)
		},
		OnOpenCtrlO: func(initialTab, initialQuery string) {
			if p.host == nil {
				return
			}
			tab := mapPaperForgeCtrlOTab(initialTab)
			_ = p.host.OpenQuickSwitcher(tab, initialQuery)
		},
		OnToast: func(msg string) {
			if p.host != nil && strings.TrimSpace(msg) != "" {
				p.host.Notify(msg)
			}
		},
	}

	if p.opts.DemoStore != nil {
		p.store = p.opts.DemoStore
		p.store.Host = cb
	} else {
		p.store = pfplugin.NewStore(p.opts.VaultDir, cb)
	}
	p.store.OnOpenSettings = func() {
		if p.host != nil {
			_ = p.host.OpenSettingsCategory("plugins")
		}
	}
	p.lastEnvSig = paperForgeEnvSig(p.store.Config.Peek())
	p.searcher = pfplugin.NewSearchProvider(p.store)
	return nil
}

func paperForgeEnvSig(cfg pfplugin.PluginConfig) string {
	return strings.TrimSpace(cfg.EasyScholarKey) + "\x00" + strings.TrimSpace(cfg.UnpaywallEmail)
}

func mapPaperForgeCtrlOTab(tab string) string {
	switch strings.ToLower(strings.TrimSpace(tab)) {
	case "", "all":
		return ""
	case "reagents":
		return "pantry"
	default:
		return strings.ToLower(strings.TrimSpace(tab))
	}
}

// coreBinaryPath probes for `paperforge-core` without spawning any child process
// or allocating a CoreClient while dormant.
func (p *PaperForgePlugin) coreBinaryPath() string {
	if p == nil || p.store == nil || p.store.Runtime == nil {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("PAPERFORGE_CORE_BIN")), "none") {
		return ""
	}
	if cl := p.store.Runtime.Client(); cl != nil && cl.Available() {
		return cl.BinaryPath()
	}
	return pfplugin.DiscoverCoreBinary()
}

// CoreAvailable reports whether PaperForge's backend core is ready (true for
// in-memory DemoStore or whenever `paperforge-core` is present on disk).
func (p *PaperForgePlugin) CoreAvailable() bool {
	if p == nil || p.store == nil {
		return false
	}
	if p.store.Runtime == nil {
		return true
	}
	return p.coreBinaryPath() != ""
}

// Enabled reports whether PaperForge is currently installed and active.
func (p *PaperForgePlugin) Enabled() bool {
	return p != nil && p.store != nil && p.store.Installed.Peek()
}

// SetEnabled installs/enables or disables PaperForge cleanly, stopping any running
// `paperforge-core` child process on disable. Enabling is honestly refused when
// `paperforge-core` is not installed on the system.
func (p *PaperForgePlugin) SetEnabled(enabled bool) error {
	if p == nil || p.store == nil {
		return nil
	}
	if enabled {
		if !p.CoreAvailable() {
			return fmt.Errorf("未检测到 paperforge-core 核心组件，请先安装后再启用")
		}
		p.store.InstallAndEnable(nil)
		if p.store.Runtime != nil {
			if cl := p.store.Runtime.Client(); cl != nil && !cl.Available() {
				_ = p.store.Runtime.RestartCore()
			}
		}
		p.triggerInitialRefreshAsync()
	} else {
		p.store.DisablePlugin(nil)
		p.mu.Lock()
		p.refreshed = false
		p.mu.Unlock()
	}
	if p.host != nil {
		p.host.EmitStateChanged()
	}
	return nil
}

// Health returns an honest, zero-fake-green operational status for Settings -> 插件.
func (p *PaperForgePlugin) Health(_ context.Context) pluginsdk.HealthStatus {
	if p == nil || p.store == nil {
		return pluginsdk.HealthStatus{
			State:   pluginsdk.HealthDormant,
			Summary: "未初始化",
		}
	}
	if p.store.Runtime == nil {
		if !p.Enabled() {
			return pluginsdk.HealthStatus{
				State:   pluginsdk.HealthDormant,
				Summary: "未启用",
				Detail:  "默认休眠，零后台进程；数据独立存于 ~/.paperforge。",
			}
		}
		return pluginsdk.HealthStatus{
			State:   pluginsdk.HealthReady,
			Summary: "已启用（内置演示库）",
		}
	}
	binPath := p.coreBinaryPath()
	if binPath == "" {
		binName := "paperforge-core"
		if runtime.GOOS == "windows" {
			binName = "paperforge-core.exe"
		}
		return pluginsdk.HealthStatus{
			State:   pluginsdk.HealthMissingBinary,
			Summary: "未安装核心组件 paperforge-core",
			Detail:  "请先将 " + binName + " 放入 ~/.paperforge/bin 目录或设置环境变量 PAPERFORGE_CORE_BIN，检测通过后即可启用。",
		}
	}
	if !p.Enabled() {
		return pluginsdk.HealthStatus{
			State:      pluginsdk.HealthDormant,
			Summary:    "未启用（核心已就绪）",
			Detail:     "默认休眠，零后台进程；数据独立存于 ~/.paperforge。",
			BinaryPath: binPath,
		}
	}
	if cl := p.store.Runtime.Client(); cl != nil && cl.Running() {
		return pluginsdk.HealthStatus{
			State:      pluginsdk.HealthReady,
			Summary:    "核心已连接",
			BinaryPath: binPath,
		}
	}
	return pluginsdk.HealthStatus{
		State:      pluginsdk.HealthReady,
		Summary:    "已就绪（按需启动）",
		BinaryPath: binPath,
	}
}

// Close shuts down any running `paperforge-core` child process.
func (p *PaperForgePlugin) Close() error {
	if p == nil || p.store == nil || p.store.Runtime == nil {
		return nil
	}
	return p.store.Runtime.Close()
}

// SidebarIcon returns the right-rail icon for PaperForge.
func (p *PaperForgePlugin) SidebarIcon() *ui.SVG {
	return lucide.BookOpen()
}

// SidebarTitle returns the right-drawer header title for PaperForge.
func (p *PaperForgePlugin) SidebarTitle() string {
	return "PaperForge 文献"
}

// RenderSidebar renders PaperForge's 360px workbench inside AsterLab's right drawer.
func (p *PaperForgePlugin) RenderSidebar(_ pluginsdk.RenderContext) {
	if p == nil || p.store == nil {
		return
	}
	p.triggerInitialRefreshAsync()
	pfplugin.RenderSidebar(p.store, pfplugin.HostModeAsterLab)
}

// RenderSettings renders PaperForge's native settings panel inside Settings -> 插件.
func (p *PaperForgePlugin) RenderSettings(ctx pluginsdk.RenderContext, onChanged func()) {
	if p == nil || p.store == nil {
		return
	}
	pfplugin.RenderSettings(p.store, ctx.IsMobile, func(cfg pfplugin.PluginConfig) {
		// PaperForge v0.1.1 Store.SaveSettings already handles Runtime.SaveConfig
		// (env hot-restart) and library.register_bib_export natively.
		p.mu.Lock()
		p.lastEnvSig = paperForgeEnvSig(cfg)
		if !cfg.Installed {
			p.refreshed = false
		}
		p.mu.Unlock()
		if cfg.Installed {
			p.triggerInitialRefreshAsync()
		}
		if onChanged != nil {
			onChanged()
		}
		if p.host != nil {
			p.host.EmitStateChanged()
		}
	})
}

// ApplySavedConfig reconciles runtime env vars (EasyScholar / Unpaywall / OCR) and
// auto-sync BibTeX export registration for programmatic config updates outside RenderSettings.
func (p *PaperForgePlugin) ApplySavedConfig(cfg pfplugin.PluginConfig) {
	if p == nil || p.store == nil {
		return
	}
	p.store.Config.Set(cfg)
	if !cfg.Installed {
		p.mu.Lock()
		p.refreshed = false
		p.lastEnvSig = paperForgeEnvSig(cfg)
		p.mu.Unlock()
		if p.store.Runtime != nil {
			_ = p.store.Runtime.SaveConfig(cfg)
		}
		return
	}
	p.mu.Lock()
	p.lastEnvSig = paperForgeEnvSig(cfg)
	p.mu.Unlock()

	if p.store.Runtime != nil {
		_ = p.store.Runtime.SaveConfig(cfg)
	}
	p.triggerInitialRefreshAsync()
	if bibPath := strings.TrimSpace(cfg.BibExportPath); bibPath != "" {
		p.registerBibExportPath(bibPath)
	}
}

func (p *PaperForgePlugin) registerBibExportPath(bibPath string) {
	if p == nil || p.store == nil || p.store.Runtime == nil || !p.Enabled() {
		return
	}
	run := func() {
		cl := p.store.Runtime.Client()
		if cl == nil || !cl.Available() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if _, err := cl.RegisterBibExport(ctx, "", bibPath); err != nil && p.host != nil {
			p.host.Notify("自动 BibTeX 导出注册失败：" + err.Error())
		}
	}
	if testing.Testing() {
		run()
		return
	}
	go run()
}

// openReaderSafe opens Darkline PDF Reader in GUI sessions and selects the paper
// directly in headless `go test` runs so UI tests never block on mygo.NewWindow.
func (p *PaperForgePlugin) openReaderSafe(paperID string, opts pfplugin.ReaderOpenOptions) {
	if p == nil || p.store == nil || strings.TrimSpace(paperID) == "" {
		return
	}
	if opts.Page < 1 {
		opts.Page = 1
	}
	p.store.OpenPaperDetail(paperID)
	if testing.Testing() {
		p.store.SelectReaderPaper(paperID, opts)
	} else {
		pfplugin.OpenPDFReader(p.store, paperID, opts)
	}
}

// SearchTab configures PaperForge's zero-syntax Ctrl+O switcher tab.
func (p *PaperForgePlugin) SearchTab() pluginsdk.SearchTabSpec {
	return pluginsdk.SearchTabSpec{
		Key:          "papers",
		Label:        "文献",
		Placeholder:  "搜索文献标题、作者、CiteKey、正文批注，或粘贴 DOI…",
		Icon:         lucide.BookOpen(),
		AllModeLimit: 3,
	}
}

// Search executes zero-syntax partitioned literature & evidence recall for Ctrl+O.
func (p *PaperForgePlugin) Search(ctx context.Context, req pluginsdk.SearchRequest) (pluginsdk.SearchResponse, error) {
	if !p.Enabled() || p.searcher == nil {
		return pluginsdk.SearchResponse{}, nil
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	bundle := p.searcher.Search(ctx, req.Query, limit)

	var resp pluginsdk.SearchResponse

	if doi := strings.TrimSpace(bundle.DetectedDOI); doi != "" {
		resp.PriorityItems = append(resp.PriorityItems, pluginsdk.SearchResultItem{
			ID:       "doi-" + doi,
			Title:    "一键抓取并入库 DOI：" + doi,
			Subtitle: "通过 PaperForge 解析题录并加入当前文献库",
			Badge:    "DOI",
			Icon:     lucide.Download(),
			Keywords: doi,
			OnActivate: func(_ bool) {
				p.store.IngestCapturedText(doi)
				if p.host != nil {
					_ = p.host.OpenPluginSidebar(PaperForgePluginID)
				}
			},
		})
	}

	if len(bundle.Papers) > 0 {
		paperItems := make([]pluginsdk.SearchResultItem, 0, len(bundle.Papers))
		for _, item := range bundle.Papers {
			paper := item
			paperItems = append(paperItems, pluginsdk.SearchResultItem{
				ID:       "paper-" + paper.ID,
				Title:    paper.Title,
				Subtitle: formatPaperSubtitle(paper),
				Badge:    "文献",
				Icon:     lucide.BookOpen(),
				Keywords: strings.Join([]string{paper.CiteKey, paper.DOI, paper.Journal, paper.FirstAuthor}, " "),
				OnActivate: func(_ bool) {
					p.store.OpenPaperDetail(paper.ID)
					if p.host != nil {
						_ = p.host.OpenPluginSidebar(PaperForgePluginID)
					}
				},
			})
		}
		sec := pluginsdk.SearchSection{
			ID:         "papers",
			Title:      "文献",
			AllLimit:   3,
			TotalCount: len(bundle.Papers),
			Items:      paperItems,
		}
		if req.Tab == "" && len(bundle.Papers) > 3 {
			q := req.Query
			sec.OverflowRow = &pluginsdk.SearchResultItem{
				ID:       "papers-view-all",
				Title:    fmt.Sprintf("查看全部 %d 篇匹配文献 →", len(bundle.Papers)),
				Subtitle: "切换到文献分区查看完整结果",
				Badge:    "文献",
				Icon:     lucide.ArrowRight(),
				KeepOpen: true,
				OnActivate: func(_ bool) {
					if p.host != nil {
						_ = p.host.OpenQuickSwitcher("papers", q)
					}
				},
			}
		}
		resp.Sections = append(resp.Sections, sec)
	}

	if len(bundle.Evidence) > 0 {
		evItems := make([]pluginsdk.SearchResultItem, 0, len(bundle.Evidence))
		for idx, hit := range bundle.Evidence {
			ev := hit
			badge := "正文"
			if strings.TrimSpace(ev.AnnotID) != "" || strings.EqualFold(ev.Kind, "highlight") || strings.EqualFold(ev.Kind, "note") || strings.EqualFold(ev.Kind, "translation") {
				badge = "批注"
			}
			title := strings.TrimSpace(ev.Snippet)
			if title == "" {
				title = ev.Title
			}
			subParts := []string{}
			if ev.CiteKey != "" {
				subParts = append(subParts, "@"+ev.CiteKey)
			}
			if ev.Page > 0 {
				subParts = append(subParts, fmt.Sprintf("p.%d", ev.Page))
			}
			if ev.Heading != "" {
				subParts = append(subParts, ev.Heading)
			} else if ev.Title != "" {
				subParts = append(subParts, ev.Title)
			}
			evItems = append(evItems, pluginsdk.SearchResultItem{
				ID:       fmt.Sprintf("ev-%s-%d-%d", ev.PaperID, ev.Page, idx),
				Title:    title,
				Subtitle: strings.Join(subParts, " · "),
				Badge:    badge,
				Icon:     lucide.Quote(),
				OnActivate: func(_ bool) {
					p.openReaderSafe(ev.PaperID, pfplugin.ReaderOpenOptions{
						Page:      max(1, ev.Page),
						AnnotID:   strings.TrimSpace(ev.AnnotID),
						OpenNotes: strings.TrimSpace(ev.AnnotID) != "",
					})
				},
			})
		}
		resp.Sections = append(resp.Sections, pluginsdk.SearchSection{
			ID:         "evidence",
			Title:      "正文与批注片段",
			AllLimit:   3,
			TotalCount: len(bundle.Evidence),
			Items:      evItems,
		})
	}

	if q := strings.TrimSpace(req.Query); q != "" && bundle.OnlineLookupAvailable {
		loading := p.store.OnlineSearchLoading.Peek() && strings.EqualFold(strings.TrimSpace(p.store.OnlineSearchQuery.Peek()), q)
		title := "联网检索学术库：" + q
		badge := "联网"
		if loading {
			title = "正在检索学术库：" + q
			badge = "检索中"
		}
		resp.FooterItems = append(resp.FooterItems, pluginsdk.SearchResultItem{
			ID:       "online-" + q,
			Title:    title,
			Subtitle: "并发检索 OpenAlex / Crossref，直接在下方展示候选并一键入库",
			Badge:    badge,
			Icon:     lucide.Globe(),
			KeepOpen: true,
			OnActivate: func(_ bool) {
				p.triggerOnlineSearch(q)
			},
		})

		if strings.EqualFold(strings.TrimSpace(p.store.OnlineSearchQuery.Peek()), q) {
			for idx, item := range p.store.OnlineSearchResults.Peek() {
				cand := item
				subParts := []string{}
				if sub := formatPaperSubtitle(cand.Paper); sub != "" {
					subParts = append(subParts, sub)
				}
				if len(cand.Sources) > 0 {
					subParts = append(subParts, strings.Join(cand.Sources, "/"))
				}
				if len(cand.PDFURLs) > 0 {
					subParts = append(subParts, "OA PDF")
				}
				resp.FooterItems = append(resp.FooterItems, pluginsdk.SearchResultItem{
					ID:       fmt.Sprintf("online-cand-%d-%s", idx, cand.Paper.EffectiveCiteKey()),
					Title:    cand.Paper.Title,
					Subtitle: strings.Join(subParts, " · "),
					Badge:    "一键入库",
					Icon:     lucide.Download(),
					Keywords: strings.Join([]string{cand.Paper.DOI, cand.Paper.Title, cand.Paper.FirstAuthor, cand.Paper.Journal}, " "),
					OnActivate: func(_ bool) {
						p.store.IngestOnlineCandidate(cand)
						if p.host != nil {
							_ = p.host.OpenPluginSidebar(PaperForgePluginID)
							p.host.EmitStateChanged()
						}
					},
				})
			}
		}
	}

	return resp, nil
}

func (p *PaperForgePlugin) triggerOnlineSearch(query string) {
	if p == nil || p.store == nil {
		return
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return
	}
	if p.store.Runtime == nil {
		p.store.CaptureText.Set(q)
		p.store.CaptureOpen.Set(true)
		if p.host != nil {
			_ = p.host.OpenPluginSidebar(PaperForgePluginID)
		}
		return
	}
	cl := p.store.Runtime.Client()
	if cl == nil || !cl.Available() {
		p.store.CaptureText.Set(q)
		p.store.CaptureOpen.Set(true)
		if p.host != nil {
			_ = p.host.OpenPluginSidebar(PaperForgePluginID)
			p.host.Notify("未找到 paperforge-core，已将检索词送入导入框")
		}
		return
	}
	p.store.OnlineSearchQuery.Set(q)
	p.store.OnlineSearchLoading.Set(true)
	if p.host != nil {
		p.host.EmitStateChanged()
	}
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cands, err := cl.SearchOnline(ctx, q, 6)
		dispatchPluginUI(func() {
			// Discard stale out-of-order responses if a newer query has started.
			if !strings.EqualFold(strings.TrimSpace(p.store.OnlineSearchQuery.Peek()), q) {
				return
			}
			p.store.OnlineSearchLoading.Set(false)
			if err != nil {
				if p.host != nil {
					p.host.Notify("在线检索失败：" + err.Error())
					p.host.EmitStateChanged()
				}
				return
			}
			if cands == nil {
				cands = []pfplugin.OnlineCandidate{}
			}
			p.store.OnlineSearchResults.Set(cands)
			if len(cands) == 0 && p.host != nil {
				p.host.Notify("在线学术库未找到匹配候选，可尝试粘贴 DOI 或标题全称")
			}
			if p.host != nil {
				p.host.EmitStateChanged()
			}
		})
	}
	if testing.Testing() {
		run()
		return
	}
	go run()
}

func dispatchPluginUI(fn func()) {
	if fn == nil {
		return
	}
	if testing.Testing() {
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

func formatPaperSubtitle(paper pfplugin.Paper) string {
	subParts := []string{}
	if auth := strings.TrimSpace(paper.ShortAuthors()); auth != "" {
		if paper.Year > 0 {
			subParts = append(subParts, fmt.Sprintf("%s (%d)", auth, paper.Year))
		} else {
			subParts = append(subParts, auth)
		}
	} else if paper.Year > 0 {
		subParts = append(subParts, strconv.Itoa(paper.Year))
	}
	if j := strings.TrimSpace(paper.Journal); j != "" {
		subParts = append(subParts, j)
	}
	if ck := paper.EffectiveCiteKey(); ck != "" {
		subParts = append(subParts, "@"+ck)
	}
	return strings.Join(subParts, " · ")
}

// Commands returns Ctrl+P quick actions contributed by PaperForge when enabled.
func (p *PaperForgePlugin) Commands() []pluginsdk.CommandAction {
	if !p.Enabled() {
		return nil
	}
	return []pluginsdk.CommandAction{
		{
			ID:       "open-sidebar",
			Title:    "PaperForge: 打开文献侧边栏",
			Subtitle: "在右侧栏展开本地文献合集与 Zotero 书架",
			Icon:     lucide.BookOpen(),
			OnRun: func() {
				if p.host != nil {
					_ = p.host.OpenPluginSidebar(PaperForgePluginID)
				}
			},
		},
		{
			ID:       "search-papers",
			Title:    "PaperForge: 检索文献与批注",
			Subtitle: "打开 Ctrl+O 快速切换并定位到文献分区",
			Icon:     lucide.Search(),
			OnRun: func() {
				if p.host != nil {
					_ = p.host.OpenQuickSwitcher("papers", "")
				}
			},
		},
		{
			ID:       "import-paper",
			Title:    "PaperForge: 导入文献 (DOI / BibTeX / PDF)",
			Subtitle: "在文献侧边栏展开多格式快速导入面板",
			Icon:     lucide.Download(),
			OnRun: func() {
				if p.store != nil {
					p.store.CaptureOpen.Set(true)
				}
				if p.host != nil {
					_ = p.host.OpenPluginSidebar(PaperForgePluginID)
				}
			},
		},
		{
			ID:       "open-reader",
			Title:    "PaperForge: 打开独立 PDF 阅读批注器",
			Subtitle: "打开 Darkline 原生弹窗阅读当前或最新文献",
			Icon:     lucide.BookOpen(),
			OnRun: func() {
				if p.store == nil {
					return
				}
				pid := strings.TrimSpace(p.store.ActivePaperID.Peek())
				if pid == "" {
					pid = strings.TrimSpace(p.store.ReaderActiveID.Peek())
				}
				if pid == "" {
					papers := p.store.Papers.Peek()
					if len(papers) > 0 {
						pid = papers[0].ID
					}
				}
				if pid == "" {
					if p.host != nil {
						p.host.Notify("当前文献库为空，请先导入 PDF 或 DOI")
					}
					return
				}
				p.openReaderSafe(pid, pfplugin.ReaderOpenOptions{Page: max(1, p.store.ReaderPage.Peek())})
			},
		},
		{
			ID:       "sync-zotero",
			Title:    "PaperForge: 同步 Zotero 文献库",
			Subtitle: "无锁只读增量同步 Zotero 分类与条目",
			Icon:     lucide.RefreshCw(),
			OnRun: func() {
				cfg := p.store.Config.Peek()
				dir := strings.TrimSpace(cfg.ZoteroDir)
				if dir == "" {
					if p.host != nil {
						_ = p.host.OpenSettingsCategory("plugins")
						p.host.Notify("请先在设置 → 插件中配置 Zotero 数据目录")
					}
					return
				}
				runSync := func() {
					if p.store.Runtime == nil {
						return
					}
					cl := p.store.Runtime.Client()
					if cl == nil || !cl.Available() {
						if p.host != nil {
							p.host.Notify("未找到 paperforge-core，无法执行 Zotero 同步")
						}
						return
					}
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					rep, err := cl.ZoteroSync(ctx, dir, cfg.ZoteroPDFMode, nil)
					if err != nil {
						if p.host != nil {
							p.host.Notify("Zotero 同步失败：" + err.Error())
						}
						return
					}
					_ = p.RefreshFromCoreSafe(ctx)
					if p.host != nil {
						added := rep.Added
						if added == 0 && rep.Imported > 0 {
							added = rep.Imported
						}
						folders := rep.FoldersSynced
						if folders == 0 && rep.FoldersCreated > 0 {
							folders = rep.FoldersCreated
						}
						p.host.Notify(fmt.Sprintf("Zotero 同步完成（新增 %d，更新 %d，分类 %d）", added, rep.Updated, folders))
					}
				}
				if testing.Testing() {
					runSync()
					return
				}
				if p.host != nil {
					p.host.Notify("已触发 Zotero 只读增量同步")
				}
				go runSync()
			},
		},
	}
}

// HandleURI routes both `paper://doc/<citekey>/page/<n>` (AsterLink canonical URI)
// and `paper://<citekey>?p=<n>&annot=<id>` (Markdown note back-link anchor) into
// PaperForge's Darkline PDF Reader and sidebar workbench.
func (p *PaperForgePlugin) HandleURI(ctx context.Context, rawURI string) (bool, error) {
	if !p.Enabled() || p.store == nil {
		return false, pluginsdk.ErrPluginDisabled
	}
	citeKey, page, annotID, ok := parsePaperLinkURI(rawURI)
	if !ok {
		return false, nil
	}
	paper := p.store.FindPaper(citeKey)
	if paper == nil && p.store.Runtime != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		_ = p.RefreshFromCoreSafe(ctx)
		paper = p.store.FindPaper(citeKey)
	}
	if paper == nil {
		if p.host != nil {
			p.host.Notify("未在 PaperForge 文献库中找到 @" + citeKey)
		}
		return true, nil
	}
	p.openReaderSafe(paper.ID, pfplugin.ReaderOpenOptions{
		Page:      max(1, page),
		AnnotID:   annotID,
		OpenNotes: annotID != "",
	})
	return true, nil
}

// OnWorkspaceChanged restores the workspace-specific pinned collection bookmark
// whenever AsterLab switches Vaults.
func (p *PaperForgePlugin) OnWorkspaceChanged(_ string) {
	if !p.Enabled() || p.store == nil {
		return
	}
	p.store.ApplyWorkspaceBookmark()
}

// ReadResource exposes structured read-only literature data to AsterNous's `read`
// tool (`paper://all`, `paper://search?q=...`, `paper://doc/<citekey>`,
// `paper://<citekey>?p=<n>&annot=<id>`). Never starts child processes when disabled.
func (p *PaperForgePlugin) ReadResource(ctx context.Context, rawURI string) (string, error) {
	if !p.Enabled() || p.store == nil {
		return "", pluginsdk.ErrPluginDisabled
	}
	if ctx == nil {
		ctx = context.Background()
	}
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil || !strings.EqualFold(u.Scheme, "paper") {
		return "", fmt.Errorf("无效的 paper:// 链接：%q", rawURI)
	}

	hostKey := strings.ToLower(strings.TrimSpace(u.Host))
	qParams := u.Query()
	limit := 20
	if ls := strings.TrimSpace(qParams.Get("limit")); ls != "" {
		if n, convErr := strconv.Atoi(ls); convErr == nil && n > 0 && n <= 100 {
			limit = n
		}
	}

	switch hostKey {
	case "", "all", "papers", "list":
		_ = p.RefreshFromCoreSafe(ctx)
		qStr := strings.TrimSpace(firstNonEmpty(qParams.Get("q"), qParams.Get("query")))
		if qStr != "" && p.searcher != nil {
			bundle := p.searcher.Search(ctx, qStr, limit)
			return marshalPluginJSON(map[string]any{
				"uri":          rawURI,
				"query":        qStr,
				"papers":       summarizePapers(bundle.Papers, limit),
				"evidence":     bundle.Evidence,
				"detected_doi": bundle.DetectedDOI,
			})
		}
		papers := p.store.Papers.Peek()
		return marshalPluginJSON(map[string]any{
			"uri":     rawURI,
			"total":   len(papers),
			"folders": p.store.Folders.Peek(),
			"papers":  summarizePapers(papers, limit),
		})
	case "search":
		qStr := strings.TrimSpace(firstNonEmpty(qParams.Get("q"), qParams.Get("query"), strings.Trim(u.Path, "/")))
		if p.searcher == nil {
			return marshalPluginJSON(map[string]any{"uri": rawURI, "query": qStr, "papers": []any{}, "evidence": []any{}})
		}
		bundle := p.searcher.Search(ctx, qStr, limit)
		return marshalPluginJSON(map[string]any{
			"uri":          rawURI,
			"query":        qStr,
			"papers":       summarizePapers(bundle.Papers, limit),
			"evidence":     bundle.Evidence,
			"detected_doi": bundle.DetectedDOI,
		})
	}

	citeKey, page, annotID, ok := parsePaperLinkURI(rawURI)
	if !ok {
		return "", fmt.Errorf("无法解析文献链接：%q", rawURI)
	}
	paper := p.store.FindPaper(citeKey)
	if paper == nil {
		_ = p.RefreshFromCoreSafe(ctx)
		paper = p.store.FindPaper(citeKey)
	}
	if paper == nil {
		return "", fmt.Errorf("未在 PaperForge 文献库中找到 @%s", citeKey)
	}

	var annotations []pfplugin.Annotation
	var note pfplugin.PaperNote
	if p.store.Runtime != nil {
		if cl := p.store.Runtime.Client(); cl != nil && cl.Available() {
			if fresh, gErr := cl.GetPaper(ctx, paper.ID); gErr == nil && fresh != nil {
				paper = fresh
			}
			if list, aErr := cl.AnnotationsList(ctx, paper.ID); aErr == nil {
				annotations = list
			}
			if nr, nErr := cl.NoteGet(ctx, paper.ID); nErr == nil {
				note = nr
			}
		}
	}
	if len(annotations) == 0 {
		annotations = p.store.AnnotationsForPaper(paper.ID)
	}
	if note.Content == "" && strings.EqualFold(strings.TrimSpace(p.store.ActivePaperID.Peek()), paper.ID) {
		note.Content = p.store.NoteContent.Peek()
		note.Path = p.store.NotePath.Peek()
		note.Exists = strings.TrimSpace(note.Content) != ""
	}
	if annotID != "" && len(annotations) > 0 {
		for _, a := range annotations {
			if strings.EqualFold(a.ID, annotID) {
				annotations = []pfplugin.Annotation{a}
				break
			}
		}
	}

	return marshalPluginJSON(map[string]any{
		"uri":           "paper://doc/" + paper.EffectiveCiteKey(),
		"requested_uri": rawURI,
		"page":          page,
		"paper":         paper,
		"annotations":   annotations,
		"note_path":     note.Path,
		"note_exists":   note.Exists,
		"note_markdown": note.Content,
	})
}

func summarizePapers(papers []pfplugin.Paper, limit int) []map[string]any {
	if limit > 0 && len(papers) > limit {
		papers = papers[:limit]
	}
	out := make([]map[string]any, 0, len(papers))
	for _, p := range papers {
		out = append(out, map[string]any{
			"id":          p.ID,
			"cite_key":    p.EffectiveCiteKey(),
			"uri":         "paper://doc/" + p.EffectiveCiteKey(),
			"title":       p.Title,
			"authors":     p.ShortAuthors(),
			"year":        p.Year,
			"journal":     p.Journal,
			"doi":         p.DOI,
			"source_kind": p.SourceKind,
			"starred":     p.Starred,
			"abstract":    p.Abstract,
		})
	}
	return out
}

func marshalPluginJSON(v any) (string, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// QueryReferences contributes PaperForge literature items to AsterNous's `@`
// mention picker (`@paper:<query>` or global `@<citekey|title>`). Returns nil
// immediately with zero process launch when PaperForge is disabled.
func (p *PaperForgePlugin) QueryReferences(ctx context.Context, scope, query string, limit int) []pluginsdk.ReferenceItem {
	if !p.Enabled() || p.store == nil {
		return nil
	}
	sc := strings.ToLower(strings.TrimSpace(scope))
	if sc != "" && sc != "paper" && sc != "papers" && sc != "文献" {
		return nil
	}
	if limit <= 0 {
		limit = 6
	}
	qLower := strings.ToLower(strings.TrimSpace(query))

	papers := p.store.Papers.Peek()
	if len(papers) == 0 && p.searcher != nil {
		sctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		bundle := p.searcher.Search(sctx, query, limit)
		cancel()
		papers = bundle.Papers
	}

	out := make([]pluginsdk.ReferenceItem, 0, min(limit, len(papers)))
	for _, paper := range papers {
		ck := paper.EffectiveCiteKey()
		if ck == "" {
			continue
		}
		if qLower != "" {
			hay := strings.ToLower(strings.Join([]string{
				paper.Title, paper.CiteKey, paper.FirstAuthor, paper.Journal, paper.DOI, strconv.Itoa(paper.Year),
			}, " "))
			if !strings.Contains(hay, qLower) {
				continue
			}
		}
		lbl := strings.TrimSpace(paper.Title)
		if r := []rune(lbl); len(r) > 42 {
			lbl = string(r[:41]) + "…"
		}
		if lbl == "" {
			lbl = "@" + ck
		}
		out = append(out, pluginsdk.ReferenceItem{
			Kind:     "paper",
			Label:    lbl,
			Subtitle: formatPaperSubtitle(paper),
			URI:      "paper://doc/" + ck,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

// parsePaperLinkURI accepts both:
//   - `paper://doc/<citekey>/page/<n>` (AsterLink canonical URI)
//   - `paper://<citekey>?p=<n>&annot=<id>` (annotation Markdown backlink)
func parsePaperLinkURI(rawURI string) (citeKey string, page int, annotID string, ok bool) {
	trimmed := strings.TrimSpace(rawURI)
	if trimmed == "" || !strings.HasPrefix(strings.ToLower(trimmed), "paper://") {
		return "", 0, "", false
	}
	if parsed, err := asterlink.ParsePaperURI(trimmed); err == nil && strings.TrimSpace(parsed.CiteKey) != "" {
		return strings.TrimSpace(parsed.CiteKey), max(1, parsed.Page), "", true
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "paper") {
		return "", 0, "", false
	}
	q := u.Query()
	if ps := firstNonEmpty(q.Get("p"), q.Get("page")); ps != "" {
		if n, err := strconv.Atoi(ps); err == nil && n > 0 {
			page = n
		}
	}
	annotID = strings.TrimSpace(firstNonEmpty(q.Get("annot"), q.Get("annotation")))

	host := strings.TrimSpace(u.Host)
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if strings.EqualFold(host, "doc") && len(segs) >= 1 && strings.TrimSpace(segs[0]) != "" {
		citeKey = strings.TrimSpace(segs[0])
		if len(segs) >= 3 && strings.EqualFold(segs[1], "page") {
			if n, err := strconv.Atoi(segs[2]); err == nil && n > 0 {
				page = n
			}
		}
	} else if host != "" {
		citeKey = host
	}
	if citeKey == "" {
		return "", 0, "", false
	}
	if page < 1 {
		page = 1
	}
	return citeKey, page, annotID, true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// RefreshFromCoreSafe synchronizes Papers, Folders, Memberships, and active
// reader annotations from live `paperforge-core` (PaperForge v0.1.1 uses
// dispatchUI internally so it is safe under both GUI loops and headless tests).
func (p *PaperForgePlugin) RefreshFromCoreSafe(ctx context.Context) error {
	if p == nil || p.store == nil || p.store.Runtime == nil || !p.Enabled() {
		return nil
	}
	return p.store.RefreshFromCore(ctx)
}

func (p *PaperForgePlugin) triggerInitialRefreshAsync() {
	if p == nil || p.store == nil || p.store.Runtime == nil || !p.Enabled() {
		return
	}
	if testing.Testing() {
		return
	}
	p.mu.Lock()
	if p.refreshed {
		p.mu.Unlock()
		return
	}
	p.refreshed = true
	p.mu.Unlock()
	cl := p.store.Runtime.Client()
	if cl == nil || !cl.Available() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = p.RefreshFromCoreSafe(ctx)
	}()
}
