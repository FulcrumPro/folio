// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"math"
	"slices"
	"testing"

	"github.com/carlos7ags/folio/reader"
)

// TestPreLineKeepsBreaksAndSpacesBesideLinks: under white-space: pre-line, a
// line break or space next to an inline element is kept, as in Chrome. folio
// trimmed every text node on its own, so the break after a link and the space
// before it were lost: the Fulcrum invoice legalese printed
// "see https://… Terms" as "seehttps://…Terms" on one line.
func TestPreLineKeepsBreaksAndSpacesBesideLinks(t *testing.T) {
	src := `<html><head><style>body{margin:0;font-size:10pt}.p{white-space:pre-line}</style></head><body>
<div class="p">Terms apply, see
<a href="https://example.test/terms">https://example.test/terms</a>
Terms end here.</div>
<div class="p">see this <a href="https://example.test">LINK</a>
NEXT</div>
<div>see this LINK</div>
</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var texts []string
	for _, l := range printedLines(t, pdf) {
		texts = append(texts, l.text)
	}
	for _, want := range []string{"https://example.test/terms", "Termsendhere.", "seethisLINK", "NEXT"} {
		if !slices.Contains(texts, want) {
			t.Errorf("no line reads %q; lines are %q", want, texts)
		}
	}

	// The link keeps the space before it: it starts where the same words
	// without white-space: pre-line put it.
	var linkX []float64
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	page, err := r.Page(0)
	if err != nil {
		t.Fatalf("page 0: %v", err)
	}
	spans, err := page.TextSpans()
	if err != nil {
		t.Fatalf("text spans: %v", err)
	}
	for _, s := range spans {
		if s.Text == "LINK" {
			linkX = append(linkX, s.X)
		}
	}
	if len(linkX) != 2 || math.Abs(linkX[0]-linkX[1]) > 0.5 {
		t.Errorf("LINK starts at x=%v, want the same x on both lines", linkX)
	}
}
