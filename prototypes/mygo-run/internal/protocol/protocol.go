// Package protocol presents the existing workflow and block instances as a readable protocol.
package protocol

import (
	"fmt"

	"asterlab-mygo-prototype/internal/blocks"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/workflow"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// State references the Designer's existing document and block instances; it does
// not introduce a second protocol model or claim persistence of protocol edits.
type State struct {
	Document       workflow.WorkflowDocument
	Instances      map[string][]blocks.Instance
	DesignID       string
	Revision       uint64
	SelectedStepID string
	OnSelectStep   func(string)
}

// VersionSummary is enough to identify one listed immutable Protocol version;
// it deliberately carries no content that the Core query does not provide.
type VersionSummary struct {
	ID      string
	Title   string
	Version int
}

// RenderVersions lists available versions without exposing raw identifiers.
// A click selects the summary; the caller must resolve its content before
// rendering a document (UX-P2, UX-P3).
func RenderVersions(versions []VersionSummary, selectedID string, selectVersion func(string)) {
	selectedSig := ui.NewSignal(selectedID)
	ui.DynamicOn(selectedSig.Get, func(cur string) {
		for i, version := range versions {
			id := version.ID
			label := fmt.Sprintf("%s · v%d", display(version.Title, "Protocol"), version.Version)
			// Duplicate titles/versions can exist as separate Protocol records.
			for j := range i {
				if versions[j].Title == version.Title && versions[j].Version == version.Version {
					label = fmt.Sprintf("%s · 方案 %d", label, i+1)
					break
				}
			}
			if id == cur {
				label = "✓ " + label
			}
			ui.Button(label).OnClick(func() {
				selectedSig.Set(id)
				if selectVersion != nil {
					selectVersion(id)
				}
			})
		}
	})
}

// RenderVersionState uses calm, jargon-free status labels without exposing raw
// internal Run or revision identifiers. Preview never claims to be frozen.
func RenderVersionState(state, runID string, revision uint64) {
	c := ui.Current()
	muted := theme.GetTokens(c.Theme()).TextMuted
	fontSize := style.FontSize(c.Theme().Rem(.75))
	_ = runID
	switch state {
	case "frozen":
		if revision > 0 {
			ui.Textf("已冻结 · 执行快照 · 第 %d 版", revision).Style(fontSize, style.TextColor(muted))
		} else {
			ui.Text("已冻结 · 执行快照").Style(fontSize, style.TextColor(muted))
		}
	case "preview":
		if revision > 0 {
			ui.Textf("草稿预览 · 第 %d 版", revision).Style(fontSize, style.TextColor(muted))
		} else {
			ui.Text("草稿预览").Style(fontSize, style.TextColor(muted))
		}
	case "unresolved":
		ui.Text("未解析").Style(fontSize, style.TextColor(muted))
	}
}

// StepIDs returns valid workflow node IDs in business order, then includes any
// unlisted nodes in their stored order.
func (s *State) StepIDs() []string {
	if s == nil {
		return nil
	}
	valid := make(map[string]bool, len(s.Document.Nodes))
	for _, node := range s.Document.Nodes {
		valid[node.ID] = true
	}
	seen := make(map[string]bool, len(valid))
	ids := make([]string, 0, len(valid))
	for _, id := range s.Document.BusinessOrder {
		if valid[id] && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	for _, node := range s.Document.Nodes {
		if node.ID != "" && !seen[node.ID] {
			ids = append(ids, node.ID)
			seen[node.ID] = true
		}
	}
	return ids
}

func (s *State) selectStep(id string) {
	s.SelectedStepID = id
	if s.OnSelectStep != nil {
		s.OnSelectStep(id)
	}
}

func (s *State) selectedNode() *workflow.Node {
	if s == nil || s.SelectedStepID == "" {
		return nil
	}
	for i := range s.Document.Nodes {
		if s.Document.Nodes[i].ID == s.SelectedStepID {
			return &s.Document.Nodes[i]
		}
	}
	return nil
}
