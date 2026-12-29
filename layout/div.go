// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import folioimage "github.com/carlos7ags/folio/image"

// ResolvableLength is a length that resolves lazily against a container
// dimension at draw time. Defined in layout (rather than imported from
// html) so the layout package stays free of html-parsing concerns; the
// html package's cssLength satisfies this interface. Used by
// BackgroundImage.Position so that plain lengths and mixed-unit calc on
// background-position can be resolved against the background box, which
// is only known at draw time. See issue #266.
type ResolvableLength interface {
	// Resolve returns the length in PDF points. Percent leaves evaluate
	// against container; em / rem leaves against fontSize. Plain length
	// leaves (px, pt, mm, in, cm) ignore both arguments.
	Resolve(container, fontSize float64) float64
}

// BackgroundImage describes a background image for a Div container.
type BackgroundImage struct {
	Image    *folioimage.Image   // the image to draw
	Size     string              // "auto", "cover", "contain"
	SizeW    float64             // explicit width (0 = auto)
	SizeH    float64             // explicit height (0 = auto)
	Position [2]ResolvableLength // x, y; resolved against the background box at draw time
	FontSize float64             // font-size in points, for em/rem resolution of Position
	Repeat   string              // "no-repeat", "repeat", "repeat-x", "repeat-y"
}

// Padding defines the padding on each side of a container.
type Padding struct {
	Top    float64
	Right  float64
	Bottom float64
	Left   float64
}

// UniformPadding creates Padding with the same value on all sides.
func UniformPadding(p float64) Padding {
	return Padding{Top: p, Right: p, Bottom: p, Left: p}
}

// BoxShadow represents a CSS box-shadow effect.
type BoxShadow struct {
	OffsetX float64 // horizontal offset (positive = right)
	OffsetY float64 // vertical offset (positive = down)
	Blur    float64 // blur radius (approximate)
	Spread  float64 // expand/contract shadow size
	Color   Color   // shadow color
}

// Div is a generic block container that holds child elements.
// It supports borders, background color, padding, and margin,
// similar to an HTML <div>. All child elements are laid out
// vertically within the container's padded area.
type Div struct {
	elements      []Element
	padding       Padding
	borders       CellBorders
	background    *Color
	spaceBefore   float64
	spaceAfter    float64
	width         float64    // explicit outer width in points (0 = auto/fill available)
	widthPct      float64    // explicit outer width as fraction 0..1 (0 = not set)
	maxWidth      float64    // maximum outer width (0 = no limit)
	minWidth      float64    // minimum outer width (0 = no minimum)
	minHeight     float64    // minimum outer height (0 = no minimum)
	maxHeight     float64    // maximum outer height (0 = no limit)
	widthUnit     *UnitValue // lazy-resolved width (overrides width/widthPct when set)
	maxWidthUnit  *UnitValue // lazy-resolved max-width
	minWidthUnit  *UnitValue // lazy-resolved min-width
	minHeightUnit *UnitValue // lazy-resolved min-height
	maxHeightUnit *UnitValue // lazy-resolved max-height
	heightUnit    *UnitValue // lazy-resolved explicit height (forces exact height)
	// fillChildHeight stretches a lone height-settable child to this Div's inner
	// height when the Div has a (possibly forced) height. Set on the synthetic
	// wrapper Div that convertFlex creates around a flex with border-radius/etc.:
	// the flex IS the box, so when the wrapper is height-stretched (e.g. a grid
	// cell under align-items:stretch) the flex must fill it too — otherwise the
	// flex stays content-sized at the top and its align-items:center can't
	// vertically center the content (the v3 line-item index badge number).
	fillChildHeight bool
	aspectRatio     float64    // width/height ratio (0 = not set; CSS aspect-ratio)
	hCenter         bool       // true = horizontally center within parent (margin: auto)
	hRight          bool       // true = right-align within parent (margin-left: auto)
	borderRadius    [4]float64 // corner radii [TL, TR, BR, BL] (points, 0 = sharp)
	// Per-corner percentage radii (fraction 0..1; 0 = not a percentage).
	// A percentage resolves its horizontal radius against the box width and
	// its vertical radius against the box height at draw time, producing
	// elliptical corners (CSS Backgrounds & Borders L3 §5.1).
	borderRadiusPct [4]float64
	opacity         float64 // 0..1 (0 = default/opaque, meaning "not set")
	overflow        string  // "visible" (default), "hidden"
	boxShadows      []BoxShadow
	outlineWidth    float64
	outlineStyle    string
	outlineColor    Color
	outlineOffset   float64
	bgImage         *BackgroundImage
	clear           string // CSS clear: "left", "right", "both"
	structTag       string // custom structure tag for PDF/UA (empty = default "Div")

	// CSS position:relative offsets (visual only, don't affect layout flow).
	relOffsetX float64
	relOffsetY float64

	// marginLeft is a non-auto CSS horizontal left margin in points (may be
	// negative). It shifts the box right by marginLeft and, for an auto-width
	// box, narrows it by the same amount so the right edge stays put — a
	// negative value bleeds the box left of its container (the .NET DocGen v3
	// `.title-background { margin-left: -34px }` plate, and the old `.title-bar
	// { margin-left: -25px }`). Auto margins (centering) use hCenter/hRight.
	marginLeft float64

	// CSS transform support.
	transforms       []TransformOp
	transformOriginX float64 // in points, relative to element top-left
	transformOriginY float64

	// keepTogether prevents the Div from splitting across pages
	// (CSS page-break-inside: avoid). If true, the renderer moves
	// the entire Div to the next page rather than splitting it.
	keepTogether bool

	// shrinkToFit makes the Div size to its content (CSS fit-content)
	// when no explicit width is set, instead of filling the available
	// area width. Used for display:inline-block atomic boxes.
	shrinkToFit bool

	// Overlay children: absolutely positioned elements within this
	// containing block. They are laid out independently and placed at
	// fixed offsets (overlayX, overlayY) from the Div's top-left,
	// without affecting normal-flow layout.
	overlays []overlayChild

	// openTop and openBottom mark a side where the box continues on the page
	// before or after, so it draws no border and no rounded corners there.
	openTop, openBottom bool
}

// overlayChild is an absolutely positioned child element within a Div.
type overlayChild struct {
	elem         Element
	x            float64 // offset from containing block left edge (CSS left)
	y            float64 // offset from containing block top edge (CSS top)
	width        float64 // layout width (0 = use containing block width)
	rightAligned bool    // true when positioned with CSS right
	zIndex       int     // z-index for ordering
}

// NewDiv creates an empty Div container.
func NewDiv() *Div {
	return &Div{}
}

// Children returns the child elements of the Div.
func (d *Div) Children() []Element {
	return d.elements
}

// Add appends a child element to the Div.
func (d *Div) Add(e Element) *Div {
	d.elements = append(d.elements, e)
	return d
}

// AddOverlay adds an absolutely positioned child element that will be
// rendered at (x, y) relative to the Div's content area, without
// participating in normal flow layout. This implements CSS position:absolute
// within a containing block.
func (d *Div) AddOverlay(elem Element, x, y, width float64, rightAligned bool, zIndex int) *Div {
	d.overlays = append(d.overlays, overlayChild{
		elem: elem, x: x, y: y, width: width,
		rightAligned: rightAligned, zIndex: zIndex,
	})
	return d
}

// SetPadding sets uniform padding on all sides.
func (d *Div) SetPadding(p float64) *Div {
	d.padding = UniformPadding(p)
	return d
}

// SetPaddingAll sets different padding for each side.
func (d *Div) SetPaddingAll(p Padding) *Div {
	d.padding = p
	return d
}

// Padding returns the Div's per-side padding.
func (d *Div) Padding() Padding { return d.padding }

// SetBorders sets the borders around the Div.
func (d *Div) SetBorders(b CellBorders) *Div {
	d.borders = b
	return d
}

// SetBorder sets the same border on all four sides.
func (d *Div) SetBorder(b Border) *Div {
	d.borders = AllBorders(b)
	return d
}

// SetBackground sets the background fill color.
func (d *Div) SetBackground(c Color) *Div {
	d.background = &c
	return d
}

// Background returns a copy of the Div's background fill color, or nil if the
// Div has no background. A copy is returned so callers cannot mutate the Div's
// internal fill through the pointer. Provided for testing.
func (d *Div) Background() *Color {
	if d.background == nil {
		return nil
	}
	c := *d.background
	return &c
}

// SetSpaceBefore sets extra vertical space before the Div.
func (d *Div) SetSpaceBefore(pts float64) *Div {
	d.spaceBefore = pts
	return d
}

// SetSpaceAfter sets extra vertical space after the Div.
func (d *Div) SetSpaceAfter(pts float64) *Div {
	d.spaceAfter = pts
	return d
}

// GetSpaceBefore returns the extra vertical space before the Div.
func (d *Div) GetSpaceBefore() float64 { return d.spaceBefore }

// GetSpaceAfter returns the extra vertical space after the Div.
func (d *Div) GetSpaceAfter() float64 { return d.spaceAfter }

// SetWidth sets an explicit outer width for the Div (in points).
// When set, the Div will use exactly this width (clamped by maxWidth).
func (d *Div) SetWidth(pts float64) *Div {
	d.width = pts
	return d
}

// SetWidthPercent sets the outer width as a fraction of the available area width.
// pct is a value between 0 and 1 (e.g. 0.5 = 50%). Resolved at layout time.
func (d *Div) SetWidthPercent(pct float64) *Div {
	d.widthPct = pct
	return d
}

// SetMaxWidth sets the maximum outer width of the Div (in points).
// The Div will not exceed this width even if more space is available.
func (d *Div) SetMaxWidth(pts float64) *Div {
	d.maxWidth = pts
	return d
}

// SetMinWidth sets the minimum outer width of the Div (in points).
func (d *Div) SetMinWidth(pts float64) *Div {
	d.minWidth = pts
	return d
}

// SetMinHeight sets the minimum outer height of the Div (in points).
func (d *Div) SetMinHeight(pts float64) *Div {
	d.minHeight = pts
	return d
}

// SetMaxHeight sets the maximum outer height of the Div (in points).
func (d *Div) SetMaxHeight(pts float64) *Div {
	d.maxHeight = pts
	return d
}

// SetWidthUnit sets the width as a UnitValue, resolved lazily at layout time.
// Use Pt(v) for absolute points or Pct(v) for percentage of available width.
func (d *Div) SetWidthUnit(u UnitValue) *Div {
	d.widthUnit = &u
	return d
}

// ClearWidthUnit removes the explicit width, allowing the element to use the
// full available width from its parent layout area.
func (d *Div) ClearWidthUnit() {
	d.widthUnit = nil
	d.widthPct = 0
	d.width = 0
}

// SetMaxWidthUnit sets the max-width as a UnitValue, resolved at layout time.
func (d *Div) SetMaxWidthUnit(u UnitValue) *Div {
	d.maxWidthUnit = &u
	return d
}

// ClearMaxWidthUnit removes the explicit max-width, used when the constraint
// has been consumed by an outer layout (e.g. a FlexItem's main-axis clamp).
func (d *Div) ClearMaxWidthUnit() {
	d.maxWidthUnit = nil
}

// SetMinWidthUnit sets the min-width as a UnitValue, resolved at layout time.
func (d *Div) SetMinWidthUnit(u UnitValue) *Div {
	d.minWidthUnit = &u
	return d
}

// ClearMinWidthUnit removes the explicit min-width, used when the constraint
// has been consumed by an outer layout (e.g. a FlexItem's main-axis clamp).
func (d *Div) ClearMinWidthUnit() {
	d.minWidthUnit = nil
}

// SetMinHeightUnit sets the min-height as a UnitValue, resolved at layout time.
func (d *Div) SetMinHeightUnit(u UnitValue) *Div {
	d.minHeightUnit = &u
	return d
}

// SetHeightUnit sets an explicit height as a UnitValue, resolved at layout time.
// Forces the Div to this exact height (used for CSS height property).
func (d *Div) SetHeightUnit(u UnitValue) *Div {
	d.heightUnit = &u
	return d
}

// SetAspectRatio sets the width/height ratio for the Div (CSS aspect-ratio).
// When set and no explicit height is provided, the height is computed from
// the width: height = width / ratio. A value of 0 means no constraint.
func (d *Div) SetAspectRatio(ratio float64) *Div {
	d.aspectRatio = ratio
	return d
}

// SetMaxHeightUnit sets the max-height as a UnitValue, resolved at layout time.
func (d *Div) SetMaxHeightUnit(u UnitValue) *Div {
	d.maxHeightUnit = &u
	return d
}

// ForceHeight implements HeightSettable. Sets explicit height for cross-axis stretch.
func (d *Div) ForceHeight(u UnitValue) { d.heightUnit = &u }

// SetFillChildHeight makes a lone height-settable child stretch to this Div's
// inner height when the Div has a definite (explicit or forced) height. Used by
// the synthetic wrapper Div around a flex with visual styles, so the flex fills
// the wrapper when it is height-stretched.
func (d *Div) SetFillChildHeight(v bool) *Div { d.fillChildHeight = v; return d }

// ClearHeightUnit removes the explicit height, reverting to content-based sizing.
func (d *Div) ClearHeightUnit() {
	d.heightUnit = nil
}

// HasExplicitHeight returns true if the Div has an explicit CSS height set.
func (d *Div) HasExplicitHeight() bool { return d.heightUnit != nil }

// SetClear sets the CSS clear property ("left", "right", "both").
func (d *Div) SetClear(v string) *Div { d.clear = v; return d }

// ClearValue returns the CSS clear value.
func (d *Div) ClearValue() string { return d.clear }

// SetHCenter enables horizontal centering (margin: 0 auto behavior).
func (d *Div) SetHCenter(enabled bool) *Div {
	d.hCenter = enabled
	return d
}

// SetMarginLeft sets a non-auto CSS left margin in points (may be negative).
func (d *Div) SetMarginLeft(m float64) *Div { d.marginLeft = m; return d }

// SetHRight enables right-alignment (margin-left: auto behavior).
func (d *Div) SetHRight(enabled bool) *Div {
	d.hRight = enabled
	return d
}

// SetRelativeOffset sets position:relative offsets. The element is visually
// shifted by (dx, dy) without affecting layout flow.
func (d *Div) SetRelativeOffset(dx, dy float64) *Div {
	d.relOffsetX = dx
	d.relOffsetY = dy
	return d
}

// SetBorderRadius sets a uniform corner radius for all four corners (in points).
func (d *Div) SetBorderRadius(r float64) *Div {
	d.borderRadius = [4]float64{r, r, r, r}
	return d
}

// SetBorderRadiusPerCorner sets per-corner radii: top-left, top-right,
// bottom-right, bottom-left (matching CSS border-radius order).
func (d *Div) SetBorderRadiusPerCorner(tl, tr, br, bl float64) *Div {
	d.borderRadius = [4]float64{tl, tr, br, bl}
	return d
}

// SetBorderRadiusPercent sets per-corner percentage radii as fractions
// (0..1), indexed [TL, TR, BR, BL]; 0 means the corner is not a percentage.
// A percentage corner resolves rx against the box width and ry against the
// box height at draw time, yielding elliptical corners (e.g. 0.5 on a square
// box draws a circle; on a rectangle it draws a pill). It composes with
// SetBorderRadius / SetBorderRadiusPerCorner: a corner with a non-zero
// percentage overrides the absolute radius for that corner.
func (d *Div) SetBorderRadiusPercent(pct [4]float64) *Div {
	d.borderRadiusPct = pct
	return d
}

// BorderRadiusPercent returns the per-corner percentage radii as fractions
// (0..1), indexed [TL, TR, BR, BL]. A zero entry means the corner is driven
// by an absolute radius (or is sharp). Exposed for introspection and tests.
func (d *Div) BorderRadiusPercent() [4]float64 {
	return d.borderRadiusPct
}

// BorderRadii returns the per-corner radii in CSS order
// (top-left, top-right, bottom-right, bottom-left), in points. A value of 0
// means the corner is sharp. Provided for testing.
func (d *Div) BorderRadii() [4]float64 { return d.borderRadius }

// hasRadius returns true if any corner has a non-zero radius, whether
// absolute or percentage.
func (d *Div) hasRadius() bool {
	return d.borderRadius[0] > 0 || d.borderRadius[1] > 0 || d.borderRadius[2] > 0 || d.borderRadius[3] > 0 ||
		d.borderRadiusPct[0] > 0 || d.borderRadiusPct[1] > 0 || d.borderRadiusPct[2] > 0 || d.borderRadiusPct[3] > 0
}

// resolvedRadii returns the per-corner horizontal (rx) and vertical (ry)
// radii in points for a box of the given width and height. A percentage
// corner resolves rx = pct*w and ry = pct*h (elliptical); an absolute
// corner has rx == ry. Indexed [TL, TR, BR, BL].
func (d *Div) resolvedRadii(w, h float64) (rx, ry [4]float64) {
	for i := 0; i < 4; i++ {
		if d.borderRadiusPct[i] > 0 {
			rx[i] = d.borderRadiusPct[i] * w
			ry[i] = d.borderRadiusPct[i] * h
		} else {
			rx[i] = d.borderRadius[i]
			ry[i] = d.borderRadius[i]
		}
	}
	return rx, ry
}

// SetOpacity sets the opacity for the entire Div (0 = transparent, 1 = opaque).
func (d *Div) SetOpacity(o float64) *Div {
	d.opacity = o
	return d
}

// SetOverflow sets the overflow behavior ("visible" or "hidden").
// "hidden" clips child content to the Div's bounds.
func (d *Div) SetOverflow(v string) *Div {
	d.overflow = v
	return d
}

// SetKeepTogether prevents the Div from splitting across pages
// (CSS page-break-inside: avoid). If the Div doesn't fit on the
// current page, it moves to the next page instead of splitting.
func (d *Div) SetKeepTogether(v bool) *Div {
	d.keepTogether = v
	return d
}

// KeepTogether reports whether the Div should avoid splitting across pages.
func (d *Div) KeepTogether() bool {
	return d.keepTogether
}

// SetShrinkToFit enables shrink-to-fit (CSS fit-content) sizing. When enabled
// and no explicit width is set, the Div sizes to its content's max-content
// width (clamped to the available area) instead of filling the area width.
func (d *Div) SetShrinkToFit(v bool) *Div {
	d.shrinkToFit = v
	return d
}

// SetTag sets a custom PDF structure tag for accessibility (PDF/UA).
// Common tags: "Sect", "Art", "BlockQuote", "Caption", "Part".
// If empty, the default "Div" tag is used.
func (d *Div) SetTag(tag string) *Div {
	d.structTag = tag
	return d
}

// resolveTag returns the structure tag for this Div.
func (d *Div) resolveTag() string {
	if d.structTag != "" {
		return d.structTag
	}
	return "Div"
}

// SetBoxShadow sets a single box-shadow effect on the Div, replacing any
// previously set shadows. For multiple shadows, use AddBoxShadow.
func (d *Div) SetBoxShadow(shadow BoxShadow) *Div {
	d.boxShadows = []BoxShadow{shadow}
	return d
}

// AddBoxShadow appends a box-shadow effect. Multiple shadows are drawn
// in reverse order (last added is drawn first, appearing behind earlier ones),
// matching CSS stacking behavior.
func (d *Div) AddBoxShadow(shadow BoxShadow) *Div {
	d.boxShadows = append(d.boxShadows, shadow)
	return d
}

// SetOutline sets an outline around the Div (drawn outside the border edge).
func (d *Div) SetOutline(width float64, style string, color Color, offset float64) *Div {
	d.outlineWidth = width
	d.outlineStyle = style
	d.outlineColor = color
	d.outlineOffset = offset
	return d
}

// SetBackgroundImage sets a background image for the Div container.
func (d *Div) SetBackgroundImage(img *BackgroundImage) *Div {
	d.bgImage = img
	return d
}

// SetTransform sets the CSS transform operations for this Div.
func (d *Div) SetTransform(ops []TransformOp) *Div {
	d.transforms = ops
	return d
}

// SetTransformOrigin sets the transform origin point relative to the
// element's top-left corner (in points).
func (d *Div) SetTransformOrigin(x, y float64) *Div {
	d.transformOriginX = x
	d.transformOriginY = y
	return d
}

// Layout returns a single synthetic line representing the Div. It delegates
// to PlanLayout to compute dimensions.
func (d *Div) Layout(maxWidth float64) []Line {
	effectiveWidth := maxWidth
	if d.maxWidth > 0 && effectiveWidth > d.maxWidth {
		effectiveWidth = d.maxWidth
	}
	if d.minWidth > 0 && effectiveWidth < d.minWidth {
		effectiveWidth = d.minWidth
	}
	plan := d.PlanLayout(LayoutArea{Width: effectiveWidth, Height: 1e9})
	innerWidth := effectiveWidth - d.padding.Left - d.padding.Right
	totalHeight := plan.Consumed - d.spaceBefore - d.spaceAfter
	contentHeight := totalHeight - d.padding.Top - d.padding.Bottom

	return []Line{{
		Height:      totalHeight,
		IsLast:      true,
		SpaceBefore: d.spaceBefore,
		SpaceAfterV: d.spaceAfter,
		divRef: &divLayoutRef{
			div:           d,
			contentHeight: contentHeight,
			totalHeight:   totalHeight,
			innerWidth:    innerWidth,
			outerWidth:    effectiveWidth,
		},
	}}
}

// MinWidth implements Measurable. Returns padding + max child MinWidth,
// or the div's own explicit width if set.
func (d *Div) MinWidth() float64 {
	// Only absolute values are intrinsic. UnitPercent and UnitCalc both
	// depend on available width and contribute 0 here.
	if d.widthUnit != nil && d.widthUnit.Unit == UnitPoint {
		return d.widthUnit.Value
	}
	if d.width > 0 {
		return d.width
	}
	if d.minWidth > 0 {
		return d.minWidth
	}
	maxW := 0.0
	for _, elem := range d.elements {
		if m, ok := elem.(Measurable); ok {
			if w := m.MinWidth(); w > maxW {
				maxW = w
			}
		}
	}
	return maxW + d.padding.Left + d.padding.Right
}

// MaxWidth implements Measurable. Returns padding + max child MaxWidth,
// or the div's own explicit width if set.
func (d *Div) MaxWidth() float64 {
	// Mirrors MinWidth: UnitPercent and UnitCalc are non-intrinsic.
	if d.widthUnit != nil && d.widthUnit.Unit == UnitPoint {
		return d.widthUnit.Value
	}
	if d.width > 0 {
		return d.width
	}
	// Floats sit side by side with the in-flow content, so the max-content
	// width is the floats' widths added to the widest in-flow child.
	maxW, floats := 0.0, 0.0
	for _, elem := range d.elements {
		m, ok := elem.(Measurable)
		if !ok {
			continue
		}
		if _, isFloat := elem.(*Float); isFloat {
			floats += m.MaxWidth()
		} else if w := m.MaxWidth(); w > maxW {
			maxW = w
		}
	}
	return maxW + floats + d.padding.Left + d.padding.Right
}

// HasAutoWidth reports whether the box has no explicit, percentage or
// fit-content width, so it fills whatever width its container gives it.
func (d *Div) HasAutoWidth() bool {
	return d.widthUnit == nil && d.widthPct == 0 && d.width == 0 && !d.shrinkToFit
}

// PlanLayout implements Element. A Div splits its children across pages.
func (d *Div) PlanLayout(area LayoutArea) LayoutPlan {
	plan := d.planBox(area)
	if area.Fragment && !area.Force && refusesFoot(d, plan, area.Height) {
		return LayoutPlan{Status: LayoutNothing}
	}
	if d.heightUnit != nil && outgrowsPage(area, plan) {
		auto := *d
		auto.heightUnit = nil
		area.Fragment = true
		return auto.planBox(area)
	}
	return plan
}

func (d *Div) planBox(area LayoutArea) LayoutPlan {
	effectiveWidth := area.Width

	// An auto-width box (no explicit/percent/fit-content width) fills the
	// available area minus its left margin, so a non-zero margin-left shifts the
	// left edge while the right edge stays put (negative margin widens / bleeds
	// left). Boxes with a resolved width keep that width and only shift.
	autoWidth := d.HasAutoWidth()
	if autoWidth && d.marginLeft != 0 {
		effectiveWidth = area.Width - d.marginLeft
	}

	// Resolve width: prefer UnitValue (lazy), fall back to legacy fields.
	if d.widthUnit != nil {
		effectiveWidth = d.widthUnit.Resolve(area.Width)
	} else if d.widthPct > 0 {
		effectiveWidth = area.Width * d.widthPct
	} else if d.width > 0 {
		effectiveWidth = d.width
	} else if d.shrinkToFit {
		// CSS fit-content: size to the content's max-content width, but
		// never exceed the available area. MaxWidth() already includes
		// horizontal padding, so it yields an outer width consistent with
		// effectiveWidth. Explicit min/max-width clamping below still runs.
		fitContent := d.MaxWidth()
		// Circular-dependency fallback: MaxWidth() deliberately treats
		// percentage/calc-width children as non-intrinsic (they depend on
		// the very width we are trying to compute), so it returns only this
		// box's own horizontal padding when there is no intrinsic content
		// width. Shrinking to that would collapse the box to an invisible
		// sliver. When the fit-content width is no wider than our own
		// horizontal padding, fall back to filling the available area.
		if fitContent <= d.padding.Left+d.padding.Right {
			fitContent = area.Width
		} else if fitContent > area.Width {
			fitContent = area.Width
		}
		effectiveWidth = fitContent
	}

	// Resolve max-width.
	maxW := d.maxWidth
	if d.maxWidthUnit != nil {
		maxW = d.maxWidthUnit.Resolve(area.Width)
	}
	if maxW > 0 && effectiveWidth > maxW {
		effectiveWidth = maxW
	}

	// Resolve min-width.
	minW := d.minWidth
	if d.minWidthUnit != nil {
		minW = d.minWidthUnit.Resolve(area.Width)
	}
	if minW > 0 && effectiveWidth < minW {
		effectiveWidth = minW
	}
	innerWidth := effectiveWidth - d.padding.Left - d.padding.Right
	innerHeight := area.Height - d.padding.Top - d.padding.Bottom
	if area.Fragment {
		innerHeight = area.Height - d.spaceBefore - d.padding.Top
	}
	if innerHeight < 0 {
		innerHeight = 0
	}

	// If the div has an explicit height, use it to constrain children
	// so that percentage heights resolve against the container, not the
	// remaining page height.
	if d.heightUnit != nil {
		resolvedH := d.heightUnit.Resolve(area.Height)
		innerHeight = resolvedH - d.padding.Top - d.padding.Bottom
		if innerHeight < 0 {
			innerHeight = 0
		}
	}

	// Synthetic flex wrapper: stretch the lone flex child to fill this Div's
	// (forced/explicit) inner height so it occupies the whole box and its
	// cross-axis alignment (align-items) applies over the full height. Only
	// when this Div has a definite height; otherwise the child sizes to content.
	if d.fillChildHeight && d.heightUnit != nil && len(d.elements) == 1 && innerHeight > 0 {
		if hs, ok := d.elements[0].(HeightSettable); ok && !hs.HasExplicitHeight() {
			hs.ForceHeight(Pt(innerHeight))
			defer hs.ClearHeightUnit()
		}
	}

	// The room in a box of explicit height is the box's own: content that
	// does not fit it overflows the box and does not go on to the next page.
	fragment := area.Fragment && d.heightUnit == nil

	// Lay out children within the inner area.
	var fittedBlocks []PlacedBlock
	var overflowElements []Element
	curY := d.padding.Top
	remaining := innerHeight

	allFit := true
	trailing := 0.0 // space below the last child
	overflowStartIdx := -1
	var floats boxFloats
	for idx, elem := range d.elements {
		if cl, ok := elem.(Clearable); ok {
			if below := floats.clearance(cl.ClearValue(), curY); below > 0 {
				curY += below
				remaining -= below
			}
		}
		left, right := floats.intrusion(curY)
		// The first child of a box that is first on its page is first on
		// the page too.
		force := area.Force && len(fittedBlocks) == 0 && d.heightUnit == nil
		plan := planItem(elem, LayoutArea{Width: max(innerWidth-left-right, 0), Height: remaining, Force: force, Fragment: fragment})
		if (left > 0 || right > 0) && planWidth(plan) > innerWidth-left-right+0.01 {
			// A box too wide for the space beside the floats (an explicit
			// width) keeps its own place, as before floats narrowed siblings.
			left = 0
			plan = planItem(elem, LayoutArea{Width: innerWidth, Height: remaining, Force: force, Fragment: fragment})
		}
		if d.heightUnit != nil && plan.Status != LayoutFull {
			// Content that does not fit the box is drawn past its edge, as in a
			// browser.
			plan = elem.PlanLayout(LayoutArea{Width: max(innerWidth-left-right, 0), Height: 1e9})
		}
		// A child box with an explicit height that does not fit moves to the next
		// page with the children after it, as the renderer moves such a
		// box at the top level. Inside a box of explicit height the room is
		// the box's own, and a child taller than it overflows it instead.
		if d.heightUnit == nil && !force && explicitHeightOverflows(elem, plan, remaining) {
			plan = LayoutPlan{Status: LayoutNothing}
		}
		floats.add(plan.Blocks, curY)

		switch plan.Status {
		case LayoutFull:
			for _, block := range plan.Blocks {
				block.X += d.padding.Left + left
				block.Y += curY
				fittedBlocks = append(fittedBlocks, block)
			}
			curY += plan.Consumed
			remaining -= plan.Consumed
			trailing = trailingSpace(elem)

		case LayoutPartial:
			for _, block := range plan.Blocks {
				block.X += d.padding.Left + left
				block.Y += curY
				fittedBlocks = append(fittedBlocks, block)
			}
			// The box on this page holds the part that fitted, so its
			// background, border and overflow clip cover that part.
			curY += plan.Consumed
			allFit = false
			trailing = 0
			overflowStartIdx = idx
			if plan.Overflow != nil {
				overflowElements = append(overflowElements, plan.Overflow)
			}

		case LayoutNothing:
			allFit = false
			overflowStartIdx = idx
			overflowElements = append(overflowElements, elem)
		}

		if !allFit {
			break
		}
	}

	// Add remaining un-laid-out siblings to overflow.
	if overflowStartIdx >= 0 && overflowStartIdx+1 < len(d.elements) {
		overflowElements = append(overflowElements, d.elements[overflowStartIdx+1:]...)
	}

	totalH := curY + d.padding.Bottom
	if fragment {
		totalH = boxHeightAtFoot(totalH, trailing+d.padding.Bottom, d.padding.Top+innerHeight)
	}

	// Apply explicit height if set (CSS height property).
	if d.heightUnit != nil {
		totalH = d.heightUnit.Resolve(area.Height)
	} else if d.aspectRatio > 0 {
		// CSS aspect-ratio: derive height from width when no explicit height.
		totalH = effectiveWidth / d.aspectRatio
	}

	// Apply min-height / max-height constraints (prefer UnitValue).
	mh := d.minHeight
	if d.minHeightUnit != nil {
		mh = d.minHeightUnit.Resolve(area.Height)
	}
	if mh > 0 && totalH < mh {
		totalH = mh
	}
	xh := d.maxHeight
	if d.maxHeightUnit != nil {
		xh = d.maxHeightUnit.Resolve(area.Height)
	}
	if xh > 0 && totalH > xh {
		totalH = xh
	}

	// Wrap fitted content in a container block with background + borders.
	capturedDiv := d.openAtBreaks(area.Fragment && !allFit)
	capturedTotalH := totalH
	capturedOuterW := effectiveWidth

	// Horizontal alignment via auto margins, plus a non-auto left margin that
	// shifts the box (negative bleeds it left of the container).
	xPos := d.relOffsetX + d.marginLeft
	if d.hCenter && effectiveWidth < area.Width {
		xPos += (area.Width - effectiveWidth) / 2
	} else if d.hRight && effectiveWidth < area.Width {
		xPos += area.Width - effectiveWidth
	}

	containerBlock := PlacedBlock{
		X: xPos, Y: d.spaceBefore + d.relOffsetY, Width: effectiveWidth, Height: totalH,
		Tag: d.resolveTag(), clips: d.overflow == "hidden",
		Draw: func(ctx DrawContext, absX, absTopY float64) {
			bottomY := absTopY - capturedTotalH
			hasR := capturedDiv.hasRadius()
			// Resolve per-corner rx/ry against the final box size: percentage
			// corners become elliptical (rx=pct*w, ry=pct*h), absolute corners
			// stay circular (rx==ry).
			rx, ry := capturedDiv.resolvedRadii(capturedOuterW, capturedTotalH)

			// Apply CSS transform if set.
			if len(capturedDiv.transforms) > 0 {
				ctx.Stream.SaveState()
				// Transform-origin: translate to origin, apply transform, translate back.
				// Origin is relative to element top-left; convert to PDF coords.
				ox := absX + capturedDiv.transformOriginX
				oy := absTopY - capturedDiv.transformOriginY
				// 1. Translate to origin.
				ctx.Stream.ConcatMatrix(1, 0, 0, 1, ox, oy)
				// 2. Apply combined transform matrix.
				a, b, c, d, e, f := ComputeTransformMatrix(capturedDiv.transforms)
				ctx.Stream.ConcatMatrix(a, b, c, d, e, f)
				// 3. Translate back.
				ctx.Stream.ConcatMatrix(1, 0, 0, 1, -ox, -oy)
			}

			// Apply opacity via ExtGState if set.
			if capturedDiv.opacity > 0 && capturedDiv.opacity < 1 {
				gsName := registerOpacity(ctx.Page, capturedDiv.opacity)
				ctx.Stream.SaveState()
				ctx.Stream.SetExtGState(gsName)
			}

			// Draw box-shadows before background/content (reverse order = CSS stacking).
			for i := len(capturedDiv.boxShadows) - 1; i >= 0; i-- {
				drawBoxShadow(ctx, &capturedDiv.boxShadows[i], absX, bottomY, capturedOuterW, capturedTotalH)
			}

			// overflow:hidden — set clipping path.
			if capturedDiv.overflow == "hidden" {
				ctx.Stream.SaveState()
				if hasR {
					ctx.Stream.RoundedRectPerCornerXY(absX, bottomY, capturedOuterW, capturedTotalH, rx, ry)
				} else {
					ctx.Stream.Rectangle(absX, bottomY, capturedOuterW, capturedTotalH)
				}
				ctx.Stream.ClipNonZero()
				ctx.Stream.EndPath()
			}

			if capturedDiv.background != nil {
				ctx.Stream.SaveState()
				setFillColor(ctx.Stream, *capturedDiv.background)
				if hasR {
					ctx.Stream.RoundedRectPerCornerXY(absX, bottomY, capturedOuterW, capturedTotalH, rx, ry)
				} else {
					ctx.Stream.Rectangle(absX, bottomY, capturedOuterW, capturedTotalH)
				}
				ctx.Stream.Fill()
				ctx.Stream.RestoreState()
			}

			// Draw background image after background color, before borders.
			// The bgimage rounded clip is single-radius (rx[0]); elliptical /
			// per-corner clipping for background images is a separate
			// enhancement and is not expanded here.
			if capturedDiv.bgImage != nil && capturedDiv.bgImage.Image != nil {
				drawBackgroundImage(ctx, capturedDiv.bgImage, absX, bottomY, capturedOuterW, capturedTotalH, rx[0])
			}

			if hasR {
				drawRoundedBorders(ctx.Stream, capturedDiv.borders, absX, bottomY, capturedOuterW, capturedTotalH, rx, ry)
			} else {
				drawCellBorders(ctx.Stream, capturedDiv.borders, absX, bottomY, capturedOuterW, capturedTotalH)
			}

			// Draw outline after borders.
			if capturedDiv.outlineWidth > 0 {
				drawOutline(ctx, capturedDiv.outlineWidth, capturedDiv.outlineStyle, capturedDiv.outlineColor, capturedDiv.outlineOffset, absX, bottomY, capturedOuterW, capturedTotalH)
			}
		},
		PostDraw: func(ctx DrawContext, absX, absTopY float64) {
			// Restore clipping state.
			if capturedDiv.overflow == "hidden" {
				ctx.Stream.RestoreState()
			}
			// Restore opacity state.
			if capturedDiv.opacity > 0 && capturedDiv.opacity < 1 {
				ctx.Stream.RestoreState()
			}
			// Restore transform state.
			if len(capturedDiv.transforms) > 0 {
				ctx.Stream.RestoreState()
			}
		},
		Children: fittedBlocks,
	}

	// Lay out overlay children (position:absolute within this containing block).
	// Overlays are positioned at fixed offsets and don't affect normal flow.
	for _, ov := range d.overlays {
		ovWidth := ov.width
		if ovWidth <= 0 {
			ovWidth = innerWidth
		}
		ovPlan := ov.elem.PlanLayout(LayoutArea{Width: ovWidth, Height: totalH})
		for _, block := range ovPlan.Blocks {
			if ov.rightAligned {
				// CSS right: position from the right edge of the containing block.
				elemWidth := block.Width
				if elemWidth <= 0 {
					elemWidth = ovWidth
				}
				block.X += effectiveWidth - ov.x - elemWidth
			} else {
				block.X += d.padding.Left + ov.x
			}
			block.Y += d.padding.Top + ov.y
			containerBlock.Children = append(containerBlock.Children, block)
		}
	}

	consumed := d.spaceBefore + totalH + d.spaceAfter
	blocks := []PlacedBlock{containerBlock}

	if allFit {
		return LayoutPlan{Status: LayoutFull, Consumed: consumed, Blocks: blocks}
	}

	// Nothing fit: the first in-flow child overflowed before any content was
	// placed (fittedBlocks is empty). Report LayoutNothing rather than
	// LayoutPartial with an empty container box, so the renderer relocates the
	// whole Div to a fresh page (where its content fits) or force-renders it
	// when alone at page top. A LayoutPartial that placed nothing makes no
	// progress — the renderer would draw an empty box, start a new page,
	// re-queue the same overflow, and loop when the content is taller than a
	// page. This also lets an atomic flex child's LayoutNothing propagate so the
	// v3 no-break totals wrapper relocates whole instead of dropping rows.
	if len(fittedBlocks) == 0 {
		return LayoutPlan{Status: LayoutNothing}
	}

	overflow := d.continuation(overflowElements)
	if area.Fragment {
		// The space after the box follows its last part.
		consumed -= d.spaceAfter
		overflow.openTop = true
		overflow.padding.Top = 0
	}
	if d.shrinkToFit {
		// The content left would size the box to another width.
		overflow.width = effectiveWidth
	}
	return LayoutPlan{Status: LayoutPartial, Consumed: consumed, Blocks: blocks, Overflow: overflow}
}

// openAtBreaks returns the box to draw for this part of the Div: without the
// border and the rounded corners of a side where the box continues on another
// page, as Chrome draws it (box-decoration-break: slice).
func (d *Div) openAtBreaks(continues bool) *Div {
	below := continues || d.openBottom
	if !d.openTop && !below {
		return d
	}
	c := *d
	if d.openTop {
		c.borders.Top = Border{}
		c.borderRadius[0], c.borderRadius[1] = 0, 0
		c.borderRadiusPct[0], c.borderRadiusPct[1] = 0, 0
	}
	if below {
		c.borders.Bottom = Border{}
		c.borderRadius[2], c.borderRadius[3] = 0, 0
		c.borderRadiusPct[2], c.borderRadiusPct[3] = 0, 0
	}
	return &c
}

// continuation returns the box of the Div's part on the next page, holding
// elements. It keeps the box styles and the width; the space before stays with
// the first part.
func (d *Div) continuation(elements []Element) *Div {
	return &Div{
		elements:        elements,
		padding:         d.padding,
		borders:         d.borders,
		background:      d.background,
		bgImage:         d.bgImage,
		spaceAfter:      d.spaceAfter,
		width:           d.width,
		widthPct:        d.widthPct,
		widthUnit:       d.widthUnit,
		minWidth:        d.minWidth,
		minWidthUnit:    d.minWidthUnit,
		maxWidth:        d.maxWidth,
		maxWidthUnit:    d.maxWidthUnit,
		hCenter:         d.hCenter,
		hRight:          d.hRight,
		shrinkToFit:     d.shrinkToFit,
		fillChildHeight: d.fillChildHeight,
		borderRadius:    d.borderRadius,
		borderRadiusPct: d.borderRadiusPct,
		overflow:        d.overflow,
		opacity:         d.opacity,
		boxShadows:      d.boxShadows,
		outlineWidth:    d.outlineWidth,
		outlineStyle:    d.outlineStyle,
		outlineColor:    d.outlineColor,
		outlineOffset:   d.outlineOffset,
		marginLeft:      d.marginLeft,
	}
}

// emptyContinuation returns the Div's box with none of its content, for a
// stretched box whose content finished on this page while its row continues
// on the next.
func (d *Div) emptyContinuation() *Div {
	c := d.continuation(nil)
	c.openTop = true
	return c
}

// divLayoutRef carries Div-specific rendering data on a Line.
type divLayoutRef struct {
	div           *Div
	contentHeight float64
	totalHeight   float64
	innerWidth    float64
	outerWidth    float64
}

// boxFloats tracks the floats placed so far among a box's children, so later
// siblings lay out in the width beside them (CSS 2.1 §9.5) instead of under
// them. A sibling that starts beside a float stays narrowed for its whole
// height, as the page-level flow loop in render_plans.go does.
type boxFloats []boxFloat

type boxFloat struct {
	side   FloatSide
	width  float64
	bottom float64 // Y within the box where the float ends
}

// add records the float blocks of a child placed at y.
func (fs *boxFloats) add(blocks []PlacedBlock, y float64) {
	for _, b := range blocks {
		if b.floatInfo != nil {
			*fs = append(*fs, boxFloat{side: b.floatInfo.side, width: b.floatInfo.floatWidth, bottom: y + b.floatInfo.height})
		}
	}
}

// clearance returns how far below y a box with the given CSS clear value
// must move to sit under the floats it clears.
func (fs boxFloats) clearance(clear string, y float64) float64 {
	below := 0.0
	for _, f := range fs {
		if clear == "both" || (clear == "left" && f.side == FloatLeft) || (clear == "right" && f.side == FloatRight) {
			below = max(below, f.bottom-y)
		}
	}
	return below
}

// planWidth returns how far a plan's blocks reach to the right.
func planWidth(p LayoutPlan) float64 {
	w := 0.0
	for _, b := range p.Blocks {
		w = max(w, b.X+b.Width)
	}
	return w
}

// intrusion returns how far the floats still beside y reach in from the left
// and right edges.
func (fs boxFloats) intrusion(y float64) (left, right float64) {
	for _, f := range fs {
		if f.bottom <= y {
			continue
		}
		if f.side == FloatLeft {
			left += f.width
		} else {
			right += f.width
		}
	}
	return left, right
}
