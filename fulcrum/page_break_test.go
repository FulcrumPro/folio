// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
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
	for _, display := range []string{"block", "flex"} {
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
	for _, tc := range []struct{ name, item string }{
		{"image", `<svg width="80pt" height="80pt" viewBox="0 0 80 80"><rect width="80" height="80"/></svg>`},
		{"kept block", `<div style="break-inside:avoid">` + divs(sideLines(8)) + `</div>`},
	} {
		for _, row := range []string{`display:flex`, `display:grid;grid-template-columns:50% 50%`} {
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

// TestWrappedLineTallerThanPageStartsBesideASplit: a flex that wraps to several
// lines splits only between them, so a line taller than a page is cut at the
// page foot. Beside an item that splits, it still prints as far as the page
// goes.
func TestWrappedLineTallerThanPageStartsBesideASplit(t *testing.T) {
	wrapped := `<div style="display:flex;flex-wrap:wrap"><div style="width:100%">` + divs(sideLines(70)) + `</div><div style="width:100%">secondline</div></div>`
	for _, row := range []string{`display:flex`, `display:grid;grid-template-columns:50% 50%`} {
		_, lines := renderGridRowSplit(t, pageBreakDoc(400, `<div style="`+row+`"><div style="flex:1;border:1px solid #000">`+wrapped+`</div><div style="flex:1;padding:0 1pt">`+divs(descLines("", 120))+`</div></div>`))
		requireOnPages(t, lines, onPage{"side001", 2}, onPage{"side050", 2}, onPage{"ln001end", 2}, onPage{"ln120end", 4})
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
	for _, display := range []string{"block", "flex"} {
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
// padding below its content, and the rows after it print on the next page.
func TestGridContinuesAfterFullRow(t *testing.T) {
	for headerPt := 0; headerPt <= 14; headerPt++ {
		pdf, _ := renderGridRowSplit(t, pageBreakDoc(headerPt, `<div style="display:grid"><div style="padding-bottom:20pt">`+divs(descLines("", 53))+`</div><div>secondrow</div></div>`))
		requirePrintedOnce(t, pdf, append(descLines("", 53), "secondrow")...)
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

// TestNestedColumnsSplitInTime: the empty boxes that continue beside a split
// item are built once for each level of nesting, not twice.
func TestNestedColumnsSplitInTime(t *testing.T) {
	const depth = 40
	open := `<div style="flex:1 1 auto;display:flex;flex-direction:column">`
	src := pageBreakDoc(300, `<div style="display:flex">`+strings.Repeat(open, depth)+`<div style="flex-grow:1;border:1px solid #000">box</div>`+strings.Repeat(`</div>`, depth)+`<div style="flex:1">`+divs(descLines("", 60))+`</div></div>`)
	done := make(chan error, 1)
	go func() {
		_, err := renderHTMLToPDF(src)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("not laid out after 20s")
	}
}
