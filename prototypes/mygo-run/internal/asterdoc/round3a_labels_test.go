package asterdoc

import "testing"

func TestRound3ALocalizedEnumLabels(t *testing.T) {
	matCases := map[string]string{
		"reagent":    "试剂",
		"matrix":     "基质",
		"cell_line":  "细胞系",
		"antibody":   "抗体",
		"buffer":     "缓冲液",
		"consumable": "耗材",
		"custom_xyz": "custom_xyz",
	}
	for raw, want := range matCases {
		if got := materialRoleLabel(raw); got != want {
			t.Errorf("materialRoleLabel(%q) = %q, want %q", raw, got, want)
		}
	}

	assayCases := map[string]string{
		"viable_count":       "活菌 / 活细胞计数",
		"absorbance":         "吸光度",
		"fluorescence":       "荧光强度",
		"luminescence":       "发光强度",
		"viability":          "细胞活力",
		"concentration":      "浓度",
		"tumor_volume":       "肿瘤体积",
		"band_intensity":     "条带灰度",
		"editing_efficiency": "编辑效率",
		"colony_count":       "菌落 / 克隆数",
		"custom_metric":      "custom_metric",
	}
	for raw, want := range assayCases {
		if got := assayEndpointLabel(raw); got != want {
			t.Errorf("assayEndpointLabel(%q) = %q, want %q", raw, got, want)
		}
	}

	instCases := map[string]string{
		"instrument":     "通用仪器",
		"electroporator": "电转仪",
		"plate_reader":   "酶标仪",
		"cytometer":      "流式细胞仪",
		"thermocycler":   "PCR 仪",
		"microscope":     "显微镜",
		"centrifuge":     "离心机",
		"custom_box":     "custom_box",
	}
	for raw, want := range instCases {
		if got := instrumentClassLabel(raw); got != want {
			t.Errorf("instrumentClassLabel(%q) = %q, want %q", raw, got, want)
		}
	}
}
