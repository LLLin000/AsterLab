package labio

import (
	"strings"
	"testing"
)

func TestKRTCategoryLabelZH_MaterialNeverLeaksEnglish(t *testing.T) {
	cases := []struct {
		raw  KRTCategory
		want string
	}{
		{"material", "材料"},
		{"Material", "材料"},
		{"materials", "材料"},
		{"biomaterial", "材料"},
		{"hydrogel", "材料"},
		{KRTAntibodies, "抗体"},
		{KRTChemicals, "化学与试剂"},
		{KRTAssays, "试剂盒/耗材"},
		{KRTModels, "实验模型"},
		{KRTSoftware, "软件与仪器"},
		{"unknown_raw_english", "其他资源"},
	}
	for _, tc := range cases {
		got := KRTCategoryLabelZH(tc.raw)
		if got != tc.want {
			t.Fatalf("KRTCategoryLabelZH(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if strings.EqualFold(got, "material") {
			t.Fatalf("raw English 'material' leaked from KRTCategoryLabelZH(%q)", tc.raw)
		}
	}
}
