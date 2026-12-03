package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestRetireLegacyPets(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS had a desktop companion")
	}
	root := filepath.Join(t.TempDir(), "pets")
	if err := retireLegacyPetsIn(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatal("a fresh install created a legacy cache")
	}
	const session = "12345"
	for _, name := range []string{session, "3", "01", "logs"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	elsewhere := t.TempDir()
	sentinel := filepath.Join(elsewhere, "keep")
	if err := os.WriteFile(sentinel, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sentinel, filepath.Join(root, "3", "quit")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, "4")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := retireLegacyPetsIn(root); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(filepath.Join(root, session, "quit")); err != nil || !info.Mode().IsRegular() {
		t.Fatal("legacy companion did not receive a quit marker")
	}
	for _, dir := range []string{filepath.Join(root, "01"), filepath.Join(root, "logs"), elsewhere} {
		if _, err := os.Lstat(filepath.Join(dir, "quit")); !os.IsNotExist(err) {
			t.Fatalf("unrelated directory touched: %s", dir)
		}
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "untouched" {
		t.Fatal("existing quit symlink was followed")
	}
}

func TestRestoreHUDSettings(t *testing.T) {
	const command = "'/home/me/.local/bin/agy-hud' status"
	tests := []struct {
		name, original, current, want string
	}{
		{"fresh install", "", `{"type":"command","enabled":true,"command":"'/home/me/.local/bin/agy-hud' status"}`, ""},
		{"existing boolean", "false", `{"type":"command","enabled":true,"command":"'/home/me/.local/bin/agy-hud' status"}`, "false"},
		{"earlier command and later layout", `{"command":"old","padding":1}`, `{"type":"command","enabled":true,"command":"'/home/me/.local/bin/agy-hud' status","padding":3}`, `{"command":"old","padding":3}`},
		{"user paused", `{"command":"old","enabled":true}`, `{"enabled":false,"command":"'/home/me/.local/bin/agy-hud' status"}`, `{"command":"old","enabled":false}`},
		{"user replaced command", `{"command":"old"}`, `{"command":"new","enabled":true}`, `{"command":"new","enabled":true}`},
		{"stack enabled by installer", "", `{"command":"'/home/me/.local/bin/agy-hud' status","stack_with_default":true}`, ""},
		{"restore original layout", `{"command":"old","stack_with_default":false}`, `{"command":"'/home/me/.local/bin/agy-hud' status","stack_with_default":true}`, `{"command":"old","stack_with_default":false}`},
		{"user changed stacking after install", "", `{"command":"'/home/me/.local/bin/agy-hud' status","stack_with_default":false}`, `{"stack_with_default":false}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var before json.RawMessage
			if tc.original != "" {
				before = json.RawMessage(tc.original)
			}
			obj := settingsObject{"statusLine": json.RawMessage(tc.current)}
			layout := &nativeLayout{Original: hudFields(before)["stack_with_default"]}
			restoreHUDSetting(obj, "statusLine", command, before, layout)
			var got, want interface{}
			if raw, exists := obj["statusLine"]; exists {
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
			}
			if tc.want != "" {
				if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestNativeRowUpgradeOnlyChangesOwnedCommand(t *testing.T) {
	current := settingsObject{"statusLine": json.RawMessage(`{"command":"hud status","enabled":false,"padding":1}`)}
	if !stackWithNativeRow(current, "hud status") || stackWithNativeRow(current, "hud status") {
		t.Fatal("native stacking should be enabled once")
	}
	fields := hudFields(current["statusLine"])
	if string(fields["stack_with_default"]) != "true" || string(fields["enabled"]) != "false" || string(fields["padding"]) != "1" {
		t.Fatal("migration lost a display preference")
	}
	current["statusLine"] = json.RawMessage(`{"command":"user status"}`)
	if stackWithNativeRow(current, "hud status") || hudFields(current["statusLine"])["stack_with_default"] != nil {
		t.Fatal("migration modified another status command")
	}
}

func TestNativeRowRestoresLayoutChosenBetweenReleases(t *testing.T) {
	current := settingsObject{"statusLine": json.RawMessage(`{"command":"hud status","stack_with_default":true}`)}
	if !restoreHUDSetting(current, "statusLine", "hud status", nil, &nativeLayout{Original: json.RawMessage("false")}) {
		t.Fatal("expected to restore the managed status line")
	}
	if string(current["statusLine"]) != `{"stack_with_default":false}` {
		t.Fatalf("lost the user's pre-upgrade stacking setting: %s", current["statusLine"])
	}
}

func TestUninstallDuringBinaryUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agy-hud")
	if err := os.WriteFile(path, []byte("previous release"), 0755); err != nil {
		t.Fatal(err)
	}
	previous, err := hudBinaryDigest(path)
	if err != nil {
		t.Fatal(err)
	}
	receipt := installReceipt{BinaryDigest: "new release digest", PreviousDigest: previous}
	if err := removeHUDBinary(path, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("old binary still present after uninstall: %v", err)
	}
	if err := os.WriteFile(path, []byte("user replacement"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := removeHUDBinary(path, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("user binary was removed: %v", err)
	}
}
