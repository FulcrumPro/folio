// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"strings"
	"testing"
)

// The tests in this file pin the v0.9.1-fulcrum.44 position: fixed fix. When
// Chrome prints, it places a fixed box against the page content box, the area
// inside the @page margins, on every page, and resolves the box's percentage
// width against that area. folio placed it against the page edge and resolved
// `width: 100%` against the page width.
//
// The .NET DocGen Job traveler prints its header with `.page-header {
// position: fixed; top: 0; width: 100% }` under `@media print { @page {
// margin: 0.45in } }`; folio printed it tight against the page corner, in the
// margin.

// TestFixedTopLeftMeasuresFromContentBox: a fixed box at top: 0; left: 0 starts
// at the top-left corner of the content box, and its width: 100% is the
// content width, so right-aligned text inside it ends at the right margin. The
// @page rule sits inside @media print, as in the traveler, and its margins
// differ on every side: 30pt top, 40pt right, 50pt bottom, 60pt left. The
// content box of the 612 x 792pt page is x = 60..572 and its top is y = 762.
func TestFixedTopLeftMeasuresFromContentBox(t *testing.T) {
	const (
		contentLeft  = 60.0
		contentRight = 572.0
		contentTop   = 762.0
	)
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@media print {
			@page { size: auto; margin: 30pt 40pt 50pt 60pt; }
			.head { position: fixed; top: 0; left: 0; width: 100%; }
		}
		.end { text-align: right; }
	</style></head><body>
		<div class="head"><div>HEADLEFT</div><div class="end">HEADRIGHT</div></div>
		<div style="height:100pt"></div>
		<p>BODYTEXT</p>
	</body></html>`
	pdf := renderDocument(t, src)

	var left *printedLine
	lines := printedLines(t, pdf)
	for i := range lines {
		if _, ok := lines[i].x("HEADLEFT"); ok {
			left = &lines[i]
			break
		}
	}
	if left == nil {
		t.Fatalf("HEADLEFT not printed; lines: %+v", lines)
	}
	x, _ := left.x("HEADLEFT")
	if !near(x, contentLeft) {
		t.Errorf("HEADLEFT starts at x=%.1f, want the %.0fpt left margin", x, contentLeft)
	}
	// The first line's baseline sits one ascent below the top of the box.
	if left.y > contentTop || left.y < contentTop-15 {
		t.Errorf("HEADLEFT baseline at y=%.1f, want just below the top margin at y=%.0f", left.y, contentTop)
	}

	end := -1.0
	for _, s := range pageSpans(t, pdf) {
		if strings.TrimSpace(s.Text) == "HEADRIGHT" {
			end = s.X + s.Width
		}
	}
	if end < 0 {
		t.Fatal("HEADRIGHT not printed")
	}
	if end < contentRight-1.5 || end > contentRight+1.5 {
		t.Errorf("HEADRIGHT ends at x=%.1f, want the right margin at x=%.0f: width: 100%% is the content width", end, contentRight)
	}
}

// TestAbsoluteInPositionedAncestorUnchanged is a control: position: absolute
// inside a positioned ancestor is placed against the ancestor, as before the
// fix, so left: 10pt puts it 10pt right of the ancestor's text.
func TestAbsoluteInPositionedAncestorUnchanged(t *testing.T) {
	src := `<html><head><style>
		body{margin:0;padding:0;font-size:10pt}
		@page { margin: 40pt; }
	</style></head><body>
		<div style="position:relative">ANCHOR<div style="position:absolute;top:30pt;left:10pt">CHILD</div></div>
	</body></html>`
	pdf := renderDocument(t, src)
	xs := map[string]float64{}
	for _, l := range printedLines(t, pdf) {
		for _, m := range []string{"ANCHOR", "CHILD"} {
			if x, ok := l.x(m); ok {
				xs[m] = x
			}
		}
	}
	anchor, okA := xs["ANCHOR"]
	child, okC := xs["CHILD"]
	if !okA || !okC {
		t.Fatalf("markers missing: %v", xs)
	}
	if !near(anchor, 40) || !near(child, anchor+10) {
		t.Errorf("ANCHOR x=%.1f CHILD x=%.1f, want ANCHOR at the 40pt margin and CHILD 10pt right of it", anchor, child)
	}
}
