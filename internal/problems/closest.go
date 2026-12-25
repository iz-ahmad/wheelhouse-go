package problems

import (
	"slices"
	"strings"
)

// Closest is the known name that was probably meant, if there is one.
func Closest(name string, known []string) (string, bool) {
	typed := []rune(strings.ToLower(name))
	if len(typed) == 0 {
		return "", false
	}

	best, fewest := "", 0
	for _, candidate := range known {
		other := []rune(strings.ToLower(candidate))
		edits := distance(typed, other)
		if edits > max(1, max(len(typed), len(other))/3) {
			continue
		}
		if best == "" || edits < fewest {
			best, fewest = candidate, edits
		}
	}

	return best, best != ""
}

// Levenshtein, with a swap of two neighbors as one edit.
func distance(a, b []rune) int {
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}

	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			change := 1
			if a[i-1] == b[j-1] {
				change = 0
			}
			rows[i][j] = slices.Min([]int{rows[i-1][j] + 1, rows[i][j-1] + 1, rows[i-1][j-1] + change})
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}

	return rows[len(a)][len(b)]
}
