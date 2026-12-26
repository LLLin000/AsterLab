package nousadapter

import (
	"context"
	"encoding/json"
	"testing"

	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
)

type gallerySelMockBridge struct {
	mockPantryBridge
	galSel []string
}

func (g *gallerySelMockBridge) SelectedGalleryIDs() []string {
	return append([]string(nil), g.galSel...)
}

func TestUIStatePrefersLiveBridgeSelectedGalleryIDs(t *testing.T) {
	vaultDir := t.TempDir()
	bridge := &gallerySelMockBridge{
		galSel: []string{"LP-LIVE-901"},
	}

	h, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
		Bridge:    bridge,
	})
	_ = h

	raw, err := bus.ReadURI(context.Background(), "ui://state", "", 0, 0)
	if err != nil {
		t.Fatalf("read ui://state failed: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("unmarshal ui://state: %v (%s)", err, raw)
	}
	gotList, _ := payload["selected_gallery_ids"].([]any)
	if len(gotList) != 1 || gotList[0] != "LP-LIVE-901" {
		t.Fatalf("expected live selected_gallery_ids=[LP-LIVE-901], got %#v", payload["selected_gallery_ids"])
	}

	// Updating live bridge selection reflects immediately in ui://state.
	bridge.galSel = []string{"LP-LIVE-902"}
	raw2, err := bus.ReadURI(context.Background(), "ui://state", "", 0, 0)
	if err != nil {
		t.Fatalf("read ui://state after update: %v", err)
	}
	if err := json.Unmarshal([]byte(raw2), &payload); err != nil {
		t.Fatalf("unmarshal ui://state 2: %v", err)
	}
	gotList, _ = payload["selected_gallery_ids"].([]any)
	if len(gotList) != 1 || gotList[0] != "LP-LIVE-902" {
		t.Fatalf("expected updated selected_gallery_ids=[LP-LIVE-902], got %#v", payload["selected_gallery_ids"])
	}
}

func TestLiveControllerConfigAndActivePageContext(t *testing.T) {
	vaultDir := t.TempDir()
	store := nousui.NewChatStore()
	ctrl := NewLiveController(DocProvider{
		VaultRoot: func() string { return vaultDir },
		Path:      func() string { return vaultDir + "/exp.asterml" },
	}, store)
	t.Cleanup(func() { _ = ctrl.Close() })

	cfg := ctrl.ControllerConfig()
	if cfg.Host == nil || cfg.VaultRoot != vaultDir {
		t.Fatalf("unexpected ControllerConfig: %+v", cfg)
	}

	wantPage := asternous.ActivePageContext{
		PageKind:        "gallery",
		PageTitle:       "科研图库",
		SelectedURIs:    []string{"gallery://photo/LP-1"},
		SelectedSummary: "已选 1 张图片",
	}
	ctrl.SetActivePageContext(wantPage)
	got := store.ActivePageContext.Peek()
	if got.PageKind != "gallery" || len(got.SelectedURIs) != 1 || got.SelectedURIs[0] != "gallery://photo/LP-1" {
		t.Fatalf("expected ActivePageContext propagated to store, got %+v", got)
	}
}
