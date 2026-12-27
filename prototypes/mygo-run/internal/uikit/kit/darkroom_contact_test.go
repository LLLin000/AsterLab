package kit

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestElevationDarkSpecularRimAndNoLiquidGlass(t *testing.T) {
	for _, glass := range []bool{true, false} {
		tok := theme.TokensFor(theme.PresetPaper, true, glass)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.DarkTheme())
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(float32(tok.Spacing12)), s.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, lvl := range []Elevation{ElevationCard, ElevationFloating, ElevationModal} {
					box := ui.Box().Style(s.Width(120), s.Height(48))
					ApplyElevation(box, tok, lvl)
					box.Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("elev").Style(s.TextColor(tok.Text))
					})
				}
			})
		}, 320, 260)
		tt.Frame()
		if !tt.HasText("elev") {
			t.Fatalf("expected elevation tiles to render (glass=%v)", glass)
		}
	}
	if got := theme.ConcentricRadius(14, 4); got != 10 {
		t.Fatalf("expected ConcentricRadius(14,4)=10, got %.1f", got)
	}
	if got := theme.ConcentricRadius(12, 4); got != 8 {
		t.Fatalf("expected ConcentricRadius(12,4)=8, got %.1f", got)
	}
}

func TestDarkroomLightboxChromeZoomAndSwipeDismiss(t *testing.T) {
	open := true
	st := DarkroomLightboxState{Zoom: 1.0}
	actionFired := false

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			DarkroomLightbox(tok, &open, &st, DarkroomLightboxProps{
				Key:         "test-lb",
				Title:       "HUVEC 共定位成像",
				FormatBadge: "DNG",
				MetaSummary: "ISO 400 · 1/125 s · 5600K",
				Caption:     "孔 A1 · 10 uM",
				Actions: []DarkroomLightboxAction{
					{ID: "ins", Label: "插入实验", Primary: true, OnClick: func() { actionFired = true }},
				},
			})
		})
	}, 402, 874)

	tt.Frame()
	if !tt.HasText("HUVEC 共定位成像") || !tt.HasText("100%") || !tt.HasText("插入实验") {
		t.Fatalf("expected lightbox title, zoom pill and action visible, texts=%v", tt.Texts())
	}

	// Click footer action
	if err := tt.Click("插入实验"); err != nil {
		t.Fatalf("click footer action: %v", err)
	}
	tt.Frame()
	if !actionFired {
		t.Fatalf("expected footer action callback to fire")
	}

	// Single tap on canvas toggles ChromeHidden
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !st.ChromeHidden {
		t.Fatalf("expected single tap on canvas to hide chrome")
	}
	// Tap again restores chrome
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if st.ChromeHidden {
		t.Fatalf("expected second tap on canvas to restore chrome")
	}

	// Double-click toggles 1.0x <-> 2.0x zoom
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(40 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Frame()
	if st.Zoom != 2.0 {
		t.Fatalf("expected double-click to zoom to 2.0x, got %.2f", st.Zoom)
	}

	// Double-click again (after double-click window resets) resets back to 1.0x
	tt.Advance(600 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Advance(40 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 201, Y: 420})
	tt.Frame()
	if st.Zoom != 1.0 {
		t.Fatalf("expected second double-click to reset zoom to 1.0x, got %.2f", st.Zoom)
	}

	// Vertical swipe down past dismiss threshold closes *open = false
	tt.Press(ui.Point{X: 201, Y: 300}, 0)
	tt.MoveTo(ui.Point{X: 201, Y: 360})
	tt.Frame()
	tt.MoveTo(ui.Point{X: 201, Y: 480})
	tt.Frame()
	tt.Release(ui.Point{X: 201, Y: 480})
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if open {
		t.Fatalf("expected vertical swipe-down release past threshold to close lightbox, dragOffset=%+v", st.DragOffset)
	}
}

func TestContactSheetGridBatchesBadgesSelectionAndDarkroom(t *testing.T) {
	selected := map[string]bool{"item-1": true}
	var clickedID string
	var batchActionFired bool

	batches := []ContactSheetBatch{
		{
			ID:          "b1",
			Title:       "2026-11-27 · B20261127-01",
			ActionLabel: "选择本批",
			OnAction:    func() { batchActionFired = true },
			Items: []ContactSheetItem{
				{ID: "item-1", Title: "样本 A1", FormatBadge: "DNG", RoleBadge: "A1"},
				{ID: "item-2", Title: "样本 A2", FormatBadge: "RAW+JPG", RoleBadge: "A2"},
			},
		},
	}

	for _, darkroom := range []bool{true, false} {
		clickedID = ""
		batchActionFired = false
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ContactSheetGrid(tok, batches, ContactSheetOptions{
				Darkroom:    darkroom,
				SelectedIDs: selected,
				SelectionOn: true,
				OnItemClick: func(it ContactSheetItem) {
					clickedID = it.ID
				},
			})
		}, 402, 600)
		tt.Frame()

		if !tt.HasText("2026-11-27 · B20261127-01") || !tt.HasText("2 张") {
			t.Fatalf("expected batch header & tnum count (darkroom=%v), texts=%v", darkroom, tt.Texts())
		}
		if !tt.HasText("A1 · DNG") || !tt.HasText("A2 · RAW+JPG") {
			t.Fatalf("expected corner role/format badges (darkroom=%v), texts=%v", darkroom, tt.Texts())
		}
		if err := tt.Click("选择本批"); err != nil {
			t.Fatalf("click batch action (darkroom=%v): %v", darkroom, err)
		}
		tt.Frame()
		if !batchActionFired {
			t.Fatalf("expected batch action to fire (darkroom=%v)", darkroom)
		}
		if err := tt.Click("样本 A2"); err != nil {
			t.Fatalf("click item-2 (darkroom=%v): %v", darkroom, err)
		}
		tt.Frame()
		if clickedID != "item-2" {
			t.Fatalf("expected OnItemClick item-2, got %q (darkroom=%v)", clickedID, darkroom)
		}
	}
}

func TestContactSheetGridContainFitAndCaptions(t *testing.T) {
	// Build a 3:1 wide multi-panel figure: left third red, middle third green, right third blue.
	// With ui.Contain, all three panels must remain visible (no square center-crop losing red/blue).
	wideImg := makeThreePanelTestImage(t, 600, 200)

	batches := []ContactSheetBatch{
		{
			ID:    "fig-batch",
			Title: "2026-12-27 · HydroGel-Figures",
			Items: []ContactSheetItem{
				{
					ID:         "fig-1",
					Title:      "Fig1_Material_and_NIR_Release.png",
					Caption:    "Fig1_Material_and_NIR_Release.png",
					ContainFit: true,
					Image:      wideImg,
				},
				{
					ID:         "fig-2",
					Title:      "Fig2_Biofilm_Eradication_Summary.png",
					ContainFit: true,
					Image:      wideImg,
				},
			},
		},
	}

	for _, darkroom := range []bool{false, true} {
		clicked := ""
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ContactSheetGrid(tok, batches, ContactSheetOptions{
				Darkroom:     darkroom,
				Columns:      2,
				ContainFit:   true,
				ShowCaptions: true,
				OnItemClick: func(it ContactSheetItem) {
					clicked = it.ID
				},
			})
		}, 680, 420)
		tt.Frame()

		if !tt.HasText("Fig1_Material_and_NIR_Release.png") {
			t.Fatalf("expected Fig1 filename caption visible (darkroom=%v), texts=%v", darkroom, tt.Texts())
		}
		if !tt.HasText("Fig2_Biofilm_Eradication_Summary.png") {
			t.Fatalf("expected Fig2 filename caption visible (darkroom=%v), texts=%v", darkroom, tt.Texts())
		}

		// Pixel check on Fig1 tile: left panel must be red-dominant, center green-dominant, right blue-dominant.
		rect, ok := tt.Find("Fig1_Material_and_NIR_Release.png")
		if !ok || rect.W < 80 || rect.H < 60 {
			t.Fatalf("expected Fig1 tile bounds (darkroom=%v), got ok=%v rect=%+v", darkroom, ok, rect)
		}
		shot := tt.Image()
		// Thumbnail area sits in the top ~78% of the card; sample at vertical middle of the 4:3 thumbnail.
		thumbH := rect.W * 0.75
		midY := int(rect.Y + thumbH*0.5)
		leftX := int(rect.X + rect.W*0.18)
		midX := int(rect.X + rect.W*0.50)
		rightX := int(rect.X + rect.W*0.82)

		assertDominantChannel := func(name string, x, y int, want string) {
			t.Helper()
			r, g, b, _ := shot.At(x, y).RGBA()
			r8, g8, b8 := int(r>>8), int(g>>8), int(b>>8)
			switch want {
			case "red":
				if r8-g8 < 70 || r8-b8 < 70 {
					t.Fatalf("darkroom=%v %s (%d,%d) expected red panel visible via ContainFit, got rgb=(%d,%d,%d)", darkroom, name, x, y, r8, g8, b8)
				}
			case "green":
				if g8-r8 < 50 || g8-b8 < 40 {
					t.Fatalf("darkroom=%v %s (%d,%d) expected green panel visible via ContainFit, got rgb=(%d,%d,%d)", darkroom, name, x, y, r8, g8, b8)
				}
			case "blue":
				if b8-r8 < 70 || b8-g8 < 40 {
					t.Fatalf("darkroom=%v %s (%d,%d) expected blue panel visible via ContainFit, got rgb=(%d,%d,%d)", darkroom, name, x, y, r8, g8, b8)
				}
			}
		}
		assertDominantChannel("left-panel", leftX, midY, "red")
		assertDominantChannel("center-panel", midX, midY, "green")
		assertDominantChannel("right-panel", rightX, midY, "blue")

		if err := tt.Click("Fig2_Biofilm_Eradication_Summary.png"); err != nil {
			t.Fatalf("click Fig2 tile (darkroom=%v): %v", darkroom, err)
		}
		tt.Frame()
		if clicked != "fig-2" {
			t.Fatalf("expected clicked=fig-2 (darkroom=%v), got %q", darkroom, clicked)
		}
	}
}

func TestDarkroomLightboxFormatBadgeSingleInstance(t *testing.T) {
	open := true
	st := DarkroomLightboxState{Zoom: 1.0}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			DarkroomLightbox(tok, &open, &st, DarkroomLightboxProps{
				Key:         "single-badge-lb",
				Title:       "Fig4_Immunomodulation_and_Biosafety.png",
				FormatBadge: "PNG",
				MetaSummary: "3600 × 2700 · 01-HydroGel/figures",
				Caption:     "Fig4_Immunomodulation_and_Biosafety.png",
			})
		})
	}, 960, 640)
	tt.Frame()

	pngCount := 0
	for _, txt := range tt.Texts() {
		if txt == "PNG" {
			pngCount++
		}
	}
	if pngCount != 1 {
		t.Fatalf("expected FormatBadge 'PNG' rendered exactly once (top bar only), got %d occurrences, texts=%v", pngCount, tt.Texts())
	}
	if !tt.HasText("3600 × 2700 · 01-HydroGel/figures · 100%") {
		t.Fatalf("expected honest MetaSummary + zoom in footer, texts=%v", tt.Texts())
	}
}

func TestDarkroomLightboxReactiveZoomShortcutsAndPanReset(t *testing.T) {
	open := true
	st := DarkroomLightboxState{Zoom: 1.0}
	var renderedZooms []float32

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			DarkroomLightbox(tok, &open, &st, DarkroomLightboxProps{
				Key:          "reactive-zoom-lb",
				Title:        "Fig2_Zoom_Test.png",
				HeroMatchKey: "fig2-zoom",
				FormatBadge:  "PNG",
				RenderImage: func(zoom float32) {
					renderedZooms = append(renderedZooms, zoom)
					ui.Textf("RENDER-ZOOM-%.1f", zoom).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.DarkroomText))
				},
			})
		})
	}, 900, 640)
	defer tt.Close()

	tt.Frame()
	if !tt.HasText("RENDER-ZOOM-1.0") || !tt.HasText("100%") {
		t.Fatalf("expected initial 1.0x render, texts=%v zooms=%v", tt.Texts(), renderedZooms)
	}

	// Click '+' zoom-in pill -> RenderImage MUST reactively re-render with 1.5x!
	if err := tt.Click("放大"); err != nil {
		t.Fatalf("click 放大: %v", err)
	}
	tt.Frame()
	if st.Zoom != 1.5 || !tt.HasText("RENDER-ZOOM-1.5") || !tt.HasText("150%") {
		t.Fatalf("expected reactive 1.5x after 放大 click, st.Zoom=%.2f texts=%v zooms=%v", st.Zoom, tt.Texts(), renderedZooms)
	}

	// Keyboard '=' (KeyEqual) zooms in to 2.0x; Shift+'=' ('+') zooms in to 2.5x.
	tt.Key(0, ui.KeyEqual)
	tt.Frame()
	if st.Zoom != 2.0 || !tt.HasText("RENDER-ZOOM-2.0") {
		t.Fatalf("expected '=' shortcut to zoom to 2.0x, st.Zoom=%.2f texts=%v", st.Zoom, tt.Texts())
	}
	tt.Key(ui.Shift, ui.KeyEqual)
	tt.Frame()
	if st.Zoom != 2.5 || !tt.HasText("RENDER-ZOOM-2.5") {
		t.Fatalf("expected '+' (Shift+=) shortcut to zoom to 2.5x, st.Zoom=%.2f texts=%v", st.Zoom, tt.Texts())
	}

	// Keyboard '-' (KeyMinus) zooms out to 2.0x.
	tt.Key(0, ui.KeyMinus)
	tt.Frame()
	if st.Zoom != 2.0 || !tt.HasText("RENDER-ZOOM-2.0") {
		t.Fatalf("expected '-' shortcut to zoom out to 2.0x, st.Zoom=%.2f texts=%v", st.Zoom, tt.Texts())
	}

	// While zoomed (2.0x), dragging pans instead of dismissing!
	tt.Press(ui.Point{X: 450, Y: 300}, 0)
	tt.MoveTo(ui.Point{X: 520, Y: 480})
	tt.Frame()
	tt.Release(ui.Point{X: 520, Y: 480})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !open {
		t.Fatalf("expected swipe-to-dismiss to stay disabled while zoomed at 2.0x")
	}
	if st.PanOffset.X == 0 && st.PanOffset.Y == 0 {
		t.Fatalf("expected pan offset to update on drag while zoomed, got %+v", st.PanOffset)
	}

	// Keyboard '0' resets zoom back to 1.0x AND resets pan offset to (0, 0).
	tt.Key(0, ui.Key0)
	tt.Frame()
	if st.Zoom != 1.0 || !tt.HasText("RENDER-ZOOM-1.0") || !tt.HasText("100%") {
		t.Fatalf("expected '0' shortcut to reset zoom to 1.0x, st.Zoom=%.2f texts=%v", st.Zoom, tt.Texts())
	}
	if st.PanOffset != (ui.Point{}) {
		t.Fatalf("expected '0' shortcut to reset PanOffset to zero, got %+v", st.PanOffset)
	}
	if st.DragOffset != (ui.Point{}) {
		t.Fatalf("expected '0' shortcut to reset DragOffset to zero, got %+v", st.DragOffset)
	}
}

func TestDarkroomLightboxPanClampingAndZeroReset(t *testing.T) {
	img := makeThreePanelTestImage(t, 800, 600)
	open := true
	st := DarkroomLightboxState{Zoom: 1.0}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			DarkroomLightbox(tok, &open, &st, DarkroomLightboxProps{
				Key:         "clamp-lb",
				Title:       "Fig1_Material_and_NIR_Release.png",
				FormatBadge: "PNG",
				Image:       img,
			})
		})
	}, 1000, 700)
	defer tt.Close()
	tt.Frame()

	// Verify analytical overflow bounds for an 800x600 image inside a 1000x700 viewport at 2.0x.
	fitW, fitH := computeLightboxFittedSize(img, 1000, 700, 32)
	maxX, maxY := computeLightboxPanBounds(2.0, 1000, 700, fitW*2.0, fitH*2.0, false)
	if maxX <= 0 || maxY <= 0 {
		t.Fatalf("expected positive pan bounds at 2.0x, got maxX=%.1f maxY=%.1f (fit=%.1fx%.1f)", maxX, maxY, fitW, fitH)
	}
	// Clamping an extreme drag offset must stay strictly within [-maxX, maxX] x [-maxY, maxY].
	clamped := clampLightboxPan(ui.Point{X: 900, Y: -900}, 2.0, 1000, 700, fitW*2.0, fitH*2.0, false)
	if clamped.X != maxX || clamped.Y != -maxY {
		t.Fatalf("expected extreme drag clamped to (%.1f, %.1f), got %+v", maxX, -maxY, clamped)
	}
	// At 1.0x zoom, pan bounds must be strictly zero (no off-center drift).
	clamped1x := clampLightboxPan(ui.Point{X: 120, Y: -80}, 1.0, 1000, 700, fitW, fitH, false)
	if clamped1x != (ui.Point{}) {
		t.Fatalf("expected 1.0x pan clamped to (0,0), got %+v", clamped1x)
	}

	// Zoom to 2.0x via '+' twice and drag way past edge — resulting PanOffset must stay clamped.
	tt.Key(0, ui.KeyEqual)
	tt.Frame()
	tt.Key(0, ui.KeyEqual)
	tt.Frame()
	if st.Zoom != 2.0 {
		t.Fatalf("expected zoom 2.0x, got %.2f", st.Zoom)
	}

	tt.Press(ui.Point{X: 500, Y: 350}, 0)
	tt.MoveTo(ui.Point{X: 980, Y: 680})
	tt.Frame()
	tt.Release(ui.Point{X: 980, Y: 680})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if st.PanOffset.X == 0 && st.PanOffset.Y == 0 {
		t.Fatalf("expected non-zero pan offset after zoomed drag, got %+v", st.PanOffset)
	}
	if st.PanOffset.X > maxX+1 || st.PanOffset.X < -maxX-1 || st.PanOffset.Y > maxY+1 || st.PanOffset.Y < -maxY-1 {
		t.Fatalf("pan offset %+v exceeded scaled overflow bounds (%.1f, %.1f)", st.PanOffset, maxX, maxY)
	}

	// Pressing '0' must reset BOTH Zoom to 1.0 and PanOffset/DragOffset to (0, 0).
	tt.Key(0, ui.Key0)
	tt.Frame()
	if st.Zoom != 1.0 || st.PanOffset != (ui.Point{}) || st.DragOffset != (ui.Point{}) {
		t.Fatalf("expected '0' to reset zoom=1.0 & pan/drag=(0,0), got zoom=%.2f pan=%+v drag=%+v", st.Zoom, st.PanOffset, st.DragOffset)
	}
}

func makeThreePanelTestImage(t *testing.T, w, h int) ui.ImageSource {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch {
			case x < w/3:
				img.Set(x, y, color.RGBA{R: 220, G: 48, B: 48, A: 255})
			case x < 2*w/3:
				img.Set(x, y, color.RGBA{R: 48, G: 185, B: 80, A: 255})
			default:
				img.Set(x, y, color.RGBA{R: 48, G: 96, B: 225, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode wide test png: %v", err)
	}
	src, err := ui.DecodeImage(buf.Bytes())
	if err != nil {
		t.Fatalf("decode wide test png: %v", err)
	}
	return src
}
