#!/bin/sh
set -e

if [ "$#" -gt 0 ]; then
  exec /migrate "$@"
fi

/migrate up
touch /tmp/migrations.done
exec tail -f /dev/null
