// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"slices"

	"github.com/carlos7ags/folio/content"
)

// LayoutArea describes the available space for laying out an element.
type LayoutArea struct {
	Width  float64 // available width in PDF points
	Height float64 // remaining height on the current page

	// Force is set when nothing is placed above the element on its page, so
	// moving it to the next page would not give it more room. An element
	// that would return LayoutNothing then places what it can (a table its
	// first row, a block its first child) and lets the rest overflow.
	Force bool

	// Fragment is set when the caller continues each part of the element
	// that did not fit in place on the next page (the page flow, a grid row
	// split inside its cells), so a row flex may split its items instead of
	// moving whole. A box passes it to its children.
	Fragment bool
}

// explicitHeightOverflows reports whether elem is a box with its own CSS
// height, laid out in full by plan, that is drawn below the room left on the
// page. Such a box keeps its height wherever it goes, so it moves to the next
// page rather than being drawn past the page foot with the blocks after it
// pushed off the page.
func explicitHeightOverflows(elem Element, plan LayoutPlan, room float64) bool {
	hs, ok := elem.(HeightSettable)
	if !ok || !hs.HasExplicitHeight() || plan.Status != LayoutFull {
		return false
	}
	return blocksBottom(plan.Blocks) > room+0.01
}

// leadingSpace returns the space above elem's box, which is dropped when elem
// is first on its page.
func leadingSpace(elem Element) float64 {
	switch e := elem.(type) {
	case *Div:
		return e.spaceBefore
	case *Flex:
		return e.spaceBefore
	case *Grid:
		return e.spaceBefore
	case *Paragraph:
		return e.spaceBefore
	}
	return 0
}

// trailingSpace returns the space below elem's box. It may run past the page
// foot: a page break drops it.
func trailingSpace(elem Element) float64 {
	switch e := elem.(type) {
	case *Div:
		return e.spaceAfter
	case *Flex:
		return e.spaceAfter
	case *Grid:
		return e.spaceAfter
	case *Paragraph:
		return e.spaceAfter
	}
	return 0
}

// boxHeightAtFoot returns the height of a box in room, the space from its top
// edge to the page foot, whose content and trailing space reach end. The
// trailing space is what is left below the content: the margin of the last
// child and the padding of the box. It is cut at the page foot, so only content
// that would be drawn past the foot makes a box taller than the room.
func boxHeightAtFoot(end, trailing, room float64) float64 {
	if end <= room {
		return end
	}
	return max(end-trailing, room)
}

// blocksBottom returns how far down blocks reach.
func blocksBottom(blocks []PlacedBlock) float64 {
	bottom := 0.0
	for _, b := range blocks {
		bottom = max(bottom, b.Y+b.Height)
	}
	return bottom
}

// overflowsRoom reports whether plan, laid out for elem under
// LayoutArea.Fragment, is taller than room. A part that continues on the next
// page has no trailing space.
func overflowsRoom(elem Element, plan LayoutPlan, room float64) bool {
	h := plan.Consumed
	if plan.Status == LayoutFull {
		h -= trailingSpace(elem)
	}
	return h > room+0.01
}

// finishUnlimited returns the plan of an element laid out at height room. An
// element that is measured, or drawn past the page foot, has unlimited room: 1e9
// less the space that the boxes around it take. What it leaves over there, such
// as the content of a fixed-height box that is too short for it, has no page to
// go to, so the element is finished and does not stop the content after it.
func finishUnlimited(plan LayoutPlan, room float64) LayoutPlan {
	if room > 1e8 && plan.Status != LayoutFull {
		plan.Status, plan.Overflow = LayoutFull, nil
	}
	return plan
}

// planItem plans an item of a row in area. When area is first on its page
// (Force) and the item does not fit, no page has more room, so the item is laid
// out whole, past the page foot.
func planItem(elem Element, area LayoutArea) LayoutPlan {
	plan := elem.PlanLayout(area)
	if area.Force && plan.Status == LayoutNothing {
		area = LayoutArea{Width: area.Width, Height: 1e9}
		plan = elem.PlanLayout(area)
	}
	return finishUnlimited(plan, area.Height)
}

// movesRow reports whether a grid cell that cannot start in the room left on a
// page moves its whole row to the next page. A browser moves the row when the
// cell starts with something that it cannot split either: an image, a
// break-inside: avoid box, a line of text. It splits a box of a set height and a
// table row, so for those only the cell waits for the next page and the rest of
// the row starts here.
func movesRow(elem Element) bool {
	if kt, ok := elem.(interface{ KeepTogether() bool }); ok && kt.KeepTogether() {
		return true
	}
	switch e := elem.(type) {
	case *Table:
		return false
	case *Div:
		if e.heightUnit != nil || e.minHeight > 0 || e.minHeightUnit != nil {
			return false
		}
		return len(e.elements) > 0 && movesRow(e.elements[0])
	case *Flex:
		if e.direction == FlexColumn {
			return len(e.items) > 0 && movesRow(e.items[0].element)
		}
		return slices.ContainsFunc(e.items, func(item *FlexItem) bool { return movesRow(item.element) })
	case *Grid:
		return e.heightUnit == nil && slices.ContainsFunc(e.children, movesRow)
	}
	return true
}

// hasBox reports whether elem draws a box of its own, which emptyBox
// continues.
func hasBox(elem Element) bool {
	switch elem.(type) {
	case *Div, *Flex:
		return true
	}
	return false
}

// emptyBox returns an element that draws elem's box with none of its content,
// for a stretched grid cell or flex item laid out width wide whose content
// finished on this page while its row continues on the next. It returns nil
// for an element that draws no box of its own (see hasBox).
func emptyBox(elem Element, width float64) Element {
	switch e := elem.(type) {
	case *Div:
		return e.emptyContinuation()
	case *Flex:
		return e.emptyContinuation(width)
	}
	return nil
}

// openBelow returns elem drawn with its box open at the bottom, for a stretched
// box whose empty part continues on the next page (see emptyBox). It lays out
// as elem does.
func openBelow(elem Element) Element {
	switch e := elem.(type) {
	case *Div:
		c := *e
		c.openBottom = true
		return &c
	case *Flex:
		return e.openBelow()
	}
	return elem
}

// splitsKeptTogether reports whether plan splits a break-inside: avoid box.
func splitsKeptTogether(elem Element, plan LayoutPlan) bool {
	kt, ok := elem.(interface{ KeepTogether() bool })
	return ok && kt.KeepTogether() && plan.Status == LayoutPartial
}

// LayoutStatus indicates how much of an element fit in the available area.
type LayoutStatus int

const (
	// LayoutFull means the element fit entirely within the area.
	LayoutFull LayoutStatus = iota

	// LayoutPartial means part of the element fit. The fitted portion
	// is in LayoutPlan.Blocks; the remainder is in LayoutPlan.Overflow.
	LayoutPartial

	// LayoutNothing means the element could not fit at all;
	// the area is too small even for the first line or row.
	LayoutNothing
)

// LayoutPlan is the immutable result of laying out an element.
// It contains positioned content blocks ready to draw, plus any
// overflow content that didn't fit in the available area.
//
// LayoutPlan is pure data — no methods, no mutation, no side effects.
// This enables caching, concurrent layout, and easy testing.
type LayoutPlan struct {
	Status   LayoutStatus  // how much fit
	Consumed float64       // total height consumed by fitted content
	Blocks   []PlacedBlock // positioned content ready to draw
	Overflow Element       // the part that didn't fit (nil if LayoutFull)
}

// PlacedBlock is a positioned piece of content within a LayoutPlan.
// It carries a Draw closure that emits PDF operators when called.
//
// PlacedBlocks form a tree: container elements (Div, Table) have
// children. Leaf elements (text lines, images) have no children.
type PlacedBlock struct {
	X      float64 // x position relative to the layout area's left edge
	Y      float64 // y offset from the top of the layout area (increases downward)
	Width  float64
	Height float64

	// Draw emits PDF content stream operators for this block.
	// Called during the rendering pass with the absolute PDF
	// coordinates (x = left edge, topY = top edge in PDF coords).
	// May be nil for structural containers that only hold children.
	Draw func(ctx DrawContext, x, topY float64)

	// PostDraw is called after all children are drawn. Used to restore
	// graphics state (e.g. after clipping or opacity changes).
	PostDraw func(ctx DrawContext, x, topY float64)

	// Tag is the PDF structure tag for accessibility (e.g. "P", "H1", "Figure").
	// Empty string means no tag (untagged content or structural wrapper).
	Tag string

	// AltText is alternative text for accessibility (used with Figure tags).
	AltText string

	// HeadingText is the plain text of a heading (for auto-bookmark generation).
	// Also used as the bookmark label for non-heading bookmark targets.
	HeadingText string

	// BookmarkLevel encodes the CSS bookmark-level override for this
	// block. 0 = use the level derived from Tag (H1-H6); -1 = explicit
	// "none" (skip from outline); 1-6 = explicit level. Non-heading
	// blocks set 1-6 to participate in the outline tree.
	BookmarkLevel int

	// BookmarkClosed corresponds to bookmark-state: closed. When true,
	// the outline subtree below this entry is collapsed by default in
	// PDF viewers (ISO 32000 §12.3.3 — emitted as a negative /Count).
	BookmarkClosed bool

	// Children are nested content blocks (e.g. lines within a paragraph,
	// cells within a table row). The renderer draws them in order.
	Children []PlacedBlock

	// Links carries link annotations for this block. Each entry
	// describes a clickable region. A single line of text may contain
	// multiple links with different URIs.
	Links []LinkArea

	// StringSets holds CSS string-set values captured from this block.
	// Each entry maps a string name to its content value (e.g. "chapter" → "Chapter 3").
	// Used by running headers: string-set on an element captures text that
	// string() in margin boxes can reference.
	StringSets map[string]string

	// floatInfo carries float positioning data (nil if not a float).
	floatInfo *floatBlockInfo
}

// DrawContext provides the rendering target for PlacedBlock.Draw closures.
type DrawContext struct {
	Stream *content.Stream
	Page   *PageResult
	// ActualText, when true, allows drawTextLine to emit ISO 32000-2
	// §14.9.4 /Span /ActualText marked-content sequences around shaped
	// Arabic words so that copy/paste and accessibility tools recover the
	// original Unicode codepoints rather than the Presentation Forms-B
	// substitutions emitted by ShapeArabic. The Renderer sets this from
	// its actualText field; tests that build a DrawContext directly may
	// leave it false to suppress emission.
	ActualText bool
	// PageIdx is the 0-based index of the page this draw call targets.
	// Used to substitute CSS counter(page) placeholders in body-flow
	// text. Tests building a DrawContext for non-paged rendering may
	// leave this zero.
	PageIdx int
	// TotalPages is the final page count of the document, set during the
	// emission pass after pagination completes. Used to substitute
	// counter(pages) placeholders. Zero indicates the count is not yet
	// known; placeholders remain in the emitted text in that case.
	TotalPages int
}

// measureConsumed returns the height an element consumes at the given width.
func measureConsumed(e Element, width float64) float64 {
	plan := e.PlanLayout(LayoutArea{Width: width, Height: 1e9})
	return plan.Consumed
}

// measureNaturalWidth returns the natural width of an element by laying it
// out with generous width and finding the widest block.
func measureNaturalWidth(e Element, hintWidth float64) float64 {
	if m, ok := e.(Measurable); ok {
		return m.MaxWidth()
	}
	plan := e.PlanLayout(LayoutArea{Width: hintWidth, Height: 1e9})
	return maxBlockWidth(plan.Blocks)
}

// maxBlockWidth returns the maximum right edge (X + Width) across blocks.
func maxBlockWidth(blocks []PlacedBlock) float64 {
	w := 0.0
	for _, b := range blocks {
		if bw := b.X + b.Width; bw > w {
			w = bw
		}
	}
	return w
}

// Clearable is implemented by elements that support the CSS clear property.
type Clearable interface {
	ClearValue() string // "left", "right", "both", or ""
}

// HeightSettable is implemented by elements that can have their height
// forced before layout (used by flex cross-axis stretching).
type HeightSettable interface {
	ForceHeight(u UnitValue)
	ClearHeightUnit()
	HasExplicitHeight() bool // true if element has a CSS height set
}

// Measurable is an optional interface that elements can implement
// to report their intrinsic width constraints. This enables features
// like auto-sizing table columns based on cell content.
type Measurable interface {
	// MinWidth returns the narrowest width this element can be rendered
	// at without clipping or overflow. For text, this is typically the
	// width of the longest word. For images, the minimum display width.
	MinWidth() float64

	// MaxWidth returns the natural width this element wants if
	// unconstrained. For text, this is the width of the entire text
	// on a single line. For images, the natural pixel width.
	MaxWidth() float64
}
