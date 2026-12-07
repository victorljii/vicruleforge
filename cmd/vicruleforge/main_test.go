package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--version"}, &out, &errb); code != 0 {
		t.Fatalf("退出码 = %d，stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "vicruleforge version dev") {
		t.Fatalf("stdout = %q", out.String())
	}
}
