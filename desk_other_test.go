//go:build !windows

package main

import (
	"strings"
	"testing"
)

func TestSplitExec(t *testing.T) {
	for in, want := range map[string]string{
		`/usr/bin/x %U`:                             "/usr/bin/x",
		`"/opt/my app/run" --name="a b" %f`:         "/opt/my app/run|--name=a b",
		`env A=1 sh -c "echo \"hi\" 100%%"`:         `env|A=1|sh|-c|echo "hi" 100%`,
		`flatpak run --file-forwarding a @@u %U @@`: "flatpak|run|--file-forwarding|a|@@u|@@",
	} {
		if got := strings.Join(splitExec(in), "|"); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	for s, want := range map[string]bool{"youtube.com": true, "https://ya.ru/x?y=1": true, "Discord": false, "file:///etc/passwd": false, "javascript:alert(1)": false, "a b.com": false} {
		if webLink.MatchString(s) != want {
			t.Error(s)
		}
	}
}
