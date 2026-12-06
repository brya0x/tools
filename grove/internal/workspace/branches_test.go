package workspace

import "testing"

func TestValidBranch(t *testing.T) {
	for _, ok := range []string{"saludo", "feat/saludo-2", "a.b_c", "v1.2", "fix/x/y"} {
		if err := ValidBranch(ok); err != nil {
			t.Errorf("%q should be valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", "../x", "a/../b", "/abs", "a/", "a//b", "a..b", "HEAD",
		"x.lock", "a/.hidden", "a b", "a:b", "a~1", "x.", "a/-b"} {
		if err := ValidBranch(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestWithin(t *testing.T) {
	cases := map[string]bool{
		"/r/branches/x":    true,
		"/r/branches":      false,
		"/r/branches/../x": false,
		"/r/other":         false,
	}
	for child, want := range cases {
		if got := Within("/r/branches", child); got != want {
			t.Errorf("Within(%q) = %v, want %v", child, got, want)
		}
	}
}
