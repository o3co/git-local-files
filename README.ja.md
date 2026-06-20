# git-local-files

[English](README.md) · 日本語

`git-local-files` は、環境依存のローカルファイルを git に入れず、clone・コピー・
`git worktree add` のあとに簡単に復元するための CLI です。

対象は `.env.local`、`.config.local`、`.key` など、マシンごとに違うファイルや秘密情報を
含むファイルです。

## できること

- リポジトリに紐づくローカルファイルを登録する。
- 実体を作業ツリーの外にあるストアへ保存する。
- ストア上のファイル内容をデフォルトで暗号化する。
- 新しい clone・コピー・git worktree に `apply` で復元する。
- 単一バイナリとして動く。デーモンやサーバーは不要。

これは個人・リポジトリ単位の同期です。チーム向けの秘密情報配布ではありません。秘密でない
雛形ファイル、たとえば `*.example` は通常どおり git にコミットします。

## クイックスタート

```sh
# 1. git リポジトリ内で初期化する。識別子は `origin` リモートから決まる。
#    使えるリモートが無いリポジトリには可搬な識別子が無いので、明示的に名前を付ける:
#      git local-files init --name my-project
git local-files init

# 2. 管理したいローカルファイルを登録する。
git local-files add .env.local .config.local .key

# 3. 現在の内容をストアへ保存する。
git local-files save

# 後日、clone / コピー / git worktree add のあと:
git local-files init
git local-files apply
```

`init` は git リポジトリ内で実行する必要があります。識別子は `origin` リモートから導出され、
リモートが無い（またはローカルパス / `file://` リモートの）場合は一度だけ `--name <id>` を渡します。
`.glf` にキャッシュされるため、以降のコマンドではフラグ不要です。

## モデル

場所は 2 つだけです。

- **作業ツリー**: git checkout。ここではファイルは平文。
- **ストア**: 作業ツリーの外にある git-local-files 側のコピー。ファイル内容はデフォルトで暗号化。

```text
作業ツリー -- save --> ストア
作業ツリー <-- apply -- ストア
```

独立した remote 階層はないため、push / pull もありません。用途に合わせて、ローカルディスク、
マウント済み NAS パス、将来のリモートバックエンドなどをストアに指定します。

## インストール

Go 1.25+ でソースからビルドします。

```sh
git clone git@github.com:o3co/git-local-files.git
cd git-local-files
go install .
```

バイナリ名が `git-local-files` なので、git から次の形で実行できます。

```sh
git local-files <command>
```

`git-local-files <command>` として直接実行することもできます。

## コマンド

```text
init                                   project identity・git 連携・設定を用意
     [--name ID] [--store URL] [--plain]
add  <file>...                         ファイルを登録し、ストアへコピー
rm   <file>... [--purge]               登録解除; --purge は作業ツリー上の実体も削除
save  [project]                        作業ツリーの内容をストアへコピー
apply [project] [--force]              ストアの内容を作業ツリーへ復元
clean [project] [--store URL] [--yes]  ストア上のデータを削除
list  [--store URL]                    project・ファイル・状態を表示
```

終了コード:

- `0`: 正常
- `2`: 使用法エラーまたは競合
- `3`: ストアまたは project がない
- `4`: ストアバックエンドまたは暗号エラー
- `1`: その他のエラー

## 暗号化

ストア上のファイル内容はデフォルトで暗号化されます。暗号化せずに保存したい project だけ
`init --plain` を使います。

- KDF: PBKDF2-HMAC-SHA256、60 万イテレーション、ランダム 16 バイト salt
- 暗号: AES-256-GCM、ランダム nonce
- 鍵の入力元: `GLF_KEY`、または no-echo の対話プロンプト

パスフレーズは設定にもストアにも書き込まれません。manifest はファイル名・モード・設定だけを
持つため平文です。暗号化されるのはファイル内容です。

## ストアバックエンド

| URL | 状態 |
| --- | --- |
| ローカルディレクトリ | 実装済み |
| `file:///abs/path` | 実装済み |
| `ssh://user@host/path` | 予定 |
| `s3://bucket/prefix` | 予定 |

バックエンド認証は、各バックエンドが解決する ambient な認証情報（S3 は `AWS_PROFILE` / `~/.aws`、SSH は `~/.ssh/config`）に委譲します。glf は認証情報を一切記録しません。

## 詳細

完全な設計は [SPEC.md](SPEC.md) を参照してください。project identity、ストアレイアウト、
既存ストアに対する `init` の挙動、セキュリティ詳細をまとめています。

## ライセンス

[Apache License 2.0](LICENSE) - Copyright 2026 1o1 Co. Ltd.
