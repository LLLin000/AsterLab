package asterdoc

import "testing"

func TestSprint4ColumnLabelAlreadyHasUnit(t *testing.T) {
	cases := []struct {
		label string
		unit  string
		want  bool
	}{
		{"相对活力 (%)", "%", true},
		{"相对活力（%）", "%", true},
		{"温度 (°C)", "°C", true},
		{"浓度 [µM]", "µM", true},
		{"OD450", "AU", false},
		{"相对活力", "%", false},
		{"体积", "", false},
	}
	for _, tc := range cases {
		if got := columnLabelAlreadyHasUnit(tc.label, tc.unit); got != tc.want {
			t.Errorf("columnLabelAlreadyHasUnit(%q, %q) = %v, want %v", tc.label, tc.unit, got, tc.want)
		}
	}
}
