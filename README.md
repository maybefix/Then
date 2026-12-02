# Then

Then は、縦書きと横書きで原稿を書ける執筆アプリです。タイプライタースクロールで入力している行を画面の一定位置に保ちながら、原稿、アイデア、資料を一つの作品フォルダーで管理できます。

## ダウンロード

Windows x64 向けの配布物は GitHub Releases に掲載します。0.8.0 の公開後は `Then-0.8.0-windows-amd64.zip` を展開し、`ThenNative.exe` をそのまま起動するか、同梱スクリプトでユーザー領域へインストールします。 [GitHub Releases](https://github.com/maybefix/Then/releases) · [配布とインストール](DISTRIBUTION.md)

## 原稿を書く

- UTF-8 の Markdown やテキストを開き、縦書き・横書き、連続表示・ページ表示、原稿用紙を切り替えられます。
- ルビ、圏点、縦中横、見出し、コメント、Markdown の表を使えます。本文の自動保存、保存点、未保存編集の復旧にも対応します。
- 作品をライブラリにまとめ、アイデア投稿、資料、Canvas、コルクボードで構成を整理できます。
- 共通辞書と作品別辞書を用いた校正、投稿用テキスト、Word（DOCX）、PDF への書き出しが使えます。Windows で PDF をプレビュー・出力するには WebView2 Runtime が必要です。

## Tauri 版から乗り換える

旧版で原稿を保存して閉じ、作品フォルダーを控えてから、新しい Then で同じ作品を開けます。設定や履歴は「Tauri 版から引き継ぐ…」で選択してコピーします。未保存復旧記録と浮動パネル配置は旧版側に残ります。旧版と新版を併用する場合は、同じ作品を片方で閉じてからもう片方で開いてください。 [引き継ぎと復旧](DISTRIBUTION.md)

## 開発

Go と MyGo を使用しています。Windows x64 を配布対象とし、macOS arm64 と Linux amd64 はクロスビルドを確認する構成です。 [開発手順](CONTRIBUTING.md) · [変更履歴](CHANGELOG.md) · [第三者ライセンス](THIRD_PARTY_LICENSES/README.md)

Tauri 版の開発履歴、ソース、当時のビルド方法と操作マニュアルは旧版ブランチから参照できます。 [legacy/tauri](https://github.com/maybefix/Then/tree/legacy/tauri)
