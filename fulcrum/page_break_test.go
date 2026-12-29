// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
	"github.com/carlos7ags/folio/reader"
)

// The tests in this file pin where the v0.9.1-fulcrum.45 page flow breaks the
// boxes of a page. The content area of the test page is 648pt high.

// pageBreakDoc returns a document with body below a block headerPt high.
func pageBreakDoc(headerPt int, body string) string {
	return fmt.Sprintf(`<html><head><style>body{margin:0;font-size:10pt}</style></head><body><div style="height:%dpt">headerblock</div>%s</body></html>`, headerPt, body)
}

// sideLines returns n lines whose markers do not occur in those of descLines.
func sideLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("side%03d", i+1)
	}
	return lines
}

// divs returns one block for each marker.
func divs(markers []string) string {
	return "<div>" + strings.Join(markers, "</div><div>") + "</div>"
}

// labelRows returns one label and value row flex for each marker.
func labelRows(markers []string) string {
	var b strings.Builder
	for _, m := range markers {
		fmt.Fprintf(&b, `<div style="display:flex"><div style="flex:1">%s</div><div style="flex:1">value</div></div>`, m)
	}
	return b.String()
}

// TestLineAtPageFootIsPrinted: with any room left on the page from none to more
// than a line, a line prints whole, on this page or on the next, whatever
// box holds it. folio drew it under the clipped page foot.
func TestLineAtPageFootIsPrinted(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"paragraphs", divs([]string{"lineone", "linetwo"})},
		{"row flex", labelRows([]string{"lineone", "linetwo"})},
		{"row flex in a padded box", `<div style="padding:0 1pt">` + labelRows([]string{"lineone", "linetwo"}) + `</div>`},
		{"row flex in a row flex", `<div style="display:flex"><div style="flex:1">` + labelRows([]string{"lineone", "linetwo"}) + `</div></div>`},
		{"wrapping row flex", `<div style="display:flex;flex-wrap:wrap"><div style="width:60%">lineone</div><div style="width:60%">linetwo</div></div>`},
		{"column flex", `<div style="display:flex;flex-direction:column">` + divs([]string{"lineone", "linetwo"}) + `</div>`},
		{"list", `<ul><li>lineone</li><li>linetwo</li></ul>`},
		{"list of blocks", `<ul><li><div>lineone</div></li><li><div>linetwo</div></li></ul>`},
		{"grid", `<div style="display:grid;grid-template-columns:50% 50%"><div>lineone</div><div>linetwo</div></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for room := range 27 {
				pdf, _ := renderGridRowSplit(t, pageBreakDoc(648-room, tc.body+`<div>endmarker</div>`))
				requirePrintedOnce(t, pdf, "lineone", "linetwo", "endmarker")
			}
		})
	}
}

// TestFixedHeightBoxStaysOnItsPage: content taller than the box's own height
// overflows the box. The room in the box is not the room on the page.
func TestFixedHeightBoxStaysOnItsPage(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		markers    []string
	}{
		{"lines taller than their boxes", strings.ReplaceAll(divs(descLines("", 5)), "<div>", `<div style="height:16px;font-size:14px">`), descLines("", 5)},
		{"two lines", `<div style="height:28px;font-size:12px"><div>lineone</div><div>linetwo</div></div>`, []string{"lineone", "linetwo"}},
		{"two lines, overflow hidden", `<div style="height:20pt;overflow:hidden"><div>lineone</div><div>clipped</div></div>`, []string{"lineone"}},
		{"in a table cell", `<table><tr><td><div style="height:9pt">lineone</div></td></tr></table>`, []string{"lineone"}},
		{"in a row flex", `<div style="display:flex"><div style="flex:1"><div style="height:20pt"><div>lineone</div><div>linetwo</div></div></div></div>`, []string{"lineone", "linetwo"}},
		{"in a column flex", `<div style="display:flex;flex-direction:column;height:9pt"><div>lineone</div></div>`, []string{"lineone"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, lines := renderGridRowSplit(t, pageBreakDoc(100, tc.body+`<div>endmarker</div>`))
			for _, m := range append(tc.markers, "endmarker") {
				requireOnPages(t, lines, onPage{m, 1})
			}
		})
	}
}

// TestSpaceBelowContentDoesNotMoveIt: content that fits the page stays on it
// when only the space below it, a margin or the padding of a box around it,
// runs past the page foot.
func TestSpaceBelowContentDoesNotMoveIt(t *testing.T) {
	last := divs([]string{"lineone", "lastline"})
	for _, tc := range []struct{ name, body string }{
		{"padding of a box", `<div style="padding-bottom:25px">` + last + `</div>`},
		{"padding of nested boxes", `<div style="padding-bottom:25px"><div style="padding-bottom:10pt">` + last + `</div></div>`},
		{"margin of the last child", `<div><div>lineone</div><div style="margin-bottom:30pt">lastline</div></div>`},
		{"margin of a paragraph", `<p style="margin:0 0 30pt 0;white-space:pre-line">lineone` + "\n" + `lastline</p><div>after</div>`},
		{"margin of a row flex", `<div style="display:flex;margin-bottom:30pt"><div style="flex:1">` + last + `</div></div>`},
		{"padding of a row flex", `<div style="display:flex;padding-bottom:30pt"><div style="flex:1">` + last + `</div></div>`},
		{"margin in a row flex item", `<div style="display:flex"><div style="flex:1"><div>lineone</div><div style="margin-bottom:30pt">lastline</div></div><div style="flex:1">side</div></div>`},
		{"margin in a column flex", `<div style="display:flex;flex-direction:column;padding-bottom:5pt"><div>lineone</div><div style="margin-bottom:30pt">lastline</div></div>`},
		{"margin and padding of a grid", `<div style="display:grid;grid-template-columns:100%;padding-bottom:9pt;margin-bottom:20pt"><div>lineone</div><div>lastline</div></div>`},
		{"margin in a nested row flex", `<div style="display:flex"><div style="flex:1;display:flex"><div style="flex:1;margin-bottom:30pt">` + last + `</div><div style="flex:1">` + divs(sideLines(9)) + `</div></div><div style="flex:1">side</div></div>`},
		{"margin in a nested grid", `<div style="display:flex"><div style="flex:1;display:grid;grid-template-columns:50% 50%"><div style="margin-bottom:30pt">` + last + `</div><div style="padding:0 1pt">` + divs(sideLines(9)) + `</div></div><div style="flex:1">side</div></div>`},
		{"kept together", `<div style="break-inside:avoid;padding-bottom:20pt;margin-bottom:20pt">` + last + `</div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, lines := renderGridRowSplit(t, pageBreakDoc(620, tc.body))
			requireOnPages(t, lines, onPage{"lineone", 1}, onPage{"lastline", 1})
		})
	}
}

// TestKeptTogetherBoxMovesWhole: a break-inside: avoid box that fits a page is
// not split, whatever holds it.
func TestKeptTogetherBoxMovesWhole(t *testing.T) {
	kept := descLines("", 30)
	block := `<div style="break-inside:avoid">` + divs(kept) + `</div>`
	column := `<div style="break-inside:avoid;display:flex;flex-direction:column">` + divs(kept) + `</div>`
	for _, tc := range []struct{ name, body string }{
		{"block in a row flex", `<div style="display:flex"><div style="flex:1">` + block + `</div><div style="flex:1">side</div></div>`},
		{"block in a column flex", `<div style="display:flex;flex-direction:column"><div>top</div>` + block + `</div>`},
		{"block in a grid", `<div style="display:grid;grid-template-columns:50% 50%">` + block + `<div style="padding:1pt">` + divs(sideLines(30)) + `</div></div>`},
		{"column flex in a column flex", `<div style="display:flex;flex-direction:column"><div>top</div>` + column + `</div>`},
		{"column flex in a grid", `<div style="display:grid;grid-template-columns:50% 50%">` + column + `<div>side</div></div>`},
		{"grid in a row flex", `<div style="display:flex"><div style="flex:1;break-inside:avoid;display:grid;grid-template-columns:100%">` + divs(kept) + `</div><div style="flex:1">side</div></div>`},
		{"row flex with a margin", `<div style="break-inside:avoid;display:flex;margin-bottom:40pt"><div>` + divs(kept) + `</div></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdf, lines := renderGridRowSplit(t, pageBreakDoc(400, tc.body))
			requirePrintedOnce(t, pdf, kept...)
			requireOnPages(t, lines, onPage{kept[0], 2}, onPage{kept[29], 2})
		})
	}
}

// TestKeptTogetherBoxFillsAPage: the margin above a box is dropped at the top of
// a page, so a kept box that fits the page without it is not split.
func TestKeptTogetherBoxFillsAPage(t *testing.T) {
	kept := descLines("", 52)
	for _, display := range []string{"block", "flex", "grid"} {
		_, lines := renderGridRowSplit(t, pageBreakDoc(300, `<div style="break-inside:avoid;margin-top:40pt;display:`+display+`"><div>`+divs(kept)+`</div></div>`))
		requireOnPages(t, lines, onPage{kept[0], 2}, onPage{kept[51], 2})
	}
}

// TestKeptTogetherBoxTallerThanPageSplits: a kept box that no page holds moves
// to the next page and splits there.
func TestKeptTogetherBoxTallerThanPageSplits(t *testing.T) {
	kept := descLines("", 90)
	for _, open := range []string{`<div style="break-inside:avoid"><div>`, `<div style="break-inside:avoid;display:flex"><div>`, `<div style="break-inside:avoid;display:flex;flex-direction:column"><div>`} {
		pdf, lines := renderGridRowSplit(t, pageBreakDoc(400, open+divs(kept)+`</div></div><div>endmarker</div>`))
		requirePrintedOnce(t, pdf, append(kept, "endmarker")...)
		requireOnPages(t, lines, onPage{kept[0], 2}, onPage{kept[89], 3})
	}
}

// TestRowMovesWholeWhenAnItemCannotStart: an item that cannot start in the room
// left takes the row with it to the next page, as Chrome moves it.
func TestRowMovesWholeWhenAnItemCannotStart(t *testing.T) {
	text := descLines("", 12)
	const flex, grid = `display:flex`, `display:grid;grid-template-columns:50% 50%`
	for _, tc := range []struct {
		name, item string
		rows       []string
	}{
		{"image", `<svg width="80pt" height="80pt" viewBox="0 0 80 80"><rect width="80" height="80"/></svg>`, []string{flex, grid}},
		{"kept block", `<div style="break-inside:avoid">` + divs(sideLines(8)) + `</div>`, []string{flex, grid}},
		// Chrome splits a box of set height; folio cannot. A grid row starts
		// without it (see TestCellOfSetHeightDoesNotMoveItsRow).
		{"minimum height", `<div style="min-height:80pt">side</div>`, []string{flex}},
	} {
		for _, row := range tc.rows {
			_, lines := renderGridRowSplit(t, pageBreakDoc(600, `<div style="`+row+`"><div style="flex:1;padding:0 1pt">`+tc.item+`</div><div style="flex:1;padding:0 1pt">`+divs(text)+`</div></div>`))
			for _, m := range []string{text[0], text[11]} {
				t.Run(tc.name+" "+row, func(t *testing.T) { requireOnPages(t, lines, onPage{m, 2}) })
			}
		}
	}
}

// TestItemTallerThanPageDoesNotStopItsRow: at the top of a page, an item that no
// page holds is drawn there, past the page foot, and the rest of the row goes
// on.
func TestItemTallerThanPageDoesNotStopItsRow(t *testing.T) {
	text := descLines("", 120)
	image := `<svg width="80pt" height="900pt" viewBox="0 0 80 900"><rect width="80" height="900" fill="#ff0000"/></svg>`
	for _, row := range []string{`display:flex`, `display:grid;grid-template-columns:50% 50%`} {
		t.Run(row, func(t *testing.T) {
			pdf, lines := renderGridRowSplit(t, pageBreakDoc(400, `<div style="`+row+`"><div style="flex:1;border:1px solid #000">`+image+`</div><div style="flex:1;padding:0 1pt">`+divs(text)+`</div></div><div>endmarker</div>`))
			requirePrintedOnce(t, pdf, append(text, "endmarker")...)
			requireReadingOrder(t, lines, append(text, "endmarker")...)
			drawn := 0
			for _, f := range filledPaths(t, pdf) {
				if strings.HasPrefix(f.color, "1 0 0") && f.page == 1 {
					drawn++
				}
			}
			if drawn != 1 {
				t.Errorf("the image is drawn %d times on page 2, want once", drawn)
			}
		})
	}
}

// TestWrappedLineTallerThanPageSplits: a line of a wrapping flex that no page
// holds splits at the top of a page, and the lines after it follow its rest.
func TestWrappedLineTallerThanPageSplits(t *testing.T) {
	text := descLines("", 120)
	wrapped := `<div style="display:flex;flex-wrap:wrap;border:1px solid #000"><div style="width:60%">` + divs(sideLines(70)) + `</div><div style="width:30%">shortitem</div><div style="width:100%">secondline</div></div>`
	for _, open := range []string{`<div>`, `<div style="display:flex"><div style="flex:1;border:1px solid #000">`, `<div style="display:grid;grid-template-columns:50% 50%"><div style="border:1px solid #000">`} {
		beside, end := "", `</div>`
		if open != `<div>` {
			beside = `</div><div style="flex:1;padding:0 1pt">` + divs(text)
			end = `</div></div>`
		}
		pdf, lines := renderGridRowSplit(t, pageBreakDoc(400, open+wrapped+beside+end+`<div>endmarker</div>`))
		requirePrintedOnce(t, pdf, append(sideLines(70), "shortitem", "secondline", "endmarker")...)
		requireReadingOrder(t, lines, append(sideLines(70), "secondline", "endmarker")...)
		requireOnPages(t, lines, onPage{"side001", 2}, onPage{"side070", 3})
		if beside != "" {
			requirePrintedOnce(t, pdf, text...)
		} else if got, want := boxMarksByPage(t, pdf), []boxMarks{{}, {sides: 2, edges: 1}, {sides: 2, edges: 1}}; !slices.Equal(got, want) {
			t.Errorf("boxes by page %+v, want %+v: one box, open at the break", got, want)
		}
	}
}

// TestLabelRowsSplitAtPageFoot: a flex item made of one-line label and value
// rows splits between them, beside an item that is done and beside a long one.
func TestLabelRowsSplitAtPageFoot(t *testing.T) {
	rows := descLines("", 80)
	for _, side := range []string{"side", divs(sideLines(90))} {
		pdf, lines := renderGridRowSplit(t, pageBreakDoc(105, `<div style="display:flex"><div style="flex:1">`+labelRows(rows)+`</div><div style="flex:1">`+side+`</div></div><div>endmarker</div>`))
		requireReadingOrder(t, lines, append(rows, "endmarker")...)
		requireOnPages(t, lines, onPage{rows[0], 1}, onPage{rows[44], 1}, onPage{rows[45], 2})
		requirePrintedOnce(t, pdf, "endmarker")
	}
}

// TestSplitBoxKeepsItsPlace: the part of a box on the next page starts at the
// same x and wraps at the same width as the part above it.
func TestSplitBoxKeepsItsPlace(t *testing.T) {
	const filler = " xxxxxxxxxxxxxxxxxx"
	note := descLines("", 60)
	text := strings.Join(note, filler+" ") + filler
	for _, tc := range []struct{ name, open, end string }{
		{"width", `<div style="width:150pt">`, `</div>`},
		{"centered max-width", `<div style="max-width:150pt;margin:0 auto">`, `</div>`},
		{"flex with a max-width", `<div style="display:flex;max-width:150pt;margin:0 auto"><div style="flex:1">`, `</div></div>`},
		{"width in a row flex item", `<div style="display:flex"><div style="flex:1"><div style="width:150pt">`, `</div></div><div style="flex:1">side</div></div>`},
		{"margin in a column flex", `<div style="display:flex;flex-direction:column"><div style="margin-left:60pt;width:150pt">`, `</div></div>`},
		{"end of a column flex", `<div style="display:flex;flex-direction:column;align-items:flex-end"><div style="width:150pt">`, `</div></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdf, lines := renderGridRowSplit(t, pageBreakDoc(300, tc.open+text+tc.end))
			requirePrintedOnce(t, pdf, note...)
			want := math.NaN()
			for _, l := range lines {
				for _, m := range note {
					x, ok := l.x(m)
					if !ok {
						continue
					}
					if math.IsNaN(want) {
						want = x
					}
					if math.Abs(x-want) > 0.01 {
						t.Fatalf("%q starts at x=%.2f on page %d, want %.2f", m, x, l.page+1, want)
					}
				}
			}
			if first, last := pageOf(t, lines, note[0]), pageOf(t, lines, note[59]); first != 1 || last < 2 {
				t.Errorf("the box is on pages %d to %d, want it split from page 1", first, last)
			}
		})
	}
}

// TestFinishedBoxKeepsItsPlace: the empty box that continues beside a split item
// has the left edge it has on the first page.
func TestFinishedBoxKeepsItsPlace(t *testing.T) {
	src := pageBreakDoc(300, `<div style="display:flex"><div style="flex:1;display:flex;flex-direction:column"><div style="flex-grow:1;margin-left:12pt;margin-right:30pt;background:#ff0000">box</div></div><div style="flex:1">`+divs(descLines("", 60))+`</div></div>`)
	pdf, _ := renderGridRowSplit(t, src)
	x := map[int]float64{}
	for _, f := range filledPaths(t, pdf) {
		if strings.HasPrefix(f.color, "1 0 0") && f.box.y2-f.box.y1 > 50 {
			x[f.page] = f.box.x1
		}
	}
	if len(x) != 2 || math.Abs(x[0]-x[1]) > 0.01 {
		t.Errorf("left edge of the box by page %v, want the same on pages 0 and 1", x)
	}
}

// TestSplitBoxRepeatsNoPadding: the padding above the content of a box stays
// with its first part.
func TestSplitBoxRepeatsNoPadding(t *testing.T) {
	for _, display := range []string{"block", "flex", "grid"} {
		_, lines := renderGridRowSplit(t, pageBreakDoc(500, `<div style="padding:20pt;display:`+display+`"><div>`+divs(descLines("", 30))+`</div></div>`))
		_, plain := renderGridRowSplit(t, pageBreakDoc(500, divs(descLines("", 30))))
		top := func(ls []printedLine) float64 {
			y := 0.0
			for _, l := range ls {
				if l.page == 1 {
					y = max(y, l.y)
				}
			}
			return y
		}
		if got, want := top(lines), top(plain); math.Abs(got-want) > 0.01 {
			t.Errorf("display %s: page 2 starts at y=%.2f, want %.2f", display, got, want)
		}
	}
}

// TestColumnFlexContinuesAfterMargin: the bottom margin of an item uses up the
// room left, and the items after it print on the next page.
func TestColumnFlexContinuesAfterMargin(t *testing.T) {
	rest := descLines("", 70)
	pdf, _ := renderGridRowSplit(t, pageBreakDoc(530, `<div style="display:flex;flex-direction:column"><div style="padding:15pt;margin:25pt 0">`+divs(sideLines(5))+`</div><div>`+divs(rest)+`</div></div><div>endmarker</div>`))
	requirePrintedOnce(t, pdf, append(rest, "side005", "endmarker")...)
}

// TestGridContinuesAfterFullRow: the first row fills the page but for the
// padding below its content, and the rows after it print from the top of the
// next page.
func TestGridContinuesAfterFullRow(t *testing.T) {
	for headerPt := 0; headerPt <= 14; headerPt++ {
		pdf, lines := renderGridRowSplit(t, pageBreakDoc(headerPt, `<div style="display:grid"><div style="border:1px solid #000;padding-bottom:20pt">`+divs(descLines("", 53))+`</div><div style="padding:0 1pt">secondrow</div></div>`))
		requirePrintedOnce(t, pdf, append(descLines("", 53), "secondrow")...)
		if y, top := markerLine(t, lines, 1, "secondrow").y, lines[0].y; pageOf(t, lines, "ln053end") == 1 && math.Abs(y-top) > 0.1 {
			t.Errorf("header of %dpt: the second row is at y=%.1f, want the top of the page at %.1f", headerPt, y, top)
		}
	}
}

// TestFinishedItemWithMarginsIsPrinted: an item that fits only because the
// margins below its content end at the page foot prints beside one that splits.
func TestFinishedItemWithMarginsIsPrinted(t *testing.T) {
	item := `padding:8pt"><div style="display:grid;margin:25pt 0"><div style="padding:8pt;margin:25pt 0">shortitem</div></div></div>`
	for _, open := range []string{`<div style="display:flex"><div style="flex:1;`, `<div style="display:grid;grid-template-columns:50% 50%"><div style="`} {
		for headerPt := 500; headerPt <= 540; headerPt += 5 {
			pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, open+item+`<div style="flex:1;padding:0 1pt">`+divs(descLines("", 20))+`</div></div>`))
			requirePrintedOnce(t, pdf, append(descLines("", 20), "shortitem")...)
		}
	}
}

// TestFinishedItemFillsThePage: an item whose content fits the page to the last
// row, and whose padding does not, prints whole beside one that splits.
func TestFinishedItemFillsThePage(t *testing.T) {
	rows := sideLines(30)
	table := `<table><tr><td>` + strings.Join(rows, `</td></tr><tr><td>`) + `</td></tr></table>`
	for _, open := range []string{`<div style="display:flex">`, `<div style="display:grid;grid-template-columns:50% 50%">`} {
		for _, pad := range []string{"1pt", "2pt", "3pt"} {
			body := open + `<div style="display:flex"><div style="padding:` + pad + `">` + table + `</div></div><div style="padding:0 1pt">` + divs(descLines("", 60)) + `</div></div>`
			pdf, _ := renderGridRowSplit(t, `<html><head><style>body{margin:0;font-size:10pt}</style></head><body>`+body+`</body></html>`)
			requirePrintedOnce(t, pdf, append(descLines("", 60), rows...)...)
		}
	}
}

// TestSizedToContentBoxKeepsItsWidth: a box as wide as its content does not
// narrow to the content left for the next page.
func TestSizedToContentBoxKeepsItsWidth(t *testing.T) {
	content := `<div>` + strings.Repeat("wide", 12) + `</div>` + divs(descLines("", 60))
	for _, tc := range []struct{ name, body string }{
		{"item of a column flex", `<div style="display:flex;flex-direction:column;align-items:flex-end"><div style="background:#ff0000">` + content + `</div></div>`},
		{"fit-content", `<div style="width:fit-content;background:#ff0000">` + content + `</div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdf, _ := renderGridRowSplit(t, pageBreakDoc(300, tc.body))
			boxes := map[int]clipBox{}
			for _, f := range filledPaths(t, pdf) {
				if strings.HasPrefix(f.color, "1 0 0") {
					boxes[f.page] = f.box
				}
			}
			if len(boxes) != 2 || math.Abs(boxes[0].x1-boxes[1].x1) > 0.01 || math.Abs(boxes[0].x2-boxes[1].x2) > 0.01 {
				t.Errorf("box by page %+v, want the same left and right edges on pages 0 and 1", boxes)
			}
		})
	}
}

// TestFixedHeightColumnIsNotAPage: a column flex of explicit height holds its
// content whatever room the page has.
func TestFixedHeightColumnIsNotAPage(t *testing.T) {
	flex := layout.NewFlex().SetDirection(layout.FlexColumn)
	flex.Add(layout.NewParagraph("line", font.Helvetica, 10))
	flex.ForceHeight(layout.Pt(9))
	if plan := flex.PlanLayout(layout.LayoutArea{Width: 100, Height: 500, Fragment: true}); plan.Status != layout.LayoutFull {
		t.Errorf("status %v, want LayoutFull", plan.Status)
	}
}

// TestGridWithoutColumnsInRowFlex: a grid with no column template is as wide as
// one automatic column when a flex measures it before it is laid out.
func TestGridWithoutColumnsInRowFlex(t *testing.T) {
	_, lines := renderGridRowSplit(t, pageBreakDoc(600, `<div style="display:flex"><div style="display:grid"><div>alpha beta gamma `+strings.Repeat("more words ", 200)+`</div></div></div>`))
	pageOf(t, lines, "alphabetagamma")
}

// TestStretchedGridWithMarginsIsPrinted: a grid that is stretched beside a
// taller neighbour, and does not fit that height with its margins, keeps its
// content.
func TestStretchedGridWithMarginsIsPrinted(t *testing.T) {
	for _, open := range []string{`<div style="display:flex">`, `<div style="display:grid;grid-template-columns:50% 50%">`} {
		pdf, _ := renderGridRowSplit(t, pageBreakDoc(10, open+`<div style="padding:0 1pt">`+divs(sideLines(2))+`</div><div style="display:grid;margin:4pt 0"><div>gridtext</div></div></div>`))
		requirePrintedOnce(t, pdf, "side001", "side002", "gridtext")
	}
}

// TestNestedBoxesAtPageFootArePrinted: for content of each kind in a box of
// each kind, wherever the page foot falls on it, every line prints once, as far
// below the line before it as on a page that holds the whole document, and a
// line goes on to the next page only when there is no room for it.
func TestNestedBoxesAtPageFootArePrinted(t *testing.T) {
	const box = `padding:6pt;margin:9pt 0 25pt;border:1px solid #000`
	m := descLines("", 9)
	contents := []struct {
		name, body string
		below      float64 // what stays on a page with the last line above it
	}{
		{"paragraphs", `<p style="margin:12pt 0;white-space:pre-line">` + strings.Join(m[:4], "\n") + `</p><p style="margin:12pt 0;white-space:pre-line">` + strings.Join(m[4:], "\n") + `</p>`, 0},
		{"row flex", `<div style="display:flex;` + box + `"><div style="margin-bottom:9pt">` + divs(m[:5]) + `</div></div><div style="display:flex;` + box + `"><div>` + divs(m[5:]) + `</div></div>`, 0},
		{"wrapping row flex", `<div style="display:flex;flex-wrap:wrap;` + box + `"><div style="width:90%">` + divs(m[:3]) + `</div><div style="width:90%">` + divs(m[3:6]) + `</div><div style="width:90%">` + divs(m[6:]) + `</div></div>`, 24},
		{"column flex", `<div style="display:flex;flex-direction:column;gap:7pt;` + box + `"><div style="margin:9pt 0">` + divs(m[:4]) + `</div><div style="margin:9pt 0">` + divs(m[4:]) + `</div></div>`, 0},
		{"grid", `<div style="display:grid;grid-template-columns:100%;` + box + `"><div style="padding:6pt;margin-bottom:9pt">` + divs(m[:4]) + `</div><div>` + m[4] + `</div></div><div style="display:grid;` + box + `"><div style="padding:1pt">` + divs(m[5:]) + `</div></div>`, 0},
		{"table", `<table><tr><td>` + strings.Join(m, `</td></tr><tr><td>`) + `</td></tr></table>`, 8},
		{"nested list", `<ul><li>` + m[0] + `<ul><li>` + strings.Join(m[1:6], `</li><li>`) + `</li></ul></li><li><div>` + m[6] + `</div><ul><li><div>` + m[7] + `</div></li></ul></li><li>` + m[8] + `</li></ul>`, 0},
	}
	long := divs(sideLines(40))
	for _, outer := range []struct {
		name, open, end string
		after           []string // what comes a fixed distance below the content
	}{
		{"block", `<div style="` + box + `">`, `</div>`, []string{"endmarker"}},
		{"row flex", `<div style="display:flex;` + box + `"><div style="flex:1">`, `</div><div style="flex:1;border:1px solid #000">side</div></div>`, []string{"endmarker"}},
		{"row flex beside a long item", `<div style="display:flex;` + box + `"><div style="flex:1;margin-bottom:9pt">`, `</div><div style="flex:1">` + long + `</div></div>`, nil},
		{"column flex", `<div style="display:flex;flex-direction:column;` + box + `"><div style="margin-bottom:9pt">`, `</div><div style="padding:1pt">sidemarker</div></div>`, []string{"sidemarker", "endmarker"}},
		{"grid", `<div style="display:grid;grid-template-columns:50% 50%;` + box + `"><div style="padding:1pt">`, `</div><div style="padding:1pt">side</div></div>`, []string{"endmarker"}},
		{"grid beside a long cell", `<div style="display:grid;grid-template-columns:50% 50%;` + box + `"><div style="padding:1pt">`, `</div><div style="padding:1pt">` + long + `</div></div>`, nil},
	} {
		for _, content := range contents {
			t.Run(content.name+" in "+outer.name, func(t *testing.T) {
				const unbrokenPt = 80 // the header above a document that fits one page
				body := outer.open + content.body + outer.end + `<div>endmarker</div>`
				_, unbroken := renderGridRowSplit(t, pageBreakDoc(unbrokenPt, body))
				for headerPt := 420; headerPt <= 640; headerPt += 4 {
					pdf, lines := renderGridRowSplit(t, pageBreakDoc(headerPt, body))
					requirePrintedOnce(t, pdf, append(m, "endmarker")...)
					requireReadingOrder(t, lines, append(m, "endmarker")...)
					if !t.Failed() {
						requireSameSpacing(t, lines, unbroken, float64(headerPt-unbrokenPt), content.below, append(append([]string{"headerblock"}, m...), outer.after...)...)
					}
					if t.Failed() {
						t.Fatalf("with a header of %dpt", headerPt)
					}
				}
			})
		}
	}
}

// requireSameSpacing fails the test unless each marker is as far below the one
// before it as in unbroken, or first on its page because it had no room; the
// next line of a block is then at the top of the page. The first marker is in
// the header, down points higher than in unbroken. below is the height that
// has to fit on the page under a line.
func requireSameSpacing(t *testing.T, lines, unbroken []printedLine, down, below float64, markers ...string) {
	t.Helper()
	const foot, lineHeight = 72, 12 // the bottom margin of the test page; 10pt text
	line := func(ls []printedLine, marker string) printedLine {
		return ls[slices.IndexFunc(ls, func(l printedLine) bool { return strings.Contains(l.text, marker) })]
	}
	top := line(unbroken, "headerblock").y
	for i, m := range markers[1:] {
		above, l := line(lines, markers[i]), line(lines, m)
		want := line(unbroken, markers[i]).y - line(unbroken, m).y
		if i == 0 {
			want += down
		}
		switch {
		case above.page == l.page:
			if got := above.y - l.y; math.Abs(got-want) > 0.1 {
				t.Errorf("%q is %.1fpt below %q on page %d, want %.1fpt", m, got, markers[i], l.page+1, want)
			}
		case above.y-want-below > foot+4:
			t.Errorf("%q is on page %d, with room for it on page %d at y=%.1f", m, l.page+1, above.page+1, above.y-want)
		case want < lineHeight+0.1 && math.Abs(l.y-top) > 1.1:
			t.Errorf("%q goes on on page %d at y=%.1f, want the top of the page at %.1f", m, l.page+1, l.y, top)
		}
	}
}

// TestNestedListContinues: the items of a nested list that do not fit go on on
// the next page with their marker and indent, and the outer list after them.
func TestNestedListContinues(t *testing.T) {
	sub := descLines("", 12)
	for _, tc := range []struct{ name, item string }{
		{"text", "top"},
		{"block", "<div>top</div>"},
	} {
		list := `<ol><li>` + tc.item + `<ol><li>` + strings.Join(sub, `</li><li>`) + `</li></ol></li><li>lastitem</li></ol>`
		for _, body := range []string{
			list,
			`<div style="display:flex"><div style="flex:1">` + list + `</div><div style="flex:1">` + divs(sideLines(30)) + `</div></div>`,
		} {
			pdf, lines := renderGridRowSplit(t, pageBreakDoc(560, body))
			requirePrintedOnce(t, pdf, append(sub, "lastitem")...)
			requireReadingOrder(t, lines, append(sub, "lastitem")...)
			first, last := markerLine(t, lines, 0, sub[0]), markerLine(t, lines, 1, sub[11])
			want, _ := first.x(sub[0])
			if got, _ := last.x(sub[11]); math.Abs(got-want) > 0.01 {
				t.Errorf("%s: item 12 starts at x=%.2f, want %.2f", tc.name, got, want)
			}
			for marker, number := range map[string]string{sub[11]: "12.", "lastitem": "2."} {
				if l := markerLine(t, lines, 1, marker); !strings.Contains(l.text, number+marker) && !strings.Contains(l.text, number+" "+marker) {
					t.Errorf("%s: the line of %q is %q, want the number %s", tc.name, marker, l.text, number)
				}
			}
		}
	}
}

// TestNestedListItemTallerThanPageSplits: a kept box that no page holds splits
// at the top of a page in a nested list too.
func TestNestedListItemTallerThanPageSplits(t *testing.T) {
	kept := descLines("", 90)
	pdf, lines := renderGridRowSplit(t, pageBreakDoc(560, `<ul><li>topitem<ul><li><div style="break-inside:avoid">`+divs(kept)+`</div></li></ul></li></ul>`))
	requirePrintedOnce(t, pdf, kept...)
	requireOnPages(t, lines, onPage{"topitem", 1}, onPage{kept[0], 2}, onPage{kept[89], 3})
}

// TestFixedHeightItemDoesNotStopItsRow: an item with a box too short for its
// content does not keep the text beside it, or below it, from the next page.
func TestFixedHeightItemDoesNotStopItsRow(t *testing.T) {
	text := descLines("", 120)
	const short = `<div style="display:flex;height:20pt"><div>` + "one</div><div>" + `two<br>three</div></div>`
	for _, tc := range []struct {
		name, item string
		markers    []string
	}{
		{"no height", `<div style="height:0">one</div>`, nil},
		{"row flex", short, nil},
		{"text below it", `<div style="padding:1pt">` + short + `<div>belowbox</div></div>`, []string{"belowbox"}},
		{"text around it", `<div style="padding:1pt"><div>before</div>` + short + `<div>belowbox</div></div>`, []string{"before", "belowbox"}},
		{"two lines", `<div style="padding:1pt"><div style="height:9pt"><div>one</div><div>two</div></div><div>belowbox</div></div>`, []string{"belowbox"}},
	} {
		for _, row := range []string{`display:flex`, `display:grid;grid-template-columns:50% 50%`} {
			t.Run(tc.name+" "+row, func(t *testing.T) {
				pdf, _ := renderGridRowSplit(t, pageBreakDoc(300, `<div style="`+row+`"><div style="flex:1;padding:0 1pt">`+tc.item+`</div><div style="flex:1;padding:1pt">`+divs(text)+`</div></div>`))
				requirePrintedOnce(t, pdf, append(text, tc.markers...)...)
			})
		}
	}
}

// TestFinishedCellBelowAFixedFlexKeepsItsContent: a cell that is finished
// although a flex in it is too short for its content keeps the text below that
// flex when its row splits.
func TestFinishedCellBelowAFixedFlexKeepsItsContent(t *testing.T) {
	line := func(s string) layout.Element { return layout.NewParagraph(s, font.Helvetica, 10) }
	short := layout.NewFlex().Add(layout.NewDiv().Add(line("one")).Add(line("two")))
	short.ForceHeight(layout.Pt(9))
	long := layout.NewDiv().SetPadding(1)
	for _, m := range descLines("", 120) {
		long.Add(line(m))
	}
	grid := layout.NewGrid().SetTemplateColumns([]layout.GridTrack{{Type: layout.GridTrackFr, Value: 1}, {Type: layout.GridTrackFr, Value: 1}})
	grid.AddChild(layout.NewDiv().SetPadding(1).Add(short).Add(line("below"))).AddChild(long)

	plan := grid.PlanLayout(layout.LayoutArea{Width: 400, Height: 600, Force: true, Fragment: true})
	if plan.Status != layout.LayoutPartial || len(plan.Blocks) != 1 {
		t.Fatalf("status %v with %d blocks, want LayoutPartial with 1", plan.Status, len(plan.Blocks))
	}
	if cells := plan.Blocks[0].Children; len(cells) != 2 || len(cells[0].Children) != 2 {
		t.Errorf("the first part draws %d cells, want 2, the first with the flex and the text below it", len(cells))
	}
}

// colorRect returns an image h points high that fills with the color rgb(k,0,7).
func colorRect(k, h int) string {
	return fmt.Sprintf(`<svg width="40pt" height="%dpt" viewBox="0 0 10 10" preserveAspectRatio="none"><rect width="10" height="10" fill="rgb(%d,0,7)"/></svg>`, h, k)
}

// TestTextTallerThanItsBoxIsPrinted: text that does not fit a box of set height
// is drawn past its edge, as a browser draws it, and goes on on the next page
// when no page holds it. Nothing of it, or beside it, is lost.
func TestTextTallerThanItsBoxIsPrinted(t *testing.T) {
	image := `<div>` + colorRect(1, 60) + `</div>`
	for _, n := range []int{5, 70} {
		text := descLines("", n)
		for _, tc := range []struct{ name, body string }{
			{"block", `<div style="height:40px">` + divs(text) + `</div>`},
			{"row flex", `<div style="display:flex;height:40px">` + image + `<div>` + divs(text) + `</div></div>`},
			{"row flex in a fixed block", `<div style="height:40px"><div style="display:flex">` + image + `<div>` + divs(text) + `</div></div></div>`},
			{"grid in a row flex", `<div style="display:flex;height:20pt"><div style="display:grid;grid-template-columns:100%">` + divs(text) + `</div><div>side</div></div>`},
			{"column flex", `<div style="display:flex;flex-direction:column;height:40px">` + divs(text) + `</div>`},
			{"wrapping flex", `<div style="display:flex;flex-wrap:wrap;height:20pt"><div style="width:100%">` + divs(text[:2]) + `</div><div style="width:100%">` + divs(text[2:]) + `</div></div>`},
			{"grid", `<div style="display:grid;grid-template-columns:100%;height:40px">` + divs(text) + `</div>`},
			{"grid cell", `<div style="display:grid;grid-template-columns:50% 50%"><div style="height:40px;padding:0 1pt">` + divs(text) + `</div><div style="padding:0 1pt">side</div></div>`},
		} {
			t.Run(fmt.Sprintf("%s, %d lines", tc.name, n), func(t *testing.T) {
				for headerPt := 400; headerPt <= 640; headerPt += 16 {
					pdf, lines := renderGridRowSplit(t, pageBreakDoc(headerPt, tc.body))
					requirePrintedOnce(t, pdf, text...)
					requireReadingOrder(t, lines, text...)
				}
			})
		}
	}
}

// TestTextInTinyBoxesIsPrinted: a line in a box with no room for it at all is
// printed where the box stands, and items that are taller than the column they
// are centered in start at its top.
func TestTextInTinyBoxesIsPrinted(t *testing.T) {
	for _, body := range []string{
		`<div style="height:20pt"><div style="padding:0 0 14pt"><div style="display:flex;padding:0 0 14pt;height:12pt"><br>lineone</div></div></div>`,
		`<div style="display:flex;flex-direction:column;justify-content:center;height:12pt"><div>lineone</div><div>linetwo</div><div>linethree</div></div>`,
		`<div style="display:flex;flex-direction:column;justify-content:space-around;height:12pt"><div>lineone</div><div>linetwo</div></div>`,
	} {
		pdf, _ := renderGridRowSplit(t, `<html><head><style>body{margin:0;font-size:10pt}</style></head><body>`+body+`</body></html>`)
		requirePrintedOnce(t, pdf, "lineone")
	}
	_, lines := renderGridRowSplit(t, pageBreakDoc(300, `<div style="display:flex;padding:0 0 14pt;height:12pt"><div>lineone</div></div><div>endmarker</div>`))
	requireOnPages(t, lines, onPage{"lineone", 1}, onPage{"endmarker", 1})
}

// TestClippedTextDoesNotMoveItsBox: only the box of overflow: hidden text has to
// fit the page.
func TestClippedTextDoesNotMoveItsBox(t *testing.T) {
	_, lines := renderGridRowSplit(t, pageBreakDoc(600, `<div style="height:20pt;overflow:hidden">`+divs(descLines("", 9))+`</div><div>endmarker</div>`))
	requireOnPages(t, lines, onPage{"ln001end", 1}, onPage{"endmarker", 1})

	// The box around clipped text goes on on the next page; the clipped text
	// does not.
	hidden, text := sideLines(80), descLines("", 80)
	pdf, lines := renderGridRowSplit(t, pageBreakDoc(300, `<div style="height:20pt"><div style="height:20pt;overflow:hidden">`+divs(hidden)+`</div>`+divs(text)+`</div>`))
	requirePrintedOnce(t, pdf, text...)
	if slices.ContainsFunc(lines, func(l printedLine) bool { return strings.Contains(l.text, hidden[40]) }) {
		t.Errorf("%s is printed, want it clipped", hidden[40])
	}
}

// TestAlignedItemStaysOnThePage: an item at the end or in the middle of its row
// is not pushed under the page foot by the margin below the content of another
// item, or by an item that no page holds.
func TestAlignedItemStaysOnThePage(t *testing.T) {
	text := descLines("", 60)
	for _, align := range []string{"flex-end", "center"} {
		for _, row := range []string{`display:flex`, `display:grid;grid-template-columns:34% 33% 33%`} {
			open := `<div style="` + row + `;align-items:` + align + `">`
			for _, n := range []int{25, 60} {
				for headerPt := 300; headerPt <= 640; headerPt += 6 {
					body := open + `<div style="flex:1;padding:0 1pt">` + divs(text[:n]) + `</div><div style="flex:1;padding:0 1pt"><div style="margin-bottom:30pt">` + divs(sideLines(18)) + `</div></div><div style="flex:1;padding:0 1pt">label</div></div>`
					pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, body))
					requirePrintedOnce(t, pdf, append(append(sideLines(18), text[:n]...), "label")...)
					if t.Failed() {
						t.Fatalf("%s %s with a header of %dpt", row, align, headerPt)
					}
				}
			}
			for headerPt := 300; headerPt <= 640; headerPt += 10 {
				inner := `<div style="display:flex;align-items:` + align + `;margin:25pt 0 5pt"><div>label</div></div>`
				pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, `<div style="`+row+`"><div style="flex:1;padding:0 1pt">`+inner+`</div><div style="flex:1;padding:0 1pt">`+divs(text[:25])+`</div></div>`))
				requirePrintedOnce(t, pdf, append(text[:25:25], "label")...)
			}
			for headerPt := 300; headerPt <= 640; headerPt += 10 {
				body := open + `<div style="height:40px;padding:0 1pt">` + divs(text[:20]) + `</div><div style="padding:0 1pt"><div style="margin:25pt 0">` + divs(sideLines(9)) + `</div></div></div>`
				pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, body))
				requirePrintedOnce(t, pdf, append(sideLines(9), text[:20]...)...)
			}
			pdf, _ := renderGridRowSplit(t, pageBreakDoc(400, open+`<div style="flex:1;padding:0 1pt">`+colorRect(1, 900)+`</div><div style="flex:1;padding:0 1pt">`+divs(text)+`</div><div>label</div></div>`))
			requirePrintedOnce(t, pdf, append(text, "label")...)
		}
	}
}

// TestSplitLineDoesNotWrapAgain: the items of a wrapping flex that share a line
// share it on the next page too.
func TestSplitLineDoesNotWrapAgain(t *testing.T) {
	for n := 2; n <= 8; n++ {
		var items strings.Builder
		for i := range n {
			items.WriteString(`<div style="flex:1">` + divs(descLines(string(rune('a'+i)), 30)) + `</div>`)
		}
		_, lines := renderGridRowSplit(t, pageBreakDoc(500, `<div style="display:flex;flex-wrap:wrap">`+items.String()+`</div>`))
		first := markerLine(t, lines, 1, "aln030end")
		for i := range n {
			m := string(rune('a'+i)) + "ln030end"
			if y := markerLine(t, lines, 1, m).y; math.Abs(y-first.y) > 0.1 {
				t.Errorf("%d items: %q is at y=%.1f, want %.1f, beside the first item", n, m, y, first.y)
			}
		}
	}
}

// TestStretchedBoxWithMarginKeepsItsLastLine: a cell stretched to its row leaves
// room for its own margins, so what stands at its end stays on the page.
func TestStretchedBoxWithMarginKeepsItsLastLine(t *testing.T) {
	for headerPt := 380; headerPt <= 640; headerPt += 5 {
		pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, `<div style="display:grid;grid-template-columns:50% 50%"><div style="padding:1pt">`+divs(descLines("", 20))+`</div><div style="display:flex;flex-direction:column;margin:25pt 0 5pt"><div style="flex-grow:1;border:1px solid #000">label</div><div>lastline</div></div></div>`))
		requirePrintedOnce(t, pdf, append(descLines("", 20), "label", "lastline")...)

		pdf, _ = renderGridRowSplit(t, pageBreakDoc(headerPt, `<div style="display:flex"><div><div style="display:flex;align-items:flex-end;margin:25pt 0 5pt"><div>label</div></div></div><div style="width:130pt">`+divs(descLines("", 20))+`</div></div>`))
		requirePrintedOnce(t, pdf, append(descLines("", 20), "label")...)
	}
}

// TestElementThatCannotSplitMovesFromTheFoot: an image, a rule or a multi-column
// block after space that reaches the page foot is drawn on the next page, whole,
// and not below the foot.
func TestElementThatCannotSplitMovesFromTheFoot(t *testing.T) {
	const foot = 72
	drawn := func(t *testing.T, pdf []byte, body string) (n int) {
		t.Helper()
		r, err := reader.Parse(pdf)
		if err != nil {
			t.Fatal(err)
		}
		for i := range r.PageCount() {
			page, err := r.Page(i)
			if err != nil {
				t.Fatal(err)
			}
			ops, err := page.ContentOps()
			if err != nil {
				t.Fatal(err)
			}
			v := page.VisibleBox()
			_, fills, strokes := pageMarks(ops, clipBox{v.X1, v.Y1, v.X2, v.Y2})
			for _, m := range append(fills, strokes...) {
				if wide := m.box.x2-m.box.x1 > 100; m.box.y1 > foot-0.1 && wide == strings.Contains(body, "<hr") {
					n++
				}
			}
		}
		return n
	}
	for _, tc := range []struct{ name, body string }{
		{"image", colorRect(1, 40)},
		{"rule", `<hr style="border:0;border-top:1px solid #dcdce3;margin:0">`},
		{"rule with margins", `<hr style="border:0;border-top:1px solid #dcdce3;margin:25px 0">`},
		{"columns", `<div style="column-count:2">` + divs(sideLines(4)) + `</div>`},
	} {
		for _, above := range []string{
			`<p style="margin:0 0 30pt">lineone<br>linetwo</p>`,
			`<div style="padding-bottom:30pt">lineone<br>linetwo</div>`,
		} {
			for _, box := range []string{`<div>`, `<div style="display:flex"><div style="flex:1;padding:0 1pt">`, `<div style="display:grid;grid-template-columns:100%"><div style="padding:0 1pt">`, `<div style="display:flex;flex-direction:column">`} {
				t.Run(tc.name+" after "+above+" in "+box, func(t *testing.T) {
					for headerPt := 520; headerPt <= 646; headerPt += 3 {
						pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, box+above+tc.body+`<div>belowmarker</div>`+strings.Repeat(`</div>`, strings.Count(box, "<div"))))
						requirePrintedOnce(t, pdf, "belowmarker")
						if tc.name == "columns" {
							requirePrintedOnce(t, pdf, sideLines(4)...)
						} else if n := drawn(t, pdf, tc.body); n != 1 {
							t.Errorf("drawn %d times above the page foot, want once", n)
						}
						if t.Failed() {
							t.Fatalf("with a header of %dpt", headerPt)
						}
					}
				})
			}
		}
	}
}

// TestFixedFirstItemOfAColumnMoves: a column flex does not start with an item of
// set height that the page has no room for.
func TestFixedFirstItemOfAColumnMoves(t *testing.T) {
	_, lines := renderGridRowSplit(t, pageBreakDoc(610, `<div style="display:flex;flex-direction:column"><div style="height:60pt"><div style="padding-top:44pt">atbottom</div></div><div>next</div></div>`))
	requireOnPages(t, lines, onPage{"atbottom", 2}, onPage{"next", 2})
}

// TestRowSpanningCellIsPrinted: a cell that spans two rows keeps them together
// at a page break.
func TestRowSpanningCellIsPrinted(t *testing.T) {
	grid := `<div style="display:grid;grid-template-columns:50% 50%"><div style="padding:0 1pt">rowone</div><div style="padding:0 1pt">besideone</div><div style="grid-row:span 2;padding:0 1pt">spanning<br>secondspan<br>thirdspan</div><div style="padding:0 1pt">` + divs(sideLines(2)) + `</div><div style="padding:0 1pt">` + divs(descLines("", 3)) + `</div></div>`
	for _, open := range []string{`<div>`, `<div style="display:flex"><div style="flex:1">`} {
		for headerPt := 560; headerPt <= 646; headerPt += 4 {
			pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, open+grid+strings.Repeat(`</div>`, strings.Count(open, "<div"))))
			requirePrintedOnce(t, pdf, append(append(descLines("", 3), sideLines(2)...), "rowone", "besideone", "spanning", "secondspan", "thirdspan")...)
		}
	}

	// Rows that no page holds together break between two of them.
	text := descLines("", 80)
	body := `<div style="display:grid;grid-template-columns:50% 50%"><div style="grid-row:span 2;padding:0 1pt">label</div><div style="padding:0 1pt">` + divs(text[:40]) + `</div><div style="padding:0 1pt">` + divs(text[40:]) + `</div></div>`
	for headerPt := 0; headerPt <= 640; headerPt += 20 {
		pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, body))
		requirePrintedOnce(t, pdf, append(text[:80:80], "label")...)
	}
}

// TestAutoHeightColumnHasNoFreeSpace: a column flex with no height is as tall as
// its items, so there is no space on the page for it to share out.
func TestAutoHeightColumnHasNoFreeSpace(t *testing.T) {
	for _, body := range []string{
		`<div style="display:flex;flex-direction:column;justify-content:center"><div>lineone</div></div>`,
		`<div style="display:flex;flex-direction:column;justify-content:space-between"><div>lineone</div><div>linetwo</div></div>`,
		`<div style="display:flex;flex-direction:column"><div>lineone</div><div style="margin-top:auto">linetwo</div></div>`,
	} {
		_, lines := renderGridRowSplit(t, pageBreakDoc(100, body))
		for i, want := range []float64{100, 112} {
			if i+1 >= len(lines) {
				break
			}
			if got := lines[0].y - lines[i+1].y; math.Abs(got-want) > 0.1 {
				t.Errorf("%s: line %d is %.1fpt below the header, want %.1fpt", body, i+1, got, want)
			}
		}
	}
}

// TestMarginAfterEmptyBoxIsKept: an empty box at the top of a page does not take
// the margin of the element after it.
func TestMarginAfterEmptyBoxIsKept(t *testing.T) {
	_, lines := renderGridRowSplit(t, `<html><head><style>body{margin:0;font-size:10pt}</style></head><body><div style="background:#eee"></div><div style="margin-top:40pt">lineone</div></body></html>`)
	_, plain := renderGridRowSplit(t, `<html><head><style>body{margin:0;font-size:10pt}</style></head><body><div>lineone</div></body></html>`)
	if got := plain[0].y - lines[0].y; math.Abs(got-40) > 0.1 {
		t.Errorf("the line is %.1fpt below the top of the page, want 40pt", got)
	}
}

// TestCellOfSetHeightDoesNotMoveItsRow: a cell with a height, or a table row,
// that is taller than the room left waits for the next page, and the text
// beside it starts on this one.
func TestCellOfSetHeightDoesNotMoveItsRow(t *testing.T) {
	text := descLines("", 12)
	for _, cell := range []string{
		`<div style="padding:1pt;height:120pt">setheight</div>`,
		`<div style="padding:1pt;min-height:120pt">setheight</div>`,
		`<div style="padding:1pt"><table><tr><td>` + divs(append(sideLines(9), "setheight")) + `</td><td>second</td></tr></table></div>`,
		`<div style="padding:1pt;display:flex"><div style="height:120pt">setheight</div></div>`,
		`<div style="padding:1pt;display:flex;flex-direction:column"><div style="height:120pt">setheight</div><div>below</div></div>`,
		`<div style="padding:1pt;display:flex;height:120pt"><div>setheight</div></div>`,
		`<div style="padding:1pt;display:grid"><div style="padding:1pt;height:120pt">setheight</div></div>`,
	} {
		pdf, lines := renderGridRowSplit(t, pageBreakDoc(560, `<div style="display:grid;grid-template-columns:50% 50%"><div style="padding:1pt">`+divs(text)+`</div>`+cell+`</div><div>endmarker</div>`))
		requirePrintedOnce(t, pdf, append(text, "setheight", "endmarker")...)
		requireOnPages(t, lines, onPage{text[0], 1}, onPage{text[11], 2}, onPage{"setheight", 2})

		// A short label does not part from the box beside it.
		_, lines = renderGridRowSplit(t, pageBreakDoc(560, `<div style="display:grid;grid-template-columns:50% 50%"><div style="padding:1pt">label</div>`+cell+`</div>`))
		requireOnPages(t, lines, onPage{"label", 2}, onPage{"setheight", 2})
	}
}

// TestWrappingFlexBreaksBetweenLines: a flex of wrapping cards breaks between
// two lines of cards, wherever the page foot falls.
func TestWrappingFlexBreaksBetweenLines(t *testing.T) {
	markers := descLines("", 24*5)
	var cards strings.Builder
	for i := range 24 {
		cards.WriteString(`<div style="width:45%;padding:3pt">` + divs(markers[i*5:i*5+5]) + `</div>`)
	}
	for headerPt := 0; headerPt < 640; headerPt += 16 {
		pdf, lines := renderGridRowSplit(t, pageBreakDoc(headerPt, `<div style="display:flex;flex-wrap:wrap">`+cards.String()+`</div><div>endmarker</div>`))
		requirePrintedOnce(t, pdf, append(markers, "endmarker")...)
		for card := range 24 {
			if first, last := pageOf(t, lines, markers[card*5]), pageOf(t, lines, markers[card*5+4]); first != last {
				t.Errorf("header of %dpt: card %d is on pages %d and %d", headerPt, card+1, first, last)
			}
		}
	}
}

// TestSplitParagraphKeepsSpaceBetweenStyles: words of two styles stay apart on
// the page where the paragraph goes on, and glued ones stay glued.
func TestSplitParagraphKeepsSpaceBetweenStyles(t *testing.T) {
	starts := func(headerPt, page int) []float64 {
		_, lines := renderGridRowSplit(t, pageBreakDoc(headerPt, `<p style="margin:0">`+strings.Repeat("word ", 90)+`Required <b>Yes</b> and <i>H</i><b>2</b>O</p>`))
		var xs []float64
		for _, p := range markerLine(t, lines, page, "Yes").parts {
			xs = append(xs, p.x)
		}
		return xs
	}
	if got, want := starts(612, 1), starts(300, 0); !slices.Equal(got, want) {
		t.Errorf("the words of the line on page 2 start at %v, want %v as on one page", got, want)
	}
}

// TestEmptyBlockLeavesNoBlankPage: an element of no height before a kept box
// that no page holds does not take a page.
func TestEmptyBlockLeavesNoBlankPage(t *testing.T) {
	kept := descLines("", 90)
	_, lines := renderGridRowSplit(t, `<html><head><style>body{margin:0;font-size:10pt}</style></head><body><div style="background:#eee"></div><div style="break-inside:avoid">`+divs(kept)+`</div></body></html>`)
	requireOnPages(t, lines, onPage{kept[0], 1}, onPage{kept[89], 2})
}

// TestNestedRowsSplitInTime: each level of nested row flexes, or of nested boxes
// of set height, plans its content once, not twice.
func TestNestedRowsSplitInTime(t *testing.T) {
	for _, open := range []string{
		`<div style="display:flex"><div style="flex:1">`,
		`<div style="display:flex"><div style="flex:1;break-inside:avoid">`,
		`<div style="height:60pt"><div style="padding:0 1px">`,
		`<div style="display:flex;flex-direction:column;height:60pt"><div>`,
		`<div style="display:flex;height:60pt"><div>`,
		`<div style="display:grid;height:60pt"><div style="padding:0 1px">`,
	} {
		const depth = 40
		lines := descLines("", 60)
		src := pageBreakDoc(300, strings.Repeat(open, depth)+divs(lines)+strings.Repeat(`</div></div>`, depth))
		requirePrintedOnce(t, renderInTime(t, src), lines...)
	}
}

// renderInTime renders src and fails the test when that takes 20 seconds.
func renderInTime(t *testing.T, src string) []byte {
	t.Helper()
	type result struct {
		pdf []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		pdf, err := renderHTMLToPDF(src)
		done <- result{pdf, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		return r.pdf
	case <-time.After(20 * time.Second):
		t.Fatal("not laid out after 20s")
		return nil
	}
}

// TestNestedColumnsSplitInTime: the empty boxes that continue beside a split
// item are built once for each level of nesting, not twice.
func TestNestedColumnsSplitInTime(t *testing.T) {
	const depth = 40
	open := `<div style="flex:1 1 auto;display:flex;flex-direction:column">`
	src := pageBreakDoc(300, `<div style="display:flex">`+strings.Repeat(open, depth)+`<div style="flex-grow:1;border:1px solid #000">box</div>`+strings.Repeat(`</div>`, depth)+`<div style="flex:1">`+divs(descLines("", 60))+`</div></div>`)
	renderInTime(t, src)
}
