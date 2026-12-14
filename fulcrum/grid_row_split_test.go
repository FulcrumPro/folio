// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// The tests in this file pin the v0.9.1-fulcrum.42 patch: a grid row that
// does not fit the room left on a page splits inside its cells, as Chrome
// splits a row that is not break-inside: avoid, instead of moving whole to
// the next page. The fixtures copy the v3 line-item rows: each line is its
// own one-row grid whose product cell is a flex holding the title and a
// pre-wrapped description.

const gridRowSplitCSS = `body{margin:0;padding:0;font-size:10pt}
.v2-items-grid{width:100%;page-break-inside:auto;display:block}
.v2-items-row{display:grid;grid-template-columns:2.09% 74.41% 11.75% 11.75%;padding:0 0 4px 0}
.v2-items-row.label{font-weight:400;line-height:0.8;margin-top:18px}
.label-cell{font-weight:600;box-sizing:border-box;margin:0 0 0 4px;padding:0}
.cell{border:1px solid #eaebef;border-radius:2px;box-sizing:border-box;margin:0 0 0 4px}
.order-background{font-weight:500;background-color:#eaebef;border-radius:2px 0 0 2px;display:flex;justify-content:center;align-items:center}
.index-number{text-align:center;font-size:8pt}
.v2-items-row .product{display:flex;margin-left:0;max-width:none}
.product.cell{border-radius:0 2px 2px 0;border-left:none}
.qty.cell{text-align:center;padding:5px;border-radius:2px}
.unit.cell{text-align:center;padding:5px;border-radius:2px}
.item-details{width:100%;padding:5px}
.item-title{font-weight:600;word-wrap:break-word}
.item-description{white-space:pre-wrap;word-break:break-word}
.no-break{page-break-inside:avoid;break-inside:avoid}
.showjobs .v2-items-row{grid-template-columns:2.09% 55% 18% 11% 13.91%}
.job.cell{text-align:left;padding:5px;border-radius:2px;overflow-wrap:break-word}`

const gridRowSplitLabels = `<div class="v2-items-row label"><div class="order label-cell"></div><div class="product label-cell">PRODUCT</div><div class="qty label-cell">QTY</div><div class="unit label-cell">UNIT</div></div>`

// descLines returns n description lines, each a marker of its own.
func descLines(key string, n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("%sln%03dend", key, i+1)
	}
	return lines
}

// lineItemCells returns the cells of one line: the index badge, the product
// cell with title<key>, the description and extra, and qty<key> and
// unit<key>.
func lineItemCells(index, key string, desc []string, extra string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="order-background"><div class="index-number">%s</div></div>`, index)
	fmt.Fprintf(&b, `<div class="product cell"><div class="item-details"><div class="item-title">title%s</div>`, key)
	if len(desc) > 0 {
		fmt.Fprintf(&b, `<div class="text-muted item-description">%s</div>`, strings.Join(desc, "\n"))
	}
	fmt.Fprintf(&b, `%s</div></div><div class="qty cell">qty%s</div><div class="unit cell">unit%s</div>`, extra, key, key)
	return b.String()
}

// lineItem returns one line as its own grid, with class added to the row.
func lineItem(class, index, key string, desc []string, extra string) string {
	return `<div class="v2-items-row item ` + class + `">` + lineItemCells(index, key, desc, extra) + `</div>`
}

// gridRowSplitDoc returns a document with a header block of the given height
// above the items.
func gridRowSplitDoc(headerPt int, items string) string {
	return fmt.Sprintf(`<html><head><style>%s</style></head><body><div style="height:%dpt">headerblock</div>%s<div>endmarker</div></body></html>`, gridRowSplitCSS, headerPt, items)
}

type onPage struct {
	marker string
	page   int // counted from 1
}

// requireOnPages fails the test for each marker that is not printed exactly
// once on the wanted page.
func requireOnPages(t *testing.T, lines []printedLine, want ...onPage) {
	t.Helper()
	for _, w := range want {
		var pages []int
		for _, l := range lines {
			for range strings.Count(l.text, w.marker) {
				pages = append(pages, l.page+1)
			}
		}
		if len(pages) != 1 || pages[0] != w.page {
			t.Errorf("%q is printed on pages %v, want once on page %d", w.marker, pages, w.page)
		}
	}
}

// requireReadingOrder fails the test unless each marker is printed on a line
// after the line of the marker before it.
func requireReadingOrder(t *testing.T, lines []printedLine, markers ...string) {
	t.Helper()
	prev := -1
	for _, m := range markers {
		at := -1
		for i, l := range lines {
			if strings.Contains(l.text, m) {
				at = i
				break
			}
		}
		if at <= prev {
			t.Errorf("%q is printed at line %d, want after line %d", m, at, prev)
		}
		prev = at
	}
}

func renderGridRowSplit(t *testing.T, src string) ([]byte, []printedLine) {
	t.Helper()
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return pdf, printedLines(t, pdf)
}

// TestGridRowSplitsInsideALongLine: a line whose description is taller than
// the room left below the header, but shorter than a page, starts on the
// header's page and continues on the next. folio moved the whole line, so the
// first page printed only the header (a customer's one-line packing slip).
func TestGridRowSplitsInsideALongLine(t *testing.T) {
	desc := descLines("", 33)
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(400, `<div class="v2-items-grid">`+gridRowSplitLabels+lineItem("", "Z", "a", desc, "")+`</div>`))
	requirePrintedOnce(t, pdf, append(desc, "Z", "titlea", "qtya", "unita", "endmarker")...)
	requireOnPages(t, lines, onPage{"Z", 1}, onPage{"titlea", 1}, onPage{"qtya", 1}, onPage{"unita", 1}, onPage{desc[0], 1}, onPage{desc[32], 2})
	requireReadingOrder(t, lines, append(desc, "endmarker")...)
}

// TestGridRowSplitsAfterAShortLine: a long line after a short one splits
// too, so both start on the first page.
func TestGridRowSplitsAfterAShortLine(t *testing.T) {
	desc := descLines("", 33)
	items := `<div class="v2-items-grid">` + gridRowSplitLabels + lineItem("", "Z", "a", nil, "") + lineItem("", "Y", "b", desc, "") + `</div>`
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(300, items))
	requirePrintedOnce(t, pdf, append(desc, "titlea", "qtya", "titleb", "qtyb", "endmarker")...)
	requireOnPages(t, lines, onPage{"titlea", 1}, onPage{"titleb", 1}, onPage{"qtyb", 1}, onPage{desc[0], 1}, onPage{desc[32], 2})
	requireReadingOrder(t, lines, append([]string{"titlea"}, desc...)...)
}

// TestGridRowKeptTogetherMovesWhole is a control: the same long line with
// break-inside: avoid does not split. It moves whole to the next page, where
// it fits.
func TestGridRowKeptTogetherMovesWhole(t *testing.T) {
	desc := descLines("", 33)
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(400, `<div class="v2-items-grid">`+gridRowSplitLabels+lineItem("no-break", "Z", "a", desc, "")+`</div>`))
	requirePrintedOnce(t, pdf, append(desc, "titlea", "qtya", "endmarker")...)
	requireOnPages(t, lines, onPage{"titlea", 2}, onPage{"qtya", 2}, onPage{desc[0], 2}, onPage{desc[32], 2})
}

// TestGridShortRowsAtPageFootMoveWhole is a control: one-line rows that
// reach the page foot at every offset in a sweep have no cell that can place
// part of its content, so a row that does not fit moves whole, and each row
// prints its title, qty and unit once on one page.
func TestGridShortRowsAtPageFootMoveWhole(t *testing.T) {
	keys := []string{"a", "b", "c", "d", "e", "f"}
	for header := 540; header <= 600; header += 3 {
		t.Run(fmt.Sprintf("header=%dpt", header), func(t *testing.T) {
			var items strings.Builder
			items.WriteString(`<div class="v2-items-grid">` + gridRowSplitLabels)
			for _, k := range keys {
				items.WriteString(lineItem("", "Z", k, nil, ""))
			}
			items.WriteString(`</div>`)
			pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(header, items.String()))
			for _, k := range keys {
				requirePrintedOnce(t, pdf, "title"+k, "qty"+k, "unit"+k)
				page := 0
				for _, l := range lines {
					if strings.Contains(l.text, "title"+k) {
						page = l.page + 1
					}
				}
				requireOnPages(t, lines, onPage{"qty" + k, page}, onPage{"unit" + k, page})
			}
		})
	}
}

// TestGridRowTallerThanPageSplitsAcrossPages: a line taller than a whole
// page prints every description line once, in order, over the pages it
// needs, and the line after it still prints. With break-inside: avoid it
// first moves to a fresh page and splits there. folio drew such a line whole
// at the top of a page, so the lines past the page foot were lost, together
// with every line item after it in the same box.
func TestGridRowTallerThanPageSplitsAcrossPages(t *testing.T) {
	for _, tc := range []struct {
		class     string
		firstPage int
	}{
		{"", 1},
		{"no-break", 2},
	} {
		t.Run("class="+tc.class, func(t *testing.T) {
			desc := descLines("", 120)
			items := `<div class="v2-items-grid">` + gridRowSplitLabels + lineItem(tc.class, "Z", "a", desc, "") + lineItem("", "Y", "z", nil, "") + `</div>`
			pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(100, items))
			requirePrintedOnce(t, pdf, append(desc, "titlea", "qtya", "titlez", "qtyz", "endmarker")...)
			requireOnPages(t, lines, onPage{"titlea", tc.firstPage}, onPage{desc[0], tc.firstPage})
			requireReadingOrder(t, lines, append(append([]string{"titlea"}, desc...), "titlez", "endmarker")...)
		})
	}
}

// TestGridMiddleRowSplits: in one grid of three lines, the first fits, the
// second splits over the page break and the third follows on the next page.
// folio split only between rows, so the second line moved whole.
func TestGridMiddleRowSplits(t *testing.T) {
	desc := descLines("b", 40)
	items := `<div class="v2-items-grid">` + gridRowSplitLabels + `<div class="v2-items-row item">` +
		lineItemCells("Z", "a", nil, "") + lineItemCells("Y", "b", desc, "") + lineItemCells("X", "c", nil, "") + `</div></div>`
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(300, items))
	requirePrintedOnce(t, pdf, append(desc, "titlea", "titleb", "titlec", "qtyb", "qtyc", "endmarker")...)
	requireOnPages(t, lines, onPage{"titlea", 1}, onPage{"titleb", 1}, onPage{"qtyb", 1}, onPage{desc[0], 1}, onPage{desc[39], 2}, onPage{"titlec", 2}, onPage{"qtyc", 2})
	requireReadingOrder(t, lines, append(append([]string{"titlea"}, desc...), "titlec")...)
}

// TestGridRowDoesNotSplitWithLessThanALineLeft is a control: with room for
// the index badge but not for a line of the product or qty cell, the row
// moves whole, badge included, rather than leaving a part with no text.
func TestGridRowDoesNotSplitWithLessThanALineLeft(t *testing.T) {
	desc := descLines("", 10)
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(633, `<div class="v2-items-grid">`+lineItem("", "Z", "a", desc, "")+`</div>`))
	requirePrintedOnce(t, pdf, append(desc, "Z", "titlea", "qtya", "endmarker")...)
	requireOnPages(t, lines, onPage{"Z", 2}, onPage{"titlea", 2}, onPage{"qtya", 2}, onPage{desc[0], 2})
}

// TestGridRowSplitMovesKeptBlockWhole: a break-inside: avoid block at the end
// of a splitting product cell does not split with it. The description starts
// on the first page and the block prints whole on the next.
func TestGridRowSplitMovesKeptBlockWhole(t *testing.T) {
	desc := descLines("", 14)
	kept := `<div style="break-inside:avoid">keptfirst<br>kept2<br>kept3<br>kept4<br>kept5<br>keptlast</div>`
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(400, `<div class="v2-items-grid">`+gridRowSplitLabels+lineItem("", "Z", "a", desc, kept)+`</div>`))
	requirePrintedOnce(t, pdf, append(desc, "titlea", "keptfirst", "keptlast", "endmarker")...)
	requireOnPages(t, lines, onPage{"titlea", 1}, onPage{desc[0], 1}, onPage{"keptfirst", 2}, onPage{"keptlast", 2})
}

// TestGridRowSplitContinuesCellBoxes: when a jobs cell splits, the cells that
// finished on the first page keep their boxes, empty, beside its rest on the
// next page, as Chrome continues every stretched box of the row: the index
// badge's grey strip prints on both pages, while its number, the title, qty
// and unit print once, on the first. The jobs cell's rest keeps the cell's
// left margin, so its text starts where it did on the first page.
func TestGridRowSplitContinuesCellBoxes(t *testing.T) {
	jobs := descLines("job", 33)
	row := `<div class="v2-items-row item">` +
		`<div class="order-background"><div class="index-number">Z</div></div>` +
		`<div class="product cell"><div class="item-details"><div class="item-title">titlea</div></div></div>` +
		`<div class="job cell"><div class="item-description">` + strings.Join(jobs, "\n") + `</div></div>` +
		`<div class="qty cell">qtya</div><div class="unit cell">unita</div></div>`
	pdf, lines := renderGridRowSplit(t, gridRowSplitDoc(400, `<div class="v2-items-grid showjobs">`+gridRowSplitLabels+row+`</div>`))
	requirePrintedOnce(t, pdf, append(jobs, "Z", "titlea", "qtya", "unita", "endmarker")...)
	requireOnPages(t, lines, onPage{"Z", 1}, onPage{"titlea", 1}, onPage{"qtya", 1}, onPage{"unita", 1}, onPage{jobs[0], 1}, onPage{jobs[32], 2})

	firstX, firstOK := 0.0, false
	for _, l := range lines {
		if l.page == 0 {
			firstX, firstOK = l.x(jobs[0])
			if firstOK {
				break
			}
		}
	}
	nextX, nextOK := 0.0, false
	for _, l := range lines {
		if l.page != 1 {
			continue
		}
		for _, j := range jobs {
			if x, ok := l.x(j); ok {
				nextX, nextOK = x, true
				break
			}
		}
		if nextOK {
			break
		}
	}
	if !firstOK || !nextOK || math.Abs(firstX-nextX) > 0.5 {
		t.Errorf("jobs text starts at x=%.2f (found %v) on page 1 and x=%.2f (found %v) on page 2, want the same x", firstX, firstOK, nextX, nextOK)
	}

	// The badge is the leftmost tall fill on the first page.
	fills := filledPaths(t, pdf)
	var badge *filledPath
	for i, f := range fills {
		if f.page == 0 && f.box.y2-f.box.y1 > 20 && (badge == nil || f.box.x1 < badge.box.x1-0.01) {
			badge = &fills[i]
		}
	}
	if badge == nil {
		t.Fatal("no tall fill on page 1 for the index badge")
	}
	continued := false
	for _, f := range fills {
		if f.page == 1 && f.color == badge.color && f.box.y2-f.box.y1 > 20 &&
			math.Abs(f.box.x1-badge.box.x1) < 0.5 && math.Abs(f.box.x2-badge.box.x2) < 0.5 {
			continued = true
		}
	}
	if !continued {
		t.Errorf("the index badge strip (%s at x %.2f..%.2f) is not filled on page 2", badge.color, badge.box.x1, badge.box.x2)
	}
}
