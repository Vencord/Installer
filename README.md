# Vencord Installer

The Vencord Installer allows you to install [Vencord, the cutest Discord Desktop client mod](https://vencord.dev)

<img width="1777" height="1144" alt="Screenshot From 2026-11-27 17-57-05" src="https://github.com/user-attachments/assets/8d439d1f-b6c9-40f0-9008-e0d8fddf8a44" />

## Usage

See https://vencord.dev/download

## Building from source

### Prerequisites

- [Go](https://go.dev/doc/install) >= 1.27.3
- Windows: 10+
- macOS: 13+
- Linux: GTK 4.14+ ~ `libgtk-4-1` (debian) / `gtk4` (fedora)

### Building

#### Install dependencies

```sh
go mod tidy
```

Build with `make` if you can. It injects git version info and sets useful build flags. Raw `go build` works too if you just want a working binary without installing make.

#### Build the GUI

`make` or `go build`

#### Build the CLI

`make CLI=1` or `go build -tags cli`
