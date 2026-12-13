package shell

import (
	"fmt"
	"os"
	"path/filepath"

	"asterlab-mygo-prototype/internal/nousadapter"

	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/egoist/mygo/ui"
)

// nousDocProvider builds the live accessor over the active document. All
// closures re-read shell state per call, so the cached controller/host stay
// valid across tab switches and vault changes.
func (s *Shell) nousDocProvider() nousadapter.DocProvider {
	return nousadapter.DocProvider{
		Path: func() string {
			tab := s.ActiveTab()
			rel := ""
			if tab != nil {
				rel = tab.FilePath
			}
			if rel == "" {
				rel = s.CurrentDocRelPath
			}
			if rel == "" || filepath.IsAbs(rel) {
				return rel
			}
			if root := s.VaultPathInput; root != "" {
				return filepath.Join(root, rel)
			}
			return rel
		},
		Source: func() string {
			if s.NousDocSource != nil {
				return s.NousDocSource()
			}
			p := s.nousDocProviderPath()
			if p == "" {
				return ""
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return ""
			}
			return string(b)
		},
		Dirty: func() bool { return s.NousDocDirty != nil && s.NousDocDirty() },
		ModeLab: func() bool {
			tab := s.ActiveTab()
			return tab != nil && tab.Mode == ModeLab
		},
		VaultRoot: func() string { return s.VaultPathInput },
		OnCommitted: func(newSource string) {
			if s.OnNousCommitted != nil {
				s.OnNousCommitted(newSource)
			}
			s.Invalidate()
		},
		CalendarEvents: func() []nousadapter.CalendarEntry {
			out := make([]nousadapter.CalendarEntry, 0, len(s.CalendarEvents))
			for _, ev := range s.CalendarEvents {
				out = append(out, nousadapter.CalendarEntry{
					ID:         ev.ID,
					Domain:     string(ev.Domain),
					Kind:       string(ev.Kind),
					DateYMD:    ev.DateYMD,
					Title:      ev.Title,
					Subtitle:   ev.Subtitle,
					Severity:   string(ev.Severity),
					SourceID:   ev.SourceID,
					SourceType: ev.SourceType,
					Done:       ev.Done,
				})
			}
			return out
		},
		PantryItems: func() []nousadapter.PantryEntry {
			out := make([]nousadapter.PantryEntry, 0, len(s.PantryItems))
			for _, it := range s.PantryItems {
				out = append(out, nousadapter.PantryEntry{
					ID:            it.ID,
					Name:          it.Name,
					Location:      it.Location,
					Status:        it.Status,
					ExpiresOn:     it.ExpiresOn,
					LotNumber:     it.LotNumber,
					CatalogNumber: it.CatalogNumber,
				})
			}
			return out
		},
		MatchedReagents: func() []nousadapter.PantryEntry {
			out := make([]nousadapter.PantryEntry, 0, len(s.CurrentMatchedReagents))
			for _, it := range s.CurrentMatchedReagents {
				out = append(out, nousadapter.PantryEntry{
					ID:        it.ID,
					Name:      it.Name,
					Location:  it.Location,
					Status:    it.Status,
					ExpiresOn: it.ExpiresOn,
				})
			}
			return out
		},
		ActiveTimers: func() []nousadapter.TimerEntry {
			out := make([]nousadapter.TimerEntry, 0, len(s.ActiveTimers)+len(s.VaultTimers)+1)
			for _, t := range s.ActiveTimers {
				rem := 0
				if t.RemainingS != nil {
					rem = int(*t.RemainingS)
				}
				out = append(out, nousadapter.TimerEntry{
					Source:       "run",
					ID:           t.TimerID,
					Title:        fmt.Sprintf("%s (%s)", t.RunTitle, t.TaskKey),
					Status:       t.Status,
					Mode:         t.Mode,
					ElapsedSec:   int(t.ElapsedS),
					RemainingSec: rem,
				})
			}
			for _, t := range s.VaultTimers {
				rem := t.PlannedSec - t.ElapsedSec
				if rem < 0 {
					rem = 0
				}
				out = append(out, nousadapter.TimerEntry{
					Source:       "vault",
					ID:           t.TimerID,
					Title:        fmt.Sprintf("%s · %s", t.DocTitle, t.Title),
					Status:       t.Status,
					Mode:         t.Mode,
					ElapsedSec:   t.ElapsedSec,
					RemainingSec: rem,
					RelPath:      t.RelPath,
				})
			}
			if s.BenchTimer.Initialized && (s.BenchTimer.Running || s.BenchTimer.RemainingSec > 0) {
				status := "paused"
				if s.BenchTimer.Running {
					status = "running"
				}
				out = append(out, nousadapter.TimerEntry{
					Source:       "bench",
					ID:           "bench-timer",
					Title:        "Bench Countdown",
					Status:       status,
					Mode:         "countdown",
					ElapsedSec:   s.BenchTimer.TotalSec - s.BenchTimer.RemainingSec,
					RemainingSec: s.BenchTimer.RemainingSec,
				})
			}
			return out
		},
		VaultFiles: func() []nousadapter.VaultFileEntry {
			out := make([]nousadapter.VaultFileEntry, 0, len(s.VaultFiles))
			for _, f := range s.VaultFiles {
				if f.IsTemplate || f.IsAsset {
					continue
				}
				title := f.Title
				if title == "" {
					title = f.Name
				}
				out = append(out, nousadapter.VaultFileEntry{
					RelPath: f.RelPath,
					Title:   title,
					Folder:  f.Folder,
					Date:    f.Date,
				})
			}
			return out
		},
	}
}

func (s *Shell) nousDocProviderPath() string { return s.nousDocProvider().Path() }

func (s *Shell) ensureNousStore() *nousui.ChatStore {
	s.ensureNous()
	return s.nousStore
}

// ensureNous lazily creates the AsterNous store/controller pair.
func (s *Shell) ensureNous() *nousadapter.LiveController {
	if s.nousStore == nil {
		s.nousStore = nousui.NewChatStore()
	}
	if s.nousCtrl == nil {
		s.nousCtrl = nousadapter.NewLiveController(s.nousDocProvider(), s.nousStore)
	}
	return s.nousCtrl
}

func (s *Shell) ensureNousOpen() *ui.Signal[bool] {
	if s.nousOpen == nil {
		s.nousOpen = ui.NewSignal(false)
	}
	return s.nousOpen
}

func (s *Shell) renderDockedAsterNous() {
	ctrl := s.ensureNous()
	nousui.RenderChat(s.ensureNousStore(), nousui.ChatCallbacks{
		OnSend:    ctrl.Send,
		OnApprove: ctrl.Approve,
		StaticOrb: s.nousStaticOrb,
	})
}

func (s *Shell) renderFloatingAsterNous() {
	if s.RightOpen && s.RightTab == 3 {
		return
	}
	ctrl := s.ensureNous()
	docLabel := ""
	if tab := s.ActiveTab(); tab != nil && tab.Title != "" {
		docLabel = tab.Title
	}
	nousui.RenderFloatingAssistant(s.ensureNousStore(), nousui.FloatingOptions{
		Open:        s.ensureNousOpen(),
		DocLabel:    docLabel,
		StaticOrb:   s.nousStaticOrb,
		RightOffset: 58,
		Callbacks: nousui.ChatCallbacks{
			OnSend:    ctrl.Send,
			OnApprove: ctrl.Approve,
			StaticOrb: s.nousStaticOrb,
		},
	})
}
