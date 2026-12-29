# UseMine

Browse Markdown instructions for AI coding agents in public GitHub repositories.
Pick the files you want, install them in your project, and review changes as
their authors update them.

> **Development has ended.** This repository remains available for reference.
> The [Agent Skills standard](https://agentskills.io/specification) and
> [Skills CLI](https://github.com/vercel-labs/skills) now cover my original goal of
> sharing and reusing instructions across projects and AI clients.

## Install with Homebrew

```sh
brew install devahmedshendy/tap/usemine
usemine --version
```

To upgrade, run `brew update` followed by `brew upgrade usemine`.

## Install from source

With Go 1.27.5 or later, run the following from the root of this repository.

```sh
go install .
```

Make sure [Go’s install directory](https://go.dev/doc/tutorial/compile-install)
is on your `PATH`.

## Try it in a project

Open a terminal in the project where you want to use the instructions.

```sh
usemine search devahmedshendy/instructions
```

Use the arrow keys to preview files, **Space** to select or deselect them,
and **Enter** to install your selection. Press **Esc** to quit.

UseMine saves the files under `.usemine/<owner>/<repository>/`, preserving
their original folders. It records each file’s revision in `usemine.json`.
You choose how to use the files with your agent. UseMine does not activate
them automatically.

## Manage instructions

Run these commands from the same project directory.

- `usemine list` shows tracked instructions and flags missing files. It works offline.
- `usemine outdated` checks for changes on GitHub. Answer **y** at the prompt to
  review a diff, apply an update, restore a missing file, or remove an
  instruction that disappeared upstream.
- `usemine uninstall` lets you select instructions and confirm removal.
  For missing files, it removes only the tracking entries.

Updating or uninstalling a managed file can overwrite or delete local edits.
Keep any changes you want to maintain in your own source repository.

## License

[MIT](LICENSE)