# macOS Desktop App (SniShaper.app)

On macOS, SniShaper ships as a full **Wails WebView desktop app**: it shares the same React frontend and Go backend as Windows / Linux, with the complete WebView UI, a menu bar tray icon, and the bundled headless `snishaper` CLI.

## Architecture

```
SniShaper.app
├── Contents/MacOS/SniShaper                # Wails desktop app (WebView UI + tray)
├── Contents/Resources/bin/snishaper        # headless CLI (Go, the proxy engine)
└── Contents/Info.plist
```

- The GUI process runs the Go backend in-process, so all features (Dashboard, rules, subscriptions, DNS, Evolution, TUN, logs, etc.) match the Windows / Linux builds.
- The tray icon shows the main window and toggles the proxy and system proxy, plus Quit.
- The system proxy is applied via `networksetup`; TUN uses utun. Without administrator privileges these actions may trigger authorization prompts.

## Building

Requirements: macOS 13+, Xcode Command Line Tools (clang, Wails cgo backend), Go 1.27+, Node.js 24+.

```bash
# One-shot bundle (builds frontend + CLI + GUI, assembles the .app and a zip)
macos/scripts/bundle-app.sh

# GUI binary only
./build.sh --ci --platform darwin --arch arm64 --type gui
```

Output: `build/bin/gui/Darwin/<arch>/SniShaper`, `build/bin/macos/SniShaper.app` and `SniShaper-macos-<arch>.zip`.

CI builds and bundles on a native Apple Silicon macOS runner (the `darwin` job in `.github/workflows/build.yml`, arm64 only). macOS x64 (Intel) is no longer built or released by CI; it can still be built locally on an Intel Mac (`build.sh --platform darwin --arch x64 --type cli --type gui`).

## Installing

1. Download `SniShaper-macos-<arch>.zip` and unzip it.
2. Drag `SniShaper.app` into `/Applications` (or `~/Applications`).
3. First launch: **builds are ad-hoc signed and un-notarized**, so Gatekeeper blocks them. Allow it one of these ways:
   - Right-click `SniShaper.app` → "Open" → confirm (recommended — allows only this app);
   - or System Settings → Privacy & Security → the "was blocked" notice at the bottom → "Open Anyway".
4. The app opens with the full WebView UI and a tray icon appears in the menu bar.

## Upgrading

1. Quit the app (tray menu → Quit).
2. Replace the old `SniShaper.app` with the new one.
3. Reopen the app.

Config and logs live next to the executable per the CLI conventions, so upgrades **never delete** user data.

## Uninstalling

1. Quit the app.
2. Delete `SniShaper.app`.
3. Disable the system proxy manually if it is still on: System Settings → Network → Proxies.
4. Optional: remove the config and log directories (`config/`, `rules/`, `log/` next to the app bundle).

## Limitations

- **Ad-hoc signed / un-notarized**: Gatekeeper must be re-allowed after every upgrade.
- **The first launch may not show an authorization prompt**: the system proxy is applied via `networksetup` and TUN uses utun; both may trigger authorization prompts.
- In-app automatic update installation is not implemented on macOS yet; download the new zip and replace the app.
- See [Platform_EN.md](Platform_EN.md) for platform support details.
