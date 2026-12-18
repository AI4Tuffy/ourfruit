// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"strings"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// PassageChanges compares paragraphs of two publications. Moving a paragraph preserves its citation.
func PassageChanges(original, latest []string) map[int]string {
	copies := make(map[string]int, len(latest))
	for _, text := range latest {
		copies[text]++
	}
	seen := make(map[string]int, len(original))
	for _, text := range original {
		seen[text]++
	}
	// The line differ includes the delimiter in a paragraph's identity, even at EOF.
	lines := func(text []string) string {
		if len(text) == 0 {
			return ""
		}
		return strings.Join(text, "\n") + "\n"
	}
	dmp := diffmatchpatch.New()
	before, after, _ := dmp.DiffLinesToRunes(lines(original), lines(latest))
	diffs := dmp.DiffMainRunes(before, after, false)
	changes := make(map[int]string)
	position := 0
	for i, diff := range diffs {
		if diff.Type == diffmatchpatch.DiffInsert {
			continue
		}
		count := utf8.RuneCountInString(diff.Text)
		if diff.Type == diffmatchpatch.DiffDelete {
			status := "deleted"
			if i+1 < len(diffs) && diffs[i+1].Type == diffmatchpatch.DiffInsert {
				status = "modified"
				if count > 1 || utf8.RuneCountInString(diffs[i+1].Text) > 1 {
					status = "review" // A rewritten group need not correspond paragraph by paragraph.
				}
			}
			for j := position; j < position+count; j++ {
				if copies[original[j]] == 0 {
					changes[j+1] = status
				}
			}
		}
		position += count
	}
	for i, text := range original {
		if copies[text] > 0 && copies[text] < seen[text] {
			changes[i+1] = "review"
		}
	}
	return changes
}
