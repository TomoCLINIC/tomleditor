# <img src="assets/icon.png" alt="" width="48" align="top"> tomleditor

[![Test](https://github.com/TomoCLINIC/tomleditor/actions/workflows/test.yaml/badge.svg?branch=main)](https://github.com/TomoCLINIC/tomleditor/actions/workflows/test.yaml)

Git リポジトリの中の TOML データ（Lume の `_data/*.toml` など）を、設定ファイルを元にした画面で編集し、
commit・push までできるようにするアプリです。**開発中**です。計画は [DRAFT.md](DRAFT.md) を見てください。

A schema-driven editor for TOML data files in a local Git repository. Work in progress.

## ダウンロード

[Releases](https://github.com/TomoCLINIC/tomleditor/releases) から、Mac（Apple シリコンのみ、`macos-arm64.zip`）・Windows・Linux 用のファイルをダウンロードしてください。
開き方はリリースノートに書いてあります。git が入っている必要があります。

## 設定ファイル

対象リポジトリのルートに `_tomleditor.toml` を置き、どのファイルの・どの項目を・どんな入力欄で編集するかを書きます。
例は [examples/site/_tomleditor.toml](examples/site/_tomleditor.toml) にあります。

| type | TOML の値 |
| --- | --- |
| `string` / `text` / `enum` / `url` | 文字列（`text` は複数行、`enum` は `options` のどれか、`url` は http(s) の URL） |
| `integer` / `bool` / `date` | 整数／真偽値／日付（`2026-12-01`） |
| `string_list` / `integer_list` | 文字列／整数の配列 |
| `table` / `table_array` | テーブル／配列テーブル（`[[x]]`）。中の項目を `[[file.field.item]]` に書く |

### ボタン

標準のボタン（Pull・Diff・変更を破棄・Commit・Push）は、いつも表示します。
その右に足すボタンの名称と、押したときに実行するコマンドを `[[action]]` で決められます。書いた順に並びます。
GitHub Actions のワークフローを実行する「公開」を足した例は [examples/site/_tomleditor.toml](examples/site/_tomleditor.toml) にあります。

```toml
[[action]]
type = "button"
label = { ja = "Commit して Push", en = "Commit and push" }
run = [
  ["git", "commit", "-m", "Update data", "--", "_data"],
  ["git", "pull", "--rebase", "--autostash", "origin", "main"],
  ["git", "push", "origin", "HEAD:main"],
]
on_error = [["git", "rebase", "--abort"]]
when = "changed"
style = "primary"
```

| 項目 | 内容 |
| --- | --- |
| `type` | `button`（必須。今はこれだけ） |
| `label` | ボタンの名称（必須） |
| `run` | 実行するコマンド（必須）。`[プログラム, 引数…]` の並び。順に実行し、失敗したら止まる |
| `on_error` | `run` が失敗したときに、後片付けのために実行するコマンド |
| `style` | `primary`（強調）・`danger`（赤）。省略すると普通のボタン |
| `when` | 押せる条件。`changed`（commit していない変更がある）・`unpublished`（すべて commit 済みで、push していない commit がある）。省略するといつでも押せる |
| `confirm` | 実行する前に表示する確認の文 |
| `output` | `true` なら、コマンドの出力を表示する |
| `discard_inputs` | `true` なら、入力に問題があっても押せる。ファイルに書き込めていない入力は捨てる |

- コマンドはリポジトリのルートで、シェルを通さずに実行します（`&&`・`|`・`*`・`$HOME` などは使えません）。5 分で打ち切ります。
- Mac では、Finder から起動しても `gh` などが見つかるように、Homebrew のフォルダ（`/opt/homebrew/bin`・`/usr/local/bin`）を PATH に足します。
- `[repository]` の `branch` 以外のブランチにいるときは実行しません。
- `git commit` を含むボタンは、`user.name` / `user.email` がなければ先に入力を求めます。
- **設定ファイルを変えられる人は、利用者の PC で実行されるコマンドを決められます。** 信頼できるリポジトリだけを開いてください。

TOML ファイルのコメントや並び順は保ったまま、変わった値だけを書き換えます。

## tomleditor（GUI）

```sh
go run ./cmd/tomleditor ~/path/to/site   # 省略すると前回開いたフォルダ
```

- 起動すると origin を fetch し、遅れていれば取り込みます（commit していない変更があるときは取り込みません）。
- 左のファイル一覧から選んで編集すると、問題がなければすぐファイルに書き込みます。
  問題がある値は赤く表示し、直すまで書き込みません。
- 標準のボタンは次のとおりです。設定ファイルでほかのボタンを足せます。
  - **Pull**：origin の commit を取り込む（push していない commit は rebase する）。commit していない変更があるときは取り込まない。
  - **Diff**：commit していない差分を表示。
  - **変更を破棄**（Discard）：commit していない変更を捨てて、最後の commit に戻す（確認あり）。
  - **Commit**：設定ファイルに書いたファイルのうち、変更したものを commit。
  - **Push**：push（origin が進んでいれば先に rebase する。拒否されたら取り込んで 1 回だけやり直す）。
- **別のフォルダを開く**：開く画面で「キャンセル」を押すと、元の編集画面に戻ります。
- git の認証は今の設定（ssh / credential helper / gh）をそのまま使います。
  `user.name` / `user.email` がなければ、commit 時に入力を求めます。
- 前回開いたフォルダは `~/.config/tomleditor/state.toml`（`$XDG_CONFIG_HOME` があればその下、Windows は `%AppData%\tomleditor\state.toml`）に覚えておきます。
- 表示言語は OS の設定に従います（日本語・英語）。`GUIGUI_LOCALES=en` で切り替えられます。

## tomleditor-core

画面のない CLI です。入出力は JSON です。

```sh
go run ./cmd/tomleditor-core -C examples/site check
go run ./cmd/tomleditor-core -C examples/site get _data/news.toml > news.json
# news.json を書き換えてから
go run ./cmd/tomleditor-core -C examples/site set -n _data/news.toml < news.json  # 差分だけ表示
go run ./cmd/tomleditor-core -C examples/site set _data/news.toml < news.json     # 書き込む
```

| コマンド | 内容 |
| --- | --- |
| `schema` | 設定ファイルを JSON で表示 |
| `check` | 設定ファイルと、各ファイルの今の値を検証 |
| `get <path>` | ファイルの値を JSON で表示（日付は `"2026-12-01"`） |
| `set [-n] <path>` | 標準入力の JSON の値をファイルに書き、差分を表示。`-n` なら書かない |

終了コードは、`check` / `set` で問題が見つかったら 1、それ以外のエラーは 2 です。

## 開発

```sh
go test ./...
```

## リリース

タグを push すると、[Release](.github/workflows/release.yaml) が各 OS 用のファイルを作り、ダウンロードの手順と変更点を書いたリリースを公開します。

```sh
git switch main && git pull
git tag 2026.12.14
git push origin 2026.12.14
```

タグはそのままプログラムのバージョンになります（`tomleditor -version`）。数字をドットで区切ったもの（`2026.12.14`、`v1.2.3` など）にしてください。

手元で作るには（macOS のみ）`scripts/release.sh 2026.12.14` を実行します（`dist/` にできます）。

## ライセンス

[Apache-2.0](LICENSE)。アイコンは [TOML のロゴ](https://github.com/toml-lang/toml)（MIT）を元にしています（[assets](assets/README.md)）。
