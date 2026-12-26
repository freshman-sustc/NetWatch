package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableDirectory(t *testing.T) {
	for _, tc := range []struct{ platform, executable string }{
		{"windows", "NetWatch.exe"}, {"linux", "netwatch"},
		{"darwin", "NetWatch.app/Contents/MacOS/NetWatch"},
		{"darwin", "NetWatch"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, tc.executable)
			if err := os.MkdirAll(filepath.Dir(exe), 0700); err != nil {
				t.Fatal(err)
			}
			before, err := directoryFor(exe, tc.platform)
			if err != nil {
				t.Fatal(err)
			}
			base, err := defaultDirectory()
			if err != nil || before != base {
				t.Fatalf("default: %s, %v", before, err)
			}
			if err := os.WriteFile(filepath.Join(dir, "NetWatch.portable"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := directoryFor(exe, tc.platform)
			if err != nil || got != filepath.Join(dir, "NetWatch-data") {
				t.Fatalf("portable: %s, %v", got, err)
			}
		})
	}
}

func TestVersions(t *testing.T) {
	for _, name := range []string{"ui/package.json", "ui/package-lock.json"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var p struct{ Version string }
		if err := json.Unmarshal(data, &p); err != nil || p.Version != version {
			t.Fatalf("%s: %s, %v", name, p.Version, err)
		}
	}
}
