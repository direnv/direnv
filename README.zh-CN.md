[English](README.md) | 简体中文

direnv -- 让你的 .profile 不再杂乱
=================================

[![使用 Nix 构建](https://builtwithnix.org/badge.svg)](https://builtwithnix.org)
[![打包状态](https://repology.org/badge/tiny-repos/direnv.svg)](https://repology.org/project/direnv/versions)
[![最新打包版本](https://repology.org/badge/latest-versions/direnv.svg)](https://repology.org/project/direnv/versions)
[![Matrix 支持房间](https://img.shields.io/matrix/direnv:numtide.com.svg?label=%23direnv%3Anumtide.com&logo=matrix&server_fqdn=matrix.numtide.com)](https://matrix.to/#/#direnv:numtide.com)

`direnv` 是 shell 的一个扩展。它为现有 shell 增加了一项新功能：根据当前目录加载和卸载环境变量。

## 使用场景

* 加载 [12factor 应用](https://12factor.net/) 的环境变量
* 为每个项目创建隔离的开发环境
* 加载部署所需的密钥

## 工作原理

在每次显示提示符之前，direnv 会检查当前目录及其父目录中是否存在 `.envrc` 文件（以及[可选的](man/direnv.toml.1.md#codeloaddotenvcode) `.env` 文件）。如果文件存在（且已授权），它会被加载到一个 **bash** 子 shell 中，所有导出的变量随后由 direnv 捕获，并提供给当前 shell 使用。

它支持 bash、zsh、tcsh 和 fish 等所有常见 shell 的 hook。这样就能使用项目专属的环境变量，而不会弄乱 `~/.profile` 文件。

由于 direnv 被编译为单个静态可执行文件，它的速度足够快，在每次提示符出现时几乎察觉不到。它还与语言无关，可用于构建类似 rbenv、pyenv 和 phpenv 的解决方案。

## 入门

### 前置条件

* 类 Unix 操作系统（macOS、Linux 等）
* 受支持的 shell（bash、zsh、tcsh、fish、elvish、powershell、murex、nushell）

### 基本安装

1. 大多数发行版已经打包了 direnv。详情请参阅[安装文档](docs/installation.md)。
2. [将 direnv hook 到你的 shell](docs/hook.md)。

现在重启你的 shell。

### 快速演示

安装 direnv 后，可以在你的 shell 中跟着操作。

```shell
# 为演示创建一个新文件夹。
$ mkdir ~/my-project
$ cd ~/my-project

# 显示 FOO 环境变量尚未加载。
$ echo ${FOO-nope}
nope

# 创建一个新的 .envrc。该文件是即将由 direnv 加载的 bash 代码。
$ echo export FOO=foo > .envrc
.envrc is not allowed

# 安全机制不允许加载 .envrc。既然我们信任它，就允许它执行。
$ direnv allow .
direnv: reloading
direnv: loading .envrc
direnv export: +FOO

# 显示 FOO 环境变量已加载。
$ echo ${FOO-nope}
foo

# 退出项目
$ cd ..
direnv: unloading

# 现在 FOO 再次被取消设置
$ echo ${FOO-nope}
nope
```

一些 stdlib 函数会将文件存储在 `.direnv/` 中。请将 `.direnv/` 添加到你的 `.gitignore`。对于不提交的本地覆盖配置，请在 `.envrc` 中放入 `source_env_if_exists .envrc.local`，同时忽略 `.envrc.local`。

### 标准库（stdlib）

手动导出变量有些重复，因此 direnv 提供了一组实用函数，可在 `.envrc` 文件的上下文中使用。

例如，`PATH_add` 函数用于展开路径并将其前置到 $PATH 环境变量中。你可以写 `PATH_add bin`，而不必写 `export PATH=$PWD/bin:$PATH`。它更简短，也避免了一个常见错误：`$PATH=bin`。

要查看所有可用函数的文档，请查看 [direnv-stdlib(1) 手册页](man/direnv-stdlib.1.md)。

也可以通过创建 `~/.config/direnv/direnvrc` 或 `~/.config/direnv/lib/*.sh` 中的 bash 文件来创建自己的扩展。该文件会在你的 `.envrc` 之前加载，因此可以为 direnv 添加自己的扩展。

注意，`.env` 文件不支持此功能。如果需要两者共存，可以使用 `.envrc` 来利用标准库，并在末尾追加 `dotenv`，以指示 direnv 接下来也读取 `.env` 文件。

## 文档

* [安装 direnv](docs/installation.md)
* [Hook 到你的 shell](docs/hook.md)
* [为 direnv 开发](docs/development.md)
* [使用 direnv 和 ruby-install 管理 Ruby](docs/ruby.md)
* [在 GitHub Actions 中使用 direnv](docs/github-actions.md)
* [社区 Wiki](https://github.com/direnv/direnv/wiki)

请务必看看 wiki！它包含各种有用信息，例如常见配方、编辑器集成、技巧和提示。

### 手册页

* [direnv(1) 手册页](man/direnv.1.md)
* [direnv-fetchurl(1) 手册页](man/direnv-fetchurl.1.md)
* [direnv-stdlib(1) 手册页](man/direnv-stdlib.1.md)
* [direnv.toml(1) 手册页](man/direnv.toml.1.md)

### 常见问题

根据 GitHub issue 的互动，以下是用户最常感到困惑的几点：

1. direnv 有一个标准函数库，是我多年来积累的实用工具集合。你可以在这里找到它：https://github.com/direnv/direnv/blob/master/stdlib.sh

2. 可以通过将 bash 文件添加到 `~/.config/direnv/direnvrc` 来用你自己的函数集合覆盖标准库。该文件会被加载，其内容可供任何 `.envrc` 文件使用。

3. direnv 不会将 `.envrc` 加载到当前 shell 中。它会创建一个新的 bash 子进程来加载标准库、direnvrc 和 `.envrc`，只将环境变量的差异导出回原始 shell。这使 direnv 能够准确记录环境变化，并兼容各种 shell。这也意味着目前别名和函数无法被导出。

### 翻译

direnv 文档还提供以下其他语言版本：

* [English](README.md)
* [日本語 (Japanese)](https://gemmaro.github.io/direnv/)
* **简体中文 (Chinese)**

## 贡献

欢迎提交 bug 报告、贡献和 fork。所有 bug 或其他形式的讨论都在 http://github.com/direnv/direnv/issues 进行。

或者来 [Matrix](https://matrix.to/#/#direnv:numtide.com) 聊聊天。如果你提问，请务必多停留一会儿，因为并非所有人都全天在线。

### 测试

要运行我们的测试，请使用以下命令：（你可能需要安装 [homebrew](https://brew.sh/)）

```
brew bundle
make test
```

## 互补项目

以下是你使用 direnv 时可能想要了解的项目列表。

* [starship](https://starship.rs/) - 跨 shell 的提示符。
* [Nix 集成项目](https://github.com/direnv/direnv/wiki/Nix) - 从各种项目中挑选一个，它们对 Direnv 内置的 `use_nix` 实现进行了改进。

## 相关项目

以下是同一设计领域中的其他项目。欢迎提交新的项目。

* [Environment Modules](http://modules.sourceforge.net/) - 最古老（这是好事）的环境加载系统之一
* [autoenv](https://github.com/hyperupcall/autoenv) - 较老、流行且轻量。
* [zsh-autoenv](https://github.com/Tarrasch/zsh-autoenv) - 功能丰富的 autoenv 与 [smartcd](https://github.com/cxreg/smartcd) 结合体：进入/离开事件、嵌套、暂存（仅限 Zsh）。
* [asdf](https://github.com/asdf-vm/asdf) - 纯 bash 方案，带有插件系统。[asdf-direnv](https://github.com/asdf-community/asdf-direnv) 插件允许在 direnv 中使用 asdf 管理的工具。
* [ondir](https://github.com/alecthomas/ondir) - OnDir 是一个用于自动化特定目录任务的小程序
* [shadowenv](https://shopify.github.io/shadowenv/) - 使用 s-expression 格式定义应执行的环境变更
* [quickenv](https://github.com/untitaker/quickenv) - 另一种 `.envrc` 文件加载器，不 hook 到你的 shell，优先考虑速度而非便利性。
* [mise](https://github.com/jdx/mise) - 将 direnv、make 和 asdf 合而为一的工具。

## 商业支持

需要帮助或定制？

联系 Numtide 获取报价。我们让企业与开源项目合作变得轻松：<https://numtide.com/contact>

## 版权

[MIT 许可证](LICENSE) - 版权所有 (C) 2019 @zimbatm 和[贡献者](https://github.com/direnv/direnv/graphs/contributors)
