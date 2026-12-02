# Then の開発に参加する

Go のバージョンは [go.mod](go.mod) で指定しています。Windows で次のコマンドを実行すると、全テストと Windows x64 向けビルドを確認できます。

```powershell
go test -count=1 ./...
go build -trimpath -ldflags '-H=windowsgui' -o dist/ThenNative-writing.exe .
```

エディタの描画・入力を変更した場合は、対象の書字方向と Windows の表示倍率で確認してください。作品データに触れるテストでは試料フォルダーを使います。

- バージョンは [internal/release/VERSION](internal/release/VERSION) に記録します。版番号またはアイコンの変更時は `go generate .` で Windows リソースを再生成し、両方の `.syso` を確認します。
- 配布用 ZIP とチェックサムは `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build-release.ps1 -AllPlatforms` で生成します。GitHub Actions の手動実行でも成果物を取得できます。
- PDF 書き出しを変更した場合は、Windows の WebView2 Runtime でプレビューとファイル出力を確認してください。同梱 Viewer を更新する場合は、対応するソースと第三者ライセンス告知を同時に更新します。 [第三者ライセンス](THIRD_PARTY_LICENSES/README.md)
- 移植時の検証と残る互換性の差は [COMPATIBILITY_PLAN.md](COMPATIBILITY_PLAN.md) に記録しています。旧版のソースとビルド手順は [legacy/tauri](https://github.com/maybefix/Then/tree/legacy/tauri) を参照してください。

不具合報告にはバージョン、OS、再現手順を添えてください。変更を送るときは、対象の操作と確認結果を Pull Request に記載してください。 [Issues](https://github.com/maybefix/Then/issues)
