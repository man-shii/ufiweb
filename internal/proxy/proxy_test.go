package proxy

import (
	"strings"
	"testing"
)

func TestEnsureController(t *testing.T) {
	in := "mixed-port: 7890\nsecret: abc\n"
	out := ensureController(in)
	if !strings.Contains(out, "external-controller: 127.0.0.1:9090") {
		t.Fatalf("missing controller: %s", out)
	}
	if strings.Count(out, "secret:") != 1 {
		t.Fatalf("duplicate secret: %s", out)
	}
	if !strings.HasSuffix(out, in) {
		t.Fatalf("original body changed: %s", out)
	}
}

func TestEnsureControllerPreserves(t *testing.T) {
	in := "external-controller: 127.0.0.1:9091\nsecret: x\nmixed-port: 7890\n"
	if got := ensureController(in); got != in {
		t.Fatalf("changed: %q", got)
	}
}

func TestEnsureControllerMissingSecret(t *testing.T) {
	in := "external-controller: 127.0.0.1:9090\nmixed-port: 7890\n"
	out := ensureController(in)
	if strings.Count(out, "secret:") != 1 {
		t.Fatalf("secret not added once: %s", out)
	}
}
