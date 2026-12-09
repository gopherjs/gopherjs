package prelude

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestGlobalThisInModule(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("needs os/exec")
	}
	// Modules have no top-level this. Remove Node's legacy global alias
	// so that only the standard globalThis is available.
	cmd := exec.Command("node", "--input-type=module")
	cmd.Stdin = strings.NewReader("delete globalThis.global;\n" + prelude +
		"\nif ($global !== globalThis) throw new Error('incorrect global object');")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("running prelude: %v\n%s", err, out)
	}
}
