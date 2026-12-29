#!/usr/bin/env bash
# Cadangan harian database Supabase ke server ini. Paket gratis Supabase tidak punya cadangan otomatis.
#
#   sudo bash cadangan-supabase.sh pasang arvepos    pasang, langsung cadangkan sekali, lalu tiap hari 02:30
#   sudo cadangan-supabase jalan arvepos             cadangkan sekarang
#   sudo cadangan-supabase lepas arvepos             berhenti mencadangkan (cadangan yang ada tetap disimpan)
#
# Yang disimpan hanya 7 cadangan terakhir (atur dengan SIMPAN=...), terkompresi, di /var/backups/arve.
set -euo pipefail
umask 077

AKAR=${AKAR:-}
RAHASIA=$AKAR/etc/arve-cadangan
TUJUAN=$AKAR/var/backups/arve
CRON=$AKAR/etc/cron.d
ALAT=$AKAR/usr/local/sbin/cadangan-supabase
SIMPAN=${SIMPAN:-7}
berkas=""
gagal() { echo "$(date '+%F %T') GAGAL: $1" >&2; exit 1; }

aksi=${1:-}; nama=${2:-}
[[ "$aksi" =~ ^(pasang|jalan|lepas)$ && "$nama" =~ ^[a-z0-9-]+$ ]] || { echo "Pakai: sudo bash cadangan-supabase.sh pasang arvepos"; exit 1; }

jalan() {
  [[ -r "$RAHASIA/$nama.url" ]] || gagal "$nama belum dipasang."
  local url sandi tanpa sisa alat
  url=$(<"$RAHASIA/$nama.url")
  # Password dikirim lewat variabel lingkungan, supaya tidak terlihat di daftar proses server.
  sandi=${url#*://}; sandi=${sandi%%@*}; sandi=${sandi#*:}
  tanpa=${url/":$sandi@"/"@"}
  printf -v PGPASSWORD '%b' "${sandi//%/\\x}"; export PGPASSWORD
  mkdir -p "$TUJUAN"
  sisa=$(df -Pm "$TUJUAN" | awk 'NR==2{print $4}')
  (( sisa >= 1024 )) || gagal "Sisa penyimpanan server tinggal $sisa MB. Cadangan lama tidak dihapus."
  alat=$(pg_dump --version 2>/dev/null | grep -oE '[0-9]+' | head -1 || true)
  if [[ -n "$alat" ]] && (( alat >= ${VERSI_PG:-17} )); then pg() { "$@"; }
  elif command -v docker >/dev/null; then pg() { docker run --rm -i --network host -e PGPASSWORD postgres:18-alpine "$@"; }
  else gagal "Butuh pg_dump 17 atau lebih baru, atau Docker."; fi
  berkas="$TUJUAN/$nama-$(date +%Y%m%d-%H%M%S).dump"
  trap 'rm -f "$berkas.sementara"' EXIT # berkas sengaja global: jebakan ini jalan setelah fungsi selesai
  pg pg_dump "$tanpa" --format=custom --schema=public --no-owner --no-acl </dev/null > "$berkas.sementara" || gagal "pg_dump $nama tidak selesai."
  # Cadangan baru dihitung sah kalau daftar isinya terbaca dan memuat data tabel.
  pg pg_restore --list < "$berkas.sementara" | grep -c 'TABLE DATA' >/dev/null || gagal "Hasil cadangan $nama tidak bisa dibaca."
  mv "$berkas.sementara" "$berkas"
  # Buang yang paling lama, hanya setelah cadangan baru sah.
  ls -1 "$TUJUAN/$nama"-????????-??????.dump | sort -r | tail -n +"$((SIMPAN + 1))" | while read -r lama; do rm -f -- "$lama"; done
  echo "$(date '+%F %T') OK: $berkas ($(du -h "$berkas" | cut -f1)), tersimpan $(ls -1 "$TUJUAN/$nama"-????????-??????.dump | wc -l) cadangan"
}

case "$aksi" in
  pasang)
    read -rsp "Alamat Supabase $nama (isi DATABASE_URL atau DB_DSN sekarang): " url; echo
    url=${url//[[:space:]]/}
    [[ "$url" =~ ^postgres(ql)?://[^:/@]+:[^@/]+@[^/]+\.pooler\.supabase\.com:5432/[^/?]+ ]] || gagal "Itu bukan alamat Session pooler Supabase yang lengkap dengan passwordnya."
    mkdir -p "$RAHASIA" "$CRON" "$(dirname "$ALAT")"; chmod 700 "$RAHASIA"
    printf '%s\n' "$url" > "$RAHASIA/$nama.url"
    [[ "$(readlink -f "$0")" == "$(readlink -f "$ALAT" 2>/dev/null)" ]] || install -m 700 "$0" "$ALAT"
    jalan
    printf 'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n30 2 * * * root %s jalan %s >> /var/log/cadangan-supabase.log 2>&1\n' "$ALAT" "$nama" > "$CRON/cadangan-supabase-$nama"
    chmod 644 "$CRON/cadangan-supabase-$nama"
    echo "Terpasang. Cadangan berikutnya jam 02:30 waktu server, catatannya di /var/log/cadangan-supabase.log" ;;
  jalan) jalan ;;
  lepas) rm -f "$CRON/cadangan-supabase-$nama" "$RAHASIA/$nama.url"; echo "Cadangan harian $nama berhenti. Berkas yang ada tetap di $TUJUAN" ;;
esac
