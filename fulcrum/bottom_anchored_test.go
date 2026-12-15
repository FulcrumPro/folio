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

// TestBottomAnchoredAbsolutePosition: CSS `position: fixed; bottom: 0` places
// the BOTTOM edge of the element on the bottom edge of the page content box,
// the 40pt bottom margin here, and the element starts at the 40pt left margin.
// The .NET v3 sales, purchasing and shipping templates print their footer
// (`<div id="pageFooter">`) this way inside `@media print`.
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
	// PDF Y is bottom-up: the baseline sits just above the bottom margin,
	// by the descent and line gap within the element's box.
	if y < margin || y > margin+30 {
		t.Errorf("'FOOTER' rendered at Y=%.1fpt; expected %.0f–%.0fpt, bottom-anchored on the %.0fpt bottom margin",
			y, margin, margin+30, margin)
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
