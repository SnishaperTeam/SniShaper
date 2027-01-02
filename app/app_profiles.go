package app

// Multiple configuration profiles.
//
// A profile is a named snapshot of the live configuration (settings.json +
// rules/config.json) stored under <UserConfigDir>/profiles/<name>/. The live
// files are the single runtime source of truth and are never moved — profiles
// only copy into and out of them, so installations that never touch profiles
// behave exactly as before.
//
// Active-profile marker: profiles/_active.json records which profile the live
// files currently mirror. Switching away from an active profile snapshots the
// live files back into it first, so in-profile edits survive a switch cycle.
//
// Switch semantics (documented in the UI): the proxy is stopped first —
// active connections are dropped — then the target profile's files replace
// the live ones and both the in-app rule manager and the core subprocess
// reload. The frontend reloads after a successful switch.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	corelog "github.com/SnishaperTeam/snishaper-core/log"
	"github.com/SnishaperTeam/snishaper-core/proxy"
	"snishaper/common"
)

// ProfileInfo describes one stored profile.
type ProfileInfo struct {
	Name      string `json:"name"`
	UpdatedAt string `json:"updated_at,omitempty"`
	Active    bool   `json:"active"`
}

// ProfileImportResult reports validation of an imported profile bundle.
type ProfileImportResult struct {
	Name     string   `json:"name"`
	Valid    bool     `json:"valid"`
	Warnings []string `json:"warnings"`
	Errors   []string `json:"errors"`
}

// profileBundle is the export/import interchange format (one JSON file).
type profileBundle struct {
	Format     string          `json:"format"` // "snishaper-profile"
	Version    int             `json:"version"`
	Name       string          `json:"name"`
	ExportedAt string          `json:"exported_at"`
	Settings   json.RawMessage `json:"settings"`
	Rules      json.RawMessage `json:"rules"`
}

const profileBundleFormat = "snishaper-profile"
const profileBundleVersion = 1

var profileNameRe = regexp.MustCompile(`^[\p{Han}\p{Latin}0-9_\-][\p{Han}\p{Latin}0-9_\- ]{0,63}$`)

func profilesDir() string {
	return common.UserConfigPath("profiles")
}

func profileDir(name string) string {
	return filepath.Join(profilesDir(), name)
}

func activeProfileMarkerPath() string {
	return filepath.Join(profilesDir(), "_active.json")
}

// validateProfileName rejects reserved, empty, overlong or path-hostile names.
func validateProfileName(name string) error {
	if !profileNameRe.MatchString(name) {
		return fmt.Errorf("invalid profile name (allowed: letters, digits, CJK, space, _ and -, max 64 chars)")
	}
	if strings.HasPrefix(name, "_") {
		return fmt.Errorf("profile names starting with '_' are reserved")
	}
	return nil
}

// GetActiveProfile returns the profile the live config currently mirrors
// ("" when none — e.g. the user never used profiles).
func (a *App) GetActiveProfile() string {
	data, err := os.ReadFile(activeProfileMarkerPath())
	if err != nil {
		return ""
	}
	var marker struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &marker) != nil {
		return ""
	}
	if marker.Name == "" {
		return ""
	}
	if _, err := os.Stat(profileDir(marker.Name)); err != nil {
		return "" // profile was removed; the marker is stale
	}
	return marker.Name
}

func writeActiveProfile(name string) {
	_ = os.MkdirAll(profilesDir(), 0755)
	data, _ := json.Marshal(map[string]string{
		"name":        name,
		"switched_at": time.Now().Format(time.RFC3339),
	})
	_ = os.WriteFile(activeProfileMarkerPath(), data, 0644)
}

// copyFile copies src to dst atomically enough for config files (temp file +
// rename in the destination directory).
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func writeTempFile(dst string, data []byte) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*.tmp")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Chmod(0644); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

type savedProfileFile struct {
	path    string
	data    []byte
	existed bool
}

func restoreProfileFiles(files []savedProfileFile) error {
	var errs []string
	for _, f := range files {
		if !f.existed {
			if err := os.Remove(f.path); err != nil && !os.IsNotExist(err) {
				errs = append(errs, err.Error())
			}
			continue
		}
		tmp, err := writeTempFile(f.path, f.data)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if err := os.Rename(tmp, f.path); err != nil {
			_ = os.Remove(tmp)
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// snapshotLiveInto copies the current live settings and rules into dir.
func (a *App) snapshotLiveInto(dir string) error {
	if err := copyFile(a.settingsPath, filepath.Join(dir, "settings.json")); err != nil {
		return err
	}
	return copyFile(a.rulesPath, filepath.Join(dir, "rules.json"))
}

// ListProfiles returns all stored profiles, newest update first.
func (a *App) ListProfiles() []ProfileInfo {
	active := a.GetActiveProfile()
	entries, err := os.ReadDir(profilesDir())
	if err != nil {
		return []ProfileInfo{}
	}
	var out []ProfileInfo
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		info, err := e.Info()
		updated := ""
		if err == nil {
			updated = info.ModTime().Format(time.RFC3339)
		}
		out = append(out, ProfileInfo{
			Name:      e.Name(),
			UpdatedAt: updated,
			Active:    e.Name() == active,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// CreateProfile snapshots the current live configuration as a new profile.
func (a *App) CreateProfile(name string) (ProfileInfo, error) {
	if err := validateProfileName(name); err != nil {
		return ProfileInfo{}, err
	}
	dir := profileDir(name)
	if _, err := os.Stat(dir); err == nil {
		return ProfileInfo{}, fmt.Errorf("profile %q already exists", name)
	}
	if err := a.snapshotLiveInto(dir); err != nil {
		return ProfileInfo{}, fmt.Errorf("snapshot live config: %w", err)
	}
	a.appendLog(fmt.Sprintf("[profiles] created profile %q from current configuration", name))
	return ProfileInfo{Name: name, Active: a.GetActiveProfile() == name}, nil
}

// ImportRulesAsProfile imports a shared/exported rules configuration into a
// NEW profile instead of the live config: the live configuration is copied to
// a temp dir, the content is merged into that copy through the real import
// pipeline, and the result is stored as a new profile the user can switch to
// from the subscriptions page. The live config is never modified.
func (a *App) ImportRulesAsProfile(name string, content string) (ProfileInfo, error) {
	result := ProfileInfo{}
	name = strings.TrimSpace(name)
	if err := validateProfileName(name); err != nil {
		return result, err
	}
	if _, err := os.Stat(profileDir(name)); err == nil {
		return result, fmt.Errorf("profile %q already exists — rename it first", name)
	}

	tmp, err := os.MkdirTemp("", "snishaper-rules-import-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(tmp)
	if err := a.snapshotLiveInto(tmp); err != nil {
		return result, fmt.Errorf("snapshot live config: %w", err)
	}

	rm := proxy.NewRuleManager(filepath.Join(tmp, "settings.json"), filepath.Join(tmp, "rules.json"), proxy.WithLogger(corelog.Std))
	if _, err := rm.LoadConfigWithMigration(); err != nil {
		return result, fmt.Errorf("load config: %w", err)
	}
	if _, err := rm.ImportConfigWithSummary(content); err != nil {
		return result, fmt.Errorf("import rules: %w", err)
	}

	if err := snapshotDirInto(tmp, profileDir(name)); err != nil {
		return result, err
	}
	a.appendLog(fmt.Sprintf("[profiles] imported rules into new profile %q", name))
	return ProfileInfo{Name: name, Active: false}, nil
}

// RenameProfile renames a stored profile, keeping the active marker in sync.
func (a *App) RenameProfile(oldName, newName string) error {
	if err := validateProfileName(oldName); err != nil {
		return err
	}
	if err := validateProfileName(newName); err != nil {
		return err
	}
	oldDir := profileDir(oldName)
	if _, err := os.Stat(oldDir); err != nil {
		return fmt.Errorf("profile %q does not exist", oldName)
	}
	if _, err := os.Stat(profileDir(newName)); err == nil {
		return fmt.Errorf("profile %q already exists", newName)
	}
	if err := os.Rename(oldDir, profileDir(newName)); err != nil {
		return err
	}
	if a.GetActiveProfile() == oldName {
		writeActiveProfile(newName)
	}
	a.appendLog(fmt.Sprintf("[profiles] renamed profile %q to %q", oldName, newName))
	return nil
}

// DuplicateProfile copies an existing profile under a new name.
func (a *App) DuplicateProfile(srcName, dstName string) error {
	if err := validateProfileName(srcName); err != nil {
		return err
	}
	if err := validateProfileName(dstName); err != nil {
		return err
	}
	srcDir := profileDir(srcName)
	if _, err := os.Stat(srcDir); err != nil {
		return fmt.Errorf("profile %q does not exist", srcName)
	}
	if _, err := os.Stat(profileDir(dstName)); err == nil {
		return fmt.Errorf("profile %q already exists", dstName)
	}
	if err := snapshotDirInto(srcDir, profileDir(dstName)); err != nil {
		return err
	}
	a.appendLog(fmt.Sprintf("[profiles] duplicated profile %q as %q", srcName, dstName))
	return nil
}

func snapshotDirInto(srcDir, dstDir string) error {
	for _, f := range []string{"settings.json", "rules.json"} {
		if err := copyFile(filepath.Join(srcDir, f), filepath.Join(dstDir, f)); err != nil {
			return err
		}
	}
	return nil
}

// DeleteProfile removes a stored profile. The active profile is refused: its
// files mirror the live configuration, so it must be switched away from (or
// renamed) before deletion.
func (a *App) DeleteProfile(name string) error {
	if err := validateProfileName(name); err != nil {
		return err
	}
	if a.GetActiveProfile() == name {
		return fmt.Errorf("cannot delete the active profile %q — switch to another profile first", name)
	}
	dir := profileDir(name)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("profile %q does not exist", name)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	a.appendLog(fmt.Sprintf("[profiles] deleted profile %q", name))
	return nil
}

// SwitchProfile activates a stored profile. Safe behavior while connections
// are active: the proxy (and with it TUN/system proxy and every live
// connection) is stopped first; the outgoing profile's edits are snapshotted
// back so nothing is lost; the live files are replaced from the target
// profile and both rule managers (app + core subprocess) reload.
func (a *App) SwitchProfile(name string) error {
	if err := validateProfileName(name); err != nil {
		return err
	}
	dir := profileDir(name)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("profile %q does not exist", name)
	}
	active := a.GetActiveProfile()
	if active == name {
		return fmt.Errorf("profile %q is already active", name)
	}

	a.appendLog(fmt.Sprintf("[profiles] switching to profile %q", name))

	// Stop the proxy first: profile files are the runtime source of truth
	// and must never change under a running engine.
	if a.IsProxyRunning() {
		if err := a.StopProxy(); err != nil {
			return fmt.Errorf("cannot switch profiles: stopping the proxy failed: %w", err)
		}
	}

	// Preserve edits made while the outgoing profile was active.
	if active != "" {
		if err := a.snapshotLiveInto(profileDir(active)); err != nil {
			return fmt.Errorf("snapshot outgoing profile: %w", err)
		}
	}

	files := []struct{ src, dst string }{
		{filepath.Join(dir, "settings.json"), a.settingsPath},
		{filepath.Join(dir, "rules.json"), a.rulesPath},
	}
	targets := make([][]byte, len(files))
	for i, f := range files {
		data, err := os.ReadFile(f.src)
		if err != nil {
			return fmt.Errorf("apply profile file %s: %w", f.src, err)
		}
		if !json.Valid(data) {
			return fmt.Errorf("apply profile file %s: invalid JSON", f.src)
		}
		targets[i] = data
	}

	saved := make([]savedProfileFile, len(files))
	for i, f := range files {
		data, err := os.ReadFile(f.dst)
		if err == nil {
			saved[i] = savedProfileFile{path: f.dst, data: data, existed: true}
		} else if os.IsNotExist(err) {
			saved[i] = savedProfileFile{path: f.dst}
		} else {
			return fmt.Errorf("read live profile file %s: %w", f.dst, err)
		}
	}

	tmps := make([]string, len(files))
	cleanupTmps := func() {
		for _, tmp := range tmps {
			if tmp != "" {
				_ = os.Remove(tmp)
			}
		}
	}
	for i, f := range files {
		tmp, err := writeTempFile(f.dst, targets[i])
		if err != nil {
			cleanupTmps()
			return fmt.Errorf("apply profile file %s: %w", f.src, err)
		}
		tmps[i] = tmp
	}

	rollback := func(cause error) error {
		cleanupTmps()
		if restoreErr := restoreProfileFiles(saved); restoreErr != nil {
			a.appendLog("[profiles] failed to restore previous live files: " + restoreErr.Error())
			return fmt.Errorf("%w; restore previous files: %v", cause, restoreErr)
		}
		if reloadErr := a.ruleManager.LoadConfig(); reloadErr != nil {
			a.appendLog("[profiles] failed to reload previous configuration: " + reloadErr.Error())
			return fmt.Errorf("%w; reload previous configuration: %v", cause, reloadErr)
		}
		a.appendLog(fmt.Sprintf("[profiles] switch to profile %q rolled back", name))
		return cause
	}

	for i, f := range files {
		if err := os.Rename(tmps[i], f.dst); err != nil {
			return rollback(fmt.Errorf("apply profile file %s: %w", f.src, err))
		}
		tmps[i] = ""
	}

	if err := a.ruleManager.LoadConfig(); err != nil {
		return rollback(fmt.Errorf("reload configuration: %w", err))
	}
	if port := a.ruleManager.GetListenPort(); port != "" {
		_ = a.proxyServer.SetListenAddr(net.JoinHostPort(a.GetListenAddress(), port))
	}

	port := a.GetListenPort()
	if configured := a.ruleManager.GetListenPort(); configured != "" {
		if parsed, err := strconv.Atoi(configured); err == nil {
			port = parsed
		}
	}
	if a.IsManagedSystemProxy() {
		_ = a.applySystemProxy(true, port)
	}

	writeActiveProfile(name)
	if a.core != nil {
		a.core.ReloadIfRunning()
	}
	a.UpdateTrayMenu()
	a.emitFrontendState()
	a.appendLog(fmt.Sprintf("[profiles] switched to profile %q (proxy stopped, start it when ready)", name))
	return nil
}

// ExportProfile writes a profile as a single portable JSON bundle. A native
// save dialog picks the destination; the written path is returned (empty
// when the user cancels).
func (a *App) ExportProfile(name string) (string, error) {
	data, err := a.buildProfileBundle(name)
	if err != nil {
		return "", err
	}
	path, err := a.saveFileDialog(fmt.Sprintf("%s.json", name), data)
	if err != nil {
		return "", err
	}
	if path != "" {
		a.appendLog(fmt.Sprintf("[profiles] exported profile %q to %s", name, path))
	}
	return path, nil
}

// buildProfileBundle renders a stored profile as the portable bundle JSON
// (shared by the GUI save-dialog export and tests).
func (a *App) buildProfileBundle(name string) ([]byte, error) {
	dir := profileDir(name)
	if _, err := os.Stat(dir); err != nil {
		return nil, fmt.Errorf("profile %q does not exist", name)
	}
	settings, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return nil, err
	}
	rules, err := os.ReadFile(filepath.Join(dir, "rules.json"))
	if err != nil {
		return nil, err
	}
	bundle := profileBundle{
		Format:     profileBundleFormat,
		Version:    profileBundleVersion,
		Name:       name,
		ExportedAt: time.Now().Format(time.RFC3339),
		Settings:   json.RawMessage(settings),
		Rules:      json.RawMessage(rules),
	}
	return json.MarshalIndent(bundle, "", "  ")
}

// ImportProfile validates a profile bundle and, when valid, stores it as a
// new profile. Validation runs the bundle through a real RuleManager load in
// a temp directory — the same pipeline as live matching — so invalid or
// conflicting settings are rejected with the engine's own explanation
// instead of a hand-rolled subset of checks.
func (a *App) ImportProfile(bundleJSON string) (ProfileImportResult, error) {
	result := ProfileImportResult{Warnings: []string{}, Errors: []string{}}
	var bundle profileBundle
	if err := json.Unmarshal([]byte(bundleJSON), &bundle); err != nil {
		return result, fmt.Errorf("not a valid profile bundle: %w", err)
	}
	if bundle.Format != profileBundleFormat {
		return result, fmt.Errorf("not a SniShaper profile bundle (format %q)", bundle.Format)
	}
	if err := validateProfileName(bundle.Name); err != nil {
		return result, err
	}
	if len(bundle.Settings) == 0 || len(bundle.Rules) == 0 {
		return result, fmt.Errorf("bundle is missing settings or rules")
	}
	if _, err := os.Stat(profileDir(bundle.Name)); err == nil {
		return result, fmt.Errorf("profile %q already exists — rename it first", bundle.Name)
	}
	result.Name = bundle.Name

	// Validate through the real load pipeline in a temp dir.
	tmp, err := os.MkdirTemp("", "snishaper-profile-import-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(tmp)
	tmpSettings := filepath.Join(tmp, "settings.json")
	tmpRules := filepath.Join(tmp, "rules.json")
	if err := os.WriteFile(tmpSettings, bundle.Settings, 0644); err != nil {
		return result, err
	}
	if err := os.WriteFile(tmpRules, bundle.Rules, 0644); err != nil {
		return result, err
	}
	rm := proxy.NewRuleManager(tmpSettings, tmpRules, proxy.WithLogger(corelog.Std))
	report, err := rm.LoadConfigWithMigration()
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return result, fmt.Errorf("invalid profile: %s", strings.Join(result.Errors, "; "))
	}
	result.Warnings = report.Warnings
	result.Errors = report.Errors
	if len(report.Errors) > 0 {
		return result, fmt.Errorf("invalid profile: %s", strings.Join(report.Errors, "; "))
	}

	if err := snapshotDirInto(tmp, profileDir(bundle.Name)); err != nil {
		return result, err
	}
	result.Valid = true
	a.appendLog(fmt.Sprintf("[profiles] imported profile %q (%d warning(s))", bundle.Name, len(report.Warnings)))
	return result, nil
}
