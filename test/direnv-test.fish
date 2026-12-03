#!/usr/bin/env fish
function test_eq --argument-names a b
    if not test (count $argv) = 2
        echo "Error: " (count $argv) " arguments passed to `eq`: $argv"
        exit 1
    end

    if not test $a = $b
        printf "Error:\n - expected: %s\n -      got: %s\n" "$a" "$b"
        exit 1
    end
end

function test_neq --argument-names a b
    if not test (count $argv) = 2
        echo "Error: " (count $argv) " arguments passed to `neq`: $argv"
        exit 1
    end

    if test $a = $b
        printf "Error:\n - expected: %s\n -      got: %s\n" "$a" "$b"
        exit 1
    end
end

function has
    type -q $argv[1]
end

cd (dirname (status -f))
set TEST_DIR $PWD
set XDG_CONFIG_HOME $TEST_DIR/config
set XDG_DATA_HOME $TEST_DIR/data
set -gx PATH (dirname $TEST_DIR) $PATH

# Reset the direnv loading if any
set -x DIRENV_CONFIG $PWD
set -e DIRENV_BASH
set -e DIRENV_DIR
set -e DIRENV_FILE
set -e DIRENV_WATCHES
set -e DIRENV_DIFF

# Source the hook to get __direnv_update_fish_complete_path and other functions
direnv hook fish | source

function direnv_eval
    #direnv export fish # for debugging
    direnv export fish | source
    __direnv_update_fish_complete_path
end

function test_start -a name
    cd "$TEST_DIR/scenarios/$name"
    direnv allow
    echo "## Testing $name ##"
end

function test_stop
    cd /
    direnv_eval
end

### RUN ###

direnv allow
direnv_eval

test_start base
begin
    echo "Setting up"
    direnv_eval
    test_eq "$HELLO" world

    set WATCHES $DIRENV_WATCHES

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
    echo $HELLO
    test -z "$HELLO" || exit 1

    set -e WATCHES
end
test_stop

test_start inherit
begin
    cp ../base/.envrc ../inherited/.envrc
    direnv_eval
    echo "HELLO should be world:" "$HELLO"

    sleep 1
    echo "export HELLO=goodbye" >../inherited/.envrc
    direnv_eval
    test_eq "$HELLO" goodbye
end
test_stop

if has ruby
    test_start ruby-layout
    begin
        direnv_eval
        test_neq "$GEM_HOME" ""
    end
    test_stop
end

# Make sure directories with spaces are fine
test_start "space dir"
begin
    direnv_eval
    test_eq "$SPACE_DIR" true
end
test_stop

test_start child-env
begin
    direnv_eval
    test_eq "$PARENT_PRE" 1
    test_eq "$CHILD" 1
    test_eq "$PARENT_POST" 1
    test -z "$REMOVE_ME" || exit 1
end
test_stop

test_start special-vars
begin
    set -x DIRENV_BASH (command -s bash)
    set -x DIRENV_CONFIG foobar
    direnv_eval || true
    test -n "$DIRENV_BASH" || exit 1
    test_eq "$DIRENV_CONFIG" foobar
    set -e DIRENV_BASH
    set -e DIRENV_CONFIG
end
test_stop

test_start dump
begin
    set -e LS_COLORS
    direnv_eval
    test_eq "$LS_COLORS" "*.ogg=38;5;45:*.wav=38;5;45"
    test_eq "$LESSOPEN" "||/usr/bin/lesspipe.sh %s"
    test_eq "$THREE_BACKSLASHES" "\\\\\\"
end
test_stop

test_start empty-var
begin
    direnv_eval
    set -q FOO || exit 1
    test_eq "$FOO" ""
end
test_stop

test_start empty-var-unset
begin
    set -x FOO ""
    direnv_eval
    set -q FOO && exit 1
    set -e FOO
end
test_stop

test_start async
begin
    set -lx DIRENV_CONFIG (mktemp -d)
    set -lx XDG_CACHE_HOME (mktemp -d)
    printf '[global]\nasync = true\nasync_timeout = "0s"\n' >$DIRENV_CONFIG/direnv.toml

    echo "A zero async_timeout loads in the background"
    direnv export fish --async | source
    set -q DIRENV_LOADING || exit 1
    set -q ASYNC && exit 1

    echo "The first prompt after the load applies it"
    direnv async-wait
    direnv export fish --async | source
    set -q DIRENV_LOADING && exit 1
    test_eq "$ASYNC" 1

    rm -r $DIRENV_CONFIG $XDG_CACHE_HOME
end
test_stop

test_start in-envrc
begin
    direnv_eval
    ./test-in-envrc
    test_eq $status 1
end
test_stop

test_start missing-file-source-env
begin
    direnv_eval
end
test_stop

test_start symlink-changed
begin
    # when using a symlink, reload if the symlink changes, or if the
    # target file changes.
    ln -fs ./state-A ./symlink
    direnv_eval
    test_eq "$STATE" A
    sleep 1

    ln -fs ./state-B ./symlink
    direnv_eval
    test_eq "$STATE" B
end
test_stop

# Currently broken
# test_start utf-8
# begin
#     direnv_eval
#     test_eq "$UTFSTUFF" "♀♂"
# end
# test_stop

test_start failure
begin
    # Test that DIRENV_DIFF and DIRENV_WATCHES are set even after a failure.
    #
    # This is needed so that direnv doesn't go into a loop when the loading
    # fails.

    test_eq "$DIRENV_DIFF" ""
    test_eq "$DIRENV_WATCHES" ""

    direnv_eval

    test_neq "$DIRENV_DIFF" ""
    test_neq "$DIRENV_WATCHES" ""

end
test_stop

test_start watch-dir
begin
    echo "No watches by default"
    test_eq "$DIRENV_WATCHES" "$WATCHES"

    direnv_eval

    if ! direnv show_dump $DIRENV_WATCHES | grep -q testfile
        echo "FAILED: testfile not added to DIRENV_WATCHES"
        exit 1
    end

    echo "After eval, watches have changed"
    test_neq "$DIRENV_WATCHES" "$WATCHES"
end
test_stop

test_start fish-completions
begin
    set -l completions_dir "$TEST_DIR/scenarios/fish-completions/data/fish/vendor_completions.d"

    echo "Verify completion path doesn't have our dir yet"
    if contains -- $completions_dir $fish_complete_path
        echo "FAILED: completions_dir already in fish_complete_path before direnv_eval"
        exit 1
    end

    direnv_eval

    echo "Verify completion path was added"
    if not contains -- $completions_dir $fish_complete_path
        echo "FAILED: completions_dir not added to fish_complete_path after direnv_eval"
        exit 1
    end

    echo "Verify a second eval does not touch fish_complete_path"
    set -g __fcp_writes 0
    function __count_fcp_writes --on-variable fish_complete_path
        set -g __fcp_writes (math $__fcp_writes + 1)
    end
    direnv_eval
    functions --erase __count_fcp_writes
    test_eq 0 $__fcp_writes
end
test_stop

# Verify cleanup after leaving
set -l completions_dir "$TEST_DIR/scenarios/fish-completions/data/fish/vendor_completions.d"
if contains -- $completions_dir $fish_complete_path
    echo "FAILED: completions_dir still in fish_complete_path after leaving"
    exit 1
end
echo "## fish-completions cleanup verified ##"

echo "## Testing fish-completions trailing slash ##"
begin
    set -l data_dir "$TEST_DIR/scenarios/fish-completions/data"
    set -l completions_dir "$data_dir/fish/vendor_completions.d"
    set -l saved_xdg $XDG_DATA_DIRS
    set -l saved_fcp $fish_complete_path

    set -g fish_complete_path $fish_complete_path $completions_dir
    set -gx XDG_DATA_DIRS "$data_dir/"
    set -l before $fish_complete_path
    __direnv_update_fish_complete_path
    __direnv_update_fish_complete_path

    if string match -q -- '*//*' $fish_complete_path
        echo "FAILED: double slash in fish_complete_path: $fish_complete_path"
        exit 1
    end
    test_eq 1 (count (string match -- $completions_dir $fish_complete_path))
    test_eq "$before" "$fish_complete_path"

    set -gx XDG_DATA_DIRS $saved_xdg
    set -g fish_complete_path $saved_fcp
end
