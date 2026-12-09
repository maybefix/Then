# Then の配布と旧版からの引き継ぎ

この文書は、Go / MyGo ネイティブ版 **Then** の Windows 導入・更新・Tauri 版 Then との共存・設定の引き継ぎ・復旧経路、および macOS / Linux の配布方針をまとめたものです。

## 1. Tauri 版 Then との共存境界

Then は Tauri 版 Then（識別子 `local.then`）と実行ファイル・設定・未保存復旧領域を完全に分離しているため、Tauri 版を残したまま安全に試用・並行利用できます。作品フォルダーの原稿と対応する `.then/` データは、そのフォルダーを Go 版で開いて利用できます。切替前に作品フォルダーを `.then/` ごと控えてください。旧版に戻すときに保存形式の差が問題になる場合は、そのコピーを使用します。

| 項目 | Tauri 版 Then | Go 版 Then | 共存の扱い |
| --- | --- | --- | --- |
| 実行ファイル（Windows） | `%LocalAppData%\Then\Then.exe` | `%LocalAppData%\ThenNative\Then.exe` | 完全分離 |
| スタートメニュー | `Then` | `Then` フォルダー内の `Then` | 別のショートカット |
| 端末ローカル設定・履歴 | `%AppData%\local.then\app-state.json` | `%AppData%\ThenNative\app-state.json` | 完全分離（自動共有なし） |
| 共通テンプレート | `%AppData%\local.then\templates\` | `%AppData%\ThenNative\templates\` | 完全分離（引き継ぎ時に選択コピー可） |
| 未保存編集の復旧記録 | `%LocalAppData%\local.then\recovery\` | `%LocalAppData%\ThenNative\recovery\` | 完全分離 |
| 作品・ライブラリの可搬データ | `<ライブラリ>/.then/`・`<作品>/.then/` | `<ライブラリ>/.then/`・`<作品>/.then/` | **共通**（チェックポイント・進捗・校正辞書/無視リスト・キャンバス・書き出し前付け・Ticket プラグインデータ） |

同じ作品を開くときは、一方で原稿を保存し、作品を閉じてから他方で開いてください。原稿のほか、作品内の設定や Canvas なども両版が書き込みます。

## 2. Windows でのインストール・更新・アンインストール

### ポータブル実行（インストール不要）
開発用ビルドの `dist/Then.exe` は任意のフォルダーから直接起動できます。

### ユーザー領域への新規インストール（管理者権限不要）

最新リリースの `Then-<バージョン>-windows-amd64-setup.exe` をダウンロードし、ダブルクリックして案内に従います。 [最新のリリース](https://github.com/maybefix/Then/releases/latest)

リポジトリからビルドした実行ファイルを導入する場合は、リポジトリのルートで次を実行します。

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-windows.ps1
```

- `%LocalAppData%\ThenNative\Then.exe` に配置し、スタートメニューへ `Then` を登録します（デスクトップにも置く場合は `-DesktopShortcut` を指定）。
- Windows の「インストールされているアプリ」へユーザー単位（`HKCU`）で登録します。Tauri 版 Then の登録やファイルには一切触れません。
- 実行ファイルと同じフォルダーに任意の `fonts\` を置いて Noto CJK OTF を配置すると、PDF 書き出しの Vivliostyle プレビュー・出力で自動配信されます（未配置時は Windows 標準和文フォントを使用します）。PDF プレビュー・出力には Windows の WebView2 Runtime が必要です。

### 旧版からの移行と今後の更新
Tauri 版からはセットアップ EXE で Go 版を新規インストールします。Tauri 版の既存 NSIS インストールと共存できます。Go 版の更新時は Then を終了してから、新しいセットアップ EXE を実行します。

0.8.1 以降では、設定の **「Then について」** → **「更新を確認」** から GitHub の公開版を確認できます。Windows では、新版にセットアップが含まれていればダウンロードできます。Then を終了してからセットアップを実行してください。

- 実行中の `Then.exe` を検知すると安全のため停止を促します（`-Force` 指定時は自動終了して更新）。
- 一時ファイル経由で実行ファイルのみを原子的に差し替えます。`%AppData%\ThenNative\app-state.json`、共通テンプレート、未保存復旧データ、作品ライブラリはそのまま保持されます。

### アンインストール
Windows の「インストールされているアプリ」から「Then」を削除するか、次を実行します。

```powershell
powershell -ExecutionPolicy Bypass -File "%LocalAppData%\ThenNative\uninstall-windows.ps1"
```

- 既定ではアプリ本体・ショートカット・レジストリ登録のみを削除し、設定（`%AppData%\ThenNative`）と未保存復旧データは残します。
- 設定も含めて完全に消す場合のみ `-RemoveUserData` を付けます。Tauri 版 Then と作品ライブラリには一切触れません。

## 3. Tauri 版 Then からの設定・履歴の引き継ぎ

Tauri 版から乗り換えるときは、Then 内の **「Tauri 版から引き継ぐ…」** を使って、必要な項目だけを読み取り専用でコピーできます。

### 開き方
- 初回起動の **「ライブラリを準備します」** 画面下部
- **起動ポータル** 左側のアクションボタン
- **設定 → 「ファイルと起動」** → 「Tauri 版 Then からの引き継ぎ」
- **コマンドパレット**（`Ctrl+P` / `⌘+P`）→「Tauri 版 Then から引き継ぐ…」

### 選択して引き継げる項目
1. **最近開いた作品・ライブラリ**：`recentWorkspaces`・`lastWorkspacePath`・`lastFilePath`（既存の Go 版履歴と統合し、新しい順で最大12件保持）
2. **フォント・テーマ・エディタ設定**：66テーマ・UI/本文/見出しフォント・文字サイズ・行間・文字表示幅・縦横・ページ表示・原稿用紙・執筆サポート・ファイルと起動・キャンバス既定値・校正ルール（Go 版で使う項目のみ正規化してコピーし、未インストールフォントは警告を表示）
3. **前回開いていたタブ・カーソル位置・ツリー開閉**：作品ごとのタブ順とスクロール位置（`viewportState`）、原稿ごとのカーソル位置、フォルダー／見出しの開閉状態
4. **共通の校正辞書**：`proofreadTerms` を既存辞書と統合（重複表記をマージ）
5. **共通テンプレート**：`local.then/templates/` の `.txt` / `.md` をコピー（Go 版に同名ファイルがあれば上書きせずスキップ）

### 引き継ぎ対象外のもの
- **浮動パネルの位置と開閉状態**：Tauri 版は WebView2 プロファイル内の `localStorage`（LevelDB）に保存しているため自動読み取り対象外です。
- **未保存編集の復旧記録**：両版で形式と管理を分離しているため引き継ぎません。Tauri 版で未保存の原稿は先に Tauri 版で保存してから移行してください。

- **JavaScript プラグイン**：Go 版で動かすには個別移植が必要です。同梱の Ticket は既存の作品内ストレージとアンカーを利用します。

### 安全性と復旧経路
- Tauri 版の `app-state.json` および `templates/` は**読み取り専用**で開き、一切変更しません。
- 引き継ぎを実行する前に、既存の Go 版 `app-state.json` を同じフォルダーへ `app-state.before-tauri-import-YYYYMMDD-HHMMSS.json` として自動バックアップします。
- 完了画面の **「取り込み前の状態に戻す」** を押すと、Go 版の `app-state.json`・適用済み設定・新規コピーしたテンプレートを1クリックで取り込み前へ復元できます。
- 作品ごと旧版に戻す場合は Go 版を閉じ、新版で書いた原稿を別の場所に控えてから、切替前の作品コピーを旧版で開きます。設定の取り消しの対象は端末の設定とテンプレートです。

## 4. 配布パッケージの作成と OS 別対応状況

### Microsoft Store 向け Windows x64 MSIX

Microsoft Store への対応は延期中です。以下は再開時のパッケージ作成手順です。

Partner Center で製品名を予約し、「製品 ID」の `Package/Identity/Name`、`Package/Identity/Publisher`、`PublisherDisplayName` を取得します。Windows SDK の MakeAppx.exe と現在の Windows x64 版 `dist/Then.exe` を用意して、各値を指定します。

```powershell
powershell -NoProfile -File .\scripts\build-store-msix.ps1 -IdentityName '<Name>' -Publisher '<Publisher>' -PublisherDisplayName '<PublisherDisplayName>'
```

生成した `dist/Then-<version>-windows-amd64.msix` を Partner Center のパッケージ欄にアップロードします。バージョンは `internal/release/VERSION` の末尾に `.0` を付けた値です。審査の前に、作品フォルダーの読み書き、設定の保存と復元、日本語 IME、WebView2 を使う PDF プレビュー、同一 ID のパッケージによる更新を確認します。MSIX 版の更新は Microsoft Store のライブラリから行います。 [パッケージのアップロード](https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/msix/upload-app-packages)

### Windows 配布パッケージ（ZIP + SHA256SUMS）の作成

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1 -AllPlatforms
```

`dist/` に `Then.exe`、`Then-<バージョン>-windows-amd64.zip`、`SHA256SUMS.txt`（および `-AllPlatforms` 時は macOS arm64 / Linux amd64 バイナリ）を生成します。
ZIP には配布ガイド、インストール・アンインストール用スクリプト、第三者ライセンスを同梱します。公開前の成果物はローカルまたは GitHub Actions の手動実行から取得できます。

セットアップ EXE を作るには、Windows x64 の ZIP と NSIS の `makensis.exe` を用意します。

```powershell
$version = (Get-Content .\internal\release\VERSION -Raw).Trim()
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-windows-installer.ps1 -PackagePath ".\dist\Then-$version-windows-amd64.zip"
```

`makensis.exe` が PATH にないときは `-Makensis` でフルパスを指定できます。セットアップ EXE は既定で ZIP と同じフォルダーに生成されます。

### OS 別 QA・公開方針

| OS / Arch | ビルド確認 | 実機 QA 状況 | 公開方針 |
| --- | --- | --- | --- |
| Windows x64 | 済み（`dist/Then.exe`） | 起動・描画・IME・保存・Vivliostyle PDF・プラグイン確認済み | NSIS セットアップ EXE を配布 |
| macOS arm64 | クロスビルド済み（`dist/then-native-writing-darwin-arm64`） | 未確認（実機での起動・日本語 IME・保存の確認が必要） | 実機 QA 完了後に公開 |
| Linux amd64 | クロスビルド済み（`dist/then-native-writing-linux-amd64`） | 未確認（GTK 3 実機での起動・日本語 IME・保存の確認が必要） | 実機 QA 完了後に公開 |
