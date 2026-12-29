// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import "math"

// FlexDirection controls the main axis of the flex container.
type FlexDirection int

const (
	// FlexRow lays out children left-to-right (default).
	FlexRow FlexDirection = iota
	// FlexColumn lays out children top-to-bottom.
	FlexColumn
)

// JustifyContent controls distribution of items along the main axis.
type JustifyContent int

const (
	JustifyFlexStart    JustifyContent = iota // pack toward start (default)
	JustifyFlexEnd                            // pack toward end
	JustifyCenter                             // center along main axis
	JustifySpaceBetween                       // equal space between items
	JustifySpaceAround                        // equal space around items
	JustifySpaceEvenly                        // equal space everywhere
)

// AlignItems controls alignment of items along the cross axis.
type AlignItems int

const (
	CrossAlignStretch AlignItems = iota // stretch to fill cross axis (default)
	CrossAlignStart                     // align to cross-start
	CrossAlignEnd                       // align to cross-end
	CrossAlignCenter                    // center on cross axis
)

// FlexWrap controls whether items wrap to new lines.
type FlexWrap int

const (
	FlexNoWrap FlexWrap = iota // single line (default)
	FlexWrapOn                 // wrap to new lines
)

// FlexItem wraps a child element with flex-specific properties.
type FlexItem struct {
	element        Element
	grow           float64     // flex-grow (default 0)
	shrink         float64     // flex-shrink (default 1)
	basis          float64     // flex-basis in points; 0 means auto
	basisUnit      *UnitValue  // lazy-resolved flex-basis (overrides basis when set)
	alignSelf      *AlignItems // per-item override (nil = use container)
	marginTopAuto  bool        // if true, absorb remaining space before this item (flex column)
	marginLeftAuto bool        // if true, absorb remaining space before this item (flex row)
	marginTop      float64     // vertical margin (can be negative to pull item up)
	marginBottom   float64     // vertical margin below item
	marginLeft     float64     // horizontal margin (negative = extend left beyond parent)
	marginRight    float64     // horizontal margin (negative = extend right beyond parent)
	// Min/max main-axis size after the converter resolves CSS
	// `min-width` / `max-width` (or `min-height` / `max-height` for
	// column layouts) against the container width. Zero means
	// "no constraint." Used by resolveGrowShrink to clamp grown
	// children — without this, a `.left { flex: 1; min-width: 50% }`
	// inside a `.row { display: flex }` was silently flex-grown to
	// its 1/3 share of the row instead of being held to its 50%
	// floor.
	minMainSize float64
	maxMainSize float64

	// continuedWidth is the width of the item's part on an earlier page, for
	// an item of a column flex that is sized to its content; 0 = not set.
	continuedWidth float64
}

// SetMarginTopAuto marks this flex item to absorb remaining vertical space
// before it (CSS margin-top: auto in flex column layout).
func (fi *FlexItem) SetMarginTopAuto() *FlexItem { fi.marginTopAuto = true; return fi }

// SetMarginLeftAuto marks this flex item to absorb remaining horizontal space
// before it (CSS margin-left: auto in flex row layout — pushes item to right).
func (fi *FlexItem) SetMarginLeftAuto() *FlexItem { fi.marginLeftAuto = true; return fi }

// NewFlexItem creates a FlexItem wrapping an element.
func NewFlexItem(elem Element) *FlexItem {
	return &FlexItem{element: elem, shrink: 1}
}

// Element returns the layout element wrapped by this flex item.
// Provided for testing.
func (fi *FlexItem) Element() Element { return fi.element }

// SetGrow sets the flex-grow factor.
func (fi *FlexItem) SetGrow(v float64) *FlexItem { fi.grow = v; return fi }

// SetShrink sets the flex-shrink factor.
func (fi *FlexItem) SetShrink(v float64) *FlexItem { fi.shrink = v; return fi }

// SetBasis sets the flex-basis in points. 0 means auto (use intrinsic size).
func (fi *FlexItem) SetBasis(v float64) *FlexItem { fi.basis = v; return fi }

// SetBasisUnit sets the flex-basis as a UnitValue, resolved lazily at layout time.
func (fi *FlexItem) SetBasisUnit(u UnitValue) *FlexItem { fi.basisUnit = &u; return fi }

// SetMinMainSize sets the main-axis min size in points. Used by
// resolveGrowShrink to clamp grown children to their CSS min-width
// / min-height. Zero means "no minimum constraint." Callers that
// need percentage min-widths should resolve the percentage against
// the container at convert time and pass the resulting points value.
func (fi *FlexItem) SetMinMainSize(pts float64) *FlexItem { fi.minMainSize = pts; return fi }

// SetMaxMainSize sets the main-axis max size in points. Used by
// resolveGrowShrink to clamp grown children to their CSS max-width
// / max-height. Zero means "no maximum constraint."
func (fi *FlexItem) SetMaxMainSize(pts float64) *FlexItem { fi.maxMainSize = pts; return fi }

// SetAlignSelf overrides the container's align-items for this item.
func (fi *FlexItem) SetAlignSelf(a AlignItems) *FlexItem { fi.alignSelf = &a; return fi }

// SetMargins sets the margins on a flex item. Negative values extend beyond the parent.
func (fi *FlexItem) SetMargins(top, right, bottom, left float64) *FlexItem {
	fi.marginTop = top
	fi.marginRight = right
	fi.marginBottom = bottom
	fi.marginLeft = left
	return fi
}

// Flex is a container that lays out children using flexbox semantics.
// It implements Element and Measurable.
type Flex struct {
	items                []*FlexItem
	direction            FlexDirection
	justify              JustifyContent
	alignItems           AlignItems
	alignContent         JustifyContent // cross-axis distribution for wrapped lines
	wrap                 FlexWrap
	rowGap               float64
	columnGap            float64
	padding              Padding
	borders              CellBorders
	background           *Color
	spaceBefore          float64
	heightUnit           *UnitValue // forced height for cross-axis stretch
	clipsOverflow        bool       // overflow:hidden on the box this flex fills
	spaceAfter           float64
	hasDefiniteCrossSize bool // true when parent constrains cross-axis (e.g. wrapper Div has explicit height)

	// keepTogether (CSS break-inside: avoid) keeps the flex from splitting
	// across pages, unless it is first on its page and still does not fit.
	keepTogether bool

	// openTop and openBottom mark a side where the box continues on the page
	// before or after, so it draws no border there.
	openTop, openBottom bool
}

// NewFlex creates an empty flex container.
func NewFlex() *Flex {
	return &Flex{}
}

// Add appends a child element with default flex properties (grow=0, shrink=1, basis=auto).
func (f *Flex) Add(elem Element) *Flex {
	f.items = append(f.items, &FlexItem{element: elem, shrink: 1})
	return f
}

// AddItem appends a FlexItem with explicit flex properties.
func (f *Flex) AddItem(item *FlexItem) *Flex {
	f.items = append(f.items, item)
	return f
}

// Items returns the flex container's items in layout order.
// Provided for testing.
func (f *Flex) Items() []*FlexItem { return f.items }

// SetDirection sets the main axis direction.
func (f *Flex) SetDirection(d FlexDirection) *Flex { f.direction = d; return f }

// SetJustifyContent sets main-axis distribution.
func (f *Flex) SetJustifyContent(j JustifyContent) *Flex { f.justify = j; return f }

// SetAlignItems sets cross-axis alignment for all items.
func (f *Flex) SetAlignItems(a AlignItems) *Flex { f.alignItems = a; return f }

// SetAlignContent sets cross-axis distribution for multi-line flex containers
// (flex-wrap: wrap). Controls how wrapped lines are spaced within the container.
// Has no effect on single-line flex containers.
func (f *Flex) SetAlignContent(j JustifyContent) *Flex { f.alignContent = j; return f }

// SetWrap enables or disables wrapping.
func (f *Flex) SetWrap(w FlexWrap) *Flex { f.wrap = w; return f }

// SetGap sets both row and column gap.
func (f *Flex) SetGap(gap float64) *Flex { f.rowGap = gap; f.columnGap = gap; return f }

// SetRowGap sets the gap between wrapped lines.
func (f *Flex) SetRowGap(gap float64) *Flex { f.rowGap = gap; return f }

// SetColumnGap sets the gap between items on the same line.
func (f *Flex) SetColumnGap(gap float64) *Flex { f.columnGap = gap; return f }

// SetPadding sets uniform padding on all sides.
func (f *Flex) SetPadding(p float64) *Flex { f.padding = UniformPadding(p); return f }

// SetPaddingAll sets per-side padding.
func (f *Flex) SetPaddingAll(p Padding) *Flex { f.padding = p; return f }

// SetBorders sets the borders around the container.
func (f *Flex) SetBorders(b CellBorders) *Flex { f.borders = b; return f }

// SetBorder sets the same border on all sides.
func (f *Flex) SetBorder(b Border) *Flex { f.borders = AllBorders(b); return f }

// SetBackground sets the background fill color.
func (f *Flex) SetBackground(c Color) *Flex { f.background = &c; return f }

// ClearBackground removes the background color.
func (f *Flex) ClearBackground() *Flex { f.background = nil; return f }

// SetDefiniteCrossSize marks that the Flex operates within a parent that
// constrains its cross-axis (e.g. a wrapper Div with explicit height).
// This enables cross-axis stretching even when the Flex itself has no heightUnit.
func (f *Flex) SetDefiniteCrossSize(v bool) *Flex { f.hasDefiniteCrossSize = v; return f }

// SetKeepTogether prevents the flex from splitting across pages
// (CSS break-inside: avoid).
func (f *Flex) SetKeepTogether(v bool) *Flex { f.keepTogether = v; return f }

// KeepTogether reports whether the flex must not split across pages.
func (f *Flex) KeepTogether() bool { return f.keepTogether }

// SetSpaceBefore sets extra vertical space before the container.
func (f *Flex) SetSpaceBefore(pts float64) *Flex { f.spaceBefore = pts; return f }

// SetSpaceAfter sets extra vertical space after the container.
func (f *Flex) SetSpaceAfter(pts float64) *Flex { f.spaceAfter = pts; return f }

// ForceHeight implements HeightSettable. Forces height for cross-axis stretch.
func (f *Flex) ForceHeight(u UnitValue) { f.heightUnit = &u }

// SetClipsOverflow marks the flex as filling a box with overflow:hidden, so a
// definite-height column draws items taller than the box (to be clipped)
// rather than moving them to the next page.
func (f *Flex) SetClipsOverflow(v bool) *Flex { f.clipsOverflow = v; return f }

// ClearHeightUnit removes the forced height.
func (f *Flex) ClearHeightUnit() {
	f.heightUnit = nil
}

// HasExplicitHeight returns true if the Flex has an explicit CSS height set.
func (f *Flex) HasExplicitHeight() bool { return f.heightUnit != nil }

// GetSpaceBefore returns the extra vertical space before the Flex container.
func (f *Flex) GetSpaceBefore() float64 { return f.spaceBefore }

// GetSpaceAfter returns the extra vertical space after the Flex container.
func (f *Flex) GetSpaceAfter() float64 { return f.spaceAfter }

// Layout implements Element.
func (f *Flex) Layout(maxWidth float64) []Line {
	plan := f.PlanLayout(LayoutArea{Width: maxWidth, Height: 1e9})
	totalH := plan.Consumed
	return []Line{{
		Height:      totalH,
		IsLast:      true,
		SpaceBefore: f.spaceBefore,
		SpaceAfterV: f.spaceAfter,
		divRef: &divLayoutRef{
			div:           nil,
			contentHeight: totalH,
			totalHeight:   totalH,
			innerWidth:    maxWidth - f.padding.Left - f.padding.Right,
			outerWidth:    maxWidth,
		},
	}}
}

// MinWidth implements Measurable.
func (f *Flex) MinWidth() float64 {
	hPad := f.padding.Left + f.padding.Right
	if f.direction == FlexColumn {
		// Column: width is the widest child, including that child's own
		// horizontal margins (they occupy cross-axis space). Without the
		// margins, a column flex floored at its min-content (the automatic
		// minimum size, fulcrum.27) is one margin too narrow — the .NET DocGen
		// PurchaseOrderv3 VENDOR box (`width:300px; margin-right:8px`) was
		// floored at 300pt, dropping the 8px gap to the adjacent NOTE column so
		// the two box borders touched.
		maxW := 0.0
		for _, item := range f.items {
			if m, ok := item.element.(Measurable); ok {
				if w := m.MinWidth() + item.marginLeft + item.marginRight; w > maxW {
					maxW = w
				}
			}
		}
		return maxW + hPad
	}
	// Row: depends on wrap.
	if f.wrap == FlexWrapOn {
		// Can wrap: min is the widest single item.
		maxW := 0.0
		for _, item := range f.items {
			if m, ok := item.element.(Measurable); ok {
				if w := m.MinWidth(); w > maxW {
					maxW = w
				}
			}
		}
		return maxW + hPad
	}
	// No wrap: all items must fit on one line.
	sum := 0.0
	for _, item := range f.items {
		if m, ok := item.element.(Measurable); ok {
			sum += m.MinWidth()
		}
	}
	n := len(f.items)
	if n > 1 {
		sum += f.columnGap * float64(n-1)
	}
	return sum + hPad
}

// MaxWidth implements Measurable.
func (f *Flex) MaxWidth() float64 {
	hPad := f.padding.Left + f.padding.Right
	if f.direction == FlexColumn {
		maxW := 0.0
		for _, item := range f.items {
			if m, ok := item.element.(Measurable); ok {
				if w := m.MaxWidth(); w > maxW {
					maxW = w
				}
			}
		}
		return maxW + hPad
	}
	// Row: all items on one line.
	sum := 0.0
	for _, item := range f.items {
		if m, ok := item.element.(Measurable); ok {
			sum += m.MaxWidth()
		}
	}
	n := len(f.items)
	if n > 1 {
		sum += f.columnGap * float64(n-1)
	}
	return sum + hPad
}

// PlanLayout implements Element.
func (f *Flex) PlanLayout(area LayoutArea) LayoutPlan {
	if len(f.items) == 0 {
		return LayoutPlan{Status: LayoutFull, Consumed: f.spaceBefore + f.padding.Top + f.padding.Bottom + f.spaceAfter}
	}
	plan := f.planBox(area)
	if area.Fragment && !area.Force && refusesFoot(f, plan, area.Height) {
		return LayoutPlan{Status: LayoutNothing}
	}
	return plan
}

func (f *Flex) planBox(area LayoutArea) LayoutPlan {
	if f.direction == FlexColumn {
		return f.planColumn(area)
	}
	return f.planRow(area)
}

// hasHeight reports whether the flex has a height of its own in area: one that
// is set, or that of the box it fills. Unlimited room is not a height to fill.
func (f *Flex) hasHeight(area LayoutArea) bool {
	return f.heightUnit != nil || f.hasDefiniteCrossSize && area.Height < unlimitedRoom
}

// innerRoom returns the room for the flex's content in area. Where the flex
// can continue on the next page, the space below its content takes none (see
// boxHeightAtFoot).
func (f *Flex) innerRoom(area LayoutArea) float64 {
	room := area.Height - f.spaceBefore - f.padding.Top
	if !area.Fragment {
		room -= f.padding.Bottom + f.spaceAfter
	}
	return max(room, 0)
}

// --- Row direction layout ---

// flexLine groups items that share a single horizontal line.
type flexLine struct {
	items         []*FlexItem
	resolvedSizes []float64 // resolved width per item after grow/shrink
}

// planRow handles layout for flex-direction: row.
func (f *Flex) planRow(area LayoutArea) LayoutPlan {
	innerWidth := area.Width - f.padding.Left - f.padding.Right
	innerHeight := f.innerRoom(area)

	// If the flex container has an explicit height, use it to constrain
	// children so that percentage heights resolve against the container,
	// not the remaining page height.
	if f.heightUnit != nil {
		resolvedH := f.heightUnit.Resolve(area.Height)
		innerHeight = resolvedH - f.padding.Top - f.padding.Bottom
		if innerHeight < 0 {
			innerHeight = 0
		}
	}

	// Step 1: Measure intrinsic widths for flex-basis resolution.
	basisWidths := f.resolveRowBasis(innerWidth)

	// Step 2: Partition into flex lines.
	lines := f.partitionRowLines(basisWidths, innerWidth)

	// Plans of the first line's items, when they are already made.
	var firstLinePlans []LayoutPlan
	if area.Fragment && len(lines) == 1 && f.heightUnit == nil {
		plan, itemPlans, ok := f.planRowFragment(area, lines[0], innerWidth, innerHeight)
		if ok {
			return plan
		}
		firstLinePlans = itemPlans
	}

	if area.Fragment && area.Force && len(lines) > 1 && f.heightUnit == nil {
		if plan, _, ok := f.planRowFragment(area, lines[0], innerWidth, innerHeight); ok && plan.Status == LayoutPartial {
			// The first line is taller than a page: it splits, and the lines
			// after it follow its rest.
			rest := f.overflowWithItems([]*FlexItem{
				{element: unboxed(plan.Overflow.(*Flex))},
				{element: unboxed(f.overflowFrom(1, lines))},
			})
			rest.direction, rest.wrap = FlexColumn, FlexNoWrap
			rest.justify, rest.alignItems = JustifyFlexStart, CrossAlignStretch
			plan.Overflow = rest
			return plan
		}
	}

	// Determine definite cross-size (when container has explicit height or
	// is constrained by a parent wrapper with explicit height).
	definiteCrossSize := 0.0
	if f.hasHeight(area) {
		definiteCrossSize = innerHeight
	}

	// Step 3-7: Lay out each line.
	var allChildren []PlacedBlock
	curY := f.padding.Top
	allFit := true
	fittedLineCount := 0

	// Track line positions for align-content redistribution.
	var lineYPositions []float64
	var lineHeights []float64
	var lineChildStart []int // index into allChildren where each line's blocks start

	for i, line := range lines {
		if i > 0 {
			curY += f.rowGap
		}
		resolvedWidths := f.resolveGrowShrink(line, innerWidth)
		line.resolvedSizes = resolvedWidths

		remainingCross := innerHeight - (curY - f.padding.Top)

		// First pass: lay out each item to determine content height.
		itemPlans := make([]LayoutPlan, len(line.items))
		lineHeight := 0.0
		force := area.Force && fittedLineCount == 0 && f.heightUnit == nil
		itemDidNotFit := false
		for j, item := range line.items {
			var plan LayoutPlan
			if i == 0 && firstLinePlans != nil {
				plan = firstLinePlans[j]
			} else {
				plan = planItem(item.element, LayoutArea{Width: resolvedWidths[j], Height: remainingCross, Force: force, Fragment: area.Fragment && f.heightUnit == nil})
			}
			if plan.Status != LayoutFull && f.heightUnit != nil {
				// The flex keeps its own height, and an item taller than it
				// is drawn past its edge, as in a browser.
				plan = planItem(item.element, LayoutArea{Width: resolvedWidths[j], Height: 1e9})
			}
			// Where the parts of an item are not continued, the stretch pass
			// below can still place an item that fits only in part.
			if plan.Status == LayoutNothing || plan.Status == LayoutPartial && area.Fragment {
				itemDidNotFit = true
			}
			itemPlans[j] = plan
			if plan.Consumed > lineHeight {
				lineHeight = plan.Consumed
			}
		}
		// Cross-axis stretch (W3C Flexbox §9.4):
		// The line cross-size is the tallest item. With a definite container
		// height (single-line), it may be the container's inner height instead.
		// Items with align-items:stretch grow to fill the line cross-size,
		// even without a definite container height (stretch to tallest sibling).
		lineCrossSize := lineHeight
		if definiteCrossSize > 0 && (f.wrap == FlexNoWrap || len(lines) == 1) {
			if definiteCrossSize > lineCrossSize {
				lineCrossSize = definiteCrossSize
			}
		}

		// Second pass: re-layout stretch items to match line cross-size.
		for j, item := range line.items {
			if itemPlans[j].Status == LayoutNothing {
				break
			}
			itemPlans[j] = f.stretchedItemPlan(item, resolvedWidths[j], lineCrossSize, itemPlans[j])
			if itemPlans[j].Status != LayoutFull {
				itemDidNotFit = true
			}
		}
		// A line does not split here, so it moves to the next page whole when
		// an item of it does not fit, and the flex moves when it is the first
		// line. A flex that is already first on its page and still does not fit
		// is drawn whole by the renderer, at unlimited height.
		if itemDidNotFit {
			if fittedLineCount == 0 {
				return LayoutPlan{Status: LayoutNothing}
			}
			allFit = false
			break
		}

		// Check if this line fits.
		if curY-f.padding.Top+lineCrossSize > innerHeight+0.01 && fittedLineCount > 0 && f.heightUnit == nil {
			allFit = false
			break
		}

		xOffsets := f.rowItemOffsets(line, resolvedWidths, innerWidth)

		lineChildStart = append(lineChildStart, len(allChildren))
		lineYPositions = append(lineYPositions, curY)
		lineHeights = append(lineHeights, lineCrossSize)

		for j, item := range line.items {
			yOffset := f.computeAlignOffset(item, lineCrossSize, itemPlans[j].Consumed)
			if area.Fragment && f.heightUnit == nil {
				yOffset = offsetInRoom(yOffset, itemPlans[j], remainingCross)
			}
			for _, block := range itemPlans[j].Blocks {
				b := block
				b.X += f.padding.Left + xOffsets[j] + item.marginLeft
				b.Y += curY + yOffset
				allChildren = append(allChildren, b)
			}
		}

		curY += lineCrossSize
		fittedLineCount++
	}

	// Apply align-content redistribution for multi-line wrapped containers.
	if f.alignContent != JustifyFlexStart && len(lineHeights) > 1 && allFit {
		f.applyAlignContent(allChildren, lineYPositions, lineHeights, lineChildStart, innerHeight)
		// Recalculate curY based on redistributed positions.
		lastLine := len(lineHeights) - 1
		curY = lineYPositions[lastLine] + lineHeights[lastLine]
	}

	totalH := curY + f.padding.Bottom
	if area.Fragment {
		totalH = boxHeightAtFoot(totalH, f.padding.Bottom, f.padding.Top+innerHeight)
	}

	// Apply explicit height if set (CSS height property).
	if f.heightUnit != nil {
		totalH = f.heightUnit.Resolve(area.Height)
	}

	consumed := f.spaceBefore + totalH + f.spaceAfter

	containerBlock := f.makeContainerBlock(allChildren, totalH, area.Width, !allFit)

	if allFit {
		return LayoutPlan{Status: LayoutFull, Consumed: consumed, Blocks: []PlacedBlock{containerBlock}}
	}

	// Whole flex lines (flex-wrap: wrap) overflowed; fragment between lines.
	if len(allChildren) == 0 {
		return LayoutPlan{Status: LayoutNothing}
	}
	return LayoutPlan{Status: LayoutPartial, Consumed: consumed - f.spaceAfter, Blocks: []PlacedBlock{containerBlock}, Overflow: f.overflowFrom(fittedLineCount, lines)}
}

// unboxed returns f without the space, padding, borders and background of its
// box, to go on inside a box that has them.
func unboxed(f *Flex) *Flex {
	f.padding, f.borders, f.background = Padding{}, CellBorders{}, nil
	f.spaceAfter, f.openTop = 0, false
	return f
}

// planRowFragment lays out a one-line row flex whose caller continues it on
// the next page (LayoutArea.Fragment). Each item places what fits in the room
// left, and the overflow flex holds the rest of each item at the width and
// position it has here. An item that finished leaves its stretched box, empty,
// on the next page (see emptyBox), or an empty slot when it is not stretched
// or draws no box of its own. When an item cannot start in the room left (an
// image, a break-inside: avoid box, a line taller than the room), the flex moves
// whole, as Chrome moves it, unless it is first on its page (Force), where that
// item is drawn whole (see planItem). ok is false when every item is placed
// whole: the flex is then laid out as without a page break, from the item plans
// that planRowFragment returns.
func (f *Flex) planRowFragment(area LayoutArea, line flexLine, innerWidth, innerHeight float64) (LayoutPlan, []LayoutPlan, bool) {
	widths := f.resolveGrowShrink(line, innerWidth)
	plans := make([]LayoutPlan, len(line.items))
	rest := make([]Element, len(line.items))
	split := false
	for j, item := range line.items {
		plan := planItem(item.element, LayoutArea{Width: widths[j], Height: innerHeight, Force: area.Force, Fragment: true})
		switch {
		case plan.Status == LayoutNothing, !area.Force && overflowsRoom(item.element, plan, innerHeight):
			return LayoutPlan{Status: LayoutNothing}, nil, true
		case plan.Status == LayoutPartial:
			split = true
			rest[j] = plan.Overflow
		}
		plans[j] = plan
	}
	if !split {
		return LayoutPlan{}, plans, false
	}

	lineH := 0.0
	for _, plan := range plans {
		lineH = max(lineH, plan.Consumed)
	}
	xOffsets := f.rowItemOffsets(line, widths, innerWidth)
	var children []PlacedBlock
	for j, item := range line.items {
		plan := plans[j]
		if plan.Status == LayoutFull {
			if f.stretches(item) && hasBox(item.element) {
				open := *item
				open.element = openBelow(item.element)
				item = &open
				plan = item.element.PlanLayout(LayoutArea{Width: widths[j], Height: max(innerHeight, plan.Consumed), Fragment: true})
			}
			plan = f.stretchedItemPlan(item, widths[j], lineH, plan)
		}
		yOffset := offsetInRoom(f.computeAlignOffset(item, lineH, plan.Consumed), plan, innerHeight)
		for _, block := range plan.Blocks {
			b := block
			b.X += f.padding.Left + xOffsets[j] + item.marginLeft
			b.Y += f.padding.Top + yOffset
			children = append(children, b)
		}
	}
	totalH := boxHeightAtFoot(f.padding.Top+lineH+f.padding.Bottom, f.padding.Bottom, f.padding.Top+innerHeight)
	consumed := f.spaceBefore + totalH

	items := make([]*FlexItem, len(line.items))
	for j, item := range line.items {
		elem := rest[j]
		if elem == nil && f.stretches(item) {
			// A finished item's stretched box goes on with the line.
			elem = emptyBox(item.element, widths[j])
		}
		if elem == nil {
			elem = NewDiv()
		}
		items[j] = &FlexItem{
			element:        elem,
			basis:          widths[j],
			alignSelf:      item.alignSelf,
			marginLeftAuto: item.marginLeftAuto,
			marginLeft:     item.marginLeft,
			marginRight:    item.marginRight,
		}
	}
	// The widths are resolved, so the line must not wrap again on a rounding
	// error in their sum.
	overflow := f.overflowWithItems(items)
	overflow.wrap = FlexNoWrap
	return LayoutPlan{
		Status:   LayoutPartial,
		Consumed: consumed,
		Blocks:   []PlacedBlock{f.makeContainerBlock(children, totalH, area.Width, true)},
		Overflow: overflow,
	}, nil, true
}

// stretchedItemPlan returns the plan of a row item grown to the line's cross
// size under align-items: stretch, or plan when the item is not stretched.
func (f *Flex) stretchedItemPlan(item *FlexItem, width, crossSize float64, plan LayoutPlan) LayoutPlan {
	if plan.Consumed >= crossSize-0.01 || !f.stretches(item) {
		return plan // already at or above line height, or not stretched
	}
	// Force the cross-size as an absolute height, re-layout, then clear so
	// the element reverts to content-based sizing.
	hs := item.element.(HeightSettable)
	hs.ForceHeight(Pt(boxHeightIn(item.element, crossSize)))
	stretched := item.element.PlanLayout(LayoutArea{Width: width, Height: crossSize})
	hs.ClearHeightUnit()
	if plan.Status == LayoutFull && stretched.Status != LayoutFull {
		return plan // the stretched box would drop content
	}
	return stretched
}

// stretches reports whether a row item grows to the line's cross size: it is
// aligned stretch and is a height-settable element with no explicit height.
func (f *Flex) stretches(item *FlexItem) bool {
	align := f.alignItems
	if item.alignSelf != nil {
		align = *item.alignSelf
	}
	if align != CrossAlignStretch {
		return false
	}
	hs, ok := item.element.(HeightSettable)
	return ok && !hs.HasExplicitHeight()
}

// rowItemOffsets returns each row item's offset from the content box's left
// edge under justify-content. Distribution works on each item's OUTER width
// (content + horizontal margins) so margins occupy space between items; each
// item is then shifted right by its own margin-left within its slot.
func (f *Flex) rowItemOffsets(line flexLine, widths []float64, innerWidth float64) []float64 {
	outerWidths := make([]float64, len(line.items))
	for j, item := range line.items {
		outerWidths[j] = widths[j] + item.marginLeft + item.marginRight
	}
	xOffsets := f.computeJustifyOffsets(outerWidths, innerWidth)

	// margin-left: auto — absorb remaining space before this item,
	// pushing it (and all subsequent items) to the right.
	for j, item := range line.items {
		if item.marginLeftAuto {
			// Calculate used space up to this item.
			usedBefore := xOffsets[j]
			usedAfter := 0.0
			for k := j; k < len(line.items); k++ {
				usedAfter += outerWidths[k]
				if k > j {
					usedAfter += f.columnGap
				}
			}
			autoSpace := innerWidth - usedBefore - usedAfter
			if autoSpace > 0 {
				for k := j; k < len(line.items); k++ {
					xOffsets[k] += autoSpace
				}
			}
			break // only one auto margin per line
		}
	}
	return xOffsets
}

// effectiveBasis returns the resolved flex-basis for an item.
// Prefers basisUnit (lazy) over basis (absolute), falling back to 0 (auto).
func (fi *FlexItem) effectiveBasis(available float64) float64 {
	if fi.basisUnit != nil {
		return fi.basisUnit.Resolve(available)
	}
	return fi.basis
}

// hasExplicitBasis reports whether the item carries an author-specified
// flex-basis — including an explicit `flex-basis: 0`. It distinguishes
// `flex-basis: 0` (a real base size of zero, so the item's size comes purely
// from flex-grow) from `flex-basis: auto` (no unit set, basis 0), which falls
// back to the content's max-content size. Without this distinction a
// `flex-basis: 0; flex-grow: N` item — the canonical "split the row in N:M
// proportions" idiom (.NET DocGen's `.data-container .left/.right`) — was
// treated as auto: its long content produced a huge max-content basis, the row
// overflowed, and the items shrank by content weight instead of growing 1:2.
func (fi *FlexItem) hasExplicitBasis() bool {
	return fi.basisUnit != nil || fi.basis > 0
}

// resolveItemBasis returns the flex base size for an item: its explicit
// flex-basis when set (including 0), otherwise the content's max-content size.
func (f *Flex) resolveItemBasis(item *FlexItem, innerWidth float64) float64 {
	if item.hasExplicitBasis() {
		return item.effectiveBasis(innerWidth)
	}
	if m, ok := item.element.(Measurable); ok {
		return m.MaxWidth()
	}
	return measureNaturalWidth(item.element, innerWidth)
}

// resolveRowBasis computes the flex-basis width for each item in a row layout.
func (f *Flex) resolveRowBasis(innerWidth float64) []float64 {
	widths := make([]float64, len(f.items))
	for i, item := range f.items {
		widths[i] = f.resolveItemBasis(item, innerWidth)
	}
	return widths
}

// partitionRowLines groups items into flex lines based on wrapping behavior.
func (f *Flex) partitionRowLines(basisWidths []float64, innerWidth float64) []flexLine {
	if f.wrap == FlexNoWrap || len(f.items) == 0 {
		return []flexLine{{items: f.items, resolvedSizes: basisWidths}}
	}

	var lines []flexLine
	var curItems []*FlexItem
	curWidth := 0.0

	for i, item := range f.items {
		itemW := basisWidths[i]
		gapW := 0.0
		if len(curItems) > 0 {
			gapW = f.columnGap
		}
		if len(curItems) > 0 && curWidth+gapW+itemW > innerWidth {
			lines = append(lines, flexLine{items: curItems})
			curItems = nil
			curWidth = 0
			gapW = 0
		}
		curItems = append(curItems, item)
		curWidth += gapW + itemW
	}
	if len(curItems) > 0 {
		lines = append(lines, flexLine{items: curItems})
	}
	return lines
}

// resolveGrowShrink distributes free space among items using flex-grow and flex-shrink factors.
func (f *Flex) resolveGrowShrink(line flexLine, innerWidth float64) []float64 {
	n := len(line.items)
	// Compute basis for this line's items.
	basis := make([]float64, n)
	for i, item := range line.items {
		basis[i] = f.resolveItemBasis(item, innerWidth)
	}

	totalGap := 0.0
	if n > 1 {
		totalGap = f.columnGap * float64(n-1)
	}
	totalBasis := 0.0
	for _, b := range basis {
		totalBasis += b
	}
	// Horizontal item margins occupy main-axis space but are not flexible (CSS
	// Flexbox §9.7: only the flex base size grows/shrinks, never margins).
	// Reserve them so grow/shrink leaves room for them — otherwise an
	// overflowing row shrinks the items AND swallows the margins, collapsing
	// inter-column gaps (the v3 commerce header's company-info margin-left and
	// the mirror-line separator vanished, abutting the two contact columns).
	totalMargins := 0.0
	for _, item := range line.items {
		totalMargins += item.marginLeft + item.marginRight
	}

	freeSpace := innerWidth - totalGap - totalBasis - totalMargins
	resolved := make([]float64, n)
	copy(resolved, basis)

	if freeSpace > 0 {
		// Distribute to growers.
		totalGrow := 0.0
		for _, item := range line.items {
			totalGrow += item.grow
		}
		if totalGrow > 0 {
			for i, item := range line.items {
				resolved[i] += freeSpace * (item.grow / totalGrow)
			}
		}
	} else if freeSpace < 0 {
		// Shrink.
		totalShrinkScaled := 0.0
		for i, item := range line.items {
			totalShrinkScaled += item.shrink * basis[i]
		}
		if totalShrinkScaled > 0 {
			for i, item := range line.items {
				ratio := (item.shrink * basis[i]) / totalShrinkScaled
				resolved[i] += freeSpace * ratio // freeSpace is negative
				if resolved[i] < 0 {
					resolved[i] = 0
				}
			}
		}
	}

	// CSS Flexbox §9.7 step 4 — clamp each item to its CSS min/max
	// main size, accumulate the violation (the difference between
	// clamped and pre-clamp sizes), and redistribute that violation
	// across the unclamped items proportional to their grow/shrink
	// factors. We do a single pass; CSS spec calls for iterating
	// until no items violate, but a single pass handles every case
	// the .NET DocGen v3 templates surface (one item with min-width
	// + flex-grow:1 next to siblings with no constraint).
	clampFlexItemsToMinMax(line.items, resolved)
	return resolved
}

// clampFlexItemsToMinMax applies the CSS min/max main-size clamp on
// `resolved` widths and redistributes any resulting overflow/underflow
// to the unclamped items proportional to their grow factors. Modifies
// `resolved` in place.
//
// Single-pass implementation: items are frozen at their clamp; the
// total clamp delta becomes the new "free space" we redistribute. If
// after redistribution another item violates a min/max, we don't
// iterate — the CSS spec does, but a one-pass solution covers the
// shapes our templates use today.
func clampFlexItemsToMinMax(items []*FlexItem, resolved []float64) {
	type clampResult struct {
		frozen bool
		delta  float64 // amount the clamp moved this item: clamped - original (sign tells direction)
	}
	clamps := make([]clampResult, len(items))
	totalDelta := 0.0
	for i, item := range items {
		original := resolved[i]
		clamped := original
		// Effective minimum main size. An explicit CSS min-width (minMainSize)
		// always wins. Otherwise, for a *growing* item (flex-grow > 0) whose
		// min-width is auto, apply the CSS automatic minimum size (CSS Flexbox
		// §4.5): the item must not shrink below its min-content. Without this a
		// flex:1 column holding a definite-width box (the .NET DocGen v3 VENDOR
		// box, `width: 300px`) was allocated only its 1/3 grow share, so the
		// 300px box overflowed into — and its border overlapped — the NOTE
		// column. The grow>0 gate scopes this to under-allocated growers and
		// leaves explicit-basis items (e.g. float-run columns, grow=0) alone.
		effMin := item.minMainSize
		if effMin == 0 && item.grow > 0 {
			if m, ok := item.element.(Measurable); ok {
				effMin = m.MinWidth()
			}
		}
		if effMin > 0 && clamped < effMin {
			clamped = effMin
		}
		if item.maxMainSize > 0 && clamped > item.maxMainSize {
			clamped = item.maxMainSize
		}
		if clamped != original {
			clamps[i] = clampResult{frozen: true, delta: clamped - original}
			totalDelta += clamps[i].delta
			resolved[i] = clamped
		}
	}
	if totalDelta == 0 {
		return
	}
	// Redistribute -totalDelta across unclamped items, proportional to
	// their grow factor (or shrink factor when totalDelta is negative).
	totalGrow := 0.0
	for i, item := range items {
		if clamps[i].frozen {
			continue
		}
		totalGrow += item.grow
	}
	if totalGrow == 0 {
		return // nothing to redistribute to
	}
	for i, item := range items {
		if clamps[i].frozen || item.grow == 0 {
			continue
		}
		resolved[i] -= totalDelta * (item.grow / totalGrow)
		if resolved[i] < 0 {
			resolved[i] = 0
		}
	}
}

// computeJustifyOffsets computes the X offset for each item based on justify-content.
func (f *Flex) computeJustifyOffsets(widths []float64, innerWidth float64) []float64 {
	n := len(widths)
	offsets := make([]float64, n)
	totalItemWidth := 0.0
	for _, w := range widths {
		totalItemWidth += w
	}

	switch f.justify {
	case JustifyFlexStart:
		x := 0.0
		for i, w := range widths {
			offsets[i] = x
			x += w + f.columnGap
		}
	case JustifyFlexEnd:
		totalGap := 0.0
		if n > 1 {
			totalGap = f.columnGap * float64(n-1)
		}
		x := innerWidth - totalItemWidth - totalGap
		for i, w := range widths {
			offsets[i] = x
			x += w + f.columnGap
		}
	case JustifyCenter:
		totalGap := 0.0
		if n > 1 {
			totalGap = f.columnGap * float64(n-1)
		}
		x := (innerWidth - totalItemWidth - totalGap) / 2
		for i, w := range widths {
			offsets[i] = x
			x += w + f.columnGap
		}
	case JustifySpaceBetween:
		if n <= 1 {
			offsets[0] = 0
		} else {
			gap := (innerWidth - totalItemWidth) / float64(n-1)
			x := 0.0
			for i, w := range widths {
				offsets[i] = x
				x += w + gap
			}
		}
	case JustifySpaceAround:
		if n == 0 {
			break
		}
		gap := (innerWidth - totalItemWidth) / float64(n)
		x := gap / 2
		for i, w := range widths {
			offsets[i] = x
			x += w + gap
		}
	case JustifySpaceEvenly:
		if n == 0 {
			break
		}
		gap := (innerWidth - totalItemWidth) / float64(n+1)
		x := gap
		for i, w := range widths {
			offsets[i] = x
			x += w + gap
		}
	}
	return offsets
}

// computeAlignOffset computes the cross-axis offset for an item based on align-items/align-self.
func (f *Flex) computeAlignOffset(item *FlexItem, lineSize, itemSize float64) float64 {
	align := f.alignItems
	if item.alignSelf != nil {
		align = *item.alignSelf
	}
	switch align {
	case CrossAlignEnd:
		return lineSize - itemSize
	case CrossAlignCenter:
		return (lineSize - itemSize) / 2
	default: // CrossAlignStretch, CrossAlignStart
		return 0
	}
}

// applyAlignContent redistributes wrapped flex lines along the cross-axis
// based on the align-content property. It shifts PlacedBlock Y-coordinates
// for all children within each line.
func (f *Flex) applyAlignContent(children []PlacedBlock, lineY, lineH []float64, lineStart []int, innerHeight float64) {
	numLines := len(lineH)
	if numLines <= 1 {
		return
	}

	totalLineHeight := 0.0
	for _, h := range lineH {
		totalLineHeight += h
	}
	freeSpace := innerHeight - totalLineHeight
	if numLines > 1 {
		freeSpace -= f.rowGap * float64(numLines-1)
	}
	if freeSpace <= 0 {
		return
	}

	// Compute new Y-positions for each line.
	newY := make([]float64, numLines)
	switch f.alignContent {
	case JustifyFlexEnd:
		curY := f.padding.Top + freeSpace
		for i := range numLines {
			if i > 0 {
				curY += f.rowGap
			}
			newY[i] = curY
			curY += lineH[i]
		}
	case JustifyCenter:
		curY := f.padding.Top + freeSpace/2
		for i := range numLines {
			if i > 0 {
				curY += f.rowGap
			}
			newY[i] = curY
			curY += lineH[i]
		}
	case JustifySpaceBetween:
		gap := (innerHeight - totalLineHeight) / float64(numLines-1)
		curY := f.padding.Top
		for i := range numLines {
			if i > 0 {
				curY += gap
			}
			newY[i] = curY
			curY += lineH[i]
		}
	case JustifySpaceAround:
		gap := (innerHeight - totalLineHeight) / float64(numLines)
		curY := f.padding.Top + gap/2
		for i := range numLines {
			if i > 0 {
				curY += gap
			}
			newY[i] = curY
			curY += lineH[i]
		}
	case JustifySpaceEvenly:
		gap := (innerHeight - totalLineHeight) / float64(numLines+1)
		curY := f.padding.Top + gap
		for i := range numLines {
			if i > 0 {
				curY += gap
			}
			newY[i] = curY
			curY += lineH[i]
		}
	default:
		return // JustifyFlexStart — no redistribution needed
	}

	// Shift all child blocks for each line by the delta.
	for i := range numLines {
		delta := newY[i] - lineY[i]
		if delta == 0 {
			continue
		}
		start := lineStart[i]
		end := len(children)
		if i+1 < numLines {
			end = lineStart[i+1]
		}
		for j := start; j < end; j++ {
			children[j].Y += delta
		}
	}

	// Update lineY for the caller to recalculate curY.
	copy(lineY, newY)
}

// overflowFrom creates a new Flex containing the items from unfitted lines.
func (f *Flex) overflowFrom(fittedLineCount int, lines []flexLine) *Flex {
	var remaining []*FlexItem
	for i := fittedLineCount; i < len(lines); i++ {
		remaining = append(remaining, lines[i].items...)
	}
	return f.overflowWithItems(remaining)
}

// growingBox returns the last item of a column flex when it grows to fill the
// column and draws a box of its own: the box reaches the end of the column, so
// it goes on wherever the column does. It returns nil for any other flex.
func (f *Flex) growingBox() *FlexItem {
	if f.direction != FlexColumn || len(f.items) == 0 {
		return nil
	}
	last := f.items[len(f.items)-1]
	if last.grow <= 0 || !hasBox(last.element) {
		return nil
	}
	return last
}

// openBelow returns the flex with its box, and the box that reaches its end,
// open at the bottom.
func (f *Flex) openBelow() *Flex {
	c := *f
	c.openBottom = true
	if last := f.growingBox(); last != nil {
		open := *last
		open.element = openBelow(last.element)
		c.items = append(append([]*FlexItem{}, f.items[:len(f.items)-1]...), &open)
	}
	return &c
}

// emptyContinuation returns the flex's box with none of its content: one
// empty item, so the box draws its background and borders and stretches. In a
// column whose last item grows, that item's empty box goes on too.
func (f *Flex) emptyContinuation(width float64) *Flex {
	if last := f.growingBox(); last != nil {
		w := f.columnItemWidth(last, width-f.padding.Left-f.padding.Right)
		return f.overflowWithItems([]*FlexItem{f.continuedItem(last, emptyBox(last.element, w), w)})
	}
	return f.overflowWithItems([]*FlexItem{{element: NewDiv()}})
}

// columnItemWidth returns the width of an item of a column flex.
func (f *Flex) columnItemWidth(item *FlexItem, innerWidth float64) float64 {
	if item.continuedWidth > 0 {
		return item.continuedWidth
	}
	width := innerWidth
	if f.columnItemAlign(item) != CrossAlignStretch {
		if m, ok := item.element.(Measurable); ok {
			width = min(m.MaxWidth(), innerWidth)
		}
	}
	// Negative horizontal margins widen the item beyond the parent
	// (CSS: margin: 0 -14px expands element to cancel parent padding).
	if item.marginLeft < 0 || item.marginRight < 0 {
		width -= item.marginLeft + item.marginRight // subtracting negatives = adding
	}
	return width
}

func (f *Flex) columnItemAlign(item *FlexItem) AlignItems {
	if item.alignSelf != nil {
		return *item.alignSelf
	}
	return f.alignItems
}

// continuedItem returns the item of a column flex that holds elem, the rest of
// item, on the next page: at the place and the width item has here, without
// the space above it.
func (f *Flex) continuedItem(item *FlexItem, elem Element, width float64) *FlexItem {
	c := *item
	c.element = elem
	c.marginTop, c.marginTopAuto = 0, false
	if f.columnItemAlign(item) != CrossAlignStretch {
		c.continuedWidth = width
	}
	return &c
}

// overflowWithItems builds a continuation Flex carrying the given items onto a
// later page, preserving the container's layout properties. The padding above
// the content stays with the first part.
func (f *Flex) overflowWithItems(items []*FlexItem) *Flex {
	padding := f.padding
	padding.Top = 0
	return &Flex{
		items:      items,
		direction:  f.direction,
		justify:    f.justify,
		alignItems: f.alignItems,
		wrap:       f.wrap,
		rowGap:     f.rowGap,
		columnGap:  f.columnGap,
		padding:    padding,
		borders:    f.borders,
		background: f.background,
		spaceAfter: f.spaceAfter,
		openTop:    true,
	}
}

// --- Column direction layout ---

// planColumn handles layout for flex-direction: column.
func (f *Flex) planColumn(area LayoutArea) LayoutPlan {
	innerWidth := area.Width - f.padding.Left - f.padding.Right
	innerHeight := f.innerRoom(area)

	// If the flex container has an explicit height, use it to constrain
	// children so that percentage heights resolve against the container.
	if f.heightUnit != nil {
		resolvedH := f.heightUnit.Resolve(area.Height)
		innerHeight = resolvedH - f.padding.Top - f.padding.Bottom
		if innerHeight < 0 {
			innerHeight = 0
		}
	}

	// --- Phase 1: Layout all items at natural height (overflow detection). ---

	type colItemResult struct {
		plan      LayoutPlan
		itemWidth float64
		align     AlignItems
	}
	var results []colItemResult
	curY := f.padding.Top
	remaining := innerHeight
	// A definite-height column that fits the area lays out all of its items:
	// content taller than the box is drawn past its edge, as in a
	// browser, instead of being pushed to the next page. spill lifts only the fit checks; remaining stays the box's real
	// free space, so flex-grow still shares out only what is left.
	spill := 0.0
	if f.heightUnit != nil && f.heightUnit.Resolve(area.Height) <= area.Height {
		spill = 1e9
	}
	// As in a Div, the room in a column of explicit height is its own.
	fragment := area.Fragment && f.heightUnit == nil
	// Only a column of a set height has free space to share out: an auto
	// height column is as tall as its items, whatever room the page has.
	definite := f.hasHeight(area)
	columnRoom := math.Inf(1)
	if fragment {
		columnRoom = f.padding.Top + innerHeight
	}
	fittedCount := 0

	// Track partial/overflow for early returns. We need positioned blocks
	// only for overflow paths; the normal path rebuilds them in phase 3.
	var earlyBlocks []PlacedBlock

	for i, item := range f.items {
		if i > 0 {
			if f.rowGap > remaining+spill {
				return f.buildColumnResult(earlyBlocks, curY, columnRoom, area.Width, f.items[i:])
			}
			curY += f.rowGap
			remaining -= f.rowGap
		}

		// Apply vertical margin-top (can be negative to pull item up).
		if item.marginTop != 0 {
			curY += item.marginTop
			remaining -= item.marginTop
		}

		// margin-top: auto — absorb all remaining space before this item.
		if item.marginTopAuto && definite && remaining > 0 {
			neededBelow := 0.0
			for j := i; j < len(f.items); j++ {
				if j > i {
					neededBelow += f.rowGap
				}
				plan := f.items[j].element.PlanLayout(LayoutArea{Width: innerWidth, Height: 1e9})
				neededBelow += plan.Consumed
				neededBelow += f.items[j].marginBottom
			}
			autoSpace := remaining - neededBelow
			if autoSpace > 0 {
				curY += autoSpace
				remaining -= autoSpace
			}
		}

		// Resolve item width for cross-axis alignment.
		align := f.columnItemAlign(item)
		itemWidth := f.columnItemWidth(item, innerWidth)

		plan := planItem(item.element, LayoutArea{Width: itemWidth, Height: remaining, Force: area.Force && fittedCount == 0 && spill == 0, Fragment: fragment})
		if spill > 0 && plan.Status != LayoutFull {
			plan = item.element.PlanLayout(LayoutArea{Width: itemWidth, Height: max(remaining, 0) + spill})
		}

		switch plan.Status {
		case LayoutFull:
			// Use a small epsilon to avoid floating-point precision issues.
			tooTall := plan.Consumed > remaining+spill+0.01
			if fragment {
				tooTall = overflowsRoom(item.element, plan, remaining+spill)
			}
			if tooTall && fittedCount > 0 {
				return f.buildColumnResult(earlyBlocks, curY, columnRoom, area.Width, f.items[i:])
			}
			xOffset := f.columnAlignOffset(align, innerWidth, itemWidth) + item.marginLeft
			for _, block := range plan.Blocks {
				b := block
				b.X += f.padding.Left + xOffset
				b.Y += curY
				earlyBlocks = append(earlyBlocks, b)
			}
			results = append(results, colItemResult{plan, itemWidth, align})
			consumed := plan.Consumed + item.marginBottom
			curY += consumed
			remaining -= consumed
			fittedCount++

		case LayoutPartial:
			xOffset := f.columnAlignOffset(align, innerWidth, itemWidth) + item.marginLeft
			for _, block := range plan.Blocks {
				b := block
				b.X += f.padding.Left + xOffset
				b.Y += curY
				earlyBlocks = append(earlyBlocks, b)
			}
			curY += plan.Consumed
			var overflowItems []*FlexItem
			if plan.Overflow != nil {
				overflowItems = append(overflowItems, f.continuedItem(item, plan.Overflow, itemWidth))
			}
			overflowItems = append(overflowItems, f.items[i+1:]...)
			return f.buildColumnResult(earlyBlocks, curY, columnRoom, area.Width, overflowItems)

		case LayoutNothing:
			if fittedCount == 0 {
				return LayoutPlan{Status: LayoutNothing}
			}
			return f.buildColumnResult(earlyBlocks, curY, columnRoom, area.Width, f.items[i:])
		}
	}

	// --- Phase 2: Distribute remaining space to flex-grow items. ---
	//
	// CSS Flexbox §9.7: flex-grow on the main axis only applies when the
	// container has definite main-axis size. For a flex-direction:column
	// container the main axis is vertical, so "definite main size" means
	// the container has an explicit height.
	//
	// Without this guard, a column flex with `flex-grow: 1` children
	// inside a row that handed it the available page height would
	// stretch the children to fill the rest of the page — even though
	// the column's own height is auto. That makes `<div class="ordered"
	// style="flex-grow: 1">` (which appears throughout the v3 sales /
	// purchasing templates) extend its border to nearly the bottom of
	// the page on folio while jsreport keeps it content-sized.
	//
	// hasDefiniteCrossSize covers the case where a row-direction parent
	// stretched us to a specific cross-size — when that happens, our
	// main-axis (vertical) size IS definite from CSS's perspective,
	// even though we don't have heightUnit set ourselves.
	if definite && remaining > 0.01 {
		totalGrow := 0.0
		for _, item := range f.items {
			totalGrow += item.grow
		}
		if totalGrow > 0 {
			for idx, item := range f.items {
				if item.grow <= 0 || idx >= len(results) {
					continue
				}
				extra := remaining * (item.grow / totalGrow)
				newH := results[idx].plan.Consumed + extra
				hs, ok := item.element.(HeightSettable)
				if ok && !hs.HasExplicitHeight() {
					hs.ForceHeight(Pt(newH))
					plan := item.element.PlanLayout(LayoutArea{Width: results[idx].itemWidth, Height: newH})
					hs.ClearHeightUnit()
					if plan.Status == LayoutFull {
						results[idx].plan = plan
					} else {
						// Content the grown box cannot hold (a float that
						// overhangs it) keeps its content-sized blocks and
						// overflows the box, which still takes the grown
						// height, so the items after it stay in place.
						results[idx].plan.Consumed = newH
					}
				}
			}
		}
	}

	// --- Phase 3: Position items (with justify-content and margin-top:auto). ---

	type colItemRange struct {
		startIdx int
		endIdx   int
		consumed float64
		baseY    float64
	}

	var fittedBlocks []PlacedBlock
	var itemRanges []colItemRange
	curY = f.padding.Top

	for i, r := range results {
		item := f.items[i]
		if i > 0 {
			curY += f.rowGap
		}

		// Apply vertical margin-top (can be negative).
		if item.marginTop != 0 {
			curY += item.marginTop
		}

		// Recalculate margin-top:auto with final sizes.
		if item.marginTopAuto && definite {
			neededBelow := 0.0
			for j := i; j < len(results); j++ {
				if j > i {
					neededBelow += f.rowGap
				}
				neededBelow += results[j].plan.Consumed
				neededBelow += f.items[j].marginBottom
			}
			autoSpace := innerHeight - (curY - f.padding.Top) - neededBelow
			if autoSpace > 0 {
				curY += autoSpace
			}
		}

		startIdx := len(fittedBlocks)
		xOffset := f.columnAlignOffset(r.align, innerWidth, r.itemWidth) + item.marginLeft
		for _, block := range r.plan.Blocks {
			b := block
			b.X += f.padding.Left + xOffset
			b.Y += curY
			fittedBlocks = append(fittedBlocks, b)
		}
		consumed := r.plan.Consumed + item.marginBottom
		itemRanges = append(itemRanges, colItemRange{startIdx, len(fittedBlocks), consumed, curY})
		curY += consumed
	}

	// Apply justify-content for column direction.
	if f.justify != JustifyFlexStart && definite && len(itemRanges) > 0 {
		heights := make([]float64, len(itemRanges))
		for i, r := range itemRanges {
			heights[i] = r.consumed
		}
		room := innerHeight
		if !f.clipsOverflow {
			// Items taller than the column start at its top.
			room = max(room, curY-f.padding.Top)
		}
		offsets := f.computeColumnJustifyOffsets(heights, room)
		for i, r := range itemRanges {
			yDelta := f.padding.Top + offsets[i] - r.baseY
			for j := r.startIdx; j < r.endIdx; j++ {
				fittedBlocks[j].Y += yDelta
			}
		}
	}

	totalH := curY + f.padding.Bottom
	if fragment {
		last := f.items[len(f.items)-1]
		totalH = boxHeightAtFoot(totalH, last.marginBottom+trailingSpace(last.element)+f.padding.Bottom, f.padding.Top+innerHeight)
	}

	// Apply explicit height if set (CSS height property).
	if f.heightUnit != nil {
		totalH = f.heightUnit.Resolve(area.Height)
	}

	consumed := f.spaceBefore + totalH + f.spaceAfter
	containerBlock := f.makeContainerBlock(fittedBlocks, totalH, area.Width, false)

	return LayoutPlan{Status: LayoutFull, Consumed: consumed, Blocks: []PlacedBlock{containerBlock}}
}

// columnAlignOffset computes the horizontal offset for cross-axis alignment in column layout.
func (f *Flex) columnAlignOffset(align AlignItems, innerWidth, itemWidth float64) float64 {
	switch align {
	case CrossAlignEnd:
		return innerWidth - itemWidth
	case CrossAlignCenter:
		return (innerWidth - itemWidth) / 2
	default:
		return 0
	}
}

// buildColumnResult assembles a LayoutPlan for a column flex that needs to split across pages.
func (f *Flex) buildColumnResult(fittedBlocks []PlacedBlock, curY, room, areaWidth float64, overflowItems []*FlexItem) LayoutPlan {
	// What is between the last part placed and the foot is trailing space.
	totalH := min(curY+f.padding.Bottom, max(room, blocksBottom(fittedBlocks)))
	return LayoutPlan{
		Status:   LayoutPartial,
		Consumed: f.spaceBefore + totalH,
		Blocks:   []PlacedBlock{f.makeContainerBlock(fittedBlocks, totalH, areaWidth, true)},
		Overflow: f.overflowWithItems(overflowItems),
	}
}

// --- Shared helpers ---

// makeContainerBlock creates the wrapper PlacedBlock with background and
// borders, without the border of a side where the flex continues on another
// page. continues reports that the flex goes on after this part.
func (f *Flex) makeContainerBlock(children []PlacedBlock, totalH, outerWidth float64, continues bool) PlacedBlock {
	borders := f.borders
	if f.openTop {
		borders.Top = Border{}
	}
	if continues || f.openBottom {
		borders.Bottom = Border{}
	}
	capturedFlex := f
	capturedH := totalH
	capturedW := outerWidth
	return PlacedBlock{
		X: 0, Y: f.spaceBefore, Width: outerWidth, Height: totalH,
		Tag: "Div",
		Draw: func(ctx DrawContext, absX, absTopY float64) {
			bottomY := absTopY - capturedH
			if capturedFlex.background != nil {
				ctx.Stream.SaveState()
				setFillColor(ctx.Stream, *capturedFlex.background)
				ctx.Stream.Rectangle(absX, bottomY, capturedW, capturedH)
				ctx.Stream.Fill()
				ctx.Stream.RestoreState()
			}
			drawCellBorders(ctx.Stream, borders, absX, bottomY, capturedW, capturedH)
		},
		Children: children,
	}
}

// computeColumnJustifyOffsets computes the Y offset for each item in column direction
// based on justify-content.
func (f *Flex) computeColumnJustifyOffsets(heights []float64, innerHeight float64) []float64 {
	n := len(heights)
	offsets := make([]float64, n)
	totalItemHeight := 0.0
	for _, h := range heights {
		totalItemHeight += h
	}

	switch f.justify {
	case JustifyFlexStart:
		y := 0.0
		for i, h := range heights {
			offsets[i] = y
			y += h + f.rowGap
		}
	case JustifyFlexEnd:
		totalGap := 0.0
		if n > 1 {
			totalGap = f.rowGap * float64(n-1)
		}
		y := innerHeight - totalItemHeight - totalGap
		for i, h := range heights {
			offsets[i] = y
			y += h + f.rowGap
		}
	case JustifyCenter:
		totalGap := 0.0
		if n > 1 {
			totalGap = f.rowGap * float64(n-1)
		}
		y := (innerHeight - totalItemHeight - totalGap) / 2
		for i, h := range heights {
			offsets[i] = y
			y += h + f.rowGap
		}
	case JustifySpaceBetween:
		if n <= 1 {
			offsets[0] = 0
		} else {
			gap := (innerHeight - totalItemHeight) / float64(n-1)
			y := 0.0
			for i, h := range heights {
				offsets[i] = y
				y += h + gap
			}
		}
	case JustifySpaceAround:
		if n == 0 {
			break
		}
		gap := (innerHeight - totalItemHeight) / float64(n)
		y := gap / 2
		for i, h := range heights {
			offsets[i] = y
			y += h + gap
		}
	case JustifySpaceEvenly:
		if n == 0 {
			break
		}
		gap := (innerHeight - totalItemHeight) / float64(n+1)
		y := gap
		for i, h := range heights {
			offsets[i] = y
			y += h + gap
		}
	}
	return offsets
}
