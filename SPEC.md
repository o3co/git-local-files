# `git-local-files` — local environment-file manager

A small, multi-platform, single-binary CLI that keeps **environment-dependent local
files** (`.env.local`, `.config.local`, `.key`, `.xxx`, …) out of git while making them
trivial to recreate every time you re-clone or duplicate a working directory.

The git repository receives **nothing secret**. Real file contents live in a **store**
outside the working tree, whose location is configurable (a local directory by default, or
a NAS path / SSH / S3 backend). Stored file contents are encrypted at rest by default.

There is **no daemon / no server**. The store is just a place the binary reads and writes —
a directory, not a service. Pointing the store at `s3://…` does not add a process; it only
changes *where* the bytes land.

---

## Model

Everything in this tool moves between exactly two places:

- **A — the working tree.** Your git working directory; where the app actually reads
  `.env.local` etc. Always present, always plaintext.
- **B — the store.** The glf-side copy. Its *backend* is configurable: a local directory
  (default), a NAS mount, `ssh://…`, or `s3://…`. File contents are encrypted at rest unless
  the project is `--plain`.

```text
A (working tree)  ⇄  save: A→B  /  apply: B→A  ⇄  B (store; backend = local dir | NAS path | ssh:// | s3://)
```

That is the whole data flow. **`save` copies A→B; `apply` copies B→A.** There is no separate
"remote" tier and therefore no push/pull — a remote backend is just *where B lives*.

---

## Why this shape

The pain is small and concrete: your env-dependent local files are git-ignored, so **every
re-clone or working-tree duplication makes you recreate them by hand**. This tool removes
that chore.

- **Same machine, re-clone/duplicate** → B defaults to a plain local directory, so `apply`
  puts your files back. No network, no setup.
- **Another machine / disaster recovery** → point B at a backend that outlives the machine
  (`--store ssh://…` or `s3://…`); `apply` materializes A from it. (Those backends require
  the network; the local default does not.)
- **Encryption is on by default** because B's medium may be shared or untrusted (a NAS
  mount, an S3 bucket) and the files include real secrets like private keys. `init --plain`
  opts a project out.
- **Personal, not team distribution.** With 100 developers each holding different values,
  there is no single shared truth to push out. Each developer's store is their own.

Non-secret scaffolding (`*.example` files) is shared the normal way: committed to git.

---

## Project identity

A project's identity is the key under which its store lives. It must be **stable across
machines and working-tree locations** (so a re-clone anywhere lines up with the same store)
and **collision-free** (so two unrelated repos never share — and overwrite — a store).

Resolution order at `init`, decided **once** and cached:

1. **`--name <id>`** — explicit override. Used as-is.
2. **Cached identity in `.glf`** — once `init` has decided an identity it is recorded in
   `.glf`, so re-running `init` reuses it. This makes the decision stable even if `origin`
   is added or changed afterwards (the "decided once" guarantee).
3. **Normalized `origin` git remote** (the zero-config default for a fresh clone) →
   `<host>/<org>/<repo>`.
   - `git@github.com:Acme/api.git`, `https://github.com/Acme/api.git`, and
     `ssh://git@github.com/Acme/api` all normalize to `github.com/Acme/api` (scp-form and
     URL-form unified, trailing `.git` stripped, host lower-cased, path case preserved).
   - Read from `.git/config` — works offline. Stable across every clone of the repo, so
     cross-machine sync needs no `--name`.
   - A remote that cannot yield a portable identity does **not** count: local-path remotes
     (`/srv/mirror.git`), `file://` URLs (including `file://localhost/…`), and Windows drive
     paths are rejected, and resolution falls through as if no remote were set.

There is **no path-based fallback**. A location-bound key derived from the working-tree path
is not a stable identity — it changes across machines and on rename, and conveys nothing —
so a repo with neither `--name` nor a normalizable `origin` has **no identity**: `init`
fails with exit 2 and instructs you to pass `--name`. A purely local-only repo is fully
supported, but its identity must be chosen explicitly once (`init --name <id>`); thereafter
`.glf` caches it and no further flag is needed.

`init` must be run **inside a git work tree**; in a non-git directory it fails (exit 2)
rather than writing a stray `.gitignore`/`.glf`.

The resolved id is cached in `.glf` and recorded in the store's `manifest.json`; later
commands read it from there, so they are unaffected by which subdirectory you invoke them
from, or by a later change to `origin`.

> The id may contain `/` (e.g. `github.com/Acme/api`); it maps to nested directories in a
> local store and to a nested key prefix on `s3://`/`ssh://`.

---

## On-disk layout

The store always keeps the **manifest in cleartext** (it holds only the file list, modes,
and settings — nothing secret) and encrypts **only file contents**. So `list` never needs a
key, on any backend.

### Local-path backends (default, `file://`, NAS mount) — exploded

```text
$GLF_HOME/                                      # default $XDG_DATA_HOME/glf  (~/.local/share/glf)
                                                # %LOCALAPPDATA%\glf on Windows
  projects/
    <id>/                           # e.g. github.com/Acme/api  (nested dirs)
      manifest.json                 # CLEARTEXT: files, repo-relative paths, modes, example
                                    #   source, store location, encrypt mode
      files/
        <repo-relative-path>        # per-file: ciphertext at rest (or verbatim if plain)
```

### Object backends (`ssh://`, `s3://`) — manifest + content blob

```text
<prefix>/<id>/manifest.json         # CLEARTEXT, same schema as above
<prefix>/<id>/content.glfblob       # gzip-tar of files/, encrypted as one envelope (or plain)
```

`save`/`apply` abstract over the two shapes. In both, the manifest is the **durable,
authoritative record** of the project; an encrypted payload (per-file envelope locally, one
blob remotely) carries the contents.

### Repo-side (generated, git-ignored): `.glf`

`.glf` is **created by `init` and added to `.gitignore`** — a generated, repo-local **cache**
of the store's manifest, **never committed**, containing nothing secret:

```json
{
  "project": "github.com/Acme/api",
  "encrypt": "aes-256-gcm",
  "store":   "s3://my-bucket/glf",
  "files": [
    { "path": ".env.local",     "mode": "0600", "example": ".env.example" },
    { "path": ".config.local",  "mode": "0644" },
    { "path": ".key",           "mode": "0600" }
  ]
}
```

`.glf` lets commands run inside the repo know which project and settings apply (from any
subdirectory) without touching the store. The store's `manifest.json` is **authoritative**;
`.glf` is a regenerable cache. When they disagree (or `.glf` is absent — e.g. a fresh
clone), the store's manifest wins and `.glf` is rewritten from it. (`store` is omitted from
`.glf` when B is the local default.)

`git-local-files` also rewrites, with an idempotent marker block:

- `.gitignore`           (tracked)        — managed files **and `.glf`**, ignored for everyone
- `.git/info/exclude`    (local only)     — belt-and-suspenders local ignore
- `.git/info/attributes` (local only)     — per-file `-text` marker (extensibility point)

---

## Invocation

The binary is named `git-local-files`, so git's PATH-based subcommand dispatch makes
`git local-files <cmd>` work automatically (same mechanism as `git-lfs`, `git-flow`,
`git-secret`). It can also be run directly as `git-local-files <cmd>`.

A short form is intentionally **not** shipped: single-token names like `glf`/`glp`/`gpf`
collide with the ~170 `g*` aliases in the oh-my-zsh git plugin. Instead each user adds a
personal alias to whatever is free in their shell, e.g. `alias lf='git local-files'`.

## Commands

```text
git-local-files init                                    establish project: resolve identity, wire git, write settings
         [--name ID] [--store URL] [--plain]
                                             --store sets where B lives (default: local dir)
git-local-files add  <file>...                          register file(s): scaffold, wire git, copy to store
git-local-files rm   <file>... [--purge]                unregister file(s) from manifest+store+git wiring
                                             --purge also deletes the working-tree file
git-local-files save  [project]                          A -> B: copy working tree into the store (encrypt)
git-local-files apply [project] [--force]                B -> A: copy store into the working tree (decrypt)
git-local-files clean [project] [--store URL] [--yes]    wipe the store (all projects, or one)
git-local-files list  [--store URL]                      show projects, managed files, and status
```

- `init` establishes the project only and resolves identity via `--name` else cached `.glf`
  else `origin` (above) — there is **no path fallback**, so a remote-less repo needs
  `--name`; it must run inside a git work tree, and takes **no positional** (so there is no
  "is this a project or a file?" ambiguity). `add` registers files and takes only file paths.
- **Project resolution for `save`/`apply`:** explicit positional `[project]` wins; else the
  cwd's `.glf`; else the identity derived from the cwd's repo (a normalizable `origin`). With
  none of these — a remote-less repo never `init`'d here — the command fails (exit 3) and
  directs you to `init`. `add`/`rm` and the file-side of `save`/`apply` always operate on the
  current repo's project, and all of these require a git work tree.
- **`clean`/`list` target the local store by default**; pass `--store URL` to target an
  object backend. They operate on the store directly and take **no** repo-derived project:
  `list` shows every project in the store, and `clean` takes the project to wipe as an
  explicit positional (no project means *all projects in that store*, which requires
  `--yes`). Neither needs a git work tree.

### `init` against an existing store (non-destructive)

`init` **never overwrites store contents**:

- Store has no such project → create a fresh manifest (no files yet), write `.glf`, wire git.
- Store already has this project's manifest → **adopt** it: read the manifest, (re)generate
  `.glf`, wire git. Then `apply` (B→A) materializes the files.
- A flag conflicts with the existing manifest (e.g. `--plain` vs an encrypted manifest, or a
  different `--store`) → **fail (exit 2)** rather than mutate the durable manifest.
- Only flags the user actually passed can conflict. An omitted flag adopts the existing
  manifest's setting — a bare `init` against a plain project stays plain; flag defaults
  are not user intent.

Exit codes: `0` ok · `2` usage/conflict · `3` store/project missing · `4` store-backend or crypto error · `1` other.

---

## Encryption (content, at rest)

Two **independent** concerns; do not conflate them:

| Concern | Protects | Mechanism |
| --- | --- | --- |
| **Content encryption** | the file *contents* (private keys etc.), even if B's medium is shared or untrusted (NAS, S3) | passphrase-derived AES-256-GCM (below) |
| **Backend auth** | who can reach a `s3://` / `ssh://` store backend | ambient credentials resolved by the backend itself (`AWS_PROFILE` env / shared AWS config, ssh config host) — nothing about credentials is recorded in glf config |

Content encryption (default; `init --plain` opts a project out):

- KDF: PBKDF2-HMAC-SHA256, 600k iterations, random 16-byte salt
- Cipher: AES-256-GCM, random nonce, with magic+version **and the managed path** bound
  in as associated data. Binding the path means a stored blob cannot be silently swapped
  to a different managed path: `apply` (`Open`) fails if the path it decrypts under does
  not match the one sealed at `save` time.
- Envelope: `"GLF1" | salt | nonce | ciphertext` (encrypted) or `"GLF0" | payload` (plain).
  The **envelope header is self-describing**, so `apply` detects encrypted-vs-plain from the
  data itself and never depends on config to read. `save` chooses the mode from the
  project's `encrypt` setting (default `aes-256-gcm`).
- The passphrase comes from **`GLF_KEY`** (env) else an interactive prompt. It is a
  *passphrase* — KDF-stretched into the AES key — not a raw key. It is supplied per machine
  and is never written to config or store.
- The mode is recorded (non-secretly) as `encrypt = "aes-256-gcm"` (default) or `"plain"` in
  the manifest (authoritative) and mirrored into `.glf`.

The manifest is always cleartext; only file contents are enveloped. Future: an `age -p`
interop mode (`encrypt = "age"`).

---

## Store backends (pluggable)

`--store` selects where B lives. The default (no `--store`) is the local directory above.

| URL | status | shape |
| --- | --- | --- |
| local directory (default) | implemented | exploded |
| `file:///abs/path` | implemented | exploded |
| `ssh://user@host/path` | stub (TODO) | manifest + blob |
| `s3://bucket/prefix` | stub (TODO) | manifest + blob |

Backend authentication is delegated entirely to ambient credentials the backend
already resolves (`AWS_PROFILE` env / shared `~/.aws` config for S3, `~/.ssh/config`
for SSH). glf records nothing about credentials.

---

## `apply` semantics

The store (B) is the source of truth. `apply` overwrites the working-tree file from the
store (decrypting if the stored envelope is encrypted). If the working-tree file differs
from the store and is newer, `git-local-files` warns and suggests `git-local-files save`
rather than silently clobbering (override with `--force`).

Recommended wiring: a `post-checkout` / `post-merge` git hook that runs
`git-local-files apply`, so every clone/duplicate re-materializes your files automatically
after the one-time bootstrap (`GLF_KEY` in your shell profile or keychain makes encrypted
projects seamless).

Bootstrapping on a new machine when B is a shared backend: `init --store s3://…` (identity
auto-resolves from `origin`) then `apply` — the store already holds your encrypted files. A
remote-less repo has no `origin` to resolve from, so pass the identity explicitly:
`init --name <id> --store s3://…` then `apply`.

> **Status:** object backends (`ssh://`, `s3://`) are not implemented yet — `--store` with
> those schemes returns a stub error (exit 4). The flow above works today against the local
> default and `file://` backends; the `s3://`/`ssh://` form lands with the object backends.

---

## Security hardening (in scope for this revision)

- **Path containment.** Every `path` loaded from a manifest is validated: absolute paths and
  any `..` segment are rejected at load time, and each resolved destination is required to
  stay inside the working tree (for A writes) or the store (for B writes). A malicious or
  corrupt manifest cannot escape either root.
- **Mode masking.** File modes from manifests and from tar headers are masked to `& 0o777`
  so a crafted input cannot set setuid/setgid bits via the apply/extract path.
- **Hidden passphrase entry.** Interactive `GLF_KEY` entry uses no-echo terminal input
  (`golang.org/x/term`), not line-echoed stdin.
