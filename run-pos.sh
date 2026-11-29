#!/bin/sh
set -eu
cd "$(dirname "$0")"
exec env -i HOME=/home/ardiputra PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin HOST=::1 PORT=3000 LEGACY_MEDIA_DIR=/home/ardiputra/.config/buffer-publisher/public/media ./pos
