#!/usr/bin/env bash
# Each export starts with the same environment and no inherited direnv state.
set -euo pipefail
[[ $(uname) == Linux ]] || exit 0
direnv=$(cd "$(dirname "$0")/.." && pwd -P)/direnv
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
unset DIRENV_FILE DIRENV_DIFF DIRENV_DIR DIRENV_WATCHES DIRENV_REQUIRED DIRENV_SESSION_KEY
export HOME=$work XDG_DATA_HOME=$work/data DIRENV_CONFIG=$work/config
mkdir -m 700 "$work/cache" "$work/a" "$work/b"
cd "$work/a"
key=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
export ORIGINAL=restore
cat >.envrc <<'RC'
[[ -z ${DIRENV_SESSION_KEY+x} ]] || exit 1
watch_file input
export VALUE="$(cat input)-$ORIGINAL"
unset ORIGINAL
printf x >> "$HOME/count"
RC
echo first > input
"$direnv" allow
check() (
  local patch
  patch=$(DIRENV_SESSION_KEY="$key" "$direnv" export bash --session-cache "$work/cache")
  eval "$patch"
  [[ $VALUE == "$1" && -z ${ORIGINAL+x} ]]
  # A replay must include enough context for a normal unload.
  cd "$work"
  eval "$("$direnv" export bash)"
  [[ -z ${VALUE+x} && $ORIGINAL == "$2" ]]
)
check first-restore restore
check first-restore restore
[[ $(cat "$work/count") == x ]]
export ORIGINAL=changed
check first-changed changed
[[ $(cat "$work/count") == xx ]]
cp -p input "$work/time"
echo second > input
touch -r "$work/time" input
check second-changed changed
"$direnv" reload
check second-changed changed
[[ $(cat "$work/count") == xxxx ]]
cp .envrc "$work/b/"
if (cd "$work/b"; DIRENV_SESSION_KEY="$key" "$direnv" export bash --session-cache "$work/cache" >/dev/null); then
  echo "An identical RC in a new directory was not blocked" >&2
  exit 1
fi
"$direnv" deny
patch=$(DIRENV_SESSION_KEY="$key" "$direnv" export bash --session-cache "$work/cache")
eval "$patch"
[[ -z ${VALUE+x} && $(cat "$work/count") == xxxx ]]
