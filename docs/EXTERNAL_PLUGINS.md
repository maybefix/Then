# Then の Go プラグイン

公式の Ticket・執筆セッション・伏線管理と外部プラグインは、同じ [pluginsdk](../pluginsdk/sdk.go) と IPC を使います。有効なプラグインごとに子プロセスが1つ起動します。公式版は Then 自身を専用引数で起動し、外部版はパッケージから取り出した実行ファイルを起動します。

## 導入と更新

ストアの「外部から追加」で、利用中の OS と CPU に合う .thenplugin ファイルか HTTPS URL を指定します。確認画面を開く段階では実行しません。同じ配布元の新しい版は詳細の「更新を確認」から導入できます。旧 WebAssembly 版と JSON 版は読み込まないため、作者による移植と再ビルドが必要です。

**信頼できる作者のプログラムだけを導入してください。** 子プロセスはログイン中の利用者の権限で動きます。表示される権限は Then の API に適用されます。OS 上のファイルやネットワークへのアクセスは制限しません。SHA-256 は破損検出用です。配布者の署名は検証しません。更新の起動に失敗したときは以前の版の復元を試みますが、外部コードが書き換えたファイルやデータは元に戻せません。

## サンプルを試す

Then のリポジトリ直下で次を実行します。Go のバージョンは [go.mod](../go.mod) を参照してください。

```sh
go run ./cmd/then-plugin -o uppercase.thenplugin ./docs/examples/go
```

生成物をストアに追加し、原稿で英字を選んで「大文字変換」を開きます。「選択文を変換」を押すと結果が棒グラフの下に表示されます。原稿はそのままです。

## 自作する

[サンプル](examples/go/transform.go) と [manifest.json](examples/go/manifest.json) を同じディレクトリに置きます。独立した Go モジュールで開発する場合は、そのディレクトリで次を実行します。最後のパスを手元の Then のルートに合わせてください。

```sh
go mod init example.org/myplugin
go mod edit -require=thennative@v0.0.0 -replace=thennative=../thennative
go mod tidy
```

- `package main` で `thennative/pluginsdk` を読み込み、Manifest、Activate、Deactivate を実装した型を `pluginsdk.Serve` に渡します。標準入出力は IPC 専用です。ログは標準エラー出力に送ります。
- ID は小文字の英数字とハイフンを使い、ドットで2区間以上に分けます。then.* と example.todo-board は予約済みです。版は 1.0.0 のように指定し、main は native-ipc にします。Manifest の戻り値は配布時の manifest.json と一致させます。
- Activate で [Host](../internal/plugin/native.go) にコマンド、パネル、画面、モーダル、イベント購読などを登録します。Host の呼び出しは SDK のコールバック内で同期的に行います。別の goroutine から直接呼ばないでください。応答が3秒を超えると本体が子プロセスを停止します。
- Then の配色に合わせるには MyGo の `style.Palette.Surface`、`Text`、`TextMuted`、`Accent`、`AccentText` などを使います。本体から子画面へテーマと表示倍率を渡します。独自に固定した色は切り替わりません。
- 描画関数では MyGo の部品、Signal、Dynamic、Draw と Painter を使用できます。子プロセスがオフスクリーンで描いた RGBA 画像を Then が合成し、ポインター、スクロール、キー、テキスト入力を転送します。画面の更新は入力や通知、時計の更新に連動します。独自の連続アニメーション、OS のクリップボード、子要素の読み上げ連携は保証していません。
- `go build -o then-plugin ./cmd/then-plugin` で作成ツールをビルドし、`then-plugin -o myplugin.thenplugin <ソースディレクトリ>` で梱包します。対象 OS・CPU ごとに作成します。実行ファイルの上限は96 MiB、ヘッダーは16 KiBです。
