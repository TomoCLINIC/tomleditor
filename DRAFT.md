# DRAFT: `tomleditor` — ローカルの TOML データを GUI で更新して公開するアプリ

## 目的

Lume 製のサイトでは、基本情報・診療時間・お知らせなどのデータを `_data/*.toml` で管理している。
これを**エンジニアでない人**が更新して公開できるようにする。

今は「TOML を書き換える → commit → push → Actions の Publish を実行」という手順で、
git と TOML の知識が要る。これを GUI の「入力 → 保存 → 公開」にする。

## 要件

| # | 要件 |
| --- | --- |
| R1 | 設定ファイルで「どのファイルの・どの項目に・どんな種類の値を入れるか」を定義し、それを元に入力画面を作る |
| R2 | 保存するとcommit |
| R3 | 公開ボタンでpushする (GitHub Pagesへの公開はワークフローのトリガーをpushに変更する) |
| R4 | 表示言語は OS の言語設定に従う。最低限 日本語・英語 |
| R5 | TOML のコメント（ファイル内の書き方の説明）や並び順を壊さない |
| R6 | 利用者の PC には対象リポジトリが clone 済みで、ローカルで表示確認もできる前提とする。認証は git や gh-cli に設定済みのものを使い、アプリ独自のログインは持たない |
| R7 | `TomoCLINIC` の public repository として公開・メンテナンスする。クリニック固有の内容はアプリに入れない |

## 全体の仕組み

```
┌──────────────── 利用者の PC ────────────────┐        ┌──────── GitHub ────────┐
│ tomleditor                                   │        │ TomoCLINIC.github.io   │
│  1. clone 済みのフォルダを開き、origin と同期│ ◀───── │ git fetch / pull       │
│  2. _tomleditor.toml を読み、フォームを表示  │        │                        │
│  3. 入力 → 検証 → working tree に書き込む    │        │                        │
│     （ローカルのプレビューにすぐ反映）       │        │                        │
│  4. 保存 = git commit                        │        │                        │
│  5. 公開 = git push                          │ ─────▶ │ main に push           │
│                                              │        │  → Actions: Publish    │
└──────────────────────────────────────────────┘        └────────────────────────┘
```

### git の操作

- **PC に入っている `git` コマンドを呼び出す**（go-git などの組み込みは使わない）
  - clone 済みなので git は入っている前提（GitHub Desktop で clone した場合は PATH に
    `git` がないかもしれない。要確認）
  - 認証（credential helper、SSH 鍵、`gh auth setup-git` した gh-cli）を git に任せられる
  - push が拒否されたときに `git pull --rebase` を使える
- 起動時は、下の「起動時の同期」をしてからフォームを表示する
- 保存（commit）
  - tomleditor が扱うファイルだけを `git add` して commit する
  - commit メッセージは自動で作る（例: `Update お知らせ`）。必要なら編集できる
  - 保存前に差分を表示して確認できるようにする
- 公開（push）
  - 「未公開の変更 N 件」を表示し、ボタンで `git push`
  - 拒否されたら `git pull --rebase` → push。rebase で競合したら `git rebase --abort` して
    「他の人が同じ所を変えています」と伝える（`_data/*.toml` の同じ行を同時に変えたときだけ起こるはず）
- 取り消し: 未保存の変更は `git restore` で戻せる

### 起動時の同期

起動したとき（と、画面の「同期」ボタンを押したとき）に origin と比べて、ローカルを最新にする。
**`_tomleditor.toml` 自体も同期で変わることがあるので、設定ファイルの読み込みとフォームの表示は同期の後に行う。**

1. 前提の確認
   - 設定のブランチ（`main`）にいなければ、切り替えるか聞く（tomleditor が扱わないファイルに変更があって切り替えられなければ、編集させない）
   - `user.name` / `user.email` が未設定なら、入力してもらって設定する（未設定だと commit できない）
2. `git fetch origin`
   - 失敗したら（オフライン、認証失敗）、理由を表示して「同期せずに続ける」を選べるようにする。公開はできない状態にする
3. working tree の確認（`git status`）
   - tomleditor が扱わないファイルの変更: 警告だけして触らない。同期でそのファイルが変わる場合は git が止めるので、その旨を伝える
   - tomleditor が扱うファイルの、前回保存していない変更: 次から選んでもらう
     - 「保存してから同期」… commit してから 4. へ
     - 「変更を捨てて同期」… `git restore` してから 4. へ
     - 「同期しないで続ける」… 4. をしない
4. ローカルと origin の関係で分ける（`git rev-list --left-right --count HEAD...origin/main`）

   | 状態 | すること |
   | --- | --- |
   | 同じ | 何もしない |
   | 遅れている（origin だけに commit がある） | `git pull --ff-only` |
   | 進んでいる（未公開の commit がある） | 「未公開の変更が N 件あります。公開しますか？」と聞く（後でもよい） |
   | 分岐している（両方に commit がある） | `git pull --rebase`。競合したら `git rebase --abort` で元に戻し、「他の人が同じ所を変えています」と伝える |

5. 同期の結果（取り込んだ commit の件数と、変わったファイル）を表示し、設定ファイルと TOML を読み込み直す

### プレビュー

- 入力内容はその場で working tree のファイルに書き込む。Lume の `serve` はファイルの変更を
  監視しているので、ブラウザで開いたプレビューにすぐ反映される（たぶん。要確認）
- プレビューを起動するコマンドと URL は設定ファイルに書く
  - 例: `command = ["npm", "run", "serve"]`、`url = "http://localhost:3000/"`
  - 起動・停止・ブラウザで開く、をアプリから操作できるようにする
- プレビューに必要な環境（Node.js や Docker）は利用者の PC に用意されている前提（R6）

### サイト側で必要な変更（TomoCLINIC.github.io）

- `.github/workflows/publish.yaml` のトリガーに `push: branches: [main]` を加える
  - **エンジニアが main に push したときも公開される**ようになる。今は手動で公開しているので、ここが変わる
  - Test / Build も `push` で動くので、push のたびに `npm test` が 2 回走る（Publish の中でもテストしているため）
  - `workflow_dispatch` は残しておけば、手動での公開（`make publish`）もこれまでどおり使える
- `_tomleditor.toml` を追加する

## 設定ファイル（スキーマ）

対象リポジトリのルートに置く（例: `_tomleditor.toml`）。アプリは汎用で、サイトごとの違いはここに書く。
Lume は `_` で始まるファイルを出力しないので、サイトには載らない（たぶん。要確認）。

```toml
# 対象のブランチ
[repository]
branch = "main"

# ローカルでの表示確認
[preview]
command = ["npm", "run", "serve"]
url = "http://localhost:3000/"

# 1 ファイル = 1 画面（タブ）
[[file]]
path = "_data/news.toml"
label = { ja = "お知らせ", en = "News" }

  # 配列テーブル [[news]] を「一覧＋追加／削除」で編集する
  [[file.field]]
  key = "news"
  type = "table_array"
  label = { ja = "お知らせ", en = "News" }
  sort = { key = "date", order = "desc" }

    [[file.field.item]]
    key = "date"
    type = "date"
    required = true
    label = { ja = "日付", en = "Date" }

    [[file.field.item]]
    key = "title"
    type = "string"
    required = true
    label = { ja = "見出し", en = "Title" }

    [[file.field.item]]
    key = "body"
    type = "text"                    # 複数行
    label = { ja = "本文", en = "Body" }

[[file]]
path = "_data/hours.toml"
label = { ja = "診療時間", en = "Hours" }

  [[file.field]]
  key = "special"
  type = "table_array"
  label = { ja = "臨時休診・時間変更", en = "Closures and changes" }

    [[file.field.item]]
    key = "type"
    type = "enum"
    options = ["休診", "午前のみ", "午後のみ", "時間変更"]
    label = { ja = "種類", en = "Type" }
    # ...
```

### 値の種類（最初に用意するもの）

| type | TOML | 入力部品 |
| --- | --- | --- |
| `string` | 文字列 | 1 行入力 |
| `text` | 文字列 | 複数行入力 |
| `integer` | 整数 | 数値入力 |
| `bool` | 真偽値 | チェックボックス |
| `date` | ローカル日付（`2026-12-01`、引用符なし） | 日付入力 |
| `enum` | 文字列 | 選択肢 |
| `url` | 文字列 | 1 行入力＋形式チェック |
| `string_list` | 文字列の配列 | 行の追加／削除 |
| `integer_list` | 整数の配列 | 行の追加／削除（例: `partial.sat = [1, 3, 5]`） |
| `table` | テーブル | 入れ子のフォーム |
| `table_array` | 配列テーブル `[[x]]` | 一覧＋追加／削除／並べ替え |

- 共通の属性: `label`, `help`（`{ ja, en }`）, `required`, `default`, `placeholder`
- 設定ファイルに書いていない項目は表示せず、**そのまま残す**（`_data.toml` の `nav` のように「基本的に編集不要」なものを守る）
- 設定ファイル自体の形式も JSON Schema などで定義して、CI で対象リポジトリの設定を検証できるようにしたい

## TOML の編集（R5）

いちばん技術的に難しい所。普通の TOML ライブラリは「読む → 書く」でコメントが消える。
`_data/*.toml` は**ファイル内のコメントが利用者向けの説明書**になっているので、消えるのは困る。

- Go なら [`github.com/pelletier/go-toml/v2/unstable/edit`](https://github.com/pelletier/go-toml/tree/v2/unstable/edit)
  がまさにこの用途（コメント・空白・順序を保ったまま `Set` / `Delete`、`[[table]]` の追加も可）
  - 2026-07-11 に入ったばかりで、リリース（最新 v2.4.3, 2026-07-05）にはまだ含まれていない。
    当面は pseudo-version で使い、`unstable` なので API 変更に備えて薄いラッパーを挟む
- 新しく追加する `[[special]]` などには既存要素のようなコメントは付かないが、それで良しとする
- 変更した部分以外はバイト単位で元のままなので、git の差分も最小になる

## 言語（R4）

- UI の文言と、設定ファイルの `label` / `help` の両方を OS の言語で出し分ける
- 決め方: OS のロケール → `ja` で始まれば日本語、それ以外は英語。設定画面で上書き可能
- 設定ファイルに該当言語がなければ `en` → 最初に書かれた言語 の順で使う
- 選択肢（`enum` の値）は TOML に書かれる値そのものなので訳さない。表示名が要るなら `options = [{ value = "休診", label = { en = "Closed" } }]` も書けるようにする
- git のエラーメッセージはそのまま出さず、よくあるもの（認証失敗、競合、ネットワーク）は分かりやすい文言に置き換える

## 技術選定

### 中心部分の言語: Go

- コメントを保つ TOML 編集（上記 `unstable/edit`）がある。これが決め手
- 単一バイナリで配布しやすい。クロスコンパイルが楽
- git は外部コマンドとして呼ぶので、git 用のライブラリは要らない

### GUI ライブラリの候補

| | Guigui | Fyne | Wails | Flutter |
| --- | --- | --- | --- | --- |
| 言語 | Go | Go | Go + HTML/JS | Dart |
| 成熟度 | **alpha**（API が変わりうる） | 安定 | 安定 | 安定 |
| C コンパイラ | 不要 | 必要（cgo） | 必要 | 各 OS の SDK |
| i18n | 組み込み | 組み込み（OS ロケール対応） | 自前（JS 側） | 公式 |
| 日付入力 | なし（自作） | あり | HTML の `<input type=date>` | あり |
| 一覧表示 | `List` / `Table` あり | あり | 自由 | あり |
| 懸念 | 新規ウィジェット PR は受け付けない方針。日本語 IME の確認が必要 | 見た目がやや独特 | 2 言語になる | TOML のコメント保持が弱い（たぶん）。Go の資産が使えない |

**方針: 中心部分を Go で先に作り、UI は Guigui と Flutter を比べてから決める。**

- `schema`（設定ファイル）、`tomledit`（TOML 編集）、`git`（git コマンド）、`preview`、`i18n` は UI に依存しない Go のパッケージにし、テストもここで書く
- 同じものを `tomleditor-core` という CLI としても使えるようにする（JSON で入出力）
- M2 で次の 2 案をそれぞれ 1〜2 日ずつ試作して比べる

| | A. Go + Guigui | B. Flutter + `tomleditor-core` |
| --- | --- | --- |
| 構成 | Go のパッケージを直接呼ぶ。1 言語 | Flutter の UI から CLI を子プロセスで呼ぶ。2 言語 |
| TOML 編集 | go-toml `unstable/edit` | 同左（CLI 経由）。Dart の [`toml`](https://pub.dev/packages/toml) はコメントを保持しないと思われるため使わない |
| UI 部品 | alpha。日付入力は自作 | 安定。日付選択・IME・アクセシビリティが揃っている |
| i18n | Guigui 組み込み | `flutter_localizations` |
| .app / .exe | 自分で .app に包む（Info.plist ＋実行ファイル） | `flutter build macos` / `flutter build windows` で作れる |
| 注意点 | API が変わりうる。新規ウィジェットの PR は受け付けない方針 | macOS の App Sandbox を外す必要がある（git の実行、任意のフォルダの読み書き）。CLI を .app に同梱する手間 |

- 比べる項目
  1. 日本語 IME での入力（macOS / Windows）
  2. `table_array` の一覧＋編集画面が素直に作れるか
  3. 日付入力
  4. GitHub Actions で .app / .exe を作り、署名・公証まで通せるか
- どちらも駄目なら Fyne も検討する

### 既存サービスとの比較（参考）

[Pages CMS](https://pagescms.org/) や [Decap CMS](https://decapcms.org/) のように、
設定ファイルを元に GitHub 上のデータを編集する Web サービス／CMS はすでにある。
ただし TOML のコメント保持、OS 言語への追従、ローカルでのプレビュー、外部サービスに依存しないこと、を考えて自作する。
（各サービスの TOML 対応状況は未確認）

## 配布

- GitHub Releases に macOS（arm64 / amd64）の .app、Windows（amd64）の実行ファイルを置く。GitHub Actions で作る（Guigui 案なら GoReleaser、Flutter 案なら `flutter build`）
- **署名が課題**: 署名なしだと macOS の Gatekeeper / Windows の SmartScreen で警告が出て、
  非エンジニアには開けない可能性が高い
  - macOS: Apple Developer Program（年額あり）で Developer ID 署名＋公証（notarization）
  - Windows: コード署名証明書、または当面は手順書で回避
- 開くリポジトリのフォルダは初回起動時に選び、次回からは前回のフォルダを開く

## リポジトリ

- `github.com/TomoCLINIC/tomleditor`（public）
- ライセンス: MIT か Apache-2.0（Guigui を使うなら Apache-2.0 に揃えるのも手）
- 構成案

```
tomleditor/
  cmd/tomleditor/   # GUI のエントリポイント（Guigui 案）
  cmd/tomleditor-core/ # JSON で入出力する CLI（テスト用、Flutter 案では UI から呼ぶ）
  internal/
    schema/         # 設定ファイルの読み込み・検証
    tomledit/       # go-toml/unstable/edit のラッパー
    git/            # git コマンドの呼び出し（status, fetch, commit, push, rebase）
    preview/        # プレビュー用コマンドの起動・停止
    i18n/           # OS ロケール判定・文言
    ui/             # GUI（Guigui 案。ここだけ差し替え可能に）
  app/              # Flutter 案を選んだ場合の Flutter プロジェクト
  schema.json       # 設定ファイルの JSON Schema
  examples/         # 設定ファイルの例
  DRAFT.md
```

## マイルストーン

1. **M0**: リポジトリ作成、この DRAFT
2. **M1**: `schema` / `tomledit` を CLI で動かす（設定と TOML を読み、値を書き換えて差分を出す）
3. **M2**: GUI スパイク（Guigui と Flutter ＋ `tomleditor-core`）→ どちらで作るか決める
4. **M3**: git 連携（起動時の同期、commit、push、競合時の扱い）とプレビュー
5. **M4**: TomoCLINIC.github.io に設定ファイルを追加し、Publish のトリガーを変えて実データで試す
6. **M5**: 配布（GoReleaser、署名）と利用者向け手順書

## 未決事項

- [x] アプリ名: `tomleditor`
- [ ] UI を Guigui と Flutter のどちらで作るか（M2 で決める）
- [ ] 設定ファイルの名前と置き場所（`_tomleditor.toml`? `.github/tomleditor.toml`?）
- [ ] 入力のたびにファイルへ書き込むか、「プレビューに反映」ボタンを押したときだけにするか
- [ ] 保存（commit）と公開（push）を分けたままにするか、「保存して公開」もできるようにするか
- [ ] 起動時だけでなく、一定時間ごとにも origin を確認するか
- [ ] main に直接 push するか、PR を作ってレビューを挟むか
- [ ] Publish を push で動かすと、エンジニアの push でも公開されることを受け入れるか
- [ ] GitHub Desktop だけ入っている（`git` が PATH にない）利用者をサポートするか
- [ ] Apple Developer Program に入るか
- [ ] Linux 版を出すか
