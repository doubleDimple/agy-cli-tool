package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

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
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var before json.RawMessage
			if tc.original != "" {
				before = json.RawMessage(tc.original)
			}
			obj := settingsObject{"statusLine": json.RawMessage(tc.current)}
			restoreHUDSetting(obj, "statusLine", command, before)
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
