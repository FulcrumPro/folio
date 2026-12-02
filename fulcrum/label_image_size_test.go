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
// its overflow, a flex-grow item whose float fits the box but not the space
// left above the footer still draws its content, and the footer stays at the
// bottom of the box. folio grew the item to that space, re-planned it at that
// height, found the float did not fit, and drew the item empty, so the footer
// moved up to the top of the label. The markup is the customizable job label's.
func TestGrownColumnItemKeepsFloatOverhang(t *testing.T) {
	src := `<html><head><style>
		body { margin: 0; padding: 0; }
		.printlabel { width: 6in; height: 4in; padding: 8px 16px; overflow: hidden; display: flex; flex-direction: column; }
		.label-body { display: flex; flex-grow: 1; }
		.details { display: block; min-width: 0; max-width: 100%; line-height: 1.2; padding-right: 8px; flex-grow: 1; }
		.details > div:not(.right) { overflow: hidden; }
		.right { float: right; margin-left: 8px; text-align: right; }
		.right > div { margin-bottom: 10px; }
		.right > div:last-child { margin-bottom: 0; }
		.footer { display: flex; justify-content: space-between; border-top: 1px solid #C1C2CC; font-size: 8pt; }
	</style></head><body>
		<div class="printlabel">
			<div class="label-body"><div class="details">
				<div class="right">
					<div><img src="` + pngDataURI(100, 100) + `" style="width:150pt;height:150pt"></div>
					<div><img src="` + pngDataURI(100, 100) + `" style="width:110pt;height:110pt"></div>
				</div>
				<div style="font-size:16pt">BODYROW</div>
				<div style="font-size:16pt">second</div>
				<div style="font-size:16pt">third</div>
			</div></div>
			<div class="footer"><div>FOOTERROW</div><div>DATE</div></div>
		</div>
	</body></html>`
	pdf, err := renderHTMLToPDF(src)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if y := findTextY(pdf, "BODYROW"); y < 0 {
		t.Fatal("BODYROW not drawn: the grown label body lost its content")
	}
	// The 4in label spans y = 720 down to 432; the footer is its last line.
	if y := findTextY(pdf, "FOOTERROW"); y < 432 || y > 432+24 {
		t.Errorf("FOOTERROW y=%.1f, want it along the bottom of the label (y 432..456)", y)
	}
}
