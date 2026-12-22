package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The license texts and LICENSES.md must have the current version of every
// direct dependency; if not, run scripts/collect-licenses.sh and update
// LICENSES.md. The script's --check covers the indirect ones.
func TestThirdPartyLicenses(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	texts := read("frontend/src/assets/third-party-licenses.txt")
	list := read("LICENSES.md")

	deps := regexp.MustCompile(`(?m)^\t(\S+) (v\S+)$`).FindAllStringSubmatch(read("go.mod"), -1)
	if len(deps) == 0 {
		t.Fatal("no direct dependencies found in go.mod")
	}

	for _, m := range deps {
		if !strings.Contains(texts, m[1]+" "+m[2]+" (") {
			t.Errorf("no license text for %s %s", m[1], m[2])
		}

		if !regexp.MustCompile(`(?m)^\| \[` + regexp.QuoteMeta(m[1]) + `\]\(\S+\) \| ` + regexp.QuoteMeta(m[2]) + ` \|`).MatchString(list) {
			t.Errorf("LICENSES.md does not list %s %s", m[1], m[2])
		}
	}

	for _, s := range []string{"GoFLE contributors", "Go standard library", "Medeo Mono font", "Feather Icons", "GNU LESSER GENERAL PUBLIC LICENSE"} {
		if !strings.Contains(texts, s) {
			t.Errorf("%q is missing in the license texts", s)
		}
	}
}
