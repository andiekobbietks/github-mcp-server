package main

import "testing"

func TestClassifyLockstep(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status, state string
		isPR, merged  bool
		wantDrift     bool
	}{
		{"Done", "closed", false, false, false},
		{"Todo", "open", false, false, false},
		{"In Progress", "open", true, false, false},
		{"Done", "open", false, false, true},
		{"Todo", "closed", false, false, true},
		{"In Progress", "closed", false, false, true},
		{"Done", "closed", true, true, false},
		{"Todo", "closed", true, false, true},
	}
	for _, c := range cases {
		if got := classifyLockstep(c.status, c.state, c.isPR, c.merged); got != c.wantDrift {
			t.Errorf("classifyLockstep(%q,%q,pr=%v,merged=%v)=%v want %v", c.status, c.state, c.isPR, c.merged, got, c.wantDrift)
		}
	}
}

func TestParseBoards(t *testing.T) {
	t.Parallel()
	got, err := parseBoards("3, 4,5")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != 3 || got[2] != 5 {
		t.Fatalf("parseBoards = %v", got)
	}
	if _, err := parseBoards(""); err == nil {
		t.Fatal("empty boards must error")
	}
	if _, err := parseBoards("x"); err == nil {
		t.Fatal("non-numeric board must error")
	}
}
