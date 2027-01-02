//go:build linux || darwin

package common

import (
	"fmt"
	"os"
	"path/filepath"
)

// Linux/macOS 与 Windows 一致采用便携式布局：settings/rules/proxy marker
// 都在二进制旁目录（execDir），编辑即生效。旧版的 XDG 数据
// （~/.config/snishaper 下的 config/ 与 rules/）在首次解析路径时一次性
// 迁移到 execDir（XDG 为权威源，覆盖发行包种子文件）；证书目录不迁移。
// execDir 不可写时跳过迁移并回退 XDG 路径（旧行为，优雅降级）。
// 迁移以 XDG 目录是否存在为触发条件，迁移成功后仅删除本次实际迁移的条目，
// 保留 XDG 目录本身及其中未迁移的用户文件（共享安装下可能是其他用户的配置）。

// ConfigSettingsPath resolves the settings file path for the current platform.
func ConfigSettingsPath(execDir string) string {
	if dir, ok := portableConfigDir(execDir, "config"); ok {
		return filepath.Join(dir, "settings.json")
	}
	p, _ := EnsureUserConfig(execDir, filepath.Join("config", "settings.json"))
	return p
}

// ConfigRulesPath resolves the rules config file path for the current platform.
func ConfigRulesPath(execDir string) string {
	if dir, ok := portableConfigDir(execDir, "rules"); ok {
		return filepath.Join(dir, "config.json")
	}
	p, _ := EnsureUserConfig(execDir, filepath.Join("rules", "config.json"))
	return p
}

// ConfigSubscriptionPath resolves the subscription store path. It sits next to
// the rules file so both live in the same user config directory.
func ConfigSubscriptionPath(execDir string) string {
	p, _ := EnsureUserConfig(execDir, filepath.Join("rules", "subscriptions.json"))
	return p
}

// ConfigCertDir resolves the certificate directory for the current platform.
// 证书保留在用户配置目录（对齐 Windows 的"配置便携、证书在用户目录"模式）。
func ConfigCertDir(_ string) string {
	return UserConfigPath("cert")
}

// ConfigProxyMarker resolves the managed system proxy marker path.
func ConfigProxyMarker(execDir string) string {
	if dir, ok := portableConfigDir(execDir, "config"); ok {
		return filepath.Join(dir, "system_proxy_owner.json")
	}
	return UserConfigPath(filepath.Join("config", "system_proxy_owner.json"))
}

// portableConfigDir 返回子目录（config/rules）的生效目录：XDG 侧存在旧
// 数据时先整体迁移到 execDir 下，迁移成功后返回 execDir 路径；execDir
// 不可写（复制失败）时回退返回 XDG 路径，保留旧行为。
func portableConfigDir(execDir, sub string) (string, bool) {
	xdgDir := filepath.Join(UserConfigDir(), sub)
	localDir := filepath.Join(execDir, sub)
	if _, err := os.Lstat(xdgDir); err != nil {
		// 全新解压（无 XDG 旧数据）：直接使用便携式目录。
		return localDir, true
	}
	copied, err := copyDirContents(xdgDir, localDir)
	if err == nil {
		// 本地已是权威副本；只清理本次实际迁移的条目，绝不删除整个 XDG
		// 目录，以免误删未迁移的用户文件或其他用户的配置。清理失败时残留
		// 会在下次启动重新复制并重试清理。
		for _, p := range copied {
			_ = os.RemoveAll(p)
		}
		return localDir, true
	}
	return xdgDir, false
}

// ensureSafeDir creates path (including missing parents) while refusing any
// symlink or non-directory component at or below the first existing ancestor.
func ensureSafeDir(path string) error {
	clean := filepath.Clean(path)
	var missing []string
	cur := clean
	for {
		info, err := os.Lstat(cur)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("refusing symlink destination component: %s", cur)
			}
			if !info.IsDir() {
				return fmt.Errorf("destination component is not a directory: %s", cur)
			}
			break
		}
		if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return err
		}
		missing = append(missing, cur)
		cur = parent
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0755); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := os.Lstat(missing[i])
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink destination component: %s", missing[i])
		}
		if !info.IsDir() {
			return fmt.Errorf("destination component is not a directory: %s", missing[i])
		}
	}
	return nil
}

// writeFileViaTemp writes data to a temp file in dst's directory and renames
// it over dst. Rename replaces a symlink at dst instead of following it.
func writeFileViaTemp(dst string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".snishaper-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// copyDirContents 把 src 的全部内容复制到 dst（已存在的文件被覆盖）。
// 返回 src 下本次成功复制、可被安全清理的条目路径。任一文件失败即中止并
// 返回错误，此时 dst 只可能多出部分已复制文件，src 完整无损，下次迁移可安全重试。
func copyDirContents(src, dst string) ([]string, error) {
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return nil, err
	}
	if srcInfo.Mode()&os.ModeSymlink != 0 || !srcInfo.IsDir() {
		return nil, fmt.Errorf("refusing insecure source directory: %s", src)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return nil, err
	}
	if err := ensureSafeDir(dst); err != nil {
		return nil, err
	}
	copied := make([]string, 0, len(entries))
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		info, err := os.Lstat(s)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink source entry: %s", s)
		}
		if info.IsDir() {
			if _, err := copyDirContents(s, d); err != nil {
				return nil, err
			}
			copied = append(copied, s)
			continue
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("refusing non-regular source entry: %s", s)
		}
		data, err := os.ReadFile(s)
		if err != nil {
			return nil, err
		}
		if err := writeFileViaTemp(d, data, info.Mode().Perm()); err != nil {
			return nil, err
		}
		copied = append(copied, s)
	}
	return copied, nil
}
