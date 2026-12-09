package dirview

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// toolNeeds maps each tool TOOLS lists to its need.
var toolNeeds = sync.OnceValues(func() (map[string]string, error) {
	b, err := os.ReadFile("TOOLS")
	if err != nil {
		return nil, err
	}
	needs := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		needs[f[0]] = strings.Join(f, " ")
	}
	return needs, sc.Err()
})

// needTool returns the path of the tool name, a command or a font family
// as TOOLS spells it. Where the tool is missing it skips t, or fails t
// when REQUIRE_TOOLS is set, as CI sets it. It fails t where TOOLS
// does not list name, so the list holds every tool a test needs. A font's
// path is "".
func needTool(t *testing.T, name string) string {
	t.Helper()
	needs, err := toolNeeds()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := needs[name]; !ok {
		t.Fatalf("TOOLS does not list %s", name)
	}
	missing := func() {
		t.Helper()
		if os.Getenv("REQUIRE_TOOLS") != "" {
			t.Fatalf("%s is not installed; ci/tools install installs it", name)
		}
		t.Skipf("%s is not installed", name)
	}
	if name[0] >= 'A' && name[0] <= 'Z' {
		out, err := exec.Command("fc-list", strings.ReplaceAll(name, "-", " "), "file").Output()
		if err != nil || len(bytes.TrimSpace(out)) == 0 {
			missing()
		}
		return ""
	}
	p, err := exec.LookPath(name)
	if err != nil {
		missing()
	}
	return p
}

// Each row of TOOLS has a need ci/tools knows, a package or a version,
// and a purpose, and doc/tools.md is what ci/tools doc writes from it.
func TestToolsList(t *testing.T) {
	needs, err := toolNeeds()
	if err != nil {
		t.Fatal(err)
	}
	for name, row := range needs {
		f := strings.Fields(row)
		if len(f) < 5 {
			t.Errorf("%s: %d columns, want a name, need, package, version and purpose", name, len(f))
			continue
		}
		switch f[1] {
		case "runtime", "recommend", "suggest", "build", "test":
		default:
			t.Errorf("%s: unknown need %q", name, f[1])
		}
		if (f[2] == "-") == (f[3] == "-") && name != "chromium" {
			t.Errorf("%s: give a Debian package or a release version, not both or neither", name)
		}
	}
	out, err := exec.Command("sh", "ci/tools", "doc").Output()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("doc/tools.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, doc) {
		t.Error("doc/tools.md is not what ci/tools doc writes; run ci/tools doc > doc/tools.md")
	}
}

// ci/tools's usage text is docopt, and docopt takes its command lines.
func TestToolsUsageIsDocopt(t *testing.T) {
	out, err := exec.Command("sh", "ci/tools", "--help").Output()
	if err != nil {
		t.Fatal(err)
	}
	checkDocopt(t, string(out), [][]string{
		{"list"}, {"list", "build", "test"}, {"check"}, {"install", "test"},
		{"debian", "runtime"}, {"doc"}, {"-h"}, {"--version"},
	})
}
