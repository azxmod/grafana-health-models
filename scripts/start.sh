#!/usr/bin/env bash
# Wrapper: the script lives in scripts/dev/ (see scripts/README.md).
exec "$(dirname "$0")/dev/start.sh" "$@"
