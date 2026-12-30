package main

import (
	"os"
	"strings"
	"testing"
)

func TestShiftDocScheduleDateAnchors_MixedStepAndAsterlab(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 混合日期多天实验",
		"scheduled_date: 2026-08-05",
		"---",
		"",
		`<step id="s1" day="3" at="08:00" duration="30m">`,
		"相对天数步骤",
		"</step>",
		"",
		`<step id="s2" date="2026-08-08" at="09:00" duration="1h">`,
		"显式日期步骤",
		"</step>",
		"",
		`<step id="s3" date='2026-08-09T10:30' actual_at="2026-08-05T09:12:00Z" started_at="2026-08-05T09:00:00Z" completed_at="2026-08-05T10:00:00Z" actual_date="2026-08-05">`,
		"含历史时间戳的步骤",
		"</step>",
		"",
		"```asterlab",
		"planned_date: 2026-08-08",
		`due_date: "2026-08-10T18:00"`,
		`actual_at: "2026-08-05T09:12:00Z"`,
		"started_at: 2026-08-05T09:00:00Z",
		"completed_at: 2026-08-05T10:00:00Z",
		"```",
		"",
		"```markdown",
		`<step id="doc-ex" date="2026-08-08">示例代码块不平移</step>`,
		"```",
	}, "\n")

	got := shiftDocScheduleDateAnchors(src, 2)

	mustContain := []string{
		`<step id="s1" day="3" at="08:00" duration="30m">`,
		`<step id="s2" date="2026-08-10" at="09:00" duration="1h">`,
		`<step id="s3" date='2026-08-11T10:30' actual_at="2026-08-05T09:12:00Z" started_at="2026-08-05T09:00:00Z" completed_at="2026-08-05T10:00:00Z" actual_date="2026-08-05">`,
		"planned_date: 2026-08-10",
		`due_date: "2026-08-12T18:00"`,
		`actual_at: "2026-08-05T09:12:00Z"`,
		"started_at: 2026-08-05T09:00:00Z",
		"completed_at: 2026-08-05T10:00:00Z",
		`<step id="doc-ex" date="2026-08-08">示例代码块不平移</step>`,
	}
	for _, want := range mustContain {
		if !strings.Contains(got, want) {
			t.Errorf("shiftDocScheduleDateAnchors(+2) missing expected substring:\nwant: %s\ngot:\n%s", want, got)
		}
	}

	// Negative shift should round-trip identically
	back := shiftDocScheduleDateAnchors(got, -2)
	if back != src {
		t.Fatalf("round-trip (+2 then -2) drifted:\ngot:\n%s\nwant:\n%s", back, src)
	}
}

func TestCalendar_SealMeaningLabelLocalized(t *testing.T) {
	if got := sealMeaningLabel("final_lock"); got != "终版封存" {
		t.Fatalf("sealMeaningLabel(final_lock) = %q, want 终版封存", got)
	}
	if got := sealMeaningLabel("review"); got != "复核确认" {
		t.Fatalf("sealMeaningLabel(review) = %q, want 复核确认", got)
	}
	if got := sealMeaningLabel("approval"); got != "批准放行" {
		t.Fatalf("sealMeaningLabel(approval) = %q, want 批准放行", got)
	}
	raw, err := os.ReadFile("vault_host.go")
	if err != nil {
		t.Fatalf("read vault_host.go: %v", err)
	}
	if strings.Contains(string(raw), "(final_lock)") {
		t.Fatalf("vault_host.go must not leak raw English (final_lock) in UI strings")
	}
}
