# Agent

Dokumen ini menjelaskan cara kerja agen AI di DevTool CLI.

## Komponen

- `internal/ai/client.go`: client OpenRouter dengan streaming.
- `internal/tui/model.go`: state AI, input, history, scroll.
- `internal/config/config.go`: key dan model default.

## Alur

1. User mengetik prompt di AI Assistant.
2. Jika perintah slash, dijalankan sebagai aksi lokal.
3. Jika prompt biasa, dikirim ke OpenRouter dengan context skema DB.
4. Respons streaming ditampilkan bertahap.
5. Respons terakhir disimpan di `aiLastResponse` untuk disalin atau disimpan ke Firestore.

## Context

- Skema DB aktif ditambahkan ke system prompt jika tersedia.
- Model default: `openrouter/free`.
- Model lama `anthropic/claude-3.5-sonnet` dipetakan ke `openrouter/free`.

## Penyimpanan Markdown

- Perintah `/md` menyimpan respons AI ke Firestore collection `markdown`.
- Field: `title`, `content`, `model`, `source`, `created_at`.
- `/mdlist` menampilkan ID dan title.

## Scroll

- Respons AI digulir dengan offset kustom.
- `aiScroll = -1` berarti ikuti bawah.
- Tombol: `Up/Down`, `PageUp/PageDown`, `Home/End`.
