#!/bin/sh
# Launch Bilingual Edition Reader (Companion Server + Mesquite WebKit WAF)

EXT_DIR="/mnt/us/extensions/be-reader"
BIN_SRC="$EXT_DIR/bin/be-server-arm"
RUN_DIR="/tmp/be-reader"
BIN_RUN="$RUN_DIR/be-server-arm"
PID_FILE="$RUN_DIR/be-server.pid"
LOG_FILE="/mnt/us/be_server.log"
APP_ID="com.bilingualedition.reader"
MESQUITE_DST="/var/local/mesquite/be-reader"
BOOKS_DIR="/mnt/us/documents/BilingualEditions"
DATA_DIR="$EXT_DIR/data"
WEB_DIR="$EXT_DIR/web"
EXTRA_ARGS="$1"

mkdir -p "$RUN_DIR" "$BOOKS_DIR" "$DATA_DIR" "$MESQUITE_DST"

# Stop any previously running instance cleanly
if [ -f "$PID_FILE" ]; then
  OLD_PID=$(cat "$PID_FILE" 2>/dev/null)
  if [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null; then
    kill "$OLD_PID" 2>/dev/null
    sleep 1
  fi
  rm -f "$PID_FILE"
fi

# /mnt/us is mounted noexec on Kindle; copy static ARM binary to /tmp to execute
if [ ! -f "$BIN_SRC" ]; then
  echo "[BE-Reader] ERROR: Missing binary $BIN_SRC" > "$LOG_FILE"
  exit 1
fi
cp "$BIN_SRC" "$BIN_RUN"
chmod 755 "$BIN_RUN"

# Start Go companion server in background
"$BIN_RUN" \
  --addr "127.0.0.1:8787" \
  --web-dir "$WEB_DIR" \
  --books-dir "$BOOKS_DIR" \
  --data-dir "$DATA_DIR" \
  --tmp-dir "$RUN_DIR" \
  --report-file "/mnt/us/be_probe_report.txt" \
  $EXTRA_ARGS > "$LOG_FILE" 2>&1 &
echo $! > "$PID_FILE"

# Sync tiny Mesquite bootstrap WAF (config.xml + index.html) to /var/local/mesquite/
cp "$EXT_DIR/mesquite/config.xml" "$MESQUITE_DST/config.xml"
cp "$EXT_DIR/mesquite/index.html" "$MESQUITE_DST/index.html"

# Idempotently register Mesquite WAF in /var/local/appreg.db
if command -v sqlite3 >/dev/null 2>&1 && [ -f "/var/local/appreg.db" ]; then
  sqlite3 "/var/local/appreg.db" <<EOF
INSERT OR IGNORE INTO interfaces(interface) VALUES('application');
INSERT OR IGNORE INTO handlerIds(handlerId) VALUES('$APP_ID');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','lipcId','$APP_ID');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','command','/usr/bin/mesquite -l $APP_ID -c file://$MESQUITE_DST/');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','supportedOrientation','U');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','unloadPolicy','unloadOnPause');
EOF
fi

# Brief wait for companion server to bind 127.0.0.1:8787
sleep 1

# Launch Mesquite WAF via LIPC appmgrd
if command -v lipc-set-prop >/dev/null 2>&1; then
  lipc-set-prop com.lab126.appmgrd start "app://$APP_ID"
fi
