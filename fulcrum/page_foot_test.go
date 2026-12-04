// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"fmt"
	"strings"
	"testing"
)

// The tests in this file pin the v0.9.1-fulcrum.41 patch: content that reached
// the foot of a page and was drawn below it, where the page clip hid it, or
// was not drawn at all. A browser moves such content to the next page.

const pageFootCSS = `body{margin:0;padding:0;font-size:10pt}`

// requirePrintedOnce fails the test for each marker that is not printed
// exactly once, inside the page and every clip in force where it is drawn.
func requirePrintedOnce(t *testing.T, pdf []byte, markers ...string) {
	t.Helper()
	lines := printedLines(t, pdf)
	for _, m := range markers {
		var at []string
		for _, l := range lines {
			if n := strings.Count(l.text, m); n > 0 {
				at = append(at, fmt.Sprintf("page %d y=%.1f x%d", l.page+1, l.y, n))
			}
		}
		if len(at) != 1 || !strings.HasSuffix(at[0], " x1") {
			t.Errorf("%q is printed at %v, want once", m, at)
		}
	}
}

// filler returns n blocks of 20pt each, so a fixture can bring the next block
// close to the page foot.
func filler(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `<div style="height:20pt">filler%02d</div>`, i)
	}
	return b.String()
}

// TestTableFirstRowMovesToNextPage: a table whose header and first body row
// do not fit at the foot of a page moves to the next page. folio always
// placed the first body row, so the row was drawn past the page foot and its
// last lines were lost.
func TestTableFirstRowMovesToNextPage(t *testing.T) {
	src := `<html><head><style>` + pageFootCSS + `</style></head><body>` + filler(30) + `
		<table style="width:100%;border-collapse:collapse">
			<thead><tr><th>Qty</th><th>Part</th></tr></thead>
			<tbody><tr><td>1</td><td>rowline1<br>rowline2<br>rowline3<br>rowline4<br>rowline5</td></tr></tbody>
		</table>
		<div>aftertable</div>
	</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	requirePrintedOnce(t, pdf, "filler29", "rowline1", "rowline5", "aftertable")
}

// TestKeepTogetherFlexAtPageFootIsKept: a break-inside: avoid block that
// holds a heading and a flex row, inside a wrapper box, reaches the foot of a
// page at every offset in a sweep. Its flex row (an operation's equipment and
// times on the work order) must print on one page or the next. folio dropped
// it when the heading fitted and the row did not.
func TestKeepTogetherFlexAtPageFootIsKept(t *testing.T) {
	for offset := 0; offset < 60; offset += 2 {
		t.Run(fmt.Sprintf("offset=%dpt", offset), func(t *testing.T) {
			src := `<html><head><style>` + pageFootCSS + `</style></head><body><div>` + filler(30) + `
				<div style="height:` + fmt.Sprint(offset) + `pt"></div>
				<div style="break-inside:avoid">
					<div style="margin:10px 10px 0 10px"><b>opname</b></div>
					<div style="display:flex;justify-content:space-between;margin:0 10px 10px 10px">
						<div>
							<div style="margin-bottom:10px">equipment</div>
							<div style="display:flex"><div style="width:70px;flex-shrink:0"><b>SETUP</b></div><div style="flex-shrink:0">setuptime</div></div>
							<div style="display:flex"><div style="width:50px;flex-shrink:0"><b>RUN</b></div><div style="flex-shrink:0">runtime</div></div>
						</div>
						<div style="width:70%"><div><b>DIRECTIONS</b></div><div>directions</div></div>
					</div>
				</div>
				<table style="width:100%"><tbody><tr><td>partrow</td></tr></tbody></table>
				<div>endmarker</div>
			</div></body></html>`
			pdf, err := renderHTMLToPDF(src)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			requirePrintedOnce(t, pdf, "opname", "equipment", "SETUPsetuptime", "RUNruntime", "DIRECTIONS", "partrow", "endmarker")
		})
	}
}

// TestFixedHeightBlockMovesToNextPage: a block with an explicit height that
// does not fit at the foot of a page moves to the next page, with or without
// break-inside: avoid, on its own or inside a box. folio placed it past the
// page foot and laid out the blocks after it below the page, where they never
// printed.
func TestFixedHeightBlockMovesToNextPage(t *testing.T) {
	for _, wrap := range []struct{ name, open, close string }{
		{"in the page", "", ""},
		{"in a box", `<div style="padding:1pt">`, `</div>`},
	} {
		for _, avoid := range []string{"break-inside:avoid", ""} {
			t.Run(wrap.name+" style="+avoid, func(t *testing.T) {
				src := `<html><head><style>` + pageFootCSS + `</style></head><body>` + wrap.open + filler(20) + `
					<div style="height:300pt;border:1px solid black;` + avoid + `">tallblockA</div>
					<div style="height:300pt;border:1px solid black;` + avoid + `">tallblockB</div>
					<div>endmarker</div>
				` + wrap.close + `</body></html>`
				pdf, err := renderHTMLToPDF(src)
				if err != nil {
					t.Fatalf("render: %v", err)
				}
				requirePrintedOnce(t, pdf, "filler19", "tallblockA", "tallblockB", "endmarker")
			})
		}
	}
}

// TestOverflowHiddenBoxSplitOverPagesClipsEachPart: an overflow: hidden box
// that runs over a page break clips each page's part to that part. folio
// sized the first page's box to the children placed before the one that
// split, so its clip hid the rows on the first page (the work order's
// MATERIALS box printed only its label there).
func TestOverflowHiddenBoxSplitOverPagesClipsEachPart(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<html><head><style>` + pageFootCSS + `
		.box{border:1px solid #ccc;border-radius:4px;overflow:hidden}
		.label{padding:8px 16px;background:#eee}
		.rows{padding:0 10px}
		.rows td{padding:10px 0}
	</style></head><body><div style="height:250pt">top</div>
	<div class="box"><div class="label">LABEL</div><div class="rows"><table style="width:100%"><tbody>`)
	var markers []string
	for i := range 24 {
		fmt.Fprintf(&b, `<tr><td>part%02d</td><td><div>first%02d</div><div>second%02d</div></td></tr>`, i, i, i)
		markers = append(markers, fmt.Sprintf("part%02d", i), fmt.Sprintf("second%02d", i))
	}
	b.WriteString(`</tbody></table></div></div><div>after</div></body></html>`)
	pdf, err := renderHTMLToPDF(b.String())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	requirePrintedOnce(t, pdf, append(markers, "LABEL", "after")...)
}

// TestTableFirstRowTallerThanPageStillSplitsTheRest: a first body row taller
// than a whole page cannot move anywhere better. It is drawn at the top of a
// page, and the rows after it still go to the following pages, also when the
// table is the first thing in a box.
func TestTableFirstRowTallerThanPageStillSplitsTheRest(t *testing.T) {
	for _, wrap := range []struct{ name, open, close string }{
		{"in the page", "", ""},
		{"in a box", `<div style="padding:1pt">`, `<div>afterbox</div></div>`},
	} {
		t.Run(wrap.name, func(t *testing.T) {
			var b strings.Builder
			b.WriteString(`<html><head><style>` + pageFootCSS + `</style></head><body>` + wrap.open)
			b.WriteString(`<table style="width:100%"><thead><tr><th>H</th></tr></thead><tbody>`)
			b.WriteString(`<tr><td>giantrow<div style="height:700pt"></div></td></tr>`)
			for i := range 30 {
				fmt.Fprintf(&b, `<tr><td>laterrow%02d</td></tr>`, i)
			}
			b.WriteString(`</tbody></table>` + wrap.close + `</body></html>`)
			pdf, err := renderHTMLToPDF(b.String())
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			requirePrintedOnce(t, pdf, "giantrow", "laterrow00", "laterrow29")
		})
	}
}

// TestListItemThatDoesNotFitMoves: a list item whose block content does not
// fit at the foot of a page (a table's first row, a box with an explicit
// height, a break-inside: avoid block) moves to the next page with its list.
// A list item whose content is taller than a whole page is still drawn.
func TestListItemThatDoesNotFitMoves(t *testing.T) {
	for _, tc := range []struct {
		name, before, item string
		markers            []string
	}{
		{"table at the foot", filler(30), `<table><thead><tr><th>H</th></tr></thead><tbody><tr><td>itemrow1<br>r2<br>r3<br>r4<br>itemrow5</td></tr></tbody></table>`, []string{"itemrow1", "itemrow5"}},
		{"fixed height at the foot", filler(30), `<div style="height:100pt;border:1px solid black">fixeditem</div>`, []string{"fixeditem"}},
		{"kept together at the foot", filler(30), `<div style="break-inside:avoid"><div>keptfirst</div><div>k2</div><div>k3</div><div>k4</div><div>k5</div><div>keptlast</div></div>`, []string{"keptfirst", "keptlast"}},
		{"table row taller than a page", "", `<table><tbody><tr><td>giantrow<div style="height:800pt"></div></td></tr><tr><td>laterrow</td></tr></tbody></table>`, []string{"giantrow", "laterrow"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := `<html><head><style>` + pageFootCSS + `</style></head><body>` + tc.before +
				`<ul><li>` + tc.item + `</li></ul><div>endmarker</div></body></html>`
			pdf, err := renderHTMLToPDF(src)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			requirePrintedOnce(t, pdf, append(tc.markers, "endmarker")...)
		})
	}
}
