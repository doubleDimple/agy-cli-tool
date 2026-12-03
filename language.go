package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Use an explicit HUD preference: even on a Chinese system the default is English.
func languageCode(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	base := strings.FieldsFunc(value, func(r rune) bool { return r == '-' || r == '_' })
	if len(base) > 0 && (base[0] == "en" || base[0] == "zh") {
		return base[0]
	}
	return ""
}

func languagePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agy-orbit-hud", "language"), nil
}

func readLanguage(path, override string) string {
	if lang := languageCode(override); lang != "" {
		return lang
	}
	if data, err := os.ReadFile(path); err == nil {
		if lang := languageCode(string(data)); lang != "" {
			return lang
		}
	}
	return "en"
}

func effectiveLanguage() string {
	path, _ := languagePath()
	return readLanguage(path, os.Getenv("AGY_HUD_LANG"))
}

func saveLanguage(path, value string) (string, error) {
	lang := languageCode(value)
	if lang == "" {
		return "", fmt.Errorf("unknown language %q (en, zh)", value)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	return lang, writeAtomic(path, []byte(lang+"\n"), 0600)
}

func hudText(lang, english, chinese string) string {
	if lang == "zh" {
		return chinese
	}
	return english
}
