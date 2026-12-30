package asterdoc

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func absColorDiff(gotR, gotG, gotB uint8, want style.Color) int {
	dr := int(gotR) - int(want.R)
	dg := int(gotG) - int(want.G)
	db := int(gotB) - int(want.B)
	if dr < 0 {
		dr = -dr
	}
	if dg < 0 {
		dg = -dg
	}
	if db < 0 {
		db = -db
	}
	m := dr
	if dg > m {
		m = dg
	}
	if db > m {
		m = db
	}
	return m
}

func saveTestImagePNG(t *testing.T, img image.Image, outPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outPath, err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create %s: %v", outPath, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", outPath, err)
	}
}

func TestBlockSelectionOverlayNoGreySlabAndLiveSpans(t *testing.T) {
	scratchDir := os.Getenv("ASTERLAB_DUMP_SELECTION_PNG")
	src := strings.Join([]string{
		"---",
		"title: 块选中视觉验收",
		"---",
		"",
		"顶部说明段落",
		"",
		"$$",
		"E = mc^2",
		"$$",
		"",
		"```asterlab",
		"kind: calculator",
		"id: std-curve-sel",
		"schema: 1",
		"title: 标准曲线拟合与反算",
		"mode: standard_curve",
		"```",
		"",
		"| 梯度 | 浓度 | 吸光度 |",
		"| :--- | ---: | ---: |",
		"| S1 | 100 | 1.240 |",
		"| S2 | 50 | 0.652 |",
		"",
		"```asterlab",
		"kind: calculator",
		"id: serial-sel",
		"schema: 1",
		"title: 连续梯度稀释",
		"mode: serial_dilution",
		"inputs:",
		"  start_conc: 10000",
		"  conc_unit: µM",
		"  dilution_factor: 2",
		"  steps_count: 4",
		"  volume_per_step_ul: 200",
		"  include_blank: true",
		"```",
		"",
		"底部收尾段落",
	}, "\n")

	for _, tc := range []struct {
		name string
		dark bool
		file string
	}{
		{name: "light", dark: false, file: "block_selection_light.png"},
		{name: "dark", dark: true, file: "block_selection_dark.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, tt, entry := mountUnifiedNativeDoc(t, src, "", tc.dark, 960, 820)
			st := entry.state
			tok := theme.LightTokens()
			if tc.dark {
				tok = theme.DarkTokens()
			}

			// Insert prose above the blocks to shift byte offsets and verify live blockSpans update.
			shiftPrefix := "新增前置说明文本用于验证动态偏移\n"
			st.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: shiftPrefix})
			tt.Frame()
			tt.Frame()

			buf := st.Buffer.String()
			mods := scanInlineAsterlabModules(buf, v.Doc, entry.docOffset)
			if len(mods) < 2 {
				t.Fatalf("expected 2 asterlab blocks, got %d", len(mods))
			}
			stdMod := mods[0]
			stdKey := fmt.Sprintf("mod-blk:%s:%s:%t", stdMod.Module.Kind, stdMod.Module.ID, tc.dark)
			if got, ok := entry.blockSpans[stdKey]; !ok || got[0] != stdMod.OpenLineStart || got[1] != stdMod.CloseRawEnd {
				t.Fatalf("live blockSpans[%q] = %+v (ok=%v), want [%d,%d)", stdKey, got, ok, stdMod.OpenLineStart, stdMod.CloseRawEnd)
			}

			// Focus and drag-select from above the math block across the standard_curve card.
			mathIdx := strings.Index(buf, "$$")
			afterStdIdx := stdMod.CloseRawEnd + 1
			if mathIdx < 0 || afterStdIdx >= len(buf) {
				t.Fatalf("bad indices math=%d afterStd=%d len=%d", mathIdx, afterStdIdx, len(buf))
			}
			entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
			tt.Frame()

			// Simulate real pointer drag selection across standard_curve (triggers both MyGo paintStandIn and overlay).
			edRect := entry.edEl.Bounds()
			topRect, okT := st.Rect(mathIdx)
			botRect, okB := st.Rect(afterStdIdx)
			if !okT || !okB {
				t.Fatalf("Rect lookup failed: okT=%v okB=%v", okT, okB)
			}
			st.OnInput(editor.InputEvent{Kind: editor.InputPointerDown, Button: 0, Clicks: 1, X: 24, Y: botRect.Y + 4})
			st.OnInput(editor.InputEvent{Kind: editor.InputPointerMove, Button: 0, X: 24, Y: topRect.Y + 4})
			st.Select(afterStdIdx, mathIdx)
			tt.Frame()
			st.OnInput(editor.InputEvent{Kind: editor.InputPointerUp, Button: 0, X: 24, Y: topRect.Y + 4})
			tt.Frame()
			tt.Frame()

			// Capture rendered frame for pixel checks & optional visual review.
			img := tt.Image()
			if img == nil {
				t.Fatalf("tt.Image() returned nil")
			}
			if scratchDir != "" {
				saveTestImagePNG(t, img, filepath.Join(scratchDir, tc.file))
			}

			// Check selected standard_curve block geometry from editor's placed element bounds.
			blkB, found := tt.Find("标准曲线拟合与反算")
			if !found {
				t.Fatalf("could not find standard_curve block element by label")
			}
			t.Logf("theme=%s edRect=%+v blkBounds=%+v dragSel=%+v img=%v", tc.name, edRect, blkB, entry.dragSelSig.Peek(), img.Bounds())

			pxAt := func(im image.Image, x, y int) (uint8, uint8, uint8) {
				r, g, b, _ := im.At(x, y).RGBA()
				return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
			}

			// 1. Left margin strip outside card (where MyGo paintStandIn used to paint 0px grey slab)
			// must equal tok.Canvas!
			leftProbeX := int(edRect.X + 2)
			midProbeY := int(blkB.Y + blkB.H/2)
			if leftProbeX >= 0 && midProbeY >= 0 && leftProbeX < img.Bounds().Dx() && midProbeY < img.Bounds().Dy() {
				r, g, b := pxAt(img, leftProbeX, midProbeY)
				diff := absColorDiff(r, g, b, tok.Canvas)
				if diff > 4 {
					t.Errorf("left stand-in margin leaked non-canvas color at (%d,%d): got RGB(%d,%d,%d) want Canvas RGB(%d,%d,%d) diff=%d",
						leftProbeX, midProbeY, r, g, b,
						tok.Canvas.R, tok.Canvas.G, tok.Canvas.B,
						diff)
				}
			}

			// 2. Top outer padding gap (above haloSpread=3px inside block top Padding(8,0)) must equal tok.Canvas.
			topPadY := int(blkB.Y + 1)
			topPadX := int(blkB.X + blkB.W/2)
			if topPadX >= 0 && topPadY >= 0 && topPadX < img.Bounds().Dx() && topPadY < img.Bounds().Dy() {
				r, g, b := pxAt(img, topPadX, topPadY)
				diff := absColorDiff(r, g, b, tok.Canvas)
				if diff > 4 {
					t.Errorf("top outer block padding leaked non-canvas color at (%d,%d): got RGB(%d,%d,%d) diff=%d",
						topPadX, topPadY, r, g, b, diff)
				}
			}

			// 3. Card interior (far from text) stays clean surface tint, never heavy grey (#C3C3C4).
			cardInX := int(blkB.X + blkB.W - 24)
			cardInY := int(blkB.Y + blkB.H/2)
			if cardInX >= 0 && cardInY >= 0 && cardInX < img.Bounds().Dx() && cardInY < img.Bounds().Dy() {
				r, g, b := pxAt(img, cardInX, cardInY)
				if !tc.dark && (r < 225 || g < 225 || b < 225) {
					t.Errorf("light mode card interior too dark/muddy at (%d,%d): RGB(%d,%d,%d)", cardInX, cardInY, r, g, b)
				}
				if tc.dark && (r > 90 || g > 90 || b > 90) {
					t.Errorf("dark mode card interior washed out at (%d,%d): RGB(%d,%d,%d)", cardInX, cardInY, r, g, b)
				}
			}

			// 4. Clearing selection restores clean unselected state and clears dragSelSig.
			st.Select(0, 0)
			tt.Frame()
			tt.Frame()
			if got := entry.dragSelSig.Peek(); got[0] != 0 {
				t.Errorf("expected dragSelSig cleared after Select(0,0), got %+v", got)
			}
			imgCleared := tt.Image()
			cr, cg, cb := pxAt(imgCleared, leftProbeX, midProbeY)
			if diff := absColorDiff(cr, cg, cb, tok.Canvas); diff > 2 {
				t.Errorf("after clearing selection, margin pixel RGB(%d,%d,%d) differs from Canvas by %d", cr, cg, cb, diff)
			}
		})
	}
}
