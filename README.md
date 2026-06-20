# git-local-files

English · [日本語](README.ja.md)

`git-local-files` keeps environment-dependent local files out of git, while making them easy
to restore after a clone, copy, or `git worktree add`.

It is for files such as `.env.local`, `.config.local`, `.key`, and other per-machine or
secret local files that should not be committed.

## What it does

- Tracks which local files belong to a repository.
- Keeps the real contents in a store outside the working tree.
- Encrypts stored file contents by default.
- Restores files into a new clone, copied working tree, or new git worktree with `apply`.
- Runs as a single CLI binary. There is no daemon or server.

This is personal, per-repository sync. It is not team secret distribution. Commit
non-secret templates such as `*.example` files to git as usual.

## Quick start

```sh
# 1. Initialize in a git repository. Identity comes from the `origin` remote.
#    A repo with no usable remote has no portable identity — name it explicitly:
#      git local-files init --name my-project
git local-files init

# 2. Register local files.
git local-files add .env.local .config.local .key

# 3. Save their current contents to the store.
git local-files save

# Later, after a clone / copy / git worktree add:
git local-files init
git local-files apply
```

`init` must be run inside a git repository. Identity is derived from the `origin` remote;
if there is no remote (or it is a local-path / `file://` remote), pass `--name <id>` once —
it is cached in `.glf`, so later commands need no flag.

## Model

There are only two places:

- **Working tree**: your git checkout. Files are plaintext here.
- **Store**: the git-local-files copy outside the working tree. File contents are encrypted
  by default.

```text
working tree -- save --> store
working tree <-- apply -- store
```

There is no separate remote layer, so there is no push or pull. Use a store path that
survives the workflow you care about: local disk, a mounted NAS path, or a future remote
backend.

## Install

Build from source with Go 1.25+:

```sh
git clone git@github.com:o3co/git-local-files.git
cd git-local-files
go install .
```

Because the binary is named `git-local-files`, git can run it as:

```sh
git local-files <command>
```

It can also be run directly as `git-local-files <command>`.

## Commands

```text
init                                   set up project identity, git integration, and settings
     [--name ID] [--store URL] [--plain]
add  <file>...                         register files and copy them to the store
rm   <file>... [--purge]               unregister files; --purge also deletes working-tree files
save  [project]                        copy working-tree contents to the store
apply [project] [--force]              restore store contents into the working tree
clean [project] [--store URL] [--yes]  delete stored data
list  [--store URL]                    show projects, files, and status
```

Exit codes:

- `0`: ok
- `2`: usage or conflict
- `3`: missing store or project
- `4`: store backend or crypto error
- `1`: other error

## Encryption

Stored file contents are encrypted by default. Use `init --plain` only when a project should
store contents without encryption.

- KDF: PBKDF2-HMAC-SHA256, 600k iterations, random 16-byte salt
- Cipher: AES-256-GCM with a random nonce
- Key source: `GLF_KEY`, or an interactive no-echo prompt

The passphrase is never written to config or the store. The manifest stays cleartext because
it contains only file names, modes, and settings; file contents are the encrypted part.

## Store backends

| URL | Status |
| --- | --- |
| local directory | implemented |
| `file:///abs/path` | implemented |
| `ssh://user@host/path` | planned |
| `s3://bucket/prefix` | planned |

Backend authentication is delegated to ambient credentials the backend already resolves
(`AWS_PROFILE` / `~/.aws` for S3, `~/.ssh/config` for SSH). glf records nothing about
credentials.

## More

See [SPEC.md](SPEC.md) for the full design: project identity, store layout,
`init`-against-existing-store behavior, and security details.

## License

[Apache License 2.0](LICENSE) - Copyright 2026 1o1 Co. Ltd.
