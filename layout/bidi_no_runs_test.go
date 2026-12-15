// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import "testing"

// TestBidiLineStartingWithParagraphSeparator pins the v0.9.1-fulcrum.43
// patch. x/text's Paragraph.SetString classifies runes only up to the first
// rune of Bidi class B (paragraph separator), so a line whose text starts with
// one leaves nothing classified, and Order returns an Ordering with no runs,
// whose Direction panics. The line keeps its words in logical order and takes
// the base direction, with auto taken as LTR.
func TestBidiLineStartingWithParagraphSeparator(t *testing.T) {
	lines := []struct {
		name  string
		words []Word
	}{
		{"group separator", makeWords("\x1dABC")},
		{"group separator before a GS1 code and a word", makeWords("\x1d0112345678901231", "lot")},
		{"file separator", makeWords("\x1cABC")},
		{"record separator", makeWords("\x1eABC")},
		{"line feed", makeWords("\nABC")},
		{"next line alone", makeWords("\u0085")},
		{"paragraph separator", makeWords(" ABC")},
		{"after an inline block", []Word{{Width: 12, InlineBlock: &Div{}}, {Text: "\x1dABC", Width: 24}}},
	}
	bases := []struct {
		name       string
		base, want Direction
	}{
		{"ltr", DirectionLTR, DirectionLTR},
		{"rtl", DirectionRTL, DirectionRTL},
		{"auto", DirectionAuto, DirectionLTR},
	}
	for _, l := range lines {
		for _, b := range bases {
			t.Run(l.name+"/"+b.name, func(t *testing.T) {
				got, dir := resolveLineBidi(l.words, b.base)
				if dir != b.want {
					t.Errorf("direction = %v, want %v", dir, b.want)
				}
				if len(got) != len(l.words) {
					t.Fatalf("got %d words %q, want %d %q", len(got), wordTexts(got), len(l.words), wordTexts(l.words))
				}
				for i := range got {
					if got[i].Text != l.words[i].Text || got[i].InlineBlock != l.words[i].InlineBlock {
						t.Errorf("word %d = %q, want %q in logical order", i, got[i].Text, l.words[i].Text)
					}
				}
			})
		}
	}
}

// TestBidiParagraphSeparatorInsideLineKeepsWords is a control: a separator
// after the first rune leaves the runes before it classified, so the line
// has runs and resolves as before.
func TestBidiParagraphSeparatorInsideLineKeepsWords(t *testing.T) {
	for _, base := range []Direction{DirectionLTR, DirectionAuto} {
		words := makeWords("lot", "\x1dABC")
		got, dir := resolveLineBidi(words, base)
		if dir != DirectionLTR {
			t.Errorf("base %v: direction = %v, want LTR", base, dir)
		}
		if texts := wordTexts(got); len(texts) != 2 || texts[0] != "lot" || texts[1] != "\x1dABC" {
			t.Errorf("base %v: words = %q, want [lot \\x1dABC]", base, texts)
		}
	}
}
