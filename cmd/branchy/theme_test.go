package main

import "testing"

func TestThemeEnv(t *testing.T) {
	for _, tc := range []struct {
		theme, noColor string
		name           string
		query, mono    bool
	}{
		{"", "", "", true, false},
		{"auto", "", "auto", true, false},
		{"dark", "", "dark", false, false},
		{"light", "", "light", false, false},
		{" LIGHT ", "", "light", false, false},
		{"junk", "", "junk", true, false},
		{"", "1", "", true, true},
		{"light", "yes", "light", false, true},
		{"", "0", "", true, true},
		{"", "false", "", true, true},
	} {
		name, query, mono := themeEnv(tc.theme, tc.noColor)
		if name != tc.name || query != tc.query || mono != tc.mono {
			t.Errorf("themeEnv(%q, %q) = %q, %v, %v; want %q, %v, %v",
				tc.theme, tc.noColor, name, query, mono, tc.name, tc.query, tc.mono)
		}
	}
}
