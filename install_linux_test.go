package main

import "testing"

func TestDesktopExecPathQuotesSpecialCharacters(t *testing.T) {
	path := "/home/first last/$demo%u\"back`tick\\app"
	want := `"/home/first last/\\$demo%%u\\"back\\` + "`" + `tick\\\\app"`
	got, err := desktopExecPath(path)
	if err != nil || got != want {
		t.Fatalf("desktopExecPath(%q) = %q, %v, want %q", path, got, err, want)
	}
	for _, invalid := range []string{"relative", "/home/a\nExec=override", "/home/a=invalid"} {
		if _, err := desktopExecPath(invalid); err == nil {
			t.Errorf("unexpectedly accepted %q", invalid)
		}
	}
}
