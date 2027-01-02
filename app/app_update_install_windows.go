//go:build windows

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	portableUpdaterName   = "SniShaperUpdater.exe"
	portableUpdaterConfig = "updater.json"
	swShowNormal          = 1
)

var (
	modShell32        = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = modShell32.NewProc("ShellExecuteW")
)

// installUpdateAsset hands the already-downloaded, hash-verified update
// package to the portable updater via -package/-sha256. The updater does no
// downloading itself.
func (a *App) installUpdateAsset(localPath, expectedSHA string) error {
	updaterExe, err := portableUpdaterPath()
	if err != nil {
		return err
	}
	if updaterExe != "" {
		return a.launchPortableUpdater(updaterExe, localPath, expectedSHA)
	}
	if message := archiveInstallError(localPath); message != "" {
		return fmt.Errorf("%s", message)
	}
	return a.launchInstaller(localPath, expectedSHA)
}

func archiveInstallError(localPath string) string {
	if strings.HasSuffix(strings.ToLower(localPath), ".exe") {
		return ""
	}
	return "portable updater not found: download the installer from the release page and run it manually"
}

func portableUpdaterPath() (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot locate application directory: %v", err)
	}
	return portableUpdaterInDir(filepath.Dir(execPath)), nil
}

func portableUpdaterInDir(dir string) string {
	candidate := filepath.Join(dir, portableUpdaterName)
	if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
		return candidate
	}
	return ""
}

func updaterArgs(configPath, packagePath, sha256 string) string {
	args := []string{}
	if configPath != "" {
		args = append(args, "-config", windows.EscapeArg(configPath))
	}
	args = append(args, "-package", windows.EscapeArg(packagePath), "-sha256", windows.EscapeArg(sha256))
	return strings.Join(args, " ")
}

func (a *App) launchPortableUpdater(exe, packagePath, sha256 string) error {
	dir := filepath.Dir(exe)
	config := filepath.Join(dir, portableUpdaterConfig)
	params := updaterArgs("", packagePath, sha256)
	if _, err := os.Stat(config); err == nil {
		params = updaterArgs(config, packagePath, sha256)
	}
	a.appendLog("[update] Launching portable updater: " + exe)
	return shellExecute("open", exe, params, dir)
}

// copyFileAndHash copies src to dst while hashing the copied bytes, so the
// caller can execute the private copy without reopening the source path.
func copyFileAndHash(src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, h), in)
	closeErr := out.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (a *App) launchInstaller(localPath, expectedSHA string) error {
	// TOCTOU guard: copy the installer into a private directory while hashing
	// the copied bytes, then launch only that private copy.
	expected := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(expectedSHA), "sha256:"))
	if expected == "" {
		return fmt.Errorf("refusing to launch installer without an expected SHA-256")
	}
	dir, err := os.MkdirTemp("", "snishaper-installer-")
	if err != nil {
		return err
	}
	privatePath := filepath.Join(dir, filepath.Base(localPath))
	sum, err := copyFileAndHash(localPath, privatePath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("installer integrity copy failed: %w", err)
	}
	if !strings.EqualFold(sum, expected) {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("installer changed before launch (sha256 mismatch), refusing to run")
	}
	a.appendLog("[update] Launching installer in normal UI mode: " + privatePath)
	if err := shellExecute("runas", privatePath, "", dir); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	return nil
}

func shellExecute(verb, file, params, dir string) error {
	v, err := syscall.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	f, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	p, err := syscall.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	d, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	r, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(v)),
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(d)),
		uintptr(swShowNormal),
	)
	runtime.KeepAlive(v)
	runtime.KeepAlive(f)
	runtime.KeepAlive(p)
	runtime.KeepAlive(d)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW(%s) failed: %v", verb, callErr)
	}
	return nil
}
