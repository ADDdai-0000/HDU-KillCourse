#!/bin/bash
set -eu
umask 077
base="$(cd "$(dirname "$0")" && pwd)"
data="$HOME/Library/Application Support/HDU-KillCourse"
mkdir -p "$data"
cd "$data"
exec "$base/HDU-KillCourse"
