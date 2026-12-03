# Test script for Bourne-shell extensions. Set TARGET_SHELL
# to the shell to be tested (bash, zsh, etc) before sourcing it.
if [[ -z "$TARGET_SHELL" ]]; then
  echo "TARGET_SHELL variable not set"
  exit 1
fi

set -e

cd "$(dirname "$0")"
TEST_DIR=$PWD
export XDG_CONFIG_HOME=${TEST_DIR}/config
export XDG_DATA_HOME=${TEST_DIR}/data
PATH=$(dirname "$TEST_DIR"):$PATH
export PATH

# Reset the direnv loading if any
export DIRENV_CONFIG=$PWD
unset DIRENV_BASH
unset DIRENV_DIR
unset DIRENV_FILE
unset DIRENV_WATCHES
unset DIRENV_DIFF

mkdir -p "${XDG_CONFIG_HOME}/direnv"
touch "${XDG_CONFIG_HOME}/direnv/direnvrc"

has() {
  type -P "$1" &>/dev/null
}

direnv_eval() {
  eval "$(direnv export "$TARGET_SHELL")"
}

test_start() {
  local isolated=false
  if [[ "$2" == "isolated" ]]; then
    isolated=true
  fi

  if [[ "$isolated" == false ]]; then
    cd "$TEST_DIR/scenarios/$1"
  else
    export DIRENV_TEST_DIR=$(mktemp -d)

    trap '[[ -n "$DIRENV_TEST_DIR" ]] && rm -r "$DIRENV_TEST_DIR"' EXIT
    cp -r "$TEST_DIR/scenarios/$1" "$DIRENV_TEST_DIR"
    cd "$DIRENV_TEST_DIR/$1"
  fi
  direnv allow
  if [[ "$DIRENV_DEBUG" == "1" ]]; then
    echo
  fi
  echo "## Testing $1 ##"
  if [[ "$DIRENV_DEBUG" == "1" ]]; then
    echo
  fi
}

test_stop() {
  rm -f "${XDG_CONFIG_HOME}/direnv/direnv.toml"
  cd /
  direnv_eval
  if [[ -n "$DIRENV_TEST_DIR" ]]; then
    trap - EXIT

    rm -r "$DIRENV_TEST_DIR"
    unset DIRENV_TEST_DIR
  fi
}

test_eq() {
  if [[ "$1" != "$2" ]]; then
    echo "FAILED: '$1' == '$2'"
    exit 1
  fi
}

test_neq() {
  if [[ "$1" == "$2" ]]; then
    echo "FAILED: '$1' != '$2'"
    exit 1
  fi
}

### RUN ###

direnv allow || true
direnv_eval

test_start base
  echo "Setting up"
  direnv_eval
  test_eq "$HELLO" "world"

  WATCHES=$DIRENV_WATCHES

  echo "Reloading (should be no-op)"
  direnv_eval
  test_eq "$WATCHES" "$DIRENV_WATCHES"

  sleep 1

  echo "Updating envrc and reloading (should reload)"
  touch .envrc
  direnv_eval
  test_neq "$WATCHES" "$DIRENV_WATCHES"

  echo "Leaving dir (should clear env set by dir's envrc)"
  cd ..
  direnv_eval
  echo "${HELLO}"
  test -z "${HELLO}"

  unset WATCHES
test_stop

test_start rm isolated
  direnv_eval
  test_eq "$HELLO" "world"

  echo "Removing .envrc (should unload)"
  mv .envrc .envrc.old
  direnv_eval
  test_eq "$HELLO" ""
test_stop

test_start disable
  export DIRENV_DISABLE=1
  direnv_eval
  test_eq "${HELLO-}" ""

  export DIRENV_DISABLE=0
  direnv_eval
  test_eq "$HELLO" "world"

  export DIRENV_DISABLE=1
  cd ..
  direnv_eval
  test_eq "$HELLO" "world"

  unset DIRENV_DISABLE
  direnv_eval
  test_eq "${HELLO-}" ""
test_stop

test_start inherit
  cp ../base/.envrc ../inherited/.envrc
  direnv_eval
  echo "HELLO should be world:" "$HELLO"

  sleep 1
  echo "export HELLO=goodbye" > ../inherited/.envrc
  direnv_eval
  test_eq "$HELLO" "goodbye"
test_stop

if has ruby; then
  test_start "ruby-layout"
    direnv_eval
    test_neq "$GEM_HOME" ""
  test_stop
fi

if has uv; then
  test_start "uv-layout"
    rm -rf .venv
    direnv_eval
    test -n "${VIRTUAL_ENV:-}"
    if [[ ":$PATH:" != *":${VIRTUAL_ENV}/bin:"* ]]; then
      echo "FAILED: VIRTUAL_ENV/bin not added to PATH"
      exit 1
    fi
  test_stop
fi

# Make sure directories with spaces are fine
test_start "space dir"
  direnv_eval
  test_eq "$SPACE_DIR" "true"
test_stop

test_start "child-env"
  direnv_eval
  test_eq "$PARENT_PRE" "1"
  test_eq "$CHILD" "1"
  test_eq "$PARENT_POST" "1"
  test -z "$REMOVE_ME"
test_stop

test_start "special-vars"
  export DIRENV_BASH=$(command -v bash)
  export DIRENV_CONFIG=foobar
  direnv_eval || true
  test -n "$DIRENV_BASH"
  test_eq "$DIRENV_CONFIG" "foobar"
  unset DIRENV_BASH
  unset DIRENV_CONFIG
test_stop

test_start "dump"
  direnv_eval
  test_eq "$LS_COLORS" "*.ogg=38;5;45:*.wav=38;5;45"
  test_eq "$THREE_BACKSLASHES" '\\\'
  test_eq "$LESSOPEN" "||/usr/bin/lesspipe.sh %s"
test_stop

test_start "empty-var"
  direnv_eval
  test_neq "${FOO-unset}" "unset"
  test_eq "${FOO}" ""
test_stop

test_start "empty-var-unset"
  export FOO=""
  direnv_eval
  test_eq "${FOO-unset}" "unset"
  unset FOO
test_stop

test_start "in-envrc"
  direnv_eval
  set +e
  ./test-in-envrc
  es=$?
  set -e
  test_eq "$es" "1"
test_stop

test_start "missing-file-source-env"
  direnv_eval
test_stop

test_start "symlink-changed"
  # when using a symlink, reload if the symlink changes, or if the
  # target file changes.
  ln -fs ./state-A ./symlink
  direnv_eval
  test_eq "${STATE}" "A"
  sleep 1

  ln -fs ./state-B ./symlink
  direnv_eval
  test_eq "${STATE}" "B"
test_stop

test_start "symlink-dir"
  # we can allow and deny the target
  direnv allow foo
  direnv deny foo
  # we can allow and deny the symlink
  direnv allow bar
  direnv deny bar
test_stop

test_start "utf-8"
  direnv_eval
  test_eq "${UTFSTUFF}" "♀♂"
test_stop

test_start "failure"
  # Test that DIRENV_DIFF and DIRENV_WATCHES are set even after a failure.
  #
  # This is needed so that direnv doesn't go into a loop when the loading
  # fails.
  test_eq "${DIRENV_DIFF:-}" ""
  test_eq "${DIRENV_WATCHES:-}" ""

  if direnv export "$TARGET_SHELL" >/dev/null 2>&1; then
    echo "a failing .envrc must make direnv export fail"
    false
  fi

  direnv_eval

  test_neq "${DIRENV_DIFF:-}" ""
  test_neq "${DIRENV_WATCHES:-}" ""
test_stop

echo "## Testing unloading message ##"
unload_dir=$(mktemp -d)
cd "$unload_dir"
echo "export UNLOAD_TEST=1" >.envrc
direnv deny
direnv_eval
cd /
test_eq "$(direnv export "$TARGET_SHELL" 2>&1 >/dev/null | grep -c unloading)" "0"
direnv_eval
cd "$unload_dir"
direnv allow
direnv_eval
test_eq "$UNLOAD_TEST" "1"
echo "export UNLOAD_TEST=2" >.envrc
cd /
test_eq "$(direnv export "$TARGET_SHELL" 2>&1 >/dev/null | grep -c unloading)" "1"
direnv_eval
test_eq "${UNLOAD_TEST:-}" ""
rm -rf "$unload_dir"

test_start "watch-dir"
    echo "No watches by default"
    test_eq "${DIRENV_WATCHES}" "${WATCHES}"

    direnv_eval

    if ! direnv watch-print | grep -q "testdir"; then
        echo "FAILED: testdir added to watches"
        exit 1
    fi

    if ! direnv show_dump "${DIRENV_WATCHES}" | grep -q "testfile"; then
        echo "FAILED: testfile not added to DIRENV_WATCHES"
        exit 1
    fi

    echo "After eval, watches have changed"
    test_neq "${DIRENV_WATCHES}" "${WATCHES}"
test_stop

test_start "load-envrc-before-env"
  direnv_eval
  test_eq "${HELLO}" "bar"
test_stop

test_start "load-env"
  echo "[global]
load_dotenv = true" > "${XDG_CONFIG_HOME}/direnv/direnv.toml"
  direnv allow
  direnv_eval
  test_eq "${HELLO}" "world"
test_stop

test_start "async"
  async_eval() {
    eval "$(direnv export "$TARGET_SHELL" --async=$$)"
  }
  export XDG_CACHE_HOME=$(mktemp -d)
  echo "[global]
async = true
async_timeout = \"0s\"" > "${XDG_CONFIG_HOME}/direnv/direnv.toml"

  echo "A zero async_timeout loads in the background"
  async_eval
  test_neq "${DIRENV_LOADING:-}" ""
  test_eq "${ASYNC:-}" ""

  echo "Prompts during the load change nothing"
  async_eval
  test_neq "${DIRENV_LOADING:-}" ""
  test_eq "${ASYNC:-}" ""

  echo "A shell that inherits the load leaves it to the shell that owns it"
  (
    cd /
    eval "$(direnv export "$TARGET_SHELL" --async=inheritor)"
    test_eq "${DIRENV_LOADING:-}" ""
  )
  test_neq "$(ls "${XDG_CACHE_HOME}/direnv/async")" ""

  echo "An export without --async loads in the foreground"
  (
    direnv_eval
    test_eq "${ASYNC:-}" "1"
    test_eq "${DIRENV_LOADING:-}" ""
  )

  echo "A shell that inherits the load applies it too"
  direnv async-wait
  (
    eval "$(direnv export "$TARGET_SHELL" --async=inheritor)"
    test_eq "${DIRENV_LOADING:-}" ""
    test_eq "${ASYNC:-}" "1"
  )
  test_neq "$(ls "${XDG_CACHE_HOME}/direnv/async")" ""

  echo "The first prompt after the load applies it"
  async_eval
  test_eq "${DIRENV_LOADING:-}" ""
  test_eq "${ASYNC:-}" "1"
  test_neq "${DIRENV_DIFF:-}" ""
  test_eq "$(ls "${XDG_CACHE_HOME}/direnv/async")" ""

  echo "A reload keeps the environment until it finishes"
  sleep 1
  touch .envrc
  async_eval
  test_neq "${DIRENV_LOADING:-}" ""
  test_eq "${ASYNC:-}" "1"

  echo "Leaving the directory cancels the load and unloads"
  cd /
  async_eval
  test_eq "${DIRENV_LOADING:-}" ""
  test_eq "${ASYNC:-}" ""
  test_eq "$(ls "${XDG_CACHE_HOME}/direnv/async")" ""

  echo "A load that finishes within async_timeout is applied at once"
  echo "[global]
async = true
async_timeout = \"30s\"" > "${XDG_CONFIG_HOME}/direnv/direnv.toml"
  cd "$TEST_DIR/scenarios/async"
  async_eval
  test_eq "${DIRENV_LOADING:-}" ""
  test_eq "${ASYNC:-}" "1"

  rm -r "$XDG_CACHE_HOME"
  unset XDG_CACHE_HOME
  unset -f async_eval
test_stop

test_start "skip-env"
  direnv_eval
  test -z "${SKIPPED}"
test_stop

if has python; then
  test_start "python-layout"
    rm -rf .direnv

    direnv_eval
    test -n "${VIRTUAL_ENV:-}"

    if [[ ":$PATH:" != *":${VIRTUAL_ENV}/bin:"* ]]; then
      echo "FAILED: VIRTUAL_ENV/bin not added to PATH"
      exit 1
    fi

    if [[ ! -f .direnv/CACHEDIR.TAG ]]; then
      echo "the layout dir should contain that file to filter that folder out of backups"
      exit 1
    fi
  test_stop

  test_start "python-custom-virtual-env"
    direnv_eval
    test "${VIRTUAL_ENV:-}" -ef ./foo

    if [[ ":$PATH:" != *":${PWD}/foo/bin:"* ]]; then
      echo "FAILED: VIRTUAL_ENV/bin not added to PATH"
      exit 1
    fi
  test_stop
fi

test_start "deleted-envrc"
  direnv_eval
  test_eq "$HELLO" "world"

  echo "Deleting .envrc (env should be unloaded on next eval)"
  cp .envrc .envrc.bak
  rm .envrc
  direnv_eval
  test -z "${HELLO}"

  mv .envrc.bak .envrc
test_stop

test_start "aliases"
  direnv deny
  # check that allow/deny aliases work
  direnv permit   && direnv_eval && test -n "${HELLO}"
  direnv block    && direnv_eval && test -z "${HELLO}"
  direnv grant    && direnv_eval && test -n "${HELLO}"
  direnv revoke   && direnv_eval && test -z "${HELLO}"
  direnv grant    && direnv_eval && test -n "${HELLO}"
  direnv disallow && direnv_eval && test -z "${HELLO}"
test_stop

# Make sure that the direnv process is not kept alive by process forks spawned
# by .envrc
test_start "process-fork"
  direnv_eval &
  DIRENV_PID=$!
  sleep 1
  if kill -0 "$DIRENV_PID" 2>/dev/null; then
    kill -9 "$DIRENV_PID"
    false
  fi
  unset DIRENV_PID
test_stop

test_start "big-var"
  direnv_eval
  test_eq "${#BIG}" 70000
test_stop

# shellcheck disable=SC2016
test_start '$test'
  direnv_eval
  [[ $FOO = bar ]]
test_stop

# Make sure that directories with names that can end up creating paths like
# \b or \r are not broken (Windows specific issue).
test_start 'special-characters/backspace/return'
  direnv_eval
  test_eq "${HI}" "there"
test_stop

# Context: foo/bar is a symlink to ../baz. foo/ contains and .envrc file
# BUG: foo/bar is resolved in the .envrc execution context and so can't find
#      the .envrc file.
#
# Apparently, the CHDIR syscall does that so I don't know how to work around
# the issue.
#
# test_start "symlink-bug"
#   cd foo/bar
#   direnv_eval
# test_stop

# Pending: test that the mtime is looked on the original file
# test_start "utils"
#   LINK_TIME=`direnv file-mtime link-to-somefile`
#   touch somefile
#   NEW_LINK_TIME=`direnv file-mtime link-to-somefile`
#   test "$LINK_TIME" = "$NEW_LINK_TIME"
# test_stop

test_start "require-allowed"
  # First, deny to start fresh
  direnv deny
  unset REQUIRE_ALLOWED_TEST
  unset DIRENV_REQUIRED

  echo "Test 1: First allow permits .envrc but not required files"
  direnv allow
  direnv_eval
  # REQUIRE_ALLOWED_TEST should NOT be set because required files aren't approved yet
  test -z "${REQUIRE_ALLOWED_TEST:-}"
  # DIRENV_REQUIRED should be set with the files needing approval
  test -n "${DIRENV_REQUIRED:-}"

  echo "Test 2: Second allow approves required files"
  direnv allow
  direnv_eval
  test_eq "$REQUIRE_ALLOWED_TEST" "success"

  echo "Test 3: Modifying a required file triggers re-approval"
  sleep 1
  # Save original content
  ORIG_CONTENT=$(cat config.toml)
  # Modify the file
  echo "modified = true" >> config.toml
  direnv_eval
  # After modifying a required file, REQUIRE_ALLOWED_TEST should be unset
  # because the file needs re-approval
  test -z "${REQUIRE_ALLOWED_TEST:-}"

  echo "Test 4: Re-allowing after modification works"
  direnv allow
  direnv_eval
  test_eq "$REQUIRE_ALLOWED_TEST" "success"

  # Restore original content for future test runs
  echo "$ORIG_CONTENT" > config.toml
  direnv allow
test_stop
