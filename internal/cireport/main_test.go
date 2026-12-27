package main

import (
	"io"
	"slices"
	"strings"
	"testing"
)

func TestOnlyExecutedBlocksOnNewSideOfDiff(t *testing.T) {
	diff := changedLines(`+++ b/list.go
@@ -5 +5 @@
@@ -9,3 +9,0 @@
@@ -14,0 +12,2 @@
+++ b/other.go
@@ -1 +1 @@
`)
	for _, tc := range []struct {
		profile string
		hit     bool
	}{
		{"demo/list.go:4.1,5.3 1 1", true},
		{"demo/list.go:5.1,6.2 1 0", false},
		{"demo/list.go:9.1,9.8 1 1", false},
		{"demo/list.go:13.1,15.5 2 3", true},
		{"demo/other.go:5.1,7.2 1 1", false},
		{"demo/list.go:4.1,5.3 1 1\ndemo/list.go:12.1,13.3 1 1", true},
	} {
		got := overlaps(diff, tc.profile, "demo")
		var want []string
		if tc.hit {
			want = []string{"list.go"}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", tc.profile, got, want)
		}
	}
}

func TestReportUsesActualTestOutcomes(t *testing.T) {
	events := `{"Package":"cli","Action":"attr","Test":"A","Key":"property","Value":"first"}
{"Package":"cli","Action":"attr","Test":"B","Key":"property","Value":"second"}
{"Package":"cli","Action":"attr","Test":"C","Key":"property","Value":"third"}
{"Package":"cli","Action":"attr","Test":"D","Key":"property","Value":"fourth"}
{"Package":"cli","Action":"fail","Test":"B"}
{"Package":"cli","Action":"skip","Test":"C"}
{"Package":"cli","Action":"pass","Test":"A"}
{"Package":"other","Action":"pass","Test":"D"}
`
	props, err := collect(strings.NewReader(events), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	report(&out, props, nil, "demo")
	for _, s := range []string{"comparison unavailable", "Passed · **", "Failed · **", "Skipped · **", "Incomplete · **"} {
		if strings.Count(out.String(), s) != 1 {
			t.Fatalf("want one %q in %s", s, out.String())
		}
	}
}

func TestMalformedInputFails(t *testing.T) {
	if _, err := collect(strings.NewReader("{"), io.Discard); err == nil {
		t.Fatal("accepted truncated test output")
	}
}
