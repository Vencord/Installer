# Development build + custom plugins

The Installer supports installing a **locally built** Vencord bundle
(built with `--dev` / `pnpm watch`, which enables `IS_DEV`, dev-only
plugins, and `src/userplugins/` custom plugins) without ever
downloading the stable release over it.

## CLI

```sh
# flat dist dir (output of `pnpm build --dev` in a Vencord checkout)
VencordInstallerCli --install-dev /path/to/Vencord/dist

# Vencord-Phoenix dev-kit dir (contains dist-desktop/ + dist-web/)
VencordInstallerCli --install-dev /path/to/devkit

# remove a dev build (unpatch only; bundle files are kept)
VencordInstallerCli --uninstall-dev
```

The bundle is copied into the Vencord data `dist/` (`%APPDATA%\Vencord\dist`
on Windows) and the selected Discord install is patched with dev mode on
(the existing `VENCORD_DEV_INSTALL=1` mechanism — no GitHub fetch).
`--location` / `--branch` select the target exactly like `--install`.
Phoenix (native Rust) installs are refused, same as stable patching.

## GUI

The **Install Dev Build** button installs from `$VENCORD_DEV_DIST`
falling back to `~/vencord/dist`. Requires Discord to be a classic
(Electron) install.

## Writing a custom plugin

Copy `testdata/userplugins/helloPhoenixDev/` into your Vencord checkout
at `src/userplugins/helloPhoenixDev/`, rename the plugin (the `name`
property of `definePlugin` must be first and a simple string), then:

```sh
pnpm install --frozen-lockfile
pnpm watch                                   # rebuild on every save
VencordInstallerCli --install-dev ./dist     # first time only
```

Folder-name suffixes control targets: `.dev` (dev builds only), `.web`,
`.browser`, `.desktop`, `.discordDesktop`, `.vesktop`. Full API lives in
`src/api/`, `src/utils/types.ts`, and any plugin under `src/plugins/`.
