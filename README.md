# Vencord Installer

The Vencord Installer allows you to install [Vencord, the cutest Discord Desktop client mod](https://vencord.dev)

<img width="1777" height="1144" alt="Screenshot From 2026-11-27 17-57-05" src="https://github.com/user-attachments/assets/8d439d1f-b6c9-40f0-9008-e0d8fddf8a44" />

## Usage

See https://vencord.dev/download

## Building from source

### Prerequisites

Install [Go](https://go.dev/doc/install) 1.27.3 or later. Both the CLI and the native [MyGo](https://mygo.run) GUI build with CGO disabled.

The GUI runs on Windows 10 or later, macOS 13 or later, and Linux with GTK 4.14 or later (`libgtk-4-1` on Debian and Ubuntu, `gtk4` on Fedora and Arch Linux). The CLI does not need GTK.

### Building

#### Install dependencies

```sh
go mod tidy
```

Building with `make` is preferred, as it sets some variables and passes other useful build flags. But if you prefer not installing `make`, you can also build without it.

#### Build the GUI

- With make: `make GUI=1`
- Without make: `go build`

#### Build the CLI

- With make: `make`
- Without make: `go build -tags cli`
