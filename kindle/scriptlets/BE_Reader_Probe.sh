#!/bin/sh
# Name: BE Reader Probe
# Author: Bilingual Edition

# Detach from Kindle Library scriptlet launcher so Home Screen does not cover the WebView
if [ "$1" != "--detached" ]; then
  if command -v setsid >/dev/null 2>&1; then
    setsid sh /mnt/us/documents/BE_Reader_Probe.sh --detached >/dev/null 2>&1 </dev/null &
  else
    nohup sh /mnt/us/documents/BE_Reader_Probe.sh --detached >/dev/null 2>&1 </dev/null &
  fi
  exit 0
fi

sleep 2
exec /bin/sh /mnt/us/extensions/be-reader/bin/start_probe.sh
