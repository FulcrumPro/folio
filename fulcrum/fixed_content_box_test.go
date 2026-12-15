// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"cmp"
	"math"
	"slices"
	"testing"
)

// The tests in this file pin the v0.9.1-fulcrum.44 position: fixed fix. When
// Chrome prints, it places a fixed box against the page content box, the area
// inside the @page margins, on every page, and resolves the box's percentage
// width against that area.
//
// The .NET DocGen Job traveler prints its header with `.page-header {
// position: fixed; top: 0; width: 100% }` under `@media print { @page {
// margin: 0.45in } }`, and the v3 documents print their footer with
// `.page-ender { position: fixed; width: 95% }`.

// markerLines returns the want first-page lines that print marker, from the
// top of the page down.
func markerLines(t *testing.T, pdf []byte, marker string, want int) []printedLine {
	t.Helper()
	var lines []printedLine
	for _, l := range printedLines(t, pdf) {
		if _, ok := l.x(marker); ok && l.page == 0 {
			lines = append(lines, l)
		}
	}
	if len(lines) != want {
		t.Fatalf("%d lines print %s on page 1, want %d", len(lines), marker, want)
	}
	slices.SortFunc(lines, func(a, b printedLine) int { return cmp.Compare(b.y, a.y) })
	return lines
}

// lineStarts returns where marker starts on each of the want first-page lines
// that print it, from the top of the page down. The lines print the same
// word, so it ends at the same x exactly when it starts at the same x.
func lineStarts(t *testing.T, pdf []byte, marker string, want int) []float64 {
	t.Helper()
	var xs []float64
	for _, l := range markerLines(t, pdf, marker, want) {
		x, _ := l.x(marker)
		xs = append(xs, x)
	}
	return xs
}

// markerLine returns the first printed line on page that holds marker.
func markerLine(t *testing.T, lines []printedLine, page int, marker string) printedLine {
	t.Helper()
	for _, l := range lines {
		if _, ok := l.x(marker); ok && l.page == page {
			return l
		}
	}
	t.Fatalf("%s not printed on page %d; lines: %+v", marker, page+1, lines)
	return printedLine{}
}

// TestFixedTopLeftMeasuresFromContentBox: a fixed box at top: 0; left: 0 starts
// at the top-left corner of the content box, and its width: 100% is the
// content width, so a right-aligned word inside it starts where the same
// right-aligned word in the flow starts. The @page rule sits inside @media
// print, as in the traveler, and its margins differ on every side: 30pt top,
// 40pt right, 50pt bottom, 60pt left. The content box of the 612 x 792pt page starts at x = 60
// and its top is at y = 762.
func TestFixedTopLeftMeasuresFromContentBox(t *testing.T) {
	const (
		contentLeft = 60.0
		contentTop  = 762.0
	)
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@media print {
			@page { size: auto; margin: 30pt 40pt 50pt 60pt; }
			.head { position: fixed; top: 0; left: 0; width: 100%; }
		}
		.end { text-align: right; }
	</style></head><body>
		<div class="head"><div>HEADLEFT</div><div class="end">ENDMARK</div></div>
		<div style="height:100pt"></div>
		<div class="end">ENDMARK</div>
	</body></html>`
	pdf := renderDocument(t, src)

	left := markerLine(t, printedLines(t, pdf), 0, "HEADLEFT")
	x, _ := left.x("HEADLEFT")
	if !near(x, contentLeft) {
		t.Errorf("HEADLEFT starts at x=%.1f, want the %.0fpt left margin", x, contentLeft)
	}
	if left.y > contentTop || left.y < contentTop-15 {
		t.Errorf("HEADLEFT baseline at y=%.1f, want just below the top margin at y=%.0f", left.y, contentTop)
	}

	xs := lineStarts(t, pdf, "ENDMARK", 2)
	if head, body := xs[0], xs[1]; math.Abs(head-body) > 0.5 {
		t.Errorf("ENDMARK starts at x=%.1f in the fixed box and at x=%.1f in the flow: width: 100%% of the fixed box is not the content width", head, body)
	}
}

// TestFixedPercentWidthResolvesOnce: a fixed box's percentage width resolves
// once, against the content width, as the same width does in the flow. The
// fixed box and the first flow box are both 95% wide, like the v3
// .page-ender, so the same right-aligned word starts at the same x in each.
// The second flow box is as wide as the content box, 512pt, so the word in it
// starts 5% of 512pt = 25.6pt further right.
func TestFixedPercentWidthResolvesOnce(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 30pt 40pt 50pt 60pt; }
		.foot { position: fixed; top: 0; left: 0; width: 95%; }
		.end { text-align: right; }
	</style></head><body>
		<div class="foot"><div class="end">ENDMARK</div></div>
		<div style="height:100pt"></div>
		<div style="width:95%"><div class="end">ENDMARK</div></div>
		<div class="end">ENDMARK</div>
	</body></html>`
	xs := lineStarts(t, renderDocument(t, src), "ENDMARK", 3)
	fixed, flow95, flow100 := xs[0], xs[1], xs[2]
	if math.Abs(fixed-flow95) > 0.5 {
		t.Errorf("ENDMARK starts at x=%.1f in the fixed box and at x=%.1f in the 95%% flow box: the fixed box is not 95%% of the content width", fixed, flow95)
	}
	if math.Abs(flow100-fixed-25.6) > 0.5 {
		t.Errorf("ENDMARK starts at x=%.1f in the fixed box and at x=%.1f in the full-width flow box, want 25.6pt apart", fixed, flow100)
	}
}

// TestFixedBoxFollowsEachPageMargins: a fixed box drawn on every page is
// placed against the content box of each page. The first page has wider
// margins (`@page :first`) than the second.
func TestFixedBoxFollowsEachPageMargins(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 30pt; }
		@page :first { margin: 80pt 30pt 30pt 100pt; }
		.head { position: fixed; top: 0; left: 0; }
	</style></head><body>
		<div class="head">HEADMARK</div>
		` + filler(50) + `
	</body></html>`
	pdf := renderDocument(t, src)
	lines := printedLines(t, pdf)
	for _, want := range []struct {
		page      int
		left, top float64
	}{
		{0, 100, 712},
		{1, 30, 762},
	} {
		l := markerLine(t, lines, want.page, "HEADMARK")
		x, _ := l.x("HEADMARK")
		if !near(x, want.left) {
			t.Errorf("page %d: HEADMARK starts at x=%.1f, want the %.0fpt left margin", want.page+1, x, want.left)
		}
		if l.y > want.top || l.y < want.top-15 {
			t.Errorf("page %d: HEADMARK baseline at y=%.1f, want just below the top margin at y=%.0f", want.page+1, l.y, want.top)
		}
	}
}

// TestFixedPercentOffsetsMeasureFromContentBox: a fixed box's percentage
// offsets resolve against the content box, the box they place it in. With
// margins of 30pt top, 40pt right, 50pt bottom and 60pt left, the content box
// is 512 x 712pt, from x = 60 and y = 50 to y = 762. top: 50%; left: 50% puts
// the box's top-left corner at x = 60 + 256 = 316, y = 762 - 356 = 406.
// right: 25%; bottom: 25% puts a 100pt box's left edge at x = 572 - 128 - 100
// = 344 and its bottom edge at y = 50 + 178 = 228.
func TestFixedPercentOffsetsMeasureFromContentBox(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 30pt 40pt 50pt 60pt; }
		.tl { position: fixed; top: 50%; left: 50%; }
		.br { position: fixed; right: 25%; bottom: 25%; width: 100pt; }
	</style></head><body>
		<div class="tl">PCTTOPLEFT</div>
		<div class="br">PCTBOTRIGHT</div>
		<p>BODYTEXT</p>
	</body></html>`
	lines := printedLines(t, renderDocument(t, src))

	tl := markerLine(t, lines, 0, "PCTTOPLEFT")
	if x, _ := tl.x("PCTTOPLEFT"); !near(x, 316) {
		t.Errorf("PCTTOPLEFT starts at x=%.1f, want 316", x)
	}
	if tl.y > 406 || tl.y < 406-15 {
		t.Errorf("PCTTOPLEFT baseline at y=%.1f, want just below y=406", tl.y)
	}

	br := markerLine(t, lines, 0, "PCTBOTRIGHT")
	if x, _ := br.x("PCTBOTRIGHT"); !near(x, 344) {
		t.Errorf("PCTBOTRIGHT starts at x=%.1f, want 344", x)
	}
	if br.y < 228 || br.y > 228+15 {
		t.Errorf("PCTBOTRIGHT baseline at y=%.1f, want just above y=228", br.y)
	}
}

// TestFixedGridKeepsItsWidth: a fixed grid is not a Div, and its width: 200pt
// still holds. Its two 1fr columns are 100pt wide each, from the left edge of
// the content box at x = 60.
func TestFixedGridKeepsItsWidth(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 30pt 40pt 50pt 60pt; }
		.grid { position: fixed; top: 0; left: 0; width: 200pt; display: grid; grid-template-columns: 1fr 1fr; }
	</style></head><body>
		<div class="grid"><div>GRIDA</div><div>GRIDB</div></div>
		<div style="height:100pt"></div>
		<p>BODYTEXT</p>
	</body></html>`
	lines := printedLines(t, renderDocument(t, src))
	for marker, want := range map[string]float64{"GRIDA": 60, "GRIDB": 160} {
		if x, _ := markerLine(t, lines, 0, marker).x(marker); !near(x, want) {
			t.Errorf("%s starts at x=%.1f, want %.0f", marker, x, want)
		}
	}
}

// TestFixedRightTableKeepsItsPercentWidth: a fixed table at bottom: 0;
// right: 0 with width: 50% is 50% of the 512pt content box, 256pt, once, and
// its right edge is the right edge of the content box. The same table in the
// flow starts at the left edge, so the word in its second cell starts
// 512 - 256 = 256pt further right in the fixed table, which sits on the 50pt
// bottom margin. The tables have a border and two cells, so they are tables,
// not layout wrappers. Their borders collapse, so no cell spacing narrows the
// width their minimum resolves against.
func TestFixedRightTableKeepsItsPercentWidth(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 30pt 40pt 50pt 60pt; }
		table { border-collapse: collapse; }
		.foot { position: fixed; bottom: 0; right: 0; }
	</style></head><body>
		<table border="1" style="width:50%"><tr><td>CELLA</td><td>TABLEMARK</td></tr></table>
		<table border="1" class="foot" style="width:50%"><tr><td>CELLA</td><td>TABLEMARK</td></tr></table>
	</body></html>`
	pdf := renderDocument(t, src)
	xs := lineStarts(t, pdf, "TABLEMARK", 2)
	if flow, fixed := xs[0], xs[1]; math.Abs(fixed-flow-256) > 0.5 {
		t.Errorf("TABLEMARK starts at x=%.1f in the flow table and at x=%.1f in the fixed table, want 256pt apart", flow, fixed)
	}
	if y := markerLines(t, pdf, "TABLEMARK", 2)[1].y; y < 50 || y > 50+25 {
		t.Errorf("fixed TABLEMARK baseline at y=%.1f, want just above the bottom margin at y=50", y)
	}
}

// TestFixedRightLayoutTableKeepsItsWidth: a borderless table with one cell is
// a layout wrapper, and its cell prints as block flow. Fixed at bottom: 0;
// right: 0 with width: 200pt, that flow is 200pt wide and ends at the right
// edge of the content box, so the same word starts 512 - 200 = 312pt further
// right than in the same table in the flow.
func TestFixedRightLayoutTableKeepsItsWidth(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 30pt 40pt 50pt 60pt; }
		.foot { position: fixed; bottom: 0; right: 0; width: 200pt; }
	</style></head><body>
		<table style="width:200pt"><tr><td>WRAPMARK</td></tr></table>
		<table class="foot"><tr><td>WRAPMARK</td></tr></table>
	</body></html>`
	pdf := renderDocument(t, src)
	xs := lineStarts(t, pdf, "WRAPMARK", 2)
	if flow, fixed := xs[0], xs[1]; math.Abs(fixed-flow-312) > 0.5 {
		t.Errorf("WRAPMARK starts at x=%.1f in the flow and at x=%.1f in the fixed box, want 312pt apart", flow, fixed)
	}
	if y := markerLines(t, pdf, "WRAPMARK", 2)[1].y; y < 50 || y > 50+25 {
		t.Errorf("fixed WRAPMARK baseline at y=%.1f, want just above the bottom margin at y=50", y)
	}
}

// TestAbsoluteInPositionedAncestorUnchanged is a control: position: absolute
// inside a positioned ancestor is placed against the ancestor, so left: 10pt
// puts it 10pt right of the ancestor's text.
func TestAbsoluteInPositionedAncestorUnchanged(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 40pt; }
	</style></head><body>
		<div style="position:relative">ANCHOR<div style="position:absolute;top:30pt;left:10pt">CHILD</div></div>
	</body></html>`
	pdf := renderDocument(t, src)
	lines := printedLines(t, pdf)
	anchor, _ := markerLine(t, lines, 0, "ANCHOR").x("ANCHOR")
	child, _ := markerLine(t, lines, 0, "CHILD").x("CHILD")
	if !near(anchor, 40) || !near(child, anchor+10) {
		t.Errorf("ANCHOR x=%.1f CHILD x=%.1f, want ANCHOR at the 40pt margin and CHILD 10pt right of it", anchor, child)
	}
}
