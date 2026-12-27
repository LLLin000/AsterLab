package plugins

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	asterlink "github.com/LLLin000/AsterLink"
	"github.com/LLLin000/AsterUI/icons/lucide"
	pfplugin "github.com/LLLin000/PaperForge-Desktop/plugin"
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

	mu        sync.Mutex
	refreshed bool
}

// Compile-time interface assertions for all declared capabilities.
var (
	_ pluginsdk.Plugin           = (*PaperForgePlugin)(nil)
	_ pluginsdk.SidebarProvider  = (*PaperForgePlugin)(nil)
	_ pluginsdk.SettingsProvider = (*PaperForgePlugin)(nil)
	_ pluginsdk.SearchProvider   = (*PaperForgePlugin)(nil)
	_ pluginsdk.CommandProvider  = (*PaperForgePlugin)(nil)
	_ pluginsdk.URIHandler       = (*PaperForgePlugin)(nil)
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
		Version:          "0.1.0",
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
	p.searcher = pfplugin.NewSearchProvider(p.store)
	return nil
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

// Enabled reports whether PaperForge is currently installed and active.
func (p *PaperForgePlugin) Enabled() bool {
	return p != nil && p.store != nil && p.store.Installed.Peek()
}

// SetEnabled installs/enables or disables PaperForge cleanly, stopping any running
// `paperforge-core` child process on disable.
func (p *PaperForgePlugin) SetEnabled(enabled bool) error {
	if p == nil || p.store == nil {
		return nil
	}
	if enabled {
		p.store.InstallAndEnable(nil)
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
	if !p.Enabled() {
		return pluginsdk.HealthStatus{
			State:   pluginsdk.HealthDormant,
			Summary: "未启用",
			Detail:  "默认休眠，零后台进程；数据独立存于 ~/.paperforge。",
		}
	}
	if p.store.Runtime == nil {
		return pluginsdk.HealthStatus{
			State:   pluginsdk.HealthReady,
			Summary: "已启用（内置演示库）",
		}
	}
	cl := p.store.Runtime.Client()
	if cl == nil || !cl.Available() {
		return pluginsdk.HealthStatus{
			State:   pluginsdk.HealthMissingBinary,
			Summary: "未找到 paperforge-core",
			Detail:  "可将 paperforge-core 放入 ~/.paperforge/bin 或设置 PAPERFORGE_CORE_BIN 以启用完整 Rust 检索与 Zotero 同步。",
		}
	}
	if cl.Running() {
		return pluginsdk.HealthStatus{
			State:      pluginsdk.HealthReady,
			Summary:    "核心已连接",
			BinaryPath: cl.BinaryPath(),
		}
	}
	return pluginsdk.HealthStatus{
		State:      pluginsdk.HealthReady,
		Summary:    "已就绪（按需启动）",
		BinaryPath: cl.BinaryPath(),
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
		if cfg.Installed {
			p.triggerInitialRefreshAsync()
		} else {
			p.mu.Lock()
			p.refreshed = false
			p.mu.Unlock()
		}
		if onChanged != nil {
			onChanged()
		}
		if p.host != nil {
			p.host.EmitStateChanged()
		}
	})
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
			paperItems = append(paperItems, pluginsdk.SearchResultItem{
				ID:       "paper-" + paper.ID,
				Title:    paper.Title,
				Subtitle: strings.Join(subParts, " · "),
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
					pfplugin.OpenPDFReader(p.store, ev.PaperID, pfplugin.ReaderOpenOptions{
						Page:      max(1, ev.Page),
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
		resp.FooterItems = append(resp.FooterItems, pluginsdk.SearchResultItem{
			ID:       "online-" + q,
			Title:    "联网检索学术库：" + q,
			Subtitle: "通过 Crossref / OpenAlex / PubMed 查找并导入 PaperForge",
			Badge:    "联网",
			Icon:     lucide.Globe(),
			OnActivate: func(_ bool) {
				p.store.CaptureText.Set(q)
				p.store.CaptureOpen.Set(true)
				if p.host != nil {
					_ = p.host.OpenPluginSidebar(PaperForgePluginID)
					p.host.Notify("已将检索词送入 PaperForge 导入通道")
				}
			},
		})
	}

	return resp, nil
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
				if p.store.Runtime != nil {
					if cl := p.store.Runtime.Client(); cl != nil && cl.Available() {
						go func() {
							ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
							defer cancel()
							_, _ = cl.ZoteroSync(ctx, dir, cfg.ZoteroPDFMode, nil)
							_ = p.store.RefreshFromCore(ctx)
						}()
					}
				}
				if p.host != nil {
					p.host.Notify("已触发 Zotero 只读增量同步")
				}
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
	if page < 1 {
		page = 1
	}
	p.store.OpenPaperDetail(paper.ID)
	openOpts := pfplugin.ReaderOpenOptions{
		Page:      page,
		OpenNotes: annotID != "",
	}
	if testing.Testing() {
		p.store.SelectReaderPaper(paper.ID, openOpts)
	} else {
		pfplugin.OpenPDFReader(p.store, paper.ID, openOpts)
	}
	return true, nil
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

// RefreshFromCoreSafe synchronizes Papers, Folders, and Memberships from live
// `paperforge-core`. In production it delegates to pfplugin.Store.RefreshFromCore
// (which marshals signal writes onto mygo.RunOnMain); under `go test` without a
// native event loop it writes the live Rust results directly without blocking.
func (p *PaperForgePlugin) RefreshFromCoreSafe(ctx context.Context) error {
	if p == nil || p.store == nil || p.store.Runtime == nil || !p.Enabled() {
		return nil
	}
	if !testing.Testing() {
		return p.store.RefreshFromCore(ctx)
	}
	cl := p.store.Runtime.Client()
	if cl == nil || !cl.Available() {
		return nil
	}
	papers, err := cl.ListPapers(ctx, pfplugin.ListPapersOptions{Limit: 500})
	if err != nil {
		return err
	}
	tree, err := cl.OrgTree(ctx)
	if err != nil {
		return err
	}
	p.store.Papers.Set(papers)
	p.store.Folders.Set(tree.Folders)
	p.store.Memberships.Set(tree.Memberships)
	return nil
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
