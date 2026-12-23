# Neru documentation

New to Neru? Read **Start here** in order. Each guide covers one task. The
concepts pages explain how Neru works. The reference lists all options and
commands for lookup.

## Start here

- [Installation](guide/installation.md): install, update and remove Neru.
- [Getting started](guide/getting-started.md): start the daemon, grant
  permissions and bind your first hotkey.
- [Using Neru](guide/using-neru.md): a ten-minute tour of each mode.

## Guides

- [Configuring Neru](guide/configuring.md): where the config lives and how to
  apply changes.
- [Recipes](guide/recipes.md): ready-to-copy configs for common goals.
- [Scripting](guide/scripting.md): drive Neru from scripts and other hotkey
  tools, with hooks, the event stream, queries and targets you supply.
- [Build on Neru](guide/integrations.md): which interface to use for a status
  bar, a launcher, voice control or a Go program.

## Linux

- [Linux setup](guide/linux.md): libraries, permissions and the login service.
- [Linux desktops](guide/linux-desktops.md): notes for KDE Plasma, COSMIC,
  wlroots compositors, GNOME and X11.

## Concepts

- [How bindings work](concepts/bindings.md): what a binding can run, and which
  one handles a key.
- [Glossary](concepts/glossary.md): the words these docs use.

## Reference

- [Configuration](reference/configuration.md): every option in `config.toml`.
- [CLI](reference/cli.md): every `neru` command and flag.
- [IPC protocol](reference/ipc.md): the JSON format the CLI and daemon speak,
  its versioning, JSON schemas and the Go client.
- [Platform support](reference/platform-support.md): what works on macOS,
  Linux and Windows.

## Help

- [Troubleshooting](guide/troubleshooting.md): symptoms, causes and fixes.

## Project

- [Roadmap](project/roadmap.md): what comes next.
- [Community projects](project/community-projects.md): tools and setups built
  with Neru.
- [Community configurations](project/showcases.md): setups shared by users.
- [Changelog](../CHANGELOG.md): what changed in each release.

## Contributing

These stay on GitHub. Start with [CONTRIBUTING.md](../CONTRIBUTING.md).

- [Development](contributing/development.md): set up, build, test and debug.
- [Architecture](contributing/architecture.md): how Neru is put together.
- [Platform porting](contributing/porting.md): where platform code goes, and
  which doc holds which fact.
- [Platform internals](contributing/platform-internals.md): how each platform
  implements each capability.
- [Objective-C style](contributing/objective-c.md): conventions for the macOS
  bridge.
- [Decision records](adr/): why the larger design choices went the way they
  did.
