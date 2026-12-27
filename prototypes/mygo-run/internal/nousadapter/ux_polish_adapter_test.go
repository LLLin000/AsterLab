package nousadapter

import (
	"context"
	"testing"

	"github.com/LLLin000/AsterNous/pkg/host"
)

type gallerySelectCapableBridge struct {
	gallerySelMockBridge
	selectCalls int
	lastAdd     bool
}

func (g *gallerySelectCapableBridge) SelectGalleryIDs(ids []string, add bool) error {
	g.selectCalls++
	g.lastAdd = add
	if add {
		g.galSel = append(g.galSel, ids...)
	} else {
		g.galSel = append([]string(nil), ids...)
	}
	return nil
}

func TestUXPolish_UISelectGalleryHitsLiveBridge(t *testing.T) {
	vaultDir := t.TempDir()
	bridge := &gallerySelectCapableBridge{}

	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
		Bridge:    bridge,
	})

	prep, err := bus.PrepareWorkspaceAction(context.Background(), host.ActionRequest{
		Action: "ui.select",
		Target: "gallery://photo/LP-2026-888",
		Params: map[string]any{"ids": []string{"LP-2026-888"}, "mode": "replace"},
	})
	if err != nil {
		t.Fatalf("PrepareWorkspaceAction(ui.select gallery) failed: %v", err)
	}
	if _, err := bus.CommitWorkspaceAction(context.Background(), prep); err != nil {
		t.Fatalf("CommitWorkspaceAction(ui.select gallery) failed: %v", err)
	}
	if bridge.selectCalls != 1 || len(bridge.galSel) != 1 || bridge.galSel[0] != "LP-2026-888" {
		t.Fatalf("expected live GallerySelectionBridge updated, calls=%d sel=%v", bridge.selectCalls, bridge.galSel)
	}
}

func TestUXPolish_CfgSetAcceptsModernPresetsAndDensity(t *testing.T) {
	vaultDir := t.TempDir()
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
	})

	for _, preset := range []string{"paper", "warm", "amber", "zinc", "darkroom", "aurora"} {
		prep, err := bus.PrepareWorkspaceAction(context.Background(), host.ActionRequest{
			Action: "cfg.set",
			Target: "cfg://prefs/theme_preset",
			Params: map[string]any{"key": "theme_preset", "value": preset},
		})
		if err != nil {
			t.Fatalf("PrepareWorkspaceAction(theme_preset=%q): %v", preset, err)
		}
		if _, err := bus.CommitWorkspaceAction(context.Background(), prep); err != nil {
			t.Fatalf("CommitWorkspaceAction(theme_preset=%q): %v", preset, err)
		}
	}

	for _, density := range []string{"compact", "default", "comfortable"} {
		prep, err := bus.PrepareWorkspaceAction(context.Background(), host.ActionRequest{
			Action: "cfg.set",
			Target: "cfg://prefs/density",
			Params: map[string]any{"key": "density", "value": density},
		})
		if err != nil {
			t.Fatalf("PrepareWorkspaceAction(density=%q): %v", density, err)
		}
		if _, err := bus.CommitWorkspaceAction(context.Background(), prep); err != nil {
			t.Fatalf("CommitWorkspaceAction(density=%q): %v", density, err)
		}
	}
}
