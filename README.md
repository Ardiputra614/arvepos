# pos-go-react — PPOB / Topup Web (Go + React)

Backend Go + frontend React (Next.js-like) untuk bisnis PPOB/topup. Digantikan dari versi Next.js murni ke satu binary Go yang meng-embed web.

## Struktur

```
cmd/pos         # entry point binary (server + web embed + tugas berkala)
cmd/dbcheck     # utilitas cek database
internal/       # core logic (auth, billing, catalog, AI, export, dsb.)
web/            # frontend React + Vite
```

## Build

```sh
cd web && npm ci && npm run build   # hasil di web/dist, di-embed ke binary
cd .. && go build -o pos ./cmd/pos  # satu binary siap deploy
```

Cross-compile Linux dari mesin lain:

```sh
GOOS=linux GOARCH=amd64 go build -o pos ./cmd/pos
```

## Konfigurasi

Salin `.env` dari versi Next (jangan ketik ulang). Variabel tambahan:

| Variabel | Keterangan |
|----------|------------|
| `PORT` | Port server (default `3000`) |
| `HOST` | Alamat listen. Pakai `127.0.0.1` kalau di balik nginx |
| `DISABLE_SUBSCRIPTION_JOBS=1` | Matikan tugas berkala (hanya satu proses yang boleh menjalankannya) |

## Jalankan

```sh
./pos
```

## Catatan

- File `.env`, `.env.neon`, dan binary (`pos`, `pos.pre-*`) **tidak di-commit** ke repo.
- Database SQLite sama dengan versi Next, migrasi sama sampai `0027`.
- API `/api/v1` sama dengan versi Next, jadi APK lama tidak perlu di-update.

## Repo

`https://github.com/Ardiputra614/arvepos` (branch `main`)
