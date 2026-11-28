package settings

import (
	"errors"
	"reflect"
	"testing"

	"github.com/rz1-labs/reprise/internal/run"
)

// Every built-in list must load, have unique names, and use the right
// storage for its OS. This catches typos when someone adds a setting.
func TestKnownListsAreValid(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		list, err := Known(goos)
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		if len(list) == 0 {
			t.Fatalf("%s: empty list", goos)
		}
		names := map[string]bool{}
		for _, s := range list {
			if s.Name == "" || s.Description == "" {
				t.Errorf("%s: entry without a name or description: %+v", goos, s)
			}
			if names[s.Name] {
				t.Errorf("%s: %s is listed twice", goos, s.Name)
			}
			names[s.Name] = true
			ok := map[string]bool{
				"windows": s.Registry != nil && s.Defaults == nil && s.GSettings == nil,
				"darwin":  s.Defaults != nil && s.Registry == nil && s.GSettings == nil,
				"linux":   s.GSettings != nil && s.Registry == nil && s.Defaults == nil,
			}[goos]
			if !ok {
				t.Errorf("%s: %s uses the wrong kind of storage", goos, s.Name)
			}
			if r := s.Registry; r != nil && (!startsWith(r.Key, `HKCU\`) || (r.Type != "REG_DWORD" && r.Type != "REG_SZ")) {
				t.Errorf("%s: registry entries must be HKCU and REG_DWORD or REG_SZ", s.Name)
			}
		}
	}
}

func startsWith(s, prefix string) bool { return len(s) >= len(prefix) && s[:len(prefix)] == prefix }

func TestRegistryReadWrite(t *testing.T) {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	st := Setting{Name: "apps_dark_mode", Registry: &Registry{Key: key, Value: "AppsUseLightTheme", Type: "REG_DWORD"}}
	fake := &run.Fake{Results: map[string]run.Result{
		"reg query " + key + " /v AppsUseLightTheme":                    {Stdout: "\r\nHKEY_CURRENT_USER\\Software\\...\\Personalize\r\n    AppsUseLightTheme    REG_DWORD    0x0\r\n\r\n"},
		"reg add " + key + " /v AppsUseLightTheme /t REG_DWORD /d 1 /f": {},
	}}
	s := &Store{R: fake}
	v, err := s.Read(st)
	if err != nil || v == nil || *v != "0x0" {
		t.Fatalf("Read = %v, %v", v, err)
	}
	one := "0x1"
	if err := s.Write(st, &one); err != nil {
		t.Fatalf("Write: %v", err)
	}
	zero := "0"
	if !Same(st, v, &zero) || Same(st, v, &one) {
		t.Error("Same should treat 0x0 and 0 as equal, and 0x0 and 0x1 as different")
	}
}

func TestRegistryValueWithSpaces(t *testing.T) {
	v, err := parseRegQuery("    Wallpaper    REG_SZ    C:\\My Pictures\\sea.jpg\r\n", "Wallpaper")
	if err != nil || v == nil || *v != `C:\My Pictures\sea.jpg` {
		t.Fatalf("got %v, %v", v, err)
	}
}

func TestRegistryMissingValueIsNil(t *testing.T) {
	st := Setting{Registry: &Registry{Key: `HKCU\X`, Value: "Y", Type: "REG_SZ"}}
	fake := &run.Fake{Results: map[string]run.Result{
		`reg query HKCU\X /v Y`: {Stderr: "ERROR: The system was unable to find the specified registry key or value.", Err: errors.New("exit status 1")},
	}}
	v, err := (&Store{R: fake}).Read(st)
	if err != nil || v != nil {
		t.Fatalf("got %v, %v; want nil, nil", v, err)
	}
}

func TestDefaultsBoolAndRestart(t *testing.T) {
	st := Setting{Defaults: &Defaults{Domain: "com.apple.dock", Key: "autohide", Type: "bool", Restart: "Dock"}}
	fake := &run.Fake{Results: map[string]run.Result{
		"defaults read com.apple.dock autohide":             {Stdout: "1\n"},
		"defaults write com.apple.dock autohide -bool true": {},
		"killall Dock": {},
	}}
	s := &Store{R: fake}
	v, err := s.Read(st)
	if err != nil || *v != "1" {
		t.Fatalf("Read = %v, %v", v, err)
	}
	if err := s.Write(st, v); err != nil {
		t.Fatalf("Write: %v", err)
	}
	s.Finish()
	want := []string{"defaults read com.apple.dock autohide", "defaults write com.apple.dock autohide -bool true", "killall Dock"}
	if !reflect.DeepEqual(fake.Calls, want) {
		t.Errorf("calls = %q", fake.Calls)
	}
}

func TestDefaultsMissingAndDelete(t *testing.T) {
	st := Setting{Defaults: &Defaults{Domain: "NSGlobalDomain", Key: "AppleInterfaceStyle", Type: "string"}}
	notThere := run.Result{Stderr: "The domain/default pair of (NSGlobalDomain, AppleInterfaceStyle) does not exist", Err: errors.New("exit status 1")}
	fake := &run.Fake{Results: map[string]run.Result{
		"defaults read NSGlobalDomain AppleInterfaceStyle":   notThere,
		"defaults delete NSGlobalDomain AppleInterfaceStyle": notThere,
	}}
	s := &Store{R: fake}
	if v, err := s.Read(st); err != nil || v != nil {
		t.Fatalf("Read = %v, %v", v, err)
	}
	if err := s.Write(st, nil); err != nil {
		t.Fatalf("deleting a missing key should be fine: %v", err)
	}
}

func TestGSettings(t *testing.T) {
	st := Setting{GSettings: &GSettings{Schema: "org.gnome.desktop.interface", Key: "color-scheme"}}
	fake := &run.Fake{Results: map[string]run.Result{
		"gsettings get org.gnome.desktop.interface color-scheme":               {Stdout: "'prefer-dark'\n"},
		"gsettings set org.gnome.desktop.interface color-scheme 'prefer-dark'": {},
	}}
	s := &Store{R: fake}
	v, err := s.Read(st)
	if err != nil || *v != "'prefer-dark'" {
		t.Fatalf("Read = %v, %v", v, err)
	}
	if err := s.Write(st, v); err != nil {
		t.Fatalf("Write: %v", err)
	}
}

func TestRegistryWriteTellsWindows(t *testing.T) {
	var areas []string
	old := broadcast
	broadcast = func(area string) { areas = append(areas, area) }
	defer func() { broadcast = old }()

	st := Setting{Registry: &Registry{Key: `HKCU\X`, Value: "Y", Type: "REG_DWORD"}}
	fake := &run.Fake{Results: map[string]run.Result{`reg add HKCU\X /v Y /t REG_DWORD /d 0 /f`: {}}}
	s := &Store{R: fake}
	s.Finish()
	if len(areas) != 0 {
		t.Fatalf("nothing was written, but Finish still broadcast %q", areas)
	}
	zero := "0x0"
	if err := s.Write(st, &zero); err != nil {
		t.Fatalf("Write: %v", err)
	}
	s.Finish()
	if len(areas) == 0 || areas[0] != "ImmersiveColorSet" {
		t.Errorf("broadcast %q, want ImmersiveColorSet first", areas)
	}
}

func TestShowUsesReadableNames(t *testing.T) {
	list, err := Known("windows")
	if err != nil {
		t.Fatal(err)
	}
	var dark Setting
	for _, st := range list {
		if st.Name == "apps_dark_mode" {
			dark = st
		}
	}
	zero, one, odd := "0x0", "1", "7"
	for _, c := range []struct {
		v    *string
		want string
	}{{&zero, "dark"}, {&one, "light"}, {&odd, "7"}, {nil, "(not set)"}} {
		if got := Show(dark, c.v); got != c.want {
			t.Errorf("Show(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}
