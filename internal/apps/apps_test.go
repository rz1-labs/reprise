package apps

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rz1-labs/reprise/internal/manifest"
	"github.com/rz1-labs/reprise/internal/run"
)

func TestWingetList(t *testing.T) {
	export := filepath.Join(t.TempDir(), "export.json")
	// A real export, trimmed down, including the byte-order mark winget writes.
	json := "\ufeff" + `{
	  "Sources": [
	    {"Packages": [{"PackageIdentifier": "Git.Git"}, {"PackageIdentifier": "Microsoft.VisualStudioCode"}],
	     "SourceDetails": {"Name": "winget"}},
	    {"Packages": [{"PackageIdentifier": "9NBLGGH4NNS1"}],
	     "SourceDetails": {"Name": "msstore"}}
	  ]
	}`
	if err := os.WriteFile(export, []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := &run.Fake{Results: map[string]run.Result{
		"winget export --output " + export + " --accept-source-agreements --disable-interactivity": {
			Stdout: "Installed package is not available from any source: Some Downloaded App\r\n" +
				"Installed package is not available from any source: Old Tool\r\n",
		},
	}}
	w := &Winget{R: fake, ExportPath: export}
	apps, manual, err := w.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []manifest.App{
		{Source: "winget", ID: "Git.Git"},
		{Source: "winget", ID: "Microsoft.VisualStudioCode"},
		{Source: "winget", ID: "9NBLGGH4NNS1", From: "msstore"},
	}
	if !reflect.DeepEqual(apps, want) {
		t.Errorf("apps = %+v", apps)
	}
	if !reflect.DeepEqual(manual, []string{"Some Downloaded App", "Old Tool"}) {
		t.Errorf("manual = %q", manual)
	}
}

func TestWingetInstallUsesSource(t *testing.T) {
	fake := &run.Fake{Results: map[string]run.Result{
		"winget install --id 9NBLGGH4NNS1 --exact --silent --accept-package-agreements --accept-source-agreements --disable-interactivity --source msstore": {},
	}}
	w := &Winget{R: fake}
	if err := w.Install(manifest.App{Source: "winget", ID: "9NBLGGH4NNS1", From: "msstore"}); err != nil {
		t.Fatalf("Install: %v", err)
	}
}

func TestBrewList(t *testing.T) {
	fake := &run.Fake{
		Programs: map[string]bool{"brew": true},
		Results: map[string]run.Result{
			"brew leaves --installed-on-request": {Stdout: "git\nhashicorp/tap/terraform\n"},
			"brew list --cask --full-name":       {Stdout: "visual-studio-code\nfirefox\n"},
		},
	}
	apps, _, err := (&Brew{R: fake}).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []manifest.App{
		{Source: "brew", ID: "git"},
		{Source: "brew", ID: "hashicorp/tap/terraform"},
		{Source: "brew-cask", ID: "visual-studio-code"},
		{Source: "brew-cask", ID: "firefox"},
	}
	if !reflect.DeepEqual(apps, want) {
		t.Errorf("apps = %+v", apps)
	}
}

func TestBrewInstalledMatchesShortNames(t *testing.T) {
	fake := &run.Fake{
		Programs: map[string]bool{"brew": true},
		Results: map[string]run.Result{
			"brew list --formula --full-name": {Stdout: "hashicorp/tap/terraform\ngit\n"},
			"brew list --cask --full-name":    {Stdout: "firefox\n"},
		},
	}
	got, err := (&Brew{R: fake}).Installed()
	if err != nil {
		t.Fatal(err)
	}
	if !got["brew"]["terraform"] || !got["brew"]["hashicorp/tap/terraform"] || !got["brew-cask"]["firefox"] {
		t.Errorf("installed = %+v", got)
	}
}

func TestParseMASList(t *testing.T) {
	got := parseMASList("497799835  Xcode           (15.0)\n1333542190  1Password 7 - Password Manager  (7.9.11)\n")
	want := []manifest.App{
		{Source: "mas", ID: "497799835", Name: "Xcode"},
		{Source: "mas", ID: "1333542190", Name: "1Password 7 - Password Manager"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestAptListAndInstalled(t *testing.T) {
	fake := &run.Fake{Results: map[string]run.Result{
		"apt-mark showmanual":                             {Stdout: "git\ncurl\n"},
		"dpkg-query -W -f=${Package} ${db:Status-Status}": {Stdout: "git installed\nvim config-files\n"},
	}}
	a := &Apt{R: fake}
	apps, _, err := a.List()
	if err != nil || len(apps) != 2 || apps[1].ID != "curl" {
		t.Fatalf("List = %+v, %v", apps, err)
	}
	inst, err := a.Installed()
	if err != nil || !inst["apt"]["git"] || inst["apt"]["vim"] {
		t.Fatalf("Installed = %+v, %v", inst, err)
	}
}

func TestPacmanForeignBecomesManual(t *testing.T) {
	fake := &run.Fake{Results: map[string]run.Result{
		"pacman -Qqen": {Stdout: "git\nfirefox\n"},
		"pacman -Qqem": {Stdout: "yay\n"},
	}}
	apps, manual, err := (&Pacman{R: fake}).List()
	if err != nil || len(apps) != 2 || !reflect.DeepEqual(manual, []string{"yay"}) {
		t.Fatalf("apps=%+v manual=%q err=%v", apps, manual, err)
	}
}

func TestParseFlatpakList(t *testing.T) {
	got := parseFlatpakList("org.mozilla.firefox\tflathub\ncom.spotify.Client\tflathub\n")
	if len(got) != 2 || got[0].From != "flathub" || got[1].ID != "com.spotify.Client" {
		t.Errorf("got %+v", got)
	}
}

func TestForOSPicksLinuxInstaller(t *testing.T) {
	fake := &run.Fake{Programs: map[string]bool{"dnf": true, "rpm": true}}
	list := ForOS("linux", fake)
	if len(list) != 2 || list[0].Name() != "dnf" || list[1].Name() != "Flatpak" {
		names := []string{}
		for _, i := range list {
			names = append(names, i.Name())
		}
		t.Errorf("installers = %v", names)
	}
	if ForSource(list, "flatpak") == nil || ForSource(list, "winget") != nil {
		t.Error("ForSource picked the wrong installer")
	}
}
