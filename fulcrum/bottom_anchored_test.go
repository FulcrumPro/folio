package fulcrum

import (
	"testing"

	"github.com/carlos7ags/folio/tmpl"
)

// renderDocument lays src out as FulcrumProduct's pdfrender does, through
// tmpl.ConvertDocument with its default US Letter page and 36pt margins, and
// returns the PDF. @page rules in src replace the margins.
func renderDocument(t *testing.T, src string) []byte {
	t.Helper()
	doc, err := tmpl.ConvertDocument(src, nil)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	pdf, err := doc.ToBytes()
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	return pdf
}

// TestBottomAnchoredAbsolutePosition pins the v0.7.1-fulcrum.8 patch:
// CSS `position: fixed; bottom: 0` (and the absolute equivalent) must
// place the BOTTOM edge of the element at the requested Y, not the
// TOP. Before this patch, an inline footer with `bottom: 0` was
// drawn with its TOP at page Y=0 — placing the entire element below
// the page bottom and making it invisible.
//
// Symptom in production: the .NET v3 sales/purchasing/shipping
// templates declare a `<div id="pageFooter">` that becomes
// `position: fixed; bottom: 0` inside `@media print`. The footer
// holds "Last Modified by …" and "Powered By // fulcrum"; in folio
// it disappeared entirely because drawBlock placed it outside the
// rendered page area.
//
// Patch: thread a BottomAnchored flag through the html-converter →
// tmpl → document → layout chain. When set, the renderer adds the
// element's measured height to the requested Y before drawing so
// the bottom edge lands at Y instead of the top.
//
// Since v0.9.1-fulcrum.44 a fixed box is measured from the page content
// box, as Chrome prints it, so `bottom: 0` puts the bottom edge on the
// bottom margin (40pt here) and the box starts at the left margin.
func TestBottomAnchoredAbsolutePosition(t *testing.T) {
	const margin = 40.0
	src := `<html><head><style>
		@page { margin: 40pt; }
		.foot { position: fixed; bottom: 0; }
	</style></head><body>
		<p>main content</p>
		<div class="foot">FOOTER</div>
	</body></html>`
	pdf := renderDocument(t, src)
	y := findTextY(pdf, "FOOTER")
	if y < 0 {
		t.Fatalf("'FOOTER' not found in rendered PDF — element was dropped from output")
	}
	// PDF Y is bottom-up; bottom: 0 should place the element just above the
	// bottom margin (accounting for the font baseline within the element's
	// box). Before fulcrum.8 the element drew 10pt below the margin; before
	// fulcrum.44 it drew between 0 and 30pt, measured from the page edge.
	if y < margin || y > margin+30 {
		t.Errorf("'FOOTER' rendered at Y=%.1fpt; expected %.0f–%.0fpt, bottom-anchored on the %.0fpt bottom margin. Y below %.0f means the box is measured from the page edge or is not bottom-anchored.",
			y, margin, margin+30, margin, margin)
	}
	x := -1.0
	for _, l := range printedLines(t, pdf) {
		if lx, ok := l.x("FOOTER"); ok {
			x = lx
		}
	}
	if !near(x, margin) {
		t.Errorf("'FOOTER' starts at x=%.1f, want the %.0fpt left margin", x, margin)
	}
}
