// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package fulcrum

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
)

// printedLine is one line of text a reader sees: the words on one baseline of
// a page that are drawn inside every clip in force where they are drawn,
// joined left to right with their spaces left out.
type printedLine struct {
	page  int
	y     float64
	text  string
	parts []printedPart // the spans of text, left to right
}

// printedPart is one span of a printed line: where it starts and its text
// with the spaces left out.
type printedPart struct {
	x    float64
	text string
}

// x returns where marker starts on the line: the start of the span that
// holds its first character, or false when the line does not hold marker.
func (l printedLine) x(marker string) (float64, bool) {
	at := strings.Index(l.text, marker)
	if at < 0 {
		return 0, false
	}
	for _, p := range l.parts {
		if at < len(p.text) {
			return p.x, true
		}
		at -= len(p.text)
	}
	return 0, false
}

// printedLines returns the printed lines of every page, top to bottom.
func printedLines(t *testing.T, pdf []byte) []printedLine {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out []printedLine
	for i := range r.PageCount() {
		page, err := r.Page(i)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		ops, err := page.ContentOps()
		if err != nil {
			t.Fatalf("content ops on page %d: %v", i, err)
		}
		spans, err := page.TextSpans()
		if err != nil {
			t.Fatalf("text spans on page %d: %v", i, err)
		}
		v := page.VisibleBox()
		shows, _, _ := pageMarks(ops, clipBox{v.X1, v.Y1, v.X2, v.Y2})
		var printed []reader.TextSpan
		for _, s := range spans {
			// A TJ array yields a span per string; each takes the clip
			// of the show that began its run on the baseline.
			var clip *clipBox
			bestX := math.Inf(-1)
			for _, sh := range shows {
				if math.Abs(sh.y-s.Y) < 0.01 && sh.x <= s.X+0.01 && sh.x > bestX {
					bestX, clip = sh.x, &sh.clip
				}
			}
			if clip != nil && s.Visible && clip.contains(s.X, s.Y) {
				printed = append(printed, s)
			}
		}
		slices.SortStableFunc(printed, func(a, b reader.TextSpan) int {
			if math.Abs(a.Y-b.Y) > 1 {
				return cmp.Compare(b.Y, a.Y)
			}
			return cmp.Compare(a.X, b.X)
		})
		for j, s := range printed {
			if j == 0 || math.Abs(s.Y-printed[j-1].Y) > 1 {
				out = append(out, printedLine{page: i, y: s.Y})
			}
			text := strings.ReplaceAll(s.Text, " ", "")
			l := &out[len(out)-1]
			l.text += text
			l.parts = append(l.parts, printedPart{x: s.X, text: text})
		}
	}
	return out
}

// filledPath is a path a page fills: its bounding box in page space and the
// fill colour operator in force, such as "0.9 0.9 0.9 rg".
type filledPath struct {
	page  int
	box   clipBox
	color string
}

// filledPaths returns the paths every page fills, in drawing order.
func filledPaths(t *testing.T, pdf []byte) []filledPath {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out []filledPath
	for i := range r.PageCount() {
		page, err := r.Page(i)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		ops, err := page.ContentOps()
		if err != nil {
			t.Fatalf("content ops on page %d: %v", i, err)
		}
		v := page.VisibleBox()
		_, fills, _ := pageMarks(ops, clipBox{v.X1, v.Y1, v.X2, v.Y2})
		for _, f := range fills {
			f.page = i
			out = append(out, f)
		}
	}
	return out
}

type clipBox struct{ x1, y1, x2, y2 float64 }

func (b clipBox) contains(x, y float64) bool {
	return x >= b.x1-0.01 && x <= b.x2+0.01 && y >= b.y1-0.01 && y <= b.y2+0.01
}

// textShow is where a text-showing operator starts drawing, in page space,
// and the clip box in force there.
type textShow struct {
	x, y float64
	clip clipBox
}

// pageMarks follows a page's content stream as folio writes it and returns
// each text show with the clip in force, and each filled path with the fill
// colour in force. Paths are reduced to their bounding boxes, which is exact
// for the rectangles and rounded rectangles folio clips to and fills.
func pageMarks(ops []reader.ContentOp, page clipBox) (shows []textShow, fills, strokes []filledPath) {
	type state struct {
		ctm  [6]float64
		clip clipBox
		fill string
	}
	identity := [6]float64{1, 0, 0, 1, 0, 0}
	st := state{ctm: identity, clip: page, fill: "0 g"}
	var stack []state
	var path [][2]float64
	clipping := false
	line := identity

	num := func(op reader.ContentOp, i int) float64 {
		v := op.Operands[i]
		if v.IsInt {
			return float64(v.Int)
		}
		return v.Real
	}
	for _, op := range ops {
		switch op.Operator {
		case "q":
			stack = append(stack, st)
		case "Q":
			if n := len(stack); n > 0 {
				st, stack = stack[n-1], stack[:n-1]
			}
		case "cm":
			st.ctm = matMul([6]float64{num(op, 0), num(op, 1), num(op, 2), num(op, 3), num(op, 4), num(op, 5)}, st.ctm)
		case "re":
			x, y, w, h := num(op, 0), num(op, 1), num(op, 2), num(op, 3)
			for _, c := range [][2]float64{{x, y}, {x + w, y}, {x, y + h}, {x + w, y + h}} {
				path = append(path, matApply(st.ctm, c[0], c[1]))
			}
		case "m", "l", "c", "v", "y":
			for i := 0; i+1 < len(op.Operands); i += 2 {
				path = append(path, matApply(st.ctm, num(op, i), num(op, i+1)))
			}
		case "g", "rg", "k":
			var c strings.Builder
			for i := range op.Operands {
				fmt.Fprintf(&c, "%g ", num(op, i))
			}
			st.fill = c.String() + op.Operator
		case "W", "W*":
			clipping = true
		case "n", "f", "F", "f*", "S", "s", "B", "B*", "b", "b*":
			b := clipBox{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
			for _, p := range path {
				b = clipBox{min(b.x1, p[0]), min(b.y1, p[1]), max(b.x2, p[0]), max(b.y2, p[1])}
			}
			if clipping && len(path) > 0 {
				st.clip = clipBox{max(st.clip.x1, b.x1), max(st.clip.y1, b.y1), min(st.clip.x2, b.x2), min(st.clip.y2, b.y2)}
			}
			switch op.Operator {
			case "S", "s":
				if len(path) > 0 {
					strokes = append(strokes, filledPath{box: b})
				}
			case "f", "F", "f*", "B", "B*", "b", "b*":
				if len(path) > 0 {
					fills = append(fills, filledPath{box: b, color: st.fill})
				}
			}
			path, clipping = nil, false
		case "BT":
			line = identity
		case "Td", "TD":
			line = matMul([6]float64{1, 0, 0, 1, num(op, 0), num(op, 1)}, line)
		case "Tm":
			line = [6]float64{num(op, 0), num(op, 1), num(op, 2), num(op, 3), num(op, 4), num(op, 5)}
		case "Tj", "TJ", "'", "\"":
			p := matApply(st.ctm, line[4], line[5])
			shows = append(shows, textShow{x: p[0], y: p[1], clip: st.clip})
		}
	}
	return shows, fills, strokes
}

// matMul returns the PDF matrix product a × b.
func matMul(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[1]*b[2],
		a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2],
		a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4],
		a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

func matApply(m [6]float64, x, y float64) [2]float64 {
	return [2]float64{m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]}
}
