package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	got := Default()
	if got.ListenAddr != "127.0.0.1:8080" {
		t.Fatalf("ListenAddr = %q", got.ListenAddr)
	}
	if !got.AutoStartProxy {
		t.Fatal("proxy should auto-start by default")
	}
	if got.Theme != "dark" {
		t.Fatalf("Theme = %q", got.Theme)
	}
	if got.RetentionDays != 0 || got.RetentionMaxRows != 0 || got.PruneOnStart {
		t.Fatalf("retention should be disabled by default: %+v", got)
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   Settings
		want Settings
	}{
		{
			name: "fills blanks and clamps negatives",
			in: Settings{
				ListenAddr: " ", Upstream: " ", Theme: " ",
				PassThrough: []string{"  ", "*.example.com", "*.example.com"},
				MaxBodySize: -1, RetentionDays: -5, RetentionMaxRows: -10,
			},
			want: Settings{
				ListenAddr: "127.0.0.1:8080", Theme: "dark",
				PassThrough: []string{"*.example.com"},
			},
		},
		{
			name: "lowercases a known theme",
			in:   Settings{ListenAddr: "127.0.0.1:9000", Theme: "LIGHT"},
			want: Settings{ListenAddr: "127.0.0.1:9000", Theme: "light"},
		},
		{
			name: "replaces an unknown theme",
			in:   Settings{ListenAddr: "127.0.0.1:9000", Theme: "solarized"},
			want: Settings{ListenAddr: "127.0.0.1:9000", Theme: "dark"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Normalize(tc.in)
			if got.ListenAddr != tc.want.ListenAddr || got.Theme != tc.want.Theme {
				t.Fatalf("got addr=%q theme=%q, want addr=%q theme=%q",
					got.ListenAddr, got.Theme, tc.want.ListenAddr, tc.want.Theme)
			}
			if got.MaxBodySize != tc.want.MaxBodySize || got.RetentionDays != tc.want.RetentionDays ||
				got.RetentionMaxRows != tc.want.RetentionMaxRows {
				t.Fatalf("numeric fields not normalized: %+v", got)
			}
			if len(got.PassThrough) != len(tc.want.PassThrough) {
				t.Fatalf("passThrough = %v, want %v", got.PassThrough, tc.want.PassThrough)
			}
			for i := range got.PassThrough {
				if got.PassThrough[i] != tc.want.PassThrough[i] {
					t.Fatalf("passThrough = %v, want %v", got.PassThrough, tc.want.PassThrough)
				}
			}
		})
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Settings)
		wantErr bool
	}{
		{name: "defaults"},
		{name: "valid custom", mutate: func(s *Settings) {
			s.ListenAddr = "127.0.0.1:9000"
			s.Upstream = "127.0.0.1:8888"
			s.RetentionDays = 7
			s.RetentionMaxRows = 1000
		}},
		{name: "listen without port", mutate: func(s *Settings) { s.ListenAddr = "127.0.0.1" }, wantErr: true},
		{name: "listen port zero", mutate: func(s *Settings) { s.ListenAddr = "127.0.0.1:0" }, wantErr: true},
		{name: "listen port too large", mutate: func(s *Settings) { s.ListenAddr = "127.0.0.1:70000" }, wantErr: true},
		{name: "listen bad port", mutate: func(s *Settings) { s.ListenAddr = "127.0.0.1:http" }, wantErr: true},
		{name: "upstream without port", mutate: func(s *Settings) { s.Upstream = "proxy.local" }, wantErr: true},
		{name: "invalid ipv6 listen", mutate: func(s *Settings) { s.ListenAddr = "[::1" }, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := Default()
			if tc.mutate != nil {
				tc.mutate(&s)
			}
			err := Validate(Normalize(s))
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestStoreRoundTripAndPermissions(t *testing.T) {
	dir := t.TempDir()
	st := New(filepath.Join(dir, "config", "settings.json"))

	if _, err := st.Load(); err != nil {
		t.Fatalf("load missing file: %v", err)
	}
	want := Settings{
		ListenAddr: "127.0.0.1:9090", Upstream: "127.0.0.1:8888",
		PassThrough: []string{"*.internal"}, MaxBodySize: 1024,
		AutoStartProxy: false, RetentionDays: 14, RetentionMaxRows: 500,
		PruneOnStart: true, Theme: "light",
	}
	if err := st.Save(want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.ListenAddr != want.ListenAddr || got.Theme != want.Theme ||
		got.RetentionDays != want.RetentionDays || got.RetentionMaxRows != want.RetentionMaxRows ||
		got.MaxBodySize != want.MaxBodySize || got.AutoStartProxy != want.AutoStartProxy ||
		got.PruneOnStart != want.PruneOnStart || len(got.PassThrough) != 1 ||
		got.PassThrough[0] != want.PassThrough[0] {
		t.Fatalf("roundtrip mismatch: got %+v, want %+v", got, want)
	}

	info, err := os.Stat(st.Path())
	if err != nil {
		t.Fatalf("stat settings file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("settings file mode = %o, want 600", perm)
	}
	dirInfo, err := os.Stat(filepath.Dir(st.Path()))
	if err != nil {
		t.Fatalf("stat settings dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("settings dir mode = %o, want 700", perm)
	}

	entries, err := os.ReadDir(filepath.Dir(st.Path()))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("leftover temp files after save: %v", entries)
	}
}

func TestStoreSaveRejectsInvalidSettings(t *testing.T) {
	st := New(filepath.Join(t.TempDir(), "settings.json"))
	bad := Default()
	bad.ListenAddr = "not-an-address"
	if err := st.Save(bad); err == nil {
		t.Fatal("expected validation error")
	}
	if _, err := os.Stat(st.Path()); !os.IsNotExist(err) {
		t.Fatalf("invalid settings should not be written: %v", err)
	}
}

func TestStoreLoadRejectsCorruptJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(path).Load(); err == nil {
		t.Fatal("expected JSON error")
	}
}
