<!-- tomleditor-download -->
## ダウンロード

下の Assets から、お使いのパソコンに合うものを選んでください。どれも git が入っている必要があります。

| パソコン | ファイル |
| --- | --- |
| Mac（Apple シリコン。Intel の Mac には対応していません） | `tomleditor-…-macos-arm64.zip` |
| Windows | `tomleditor-…-windows-amd64.zip`（Arm の Windows は `windows-arm64`） |
| Linux | `tomleditor-…-linux-amd64.tar.gz`（Arm は `linux-arm64`） |

### Mac

1. zip を開き、中の `tomleditor.app` を「アプリケーション」フォルダに移します。
2. 最初の 1 回だけ、Apple の確認を受けていないため「開けません」と表示されます。
   「システム設定」→「プライバシーとセキュリティ」の下の方にある「このまま開く」を押してください。
   （ターミナルを使える場合は `xattr -dr com.apple.quarantine /Applications/tomleditor.app` でも同じです）

### Windows

zip を展開し、`tomleditor.exe` を開きます。「Windows によって PC が保護されました」と表示されたら、
「詳細情報」→「実行」を押してください。

### Linux

展開して `tomleditor` を実行します。OpenGL と X11 のライブラリ（`libgl1`、`libx11-6` など）が必要です。

`tomleditor-core` は画面のないコマンドです（開発・確認用）。`SHA256SUMS` でファイルが壊れていないか確かめられます。
