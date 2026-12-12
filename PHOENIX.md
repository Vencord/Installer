# Phoenix native beta support

This branch adds install, repair and uninstall support for the paired experimental Vencord Phoenix build. It is an **early Windows x64 beta**, not a port of Vencord's full Electron/web plugin ecosystem. PhoenixSwitcher is the only supported native plugin at this stage. Broader feature compatibility will require individual plugin ports and community testing over time.

The Vencord branch builds `dist/phoenix/build.json` and the native bundle. This installer verifies the supported client version, executable SHA-256 and bundle file hashes, deploys the managed bootstrap under `%APPDATA%\Vencord\phoenix\bootstrap`, and updates owned launch entries. Existing shortcut and Windows startup values are recorded so uninstall can restore them. Canary launch entries are excluded.

Phoenix must already be installed. For a non-Nitro account, first enable PhoenixSwitcher in classic Vencord, restart when prompted, then use **Switch to Phoenix** to download/install Phoenix. Fully exit the newly installed client, even if it displays No Access, and only then apply this native patch. Nitro users with an existing Phoenix installation can start at the native patching step; otherwise they must complete Discord's normal Phoenix installation first.

Discord's executable is not modified. Unsupported Phoenix versions use the official launcher without loading the native mod. This branch does not add an upstream native release/update pipeline; it needs to be coordinated with the Vencord framework branch.

## Development

Build the CLI from this checkout:

```powershell
go test -tags cli ./...
go build -tags cli -o build/VencordInstallerPhoenixCli.exe
```

Copy the CLI into the paired Vencord checkout as `dist/Installer/VencordInstallerPhoenixCli.exe`. Run `pnpm buildPhoenix --dev` there first, followed by `pnpm injectPhoenix` or `pnpm uninjectPhoenix`.

The Windows tests cover bundle validation, supported builds, install/repair/uninstall, locked native files, and launch-entry migration/restoration. The Phoenix framework and installer need separate repository reviews before the standard upstream installer can support this plugin format.
