# Vencord Installer

The Vencord Installer allows you to install [Vencord, the cutest Discord Desktop client mod](https://vencord.dev)

<img width="1897" height="1206" alt="image" src="https://github.com/user-attachments/assets/99014793-3770-4583-8dbc-500bdda3fdbd" />

## Usage

See https://vencord.dev/download

## Building from source

### Prerequisites

- [Go](https://go.dev/doc/install) >= 1.27.3
- Windows: 10+
- macOS: 13+
- Linux: `GTK 4.14+` ~ `libgtk-4-1` (debian) / `gtk4` (fedora)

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
