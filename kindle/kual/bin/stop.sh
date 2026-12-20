#!/bin/sh
# Stop Bilingual Edition Reader companion server cleanly

RUN_DIR="/tmp/be-reader"
PID_FILE="$RUN_DIR/be-server.pid"

if [ -f "$PID_FILE" ]; then
  PID=$(cat "$PID_FILE" 2>/dev/null)
  if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null
    sleep 1
    kill -9 "$PID" 2>/dev/null
  fi
  rm -f "$PID_FILE"
fi

# Fallback cleanup if PID file was missing
pkill -f "be-server-arm" 2>/dev/null || true
