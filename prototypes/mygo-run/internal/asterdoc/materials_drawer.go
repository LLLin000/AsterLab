package asterdoc

import (
	"fmt"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

// MaterialsRows builds the aggregated experiment Materials Table (BOM) rows from the
// current document and optional MaterialsPantryProvider snapshot.
func (v *View) MaterialsRows(asOf time.Time) []labguide.MaterialRow {
	if v == nil || v.Doc == nil {
		return nil
	}
	var pantry []labguide.PantryStockSnapshot
	if v.MaterialsPantryProvider != nil {
		pantry = v.MaterialsPantryProvider()
	}
	return labguide.BuildMaterialsTable(v.Doc.Source, pantry, asOf)
}

// MaterialsExpanded reports whether the passive Materials Table section is expanded.
func (v *View) MaterialsExpanded() bool {
	return v != nil && v.materialsExpanded
}

// SetMaterialsExpanded sets the expanded state of the passive Materials Table section.
func (v *View) SetMaterialsExpanded(open bool) {
	if v == nil {
		return
	}
	v.materialsExpanded = open
}

// RenderMaterialsSection renders the passive collapsible experiment「材料表 (配料表)」
// section meant to sit at the bottom of the right outline drawer.
//
// Design invariants:
//   - Collapsed by default: ONE quiet line ("材料表 · N 项"), zero red dots or loud banners.
//   - When expanded: shows reagent/chemical name, summed required qty, pantry location/box
//     slot, click-to-expand inline PrepRecipe, and calm L1 notices ONLY when low stock,
//     near expiry, expired, or hazardous.
func (v *View) RenderMaterialsSection(tok theme.Tokens) {
	if v == nil || v.Doc == nil {
		return
	}
	if v.materialsRevSig == nil {
		v.materialsRevSig = ui.NewSignal(0)
	}
	rows := v.MaterialsRows(time.Now())
	if len(rows) == 0 {
		return
	}

	ui.Column().Key("materials-section").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), 0, float32(tok.Spacing4), 0),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(tok.BorderSubtle),
		)
		ui.Dynamic(func() {
			_ = v.materialsRevSig.Get()
			chev := lucide.ChevronRight()
			if v.materialsExpanded {
				chev = lucide.ChevronDown()
			}
			headerLabel := fmt.Sprintf("材料表 · %d 项", len(rows))
			toggleBtn := ui.ButtonBase().Key("materials-toggle").
				Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).
				Label(headerLabel)
			toggleBtn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Icon(chev).Style(
						style.Width(float32(tok.IconSm)),
						style.Height(float32(tok.IconSm)),
						style.TextColor(tok.TextMuted),
						style.NoShrink(true),
					)
					ui.Text(headerLabel).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					)
				})
			})
			toggleBtn.OnClick(func() {
				v.materialsExpanded = !v.materialsExpanded
				v.materialsRevSig.Set(v.materialsRevSig.Peek() + 1)
				v.invalidate()
			})

			if !v.materialsExpanded {
				return
			}

			ui.Column().Key("materials-list").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), 0, 0, 0),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				for _, row := range rows {
					v.renderMaterialRow(tok, row)
				}
			})
		})
	})
}

func (v *View) renderMaterialRow(tok theme.Tokens, row labguide.MaterialRow) {
	hasRecipe := strings.TrimSpace(row.PrepRecipe) != ""
	recipeOpen := hasRecipe && v.materialsExpandedRecipe != nil && v.materialsExpandedRecipe[row.Key]

	loc := strings.TrimSpace(row.Location)
	slot := strings.TrimSpace(row.BoxSlot)
	locText := ""
	switch {
	case loc != "" && slot != "" && !strings.Contains(loc, slot):
		locText = loc + " · " + slot
	case loc != "":
		locText = loc
	case slot != "":
		locText = slot
	case !row.InPantry:
		locText = "未入库"
	}

	qtyText := ""
	if row.RequiredQty > 0 {
		qtyText = formatNumber(round4(row.RequiredQty))
		if unit := strings.TrimSpace(row.RequiredUnit); unit != "" {
			qtyText += " " + unit
		}
	}

	rowKey := "mat-row:" + row.Key
	renderContent := func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			// Line 1: Name + summed required qty
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					if hasRecipe {
						rChev := lucide.ChevronRight()
						if recipeOpen {
							rChev = lucide.ChevronDown()
						}
						ui.Icon(rChev).Style(
							style.Width(float32(tok.TextMeta)),
							style.Height(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.NoShrink(true),
						)
					}
					ui.Text(firstNonEmpty(row.DisplayName, row.Key)).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.Text),
						style.SingleLine(true),
						style.Ellipsis("…"),
						style.MinWidth(0),
					)
				})
				if qtyText != "" {
					ui.Text(qtyText).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.NoShrink(true),
					)
				}
			})

			// Line 2: L0 location + L1 trailing notices (only when present)
			if locText != "" || len(row.Notices) > 0 {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Wrap(true),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					if locText != "" {
						ui.Text(locText).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
					}
					for _, notice := range row.Notices {
						labguide.RenderNoticeInline(tok, notice)
					}
				})
			}

			// Line 3: Expandable inline PrepRecipe when user clicks the row
			if recipeOpen {
				ui.Box().Key("mat-recipe:"+row.Key).Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Elevated),
				).Children(func() {
					ui.Text(row.PrepRecipe).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
					)
				})
			}
		})
	}

	if hasRecipe {
		rowBtn := ui.ButtonBase().Key(rowKey).
			Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(style.Transparent),
				style.BorderWidth(0),
				style.Hover(style.Background(tok.GhostHover)),
			).
			Label(firstNonEmpty(row.DisplayName, row.Key))
		rowBtn.Children(renderContent)
		rowBtn.OnClick(func() {
			if v.materialsExpandedRecipe == nil {
				v.materialsExpandedRecipe = map[string]bool{}
			}
			v.materialsExpandedRecipe[row.Key] = !v.materialsExpandedRecipe[row.Key]
			v.materialsRevSig.Set(v.materialsRevSig.Peek() + 1)
			v.invalidate()
		})
		return
	}

	ui.Box().Key(rowKey).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
	).Children(renderContent)
}
