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

# Wait up to 4 seconds for 127.0.0.1:8787 to respond
WAIT_I=0
while [ "$WAIT_I" -lt 8 ]; do
  if command -v curl >/dev/null 2>&1 && curl -fsS "http://127.0.0.1:8787/api/health" >/dev/null 2>&1; then
    echo "[BE-Reader] Companion server healthy on 127.0.0.1:8787" >> "$LOG_FILE"
    break
  fi
  sleep 1
  WAIT_I=$((WAIT_I + 1))
done

# Sync Mesquite bootstrap WAF (config.xml + index.html) to /var/local/mesquite/ with world-readable perms
cp -f "$EXT_DIR/mesquite/config.xml" "$MESQUITE_DST/config.xml"
cp -f "$EXT_DIR/mesquite/index.html" "$MESQUITE_DST/index.html"
chmod 755 "$MESQUITE_DST"
chmod 644 "$MESQUITE_DST/config.xml" "$MESQUITE_DST/index.html"

# Idempotently register Mesquite WAF in /var/local/appreg.db only when missing (avoids lock contention)
if command -v sqlite3 >/dev/null 2>&1 && [ -f "/var/local/appreg.db" ]; then
  EXISTING_CMD=$(sqlite3 -cmd ".timeout 3000" "/var/local/appreg.db" "SELECT value FROM properties WHERE handlerId='$APP_ID' AND name='command' LIMIT 1;" 2>/dev/null)
  EXPECTED_CMD="/usr/bin/mesquite -l $APP_ID -c file://$MESQUITE_DST/"
  if [ "$EXISTING_CMD" != "$EXPECTED_CMD" ]; then
    sqlite3 -cmd ".timeout 3000" "/var/local/appreg.db" <<EOF >> "$LOG_FILE" 2>&1
INSERT OR IGNORE INTO interfaces(interface) VALUES('application');
INSERT OR IGNORE INTO handlerIds(handlerId) VALUES('$APP_ID');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','lipcId','$APP_ID');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','command','$EXPECTED_CMD');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','supportedOrientation','U');
INSERT OR REPLACE INTO properties(handlerId,name,value) VALUES('$APP_ID','unloadPolicy','unloadOnPause');
EOF
  fi
fi

if command -v lipc-set-prop >/dev/null 2>&1; then
  WIFI_STATE=$(lipc-get-prop com.lab126.wifid cmState 2>/dev/null)
  WIRELESS_EN=$(lipc-get-prop com.lab126.cmd wirelessEnable 2>/dev/null)
  echo "[BE-Reader] Network state: wifi=$WIFI_STATE wirelessEnable=$WIRELESS_EN" >> "$LOG_FILE"
  # Capture GStreamer 1.0 plugin inventory & X11 window chrome details once for audio/fullscreen tuning
  {
    echo "=== gst-inspect-1.0 elements ==="
    gst-inspect-1.0 2>&1
    echo "=== xprop / xwininfo availability ==="
    command -v xprop xwininfo xdotool 2>&1
    echo "=== /var/local/mesquite/ku/config.xml (Disable system chrome reference) ==="
    cat /var/local/mesquite/ku/config.xml 2>/dev/null | head -n 45
    echo "=== /var/local/mesquite/be-reader/config.xml (active) ==="
    cat /var/local/mesquite/be-reader/config.xml 2>/dev/null
  } > "/mnt/us/be_audio_chrome_diag.txt" 2>&1
  # Ensure any cached Mesquite instance reloads fresh config.xml/index.html
  pkill -f "mesquite -l $APP_ID" 2>/dev/null || true
  sleep 1
  echo "[BE-Reader] Launching Mesquite WAF -> app://$APP_ID" >> "$LOG_FILE"
  lipc-set-prop com.lab126.appmgrd start "app://$APP_ID" >> "$LOG_FILE" 2>&1
  echo "[BE-Reader] lipc-set-prop exit=$?" >> "$LOG_FILE"
  # If xwininfo + xprop exist, attempt to hide Persistent Chrome (PC:T -> PC:N) on our Mesquite window
  if command -v xwininfo >/dev/null 2>&1 && command -v xprop >/dev/null 2>&1; then
    (
      export DISPLAY=:0
      sleep 2
      WIN_LINE=$(xwininfo -root -tree 2>/dev/null | grep "$APP_ID" | head -n 1)
      echo "[BE-Reader] X11 window: $WIN_LINE" >> "$LOG_FILE"
      WIN_ID=$(echo "$WIN_LINE" | awk '{print $1}')
      if [ -n "$WIN_ID" ]; then
        CUR_NAME=$(xprop -id "$WIN_ID" WM_NAME 2>/dev/null | sed -n 's/^WM_NAME(STRING) = "\(.*\)"$/\1/p')
        if [ -n "$CUR_NAME" ]; then
          NEW_NAME=$(echo "$CUR_NAME" | sed 's/PC:[A-Z]*/PC:N/g')
          xprop -id "$WIN_ID" -f WM_NAME 8s -set WM_NAME "$NEW_NAME" 2>/dev/null
          echo "[BE-Reader] Updated WM_NAME: $CUR_NAME -> $NEW_NAME" >> "$LOG_FILE"
        fi
      fi
    ) &
  fi
fi
