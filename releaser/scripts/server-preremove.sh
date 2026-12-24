#!/bin/sh
set -e

# Stop and disable the service before removal, but not before an upgrade
if [ "$1" = "remove" ] && [ -d /run/systemd/system ]; then
  systemctl stop plikd.service || true
  systemctl disable plikd.service || true
fi
