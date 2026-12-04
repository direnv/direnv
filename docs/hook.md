# Setup

For direnv to work properly it needs to be hooked into the shell. Each shell
has its own extension mechanism.

Once the hook is configured, restart your shell for direnv to be activated.

## BASH

Add the following line at the end of the `~/.bashrc` file:

```sh
eval "$(direnv hook bash)"
```

Make sure it appears even after rvm, git-prompt and other shell extensions
that manipulate the prompt.

## ZSH

Add the following line at the end of the `~/.zshrc` file:

```sh
eval "$(direnv hook zsh)"
```

## Oh my zsh

Oh my zsh has [a core plugin with direnv](https://github.com/ohmyzsh/ohmyzsh/tree/master/plugins/direnv) support.

Add direnv to the plugins array in your zshrc file:

```sh
plugins=(... direnv)
```

## FISH

Add the following line at the end of the `~/.config/fish/config.fish` file:

```fish
direnv hook fish | source
```

Fish supports 3 modes you can set with the global environment variable `direnv_fish_mode`:

```fish
set -g direnv_fish_mode eval_on_arrow    # trigger direnv at prompt, and on every arrow-based directory change (default)
set -g direnv_fish_mode eval_after_arrow # trigger direnv at prompt, and only after arrow-based directory changes before executing command
set -g direnv_fish_mode disable_arrow    # trigger direnv at prompt only, this is similar functionality to the original behavior
```

## TCSH

Add the following line at the end of the `~/.cshrc` file:

```sh
eval `direnv hook tcsh`
```

## Elvish (0.12+)

Run:

```
~> mkdir -p ~/.config/elvish/lib
~> direnv hook elvish > ~/.config/elvish/lib/direnv.elv
```

and add the following line to your `~/.config/elvish/rc.elv` file:

```
use direnv
```

## Nushell

The following `config.nu` snippet, requiring Nushell 0.104 or later, shows how to
configure a hook that runs when the current working directory changes. On the
first prompt, it also reloads an inherited direnv environment so assignments
in `env.nu` do not override values from the project's `.envrc`. This requires a
version of direnv that supports `export --force`:

```nushell
use std/config *

# Initialize the PWD hook as an empty list if it doesn't exist
$env.config.hooks.env_change.PWD = $env.config.hooks.env_change.PWD? | default []

$env.config.hooks.env_change.PWD ++= [{|before, _after|
  if (which direnv | is-empty) {
    # If direnv isn't installed, do nothing
    return
  }

  let flags = if $before == null and ($env.DIRENV_DIFF? | is-not-empty) {
    ["--force"]
  } else {
    []
  }
  direnv export json ...$flags | from json | default {} | load-env
  # If direnv changes the PATH, it will become a string and we need to re-convert it to a list
  $env.PATH = do (env-conversions).path.from_string $env.PATH
}]
```

> **Note**
> you can follow the official [cookbook example](https://www.nushell.sh/cookbook/direnv.html)
> for the always up-to-date version of the hook above.

## PowerShell

Add the following line to your `$PROFILE`:

```powershell
Invoke-Expression "$(direnv hook pwsh)"
```

## Murex

Add the following line to your `~/.murex_profile` file:

```sh
direnv hook murex -> source
```
