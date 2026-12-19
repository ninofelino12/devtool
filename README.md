# DevTool CLI

SSH-friendly developer toolkit TUI built in Go.

## Build

```bash
go build -o devtool .
./devtool
```

## Config

Copy `.env.example` to `.env` and fill values. Config loads `.env` first, then environment variables.