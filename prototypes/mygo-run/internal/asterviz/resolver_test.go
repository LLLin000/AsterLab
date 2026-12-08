package asterviz

import "testing"

func TestResolveProjectionVolumeStability14To16ML(t *testing.T) {
	baseReq := ProjectionRequest{
		ObjectID:      "calc_pbs_1",
		ModuleKind:    "calculator",
		Structure:     StructSingleDilution,
		ViewportWidth: 1280,
		VolumeML:      14.0,
		Operation:     OpMix,
	}
	d14 := ResolveProjection(baseReq, UserProjectionPrefs{})

	req16 := baseReq
	req16.VolumeML = 16.0
	d16 := ResolveProjection(req16, UserProjectionPrefs{})

	if d14.Family != VisualRatioBar || d16.Family != VisualRatioBar {
		t.Fatalf("expected VisualRatioBar for both 14 mL and 16 mL, got %q and %q", d14.Family, d16.Family)
	}
	if d14.Family != d16.Family || d14.Density != d16.Density {
		t.Fatalf("expected identical VisualFamily & Density across 14 mL -> 16 mL")
	}
	if len(d14.ContainerCandidates) == 0 || len(d16.ContainerCandidates) == 0 {
		t.Fatalf("expected ContainerAdvisor candidates for 14 mL and 16 mL")
	}
	if d14.ContainerCandidates[0].FillFraction == d16.ContainerCandidates[0].FillFraction {
		t.Fatalf("expected ContainerAdvisor candidate fill fraction to update from 14 mL to 16 mL")
	}
}

func TestResolveProjectionUserPreferencesOverrideDefaults(t *testing.T) {
	req := ProjectionRequest{
		ObjectID:      "calc_1",
		ModuleKind:    "calculator",
		Structure:     StructSingleDilution,
		ViewportWidth: 1280,
	}
	prefs := UserProjectionPrefs{
		PinnedFamily:  map[string]VisualFamily{"calc_1": VisualFormulaTable},
		PinnedDensity: map[string]DensityLevel{"calc_1": DensityCompact},
	}
	d := ResolveProjection(req, prefs)
	if !d.OverriddenByUser {
		t.Fatalf("expected OverriddenByUser=true")
	}
	if d.Family != VisualFormulaTable {
		t.Fatalf("expected user pinned VisualFormulaTable, got %q", d.Family)
	}
	if d.Density != DensityCompact {
		t.Fatalf("expected user pinned DensityCompact, got %q", d.Density)
	}

	// Global DefaultFamily/DefaultDensity applies when object is not pinned.
	reqOther := req
	reqOther.ObjectID = "calc_2"
	globalPrefs := UserProjectionPrefs{
		DefaultFamily:  VisualInlineReadout,
		DefaultDensity: DensityBody,
	}
	d2 := ResolveProjection(reqOther, globalPrefs)
	if !d2.OverriddenByUser || d2.Family != VisualInlineReadout || d2.Density != DensityBody {
		t.Fatalf("expected global user prefs to override defaults, got %+v", d2)
	}
}

func TestResolveProjectionViewportAndStructureMatrix(t *testing.T) {
	cases := []struct {
		name       string
		req        ProjectionRequest
		wantDens   DensityLevel
		wantFamily VisualFamily
	}{
		{
			name:       "micro_viewport_forces_inline",
			req:        ProjectionRequest{Structure: StructMultiComponent, ViewportWidth: 320},
			wantDens:   DensityMicro,
			wantFamily: VisualInlineReadout,
		},
		{
			name:       "mobile_compact_multi_component",
			req:        ProjectionRequest{Structure: StructMultiComponent, ViewportWidth: 402},
			wantDens:   DensityCompact,
			wantFamily: VisualMultiComponent,
		},
		{
			name:       "tablet_body_serial_dilution",
			req:        ProjectionRequest{Structure: StructSerialDilution, ViewportWidth: 800},
			wantDens:   DensityBody,
			wantFamily: VisualDilutionLadder,
		},
		{
			name:       "desktop_operate_plate_matrix",
			req:        ProjectionRequest{ModuleKind: "plate", ViewportWidth: 1360},
			wantDens:   DensityOperate,
			wantFamily: VisualAlignedMatrix,
		},
		{
			name:       "desktop_standard_curve",
			req:        ProjectionRequest{HasCurveData: true, ViewportWidth: 1360},
			wantDens:   DensityOperate,
			wantFamily: VisualStandardCurve,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := ResolveProjection(tc.req, UserProjectionPrefs{})
			if d.Density != tc.wantDens || d.Family != tc.wantFamily {
				t.Fatalf("got (%q, %q), want (%q, %q)", d.Density, d.Family, tc.wantDens, tc.wantFamily)
			}
		})
	}
}
