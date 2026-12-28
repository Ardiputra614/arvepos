#!/usr/bin/env bash
# Menyalin database PostgreSQL sebuah aplikasi (ARVEPoS atau ARVEMART) ke Supabase.
#
#   sudo bash pindah-ke-supabase.sh arvepos
#   sudo bash pindah-ke-supabase.sh arvemart
#
# Hentikan aplikasinya di ARVEDEPLOY dulu (mode Maintenance saja tidak cukup).
# Database lama hanya dibaca: tidak diubah dan tidak dihapus.
set -euo pipefail
umask 077

berhenti() { echo; echo "BERHENTI: $1"; exit 1; }

case "${1:-}" in
  arvepos)  NAMA=ARVEPoS;  TANDA=__arvepos_pg_migrations; ENVDB=DATABASE_URL ;;
  arvemart) NAMA=ARVEMART; TANDA=transactions;            ENVDB=DB_DSN ;;
  *) echo "Pakai: sudo bash pindah-ke-supabase.sh arvepos   (atau arvemart)"; exit 1 ;;
esac

echo "Yang kamu ketik atau tempel tidak tampil di layar. Tekan Enter setelah menempel."
read -rsp "1. Alamat database LAMA (isi $ENVDB $NAMA sekarang): " LAMA; echo
read -rsp "2. Alamat Supabase (Connect, Session pooler, URI): " BARU; echo
LAMA=${LAMA//[[:space:]]/}; BARU=${BARU//[[:space:]]/}

[[ "$LAMA" != *"@tcp("* && "$LAMA" != mysql* && "$LAMA" != mariadb* ]] || berhenti "Database lama $NAMA adalah MySQL/MariaDB. Skrip ini hanya untuk PostgreSQL."
[[ "$LAMA" =~ ^postgres(ql)?://[^/]+/[^/?]+ ]] || berhenti "Alamat lama harus berawalan postgres:// dan lengkap dengan nama databasenya."
[[ "$BARU" =~ ^postgres(ql)?://[^/]+/[^/?]+ ]] || berhenti "Alamat Supabase harus berawalan postgresql:// dan berakhir /postgres."

alamat() { local h=${1#*://}; h=${h%%/*}; echo "${h##*@}"; }
tuju=$(alamat "$BARU")
[[ "$(alamat "$LAMA")" != *supabase* ]] || berhenti "Alamat lama mengarah ke Supabase. Mungkin tertukar."
[[ "$tuju" != db.*.supabase.co* ]] || berhenti "Itu Direct connection, yang tidak bisa dibuka dari VPS IPv4. Pilih Session pooler."
[[ "$tuju" != *:6543 ]] || berhenti "Itu Transaction pooler (6543), yang tidak cocok untuk $NAMA. Pilih Session pooler (5432)."
[[ "$tuju" == *.pooler.supabase.com:5432 ]] || berhenti "Itu bukan alamat Session pooler Supabase (…pooler.supabase.com:5432)."
[[ "$tuju" == *ap-southeast-1* ]] || berhenti "Projek Supabase ini bukan di Singapura (ap-southeast-1). Region tidak bisa diganti, jadi buat projek baru."

if [[ "$BARU" == *"[YOUR-PASSWORD]"* ]]; then
  read -rsp "3. Password database Supabase: " SANDI; echo
  [[ -n "$SANDI" ]] || berhenti "Password kosong."
  kode=""
  for ((i = 0; i < ${#SANDI}; i++)); do
    c=${SANDI:i:1}
    case "$c" in [a-zA-Z0-9._~-]) kode+=$c ;; *) kode+=$(printf '%%%02X' "'$c") ;; esac
  done
  BARU=${BARU/"[YOUR-PASSWORD]"/"$kode"}
fi
# Koneksi ke Supabase wajib terenkripsi.
if [[ "$BARU" != *sslmode=* ]]; then
  [[ "$BARU" == *\?* ]] && BARU="$BARU&sslmode=require" || BARU="$BARU?sslmode=require"
fi

KERJA=$(mktemp -d "$PWD/pindah-$1-$(date +%Y%m%d-%H%M%S)-XXXX")
cd "$KERJA"

# Pakai alat PostgreSQL yang sudah ada bila cukup baru, kalau tidak pakai Docker.
pasang() {
  pg() { "$@"; }
  ada=$(pg_dump --version 2>/dev/null | grep -oE '[0-9]+' | head -1 || true)
  if [[ -n "$ada" ]] && (( ada >= $1 )) && command -v psql >/dev/null && command -v pg_restore >/dev/null; then return; fi
  command -v docker >/dev/null || berhenti "Butuh alat PostgreSQL $1 (paket postgresql-client-$1) atau Docker."
  echo "Menyiapkan alat PostgreSQL lewat Docker..."
  pg() { docker run --rm -i --network host --user "$(id -u):$(id -g)" -v "$KERJA":/kerja -w /kerja postgres:18-alpine "$@"; }
}
tanya() { pg psql "$1" -X -q -At -v ON_ERROR_STOP=1 -c "$2" </dev/null; }

pasang "${VERSI_PG:-18}"
echo "Memeriksa kedua database..."
vlama=$(tanya "$LAMA" "show server_version_num") || berhenti "Database lama tidak bisa dibuka."
vbaru=$(tanya "$BARU" "show server_version_num") || berhenti "Supabase tidak bisa dibuka. Cek alamat dan passwordnya."
(( vlama / 10000 <= 18 )) || berhenti "Database lama memakai PostgreSQL $((vlama / 10000)), lebih baru dari alat ini."
[[ "$(tanya "$LAMA" "select to_regclass('public.$TANDA') is not null")" == t ]] || berhenti "Database lama bukan milik $NAMA."
[[ "$(tanya "$BARU" "select count(*) from pg_tables where schemaname='public'")" == 0 ]] \
  || berhenti "Projek Supabase ini sudah berisi tabel. Pakai projek yang kosong supaya tidak ada yang tertimpa."
klien() { tanya "$LAMA" "select count(*) from pg_stat_activity where datname=current_database() and backend_type='client backend' and usename=current_user and pid<>pg_backend_pid()"; }
n=$(klien)
[[ "$n" == 0 ]] || berhenti "Masih ada $n koneksi ke database lama. Tekan Stop pada aplikasi $NAMA di ARVEDEPLOY, tunggu 1 menit, lalu ulangi."
mb=$(( $(tanya "$LAMA" "select pg_database_size(current_database())") / 1048576 ))
echo "PostgreSQL $((vlama / 10000)) ke $((vbaru / 10000)), ukuran $mb MB."
(( mb <= 400 )) || berhenti "Ukurannya terlalu dekat dengan batas 500 MB paket gratis Supabase."

# Tutup akses API publik Supabase (peran anon dkk.) SEBELUM data masuk, juga untuk tabel yang dibuat nanti.
tanya "$BARU" "do \$\$ declare r text; begin
  for r in select rolname from pg_roles where rolname in ('anon','authenticated','service_role') loop
    execute format('alter default privileges in schema public revoke all on tables from %I', r);
    execute format('alter default privileges in schema public revoke all on sequences from %I', r);
    execute format('alter default privileges in schema public revoke all on functions from %I', r);
  end loop; end \$\$" || berhenti "Akses API publik Supabase gagal ditutup. Belum ada data yang disalin."

echo "Membuat cadangan..."
pg pg_dump "$LAMA" --format=custom --schema=public --no-owner --no-acl --file=cadangan.dump </dev/null \
  || berhenti "Cadangan gagal dibuat. Belum ada yang disalin."
# Schema public sudah ada di Supabase, jadi baris pembuatnya dilewati.
pg pg_restore --list cadangan.dump </dev/null | grep -vE ' SCHEMA - public | COMMENT - SCHEMA public ' > daftar.txt || berhenti "Cadangan tidak bisa dibaca."
grep -q "TABLE DATA public $TANDA" daftar.txt || berhenti "Cadangan tidak lengkap."

echo "Menyalin ke Supabase..."
# Satu transaksi: kalau gagal di tengah, Supabase tetap kosong dan skrip bisa diulang.
pg pg_restore --dbname="$BARU" --use-list=daftar.txt --no-owner --no-acl --no-comments --single-transaction --exit-on-error cadangan.dump </dev/null \
  || berhenti "Penyalinan gagal. Supabase tetap kosong dan database lama tidak berubah."
tanya "$BARU" "analyze" >/dev/null 2>&1 || true

bocor=$(tanya "$BARU" "select count(*) from pg_class c, pg_roles r where c.relnamespace='public'::regnamespace and c.relkind in ('r','p','v','m') and r.rolname in ('anon','authenticated') and has_table_privilege(r.oid, c.oid, 'select, insert, update, delete')")
[[ "$bocor" == 0 ]] || berhenti "Tabel masih terbuka untuk API publik Supabase. Matikan Data API di Supabase dan jangan pakai dulu alamat barunya."

echo "Mencocokkan isi..."
# Tiap tabel: jumlah baris dan sidik isi semua barisnya. Lalu angka terakhir tiap penomoran otomatis.
SIDIK="set timezone='UTC'; set extra_float_digits=1;
select 'tabel '||tablename||' '||(xpath('/row/c/text()', x))[1]::text||' baris '||coalesce((xpath('/row/s/text()', x))[1]::text,'0')
from (select tablename, query_to_xml(format('select count(*) as c, sum((''x''||substr(md5(t::text),1,15))::bit(60)::bigint::numeric) as s from %I.%I t', schemaname, tablename), false, true, '') as x
      from pg_tables where schemaname='public') q order by tablename collate \"C\";
select 'nomor '||sequencename||' '||coalesce(last_value,0) from pg_sequences where schemaname='public' order by sequencename collate \"C\""
tanya "$LAMA" "$SIDIK" > isi-lama.txt || berhenti "Isi database lama tidak bisa dibaca ulang. Jangan ganti alamat database."
tanya "$BARU" "$SIDIK" > isi-baru.txt || berhenti "Isi Supabase tidak bisa dibaca ulang. Jangan ganti alamat database."
diff isi-lama.txt isi-baru.txt || berhenti "Isi TIDAK COCOK, mungkin aplikasinya masih menulis. Jangan ganti alamat database. Kosongkan Supabase sebelum mengulang."
[[ "$(klien)" == 0 ]] || berhenti "$NAMA hidup lagi selama penyalinan. Jangan ganti alamat database. Stop aplikasinya, kosongkan Supabase, lalu ulangi."

printf '%s\n' "$BARU" > alamat-baru.txt
echo
echo "COCOK: $(grep -c '^tabel ' isi-lama.txt) tabel, $(awk '/^tabel /{n+=$3} END{print n+0}' isi-lama.txt) baris, isinya sama."
echo "Cadangan: $KERJA/cadangan.dump"
echo
echo "Berikutnya, selama $NAMA masih berhenti:"
echo "1. Lihat alamat barunya: cat $KERJA/alamat-baru.txt"
echo "   Isinya rahasia: jangan difoto atau dikirim ke chat."
if [[ "$1" == arvepos ]]; then
  echo "2. Di ARVEDEPLOY, Environment ARVEPoS: simpan dulu DATABASE_URL lama, lalu ganti dengan alamat baru."
else
  echo "2. Di ARVEDEPLOY, Environment ARVEMART: simpan dulu DB_DSN lama, lalu isi DB_CONNECTION=postgres dan DB_DSN dengan alamat baru."
fi
echo "3. Tekan Deploy ulang, lalu cek transaksi terakhir."
echo "4. Hapus catatan alamatnya: rm $KERJA/alamat-baru.txt"
echo
echo "Mau kembali? Selama belum ada transaksi baru, pasang lagi alamat lama lalu deploy ulang."
echo "Jangan hapus database lama sampai semuanya terbukti lancar."
