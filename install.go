package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type settingsObject map[string]json.RawMessage

// Back up only the two settings we manage. Other settings may contain secrets.
type installReceipt struct {
	Original        settingsObject `json:"original"`
	SettingsExisted bool           `json:"settings_existed"`
	BinaryDigest    string         `json:"binary_sha256"`
	PreviousDigest  string         `json:"previous_sha256,omitempty"`
	Configured      bool           `json:"configured"`
	NativeRow       *nativeLayout  `json:"native_row,omitempty"`
}

type nativeLayout struct {
	Original   json.RawMessage `json:"original,omitempty"`
	Configured bool            `json:"configured"`
}

func manageInstallation(action string) error {
	lang := effectiveLanguage()
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return fmt.Errorf(hudText(lang, "could not determine the home directory", "无法确定用户主目录的绝对路径"))
	}
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if action == "uninstall" {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			fmt.Println(hudText(lang, "AGY HUD is already uninstalled.", "AGY HUD 已卸载。"))
			return nil
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	handle, err := lockHUDDirectory(dir, 2*time.Second, 20*time.Millisecond)
	if err != nil {
		if lockContended(err) {
			return fmt.Errorf(hudText(lang, "another AGY HUD install or uninstall is running; try again shortly", "另一个 AGY HUD 安装或卸载正在进行，请稍后重试"))
		}
		return err
	}
	defer handle.Close()
	settings := filepath.Join(dir, "settings.json")
	if info, err := os.Lstat(settings); err == nil && info.Mode()&os.ModeSymlink != 0 {
		settings, err = filepath.EvalSymlinks(settings)
		if err != nil {
			return err
		}
	}
	current, exists, err := readSettingsObject(settings)
	if err != nil {
		return err
	}
	receiptPath := filepath.Join(dir, "agy-hud-installation.json")
	backup, err := os.ReadFile(receiptPath)
	hasReceipt := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var receipt installReceipt
	if hasReceipt {
		if err := json.Unmarshal(backup, &receipt); err != nil || receipt.Original == nil || len(receipt.BinaryDigest) != sha256.Size*2 {
			return fmt.Errorf(hudText(lang, "invalid installation backup at %s", "安装备份格式有误，请检查 %s"), receiptPath)
		}
	}
	bin := filepath.Join(home, ".local", "bin", hudExecutableName)
	commands := map[string]string{
		"statusLine": installedCommand(bin, "status"),
		"title":      installedCommand(bin, "title"),
	}
	if action == "uninstall" {
		if !hasReceipt {
			fmt.Println(hudText(lang, "No AGY HUD installation record found.", "未找到 AGY HUD 安装记录。"))
			return nil
		}
		if runtime.GOOS == "windows" {
			// Windows keeps a running .exe mapped. Check before editing the
			// settings so a retry from the source checkout has a clean start.
			self, err := os.Executable()
			if err != nil {
				return err
			}
			selfInfo, err := os.Stat(self)
			if err != nil {
				return err
			}
			if target, err := os.Stat(bin); err == nil && os.SameFile(selfInfo, target) {
				return fmt.Errorf(hudText(lang, "run go run . uninstall in the source checkout to remove the installed .exe", "请在源码目录运行 go run . uninstall，以卸载已安装的 .exe"))
			}
		}
		changed := false
		for key, command := range commands {
			if restoreHUDSetting(current, key, command, receipt.Original[key], receipt.NativeRow) {
				changed = true
			}
		}
		if changed {
			if !receipt.SettingsExisted && len(current) == 0 {
				err = os.Remove(settings)
			} else {
				err = saveSettingsObject(settings, current)
			}
			if err != nil {
				return err
			}
		}
		if err := removeHUDBinary(bin, receipt); err != nil {
			return err
		}
		if err := retireLegacyDesktopPets(); err != nil {
			return err
		}
		if err := os.Remove(receiptPath); err != nil {
			return err
		}
		fmt.Println(hudText(lang, "AGY HUD uninstalled. Your later configuration edits were preserved.", "AGY HUD 已卸载，安装后手动修改的配置已保留。"))
		return nil
	}
	if action != "setup" {
		return fmt.Errorf(hudText(lang, "unknown installation command %q", "未知安装命令 %q"), action)
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	image, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(image))
	installed, err := hudBinaryDigest(bin)
	if err != nil {
		return err
	}
	if installed != "" && installed != digest && installed != receipt.BinaryDigest && installed != receipt.PreviousDigest {
		return fmt.Errorf(hudText(lang, "an unmanaged executable already exists at %s", "目标位置已有其他可执行文件，请先检查 %s"), bin)
	}
	if !hasReceipt {
		receipt.Original = settingsObject{}
		receipt.SettingsExisted = exists
		for key := range commands {
			if original, ok := current[key]; ok {
				receipt.Original[key] = original
			}
		}
	}
	// Journal both executable digests before replacement so either setup or
	// uninstall can recover even if the process stops between atomic writes.
	saveReceipt := receipt.BinaryDigest != digest || receipt.NativeRow == nil
	if receipt.BinaryDigest != digest {
		receipt.PreviousDigest = installed
		receipt.BinaryDigest = digest
	}
	if receipt.NativeRow == nil {
		// A user may have changed just the native layout since installing
		// 0.1, when the HUD did not own that property. Journal it before
		// the first migration, including across an interrupted upgrade.
		receipt.NativeRow = &nativeLayout{Original: hudFields(current["statusLine"])["stack_with_default"]}
	}
	if saveReceipt {
		if err := saveInstallJSON(receiptPath, receipt, 0600); err != nil {
			return err
		}
	}
	if installed != digest {
		if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
			return err
		}
		if err := writeAtomic(bin, image, 0755); err != nil {
			return err
		}
	}
	// Also run when retrying an upgrade interrupted just after binary replacement.
	if err := retireLegacyDesktopPets(); err != nil {
		return err
	}
	finishReceipt := !receipt.Configured || !receipt.NativeRow.Configured || receipt.PreviousDigest != ""
	changed := !receipt.Configured
	if !receipt.Configured {
		for key, command := range commands {
			fields := hudFields(current[key])
			fields["type"] = json.RawMessage(`"command"`)
			fields["enabled"] = json.RawMessage("true")
			fields["command"], _ = json.Marshal(command)
			current[key], _ = json.Marshal(fields)
		}
	}
	// 0.1 receipts already say "configured". Migrate their managed status
	// command once so agy keeps drawing the original mode/model/effort row.
	if !receipt.NativeRow.Configured && stackWithNativeRow(current, commands["statusLine"]) {
		changed = true
	}
	if changed {
		if err := saveSettingsObject(settings, current); err != nil {
			return err
		}
	}
	if finishReceipt {
		receipt.Configured, receipt.NativeRow.Configured = true, true
		receipt.PreviousDigest = ""
		if err := saveInstallJSON(receiptPath, receipt, 0600); err != nil {
			return err
		}
	}
	fmt.Printf(hudText(lang, "AGY HUD installed at %s. Open a new agy session.\nOriginal status and title settings are backed up at %s\n", "AGY HUD 已安装到 %s。请打开新的 agy 会话。\n状态栏和标题的原配置备份在 %s\n"), bin, receiptPath)
	return nil
}

func lockHUDDirectory(dir string, timeout, interval time.Duration) (*os.File, error) {
	deadline := time.Now().Add(timeout)
	for {
		file, err := tryHUDDirectoryLock(dir)
		if err == nil || !lockContended(err) || !time.Now().Before(deadline) {
			return file, err
		}
		time.Sleep(interval)
	}
}

func shellPath(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func readSettingsObject(path string) (settingsObject, bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return settingsObject{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var obj settingsObject
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return nil, false, fmt.Errorf(hudText(effectiveLanguage(), "expected a valid JSON object in %s", "%s 的内容必须是有效的 JSON 对象"), path)
	}
	return obj, true, nil
}

func hudFields(value json.RawMessage) settingsObject {
	var fields settingsObject
	if json.Unmarshal(value, &fields) != nil || fields == nil {
		return settingsObject{}
	}
	return fields
}

func hudHasCommand(fields settingsObject, command string) bool {
	var active string
	return json.Unmarshal(fields["command"], &active) == nil && active == command
}

func stackWithNativeRow(obj settingsObject, command string) bool {
	fields := hudFields(obj["statusLine"])
	if !hudHasCommand(fields, command) || bytes.Equal(fields["stack_with_default"], []byte("true")) {
		return false
	}
	fields["stack_with_default"] = json.RawMessage("true")
	obj["statusLine"], _ = json.Marshal(fields)
	return true
}

func restoreHUDSetting(obj settingsObject, key, command string, original json.RawMessage, nativeRow *nativeLayout) bool {
	fields := hudFields(obj[key])
	if !hudHasCommand(fields, command) {
		return false
	}
	before := hudFields(original)
	owned := []string{"command", "type", "enabled"}
	if key == "statusLine" && nativeRow != nil {
		owned = append(owned, "stack_with_default")
		if nativeRow.Original != nil {
			before["stack_with_default"] = nativeRow.Original
		} else {
			delete(before, "stack_with_default")
		}
	}
	for _, field := range owned {
		// Preserve changes such as disabling the display after installation.
		if (field == "enabled" || field == "stack_with_default") && !bytes.Equal(fields[field], []byte("true")) {
			continue
		}
		if field == "type" && !bytes.Equal(fields[field], []byte(`"command"`)) {
			continue
		}
		if v, ok := before[field]; ok {
			fields[field] = v
		} else {
			delete(fields, field)
		}
	}
	if len(fields) == 0 {
		if original == nil {
			delete(obj, key)
			return true
		}
		// Older settings files can contain a boolean in place of an object.
		if len(before) == 0 {
			obj[key] = original
			return true
		}
	}
	obj[key], _ = json.Marshal(fields)
	return true
}

func hudBinaryDigest(path string) (string, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf(hudText(effectiveLanguage(), "expected a regular executable at %s", "目标不是普通可执行文件，请检查 %s"), path)
	}
	image, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(image)), nil
}

func removeHUDBinary(path string, receipt installReceipt) error {
	actual, err := hudBinaryDigest(path)
	if err != nil {
		return err
	}
	if actual == "" {
		return nil
	}
	if actual != receipt.BinaryDigest && actual != receipt.PreviousDigest {
		fmt.Printf(hudText(effectiveLanguage(), "Preserved the modified executable at %s.\n", "可执行文件已被其他程序修改，保留 %s。\n"), path)
		return nil
	}
	return os.Remove(path)
}

func saveSettingsObject(path string, obj settingsObject) error {
	mode := fs.FileMode(0600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return err
	}
	return saveInstallJSON(path, obj, mode)
}

func saveInstallJSON(path string, value interface{}, mode fs.FileMode) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'), mode)
}

func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".agy-hud-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Chmod(mode)
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
