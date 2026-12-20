#!/bin/sh
# Launch Bilingual Edition Reader (Companion Server + WebView / Mesquite WAF)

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

mkdir -p "$RUN_DIR" "$BOOKS_DIR" "$DATA_DIR"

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

# Wait up to 4 seconds for 127.0.0.1:8787 to come up
WAIT_I=0
while [ "$WAIT_I" -lt 8 ]; do
  if command -v curl >/dev/null 2>&1 && curl -fsS "http://127.0.0.1:8787/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 1
  WAIT_I=$((WAIT_I + 1))
done

TARGET_URL="http://127.0.0.1:8787/"
if [ "$EXTRA_ARGS" = "--probe" ]; then
  TARGET_URL="http://127.0.0.1:8787/?probe=1"
fi

# Path 1 (Modern Kindles fw 5.16.4+ / 5.20.x): Launch built-in com.lab126.webview directly
HAS_WEBVIEW=""
if command -v sqlite3 >/dev/null 2>&1 && [ -f "/var/local/appreg.db" ]; then
  HAS_WEBVIEW=$(sqlite3 "/var/local/appreg.db" "SELECT handlerId FROM handlerIds WHERE handlerId='com.lab126.webview' LIMIT 1;" 2>/dev/null)
fi

if [ "$HAS_WEBVIEW" = "com.lab126.webview" ] && command -v lipc-set-prop >/dev/null 2>&1; then
  echo "[BE-Reader] Launching via com.lab126.webview -> $TARGET_URL" >> "$LOG_FILE"
  lipc-set-prop com.lab126.appmgrd start "app://com.lab126.webview/?url=$TARGET_URL" >> "$LOG_FILE" 2>&1
  exit 0
fi

# Path 2 (Older Kindles): Register & launch via Mesquite WAF
mkdir -p "$MESQUITE_DST"
cp "$EXT_DIR/mesquite/config.xml" "$MESQUITE_DST/config.xml"
cp "$EXT_DIR/mesquite/index.html" "$MESQUITE_DST/index.html"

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

if command -v lipc-set-prop >/dev/null 2>&1; then
  echo "[BE-Reader] Launching via Mesquite WAF -> app://$APP_ID" >> "$LOG_FILE"
  lipc-set-prop com.lab126.appmgrd start "app://$APP_ID" >> "$LOG_FILE" 2>&1
fi
