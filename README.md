# DevTool CLI

DevTool CLI adalah alat bantu developer berbasis terminal (TUI) yang dibuat dengan Go.
Fokusnya: Neon DB, Firestore, editor Markdown, dan asisten AI lewat OpenRouter.

## Fitur

- Neon DB: lihat skema, tabel, kolom, dan jalankan query `SELECT`.
- Firestore: lihat collection dan dokumen.
- Markdown Editor: tulis, simpan, dan preview Markdown.
- AI Assistant: tanya jawab dengan model gratis OpenRouter.
- Simpan respons Markdown dari AI ke Firestore collection `markdown`.
- Scroll untuk respons AI yang panjang.

## Build

```bash
go build -o devtool .
./devtool
```

## Konfigurasi

Salin `.env.example` ke `.env` lalu isi nilainya.

```env
NEON_DATABASE_URL=postgres://user:pass@host/db?sslmode=require
FIREBASE_PROJECT_ID=your-gcp-project
FIREBASE_SERVICE_ACCOUNT_JSON={...}
OPENROUTER_API_KEY=sk-or-...
OPENROUTER_MODEL=openrouter/free
```

Aplikasi mencari `.env` di folder saat ini, folder parent, dan folder executable.

## Perintah AI

- `/model` - ganti model AI
- `/models` - tampilkan model gratis
- `/list` - tampilkan tabel skema aktif
- `/schema` - pilih atau set skema aktif
- `/sql` - jalankan query `SELECT`
- `/summarize` - ringkas Markdown
- `/improve` - perbaiki tulisan Markdown
- `/tag` - saran tag
- `/md` - simpan respons AI ke Firestore collection `markdown`
- `/mdlist` - tampilkan judul Markdown yang tersimpan

Tombol lain:
- `m` - pilih model
- `c` - salin respons AI
- `Ctrl+B` - kembali ke menu

## Catatan

- Default model: `openrouter/free`.
- Skema aktif default: `public`.
- Collection Markdown berisi field: `title`, `content`, `model`, `source`, `created_at`.
