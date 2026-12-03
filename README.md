# Then Native Prototype

Then のネイティブ化を検証する縦書き・横書きテキストエディタです。Go と MyGo Native UI で、本文の描画、カーソル、範囲選択、IME の座標を共通の組版結果から求めます。

## 起動

Windows x64 で `dist/ThenNative-writing.exe` を開くと、起動ポータルが表示されます。ここから前回のライブラリ・作品に戻るか、新しい原稿を始めるか、フォルダを開きます。執筆画面では、左上のファイルメニューから UTF-8 の原稿を開けます。実行ファイルに原稿のパスを渡すと、ポータルを経ずにその原稿を開きます。 [起動ポータルとライブラリの準備](#起動ポータルとライブラリの準備)

トップバーの縦横切替で、選択と Undo 履歴を保ったまま本文の向きを変えられます。トップバーの「設定」では、本文フォント、文字サイズ、行間、文字表示幅、タイプライターの固定位置とガイド、行番号、ファイルパス表示を調整できます。テーマと設定は起動中の各タブに適用されます。

作品の資料フォルダー内のノートは、分割ペインでも横書きの連続表示で開きます。ノートでは原稿用紙とタイプライタースクロールを解除します。

「設定」→「執筆サポート」で「固定位置への移動を滑らかにする」をオンにすると、連続表示のタイプライタースクロールが固定位置まで滑らかに追従します。既定はオフで、固定位置へ即時に移動します。

| 操作 | 入力 |
| --- | --- |
| キャレット移動 | 縦書きでは ↑・↓で前後の文字、←・→で隣の列。横書きでは ←・→で前後の文字、↑・↓で隣の行。Home・End で表示行の先頭・末尾 |
| 選択 | ドラッグ、Shift+クリック、Shift+方向キー。Ctrl/⌘+A で全選択 |
| 編集 | Enter で改行。Backspace・Delete で削除 |
| クリップボード | Ctrl/⌘+C・X・V でコピー・切り取り・貼り付け |
| Undo・Redo | Ctrl/⌘+Z、Ctrl/⌘+Shift+Z。Ctrl/⌘+Y でも Redo |
| スクロール | ホイール、本文のスクロールバー、Page Up・Page Down。縦書きは下辺のバーで横へ、横書きは右辺のバーで縦へ進む |
| タイプライター | 編集やキャレット移動時に現在の表示行を固定位置へ表示 |
| ファイル | ファイルメニュー、または Ctrl/⌘+N・O・S。保存先のある原稿は編集の 700 ms 後に自動保存。別名で保存、テンプレートに登録、原稿を整える、エクスポート、ヘルプもファイルメニューから操作 |
| 左右分割 | ツリーのファイル行・タブの右クリック「隣のペインで開く」、タブの「左右に分割」、またはタブ／コマンドパレットの「同じファイルを並べて表示」。ペインの見出しで入れ替え・解除 |
| 前後原稿リンク・連続編集 | 設定「執筆サポート」の「前後の原稿へのリンクを表示」（既定オン）で本文の端に前後原稿リンクを表示（Alt+PageUp/PageDown でも移動）。トップバー画面モード切替「連続編集」またはフォルダ右クリック「連続編集で開く」でフォルダ配下の複数原稿を境界罫線付きで連続編集（Ctrl/⌘+F で横断検索・置換、原稿用紙・ページ表示はファイルごとに新規ページ開始） |
| タブ | Ctrl+Tab／Ctrl+Shift+Tab または Ctrl+Page Down／Page Up で切替。タブの中クリック（ホイール押し込み）または Ctrl/⌘+W で閉じ、Ctrl/⌘+Shift+T で保存先のある直前のタブを開き直す |
| 検索・置換 | 左下のパネル一覧で「検索」を選ぶ。Ctrl/⌘+F でファイル内検索ポップオーバー。F3 で次、Shift+F3 で前、Esc で閉じる |
| ファイル・見出し | 左下のパネル一覧で「ファイル・見出し」を開き、上部のメニューで「ファイルツリー」と「この文書の見出し」を切り替える。Ctrl/⌘+Shift+O で見出し一覧を開閉 |

日本語 IME は OS 側で切り替えます。未確定文字の右側に線を描きます。変換・候補選択・確定・取消には OS の IME のキーを使います。

Windows では、縦書きは画面内に見えている選択・変換範囲の右下、横書きは変換位置がある行の下に候補一覧の基準点を渡します。画面端などでの最終配置は OS の IME が決めます。選択語句の再変換では、選択箇所と近くの文脈を IME に渡します。

### 起動ポータルとライブラリの準備

起動ポータルの左側にはロゴと「前回の執筆を続ける」「新しい原稿を始める」「フォルダを開く」が固定表示されます。右側の「最近のライブラリ・プロジェクト」には、開いたライブラリと作品が新しい順に並び、項目が多いときは右側の一覧だけをスクロールできます。前回の作品に「前回」、ライブラリ外の作品に「取り込みが必要」と表示されます。「履歴を消去」で一覧と前回の記録を消します。下部の「次回から前回のライブラリ・作品を直接開く」をオンにすると、次回の起動では前回の作品を直接開き、前回のタブとパネル配置を戻します。前回の作品がライブラリ外のとき、または削除されて読めないときは、ポータルに理由とフルパスを表示します。

作品はライブラリの中で開きます。ライブラリ外の作品フォルダーを開くと、取り込み先を選ぶ「ライブラリへの取り込みが必要です」が出ます。選択肢は、最近開いたライブラリへの取り込み、別のライブラリへの取り込み、新しいライブラリを作っての取り込みの3つです。ポータル、ファイルメニュー、ファイルツリーのどの「フォルダを開く」でも同じです。ライブラリをまだ開いたことがない場合は「ライブラリを準備します」画面になります。ライブラリ名（既定は「わたしの作品集」）、作成する場所（既定はドキュメント）、取り込む作品を確かめて「作成して N件を取り込む」を押します。同じ名前のフォルダーがある場合は作成せず、そのフルパスを表示します。

取り込みでは、元のフォルダーを読むだけで、書き込みません。ライブラリの `.then/importing` にコピーし、フォルダー数、ファイル数、全ファイルのサイズと SHA-256 を元と照合します。照合が済んだら作品名でライブラリ直下に置き（同名があれば「名前 (2)」）、`.then/library.json` の `projectOrder` の末尾に加えます。途中で失敗したときは作りかけのコピーを削除し、削除できなかったときは残った場所をフルパスで表示します。取り込み後は、原稿タブを開かずに取り込んだ作品のホームを表示します。最近編集した文書から原稿を選べます。

Go 版の起動時の状態は `%AppData%\ThenNative\app-state.json` に保存します。Tauri 版の設定ファイル（`%AppData%\local.then\app-state.json`）は自動で書き換えません。乗り換え時に「Tauri 版から引き継ぐ…」（初回準備画面・起動ポータル・設定「ファイルと起動」・コマンドパレット）から、最近開いた作品・フォントやテーマなどの設定・前回開いていたタブとカーソル位置・共通の校正辞書・共通テンプレートを選んで読み取り専用でコピーできます。取り込み前に Go 版の現在の設定を自動バックアップし、完了画面から1クリックで元に戻せます。検証では環境変数 `THEN_NATIVE_STATE_DIR` で Go 版の保存先、`THEN_TAURI_STATE_PATH` で引き継ぎ元を変えられます。 [再起動後のタブとパネル配置](#再起動後のタブとパネル配置) · [配布・共存ガイド](DISTRIBUTION.md)

### 再起動後のタブとパネル配置

作品の原稿タブの並びとアクティブなタブ、原稿ごとのカーソル位置とスクロール位置、浮動パネルの開閉・位置・寸法・重なりと「ファイルツリー」「この文書の見出し」の切替、ツリーの「原稿」「素材」の段とフォルダー・ファイル行の見出しの開閉、縦書き・横書きを保存し、次の起動で戻します。「次回から前回のライブラリ・作品を直接開く」をオンにした起動、ポータルの「前回の執筆を続ける」、ポータルや「フォルダを開く」から作品を開いたときに、その作品の保存したタブを開きます。保存したタブがなければ、前回の原稿を1枚開くか作品ホームを表示します。

原稿の名前が変わったり移動したりしていても、同じファイル（Windows のファイル ID）か同じ内容のものが1つだけなら、そのタブを開き直してカーソル位置も引き継ぎます。見つからない原稿のタブは除き、「移動したタブ 1件を追跡しました / 見つからないタブ 1件を除外しました」のように通知します。作品のフォルダーがなくなっていれば、ポータルに理由とフルパスを表示します。カーソル位置は、本文の長さが保存時と同じときだけ戻します。スクロール位置は、さらに書字方向が同じで、タイプライターがオフのときに戻します。

保存の形式は Tauri 版の `app-state.json`（`documentTabsByWorkspace`、`cursorPositions`、`collapsedFolderPathsByWorkspace`、`settings.writingMode` など）に合わせ、Tauri が WebView に保存するパネル配置は同じ形で `floatingPanels` に入れます。状態ファイルの知らない項目はそのまま残し、以前の Go 版の形式（最上位の `skipStartupPortal`）も読みます。Tauri 版からの引き継ぎは「Tauri 版から引き継ぐ…」で明示的に選んだ項目だけをコピーします（浮動パネル配置は WebView2 領域にあるため対象外）。 [保存項目と Tauri との比較](COMPATIBILITY_PLAN.md#段階3の続き-再起動後のタブとパネル配置の復元2026年11月28日)

Tauri 0.7.0 開発版 `6b8766b` のネイティブ版（別のアプリ識別子）でも、タブの順序とアクティブなタブ、検索パネルの位置、ファイル・見出しの最小化、縦書きのスクロール位置が再起動後に戻り、改名・削除した原稿で同じ通知が出ることを確認しました。Tauri の操作は1回の試行で33秒でした。

| 表示条件 | 再起動後 | 改名・削除の後 |
| --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-session-native-standard-vertical-restored.png) · [Go](dist/writing-panels/go-session-standard-vertical-restored.png) | [Tauri](dist/writing-panels/tauri-session-native-standard-vertical-moved-missing.png) · [Go](dist/writing-panels/go-session-standard-vertical-moved-missing.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-session-native-narrow-horizontal-restored.png) · [Go](dist/writing-panels/go-session-narrow-horizontal-restored.png) | — |

狭幅の Tauri 画像では、試行の操作でファイル・見出しの最小化ボタンが検索パネルの下になって押せず、開いたまま残っています。Tauri には「アイデア」などの補助パネルがあり、保存値のない最初の起動では旧版の右サイドバーの設定から開きます。

### 左右分割

ツリーのファイル行の右クリック「隣のペインで開く」、またはタブの右クリック「隣のペインで開く」「左右に分割」で、アクティブな原稿の隣に別の原稿を並べます。また、タブの右クリックやコマンドパレットの「同じファイルを並べて表示」で、同じ原稿の離れた箇所を一時的に左右へ並べて同時に閲覧・編集できます（両ペインで本文と Undo 履歴を共有し、カーソルとスクロール位置は独立して保持します）。タブ列は1本のままで、アクティブなペインのタブが選ばれます。隣のペインをクリックするとその側がアクティブになり、検索・置換、Ctrl/⌘+F、パンくずはアクティブなペインを対象にします。アクティブなペインの見出しにある「左右のペインを入れ替える」と「分割表示を解除」（×）、区切りのドラッグと ←→（25〜75%）、ダブルクリック（50%）で操作します。分割は保存せず、再起動後は1枚の表示に戻ります。 [仕様と Tauri との比較](COMPATIBILITY_PLAN.md#段階3の続き-本文の左右分割外部変更自動保存と復旧2026年11月29日)

### 自動保存と外部変更

保存先のある原稿は、最後の編集から 700 ms 後に自動で保存します（設定はありません）。Ctrl/⌘+S と「保存」はすぐ保存し、名称未設定のタブは「別名で保存」で保存先を決めます。ウィンドウを閉じるときは、保存先のある未保存の原稿を書いてから閉じます。

開いている原稿やフォルダーは監視しません（Tauri 版と同じ）。ほかのアプリで原稿が書き換えられていると、次の保存で書き込みをやめ、その原稿がアクティブなときに「ほかのアプリでファイルが変更されました」と尋ねます。「ファイルの内容を読み込む」で編集を捨ててファイルの内容に、「この内容で上書きする」で編集中の本文で上書きします。どちらも消える側（読み込みでは編集中の本文、上書きではファイルの内容）を先に作品のチェックポイントに入れ、入れられなければ中止して「チェックポイントに保存できなかったため、読み込みませんでした」（上書きでは「上書きしませんでした」）と通知します。作品の外の原稿は入れる場所がないので、そのまま進みます。閉じた場合は、次に編集して保存するときにまた尋ねます。原稿が削除・改名されていたときは保存できない旨をステータスバーに出し、編集はタブに残します。ツリーは、フォルダの右クリック「開く」、パンくずのフォルダ、作品を開いたときとファイル操作のあとに読み直します。

### 復旧

未保存の編集がある原稿は、`%LocalAppData%\ThenNative\recovery`（`THEN_NATIVE_STATE_DIR` を渡したときはその下の `recovery`）に本文を記録し、保存が済むと消します。アプリが正常に閉じなかった場合、次の起動で「保存されていない編集が残っています」と原稿の名前・パスを示します。原稿が前回のままなら「未保存の変更として開く」でタブに未保存の変更として戻し（次の編集まで保存しません）、ほかのアプリで変わっていれば、その原稿の作品を開いたときに尋ね、「チェックポイントに保存」で作品のチェックポイントに入れて「チェックポイントに保存しました」と通知します（「見る」でチェックポイント画面を開きます）。原稿が見つからなければ「新しいタブで開く」で別のタブに出します。原稿は確認するまで書き換えません。「破棄」で記録を消し、閉じた場合は次の起動でまた尋ねます。Tauri 版の recovery とは場所と形式を分けています。

Tauri 0.7.0 開発版 `6b8766b` のネイティブ版でも、分割の入り方・見出し・焦点の移り方・検索ポップオーバーの位置、700 ms 後の自動保存、外部での書き換えのダイアログと選択肢の結果、削除時にダイアログを出さないこと、強制終了後の復旧のダイアログと「未保存の変更として開く」の結果が同じになることを確かめました。Tauri の操作は1回の試行で43秒でした。

| 表示条件 | 分割 | 外部での書き換え | 復旧 |
| --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-split-standard-vertical.png) · [Go](dist/writing-panels/go-split-standard-vertical.png) | [Tauri](dist/writing-panels/tauri-conflict-standard-vertical.png) · [Go](dist/writing-panels/go-conflict-standard-vertical.png) | [Tauri](dist/writing-panels/tauri-recovery-standard-vertical.png) · [Go](dist/writing-panels/go-recovery-standard-vertical.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-split-narrow-horizontal.png) · [Go](dist/writing-panels/go-split-narrow-horizontal.png) | — | — |

Tauri との違いは、背景のタブも自動保存すること、閉じるときに未保存の原稿を書くこと（Tauri は書かずに復旧の記録に残します）、削除時の文言（Tauri は `failed to write text file: file not found`）です。外部で変わった原稿の復旧で「チェックポイントに保存」を選ぶと、Tauri は起動直後だと作品の解析が終わっていないため「チェックポイントを作るには原稿の解析完了が必要です」で失敗し、記録を残して次の起動でまた尋ねます。Go は原稿を直接読むので、その場で保存できます。 [チェックポイントとの連携の記録](COMPATIBILITY_PLAN.md#段階3の続き-チェックポイント外部変更復旧との連携パンくずのドラッグ2026年11月29日)

### チェックポイント（保存点）

作品の原稿と素材のテキストファイルの本文と、フォルダの並び順を保存点として残します。保存先は作品の `.then/checkpoints/<id>.json` で、Tauri 0.7.0 開発版 `6b8766b` と同じ場所・形式（スキーマ版 1、作品からの相対パス）です。そのため同じ作品を Tauri 版と行き来しても一覧と中身が保たれます。名前とメモを書き換えるときは、Go が知らない項目も残します。

- 作る：Ctrl/⌘+Shift+S、トップバーの「今の状態を保存点にする」、ファイル・見出しパネルの「チェックポイント」欄の「＋」、保存点がないときのステータスバー「保存点なし」、ファイルメニューから作れます。名前は「2026/11/29 09:05」の形になり、通知「保存点「…」を作りました」の「見る」でチェックポイント画面を開きます。チェックポイント画面では名前を付けて作れます。
- 見る：ステータスバーの「保存点 2分前 · +120字」は、最後の手動の保存点と現在の字数の差です。押すと画面が開きます。パネルの欄の項目、「すべて見る」「チェックポイント画面で見る」、ファイルメニューの「チェックポイントを開く」からも開けます。画面の左は日付ごとの一覧で、名前・メモで絞り込み、自動退避の表示を切り替えられます。右は比較先（現在のプロジェクト、ひとつ前の保存点、ほかの保存点）との差分で、「変わった所だけ」と「左右に並べる」を切り替えます。移動・改名した原稿は本文の近さから推定し、「移動」「名前変更」と表示します。
- 戻す：全体を戻す「この時点に戻す」（保存点のあとで加わった原稿はごみ箱へ移ります）、「このファイルだけ戻す」、「並び順だけ戻す」があります。どれも先に今の状態を「復元前の退避」として保存し、新しい3件まで残します。原稿の BOM・フロントマター・改行形式は保ち、本文だけを戻します。
- 名前とメモの編集と削除は、画面の「…」とパネルの欄の「･･･」から行います。復元前の退避は削除できません。
- 同期の衝突：画面を開くたびに保存点を読み直します。別の端末で同じ版が書き換えられた、版が古くなった、削除した保存点が再び現れたといった食い違いを見つけると、通知して保存点の書き込みを止めます。食い違いがなくなれば再開し、内容が変わっていれば「同期されたチェックポイントを再読込しました」と通知します。

Tauri のネイティブ版でも、Go の作った保存点が一覧に出て字数が一致すること、作成の通知と「見る」、画面の要約・比較の向き・字数、「このファイルだけ戻す」の確認文とバナー、狭い幅で一覧と差分を縦に積むことを確かめました。Tauri で作った保存点を Go が読んで名前とメモを変え、Tauri に戻しても、一覧と中身が保たれました。ウィンドウが前面に戻ったときにも、作品の進捗とともに読み直します。パネルの欄の「･･･」の規模は、Tauri と同じく設定 `countWhitespace` に従い、空白を数えるとき（既定）は空白を含めた字数を出します。Tauri との違いは、旧版の `app-state.json` の `snapshots` から移さないこと、モードの切り替えがないためファイルメニューから開くこと、ツリーの `fileId`・`contentHash` を保存点に書かないことです。 [仕様と比較の記録](COMPATIBILITY_PLAN.md#段階3の続き-チェックポイント外部変更復旧との連携パンくずのドラッグ2026年11月29日)

| 表示条件 | チェックポイント画面 | ファイル・見出しパネルの欄 |
| --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-checkpoint-studio-standard-vertical.png) · [Go](dist/writing-panels/go-checkpoint-studio-standard-vertical.png) | [Tauri](dist/writing-panels/tauri-checkpoint-panel-standard-vertical.png) · [Go](dist/writing-panels/go-checkpoint-panel-standard-vertical.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-checkpoint-studio-narrow-horizontal.png) · [Go](dist/writing-panels/go-checkpoint-studio-narrow-horizontal.png) | — |

試料は両版で違います（Go はセッションの試料、Tauri はファイル操作の試料）。Tauri のパネルの画像は Go の作った保存点が1件の状態、Go の画像は戻す操作を3回した後の状態です。

Tauri 0.7.0 開発版 `0f39abe` のネイティブ版（別のアプリ識別子）と Edge プレビュー、Go の MyGo Tester で同じ試料を操作しました。ポータルと準備画面の文言、ボタン、遷移先、取り込みの選択肢と結果の文言は一致しました。標準幅では「前回の執筆を続ける」が Tauri の (52, 339.9)・327 × 64 DIP に対し Go は (52, 340.6)・327 × 64 DIP、準備画面の幅は両版とも 640 DIP です。Tauri と Go はともに取り込み後に作品ホームを表示します。Tauri は `library.json` を取り込み前のまま保ち、Go は `projectOrder` に取り込んだ作品を追加します。 [操作の記録・実測値・残った差](COMPATIBILITY_PLAN.md#段階3の続き-起動ポータルとライブラリの準備取り込み2026年11月28日)

| 表示条件 | 起動ポータル | 前回がライブラリ外 | 取り込み先の選択 | 準備画面 | 取り込み後の執筆画面 | 前回が削除済み |
| --- | --- | --- | --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-portal.png) · [Go](dist/writing-panels/go-portal-standard-vertical-portal.png) | [Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-outside-alert.png) · [Go](dist/writing-panels/go-portal-standard-vertical-outside-alert.png) | [Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-import-choice.png) · [Go](dist/writing-panels/go-portal-standard-vertical-import-choice.png) | [Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-setup.png) · [Go](dist/writing-panels/go-portal-standard-vertical-setup.png) | [Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-imported-editor.png) · [Go](dist/writing-panels/go-portal-standard-vertical-imported-editor.png) | [Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-deleted.png) · [Go](dist/writing-panels/go-portal-standard-vertical-deleted.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Tauri](dist/writing-panels/tauri-portal-standard-horizontal-portal.png) · [Go](dist/writing-panels/go-portal-standard-horizontal-portal.png) | [Tauri](dist/writing-panels/tauri-portal-standard-horizontal-outside-alert.png) · [Go](dist/writing-panels/go-portal-standard-horizontal-outside-alert.png) | [Tauri](dist/writing-panels/tauri-portal-standard-horizontal-import-choice.png) · [Go](dist/writing-panels/go-portal-standard-horizontal-import-choice.png) | [Tauri](dist/writing-panels/tauri-portal-standard-horizontal-setup.png) · [Go](dist/writing-panels/go-portal-standard-horizontal-setup.png) | [Tauri](dist/writing-panels/tauri-portal-standard-horizontal-imported-editor.png) · [Go](dist/writing-panels/go-portal-standard-horizontal-imported-editor.png) | [Tauri](dist/writing-panels/tauri-portal-standard-horizontal-deleted.png) · [Go](dist/writing-panels/go-portal-standard-horizontal-deleted.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Tauri](dist/writing-panels/tauri-portal-narrow-vertical-portal.png) · [Go](dist/writing-panels/go-portal-narrow-vertical-portal.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-vertical-outside-alert.png) · [Go](dist/writing-panels/go-portal-narrow-vertical-outside-alert.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-vertical-import-choice.png) · [Go](dist/writing-panels/go-portal-narrow-vertical-import-choice.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-vertical-setup.png) · [Go](dist/writing-panels/go-portal-narrow-vertical-setup.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-vertical-imported-editor.png) · [Go](dist/writing-panels/go-portal-narrow-vertical-imported-editor.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-vertical-deleted.png) · [Go](dist/writing-panels/go-portal-narrow-vertical-deleted.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-portal-narrow-horizontal-portal.png) · [Go](dist/writing-panels/go-portal-narrow-horizontal-portal.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-horizontal-outside-alert.png) · [Go](dist/writing-panels/go-portal-narrow-horizontal-outside-alert.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-horizontal-import-choice.png) · [Go](dist/writing-panels/go-portal-narrow-horizontal-import-choice.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-horizontal-setup.png) · [Go](dist/writing-panels/go-portal-narrow-horizontal-setup.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-horizontal-imported-editor.png) · [Go](dist/writing-panels/go-portal-narrow-horizontal-imported-editor.png) | [Tauri](dist/writing-panels/tauri-portal-narrow-horizontal-deleted.png) · [Go](dist/writing-panels/go-portal-narrow-horizontal-deleted.png) |

標準幅・縦書きの Tauri はネイティブ版、それ以外の Tauri は Edge プレビューの画像です。標準幅・縦書きでは、名前の重複（[Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-setup-collision.png) · [Go](dist/writing-panels/go-portal-standard-vertical-setup-collision.png)）、作成と取り込みの完了（[Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-setup-finished.png) · [Go](dist/writing-panels/go-portal-standard-vertical-setup-finished.png)）、取り込みの失敗（[Tauri](dist/writing-panels/tauri-portal-native-standard-vertical-import-failed.png) · [Go](dist/writing-panels/go-portal-standard-vertical-import-failed.png)）も撮影しました。

### プロパティ

下部の「パネル一覧」から「プロパティ」を開くと、本文に出ている原稿（左右分割では操作中の側）のフロントマターを、名前と値の行で編集できます。Tauri 0.7.0 開発版 `6b8766b` と同じ規則で読み書きし、変えたプロパティの行だけを書き換えます。ほかの行、コメント、書式、原稿の BOM・改行形式・本文はバイト単位でそのままです。

- 見出しの行：件数（なければ「空」）、YAML のエラー数、「YAMLで編集」、「項目のセットを追加」（組み込みの「記事」と、作品の `.then/templates` とアプリの `templates` フォルダーのテンプレートのうちプロパティを持つもの）、「プロパティを追加」（+）、「プロパティをすべて削除」（×、確認あり）。
- 行：型のアイコン（テキスト・リスト・数値・チェックボックス・日付・日時）、名前、値、削除。名前の変更、値の変更は Enter かフォーカスを外したときに書き込みます。リストは項目ごとに外せ、空の欄の Enter で足し、Backspace で最後の項目を外します。値を失う型の変更は「値を消して…にする」「…のままにする」で確かめます。選んだ型はライブラリの `.then/library.json` の `propertyTypes` に覚え、ほかの項目は残します。`synopsis`・`materials`・`sourceCards` は「概要」「素材」「元のカード」と表示し、名前は変えられません。
- フォームで表せない値（入れ子、複数行の文字列、別名、タグ、コメントを含む値、覚えた型と合わない値）は、書かれたまま表示して「ソースで編集」を出し、書き換えません。YAML が壊れているときは「N行目」とエラーの文、「ソースで修正」を出し、フォームからは書きません。YAML の表示では、正しい YAML になった時点で書き込み、壊れている間の下書きはタブごとに残して原稿には書きません。
- プロパティの変更は本文の編集と同じく未保存になり、自動保存と復旧の記録に入ります。本文の Undo 履歴には入らず、パネルのボタンなどにフォーカスがあるときの Ctrl/⌘+Z・Ctrl/⌘+Shift+Z・Ctrl+Y でプロパティだけを戻します。Escape で本文にフォーカスを戻します（パネルは閉じません）。
- リストの値を押すと、検索パネルに `[キー:値]` が入り、文書を検索していた場合は「作品」に切り替わります。条件だけの検索ではファイルごとに1行と合ったプロパティ値を表示します。本文の語句を一緒に入力すると、条件に合う原稿の本文を検索します。正規表現を有効にすると括弧は正規表現の一部になります。

### この場面

「この場面」は本文に出ている原稿の情報です。Tauri と同じく、見出しで区切った範囲ではなく原稿1つが「場面」で、カーソルの位置には連動しません（左右分割では操作中の側）。

- 概要：フロントマターの `synopsis` を編集します。改行は入れず、Enter かフォーカスを外したときにプロパティと同じ方法で書き込みます。複数行の値など、書き換えられない概要は読むだけです。
- 進捗：作品の中の原稿（素材・作品の外・無題のタブは除く）に、未・執・推・完・ア の5つを出し、選ぶと作品の `.then/project.json` の `fileProgress` に保存します（`revision` を上げ、知らない項目は残す）。ツリーの印もすぐ変わります。読んだ後に別の端末などで `project.json` が進んでいたときは、新しい版に書いて「同期された最新状態へ進捗変更を再適用しました」と通知します。
- 素材：作品の原稿に関連付けたノートを件数付きで表示します。＋から探すか、ファイルツリーの素材ノートを欄にドロップします。ツリーで Ctrl/⌘ を押しながら複数のノートを選んでドラッグすると、ツリーの表示順でまとめて加わります（既にあるノートと、名前をリンクに書けないノートは除きます。開いている原稿が選択に残っていると受け付けません）。名前を押すと開き、×で関連付けを外します。候補が複数ある場合は行き先を選び、編集できる行では名前を直して開けます。直した後に原稿のタブを閉じても、通知の「元に戻す」でファイルへ書き戻せます（その間にファイルが変わっていれば戻しません）。コメントなどを含む書き換え不能なリストからもリンクを開けます。変更は原稿のフロントマターの `materials` に入ります。
- ウィンドウが前面に戻ったときに、作品の進捗とチェックポイントを読み直します。変わっていれば「同期されたプロジェクト状態を再読込しました」、版が戻っていれば Tauri と同じ文言で通知して、以後の進捗とチェックポイントの書き込みを止めます。

日付・日時は文字の入力欄です。YAML の同じ箇所に複数のエラーがあるときは最初の1件だけを出すことがあります。Go は進捗変更時に `project.json` の未知の項目を残します。 [プロパティと概要・進捗の比較](COMPATIBILITY_PLAN.md#段階4の着手-プロパティとこの場面2026年11月29日)

| 表示条件 | プロパティ | YAML のエラー | この場面 |
| --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-aux-properties-standard-vertical.png) · [Go](dist/writing-panels/go-aux-properties-standard-vertical.png) | — | [Tauri](dist/writing-panels/tauri-aux-scene-standard-vertical.png) · [Go](dist/writing-panels/go-aux-scene-standard-vertical.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-aux-properties-narrow-horizontal.png) · [Go](dist/writing-panels/go-aux-properties-narrow-horizontal.png) | [Tauri](dist/writing-panels/tauri-aux-yaml-narrow-horizontal.png) · [Go](dist/writing-panels/go-aux-yaml-narrow-horizontal.png) | — |

試料は両版で違います（Go はセッションの試料、Tauri はファイル操作の試料に Go で `goKey` を足したもの）。

### つながり

本文に出ているファイルを指すファイルが分かります。左右分割では操作中の側について表示します。素材ノートを開くと「原稿に登場」と「リンク元」を出し、原稿を開くと「リンク元」を出します。リンクが書かれた箇所と回数を行に表示し、行を押すとリンク元を開きます。行き先が複数あるリンクだけを持つ行は薄く表示し、見出しの件数から外します。

原稿の本文に `[[ ]]` なしで書かれたノート名も「原稿に登場」に数えます。行き先が一意なら「本文 N か所」に足し、同名のノートが複数あるときは `「汐見」3か所` のように薄く出して見出しの件数から外します。コメント行、フロントマター、コード、1文字の名前、長い名前の一部は数えません。数は保存、ツリー更新、フォーカス復帰で更新し、打鍵では更新しません。ノートを改名しても括弧なしの言及の原文は書き換えません。 [規則と確認の記録](COMPATIBILITY_PLAN.md#段階4の続き-括弧なしのノート名の言及binder-3-52026年11月29日) · [縦書きの画面](dist/writing-panels/go-binder-note-mentions-ambiguous-standard-vertical.png) · [横書きの画面](dist/writing-panels/go-binder-note-mentions-ambiguous-narrow-horizontal.png)

Go のリンク索引はアプリの起動中にメモリに保持します。原稿や素材ノートのリンク元に対応し、元の投稿と置かれているボードは後続です。 [リンクの規則・実測・残る違い](COMPATIBILITY_PLAN.md#段階4の続き-リンク索引素材つながりとプロパティ値検索2026年11月29日)

素材・つながり・値検索は Go の MyGo Tester で2つの画面幅それぞれの縦書きと横書きを確認しました。Tauri 側は固定コミットの TS で確認しました。 [操作と照合の記録](COMPATIBILITY_PLAN.md#段階4の続き-リンク索引素材つながりとプロパティ値検索2026年11月29日)

### 本文リンク

原稿の `//` コメント行と素材ノートで `[[名前]]` を開けます。`@[[作品内の相対パス]]` は原稿の通常行でも使えます。行き先が一意なリンクは実線、行き先がないか複数あるリンクは薄い破線で表示します。キャレットのある元の行では Ctrl/⌘ を押しながらクリックします。別の行は単クリックで開きます。リンク以外を Ctrl/⌘ を押しながらクリックすると、その行全体を選択します。ドラッグや選択中のクリックは文字操作になります。

行き先が複数あるときは、そのまま開くか、本文のリンク先を直して保存してから開くかを選べます。修正時は `#見出し` と `|表示名` を保ちます。通知の「元に戻す」と本文の Undo で修正を戻せます。コメント行またはノートで `[[` を入力するか Ctrl/⌘+L を押すと、素材ノートの最短名を絞り込めます。IME の変換中は候補を隠し、確定した入力で絞り込みを再開します。

ファイルツリーでファイルやフォルダーを改名・移動すると、操作前に一意に解決できた名前リンクとパスリンクが追従します。未保存タブは編集中の本文から、未開封の原稿はディスクの内容から書き換えます。外部変更でスキップした件数と書き込み失敗を通知します。BOM、フロントマターのリンク以外の箇所、混在する本文の改行を試料で照合しました。 [比較と制約](COMPATIBILITY_PLAN.md#段階4の続き-本文リンクと改名移動の追従2026年11月29日)

隔離 Tauri の2条件では、本文を Undo しても `status: 下書き` と元の BOM・CRLF が残り、フォルダー改名に未開封ファイルのパスリンクが追従しました。本文リンクの表示・補完・クリック・修正は Go の Tester と Tauri 固定版のコードで確認しました。Tauri は改名とリンク更新を別々に通知し、Go は保存結果をまとめて通知します。試行時間は合計113.099秒で、QA の状態ファイルと既存37項目を照合しました。 [Tauri 試行の記録](.tmp/aux/tauri-binder-links-native.json)

2回目の試行では本文リンクを最初に試しました。2条件で、通常行の `[[名前]]` がリンクにならないこと、別の行からの通常クリックで開くこと、同じ行の通常クリックでは開かないことを確かめました。曖昧なリンクを「直して開く」と、その部分のバイト列だけが変わり、通知の「元に戻す」で元に戻りました。「原稿に登場」は Go と同じ件数と添え書きでした。横書きでは補完で `[[航路]]` だけが加わることも確かめました。Tauri は Ctrl 付きクリックでは開きませんでした。ProseMirror が Ctrl 付きの押下で段落を選択し、固定版はそれを選択中のクリックとして扱うためです。Go はリンクの上では Ctrl/⌘ 付きで開き、リンク以外では Tauri と同じく行全体を選択します。縦書きの補完は、試行スクリプトが「つながり」パネルを閉じずに進んだため確かめていません。合計52.363秒で、QA の状態ファイルと既存37項目は元に戻りました。 [2回目の記録](COMPATIBILITY_PLAN.md#段階4の続き-本文リンクと改名移動の追従2026年11月29日) · [試行ログ](.tmp/aux/tauri-binder-links2-native.json)

3回目の試行では、索引の準備を待ってからリンクの表示を判定し、残っていた3点をネイティブで確かめました。縦書きの補完では `[[航路]]` だけが加わり、バイト列は横書きと同じでした。リンク以外の Ctrl 付きクリックでは、Tauri も段落全体を選び、Go の行選択と同じ範囲でした。曖昧なリンクを直した直後の「つながり」は、Go と同じ「素材 · コメント 1か所 · 「汐見」1か所」でした。2条件の合計は20.483秒で、QA の状態ファイルと既存37項目は元に戻りました。 [3回目の記録](COMPATIBILITY_PLAN.md#段階4の続き-本文リンクの3回目の試行素材の複数選択ドロップと閉じたタブからの戻し2026年11月29日) · [試行ログ](.tmp/aux/tauri-binder-links3-native.json)

| Go の画面 | 素材の絞り込み | つながり | プロパティ値検索 |
| --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [PNG](dist/writing-panels/go-binder-materials-standard-vertical.png) | [PNG](dist/writing-panels/go-binder-connections-standard-vertical.png) | [PNG](dist/writing-panels/go-binder-property-search-standard-vertical.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [PNG](dist/writing-panels/go-binder-materials-narrow-horizontal.png) | [PNG](dist/writing-panels/go-binder-connections-narrow-horizontal.png) | [PNG](dist/writing-panels/go-binder-property-search-narrow-horizontal.png) |

### 下部ランチャーと浮動パネル

画面左下の四角が4つ並んだボタンで「パネル一覧」を開き、「ファイル・見出し」「検索」「この場面」「つながり」「アイデア」「校正」「プロパティ」を選びます。同時に表示でき、押したパネルが前面に出て、その重なり順を再起動後も保ちます。タイトルをドラッグすると移動し、本文領域の端から 12 DIP 以内で離すと端に揃います。右下の取っ手でサイズを変えられます。ウィンドウを縮めるとパネルが本文領域内に収まり、広げると設定した位置とサイズに戻ります。

### 校正

パネル一覧から「校正」を開くと、表示中の本文を固定版と同じ13ルール（話し言葉の混入、漢字を開く、一文の長さと読点、重複表現・冗長表現、約物の使い方、表記のゆれ、語句の誤用、敬語の誤り、文体の混在、辞書の表記ゆれ、異字同訓の使い分け、同音異義語の使い分け、主述の対応）で検査します。「指摘」タブではルール別の絞り込み、本文へのジャンプと選択、候補へのワンクリック置換、指摘ごとの無視・戻し、カード内からの辞書登録ができます。「ルール」タブでは一文の目安・読点数・会話文除外・ルール単位および検出項目単位のオンオフと出典を確認できます。「辞書」タブではプロジェクト辞書（`.then/project.json`）と共通辞書（`app-state.json`）を切り替え、一括入力、原稿からの候補抽出、一覧での検索・編集・範囲移動、テキストファイルの読み込み・保存を行えます。 [照合と確認の記録](COMPATIBILITY_PLAN.md#校正2026年11月30日)

タイトル右の「−」や下部操作帯の表示中のボタンで最小化し、同じ操作帯のボタンで復元します。操作帯の右端で一括最小化・復元できます。「×」で閉じます。開閉や最小化の前後で、本文の組版領域、選択、スクロール、Undo 履歴を保ちます。

Then 0.7.0 開発版 `0f39abe7` と Go 版で同じ原稿を開き、両パネルの同時表示と Ctrl/⌘+F の置換欄を撮影しました。Tauri は指定コミットのフロントエンドを開いた Edge プレビュー、Go は Windows の MyGo Tester です。

| 条件 | 両パネル | Ctrl/⌘+F の置換欄 |
| --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-standard-vertical-panels.png) · [Go](dist/writing-panels/go-standard-vertical-panels.png) | [Tauri](dist/writing-panels/tauri-standard-vertical-quick.png) · [Go](dist/writing-panels/go-standard-vertical-quick.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-narrow-horizontal-panels.png) · [Go](dist/writing-panels/go-narrow-horizontal-panels.png) | [Tauri](dist/writing-panels/tauri-narrow-horizontal-quick.png) · [Go](dist/writing-panels/go-narrow-horizontal-quick.png) |

標準幅では両パネルの位置と寸法、見出し行の高さ25 DIP、階層ごとの字下げ16 DIP が一致しました。Ctrl/⌘+F は両画面幅で幅452 DIP、高さ70 DIP、置換欄を開くと116 DIPです。狭幅では両パネルを操作できるよう、Go 版の初期フレームを小さくしています。 [実測値と残った差](COMPATIBILITY_PLAN.md#執筆画面のパネル)

### 作品のファイルツリー

左下の「パネル一覧」から「ファイル・見出し」を開きます。作品フォルダーは、ファイルツリーの上部かファイルメニューの「フォルダを開く」で選べます。フォルダー行で配下を開閉し、原稿行で本文に移動します。すでに開いている原稿は、そのタブに戻ります。選択中の原稿行には背景色と左端の線が付きます。別のタブを経由して戻っても、選択・スクロール・Undo 履歴を保ちます。

ファイル行を展開し、見出しをドラッグすると、その見出しから次の同じレベルか上位の見出しの直前までの本文と子見出しをまとめて移動できます。見出し行の上半分に落とすとその節の前、下半分ならその節の後、ファイル行に落とすとファイルの末尾に入ります。Ctrl/⌘ を押しながら見出しをクリックすると、複数の節をまとめて移動できます。

一覧は `.then/project.json` に保存された順序を使い、順序指定のない項目はフォルダーを先に置いて名前順に並べます。作品を選び直すと一覧を読み直します。

ファイル行を Ctrl/⌘ を押しながらクリックすると、開かずに選択へ足すか外します。選択は開いているファイルから始まり、通常のクリックでそのファイルだけに戻ります。選んだ行のドラッグは選んだファイルをまとめて運び、「この場面」の素材欄で受け取れます。複数のファイルをまとめてフォルダーへ移す操作は後続です。 [記録](COMPATIBILITY_PLAN.md#段階4の続き-本文リンクの3回目の試行素材の複数選択ドロップと閉じたタブからの戻し2026年11月29日)

#### 原稿・素材とライブラリ直下

作品のツリーは「原稿」「素材」「投稿」の順に表示し、「原稿」と「素材」は見出しで個別に開閉できます。原稿行には字数と進捗の記号、フォルダー行には配下の字数と進捗のドットが出ます。「すべての進捗」ではアーカイブが隠れます。「進捗で絞り込む」から「アーカイブ」を選ぶと表示できます。開いている原稿の字数と見出しには編集中の本文が反映されます。

ファイル行の矢印で見出しを開閉し、見出しを選ぶとその行へ移動します。開いていない原稿も、見出しからタブを開いて移動できます。「素材」のテキストノートもタブで開き、行には字数が出ます。画像と PDF は浮動の「資料」カード内に表示します。PDF はカード内でページ移動と拡大・縮小ができます。

ライブラリ直下では、直下のファイルとフォルダーに続いて子作品を表示します。直下の「資料」フォルダーにも画像と PDF を表示します。ファイルや資料を開いてから作品へ戻っても、起動中のタブとカーソル位置を保持します。

指定コミットの Tauri ネイティブ版と Go を同じ試料で操作しました。「原稿」71字、「素材」13字、原稿行35字、ライブラリ直下19字が一致しました。狭幅でのパネルの配置と、資料カードの操作には差があります。Edge では進捗・見出し・素材ノート・直下のファイルの操作を確認しました。初回 Tauri 試行の試料コピーと初回 Edge 試行の専用プロファイルは手動で削除しました。終了時に状態ファイルと控えのハッシュが一致し、新規の QA キャッシュと試行用プロファイルが残っていないことを確認しました。 ツリーの行が増えたため、狭幅の作品内検索テストは対象の原稿行をスクロールで表示してから押す手順に直し、`go test -count=1 ./...` と3 OS のビルドが通りました。 [比較の詳細](COMPATIBILITY_PLAN.md#段階3の続き-ファイルツリーの原稿と素材2026年11月28日)

| 表示条件 | ファイルツリー | 画像の資料カード | ライブラリ直下 |
| --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-writing-tree-native-standard-vertical-initial.png) · [Go](dist/writing-panels/go-writing-tree-standard-vertical-initial.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-standard-vertical-reference.png) · [Go](dist/writing-panels/go-writing-tree-standard-vertical-reference.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-standard-vertical-library.png) · [Go](dist/writing-panels/go-writing-tree-standard-vertical-library.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Tauri](dist/writing-panels/tauri-writing-tree-native-standard-horizontal-initial.png) · [Go](dist/writing-panels/go-writing-tree-standard-horizontal-initial.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-standard-horizontal-reference.png) · [Go](dist/writing-panels/go-writing-tree-standard-horizontal-reference.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-standard-horizontal-library.png) · [Go](dist/writing-panels/go-writing-tree-standard-horizontal-library.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-vertical-initial.png) · [Go](dist/writing-panels/go-writing-tree-narrow-vertical-initial.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-vertical-reference.png) · [Go](dist/writing-panels/go-writing-tree-narrow-vertical-reference.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-vertical-library.png) · [Go](dist/writing-panels/go-writing-tree-narrow-vertical-library.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-horizontal-initial.png) · [Go](dist/writing-panels/go-writing-tree-narrow-horizontal-initial.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-horizontal-reference.png) · [Go](dist/writing-panels/go-writing-tree-narrow-horizontal-reference.png) | [Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-horizontal-library.png) · [Go](dist/writing-panels/go-writing-tree-narrow-horizontal-library.png) |

PDF の資料カードも4条件で保存しました。 [標準幅・横書きの Tauri](dist/writing-panels/tauri-writing-tree-native-standard-horizontal-pdf.png) · [標準幅・横書きの Go](dist/writing-panels/go-writing-tree-standard-horizontal-pdf.png) · [狭幅・縦書きの Tauri](dist/writing-panels/tauri-writing-tree-native-narrow-vertical-pdf.png) · [狭幅・縦書きの Go](dist/writing-panels/go-writing-tree-narrow-vertical-pdf.png)

#### 初回のツリー比較

ファイルツリーの初回比較では、指定コミット `0f39abe75d3478dd9078660784038756f6ec6cba` の Tauri フロントエンドと Windows の MyGo Tester に同じ試料を使いました。見出しを閉じた状態で、標準幅ではパネルの位置・寸法と試料8行の位置が一致しました。4条件すべてで行の高さ28 DIP、階層ごとの字下げ14 DIP を確認しました。狭幅では Go 版は検索とツリーを横に並べ、Tauri 版では検索パネルがツリーに重なります。 [初回比較の実測値](COMPATIBILITY_PLAN.md#段階3の着手-作品のファイルツリー)

| 表示条件 | ファイルツリー | この文書の見出し | 検索との同時表示 |
| --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-tree-standard-vertical-files.png) · [Go](dist/writing-panels/go-tree-standard-vertical-files.png) | [Tauri](dist/writing-panels/tauri-tree-standard-vertical-outline.png) · [Go](dist/writing-panels/go-tree-standard-vertical-outline.png) | [Tauri](dist/writing-panels/tauri-tree-standard-vertical-search.png) · [Go](dist/writing-panels/go-tree-standard-vertical-search.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Tauri](dist/writing-panels/tauri-tree-standard-horizontal-files.png) · [Go](dist/writing-panels/go-tree-standard-horizontal-files.png) | [Tauri](dist/writing-panels/tauri-tree-standard-horizontal-outline.png) · [Go](dist/writing-panels/go-tree-standard-horizontal-outline.png) | [Tauri](dist/writing-panels/tauri-tree-standard-horizontal-search.png) · [Go](dist/writing-panels/go-tree-standard-horizontal-search.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Tauri](dist/writing-panels/tauri-tree-narrow-vertical-files.png) · [Go](dist/writing-panels/go-tree-narrow-vertical-files.png) | [Tauri](dist/writing-panels/tauri-tree-narrow-vertical-outline.png) · [Go](dist/writing-panels/go-tree-narrow-vertical-outline.png) | [Tauri](dist/writing-panels/tauri-tree-narrow-vertical-search.png) · [Go](dist/writing-panels/go-tree-narrow-vertical-search.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-tree-narrow-horizontal-files.png) · [Go](dist/writing-panels/go-tree-narrow-horizontal-files.png) | [Tauri](dist/writing-panels/tauri-tree-narrow-horizontal-outline.png) · [Go](dist/writing-panels/go-tree-narrow-horizontal-outline.png) | [Tauri](dist/writing-panels/tauri-tree-narrow-horizontal-search.png) · [Go](dist/writing-panels/go-tree-narrow-horizontal-search.png) |

#### ファイルの作成・改名・削除・移動

ツリーの行を右クリックするか、行にポインターを重ねると右端に出る「その他の操作」を押すと、メニューが開きます。フォルダーのメニューは「開く」「ファイルを追加」「フォルダを追加」「リネーム」「削除」、原稿のメニューは「開く」「リネーム」「削除」です。「原稿」「素材」の見出しを右クリックすると、その場所に追加できます。左下の「パネル一覧」の「ファイルを追加」「フォルダを追加」、ファイルメニューの「新規ファイル」、Ctrl/⌘+N でも作れます。作品を開いていないとき、「新規ファイル」と Ctrl/⌘+N は名称未設定のタブを開きます。

- **作成**：「新規ファイルを作成」で名前（既定は「新規ノート」）と形式（.txt か .md）を選びます。同名のファイルがあると「新規ノート-2.txt」のように番号を付けます。作ったファイルは新しいタブで開きます。フォルダーは「新規フォルダを作成」で作ります（既定は「新規フォルダ」）。同名のフォルダーがある場合は作りません。
- **改名**：「名前を変更」で新しい名前を入れます。拡張子を省くと元の拡張子を使います。開いているタブに未保存の編集があれば、先に保存してから名前を変えます。タブは新しい名前に付いていきます。フォルダーの改名では、中の原稿のタブも付いていきます。
- **削除**：「項目を削除」で確認します。項目は Windows のごみ箱に移します。ごみ箱が使えないときは `%AppData%\ThenNative\trash` に移し、完全には消しません。開いていたタブは閉じます。
- **ドラッグ移動**：行をドラッグして、ほかの行の上半分か下半分に離すと前後に、フォルダー行の中ほどに離すとその中に入ります。「原稿」「素材」の見出しに離すと、その直下に移します。同じフォルダーの中では並べ替えとして保存します。フォルダーを自分の中へは移せません。

名前に使えない文字（`/ \ : * ? " < > |`）があるとき、同名の項目があるとき、書き込めないときは、通知に「…できませんでした」と出し、詳しい理由とフルパスをステータスバーに表示します。いずれの操作でも `.then/project.json` の `order` などを更新し、未知の項目と既存の並び順は保持します。更新に失敗したときは、ファイルやフォルダーを元の名前・場所に戻します。戻せなかった場合は、いまの場所をフルパスで示します。

ライブラリやその中の作品を開いたとき、`.then/importing` に途中で終わった取り込みのコピーが残っていれば、「途中で終わった取り込みがあります」で削除するかを確認します。「削除」を押すと、コピーをごみ箱に移します。起動時に前回の作品を直接開いた場合は確認しません（Tauri と同じ）。 [比較条件・実測値・残った差](COMPATIBILITY_PLAN.md#段階3の続き-ファイル操作と取り込み残りの削除確認2026年11月28日)

| 表示条件 | ツリー | 新規ファイル | 名前を変更 | 項目を削除 | 移動の後 | 取り込み残り |
| --- | --- | --- | --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-tree.png) · [Edge](dist/writing-panels/tauri-fileops-standard-vertical-tree.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-tree.png) | [Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-create-file-dialog.png) · [Edge](dist/writing-panels/tauri-fileops-standard-vertical-create-file-dialog.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-create-file-dialog.png) | [Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-rename-dialog.png) · [Edge](dist/writing-panels/tauri-fileops-standard-vertical-rename-dialog.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-rename-dialog.png) | [Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-delete-confirm.png) · [Edge](dist/writing-panels/tauri-fileops-standard-vertical-delete-confirm.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-delete-confirm.png) | [Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-moved-into.png) · [Edge](dist/writing-panels/tauri-fileops-standard-vertical-moved-into.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-moved-into.png) | [Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-stale-import.png) · [Edge](dist/writing-panels/tauri-fileops-standard-vertical-stale-import.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-stale-import.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Edge](dist/writing-panels/tauri-fileops-standard-horizontal-tree.png) · [Go](dist/writing-panels/go-fileops-standard-horizontal-tree.png) | [Edge](dist/writing-panels/tauri-fileops-standard-horizontal-create-file-dialog.png) · [Go](dist/writing-panels/go-fileops-standard-horizontal-create-file-dialog.png) | [Edge](dist/writing-panels/tauri-fileops-standard-horizontal-rename-dialog.png) · [Go](dist/writing-panels/go-fileops-standard-horizontal-rename-dialog.png) | [Edge](dist/writing-panels/tauri-fileops-standard-horizontal-delete-confirm.png) · [Go](dist/writing-panels/go-fileops-standard-horizontal-delete-confirm.png) | [Edge](dist/writing-panels/tauri-fileops-standard-horizontal-moved-into.png) · [Go](dist/writing-panels/go-fileops-standard-horizontal-moved-into.png) | [Edge](dist/writing-panels/tauri-fileops-standard-horizontal-stale-import.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Edge](dist/writing-panels/tauri-fileops-narrow-vertical-tree.png) · [Go](dist/writing-panels/go-fileops-narrow-vertical-tree.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-vertical-create-file-dialog.png) · [Go](dist/writing-panels/go-fileops-narrow-vertical-create-file-dialog.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-vertical-rename-dialog.png) · [Go](dist/writing-panels/go-fileops-narrow-vertical-rename-dialog.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-vertical-delete-confirm.png) · [Go](dist/writing-panels/go-fileops-narrow-vertical-delete-confirm.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-vertical-moved-into.png) · [Go](dist/writing-panels/go-fileops-narrow-vertical-moved-into.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-vertical-stale-import.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Edge](dist/writing-panels/tauri-fileops-narrow-horizontal-tree.png) · [Go](dist/writing-panels/go-fileops-narrow-horizontal-tree.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-horizontal-create-file-dialog.png) · [Go](dist/writing-panels/go-fileops-narrow-horizontal-create-file-dialog.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-horizontal-rename-dialog.png) · [Go](dist/writing-panels/go-fileops-narrow-horizontal-rename-dialog.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-horizontal-delete-confirm.png) · [Go](dist/writing-panels/go-fileops-narrow-horizontal-delete-confirm.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-horizontal-moved-into.png) · [Go](dist/writing-panels/go-fileops-narrow-horizontal-moved-into.png) | [Edge](dist/writing-panels/tauri-fileops-narrow-horizontal-stale-import.png) |

Tauri のネイティブ版は標準幅・縦書き、Edge プレビューは4条件です。Edge では IPC を模擬して各操作の画面と遷移を確認しました。ネイティブ版では、移動先に同名ファイルがあると移動を拒み、起動時の直接復元では取り込み残りの確認を出さないことを確認しました。ポータルから開くと確認が出て、「キャンセル」では試料のコピーが残り、「削除」では `.then/importing` が消えました。前回の撮影では名前の重複（[Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-rename-collision.png)）と書き込み失敗（[Tauri](dist/writing-panels/tauri-fileops-native-standard-vertical-rename-failed.png) · [Go](dist/writing-panels/go-fileops-standard-vertical-rename-failed.png)）も撮影しました。


### アイデア

ファイルツリーの「投稿」か、左下の「パネル一覧」から「アイデア」を開きます。Ctrl/⌘+Alt+I で投稿だけを開けます。Enter で投稿し、Shift+Enter で改行します。「受信箱」「すべて」「この作品」と本文検索で絞り込み、投稿に返信・編集・削除できます。「ノートにする」を選ぶと、投稿と未変換の返信を作品の素材フォルダーのノートにまとめます。投稿はライブラリの `.then/posts.jsonl` に入り、同じライブラリ内の作品で共有されます。

投稿の時刻をつかみ、本文に落とすと投稿の文章が入り、キャンバス上のボードに落とすと元の投稿を参照するカードができます。Ctrl/⌘+Alt+B からボード一覧を開けます。投稿カードから元の投稿やノートを開き、投稿本文を編集できます。

旧 Idea が残る作品を開くと、受信箱の断片は投稿に、名前付きのスレッドはノートに移ります。取り込み資料は「資料」フォルダーへ移り、元の設定と移した資料は作品内の `.then/backups` に保存されます。

キャンバスは、方眼の上にカードを置く画面です。余白をドラッグすると表示を動かし、ホイールで拡大・縮小します（35%〜180%）。余白をダブルクリックするか、下の「カード」ツールを選んで余白を押すとカードができ、そのまま本文を書けます。カードはそのままドラッグして動かし、四隅で大きさを変えます。ダブルクリックか Enter で本文を直します。「グループ」ツールでグループを、「接続線」ツールで元のカード、先のカードの順に押すと線を作れます。ファイルツリーの見出しをドラッグすると、その節を表示するカードを置けます。

Shift または Ctrl/⌘ を押しながらカードを押すか余白をドラッグすると、複数枚を選べます。選択したカードの上には複製・接続線・投稿化・削除のツールバーが、選択した線の上には線の種類・ラベル・削除のツールバーが出ます。上のバーでボードの切り替え・名前の変更・作成、ファイル・見出しパネル、投稿の追加、全体を表示、別ウィンドウ表示、操作ヘルプを使えます。右下で元に戻す・やり直す・拡大率の変更、左下で保存の状態を確認できます。

選択ツールバーの「表示設定」で、カードの色（7色）・書字方向（横書き・縦書き）・フォント（UI・本文）・タイトルを変えられます。縦書きのカードは本文と同じ縦書きの組版で表示・編集します。新しいカードの既定の方向とフォントは、設定の「キャンバス」で選べます。ボード名のボタンを押すとボードの一覧が開き、ドラッグや矢印で並べ替え、ゴミ箱へ移せます。ゴミ箱のボタンから、ボードの復元と完全な削除（OS のごみ箱へ移動）ができます。

カードを選んで選択ツールバーの「この順で原稿を作る」を押すと、矢印の順に並んだ一覧が開きます。並べ替えや除外をして、作る先のフォルダを選び、「カードごとに原稿を作る」（カードは原稿のカードに置き換わり、カードの文章は原稿の概要に入ります）か「1本の原稿につなげる」を選べます。カードごとに作ったあと「元に戻す」を押すと、カードが戻り、書き足していない原稿はゴミ箱へ移ります。

テキストカードを別のテキストカードの上へドラッグして離すと、そのカードのスレッドに入り、下に字下げして並びます。スレッドの親を動かすと子も一緒に動き、親の下のボタンでスレッドを閉じたり開いたりできます。子をスレッドの外へ大きく動かすと、スレッドから外れます。

ファイルツリーから画像・PDF の資料やノート・原稿をキャンバスへドラッグすると、資料カード（画像・PDF・テキストのプレビュー付き）やファイルカードとして置けます。別ウィンドウのキャンバスでは上部の「資料を追加」から検索して追加できます。閉じたノートのカードと原稿のカードはダブルクリックまたは Enter でその場で本文・概要を編集でき、タブで開いているノートはダブルクリックでそのタブへ移ります。ボード一覧メニューの「移動・コピー」から、同じライブラリ内の別の作品やライブラリ直下へボードをコピー・移動できます（ファイルカードはテキストカードへ変換し、資料は送り先へコピーするか外すか選べます）。

アイデアパネルで投稿の本文を押すと、カード内に3行以上の編集欄が開きます。入力欄は折り返しに合わせて広がり、欄の外を押すと変更を保存します。

### パンくずと作品ホーム

執筆画面のパンくずで、ライブラリ名を押すとライブラリ直下の作品一覧に戻ります。作品名からは現在の作品のツリー、最近開いた作品、ライブラリ、フォルダー選択が開きます。原稿の親フォルダーからその項目を開き、見出しから現在の原稿内を移動できます。フォルダーの一覧の行は、ドラッグして同じ一覧の別の行の前後に落とすと並び順を保存します（「並び順を保存しました」）。ドラッグ中の行は薄くなり、落とす位置に線が出ます。移動ではなく並べ替えだけで、別のフォルダーの一覧やツリーは受け付けません。狭い幅ではフォルダーやファイル名が「…」にまとまるため、並べ替えは使えません（Tauri も同じ）。

取り込み直後と作品の最後の原稿タブを閉じたときは、作品ホームが表示されます。「＋ 新規ファイル」「Canvas を開く」「作品情報（状態・あらすじ）」と、更新が新しい文書を最大5件表示します。「Canvas を開く」から既存のボードと投稿カードを開けます。作品を切り替えて戻ると、起動中の原稿タブとカーソル位置が戻ります。ライブラリ直下のホームには作品のカード・表、作品名とあらすじの絞り込み、状態、並び順、再集計、新しい作品の作成があり、直下の原稿はファイルツリーで開けます。

標準幅・狭幅で、作品ホームの幅は両版とも 560・476 DIP、ライブラリの作品一覧は 912・492 DIP、作品ホームの3ボタンの高さは 38 DIP です。標準幅の Go ではホームのボタン列が Tauri より約16 DIP 上にあり、狭幅では約8 DIP 下にあります。Tauri ネイティブ版と Edge プレビューの確認範囲、表示差、操作していない経路は互換計画に記録しています。 [パンくずとホームの比較記録](COMPATIBILITY_PLAN.md#段階3の続き-パンくずと作品ホーム2026年11月28日)

| 表示条件 | 作品ホーム | 原稿のパンくず | ライブラリ直下 |
| --- | --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Edge](dist/writing-panels/tauri-scope-standard-vertical-project-home.png) · [Go](dist/writing-panels/go-scope-standard-vertical-project-home.png) | [Edge](dist/writing-panels/tauri-scope-standard-vertical-manuscript.png) · [Go](dist/writing-panels/go-scope-standard-vertical-manuscript.png) | [Edge](dist/writing-panels/tauri-scope-standard-vertical-library-home.png) · [Go](dist/writing-panels/go-scope-standard-vertical-library-home.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Edge](dist/writing-panels/tauri-scope-standard-horizontal-project-home.png) · [Go](dist/writing-panels/go-scope-standard-horizontal-project-home.png) | [Edge](dist/writing-panels/tauri-scope-standard-horizontal-manuscript.png) · [Go](dist/writing-panels/go-scope-standard-horizontal-manuscript.png) | [Edge](dist/writing-panels/tauri-scope-standard-horizontal-library-home.png) · [Go](dist/writing-panels/go-scope-standard-horizontal-library-home.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Edge](dist/writing-panels/tauri-scope-narrow-vertical-project-home.png) · [Go](dist/writing-panels/go-scope-narrow-vertical-project-home.png) | [Edge](dist/writing-panels/tauri-scope-narrow-vertical-manuscript.png) · [Go](dist/writing-panels/go-scope-narrow-vertical-manuscript.png) | [Edge](dist/writing-panels/tauri-scope-narrow-vertical-library-home.png) · [Go](dist/writing-panels/go-scope-narrow-vertical-library-home.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Edge](dist/writing-panels/tauri-scope-narrow-horizontal-project-home.png) · [Go](dist/writing-panels/go-scope-narrow-horizontal-project-home.png) | [Edge](dist/writing-panels/tauri-scope-narrow-horizontal-manuscript.png) · [Go](dist/writing-panels/go-scope-narrow-horizontal-manuscript.png) | [Edge](dist/writing-panels/tauri-scope-narrow-horizontal-library-home.png) · [Go](dist/writing-panels/go-scope-narrow-horizontal-library-home.png) |

標準幅・縦書きの作品ホームと、狭幅・縦書きの省略メニューも記録しました。 [Tauri ネイティブ版の作品ホーム](dist/writing-panels/tauri-scope-native-standard-vertical-project-home.png) · [Tauri ネイティブ版の省略メニュー](dist/writing-panels/tauri-scope-native-narrow-vertical-overflow.png) · [Edge の省略メニュー](dist/writing-panels/tauri-scope-narrow-vertical-overflow.png) · [Go の省略メニュー](dist/writing-panels/go-scope-narrow-vertical-overflow.png)

検証中、一部の試行で隔離 QA の状態が再度上書きされ、WebView2・Edge のプロファイルと QA キャッシュが残りました。隔離プロセスを終了し、状態を控えから復元して SHA-256 の一致を確認しました。今回生成した残りの試行用プロファイルとキャッシュを手動で削除しました。

### 検索・置換

両方の検索で、既定では大文字と小文字を区別せず、行頭の `//` と閉じた HTML コメントを除きます。`//` ボタンはコメントを含める設定で、両方の検索に反映されます。検索語と置換先はそれぞれの画面で保持します。

浮動パネルの `Aa` で大文字と小文字の区別、`.*` で正規表現を切り替えます。結果は見出し名、行・列、抜粋の順に表示し、一致部分を強調します。検索語や条件を変えても本文の選択とスクロールを保ち、結果をクリックすると一致箇所を選択して本文に戻ります。置換欄の「N件を置換」は現在の文書の全件が対象で、検索で数えた一致と同じものを置換します。正規表現では `$1`、`$&`、`$$` などを使用できます。`` $` `` と `$'` は、検索から除いたコメント行も含めた本文全体で展開します。後読みと後方参照はエラーになり、`a*` の末尾の空一致にも Tauri 版との差があります。 [入力例と実測結果](COMPATIBILITY_PLAN.md#執筆画面のパネル)

作品フォルダーを開くと、浮動パネルの範囲を「文書」から「作品」に切り替えられます。折りたたんだフォルダーや素材フォルダーの `.md` と `.txt` も対象です。開いている原稿は未保存の編集を含む本文を使います。結果をファイル名ごとにまとめ、全体とファイルごとの件数を表示します。同名の原稿は別のまとまりで表示され、ファイル名や結果にポインターを重ねるとフルパスを確認できます。結果を押すと対象のタブを開くか再選択し、一致箇所を選択して本文にフォーカスします。

同じ試料を使った Tauri の Edge プレビューと Windows の MyGo Tester で、`Harbor` が「文書」で3件、「作品」で8件・5ファイルになることを確認しました。ファイルの順序、同名原稿の区別、行・列、抜粋の強調が一致しました。狭幅の Go 版は両パネルを横に並べるため、抜粋は Tauri 版より短く表示されます。 [比較手順・実測値・残った差](COMPATIBILITY_PLAN.md#段階3の続き-作品内検索)

| 表示条件 | ファイルツリーと作品検索の同時表示 |
| --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-project-search-standard-vertical-results.png) · [Go](dist/writing-panels/go-project-search-standard-vertical-results.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Tauri](dist/writing-panels/tauri-project-search-standard-horizontal-results.png) · [Go](dist/writing-panels/go-project-search-standard-horizontal-results.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Tauri](dist/writing-panels/tauri-project-search-narrow-vertical-results.png) · [Go](dist/writing-panels/go-project-search-narrow-vertical-results.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-project-search-narrow-horizontal-results.png) · [Go](dist/writing-panels/go-project-search-narrow-horizontal-results.png) |

Ctrl/⌘+F は検索欄にフォーカスし、本文に単一行の選択があれば検索語に取り込みます。「≡」で置換欄を開閉し、下段左の「×」か Esc で閉じます。検索語欄の Enter・Shift+Enter、または ↑・↓ で一致を移動し、件数を `2/5` のように表示します。Go 版では F3・Shift+F3 でも移動できます。「置換」は件数欄の現在の一致、「すべて」は文書内の全件が対象です。

置換先を空欄にすると一致した文字列を削除します。全件置換を Ctrl/⌘+Z で一度取り消すと、本文と置換前の選択が戻ります。

#### 作品全体の置換

範囲を「作品」にして「置換」を開き、「Nファイル・M件を置換」を押します。確認画面に対象の件数、検索語、置換先が表示されます。確定すると、対象タブの未保存編集を含む本文と、開いていない原稿の本文を順に置換して保存します。大文字小文字、正規表現、コメントの設定を検索と共有します。置換先の空欄や正規表現の `$2$1` も使えます。置換は本文に適用し、BOM、フロントマター、元の改行形式を保持します。

検索・編集時点の原稿から外部で変更・削除された場合はスキップします。途中で書き込みに失敗するとそこで止まり、保存できたファイル数と件数を検索パネルに表示します。「詳細」で失敗した原稿のフルパスと未処理の状況を確認できます。保存したタブは本文と保存表示を更新し、検索結果を再計算します。保存済みの置換をタブで Undo すると、そのタブに未保存の編集として戻ります。

Tauri ネイティブ版（`0f39abe`）でも、5ファイル・8件の確認、取消で書き込みなし、未保存タブと未開封原稿の即時保存、途中の失敗で保存済みの原稿が残ることを確認しました。このとき Tauri は試料の文字列置換で確認の8件より1件多く置換し、CRLF 原稿の HTML コメント内の一致も消えましたが、`6b8766b` でコメント行の扱いが検索と揃い、この差はなくなりました。同じ修正に合わせて、Go の置換文字列の `` $` ``・`$'` は、除いたコメント行も含む本文全体で展開するようにしました。 [コメント行の扱いの比較](COMPATIBILITY_PLAN.md#段階3の続き-作品全体の置換のコメント行6b8766b2026年11月28日)標準幅の入力欄と置換ボタンの位置・寸法は一致し、狭幅では Go の検索パネルがツリーの横に並びます。 [ネイティブ・Edge・MyGo Tester の比較](COMPATIBILITY_PLAN.md#段階3の続き-作品全体の置換)

| 表示条件 | 置換欄 | 確認ダイアログ |
| --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-project-replace-standard-vertical-ready.png) · [Go](dist/writing-panels/go-project-replace-standard-vertical-ready.png) | [Tauri](dist/writing-panels/tauri-project-replace-standard-vertical-confirm.png) · [Go](dist/writing-panels/go-project-replace-standard-vertical-confirm.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Tauri](dist/writing-panels/tauri-project-replace-standard-horizontal-ready.png) · [Go](dist/writing-panels/go-project-replace-standard-horizontal-ready.png) | [Tauri](dist/writing-panels/tauri-project-replace-standard-horizontal-confirm.png) · [Go](dist/writing-panels/go-project-replace-standard-horizontal-confirm.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Tauri](dist/writing-panels/tauri-project-replace-narrow-vertical-ready.png) · [Go](dist/writing-panels/go-project-replace-narrow-vertical-ready.png) | [Tauri](dist/writing-panels/tauri-project-replace-narrow-vertical-confirm.png) · [Go](dist/writing-panels/go-project-replace-narrow-vertical-confirm.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-project-replace-narrow-horizontal-ready.png) · [Go](dist/writing-panels/go-project-replace-narrow-horizontal-ready.png) | [Tauri](dist/writing-panels/tauri-project-replace-narrow-horizontal-confirm.png) · [Go](dist/writing-panels/go-project-replace-narrow-horizontal-confirm.png) |

#### ライブラリ横断検索

ライブラリ（`.then/library.json` のあるフォルダー）の作品か、ライブラリ直下を開くと、範囲の「ライブラリ」を選べます。ライブラリ直下を開いているときは、「作品」ボタンが「直下」になります。対象は、ライブラリ直下の原稿と、直下にある作品フォルダー（`.then/project.json` か `.brew/project.json` を持つもの）の `.md`・`.txt` です。作品の素材フォルダーも対象です。ライブラリ直下の通常フォルダーの奥に置かれた作品フォルダー（誤配置）は、Tauri 版と同じく対象から外します。結果は開いている作品を先頭に置き、ライブラリ直下、`library.json` の `projectOrder` の順に続きます。グループ名は「作品名 › ファイル名」、ライブラリ直下は「ライブラリ直下 › ファイル名」です。同名の原稿は作品ごとに別のグループになり、フルパスはツールチップで確認できます。大文字小文字、正規表現、コメントの設定と、開いているタブの未保存の本文が反映されます。表示は作品ごとに先頭80件までで、総件数には表示しきれない一致も含みます。

別の作品の結果を押すと、ファイルツリーがその作品に切り替わり、既存のタブを再選択するか新しいタブで原稿を開いて一致箇所を選択します。元の作品のタブは開いたままなので、戻ったときも未保存の本文、選択、スクロール、Undo・Redo の履歴が保たれます。検索と移動で原稿や設定ファイルには書き込みません。ライブラリ外の作品フォルダーは取り込みに案内されるため、執筆画面で開くのはライブラリの作品かライブラリ直下だけです（[起動ポータルとライブラリの準備](#起動ポータルとライブラリの準備)）。ライブラリ全体の置換には対応していません（置換欄に「ライブラリ全体は置換できません」と表示します）。

比較元の Tauri 0.7.0（`0f39abe`）にも、ライブラリ全体の置換はありません。仕様でも提供しないと定めています。別のアプリ識別子でビルドしたネイティブ版（標準幅・縦書きで、作品を開いた状態とライブラリ直下を開いた状態）と、Edge プレビュー（4条件）で確認しました。「ライブラリ」範囲の置換ボタンは、置換先を入れても「ライブラリ全体は置換できません」のまま無効でした。クリック、置換欄での Enter のどちらでも確認画面は出ず、原稿と `.then/project.json`・`.then/library.json` は変わりませんでした。このため、Go 版も無効表示のままにしています。Tauri はライブラリ外の作品を作業画面として開かず、ライブラリの準備・取り込みの画面を出します。Go 版も同じ案内にしました。 [確認手順と実測値](COMPATIBILITY_PLAN.md#段階3の続き-ライブラリ全体の置換の確認2026年11月28日)

試料ライブラリ（作品3つ、直下の原稿、素材、同名原稿、入れ子の作品フォルダー）で `Harbor` を検索した結果は、Tauri のネイティブ版、Edge プレビュー、Go の MyGo Tester のいずれも14件・10ファイルでした。グループの順序と件数も3つすべてで一致しました。一方、Tauri は別の作品の結果を押すとワークスペースを切り替えるため、タブは移動先の1枚だけになり、移動先の `.then/project.json` とそのバックアップが書き換わりました。Go 版は元のタブを残し、ファイルへの書き込みもしません。 [比較手順・実測値・残った差](COMPATIBILITY_PLAN.md#段階3の続き-ライブラリ横断検索)

| 表示条件 | ファイルツリーとライブラリ検索の同時表示 |
| --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Tauri](dist/writing-panels/tauri-library-search-standard-vertical-results.png) · [Tauri ネイティブ](dist/writing-panels/tauri-library-search-native-standard-vertical-results.png) · [Go](dist/writing-panels/go-library-search-standard-vertical-results.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Tauri](dist/writing-panels/tauri-library-search-standard-horizontal-results.png) · [Go](dist/writing-panels/go-library-search-standard-horizontal-results.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Tauri](dist/writing-panels/tauri-library-search-narrow-vertical-results.png) · [Go](dist/writing-panels/go-library-search-narrow-vertical-results.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Tauri](dist/writing-panels/tauri-library-search-narrow-horizontal-results.png) · [Go](dist/writing-panels/go-library-search-narrow-horizontal-results.png) |

| 表示条件 | Tauri の「ライブラリ」範囲の置換欄（無効） |
| --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | [Edge](dist/writing-panels/tauri-library-replace-standard-vertical-replace-disabled.png) · [ネイティブ](dist/writing-panels/tauri-library-replace-native-standard-vertical-replace-disabled.png) · [ネイティブ・直下](dist/writing-panels/tauri-library-replace-native-root-standard-vertical-replace-disabled.png) |
| 960 × 680 DIP・ライト・100%・横書き | [Edge](dist/writing-panels/tauri-library-replace-standard-horizontal-replace-disabled.png) |
| 540 × 520 DIP・ダーク・125%・縦書き | [Edge](dist/writing-panels/tauri-library-replace-narrow-vertical-replace-disabled.png) |
| 540 × 520 DIP・ダーク・125%・横書き | [Edge](dist/writing-panels/tauri-library-replace-narrow-horizontal-replace-disabled.png) |

### 見出しアウトライン

浮動パネル「ファイル・見出し」の上部で「この文書の見出し」を選ぶと、現在のタブの見出しが本文順に並びます。見出し左の矢印で子見出しを折りたたみ、本文の現在位置に対応する見出しと親見出しを強調します。右端の字数は、その見出し行から次の見出しの直前までの区間です。空白・改行・コードを数え、コメント行とその改行は除きます。タイトルが同じ見出しも個別に移動できます。Tauri 版と同じく、行頭の `#` と空白で始まる見出しが対象で、閉じたコードフェンスや HTML コメント内の行は除きます。

項目をクリックするか、一覧にフォーカスがある状態で ↑・↓ と Enter を使うと、本文にフォーカスが戻り、見出し行の先頭にキャレットが移ります。Home・End で一覧の最初・最後の項目にフォーカスを移せます。タイプライターが有効なら、縦書き・横書きとも設定した固定位置に表示します。パネルは開いたまま編集でき、見出しの追加・改名・削除、Undo・Redo、タブ切替を反映します。一覧にフォーカスがあるときは Esc、またはパネルの × で閉じられます。

Go 版は移動先の原文を開いて `#` の直前にキャレットを置きます。Tauri 版には、字数に空白・コードを含める設定と、ドラッグによる節の移動もあります。 [互換性と確認結果](COMPATIBILITY_PLAN.md#執筆画面のパネル)

### 本文中の見出し

アウトラインに載る H1〜H6 は本文でも太字になり、文字サイズは本文の 1.55、1.38、1.22、1.12、1.06、1.00 倍です。長い見出しは、縦書きでは左の列、横書きでは下の行に、同じ大きさで続きます。行頭の `#` と直後の空白は、キャレットが見出しに入ると現れ、離れると隠れます。末尾に付けた `###` は本文に表示されます。コピー、検索・置換、保存には `#` を含む原文を使います。

設定の「本文」にある「見出し・太字フォント」で「別フォントを指定」を選ぶと、見出しと `**太字**` を指定したフォントで表示します。欧文の字幅もそのフォントで測るため、折り返し位置は表示に合います。原稿用紙では見出しも本文と同じ大きさで升目に並びます。

本文にフォーカスがあるとき、Ctrl/⌘+B で太字、Ctrl/⌘+I で圏点 `[本文(em,goma)]`、Ctrl/⌘+1〜6 で選択した行を見出しに、Ctrl/⌘+0 で見出しを解除します。Ctrl/⌘+/ は選択した行を `//` でコメントにし、もう一度押すと戻します。`<!-- -->` のコメントは外すだけで、コードブロックの一部を選んだときは変更しません。同じ操作をコマンドパレットからも実行できます。圏点は右クリックメニューにもあります。どの操作も Ctrl/⌘+Z で1回ずつ取り消せます。

右クリックの「独自記法」から、ルビ（読みを入力するダイアログ）、縦中横、圏点、記法のクリアを使えます。「行の操作」の「文章方向...」では、選んだ行の文末に行頭・中央・行末の揃え指示を付けます。すでに付いたルビを選んで開くと今の読みが入り、反映すると書き方はそのままで読みだけを置き換えます。縦中横は、付いたものを選んでもう一度実行すると外れます。同じ操作はコマンドパレットにもあります。

「行の操作」の「原稿を整える...」（コマンドパレットでは「原稿を整える…」）は、段落の頭の字下げと、「！」「？」のあとの全角の空きをまとめて入れます。ダイアログで、それぞれ何か所変わるかを見てから実行します。範囲を選んで開くと、選んだ行だけを対象にできます。見出し・リスト・コメント・コード・表・フロントマター・配置指示のある行には、字下げを入れません。Ctrl/⌘+Z で1回で取り消せます。

コマンドパレット（Ctrl/⌘+P）では、本文の操作のほかに、保存点の作成、チェックポイントを開く、別のプロジェクトを開く、最近開いた作品・ライブラリを開く、も選べます。今は使えない項目には、その理由が下に出ます。右には、ショートカットや記法が表示されます。↑↓ で選び、Enter で実行します。最近の作品の右側とプロジェクト切替に出る保存場所のパスは、設定の「ファイルと起動」→「プロジェクト切替にパスを表示」で隠せます。

Tauri 版のローカルプレビューで、両方向の見出しサイズ、折り返し、キャレットを出し入れしたときの原文表示を確認しました。Go 版の見出しは本文色を使います。フォントやテーマによる色、欧文の字送り、折り返し位置に差があります。`#` だけの行は Tauri 版の本文では見出しとして扱われ、Go 版では通常の本文として表示されます。 [見出し組版の比較](COMPATIBILITY_PLAN.md#段階2の続き-本文中の見出し組版2026年11月28日)

## 現行 Then との互換性

全面互換に向けた実装順と合格条件は [Then Go版の全面互換計画](COMPATIBILITY_PLAN.md) を参照してください。

比較元は Tauri 版 Then の `main` のコミット `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`（0.7.0 開発版、PR #80 のマージ）です。これまでの節の多くは浮動パネルの入った `0f39abe75d3478dd9078660784038756f6ec6cba` で測った記録で、`0f39abe..6b8766b` の差は作品全体の置換でコメント行の扱いを検索設定に従わせる修正 `23c39a0` だけです。初回は作業ツリーの HEAD `5369bea5` を基準にしていました。原稿の正本は UTF-8 の `.md`・`.txt` です。Go 版で本文を編集すると、先頭の YAML フロントマターと UTF-8 BOM を保って保存します。原稿全体が CRLF の場合は本文も CRLF で保存します。改行が混在する原稿では、通常の保存で本文を LF に整え、作品全体の置換では置換範囲外の改行を保持します。

起動ポータル、ライブラリの作成、ライブラリ外の作品の取り込み、ツリーでのファイルの作成・改名・削除・ドラッグ移動、途中で終わった取り込みの削除確認、執筆画面のパンくず、作品ホーム、ライブラリ直下の作品一覧、再起動後のタブとパネル配置の復元は実装済みです。本文の左右分割、保存時の外部変更の確認、自動保存と復旧、チェックポイント、パンくずのドラッグによる並べ替え、アイデアの投稿とノート化も実装済みです。Tauri 版には校正とプラグインの補助パネル、最小化・復元のアニメーションがあります。 [画面構成](COMPATIBILITY_PLAN.md#画面構成6b8766b) · [パネルの互換性](COMPATIBILITY_PLAN.md#執筆画面のパネル)

原稿を上書きするときは、最後に読み込んだか保存したファイルの SHA-256 をディスク上の内容と照合します。別のアプリによる変更や削除を確認した場合は保存を中止し、編集中の本文を別名で保存できます。この照合は置換直前に行います。複数アプリの書き込みを協調させるロックと Tauri 版の自動保存・復旧ジャーナルは未対応です。

[`tauri-manuscripts.json`](internal/document/testdata/tauri-manuscripts.json) の開いた本文と保存バイト列は、上記コミットの `src/utils/frontmatter.ts` から取得しました。Go のテストは同じ UTF-16 範囲を置換し、Undo・Redo、保存、再読み込みまで照合します。ファイルがフロントマターの閉じ行で終わる場合は、本文の追加時に区切りの改行を補い、Tauri 版でもヘッダーを認識できる形で保存します。

| 互換性の範囲 | 検証する内容 |
| --- | --- |
| 原稿ファイル | 読み込み、本文編集、再保存、外部変更の検出をテスト済み |
| 編集・組版 | ルビ・傍点・縦中横の記法と UTF-16 範囲を照合済み。禁則・原稿用紙・選択・実機IME・スクロールの全面的な照合は残る |
| 作品・ライブラリ | `.then` の作品設定、構成、資料、Canvas、チェックポイントを移行と往復保存で検証する |
| 書き出し・拡張 | PDF・DOCX・投稿形式、設定、テーマ、プラグインを機能ごとに検証する |

### ルビ・傍点・縦中横

[記法の試料](samples/then-notation.md)を開くと、キャレットのない段落に装飾が付きます。キャレットで段落に入ると、記法を含む原文が現れます。範囲選択でコピーされる文字列も原文です。

| 表示 | 記法の例 |
| --- | --- |
| ルビ | `｜灯台《とうだい》`、`灯台《とうだい》`、`[灯台(rb,とう だい)]` |
| 傍点 | `《《光》》`、`[光(em,goma)]`、`[波音(em,dot)]` |
| 縦中横 | `[12(tcy)]`。縦書きで4コードポイント以内なら1セルに横組みし、5以上は通常の字送りで表示。数字は書体が対応していれば全角字形を使い、感嘆符や疑問符だけの組は少し小さく下寄せ |

[`tauri-inlines.json`](internal/notation/testdata/tauri-inlines.json)には、比較基準の `src/editor/ast/documentAst.ts` から取得した14ケースを収録しています。Go のテストは記法の種類、全文・親文字の UTF-16 範囲、ルビの読みと分割、傍点の種類を比較します。MyGo Tester では、段落移動による原文表示と装飾表示の切り替え、IME入力、Undo、コピーまで確認します。ルビのサイズ・列をまたぐときの配分・縦中横の詰め方は Go 版の実装であり、Tauri 版との画素単位の比較は未実施です。

### コメントの折り畳み

「コメントを表示」または Ctrl/⌘+Shift+/ でコメントを開閉できます。畳んだコメントの直後の行頭で Backspace、直前の行末で Delete を押すと、前後の本文がつながり、コメントは結合した行の後ろに残ります。結合は一度の Undo で戻せます。表示を切り替えると、連続表示ではキャレットの行送り方向の画面位置を保ち、ページ表示では表示中のページの先頭を基準にします。

## 性能計測

試料は [1,000字](samples/1000.txt)、[10,000字](samples/10000.txt)、[100,000字](samples/100000.txt) です。字数は改行を含む Unicode コードポイント数です。アプリ内では、ファイルメニューの「性能試料を開く」から選べます。

試料を開き、本文の任意の位置で1字編集して、ファイルメニューの「計測」または F8 を押します。直近の値を画面下部に表示します。

| 指標 | 測定範囲 |
| --- | --- |
| 編集 | 文書・選択・履歴の更新。組版と描画を始める前までの経過時間 |
| 組版 | 再計算した段落の書記素分割・禁則・列組みと列索引の更新。再計算した段落数と改行を除くコードポイント数も表示 |
| 描画 CPU | 本文の描画コールバックが可視範囲を走査し、必要な字形を整形して MyGo に描画命令を渡すまでの経過時間。描画対象の空白以外のセル数も表示 |
| Go ヒープ | `runtime/metrics` の `/memory/classes/heap/objects:bytes`。計測ボタンを押した時点の Go ヒープ内オブジェクトの合計 |

Windows では QueryPerformanceCounter で時間を測ります。GPU の描画時間、OS IME の処理時間、Go ヒープ外のメモリは測定範囲外です。有効なサンプルがまだない指標には「未計測」と表示します。

```powershell
go test -count=1 -v ./internal/editor -run '^TestPerformanceSamples$'
```

Windows x64 の MyGo Tester で、860 × 480 DIP・22 DIP の本文先頭に「字」を1字挿入したときの実測例です。各行は1回の計測で、Go ヒープ値はテストプロセス全体の値です。

| 試料 | 編集 | 組版 | 再計算 | 描画 CPU | 描画セル | Go ヒープ |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1,000字 | 26.8 µs | 12.7 µs | 1段落・18字 | 90.2 µs | 252 | 2,639,384 B |
| 10,000字 | 4.5 µs | 11.6 µs | 1段落・18字 | 87.8 µs | 252 | 3,218,824 B |
| 100,000字 | 10.2 µs | 27.2 µs | 1段落・18字 | 83.5 µs | 252 | 10,944,488 B |

## ビルドとテスト

Go 1.27.3、MyGo v0.10.0、uniseg v0.4.7 を使用します。資料カードの PDF 表示には go-pdfium v1.21.5 と Wazero v1.12.0 を使います。間接依存も `go.mod` と `go.sum` に固定しています。次は Windows の PowerShell から実行する例です。 [go-pdfium v1.21.5](https://github.com/klippa-app/go-pdfium/releases/tag/v1.21.5)

```powershell
go test -count=1 ./...

$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -trimpath -ldflags '-H=windowsgui' -o dist/ThenNative-writing.exe .

$env:GOOS = 'darwin'
$env:GOARCH = 'arm64'
go build -trimpath -o dist/then-native-writing-darwin-arm64 .

$env:GOOS = 'linux'
$env:GOARCH = 'amd64'
go build -trimpath -o dist/then-native-writing-linux-amd64 .

Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

Linux の実行には GTK 3 とデスクトップセッションが必要です。日本語フォントは Noto CJK JP 系を既定候補にしています。 [MyGo の動作要件](https://github.com/egoist/mygo/blob/v0.10.0/docs/README.md)

Windows 向けの exe 形式インストーラー（`dist/Then-0.8.0-windows-amd64-setup.exe`）は `powershell -ExecutionPolicy Bypass -File .\scripts\build-windows-installer.ps1 -Version 0.8.0` で生成できます。配布 ZIP（`SHA256SUMS.txt` 付き）や、Tauri 版 Then と共存できるユーザー領域（`%LocalAppData%\ThenNative`）へのインストール・上書き更新・アンインストール手順は [DISTRIBUTION.md](DISTRIBUTION.md) と `scripts/build-release.ps1`・`scripts/install-windows.ps1`・`scripts/uninstall-windows.ps1` にまとめています。

## 検証結果

| 対象 | 確認した範囲 |
| --- | --- |
| Windows 11 25H2 x64 | ビルド成功。起動し、メインウィンドウが応答することを確認。試料の状態フォルダーを `THEN_NATIVE_STATE_DIR` で渡し、起動ポータルと「前回の作品はライブラリに取り込まれていません」の表示を UI Automation で確認 |
| macOS arm64 | Windows からのクロスビルド成功。実機での起動・描画・IME 操作は未確認 |
| Linux amd64 | Windows からのクロスビルド成功。実機での起動・描画・IME 操作は未確認 |

Windows の自動テストでは、MyGo Tester 経由の日本語入力、未確定文字列と候補位置、確定・取消、範囲選択、コピー・ペースト、Undo・Redo、書記素単位の削除、スクロール、タイプライターを確認しました。執筆画面では標準幅・ライト・100%と、狭幅・ダーク・125%で、縦横切替をまたぐ Undo、タブの切替、BOM とフロントマターを含む CRLF 原稿の往復保存を確認しています。Windows の実機では、表示倍率125%で Microsoft IME と Google 日本語入力の候補一覧が縦書きの変換箇所の下に出ることを確認しました。 [初回実装の比較表](COMPATIBILITY_PLAN.md#初回実装の比較表) · [候補画面と再変換時間](COMPATIBILITY_PLAN.md#windows-実機での候補画面と再変換時間)

検索・置換は Windows の MyGo Tester で、キーとボタンからの起動、一致への移動と折り返し、タブ・縦横の切替、タイプライターの固定位置、空欄への一件置換を確認しました。すべて置換から1回の Undo で本文と選択が復元されることを検証し、Redo 後の原稿を保存・再読込して本文と BOM・CRLF・未知のフロントマター項目を照合しました。 [検索・置換のテスト](search_test.go)

見出しアウトラインは Windows の MyGo Tester で、ボタンとショートカットでの開閉、マウスとキーによる画面外の同名見出しへの移動、縦横切替、タイプライターの固定位置、長い一覧のスクロールを確認しました。見出しの追加・改名・削除と Undo・Redo、コードブロック内の `#` の除外、見出しのないタブへの切替、一覧表示中の検索も確認しました。開閉と移動の前後で本文と保存状態を照合し、移動を挟んでも1回の Undo・Redo で編集を取り消し・やり直せることを確認しました。 [アウトラインのテスト](outline_test.go)

本文中の見出しは Windows の MyGo Tester で、縦書き・横書きの H1〜H6 と折り返しの描画、折り返した行のクリック位置、コードフェンスと HTML コメント内の `#`、見出しを含む選択範囲の原文コピーを確認しました。アウトラインから移動して改名し、Undo・Redo が本文と一覧の両方に反映されることも確認しました。見出し内を検索・置換した原稿は、UTF-8 BOM、CRLF、未知のフロントマター項目を含めて保存・再読込を照合しました。 [見出しの描画](internal/editor/heading_windows_test.go) · [改名と履歴](outline_test.go) · [検索・置換と保存](search_test.go)

浮動パネルは Windows の MyGo Tester で、標準幅と狭幅それぞれの縦書き・横書き、同時表示、前面化、移動・リサイズ、最小化・復元、一括操作を確認しました。両パネルを開いた状態で、折りたたみ、見出しの移動・改名・Undo・Redo・タブ切替、検索オプション、Ctrl/⌘+F の開閉、正規表現置換をテストしました。開閉や検索条件の変更で本文の組版領域・選択・スクロールを保持し、置換後の保存で BOM・CRLF・未知のフロントマター項目を照合しました。 [パネル操作のテスト](panels_windows_test.go) · [検索・置換と保存](search_test.go) · [改名と履歴](outline_test.go)

起動ポータルとライブラリの準備・取り込みは Windows の MyGo Tester で、標準幅・狭幅それぞれの縦書き・横書きを確認しました。対象は、ポータル、準備画面、取り込み先の選択、取り込みの完了、取り込み後の執筆画面、前回が削除済みのポータルです。標準幅・縦書きでは、直接起動、キャンセル、名前の重複、作成と取り込み、ロックされた原稿による失敗、`library.json` の書き込み失敗、別のライブラリへの取り込み、執筆画面からのフォルダの選択も確認しました。取り込み後には4条件で、文書・作品・ライブラリの検索、Ctrl/⌘+F、作品全体の置換、保存した原稿の BOM・CRLF・フロントマターを照合しています。 [ポータルのテスト](portal_windows_test.go) · [取り込みのテスト](internal/document/library_import_test.go)

ファイル操作は Windows の MyGo Tester で、標準幅・狭幅それぞれの縦書き・横書きを確認しました。確認したのは次の操作です。

- メニュー項目
- ファイルの作成と「-2」の付番
- 空の名前、使えない文字
- パネル一覧からのフォルダの作成と、名前の重複
- 未保存のタブの改名、名前の重複、別のプロセスが開いているファイルの改名失敗、フォルダの改名
- 未保存のタブのドラッグ移動、並べ替え、別のフォルダの前後への移動、自分の中への移動の拒否
- 未保存のタブの削除とキャンセル

どの操作の後も、`project.json` の `order` と未知の項目、原稿の BOM・CRLF・フロントマターを照合しています。`project.json` の書き込みに失敗したときの戻しと、戻せなかったときのフルパス表示、ごみ箱への移動は単体テストで確認しました。取り込み残りの確認は、標準幅・縦書きで、起動時に確認しないこと、キャンセル、削除を確認しています。Ctrl/⌘+F、文書・作品・ライブラリの検索、作品全体の置換、ポータルからの取り込みは、既存のテストを `go test -count=1 ./...` で再実行し、すべて通りました。 [ファイル操作のテスト](fileops_windows_test.go) · [ファイル操作の単体テスト](internal/document/fileops_test.go)

再起動後の復元は Windows の MyGo Tester で、標準幅・狭幅それぞれの縦書き・横書きを確認しました。旧形式の状態ファイルから起動し、3枚のタブ、カーソルとスクロール位置、検索パネルの枠、ファイル・見出しの最小化と一括復元の記録、見出しの切替、ツリーの開閉を保存して再起動し、それぞれが戻ることを確かめています。復元したタブでの置換と保存では BOM・CRLF・フロントマターを照合し、試料ライブラリのファイルが変わらないことも確認しました。標準幅・縦書きと狭幅・横書きでは、改名した原稿の追跡、削除した原稿の除外と通知、ポータルの「前回の執筆を続ける」、縦横切替の保存、作品フォルダーを消したときのポータルも確認しています。`go test -count=1 ./...` で、原稿保存、検索と Ctrl/⌘+F、作品全体の置換、取り込みと取り込み残りの確認、ファイル操作、パンくずとホーム、ツリーと資料カード、起動中のタブ保持の既存テストも通りました。既存のツリーのテストは、作品を離れて戻ったときに「原稿」の段が閉じたまま残る（Tauri と同じ）ことを確かめてから開く手順に直しました。 [復元のテスト](session_windows_test.go) · [コメント行と置換のテスト](internal/document/search_replace_6b8766b_test.go)

左右分割、自動保存と外部変更、復旧は Windows の MyGo Tester で、標準幅・狭幅それぞれの縦書き・横書きを確認しました。分割の入口と見出し、焦点の移り方、検索とパンくずの対象、入れ替えと幅、解除と保存しないこと、700 ms の自動保存と復旧の記録、背景のタブの保存、外部での書き換え・削除への対応、外で作ったファイルのツリーへの反映、正常に閉じなかった実行の記録の提示と戻し方を確かめています。`go test -count=1 ./...` で、原稿保存、検索と Ctrl/⌘+F、作品全体の置換、取り込み、ファイル操作、パンくずとホーム、ツリーと資料カード、再起動後の復元の既存テストも通りました。 [分割・自動保存・復旧のテスト](split_autosave_windows_test.go)

チェックポイントは Windows の MyGo Tester で、標準幅・狭幅それぞれの縦書き・横書きを確認しました。Ctrl/⌘+Shift+S での作成と保存した JSON の項目の順・相対パス・字数とハッシュ、「見る」とステータスバーからの画面、差分の要約と左右表示、「このファイルだけ戻す」（BOM・CRLF・フロントマターのバイト列を照合）、並び順だけ戻す、全体を戻す（加わった原稿をごみ箱へ）、パネルの欄、知らない項目を残した名前とメモの変更と `.bak`、同じ版の書き換えによる停止と再開、削除、退避の削除の拒否を確かめています。外部変更の「読み込む」「上書き」の前のチェックポイントと、入れられないときの中止、復旧の「チェックポイントに保存」も確かめました。パンくずのドラッグは標準幅の2条件で並べ替えと `project.json` の未知の項目を、狭幅の2条件ではフォルダーが「…」にまとまることを確かめています。保存部分と差分は単体テストで、Tauri の `createDocumentAst`・`checkpointDiff.ts`・`checkpointComparison.ts` を同じ入力で実行した値と照合しました。 [チェックポイントのテスト](checkpoint_windows_test.go) · [保存部分のテスト](internal/document/checkpoint_test.go) · [差分のテスト](internal/document/checkpoint_diff_test.go) · [字数とハッシュのテスト](internal/notation/metrics_test.go)

「プロパティ」と「この場面」は Windows の MyGo Tester で、標準幅・狭幅それぞれの縦書き・横書きを確認しました。既定の枠、行の追加と値の書き込み、自動保存後の原稿のバイト列（BOM・CRLF・フロントマター）、復旧の記録、本文の Undo・Redo がプロパティを変えないこと、プロパティの Undo・Redo、リストの項目の削除、型の変更の確認と `library.json`、YAML の表示での壊れた下書きと書き込み、すべて削除、Escape、進捗の保存と `project.json` の未知の項目、概要の書き込み、左右の対象、無題のタブ、フォーカスでの再読込と巻き戻りでの停止を確かめています。再起動後のパネル配置（Go にないパネルの記録を残すこと）、チェックポイントの欄の字数と `countWhitespace`、自動保存の書き込み中のプロパティの変更、復旧で戻すフロントマターも確かめました。プロパティの読み書きは、Tauri の `propertyModel.ts`・`frontmatterYaml.ts`・`frontmatter.ts`・`synopsis.ts` を同じ入力で実行した値と照合しています。 [操作テスト](aux_panels_windows_test.go) · [照合テスト](internal/properties/tauri_test.go)

本文の描画テストでは、Windows の既定書体、MS 明朝、游ゴシックで、句読点の右上配置、鉤括弧、長音符、小書きの「っ」を確認しています。

Windows の縦書きでは、変換候補の基準点を未確定文字列のある列のすぐ下に置きます。座標テストでは、未確定文字列が1列に収まる場合、列末で終わる場合、次の列まで続く場合とページ表示を確認しています。タイプライターでの列移動、横スクロールでの表示範囲外判定、変換取消後の基準点も検証しています。

## 実装

| 実装箇所 | 責務 |
| --- | --- |
| `internal/document` | MyGo TextBuffer、UTF-16とルーン位置の変換、Undo・Redo、UTF-8 読み書き |
| `internal/vertical` | 書記素、段落単位の列組みと基本禁則、座標変換 |
| `internal/notation` | Then のルビ・傍点・縦中横と見出しの構文解析、コードやコメント範囲の判定 |
| `internal/editor/draw.go` | 可視列、選択・未確定範囲・キャレットの描画 |
| `internal/editor/glyphs.go` | 書体の縦書き用字形、約物の代替描画、字形キャッシュ |
| `internal/editor/notation_draw.go` | ルビ・傍点・縦中横の描画 |
| `internal/editor/input.go` | キーボード、マウス、クリップボード |
| `internal/editor/ime*.go` | MyGo TextInputClient、変換前のスナップショット、IME 範囲と Windows の候補位置 |
| `internal/editor/scroll.go` | 横スクロールとキャレット追従 |
| `split.go`・`autosave.go`・`recovery.go` | 左右分割、自動保存と外部変更の確認、復旧の記録と起動時の提示 |
| `internal/proofread`・`proofread_panel.go` | 日本語原稿の校正13ルール、校正辞書・候補抽出、校正パネルと設定・無視リストの保存 |
| `internal/export`・`export_screen.go`・`export_pdf.go` | 投稿用テキスト（カクヨム・なろう・プレーン）、OOXML DOCX、同梱 Vivliostyle Viewer と MyGo WebView `PrintToPDF` による PDF 書き出し・プレビュー |
| `internal/plugin`・`internal/plugin/ticket`・`plugins_host.go`・`plugins_modal.go` | WebView 不要の Go ネイティブプラグイン基盤（`plugin.Host`・`plugin.NativePlugin`・権限検査・永続アンカー・プロジェクト単位データ保存）、管理モーダル、および Go ネイティブ移植版 Ticket プラグイン（`example.todo-board`） |
| `tauri_migration.go`・`tauri_migration_ui.go`・`scripts/` | Tauri 版 `app-state.json` からの読み取り専用・選択式引き継ぎ（自動バックアップと1クリック復元）、Windows インストール・更新・アンインストール・配布スクリプト |
| `internal/brand`・`cmd/genwinres`・`rsrc_windows_*.syso` | Tauri 固定版から受け継いだロゴ SVG・256px アプリアイコン・`ThenSerif-Oblique.woff`（純 Go WOFF 1.0→SFNT 変換・`ui.RegisterFont`）、Windows 実行ファイル埋め込みリソース（6サイズ ICO・PerMonitorV2 マニフェスト・バージョン情報） |
| `internal/metrics` | 実測値の収集 |
| `internal/platform` | OS ごとの既定フォント。ネイティブウィンドウ、IME、クリップボード、ダイアログは MyGo が仲介 |

変更された段落だけを組み直し、表示行数や見出しの行・列の送りが変わったときは後続段落の位置索引を更新します。描画、ポインターのヒットテスト、キャレット、選択、IME の座標は同じ列とセルを参照します。表示外の列は走査せず、字形は必要になったときにキャッシュします。文字サイズや画面の寸法が変わって表示行に入る字数が変わった場合は全段落を組み直します。

MyGo の公開 API、v0.10.0 のサンプル、Windows の IMM32、macOS の NSTextInputClient、Linux の GTK のコールバック順を参照しました。外部の `ui/vertical` からは、記号単位の向きと禁則の方針を参照しました。試作の列組みは、編集位置と段落キャッシュを保持するために独自に実装しています。 [Text-input primitives](https://mygo.run/docs/ui/text-input-client) · [MyGo v0.10.0 の UI](https://github.com/egoist/mygo/tree/v0.10.0/ui) · [MyGo のカスタム入力例](https://github.com/egoist/mygo/tree/v0.10.0/examples/text-input) · [縦書き参照実装](https://github.com/xingkaixin/mygo-native-ui/blob/022d1c661a7832dfc45350c24420eea7c03e53ec/ui/vertical/vertical.go)

## 本文の表示と原稿用紙

右上の歯車から設定を開き、左側のカテゴリを選びます。「外観」では、Tauri 版と同じ66種（ライト36・ダーク30）のテーマ一覧モーダルからの即時切替・保存（グラデーション・角丸・固有の影・トップバー配色・Windows のウィンドウ操作ボタン明暗連動を含む）、UI フォント、作品一覧・スタート画面のフォント（UI フォント／本文フォント）、UI 表示サイズ（85%〜130%）、集中表示での完全フルスクリーン使用を設定できます。トップバー右上のフルスクリーンボタンから集中表示に入り、上端・下端ホバーでパンくずやステータスバーを表示し、右上の「通常表示に戻す」ボタンまたは Esc で戻ります。画面の切り替え（本文・コルクボード・キャンバス・書き出し・チェックポイント）はトップバー右上の画面モードボタンから行えます。書き出し画面（ファイルメニュー「エクスポート」からも開けます）では、作品の原稿（素材フォルダーを除く）を選択・並べ替えて、印刷・文書（同梱 Vivliostyle Viewer による組版プレビュー・PDF 出力、OOXML による縦書き／横書き DOCX 出力、プリセット保存、表紙・目次・表紙画像の作品保存）と投稿用テキスト（カクヨム・小説家になろう・プレーンテキスト、警告一覧、コピーとファイル保存）を書き出せます。コルクボードでは、対象フォルダー直下の原稿を並び順どおりにカード表示し、ファイル名・進捗マーク・概要・字数を確認できます。概要はカード上で直接編集でき（BOM・改行・他プロパティを保持、外部変更時は確認ダイアログ）、ドラッグ＆ドロップで並び替え、カード見出しのダブルクリックや Enter で本文を開きます。コルクボード表示中にファイルツリーやパンくずで別の原稿フォルダーを選ぶと、そのフォルダーのカードに切り替わります。「本文」で縦書き・横書き、フォント、文字組みとページ表示を変更でき、文字表示幅には現在画面での実寸（px）も併記されます。原稿用紙を使用している間は「原稿用紙」の字数と文字サイズが使われ、本文の文字表示幅は操作できません。「ファイルと起動」では、ファイルツリーの見出しガイド線、プロジェクト切替のパス表示、下部のファイルパスと保存点表示、サイドバーのチェックポイント、文書タブの表示とホバー表示（「上端にカーソルを寄せたときだけ表示」）、起動時に前回の作品を直接開く設定を切り替えられます。設定は「閉じる」または Esc で閉じます。

本文では見出し、ルビ、傍点、縦中横、太字、箇条書き、コード、青空文庫の注記、揃え指定、Markdown の表を表示します。欧文・数字・半角空白は書体の字幅で組み、縦書きの欧文と数字は横倒しで描きます。画像記法にポインターを置くと、ローカル画像や HTTP/HTTPS の画像をプレビューできます。

Markdown の表は縦書き・横書きともに、長い内容をセル内で折り返します。空セルをクリックするとそのまま入力できます。Ctrl/⌘+P でコマンドパレットを開き、「表を挿入…」から列数とデータ行数を指定します。列の揃えを変えるには、その列にカーソルを置いてパレットから「表：この列を開始揃え」「表：この列を中央揃え」「表：この列を終了揃え」のいずれかを選びます。

設定から改行記号、行番号、行罫線、現在行、「」内の色分け、コメントの表示を切り替えられます。コメントの表示は Ctrl+Shift+/ でも切り替えられます。折り畳み中にキャレットがコメントに入ると、そこに連なるコメント行がまとめて開きます。原稿用紙では字詰め・行数・専用の文字サイズを指定でき、升目とページ境界の表示を選べます。ステータスバーは原稿用紙の枚数と本文の文字数を表示し、文字数に空白やコードを含めるかは設定で選べます。

設定の「編集表示」で「ページ表示」を選ぶと、本文を用紙単位で表示します。「ページ送り」は横（右から左）と縦（上から下）から選べます。用紙の矢印ボタンやホイールでページを送り、原稿用紙では空欄にも升目を表示します。ページ番号は用紙の右下に出ます。

プラグインは WebView を使わない Go ネイティブ方式で動作します。Ctrl/⌘+P のコマンドパレットから「プラグインを管理…」を開き、組み込みプラグイン（Ticket など）の有効・無効を切り替えられます。Ticket プラグインはカンバン画面（トップバーの画面切替）、サイドバーの「未着手チケット」「進行中チケット」浮動パネル、選択範囲からのチケット作成（右クリック「プラグイン」または Ctrl/⌘+Alt+T）、ステータスバーの現在のチケット表示、ゴミ箱・復旧・完全削除を備えます。プロジェクトごとのデータと永続アンカーは Tauri 版と同じ各作品の `.then/plugin-data/<id>/storage.json`・`.then/anchors.json` 形式で保存されるため、Tauri 版の既存チケットデータをそのまま引き継いで往復でき、プラグインを無効にしても作品側データは残ります。

## 制約

- 縦書きの句読点・括弧・長音符・小書き仮名などは、書体の OpenType `vert` が返す縦書き用字形を使います。字形の変化が確認できない場合、句読点は右上に代替描画し、一部の記号は個別に回転します。縦方向メトリクスや約物前後の詰めは未実装です。 [OpenType の `vert` 仕様](https://learn.microsoft.com/en-us/typography/opentype/otspec190/features_uz#tag-vert) · [日本語組版処理の要件](https://www.w3.org/TR/jlreq/)
- 基本禁則は、次の列へ移せる境界を探します。極端に短い列や連続記号で有効な境界がない場合は通常の折り返しを使います。原稿用紙では行末の約物をぶら下げ、欧文のまとまりの末尾をマスの境目にそろえます。
- 改行のない長い段落を編集した場合は、その段落全体を組み直します。
- MyGo の公開入力 API が提供する未確定範囲と選択を表示します。変換中の文節属性や候補一覧の向きは OS の IME に依存します。複数列にまたがる IME の文字範囲問い合わせには先頭側の1列を返します。Windows の縦書きで候補の座標を求めるときは、見えている選択・変換範囲全体を使います。 [MyGo の Windows 側実装](https://github.com/egoist/mygo/blob/v0.10.0/internal/windows/surface.go#L671-L686) · [Microsoft の候補位置 API](https://learn.microsoft.com/en-us/windows/win32/api/immdev/ns-immdev-candidateform)
- Undo は直近256操作を保持します。変換の確定は1操作です。
- 空の親文字や書記素の途中に境界がある記法は原文で表示します。
