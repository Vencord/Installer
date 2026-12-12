# Phoenix native beta support

This branch adds install, repair and uninstall support for the paired experimental Vencord Phoenix build. It is an **early Windows x64 beta**, not a port of Vencord's full Electron/web plugin ecosystem. PhoenixSwitcher is the only supported native plugin at this stage. Broader feature compatibility will require individual plugin ports and community testing over time.

The Vencord branch builds `dist/phoenix/build.json` and the native bundle. This installer verifies the supported client version, executable SHA-256 and bundle file hashes, deploys the managed bootstrap under `%APPDATA%\Vencord\phoenix\bootstrap`, and updates owned launch entries. Existing shortcut and Windows startup values are recorded so uninstall can restore them. Canary launch entries are excluded.

Phoenix must already be installed. For a non-Nitro account, first enable PhoenixSwitcher in classic Vencord, restart when prompted, then use **Switch to Phoenix** to download/install Phoenix. Fully exit the newly installed client, even if it displays No Access, and only then apply this native patch. Nitro users with an existing Phoenix installation can start at the native patching step; otherwise they must complete Discord's normal Phoenix installation first.

Discord's executable is not modified. Unsupported Phoenix versions use the official launcher without loading the native mod. The native Updater and GUI repair actions share the configured release channel. Reusable source defaults remain official; custom release builds select their own repositories and channel through linker options. Fork-specific release workflows are maintained separately from future upstream changes.

## Development

Build the CLI from this checkout:

```powershell
go test -tags cli ./...
./build-phoenix.ps1
```

Copy the CLI into the paired Vencord checkout as `dist/Installer/VencordInstallerPhoenixCli.exe`. Run `pnpm buildPhoenix --dev` there first, followed by `pnpm injectPhoenix` or `pnpm uninjectPhoenix`.

The Windows tests cover bundle validation, supported builds, install/repair/uninstall, locked native files, and launch-entry migration/restoration. The Phoenix framework and installer need separate repository reviews before the standard upstream installer can support this plugin format.

## Release configuration

`build-phoenix.ps1` builds both CLI and statically linked GUI executables. Its `ClientRepository`, `UpdateRepository` and `Channel` options set linker variables; leaving them unset preserves official Vencord defaults. `CompilerDirectory` selects the installed MinGW compiler directory. `CliOnly` skips the GUI build.

The native release supplies a `phoenix-build.json` manifest and `phoenix-win-x64.zip`. The archive includes the native runtime, plugin, license notices and the matching CLI updater. The installer checks the client version/executable hash and each native file hash before staging deployment. Existing launch records and native settings survive updates.

`--check-updates --location <installed-Phoenix-directory>` prints machine-readable compatibility/update status without patching. `--release-info` reports the build's release configuration. A running native client is stopped only after its update download validates, and is relaunched through the managed bootstrap.
