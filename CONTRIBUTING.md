# Then の開発に参加する

## main への取り込み

変更は PR から取り込みます。最新の main を反映し、GitHub Actions の `build` が成功するまで待ちます。Windows リソースの再生成、全テスト、Windows・macOS・Linux のビルド、Windows x64 セットアップの作成が対象です。

## リリースの手順

1. PR で `internal/release/VERSION` を更新し、`go generate .` の結果、変更履歴、`docs/RELEASE_<版番号>.md` を含めます。リリース本文のリンクは絶対 URL を使います。
2. マージ後、[Go tests and builds](https://github.com/maybefix/Then/actions/workflows/go.yml) で **Run workflow** を開き、ブランチを `main` にして **Create a draft release** にチェックを入れます。タグは事前に作成しません。チェックを外すとビルドと成果物の保存までを試せます。
3. 検証を通った同じ実行のセットアップ EXE が下書きに添付されます。対象のコミット、説明、添付ファイル、動作を確認し、[Releases](https://github.com/maybefix/Then/releases) で人が **Publish release** を押します。

実行中に main が進んだ場合は最新の main からやり直します。同じ版のタグ・下書き・公開版があると作成を停止します。添付に失敗した場合は既存の下書きと実行ログを確認してください。自動上書きはしません。

## ローカル開発

起動用の main.go は直下にあり、画面と操作の実装は [internal/app](internal/app) にあります。アプリのテストを個別に実行する例は `go test ./internal/app -run TestWritingTreeNavigation` です。

Then は Go と MyGo で実装しています。Windows x64 を配布対象とし、macOS arm64 と Linux amd64 はクロスビルドを確認する構成です。Go のバージョンは [go.mod](go.mod) で指定しています。Windows で次のコマンドを実行すると、全テストと Windows x64 向けビルドを確認できます。

```powershell
go test -count=1 ./...
go build -trimpath -ldflags '-H=windowsgui' -o dist/Then.exe .
```

エディタの描画・入力を変更した場合は、対象の書字方向と Windows の表示倍率で確認してください。作品データに触れるテストでは試料フォルダーを使います。

- バージョンは [internal/release/VERSION](internal/release/VERSION) に記録します。版番号またはアイコンの変更時は `go generate .` で Windows リソースを再生成し、両方の `.syso` を確認します。
- 配布用 ZIP とチェックサムは `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-release.ps1 -AllPlatforms` で生成します。GitHub Actions の手動実行でも成果物を取得できます。
- PDF 書き出しを変更した場合は、Windows の WebView2 Runtime でプレビューとファイル出力を確認してください。同梱 Viewer を更新する場合は、対応するソースと第三者ライセンス告知を同時に更新します。 [第三者ライセンス](THIRD_PARTY_LICENSES/README.md)
- 移植時の検証と残る互換性の差は [COMPATIBILITY_PLAN.md](COMPATIBILITY_PLAN.md) に記録しています。Tauri 版の開発履歴、ソース、当時のビルド手順と操作マニュアルは旧版ブランチ [legacy/tauri](https://github.com/maybefix/Then/tree/legacy/tauri) を参照してください。

不具合報告にはバージョン、OS、再現手順を添えてください。変更を送るときは、対象の操作と確認結果を Pull Request に記載してください。 [Issues](https://github.com/maybefix/Then/issues)
