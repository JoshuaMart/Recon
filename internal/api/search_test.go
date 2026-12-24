package api

import "testing"

// A title is written by its target: a spreadsheet must not run it.
func TestCSVCellsAreNotFormulas(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "Admin": "Admin", "1 = 2": "1 = 2",
		`=HYPERLINK("http://evil.test")`: `'=HYPERLINK("http://evil.test")`,
		"+1":                             "'+1", "-1": "'-1", "@SUM(A1)": "'@SUM(A1)", "\t=1": "'\t=1",
	} {
		if got := cell(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
