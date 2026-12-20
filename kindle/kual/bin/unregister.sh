#!/bin/sh
# Cleanly remove com.bilingualedition.reader registration from /var/local/appreg.db

EXT_DIR="/mnt/us/extensions/be-reader"
APP_ID="com.bilingualedition.reader"
MESQUITE_DST="/var/local/mesquite/be-reader"

/bin/sh "$EXT_DIR/bin/stop.sh"

if command -v sqlite3 >/dev/null 2>&1 && [ -f "/var/local/appreg.db" ]; then
  sqlite3 "/var/local/appreg.db" <<EOF
DELETE FROM properties WHERE handlerId='$APP_ID';
DELETE FROM handlerIds WHERE handlerId='$APP_ID';
EOF
fi

rm -rf "$MESQUITE_DST"
