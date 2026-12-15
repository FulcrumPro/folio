// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import "testing"

// The tests in this file pin the v0.9.1-fulcrum.44 float-run fix. A run of
// sibling floats is laid out as one flex row; left floats stack from the
// container's left edge and right floats from its right edge, as Chrome draws
// them. folio packed a run that mixed both sides from the left, so a right
// float sat beside the left floats instead of against the right edge.
//
// The .NET DocGen Job traveler header is the case found: `.jt-header-left {
// float: left; width: 54% }` and `.jt-data-points { float: right; width: 45%
// }`. Without a customer, PO, note or custom field, the left float is empty
// and generates no box, and Chrome prints the data points against the right
// edge; folio printed them at the left edge.
//
// Every test renders on US Letter with folio's default 72pt margins, inside a
// 400pt container that spans x = 72..472.

// floatRunDoc wraps floats in the 400pt container.
func floatRunDoc(floats string) string {
	return `<html><head><style>body{margin:0;padding:0;font-size:10pt}
		.wrap{width:400pt}
		.l{float:left}
		.r{float:right}
	</style></head><body>
		<div class="wrap">` + floats + `</div>
	</body></html>`
}

// floatRunXs renders src and returns where each marker starts.
func floatRunXs(t *testing.T, src string, markers ...string) map[string]float64 {
	t.Helper()
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	lines := printedLines(t, pdf)
	xs := make(map[string]float64, len(markers))
	for _, m := range markers {
		found := false
		for _, l := range lines {
			if x, ok := l.x(m); ok {
				xs[m], found = x, true
				break
			}
		}
		if !found {
			t.Fatalf("%s not printed; lines: %+v", m, lines)
		}
	}
	return xs
}

func requireXs(t *testing.T, got, want map[string]float64) {
	t.Helper()
	for m, x := range want {
		if !near(got[m], x) {
			t.Errorf("%s starts at x=%.1f, want %.1f (all: %v)", m, got[m], x, got)
		}
	}
}

// TestFloatRunRightFloatAfterEmptyLeftFloat: the traveler header without a
// customer. The empty left float generates no box, and the 45% right float
// sits against the right edge, at 472 - 180 = 292.
func TestFloatRunRightFloatAfterEmptyLeftFloat(t *testing.T) {
	src := floatRunDoc(`
			<div class="l" style="width:54%">
			</div>
			<div class="r" style="width:45%">RIGHTMARK</div>`)
	requireXs(t, floatRunXs(t, src, "RIGHTMARK"), map[string]float64{"RIGHTMARK": 292})
}

// TestFloatRunLeftAndRightFloats: a left float stays at the left edge and a
// right float goes to the right edge, with the free space between them.
func TestFloatRunLeftAndRightFloats(t *testing.T) {
	src := floatRunDoc(`
			<div class="l" style="width:30%">LEFTMARK</div>
			<div class="r" style="width:45%">RIGHTMARK</div>`)
	requireXs(t, floatRunXs(t, src, "LEFTMARK", "RIGHTMARK"), map[string]float64{
		"LEFTMARK":  72,
		"RIGHTMARK": 292,
	})
}

// TestFloatRunSidesIgnoreDOMOrder: in a run that mixes sides, the left floats
// stack from the left in DOM order and the right floats from the right in DOM
// order, wherever they sit in the run: the first right float is rightmost.
func TestFloatRunSidesIgnoreDOMOrder(t *testing.T) {
	src := floatRunDoc(`
			<div class="r" style="width:100pt">RONE</div>
			<div class="l" style="width:100pt">LONE</div>
			<div class="r" style="width:100pt">RTWO</div>`)
	requireXs(t, floatRunXs(t, src, "RONE", "LONE", "RTWO"), map[string]float64{
		"LONE": 72,
		"RTWO": 272,
		"RONE": 372,
	})
}

// TestFloatRunAllLeftUnchanged is a control: a run of left floats keeps DOM
// order from the left edge, as before the fix.
func TestFloatRunAllLeftUnchanged(t *testing.T) {
	src := floatRunDoc(`
			<div class="l" style="width:100pt">LONE</div>
			<div class="l" style="width:100pt">LTWO</div>`)
	requireXs(t, floatRunXs(t, src, "LONE", "LTWO"), map[string]float64{
		"LONE": 72,
		"LTWO": 172,
	})
}

// TestFloatRunAllRightUnchanged is a control: a run of right floats stacks
// from the right edge with the first in DOM order rightmost, as before the
// fix.
func TestFloatRunAllRightUnchanged(t *testing.T) {
	src := floatRunDoc(`
			<div class="r" style="width:100pt">RONE</div>
			<div class="r" style="width:100pt">RTWO</div>`)
	requireXs(t, floatRunXs(t, src, "RONE", "RTWO"), map[string]float64{
		"RONE": 372,
		"RTWO": 272,
	})
}
