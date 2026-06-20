# Security Policy

`git-local-files` (`glf`) stores potentially sensitive local files (`.env.local`,
`.key`, and similar) and encrypts their contents at rest. Security reports are
taken seriously.

## Supported versions

The project is pre-1.0. Only the latest released `0.x` version receives security
fixes. Older `0.x` versions are not maintained.

| Version | Supported |
| ------- | --------- |
| latest `0.x` | yes |
| older `0.x` | no |

## Reporting a vulnerability

Please report security issues **privately**, not as a public issue.

Use GitHub's private vulnerability reporting:

1. Go to the **Security** tab of this repository.
2. Click **Report a vulnerability**.
3. Describe the issue, affected version, and reproduction steps.

You will receive an acknowledgement, and we will work with you on a fix and
coordinated disclosure. Please give a reasonable window to address the issue
before any public disclosure.

## What is in scope

Issues that weaken the confidentiality or integrity of stored file contents, such
as:

- Weaknesses in the at-rest encryption or key derivation.
- The passphrase or derived key being written to disk, config, logs, or the store.
- Plaintext file contents leaking outside the working tree.
- Path handling that lets `apply` or `save` write outside the intended working
  tree or store (for example, via a crafted manifest with absolute or `..` paths).

## Cryptography at rest

For context when assessing a report (see [SPEC.md](SPEC.md) for full detail):

- **KDF**: PBKDF2-HMAC-SHA256, 600k iterations, random 16-byte salt.
- **Cipher**: AES-256-GCM with a random nonce.
- **Key source**: `GLF_KEY`, or an interactive no-echo prompt.
- The passphrase is never written to config or the store. The manifest stays
  cleartext because it holds only file names, modes, and settings; file contents
  are the encrypted part.

## Threat model (summary)

`glf` protects file contents **at rest in the store**. It does not protect against
a compromised local machine, a malicious store backend that the user has granted
write access to, or a weak user-chosen passphrase. Backend authentication is
delegated to ambient credentials (`~/.aws`, `~/.ssh/config`); `glf` records no
credentials of its own.
