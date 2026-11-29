package settingstest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sbx-ui/internal/settings"
)

func TestDefault(t *testing.T) {
	got := settings.Default()
	if got.Binary != settings.DefaultBinary || got.TimeoutSeconds != settings.DefaultTimeoutSeconds {
		t.Fatalf("Default() = %+v", got)
	}
	if got.Cloud {
		t.Fatal("Cloud = true, want false")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		in      settings.Settings
		want    settings.Settings
		wantErr bool
	}{
		{
			name: "trims the binary path",
			in:   settings.Settings{Binary: "  /opt/bin/sbx  ", TimeoutSeconds: 30},
			want: settings.Settings{Binary: "/opt/bin/sbx", TimeoutSeconds: 30},
		},
		{
			name: "empty binary falls back to the default",
			in:   settings.Settings{Binary: "   ", TimeoutSeconds: 5},
			want: settings.Settings{Binary: settings.DefaultBinary, TimeoutSeconds: 5},
		},
		{
			name: "zero timeout falls back to the default",
			in:   settings.Settings{Binary: "sbx", TimeoutSeconds: 0},
			want: settings.Default(),
		},
		{
			// Zero is treated as "unset", so out-of-range needs a real negative.
			name:    "negative timeout is rejected",
			in:      settings.Settings{Binary: "sbx", TimeoutSeconds: -5},
			wantErr: true,
		},
		{
			name:    "timeout above the maximum is rejected",
			in:      settings.Settings{Binary: "sbx", TimeoutSeconds: 301},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.in.Validate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Validate(%+v) = nil error, want failure", tc.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Validate = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestOpenRejectsBlankDir(t *testing.T) {
	if _, err := settings.Open("   "); err == nil {
		t.Fatal("Open(blank) = nil error, want failure")
	}
}

func TestOpenReportsMkdirFailure(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Open(filepath.Join(file, "cfg")); err == nil {
		t.Fatal("Open under a regular file = nil error, want failure")
	} else if !strings.Contains(err.Error(), "create settings directory") {
		t.Fatalf("error = %v, want a create-directory failure", err)
	}
}

func TestOpenCreatesNestedDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "cfg")
	store, err := settings.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("directory not created: %v", err)
	}
	if got, want := filepath.Base(store.Path()), "settings.json"; got != want {
		t.Fatalf("Path base = %q, want %q", got, want)
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != settings.Default() {
		t.Fatalf("Load = %+v, want defaults", got)
	}
}

func TestLoadRejectsMalformedJSON(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatal("Load(garbage) = nil error, want failure")
	} else if !strings.Contains(err.Error(), "parse settings") {
		t.Fatalf("error = %v, want a parse failure", err)
	}
}

func TestLoadReportsReadFailure(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A directory at the settings path reads as "is a directory", which is not
	// os.ErrNotExist, so it must surface instead of silently using defaults.
	if err := os.Mkdir(store.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatal("Load(directory) = nil error, want failure")
	} else if !strings.Contains(err.Error(), "read settings") {
		t.Fatalf("error = %v, want a read failure", err)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := settings.Settings{Binary: "/opt/homebrew/bin/sbx", Cloud: true, TimeoutSeconds: 30}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Fatalf("Load = %+v, want %+v", got, want)
	}
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(settings.Settings{Binary: "sbx", TimeoutSeconds: 9999}); err == nil {
		t.Fatal("Save(out of range) = nil error, want failure")
	}
	if _, statErr := os.Stat(store.Path()); !os.IsNotExist(statErr) {
		t.Fatal("rejected settings must not be written")
	}
}

func TestSaveReportsCreateTempFailure(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(store.Path())); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(settings.Default()); err == nil {
		t.Fatal("Save into a missing directory = nil error, want failure")
	}
}

func TestSaveReportsRenameFailure(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A directory at the target path makes the final rename fail after the temp
	// file has been written and chmodded.
	if mkErr := os.Mkdir(store.Path(), 0o755); mkErr != nil {
		t.Fatal(mkErr)
	}
	err = store.Save(settings.Default())
	if err == nil {
		t.Fatal("Save over a directory = nil error, want failure")
	}
	if !strings.Contains(err.Error(), "replace settings") {
		t.Fatalf("error = %v, want a replace failure", err)
	}
}

func TestSaveLeavesNoTempFileBehind(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(settings.Default()); err != nil {
		t.Fatalf("Save: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("directory has %d entries, want only settings.json", len(entries))
	}
}
