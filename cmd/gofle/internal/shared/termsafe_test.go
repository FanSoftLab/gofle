package shared

import "testing"

func TestTerminalSafe(t *testing.T) {
	cases := map[string]string{
		"plain.log":                "plain.log",
		"a\x1b]52;c;ZXZpbA==\x07b": "a]52;c;ZXZpbA==b",
		"a\x1b[2Jb":                "a[2Jb",
		"a\u009b31mb":              "a31mb",
		"x\u202Egol.exe":           "xgol.exe",
		"tab\there":                "tab here",
		"журнал\x7f":               "журнал",
	}

	for in, want := range cases {
		if got := TerminalSafe(in); got != want {
			t.Errorf("TerminalSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
