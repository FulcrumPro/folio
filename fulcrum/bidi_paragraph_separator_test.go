// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
)

// gs1Code is the data of a GS1 barcode scan whose fields a scanner separates
// with U+001D (group separator), here at the start of the pasted text.
const gs1Code = "0112345678901231"

// TestGroupSeparatorStartingALinePrints pins the v0.9.1-fulcrum.43 patch: a
// line whose text starts with a Bidi paragraph separator lays out and prints.
// U+001D has Bidi class B. x/text's bidi package classifies runes only up to
// the first one, so a line that starts with it has no bidi runs, and
// resolveLineBidi panicked reading the direction of the first run.
func TestGroupSeparatorStartingALinePrints(t *testing.T) {
	t.Run("paragraph", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			dir  layout.Direction
		}{
			{"first line, auto", "\x1d" + gs1Code + " lot", layout.DirectionAuto},
			{"first line, ltr", "\x1d" + gs1Code + " lot", layout.DirectionLTR},
			{"first line, rtl", "\x1d" + gs1Code + " lot", layout.DirectionRTL},
			{"second line", "Lot\n\x1d" + gs1Code, layout.DirectionAuto},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p := layout.NewParagraph(tt.text, font.Helvetica, 12)
				p.SetDirection(tt.dir)
				doc := newDoc()
				doc.Add(p)
				pdf, err := doc.ToBytes()
				if err != nil {
					t.Fatalf("render: %v", err)
				}
				assertPrintsGS1Code(t, pdf)
			})
		}
	})
	t.Run("html", func(t *testing.T) {
		tests := []struct{ name, html string }{
			{"paragraph", "<p>\x1d" + gs1Code + " lot</p>"},
			{"rtl paragraph", `<p style="direction:rtl">` + "\x1d" + gs1Code + " lot</p>"},
			{"table cell", "<table><tr><td>\x1d" + gs1Code + "</td></tr></table>"},
			{"pre-line second line", `<div style="white-space:pre-line">Lot` + "\n\x1d" + gs1Code + "</div>"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				pdf, err := renderHTMLToPDF(`<html><body>` + tt.html + `</body></html>`)
				if err != nil {
					t.Fatalf("render: %v", err)
				}
				assertPrintsGS1Code(t, pdf)
			})
		}
	})
}

func assertPrintsGS1Code(t *testing.T, pdf []byte) {
	t.Helper()
	lines := pageLines(t, pdf)
	if !strings.Contains(strings.Join(lines, ""), gs1Code) {
		t.Errorf("lines = %q, want one that prints %q", lines, gs1Code)
	}
}
