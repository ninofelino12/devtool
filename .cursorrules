# DevTool CLI - AI Development Guidelines

## 1. Project Identity
DevTool is an all-in-one, SSH-friendly Developer Toolkit built in Golang. TUI-first, no heavy animations, keyboard-driven.

## 2. Tech Stack
- CLI: cobra + viper (.env then env)
- TUI: bubbletea with tea.WithAltScreen(), handle WindowSizeMsg
- Styling: lipgloss, package-level vars, Freebuff palette (lime green accent)
- Forms: huh
- DB: pgx/v5, 30s timeout, pooling
- Firestore: cloud.google.com/go/firestore, 50 item limit
- AI: OpenRouter via go-openai, base URL https://openrouter.ai/api/v1, default anthropic/claude-3.5-sonnet
- Tables: tablewriter ASCII borders

## 3. Architecture
cmd/ cobra + TUI models
internal/db/ Neon logic
internal/fs/ Firestore handlers
internal/ai/ OpenRouter client, palette, processors
pkg/ shared

## 4. Design Rules
- Every component: Init(), Update(msg) non-blocking, View() pure
- Heavy I/O via goroutine + custom msg
- AI always injects context (schema/doc/content)
- Errors inline red, no panic, spinner minimal
- Responsive: handle WindowSizeMsg, no hardcoded dims
- Hotkeys: q quit, Esc back, Tab focus, Ctrl+K AI, Ctrl+S save
- Use bubbles/key.Map and footer help
- Styles defined once as package vars