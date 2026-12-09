package ui

import (
	"testing"
	"time"
	"unicode/utf8"
)

func TestBoxGraph(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		dot  []rune
		want []string
	}{
		{"linear", []string{"* ", "* ", "* "}, []rune{'●', '●', '●'}, []string{"● ", "● ", "● "}},
		{"head and merge dots", []string{"* ", "* "}, []rune{'◉', '○'}, []string{"◉ ", "○ "}},
		{"fork", []string{"* ", "|\\ ", "| * "}, []rune{'○', 0, '●'}, []string{"○ ", "├─╮", "│ ● "}},
		{"merge", []string{"| * ", "|/ ", "* "}, []rune{'●', 0, '●'}, []string{"│ ● ", "├─╯", "● "}},
		{"two merges side by side", []string{"|\\ \\ ", "| * |", "|/ /"}, []rune{0, '●', 0}, []string{"├─╮╲ ", "│ ● │", "├─╯╱"}},
		{"shift", []string{"| |/ ", "|/| "}, []rune{0, 0}, []string{"│ │╱ ", "│╱│ "}},
		{"octopus", []string{"|\\-. ", "| | * "}, []rune{0, '●'}, []string{"│╲─. ", "│ │ ● "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := boxGraph(tt.in, tt.dot)
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("row %d: got %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestBoxGraphTrimmedRows(t *testing.T) {
	// git trims trailing spaces: the fork and the merge-in take the cell.
	got := boxGraph([]string{"*", "|\\", "| *", "|/", "*"}, []rune{'●', 0, '●', 0, '●'})
	want := []string{"●", "├─╮", "│ ●", "├─╯", "●"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestBoxGraphKeepsWidth(t *testing.T) {
	in := []string{"* ", "|\\ ", "| * ", "|\\ \\ ", "|/ /", "| |/ ", "|\\-. ", "\x1b* ", "_/ "}
	got := boxGraph(in, make([]rune, len(in)))
	for i := range in {
		// Only a fork or merge-in at the end of a row may take one more cell.
		if a, b := utf8.RuneCountInString(sanitize(in[i])), utf8.RuneCountInString(got[i]); b < a || b > a+1 {
			t.Errorf("row %d: %d runes in, %d out (%q)", i, a, b, got[i])
		}
	}
}

func TestLanesOnly(t *testing.T) {
	for in, want := range map[string]string{
		"* ":    "│ ",
		"|\\ ":  "│  ",
		"| * |": "│ │ │",
		"|/ /":  "│   ",
	} {
		if got := lanesOnly(in); got != want {
			t.Errorf("lanesOnly(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDayLabel(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	for _, tt := range []struct {
		t    time.Time
		want string
	}{
		{now, "Today"},
		{now.Add(-14 * time.Hour), "Today"},
		{now.AddDate(0, 0, -1), "Yesterday"},
		{now.AddDate(0, 0, -2), "Monday"},
		{now.AddDate(0, 0, -6), "Thursday"},
		{now.AddDate(0, 0, -7), "Dec 2"},
		{now.AddDate(0, -3, 0), "Sep 9"},
		{now.AddDate(-1, 0, 0), "Dec 9, 2025"},
	} {
		if got := dayLabel(tt.t, now); got != tt.want {
			t.Errorf("dayLabel(%v) = %q, want %q", tt.t, got, tt.want)
		}
	}
}
