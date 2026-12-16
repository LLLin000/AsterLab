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
// When the ONNX bundle or onnxruntime.dll is unavailable, it degrades
// transparently to lexical/keyword ranking with zero errors and zero hidden tools.
type SemanticAdvisor struct {
	mu       sync.RWMutex
	engine   *Engine
	loadErr  error
	toolVecs map[string][]float32
	fallback aci.KeywordAdvisor
}

var _ aci.SemanticAdvisor = (*SemanticAdvisor)(nil)

// OpenDefaultSemanticAdvisor discovers the default NL-Router bundle on disk
// (respecting ASTERLAB_NL_ROUTER_DIR) and initializes an INT8 ONNX advisor.
// Always returns a non-nil SemanticAdvisor (graceful lexical fallback if missing).
func OpenDefaultSemanticAdvisor() *SemanticAdvisor {
	eng, err := OpenDefault()
	return newSemanticAdvisor(eng, err)
}

// OpenSemanticAdvisor loads the NL-Router bundle from bundleDir.
// Always returns a non-nil SemanticAdvisor (graceful lexical fallback if missing).
func OpenSemanticAdvisor(bundleDir string) *SemanticAdvisor {
	eng, err := OpenBundle(bundleDir)
	return newSemanticAdvisor(eng, err)
}

func newSemanticAdvisor(eng *Engine, err error) *SemanticAdvisor {
	sa := &SemanticAdvisor{
		engine:   eng,
		loadErr:  err,
		toolVecs: map[string][]float32{},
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
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.engine != nil
}

func (s *SemanticAdvisor) LoadError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadErr
}

func (s *SemanticAdvisor) Name() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.engine != nil {
		return "nl-router-onnx:" + s.engine.Manifest().ModelVersion
	}
	return "nl-router-fallback-keyword"
}

func (s *SemanticAdvisor) Available() bool {
	return s != nil
}

func (s *SemanticAdvisor) RankTools(ctx context.Context, query string, candidates []aci.ToolRankItem, topK int) []aci.ToolRankItem {
	lex := s.fallback.RankTools(ctx, query, candidates, 0)
	s.mu.RLock()
	eng := s.engine
	tVecs := s.toolVecs
	s.mu.RUnlock()

	if eng == nil || strings.TrimSpace(query) == "" {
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
	lex := s.fallback.LocateObjects(ctx, query, activeSelection, objects, 0)
	s.mu.RLock()
	eng := s.engine
	s.mu.RUnlock()

	if eng == nil || strings.TrimSpace(query) == "" {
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
	return s.fallback.RecommendExamples(ctx, toolName, query, maxExamples)
}
