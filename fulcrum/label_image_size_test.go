// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import "testing"

// The tests in this file pin the v0.9.1-fulcrum.40 patch, found by printing a
// customizable job label whose template shows a 200px QR code and a part
// thumbnail. folio drew the unsized QR code far larger than Chrome, the label
// body no longer fitted above the footer, and the label printed blank except
// for its footer.

// TestUnsizedImageDrawsAtNaturalSize: an <img> with no width or height takes
// its natural size, one image pixel per CSS pixel (0.75pt). folio stretched it
// to the width of its container.
func TestUnsizedImageDrawsAtNaturalSize(t *testing.T) {
	src := `<html><head><style>body{margin:0;padding:0}</style></head><body>
		<div style="width:400pt"><img src="` + pngDataURI(200, 100) + `"></div>
	</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	_, w, ok := largestImageXW(pdf)
	if !ok {
		t.Fatal("image not drawn")
	}
	if !near(w, 150) {
		t.Errorf("image w=%.1f, want 150 (200px at 0.75pt per px)", w)
	}
}

// TestImageWidthAttributeIsPixels: the width attribute is in CSS pixels, so
// width="200" draws 150pt wide. folio read it as points.
func TestImageWidthAttributeIsPixels(t *testing.T) {
	src := `<html><head><style>body{margin:0;padding:0}</style></head><body>
		<div style="width:400pt"><img src="` + pngDataURI(400, 400) + `" width="200"></div>
	</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	_, w, ok := largestImageXW(pdf)
	if !ok {
		t.Fatal("image not drawn")
	}
	if !near(w, 150) {
		t.Errorf("image w=%.1f, want 150 (width=\"200\" is 200px)", w)
	}
}

// TestFloatMarginSitsOutsideShrinkToFitWidth: a shrink-to-fit float's margin
// is added outside its content width. folio took the label's `margin-left:
// 8px` out of the fitted width, so the QR code drew 6pt narrower than Chrome.
func TestFloatMarginSitsOutsideShrinkToFitWidth(t *testing.T) {
	src := `<html><head><style>body{margin:0;padding:0}</style></head><body>
		<div style="width:400pt">
			<div style="float:right;margin-left:8px"><div style="margin-bottom:2pt"><img src="` + pngDataURI(200, 100) + `" style="width:100pt"></div></div>
		</div>
	</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	x, w, ok := largestImageXW(pdf)
	if !ok {
		t.Fatal("image not drawn")
	}
	if !near(w, 100) || !near(x+w, containerRight) {
		t.Errorf("image x=%.1f w=%.1f right=%.1f, want w=100 against the right edge %.0f", x, w, x+w, containerRight)
	}
}

// TestGrownColumnItemKeepsFloatOverhang: in a fixed-height column that clips
// its overflow, a flex-grow item whose float is taller than the grown item
// still draws its content. folio grew the item to the free space, re-planned
// it at that height, found the float did not fit, and drew the item empty.
func TestGrownColumnItemKeepsFloatOverhang(t *testing.T) {
	src := `<html><head><style>body{margin:0;padding:0;font-size:10pt}</style></head><body>
		<div style="display:flex;flex-direction:column;width:300pt;height:100pt;overflow:hidden">
			<div style="display:flex;flex-grow:1">
				<div style="flex-grow:1">
					<div style="float:right;margin-left:8px"><div style="margin-bottom:2pt"><img src="` + pngDataURI(60, 180) + `" style="width:60pt;height:180pt"></div></div>
					<div>BODYROW</div>
				</div>
			</div>
			<div>FOOTERROW</div>
		</div>
	</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	body, footer := findTextY(pdf, "BODYROW"), findTextY(pdf, "FOOTERROW")
	if body < 0 {
		t.Fatal("BODYROW not drawn: the grown item lost its content")
	}
	if footer < 0 || footer >= body {
		t.Errorf("FOOTERROW y=%.1f, BODYROW y=%.1f, want the footer below the body", footer, body)
	}
	if _, _, ok := largestImageXW(pdf); !ok {
		t.Error("floated image not drawn")
	}
}
