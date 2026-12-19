# Skill

Dokumen ini menjelaskan skill (perintah) yang tersedia di DevTool CLI.

## Skill AI

- `/model` - ganti model AI
- `/models` - tampilkan model gratis OpenRouter
- `/list` - tampilkan tabel pada skema aktif
- `/schema` - pilih atau set skema aktif
- `/sql` - jalankan query `SELECT` di Neon
- `/summarize` - ringkas Markdown
- `/improve` - perbaiki tulisan Markdown
- `/tag` - saran tag
- `/md` - simpan respons AI ke Firestore collection `markdown`
- `/mdlist` - tampilkan judul Markdown yang tersimpan

## Cara Menambah Skill

1. Tambah penanganan perintah di `internal/tui/model.go`.
2. Tambahkan help text di view AI.
3. Tambahkan dokumentasi di file ini.
4. Build dan uji dengan `go build ./...`.

## Aturan Skill

- Perintah dimulai dengan `/`.
- Input berat (I/O) dijalankan lewat command async.
- Error ditampilkan inline, jangan panic.
- Respons AI dapat digulir.
