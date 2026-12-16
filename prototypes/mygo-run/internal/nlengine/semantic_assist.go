package nlengine

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/LLLin000/AsterNous/pkg/aci"
)

// SemanticAdvisor bridges AsterLab's offline INT8 ONNX NL-Router encoder
// to AsterNous's strictly non-binding aci.SemanticAdvisor interface (B3).
// When the ONNX bundle or ORT runtime is unavailable, Available() returns false
// so the Harness cleanly falls back to ACIFull without silently substituting
// KeywordAdvisor (explicit keyword mode remains opt-in).
type SemanticAdvisor struct {
	mu           sync.RWMutex
	engine       *Engine
	loadErr      error
	toolVecs     map[string][]float32
	fallback     aci.KeywordAdvisor
	keywordOptIn bool
}

var _ aci.SemanticAdvisor = (*SemanticAdvisor)(nil)

// OpenDefaultSemanticAdvisor discovers the default NL-Router bundle on disk
// (respecting ASTERLAB_NL_ROUTER_DIR) and initializes an INT8 ONNX advisor.
// If the ONNX bundle or ORT library is unavailable, Available() returns false.
func OpenDefaultSemanticAdvisor() *SemanticAdvisor {
	eng, err := OpenDefault()
	return newSemanticAdvisor(eng, err, false)
}

// OpenSemanticAdvisor loads the NL-Router bundle from bundleDir.
// If the ONNX bundle or ORT library is unavailable, Available() returns false.
func OpenSemanticAdvisor(bundleDir string) *SemanticAdvisor {
	eng, err := OpenBundle(bundleDir)
	return newSemanticAdvisor(eng, err, false)
}

// OpenKeywordSemanticAdvisor loads the NL-Router bundle if available and explicitly
// opts in to KeywordAdvisor fallback when ONNX/ORT cannot be loaded.
func OpenKeywordSemanticAdvisor(bundleDir string) *SemanticAdvisor {
	var eng *Engine
	var err error
	if strings.TrimSpace(bundleDir) != "" {
		eng, err = OpenBundle(bundleDir)
	} else {
		eng, err = OpenDefault()
	}
	return newSemanticAdvisor(eng, err, true)
}

func newSemanticAdvisor(eng *Engine, err error, keywordOptIn bool) *SemanticAdvisor {
	sa := &SemanticAdvisor{
		engine:       eng,
		loadErr:      err,
		toolVecs:     map[string][]float32{},
		keywordOptIn: keywordOptIn,
	}
	if eng != nil {
		for _, entry := range aci.ToolCatalog() {
			text := entry.ToolName + " " + strings.Join(entry.Components, " ") + " " + entry.Description + " " + strings.Join(entry.SearchTerms, " ")
			if vec, eerr := eng.Encode("route_desc", text); eerr == nil && len(vec) > 0 {
				sa.toolVecs[entry.ToolName] = vec
			}
		}
	}
	return sa
}

// SetKeywordFallback explicitly enables or disables KeywordAdvisor fallback when ONNX is absent.
func (s *SemanticAdvisor) SetKeywordFallback(enabled bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.keywordOptIn = enabled
	s.mu.Unlock()
}

func (s *SemanticAdvisor) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine != nil {
		err := s.engine.Close()
		s.engine = nil
		return err
	}
	return nil
}

func (s *SemanticAdvisor) ONNXLoaded() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.engine != nil
}

func (s *SemanticAdvisor) LoadError() error {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadErr
}

func (s *SemanticAdvisor) Name() string {
	if s == nil {
		return "nl-router-unavailable"
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.engine != nil {
		return "nl-router-onnx:" + s.engine.Manifest().ModelVersion
	}
	if s.keywordOptIn {
		return "nl-router-keyword"
	}
	return "nl-router-unavailable"
}

func (s *SemanticAdvisor) Available() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.engine != nil || s.keywordOptIn
}

func (s *SemanticAdvisor) RankTools(ctx context.Context, query string, candidates []aci.ToolRankItem, topK int) []aci.ToolRankItem {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	eng := s.engine
	tVecs := s.toolVecs
	kwOptIn := s.keywordOptIn
	s.mu.RUnlock()

	if eng == nil {
		if !kwOptIn {
			return nil
		}
		return s.fallback.RankTools(ctx, query, candidates, topK)
	}

	lex := s.fallback.RankTools(ctx, query, candidates, 0)
	if strings.TrimSpace(query) == "" {
		if topK > 0 && topK < len(lex) {
			return lex[:topK]
		}
		return lex
	}

	qVec, err := eng.Encode("route", query)
	if err != nil || len(qVec) == 0 {
		if topK > 0 && topK < len(lex) {
			return lex[:topK]
		}
		return lex
	}

	maxLex := 1.0
	for _, it := range lex {
		if it.Score > maxLex {
			maxLex = it.Score
		}
	}
	for i := range lex {
		lexNorm := lex[i].Score / maxLex
		cos := 0.0
		if tv, ok := tVecs[lex[i].ToolName]; ok {
			c := float64(CosineSim(qVec, tv))
			if c > 0 {
				cos = c
			}
		}
		lex[i].Score = 0.65*cos + 0.35*lexNorm
		lex[i].Reason = fmt.Sprintf("onnx=%.3f lex=%.2f", cos, lexNorm)
	}
	sort.SliceStable(lex, func(i, j int) bool {
		if lex[i].Score != lex[j].Score {
			return lex[i].Score > lex[j].Score
		}
		return lex[i].ToolName < lex[j].ToolName
	})
	if topK > 0 && topK < len(lex) {
		lex = lex[:topK]
	}
	return lex
}

func (s *SemanticAdvisor) LocateObjects(ctx context.Context, query string, activeSelection string, objects []aci.ObjectLocateHint, topK int) []aci.ObjectLocateHint {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	eng := s.engine
	kwOptIn := s.keywordOptIn
	s.mu.RUnlock()

	if eng == nil {
		if !kwOptIn {
			return nil
		}
		return s.fallback.LocateObjects(ctx, query, activeSelection, objects, topK)
	}

	lex := s.fallback.LocateObjects(ctx, query, activeSelection, objects, 0)
	if strings.TrimSpace(query) == "" {
		if topK > 0 && topK < len(lex) {
			return lex[:topK]
		}
		return lex
	}
	qVec, err := eng.Encode("route", query)
	if err != nil || len(qVec) == 0 {
		if topK > 0 && topK < len(lex) {
			return lex[:topK]
		}
		return lex
	}

	for i := range lex {
		objText := strings.TrimSpace(lex[i].Kind + " " + lex[i].Title + " " + lex[i].ObjectID)
		if ov, oerr := eng.Encode("route_desc", objText); oerr == nil && len(ov) > 0 {
			if c := float64(CosineSim(qVec, ov)); c > 0 {
				lex[i].Score += 0.5 * c
				if lex[i].Reason != "" {
					lex[i].Reason += "+"
				}
				lex[i].Reason += fmt.Sprintf("onnx=%.2f", c)
			}
		}
	}
	sort.SliceStable(lex, func(i, j int) bool {
		if lex[i].Score != lex[j].Score {
			return lex[i].Score > lex[j].Score
		}
		return lex[i].ObjectID < lex[j].ObjectID
	})
	if topK > 0 && topK < len(lex) {
		lex = lex[:topK]
	}
	return lex
}

func (s *SemanticAdvisor) RecommendExamples(ctx context.Context, toolName string, query string, maxExamples int) []string {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	available := s.engine != nil || s.keywordOptIn
	s.mu.RUnlock()
	if !available {
		return nil
	}
	return s.fallback.RecommendExamples(ctx, toolName, query, maxExamples)
}
