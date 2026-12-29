// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
)

// The tests in this file pin the v0.9.1-fulcrum.45 patch: a row flex outside a
// grid that does not fit the room left on a page starts where it stands and
// continues on the next pages, as Chrome splits it. folio moved it whole to the
// next page, and drew one taller than a page past the page foot. The fixture copies the billing and shipping boxes of the v3 sales and
// purchasing documents, whose shipping note can be longer than a page.

const tallFlexRowCSS = `body{margin:0;padding:0;font-size:10pt}
.v3-info-wrapper{display:flex}
.v3-info-contain1{flex:1;display:flex;flex-direction:column}
.v3-info-contain2{flex:2;display:flex;flex-direction:column}
.v3-pdf-details-left{flex-grow:1;width:250px;margin-right:8px;border:1px solid #eae9ec;border-radius:2px}
.v3-pdf-details-right{flex-grow:2;display:block;border:1px solid #eae9ec;border-radius:2px}
.contain-1{padding:3px 8px 8px 8px;display:block}
.contain-2{padding:3px 8px 8px 8px;display:flex}
.contain-left{flex:0 0 calc(50% + 10px);min-width:0;max-width:none;padding-right:10px}
.contain-right{flex:2}
.shipping-note{display:block;margin-top:10px}`

const noteFiller = " xxxxxxxxxxxxxx"

// tallFlexRowDoc returns a document with a header block of the given height,
// the billing and shipping boxes with one note line per element of note (the filler leaves no room for two), and
// content after them.
func tallFlexRowDoc(headerPt int, note []string) string {
	return fmt.Sprintf(`<html><head><style>%s</style></head><body>
<div style="height:%dpt">headerblock</div>
<div class="v3-info-wrapper">
<div class="v3-info-contain1"><div>billinglabel</div><div class="v3-pdf-details-left"><div class="contain-1"><div>billingaddress</div></div></div></div>
<div class="v3-info-contain2"><div>shippinglabel</div><div class="v3-pdf-details-right"><div class="contain-2">
<div class="contain-left"><div class="v3-shipping"><div>shipaddress</div></div><div class="shipping-note"><div>notelabel</div>%s</div></div>
<div class="contain-right"><div>methodname</div></div>
</div></div></div>
</div>
<div>productrow</div><div>balancedue</div></body></html>`, tallFlexRowCSS, headerPt, strings.Join(note, noteFiller+"\n")+noteFiller)
}

func pageOf(t *testing.T, lines []printedLine, marker string) int {
	t.Helper()
	for _, l := range lines {
		if strings.Contains(l.text, marker) {
			return l.page + 1
		}
	}
	t.Fatalf("%q is not printed", marker)
	return 0
}

// TestFlexRowTallerThanPageSplitsAcrossPages: every note line and the content
// after the boxes prints once, in order, and the boxes start on the page of
// the header. The longest note needs the split on each page it reaches, not
// only on the first.
func TestFlexRowTallerThanPageSplitsAcrossPages(t *testing.T) {
	for _, n := range []int{60, 120, 200} {
		t.Run(fmt.Sprintf("%d lines", n), func(t *testing.T) {
			note := descLines("", n)
			pdf, lines := renderGridRowSplit(t, tallFlexRowDoc(130, note))
			requirePrintedOnce(t, pdf, append(note, "billingaddress", "shipaddress", "methodname", "productrow", "balancedue")...)
			requireReadingOrder(t, lines, append(append([]string{"headerblock", "shipaddress", "notelabel"}, note...), "productrow", "balancedue")...)
			requireOnPages(t, lines, onPage{"billingaddress", 1}, onPage{"shipaddress", 1}, onPage{"methodname", 1}, onPage{note[0], 1})
		})
	}
}

// TestFlexRowTallerThanPageFillsEachPage: the space above the note counts
// against the room left and the space below it does not, at any height of the
// header, so a part of the note
// always follows its label on the first page.
func TestFlexRowTallerThanPageFillsEachPage(t *testing.T) {
	note := descLines("", 90)
	for _, margin := range []string{"10px 0 0 0", "10px 0"} {
		for headerPt := 100; headerPt < 114; headerPt++ {
			src := strings.Replace(tallFlexRowDoc(headerPt, note), "margin-top:10px", "margin:"+margin, 1)
			_, lines := renderGridRowSplit(t, src)
			if got := pageOf(t, lines, note[35]); got != 1 {
				t.Errorf("margin %s, header of %dpt: note line 36 is on page %d, want 1", margin, headerPt, got)
			}
		}
	}
}

// TestFlexRowThatFitsAPageStartsWhereItStands: boxes that would fit a page of
// their own do not leave the first page with only the header.
func TestFlexRowThatFitsAPageStartsWhereItStands(t *testing.T) {
	note := descLines("", 45)
	pdf, lines := renderGridRowSplit(t, tallFlexRowDoc(130, note))
	requirePrintedOnce(t, pdf, append(note, "billingaddress", "shipaddress", "methodname", "productrow", "balancedue")...)
	requireOnPages(t, lines, onPage{"shipaddress", 1}, onPage{note[0], 1}, onPage{note[44], 2}, onPage{"balancedue", 2})
}

// TestFlexRowSplitsBetweenShortBlocks: the page break can fall between two
// one-line blocks of a box, such as the lines of an address. The line that
// does not fit goes on to the next page and the lines above it stay.
func TestFlexRowSplitsBetweenShortBlocks(t *testing.T) {
	note := descLines("", 45)
	src := strings.ReplaceAll(tallFlexRowDoc(130, note), noteFiller, "</div><div>")
	pdf, lines := renderGridRowSplit(t, src)
	requirePrintedOnce(t, pdf, append(note, "shipaddress", "methodname", "balancedue")...)
	requireReadingOrder(t, lines, append(append([]string{"shipaddress"}, note...), "balancedue")...)
	requireOnPages(t, lines, onPage{"shipaddress", 1}, onPage{note[0], 1}, onPage{note[44], 2})
}

// TestParagraphAtPageFootMovesToNextPage: a one-line paragraph with less than
// a line of room left prints on the next page, whatever the room, instead of
// under the clipped page foot.
func TestParagraphAtPageFootMovesToNextPage(t *testing.T) {
	for headerPt := 600; headerPt <= 648; headerPt += 4 {
		pdf, _ := renderGridRowSplit(t, fmt.Sprintf(`<html><head><style>%s</style></head><body><div style="height:%dpt">headerblock</div><div>firstrow</div><div>secondrow</div><div>thirdrow</div></body></html>`, tallFlexRowCSS, headerPt))
		requirePrintedOnce(t, pdf, "headerblock", "firstrow", "secondrow", "thirdrow")
	}
}

// TestFlexRowKeptTogetherMovesWhole is a control: break-inside: avoid keeps
// the boxes in one piece on the next page.
func TestFlexRowKeptTogetherMovesWhole(t *testing.T) {
	note := descLines("", 20)
	src := strings.Replace(tallFlexRowDoc(560, note), `class="v3-info-wrapper"`, `class="v3-info-wrapper" style="break-inside:avoid"`, 1)
	_, lines := renderGridRowSplit(t, src)
	requireOnPages(t, lines, onPage{"headerblock", 1}, onPage{"shipaddress", 2}, onPage{"methodname", 2}, onPage{note[0], 2}, onPage{note[19], 2}, onPage{"balancedue", 2})
}

// boxMarks counts what a page draws of the boxes on it: the long vertical
// sides, the long horizontal edges, and the boxes closed on all four sides. A
// closed box is one stroke; an open one is a strip or a line for each side.
type boxMarks struct{ sides, edges, closed int }

func boxMarksByPage(t *testing.T, pdf []byte) []boxMarks {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatal(err)
	}
	marks := make([]boxMarks, r.PageCount())
	for i := range marks {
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
		for _, s := range append(fills, strokes...) {
			wide, tall := s.box.x2-s.box.x1 > 50, s.box.y2-s.box.y1 > 50
			switch {
			case wide && tall:
				marks[i].closed++
			case wide:
				marks[i].edges++
			case tall:
				marks[i].sides++
			}
		}
	}
	return marks
}

// TestFlexRowSplitContinuesBoxes: the billing box, whose content ends on the
// first page, continues beside the note, and both boxes are open where a page
// break cuts them: two sides each on every page, a top edge on the first page
// and a bottom edge on the last.
func TestFlexRowSplitContinuesBoxes(t *testing.T) {
	pdf, _ := renderGridRowSplit(t, tallFlexRowDoc(130, descLines("", 120)))
	want := []boxMarks{{sides: 4, edges: 2}, {sides: 4}, {sides: 4, edges: 2}}
	if got := boxMarksByPage(t, pdf); !slices.Equal(got, want) {
		t.Errorf("boxes by page %+v, want %+v", got, want)
	}
}

// TestFlexRowSplitOpensItsOwnBox: a row flex with a border of its own is open
// at a page break too.
func TestFlexRowSplitOpensItsOwnBox(t *testing.T) {
	src := `<html><body style="font-size:10pt"><div style="display:flex;border:1px solid #eae9ec"><div style="flex:1;white-space:pre-wrap">` +
		strings.Join(descLines("", 120), "\n") + `</div><div style="flex:1">side</div></div></body></html>`
	pdf, _ := renderGridRowSplit(t, src)
	want := []boxMarks{{sides: 2, edges: 1}, {sides: 2}, {sides: 2, edges: 1}}
	if got := boxMarksByPage(t, pdf); !slices.Equal(got, want) {
		t.Errorf("boxes by page %+v, want %+v", got, want)
	}
}

// TestGridRowSplitOpensCellBoxes: the cells of a line item that a page break
// cuts are open there, the finished quantity cell as well as the description.
func TestGridRowSplitOpensCellBoxes(t *testing.T) {
	src := `<html><body style="font-size:10pt"><div style="display:grid;grid-template-columns:50% 50%">` +
		`<div style="border:1px solid #eaebef;border-radius:2px;white-space:pre-wrap">` + strings.Join(descLines("", 80), "\n") + `</div>` +
		`<div style="border:1px solid #eaebef;border-radius:2px">qty</div></div></body></html>`
	pdf, _ := renderGridRowSplit(t, src)
	want := []boxMarks{{sides: 4, edges: 2}, {sides: 4, edges: 2}}
	if got := boxMarksByPage(t, pdf); !slices.Equal(got, want) {
		t.Errorf("boxes by page %+v, want %+v", got, want)
	}
}
