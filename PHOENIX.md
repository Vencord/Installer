# Phoenix native beta support

This branch adds install, repair and uninstall support for the paired experimental Vencord Phoenix build. It is an **early Windows x64 beta**, not a port of Vencord's full Electron/web plugin ecosystem. The paired client includes PhoenixSwitcher, initial FakeNitro/MessageLogger/ShowHiddenThings ports, and native core integrations; their remaining differences are documented in its native beta guide. Broader feature compatibility will require individual plugin ports and community testing over time.

The Vencord branch builds `dist/phoenix/build.json` and the native bundle. This installer validates the native executable with structural compatibility checks and verifies bundle file hashes, deploys the managed bootstrap under `%APPDATA%\Vencord\phoenix\bootstrap`, and updates owned launch entries. Existing shortcut and Windows startup values are recorded so uninstall can restore them. Stable, PTB and Canary use separate channel-owned launch entries and bootstrap directories.

The GUI offers **Unlock Phoenix** for automated Windows x64 setup on Discord Stable, PTB and Canary. It uses the existing Discord root. If Phoenix is missing, it installs a matching classic Vencord build, enables PhoenixSwitcher, opens classic Discord and uses Discord's updater to download/select Phoenix. It then verifies and installs the native patch, selects Phoenix for normal Discord launches, manages the existing shortcuts/startup entries and launches through the native loader. Already installed Phoenix skips the classic stage. The setup card follows the selected Stable, PTB or Canary installation. Native target discovery lists only an installed executable under the matching channel root; Development is outside the verified scope. The selected native executable is structurally checked before patching. Ordinary Install / Repair still expect Phoenix to be installed first.

```powershell
.\VencordInstallerCli.exe --unlock-phoenix
.\VencordInstallerCli.exe --unlock-phoenix --location "C:\path\to\Discord"
```

Setup reports progress and supports cancellation/Ctrl+C. Closing the GUI during setup requests cancellation and waits for cleanup. The plugin accepts only a nonce-bound, expiring request for its own Discord root while the installer process is alive. On failure the installer restores owned launcher selection and plugin preferences where possible; it retains completed official downloads/classic Vencord files for retry. Other settings are preserved.

Manual fallback for a non-Nitro account remains: install classic Vencord, enable PhoenixSwitcher, restart, use **Switch to Phoenix**, wait for Discord to finish the native download, close Discord, then apply the native patch. Nitro users with an installed Phoenix client can patch it directly.

Discord's executable is not modified. Critical structural failures block native loading and offer update/recheck/uninstall recovery. Optional failures offer continuation and a dismissal scoped to that failure. Reports identify failed checks rather than rejecting a version string. The native Updater and GUI repair actions share the configured release channel. Reusable source defaults remain official; custom release builds select their own repositories and channel through linker options. Fork-specific release workflows are maintained separately from future upstream changes.

## Development

Build the CLI from this checkout:

```powershell
go test -tags cli ./...
./build-phoenix.ps1
```

Copy the CLI into the paired Vencord checkout as `dist/Installer/VencordInstallerPhoenixCli.exe`. Run `pnpm buildPhoenix --dev` there first, followed by `pnpm injectPhoenix` or `pnpm uninjectPhoenix`.

For automatic setup from source, also run `pnpm build --dev` to generate the matching classic runtime and `phoenix-setup.json`, then use `pnpm unlockPhoenix`. Source builds keep their artifact directory separate from the existing Vencord settings directory during this flow.

The Windows tests cover bundle validation, supported builds, install/repair/uninstall, locked native files, and launch-entry migration/restoration. The Phoenix framework and installer need separate repository reviews before the standard upstream installer can support this plugin format.

## Release configuration

`build-phoenix.ps1` builds both CLI and statically linked GUI executables. Its `ClientRepository`, `UpdateRepository` and `Channel` options set linker variables; leaving them unset preserves official Vencord defaults. `CompilerDirectory` selects the installed MinGW compiler directory. `CliOnly` skips the GUI build.

The native release supplies a `phoenix-build.json` manifest and `phoenix-win-x64.zip`. The archive includes the native runtime, plugin, license notices and the matching CLI updater. The installer runs structural compatibility checks on the selected client and verifies each native file hash before staging deployment. Existing launch records and native settings survive updates.

Automatic setup additionally requires the release's `phoenix-setup.json` capability marker and matching hashes for patcher, preload, renderer and styles. All classic files are downloaded and checked before Discord is stopped. A release that lacks the setup bridge is rejected before changing the client.

`--check-updates --location <installed-Phoenix-directory>` prints machine-readable compatibility/update status without patching. `--release-info` reports the build's release configuration. A running native client is stopped only after its update download validates, and is relaunched through the managed bootstrap.

## Deferred work and maintenance

Custom themes and QuickCSS-style editing remain planned investigation areas. They were deferred because general CSS behavior depends on the rendering engine and pursuing broad visual compatibility would consume substantial time. The priority for this beta was the closest practical installation/settings/plugin workflow, with the remaining gaps documented; omission does not establish impossibility.

Stable, PTB and Canary have been validated. Successive Canary builds informed the reviewed compatibility variants; maintenance effort for arbitrary future changes is not yet established. The maintenance commitment and feature-testing limits below apply to all three channels.

## Build identity

Reusable source defaults to `Vendicated/Vencord` and `Vencord/Installer`. Official builds keep the upstream Official Download Notice. Selecting either fork repository at build time shows the Community Phoenix Beta notice; the fork keeps this disclosure. An upstream PR does not set fork release repositories or make the current community release official.

## Maintenance and issue reporting

I (Blupillcosby) plan to continue maintaining the existing Phoenix functionality with approximately one or two maintenance passes per week, merging upstream changes and working to keep Stable, PTB and Canary supported. Regular Canary updates will be used to catch compatibility changes early. This is an intended maintenance cadence, not a guarantee of an immediate fix for every Discord release.

The goal is continued support for all three channels within the documented feature scope. Minor visual details and expanded features are not all at classic Vencord parity: reproducing Discord's browser DOM, CSS layout and interaction behavior in the native engine would require substantially more time. A compatibility update may validate the native hooks and core workflows without retesting every minor feature of every ported plugin. Structural checks passing must not be read as a complete feature regression test.

Please report Phoenix issues first to [the maintainer's repository](https://github.com/Swagi-REDACTED/Vencord-Phoenix/issues), including the Discord channel, client/build revision and relevant non-sensitive diagnostics. This is the preferred route to reduce the upstream Vencord maintainers' workload. Report upstream too if those maintainers explicitly welcome Phoenix reports or direct you there. I will attempt to investigate unresolved Phoenix errors reported in either repository. Additional ports and broader parity can be community driven.
