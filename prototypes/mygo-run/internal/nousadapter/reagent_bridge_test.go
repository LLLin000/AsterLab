package nousadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/source"
	nousui "github.com/LLLin000/AsterNous/ui"
)

const mockVendorProductHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <title>TB Green Premix Ex Taq II - RR820A | Takara</title>
  <meta property="og:title" content="TB Green Premix Ex Taq II">
  <script type="application/ld+json">
  {
    "@context": "https://schema.org",
    "@type": "Product",
    "name": "TB Green Premix Ex Taq II (Tli RNaseH Plus)",
    "sku": "RR820A",
    "brand": { "@type": "Brand", "name": "Takara" }
  }
  </script>
</head>
<body>
  <h1>TB Green Premix Ex Taq II</h1>
  <p>货号: RR820A</p>
  <p>CAS: 67-68-5</p>
  <p>规格: 1 mL</p>
  <p>储存条件: -20°C 避光保存</p>
  <p>有效期: 12个月</p>
  <p>分子量: 78.13 g/mol</p>
</body>
</html>`

const mockPlainArticleHTML = `<!DOCTYPE html>
<html>
<head><title>Lab Safety Overview</title></head>
<body><h1>Lab Safety Overview</h1><p>Always wear protective eyewear and follow institutional SOPs.</p></body>
</html>`

// newReagentBridgeMockLLM serves a minimal OpenAI-compatible SSE stream.
// Each call to queue(uri) schedules one tool-call turn reading that URI and
// capturing the tool result sent back on the follow-up LLM request.
func newReagentBridgeMockLLM(t *testing.T) (*httptest.Server, func(uri string), func() string) {
	t.Helper()
	var mu sync.Mutex
	var pendingURI string
	var callIdx int
	var captured string

	queue := func(uri string) {
		mu.Lock()
		pendingURI = uri
		captured = ""
		mu.Unlock()
	}
	getCaptured := func() string {
		mu.Lock()
		defer mu.Unlock()
		return captured
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		uri := pendingURI
		pendingURI = ""
		idx := callIdx
		callIdx++
		if uri == "" {
			captured = string(body)
		}
		mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		if uri != "" {
			args, _ := json.Marshal(map[string]any{"uri": uri})
			chunk := map[string]any{
				"choices": []map[string]any{{
					"delta": map[string]any{
						"role": "assistant",
						"tool_calls": []map[string]any{{
							"index": 0,
							"id":    fmt.Sprintf("tc_reagent_%d", idx),
							"type":  "function",
							"function": map[string]any{
								"name":      "read",
								"arguments": string(args),
							},
						}},
					},
				}},
			}
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n",
				`{"choices":[{"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":40,"completion_tokens":15,"total_tokens":55}}`)
			if fl != nil {
				fl.Flush()
			}
			return
		}
		chunk := map[string]any{
			"choices": []map[string]any{{
				"delta": map[string]any{"role": "assistant", "content": "Done reading reagent profile."},
			}},
		}
		b, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n",
			`{"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":60,"completion_tokens":10,"total_tokens":70}}`)
		if fl != nil {
			fl.Flush()
		}
	}))
	t.Cleanup(srv.Close)
	return srv, queue, getCaptured
}

func TestReagentBridge_SharedCacheOfflineAndWebEnrichment(t *testing.T) {
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "exp.asterml")
	if err := os.WriteFile(docPath, []byte("---\nasterml: \"2.1\"\nkind: experiment\nid: exp-reagent\ntitle: Reagent Bridge Test\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var vendorHits atomic.Int32
	var pubchemHits atomic.Int32
	largeVendorHTML := strings.Replace(mockVendorProductHTML, "</body>",
		"<p>"+strings.Repeat("protocol notes for reagent validation ", 350)+"</p></body>", 1)

	vendorSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vendorHits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/product/RR820A":
			_, _ = io.WriteString(w, largeVendorHTML)
		case "/product/uncached":
			_, _ = io.WriteString(w, mockVendorProductHTML)
		case "/article/safety":
			_, _ = io.WriteString(w, mockPlainArticleHTML)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(vendorSrv.Close)

	pubchemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pubchemHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"PropertyTable":{"Properties":[{"CID":679,"MolecularFormula":"C2H6OS","MolecularWeight":"78.13"}]}}`)
	}))
	t.Cleanup(pubchemSrv.Close)

	cachePath := filepath.Join(vaultDir, ".asterlab", "cache", "reagent_lookup.json")
	sharedRouter := source.NewRouter(source.RouterConfig{
		VaultRoot:       vaultDir,
		AllowPrivateIPs: true,
		PubChemBase:     pubchemSrv.URL,
	})
	sharedSvc := source.NewReagentLookupService(source.ReagentLookupConfig{
		Router:          sharedRouter,
		CachePath:       cachePath,
		CacheTTL:        30 * 24 * time.Hour,
		MinHostInterval: 1 * time.Millisecond,
		Mode:            source.LookupModeManual,
	})

	vendorURL := vendorSrv.URL + "/product/RR820A"
	uncachedURL := vendorSrv.URL + "/product/uncached"
	reagentURI := "reagent://" + vendorURL

	// (a) Wire shared ReagentLookupService through LiveControllerOptions -> nousui.ControllerConfig -> Session Router.
	llmSrv, queueRead, getCaptured := newReagentBridgeMockLLM(t)
	prov := DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { b, _ := os.ReadFile(docPath); return string(b) },
		VaultRoot: func() string { return vaultDir },
	}
	store := nousui.NewChatStore()
	store.SetAPIKey("sk-test-offline")
	ctrl := NewLiveControllerWithOptions(prov, store, func(f func()) { f() }, LiveControllerOptions{
		ACIMode:       asternous.ACIUnified,
		ReagentLookup: sharedSvc,
	})
	t.Cleanup(func() { _ = ctrl.Close() })

	st := store.Settings.Peek()
	st.Dialect = asternous.DialectOpenAI
	st.BaseURL = llmSrv.URL
	st.ModelID = "gpt-test"
	if err := ctrl.SaveSettings(st); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	queueRead(reagentURI)
	ctrl.Send("请查询该试剂档案")
	ctrl.Wait()

	turn1 := getCaptured()
	if got := vendorHits.Load(); got != 1 {
		t.Fatalf("expected 1 mock vendor HTTP hit from Harness read(reagent://...), got %d", got)
	}
	if !strings.Contains(turn1, `"kind":"reagent_profile"`) && !strings.Contains(turn1, `\"kind\":\"reagent_profile\"`) {
		t.Fatalf("expected reagent_profile record in harness tool response, got: %s", turn1)
	}
	if !strings.Contains(turn1, "RR820A") {
		t.Fatalf("expected CatalogNo RR820A in harness tool response, got: %s", turn1)
	}
	if !strings.Contains(turn1, "CatalogNo:") && !strings.Contains(turn1, "StorageTemp:") {
		t.Fatalf("expected structured summary fields in harness excerpt, got: %s", turn1)
	}

	// Verify Vault cache file was populated.
	cacheBytes, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected shared vault cache file %s to exist: %v", cachePath, err)
	}
	if !strings.Contains(string(cacheBytes), "RR820A") {
		t.Fatalf("expected RR820A persisted in %s, got: %s", cachePath, string(cacheBytes))
	}

	// (b) UI path (sharedSvc.Lookup) hits the exact same cache (FromCache == true, HTTP hits stay 1).
	uiProfile, err := sharedSvc.Lookup(context.Background(), vendorURL)
	if err != nil {
		t.Fatalf("sharedSvc.Lookup cached: %v", err)
	}
	if !uiProfile.FromCache {
		t.Fatalf("expected UI sharedSvc.Lookup to hit cache populated by Harness")
	}
	if uiProfile.CatalogNo != "RR820A" || uiProfile.StorageTemp != "-20°C" {
		t.Fatalf("unexpected cached profile: %+v", uiProfile)
	}
	if got := vendorHits.Load(); got != 1 {
		t.Fatalf("expected vendor HTTP hit count to remain 1 after cache hit, got %d", got)
	}

	// (c) Flipping sharedSvc to LookupModeOffline blocks BOTH UI Lookup and live Harness read("reagent://...") immediately.
	sharedSvc.SetMode(source.LookupModeOffline)
	beforeVendorHits := vendorHits.Load()
	beforePubChemHits := pubchemHits.Load()

	uiOffline, err := sharedSvc.Lookup(context.Background(), uncachedURL)
	if err != nil {
		t.Fatalf("sharedSvc.Lookup offline: %v", err)
	}
	if !strings.Contains(uiOffline.Notice, "离线") {
		t.Fatalf("expected offline notice from UI Lookup, got %+v", uiOffline)
	}

	queueRead("reagent://" + uncachedURL)
	ctrl.Send("离线查询未缓存链接")
	ctrl.Wait()
	turn2 := getCaptured()
	if !strings.Contains(turn2, "离线") {
		t.Fatalf("expected offline notice from live Harness read(reagent://...), got: %s", turn2)
	}

	// Also verify uncached CAS query through live Harness does not hit PubChem in offline mode.
	queueRead("reagent://67-68-5")
	ctrl.Send("离线查询 DMSO CAS")
	ctrl.Wait()
	if got := vendorHits.Load(); got != beforeVendorHits {
		t.Fatalf("offline mode leaked %d vendor HTTP requests", got-beforeVendorHits)
	}
	if got := pubchemHits.Load(); got != beforePubChemHits {
		t.Fatalf("offline mode leaked %d PubChem HTTP requests", got-beforePubChemHits)
	}

	// Confirm live SetReagentLookup swap on active controller takes effect immediately.
	vault2Dir := t.TempDir()
	svc2 := source.NewReagentLookupService(source.ReagentLookupConfig{
		Router:    sharedRouter,
		CachePath: filepath.Join(vault2Dir, ".asterlab", "cache", "reagent_lookup.json"),
		Mode:      source.LookupModeOffline,
	})
	ctrl.SetReagentLookup(svc2)
	queueRead("reagent://" + vendorURL)
	ctrl.Send("切换 Vault 后查询旧缓存链接")
	ctrl.Wait()
	if got := vendorHits.Load(); got != beforeVendorHits {
		t.Fatalf("offline mode after SetReagentLookup leaked %d vendor HTTP requests", got-beforeVendorHits)
	}

	// (d) Harness read("http://...") on vendor HTML attaches Metadata.Extra["reagent_profile"]
	// and preserves the prepended [Reagent Profile] summary in Excerpt even when spilled (>8 KB).
	webRec, err := sharedRouter.Read(context.Background(), vendorURL)
	if err != nil {
		t.Fatalf("sharedRouter.Read vendor web URL: %v", err)
	}
	if !webRec.Truncated {
		t.Fatalf("expected large vendor page (>8KB) to exercise spill path")
	}
	if _, ok := webRec.Metadata.Extra["reagent_profile"].(source.ReagentProfile); !ok {
		t.Fatalf("expected Metadata.Extra[reagent_profile] on vendor HTML, got %#v", webRec.Metadata.Extra["reagent_profile"])
	}
	if !strings.HasPrefix(webRec.Excerpt, "[Reagent Profile]\n") {
		t.Fatalf("expected Excerpt to start with [Reagent Profile], got: %q", webRec.Excerpt)
	}
	if !strings.Contains(webRec.Excerpt, "RR820A") || !strings.Contains(webRec.Excerpt, "-20°C") {
		t.Fatalf("expected key reagent fields in Excerpt summary, got: %q", webRec.Excerpt)
	}

	// Non-reagent article must NOT get reagent_profile attached.
	plainRec, err := sharedRouter.Read(context.Background(), vendorSrv.URL+"/article/safety")
	if err != nil {
		t.Fatalf("sharedRouter.Read plain article: %v", err)
	}
	if _, exists := plainRec.Metadata.Extra["reagent_profile"]; exists {
		t.Fatalf("did not expect reagent_profile on plain non-reagent article")
	}
	if strings.Contains(plainRec.Excerpt, "[Reagent Profile]") {
		t.Fatalf("did not expect [Reagent Profile] block on plain non-reagent article")
	}
}
