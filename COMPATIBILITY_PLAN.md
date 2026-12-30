# Then Go版の全面互換計画

### 2026-12-30 パネルヘッダーのアイコン横軸揃えとパネルタスクバーの左余白

固定版 FloatingPanels.tsx と floatingPanels.css はコードで確認。左右7pxの固定余白と名前の省略を使用。Go は WinUI の9 DIPを維持し、Default で4 DIPに上書きされる問題と中央揃えによるずれを修正。幅640で「ファイル・見出し」の文字開始位置が Noto Sans JP と Yu Gothic UI の両方で左端から28 DIPになる現象を修正前に再現。TestTaskbarLabelInset で幅640と1600および100%・125%倍率を比較し、「アイデア」ボタンの実ピクセル左余白も検証。

パネルヘッダーでは Segoe Fluent Icons の一部グリフ（`files`/`snap`/`minimize`/`close`）が em ボックス中央より上寄りに描画され、`snap` が 16 DIP で他の右端アイコン（12 DIP）より大きく突き出し、`panelIconDraw` の `chevron-down` が下寄り（y=10..15/24）だったため横軸が揃って見えなかった。`theme_winui.go` に上寄せ補正（`fluentGlyphTopMargin`）を追加し、`panel_chrome.go` で `snap` を 14 DIP・`chevron-down` を y=9.5..14.5 に修正。`TestPanelHeaderAlignment` で 100%・125% 倍率および Noto Sans JP・Yu Gothic UI のファイルツリー・アイデア・検索ヘッダーのアイコン中心 Y のばらつきを検証。なお `ファイルツリー` ヘッダー高さ（35 DIP）はツリーの行座標互換のため維持し、他パネル（42 DIP）とは高さを分けてある。

### 2026-12-30 本文カーソル

固定版の VerticalTextEditor.tsx と base.css はコードで確認。Go 版は表示行が隣に移るとき、操作の種類を問わず、画面内の直前の位置から80msで補間する。Enter・Backspace 専用の判定を廃止し、再組版前の座標をスクロール量で補正する。TestWrappedCaretMotion で縦横の自動折り返しを入力・削除、IME 未確定入力・取り消し、矢印キーで往復し、ReduceMotion も確認。画面外からの移動やレイアウト寸法変更時は即時表示。

固定版の DOM カーソルに対し、Go 版では選択なしの Enter と行頭の Backspace で隣の表示行に移る際も80msで補間する。削除前の座標を保持し、結合後のレイアウトで消えた行を参照しない。TestEnterCaretMotion と TestBackspaceMotion で縦横の行末・途中・空行を確認。固定版の折りたたみコメントをまたぐ結合処理はコードのみ確認。

固定版の VerticalTextEditor.tsx の pointerdown と base.css の caret-color をコードで確認。Go 版は画面内の通常クリック時に8字幅を超える移動も80msで補間する。TestClickCaretMotion で縦横の別行への移動とドラッグ選択時の停止を確認。連続編集の同一原稿内では handlePointer を共有することをコードで確認。

固定版の Backspace 処理と caret-color はコードで確認。Go 版は同じ表示行での後退も4セルまで80msで補間する。削除前の描画目標を保持して字幅を反映する。TestBackspaceMotion で縦横の半角英字・全角文字の連続削除と改行削除時の即時移動を確認。

固定版 6b8766b の VerticalTextEditor.tsx と base.css は DOM の選択と caret-color を使用（コード確認）。Go 版では近距離の移動と同じ表示行での入力（IME の未確定入力を含む、前進4セルまで）を描画だけ 80ms で補間する。選択・ドラッグ・ReduceMotion では補間しない。IME の座標計算は従来どおり。TestCaretMotion を参照。

固定版 synopsisWriter.ts のファイル概要はフロントマターに書く。Go 版のセクション概要は .then/section-synopses.json で管理する。TestSectionSynopsisRestart でカード入力後の saveOnClose と新規セッションの読み戻しを確認。手動保存・作品切り替えは同じ flushSectionEdit を通ることをコードで確認。異常終了時の下書き復旧は対象外。

- 2026-12-30 固定版 fileTree.css の開閉ボタンは中央配置（コード確認）。Go 版では見出し行と矢印の高さを共有し、34 DIP の行で矢印が 4.5 DIP 上にずれていた問題を修正。アプリ本体とテストを internal/app に移し、起動と Windows リソース生成の入口は直下に維持。

- 2026-12-30 固定版の Corkboard.tsx と corkboard.css では進捗は表示のみ。Go 版はファイルカード右上からツリーと共通のメニューで進捗を変更できる。保存先は作品の fileProgress。セクションごとの進捗は追加していない。

- 2026-12-30 追記。固定版 FloatingPanels.tsx はアイコンと名前を併記（コード確認）。Go 独自のアイコン単独表示で左右9 DIPの余白が残り3 DIP右にずれる問題を修正。名前付きも下記の7 DIPへの切替を廃止し通常の間隔を維持。Precious Light で2書体の描画を検査。

- 2026-12-30 パネルバー。固定版 floatingPanels.css の左右7pxを参考に、Go の WinUI で幅不足時の余白を3から7 DIPに変更。名前の省略と横スクロールはGo版のまま。固定版はコードのみ確認。

12月29日追記（セクションボード UI 刷新）。コルクボード・セクションボードの上部ツールバーを固定してカード一覧のみをスクロール可能にし、一体型セグメント（ファイル / セクション）・統合原稿ピッカー・「概要 / 本文」切替を導入。カード・セグメント・ボタン・入力欄の角丸はテーマ定義（`corkRadii` / `squareControls`）に追従し、Index・Shaping・Paper 等の四角系テーマではすべて直角（0）で描画する。見出しカードは概要設定済みに左アクセント縦線を付けて区別し、未設定時は本文冒頭を自動プレビュー表示（クリックで即概要入力）。常設の枠付きボタン・行番号表示を廃止し、ホバー／選択時に「ここだけ書く」と「原稿全体で開く」アイコン、および右クリックメニュー（「このセクションを削除…」：確認ダイアログ・子見出しあり時は配下含む／本文のみ選択・Ctrl+Z で復元・概要自動追従）を表示。コマンドパレットにも「セクションボードを開く」を追加。TestCorkSectionFixedHeaderScrollAndDenseGrid・TestCorkboardSections・TestCorkSectionDelete・TestCorkThemeRadiiSquareAndRounded と `.tmp/corkboard-20261130/sections31-dense.png`・`sections31-scrolled.png`・`sections31-editing.png`・`sections32-contextmenu.png`・`sections32-square-index.png`・`sections32-square-shaping.png`・`go-corkboard-light.png` で確認。

12月29日、Go 版独自のコルクボード見出し表示を「セクションボード」（画面内切替は「ファイル / セクション」）へ整理し、見出し単位の概要管理と見出し単独の集中編集を追加（固定版 6b8766b の Corkboard.tsx はファイル単位のみ）。見出しごとの概要は本文 Markdown にコメントを入れず `.then/section-synopses.json` に `(level, title, occurrence)` 基準で保存し、ドラッグ並べ替え・別ファイル切り出し・見出し名変更時に自動追従する。見出しカード上で概要をインライン編集しながら本文の冒頭抜粋を確認でき、カードヘッダーのダブルクリックや「編集」からその見出しだけの集中編集画面（上部に概要バー・見出し名編集・前後セクション切替・ボード復帰、下に本編と同じ縦書き／横書きエディタを安定マウント）へ切り替え、変更を元タブと自動保存へ即時反映する。TestCorkboardSections・TestCorkSectionDrag・TestCorkNewSection・TestCorkSectionSynopsisAndFocusEdit・TestSectionBodyReplaceEdges と `.tmp/corkboard-20261130/sections30-cards.png`・`sections30-synopses.png`・`section30-focus-edit.png`・`sections30-after-edit.png` で確認。

12月29日、資料 PDF のスクロール中に背後の本文が動く現象を Windows の MyGo ウィンドウで再現（.tmp/scan29/midpoint.log）。固定版 6b8766b の referencePdfScroller は overflow:auto。連続表示は Go 版独自。パネル外枠を保持し、通常・精密・横方向の入力を上下端でも消費。表示範囲と現在ページが変わるときだけスクロールに伴う再構築を行い、画像到着は該当 PDF のみに通知する。独立した PDFium インスタンスを最大2つ使い、進行方向に最大5枚先読みする。長辺1280pxの描画とピクセル複製を維持。TestPDFContinuousScroll で上端・ヘッダー・末尾・横入力、背後の本文位置、画像幅を確認。
Windows 実機で3万字の原稿を中央に置き、前回と同じ生成方法の約257MB、100ページのグレー画像 PDF を確認。全体テストと並走した .tmp/scan29/stress1.log でホイール入力790回のうち本文位置の変化0回、現在ページの画像未取得4回、UIへの確認処理の最長待ち約102ms。100ページ目から97ページ目へ戻り、stress1after.png で確認。旧計測と入力列・負荷のタイミングが異なるため単純な速度比は出せない。同時に複数の大容量資料を開いた際のメモリ消費は未計測。

12月29日、固定版 6b8766b の ReferenceLayer.tsx の単ページ表示と異なる連続表示を Windows 実機で検証。MyGo の実ウィンドウへ WM_MOUSEWHEEL を送り、通常ホイールの移動が再描画で中断される問題を修正。精密入力は従来どおり。大きいファイルは SectionReader を使い、表示中のページと進行方向の2ページを優先し、PDF の更新で全画面を再構築しない。検証資料は .tmp/scan29/gen.py で生成した A4 相当のグレー JPEG 100枚（2480×3508、257,334,974 バイト）。エンジン準備後の単独試験 follow.log で先頭画像まで343ms、通常入力770回の現在ページ画像未取得0回、最終ページ到達後97ページに戻った。画面は followlast.png、followafter.png。全体テスト並走の busy.log は341回未取得。長辺864pxも試したが単独時の未取得数が変わらず文字がぼけたため1280pxを維持。スキャナーの実出力、カラー、混在用紙は未検証。
コルクボードの見出し別は固定版にない。追加時に H1〜H6 を選べるようにした。最後の見出しと同じレベルを初期選択し、見出しなしなら H1。TestCorkNewSection で H3、H6 の追加を確認。

12月29日、資料 PDF とコルクボードを更新。固定版 6b8766b の ReferenceLayer.tsx と base.css は単ページの canvas とスクロール領域。Go 版は幅基準の連続表示で、表示範囲と前後の画像だけを保持する。直近の文書を最大20秒のアイドル時間まで再利用し、別文書の描画時は切り替える。Windows セットアップ時の --prepare-pdf とアプリ起動時の非同期準備で WASM コンパイルを先に行う。配布用 Then.exe の --prepare-pdf を .tmp/pdf30-clean-profile で実行し、初回9.70秒、再利用時0.29秒。キャッシュ未作成のポータブル初回は待つ場合がある。入門 PDF（8ページ）はコンパイル済みキャッシュから別プロセスで先頭画像まで約0.43秒、エンジン準備後は約0.13秒。画面表示完了までの時間は未計測。TestPDFContinuousScroll で20ページのホイール移動、拡大、画像保持を検証。PDFium の描画領域の再利用でページが壊れるため Cleanup 前にコピーした。固定版 Corkboard.tsx・corkboard.css の列幅を参考に、空き列と実カードを同じ枠で配分。Go 独自の見出し別で原稿末尾に H1 を追加し通常の保存・取り消し経路に渡す。TestCorkNewSection で末尾1枚の寸法と本文を確認。インストール全体と大容量資料の実機操作は未確認。

12月29日追記。固定版のカード左右で前後を判定する操作を見出し別にも適用。見出し移動はツリーと同じく子孫を含み、原稿を保存する。カードは固定版の最小高176pxを基に高さ176 DIPに統一。見出し別と原稿選択はGo版独自。Windows GUI版のPDF初期化失敗はWASIが無効な標準出力を調べるため。PDFiumに明示的に io.Discard を渡した。-H=windowsgui と NoInheritHandles の子プロセスで指定PDFを開き、資料パネルでは全6ページを確認した。

12月29日、固定版 6b8766b の Corkboard.tsx と corkboard.css はフォルダー直下の原稿単位。Go 版では同じグリッドで見出し別の閲覧と本文への移動を追加。字数は見出し一覧と同じで、子見出しは独立したカードになる。見出しのドラッグ移動と概要編集は未対応。資料 PDF はガイド、横書き出力、縦書き出力で従来の失敗が再現せず、読み取り中断のテストを追加。64 MiB 以下で開けなかった場合はパスワードエラーを除いて一括読み込みを試す。指定資料は従来の方法で開け、TestReferencePDFLocal で全6ページを描画した。初回失敗の原因は未特定。初期化エラーの永続化と失敗したパネルを開き直しても再試行しない問題を修正。TestReferencePDFReopen、.tmp/test29pdf-final.log と .tmp/tree29pdf/ を参照。

12月29日、固定版 base.css の .documentTabKind の currentColor に合わせて Fluent の原稿・ノートアイコンをタブ名と同色にした。固定版の不透明度 0.6／0.85 は従来の SVG に適用し、Fluent は等倍の濃さ。設定左欄とメニューの配色、幅43%のパネルバーで名前を省略して残す処理は Go 版の独自調整。

全79テーマでツリーと単独の見出し一覧を描画（.tmp/alltheme-final28/）。WinUI の面色を全テーマに適用すると Default と Standard のタブ境界、Default のドック背景、Fluent の下端ボタンの枠が変わるため、winUISurface で分離した。広い行により一覧の表示件数が減り、狭い画面では従来よりスクロールが必要になる。

全テーマの WinUI 表示実験（12月28日）。固定版 6b8766b の src/styles/app/fileTree.css は 12px、11.3px などを使う。今回は Go 独自の比較用にツリーと見出しを 13 DIP、字数を 11 DIP とし、設定・検索・メニューにも WinUI の寸法を適用。原稿面と素材はテーマ別に解決する。Segoe Fluent Icons のない環境はコード確認のみ。

「この文書の見出し」にもファイルツリーと同じ切り出しメニューを追加（TestOutlineHeadingExtract）。固定版の WorkspaceSidebar.tsx の操作を単独の一覧にも広げた。作品外は現在編集中の保存済みファイルに限る。

見出しの切り出しは固定版 6b8766b の WorkspaceSidebar.tsx、headingMoveActions.ts、headingMove.ts とコードで比較。Go では子階層の選択と名前入力を一画面にまとめ、同名の出力先は上書きしない。TestTreeHeadingExtract を追加。

WinUI のファイル名、フォルダー名、ツリー内の見出し、単独の見出し一覧は 13 DIP、字数は 11 DIP。パンくずは階層の省略判定を維持し、山形区切りと角丸のホバー表示を採用。TestWinUIReadingChrome で長い名前を含む原稿を開き、フォルダーへのホバーと「この文書の見出し」への切り替えを確認する。実機の利用者フォントで表示できる文字数は異なる。

実験ブランチの WinUI は Go 版独自のテーマ。既存の Fluent を残し、WinUI は Mica を使わない。TestWinUIContextMenus でギャラリーから明暗を選択し、ツリー、本文、タブの右クリックと行高を確認。mock/winui26-context/ に記録した。側注、分割・資料のミラー、キャンバス、配置メニュー、文章テンプレートは共通スタイルの呼び出しをコードで確認。OS 標準メニューと外部プラグインが独自に描くメニューは対象外。

執筆計画 1.6.0 の並べ替えは別配布プラグイン独自の機能。MyGo Tester でイベントを先頭へ移動し、次に工程と締切の間へ移動した。再読み込み後の順序・日程・連携情報を確認。編集中は行の移動を無効にする。長い一覧の実機操作は未確認。

執筆計画 1.5.0 は新規イベントとイベントへの種類変更で NoImpact を有効にする。旧データは Half の値どおりに半日・終日休みを維持。MyGo Tester で日付変更・保存・再読み込み後の字数、単体テストで休みの重複を確認。実作品での旧版更新は未確認。

執筆計画 1.4.0 では表示幅885px以上で編集欄を1行、535px以上885px未満で2行、それ未満で3行に変更した。MyGo Tester で幅1000pxのメニュー開閉に伴う保存ボタンの位置と大きさが変わらないことを確認。実機での倍率変更は未確認。

執筆計画 1.3.0 では画面とパネルの下部に最大幅550pxの編集欄を置き、日付選択時だけカレンダーを開く。MyGo Tester でイベントの仮表示・保存と、編集中のドラッグ・取消を確認。実機の DPI 切替と IME は未確認。

執筆計画 1.2.0 はカレンダー、イベント、半日単位の執筆量を追加。重複する休みは最大の制約を採用する。IPC の Cursor は旧版で未指定なら既定値。Windows のテスト作品に外部ファイルを読み込み、カーソルの切替と12月28日から30日へのドラッグ保存を確認した。編集欄整理後は MyGo Tester でイベントの期間選択と保存を確認。実機での更新と DPI 切替は未確認。

執筆計画 1.1.0 は工程カードを共通の日付軸に変更した。ID・保存キー・権限は維持。TestPlan でパネルと専用画面の工程名から編集へ移る操作を確認。旧版からのストア更新は実機未確認。

執筆計画は Tauri との互換対象外の外部プラグイン。Windows x64 のパッケージをテスト作品で ReadLocalBundle → installDownload → open-chart の順に確認した。ファイル選択ダイアログ、実機でのドラッグと編集通知は未確認。字数は空白を除く Unicode コードポイント数で、本文の記法を含む。

## 2026-12-25 Default ライトの濃紺

Go 版での配色変更（Tauri との一致は対象外）。ロゴの濃紺を上部バー・タブ列・下端バーに使う。TestDefaultLightNavyShellChrome で作業画面と起動ポータルのキャプションボタンの明暗、パネル一覧のタイルの色を検証。隔離した設定で実ウィンドウを起動し、最小化・最大化・閉じるボタンが濃紺の上で白、明るい準備画面で黒になることを .tmp/default-navy-1225/native-work.png と native-portal.png で確認。キャンバス・設定・コルクボード・エクスポート・テーマ一覧は同じフォルダーの Tester の PNG で確認。ボタンにポインターを重ねたときの色は実機で未確認。

作業面はその後、白 #ffffff に変更した（パネルは #f8f9fb）。画面ごとの PNG は .tmp/default-white-1225/。

## 2026-12-25 パネルタスクバーの長いファイル名

Go 版で追加した資料パネルの表示（Tauri との比較対象外）。ファイル名の幅は最大160 DIP とし、足りなければ72 DIP まで縮めて末尾を省略する。それでも収まらない場合だけ、他のパネルをアイコン表示にする。全文はツールチップで読める。TestTaskFileCap・TestPanelTaskbarLongFileName と .tmp/default-white-1225/taskbar-long-file.png で確認。

## 2026-12-24 起動サイズの復元（0.8.2）

固定版 6b8766b の src-tauri/src/lib.rs で終了時の保存と起動時の復元を確認。Tauri は物理サイズの下限が 720×520 で、最大化時は最大化だけを復元する。Go 版は MyGo の StateKey で通常時の位置・サイズと最大化を記憶し、既存の最小サイズ 480×420 を維持する。初回は 960×680。集中モードの全画面は復元しない。TestMainWindowState で保存先の隔離、負の座標、物理サイズ、最大化と全画面の扱いを確認。異なる DPI のモニター間の復元は MyGo のコード確認のみ。

## 2026-12-24 右クリックメニュー

固定版 6b8766b の DocumentTabs.tsx の右クリック処理と EditorContextMenu.css の最小行高（30px・32px）をコードで比較。Go 版では MyGo の描画メニューに統一し、項目を最小32pxにした。主要操作に線画アイコン、削除に区切りと警告色を使用。資料行・文書タブ・カードの「…」とツリー行の F2・Delete を追加。カードの選択外を右クリックした場合はそのカードだけを対象にする。

TestContextMenuAccess はツリーの Shift+F10、Esc 後のフォーカス、名前変更と削除確認の対象、タブの「…」を検証。TestCardMenuAccess は選択バーと別カードへのキーボード操作を検証。PNG は .tmp/menuaccess24/。Windows ナレーターでの読み上げは未確認。

## 2026-12-24 パネル一覧

固定版 6b8766b の App.tsx と floatingPanels.css をコードで確認。左下のボタン上に3列で表示する配置は維持し、Go 版では展開時に通常パネルと同じ140msのフェードと拡大（98%から100%）を追加。ReduceMotion 時は即時表示。閉じる動作は従来どおり。

## 2026-12-23 Graph の紙の動き

Go 固有の Graph は参考動画の 1.08 秒以降に合わせ、約 2 度傾いた紙が右上から水平に戻る間に影を縮め、後半で本文を表示する。全体は 660ms。通常タブの往復とページ送りを MyGo Tester で確認。連続編集はページ番号の変更通知も読むようにした（コード確認）。高 DPI 実機は未確認。

## 2026-12-23 Graph ダーク

Go 独自の Graph に graph-dark を追加。方眼の端は作業面の色に、動く紙は原稿の色に合わせる。TestGraphPaper でライトからダークに変更し、ページ送り中の紙の明るさを検査する。連続編集は共通の描画経路をコードで確認。

## 2026-12-23 Graph と文書タブの角

固定版 6b8766b の DocumentTabs.tsx と base.css の documentTabItem は右と下の罫線で区切る。Go 版ではカードの角半径が 2 以下なら文書タブとボタンを直角にする。テーマのボタン設定と画面側の個別指定を合わせる。Graph は利用者の動画を参考にした Go 独自テーマ。作業面だけに 16px の方眼を描き、四辺で薄くする。本文の上に入力を通す白紙と影を 320ms 重ね、OS の動きを減らす設定に従う。TestGraphPaper と .tmp/graph23/ で通常原稿を検証。連続編集のページ送りはコード確認のみ。

## 2026-12-23 文書タブ・通知・見出しの開閉

固定版 6b8766b の DocumentTabs.tsx で閉じる操作を確認。動きは Go 版独自。タブの幅は150msで変え、閉じた文書はすぐに文書一覧から外す。「ファイル名で切り替え」は本文位置を保ち、140msでパンくずとタブを切り替える。通常通知と操作付き通知は180msで表示・終了し、新しい通知が届いたら前の終了処理を無効にする。通知の自動消去は追加しない。

ファイルツリーはファイルごとの見出し一覧と各見出しの子孫、「この文書の見出し」は各見出しの子孫を140msで開閉する。閉じた下位見出しは展開時の高さに含めない。TestTabToastHeadingMotion と .tmp/motion23b/ で確認。設定ダイアログとサイドバーは変更していない。実機のフレーム間隔や固定版の実行画面との比較は未確認。

## 2026-12-23 操作時のアニメーション

固定版 6b8766b の CommandPalette.tsx、fileTree.css、base.css をコードで参照。今回の5操作の動きは Go 版独自。パネル新規表示は140ms、最小化・復元は180ms、ドッキングは160ms、ツリー開閉は140ms、コマンドパレットは120ms。最小化・復元時はタスクバー項目の横位置に合わせて作業領域の下端まで枠を動かす。ドッキング時は本文の幅を先に確定し、枠を移動する。テキスト入力欄の再生成を避けるため、移動中のパネル内容の縮小コピーは描かない。

TestWorkspaceMotion で MyGo の時計を進め、途中の PNG を THEN_MOTION_DIR に出力する。OS の設定は Tester の ReduceMotion で再現する。実機の滑らかさは未確認。

## 2026-12-19 原稿・ノートパネルで保存後に IME が切れる問題

Windows の postFileResult は処理後に bumpAll を呼ぶ。従来のテストではこの更新を省いていた。保存中に次の変換を始めて全体更新すると、修正前は HasFocus が true のまま MyGo の TextInputActive と Focused が false になった。原稿とノートの入力欄を ui.For で保持し、リンク索引はパネルにも直接反映する。

TestPanelIMEDuringSave でノート・別原稿・本文と同じ原稿・右ドックの入力クライアント同一性、未確定入力の継続と保存内容を確認。Windows の隔離ビルドでは原稿とノートに WM_CHAR で「春朝花」を送り、各文字の自動保存後に IMR_DOCUMENTFEED の応答が 52 → 54 → 56 → 58 バイトとなることを確認した。候補一覧の手動操作は未確認。記録は .tmp/panel-ime-1219/。

## 2026-12-19 縦書きの原稿パネル起動時のクラッシュ

前回の確認は側注オフの原稿で、初期設定による折りたたみを見落とした。側注オン・縦書きで右クリックから開き、修正前の TestWritingTreeNavigation で実ログ3件と同じ SetViewOptions → caretBlockPoint → Layout.Columns の範囲外参照を再現。NewMirror の行位置を設定適用前に初期化した。修正後は全 Go テストを通し、開いている原稿と未開封の原稿の両方を確認。TestMirrorInitialFolding で空文書・脚注あり／なし・コメント非表示も確認した。

.tmp/panel-crash-1219/ に before.log、all.log、描画 PNG を保存。Windows では別設定の検証用ビルドから openTextPanel を直接呼び、CapturePage で縦書き原稿2枚と側注1件を確認した。右クリックの選択は MyGo Tester で実施。配布版インストール後の手動操作は未実施。

## 2026-12-19 編集パネルの組版と原稿対応

素材ノートの TextArea を本文と同じ Editor に変更し、原稿にも「パネルで開く」を追加。固定版 6b8766b の markdownTables.ts にある表を含め、記法の解析・表示は Go 本文の既存実装を共有する。独立パネルの編集は Go 版の拡張。ノートは横書き、原稿は本文の書字方向に追従。パネルではスクロール表示を使い、原稿用紙・ページ表示・タイプライタースクロールは適用しない。

TestPanelMirrorMarkdownAndComposition で見出し・強調・ルビ、変換中の文字列と確定文の区別、共有 Undo を確認。TestWritingTreeNavigation でパネルへのルビ反映、自動保存、縦横の描画を、TestContinuousEditingMode で連続編集との文書共有を確認した。PNG は .tmp/note-md-1219/。実機 IME と隔離 Tauri の比較は未実施。

## 2026-12-19 行間変更時の側注

Go 版の側注配置で、改行位置が変わらなくても本文の行送り・余白が変われば参照位置を再計算する。固定版 6b8766b に同等の側注表示は見当たらず、Go 版の回帰テストで確認した。TestSidenoteFollowsLineHeight は同じ原稿で行間を 1.5 → 2.5 → 1.5 倍に変更する。修正前は縦横とも4行目の参照位置が 140px に移った後も側注が 92px に残った。修正後の PNG は .tmp/spacing-1219/spacing-*.png。

## 2026-12-19 素材の複数パネル

固定版 6b8766b の ReferenceLayer.tsx は複数カードを描画する。Go 版ではファイルごとに既存のパネルを使い、最小化・ドッキング・タスクバーのファイル名表示に対応した。同じパスは既存パネルを前面に戻す。素材とライブラリ直下のノートは横書きの TextArea で編集し、通常タブと保存先・編集データを共有する。原稿の組版表示はタブで行う。

TestWritingTreeNavigation で複数資料、ノートの入力とタブ同期、自動保存、最小化を確認。PNG は .tmp/refs-1219/*-multi.png。移動時のパス更新と読み込み中の破棄はコードで確認。隔離 Tauri の実機比較は未実施。

## 2026-12-19 縦書き記号

固定版 6b8766b の manuscriptLayout.ts と canvas.css の mixed をコードで確認。Windows ICU の縦向き属性を参考に不等号、罫線、引用符、ダッシュ類の処理を補った。全角コロンとセミコロンはフォントによる差を避けて常に回転するため、ブラウザーの縦字形とは異なる場合がある。全 Unicode の自動判定と実機比較は未実施。

## 素材とキャンバスの操作（2026年12月18日）

Go 版では素材の取り込みと作品間の移動・コピーをツリーから行える。キャンバスでは「送る」メニューと四辺の接続ポートに操作を分けた。TestMaterialsImportAndEntryTransfer と TestCanvasSendMenuAndPortDragConnect が対象。今回の統合では固定版 Tauri との実機比較は行っていない。

## 階層メニューのポインター移動（2026年12月16日）

固定版 6b8766b の EditorContextMenu.tsx は hoverGroup と deferPointerChange を使用。Go 版は MyGo v1.0.0-beta.4 の ui/menu.go にある towardSubmenu と menuAimGrace を利用する。直前のポインター位置と子メニューの手前の両角から移動方向を判断し、隣の項目で停止した場合は最後の移動から300 msで切り替える。範囲外への移動とクリックは即時に反映する。

通常・連続編集の「独自記法」「行の操作」「文章テンプレート」「プラグイン」と、テンプレートカードのメニューボタンは既に共通描画。カードの右クリック2か所も PopoverMenu に変更した。階層のないメニューは変更していない。TestEditorMenuAim は左右への展開、斜め移動中の猶予更新、到着、直下への移動、停止、クリックを確認。TestTextTemplateMenuAim はカード2状態で「削除…」を横切り「フォルダーへ移動」の末尾まで移動。画像は .tmp/menu-aim-20261216/。連続編集・プラグインは呼び出し経路をコードで確認。実機の操作感は未確認。

## 編集表示の設定とコマンドパレット（2026年12月15日）

固定版 6b8766b の BodySettings.tsx と ManuscriptSettings.tsx で別指定だったページ表示と原稿用紙を、Go 版では組み合わせて選ぶ。既存の保存キーと字数・行数の範囲は維持。用紙編集を含む5形式の説明・設定値を Ctrl+P に表示し、編集表示の設定へ直接移動できる。資料ノートは従来の横書き連続表示を維持し、切替コマンドを出さない（コード確認）。TestEditingDisplayPalette は原稿保持・全形式の保存再読込・設定への移動を検証。PNG は .tmp/editing-display-20261215/。

## 用紙編集の操作バー（2026年12月15日）

Go 独自の用紙編集で、切替と倍率操作に既存の panelButton を使い、用紙幅と全体への調整は説明付きのアイコンにした。StepSlider は描画だけを差し替え、入力処理を維持した。TestPaperToolbarDocked と .tmp/paper-toolbar-20261215/ の Standard・Console ダークで確認。組版・本文入力・スクロールの変更はない。

## 用紙編集の2段組と倍率操作（2026年12月15日）

固定版 6b8766b の src/export/linkedDocument.ts の column-fill:auto と column-gap、LinkedExportScreen.tsx の段間指定を参照した。Go 版は用紙編集でも本文の長さから段間を引いて二等分し、縦は上→下、横は左→右に流す。明示的な改ページは残りの段を飛ばす。段間は既定8 mm、0〜15 mm。先の1段組の制限を解消した。PDF・DOCX の設定は独立している。

通常タブの下に倍率（10〜300%）、幅・全体への調整、見開きと段組みの切替を追加。横バーの移動量は見開き全幅と本文ペイン幅の差から求める。TestPaperColumnsAndPan で両方向の2段目への入力・明示改ページ・幅560でのドラッグ後の編集、TestPaperToolbarDocked で左右ドック使用時の操作、TestPaperSettings で段間の復元を確認。画像は .tmp/paper-columns-20261215/。Windows の実機 IME は未確認。

## 用紙編集（2026年12月15日）

固定版 6b8766b の src/components/dialogs/BodySettings.tsx の連続表示とページ表示を維持し、Go 版に editorDisplayMode=paper と editorPaper を追加した。用紙寸法は出力用の PageDimensions と共有する。組版時は 96 DIP/inch 換算の本文幅・文字サイズで行分割とページ分割を行い、描画と座標変換に倍率を反映する。原稿ファイルの内容・改ページ記法は変更しない。

TestPaperEditing は通常タブの縦横、画面寸法と倍率変更、見開きの2枚目への入力、スクロール、旧表示への復帰を検証する。TestPaperSettings は設定の保存・再読込と設定画面を検証する。画像は .tmp/paper-20261215/。複数ファイルの連続編集では既存のページ単位の送りを使う（コード確認）。出力との改行一致、複数ファイルを通した見開き、実機 IME の候補位置は未検証。

TestPaperFormats では A4・A5・B5・B6・A6・132 × 210 mm の各用紙について、縦書き・横書きで 55% と 150% の総ページ数を比較した。用紙編集は1段組。通常タブでは既存のページ送りボタンが次の用紙の本文に重なるため非表示にした。ページ移動はホイール、PageUp・PageDown で行う。

## 公式・外部プラグインのプロセス分離（2026年12月15日）

固定版 6b8766b の src/plugins/types.ts と pluginHostActions.ts の権限確認・登録を参考にした。Go 版では共通の pluginsdk.Serve と標準入出力の IPC を使用する。公式3件は Then の子プロセス、外部は OS・CPU 別の .thenplugin 内の実行ファイルを起動する。旧 JavaScript、WebAssembly、JSON 版は非互換。SDK の権限は OS 上のアクセスを制限しない。公開カタログ、自動更新、署名検証は未実装。

TestOfficialIPC はパネルの時計・純増、選択範囲から伏線の登録、Ticket 入力を確認。TestExternalStore はローカル TLS で確認前の未登録、導入、起動失敗時の復元、更新、破損拒否、再読込、独自描画、削除を検証する。TestBuild はローカルファイルの生成と読み込みを確認。既存の部品単位のテストは同一プロセスで実行。PNG は .tmp/native-plugins-20261201/ipc-*.png。パネルを開いたまま Coral ライトと Rose ダークに切り替え、MyGo の背景、文字、アクセントの追従を目視確認した。独立した Go モジュールからの SDK 利用と梱包も確認。実配布先、OS のファイル選択、実機 IME は未確認。子画面の個別の読み上げ情報は親に転送していない。

## 同梱プラグインストアと伏線名（2026年12月14日）

固定版 6b8766b の src/plugins/types.ts のマニフェストと権限を参照。Go 版の登録済みプラグインを対象に検索・絞り込み・使い方・権限・起動を追加した。従来の有効状態を維持し、「追加」は同梱機能の有効化を行う。外部コードの取得・インストール・更新は扱わない。プレビューは実データを含まない描画例。

TestNativeTicketPluginEndToEndWithPNGs で両方の入口、検索語「草」の絞り込み（検索値を直接設定）、詳細、無効化時の保存データ、再追加と起動を確認。TestWritingPlugins で伏線名の空欄保存を拒否し、名前を入力した後で登録・回収できることを確認。PNG は .tmp/native-plugins-20261201/store-20261214-*.png、grass-20261214-blank-title.png。

## 執筆セッションの草（2026年12月14日）

Go 独自。Claude CLI の提案からプリセット、中央の進捗リング、終了時の色の変化と記録取り消しを採用。設定は開始前の「表示設定」に集約した。既存の作品別履歴を開始日で合算し、時間（1秒・15分・30分・60分）または純増（1・500・1000・2000字）で色を決める。草は日曜始まりで最大25週。作品を横断した集計やセッション外の編集は含まない。

TestGrass と TestWritingPlugins で負の純増、日別合算、12/13 のホバー、タイマー満了、記録取り消しを確認。PNG は .tmp/native-plugins-20261201/grass-20261214-*.png。狭い幅で「なし」が折り返されたためボタンの余白を縮めた。テストの履歴は架空のデータ。

## 執筆セッション・伏線管理（2026年12月14日）

固定版 6b8766b の src/plugins/types.ts にあるビュー・変更通知・アンカーを参照。2本とも Go 版独自の組み込みプラグイン。ネイティブ専用のビューに時計表示、変更通知に本文の確定文字数の差分を追加した。右クリックは body_links.go と continuous.go の既存登録経路をコードで確認。テストではコマンドを直接実行する。

- セッションは作品内の編集中の原稿の増減を集計する。目標字数を優先し、時間のみなら経過率を表示。両方なしでは時計の外周は進まない。タイマー満了時は一時停止。履歴と今日の合計は開始日で集計する。再起動時は保存済みの途中記録を一時停止で読み込む。
- 伏線は本文に記号を加えず、登録時の引用とアンカー ID を保存。個別の引用の再指定、日別グラフ、追加・削除の別集計は未実装。実機での IME と日付をまたぐ操作は未確認。
- TestWritingPlugins でセッション中の挿入・削除・一時停止、伏線登録と回収、ジャンプを検証。PNG は .tmp/native-plugins-20261201/writing-20261214-*.png。

## Glass テーマとテーマギャラリー（2026年12月13日）

- 固定版 Tauri `6b8766b` にはない Go 独自機能として、Glass テーマ（`glass-light`・`glass-dark`、全75テーマ／48ファミリー）と、ベクター描画ミニチュア付きの即適用テーマギャラリー（`theme_glass.go`・`theme_gallery.go`・`theme_gallery_ui.go`）を追加した。
- Glass は白い（ライト）またはチャコールの（ダーク）全面原稿面の上に、`mygo/plugins/glass` の透過ガラス素材＋円錐グラデーション縁取りのドックパネル・ピル型トップバー操作群・パネルバーを重ねる。
- テーマギャラリーは同梱 PNG を使わず、`themeDefinition` と `writingColorsForTheme` の実トークン（トップバー／グラデーション／タブ形状／サイドパネル／Glass 浮遊パネル／TUI 枠線／分離配色／縦書き抽象ライン／Acrylic オーロラ／下端ステータス帯）から `ui.Painter` で直接ミニチュア画面を描画する。カード下はテーマ名のみ（`☀/☾` はライト・ダーク両方あるテーマのみ表示）。クリックで即適用・自動保存（モーダルを閉じたときに変更後のテーマを `themeRecent` へ記録）、変更時のみ「元に戻す」を表示し、「原稿で比較」（Space 切替・前後送り）やスタイル分類・検索・お気に入り（`themeFavorites`）に対応する。
- 検証：`TestGlassGallery`・`TestGlassGalleryFamilies`・`TestAppearanceSettingsAndThemePicker`・`TestTUIThemesEditorFrame` を含む全パッケージ `go test -count=1 ./...`、`go vet ./...`、および描画 PNG（`.tmp/gallery-vector-20261213/`）で確認。Windows 実機での透過ガラス描画と操作感は今後の実機確認に残す。

## 執筆画面の統合（2026年12月13日）

- タブをパンくずの上に置く配置と側注モードは Go 版の追加仕様。今回の統合では固定版 Tauri との実機比較は行っていない。Fluent の Mica 上での表示と側注の日本語 IME は Windows 実機での確認が残る。

## ファイルツリーの表示（2026年12月12日）

- 固定版 `6b8766b` の `fileTree.css` で桁揃えと行メニューの表示条件を確認した。Go 版は、行メニューを名前欄の後ろに置き、字数と進捗記号を右揃えにする。フォルダー集約と原稿の進捗を同じ 12 DIP のアイコンで表し、進捗の絞り込みメニューに記号とラベルを並べる。
- Go 版の設定 `showFileTreeCountsOnInteraction` は既定オフ。オンのときは、ホバー・選択・フォーカス中のファイルに字数を表示する。フォルダーの小計とツリー全体の合計は常時表示する。未着手のファイルの進捗アイコンはホバー・フォーカス時に表示し、未着手だけのフォルダーの進捗欄は空ける。
- `TestFileSettingsTreeCountsOnInteraction` で字数表示の設定保存と切り替え、行メニューの開閉を確認した。常時表示・ホバー・フォーカス時の描画は `.tmp/file-tree-layout-20261212/`。

## 文書タブを最上段に置く試作（2026年12月12日）

- 固定版 Tauri `6b8766b` の `DocumentTabs.tsx` と `base.css` を参照し、タブの選択・横スクロール・パンくずの省略からの移動を踏襲する。試作ブランチでは常時表示の文書タブを最上段に移し、パンくずをその下の細い行に移した。先祖フォルダーや見出しの一部は「…」からたどれる。ホバー表示・集中表示の操作は従来どおり。
- パネル切替とステータスを 32 DIP の一段に統合した。狭いウィンドウではパネル切替の部分を横にスクロールできる。表示中と最小化中を枠線と記号で区別し、一括最小化・復元を同じ段に置く。
- Windows Tester でタブ・パンくず・原稿の上下順、保存状態と文字数の位置、最小幅でのパネル切替・復元と横スクロールを確認した。Ivory、Plum、Default（ライト・ダーク）、Standard、Nagoya の描画 PNG は `.tmp/tabs-first-20261212/`。
- 試作で崩れた Default ライトの選択タブを、既存の上角丸と下辺を開いた描画に戻した。選択タブとパンくずは同じ作業面色。Standard はタブ列とパンくずを同じ白に揃え、細い区切り線を使う。境目のピクセルを確認した PNG は `.tmp/tabs-first-theme-refine-20261212/`。
- パネルバーは Go 版の「外観」で名前表示・アイコンのみを切り替える。名前を表示する場合は UI フォントで測った全文が収まる幅を使い、足りなければアイコン表示とする。パネルの一括最小化・復元と保存点は右寄せにした。
- 選択中の文書を変えたときはタブバーと既存のタブを保持し、選択状態を更新する。色付きヘッダーの選択タブはテーマの本文側の面色・文字色とアクセントの選択線を使う。Promise（ライト・ダーク）、Workbench、Air の描画とタブ切替の作業量、パネル名の表示・保存・復元は `.tmp/panel-tabs-fixes-20261212/` の PNG と Windows Tester で確認した。
- 右端は「ファイルの保存状態 → 文字数 ｜ 保存点 → パネルの一括最小化・復元」の順とした。原稿の自動保存処理中は「自動保存中」と表示し、手動の保存点は区切り線で区別する。Tauri 固定版と同じく、保存点の経過時間と差分は最後に手動で作ったチェックポイントから計算する。描画 PNG は `.tmp/footer-order-20261212/`。

## アイデアパネルの絞り込みと検索（2026年12月12日）

- 固定版 Tauri の `PostStreamPane.tsx` は検索欄を常時表示する。Go の試作は「受信箱・この作品・すべて」と虫眼鏡を上段、記入欄をその下に置く。検索欄は開いたときだけ切替と記入欄の間に表示し、閉じると検索を解除する。選択した一覧内で検索する動作は固定版と同じ。
- `TestIdeasQuickPostAndThreadNote` は入力欄とタブの順、検索欄の初期状態、開いた検索欄への入力と絞り込み、Escape での解除と一覧の復帰を検証する。描画 PNG は `.tmp/idea-controls-first-20261212/`。

## TUI風テーマの整理とタブのアイコン（2026年12月13日）

- Fluent（ライト・ダーク）の常時表示のタブを Default（ライト）と同じ形にした。選択中のタブは上だけ角丸で、下の枠線を外してパンくずの面につなぐ。タブ列は Mica の色（ライト `#f3f3f3`、ダーク `#202020`）のまま、選択タブ・パンくず・作業面を Fluent の三段目の塗り（ライト `#f9f9f9`、ダーク `#282828`）にそろえる。OS の Mica がある環境ではタブとパンくずを同じレイヤー色（`layer`）で塗る。`TestTabsFirstWorkspace` で選択タブとパンくずの色の一致を確かめ、PNG は `.tmp/fluent-tabs-20261213/`。Mica 上の実機の見え方は未確認。

- Mono Press（`mono-press-light`）の配色と名前を Monochrome に置き換え、Monochrome の旧 ID `tui-ivory-light` は `legacyThemeAliases` で `mono-press-light` へ読み替える。保存済みの設定はどちらの ID でも同じ Monochrome で開く。
- 新しいライトテーマとして Islands（`islands-light`）、Modus（`modus-light`、Emacs の Modus Operandi を参考）、Console（`console-light`、Vim の PaperColor Light を参考。既存の Paper と名前が重なるため改名）を追加し、全71テーマ（ライト39・ダーク32）とした。固定版 Tauri にはない Go 独自のテーマ。その後、Modus（`modus-dark`、Modus Vivendi を参考）と Console（`console-dark`、PaperColor Dark を参考）のダーク版を足し、全73テーマ（ライト39・ダーク34）とした。
- Modus と Console は `tuiFrame` で、パネルの見出しを枠線の上に重ね（原稿のファイル名は重ねない）、フォーカス中は二重線と反転で示す。ファイルツリーの選択行・選択タブ・パネルバーの表示中チップを反転し、画面下端を `statusText` のステータス行として塗る。パネルバーの表示中チップはアクセント色で塗り、アクセント色がステータス行と見分けにくい Console ではステータス行の配色を反転する（`hexContrast` が2未満のとき）。画面切り替えボタンは角丸なしの不透明な面にする。背景面（トップバー・タブ列・パネル・原稿面）は1色にそろえ、境目は罫線で示す。PNG は `.tmp/tui-fixes-20261213/`。アイデアの絞り込みは `[受信箱]` のような角括弧表記。ファイルツリーの選択行は、名前・折りたたみ矢印・メニュー・字数・進捗アイコンをすべてアクセントの文字色で描く（`TestTerminalThemeSelectedTreeRow`、PNG は `.tmp/tree-invert-20261213/`）。
- 固定版の `documentTabKind`（原稿は角の折れた紙、資料ノートは罫線の紙、不透明度 0.6・選択中 0.85）を移植し、設定「ファイルと起動」の「タブにファイルの種類のアイコンを表示」（`showDocumentTabIcons`、既定オフ）で表示する。既定ではタブにアイコンを出さない点が固定版との違い。固定版にある進捗の色分けと下書きの破線は未移植。`TestDocumentTabIconsSetting`、PNG は `.tmp/tab-icons-setting-20261213/`・`.tmp/tui-themes-final-20261213/`。

## TUI風テーマ（2026年12月12日）

- Go 版のテーマ一覧に Ivory（ライト）と Plum（ダーク）を追加した。固定版 Tauri `6b8766b` のテーマ一覧にこの2案はない。既存のフローティングカードを使い、選択タブとフォーカス中のカードを 1 DIP のアクセント色の枠で示す。
- Ivory は原稿面を白、操作面を白から明るいグレー、選択・フォーカス枠をチャコールに変更した。警告やエラーの色は残す。原稿面に対する本文色のコントラスト比は Ivory が 15.52:1、Plum が 10.39:1。Windows Tester の原稿面とフォーカス枠の描画は `.tmp/ivory-monochrome-20261212/`。
- Ivory の表示名を Monochrome に変更した。保存済みのテーマ ID `tui-ivory-light` で引き続き同じテーマが開く。Windows Tester のテーマ選択と本文の描画は `.tmp/theme-monochrome-20261212/`。

## キャンバスの拡大・縮小（2026年12月10日）

- 固定版 Tauri `6b8766b` の `canvas.css` はキャンバスの左上を拡縮原点にする。MyGo 1.0 の `Pose` は原点を含む変形全体を設定するため、直前の `Origin(0, 0)` が上書きされていた。原点を `Pose` に含め、Tauri と同じ座標でカードと接続線を表示する。100% 表示では引き続き位置だけを設定し、文字をデバイスピクセルに揃える。
- `TestCanvasCardsPaintAtReducedZoom` は、Windows の125%スケールでキャンバスを46%に縮小し、計算どおりの座標にカードの背景色が描かれることを確認する。

## MyGo 1.0 beta.4 移行（2026年12月8日、`migrate/mygo-v1.0.0-beta.4`）

- 依存を `github.com/egoist/mygo v0.10.0` から `v1.0.0-beta.4` へ更新し、`internal/editor`・`internal/plugin`・`internal/plugin/ticket`・`package main`・全テストを MyGo 1.0 の retained / signal API へ全面移行した（`TODO(mygo 1.0)` 0 件）。
- 設計（`reactive.go`・`app.go`・`internal/editor/editor.go`・`internal/editor/continuous.go`）：
  - `application.ui` にドメイン別シグナル（`app`・`topbar`・`tabs`・`dock`・`panels`・`taskbar`・`status`・`adjLinks`・`modals`・`screen`）を配置し、`centerStageKey` で編集面（`Editor` / `ContinuousView` / `canvasView`）を常駐させた。ステータスバーの文字数・保存状態はシグナル購読テキストで直接更新する。
  - `Editor` / `ContinuousView` は `OnPointer`・`OnPointerMove`・`OnHover`・`OnScroll`・`OnKey`・`OnFocus`・`PopoverMenu` へ分離し、`e.repaint()` / `e.suggestSig` / `e.imageSig` / `e.viewMode` で局所更新する。
  - 移行時に見つかった操作性不具合も同時に修正：`project_tree.go` の修飾キー購読除去と `TrackScroll(a.treeScroll)` 追加、タブ列 `ScrollView` の常駐化と初回フレームでの自動スクロール、モーダル開閉時の `navigationDisabled` 同期、連続クイック検索・アイデア検索欄の入力中フォーカス保持。
- 検証結果：
  - `mygo vet ./...`：指摘 0 件。
  - `go test -count=1 ./...`：全パッケージ通過（`thennative` 含む 13 パッケージ）。
  - 保持型パフォーマンス予算（`TestEditorRetainedWorkBudget`・`TestAppTypingRetainedWorkBudget`）：フルアプリ構成（縦書き・横書き両方）で、定常入力 10 文字 `Made=0`（`Measured=20`・`Arranged=10`・`Painted=160`・`Reused=80`）、IME 変換＋確定 `Made=0`、矢印移動＋ホイールスクロール `Made=0`、`Untracked=0`・`StaticEffects=0`・`OwnedWrites=0`。
  - 描画確認：`.tmp/mygo10-verify/` の 9 画面 PNG（ポータル・縦書き本文・コマンドパレット・原稿用紙・ドックパネル・Canvas・コルクボード・テーマ選択・書き出し）を目視確認。
  - クロスビルド：Windows amd64・macOS arm64・Linux amd64 の 3 ターゲットで `go build` 通過。
- Tauri との違い・残確認：
  - テスト側のみ MyGo 1.0 の仕様変更に合わせて更新（`RoleListBox`/`RoleOption` がアクセシビリティ上で `RoleList`/`RoleListItem`+`Selectable` へ解決される点、`AccessInfo.Bounds` が `ScrollView` にクリップされる点、`PopoverMenuButton` がインウィンドウメニューになった点、`Tooltip` が `Description` に前置される点）。製品側の挙動は従来と同じ。
  - 未確認（コード・Tester 検証のみ）：Windows 実機での Microsoft IME / Google 日本語入力の候補位置と体感遅延、Fluent/Acrylic の OS 背景素材（Mica/Acrylic）、WebView2 埋め込みプレビュー・PrintToPDF、macOS/Linux 実機起動。

## 移行後の修正（2026年12月9日）

- 0.8.1 の Windows x64 配布には、復元タブの自動保存修正（PR #91）までを含める。比較元は固定版 Tauri `6b8766b`。
- 前回のセッションから復元した原稿タブにも、通常のタブと同じ本文の変更通知を登録する。MyGo 1.0 移行後の復元経路ではこの登録が抜け、保存状態と文字数が更新されず、自動保存のタイマーも始まらなかった。固定版 Tauri の本文変更後の保存状態と 700 ms の待機をソースで照合した。`TestRestoredTabsAutosave` で縦書き・横書きの IME 入力、表示の遷移、原稿のバイト列を確認した。描画 PNG は `.tmp/autosave-status-20261209/`。
- 連続編集で原稿が切り替わると、パンくず、ツリー、補助パネルも切り替わる。パンくずやツリーからの移動は連続編集の中で行う。固定版 Tauri にはフォルダー単位の連続編集がない。`TestContinuousBreadcrumbsAndTreeSync` と `.tmp/continuous-sync-equals-20261209/` の PNG で確認した。プラグインホストの同期は呼び出し経路をコードで確認した。
- 縦書きの「＝」「゠」は縦向きにし、フォントに縦字形がないときは回転して描く。`TestVerticalFullwidthEqualsOrientation` と同ディレクトリの PNG で確認した。固定版との実機描画の比較は次の節目に行う。
- Default ライトの面と選択表示、Fluent のタスクバー、ファイルツリー名の進捗色設定は Go 版での変更。`TestDefaultLightSeamlessFolio`、`TestFluentTaskbarChipBorders` と設定の保存・描画テスト、および `.tmp/default-folio-verify-20261209/` と `.tmp/tree-name-color-20261209/` の PNG で確認した。

## MyGo 1.0 beta.4 の確認状況（2026年12月7日）

- 工数は未測定。確認済みなのは、依存更新時のコンパイルエラーと公式移行ツールの指摘範囲。本文の入力・再描画・日本語 IME を beta.4 で動かす試行は未実施。

## Canvas の追加アイコンと更新確認（2026年12月7日）

- 固定版 `CanvasWindowApp.tsx` では「資料を追加」と「この順で原稿を作る」の両方が紙の形を使う。0.8.1 では埋め込みの「投稿を追加」と別ウィンドウの「資料を追加」をフォルダーとプラスの形に揃え、原稿作成は従来の紙の形とした。操作経路は `TestCanvasManuscriptFromCards` と `TestCanvasReferenceCardsAndNoteFileCards` で確認する。
- 設定「Then について」は Go 版で追加した。公開版の比較と Windows 用セットアップの検出は `TestCheckRelease`、狭い画面でのキーボード操作と版表示は `TestSettingsNarrowKeyboardNavigation` で確認する。NSIS 版はダウンロードに案内し、MSIX 版は Store に更新を任せる。
- MyGo 1.0 beta.4 への依存更新では、本文エディタの `ui.Handle`・`ui.Services` と Ticket の旧ウィジェット API でビルドが止まる。アプリの状態・描画・テストを新しい UI API に移行するまで、依存は 0.10.0 を使う。
- 公式の `migrate-ui -write=false` でアプリ全体は74ファイル・1,960件、本文エディタは15ファイル・91件。繰り返し使うスタイルの指摘を含む。手で動作を移す箇所は、本文の `HandleInput` をイベント別のハンドラーへ分ける処理、状態更新に応じた再描画、フォーカスと IME の連携。
- Store 対応は延期した。Default（ライト）は現行のタブ・原稿面・固定パネルの構成で操作部の配色を比較する（`.tmp/default-081-refined/`）。案の確定後、採用案を Go 版に組み込む。

## 縦書きの「─」（2026年12月6日）

- 固定版の `text-orientation: mixed` に合わせて、「─」（U+2500）を縦書きでは縦線で描く。連続する線は字間を埋め、端を同じデバイスピクセルに揃えてつなぐ。`TestBoxDrawingLightHorizontalOrientation` と縦横の PNG で確認。

## ファイルツリーの進捗（2026年12月6日）

- 固定版の `WorkspaceSidebar.tsx` に合わせ、原稿行右端の進捗記号をクリックして現在の状態を示す5択のメニューを開く。原稿を開かずに変更でき、保存は「この場面」と共通。メニューは MyGo の標準表示を使う。`TestWritingTreeNavigation` で操作と保存、描画 PNG で標準幅・狭幅の表示を確認した。

## Windows x64 セットアップ（2026年12月6日）

- Go 版 0.8.0 の NSIS セットアップに `LegalCopyright` を追加した。Go 版は `%LocalAppData%\ThenNative` に導入し、旧 Tauri 版の `%LocalAppData%\Then` と共存できる。公開対象はセットアップ EXE。
- NSIS 3.13 で警告なくビルドし、Windows の EXE プロパティで製品・ファイルのバージョンと著作権情報を照合した。隔離先への新規導入後、`Then.exe` と第三者ライセンスの SHA-256 がビルド元と一致した。

## Fluent の編集面と固定パネルの整列（2026年12月6日）

- Mica が有効な Fluent の通常のタブ表示では、選択タブと同じ背景色を左右の固定パネルまで含む編集領域全体に描く。本文のカードには薄い枠を付け、上下に 8 DIP の余白を取り、左右の固定パネルと上下端を揃える。固定版の `DocumentTabs.tsx` と `shared-variants.css` でタブと編集面の構成を確認した。Fluent は Go 版独自のテーマなので、Mica 上のレイヤーは WinUI の構成を参照した。
- `TestFluentWorkspaceAlignsWithDockedPanels` で、ライト・ダーク両方のタブと背景面の継ぎ目、および編集面の外枠と固定パネルの上下端の一致を確認する。描画 PNG は `.tmp/fluent-workspace-preview-20261206/` に出力する。

## パネルの固定、行番号、DOCX の目次（2026年12月5日）

- Go 版ではパネルを左右端・四隅の6か所に固定でき、同じ側に2枚置くと上下に分割する。本文幅が不足する場合はパネルを本文に重ねる。固定位置と分割比率は `app-state.json` に保存する。角丸テーマの余白と影は固定版の `shared-variants.css` に合わせた。パネルのドラッグ、固定、復元は `TestPanelSnapAndDockWorkflow`・`TestPanelDockUnitTransitions` と PNG で確認した。
- 行番号は固定版の `VerticalTextEditor.tsx` と同様に表示行の開始位置を基準に描く。箇条書きや地付きで本文を字下げしても行番号は揃う。縦書き・横書きの連続表示とページ表示を `TestLineNumbersStayAlignedOnIndentedLines` と PNG で確認した。
- DOCX では、固定版の非表示 `TC` フィールドで Word の目次更新に失敗する場合があった。Go 版は見出しの専用スタイルから目次を生成し、先頭に見出しのない原稿だけ `TC` フィールドを使う。Go テストと Word での目次更新・PDF 出力で確認した。

## 文書タブの横スクロールと Fluent・Acrylic テーマ（2026年12月5日）

- 固定版 `DocumentTabs.tsx`・`base.css` に合わせ、タブ列を横スクロール（スクロールバー非表示）にし、縦ホイールを横送りに変換した（Ctrl・Shift 付きと横方向のホイールは対象外）。タブ幅は `flex: 0 1 210px; min-width: 116px` と同じく 210〜116 DIP で縮めてから溢れさせる。アクティブなタブは従来どおり表示範囲に寄せる。`TestDocumentTabStripScrolls` と PNG（`.tmp/tab-scroll-20261205/`）で確認。
- 違い：固定版はドラッグ並べ替え中の端での自動スクロールがあるが、Go 版はタブのドラッグ並べ替え自体が未実装。
- Go 独自テーマ「Fluent」（`fluent-light`／`fluent-dark`、Fluent 2 のトークン：マイカ基調 #f3f3f3／#202020、レイヤーとストローク、角丸 4/8、Windows アクセント #005fb8／#60cdff）と「Acrylic」（`acrylic-glass-light`／`acrylic-glass-dark`）を追加し全67テーマ（ライト36・ダーク31）とした。Acrylic はアプリが描くオーロラ状の壁紙の上で、トップバー・タブ・パネル・原稿カード・タスクバー・ステータスバーを MyGo の `plugins/glass` のすりガラス（シェーダー、全OS共通）で描く（`theme_acrylic.go`）。原稿カードは濃い色味でぼかし、本文のコントラストを保つ。旧 Tauri の `acrylic-light`／`acrylic-dark` は従来どおり `workbench-light`／`dark` へフォールバックする。`TestFluentAndAcrylicThemes` と PNG（`.tmp/theme-fluent-acrylic-20261205/`）で確認。
- 見直し（同日）：ウィンドウを OS の背景素材で作るようにした（`main.go` の `WindowOptions.Vibrancy`、`theme_material.go` の `syncWindowMaterial`）。Windows は素材付きで作ったウィンドウでしか素材を出せないため常に Mica で作り、Fluent は Mica、Acrylic は Acrylic、他のテーマは素材なしへ `SetVibrancy` で切り替える。素材が出ている間（`ui.Context.Vibrancy`）は、ルート・トップバー・タブ列・カードの周囲・タスクバー・ステータスバーを透明にし、押し出しで並ぶパネルと原稿カードを半透明のレイヤー色（`themeDefinition.layer`／`card`／`stroke`）で塗る。本文の上に重なる浮動パネルは文字が透けないよう不透明。Acrylic の面は Liquid Glass 風に、左上と右下が明るい縁（`BorderConicGradient`）と上端の光沢を付ける。素材が出ない環境（Linux、Windows 11 22H2 より前）では、Fluent は不透明の配色、Acrylic はアプリが描く壁紙＋`plugins/glass` のすりガラスに戻る。
- Fluent 2 への準拠（配色以外。UI フォントはテーマで変えず利用者の設定のまま）：Mica の上に WinUI のレイヤーを重ねる構成、TabView 形式のタブ（選択中のタブは上角 8 の角丸で本文レイヤーとつながり、他は透明）、フォーカス表示を本文色に、ホバーを半透明の Subtle Fill に、パネルバーとファイルツリーの選択に 3 DIP のアクセントの縦・横ピル、角丸 4/8、浮動面の影。
- 確かめた方法：`TestFluentAndAcrylicThemes`（素材の切替、レイヤーの半透明、Fluent のトークン、既定テーマへ戻すと素材が外れる）、背景の代わりを敷いた PNG（`.tmp/theme-material-20261205/`）、隔離設定の QA ビルドを Windows 11 で起動した画面取得（`.tmp/material-qa-20261205/`：Acrylic ライト・ダーク、Fluent ライト、Default に変化がないこと）。
- 未確認・残り：Acrylic の描画負荷（OS 側の素材は DWM が描くので軽いが、未計測）、macOS での見え方、連続編集・コルクボード・Canvas・書き出しなど他の画面のレイヤー化（現状は各画面の不透明な面）、Fluent のアイコン（Segoe Fluent Icons ではなく既存の線画アイコン）とアニメーション。

## 資料ノートとタイプライター追従（2026年12月3日）

- 固定版の `editor/noteMode.ts`、`App.tsx`、`TopbarActions.tsx` に合わせ、作品の資料ノートを横書きの連続表示にする。原稿用紙・タイプライター・ガイドを解除し、トップバーの縦横切替を無効にする。分割ペインも文書ごとに判定し、保存済みの原稿設定はそのまま適用する。
- 固定版の `editor/typewriterScroller.ts` と同じ時定数 30 ms の指数補間と上限 250 ms を、縦書き・横書きの連続表示に適用した。Go 版の「固定位置への移動を滑らかにする」は既定オフで、`smoothTypewriterScroll` として保存する。手動スクロールで追従を中断し、日本語 IME の未確定文字列の表示中は即時追従する。
- MyGo Tester で描画し、`.tmp/note-typewriter-20261203/` の PNG で縦書き原稿用紙と横書きノートの分割表示、チェックボックス、補間中と停止後の違いを確認した。Tauri との照合は固定版のソースで行った。

現行の原稿と作品ライブラリを開き、Tauri版と同じ場所から同じ操作をして、データを保ったまま作業を続けられるGo版を作る。最初にWindows x64で執筆画面を揃え、作品管理、周辺機能、書き出しまで広げる。macOS arm64とLinux amd64は各段階でビルドし、実機での入力・描画・保存を確認してから対応範囲に加える。

## 比較基準と現在地

比較元は Tauri 版 Then の `main` の `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`（2026年11月28日、PR #80 のマージ）。バージョン表記は 0.7.0 の開発版で、同日時点の最新公開リリースは v0.6.6。ソースは隣の `../then` から `git archive` で固定コミットを取り出して読み、作業ツリーとブランチには触れない。検証用ビルド、原稿、作品ライブラリ、フォント、設定を固定し、比較ごとに使ったコミットと配信 JS のハッシュを記録する。Plotは移行ノート、旧Ideaスレッドは投稿・ノートへの移行を対象にする。廃止されたAI会話は旧データ保全を対象にする。 [比較元のコミット](https://github.com/maybefix/Then/commit/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95) · [公開リリース v0.6.6](https://github.com/maybefix/Then/releases/tag/v0.6.6) · [操作マニュアル](../then/docs/USER_MANUAL.md)

経緯として、初回は作業ツリーの HEAD `5369bea5` を基準にし、段階1〜3の大半は浮動パネルの入った `0f39abe75d3478dd9078660784038756f6ec6cba`（PR #79 を含む）で測った。`0f39abe..6b8766b` の差は、作品全体の置換でコメント行の扱いを検索設定に従わせる修正 `23c39a0` だけ。変わったファイルは `src/search/textSearch.ts`、`src/search/editorFindReplace.ts`、`src/editor/ast/projectAst.ts`、`src/editor/ast/documentAst.ts`（`findCommentLineRanges` の改行判定）、`src/projectSearchActions.ts`、`src/App.tsx`（作品検索の呼び出し1か所）と2つのテストスクリプトで、画面構成は変わっていない。

Go版は縦書きの基本編集、UTF-8原稿の読み書き、外部変更時の上書き中止、ルビ・傍点・縦中横、浮動パネルの検索・置換と見出し、作品のファイルツリー、作品・ライブラリ横断検索、作品全体の置換、起動ポータルと取り込み、ファイル操作、パンくずと作品ホーム、再起動後のタブとパネル配置の復元、本文の左右分割、保存時の外部変更の確認と再読込、自動保存と復旧、チェックポイント（外部変更・復旧との連携を含む）、パンくずのドラッグによる並べ替え、段階4の補助パネル「プロパティ」「この場面」（素材の欄を除く）まで実装済み。Windows の縦書きでは Microsoft IME と Google 日本語入力の候補位置を実機で確認した。 [Go版の検証結果](README.md#検証結果) · [候補画面と再変換時間](#windows-実機での候補画面と再変換時間)

## 画面構成（`6b8766b`）

執筆画面は上から、トップバー、タブ、本文、下部のパネル一覧（タスクバー）とステータスバーで構成する。左右の固定サイドバーはなく、ファイルツリーや検索などは、左下のパネル一覧から開く浮動パネルとして本文の上に重なる。コンポーネント名の `LeftSidebar`・`RightSidebar` は、浮動パネル `FloatingPanel` の中身として使われているだけで、画面の名前ではない。 [App.tsx](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/App.tsx) · [FloatingPanels.tsx](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/layout/FloatingPanels.tsx) · [floatingPanelState.ts](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/layout/floatingPanelState.ts)

| 部分 | `6b8766b` の構成 |
| --- | --- |
| トップバー | ファイルメニュー、パンくず（ライブラリ・作品・フォルダー・原稿・見出し）、集中表示、縦横切替、テーマ、設定、モード選択（本文・コルクボード・Canvas など）。Windows はウィンドウボタンを重ねる。 |
| タブ | 作品ごとの原稿タブ。原稿タブがないときは作品ホーム（`ScopeStartPage`）を本文の位置に出す。 |
| 本文 | 縦書き・横書きのエディタ。本文モードでは「隣のペインで開く」で左右2枚に分割できる（`documentSplit`、起動中だけの状態）。 |
| パネル一覧とステータスバー | 下帯 `workspaceFooter` に、左から「パネルを開く」ボタン、開いている機能パネル、開いている資料カード、一括最小化・復元。その下にステータスバー（保存状態、保存点、字数、プラグインの項目）。本文・コルクボード・Canvas のモードで表示し、集中表示では隠す。 |

浮動パネルの種類と既定の枠（パネル層の左上からの DIP。`x: -1` は右端から 16 DIP 空けて置く）。保存済みの枠がなければこの値を使い、`fitPanelFrame` で幅 240・高さ 144 以上、パネル層の内側に収める。

| パネル（ID） | ラベル | 既定の位置と寸法 | 中身 |
| --- | --- | --- | --- |
| `files` | ファイル・見出し | (16, 16)・360 × 500 | `LeftSidebar`。上部で「ファイルツリー」と「この文書の見出し」を切り替える（`outline: "all" \| "current"`）。ツリーは「原稿」「素材」「投稿」の段（Binder）、進捗の絞り込み、ライブラリ直下と作品の一覧。 |
| `search` | 検索 | (-1, 24)・420 × 530 | `ProjectSearchPanel`。文書・作品・ライブラリの範囲、置換。 |
| `scene` | この場面 | (-1, 16)・340 × 460 | `RightSidebar` の場面の情報。 |
| `connections` | つながり | (-1, 42)・340 × 460 | リンク・投稿・ボードのつながり。 |
| `idea` | アイデア | (-1, 68)・340 × 460 | 投稿とノート。見出しに「Idea Board を開く」。 |
| `proof` | 校正 | (-1, 94)・340 × 460 | 校正の指摘と辞書。 |
| `properties` | プロパティ | (-1, 120)・340 × 460 | フロントマターのプロパティ。 |
| `plugin:<プラグインID>:<ビューID>` | プラグインのビュー名 | 補助パネルと同じ規則で (-1, 16 + 26 × 順番)・340 × 460 | 固定版 6b8766b の floatingPanelState.ts は同時に1つ。Go 版は複数を同時表示し、初期位置の重なりを抑える。TestOfficialIPC で個別・一括復元を確認。 |
| `reference:<カードID>` | 資料のファイル名 | 資料カードの配置（`ReferenceLayer`） | 画像・PDF・テキストの資料カード。既定の状態は「開く」で、タスクバーの「開いている資料」に並ぶ。 |

パネル一覧のランチャーは、上の固定パネル（files・search・補助パネル・プラグイン）のタイルに続けて「ファイルを追加」「フォルダを追加」を並べる。パネルの状態は `open`・`minimized`・`closed` の3つ。開く・前面化すると `order` の末尾に移り、`order` の順に重ねる（z-index は 8 + 順番）。一括最小化では表示中のパネルを `restore` に記録し、一括復元でそれを開き直す。移動はタイトルをドラッグし、端から 12 DIP 以内で端に揃う。右下の取っ手でサイズを変える。最小化と復元には 190 ms のアニメーションがある。

開閉・並び・枠・見出しの切替は、WebView の `localStorage` の `then:floating-panels:v1` に `{ entries: { <ID>: { status, frame? } }, order, restore, outline }` の形で保存する（`app-state.json` ではない）。保存値がないときは、旧版の `app-state.json` の `leftSidebarCollapsed`・`leftSidebarView`・`rightSidebarCollapsed`・`rightSidebarTab`・`rightSidebarWide` から最初の配置を作る（右サイドバーが広い設定なら枠 (-1, 16)・480 × 460）。

Binder は独立した画面ではなく、ファイル・見出しパネルのツリー（原稿・素材・投稿の段）と、トップバーのモード選択から入るコルクボード・Canvas に分かれている。再起動後のタブ復元は `restoreWorkspaceFromState` が `app-state.json` の `documentTabsByWorkspace` から行い、左右分割は保存しない。

## 互換性の合格条件

| 領域 | 合格条件 |
| --- | --- |
| データ | 複製した既存ライブラリで、Tauri版 → Go版 → Tauri版の順に開き、編集・移動・保存した対象と関連リンクを確認できる。編集対象外の原稿・添付・未知の項目を保持し、外部編集や保存失敗時に元データと編集中の内容を回収できる。 |
| 操作 | 同じ操作手順で、選択、カーソル、Undo・Redo、ファイル状態、設定、復元結果が一致する。キー割り当て、フォーカスの順番、コンテキストメニュー、右クリック、ドラッグにも同じ受け入れテストを用意する。 |
| UI | Windowsでは、同じテーマ・フォント・ウィンドウサイズ・表示倍率で、主要画面の配置、ラベル、余白、状態を比較する。標準幅と狭幅、100%と125%、ライトとダークを初期の比較条件にする。macOS・Linuxではアプリ内の情報構造と操作の結果を揃え、OSのウィンドウ枠やファイルダイアログはそれぞれの標準に従う。 |
| 組版と出力 | 同じ入力と設定で、列・行の境界、禁則、原稿用紙の枚数、ルビ・傍点・縦中横、書き出しのページ割りと文字の欠けを検証する。編集コアの座標と描画の両方を確認し、字形のラスタライズ差は固定条件で確認する。 |
| 性能 | 同じWindows機・原稿・編集位置で、入力確定から表示までの中央値とp95、スクロール時のフレーム間隔、起動、アプリのプロセスツリーのメモリを比較する。1万字と10万字で複数回測り、Tauri基準値と計測のばらつきから許容範囲を決める。CPUの区間計測は遅延の切り分けに使う。 |

比較表には機能ごとに、現行版の入口、再現手順、期待値、Go側テスト、実機確認を記録する。既存テストを再現できる項目は同じ試料を使う。見た目は静止画と操作後の画面を、保存結果は原稿のバイト列と関連データを照合する。公開版の出荷判定では、未解決のデータ損失、編集を続けられない入力不具合、開けない既存データを確認する。 [現行版の長文性能調査](../then/docs/PERFORMANCE_100K_2026-10-21.md) · [MyGoのテスト手段](https://mygo.run/docs/ui/testing)

## 実装の順番

| 段階 | 実装する範囲 | その段階の合格条件 |
| --- | --- | --- |
| 0 基準と試料 | Tauriの画面・設定・コマンド・既存テストから一覧を作る。原稿とライブラリの往復試料、画面の基準画像、ベンチマークを固定する。PDFとプラグインはここで技術検証を始める。 | 各項目に比較元と再現手順があり、Go版の現在地と実機確認の要否が分かる。 |
| 1 執筆画面 | トップバー、タブ、本文、ステータスバー、下部のパネル一覧をMyGoで組む。縦横切替、フォント・余白・行間、タイプライター位置、行番号、編集コマンド、IMEと選択、手動保存を揃える。 | Windowsで既存原稿を開き、日本語で追記・変換・取消・Undo・保存・再読込できる。現行版と主要画面・キーボード操作を比較できる。 |
| 2 原稿の組版とナビゲーション | 見出し・アウトライン、引用、リスト、表、他の記法、記法の適用コマンド、原稿内の検索・置換（Ctrl/⌘+F と浮動の「検索」パネル）、文字数、連続・ページ表示、原稿用紙を移す。 | 同じ原稿で見出し位置、検索結果、禁則、列境界、原稿用紙の枚数を比較し、選択とスクロールが組版と一致する。 |
| 3 作品と保存 | 起動ポータル、ライブラリと「ファイル・見出し」パネルのツリー（原稿・素材の段。Binder のツリー部分）、作品・ライブラリを横断する検索と置換、パンくずと作品ホーム、ファイル管理、再起動後のタブとパネル配置の復元を移す。続いて、本文の左右分割（ツリーの「隣のペインで開く」、起動中だけの状態）、外部変更監視、自動保存と復旧、チェックポイント、パンくずからのドラッグを移す。 | 複製ライブラリの並び順・進捗・リンクを往復で保持する。書き込み中断、外部更新、改名、移動、復元も同じ試料で確認する。 |
| 4 執筆の周辺機能 | 補助の浮動パネル「この場面」「プロパティ」「つながり」「アイデア」（投稿・ノート）「校正」、プラグインのパネル、資料カードの複数枚と配置、ツリーの「投稿」の段、コルクボード、Canvas と Idea Board、辞書、テーマと設定を移す。旧版の右サイドバー設定からのパネル配置の移行もここで扱う。 | 既存データを開き、編集・保存・再読込し、素材への関連付けと旧データの移行を確認する。メイン画面とパネル・別ウィンドウの操作を比較する。 |
| 5 書き出しと拡張 | 投稿用テキスト、DOCX、PDFとプレビュー、プラグイン管理と互換方式を実装する。段階0で比較した実装経路を採用する。 | 同じ原稿と設定で出力の内容と組版を確認する。採用したプラグインの互換範囲は既存サンプルと権限テストで示す。 |
| 6 配布と切替 | Windowsのインストール・更新・共存、OSごとの配布と実機QA、Tauri版の設定と履歴の引き継ぎ、移行結果の案内、復旧経路を揃える。 | Windowsで新規導入と更新の両方を確認し、旧版を残した状態で試せる。macOS・Linuxは実機で起動・日本語入力・保存を確認した組み合わせを公開する。 |

段階3はチェックポイントとパンくずのドラッグで一巡した。段階4は「プロパティ」と「この場面」から始め、素材欄、リンクの「つながり」、プロパティ値検索へ進めた。続く範囲は投稿とアイデア、「校正」とプラグインのパネル、コルクボード、Canvas、旧版の snapshots の移行、日付・日時の選択欄。タブの復元は `app-state.json`、Tauri のパネル配置は WebView の `localStorage` に保存される。左右分割は起動中の状態として扱う。

### 段階3の続き 再起動後のタブとパネル配置の復元（2026年11月28日）

比較元は `6b8766b`。仕様はソースから決め、Go を実装して MyGo Tester の4条件で確認したあと、最後に Tauri ネイティブ版の試行を1回行った。 [Tauri の起動時の復元](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/App.tsx) · [タブの照合](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/editor/workspaceDocumentTabs.ts) · [Go の実装](session.go) · [状態ファイル](appstate.go) · [Go の操作テスト](session_windows_test.go)

**保存される項目（`6b8766b` のソース）**

| 項目 | Tauri の保存先と形式 | Go 版 |
| --- | --- | --- |
| タブの順序とアクティブなタブ | `app-state.json` の `documentTabsByWorkspace[<作品パス>]`。キーは `\` に揃えて末尾の区切りを除き小文字にしたパス。`tabs` は `{ path, name, fileId, contentHash, activeOutlineLine, viewportState }` の配列で、保存先のある原稿タブだけ。`activeIndex`、`updatedAt`。タブの開閉・切替から 700 ms 後に保存。 | 同じキーと形式で `%AppData%\ThenNative\app-state.json` に保存。`fileId` は Tauri と同じ「ボリュームのシリアル:ファイル番号」、`contentHash` は最後に読んだか保存したバイト列の SHA-256。`activeOutlineLine` は読み込んだ値を書き戻し、新しいタブは `null`。タブの増減・切替のあとのフレームで書く。 |
| カーソル位置 | `cursorPositions[<原稿パス>] = { offset, length }`。LF の本文での UTF-16 位置と本文の長さ。長さが一致したときだけ使う。 | 同じ形式。タブを離れる・閉じる・作品を切り替える・ウィンドウを閉じるときに記録し、タブを開くとき長さが一致すれば戻す。 |
| スクロール位置 | 各タブの `viewportState = { textLength, writingMode, anchorOffset, anchorRatio }`。表示域の中央（なければ 35%・65%）にある文字の位置と、その行・列の中心の表示域内の比率（横書きは上、縦書きは左から）。タブを離れるときに取る。長さと書字方向が一致し、タイプライターがオフのときだけ戻す。 | 同じ形式・同じ測り方。表示されて組版が済んだ最初の描画で戻す。 |
| パネルの開閉・位置・寸法・重なり | WebView の `localStorage` の `then:floating-panels:v1`（前掲）。 | `app-state.json` の `floatingPanels` に同じ形で保存（files と search。Go に補助パネルはない）。起動時に読んだときは、前回の原稿を開いたときの「ファイル・見出し」の自動表示と、作品を開くたびの「ファイルツリー」への切替をしない。 |
| ツリーの段とフォルダーの開閉 | `collapsedFolderPathsByWorkspace[<作品パス>]` に閉じたフォルダーのパス。「原稿」の段は作品パス、「素材」の段は素材フォルダーのパスとして同じ一覧に入る。ファイル行の見出しは `collapsedOutlinePathsByWorkspace`、見出しの階層は `collapsedOutlineHeadingKeysByWorkspace`（`<原稿パス>:<ブロック ID>`）。 | フォルダーと段は同じキーと値。ファイル行の見出しの開閉は、Go の内部キー（Windows では小文字のパス）で保存する。見出し階層の開閉は、Tauri のブロック ID と対応しないため保存しない。 |
| 書字方向 | `settings.writingMode`（`vertical-rl`・`horizontal-tb`）。素材のノートは別の設定を持つ。 | `settings.writingMode`。Go は原稿とノートで同じ設定を使う。 |
| 原稿・作品が消えていたとき | 作品が開けなければ、ポータルに「前回の作業フォルダを開けませんでした。…」とフルパス。タブはパス → `fileId` → `contentHash` の順に、まだ使われていない候補が1つだけのときに照合する。見つからないタブは除き、通知「移動したタブ N件を追跡しました / 見つからないタブ N件を除外しました」。移動したタブのカーソル位置は新しいパスへ移す。アクティブなタブが消えていれば、その後ろ、なければ最後のタブを選ぶ。 | 同じ照合と通知文、同じ選び方。ポータルの表示は既存の実装。 |
| 「前回の執筆を続ける」との関係 | 起動時の直接復元と同じ `restoreWorkspaceFromState`。保存したタブがなければ `lastFilePath` の原稿を1枚開き、それもなければ作品ホーム。ポータルの一覧や「フォルダを開く」から作品を開いたときも、保存したタブを開く（`lastFilePath` は使わない）。 | 同じ分岐。起動中にその作品のタブがすでにあれば、それを使う（既存の動作）。 |

状態ファイルは既知の項目だけを書き換え、`snapshots` などの未知の項目、`settings` の中の未知の項目、型が合わずに読めなかった項目は元のまま書き戻す。旧形式（`skipStartupPortal` を最上位に置いた Go 版の状態ファイル）も読み、次の保存で `settings.skipStartupPortal` へ移す。作品の `.then/project.json` には書き込まない。

**Windows の MyGo Tester（4条件）**　BOM・CRLF・フロントマター付きの原稿と160行の原稿を含む試料で、旧形式の状態ファイルから起動し、3枚のタブ、長い原稿のカーソルとスクロール、検索パネルの移動、ファイル・見出しの最小化と一括復元の記録、「この文書の見出し」、フォルダーとファイル行の見出しの開閉を保存した。再起動後に、タブの順序とアクティブなタブ、カーソル位置、表示域のアンカー（比率の差 0.02 以内）、パネルの状態・枠・前後、見出しの切替、ツリーの開閉、書字方向が戻ることを確認した。復元したタブで置換して保存し、BOM・CRLF・フロントマターのバイト列を照合した。試料ライブラリのファイルは最初と最後で一致した。標準幅・縦書きと狭幅・横書きでは、改名した原稿の `fileId` での追跡、削除した原稿の除外と通知、カーソル位置の移動、ポータルからの「前回の執筆を続ける」、トップバーでの縦横切替の保存、作品フォルダーを消したときのポータルの表示と保存済みタブの保持も確認した。 [操作テスト](session_windows_test.go)

**Tauri ネイティブ版（1回の試行、33秒）**　`6b8766b` からビルドした `local.then.replaceqa`（エントリ JS `/assets/index-ATn9X4hE.js`、SHA-256 `9c0b44dbd434834b900b1771ed0fb5faa02396d7a3a9c132925ab397ec9e1991`）を、960 × 680 DIP・ライト・100%・縦書きと 540 × 520 DIP・ダーク・125%・横書きで操作した。1つの WebView2 プロファイルを使い回して2〜3回起動し、閉じるときはウィンドウを閉じる操作（`WM_CLOSE`）を送った。

| 項目 | Tauri の実測 | Go との関係 |
| --- | --- | --- |
| タブ | 3枚の順序とアクティブな「03-港.md」が戻った。保存値は `activeIndex: 2`、各タブに `fileId`・`contentHash`、離れたタブの `viewportState`。 | 一致。 |
| スクロール | 縦書きで長い原稿を 55% までスクロールしてタブを離れると `{ anchorOffset: 1905, anchorRatio: 0.49, textLength: 3576, writingMode: "vertical-rl" }`。再起動後にそのタブを開くと `scrollLeft` が同じ −1961 に戻った。 | Go もアンカー位置と比率で戻す（テストで確認）。字送りが違うため、同じアンカーでもスクロール量の値は比べられない。 |
| パネル | 標準幅で検索パネルをドラッグすると `localStorage` の枠は (464, 29)・420 × 530、ファイル・見出しは最小化。再起動後も同じ。保存値がない新しいプロファイルでは、旧版の右サイドバー設定から「アイデア」パネルも開いた。 | Go は検索とファイル・見出しの2つで同じ記録と復元。アイデアパネルは段階4。 |
| 改名・削除 | 「02-岬.md」を改名し「03-港.md」を削除して起動すると、通知「移動したタブ 1件を追跡しました / 見つからないタブ 1件を除外しました」、タブは2枚、アクティブは改名した原稿。 | 通知文、タブ、アクティブなタブが一致。 |
| 狭幅 | タブと検索パネルの枠 (44, 0)・420 × 399 が戻った。ファイル・見出しの最小化ボタンは検索パネルの下になって押せず、開いたまま前面に残った。横書きのスクロールは試行の操作で動かず、保存値は先頭付近だった。 | Go の狭幅は検索パネルを幅 420 に広げてもパネル層に収める。 |

比較 PNG は3状態。 [標準幅の復元後（Tauri）](dist/writing-panels/tauri-session-native-standard-vertical-restored.png) · [同（Go）](dist/writing-panels/go-session-standard-vertical-restored.png) · [改名・削除の後（Tauri）](dist/writing-panels/tauri-session-native-standard-vertical-moved-missing.png) · [同（Go）](dist/writing-panels/go-session-standard-vertical-moved-missing.png) · [狭幅の復元後（Tauri）](dist/writing-panels/tauri-session-native-narrow-horizontal-restored.png) · [同（Go）](dist/writing-panels/go-session-narrow-horizontal-restored.png)

試料は両版で同じ構成だが、Tauri 側の「03-港.md」は見出しだけで、字数表示が違う。狭幅の Tauri 画像はファイル・見出しが前面に残った状態で、Go は検索だけを表示している。

**コードだけで確認した経路**　ツリーの段とフォルダーの開閉の保存（`collapsedFolderPathsByWorkspace`）、ファイル行の見出しの開閉、見出し階層の開閉、一括最小化の `restore`、`contentHash` による照合、作品フォルダーが消えていたときのポータル、ポータルの「前回の執筆を続ける」、旧版の右サイドバー設定からのパネル配置の移行、プラグインのパネル、資料カードの配置。

**Tauri の設定と履歴の引き継ぎ（未実装と判断）**　Tauri は設定と履歴を `%AppData%\local.then\app-state.json`（Tauri の `app_data_dir`、識別子 `local.then`）に JSON で保存し、ウィンドウの位置は同じ場所の `main-window-state.json`、パネル配置は WebView2 のプロファイル（`%LocalAppData%\local.then\EBWebView`）の `localStorage` に置く。Go の状態ファイルは同じ項目名と形にしたので、`app-state.json` の `recentWorkspaces`・`lastWorkspacePath`・`lastFilePath`・`documentTabsByWorkspace`・`cursorPositions`・`collapsedFolderPathsByWorkspace`・`settings.writingMode`・`settings.skipStartupPortal` は読み込むだけで使える。今回は自動では読み込まない。理由は、Tauri の設定を読む場所が実際の Then の設定であり、検証で触れないこと、パネル配置は LevelDB の中にあり、安定して読む手段がないこと、Go が使わない `settings` の項目が多く、引き継ぐ範囲を利用者が選べる方がよいこと。段階6で、ユーザーが選んだときに一度だけ読み取り専用で取り込む形を検討する。

**QA の記録**　QA ビルドは `.tmp/tauri-replace-src` が `0f39abe` のものだったため、`6b8766b` の `git archive` からフロントエンドを作り直し、`.tmp/tauri-replace-src/dist` と `source.tar` を差し替えて（前のものは `dist-0f39abe`・`source-0f39abe.tar` に残した）再ビルドした。最初の `cargo build --release` は開発用の設定でフロントエンドが埋め込まれなかったため、`--features tauri/custom-protocol` を付けて作り直した。試行前の QA 状態ファイルは SHA-256 `e587fcb5…5f12` で、`finally` の最初に戻し、終了後も同じ値だった。試行で増えた `link-index` の2ファイル、WebView2 の一時プロファイル、試料のコピー、ロックは削除し、recovery・link-index の既存の37項目が残っていることを確認した。実際の Then（`%LOCALAPPDATA%\Then\Then.exe`）は起動中だったが、試行は QA ビルドのプロセスだけを PID で閉じた。予定外の復元や後片付けはなかった。 [試行スクリプト](.tmp/session/probe-session.mjs) · [記録](.tmp/session/tauri-session-native.json)

**回帰と仕上げ**　`go test -count=1 ./...` で、原稿保存（BOM・フロントマター・改行形式）、検索と Ctrl/⌘+F、作品全体の置換、取り込みと取り込み残りの確認、ファイル操作、パンくずとホーム、原稿・素材ツリーと資料カード、起動中のタブ保持の既存テストが通った。ツリーのテスト（`TestWritingTreeNavigation`）は、作品を離れて戻ると「原稿」の段が閉じたまま残るようになったため（Tauri の `collapsedFolderPathsByWorkspace` と同じ）、戻った後に閉じていることを確かめて開く手順に直した。Windows x64 の `dist/ThenNative-writing.exe`（SHA-256 `ed7b63fe…9e35`）を更新し、macOS arm64 と Linux amd64 のクロスビルドが通った。

### 段階3の続き 本文の左右分割、外部変更、自動保存と復旧（2026年11月29日）

比較元は引き続き `6b8766b`。着手前に `../then` の既存の ref を読み取りだけで確かめ、ローカルの `main` は `0f39abe`（`6b8766b` の2つ前）、`origin/main` と `origin/HEAD` は `6b8766b` で、どちらも `6b8766b` より先に進んでいなかった（差分のファイルはない）。ソースは `git archive` で `.tmp/tauri-6b8766b-read` に取り出して読んだ（取り出しは改行が CRLF になるだけで、`git show` の内容と一致する）。仕様をソースで決め、Go を実装して MyGo Tester の4条件で確かめたあと、Tauri ネイティブ版を1回だけ試した。 [Tauri の App.tsx](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/App.tsx) · [保存の記録（フロント）](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/editor/saveJournal.ts) · [保存の記録（Rust）](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src-tauri/src/save_journal/mod.rs) · [Go の分割](split.go) · [Go の自動保存](autosave.go) · [Go の復旧](recovery.go) · [Go の操作テスト](split_autosave_windows_test.go)

**作業1 本文の左右分割（`documentSplit`、ソースで決めた仕様）**

| 項目 | `6b8766b` の動作 | Go 版 |
| --- | --- | --- |
| 状態の持ち方 | タブ列は1本のまま。`{ workspacePath, otherTabId, activeSide }` で、アクティブなタブを片側、別のタブ1枚を反対側に出す。左ペインの幅（%）は起動中の状態。 | 同じ。`documentSplit{scope, other, activeRight}` と `leftPaneWidth`。 |
| 入り方 | ツリーのファイル行の右クリック「隣のペインで開く」（本文モードのときだけ。「開く」の次）。タブの右クリックの先頭に、アクティブなタブなら「左右に分割」、ほかのタブなら「隣のペインで開く」（分割中のアクティブなタブ、新しいタブの開始画面には出ない）。未読のファイルは読み込んでアクティブなタブの後ろに挿入する。アクティブが空・中身のない新規タブなら分割せずに普通に開く。「左右に分割」はほかのタブ（中身のない新規タブを除く）を隣に出し、なければ新しい空のタブを作って隣に出す。 | 同じ入口・同じ条件。読めないときは通知「ファイルを開けませんでした」。 |
| 閉じ方 | アクティブなペインの見出しの「×」（分割表示を解除）。隣のタブを閉じた、別の作品に移った、アクティブなタブがなくなった、Canvas などに移ったときは自動で閉じる。閉じるとき隣のタブのカーソルと表示位置を記録する。 | 同じ。 |
| 左右のタブと選択 | 各ペインの上に見出し（ファイル名、アクティブ側だけ下線と「左右のペインを入れ替える」「分割表示を解除」）。見出し 28 px。タブ列の選択はアクティブなペインのタブ。入れ替えは `activeSide` を反転し、各文書の幅を保つため左幅を 100 − 幅にする。区切りは 25〜75%、←→ で 5% ずつ、ダブルクリックで 50%。 | 同じ（見出し 28 DIP、区切りは幅 8 DIP の当たり判定と 1 DIP の線）。 |
| 焦点の移り方 | 隣のペインにフォーカスが入ると（クリック、右クリック、ドロップ）、そのタブがアクティブになり、前のアクティブが隣に回る。ペインの位置は変わらない。タブ列で隣のタブを選んでも同じ入れ替え、ほかのタブを選ぶとアクティブ側だけが替わる。隣のペインは表示しても自分からフォーカスを取らない。 | 同じ。フォーカスを「得た」フレームでだけ切り替える。 |
| 検索・置換、パンくず | すべてアクティブなペイン（`editorInstanceRef`）が対象。Ctrl/⌘+F のポップオーバーはアクティブなペインの中、右 8 px、幅 min(452, ペイン幅 − 16)。 | 同じ。ポップオーバーの位置も同じ（実測 (20, 113)・452 と (8, 113)・254）。 |
| 同じ原稿を両側に | 起こらない。隣のタブはアクティブと別の ID に限り、アクティブなタブに「隣のペインで開く」を選ぶと分割中は左右の入れ替え、隣のタブに選ぶとそれをアクティブにする。 | 同じ。 |
| 保存 | 分割は `app-state.json` にも `localStorage` にも書かない。隣のペインの編集は Tauri ではすぐ自動保存し、離れるときも保存する。改名・移動では隣のタブの ID を新しいパスに付け替える。 | 書かない。編集は 700 ms 後の自動保存（下記）。Go のタブは改名後も同じタブなので、隣のペインもそのまま追従する。 |

再起動後の復元（`documentTabsByWorkspace` など）は分割を含まないため、そのまま両立する。Tauri の隣のペインは素材のノートなら別の表示設定を使うが、Go は原稿とノートで同じ設定を使う（前回からの既知の差）。集中表示での片側だけの表示は Go に集中表示がないため対象外。

**作業2 外部変更（ソースで確かめた仕様）**　`6b8766b` には開いている原稿やツリーを監視する仕組みがない（`notify` などの依存も、ポーリングの間隔もない）。外部変更は、自動保存か手動の保存が原稿を書こうとしたときに、読んだときのファイル ID と SHA-256 の照合で見つける。ウィンドウのフォーカスで読み直すのは進捗とチェックポイント（「同期されたプロジェクト状態を再読込しました」）だけで、原稿とツリーは読み直さない。

| 場面 | `6b8766b` | Go 版 |
| --- | --- | --- |
| 開いている原稿が外部で書き換わった | 次の保存で中止し、ステータスに「ファイルが外部で変更されたため保存しませんでした（content changed）」（ID が変われば `file identity changed`）。そのタブがアクティブなときにダイアログ「ほかのアプリでファイルが変更されました」、本文「「名前」」、補足にフルパス、ボタンは「この内容で上書きする」「ファイルの内容を読み込む」と「閉じる」。選ぶまで自動保存しない。 | 同じ文言と順序。補足の `（…）` は `content changed` だけ（ID の変化を区別しない）。 |
| 「ファイルの内容を読み込む」 | 作品内の原稿なら消える側（編集中の本文）をチェックポイントに入れてから読み込み、通知「「名前」を読み込みました」。 | 同じ（2026年11月29日のチェックポイントの作業で追加。下記）。 |
| 「この内容で上書きする」 | 今のファイル（消える側）をチェックポイントに入れ、見たファイルのハッシュを受け入れて保存。保存の直前にまた変わっていれば断る。通知「「名前」を上書きしました」。 | 同じ（チェックポイントは下記の作業で追加）。 |
| ダイアログを閉じた | 何もしない。次の編集のあとの保存でまた断られて、もう一度尋ねる。 | 同じ（同じ版の本文では再試行しない）。 |
| 削除・外部での改名 | 保存が `failed to write text file: file not found` で失敗し、ステータスに表示。ダイアログは出さない。タブは元のパスのまま。 | ダイアログを出さない点は同じ。文言は「原稿が見つからないため保存できませんでした」。 |
| ツリー | 自動では変わらない。フォルダの右クリック「開く」（通知「「名前」を開きました」）、パンくずのフォルダ、作品を開く・ファイル操作のときに作品を読み直す。 | 同じきっかけで読み直す。 |

**作業3 自動保存と復旧（ソースで確かめた仕様）**

| 項目 | `6b8766b` | Go 版 |
| --- | --- | --- |
| 自動保存 | 設定項目はなく常に有効。保存先のある原稿タブを、最後の編集から 700 ms 後に書く（アクティブなタブの効果。隣のペインは編集ごと）。新規の無題タブは対象外。保存は版番号付きで、書いている間の編集は次の保存に回す。「保存」メニューもある。 | 同じ 700 ms、設定なし、無題は対象外。背景のタブも 700 ms 後に書く。変換中は待つ。Ctrl/⌘+S と「保存」はすぐ保存する。 |
| 復旧の記録 | `<app_local_data_dir>\recovery`（Windows は `%LocalAppData%\<識別子>\recovery`）。実行ごとに `<pid>x<開始ミリ秒の16進>.lock` を排他で開いたまま持ち、タブごとに `<実行>-<タブID>` フォルダーへ編集を1件ずつ追記するバイナリの記録（`TLR1` のレコード、`TBS3` の基点、保存の意図と完了）。 | `%LocalAppData%\ThenNative\recovery`（macOS は Application Support、Linux は `~/.local/share`。`THEN_NATIVE_STATE_DIR` があればその下）。ロックの名前と排他の仕方は同じ。フォルダー `<実行>-tab<N>` に `recovery.json`（形式名、版、パス、ファイル ID、基のハッシュ、書き込み中のハッシュ、更新時刻、本文全体）を一時ファイル経由で置き換える。 |
| 作られる時と消える時 | 保存先のある原稿の最初の編集で作り、編集のたびに追記。保存が済み、閉じたときに全部ディスクにあれば消す。タブを閉じて選んだときも消す。外部変更や失敗で書けなかった分は、正常終了でも残る。終了時は待っている遅延保存を書くが、700 ms の自動保存は待たない。 | 未保存の編集がある間だけ置き、保存が済む・タブを閉じると消す。終了時は保存先のある未保存のタブを書いてから閉じ、書けなかったタブ（外部変更など）の記録は残す。 |
| 起動時の復旧 | ロックが空いている実行のフォルダーを調べ、原稿がすでにその本文ならフォルダーを消す。ダイアログ「保存されていない編集が残っています」、本文「「名前」」、補足にフルパス、「破棄」と、原稿が Then の残した状態なら「未保存の変更として開く」（タブに未保存として入れ、次の編集まで保存しない）、外部で変わっていれば「チェックポイントに保存」（その作品を開いたときに尋ねる）、原稿がなければ「新しいタブで開く」。閉じると記録を残して次の起動でまた尋ねる。 | 同じ文言・同じ分け方。外部で変わったものは、当初はチェックポイントの代わりに「新しいタブで開く」にしていたが、下記の作業で Tauri と同じ「チェックポイントに保存」（その作品を開いたときに尋ねる）に置き換えた。「未保存の変更として開く」は次の編集まで保存せず、そのまま閉じると記録が残る。 |

**復旧データを分けた理由**　Tauri と同じ場所・形式にはしなかった。Tauri は起動のたびにロックの空いた実行のフォルダーをすべて調べ、原稿が一致すれば消し、そうでなければ尋ねるため、同じ場所を使うと両方のアプリが互いの記録を提示・削除する。Tauri の記録は世代番号とハッシュを連ねるバイナリ形式（`TLR1`・`TBS3`、旧形式の `TBS2` も読む）で、同じアプリが次の起動で読むための内部の形式であり、取り込み先の設定と違って引き継ぐ利点がない。実際の Then の recovery（`%LocalAppData%\local.then\recovery`）に触れないという制約もある。Go は Tauri の考え方（実行ごとのロック、未保存の間だけの記録、原稿と照合した分け方、確認してから戻す）をそのまま使い、記録は1原稿1ファイルの JSON にした。

**Windows の MyGo Tester（4条件）**　セッションの試料（BOM・CRLF・フロントマター付きの原稿と160行の原稿）で確認した。分割では、タブのメニューの項目、ツリーの「隣のペインで開く」、2つの本文と見出しのボタン、Ctrl/⌘+F のポップオーバーがアクティブなペインの中にあり検索がアクティブなタブに効くこと、パンくず、隣のペインをクリックしたときのタブの入れ替え、隣のタブを指定したときの扱い、入れ替えと幅、区切りのキー操作と上限、隣のタブを閉じたときと「分割表示を解除」、状態ファイルに分割が書かれず再起動後は1枚に戻ること、試料のファイルが変わらないこと。外部変更では、作品の外で作ったファイルがフォルダの「開く」までツリーに出ないことと通知、自動保存の 700 ms と復旧の記録の中身、保存後に記録が消えること、背景のタブの保存、外部での書き換えのダイアログと文言、上書き・読み込み・閉じたときの動作、削除したときのステータスと記録の保持。復旧では、正常に閉じていない実行の記録4件（Then の残した状態、外部で変更、原稿なし、すでに同じ本文）と起動中の実行の記録1件から、提示の順と文言、「未保存の変更として開く」と「新しいタブで開く」、閉じたときに記録が残ること、空いたロックと不要な記録の削除、起動中の実行の記録を残すこと、次の編集まで保存しないこと、正常終了でこの実行のロックと記録が消えること。 [操作テスト](split_autosave_windows_test.go)

**Tauri ネイティブ版（1回の試行、43秒）**　`local.then.replaceqa`（配信 JS `/assets/index-ATn9X4hE.js`、SHA-256 `9c0b44db…1991` で照合、作り直しなし）を 960 × 680 DIP・ライト・100%・縦書きと 540 × 520 DIP・ダーク・125%・横書きで操作した。外部変更は試料のコピーを実際に書き換え・削除して起こし、復旧は 02-岬 に入力して 150 ms 後に自分のプロセスを強制終了して起こした。

| 項目 | Tauri の実測 | Go との関係 |
| --- | --- | --- |
| ツリーの外部変更 | 外で作った「05-外部.md」は 1.5 秒後もツリーになく、「10-本文」の「開く」で出た。通知「「10-本文」を開きました」。 | 一致（通知は Tauri に合わせて加えた）。 |
| 分割 | ツリーのメニュー「開く」「隣のペインで開く」「リネーム」「削除」。左にアクティブ（下線、入れ替え・×）、右に 02-岬。見出し 28 px、幅 50%。Ctrl/⌘+F は (20, 113)・452、狭幅は (8, 113)・254。隣のペインのクリックでタブの選択が 02-岬 に移り、ペインは動かない。入れ替えでアクティブが左に移る。タブのメニューの先頭は「隣のペインで開く」。×で1枚に戻る。 | 一致（Go の見出しを 26 から 28 に直した）。 |
| 自動保存 | 「追記」の 1.6 秒後に BOM・CRLF・フロントマターを保って保存。 | 一致。 |
| 外部での書き換え | ダイアログ（前掲の文言、ボタンは「この内容で上書きする」「ファイルの内容を読み込む」）、ステータス「…保存しませんでした（content changed）」。上書きで本文が書かれ通知「「海辺の記録.md」を上書きしました」、読み込みで本文がファイルの内容になり「…を読み込みました」。閉じると 1.8 秒たっても再表示せず、ステータスのエラーは残る。 | 一致（Go の文言に `（content changed）` を加えた）。 |
| 削除 | ダイアログなし、ステータス `failed to write text file: file not found`。 | ダイアログなしは一致。文言は Go が日本語。 |
| 復旧 | 強制終了で原稿は変わらず、記録2件とロックが残った。再起動でダイアログ「保存されていない編集が残っています」「「02-岬.md」」、ボタン「破棄」「未保存の変更として開く」。開くと本文に「続き」が入り未保存、1.6 秒後もファイルは元のまま。 | 一致（Go の「次の編集まで保存しない」はこの実測に合わせた）。 |
| 狭幅 | ファイル・見出しの最小化ボタンは押せる位置にあった（検索パネルは開いていない）。 | — |

比較 PNG は3作業で4状態。 [分割・標準幅（Tauri）](dist/writing-panels/tauri-split-standard-vertical.png) · [同（Go）](dist/writing-panels/go-split-standard-vertical.png) · [分割・狭幅（Tauri）](dist/writing-panels/tauri-split-narrow-horizontal.png) · [同（Go）](dist/writing-panels/go-split-narrow-horizontal.png) · [外部での書き換え（Tauri）](dist/writing-panels/tauri-conflict-standard-vertical.png) · [同（Go）](dist/writing-panels/go-conflict-standard-vertical.png) · [復旧（Tauri）](dist/writing-panels/tauri-recovery-standard-vertical.png) · [同（Go）](dist/writing-panels/go-recovery-standard-vertical.png)

試料は両版で構成が違う（Go はセッションの試料、Tauri はファイル操作の試料）ため、分割の組み合わせ（Go は 03-港と海辺の記録、Tauri は海辺の記録と 02-岬）と字数は違う。Go の外部変更の画像はファイル・見出しパネルが開いた状態、Tauri の復旧の画像には削除した原稿の通知「見つからないタブ 1件を除外しました」が出ている。

**残る違い**　チェックポイントとの連携（外部変更の消える側の保存、外部で変わった原稿の復旧先）は、次の作業で Tauri に合わせた。Go は背景のタブも 700 ms 後に保存し、終了時に未保存のタブを書く（Tauri は書かずに復旧の記録に残し、次の起動で尋ねる）。削除時の文言、ID の変化の区別、隣のペインの別の表示設定、集中表示。

**コードだけで確認した経路**　区切りのドラッグとダブルクリック、ドロップ・右クリックでの隣のペインのアクティブ化、IME の確定が隣のペインに届いたときの保存、改名時の隣のタブの付け替え、ファイル ID の変化（`file identity changed`・`idMismatch`）、書き込み途中の記録（`ownPartial`・`completed`）、外部で変わった原稿の復旧先（チェックポイント）、原稿のない記録の「新しいタブで開く」、復旧のダイアログを閉じたときの次回の再表示、終了時の 2 秒の待ち（`close_gate`）。

**QA の記録**　開始時の空きは 6.1 GB。QA 状態ファイルは控え（`.tmp/fileops/qa-app-state-backup.json`）と同じ `e587fcb5…5f12` で、`finally` の最初に戻し、終了後も同じ値だった。強制終了で残った QA の recovery の2フォルダーとロック、再起動後の実行の記録（「未保存の変更として開く」の本文を保存しないまま正常終了したため残った）、`link-index` の2ファイル、WebView2 の一時プロファイル、試料のコピーを削除し、recovery・link-index の既存の37項目が残っていることを確認した。既存の37項目のうち recovery の1フォルダー（以前の試行のもの）は起動時に提示されなかった。予定外だったのは、強制終了の記録と「未保存の変更として開く」後の記録が正常終了後も残ったことで、どちらも Tauri の仕様どおりの動作であり、試行の後片付けで消した。実際の Then（`%LOCALAPPDATA%\Then\Then.exe`、PID 18324）は起動中だったが、試行は自分の起動した QA ビルドの PID だけを閉じた（強制終了もその PID とその子だけ）。 [試行スクリプト](.tmp/work/probe-work.mjs) · [記録](.tmp/work/tauri-work-native.json)

**回帰と仕上げ**　`go test -count=1 ./...` で、原稿保存（BOM・フロントマター・改行形式）、検索と Ctrl/⌘+F、作品全体の置換、取り込みと取り込み残りの確認、ファイル操作、パンくずとホーム、ツリーと資料カード、再起動後のタブとパネル配置の復元の既存テストが通った。ファイル操作のテストは、ファイル行のメニューに「隣のペインで開く」が加わったため期待値を直した。Windows x64 の `dist/ThenNative-writing.exe`（SHA-256 `8c3e0554…d58b`）を更新し、macOS arm64 と Linux amd64 のクロスビルドが通った。実行ファイルを `THEN_NATIVE_STATE_DIR` を一時フォルダーにして起動し、実行中はロックがあり、ウィンドウを閉じるとロックが消えることも確かめた。

### 段階3の続き チェックポイント、外部変更・復旧との連携、パンくずのドラッグ（2026年11月29日）

比較元は引き続き `6b8766b`。着手前に `../then` の既存の ref を読み取りだけで確かめ、ローカルの `main` は `0f39abe`（`6b8766b` の2つ前）、`origin/main` は `6b8766b` で、どちらも先に進んでいなかった（差分のファイルはない）。ソースは前回の取り出し `.tmp/tauri-6b8766b-read` で読み、fetch・checkout はしていない。仕様をソースで決め、Go を実装して MyGo Tester の4条件で確かめたあと、Tauri ネイティブ版を1回だけ試した。 [保存の仕組み（Rust）](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src-tauri/src/checkpoint_store.rs) · [画面](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/checkpoints/CheckpointStudio.tsx) · [差分](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/checkpoints/checkpointDiff.ts) · [Go の保存部分](internal/document/checkpoint.go) · [Go の差分](internal/document/checkpoint_diff.go) · [Go の処理](checkpoint.go) · [Go の画面](checkpoint_view.go) · [Go の操作テスト](checkpoint_windows_test.go)

**作業1 チェックポイント（ソースで決めた仕様）**

| 項目 | `6b8766b` | Go 版 |
| --- | --- | --- |
| 保存先 | 作品の `.then/checkpoints/<id>.json`。1保存点1ファイル。ID は英数字・`-`・`_` で128字まで、ファイル名と一致。読めない本体は同じ場所の `.json.bak` から戻す（スキーマ版の違いは戻さない）。 | 同じ場所・同じ検査・同じ `.bak` からの復旧。 |
| 移行 | 以前は `app-state.json` の `snapshots`（絶対パス）にあった。作品ごとに `checkpointMigrationVersions` が 1 未満なら、その作品の分を `.then` へ書き出し（同じ ID で中身が違えば `-import-<ハッシュ12桁>` を付ける）、版を 1 にする。読み込んだ一覧は `app-state.json` の `snapshots` にも写しとして持つ。 | `app-state.json` には書かず、移行もしない（Go の状態ファイルに Tauri の `snapshots` は入らないため）。`snapshots` と `checkpointMigrationVersions` は未知の項目として残す。 |
| 形式 | `serde_json::to_string_pretty`。項目は `schemaVersion`（1）、`revision`、`id`、`createdAt`、`reason`（`manual` か `auto-before-restore`）、`label`、`memo`、`parentIds`、`projectTree`（`path: "."`、`name`、`children` の各項目に `path`・`name`・`kind`・`children`、あれば `fileId`・`contentHash`）、`files`（`path`・`name`・`text`・`textHash`・`semanticHash`・`lineCount`・`textLength`・`visibleTextLength`・`outlineCount`）、`fileCount`、`totalTextLength`、`totalVisibleTextLength` の順。パスは作品からの相対で `/` 区切り。本文はフロントマターと BOM を除き LF。字数とハッシュは `createDocumentAst`（コメント行を除く、`hash16` は UTF-16 単位）。 | 同じ順・2字下げ・`<>&` をエスケープしない。字数・ハッシュ・見出し数は Go に移した `notation.Metrics` で求め、Tauri の `createDocumentAst` を同じ6試料で実行した値と一致（`semanticHash` を含む）。`fileId`・`contentHash` は書かない（読むときは保つ）。 |
| 知らない項目 | serde で読むので、書き換え（名前・メモ）のときに落ちる。 | 書き換えでは最上位の `revision`・`label`・`memo` だけを置き換え、ほかの項目は順序ごと残す。 |
| 作られる時 | 手動：Ctrl/⌘+Shift+S（どの画面からでも）、トップバーの「今の状態を保存点にする」（チェックポイント画面では出ない）、パネルの欄の「＋」、ステータスバーの「保存点なし」、コマンドパレット、画面の「今の状態を保存点にする」（名前を入力、空なら「名前のない保存点」）。名前は `toLocaleDateString("ja-JP")` と2桁の時刻（「2026/11/29 03:59」）、通知「保存点「…」を作りました」と「見る」。自動：戻す直前の「復元前の退避」（`auto-before-restore`、新しい3件まで残す）と、外部変更・復旧で消える側を入れるとき（手動扱い、名前は「ファイル名 日付 時刻」）。時間による自動作成はない。`parentIds` は直前の保存点。 | 同じ入口（コマンドパレットの代わりにファイルメニュー）・同じ名前・同じ通知と「見る」。 |
| ステータスバー | 「保存点なし」（押すと作成）か「保存点 たった今／N分前／N時間前／M月D日 · ±N字」。差は最後の手動の保存点の `totalVisibleTextLength` と現在の作品の表示文字数（全原稿を解析済みのときだけ）。設定 `showCheckpointStatus`。 | 同じ文言と計算。現在の字数はツリーの背景読み込みの値で、読み終わるまで差を出さない。設定は同じキーを読む。 |
| パネルの欄 | ファイル・見出しパネルの下（ライブラリ直下と「この文書の見出し」では出ない）。見出し「チェックポイント」で開閉（`checkpointSectionCollapsed`）、手動の最新5件と「すべて見る（N件）」か「チェックポイント画面で見る」、「復元前の退避 N件」の折りたたみ（3件まで）。各項目の「･･･」に作成日時・規模・メモと「変更を見る」「名前とメモを編集」「この時点に戻す」「削除」（退避は編集・削除なし）。設定 `showCheckpointSection`。 | 同じ。開閉は同じキーで状態ファイルに残す。メニューの情報行は無効な項目として出す。 |
| 一覧と戻し方の画面 | モード「チェックポイント」。タブ列と浮動パネルを隠す。左に「保存点 N件」、現在のプロジェクトの規模、作成欄、名前・メモでの絞り込み、「自動退避も表示（N件）」、日付ごとの一覧。右に名前・日時・規模・メモ、「この時点に戻す」、「…」（名前とメモを編集・この保存点を削除）、比較先、「変わった所だけ」「左右に並べる」、要約、凡例、ファイルごとのカード（最初の1枚を開く、120段落まで、移動・改名の推定）、並び順のカード。820 px 未満では縦に積む。戻す前に画面内の確認、戻した後にバナー。 | 同じ構成と文言。差分・移動の推定・要約は Go に移し、Tauri の TS を同じ5試料で実行した値と一致。比較先は選択欄、狭い幅の縦積みも同じ。 |
| 戻し方 | 全体：退避を作り、保存点のフォルダを作り直し、各原稿の本文を書き（BOM・フロントマター・改行形式は今のファイルのまま）、保存点にない原稿をごみ箱へ、各フォルダの並び順を戻し、開いているタブを置き換える。ファイルだけ：同じく退避のあと、その原稿の本文を書く（移動を推定した原稿は今の場所をごみ箱へ移して元の場所に書く）。並び順だけ：今あるフォルダの順序だけ。 | 同じ順序。ごみ箱は既存のファイル操作と同じ（システムのごみ箱、だめなら Then の Trash）。 |
| 削除 | 手動の保存点だけ。確認「チェックポイントを削除」「「名前」を削除しますか？」「削除したチェックポイントには戻れません。」。版とハッシュが合わなければ断る。`.deleted-<時刻>` に改名してから消し、`.bak` も消す。 | 同じ。退避には「復元前の退避は自動管理のため削除できません」。 |
| 同期の衝突 | 作品を開いたとき、ウィンドウのフォーカス、画面を開いたときに読み直す（作品を開いたときは比べない）。全件が消えた、版が古い、同じ版で中身が違う、削除した保存点が再び現れた、のいずれかで通知し、以後の書き込みを「同期・取得状態を確認して再読込するまで、プロジェクト状態の保存を停止します」で止める。変わっていれば「同期されたチェックポイントを再読込しました」（フォーカスでは「同期されたプロジェクト状態を再読込しました」）。 | 作品を開いたときと画面を開いたときに同じ判定と文言。フォーカスでは読み直さない。 |

**作業2 外部変更と復旧のチェックポイント連携**　前回 Go で省いた部分を Tauri に合わせた。「ファイルの内容を読み込む」の前に編集中の本文を、「この内容で上書きする」の前にファイルの内容を、その作品のチェックポイント（名前「ファイル名 日付 時刻」、その原稿だけ差し替えた作品全体）に入れる。入れられなければ中止し、「チェックポイントに保存できなかったため、読み込みませんでした」（上書きは「上書きしませんでした」）。作品の外の原稿はそのまま進む。復旧では、外部で変わった原稿（両版とも状態 `unknown`・`idMismatch`）の選択肢を「チェックポイントに保存」にし、その原稿の作品を開いたときに尋ねる。保存したら記録を消し、通知「チェックポイントに保存しました」と「見る」。前回の代わりの動作（新しいタブで開く）は、原稿が見つからない記録だけに残した。

**作業3 パンくずからのドラッグ（ソースで決めた仕様）**　ドラッグできるのはフォルダーのパンくずのポップオーバーにある行（原稿とフォルダー）だけで、パンくずの項目自体と見出しの一覧はドラッグできない。受け付けるのは同じポップオーバー（同じフォルダー）の行だけで、ツリーやほかのフォルダーの一覧には落とせない。行の上半分なら前、下半分なら後ろに線（左右 7 px 内側、高さ 2 px）を出し、ドラッグ中の行は不透明度 0.45。落とすと並べ替え（移動ではない）として `project.json` の `order` を保存し、通知「並び順を保存しました」。自分の行に落としたときは何もしない。ポップオーバーは開いたまま。Go も同じで、既存の並べ替え（↑↓）と同じ保存処理を使う。幅 480 DIP 未満ではフォルダーのパンくずが「…」にまとまり、両版とも並べ替えはできない。

**Windows の MyGo Tester（4条件）**　セッションの試料で、Ctrl/⌘+Shift+S での作成と JSON の項目順・2字下げ・相対パス・絶対パスを含まないこと、各原稿の本文（BOM・フロントマター・CRLF を除いた LF）と字数・ハッシュ・見出し数、ツリー、「見る」で開く画面（変更なし）、ステータスバーの「保存点 2分前 · +2字」から開く画面と要約・カード・左右表示、「このファイルだけ戻す」の確認と結果（原稿のバイト列が元と一致、タブが保存済み、退避の親 ID）、ツリーの並べ替えのあとの「並び順だけ戻す」、加わった原稿をごみ箱へ移す「この時点に戻す」の確認文と結果、パネルの欄、知らない項目を残した名前とメモの変更と `.bak`、同じ版での書き換えによる停止と再開、削除と `.bak` の削除、退避の削除の拒否を確かめた。外部変更では「読み込む」「上書き」の前のチェックポイントの名前・本文と、入れられないときの中止を、復旧では「チェックポイントに保存」の通知・「見る」・保存点の本文・原稿を書き換えないことを確かめた。パンくずのドラッグは標準幅の2条件で、自分の行では何もしないこと、前・後ろへの並べ替え、`project.json` の未知の項目、ポップオーバーが開いたままであることを確かめ、狭幅の2条件ではフォルダーのパンくずが出ないことを確かめた。保存部分は単体テストで、Tauri の書く形の読み込み、`fileId` と `<b>&</b>` と知らない項目の保持、版とハッシュの衝突、`.bak` からの復旧、退避の3件までの整理、不正な ID と作品の外のパスの拒否、一部が読めない一覧と全部が読めない一覧の扱いを確かめた。 [操作テスト](checkpoint_windows_test.go) · [保存部分](internal/document/checkpoint_test.go) · [差分](internal/document/checkpoint_diff_test.go) · [字数とハッシュ](internal/notation/metrics_test.go)

**Tauri ネイティブ版（1回の試行、48秒。Go の補助テストの実行を含む）**　`local.then.replaceqa`（配信 JS `/assets/index-ATn9X4hE.js`、SHA-256 `9c0b44db…1991` で照合、作り直しなし）を 960 × 680 DIP・ライト・100%・縦書きと 540 × 520 DIP・ダーク・125%・横書きで操作した。IPC は `default_library_parent` とフォルダー選択だけを差し替え、外部変更は試料のコピーを実際に書き換えて起こした。ごみ箱へ移す操作は行っていない。 [試行スクリプト](.tmp/checkpoint/probe-checkpoint.mjs) · [記録](.tmp/checkpoint/tauri-checkpoint-native.json)

| 項目 | Tauri の実測 | Go との関係 |
| --- | --- | --- |
| Go → Tauri | Go の補助テスト（アプリと同じ処理）で試料に作った「Go で作成」（6ファイル・34字）を、Tauri がパネルの欄と画面に出した。ステータスは「保存点 たった今 · ±0字」で、Tauri が数えた作品の字数が Go の保存値と一致した。 | 一致。 |
| 作成 | Ctrl+Shift+S で「保存点「2026/11/29 03:59」を作りました」と「見る」。「見る」で画面が開き「変更はありません」、一覧の項目は「03:59 · 6ファイル · 36字」とメモ。 | 一致（文言・名前の形・項目の表示）。 |
| 差分 | 「二行目」を足してステータスバーから開くと「1ファイルの本文が変わっています」「この保存点（11月29日 03:59） → 現在のプロジェクト」「+3字」、カード「海辺の記録.md 変更 +3 このファイルだけ戻す」、凡例と注記。左右表示の見出しは保存点と現在。画面の一覧は幅 300、差分は 660。 | 一致。 |
| ファイルだけ戻す | 確認「「海辺の記録.md」だけ戻す」「このファイルの本文を 11月29日 03:59 の状態に戻します。…」「今の状態は「復元前の退避」として…」、バナー「「海辺の記録.md」を戻しました。直前の状態は…」、退避が1件増え、比較は「変更はありません」。 | 一致。 |
| 外部変更の読み込み | ダイアログで「ファイルの内容を読み込む」を選ぶと、保存点「海辺の記録.md 2026/11/29 03:59」（手動、6ファイル）ができ、その原稿の本文は編集中の本文、`outlineCount` 1。通知「「海辺の記録.md」を読み込みました」。 | 一致。 |
| パンくずのドラッグ | 「10-本文 の項目」の行は3つとも `draggable`。03-港を 02-岬の上 1/4 に落とすと、02-岬に前の線、03-港に `draggingBreadcrumbEntry`、通知「並び順を保存しました」、`order["10-本文"]` は 03-港、02-岬、01-前半。 | 一致（ドラッグはページ内の DragEvent で起こした）。 |
| 復旧 | 03-港に入力して強制終了し、外で書き換えて再起動すると「保存されていない編集が残っています」「「03-港.md」」、ボタン「破棄」「チェックポイントに保存」。押すと「チェックポイントを作るには原稿の解析完了が必要です: 02-岬.md, 01-出航.txt, メモ.md...」で保存できず、記録は残った。原稿は書き換えられなかった。 | ダイアログと選択肢は一致。Go は原稿を直接読むので保存できる（Tauri は起動直後の解析待ちで失敗する）。 |
| Tauri → Go → Tauri | Go の補助テストが Tauri の保存点4件（退避を含む）を読み、外部変更のときの保存点を「…（Go で改名）」「Go で書いたメモ」に変えた（版 2、13項目のまま）。Tauri を起動し直すと画面にその名前とメモ、「6ファイル · 39字」が出た。 | 往復で一覧と中身が保たれた。 |
| 狭幅 | 「保存点なし」で作成、通知は標準幅と同じ。画面は一覧（幅 526、高さ 401）の下に差分（y 493）を積む。パネルの欄は高さ 81。 | 一致（Go も縦に積む）。 |

比較 PNG は3状態。 [画面・標準幅（Tauri）](dist/writing-panels/tauri-checkpoint-studio-standard-vertical.png) · [同（Go）](dist/writing-panels/go-checkpoint-studio-standard-vertical.png) · [画面・狭幅（Tauri）](dist/writing-panels/tauri-checkpoint-studio-narrow-horizontal.png) · [同（Go）](dist/writing-panels/go-checkpoint-studio-narrow-horizontal.png) · [パネルの欄（Tauri）](dist/writing-panels/tauri-checkpoint-panel-standard-vertical.png) · [同（Go）](dist/writing-panels/go-checkpoint-panel-standard-vertical.png)

試料は両版で構成が違う（Go はセッションの試料、Tauri はファイル操作の試料）。画像の主な違いは、Tauri のトップバーにモード切替（「チェックポイント」）があること、「この時点に戻す」の横の「…」の枠、比較先の選択欄の形（Go は MyGo の選択欄）。差分の色は Tauri の色相（加わった文 #3b78e7、消えた文 #e8761e を18%）に合わせた。

**残る違い**　（ウィンドウのフォーカスでの読み直しと、パネルの欄の字数の `countWhitespace` は段階4の着手で揃えた。）旧版の `snapshots` からの移行をしない。モード切替とコマンドパレットがないため、画面と「今の状態を保存点にする」はファイルメニューからも開く。保存点に `fileId`・`contentHash` を書かない。Tauri は起動直後の復旧で「チェックポイントに保存」に失敗することがある（Go は成功する）。作品のファイル数が多いときの Tauri の「解析完了が必要です」の待ちは Go にない。

**コードだけで確認した経路**　Tauri での「この時点に戻す」（ごみ箱へ移す操作を避けた）、移動を推定した原稿の「このファイルだけ戻す」、「並び順だけ戻す」、名前とメモの編集画面と削除、同期の衝突の各通知、フォーカスでの再読込、旧版の `snapshots` の移行、Tauri 側の `.bak` からの復旧と削除の手順、上書き前の保存点（Go はテスト済み）、ほかのフォルダーの一覧への落としの拒否、パンくずの狭幅での「…」からのフォルダーの扱い。

**QA の記録**　開始時の空きは 5.6 GB（終了時 5.5 GB）。QA 状態ファイルは控え（`.tmp/fileops/qa-app-state-backup.json`）と同じ `e587fcb5…5f12` で、`finally` の最初に戻し、終了後も同じ値だった。試行で増えた recovery の1フォルダー（強制終了のあと「チェックポイントに保存」が失敗して残った記録）と `link-index` の2ファイル、WebView2 の一時プロファイル、試料のコピー（Tauri と Go が作った `.then/checkpoints` を含む）、ロックを削除し、recovery・link-index の既存の37項目が残っていることを確認した。予定外だったのは、復旧の「チェックポイントに保存」が Tauri 側で失敗して記録が残ったことで、Tauri の動作として記録し、後片付けで消した。実際の Then（`%LOCALAPPDATA%\Then\Then.exe`、PID 18324）は起動中だったが、試行は自分の起動した QA ビルドの PID だけを閉じた（強制終了もその PID とその子だけ）。ユーザーの Documents と実際の Then の設定・recovery には触れていない。

**回帰と仕上げ**　`go test -count=1 ./...` で、原稿保存（BOM・フロントマター・改行形式）、検索と Ctrl/⌘+F、作品全体の置換、取り込みと取り込み残りの確認、ファイル操作、パンくずとホーム、ツリーと資料カード、再起動後のタブとパネル配置の復元、左右分割、自動保存と外部変更、復旧の既存テストが通った。復旧のテストは、外部で変わった原稿の選択肢が「チェックポイントに保存」になったため期待値を直した。ファイル操作と作品内検索のテストは、狭い画面でパネルの下にチェックポイントの欄が入ってツリーの表示域が狭くなったため、Tauri の設定 `showCheckpointSection` を切ってツリーだけを測るようにした（欄の表示はチェックポイントのテストで確かめている）。Windows x64 の `dist/ThenNative-writing.exe`（SHA-256 `7eabe435…3b86`）を更新し、macOS arm64 と Linux amd64 のクロスビルドが通った。書き込みに使ったツールが新しい Go ファイルを CRLF で書いたため LF に直し、U+FEFF の文字そのものと CR が Go ソースにないことを確かめた。

### 段階4の着手 「プロパティ」と「この場面」（2026年11月29日）

比較元は引き続き `6b8766b`。着手前に `../then` の既存の ref を読み取りだけで確かめ、ローカルの `main` は `0f39abe`（`6b8766b` の2つ前）、`origin/main` は `6b8766b` で、先に進んだ ref はなかった（差分のファイルはない）。ソースは `.tmp/tauri-6b8766b-read` で読み、fetch・checkout はしていない。仕様をソースで決め、Go を実装して MyGo Tester の4条件で確かめたあと、Tauri ネイティブ版を1回だけ試した。 [PropertiesPanel.tsx](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/properties/PropertiesPanel.tsx) · [PropertiesForm.tsx](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/properties/PropertiesForm.tsx) · [propertyModel.ts](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/properties/propertyModel.ts) · [ScenePane.tsx](https://github.com/maybefix/Then/blob/6b8766b2db1187a3ac7996ca0dd975b9b0a15b95/src/components/scene/ScenePane.tsx) · [Go のモデル](internal/properties) · [Go の画面](properties_panel.go) · [Go の場面](scene_panel.go) · [Go の操作テスト](aux_panels_windows_test.go)

**作業1 プロパティ（ソースで決めた仕様）**

| 項目 | `6b8766b` | Go 版 |
| --- | --- | --- |
| 表示する項目 | 本文に出ているタブ（左右分割では操作中の側）のフロントマターの最上位のキーと値。作品・原稿の情報は出さない。`synopsis`・`materials`・`sourceCards` は「概要」「素材」「元のカード」と表示し、名前の変更不可。見出しは件数（壊れているときは行の数え方 `countFrontMatterProperties`）か「空」、「エラー N」、YAMLで編集・項目のセット・+・×。 | 同じ。 |
| 型の決め方 | 覚えた型（`library.json` の `propertyTypes`、ライブラリの外ではその実行のあいだだけ）があればそれ、なければ値から（true/false→チェックボックス、10進の数→数値、`YYYY-MM-DD`→日付、日時→日時、列→リスト、ほか→テキスト）。合わない値は `type-mismatch` で読むだけ。 | 同じ。yaml.v3 で同じ判定を作り、Tauri の TS（yaml 2.9.1）と同じ入力で一致。 |
| 編集と保存のきっかけ | 名前・テキスト・数値・日付は Enter かフォーカスを外したとき（変換中は書かない）。チェックボックスと型は押したとき。リストは Enter・フォーカス外し・×・Backspace。追加・改名のあとは値の欄へフォーカス。書き込みは `replaceFrontMatter` でフロントマターだけを置き換え、タブを未保存にして自動保存に任せる。 | 同じ。日付・日時は文字の入力欄（MyGo に日付選択がない）。 |
| 知らないキー・コメント・壊れた YAML | 触った行だけを書き換え、ほかは1バイトも変えない。入れ子・複数行・別名・アンカー・タグ・値の中のコメントは読むだけ（「ソースで編集」）。YAML が壊れていればフォームは書かない（「N行目」と文、「ソースで修正」）。YAML の表示は正しくなった時点で書き、壊れた下書きはタブごとに残す（原稿には書かない）。キーの重複・タブの字下げ・閉じない引用符と括弧・形の誤りに日本語の文。 | 同じ。yaml.v3 が通すもの（重複キー、字下げのない続きの行）は Go で補って同じエラーにした。1か所に複数のエラーがあるとき、Go は最初の1件だけのことがある。 |
| 本文との同期 | 本文の Undo 履歴とは別に、原稿ごとに100件までのプロパティの履歴（50原稿まで）。フォーカスが入力途中の欄や YAML の欄にないときの Ctrl/⌘+Z・Shift+Z・Ctrl+Y。外部変更・復旧は原稿全体（フロントマターを含む）で扱う。 | 本文の版名を付け替えて未保存にし、Undo の履歴はそのまま（`document.Rename`）。自動保存の書き込み中にプロパティを変えたとき、書き終わりで古いフロントマターに戻らないようにし、復旧で戻すときもフロントマターを戻すようにした（どちらも以前の Go の欠け）。履歴のキーはテキスト欄が受け取るため、ボタンなどにフォーカスがあるときだけ働く。 |
| パネル | ID `properties`、既定の枠は補助パネルの5番目 (-1, 120)・340 × 460。420 DIP 未満では値を名前の下に置く。Escape は本文へフォーカスを戻すだけで閉じない。配置は `then:floating-panels:v1`。 | 同じ。Go の状態ファイルの `floatingPanels` に保存し、Go にないパネル（つながり・資料カードなど）の記録も残す。重なり順も保存。 |
| 表示されない条件 | タブがない・無題でも出る（無題は保存時に書かれる）。チェックポイント画面・Canvas では本文に出ている原稿がない。 | 同じ。タブがないときは「空」でボタンを止める。 |

**作業2 この場面（ソースで決めた仕様）**

| 項目 | `6b8766b` | Go 版 |
| --- | --- | --- |
| 場面 | 本文に出ている文書そのもの（見出しの区切りではない）。カーソル位置とは対応しない。左右分割では操作中の側のタブ。本文・コルクボードのとき、空のタブ・新しいタブの開始ページでは空。 | 同じ（コルクボードはない）。 |
| 内容 | 概要（`synopsis`、4行の欄）、進捗（作品の中の原稿だけ。素材・作品の外・無題は出さない）、素材（`materials`、リンク索引で行き先を引く）。字数・見出し・メモは出さない。 | 概要と進捗。素材は後回し。 |
| 更新のきっかけ | 概要は Enter かフォーカスを外したとき（改行は入れない、Escape で取り消して本文へ）。フロントマターの文字列が変わったときだけ読み直す。進捗は押したとき。 | 同じ。 |
| 保存先 | 概要と素材は原稿のフロントマター（自動保存）。進捗は作品の `.then/project.json` の `fileProgress`（`{status, updatedAt}`、未着手は消す、`revision` を上げる、版の衝突を確かめ、既知の版より新しければ「同期された最新状態へ進捗変更を再適用しました」）。app-state ではない。 | 同じ。`project.json` の知らない項目は残す（Tauri は落とす）。 |

**作業3**　MyGo の `Context.WindowActive` でウィンドウが前面に戻ったことを取れるため、Tauri の `refreshPortableProjectState`（focus）と同じく進捗とチェックポイントを読み直し、同じ衝突の判定・文言（「同期されたプロジェクト状態を再読込しました」、`project.json` の版の巻き戻り・同じ版の別内容）で通知と書き込みの停止をするようにした。チェックポイント画面を開いたときも進捗を読み直す。パネルのチェックポイント欄の「･･･」の規模は `countWhitespace` に従い、既定では `totalTextLength`（空白を含む）を出す。

**Windows の MyGo Tester（4条件）**　セッションの試料（BOM・CRLF・フロントマター `unknown: [灯台, 7]`）で、プロパティの既定の枠（右端から 16 DIP、幅 340）、追加と値のフォーカス・幅 286 DIP、復旧の記録と自動保存後のバイト列、本文の Undo・Redo、プロパティの Undo・Redo、リストの削除、型の変更の確認と `library.json`（項目の順と2字下げ）、YAML の壊れた下書きと書き込み、すべて削除、Escape を確かめた。この場面では、進捗の保存（`revision`、`updatedAt`、未知の項目）、ツリーの印、概要の書き込み、別の原稿、無題のタブ、フォーカスでの再読込・変化なし・巻き戻りでの停止を確かめた。ほかに再起動後の配置の復元と知らないパネル、チェックポイント欄の字数、自動保存の書き込み中の変更、復旧のフロントマター、進捗の再適用の通知を確かめた。モデルは Tauri の TS を esbuild でまとめて実行した値（`internal/properties/testdata/tauri_6b8766b.json`）と照合した。

**Tauri ネイティブ版（1回の試行、46秒。Go の補助テストの実行を含む）**　`local.then.replaceqa`（配信 JS `/assets/index-ATn9X4hE.js`、SHA-256 `9c0b44db…1991` で照合、作り直しなし）を 960 × 680 DIP・ライト・100%・縦書きと 540 × 520 DIP・ダーク・125%・横書きで操作した。IPC は `default_library_parent` とフォルダー選択だけを差し替え、外部変更は試料のコピーの `project.json` を実際に書き換えて起こした。 [試行スクリプト](.tmp/aux/probe-aux.mjs) · [記録](.tmp/aux/tauri-aux-native.json)

| 項目 | Tauri の実測 | Go との関係 |
| --- | --- | --- |
| Go → Tauri | Go の補助テストが試料に書いた `goKey: Goで追加` を、Tauri が2件目のテキストとして表示した。 | 一致。 |
| 枠・タスク | プロパティ (604, 170)・340 × 460、この場面 (604, 87)・340 × 460。タスクの幅は この場面 77、プロパティ 87。行は 318 幅、名前 256、値 286。 | 一致（Go のタスク幅は 88 から 87 に、値の右端を直した）。 |
| 書き込み | 追加・値・リストの削除・型の変更（「値を消してチェックボックスにする」「テキストのままにする」）・すべて削除（「プロパティを削除」「プロパティをすべて削除しますか？」「キャンセル」「削除」）のあとの原稿のバイト列と `library.json`。追加のあとは値の欄にフォーカス。 | 一致（フォーカスの移動は Go に足した）。 |
| この場面 | 見出し「概要」「進捗」「素材」、概要の欄 318 × 101、進捗の5つ。執筆中で `fileProgress` に `{status, updatedAt}`、概要は `synopsis: 港の朝`。フォーカスで「同期されたプロジェクト状態を再読込しました」と完了、巻き戻りで同じ文言の2通知、書き込みなし。最初の進捗の保存で「同期された最新状態へ進捗変更を再適用しました」。 | 素材以外は一致（概要の欄の高さ、再適用の通知を Go に足した）。 |
| YAML（狭幅） | 欄に `unknown: [灯台, 7]`、`a: [` で「1行目 字下げか書き方が正しくありません」、原稿は変わらず、`a: [x]` で書き込み。 | 一致（Go の文言を合わせ、照合の試料に加えた）。 |
| Tauri → Go | Tauri の書いた原稿を Go の補助テストが読み、`synopsis` を概要として読んだ。 | 一致。 |

比較 PNG はプロパティ（標準幅・狭幅）、YAML のエラー（狭幅）、この場面（標準幅）。 [README の表](README.md#この場面)

**残る違い**　この場面の「素材」欄、リストの項目からのプロパティ値の検索、パネル一覧の「つながり」「アイデア」「校正」。日付・日時の選択欄。YAML のエラーの件数（Go は1か所につき1件のことがある）。テキストの値は折り返さず1行の欄。YAML の表示の Tab で空白2つを入れる操作。Tauri は `project.json` の知らない項目を落とす（Go は残す）。

**コードだけで確認した経路**　項目のセットのテンプレート（作品の `.then/templates` とアプリの `templates`）、名前の改名と重複、型の候補の一覧、読むだけの値の表示、Tauri の再起動後のパネル配置（試行では `then:floating-panels:v1` を毎回初期化しているため）、Tauri の本文の Undo（下の予定外の出来事のため）。

**QA の記録**　開始時の空きは 5.4 GB（終了時 5.2 GB）。QA 状態ファイルは控え（`.tmp/fileops/qa-app-state-backup.json`）と同じ `e587fcb5…5f12` で、`finally` の最初に戻し、終了後も同じ値だった。試行で増えた `link-index` の2ファイル（各条件1つ）、WebView2 の一時プロファイル、試料のコピー、ロックを削除し、recovery・link-index の既存の37項目が残っていることを確認した。recovery は増えなかった。予定外だったのは、標準幅で本文をクリックしたつもりの位置（`.ProseMirror` の中心）にプロパティパネルが重なっており、「追記」が `goKey` の値の欄に入ったこと。そのため本文の Undo の比較は無効になり、代わりに値の欄（入力途中でない）にフォーカスがある状態の Ctrl+Z・Ctrl+Shift+Z がプロパティの履歴を戻し・やり直すことが分かった。実際の Then とユーザーの Documents には触れていない。QA のプロセスは自分の起動した PID だけを閉じた。

**回帰と仕上げ**　`go test -count=1 ./...` で、原稿保存、検索と Ctrl/⌘+F、作品全体の置換、取り込み、ファイル操作、パンくずとホーム（ドラッグを含む）、ツリーと資料カード、再起動後のタブとパネル配置、左右分割、自動保存と外部変更、復旧、チェックポイントの既存テストが通った。パネルの前面を1つで持っていた既存テストは、重なり順に合わせて `front()` に直した。依存に gopkg.in/yaml.v3 v3.0.1 を加えた。Windows x64 の `dist/ThenNative-writing.exe`（SHA-256 `584884c3…b4af`）を更新し、macOS arm64 と Linux amd64 のクロスビルドが通った。書き込みに使ったツールが新しいテストの `\ufeff` を BOM の文字にしたためエスケープに戻し、Go ソースに CR と U+FEFF がないことを確かめた。

### 段階4の続き リンク索引、素材、つながりとプロパティ値検索（2026年11月29日）

比較元は `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`。既存の `origin/main` は比較元と同じ。ローカルの `main` は `0f39abe` で、比較元の祖先だった。差分ファイルは `scripts/test-project-search-actions.mjs`、`scripts/test-search-sidebar-regex.mjs`、`src/App.tsx`、`src/editor/ast/documentAst.ts`、`src/editor/ast/projectAst.ts`、`src/projectSearchActions.ts`、`src/search/editorFindReplace.ts`、`src/search/textSearch.ts`。

#### リンク索引と素材

| 項目 | Tauri のソースで確認した仕様 | Go |
| --- | --- | --- |
| 索引の範囲と役割 | 作品内の .md・.txt からリンクを読む。設定された素材フォルダー直下と配下の .md・.txt がノート。名前候補はそのノートだけ。画像（PNG・JPEG・WebP）と PDF も行き先に入る。各階層の `.then`・`.brew`、ライブラリ直下から見た別作品は除外。 | 同じ範囲で索引を作る。 |
| 書式 | `@[[相対パス]]` は全行、`[[名前]]` はノートの全行と原稿の `//` コメント行、両方のフロントマターで読む。原稿でコメント記号をエスケープした `\//` の行は本文扱い。同じ行の `[[名前|表示]]`・`[[名前#見出し]]` は先頭の名前で解決する。 | 同じ規則で索引と素材欄を読む。 |
| 行き先・最短名 | 大文字小文字を区別せず、区切りを `/` に揃える。パス指定は作品からの相対パスとの一致。名前指定は拡張子あり・なしで末尾のパス要素に一致するものを集める。1件は `one`、0件は `none`、複数は `many`（未確定）、未読の索引は `unknown`。最短名は拡張子を落としたファイル名から始め、単独で引けるまでフォルダーを1段ずつ足す。候補一覧は日本語順。 | 同じ名前解決で追加候補・開く先・リンク元を決める。索引の準備中は素材の開く操作を無効にする。 |
| 保存と更新 | `app_local_data_dir()/link-index`。Windows の QA は `%LOCALAPPDATA%/local.then.replaceqa/link-index`。小文字化した作品パスのハッシュの先頭32桁を JSON ファイル名にし、版3に更新時刻・サイズ・リンクと箇所・括弧なしの言及を持つ。作品を開いたとき、ツリー変更とウィンドウの再フォーカス・可視化時にスタンプを調べる。開いているタブの内容も使い、保存確定でそのファイルを更新する。 | メモリのみ。素材欄かつながりパネルの使用時に索引を用意し、ツリー更新、フォーカス復帰、保存後に再確認する。既知の時刻・サイズが一致するファイルの解析結果を再利用する。 |
| 開く操作 | 1件ならタブで開く。複数なら「リンクの行き先」でそのまま開くか、名前を直して開く。修正は名前だけに適用し、表示名や見出しの指定は残して保存する。通知の「元に戻す」は、その後に文章が変わっていない場合に適用。本文ではキャレットと同じ行の通常クリックはキャレット移動で、Ctrl/⌘ 付きで開く。別行の単クリックは開く。選択・ドラッグ・ダブルクリック時は抑止する。 | 素材欄から開く・修正して保存後に開く。読み取り専用の項目や一意な名前を書けない候補は開く操作を出す。修正通知から元タブを戻せる（閉じたタブはファイルへ書き戻す）。 |
| 素材欄 | `materials` の項目数、＋、名前の先頭または最後のパス要素の先頭で絞り込む一覧、開く・外す。同じ素材を指す候補は除く。最後の項目を外すと `materials: []`。複雑な YAML やコメント付きの値はリンクの表示と開く操作だけに限り、YAML エラー時は欄を出さない。ツリーから作品内のノートを受け付ける。 | 既存のタブのフロントマター編集経路で `materials` の行を更新する。ツリーからのドロップを扱う（複数選択は[3回目の試行の節](#段階4の続き-本文リンクの3回目の試行素材の複数選択ドロップと閉じたタブからの戻し2026年11月29日)）。 |

ソースは指定コミットの Git archive と既存の同コミットの取り出しを参照。 [リンク索引](.tmp/tauri-6b8766b-read/docs/BINDER_LINK_INDEX_PLAN.md) · [書式と開く経路](.tmp/tauri-6b8766b-read/docs/BINDER_LINK_SYNTAX_PLAN.md) · [素材リスト](.tmp/tauri-6b8766b-read/docs/BINDER_MATERIAL_LIST_PLAN.md) · [Go の索引](internal/document/link_index.go)

#### つながり

| 項目 | Tauri のソースで確認した仕様 | Go |
| --- | --- | --- |
| 対象・更新 | 作品内の表示中のテキスト。分割時は操作中の側。表示中の文書、索引の版、投稿、ボード参照が変わると作り直す。 | 操作中のタブと索引に連動。進捗と同様に作品外・無題のタブでは空欄。 |
| リンク元 | ノートは「原稿に登場」と「リンク元」、原稿は「リンク元」。プロパティ名、コメント、本文、回数を表示する。未確定のリンクだけがあるファイルは薄く表示し、件数に含めない。表示中のファイル自身は除く。確定したリンク元を先にし、各グループ内は相対パスの自然順。行を押すとリンク元のファイルへ移る。 | 同じ分類で原稿と素材ノートの明示リンクを扱う。 |
| 元の投稿 | ノートについた投稿を古い順に表示。押すと「アイデア」を「すべて」で開き、その投稿を表示する。 | 投稿実装時に追加。 |
| 置かれているボード | 同じファイルを指す資料カードを持つボードを1行ずつ表示。押すとそのボードを開き、最初の該当カードへ移る。 | コルクボード・Canvas 実装時に追加。 |
| 配置 | 補助パネルの2番目で既定値は (-1, 42)・340 × 460。 | 「この場面」と「プロパティ」の間に配置。開閉・重なり順・配置を `floatingPanels` に保存する。 |

本文リンクと改名・移動の追従は次節に記録した。括弧なしの名前の言及（BINDER 3-5）は次々節、複数選択の素材ドロップと、素材欄からの修正で元タブを閉じた後に通知から戻す経路は「本文リンクの3回目の試行」の節に記録した。 [つながりの設計](.tmp/tauri-6b8766b-read/docs/BINDER_CONNECTIONS_PLAN.md) · [Tauri の ConnectionsPane](.tmp/tauri-6b8766b-read/src/components/connections/ConnectionsPane.tsx) · [Go のパネル](link_panels.go)

#### プロパティ値検索

リストの項目を押すと検索パネルを開いて `[キー:値]` を入れ、正規表現を解除する。文書を検索していた場合は作品に切り替える。条件は AND で、`[キー]` は存在、`[キー:]` は null・空文字列・空リスト、値付きはテキストの部分一致、数値・真偽値の等価比較、リストは要素のいずれかと比較する。キーとテキストは大文字小文字を区別しない。条件だけならファイルごとに1件と値の抜粋を表示し、選ぶと先頭へ移る。本文の語句があれば、条件に合うファイルの本文から抜粋と位置を出す。未保存タブは最新のフロントマターを使う。条件付きの検索からの作品全体の置換は無効。 [Tauri の FM-28](.tmp/tauri-6b8766b-read/src/properties/propertySearch.ts) · [Go の操作テスト](link_panels_windows_test.go)

#### 実際に操作した範囲

| 確認 | Go MyGo Tester | Tauri `local.then.replaceqa` |
| --- | --- | --- |
| 素材 | 960 × 680 DIP・ライト・100%、540 × 520 DIP・ダーク・125% の縦書き・横書きで、候補の絞り込み、Enter での追加、×、ファイルツリーでドロップ、2つの行き先から修正して開く、読み取り専用の行を開く操作が通った。保存後に BOM、別のプロパティ、混在改行を含む本文を照合した。 | ウィンドウ操作で素材欄まで到達しなかった。固定コミットの TS で曖昧・不明・存在しない行き先、追加・除去、読み取り専用、修正時の保存→開く→通知を実行した。 |
| つながり | 同じ4条件で、素材ノートを指す原稿とノート、場所・回数、行から原稿への移動、左右分割で対象が切り替わることを確認した。標準幅の縦書きでは実ファイルを書き換え、フォーカスを戻すと「本文 1か所」が出た。配置復元の4条件で既存の「つながり」の枠と未実装パネルの記録を照合した。 | パネルは操作していない。固定コミットの TS で「概要 · コメント 1か所」、「本文 1か所」、曖昧なリンクの表示と件数からの除外が Go の期待値と一致した。 |
| プロパティ値検索 | 同じ4条件で、リストの「灯台」を押すと `[unknown:灯台]` が入り、2件・2ファイルを値の抜粋付きで表示した。本文の `Harbor` も指定すると3件・2ファイルになり、結果行を押すと本文の語句を選択した。 | 検索パネルは操作していない。固定コミットの TS で条件付き検索の2件、抜粋、1行1列を照合した。 |
| 本文の Undo | 既存のプロパティ操作テストの4条件で、本文の Undo と Redo を行ってもフロントマターの編集後の値が残ることを確認した。 | 標準幅の縦書きでは (812, 107)、狭幅の横書きでは (126, 107) で、パネル矩形の外かつ本文上にあることを確認してクリックし、追記が保存された。続く入力で `status` が想定の名前欄でなく本文に入ったため、Undo の実機確認は未実施。固定コミットの TS に Undo 後に相当する本文を渡し、`status: 下書き` と元の BOM・CRLF が残るところまで確認した。 |

Tauri はネイティブの指定2条件を1回の実行で直列に操作した。標準幅・縦書きは29.333秒、狭幅・横書きは23.841秒、合計53.174秒（試料の準備から復元・片付けまで）。各条件で実際に配信された `/assets/index-ATn9X4hE.js` の SHA-256 は `9c0b44dbd434834b900b1771ed0fb5faa02396d7a3a9c132925ab397ec9e1991`。再ビルドは不要だった。差し替えの対象はフォルダー選択と `default_library_parent` の2つ。操作の中断後は Tauri のソースと TS の照合を使った。Tauri の比較 PNG は到達しなかったため撮影していない。 [ネイティブ試行の記録](.tmp/aux/tauri-binder-native.json) · [TS 照合の記録](.tmp/aux/tauri-binder-source.json)

両条件の `finally` の最初で QA の `app-state.json` を控えに戻した。終了時の SHA-256 はともに `e587fcb5a2e8d8bbb58d848f1a2f2f9e6185d2318d692b4d3265a535d7ad5f12`。既存の37項目（`link-index` の36ファイルと `recovery` の1ディレクトリ）の名前と内容を照合した。新しくできた `link-index` は各試行で1ファイルずつ削除し、新規 `recovery`、WebView2 プロファイル、試料コピー、ロックは残っていない。復元・片付けのエラーは0件だった。

#### 回帰とビルド

`go test -count=1 ./...` は全パッケージで通過した。BOM・フロントマター・改行形式の保存、プロパティとこの場面、検索と Ctrl/⌘+F、作品全体の置換、取り込みと取り込み残り、ファイル操作、パンくずとホームの並べ替え、ツリーと資料カード、再起動でのタブとパネル配置、左右分割、自動保存と外部変更、復旧、チェックポイントとフォーカスでの再読込を既存テストでも再確認した。フロントマターだけを保存する場合は混在改行の本文をバイト単位で保ち、本文を変更した場合は既存の改行の保存規則に従う。テストで両方を照合した。

Windows amd64 の `dist/ThenNative-writing.exe` を更新し、macOS arm64 と Linux amd64 のクロスビルドを完了した。 [Windows amd64](dist/ThenNative-writing.exe) · [macOS arm64](dist/then-native-writing-darwin-arm64) · [Linux amd64](dist/then-native-writing-linux-amd64)

### 段階4の続き 本文リンクと改名・移動の追従（2026年11月29日）

比較元は `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`。BINDER 3-2 では表示と索引に共通の文法を使う。原稿の通常行の `[[名前]]` は文字のまま、`//` 行とノートでリンクになる。`\//` は通常行で、`@[[相対パス]]` は全行で読める。行き先なしと複数候補は薄い破線で、索引の準備中は通常色。折り返し前の元の行でキャレットとクリックの位置を比べ、同じ行は Ctrl/⌘ を添えて開く。押し直しの2回目、選択とドラッグは開く判定から外す。候補は素材ノートの最短名を使い、名前または最後のパス要素の先頭で絞る。変換中は候補を隠す。 [BINDER 3-2](.tmp/tauri-6b8766b-read/docs/BINDER_LINK_SYNTAX_PLAN.md) · [Tauri の装飾と判定](.tmp/tauri-6b8766b-read/src/editor/linkDecorations.ts) · [Tauri の開く・修正する処理](.tmp/tauri-6b8766b-read/src/links/linkOpenActions.ts)

Go は作品を開いた時点で索引を準備し、メモリに保持する。内容は保存・ツリー更新・フォーカス復帰に合わせて再確認する。

BINDER 3-1 は改名・移動前の対象表で一意に解決できたリンクのうち、対象ファイルまたはフォルダー配下を指すものを更新する。パス指定は変更後の作品相対パス。名前指定は元の拡張子の有無とパスの深さを手がかりに、新しい名前の候補を検証する。Go は新しい表でも一意である候補を採用し、拡張子を省くと一意に書けない場合は拡張子付きの相対名も調べる。元から曖昧なリンクは書き換えない。開いている原稿は通常の復旧記録付き保存、未開封原稿は読んだ版のハッシュを照合したうえで変更箇所だけを書き換える。Go は開いている原稿の保存結果を待って件数を通知し、一部が書けない場合も他の原稿を処理する。本文のリンク修正の保存が競合や失敗で止まった場合は、元のタブに留まって通知する。 [BINDER 3-1](.tmp/tauri-6b8766b-read/docs/BINDER_LINK_INDEX_PLAN.md) · [Tauri の書き換え処理](.tmp/tauri-6b8766b-read/src/links/linkRewrite.ts) · [Go の索引と書き換え](internal/document/link_rewrite.go)

MyGo Tester は 960 × 680 DIP・ライト・100% と 540 × 520 DIP・ダーク・125% の縦書き・横書きで操作した。原稿の通常行・コメント行、素材ノート、パスリンク、行き先なしと複数候補、同じ行の通常クリックと Ctrl/⌘ 付きクリック、選択とドラッグ、修正して開く操作と通知から戻す操作、合成 IME の変換・確定、補完入力と Undo を確認した。ファイルツリーからファイルと親フォルダーを改名し、別のフォルダーへファイルをドラッグした。未保存の追記と未開封ファイルを使い、BOM、フロントマター、CRLF と LF が混在する本文、見出し・表示名、通常行と未確定リンクをバイト単位で照合した。外部変更は実ファイルを書き換え、競合したタブの未保存内容を保持することを確認した。 [本文リンクの操作テスト](body_links_windows_test.go) · [改名・移動の操作テスト](link_fileops_windows_test.go)

リンク元の1ファイルを別の読み取りハンドルで開いた状態では、書き込み失敗のパスを表示し、ほかの3ファイルは更新した。外部変更の1ファイルも同じ通知で報告した。改名先に `#` が含まれるなど、名前リンクの文法で一意に書けないときは元のリンクを残して件数を通知する。パスリンクで書ける場合はそのまま追従する。 [変更後の行き先・バイト列のテスト](internal/document/link_rewrite_test.go)

| 隔離 Tauri の条件 | 本文 Undo と改名の実測 | 準備・復元を含む時間 |
| --- | --- | --- |
| 960 × 680 DIP・ライト・100%・縦書き | 追記前と Undo 前のクリックは (730, 79)。既存の値欄を `準備中` から `下書き` に編集して保存した後、本文の追記を保存し、Ctrl+Z で追記だけを消した。未開封ファイルのパスリンクは親フォルダーの改名に追従した。 | 42.109秒 |
| 540 × 520 DIP・ダーク・125%・横書き | 追記前と Undo 前のクリックは (99, 79)。同じ順番で本文 Undo とパスリンクの追従を確認した。 | 70.990秒 |

各条件で入力前に `document.activeElement` が `status` の値欄であることを確認した。本文をクリックする前にはパネルの外側にあり、`elementFromPoint` が本文内を指すことを確かめた。クリック後は本文へのフォーカスを確認した。Undo 後のファイルは、元の試料の `status` だけを `下書き` に変えた期待値とバイト単位で一致した。改名ではリンク先のパス以外のバイトが一致し、BOM・フロントマター・混在改行と曖昧な名前リンクが残った。Tauri は改名直後とリンク保存後に別々の通知を出した。 [試行ログ](.tmp/aux/tauri-binder-links-native.json) · [縦書きの Undo](dist/writing-panels/tauri-binder-body-undo-standard-vertical.png) · [横書きの Undo](dist/writing-panels/tauri-binder-body-undo-narrow-horizontal.png)

Tauri の本文リンク操作は、プロパティパネルを閉じる処理が終了アニメーション中に2回目の閉じるボタンを探したため、両条件で中断した。重複する閉じる操作は試行スクリプトで修正した。実行回数は指定どおり1回で、修正後の再試行はしていない。本文の表示範囲、クリックの修飾・ドラッグ・連打・選択、補完、候補選択と保存から開く順序、ファイル単体の改名・移動、バックグラウンドタブと競合分岐は固定版のコードで確認した。TS では行の分類、クリック判定、絞り込み、未保存の背景タブと未開封ファイルのリンク更新を実行した。IME は Go Tester の合成入力と Tauri のコードを使った。 [TS 照合](.tmp/aux/tauri-binder-source-check.mjs) · [照合の出力](.tmp/aux/tauri-binder-source.json)

2条件を直列に実行し、合計113.099秒だった。各条件で配信された `/assets/index-ATn9X4hE.js` の SHA-256 は `9c0b44dbd434834b900b1771ed0fb5faa02396d7a3a9c132925ab397ec9e1991` と一致したため、ビルドを再利用した。IPC の差し替えはフォルダー選択と `default_library_parent`。各条件の `finally` の最初で `app-state.json` を控えに戻し、狭幅条件で終了時に書き戻された状態を、プロセス終了後にも控えから復元した。最終ハッシュは `e587fcb5a2e8d8bbb58d848f1a2f2f9e6185d2318d692b4d3265a535d7ad5f12`。既存37項目（索引36ファイル、復旧1ディレクトリ）の名前と内容は両条件で一致した。各条件で増えた索引1ファイル、試料コピー、一時プロファイルとロックを削除した。片付けのエラーは0件だった。

**2回目の試行（本文リンクを最初に実施、2026年11月29日）**　重複する閉じる操作を直した後、新しいスクリプトで本文リンクを最初に試した。BOM・CRLF・フロントマター（`status` と `materials: ["[[人物/汐見]]"]`）付きの原稿に、本文の「汐見」、通常行の `[[航路]]` と `@[[資料/航路.md]]`、コメント行の `[[汐見#岬|人]]` と `[[消えた]]`、末尾の `// 補完 ` を置いた。条件は前回と同じ2つで、1回の実行で直列に行った。 [試行スクリプト](.tmp/aux/probe-binder-links2.mjs) · [試行ログ](.tmp/aux/tauri-binder-links2-native.json)

| 操作 | 960 × 680 DIP・ライト・100%・縦書き | 540 × 520 DIP・ダーク・125%・横書き |
| --- | --- | --- |
| 表示 | 通常行の `[[航路]]` はリンクにならず、`@[[資料/航路.md]]` と2つのコメント行リンクがリンクになった。起動直後は索引の準備中で、3つとも通常色だった（固定版の仕様どおり。行き先なし・複数候補の破線を待たずに判定したため、この段は不一致として記録された） | 同じ。補完の後に読んだ状態では、`汐見` と `消えた` が薄い破線、`航路` と `資料/航路.md` が実線 |
| 別の行からの通常クリック | 「Harbor」の行にキャレットを置き、パスリンクを押すと `資料/航路.md` が開いた | 同じ |
| 同じ行のクリック | 「通常」にキャレットを置いてパスリンクを押すと、0.8秒後も原稿のままだった。Ctrl 付きで押しても開かなかった | 同じ |
| 曖昧な行き先 | 選択肢は「「人物/汐見」を開く」「リンクを「人物/汐見」に直して開く」と地名側の2つ。直すと原稿は `[[人物/汐見#岬\|人]]` の部分だけが変わり、バイト列は期待値と一致した（SHA-256 `d444a6bf…0aab`）。人物ノートが開き、「リンクを「人物/汐見」に直しました」の通知の「元に戻す」で元のバイト列に戻り、「リンクを「汐見」に戻しました」と出た | 同じ（ハッシュも同じ） |
| 「原稿に登場」 | 人物ノートで件数 1。「海辺の記録」は「素材 · 「汐見」1か所」で後半が薄く、「02-岬」は「「汐見」1か所」で行ごと薄い | 同じ |
| ノート名の補完 | 試行スクリプトが「つながり」パネルを開いたまま補完に進んだ。パネルの下を除いてキャレットの位置を探したため、末尾の行を押せずに中断した（スクリプトの誤り） | `[[` で「メモ」「航路」「人物/汐見」「地名/汐見」が出て、「航」で「航路」だけに絞られた。選ぶと原稿の末尾に `[[航路]]` だけが加わり、バイト列は期待値と一致した。新しいリンクは実線で表示された |
| 時間 | 29.454秒 | 22.908秒 |

「原稿に登場」は、同じ試料を Go の索引で組み立てた結果と一致した。Go も件数は 1 で、「海辺の記録」は素材1か所と行き先の決まらない言及1か所、「02-岬」は言及1か所だけになる。ただし、Tauri は薄い部分に点線の下線を付けるが、Go は色だけで区別する。`[[汐見#岬|人]]` を `人物/汐見` に直した後は、Go では「海辺の記録」が「素材 · コメント 1か所 · 「汐見」1か所」になる。Tauri のこの状態は、通知から戻したため観察していない。 [Go の照合プログラム](.tmp/mentioncheck/main.go) · [Tauri の「つながり」（縦書き）](dist/writing-panels/tauri-binder-links2-connections-standard-vertical.png) · [同（横書き）](dist/writing-panels/tauri-binder-links2-connections-narrow-horizontal.png) · [選択肢](dist/writing-panels/tauri-binder-links2-choices-standard-vertical.png) · [通知](dist/writing-panels/tauri-binder-links2-fix-toast-standard-vertical.png) · [補完](dist/writing-panels/tauri-binder-links2-suggest-narrow-horizontal.png)

Ctrl 付きクリックで開かないのは、固定版の挙動と判断した。Windows の ProseMirror（prosemirror-view 1.42.6）は、Ctrl 付きの mousedown を受けると段落をノード選択する（`selectNodeModifier`）。固定版の `linkPressAction` は選択が空でないクリックを「何もしない」とするため、同じ行でも別の行でも Ctrl 付きでは開かない。固定版はこの選択を止める処理を持っていない。Go は折衷とした。リンクの上の Ctrl/⌘ 付きクリックは、計画書の決定1Bどおりリンクを開く。リンク以外の Ctrl/⌘ 付きクリックは Tauri の実際の挙動に合わせ、押した原稿の行を改行を除いて選択する。ドラッグした場合、押下を取り消された場合、Shift を添えた場合は通常の選択のままにする。リンクの上で Tauri が段落を選んで開かない点は、違いとして残す。 [Go の実装](internal/editor/links.go) · [行選択のテスト](internal/editor/line_press_test.go) · [操作テスト](body_links_windows_test.go)

Ctrl 付きでの別の行のクリック、補完の縦書き、IME の変換中の候補は、今回もネイティブでは確かめておらず、固定版のコードで確認した。試行スクリプトは「つながり」で読んだ文字列をステージの結果で上書きしたため、ログには残っていない。この段の確認には撮影した画像を使った。

2条件の合計は52.363秒だった。各条件で配信された `/assets/index-ATn9X4hE.js` の SHA-256 は期待値と一致し、ビルドを再利用した。各条件の `finally` の最初で `app-state.json` を控えに戻した。横書きの条件では終了時に書き戻された状態を、もう一度控えから復元した。最終ハッシュは `e587fcb5…5f12` で、既存37項目の名前と内容は両条件で一致した。縦書きの条件で増えた recovery 1項目と索引1ファイル、横書きの条件で増えた索引1ファイル、試料コピーと一時プロファイルを削除した。片付けのエラーは0件で、止めたのは試行で起動した QA のプロセスだけだった。

`go test -count=1 ./...` は全パッケージで通った。既存のテストはリンク索引の結果が先に返る場合も、対象タブの保存やファイルを開く処理の完了を待つ。混在改行の保持はリンク修正に適用し、通常の本文保存は既存の規則に従う。変更した Go ファイルは LF で、試料の BOM はエスケープで記述した。Windows amd64 を更新し、macOS arm64 と Linux amd64 のクロスビルドも確認した。 [Windows amd64](dist/ThenNative-writing.exe) · [macOS arm64](dist/then-native-writing-darwin-arm64) · [Linux amd64](dist/then-native-writing-linux-amd64)

### 段階4の続き 括弧なしのノート名の言及（BINDER 3-5、2026年11月29日）

比較元は `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`。原稿の本文に `[[ ]]` なしで書かれたノート名を数え、「つながり」の「原稿に登場」に出す。数えるのは本文の行（見出し・会話文を含む）だけで、フロントマター、`//` 行と `<!-- -->`、コードブロックと行内コード、`@[[パス]]`、画像、レイアウト指定、青空文庫の注記は外し、外した場所に区切りを残して前後をつながない。通常行の `[[名前]]` はリンクではないため、中の名前を本文の文字として数える。ルビ・傍点・縦中横・太字は親文字をつないで数え、読みは数えない。名前は文書全体で UTF-16 の長さが長いものから当て、重なる文字は二重に取らない。同じ長さなら前にあるほうを取る。1文字の名前は数えない。英字の名前は前後が英字・数字・`_` でない箇所だけで当て、大文字・小文字を区別しない。 [BINDER 3-5](.tmp/tauri-6b8766b-read/docs/BINDER_NOTE_MENTIONS_PLAN.md) · [Tauri の検出](.tmp/tauri-6b8766b-read/src/links/noteMentions.ts) · [Tauri の組み立て](.tmp/tauri-6b8766b-read/src/links/connections.ts) · [Go の検出](internal/document/note_mentions.go)

行き先が一意の名前の言及は、明示リンクの「本文」と合わせて「本文 N か所」に数える。原稿に本文のリンクがなければ「本文」を添え書きの最後に足す。同名のノートが複数あるとき（`人物/汐見` と `地名/汐見`）は、両方のノートで言及を薄い `「汐見」N か所` として出し、見出しの件数に入れない。決まった経路（素材、`@[[パス]]` など）がある行は、その添え書きの後ろに薄く続ける。並びは行き先の決まった行を先にし、それぞれ相対パス順。ペインは読むだけで、「素材に足す」は出さず、ノートの改名・移動でも括弧なしの言及の原文は書き換えない（固定版の決定4と同じ）。 [Go の索引](internal/document/link_index.go) · [Go の表示](link_panels.go)

Go は既存のメモリ索引に、原稿ごとの下ごしらえした本文と名前ごとの数を持たせた。打鍵では数え直さず、保存、ツリー更新、フォーカス復帰で数え直す。フォーカス復帰では、開いている未保存タブの本文を使う。ノート名の組が変わったときは、更新日時と大きさが変わっていない原稿をディスクから読み直さず、保持している本文で数え直す（固定版の論点1の A′ に当たる）。Tauri は数をキャッシュファイル（版 3）にも残すが、Go はアプリの起動中だけメモリに持つ。

検出の単体テストは、固定版の TS テストの試料（コメント・コード・注記による区切り、ルビと傍点の親文字、長い名前の優先、サロゲートペアの長さ、英字の語境界と全角英字）を Go に移した。MyGo Tester は 960 × 680 DIP・ライト・100% と 540 × 520 DIP・ダーク・125% の縦書き・横書きで操作した。BOM・CRLF・フロントマター付きの原稿で、「汐見ミナ」「汐見」、通常行の `[[汐見]]`、`@[[資料/人物/汐見.md]]`、コメント行の言及を並べ、`人物/汐見` に「素材 · 本文 3か所 · コメント 1か所」と出ること、コメント行の言及と「汐見ミナ」の中の「汐見」を数えないこと、1文字の「灯」を数えないことを確かめた。未保存の追記はフォーカス復帰で数に入り、保存後も同じ数になった。実ファイルの外部変更で `地名/汐見` を足すと、行き先の決まらない言及として薄く表示され、見出しの件数から外れた。`人物/汐見` を「汐見ユキ」に改名すると、明示リンクだけが書き換わって本文の「汐見」は残り、言及の行は消えた。原稿を素材フォルダーへ移すと、その原稿の言及は数えなくなった。 [検出のテスト](internal/document/note_mentions_test.go) · [操作テスト](link_panels_windows_test.go) · [一意（縦書き）](dist/writing-panels/go-binder-note-mentions-unique-standard-vertical.png) · [同名（縦書き）](dist/writing-panels/go-binder-note-mentions-ambiguous-standard-vertical.png) · [一意（横書き）](dist/writing-panels/go-binder-note-mentions-unique-narrow-horizontal.png) · [同名（横書き）](dist/writing-panels/go-binder-note-mentions-ambiguous-narrow-horizontal.png)

操作テストの改名の確認は、改名の結果がバックグラウンドから届く前に索引の待機を抜けることがあり、全体実行で1回失敗した。改名後のファイルが索引に入るまで待つ形に直し、単独10回と全体2回で通った。

`go test -count=1 ./...` は全パッケージで通った。変更した Go ファイルは LF で、CR と U+FEFF の文字そのものがないことを確かめた。Windows amd64 の `dist/ThenNative-writing.exe`（SHA-256 `47786143…cc49`。リンク以外の Ctrl/⌘ 付きクリックによる行選択を加えた後は `d183e52b…8829`）を更新し、macOS arm64 と Linux amd64 のクロスビルドも通った。隔離 Tauri の2回目の試行で「原稿に登場」を開き、同じ試料の Go の結果と一致することを確かめた（[本文リンクの節](#段階4の続き-本文リンクと改名移動の追従2026年11月29日)）。

### 段階4の続き 本文リンクの3回目の試行、素材の複数選択ドロップと閉じたタブからの戻し（2026年11月29日）

比較元は `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`。`../then` の `origin/main` は比較元と同じで、ローカルの `main` は前回と同じ `ff2d1cf` だった（差分ファイルは前回記録の12件から変わっていない）。`../then` の作業ツリーとブランチには触れず、fetch もしていない。開始時の C: の空きは 3.8 GB。

#### 隔離 Tauri の3回目の試行

前回の2回目のスクリプトにあった3つの誤りを直し、新しいスクリプトで試した。ステージの成否は `stages` に入れ、「つながり」で読んだ文字列は別のキーに残した。起動直後のリンクは、索引の準備（行き先なしの破線）を待ってから判定した。補完の前に「つながり」の閉じるボタンを1回だけ押し、パネルが消えるのを待った。試料は2回目と同じ（BOM・CRLF・フロントマター付きの原稿と、同名の `人物/汐見`・`地名/汐見`）。2条件を1回の実行で直列に試した。 [試行スクリプト](.tmp/aux/probe-binder-links3.mjs) · [試行ログ](.tmp/aux/tauri-binder-links3-native.json)

| 操作 | 960 × 680 DIP・ライト・100%・縦書き | 540 × 520 DIP・ダーク・125%・横書き |
| --- | --- | --- |
| 索引の準備 | 開いた直後は3つのリンクとも通常色。0.117秒後に `汐見` と `消えた` が薄い破線になり、`資料/航路.md` は実線のままだった。通常行の `[[航路]]` はリンクにならない | 同じ（0.109秒後） |
| リンク以外の Ctrl 付きクリック | 「Harbor の朝。汐見は来た。」の行の「の朝」を押すと、その段落（`P`）がノード選択になった。選ばれた要素の文字列は `Harbor の朝。汐見は来た。` で、ステータスバーは「17 / 48文字」。「通常」を押した場合は `通常 [[航路]] @[[資料/航路.md]]` の段落が選ばれた。どちらも Go の行選択（改行を除いた元の行）と同じ範囲。原稿のバイト列は変わらなかった | 同じ |
| 修正後の「つながり」 | 曖昧な `[[汐見#岬\|人]]` を「人物/汐見」に直すと、原稿は2回目と同じバイト列（SHA-256 `d444a6bf…0aab`）になった。開いた人物ノートで「つながり」を開くと、「原稿に登場」は件数 1、「海辺の記録」は「素材 · コメント 1か所 · 「汐見」1か所」で、「「汐見」1か所」が薄い。「02-岬」は「「汐見」1か所」で行ごと薄い。Go の期待値と一致した。通知が出てから0.365秒で読み、0.753秒で「元に戻す」を押した。戻した後は「素材 · 「汐見」1か所」 | 同じ（読んだのは0.393秒後、押したのは0.743秒後） |
| 縦書きの補完 | `[[` で「メモ」「航路」「人物/汐見」「地名/汐見」、続けて「航」で「航路」だけになった。選ぶと原稿の末尾に `[[航路]]` だけが加わり、新しいリンクは実線。保存後の SHA-256 は `915e85ad…f7b8` | 同じ（ハッシュも同じ） |
| 時間（準備・復元を含む） | 11.294秒 | 9.182秒 |

Ctrl 付きクリックの段は、ログでは両条件とも失敗になっている。スクリプトが `window.getSelection().toString()` を Go の行と直接比べたためで、ノード選択の DOM 文字列は段落の後ろに `\n\n` が付く。選ばれた段落（`.ProseMirror-selectednode`）の文字列と PNG の選択範囲で、Go と同じ範囲であることを確かめた。ほかの段はすべて通った。 [索引の準備後（縦書き）](dist/writing-panels/tauri-binder-links3-states-standard-vertical.png) · [Ctrl 付きクリック（縦書き）](dist/writing-panels/tauri-binder-links3-ctrl-line-standard-vertical.png) · [同（横書き）](dist/writing-panels/tauri-binder-links3-ctrl-line-narrow-horizontal.png) · [修正後のつながり（縦書き）](dist/writing-panels/tauri-binder-links3-connections-fixed-standard-vertical.png) · [同（横書き）](dist/writing-panels/tauri-binder-links3-connections-fixed-narrow-horizontal.png) · [縦書きの補完](dist/writing-panels/tauri-binder-links3-suggest-standard-vertical.png) · [横書きの補完](dist/writing-panels/tauri-binder-links3-suggest-narrow-horizontal.png)

2条件の合計は20.483秒だった。各条件で配信された `/assets/index-ATn9X4hE.js` の SHA-256 は `9c0b44dbd434834b900b1771ed0fb5faa02396d7a3a9c132925ab397ec9e1991` と一致し、ビルドを再利用した。IPC の差し替えはフォルダー選択と `default_library_parent` だけ。試行前に QA の `app-state.json` が控え（SHA-256 `e587fcb5…5f12`）と同じであることを確かめ、各条件の `finally` の最初で控えに戻した。両条件とも終了時に状態が書き戻されたため、プロセス終了後にもう一度控えから戻した。最終ハッシュは `e587fcb5a2e8d8bbb58d848f1a2f2f9e6185d2318d692b4d3265a535d7ad5f12` で、既存37項目（索引36ファイル、復旧1ディレクトリ）の名前と内容は両条件で一致した。各条件で増えた索引1ファイル、試料コピー、一時プロファイルとロックを削除した。今回は recovery は増えなかった。片付けのエラーは0件で、止めたのは試行で起動した QA のプロセスだけだった。

これで、前回までにネイティブで確かめていなかった本文リンクの3点（縦書きの補完、リンク以外の Ctrl 付きクリック、修正後の「つながり」）を確かめた。IME の変換中に候補を隠す動作は、今回もネイティブでは試しておらず、Go Tester の合成入力と固定版のコードで確認したままである。

#### 素材の複数選択ドロップ（BINDER 3-3）

固定版のツリー（`WorkspaceSidebar`）は、ファイルの選択を持つ。選択は表示中のファイルから始まる。Ctrl/⌘ を押してファイルを押すと、選択に足すか外し、ファイルは開かない。通常のクリックはそのファイルだけを選んで開き、フォルダーのクリックは選択を空にする。表示中のファイルが選択の外のファイルに変わると、選択はそのファイルだけに戻る。選んだ行を押してドラッグすると、選んだファイルを表示順（原稿・素材のファイル、続いて画像・PDF の資料）で運ぶ。選んでいない行は Ctrl/⌘ を押していればその行を足して運び、押していなければその行だけを運ぶ。「この場面」の「素材」の欄は、運ぶものがすべて作品の素材ノートのときだけ受け付ける。表示中の原稿が選択に残っていれば受け付けない。受け付けたパスは、リストにあるノートと名前をリンクに書けないノートを除いて名前にし、`addMaterials` で1回だけ書き込む。 [Tauri のツリー](.tmp/tauri-6b8766b-read/src/components/layout/WorkspaceSidebar.tsx) · [Tauri の素材欄](.tmp/tauri-6b8766b-read/src/components/scene/MaterialsSection.tsx) · [addMaterials](.tmp/tauri-6b8766b-read/src/links/materialList.ts)

Go はツリーに同じ選択を持たせた。選んだ行は薄い色で示し、アクセシビリティの選択状態も付ける。ドラッグが運ぶものも同じ規則で決める。素材欄は運ぶものがすべて索引の素材ノートのときに受け付け、加えられるノートが1件以上ある場合に強調する。足すときは既存のフロントマター編集経路で `materials` を1回だけ書き換える。 [Go の選択](tree_selection.go) · [Go の素材欄](link_panels.go)

MyGo Tester は 960 × 680 DIP・ライト・100% と 540 × 520 DIP・ダーク・125% の縦書き・横書きで操作した。原稿は `\uFEFF---\r\nstatus: 下書き\r\nmaterials: ['[[航路]]', '[[汐見]]']\r\n---\r\n` に、LF と CRLF が混在する本文を続けたもの。表示中の原稿を選んだまま、Ctrl/⌘ を押して `灯台`・`海図`・`潮#目`・`航路` を選んだ。ファイルは開かず、`灯台` を素材欄へドラッグしても書き込まれなかった。Ctrl/⌘ で原稿を外してからドラッグすると、表示順に `海図`・`灯台` だけが足された。`潮#目` は名前をリンクに書けず、`航路` は既にリストにある。保存後のファイルは、`materials` がブロック形式の4項目（`"[[航路]]"`、`"[[汐見]]"`、`"[[海図]]"`、`"[[灯台]]"`）になった以外はバイト単位で元と同じで、BOM、CRLF のフロントマター、混在改行の本文が残った。固定版の TS（`suggestNames` と `addMaterials`）に同じ試料と同じ4つのパスを渡すと、同じバイト列になった。 [操作テスト](material_drop_windows_test.go) · [選択の単体テスト](tree_selection_test.go) · [TS 照合](.tmp/aux/tauri-material-drop-check.mjs) · [照合の出力](.tmp/aux/tauri-material-drop-source.json) · [Go（縦書き）](dist/writing-panels/go-binder-materials-multi-drop-standard-vertical.png) · [Go（横書き）](dist/writing-panels/go-binder-materials-multi-drop-narrow-horizontal.png)

#### 元のタブを閉じた後の「元に戻す」

固定版の `undoFix` は、直したタブを id で探す。開いていれば、その本文が直した直後のままのときだけ戻す。閉じていればファイルを読み、直した直後と同じときだけ、読んだときのハッシュを付けて直す前の内容を書く。違っていれば書かずに「リンクを戻しませんでした（そのファイルが変わっています）」と通知する。書き込みの失敗は捨て、「リンクを「…」に戻しました」と出す。 [Tauri の開く・直す処理](.tmp/tauri-6b8766b-read/src/links/linkOpenActions.ts)

Go は素材欄からの修正の取り消しを、本文リンクと同じ経路にした。開いているタブはパスで探し、フロントマターを戻す。開いていなければディスクから読み、直した直後と同じときだけ、読んだ版のハッシュを照合して書き戻す。書き込みに失敗したときは「戻したリンクを保存できませんでした」と通知する。本文リンクの取り消しで閉じたタブに書く場合も、同じ通知に揃えた（以前は「そのファイルが変わっています」と出していた）。

MyGo Tester の4条件で、複数ドロップの保存後のファイルを使い、次を確かめた。素材欄の `汐見` から「リンクを「人物/汐見」に直して開く」を選ぶと、`"[[汐見]]"` だけが `"[[人物/汐見]]"` に変わって保存され、人物ノートが開く。続けて原稿のタブを閉じ、通知の「元に戻す」を押す。

- 閉じたまま：ファイルは修正前のバイト列に戻り、「リンクを「汐見」に戻しました」と出た。
- 外部変更：タブを閉じた後にファイルへ1行足すと、書き換えずに「リンクを戻しませんでした（そのファイルが変わっています）」と出た。足した内容はそのまま残った。
- 書き込みの失敗：別のハンドル（削除の共有なし）でファイルを開いたままにすると、「戻したリンクを保存できませんでした」と出て、修正後のバイト列が残った。
- 開き直したタブ：閉じた原稿を開き直してから押すと、新しいタブのフロントマターが戻った。保存後のバイト列は修正前と一致した。

どの場合もノートのファイルは変わらなかった。固定版の TS では、閉じたタブの取り消しがハッシュ付きで書くこと、外部変更では書かないこと、書き込みが失敗しても「戻しました」と出すことを実行して確かめた。 [Go（縦書き、閉じたタブから戻した後）](dist/writing-panels/go-binder-material-closed-undo-standard-vertical.png) · [同（横書き）](dist/writing-panels/go-binder-material-closed-undo-narrow-horizontal.png)

#### コードだけで確認した経路

- Tauri の Ctrl/⌘ を押したままのドラッグ（押した行を選択に足して運ぶ）と、ドラッグの開始で選択を運ぶ内容に置き換える処理。Go は MyGo Tester の修飾キーがポインター操作に乗らないため、運ぶ内容の決め方を単体テストで確かめた。
- Tauri の表示順の作り方（`collectFilePathsInDisplayOrder` と、星の絞り込み中は資料を除く処理）。
- Tauri で閉じたタブを開き直してから「元に戻す」を押す経路。id が変わるため、開いている新しいタブがあってもファイルを直接書く。
- 隔離 Tauri では、ツリーの複数選択とドロップ、閉じたタブからの取り消しは操作していない。

#### 残る違い

- リンクの上の Ctrl/⌘ 付きクリックは、Tauri では段落の選択になって開かない。Go は開く（前回からの折衷）。
- 閉じたタブへの書き戻しが失敗したとき、Tauri は「戻しました」と出し、Go は「戻したリンクを保存できませんでした」と出す。
- 閉じて開き直したタブがある場合、Tauri はファイルを直接書き、開いているタブには外部変更として届く。Go は開いているタブのフロントマターを戻す。
- 複数のファイルを運ぶドラッグは、Go ではツリー・素材の見出しへの移動を受け付けない。Tauri は複数をまとめて移動する。複数の移動は後続。
- 足せるノートが1件もないとき、Tauri の素材欄はドロップを受け付けて何も書かない。Go は強調せず受け付けない。
- Go の画像・PDF の資料の行は Ctrl/⌘ で選べるが、ドラッグはできない。
- 投稿・アイデア、校正、プラグイン、コルクボード、Canvas、旧 snapshots の移行、日付・日時の選択欄は後続。

#### 回帰とビルド

`go test -count=1 ./...` は全パッケージで通った。追加した操作テストは4条件で通り、ツリーの既存のクリック・ドラッグ・改名・移動のテストも通った。変更した Go ファイルは LF で、CR と U+FEFF の文字そのものがないことを確かめた。BOM のテスト文字列は `\uFEFF` のエスケープで書いた。Windows amd64 の `dist/ThenNative-writing.exe`（SHA-256 `096de5e8…6eed`）を更新し、macOS arm64 と Linux amd64 のクロスビルドも通った。C: の空きはビルドと全テストの直後に一時的に 1.7 GB まで下がり、作業終了時には開始時と同じ 3.8 GB に戻った（Go のビルドキャッシュは 2.9 GB）。 [Windows amd64](dist/ThenNative-writing.exe) · [macOS arm64](dist/then-native-writing-darwin-arm64) · [Linux amd64](dist/then-native-writing-linux-amd64)

### 段階3の続き 作品全体の置換のコメント行（`6b8766b`、2026年11月28日）

`23c39a0` で Tauri は、作品全体の置換と文書内の全件置換を、検索で数えた一致と同じ集合に揃えた。コメント行を除く設定では、検索も置換も本文全体に正規表現をかけ、除外範囲に触れる一致だけを外す。置換文字列の `` $` `` と `$'` は、除いたコメント行も含む本文全体で展開する。CRLF・CR の原稿でもコメント行を正しく判定し（`findCommentLineRanges`）、検索に使った本文の版と違う原稿は件数が同じでも置換しない。一致がなければ確認を出さずに「置換できる一致がありません」。

Go は以前から LF に揃えた本文でコメント行を判定し、確認に出した一致だけを置換していたため、0f39abe で見えた「確認8件・完了9件」（CRLF 原稿の HTML コメント内の一致も消える）の差は、`6b8766b` の Tauri 側の修正で解消した。一方、Go の置換文字列の `` $` ``・`$'` はコメント行で区切った区間の中で展開しており、文書内の全件置換も区間ごとに一致を探していた。これを Tauri に合わせ、どちらも検索と同じ一致の集合を本文全体の文脈で置換するようにした。 [Go の変更](internal/document/search.go)

Tauri の `scripts/test-search-sidebar-regex.mjs` と `scripts/test-project-search-actions.mjs` のケースのうち、Go の正規表現（RE2）で書けるものを Go のテストに移し、期待値は `6b8766b` の `textSearch.ts`・`editorFindReplace.ts` を esbuild でまとめて実行して求めた。コメント行に接する一致の除外、`^…$`・`$` の一致、全体の文脈での `` $` ``・`$'`、番号・名前付きのグループと `$0`・`$12`・`$99` などの扱い、BOM・フロントマター付きの LF・CRLF 原稿での空文字と `$2$<first>$$` への置換（表示上限 1 件でも4件すべて）、混在改行の原稿で置換範囲外の改行を保つこと、検索後に外部で書き換えられた原稿を置換しないことが一致した。後読み・先読みを使うケース（`(?<=…)`、`(?=…)`、`(?!…)`）は Go の正規表現ではエラーになるため移していない。Tauri のスクリプト自体も `6b8766b` の取り出しで実行し、通った。CR だけの改行の原稿では、Tauri はフロントマターを認識せずにフロントマターの `title: Harbor` も置換し5件になる（Go はフロントマターとして保つ）。 [Go のテスト](internal/document/search_replace_6b8766b_test.go)

UI では、Go の「Nファイル・M件を置換」は一致が0件のとき押せないため、Tauri の「置換できる一致がありません」の通知は出る場面がない。この作業で Tauri の撮影はしていない。

## 0f39abe で測った比較結果

以下の節は `0f39abe75d3478dd9078660784038756f6ec6cba` で測った記録で、そのまま残す。`0f39abe..6b8766b` で変わったファイルに関わる節には、冒頭に「最新 main で再確認が要る」と記した。それ以外の節の比較 PNG は撮り直さずに参照する。

### 初回実装の比較表

Windows版の試用ビルドは [ThenNative-writing.exe](dist/ThenNative-writing.exe)。現行版ではトップバーのファイルメニューで「ファイルを開く」を選び、比較に使う原稿の複製を開く。本文で「にほん」を「日本」に変換して確定し、縦横を切り替えて Ctrl+Z で取り消す。横書きで追記し、ファイルメニューの「保存」を選ぶ。閉じて開き直し、本文と原稿ファイルを確認する。Go側の試料と期待する保存バイト列は [執筆画面の往復テスト](app_test.go) に固定した。

| 項目 | 現行版の参照箇所 | Go版で確認した範囲 | 実機比較 |
| --- | --- | --- | --- |
| トップバー・タブ・ステータスバー | [ファイルメニュー](../then/src/components/layout/TopbarFileMenu.tsx)・[縦横切替](../then/src/components/layout/TopbarActions.tsx)・[ステータスバー](../then/src/components/status/StatusBar.tsx) | 標準幅のライト100%と狭幅のダーク125%で、画面の入口、縦横切替、タブ追加・切替時の選択保持を自動確認 | 同一条件の比較画像は未取得 |
| 選択・変換・Undo | [本文エディタ](../then/src/VerticalTextEditor.tsx) | 縦書きで変換の取消と確定、縦横切替をまたぐUndo、横書きでの確定、両方向の候補座標を自動確認 | Microsoft IMEの候補・予測・再変換は未確認 |
| 手動保存・再読込 | [フロントマター処理](../then/src/utils/frontmatter.ts) | UTF-8 BOM、CRLF、未知のフロントマター項目を含む原稿の本文と保存バイト列を確認 | 現行版 → Go版 → 現行版の対話操作は未確認 |
| 本文と執筆サポートの設定 | [本文設定](../then/src/components/dialogs/BodySettings.tsx)・[執筆サポート設定](../then/src/components/dialogs/WritingSettings.tsx) | 本文フォント、サイズ、行間、方向ごとの表示幅、タイプライターの固定位置とガイド、表示行番号を実装 | フォントを揃えた字形・組版と変換中の行番号は未照合 |

#### 段階1の追加比較（2026年11月28日）

原稿は [1,000字の試料](samples/1000.txt) を `窓辺.txt` と `続き.txt` に複製し、比較画像では `窓辺.txt` を選択した。本文は MS Mincho、15 DIP、行間 1.82、表示幅 75%、タイプライター 46%、ガイドあり、行番号なし。アプリ内の表示領域を標準幅 960×680 DIP・ライト・100% と狭幅 720×520 DIP・ダーク・125% に固定し、それぞれ縦書きと横書きを撮影した。Tauri側は指定コミットと最新 `main` のフロントエンドを、既存のプレビューの IPC 代替とヘッドレス Edge で描画した。Go側は Windows 上の MyGo Tester で修正前後を撮影した。最新 `main` と修正後の Go 版では同じ順番で2タブを表示した。作品ライブラリの実データは使用していない。 [比較画像と計測値](dist/writing-comparison/)

| 項目 | 観測した差と今回の変更 | 確認結果と残った差 |
| --- | --- | --- |
| トップバーと Edit | 修正前のGo版は本文が上端から約97 DIPで始まり、Windowsでは独立した Edit メニューもあった。最新 `main` と同じ 36 DIP のトップバーと 35 DIP のタブ帯にして、本文を 71 DIP から表示する。Windows は MyGo のウィンドウボタンをトップバーに重ね、編集操作は本文の右クリックメニューとショートカットから呼び出す。 | MyGo Tester で縦横切替と、右クリックからの Undo・キー操作での Redo を確認。Windows 起動試験では独立した Edit がなく、OS のシステムメニューとウィンドウボタンが UI Automation に出ることを確認。パンくず、モード選択、集中表示など現行版の操作は残る。 |
| タブ帯 | 丸いボタンの組から、左余白 4 DIP、幅 210 DIP の区切られたタブへ変更。背景と下辺 2 DIP のアクセントで選択を表示し、未保存・保存失敗の点と閉じるボタンを分けた。 | 2タブの画像と、タブを切り替えて戻ったときの選択保持を確認。ドラッグによる並べ替えと分割ペインのタブ操作は残る。 |
| 本文面とタイプライター | ライト・ダークの本文と操作帯の色を揃えた。縦書きは上下中央の75%に字送りを配置し、横書きは両側の計64 DIPを差し引いて中央の75%を使う。固定位置は左または上から測り、Guide とキャレットのある行・列の中心を揃えた。 | 4条件の画像と、Tester で縦横の30・46・65%およびスクロール操作を確認。当時は Tauri の下部パネル操作帯 24 DIP の分だけ Go 版の本文領域が高く、横書きの固定線も約11 DIP 下にあった。段階2で Go 版にも操作帯を追加した。字形、禁則・折り返し、スクロール端の余白には差がある。 |
| ステータスバー | 高さを 26 DIP にし、左に保存状態のアイコンとラベル、右に字数を表示する。本文スクロールは下辺（縦書き）または右辺（横書き）へ移動した。 | 保存状態と選択字数の表示を Tester で確認。保存点・プラグイン等のステータス項目と、現行版の字数計算の全面互換は残る。 |
| 合成入力と原稿保存 | 既存の編集バッファと保存経路を共用する。 | `go test -count=1 ./...` で、Tester の合成入力の確定・取消、候補座標、縦横切替をまたぐ選択と Undo、タブ切替、BOM・CRLF・未知のフロントマター項目を保った保存と再読込を確認。 |
| Windows ネイティブ動作 | 試用ビルドへ原稿のコピーを引数で渡して起動した。 | ウィンドウの応答、アクセシビリティツリー、本文のフォーカスと保存状態を確認。Windows の入力操作が `GetCursorPos` のアクセス拒否で止まり、ネイティブファイルダイアログ、Microsoft IME の実候補・予測・再変換、両アプリ間での対話による往復保存は未確認。 |

画面設定とタブは起動中に保持する。作品の保存形式、タブの再起動後の復元、PDF・プラグインの試作比較、長文性能の基準値の採取は後続の検証に残る。

### 段階2の着手　原稿内の検索・置換（2026年11月28日）

**最新 main で再確認が要る。** `textSearch.ts` と `editorFindReplace.ts` が `23c39a0` で変わった。Go 側の置換は [6b8766b の節](#段階3の続き-作品全体の置換のコメント行6b8766b2026年11月28日) で揃えた。

初回実装では、アクティブなタブの本文を大文字小文字を区別して検索し、現在位置と総件数を表示した。その後、浮動パネルと Ctrl/⌘+F を指定コミットの挙動に合わせた。 [現在の使い方](README.md#検索置換) · [パネルの比較結果](#執筆画面のパネル)

| 項目 | Go版で確認した範囲 |
| --- | --- |
| 検索と移動 | Windows の MyGo Tester で日本語・絵文字、空の検索語、一致なし、前後の折り返し、タブ切替時の再検索を確認。縦横それぞれで画面外の一致へ移動し、タイプライターのオン・オフと有効時の固定位置を確認。 |
| 置換と Undo | 空欄への一件置換と、複数箇所のすべて置換を確認。検索操作で本文と履歴が変わらず、すべて置換は1回の Undo で本文と選択が復元されることを確認。 |
| 保存と再読込 | Tester で縦横を切り替えて置換、Undo、Redo を実行。Redo 後の本文を既存の保存経路で書き出し、UTF-8 BOM・CRLF・未知のフロントマター項目を含むファイルのバイト列と再読込した本文を照合。 |

Tauri 版の検索バーは既定で英字の大文字と小文字を区別せず、コメント行を対象に含める切替も備える。両版での検索結果と操作の対話比較は今後の検証に残る。 [Tauri 版の原稿内検索](../then/src/search/editorFindReplace.ts) · [Go 版のテスト](search_test.go)

### 段階2の続き 原稿内の見出しアウトライン（2026年11月28日）

**最新 main で再確認が要る。** `documentAst.ts` が変わった。変更はコメント行の範囲を求める `findCommentLineRanges` の改行判定だけで、見出しの判定と区間字数の関数は同じ（コード確認）。

左下のパネル一覧の「ファイル・見出し」または Ctrl/⌘+Shift+O から、アクティブなタブの見出しを開く。クリックまたは ↑・↓ と Enter で見出し行へ移動し、本文にフォーカスを戻す。パネルを開いたまま本文を編集できる。 [使い方](README.md#見出しアウトライン)

| 項目 | 確認した範囲 |
| --- | --- |
| 見出し判定と階層 | Tauri の文書 AST に同じ試料を渡し、行頭の `#` 1〜6 個、タイトルの末尾に付く閉じ記号、レベルを飛ばした場合の親子関係、同名見出しの行番号を照合。閉じたバッククォート・チルダのコードフェンスと HTML コメント内の見出しを除外する。閉じていないフェンスは Tauri と同様に通常の本文として扱う。 |
| 移動と表示 | Windows の MyGo Tester で一覧を開き、縦書きで画面外の同名見出しの一方をクリック。横書きに切り替え、もう一方にキーで移動する。両方向で本文フォーカス、行頭のキャレット、表示範囲への移動、タイプライター有効時の 46% 固定位置を確認。長い一覧で End を押して最後の項目までスクロールすることを確認。 |
| 編集とタブ | 追加・改名・削除、Undo・Redo、見出しのあるタブとないタブへの切替を Tester で確認。開閉・移動で本文と保存状態が変わらず、移動を挟んで1回の Undo・Redo で編集が戻ることを確認。 |
| 回帰確認 | 一覧表示中の検索、検索・置換と縦横切替、BOM・CRLF・未知のフロントマター項目を保持した保存と再読込を確認。 |

Tauri の `main`（`0f39abe75d3478dd9078660784038756f6ec6cba`）では、ファイル・見出しパネルの行から本文にフォーカスを戻し、行頭を表示する。子見出しの折りたたみ、区間の字数表示、ドラッグによる節の移動も備える。作業ツリーの浮動一覧には Ctrl/⌘+Shift+O の入口がある。Go 版は同じショートカットで見出し一覧を開き、移動先の原文を開いて `#` の直前にキャレットを置く。初回実装では右側に固定していた一覧を、後述の浮動パネルへ載せ替えた。判定の比較はソースと文書 AST を用いた。 [Tauri の文書 AST](../then/src/editor/ast/documentAst.ts) · [ファイル・見出しパネル](../then/src/components/layout/WorkspaceSidebar.tsx) · [本文の移動処理](../then/src/VerticalTextEditor.tsx) · [浮動一覧](../then/src/components/navigation/FloatingOutline.tsx) · [Go 版のテスト](outline_test.go)

### 段階2の続き 本文組版と原稿用紙（2026年11月29日）

比較基準は Tauri の `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95`。固定版の TS・CSS を読み、Go テストと `.tmp/typesetting/` の縦横の PNG で、ルビ、太字、欧文・半角空白の字幅、箇条書きのぶら下げ、コメント、コード、青空文庫の注記、揃え、改行記号、現在行、会話文の色、表、画像プレビュー、原稿用紙を確認した。画像読み込みはローカルと HTTP/HTTPS に対応する。書式設定は Tauri と同じキーで保存・復元する。文字数は空白・コードの設定を含む8通りを固定版の TS と実行照合した。

Go は原稿用紙の記法内にある欧文もマスにそろえる。Tauri の設定項目との全件照合は今後行う。縦中横・コメントと表の続きはそれぞれ後の節に記録した。

縦書きの横倒し字形は、ラスタライズ後の90度回転で画素境界をまたぐと再補間され、細い線がにじんでいた。字送りの計算はそのままに、回転後の位置をデバイスピクセルに丸めた。Windows Tester で100%・125%・150%の画素を照合し、`.tmp/typesetting/` と `.tmp/typesetting-sharp/` の同じ縦書き試料の PNG を比べた。

### 改ページ記法（2026年12月12日）

固定版のエディタと書き出しは、青空文庫の `［＃改ページ］` でページを分割しない。Go 版では、独立した行の `[(pb)]` と `［＃改ページ］` を構造として解析する。ページ表示では記法の行に本文の行数を割り当てず、スクロール表示では区切り線を描く。カーソルで原文の記法を編集できる。

書き出しでは次の本文ブロックに改ページを付け、連続命令をまとめる。ファイル境界の命令はそのファイルの開始条件にまとめ、奇数・偶数の指定を優先する。先頭と末尾には空白ページを足さず、目次のリンクは改ページ後の見出しに付ける。Vivliostyle は段組の外側でページを切り替え、DOCX は段落の `pageBreakBefore` と既存のセクション開始条件を使う。

編集画面の縦書き・横書きの PNG と、Windows WebView2 で生成した縦書き1段・横書き2段の PDF を `.tmp/page-break-20261212/` で確認した。どちらも目次1ページと本文3ページ。WebView2 の実機テストは、`THEN_VERIFY_LIVE_PDF=1` と `THEN_VERIFY_LIVE_PDF=horizontal` で `go test -run '^TestLiveVivliostyleForcedPageBreaks$' .` を別々に実行する。

Microsoft Word 16.0.18827 で、縦書き・横書き、見開きオン・オフ、ファイル境界の奇偶調整が必要・不要の8通りを確認した。目次全体とページ番号を更新し、4件ずつの目次の番号を見出しのページ番号と Word が出力した PDF のノンブルに照合した。全件一致した。本文の番号は奇偶調整が不要な場合に 1・2・3・4、必要な場合に 1・3・4・6 となり、本文中の空白は奇偶調整に必要な2ページだけだった。

目次直後の物理2ページ目には全8通りで空白が入り、見開きオフの推定より1ページ多かった。改ページ記法とファイル単位の開始指定がない1ファイルの対照文書でも再現し、見開きオフで本文の開始番号を2に変えると縦横とも空白が消えた。Word のログ、検証用 DOCX、Word が出力した PDF、確認用 PNG は `.tmp/word-page-break-20261212/`。

その後、固定版と同様に DOCX が常に有効にしていた `w:mirrorMargins` を、見開きオンの場合だけ出力するよう修正した。Word は見開きオフでも `w:evenAndOddHeaders` が有効だと再び空白を入れるため、前付けがある片面文書では `PAGE` を参照する条件付きフィールドで奇偶別の柱と内側・外側のノンブルを切り替える。

修正後に Word 16.0.18827 で縦書き・横書きの見開き設定と本文の奇偶調整を組み合わせた8通り、奇偶別の柱・ノンブルを使う4通り、複数ページの目次を持つ2通りを確認した。更新後のすべての目次項目が見出しのページ番号と PDF のノンブルに一致した。見開きオフでは目次の次のページから本文が1ページで始まり、本文の空白は奇数・偶数ページ開始に必要な箇所にだけ入った。Word のログ、PDF、確認用 PNG は `.tmp/word-facing-fix-20261212/`。

### 段階2の続き 編集画面のページ表示（2026年11月29日）

固定版の `syncPageMetrics`、`editor/pageBreaks.ts`、`styles/app/base.css` と設定画面を参照した。用紙と版面の寸法、用紙の枠と影、右下のページ番号、横・縦の送り、原稿用紙の全行の升目を実装した。設定は `editorDisplayMode` と `pageFlowDirection` で保存する。Go では連続した表示行の座標からページ範囲を割り出し、描画・クリック・IME の座標を合わせる。ページ表示中の「ページ境界を表示」は無効になる。

Go テストで表示行の収まり、ボタン、ホイール、PageDown、ページ内のクリック、編集時の追従、別ページの IME 範囲が不可視になること、設定保存を確認した。`.tmp/typesetting-paged/` の縦横の PNG で初頁と最終頁の升目を確認した。Tauri のボタンは滑らかにスクロールし、Go はページ単位で即時に切り替える。用紙の割り付けは各版の行送りに依存するため、同じ原稿でも折り返しや改ページに差が残り得る。Tauri の実機画面との照合は次の節目で行う。

### 段階2の続き Markdown 表の編集（2026年11月29日）

固定版 `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95` のコードで、表全体で共有する列幅、セル内の折り返し、非表示の区切り行、空セルの入力先、Ctrl/⌘+P からの挿入と列揃えを確認した。挿入は1〜10列・1〜20データ行で、前後を空行で区切り、最初の見出しを選択する。列揃えは対象列の区切り記号だけを書き換える。 [表の解析](.tmp/tauri-6b8766b-read/src/editor/markdownTables.ts) · [表の装飾と空セル](.tmp/tauri-6b8766b-read/src/VerticalTextEditor.tsx) · [表の CSS](.tmp/tauri-6b8766b-read/src/styles/app/base.css) · [コマンド](.tmp/tauri-6b8766b-read/src/paletteCommands.ts)

Windows の MyGo Tester で、各文字のヒットテストとキャレットへの逆引き、折り返しをまたぐドラッグ選択、空セルへの直接入力、日本語の未確定入力・キャンセル・確定と Undo・Redo、列数の足りない行への入力を確認した。ショートカットから挿入・列揃えを実行し、編集履歴を確認した。縦書き・横書きの連続表示とページ表示で、本文の行頭と表の起点、折り返し部分の罫線、選択とキャレットを PNG で目視した。 [組版・入力テスト](internal/editor/typesetting_table_windows_test.go) · [操作テスト](table_palette_windows_test.go) · [確認画像](dist/writing-comparison/markdown-table-20261129)

Tauri の折り返しはブラウザーの CSS グリッドと字幅に従う。Go はネイティブの字幅・禁則・本文行送りを使うため、折り返し箇所とセルのブロック方向の余白に差が残る。Go のコマンドパレットは表の操作を収録している。Tauri の実機画面との比較と、OS の日本語 IME による候補表示の確認は次の節目で行う。

`go test -count=1 ./...` が通り、Windows x64、macOS arm64、Linux amd64 の順にビルドして `dist/` の執筆版を更新した。

### 段階2の続き 縦中横とコメントの折り畳み（2026年11月29日）

固定版 `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95` の縦中横は、テキスト・絵文字表示用の異体字セレクター（U+FE0E、U+FE0F）を除いて4コードポイントまでを横組みにする。数字だけの組は `fwid`、感嘆符・疑問符だけの組は通常字形で 0.975 em の下寄せ、その他は `tnum` を使う。Go の縦書きにも同じ指定を入れ、1 em に収まるよう横方向を縮める。OpenType の字形は書体の対応状況に依存する。Tauri の通常表示では縦中横の前後に余白が付き、Go では常に1セルに収める。Tauri は横書きの記法内にも字形指定が効く。Go の横書きは本文と同じ字形で描く。 [固定版の装飾と折り畳み](.tmp/tauri-6b8766b-read/src/VerticalTextEditor.tsx) · [固定版の CSS](.tmp/tauri-6b8766b-read/src/styles/app/base.css)

両版とも、折り畳み中にキャレットが入った連続コメント行を、記法が混在していても一緒に開く。折り畳みを有効にした時点でキャレットがコメント内にあれば、直後の表示行頭へ移す。文末のまとまりでは直前の表示行末へ移す。

Go のテストでコメント範囲の分割・復元、コードブロック内の `//`、縦横の表示切替とキャレット移動、縦中横の字形指定と1セルの送りを確認した。数字・約物・英字と、開いたコメントのまとまりを Windows Tester の PNG で確認した。Tauri との実機画面の照合は次の節目で行う。 [縦中横](.tmp/typesetting-tcy-comments-20261129/go-tcy-glyphs-vertical.png) · [コメントの縦書き](.tmp/typesetting-tcy-comments-20261129/go-comment-group-vertical.png) · [横書き](.tmp/typesetting-tcy-comments-20261129/go-comment-group-horizontal.png)

#### 折り畳んだコメントをまたぐ行結合とスクロール補正

固定版の `handleFoldedCommentJoin` と表示切替の処理をコードで照合した。本文行頭の Backspace と本文行末の Delete は、隣に連続する折り畳みコメントがあるとき、後ろの本文行を前の本文行の末尾に移す。コメントは結合行の後ろに残り、キャレットは結合位置に置く。結合先が文書端を越える場合は打鍵だけ消費する。Go のテストでは混在するコメント、空行、文書端、通常の削除、Undo・Redo を確認した。 [Go の入力テスト](internal/editor/comments_test.go) · [固定版の編集処理](.tmp/tauri-6b8766b-read/src/VerticalTextEditor.tsx)

連続表示の切替はスクロール可能な範囲でキャレットの座標を補正する。Tauri は縦横両軸の差分を反映し、Go はエディタがスクロールする行送り方向を補正する。ページ表示は表示ページの先頭の原文位置を基準に再ページ割り当てし、その行を畳む場合は直後、文末では直前の本文行を使う。Go の縦横のテストで、画面外のキャレットを追わないことと、ページ表示でキャレットと別のページを見たまま切り替えられることを確認した。連続表示の PNG では、キャレットがコメントから本文に移っても行送り方向の画面位置が保たれることを確認した。Tauri の実機画面との照合は次の節目で行う。 [Go の表示テスト](internal/editor/typesetting_options_windows_test.go) · [縦書きの切替前](.tmp/typesetting-comment-fold-20261129/go-comment-scroll-vertical-before.png) · [切替後](.tmp/typesetting-comment-fold-20261129/go-comment-scroll-vertical-folded.png) · [横書きの切替前](.tmp/typesetting-comment-fold-20261129/go-comment-scroll-horizontal-before.png) · [切替後](.tmp/typesetting-comment-fold-20261129/go-comment-scroll-horizontal-folded.png)

### 段階2の続き 本文中の見出し組版（2026年11月28日）

**最新 main で再確認が要る。** 参照している `documentAst.ts` が変わった。変更は `findCommentLineRanges` だけで、組版に使う関数は同じ（コード確認）。

隣の Tauri 版 0.7.0 の作業ツリー（HEAD `5369bea50011fc2830bf6f3a7f4923e1e3f8c494`）のソースと、既存プレビュービルドをヘッドレス Edge で確認した。本文 15 px の連続表示で、H1〜H6 の計算済み文字サイズは 23.25、20.70、18.30、16.80、15.90、15.00 px。太さは 700、行高は見出しの文字サイズの 1.45 倍だった。長い H1 は縦書きで右から左の列へ、横書きで上から下の行へ、字送りの始まりを揃えて折り返した。 [本文の装飾](../then/src/VerticalTextEditor.tsx) · [見出しのスタイル](../then/src/styles/app/base.css)

キャレットが見出しに入ると行頭の `#` と空白を含む原文が現れる。離れるとその記号と空白が隠れ、題が行頭に詰まる。見出しのサイズと太さは両状態で共通で、末尾の閉じ記号は見えたまま。コードと HTML コメント内の `#` に見出しのスタイルは付かなかった。Go 版はアウトラインと本文で見出しの判定を共用し、表示した組版から原文の位置を求める。 [文書 AST](../then/src/editor/ast/documentAst.ts) · [Go 版の判定](internal/notation/heading.go) · [Go 版の組版](internal/vertical/layout.go)

| 項目 | Windows の MyGo Tester で確認した範囲 |
| --- | --- |
| 縦書き・横書きの描画 | H1〜H6 と折り返した H1 を描画。続きの列・行で文字が描かれ、座標が縦横それぞれの書字方向に並ぶことを確認。閉じたコードフェンスと HTML コメント内の `#` が本文サイズで描かれることを確認。 |
| 原文の座標と編集操作 | 題の先頭と折り返しの途中をクリックして、行頭記号が現れた後もキャレットがクリック先に対応する原文位置を指すことを確認。見出しを含む選択範囲のコピーを原文と照合。アウトラインから移動・改名し、Undo・Redo 後の本文組版と一覧を両方向で確認。タイプライターの固定位置は既存のアウトライン移動テストでも照合。 |
| 検索・置換と保存 | H2 と H3 の題を検索・置換し、縦横切替、Undo での選択復元、Redo を確認。保存・再読込で UTF-8 BOM、CRLF、未知のフロントマター項目を含む原稿のバイト列と本文を照合。 |

Go 版は本文フォントと本文色を使う。Tauri 版には見出し用のフォントとテーマ色があり、欧文の字幅、約物、禁則などの組み方が異なるため、折り返し位置や字形には表示差が残る。Tauri 版は本文で `#` だけの行も見出しに組む。Go 版では既存のアウトラインに合わせて、題のある見出しを組版の対象にしている。コードやコメントの色とコメントの折りたたみは現行 Tauri 版の表示と差がある。引用・リスト・表の組版は後続で扱う。 [描画と原文位置のテスト](internal/editor/heading_windows_test.go) · [一覧からの改名テスト](outline_test.go) · [検索・置換と保存のテスト](search_test.go)

#### 執筆画面のパネル

**最新 main で再確認が要る。** 浮動検索と Ctrl/⌘+F の置換が使う `textSearch.ts`・`editorFindReplace.ts` が変わった。パネルの構成と寸法に関わる `FloatingPanels.tsx`・`floatingPanelState.ts` は変わっていない。

隣の Tauri リポジトリで `main` が `0f39abe75d3478dd9078660784038756f6ec6cba` を指すことを確認し、作業ツリーの HEAD `5369bea5` と区別して比較した。Tauri 0.7.0 開発版では、下部ランチャーが「ファイル・見出し」と「検索」の浮動パネルを開く。「ファイル・見出し」にはファイルツリーと「この文書の見出し」の切替があり、「検索」では文書・作品・ライブラリから範囲を選べる。Ctrl/⌘+F は編集中のファイルの検索・置換ポップオーバーを開く。 [Tauri の執筆画面](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/App.tsx) · [パネルとランチャー](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/FloatingPanels.tsx) · [状態管理](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/floatingPanelState.ts) · [パネルのスタイル](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/styles/app/floatingPanels.css)

指定コミット `0f39abe75d3478dd9078660784038756f6ec6cba` のビルド済みフロントエンドを、試料用の IPC 応答を返すヘッドレス Edge で操作した。Go 版は Windows の MyGo Tester で操作した。両版で、同じ BOM・CRLF・フロントマターを含む「海辺の記録.md」を開き、960 × 680 DIP・ライト・100%の縦書きと、540 × 520 DIP・ダーク・125%の横書きで撮影した。540 DIP は Tauri のネイティブウィンドウの最小幅720 DIPを下回るため、Edge での狭幅表示の計測。

Go 版では 24 DIP の下部操作帯を常設し、左端のパネル一覧から「ファイル・見出し」と「検索」を開く。ランチャーは Tauri の実測に合わせ、最大幅 364 DIP、1項目 112 × 57 DIP のアイコン付きタイルで表示する。最小化したパネルは同じ操作帯で復元する。両パネルとファイル内検索ポップオーバーは本文領域に重ねて表示する。 [Go 版の執筆画面](app.go) · [パネル実装](panels.go) · [段階3のファイルツリーの比較](#段階3の着手-作品のファイルツリー)

| 項目 | Windows の MyGo Tester で確認した範囲 | Tauri 版との差 |
| --- | --- | --- |
| ランチャーと操作帯 | 両パネルを開いて重ね、露出した部分を押して前面化。タイトルをドラッグして移動し、端から 12 DIP 以内で離すと端に揃う。リサイズ、最小化・復元、一括操作、閉じる操作を確認。 | Go 版は執筆用の2パネルを起動中に保持する。Tauri 版には追加のランチャー項目、最小化・復元のアニメーション、再起動後の配置復元がある。 |
| 画面寸法と本文の状態 | 960 × 680 DIP で「ファイル・見出し」は左上 (16, 87)、360 × 500 DIP、「検索」は (524, 95)、420 × 530 DIP と一致。標準幅・狭幅それぞれの縦書き・横書きで、両パネルの開閉・最小化・復元前後の組版領域、選択、スクロール、Undo 履歴を照合。 | 540 × 520 DIP では Go の見出し・検索は幅240・252 DIP、Tauri は幅360・420 DIPで重なる。本文の字形・字送り・折り返し、UI のフォント・アイコンにも差がある。 |
| この文書の見出し | 行の高さ25 DIP、深さ1段あたりの字下げ16 DIP。試料の区間字数は本文順に42・50・50・47・65。朝の港を折りたたむと潮の満ち引きだけが隠れた。潮の満ち引きに移動すると本文にフォーカスし、見出しと親2行が強調された。改名で区間字数が50から51に変わり、Undo・Redo とタブ切替で一覧が更新された。 | Tauri 版には空白・コードを含める字数設定と、節のドラッグ移動がある。Go 版は既定の字数計算を固定し、未保存のタブにも区間字数を出す。 |
| 浮動検索 | `Harbor` は既定で3件、`Aa` で1件、さらに `//` を有効にすると3件。`(Har)(bor)` で15行1列・16行4列・18行1列に一致し、見出し名・抜粋の強調・全件置換ボタンを確認。`$2$1` で対象の3件が `borHar` に変わった。結果クリックで本文を選択してフォーカスが戻る。 | この段階では文書範囲を比較した。Go の正規表現は標準ライブラリの構文を使う。入力例は下表。 [段階3の作品範囲](#段階3の続き-作品内検索) |
| Ctrl/⌘+F | 右・上の余白各14 DIP、幅452 DIP、高さ70 DIP、置換欄を開くと116 DIP。上段は検索欄・件数・↑・↓・`//`・≡、下段左は×。空欄での起動、単一行の選択「灯台」の取り込みと `1/3`、検索欄へのフォーカス、置換欄の開閉を確認。コメント設定を浮動検索と共有する。 | Go はポップオーバー内のボタンにフォーカスがある状態でも Esc で閉じ、F3・Shift+F3 でも一致へ移動できる。Tauri の検索欄にはブラウザの検索入力の消去ボタンがある。 |
| 保存と編集履歴 | MyGo Tester で浮動検索の正規表現置換を1回の Undo・Redo で往復。置換後の保存バイト列で UTF-8 BOM・CRLF・未知のフロントマター項目を照合。既存の文字列置換テストでも保存と再読み込みを確認。 | Tauri は自動保存を使用し、Go は保存操作でファイルに書き込む。 |

| 検索語と条件 | Tauri の実測 | Go の実測 |
| --- | --- | --- |
| `(?<=bor)Har`。3件を `borHar` に置換した後、コメントを含めて検索 | 3件 | 正規表現エラー、置換不可 |
| `(harbor) \1`。置換後の本文で大文字小文字を区別せず検索 | `harbor HARBOR` の1件 | 正規表現エラー、置換不可 |
| `[` | 正規表現エラー、置換不可 | 正規表現エラー、置換不可 |
| 本文 `a` を `a*` で検索し、`X` に置換 | 一致2件。末尾の空一致を含み `XX` | 一致1件。直前の一致に接する空一致を除き `X` |

比較画像は [README の画像一覧](README.md#下部ランチャーと浮動パネル) を参照。Windows の MyGo Tester では標準幅と狭幅で、縦書きと横書きの計4条件を同じ操作列で検証した。 [パネル操作と正規表現置換の保存](panels_windows_test.go) · [検索と保存のテスト](search_test.go) · [改名と履歴のテスト](outline_test.go) · [正規表現のテスト](internal/document/search_test.go)

### 段階3の着手 作品のファイルツリー

Tauri 0.7.0 開発版の比較元は `0f39abe75d3478dd9078660784038756f6ec6cba`。指定コミットのフロントエンドを、同じ試料の IPC 応答を返すヘッドレス Edge で操作した。Go は Windows の MyGo Tester で、フォルダー選択の応答に実ディレクトリを渡し、一覧取得と原稿読み込みを実行した。両版とも本文は MS Mincho・15 DIP、タイプライターはオフ。960 × 680 DIP・ライト・100% と 540 × 520 DIP・ダーク・125% でそれぞれ縦書きと横書きを撮影した。540 DIP は Tauri のネイティブウィンドウの最小幅720 DIPを下回る。 [各条件の比較 PNG](README.md#作品のファイルツリー)

試料「海辺の試料作品」は、BOM・CRLF・フロントマター付きの「海辺の記録.md」と、2階層下にある同名の別原稿を含む。ルートと `10-本文` に保存順を持たせ、未指定の行、空フォルダー、大文字の `.TXT` も用意した。比較では Tauri のファイル行内の見出しを閉じ、ファイル行の強調を確認した。 [Go の試料と操作テスト](project_tree_windows_test.go) · [Tauri の一覧表示](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/WorkspaceSidebar.tsx)

| 項目 | 両版の実測と Go 版での確認 |
| --- | --- |
| 表示順と階層 | ルートの「海辺の記録.md」「10-本文」が保存順で先頭に来た。「10-本文」内は「02-岬.md」が「01-前半」より先に来た。指定のないルート項目はフォルダー「20-空き」、「00-序章」の順。ファイル・フォルダー行は28 DIP、階層ごとの字下げは14 DIP、フォルダー行の上余白は4 DIP。標準幅で8行の上端は両版とも Y=195、227、255、287、315、343、375、403 DIP。 |
| パネルと切替 | 左下のパネル一覧から開き、パネル上部で「ファイルツリー」と「この文書の見出し」を切り替えた。標準幅のファイル・見出しは両版で (16, 87)・360 × 500 DIP、検索は (524, 95)・420 × 530 DIP。親フォルダーとその子フォルダーを個別に閉じ、再び展開できた。 |
| 選択中の原稿とタブ | 同名の別原稿が別タブで開き、本文へのフォーカスと選択行の背景・左端2 DIPの線を確認。元の行を押すと既存タブを再選択した。Go 版ではタブのショートカットとツリーの両方で戻り、選択範囲とスクロール位置の保持、Undo・Redo での本文の往復を確認。 |
| 原稿と作品データ | Go 版は Tauri の `.then/project.json` の `order` を読み、素材フォルダーを `materialsFolder` から識別する。旧 `.brew/project.json` と `.then/project.json.bak` の読み込みも確認。ツリー操作の前後で原稿と作品設定をバイト単位で照合した。 |
| 回帰確認 | Windows の MyGo Tester で両幅・両方向のツリーと検索の同時表示を確認。既存テストで見出しの展開・移動・区間字数、浮動検索、Ctrl/⌘+F、置換後の Undo・Redo、BOM・CRLF・フロントマターを保つ保存を再確認。 |

狭幅のファイル・見出しは Tauri が (16, 71)・360 × 399 DIP、Go が (16, 87)・240 × 351 DIP。狭幅の検索は Tauri が (104, 71)・420 × 399 DIP でツリーに重なり、Go が (272, 95)・252 × 370 DIP で両方のパネルを操作できる。選択中の原稿行をもう一度押すと、試料では Tauri のフォーカスは行に残り、Go は本文に戻る。

Tauri のツリーには進捗・字数・ファイル行内の見出し・ライブラリへの入口・投稿欄がある。Go は作品名とフォルダー選択を表示し、見出しは上部メニューで切り替える。UI のフォント・アイコン、本文の字送りと折り返しには差がある。Go のフォルダー開閉状態は起動中の作品内で保持し、原稿一覧はフォルダーを選び直すと更新する。ファイル管理操作、ライブラリ横断検索、追加のランチャー項目は後続。 [Tauri の列挙処理](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src-tauri/src/lib.rs#L4580) · [Go の列挙処理](internal/document/project.go) · [パネルの回帰テスト](panels_windows_test.go)

### 段階3の続き 作品内検索

**最新 main で再確認が要る。** `projectAst.ts` の作品検索の結果に、置換用の `matchedDocuments` が加わった。件数・順序・抜粋の処理は同じ（コード確認）。

Tauri 0.7.0 の比較元は `0f39abe75d3478dd9078660784038756f6ec6cba`。指定コミットのビルド済みフロントエンドを試料の IPC 応答で動かすヘッドレス Edge と、Windows の MyGo Tester で操作した。両版で「海辺の試料作品」のルートにある BOM・CRLF・フロントマター付きの「海辺の記録.md」を開いた。本文は MS Mincho 15 DIP、タイプライターはオフ。960 × 680 DIP・ライト・100% と 540 × 520 DIP・ダーク・125% のそれぞれで、縦書きと横書き、ファイルツリーと検索の同時表示を確認した。540 DIP は Tauri のネイティブウィンドウの最小幅720 DIPを下回る。 [比較画像](README.md#検索置換)

| 項目 | 実測結果 |
| --- | --- |
| 範囲と件数 | `Harbor` は文書で3件、作品で8件・5ファイル。作品では大文字と小文字を区別すると4件・4ファイル、コメントも含めると7件・5ファイル。同じ設定で正規表現 `(Har)(bor)` は7件・5ファイル。`[` はエラーで結果を表示せず、該当なしは0件・0ファイルと空表示の案内が出た。 |
| 対象ファイル | 通常フォルダーと素材フォルダーの本文を検索した。ファイルツリー上の折りたたみ状態は検索範囲に影響しない。Tauri の列挙処理に従い、`.then`・`.brew` 配下と画像を除いた。フロントマターは検索しない。 |
| 順序と同名原稿 | `00-序章.txt`、`02-岬.md`、2階層下の `海辺の記録.md`、ルートの `海辺の記録.md`、素材の `取材.txt` の順で、各グループの件数は1・2・1・3・1。同名原稿は別のグループに分かれ、フルパスはグループ名と結果行のツールチップに表示される。 |
| 行・列と抜粋 | `🚢 harbor HARBOR` の一致位置は2行4列と2行11列。UTF-16 の単位で列を数える。見出し名、行・列、改行を `↵` で示す抜粋、一致部分の強調を確認した。グループ見出しは25 DIP、結果行は48 DIP。標準幅で最初の結果行の左上は両版とも (531, 299) DIP。 |
| 未保存と移動 | Tauri では未開封の同名原稿を結果から開き、`Harbor` を選択して本文にフォーカスした。そこで編集して元のタブへ戻ると、自動保存の呼び出し前に作品検索へ編集が反映された。Go でも未開封と既存の両方のタブへの移動、非アクティブな未保存タブの検索、移動元に戻ったときの選択・スクロール・Undo・Redo の保持を Tester で確認した。検索と移動で原稿ファイルは変わらなかった。 |
| 回帰 | Go の4条件で文書範囲への切替と全件置換・Undo、Ctrl/⌘+F のフォーカス、「この文書の見出し」への切替と本文への移動、ファイルツリーからの既存タブ再選択を確認した。 |

Tauri はツリー順で先頭80件を取り、その結果を日本語のファイル名順・行順・列順に並べる。Go も同じ順で処理し、表示上限を超えた一致を総件数と対象ファイル数に含める。Go の結果欄ではスクロールバーの余白が異なり、標準幅で結果行は406 DIP、Tauri は392 DIPだった。狭幅では Tauri の検索パネルがツリーに重なり、Go は横に並べるため、Go 側の抜粋が早く省略される。

Go は作品範囲で最初の検索時に未開封の原稿を読み込み、フォルダーを選び直したときや Go で保存したときに読み直す。外部で変わった原稿を古い検索結果から開いた場合は、古い位置を選択せず結果を再計算する。外部変更の監視とプロパティ条件は後続。ライブラリ横断検索は [次節](#段階3の続き-ライブラリ横断検索)。正規表現の構文とエラー詳細は前段の文書範囲と同じ差がある。 [Tauri の集計・表示順](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/editor/ast/projectAst.ts) · [Tauri の結果表示とツールチップ](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/ProjectSearchPanel.tsx) · [Go の操作テスト](project_search_windows_test.go)

### 段階3の続き 作品全体の置換

**最新 main で再確認が要る。** `projectSearchActions.ts` が変わり、下表の「確認8件・完了9件」は `6b8766b` では起きない（[6b8766b の節](#段階3の続き-作品全体の置換のコメント行6b8766b2026年11月28日)）。

比較元は Tauri 0.7.0 開発版のコミット `0f39abe75d3478dd9078660784038756f6ec6cba`。隣の作業ツリーの HEAD は `5369bea5` だった。指定コミットを別のアプリ識別子でビルドして既存の Then から設定と単一起動を分離し、Windows ネイティブ版を標準幅の縦書きで試料コピーに対して操作した。WebView2 が配信したエントリ JS の SHA-256 は Edge 比較で使った指定コミットのビルド済み JS と一致した。Edge は試料の IPC 応答を使い、Go は Windows の MyGo Tester から実ファイルへ保存した。 [Tauri の置換処理](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/projectSearchActions.ts) · [Go の操作テスト](project_replace_windows_test.go)

| 項目 | Tauri ネイティブ版と Edge プレビューの実測 | Go の実測と残った差 |
| --- | --- | --- |
| 確認と取消 | 初期状態の `Harbor` は5ファイル・8件。確定前に「プロジェクト全体を置換」、件数、検索語、置換先、保存の案内を表示。取消で原稿の内容と検索結果を保持した。Edge でも4条件で同じ件数と確認文言を確認し、保存 IPC を呼ばなかった。 | 同じ件数と確認文言。キャンセルボタンと Esc で閉じ、原稿と結果を保持した。 |
| 入力元と保存時点 | ネイティブで現在のタブと非アクティブな同名タブを編集した。正規表現 `(Har)(bor)` と大文字小文字・コメントの設定を有効にし、`$2$1` を入力した。確認時点では両タブが「未保存」で、編集はディスクに未反映。確定すると5ファイル・8件が保存され、両タブの編集を組み込んだ `borHar` と、未開封の序章の `borHar` を実ファイルで確認。両タブの表示が「保存済み」に変わり、検索結果は0件になった。Edge の捕捉では作品のツリー順に5回の保存 IPC が呼ばれた。 | 両タブの未保存編集に一致を1件ずつ追加した試料で5ファイル・9件を保存した。同名原稿はフルパスで識別し、素材と未開封原稿も保存。2タブの本文と保存表示を更新し、検索結果は0件。開いているタブは1回の Undo で置換前の未保存本文、Redo で保存済み本文に戻った。未開封原稿について Go は検索時に読んだ版を照合し、Tauri は確定後に読み込んだ版を使う。 |
| 置換先と原稿形式 | ネイティブの正規表現試料で BOM、CRLF 22個、フロントマターを保存後に照合。初期状態の `Harbor` を空文字へ置換した試行では、確認は8件、完了は9件だった。ルートの CRLF 原稿で検索結果の3件に加えて HTML コメント内の1件が消えた。 | 空文字での削除、キャプチャの展開、BOM・CRLF・フロントマターをバイト単位で確認。作品置換は確認に使った一致だけを置換する。混在改行の試料では置換箇所以外の CRLF、LF、CR を保持した。未保存編集で追加された改行は、対応する元の改行か近くの形式を使う。該当なしと正規表現エラーのときは実行できない。 |
| 競合と一部失敗 | ネイティブで別タブの原稿を確認後に外部変更し、1ファイルをスキップする通知とディスク上の外部変更を確認。別の試行で2番目の原稿を読み取り共有でロックすると「1ファイルは置換済み」と表示し、現在のタブとディスクの保存分が更新され、後続4ファイルの検索結果5件が残った。Edge でも2回目の保存 IPC を失敗させて同じ途中失敗表示を確認した。 | 外部変更された未保存の別タブと削除された未開封の素材をスキップし、残り3ファイル・6件を保存。別タブに未保存本文と失敗表示が残った。2番目の原稿をリネームできないようにした試行では最初の1ファイル・4件だけ保存し、残り3ファイルは未処理と表示した。Go はパネル内に保存件数を残し、失敗・競合のフルパスを「詳細」で表示する。 |
| 画面寸法と回帰 | Edge で標準幅・狭幅、縦書き・横書きの4条件を撮影した。本文は MS Mincho 15 DIP、タイプライターはオフ。標準幅は960 × 680 DIP・ライト・100%、狭幅は540 × 520 DIP・ダーク・125%。540 DIP は Tauri のネイティブ最小幅720 DIPを下回る。 | 標準幅の置換入力欄は両版で (535, 261)・398 × 28 DIP、実行ボタンは (535, 296)・398 × 25 DIP。確認ダイアログは全条件で幅440 DIP、高さは Tauri 約184 DIP、Go 約186 DIP。狭幅の実行ボタンは Tauri が (115, 272)・398 × 25 DIP、Go が (283, 296)・230 × 25 DIP。狭幅で Go は検索をツリーの横に表示する。4条件でファイルツリーとの同時表示、文書の検索・置換、Ctrl/⌘+F、作品検索結果からの既存・新規タブへの移動を確認した。 |

比較 PNG は設定と試料を揃え、`Harbor` を `Beacon` に置換する入力欄と、確定前の確認画面を撮影した。ライブラリ全体の置換、ファイルの作成・改名・削除・ドラッグ移動、追加のランチャー項目は後続。 [比較 PNG 一覧](README.md#作品全体の置換) · [文書保存テスト](internal/document/manuscript_test.go) · [作品検索の回帰テスト](project_search_windows_test.go)

### 段階3の続き ライブラリ横断検索

**最新 main で再確認が要る。** ライブラリ検索も `projectAst.ts` の検索関数を使う。範囲・順序・表示上限の処理は同じ（コード確認）。

比較元は Tauri 0.7.0 開発版のコミット `0f39abe75d3478dd9078660784038756f6ec6cba`。作品置換と同じく、別のアプリ識別子でビルドした Windows ネイティブ版（標準幅・縦書き。作品を開いた状態とライブラリ直下を開いた状態）と、指定コミットのビルド済みフロントエンドを試料の IPC 応答で動かす Edge プレビュー（4条件）で操作した。ネイティブ版の WebView2 が配信したエントリ JS の SHA-256 は、Edge で使った JS と一致した。Go は Windows の MyGo Tester で4条件を操作した。試料はライブラリのコピーで、`projectOrder` が山・海辺・森の3作品、直下の `港の案内.txt` と `メモ/散歩.md`、`メモ/誤配置/` に置いた作品フォルダー、森の素材フォルダー、海辺と森にある同名の `海辺の記録.md`、表示上限を確かめる `上限.txt`（海辺82行・森81行）を含む。 [Tauri のライブラリ検索](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/library/libraryData.ts) · [Go の操作テスト](library_search_windows_test.go)

| 項目 | Tauri ネイティブ版と Edge プレビューの実測 | Go の実測と残った差 |
| --- | --- | --- |
| 対象範囲と件数 | `Harbor` は作品範囲で8件・5ファイル、ライブラリで14件・10ファイル。大文字と小文字を区別すると9件・9ファイル、さらにコメントを含めると12件・10ファイル、正規表現 `(Har)(bor)` も12件・10ファイル。`[` は件数を出さずにエラーを表示し、該当なしは0件・0ファイル。誤配置の作品フォルダー、`.then`・`.brew` 配下、画像は対象外。ライブラリ直下を開くと局所範囲は「直下」で2件・2ファイル。 | すべての件数が一致。誤配置の作品フォルダーも除外した。ライブラリ外の作品では「ライブラリ」が無効になり、範囲は作品に戻る。Tauri はライブラリ外の作品を作業画面として開かないため、この状態は比べられない（[次節](#段階3の続き-ライブラリ全体の置換の確認2026年11月28日)）。 |
| 順序とグループ化 | 開いている作品のファイルを先頭に置き、ライブラリ直下、`projectOrder` の順に残りの作品が続く。作品内の順序は作品検索と同じ。グループ名は「海辺の試料作品 › 00-序章.txt」「ライブラリ直下 › 港の案内.txt」の形式。ライブラリ直下から検索すると、直下・山・海辺・森の順になる。 | 作品を開いた状態の10グループのパスと件数（1・2・1・3・1・1・1・1・2・1）が一致。同名の `海辺の記録.md` は作品ごとに別のグループになり、ツールチップでフルパスを確認できる。 |
| 表示上限 | `LimitProbe` は163件・2ファイル。作品ごとに先頭80件を取るため、160件を表示して「先頭160件を表示しています」と案内する。 | 同じ件数と案内。総件数には上限を超えた一致を含む。 |
| 別作品の結果への移動 | 森の `海辺の記録.md` の結果を押すと、移動先の作品がワークスペースとして開き、`Harbor` を選択して本文にフォーカスする。タブは移動先の1枚だけになる。結果の並びも移動先の作品が先頭になる。ネイティブ版では移動先の `.then/project.json` と `.then/project.json.bak` が書き換わった（Edge は IPC 応答のためディスクに書き込まない）。Edge では1回目のクリックで選択されず、2回目に選択された。ネイティブ版のライブラリ直下から移動した試行では、1回目で選択された。 | ツリーを移動先の作品に切り替え、新しいタブか既存のタブで一致箇所を選択する。結果の並びは移動先の作品が先頭になる。元のタブは残すため、未保存の本文が別の作品からも検索に反映され、戻ると選択・スクロール・Undo・Redo が保たれる。ライブラリ直下の結果、既存タブの再選択、元の作品への移動を確認した。検索と移動の前後で試料ライブラリの全ファイルが変わらないことを照合した。 |
| 画面と回帰 | 検索パネルは標準幅で (524, 95)・420 × 530 DIP、狭幅で (104, 71)・420 × 399 DIP。 | 比較 PNG 上でパネルの位置、範囲ボタン、要約行、グループ見出しの位置が揃う。Go の検索パネルは標準幅で (524, 95)・420 × 530 DIP と一致し、狭幅は (272, 95)・252 × 370 DIP（[起動ポータルの節](#段階3の続き-起動ポータルとライブラリの準備取り込み2026年11月28日)で計測）。4条件でファイルツリーとの同時表示、置換欄の「ライブラリ全体は置換できません」、Ctrl/⌘+F で検索範囲が変わらないこと、文書範囲の全件置換と Undo、作品範囲の置換確認とキャンセルを確認した。 |

Tauri の移動はワークスペースの切り替えを伴う。このため、移動元の作品のタブは閉じられ、移動先の作品設定に書き込みが発生する。Go では、タブを保持すること、ファイルへの書き込みをしないことを優先し、ツリーの表示対象だけを切り替える。Tauri ネイティブ版で確認したのは標準幅の縦書きの2状態で、残りの3条件と狭幅は Edge プレビューで確認した。起動ポータル、ライブラリの作成、ライブラリ外の作品の取り込みは[後の節](#段階3の続き-起動ポータルとライブラリの準備取り込み2026年11月28日)で移した。ツリー上のファイル操作、追加のランチャー項目は後続。 [比較 PNG 一覧](README.md#ライブラリ横断検索)

### 段階3の続き ライブラリ全体の置換の確認（2026年11月28日）

ライブラリ範囲の置換を実装する前に、比較元の Tauri 0.7.0 開発版のコミット `0f39abe75d3478dd9078660784038756f6ec6cba` で置換の動作を確認した。隣の作業ツリーの HEAD は `5369bea5` で、比較には使っていない。前節と同じ試料ライブラリを使った。操作したのは、別のアプリ識別子（`local.then.replaceqa`）でビルドした Windows ネイティブ版（標準幅・縦書き、作品を開いた状態とライブラリ直下を開いた状態）と、ビルド済みのフロントエンドを試料の IPC 応答で動かす Edge プレビュー（4条件）である。両方とも、配信されたエントリ JS の SHA-256 が指定コミットのビルドと一致した。

Tauri にはライブラリ全体の置換がない。範囲ボタンのツールチップは「ライブラリ直下とすべての作品を検索（置換はできません）」で、置換ボタンは「ライブラリ」範囲のときに無効になる。置換処理 `handleReplaceInProject` にもライブラリ用の処理はない。仕様書の §8.2 は「ライブラリ全体の置換は提供しない。置換は今どおり『現在の本文』『この範囲』だけにする」としている。このため Go 版にもライブラリ全体の置換は実装せず、現在の無効表示を Tauri との互換として残す。 [Tauri の置換欄](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/ProjectSearchPanel.tsx) · [Tauri のライブラリ仕様 §8.2](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/docs/LIBRARY_SPEC.md)

| 項目 | Tauri ネイティブ版と Edge プレビューの実測 | Go との関係 |
| --- | --- | --- |
| 置換欄 | `Harbor` を検索し、置換先に `Beacon` を入れても、「ライブラリ」範囲のボタンは「ライブラリ全体は置換できません」のまま無効。ラベルは「置換後」。要約は「ライブラリ全体 · 14件・10ファイル」。比べた他の範囲では、「作品」が「5ファイル・8件を置換」、「文書」が「3件を置換」で、どちらも押せる。ライブラリ直下を開いた状態では「直下」が「2ファイル・2件を置換」、「文書」が「1件を置換」。 | Go も同じ文言で無効にしている。前回の Tester 確認と一致。 |
| 実行の試み | 無効なボタンを押す、置換欄で Enter、スクリプトからの `click()` のどれでも、確認ダイアログもトーストも出ない。Edge で記録した IPC は設定保存の `save_app_state` だけで、原稿の保存はない。ネイティブ版では、試行の前後でライブラリ全体のファイルのハッシュが一致し、原稿、`.then/project.json`、`.then/library.json` のどれも変わらなかった。 | 確認画面の文言と件数、保存の順序、同名原稿・素材・直下の扱い、別作品の未保存タブ、外部変更、一部失敗は、Tauri に機能がないため比べる対象がない。 |
| 置換ボタンの位置 | 標準幅は (535, 296)・398 × 25 DIP、狭幅は (115, 272)・398 × 25 DIP。検索パネルは標準幅 (524, 95)・420 × 530 DIP、狭幅 (104, 71)・420 × 399 DIP で、前節の値と同じ。 | 後の計測で、Go の検索パネルは標準幅 (524, 95)・420 × 530 DIP、狭幅 (272, 95)・252 × 370 DIP。 |
| ライブラリ外の作品 | 前回の作品がライブラリ外だと、起動時に作業画面へ復元せず、「前回の作品はライブラリに取り込まれていません。一覧から選ぶと取り込めます。」と表示する。「前回の執筆を続ける」を押すと「ライブラリを準備します」画面になり、その作品を取り込む候補として示す。コード上は、フォルダーを開く経路でもライブラリ外の作品には取り込みの選択を求める（この経路は操作していない）。作成も取り込みも確定していないので、作品の `.then/project.json` は変わらなかった。 | Tauri ではライブラリ外の作品で検索パネルを使う状態にならない。この確認の時点の Go はライブラリ外の作品をそのまま開き、「ライブラリ」を無効にして範囲を「作品」に戻していた。[次節](#段階3の続き-起動ポータルとライブラリの準備取り込み2026年11月28日)で、Go も取り込みに案内するようにした。 |

Edge の4条件とネイティブ版2状態の画面は `dist/writing-panels/tauri-library-replace-*-replace-disabled.png` に保存した。検索直後の画面は同じ名前で末尾が `-results.png` のもの。今回は Go の画像を撮っていない。Go の置換欄の無効表示は、前節の Tester での確認による。ライブラリ外の作品で表示された準備画面は `.tmp/library-outside-native-setup.png` に残した。 [比較 PNG 一覧](README.md#ライブラリ横断検索)

### 段階3の続き 起動ポータルとライブラリの準備・取り込み（2026年11月28日）

比較元は Tauri 0.7.0 開発版のコミット `0f39abe75d3478dd9078660784038756f6ec6cba`。隣の作業ツリーの HEAD `5369bea5` は使っていない。操作したのは、別のアプリ識別子（`local.then.replaceqa`）でビルドしたネイティブ版と、ビルド済みのフロントエンドを試料の IPC 応答で動かす Edge プレビューの2つ。配信されたエントリ JS の SHA-256 は、ネイティブ版・Edge の31回の試行すべてで `4015f296…5392` となり、指定コミットのビルドと一致した。Go は Windows の MyGo Tester で4条件を操作した。試料は3つとも同じ構成で、`projectOrder` が山・海辺の順のライブラリ（直下の原稿を含む）、BOM・CRLF・フロントマター付きの原稿・子フォルダー・資料・画像を持つライブラリ外の作品、ただのフォルダー、別のライブラリ。 [Tauri の起動ポータル](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/startup/StartupPortal.tsx) · [準備画面](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/startup/LibrarySetup.tsx) · [取り込み処理](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src-tauri/src/library.rs) · [Tauri の操作手順](.tmp/portal/probe-portal.mjs) · [Go の操作テスト](portal_windows_test.go) · [Go の取り込みテスト](internal/document/library_import_test.go)

ネイティブ版では、Rust のコマンドは実際に動かした。ページの IPC（`fetch`）で応答を差し替えたのは、フォルダー選択ダイアログ、`default_library_parent`、`open_export_location` の3つだけ。`default_library_parent` は本来ユーザーの Documents を返すが、試料の `作成先` フォルダーを返した。ディスクへの書き込みは `.tmp/portal-trial-*` の中だけで、QA ビルドの `app-state.json` は試行の前に書き換え、終了後に元へ戻した。Edge は IPC 全体を模擬するため、ディスクの挙動はネイティブ版だけで確かめた。

| 項目 | Tauri の実測 | Go の実測と残った差 |
| --- | --- | --- |
| 起動ポータル | 上帯の ☰ と「Then」、見出し「執筆するライブラリか作品を選んでください。」、「前回の執筆を続ける」（下に前回の作品名）「新しい原稿を始める」「フォルダを開く」。右に「最近のライブラリ・プロジェクト」「選択すると、そのまま執筆画面へ移動します」「履歴を消去」。各行に名前、「前回」、種別（ライブラリ名、「ライブラリ」、ライブラリ外は「取り込みが必要」）、フルパス、「3分前」「2時間前」「昨日」。下帯に「設定」「ヘルプ」「次回から前回のライブラリ・作品を直接開く」「Then 0.7.0」。標準幅（ネイティブ）で上帯44・下帯54 DIP、「前回の執筆を続ける」(52, 339.9)・327 × 64、他の2つは高さ42.8、履歴の行は (427, 154.6) から481 × 68.8 で77 DIP 間隔、「履歴を消去」(828.4, 108.2)・79.6 × 30.4、「設定」(16, 635)・75.6 × 36.8。幅760 DIP未満は1列で、狭幅では最初のボタンが (24, 243.3)・492 × 64、履歴の一覧は下帯に重なる。前回が作品内なら「前回の執筆を続ける」でその原稿を1枚のタブで開く。 | 文言とボタンは一致し、版の表示だけ「Then Native」。標準幅で「前回の執筆を続ける」(52, 340.6)・327 × 64、他の2つは高さ42、履歴の行は (427, 151.6) から481 × 64.6 で80.6 DIP 間隔、「履歴を消去」(831, 105.6)・77 × 30、「設定」(16, 635.1)・76 × 36.8、「ヘルプ」の X は 262.2（Tauri 247.4）。狭幅の最初のボタンは (24, 243.3)・492 × 64 で一致した。Go は上下の帯の間をスクロールし、履歴の一覧を下帯に重ねない。ロゴは図形と文字で描き、Tauri の SVG ロゴではない。アイコンは線画で近似した。 |
| 前回の作品による起動の分岐 | `skipStartupPortal` がオンで前回がライブラリ内なら、ポータルを出さずに執筆画面を開いた。前回が削除済みなら「前回の作業フォルダを開けませんでした。プロジェクトの管理データを読み書きできませんでした。フォルダの状態を確認してください。」とフルパスを表示し、「前回の執筆を続ける」を押しても同じ表示に戻った。前回がライブラリ外なら「前回の作品はライブラリに取り込まれていません。一覧から選ぶと取り込めます。」。履歴にライブラリがないと、ポータルの上に準備画面が先に出る。「あとで」でポータルに戻り、「前回の執筆を続ける」で準備画面がまた出た。履歴にライブラリがあると、取り込み先の選択が出た。 | 同じ分岐と文言。Tauri の `portableStorageErrorMessage` の分類を移し、削除済みのフォルダーで同じ文になった。Edge では模擬した読み込みエラーの文面が異なり、「必要なファイルを読み込めません。…」になった。比較にはネイティブ版の文面を使った。 |
| ライブラリの準備画面 | 「はじめに」「ライブラリを準備します」と説明文、「ライブラリ名」（既定「わたしの作品集」）、「作成する場所」と「変更…」、「新しいフォルダ <パス> を作ります。」、「取り込む作品」「元のフォルダは変更しません」。履歴にあるライブラリ外の作品がチェック済みの候補になる。「＋ ほかの作品フォルダを追加…」「作成済みのライブラリを開く…」「あとで」「作成して1件を取り込む」（候補なしで「ライブラリを作成」）。標準幅でパネル (160, 115.2)・640 × 473.6、見出し Y=140、名前欄 (160, 280.8)・640 × 34、実行ボタン (639.5, 556.8)・160.4 × 32。同名のフォルダーがあると「ライブラリを作成できませんでした: 同じ名前のフォルダが既にあります: <フルパス>」で何も作らない。名前を変えて実行すると候補が「完了」になり、「ライブラリを開く」でライブラリ直下を開いた（タブなし）。作られた `library.json` は `schemaVersion`・`id`（`lib-` とミリ秒）・`name` だけ。「作成済みのライブラリを開く…」でただのフォルダーを選ぶと「「ただのフォルダ」はライブラリではありません。ライブラリのフォルダを選んでください。」、ライブラリを選ぶとそのライブラリを開いた。 | 文言、既定値、遷移は一致。標準幅でパネル幅640 DIP、見出し Y=144.3、名前欄 (160, 281.2)・640 × 34、実行ボタン (654.4, 551.7)・145.6 × 32。名前の重複、作成と取り込み、「ライブラリを開く」、ただのフォルダーとライブラリの選択を確認した。「変更…」と「＋ ほかの作品フォルダを追加…」（ライブラリ内の作品は「「海辺の試料作品」は既にライブラリの中にあります。」）も確認した。Go が作る `library.json` には、取り込んだ作品の `projectOrder` が入る。一部の候補だけ失敗したときの案内は、Go にサイドバーの「既存の作品を取り込む…」がないため「「フォルダを開く」から取り込みをやり直せます」にした。 |
| ライブラリ外のフォルダーを開いたとき | 「ライブラリへの取り込みが必要です」。本文は「「単独の試料作品」はライブラリに入っていません。作品はライブラリの中で開きます。」、補足は「取り込みでは元のフォルダには書き込まず、ライブラリ内へコピーしてから検証します。」。選択肢は「「試料ライブラリ」に取り込む」（ライブラリのパス）、「別のライブラリに取り込む…」「新しいライブラリを作って取り込む…」で、他に「キャンセル」と ×。ダイアログは (260, 124.3)・440 × 431.5、選択肢は幅410.4で高さ79.8・61.8・61.8。キャンセルではライブラリに何も書かなかった。ポータルの「フォルダを開く」でも同じ選択が出た。「別のライブラリ」でただのフォルダーを選ぶと取り込まずにポータルに残り、別のライブラリを選ぶとそこへ取り込んだ。 | 文言、選択肢、キャンセルの結果は一致。ダイアログは (260, 128.6)・440 × 422.7、選択肢は幅410で高さ76.5・60.6・60.6、「キャンセル」は幅75.7（Tauri 88）。ただのフォルダーを選んだときの通知「選んだフォルダはライブラリではありません」を Tester で確認した（Tauri のこの通知は表示時間が短く、記録できなかった）。執筆画面のファイルメニューとファイルツリーの「フォルダを開く」も同じ分岐を通り、作品の中のフォルダーを選ぶとその作品を開く。 |
| 取り込みの内容 | 元のフォルダーは全ファイルのハッシュが変わらなかった。コピーは全ファイルが元と同じで、開いた後に Tauri が作品の `.then/project.json` を書き直し、元の内容を `.then/project.json.bak` に残した。`library.json` は取り込みの前後で同じで、`projectOrder` は更新されない（一覧では指定のない作品として名前順に並ぶ）。空の `.then/importing` が残った。同名の作品があると「単独の試料作品 (2)」。「「単独の試料作品」をライブラリに取り込みました（5ファイル・チェックポイント0件）。」と「元のフォルダはそのまま残っています: <パス>」、「元のフォルダを表示」「作品を開く」。開いた後はパンくずが「試料ライブラリ › 単独の試料作品」、タブはなく作品ホームを表示した。履歴の元の項目は取り込み先に置き換わり、前回の作品も取り込み先になった。 | 元のフォルダーは変わらず、コピーは全ファイル（資料と画像を含む）がバイト単位で一致した。Go は開いても作品設定を書き直さない。`library.json` は既存の項目と順序を保ち、`projectOrder` の末尾に取り込んだ作品を加える（依頼に基づく Go 独自の動作）。空になった `.then/importing` は削除する。名前の重複、件数と文言、履歴の置き換えは同じ。この時点の Go はファイルツリーと前回の原稿を開いた。後述のパンくずと作品ホームの実装で、取り込み後に原稿タブのない作品ホームへ遷移するよう変更した。 |
| 取り込みの失敗 | 元の原稿を共有なしで開いたままにすると「取り込めませんでした」。本文は `failed to copy <パス>: プロセスはファイルにアクセスできません。別のプロセスが使用中です。 (os error 32)`、補足は「元のフォルダは変更していません。作成途中のコピーは片付けました。」、ボタンは「キャンセル」「閉じる」。ライブラリに残ったのは空の `.then/importing` だけで、閉じるとポータルに戻った。 | 同じ見出し、補足、ボタン。本文は `コピーできません: <パス>: The process cannot access the file because it is being used by another process.`（OS のエラー文は英語）。ライブラリは試行前とバイト単位で同じ。`library.json` を読み取り専用にした試行では「library.json を更新できません: …」となり、検証済みのコピーも削除した。コピーを削除できなかった場合は、補足を「作成途中のコピーを削除できませんでした: <フルパス>」にする（テストで失敗を注入して確認）。 |
| 取り込み後の回帰 | — | 4条件で、取り込んだ作品の `Harbor` が文書1件、作品2件・2ファイル、ライブラリ5件・5ファイル。「ライブラリ」範囲の置換欄は「ライブラリ全体は置換できません」のまま。Ctrl/⌘+F で検索欄にフォーカスした。作品全体の置換（2ファイル・2件）は BOM・CRLF・フロントマターを保ち、元のフォルダーには書き込まなかった。Undo で未保存の本文に戻り、保存すると元のバイト列に戻った。既存の `go test -count=1 ./...` も通った。 |
| 検索パネルの位置 | 標準幅 (524, 95)・420 × 530 DIP、狭幅 (104, 71)・420 × 399 DIP。 | 標準幅は (524, 95)・420 × 530 DIP で一致した。狭幅は (272, 95)・252 × 370 DIP。Go はファイルツリー（狭幅 (16, 87)・240 × 351）の横に並べるため、Tauri のようにツリーに重ならない。 |

確認した範囲を Tauri の実行環境ごとに分けて記す。ネイティブ版（標準幅・縦書き。ポータルは狭幅・縦書きも撮影）で操作したのは次のとおり。ポータル、作品内の前回の作品の復元、`skipStartupPortal` での直接起動、削除済み、ライブラリ外かつライブラリ未登録での準備画面と「あとで」、名前の重複、作成と取り込み、「ライブラリを開く」、「作成済みのライブラリを開く…」、取り込み先の選択とキャンセル、既知のライブラリへの取り込み、名前の重複時の「(2)」、ロックによる失敗、ポータルの「フォルダを開く」、「別のライブラリに取り込む…」。Edge プレビューでは IPC を模擬し、4条件でポータル、準備画面、前回がライブラリ外のポータル、取り込み先の選択、取り込みの完了、取り込み後の画面、削除済みを撮影した。標準幅・縦書きでは作成・失敗・フォルダを開く・直接起動の流れも操作した。

コードを読んだだけで、Tauri では操作していない経路は次のとおり。「＋ ほかの作品フォルダを追加…」とその重複・ライブラリ内のエラー、「変更…」、選択肢の「新しいライブラリを作って取り込む…」、「元のフォルダを表示」、ライブラリ内の作品の子フォルダーを開いたときに親の作品を開く処理、チェックポイント数と進捗ラベルの警告、準備画面で一部の候補だけ失敗したときの表示、履歴の行から削除済みのフォルダーを開いたときの通知、「設定」「ヘルプ」「履歴を消去」、チェックボックスの保存。Go ではこのうち、追加、変更、新しいライブラリでの取り込み、子フォルダー、警告、設定・ヘルプ・履歴の消去・チェックボックスを Tester とテストで確認した。

Go 版に残る差は次のとおり。再起動後のタブの復元と Tauri 版の設定・履歴の引き継ぎは後続。パンくずと作品ホームの実装は後述。前回のクラッシュで残った取り込みの削除確認は[次節](#段階3の続き-ファイル操作と取り込み残りの削除確認2026年11月28日)で実装した。Go は起動時の状態を `%AppData%\ThenNative\app-state.json` に分けて保存する。ファイルの作成・改名・削除・ドラッグ移動も次節で実装した。Binder、追加のランチャー項目、再起動後のパネル配置の復元は後続。 [比較 PNG 一覧](README.md#起動ポータルとライブラリの準備)

### 段階3の続き ファイル操作と取り込み残りの削除確認（2026年11月28日）

比較元は Tauri 0.7.0 開発版のコミット `0f39abe75d3478dd9078660784038756f6ec6cba` で、隣の作業ツリーの HEAD `5369bea5` とは別に扱った。指定コミットのビルドのエントリ JS の SHA-256 は `4015f296…5392` だった。ネイティブ版の試行でも、ページから取得したエントリ JS が毎回これと一致した。

ネイティブ版は別のアプリ識別子 `local.then.replaceqa` の QA ビルドで、標準幅・縦書きを操作した。Edge プレビューも、標準幅・狭幅それぞれの縦書き・横書きの4条件で操作した。

ネイティブ版では、ページの IPC で差し替えた応答は次の3つだけで、ほかの Rust コマンドは実際に動かした。

- フォルダー選択ダイアログ
- `default_library_parent`
- `delete_project_entry_to_trash` の最後の移動

削除では、`plan_delete_project_entry` を実際に呼んだうえで、項目を試料の `_trash` へ移した。OS のごみ箱に試料を入れないためである。ディスクへの書き込みは `.tmp/fileops-trial-*` の中だけにした。

Go は Windows の MyGo Tester で4条件を操作した。試料は前節と同じ形の作品で、次を含む。

- BOM・CRLF・フロントマター付きの原稿
- `order` を持つ `10-本文`
- 空の `20-空き`
- 大文字の `.TXT`
- 素材フォルダー `資料`
- 未知の項目 `qaUnknown`

[Tauri の操作手順](.tmp/fileops/probe-fileops.mjs) · [Tauri の記録](.tmp/fileops) · [Tauri の操作処理](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/projectEntryActions.ts) · [Go の実装](fileops.go) · [Go の操作テスト](fileops_windows_test.go)

| 項目 | Tauri ネイティブ版の実測 | Go の実測と残った差 |
| --- | --- | --- |
| 入口 | フォルダー行の右クリックで「開く」「ファイルを追加」「フォルダを追加」「リネーム」「削除」。原稿行の右クリックで「開く」「隣のペインで開く」「リネーム」「削除」。行の「•••」（その他の操作）、ランチャーの「ファイルを追加」「フォルダを追加」、作品を開いているときの Ctrl/⌘+N でも開く。 | 同じ入口と文言。「隣のペインで開く」は、Go に左右分割がないため出さない。ランチャーの2項目は、パネルの下に別の行として置いた。 |
| 新規ファイル | 「新規ファイルを作成」。欄は「テキストファイル名」（既定「新規ノート」、例「例: chapter-01」）、「形式」（.txt が既定、.md）、「テンプレート」（なし）。ボタンは「キャンセル」「作成」。作ると「# 新規ノート」の新しいタブが開き、通知は「「新規ノート.txt」を作成しました」。同じ名前なら「新規ノート-2.txt」。空の名前は欄の下に「テキストファイル名を入力してください」。`章/一` は「ファイルを作成できませんでした」。ランチャーからは作品の直下に作った。`order` は変えない。ダイアログは (260, 192.1)・440 × 295.8 DIP、名前欄は幅 410.4・高さ 34。 | 文言、既定値、付番、エラー、開くタブは一致。テンプレートの欄はなく、ダイアログは (260, 224.9)・440 × 230.2 DIP。名前欄は (275, 310.9)・410 × 34 で、Go は名前を選択した状態で開く。失敗の理由は、Tauri のエラー表示の代わりにステータスバーに出す。 |
| 新規フォルダ | 「新規フォルダを作成」。欄は「フォルダ名」（既定「新規フォルダ」、例「例: 第一章」）。通知は「「新規フォルダ」を作成しました」。同じ名前と `a:b` はどちらも「フォルダを作成できませんでした」。 | 一致。同じ名前のときは、ステータスバーに既存のフォルダーのフルパスを出す。 |
| 改名 | 「名前を変更」。ラベルは「テキストファイル名」またはフォルダー用の「フォルダ名」。初期値は拡張子付きの名前で、ボタンは「変更」。拡張子を省くと元の拡張子を使う。未保存のタブは改名の前に保存され、タブは「04-灯台.md」に付いていった。`order` の名前が書き換わり、通知は「「02-岬.md」をリネームしました」。同じ名前、または別のプロセスが共有なしで開いたファイル（`failed to rename entry: … (os error 32)`）では「名前を変更できませんでした」。失敗した場合も、保存は先に済んでいた。同じ名前のままなら何もしない。フォルダーの改名では `order` のキーと中のタブも付いていった。ダイアログは (260, 251.3)・440 × 177.4、ボタンは 88 × 32 DIP。 | 文言と結果は一致。ダイアログは (260, 250.5)・440 × 179.0、ボタンの幅は 88 DIP にそろえた。Go は保存に失敗すると改名を中止し、本文はタブに残す。`project.json` を書けないときは名前を元に戻す。戻せないときは「いまの場所: <フルパス>」を示す。 |
| 削除 | 「項目を削除」。本文は「「02-岬.md」を削除しますか？」、補足は「ファイルをThenのTrashへ移動します。 チェックポイントには影響しません。 未保存のタブ 1 件は閉じられ、未保存内容は破棄されます。」。ボタンは「キャンセル」と赤い「削除」。フォルダーでは「配下のテキストファイル N 件、その他ファイル N 件、フォルダ N 件を…」。キャンセルでは何も消えない。ただし Tauri の自動保存により、編集はすでにディスクに書かれていた。削除すると、そのタブを閉じて作品の最初の原稿を表示し、通知は「「02-岬.md」をゴミ箱へ移動しました」。「元に戻す」はない。ダイアログは (260, 248)・440 × 183.9。 | 文言とボタンは一致。ダイアログは (260, 251.7)・440 × 176.6。Go も Windows のごみ箱へ移し（`SHFileOperationW`、`FOF_ALLOWUNDO`）、使えないときは `%AppData%\ThenNative\trash\<作品のハッシュ>` へ移す。その場合の通知は「…をThenのTrashへ移動しました」。Go には自動保存がないため、キャンセルしても未保存の編集はタブに残る。`project.json` の `order`・`fileProgress`・`noteStars` から外す処理は、ネイティブ版では差し替えたため実測していない（コード上は Tauri も外す）。 |
| ドラッグ移動 | フォルダー行の中ほどに落とすと、その中に入る（`treeDrop-into`）。行の上・下に落とすと前後に入る（`treeDrop-before`・`after`）。同じフォルダーでは「並び順を保存しました」となり、`order` にそのフォルダーの全項目が表示順で入った。別のフォルダーへの移動は「「02-岬.md」を移動しました」で、元と先の両方の `order` に全項目を書いた。未保存のタブは移動の前に保存され、タブも付いていった。「素材」の見出しに落とすと素材フォルダーへ移った。フォルダーを自分の中に落とす操作は、目印が出ず何も起きない。 | 同じ規則（中ほどは高さの28〜72%）と通知、同じ `order`。目印は MyGo の線で描く。同名衝突は両版で「移動できませんでした」。ネイティブ版の詳しい理由は `entry with that name already exists in target folder` で、出発側と移動先の原稿がともに残った。Go は理由とフルパスを表示した。 |
| `project.json` | 開いた時点で書き直される。未知の `qaUnknown` は消え、`revision`・`workId` などが加わり、元の内容は `.bak` に残った。 | Go は既存の項目を順序ごと保ち、`order` などだけを書き換え、`revision` を1増やす。Tauri と同じく `.bak` を残す。試料の `qaUnknown` は、すべての操作の後も残った。 |
| 取り込み残り | ポータルの履歴から作品を開くと、「途中で終わった取り込みがあります」が出た。本文は「完了しなかった取り込みのコピーが1件残っています。削除しますか？」、補足は「取り込み元のフォルダには影響しません。」、ボタンは「キャンセル」と赤い「削除」。ダイアログは (260, 257.3)・440 × 165.4 DIP。直接復元はダイアログを表示せず、取り込み残りを調べる IPC も呼ばなかった。「キャンセル」のあとも試料2ファイルが残り、ライブラリを開くと再び確認を表示。「削除」のあとに `.then/importing` が消え、`library.json` のハッシュは同じだった。 | 同じ文言、ボタンと分岐。Go の「削除」は `.then/importing` をごみ箱へ移す。Tauri はディスクから直接削除する。 |

ネイティブ版で操作した経路。

- 作成（右クリック、ランチャー、Ctrl/⌘+N）
- 改名（未保存のタブ、名前の重複、ロックによる失敗、同じ名前、フォルダー）
- 削除（キャンセル、未保存のタブ、フォルダーの件数）
- ドラッグ移動（中へ、並べ替え、別のフォルダーの後ろ、素材の見出し、自分の中、移動先の同名衝突）
- 取り込み残り（起動時の直接復元、ポータルからの表示、キャンセル、確認の再表示、削除）

Edge プレビューでは IPC を模擬して、4条件でファイルの作成、拡張子を省いた改名、削除とキャンセル、別のフォルダーへの移動、取り込み残りの確認とキャンセル・削除を操作した。狭幅ではスクロール後に移動元と移動先の両方の座標を測り直し、「02-岬.md」の表示と模擬ファイルが「20-空き」へ移ったことを確認した。狭幅・横書きではドラッグの前に別の原稿がアクティブになることがあり、未保存編集が付いていくことの根拠は標準幅と狭幅・縦書きの記録を使った。狭幅のポータルでは下帯と重なる履歴行を DOM のクリックで起動した。

[Edge 4条件の記録](.tmp/fileops/verified-edge-create-rename-delete-move-stalePortal.json) · [狭幅・縦書きの移動](.tmp/fileops/verified-edge-narrow-vertical-move.json) · [狭幅・横書きの移動](.tmp/fileops/verified-edge-narrow-horizontal-move.json) · [ネイティブ版の同名衝突と直接復元](.tmp/fileops/verified-native-moveCollision-stale-stalePortal.json) · [ネイティブ版のキャンセルと削除](.tmp/fileops/verified-native-stalePortal.json) · [比較 PNG](README.md#ファイルの作成改名削除移動)

コードを読んだだけで、Tauri で操作していない経路は次のとおり。

- テンプレートからの作成
- 「素材フォルダを作成」「素材フォルダにする」
- 複数選択のまとめての移動
- 素材の画像・PDF の改名・移動
- 「移動・コピー…」
- パンくずのドラッグ
- OS のごみ箱に移したときの実際の挙動と、削除後の `project.json` の更新

Go に残る差は次のとおり。

- テンプレート、素材フォルダの指定、複数選択、素材の画像・PDF、「移動・コピー…」がない。
- 自動保存がない。
- 改名・移動の後にリンクを書き換えない（Tauri の BINDER 3-1）。
- ツリーの行に字数・進捗・見出しがない。
- 通知の詳しい理由はステータスバーに出す。
- Binder、パンくずからのドラッグ移動、再起動後のタブとパネル配置の復元、追加のランチャー項目は後続。

検証の前提として、次の2点を記録する。

- 試行の途中で、ハーネスの後片付けの不具合により、QA ビルドの `app-state.json` が元の内容に戻らなかった回が1回ある。以後は試行開始時の内容を `.tmp/fileops/qa-app-state-backup.json` に控え、最初に戻すようにした。
- C: ドライブの空きがなくなったため、以前のハーネスが残した WebView2 の一時プロファイル（`.tmp/project-tree-edge-*`、約1.1 GB）を削除した。

今回の追試で、CDP の接続待ちが終わらず QA 試行が重なった回に、最初の手動復元後に状態ファイルが再度書き換わった。隔離 QA の試行プロセスを終了して控えから復元し、最終的に SHA-256 が `e587fcb5a2e8d8bbb58d848f1a2f2f9e6185d2318d692b4d3265a535d7ad5f12` で一致した。後片付けのエラーで残った今回の隔離プロファイルと、最初の試行で新しくできた QA の recovery と link-index の各1ファイルは手動で削除した。試行ごとに QA 状態を保存・復元し、プロファイルを個別に追跡するようハーネスを更新した。

### 段階3の続き パンくずと作品ホーム（2026年11月28日）

比較元は同じ固定コミット `0f39abe75d3478dd9078660784038756f6ec6cba`。比較に使った各試行の配信エントリ JS `/assets/index-D2etl-aV.js` は SHA-256 `4015f2961644950c753f4809eda1b015496112b2bd7818cb5d319931ec295392`。比較試料は「試料ライブラリ」「海辺の試料作品」、本文2階層の原稿と見出し、更新日時の異なる5件以上の原稿、ライブラリ直下のメモ。原稿タブを閉じた状態と開いた状態の両方を撮影した。 [作品ホームのソース](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/ScopeStartPage.tsx) · [パンくずのソース](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/TopbarBreadcrumbs.tsx) · [比較 PNG](README.md#パンくずと作品ホーム)

| 項目 | Tauri の実測 | Go の実測と残った差 |
| --- | --- | --- |
| 執筆画面 | 標準幅のパンくずは (48, 5) から幅約517・高さ26 DIP。ライブラリ名（幅96）、作品名（118）、親フォルダー、拡張子付きの原稿名、見出しが並んだ。作品名の切り替えメニューは幅326.4。親フォルダーのメニューは幅326.4で、フォルダーへ入る・戻る、原稿を開く、追加や改名・削除の入口を表示。見出しのメニューは標準幅360 DIP。 | 作品の切り替え、フォルダーの移動と戻る操作、見出しジャンプを確認した。標準幅の作品名のボタンは幅115.8・高さ26 DIP。ネイティブの上帯と文字幅により、各項目とメニューの X 座標に差がある。 |
| 狭幅の省略 | 540 DIP のパンくずはネイティブ版97.4 DIP、Edge 97 DIPで `minimal`。幅28 DIPの「…」を押すと両方で幅230 DIPのメニューが開く。「海辺の試料作品」「10-本文」「01-前半」「01-出航.txt」を表示した。「10-本文」を選ぶとフォルダーにフォーカスし、原稿タブは残る。 | 「…」と同じ項目を表示し、フォルダーの選択で原稿を保持する。Go の上帯は操作の余白が広いため、狭幅でも見出しボタンを押せる幅がある。 |
| 作品ホーム | `PROJECT`、作品名、「開いている文書はありません。左のツリーから文書を選ぶか、新しく作成してください。」「＋ 新規ファイル」「Canvas を開く」「作品情報（状態・あらすじ）」、更新順の文書5件。標準幅は (200, 71)・560 × 559 DIP、狭幅は (32, 71)・476 × 399 DIP。最初のボタンは幅139.1・高さ38、Y=293.5 / 237.2 DIP。狭幅は3番目が次の行。最近の文書の行は高さ41.7 DIP。 | 文言、文書の順序、最大5件、今日・昨日・日数表示、ボタンの高さ38 DIP、狭幅の折り返しが一致した。最初のボタンは幅139、Y=277.5 / 245.5 DIP、最近の文書の行は高さ42.7 DIP。最近の文書と新規ファイル、作品情報の保存、Canvas から本文へ戻る操作を確認した。Go の Canvas はボード名の一覧と空表示まで。 |
| ライブラリ直下 | ライブラリ名をクリックすると原稿タブを表示せず作品一覧へ移動。幅912 / 492 DIP、再集計、＋ 新しい作品、状態と作品名・あらすじの絞り込み、並び、カード・表、作品の編集がある。同じ試料は `1作品 · 合計 77字`。表から作品を開くと直前の原稿タブに戻った。 | カードと表、77字の集計、作品への遷移、開いていたタブとカーソル位置の保持、ファイルツリーからライブラリ直下の文書を開く操作を確認した。カードの配置、色、集計の表示タイミングに差がある。 |
| 取り込み後 | 取り込み完了の「作品を開く」は原稿タブのない作品ホームへ移動。 | 起動ポータルからの取り込みで同じ画面にした。開く原稿をユーザーが選べるようにし、「前回の執筆を続ける」と起動時の直接復元では記録済みの原稿を開く。取り込み後の Go の回帰テストは、作品ホームの最近の文書から原稿を開いてから既存の執筆操作を確認する。 |

**Tauri ネイティブ版で操作。** 標準幅・狭幅の縦書きで、作品ホームと最近の原稿、新規作成ダイアログ、作品情報ダイアログ、見出しのジャンプ、ライブラリ直下の一覧と表、作品へ戻ったときの原稿タブ、最後のタブを閉じた後のホーム、Canvas の空表示を記録した。標準幅では作品切り替えと親フォルダーの移動・戻る操作、狭幅では省略メニューからのフォルダー選択も操作した。狭幅の初回は URL 待ちで止まり、空きポートを割り当てた再試行で完了した。取り込み直後は起動ポータルの比較記録も使用した。 [標準幅の測定](.tmp/fileops/tauri-scope-native-standard-vertical.json) · [狭幅の測定](.tmp/fileops/tauri-scope-native-narrow-vertical.json)

**Edge プレビューで操作。** 同じ試料の4条件で、作品ホームからの新規ファイル・作品情報ダイアログ、最近の原稿からの遷移、標準幅のフォルダーメニューと狭幅の省略メニュー、見出し、ライブラリ直下、表から作品に戻る経路、タブなしのホーム、Canvas の空表示を記録した。集計・ファイルの IPC は模擬。 [標準幅の測定](.tmp/fileops/tauri-scope-edge.json) · [狭幅・縦書き](.tmp/fileops/tauri-scope-edge-narrow-vertical.json) · [狭幅・横書き](.tmp/fileops/tauri-scope-edge-narrow-horizontal.json)

**コードを確認した経路。** 480 DIP 未満の `compact` と240 DIP 未満の `minimal` の切り替え条件を確認した。今回の4条件で出たのは `full` と `minimal`。作品切り替えメニューの履歴検索から別の作品を開く分岐、フォルダーの行からのパンくず内の上下移動・改名・削除、ライブラリの絞り込みと並び順、作品の新規作成、Tauri で作品情報を保存する経路は今回の Tauri 試行では未操作。パンくずからのドラッグ移動と再起動後のタブ復元は今回の対象外。 [Go の MyGo Tester](scope_home_windows_test.go)

Go は MyGo Tester の4条件と `go test -count=1 ./...` が通った。Windows x64 の `dist/ThenNative-writing.exe` を更新し、macOS arm64 と Linux amd64 のクロスビルドを確認した。

### 段階3の続き ファイルツリーの原稿と素材（2026年11月28日）

比較ソースは `../then` の Tauri 0.7.0 開発版 `0f39abe75d3478dd9078660784038756f6ec6cba` を `git archive` で取り出した。各試行で配信された `/assets/index-D2etl-aV.js` の SHA-256 は `4015f2961644950c753f4809eda1b015496112b2bd7818cb5d319931ec295392`。試料は BOM・CRLF・フロントマター付きの「海辺の記録.md」、見出し階層のある原稿、保存済みの進捗、素材のノート・PNG・PDF、ライブラリ直下のノートと画像を含む。 [Tauri のファイルツリー](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/layout/WorkspaceSidebar.tsx) · [Tauri の資料カード](https://github.com/maybefix/Then/blob/0f39abe75d3478dd9078660784038756f6ec6cba/src/components/references/ReferenceLayer.tsx)

| 項目 | 実測で一致した箇所 | 残った差 |
| --- | --- | --- |
| 原稿・素材 | 作品では「原稿」→「素材」の順。片方を閉じても、もう片方の開閉状態と本文が保たれる。「原稿」71字、「素材」13字。 | Tauri は後に「投稿」を続ける。素材フォルダー未設定時の作成ボタンと素材行のスターは今段階の表示差。 |
| 原稿の行 | 「海辺の記録.md」35字と「執」、「02-岬.md」15字と「推」、「03-港.md」4字と「完」。フォルダー「10-本文」は22字で「推敲中を含む」。旧稿は「すべての進捗」から隠れ、「アーカイブ」で表示された。 | Tauri の進捗記号は変更メニューを開く。Go は記録済みの進捗と絞り込みを提供する。字数は Go の既存の集計を使い、Tauri には空白・コードを数える設定もある。 |
| 見出し | ファイル行の矢印で見出しが開閉し、「灯台」を押すと `## 灯台` の本文行へ移った。本文のカーソルに応じて見出しを強調する。Go は開いていない原稿の見出しからのタブ表示も確認した。 | Tauri 側には見出し行のドラッグなど追加操作がある。見出し行のガイドと強調色にも表示差がある。 |
| 素材の行 | 「メモ.md」13字。「完了」の記録がある試料でも進捗表示を出さず、選ぶと本文タブを開いた。「灯台.png」「海図.pdf」は選んだ素材ノートを表示したまま、浮動の「資料」カード内に表示された。PDF の試料は `1 / 1`。 | Go の資料カードは1枚で、画像の縮小・拡大、カードのピンと複数カードの記録は Tauri 側の操作差。 |
| ライブラリ直下 | 「原稿」「素材」の見出しが消え、直下の「資料」フォルダーと「ライブラリのメモ.md」が並ぶ。末尾に「作品」一覧。メモは19字で、選ぶと本文タブを開く。 | Go のツリー末尾は作品への移動を提供し、作成はライブラリホーム、取り込みはポータルにある。 |
| パネルの寸法 | 960 DIP のファイル・見出しは両版で (16, 87)・360 × 500 DIP。原稿・フォルダー行は28 DIP、見出し行は25 DIP。 | 540 DIP では Tauri が (16, 71)・360 × 399 DIP、Go が (16, 87)・240 × 351 DIP。Go のフッターは26 DIP、Tauri は34 DIP。フォント、折り返し、スクロールバーにも差がある。 |

**Tauri ネイティブ版**は `.tmp/tauri-replace-src` の別識別子 `local.then.replaceqa` を使用した。標準幅・ライト・100% と狭幅・ダーク・125% の縦横各条件で、2つの段の折りたたみ、字数、進捗メニューの文言、アーカイブの絞り込み、見出しからのジャンプ、素材ノート、PNG と PDF の資料カード、パンくずからライブラリ直下への移動とノートを操作した。狭幅は WebView2 の DIP をエミュレートし、ツリー行はスクロール後に操作した。差し替え可能な IPC はフォルダー選択、`default_library_parent`、必要時のごみ箱への最終移動に限定した。今回の操作では削除を使わなかった。 [標準幅・縦書きの実測](.tmp/fileops/tauri-writing-tree-native-standard-vertical.json) · [狭幅・横書きの実測](.tmp/fileops/tauri-writing-tree-native-narrow-horizontal.json)

**Edge プレビュー**は同じ4条件で、模擬 IPC を用いて段の開閉、字数と進捗、アーカイブ、見出しと本文、素材ノートと直下のノートを操作した。画像と PDF の資料カードはネイティブ版で確認した。 [Edge の操作記録](.tmp/fileops/tauri-writing-tree-edge-standard-vertical.json) · [比較スクリプト](.tmp/fileops/probe-writing-panels.mjs)

**Windows の MyGo Tester**は同じ4条件で、段の開閉、原稿行・見出し行の開閉とジャンプ、書き換え・Undo に対する字数更新、素材ノート、画像と PDF のカード、PDF の拡大、ライブラリ直下と作品へ戻る経路を操作した。原稿と未知の `qaUnknown` を含む作品設定はナビゲーション試行の前後でバイト単位で一致した。既存のファイル操作の狭幅テストでは、出発行と移動先を同時に画面内に収めてからドラッグした。 [Windows の比較テスト](writing_tree_windows_test.go) · [ファイル操作の回帰テスト](fileops_windows_test.go)

**コードを確認した経路**は、素材フォルダー未設定時の Tauri の作成ボタン、スター、資料行の改名・移動、移行済みのライブラリ資料フォルダー名、複数ページ PDF の前・次。投稿・アイデア、画像や PDF の編集、Canvas 本体、パンくずからのドラッグ、再起動後の原稿タブ復元は後続。 [Go の表示・集計](project_tree.go) · [PDF 表示](project_tree_reference.go) · [MyGo Tester](writing_tree_windows_test.go)

試行は直列に実行し、各試行前の QA 状態を控え、終了処理の先頭で復元した。初回の Tauri 試行は見出しの展開待ちで止まり、セレクターを修正して再試行した。初回 Edge 試行ではサンドボックスでプロセス照会が拒否され、専用プロファイルが残った。そのプロファイルを手動で削除し、4条件を再試行した。途中試行の試料コピーも削除済み。終了時の QA 状態は控えと同じ SHA-256 `e587fcb5a2e8d8bbb58d848f1a2f2f9e6185d2318d692b4d3265a535d7ad5f12`。最終試行の前後で既存の recovery・link-index の36ファイルが一致し、追加のファイル、試行用プロファイル、試料コピー、ロックは残っていない。 [4条件の比較 PNG](README.md#原稿素材とライブラリ直下)

最終の `go test -count=1 ./...` は作業の引き継ぎ後に実行した。原稿と素材の段や見出し行が増えたため、狭幅の作品内検索テスト（`TestProjectSearchComparison`）では、ツリーから既存タブへ戻る原稿行がツリーの表示範囲より下に出て押せなくなっていた。アプリの挙動ではなくテストの操作手順の問題なので、ファイル操作テストと同じく行をスクロールで表示してから押すように直した。その後、全体テストが通り、Windows x64 の `dist/ThenNative-writing.exe` を更新し、macOS arm64 と Linux amd64 のクロスビルドを確認した。 [作品内検索のテスト](project_search_windows_test.go)

## 設定・メニュー・キー操作の照合（2026年11月29日）

固定版 `6b8766b` の `SettingsModal.tsx` と各設定画面、`TopbarFileMenu.tsx`、`EditorContextMenu.tsx`、`paletteCommands.ts`、`App.tsx` のキー処理を Go の画面・状態保存・入力処理と照合した。

Go の設定は中央のモーダルで開く。左にカテゴリ、右に選択したカテゴリの項目を表示し、長い設定は右側だけをスクロールする。Go で操作できる「外観」「ファイルと起動」「本文」「原稿用紙」「執筆サポート」を並べた。本文方向の選択と、原稿用紙中の文字表示幅の無効化を追加した。

| Tauri の設定カテゴリ | Go の対応と差 |
| --- | --- |
| 本文 | 本文フォント、文字サイズ、行間、縦横別の文字表示幅（現在画面の実寸 px 表示つき）、連続／ページ表示、ページ送り方向、本文方向、見出し・太字フォントの指定、原稿用紙使用中の文字表示幅無効化まで固定版の全項目に対応。 |
| 原稿用紙 | 通常／原稿用紙の切替、文字サイズ、字数・行数、罫線、ページ境界に対応。ページ表示中はページ境界の切替を無効にする。 |
| 執筆サポート | タイプライター、固定位置とガイド、改行記号、行番号、行罫線（`showLineRules`、Tauri `ff2d1cf5` 追加分を取り込み）、現在行、会話文の色、コメント、文字数の空白・コードに対応。 |
| ファイルと起動 | 固定版の `FileSettings.tsx` と同じ見出し・文言で、見出しのガイド線を表示（`showOutlineGuides`）、プロジェクト切替にパスを表示（`showWorkspacePaths`）、画面下部のファイルパス、最後の保存点の表示（説明文つき）、サイドバーのチェックポイント、文書タブの表示（`showDocumentTabs`）・表示方法（`documentTabsDisplayMode`: 常に表示／上端にカーソルを寄せたときだけ表示）、起動時に前回のワークスペースを直接開くをすべて切り替えられる。 |
| 外観 | 固定版の `AppearanceSettings.tsx`・`ThemePickerModal.tsx`・`themes.ts` と同じ構成で、66テーマ（ライト36・ダーク30、旧別名28種を正規化、Night Library／Blossom の操作盤と原稿面の分離配色を含む）のプレビュー付きモーダル、UI フォント（`uiFontFamily`）、作品一覧・スタート画面のフォント（`startPageFontSource`）、UI 表示サイズ（`uiFontScale`: 85%〜130%）、集中表示で完全フルスクリーンを使用（`focusModeUsesNativeFullscreen`）のすべてに対応。トップバーの集中表示ボタン・ホバー帯・Esc 解除も移植済み。 |
| キャンバス・出力 | 新規カードの縦横とフォント、および出力フォントと別ウィンドウ表示が残る。 |

| 入口 | 照合結果 |
| --- | --- |
| ファイルメニュー | 新規ファイル（テンプレート選択に対応）、ファイル・フォルダーを開く、保存、別名で保存、テンプレートに登録（ワークスペース／共通・上書き確認）、原稿を整える、ヘルプ（基本の操作モーダル、起動ポータルと共通）が固定版 `TopbarFileMenu.tsx` と共通。エクスポートは Go に出力機能がないため未登録。保存点、性能試料、計測は Go のファイルメニューにも残している。 |
| 本文の右クリック | Go は Undo／Redo、切り取り・コピー・貼り付け・全選択と、Tauri と同じ「独自記法」（ルビ...・縦中横・圏点・記法をクリア）と「行の操作」（文章方向...・原稿を整える...）の下位メニューに対応。Tauri は切り取り・コピー・貼り付けを横並びのツールバーにするが、Go は OS のメニューの項目として並べる。 |
| コマンドパレット（Ctrl/⌘+P） | 表挿入・列揃え、行のコメント化、コメントの表示切替、太字、圏点、ルビ…、縦中横、見出し1〜6と解除、文章方向…、記法をクリア、原稿を整える…、今の状態を保存点にする、チェックポイントを開く、別のプロジェクトを開く...、最近の作品・ライブラリを開くに対応（固定版の並び順）。アイデアに投稿…、Idea Board を開く、プラグインは Go に機能がないため未登録。 |
| アプリのキー処理 | 新規、本文検索、タブを閉じる・切り替える・開き直す、保存点の作成、コメント表示切替に対応。Tauri は Ctrl と ⌘ の両方を判定する。Go は Tab・PageUp・PageDown のタブ切替に Ctrl、ほかの主要キーにプラットフォームの Cmd を使う。Go にはファイルを開く、すぐ保存、アウトライン開閉、計測の割り当てもある。 |
| 本文のキー処理 | Ctrl/⌘+L のリンク候補と通常編集のキーに対応。行のコメント化（Ctrl/⌘+/）、太字（B）、圏点（I）、見出しレベルの変更（0〜6）にも対応した。投稿と Idea Board の Ctrl/⌘+Alt+I・B は周辺機能と一緒に扱う。 |

標準幅のライトと最小幅のダークの設定画面を Go Tester で撮影し、カテゴリのキー操作、本文方向への反映、原稿用紙での文字表示幅の無効化、Esc による閉じ方を確認した。 [本文設定](.tmp/body-settings-20261129/go-body-settings-horizontal-manuscript.png) · [最小幅の原稿用紙設定](.tmp/body-settings-20261129/go-manuscript-settings-narrow-dark.png)

## 見出し・太字フォントと本文の書式操作（2026年11月29日）

固定版の `BodySettings.tsx`、`storedStateModel.ts`、`base.css` の `p.heading` と `.bold` に合わせた。「見出し・太字フォント」は「本文フォントを使う」「別フォントを指定」から選び、保存キーは `headingFontSource` と `headingFontFamily`、既定の指定フォントは Noto Sans JP。見出しは太さ 600、太字は 700 で、どちらも指定フォントを使う。Go では見出し・太字の欧文と半角空白をそのフォントで測って折り返す。原稿用紙の見出しは固定版と同じく本文の大きさで升目に入る。Go は指定フォントの後ろに本文フォントを予備として付ける。

書式操作は `selectionEdits.ts` の `toggleBoldSelection`・`toggleEmphasisSelection`・`applyHeadingToSelection` と `lineComments.ts` の `toggleLineComments` を Go に移した。固定版の TS を esbuild で動かし、39 通りの入力で置換範囲・挿入文字列・操作後の選択が Go と一致することを確かめた（`.tmp/aux/tauri-format-check.mjs`、`internal/notation/testdata/tauri_format.json`）。ショートカット、コマンドパレット、右クリックの圏点は同じ処理を呼び、トーストの文言も固定版に合わせた。Go Tester でキー操作、Undo、パレット、右クリック、Ctrl/⌘+/ と Ctrl/⌘+Shift+/ の区別を確認した。

ルビ・縦中横・記法のクリア・文章方向は `selectionEdits.ts` の `toggleTcySelection`・`findRubyAtSelection`・`applyRubyToSelection`・`sanitizeNotationArgument`・`clearNotationFromSelection`・`applyDirectionToSelection` を `internal/notation/notation_edits.go` に移した。固定版の TS を esbuild で動かし、53 通り（縦中横7、ルビの判定と置換22、読みの整形4、記法のクリア13、文章方向7）で Go と一致した（`.tmp/aux/tauri-notation-check.mjs`、`internal/notation/testdata/tauri_notation.json`）。JS の `\s` は全角空白を含むため、Go の正規表現でも同じ文字の集合を使う。行内コードの中の記法は `Display` のコード範囲で除外する。ダイアログは `notation_dialog.go` で、固定版の `notationModal` と同じ見出し・ラベル・エラー文言・トーストにした。読みの欄は開いたときに全選択する。Go Tester で、右クリックとパレットからの実行、空の読みの拒否、既存ルビの読みの差し替え、キャンセル、縦中横の付け外し、記法のクリアと「クリアできる記法がありません」、文章方向の複数行への適用、範囲がないときの項目の無効化、各操作の Undo を確認した。 [ルビ（空の読み）](.tmp/notation-dialogs-20261129/go-notation-ruby-empty.png) · [ルビ（既存の読み）](.tmp/notation-dialogs-20261129/go-notation-ruby-existing.png) · [文章方向](.tmp/notation-dialogs-20261129/go-notation-direction.png)

原稿を整えるは `manuscriptTidy.ts` の `tidyManuscript` を `internal/notation/tidy.go` に、適用時のキャレットの移し方（`textOffsetMapping.ts` の `mapTextOffsetThroughChange`、LCS による行内の対応付けを含む）を `internal/notation/offset_mapping.go` に移した。フロントマターの行数は `document.FrontMatterLines`（固定版の `frontMatterLineCount`）。行の解析は固定版の `parseLineNode` のうち、整えるが使う部分（見出し・地付き・リストの判定、揃え指示、行内の記法）だけを再現した。固定版の TS を esbuild で動かし、58行の試料（括弧・字下げ済み・見出し・リスト・表・引用・区切り線・画像・注記・半角と全角の感嘆符・縦中横の感嘆符・行内コード・太字・ルビ・コメント・コード・フロントマター・BOM 付き）を4通りの設定と行範囲で整えた10通りで、結果の本文と件数、全オフセットでのキャレットの移り先が一致した（`.tmp/aux/tauri-tidy-check.mjs`、`internal/notation/testdata/tauri_tidy.json`）。ダイアログは `tidy_dialog.go` で、固定版と同じ文言・件数の表示・対象の切り替え・「整える箇所はありません。」・整えるボタンの無効化にした。開いた後に本文が変わっていれば「本文が変わったため、整えませんでした」と出す。Go Tester で、右クリックとパレットからの実行、件数の更新、選択範囲の行と文書全体、1回の Undo、キャレットの位置、本文へのフォーカスの戻りを確認した。Go は置換を前後の共通部分を除いた範囲に絞る（Tauri は本文全体を置き換える。結果の本文とキャレットは同じ）。 [原稿を整える（文書全体）](.tmp/notation-dialogs-20261129/go-tidy-document.png) · [選択範囲](.tmp/notation-dialogs-20261129/go-tidy-selection.png)

コマンドパレットの見た目と項目は `paletteCommands.ts` と `CommandPalette.tsx` に合わせた。画面上端から 12% の位置に幅520・高さは画面の60%までで出し、検索欄（ラベル「コマンド検索」）の下に、項目名・使えない理由（「単一行の範囲を選択してください」「表のセルにカーソルを置いてください」「プロジェクトを開いてください」）・右側のヒントを並べる。一覧はスクロールし、↑↓で選んだ行を見える位置に送る。該当なしは「一致するコマンドがありません」。最近の作品は今開いている作品を除き、ライブラリそのもの（role: root）は「ライブラリを開く」と出す。ヒントは固定版の既定（showWorkspacePaths: true）と同じくパスにした（Go にはこの設定がない）。保存点の作成とコメントの表示切替は、実行後に本文へフォーカスを戻す。Go Tester で、使えない理由の表示、無効な項目が動かないこと、最近の作品の一覧、作品の中での保存点の作成とチェックポイントを開く操作、↑↓と Enter での実行を確認した。 [コマンドパレット](.tmp/palette-20261129/go-palette-commands.png)

`showWorkspacePaths` は固定版と同じキー名・既定値（オン）で保存する。オンのとき、プロジェクト切替の見出しの下に今の作品のパスを、最近開いたプロジェクトとライブラリの各行に名前の下のパスと右端の「現在」を出し、コマンドパレットの最近の作品のヒントをパスにする。オフでは名前だけにし、パレットのヒントは「プロジェクト」「ライブラリ」にする（固定版 `TopbarBreadcrumbs.tsx`・`paletteCommands.ts`）。Go Tester で、切替とパレットの表示、設定からのオフ、app-state.json への保存を確認した。 [プロジェクト切替](.tmp/workspace-paths-20261129/go-workspace-switcher-paths.png) · [ファイルと起動](.tmp/workspace-paths-20261129/go-file-settings.png)

隔離 Tauri QA ビルド（`6b8766b`、配信 JS `/assets/index-ATn9X4hE.js` の SHA-256 `9c0b44db…1991` 照合済み、18秒）で、右クリックの下位メニュー（「独自記法」「行の操作」）、ルビ・行指示・原稿を整えるの各ダイアログ、コマンドパレットを実機撮影・計測して Go 版と見比べた。ルビ（440 × 290.4 DIP、既存読みの全選択）、行指示（440 × 343.4 DIP）、原稿を整える（440 × 340.8 DIP、選択範囲／文書全体の切替と件数表示）、コマンドパレット（520 × 408 DIP、画面上端 12%、27項目中アイデア・Idea Board・プラグインの3件を除く24項目の並び・使えない理由・ヒント）が Go 版と一致した。残る細かな差は、Tauri のルビ・原稿を整えるの確認ボタンが通常枠線ボタン（Go はプライマリボタン）、Tauri の右クリック上段にアイコン帯がある点（Go は OS メニュー）、パレット検索欄のプレースホルダーの三点リーダー（Tauri は `…`、Go は `...`）。試行前後の QA 状態（SHA-256 `e587fcb5…5f12`）と一時ファイル復元を確認済み。 [試行ログ](.tmp/milestone-20261129/tauri-milestone-native.json) · [右クリック](.tmp/milestone-20261129/tauri-milestone-context-notation.png) · [ルビ](.tmp/milestone-20261129/tauri-milestone-ruby-dialog.png) · [行指示](.tmp/milestone-20261129/tauri-milestone-direction-dialog.png) · [原稿を整える](.tmp/milestone-20261129/tauri-milestone-tidy-selection.png) · [パレット](.tmp/milestone-20261129/tauri-milestone-palette.png)

設定「ファイルと起動」の残り3項目を固定版 `FileSettings.tsx`・`fileTree.css`・`DocumentTabs.tsx`・`base.css`・`storedStateModel.ts` に合わせて移植した。`showOutlineGuides`（既定オン）はファイルツリーで展開した見出し群の左側（ルート `35 + depth*14`、子階層 `35 + depth*14 + (headingDepth+1)*16`）に 1px の縦線を描画する。`showDocumentTabs`（既定オン）をオフにするとタブバーを非表示にして編集面を広げ、「タブバーの表示方法」を無効化する。`documentTabsDisplayMode`（既定 `"always"`）を `"hover"`（上端にカーソルを寄せたときだけ表示）にすると上端 6 DIP の帯を残して編集面を広げ、ホバーまたはフォーカス内のみ 35 DIP のタブバーを影付きで重ねて表示する（モーダル表示中は開かない）。Go Tester と単体テストで描画変化、タブ切替、ホバー開閉、無効状態、`app-state.json` への往復保存を確認した。 [ファイルと起動](.tmp/file-settings-20261129/go-file-settings-all.png) · [ガイド線オン](.tmp/file-settings-20261129/go-outline-guides-on.png) · [ガイド線オフ](.tmp/file-settings-20261129/go-outline-guides-off.png) · [タブ非表示](.tmp/file-settings-20261129/go-tabs-hidden.png) · [ホバー表示](.tmp/file-settings-20261129/go-tabs-hover-open.png)

ファイルメニューの未移植項目を固定版 `TopbarFileMenu.tsx`・`templateActions.ts`・`AppDialogModal.tsx`・`HelpModal.tsx`・`src-tauri/src/lib.rs`（`register_text_template`・`create_text_file_from_template`）に合わせて移植した。「テンプレートに登録」は開いている原稿のフロントマターを含む全文を、作品の `.then/templates`（「このワークスペース」）またはプロファイルの `templates`（「すべてのワークスペースで共通」）へ登録し、同じ保存先・拡張子で同名のテンプレートがあれば上書き確認を出す。新規ファイル作成ダイアログにもテンプレート選択（「なし」とワークスペース／共通の一覧）を加え、選んだテンプレートをそのまま新規ファイルへコピーできるようにした。「原稿を整える」は執筆中のタブに対して既存の整えるダイアログを開き、タブなし・Canvas・チェックポイント画面では「テンプレートに登録」「原稿を整える」を無効化する。「ヘルプ」は固定版の `HelpModal`（「基本の操作」、幅 560 DIP、6節）をファイルメニューと起動ポータルで共用する。エクスポートは Go 側に出力機能がないため未登録。Go Tester と単体テストで各項目、空名検証、上書き確認、テンプレートからの新規作成、タブなし時の無効状態、ヘルプ開閉を確認し、PNG で目視した。 [ファイルメニュー](.tmp/file-menu-20261129/go-file-menu.png) · [テンプレート登録](.tmp/file-menu-20261129/go-template-register.png) · [上書き確認](.tmp/file-menu-20261129/go-template-overwrite.png) · [新規作成のテンプレート選択](.tmp/file-menu-20261129/go-create-file-template.png) · [基本の操作](.tmp/file-menu-20261129/go-help-modal.png)

設定「本文」の文字表示幅 px 表示と、設定「外観」および集中モードを固定版 `BodySettings.tsx`・`AppearanceSettings.tsx`・`ThemePickerModal.tsx`・`themes.ts`・`src/styles/themes/*.css`・`TopbarActions.tsx`・`focusProofread.css`・`App.tsx` に合わせて移植した。「本文」の「文字表示幅（横幅／縦幅）」は、現在の本文表示領域から横書き `幅 - 64`・縦書き `高さ` を上限として実寸（`（NNNpx）`）を併記する。「外観」はテーマプレビューカードと「テーマを選ぶ」から開く `ThemePickerModal`（ライト36・ダーク30の計66テーマ、旧別名28種の正規化、選択即プレビュー・自動保存、設定画面から開いた場合は閉じた後に設定へ戻る。トップバーのテーマボタンからも同じモーダルを開く）、UI フォント（`uiFontFamily`）、作品一覧・スタート画面のフォント（`startPageFontSource`: `ui` / `editor`）、UI 表示サイズ（`uiFontScale`: 85%・100%・105%・110%・115%・130%、MyGo の `Context.SetZoom` で UI 全体を拡縮しつつ本文のフォントサイズと余白は倍率で割って設定 px どおりに保つ）、集中表示で完全フルスクリーンを使用（`focusModeUsesNativeFullscreen`）に対応した。全66テーマから `--topbar-bg`・`--editor-bg`・`--sidebar-bg`・`--action-gradient`・スウォッチの線形／放射グラデーション、`--radius-control`／`--radius-card`／`--radius-button`、`--shadow-modal`／`--shadow-popover`／`--card-float-shadow` を MyGo の `LinearGradient`・`RadialGradient`・`Radius`・`Shadow` へ直接移植し、スウォッチの左帯も角丸クリップ内の子要素で描いてはみ出しを解消した。Night Library や Blossom のように操作盤と原稿面の明暗・配色が異なるテーマは `ui.Themed` で原稿面の配色を分離して描画する。Windows の隠蔽タイトルバーのウィンドウ操作ボタン（最小化・最大化・閉じる）とネイティブメニューは `Window.SetWindowButtonsTheme` と `mygo.Theme.SetSource` でテーマおよびトップバー右端（集中表示時は原稿面）の明暗に連動させた。執筆サポートには Tauri 後続コミット `ff2d1cf5` の「行罫線を表示」（`showLineRules`、`text-muted` 32% の 1px 罫線を縦横各表示行のブロック端に描画）を追加した。画面切り替え UI は Tauri 準拠のトップバー右上（`.modeMenuButton` 相当の高さ 26 DIP・角丸 6 DIP・半透明パネル背景＋枠線・アイコン＋画面名＋下矢印のボタン）へ配置し、「本文」「キャンバス」「チェックポイント」を切り替えられるようにした。集中表示はトップバーのフルスクリーンボタンで切り替え、トップバー・タブバー・分割ペイン・浮動パネル・タスクバー・ステータスバーを隠して右上に「通常表示に戻す」ボタンを置き、上端・下端 7 DIP のホバーでパンくず・ステータスバーを重ねて表示し、Esc またはボタンで解除する。完全フルスクリーン有効時は固定版と同じく最大化中なら解除してから全画面化し、終了後に最大化へ戻す（実ウィンドウの全画面遷移とキャプションボタン描画はコード経路で確認、MyGo Tester ではコールバックフックで検証）。残る違い：集中表示のアニメーション（280 ms）は Go では即時切替。 [本文 px 表示](.tmp/appearance-20261129/go-body-settings-px.png) · [外観設定](.tmp/appearance-20261129/go-appearance-settings.png) · [スウォッチ角丸修正後](.tmp/appearance-20261129-v2/go-theme-picker-swatches-rounded.png) · [Promise グラデーションと影](.tmp/appearance-20261129-v2/go-theme-promise-light.png) · [Air トップバーグラデーション](.tmp/appearance-20261129-v2/go-theme-air-light.png) · [Night Library 分離配色](.tmp/appearance-20261129/go-theme-night-library.png) · [行罫線（縦）](.tmp/appearance-20261129-v2/go-line-rules-vertical.png) · [行罫線（横）](.tmp/appearance-20261129-v2/go-line-rules-horizontal.png) · [トップバー画面切替（本文）](.tmp/milestone2-20261129/go-topbar-mode-write.png) · [トップバー画面切替（チェックポイント）](.tmp/milestone2-20261129/go-topbar-mode-checkpoint.png) · [トップバー画面切替（Air Light）](.tmp/milestone2-20261129/go-topbar-mode-air-light.png) · [集中表示](.tmp/appearance-20261129/go-focus-mode.png)

隔離 Tauri QA ビルド（`6b8766b`、配信 JS `/assets/index-ATn9X4hE.js` の SHA-256 `9c0b44db…1991` 照合済み、21秒）で、トップバー右上の画面切り替えボタンとメニュー（ボタン 78.6 × 26 DIP・メニュー 180 × 149.6 DIP）、ファイルメニュー（9項目中エクスポートを除く8項目）、テンプレート登録ダイアログ（440 × 245.2 DIP、見出し・保存先2択）、ヘルプモーダル「基本の操作」（520 × 620 DIP、6節）、設定モーダル（900 × 624 DIP）の「外観」「テーマを選択（900 × 624 DIP、ライト36・ダーク30の計66種、閉じて設定へ復帰）」「ファイルと起動」「本文（`75%（412px）` 表記）」「執筆サポート」、集中表示（右上の 32 × 32 DIP 終了ボタンと上端ホバー帯）を実機撮影・計測して Go 版と見比べた。残る細かな差は、Tauri の画面切り替えメニューにある「コルクボード」「エクスポート」およびファイルメニューの「エクスポート」が Go 未実装のため未登録である点、ヘルプモーダル幅（Tauri 520 DIP・Go 560 DIP）、テンプレート登録の「登録」ボタンの強調スタイル（Tauri 通常枠線・Go プライマリ）、集中表示の遷移アニメーション（Tauri 280 ms・Go 即時）。試行前後の QA 状態（SHA-256 `e587fcb5…5f12`）と一時ファイル復元を確認済み。 [試行ログ](.tmp/milestone2-20261129/tauri-milestone2-native.json) · [画面切替](.tmp/milestone2-20261129/tauri-m2-mode-menu.png) · [ファイルメニュー](.tmp/milestone2-20261129/tauri-m2-file-menu.png) · [テンプレート登録](.tmp/milestone2-20261129/tauri-m2-template-register.png) · [基本の操作](.tmp/milestone2-20261129/tauri-m2-help-modal.png) · [外観設定](.tmp/milestone2-20261129/tauri-m2-settings-appearance.png) · [テーマ選択](.tmp/milestone2-20261129/tauri-m2-theme-picker.png) · [ファイルと起動](.tmp/milestone2-20261129/tauri-m2-settings-file.png) · [本文設定](.tmp/milestone2-20261129/tauri-m2-settings-body.png) · [執筆サポート](.tmp/milestone2-20261129/tauri-m2-settings-support.png) · [集中表示](.tmp/milestone2-20261129/tauri-m2-focus-mode.png)

残る違い：ダイアログは開いた時点の範囲を覚え、反映時に本文の長さに収めて使う（Tauri と同じ）。別のタブに切り替えた後の反映は、Go ではダイアログを閉じて何もしない。 [見出し・太字フォント（縦）](.tmp/shots-heading-font-1329/go-heading-font-vertical.png) · [横](.tmp/shots-heading-font-1329/go-heading-font-horizontal.png)

固定版との違い：文字位置の先頭で、先頭行が空行のまま見出しを付けたときの範囲の求め方だけ Go が素直に先頭行を対象にする（固定版は `lastIndexOf` の都合で次の行から始まる）。折り畳み中に行をコメントにした場合の表示位置は、実機の節目で照合する。

## Windows 実機での組版と IME（2026年11月29日）

固定版の配信ファイルを SHA-256 で照合して、隔離 QA ビルドで縦中横、コメント折り畳み、空セルを含む表、ページ送りを確認した。Go も同じ試料で確認した。縦中横の前後の送りと表の折り返しには差が残る。Google 日本語入力では両版で「日本」の変換と確定、次の未確定入力の取消を確認した。Go では「日本」以外の試料の内容がバイト単位で変わらないことも確認した。 [固定版の折り畳み前](.tmp/body-settings-20261129/tauri-typesetting-continuous-inspected-20261129.png) · [折り畳み後](.tmp/body-settings-20261129/tauri-typesetting-folded-inspected-20261129.png) · [ページ表示](.tmp/body-settings-20261129/tauri-typesetting-paged-inspected-20261129.png) · [実機入力の記録](.tmp/body-settings-20261129/go-native-ime-before-candidate-fix-20261129.json)

Go の縦書きでは Google 日本語入力の候補一覧が入力位置に重なった。候補の基準点を未確定範囲のある列のすぐ下に変更し、他の列の長さで基準点が移動しないようにした。最後の調整は Go 側の座標まで確認した。実際の候補の大きさと画面端での位置は IME が決める。また、IME 変換待機中（未確定入力中）に `navigationDisabled()` 経由でパンくず・浮動パネル・タスクバーが無効化されて薄く描画されていたため、未確定判定を `navigationDisabled()` から外し、ショートカット・置換・リンク起動のみ `activeComposing()` / `Composing()` で保護するように修正した。さらに、文字列確定後の自動保存や手動保存・プロパティ編集で `a.treeData = nil` によりファイルツリーの全ファイル再読込が走り、読込中の数十〜百ミリ秒だけ他ファイルの見出し一覧と合計字数・チェックポイント差分が一瞬消える不具合を修正した（単一タブの保存は `updateTreeTab` で該当ファイルのみ更新し、全件再読込時も `loadTreeData` で既存データを保持したまま裏で差し替える stale-while-revalidate 方式に変更）。 [Go の座標テスト](internal/editor/ime_windows_test.go) · [変換中の表示確認](.tmp/milestone2-20261129/go-ime-composing-no-dim.png)

## 見出しのドラッグ移動とアイデア（2026年11月29日）

固定版の `WorkspaceSidebar.tsx`、`headingMove.ts`、`headingMoveActions.ts` を基準に、同一・別ファイルの見出し行の前後およびファイル末尾への移動を実装した。複数選択はファイルツリーの順と原文の行順で処理し、親を移動する場合、その節に含まれる子の選択は重ねて処理しない。未保存の本文を含めてファイルのハッシュを照合し、書き込み途中の失敗時は書き込み済みのファイルを戻す。Go Tester は子見出しを含む同一ファイルの並べ替え、別ファイルの末尾への移動、開いているエディタの更新、BOM・フロントマター・CRLF の保持を確認する。 [見出し行へのドロップ](.tmp/heading-idea-20261129/heading-drop.png) · [ファイル行へのドロップ](.tmp/heading-idea-20261129/heading-file-drop.png)

`PostStreamPane.tsx`、`QuickPostModal.tsx`、`postModel.ts`、`post_stream.rs` とノートの処理を参照した。パネルとクイック投稿、ライブラリ共有 JSONL、受信箱・全件・作品の表示、本文検索、返信ツリーと日付、編集・削除・削除の取り消し、ノート化と取り消し、ファイル移動時のノートリンク、つながりから元の投稿を開く経路を追加した。既存の投稿の未知の項目を残し、ライブラリ編入前の投稿は ID で重複を除いて共有ファイルに取り込む。Canvas では固定版と同じ ID 参照の投稿カード、投稿とノートを開く操作、投稿の編集、既存のテキストカードからの投稿化に対応した。 [ノートの札](.tmp/heading-idea-20261129/idea-noted-v2.png) · [投稿カード](.tmp/heading-idea-20261129/idea-board-card.png)

標準幅 960×680 で固定版フロントエンドを隔離 Edge の試料で表示し、Go の PNG と照合した。パネル 340×460、空の入力欄 36 DIP、入力中 102 DIP、受信箱件数、幅による検索欄の回り込み、返信カードの字下げ 16 DIP、ホバーまたはフォーカス中のアイコン表示を合わせた。本文はカード内で直接編集し、フォーカスを外すと保存する。ネイティブとブラウザーの字形・行送りに小さな差が残る。 [固定版の通常表示](.tmp/heading-idea-20261129/tauri-reference-standard-vertical-idea-idle.png) · [Go の通常表示](.tmp/heading-idea-20261129/idea-thread-v2.png) · [固定版の投稿中](.tmp/heading-idea-20261129/tauri-reference-standard-vertical-idea-composing.png) · [Go の投稿中](.tmp/heading-idea-20261129/idea-composing-v2.png)

### 旧 Idea の移行と Canvas

固定版の `ideaMigration.ts`、`ideaReferenceModel.ts`、`idea_migration.rs`、`CanvasWindowApp.tsx` と `canvasHeadingReference.ts` を照合した。作品とライブラリ直下の `ideaThreads` と旧 `snippets` を開くと、受信箱の断片を共有 JSONL に、名前付きスレッドを素材ノートに移す。本文、時刻、使用済みの印、表示順、スター、投稿の由来を引き継ぐ。取り込み資料を移し、ノート・資料レイアウト・ボードが指すパスを更新する。移行元の設定と資料をバックアップし、失敗時はその回の変更を戻す。プロファイルの断片は Then Native の起動状態に `profileSnippets` がある場合に移す。Tauri 本体のアプリ状態ファイルと旧レイアウトの Idea 欄は保存する。

Canvas は見出しを参照する JSON Canvas の file カード、接続線の表示・種類・ラベル・削除、複数カードの移動・削除・投稿化、ボードごとの Undo・Redo を追加した。複数カードの投稿化は共有 JSONL とボードを更新し、Undo では変更されていない投稿をまとめて取り消す。別ウィンドウへ移すとメイン画面は本文へ戻り、別ウィンドウからボードを戻せる。Go はカードの見出しで複数選択する。

### Canvas の画面（固定版に合わせて作り直し）

利用者の指摘で、Canvas の画面全体を固定版の `CanvasWindowApp.tsx`・`components/canvas/canvas.css`・`canvasResize.ts` に合わせて作り直した。基準は、隔離 Edge で固定版フロントエンドを同じ試料ボード（テキスト3枚・グループ1・ラベル付き接続線1）で描画した PNG と計測値（`.tmp/canvas-rebuild-20261129/probe-canvas.mjs`、配信 JS SHA-256 `9c0b44db…` を確認）。

- 表示領域：28 DIP と 112 DIP の方眼（色は `--canvas-grid-minor/major`）、初期位置 (180, 120)・100%。余白ドラッグでパン、ホイールでポインター位置を中心に拡縮（`exp(-Δ×0.0015)`、Δは ±240 まで、35%〜180%）。カードの上のホイールはカード内の文字を送る（Ctrl 付きは拡縮）。
- カード：見出し帯をやめ、カード面そのものを押して選択・ドラッグする。テキストは 12 DIP の余白・14 px・行送り 1.55、角丸 2、影 0 12 30。選択中は `--accent-strong` の枠と 3 DIP のリング。四隅の L 字（18 DIP の当たり、外側 5 DIP、不透明度 0.46／選択・ホバー中 0.86）で大きさを変え、最小はカード 150×90、グループ 260×160。グループは破線枠・警告色の地・14 px 太字の名前欄。ファイル・投稿カードは 10 px の種別と「開く」、本文 13 px。
- 接続線：幅 3（選択中 4）、端から 6 DIP 離し、制御点は距離の 0.42 倍を 56〜180 DIP に収める。矢じりは長さ 14・半幅 5.5。ラベルは弦の中点の 8 DIP 上に 13 px。新しい線は辺を保存せず、カードの移動に合わせて辺を選び直す。線を押して選ぶ。
- 上のバー（58 DIP）：最大 410 DIP の枠にボード名のボタン（ボードの切り替え）・名前の変更・作成。右にファイル・見出し、投稿を追加、全体を表示（余白 70、最大 100%）、別ウィンドウ、操作ヘルプ。
- 下：作成ツール（選択・カード・グループ・接続線、58×40、全体 248×50、下から 18 DIP、幅 720 以下は 58 DIP）。ツールのキーは V・C/T・G・E。左下に保存の状態、右下に元に戻す・やり直す・縮小・拡大率（押すと 100%）・拡大。
- 余白のダブルクリックとカードツールで 260×150 のカードを作り、そのまま本文を編集する。グループツールは 640×360 の「グループ」。接続線ツールは元のカード、先のカードの順に押す。
- キャンバス表示中は文書タブを出さない（固定版は `appMode === "write"` のときだけ出す）。ボード一覧の画面と「本文へ戻る」をやめ、開いたときは最初のボードを表示する。本文へは画面モードの切り替えで戻る。
- 範囲選択（Shift・Ctrl/⌘＋余白ドラッグ、4 DIP 未満は元の選択）と選択ツールバーは前の項目の実装を新しい座標系に移した。カードのドラッグとリサイズは離したときに1回だけ保存し、履歴も1段になる。

固定版と違う点：他の作品へのボードの移動、「この順で原稿を作る」、スレッド化、資料カードは Go に機能がないため出していない。線のラベルは Enter とフォーカスを外したときに保存する。Space・中ボタンでのパン、パンと拡縮のアニメーションはない。方眼は固定版と同じく表示領域に固定。MyGo Tester の押下は修飾キーを0に戻すため、範囲選択の確定は `finishCanvasMarquee` を直接呼んで確かめた。

Go テスト（`canvas_board_windows_test.go`）で、配置（カード位置・作成ツールの大きさと中央寄せ）、ホイールの拡縮中心、パン、全体表示、カードのクリック選択・ドラッグ保存と Undo、四隅のリサイズと最小寸法、余白クリックでの解除、線のクリック選択と種類の変更、ダブルクリックでのカード作成と本文保存、グループツール、接続線ツール、Shift 選択と投稿化・Undo、範囲選択、複製と Delete、ボード名の変更、見出しのドロップ、別ウィンドウ表示を確かめた。 [固定版](.tmp/canvas-rebuild-20261129/tauri-reference-standard-horizontal-canvas-idle.png) · [Go](.tmp/canvas-rebuild-20261129/go/canvas-idle.png) · [固定版の選択](.tmp/canvas-rebuild-20261129/tauri-reference-standard-horizontal-canvas-selected.png) · [Go の選択](.tmp/canvas-rebuild-20261129/go/canvas-selected.png) · [線の選択](.tmp/canvas-rebuild-20261129/go/canvas-edge-selected.png) · [別ウィンドウ](.tmp/canvas-rebuild-20261129/go/canvas-detached-view.png)

### Canvas の表示設定とボードの管理

- 表示設定：固定版の `canvasStylePopover`（幅 260、選択ツールバーの 10 DIP 下）に合わせ、タイトル（1枚のとき）・カード色（標準と6色、`--canvas-card-color` の #e06c75〜#9a72c7）・書字方向・フォントを、選択したテキストカードと選択したグループ内のテキストカードに適用する。色は枠を色 54%、地を色 16%（選択中 20%）で混ぜる。カードの JSON には固定版と同じ `title`・`color`・`writingMode`・`fontSource` で保存する。タイトルは 15 px・太さ 750 で本文の上に出し、編集中はタイトル欄（「タイトル…」）と本文欄（「アイデアを書く…」）を出す。空の本文は「アイデアを書く…」を淡く出す。
- 縦書きのカード：MyGo の文字部品には縦書きがないため、本文エディタの縦書き組版（`internal/vertical` と `internal/editor`）をカードごとに持って表示・編集する（`canvas_vertical.go`）。表示中は透明な覆いでカードの選択・ドラッグを優先し、編集中だけ入力を受ける。14 px・行送り 1.55。
- 設定「キャンバス」（グループ「ツール」）：固定版の `CanvasSettings.tsx` の「カードの既定方向」「カードの既定フォント」。保存キーは `canvasDefaultWritingMode`・`canvasDefaultFontSource`。新しいカードはこの値を `writingMode`・`fontSource` に入れ、値のないカードはこの既定で表示する。
- ボードの管理：`lib.rs` と同じく、ボードは `.then/boards/<ID>.canvas`（ID は名前から `sanitize_canvas_board_id` で作り、重複は -2, -3…）、並び順は `.board-order.json`（ない分は更新の新しい順）、ゴミ箱は `.trash/<削除時刻ms>--<ID>.canvas`。ボード名のボタンのメニュー（幅 360、行 32 DIP）に、つまみ（ドラッグで並べ替え）・ボード名・上へ・下へ・ゴミ箱へ移動を出す。名前の変更と作成は固定版と同じモーダル（作成の初期値は「<作品名> ボード」、空の名前は Idea Board）。ゴミ箱のモーダルで復元（同じ ID があれば名前から新しい ID）、完全に削除・ゴミ箱を空にする（OS のごみ箱、なければアプリのゴミ箱へ移す）。表示中のボードを捨てると、同じ位置のボードを開く。

固定版と違う点：縦書きカードは本文の組版なので、Then の記法（ルビ・縦中横など）も本文と同じく組む（固定版は記法を解釈しないプレーンテキスト）。縦書きの字送りは本文と同じ 1.05 em。タイトル欄と表示設定のタイトルは1文字ごとではなく、フォーカスを外したとき・Enter で保存する。

Go テスト（`TestCanvasCardStyle`・`TestCanvasBoardMenuAndTrash`・`TestCanvasBoardOrderTrashAndRestore`）で、表示設定の保存と Undo、既定値の適用、縦書きカードの入力、ボードの作成・並べ替え・ゴミ箱・復元・名前の変更・完全な削除を確かめた。 [表示設定](.tmp/canvas-rebuild-20261129/go/canvas-style.png) · [縦書きカード](.tmp/canvas-rebuild-20261129/go/canvas-vertical-cards.png) · [ボードの一覧](.tmp/canvas-rebuild-20261129/go/canvas-board-menu.png) · [ゴミ箱](.tmp/canvas-rebuild-20261129/go/canvas-board-trash.png)

### Canvas の文字のぼけ

利用者の実機画面（100%）で、カードの文字がぼけていた。原因は、Canvas の全体に 100% のときも「拡大1倍＋平行移動」の変形をかけていたこと。MyGo は変形の下の文字を変形行列を通した画像として置くため、パンが端数のときにデバイスピクセルからずれ、補間でにじむ。100% のときは変形をかけずに普通の要素として置き（本文と同じ描画経路）、パンはデバイスピクセルに揃えて描く。拡大率は 100% の前後 0.5% 以内なら 100% にする。表示倍率 125%・パン (180.37, 120.61) で修正前後を撮って確かめ、90%・120% でもにじまないことを見た。カードの位置がデバイスピクセルに乗ることを Go テストで確かめる。 [修正前](.tmp/canvas-rebuild-20261129/go/blur-before-zoom.png) · [修正後](.tmp/canvas-rebuild-20261129/go/blur-after-zoom.png) · [90%](.tmp/canvas-rebuild-20261129/go/blur-z09-zoom.png) · [120%](.tmp/canvas-rebuild-20261129/go/blur-z12-zoom.png)

### この順で原稿を作る

固定版の `canvasToManuscript.ts`・`canvasManuscriptContent.ts`・`canvasManuscriptActions.ts`・`CanvasToManuscriptDialog.tsx`・`ManuscriptOrderList.tsx` を移植した。選択ツールバーのボタンから、選んだテキストカード（選んだグループ内も）を、矢印の線の順（輪は上・左の早いカードで切る）で一覧にする。名前のないカードは最初から除外。一覧はつまみのドラッグ・上下・除外で並べ替え、作る先は作品とそのフォルダ（資料を除く。初期値は開いている原稿のフォルダ）。「カードごとに原稿を作る」は、カードの名前（タイトル、なければ書き出し20文字）で原稿を作り（`create_text_file` と同じく拡張子なしは .txt、同名は -2）、見出しとカードの文章の概要（改行は全角空白）を書き、作る先の並びの最後に足し、カードを原稿のファイルカード（ID・位置・大きさ・色だけを残す）に置き換える。この1段を「元に戻す」と、作ったときのままの原稿（未保存の変更もない）をゴミ箱へ移し、書き足した原稿は残す。「1本の原稿につなげる」は名前（初期値はボード名）を聞き、カードのあいだを空行、タイトルを `## タイトル` にした原稿を作り、フロントマターに `sourceCards`（`ボード名#カードID`）を書いて開く。原稿のファイルカードは、固定版の `fileCardView` と同じく本文ではなく概要を表示するようにした。

固定版の TS を esbuild で実行し（`.tmp/aux/tauri-canvas-manuscript-check.mjs` → `testdata/tauri_canvas_manuscript.json`）、並び順3通り、名前7通り（タイトルあり・なし）、カードごとの原稿4通り（YAML の引用を含む）、1本につなげた原稿2通りが Go と一致した。画面の操作（並べ替え、カードごとの作成と置き換え、Undo でのゴミ箱移動、1本の原稿の作成と表示）は Go テストで確かめた。

固定版と違う点：作ったあとの通知の「元に戻す」ボタンはなく、Canvas の「元に戻す」から戻す。抜粋は固定版の正規表現の誤り（`/s+/g` が英字の s を消す）をまねず、空白をまとめる。スレッドは Go にないので、置き換えたカードの子を外す処理はない。 [一覧](.tmp/canvas-rebuild-20261129/go/canvas-manuscript-dialog.png) · [置き換え後](.tmp/canvas-rebuild-20261129/go/canvas-manuscript-cards.png)

### Canvas のスレッド

固定版の `canvasThreads.ts` と、`CanvasWindowApp.tsx` のスレッドの扱い（ドラッグの終わり、`threadPath`、`canvasThreadToggle`、`isThreadChild`・`isThreadDropTarget`）を移植した（`canvas_threads.go`）。カードの JSON には固定版と同じ `threadParentId`・`threadOrder`・`threadCollapsed` を保存する。

- テキストカード1枚をドラッグして、別のテキストカードの本体（外側 20 DIP まで）で離すと、そのスレッドの最後に入る（親の左 +28、スレッドの下 +16 に移り、子の部分木も一緒に動く。閉じていた親は開く）。ドラッグ中は入る先のカードを成功色の枠と「ここにまとめる」で示す。
- スレッドの子を動かすと、スレッドの範囲（外側 72 DIP、下はカードの高さ＋16 まで）を出たら外れ、出なければ元の位置へ戻る。どちらも1段の履歴で、状態欄に固定版と同じ文言を出す。
- 親を動かすとスレッド全体が動く。親の下の「▾ 件数」「▸ 件数」で開閉し（件数は孫も含む）、閉じたスレッドのカードと、その線・接続線は出さず、範囲選択にも入らない。
- 子の左に 3 DIP の線と淡い影、親の左から子へ折れ線（幅 2.5）を描く。子を持つカードは下の余白を 20 にする。
- カードを消すと子はスレッドから外れ、「投稿にする」「カードごとに原稿を作る」で置き換えたカードの子も外れる（固定版の `convertCards`）。複製は親子をまとめて写す。

固定版の TS を実行した結果（`.tmp/aux/tauri-canvas-threads-check.mjs` → `testdata/tauri_canvas_threads.json`）と、子孫・閉じて隠れるカード・ドロップ先8通り・外れる判定6通り・入れたあとの配置5通りが一致した。画面の操作は Go テスト（`TestCanvasThreads`）で確かめた。 [ドロップ先の表示](.tmp/canvas-rebuild-20261129/go/canvas-thread-drop.png) · [スレッド](.tmp/canvas-rebuild-20261129/go/canvas-thread.png)

### Canvas の資料カード・ノートのファイルカード・他作品へのボード移動（2026年11月30日）

固定版の `canvasTypes.ts`・`CanvasWindowApp.tsx`・`canvas.css`・`canvasFileWriter.ts`・`utils/libraryTransfer.ts`・`ReferenceLayer.tsx`・`src-tauri/src/library.rs`・`src-tauri/src/lib.rs` に合わせて、Canvas の残り3機能を移植した（`canvas_references.go`・`internal/document/canvas_references.go`・`internal/document/board_transfer.go`）。

- 資料カード：画像・PDF（go-pdfium）・テキスト／Markdown のプレビュー、種別ラベル（`TXT`・`MD`・`IMAGE`・`PDF`・`FILE`）と `import` 表示、フッターの相対パスとサイズ表記、欠損ファイルの薄色表示と空プレビュー（K7）、廃止された `scope: "global"` の非表示に対応。ファイルツリーの画像・PDF 行のドラッグ＆ドロップと、別ウィンドウのトップバー「資料を追加」ポップオーバー（検索付き、資料→ノート→原稿→投稿の順）から追加できる。ファイル・フォルダーの改名・移動時にボード内の `file`・`reference` パスを自動追従する（`RetargetCanvasBoards`）。
- ノートのファイルカードとインライン編集：作品の素材フォルダー配下を `Project.FileRole` で正確に「ノート」と判定し、閉じたノートは本文（フロントマター除去）を表示・ダブルクリックまたは Enter でインライン編集（BOM・CRLF・フロントマターを保持して保存、外部変更時は書き込み中止）、タブで開いているノートは薄色で表示専用としダブルクリックでそのタブへ移動する。原稿カードの概要も同様にインライン編集でき、タブが開いている原稿はタブのフロントマターへ反映する。ファイルツリーからノート・原稿（複数選択含む）をキャンバスへドロップして配置できる。
- 他の作品・ライブラリ直下へのボード移動・コピー：ボード一覧メニューに「移動・コピー」ボタンを追加し、同一ライブラリ内の送り先（作品からはライブラリ直下→他作品、ライブラリ直下からは各作品）、方法（コピー／移動）、ボード上の資料（コピー／外す）を選ぶモーダルを実装。ファイルカードは表示していた本文・概要を持つテキストカードへ変換し、資料コピー時は送り先の `<素材>/資料/`（またはライブラリ直下の資料フォルダー）へ重複しない名前でコピーしてパスを書き換え、送り元にない資料カードと接続線は外す（K8）。移動時は元のボードをゴミ箱へ移す。

固定版の TS（`libraryTransfer.ts`・`retargetCanvasReferenceNodes`）を Node で実行した結果（`.tmp/aux/tauri-canvas-transfer-check.mjs` → `testdata/tauri_canvas_transfer.json`）と、参照パス抽出・ファイルカード変換・資料書き換えと欠損除外・パス付け替えが一致した（`TestCanvasTransferMatchesTauri`）。実ライブラリの往復・重複付番・別ライブラリ拒否は `TestCanvasTransferBetweenWorksAndLibrary`、画面操作と描画（画像・PDF・テキスト・欠損資料カード、ノート・原稿インライン編集とバイト列保持、タブ移動、ツリーからのドロップ、別ウィンドウの「資料を追加」ポップオーバー、移動・コピーモーダル）は `TestCanvasReferenceCardsAndNoteFileCards`・`TestCanvasBoardTransferModal` と PNG で確かめた。残る違い：ファイルカードの書き戻しは 500 ms 遅延ではなくフォーカス離脱／Esc 時に実行し、外部変更衝突時はモーダルではなく状態欄に通知して書き込みを止める。資料カードの PDF プレビューは1ページ目の静止画表示。 [資料・ノートカード](.tmp/canvas-extras-20261130/canvas-refs-and-notes.png) · [別ウィンドウの資料追加](.tmp/canvas-extras-20261130/canvas-detached-insert.png) · [移動・コピーモーダル](.tmp/canvas-extras-20261130/canvas-transfer-modal.png)

### コルクボード（2026年11月30日）

固定版の `Corkboard.tsx`・`corkboard.css`・`corkboard/synopsis.ts`・`corkboard/synopsisWriter.ts`・`App.tsx` に合わせて、コルクボードを移植した（`corkboard.go`）。

- トップバーの画面モード切替に「コルクボード」（4枚グリッドの `corkboard` アイコン）を追加。コルクボード表示中は文書タブ・集中表示・左右分割を閉じ、対象フォルダー（選択中フォルダー → 開いている原稿の親フォルダー → 作品直下）直下の原稿だけをバインダー順で `repeat(auto-fill, minmax(200px, 1fr))`・gap 16 DIP のカードに並べる（サブフォルダーと素材は除外）。
- 各カードにファイル名（`.txt` のみ拡張子非表示）、進捗マーク（`未`/`執`/`推`/`完`/`ア` と色・ツールチップ）、概要、文字数（設定の空白・コード集計に従う）を表示し、ヘッダーにフォルダー名と「N ファイル · X字」を出す。
- 概要はクリックまたは Enter でインライン編集（改行除去、Enter／フォーカス離脱で保存、Esc で取消）。タブで開いている原稿はタブのフロントマターを直接更新し（本文 Undo 履歴は不変）、閉じた原稿は BOM・CRLF・本文・未知プロパティを保持して保存する。外部変更時は固定版と同じ確認ダイアログ（「ファイルの内容を読み込む」／「この概要で上書きする」）を出し、上書き時は最新の本文を保って概要だけ書き戻す。読み取り専用（複数行ブロック・リスト・真偽値）と壊れた YAML は編集不可。
- カードのドラッグ＆ドロップ（左半分＝前／右半分＝後、外側に 2 DIP のアクセント線）で `.then/project.json` の並び順を保存。コルクボード中にバインダーやパンくずで別の原稿フォルダーを選ぶと対象フォルダーを切り替え（閉じていれば展開）、表示中のフォルダーや素材フォルダーは通常の開閉に落とす。カード見出しのダブルクリックや Enter、ツリーのファイル選択・検索・見出しジャンプで本文へ戻る。

固定版の TS（`corkboard/synopsis.ts`・`corkboard/synopsisWriter.ts`）を esbuild 経由で実行した結果（`.tmp/aux/tauri-corkboard-check.mjs` → `testdata/tauri_corkboard.json`）と、読み取り8通り・書き込み8通り・外部変更競合の上書きフローが一致した（`TestCorkboardMatchesTauri`）。画面の操作と描画（ライト・編集中・ダーク・狭幅125%の4状態、BOM+CRLF 保存、Esc 取消、タブ更新、読み取り専用拒否、外部変更ダイアログ、ドラッグ並べ替え、フォルダー切替、ダブルクリック遷移）は `TestCorkboardViewEditReorderAndNavigation` と PNG で確認した。コードだけで確認した経路：上書き時の再競合トースト、パンくずからのフォルダー切替、見出しクリックでの本文復帰。残る違い：カード全体の空白ではなくヘッダー／フッターのダブルクリックまたは Enter で本文を開く点、編集中の概要欄は 3〜10 行の範囲で自動伸縮する点。 [ライト](.tmp/corkboard-20261130/go-corkboard-light.png) · [編集中](.tmp/corkboard-20261130/go-corkboard-editing.png) · [ダーク](.tmp/corkboard-20261130/go-corkboard-dark.png) · [狭幅](.tmp/corkboard-20261130/go-corkboard-narrow.png)

### エディタ入力・フローティングカードテーマ・タブ下線・キャンバス初期位置の修正（2026年11月30日）

- グラデーション＋ラジアルグロー付きテーマ（Flat・Promise・Bronze・Moss・Violet・Rose）で、`body_links.go` の `Absolute()` なラジアル背景ボックスが本文エディタの前面に重なってクリック・フォーカス・矢印キー・ホイールスクロールをすべて奪っていた不具合を修正。ラジアル層を別キー＋`ZIndex(0)`、本文コンテナを `ZIndex(1)` に分離し、`split.go` から渡していた `c.Key(tab)` の重複伝播も解消した。
- 固定版 `shared-variants.css`・`index-card.css`・`night-library.css` に合わせ、Flat・Promise・Standard・Minimal・Bronze・Moss・Violet・Rose・Aplil・Blossom ほか32種のフローティングカード系テーマで、本文エリア外周に `--canvas-bg` と 8 DIP 余白、本文カードに `--radius-card` 角丸クリップ・`--card-float-shadow`・枠幅（`index-light`/`night-library-dark` 1 DIP、`mono-press-light` 2 DIP）を適用した（`theme_picker.go`・`app.go`）。
- アクティブタブのアンダーラインを独立 2 DIP ボックスから `bar.Draw` の下端 1 DIP ラインへ変更し、125% 表示等での太すぎを解消した（`app.go`）。
- キャンバス初回表示で `pendingFit` を有効化し、既定パン `(180, 120)` でカードが左上や画面外に見切れるボードは自動で `fitCanvas()` するように修正。さらに `boardSelected` の初フレーム `v.width == 0` による左上 `(0, 0)` 飛び、`port.PointerPosition()` の `ok == false` 時の `(0, 0)` 上書き・誤パン、`fitCanvas` への非表示カード混入を修正した（`canvas_board.go`）。
- `TestGradientThemesEditorInputScrollAndFloatingCard`・`TestCanvasInitialPositionFitsOffscreenAndSelectedCards` と PNG で確認。 [Flat ライト 100%](.tmp/ui-fixes-20261130/go-flat-light-100.png) · [Flat ライト 125%](.tmp/ui-fixes-20261130/go-flat-light-125.png) · [Flat ダーク](.tmp/ui-fixes-20261130/go-flat-dark.png) · [Promise ライト](.tmp/ui-fixes-20261130/go-promise-light.png) · [負座標自動フィット](.tmp/ui-fixes-20261130/go-canvas-negative-autofit.png)
- 角丸カードのスクロールバークリップ対策として、カードの角丸半径に応じてスクロールバーの描画・操作領域の両端を内側へインセット（`radiusCard * 0.85`）し、グラデーションテーマではガター背景を透過、角丸時はホバー・ドラッグ時のみインセット内に丸端トラックを表示するようにした（`internal/editor/scrollbar.go`・`body_links.go`）。
- 行罫線（`showLineRules`）とタイプライターガイドが非整数行ピッチや 125% 等の表示倍率でサブピクセル境界をまたいで太さにムラが出る問題を、幅 `1 / scale`（物理 1px）かつデバイスピクセル丸め（`math.Round(v*scale)/scale`）で解消した（`internal/editor/draw.go`）。`TestLineRulesUniformAndRoundedScrollbar` で 125% 縦書きの描画画素を走査し全行 1px 均一とインセットスクロールバーのクリック動作を確認、縦書き 100%・125% と横書き 125% を PNG で目視確認した。 [行罫線・角丸スクロールバー 125%](.tmp/ui-fixes-20261130/go-line-rules-flat-125.png) · [横書き 125%](.tmp/ui-fixes-20261130/go-line-rules-flat-horizontal-125.png) · [縦書き 100%](.tmp/ui-fixes-20261130/go-line-rules-flat-100.png)

### 校正（2026年11月30日）

固定版の `src/proofread/` 全ファイル（`engine.ts`・`context.ts`・`rules.ts`・`terms.ts`・`candidates.ts`・`ruby.ts`・`sources.ts`・`misuseData.ts`・`ijidokun.ts`・`ijidokunData.ts`・`ijidokunExtra.ts`・`homophones.ts`・`homophoneData.ts`・`topicPredicate.ts`）、`ProofreadPane.tsx`・`ProofreadDictionary.tsx`・`focusProofread.css`・`storedStateModel.ts`・`src-tauri/src/lib.rs` に合わせて、校正エンジンと校正パネルを移植した（`internal/proofread/`・`internal/document/proofread.go`・`proofread_panel.go`）。

- 校正エンジンと辞書：全13ルール（話し言葉の混入、漢字を開く、一文の長さと読点、重複表現・冗長表現、約物の使い方、表記のゆれ、語句の誤用、敬語の誤り、文体の混在、辞書の表記ゆれ、異字同訓の使い分け 128項目 1,220語、同音異義語の使い分け 34組、主述の対応）と、コードブロック・コメント行・見出し記号・URL・ルビ・Then記法・会話文のマスク、辞書の一括入力／マージ／書き出し／候補抽出（ルビ・敬称・片仮名語）を実装。指摘キー（`${ruleId}:${utf16From}:${match}`）と列番号は Tauri と互換な UTF-16 基準を保ちつつ、エディタの選択・置換にはルーンオフセットを使う。
- 校正パネルと永続化：下部ランチャー・タスクバー・`floatingPanels`（ID `"proof"`）に「校正」パネルを追加。320 ms デバウンス後の自動検査、「指摘」タブ（ルール絞り込みチップ、ジャンプ＆選択、ワンクリック置換、無視・戻し、カード内からの辞書登録）、「ルール」タブ（一文の目安・読点数・会話文除外・ルール単位およびサブチェック単位の切替・12件超サブチェックの折りたたみ・出典展開）、「辞書」タブ（プロジェクト／共通切替、一括入力、原稿から候補を出す、一覧の検索・種別絞り込み・並び順・インライン編集・範囲移動、TSV ファイルの保存・読み込み）を実装。設定（`settings.proofread`）と共通辞書（`proofreadTerms`）は `app-state.json`、プロジェクト辞書（`proofreadTerms`）とファイル別無視リスト（`proofreadIgnored`）は `.then/project.json` に他の未知項目を保ったまま保存し、ファイルの改名・移動・削除時は `proofreadIgnored` のパスキーを追従・削除する。

比較と確認：固定版の TS を Node で直接実行した結果（`.tmp/aux/tauri-proofread-check.mjs` → `.tmp/aux/tauri-proofread-expected.json`）と、全13ケース（指摘112件のキー・オフセット・行・列・文言・置換候補・補足・抜粋）、辞書一括入力・マージ・書き出し・検証、候補抽出が完全一致した（`TestProofreadMatchesTauri6b8766b`・`TestNormalizeSettingsAndSurrogateOffsets`）。パネル操作・永続化・ファイル改名／削除追従・レイアウト復元は `TestProofreadPanelIssuesRulesAndDictionary`・`TestProofreadIgnoredRetargetOnRenameAndDelete`・`TestAuxPanelLayoutRestore` と PNG 5枚（ライト指摘・ライトルール・ライト辞書一括＆候補・ダーク辞書一覧編集・狭幅ダーク指摘）で確認した。

コードだけで確認した経路：OS のファイル保存／選択ダイアログの実機表示、ウィンドウ復帰時の他デバイス同期によるプロジェクト辞書・無視リスト再読込、指摘600件超過時の打ち切り注記表示。残る違い：表記順ソートは JS の `localeCompare("ja")` ではなく清音かな五十音＋コードポイント比較（`compareJa`）、一括入力欄は等幅フォント指定なし、一文の目安・読点数の入力欄はスピナーボタンなしの直接数値入力。 [指摘（ライト）](.tmp/proofread-20261130/proofread-issues-light.png) · [ルール（ライト）](.tmp/proofread-20261130/proofread-rules-light.png) · [辞書・候補（ライト）](.tmp/proofread-20261130/proofread-dict-bulk-light.png) · [辞書・編集（ダーク）](.tmp/proofread-20261130/proofread-dict-list-dark.png) · [指摘（狭幅ダーク）](.tmp/proofread-20261130/proofread-issues-narrow-dark.png)

### エクスポート（投稿用テキスト・DOCX・PDF）（2026年12月1日）

固定版の `src/export/` 全ファイル（`types.ts`・`exportSource.ts`・`documentExport.ts`・`linkedDocument.ts`・`vivliostyleHtml.ts`・`wordprocessingMl.ts`・`frontMatterStore.ts`・`exportHostActions.ts`・`submission/`）、`src-tauri/src/export_front_matter.rs`・`src-tauri/src/lib.rs`（`export_pdf_vivliostyle`）、`src/components/export/`（`LinkedExportScreen.tsx`・`ExportTopbar.tsx`・`ExportSourceSelector.tsx`・`SubmissionExportPanel.tsx`・`exportStudio.css`）に合わせて移植した（`internal/export/`・`internal/export/vivliostyle/`・`internal/document/export.go`・`export_pdf.go`・`export_actions.go`・`export_screen.go`）。

- 投稿用テキスト：カクヨム・小説家になろう（傍点1文字ずつルビ化／解除）・プレーンテキストの3方式、見出し扱い3種、ファイル間区切り（空行2行・`＊　＊　＊`・任意文字列）、CRLF／LF、警告5種（未対応青空注記・ルビ上限・入れ子装飾・記号衝突・装飾解除）、書記素分割（`uniseg`）、クリップボードコピーとファイル保存、設定の `app-state.json` 保存を実装。
- DOCX：Go 標準 `archive/zip` による自前 OOXML 生成で、縦書き（`tbRl`）／横書き、ルビ（`w:ruby`・`hpsRaise`）、傍点（`w:em`）、縦中横（`w:eastAsianLayout`）、見出し・揃え・段組・柱・ノンブル、文字表紙・画像表紙（`word/media/cover.{png,jpeg}`＋重ね文字）、目次（`TC`/`TOC` フィールド・`updateFields`・見開き偶数ページ調整）を実装。
- PDF とプレビュー：`.map` を除いた Vivliostyle Viewer（13ファイル、約 1.13 MB）を `embed.FS` に同梱し、`mygo.Protocol.Handle("thenexport", ...)` 経由で配信（WebView2 の `http://app.thenexport.localhost` マッピングに合わせ、ページ内 URL はすべてルート相対パス `/doc/...`・`/cover/...`・`/image?...`・`/done?...` で統一）。印刷プレビューは `ui.WebView` に同梱 Vivliostyle Viewer を直接表示し、PDF 書き出しは隠し MyGo ウィンドウ＋ `Page().PrintToPDF` で外部ブラウザ非依存に出力する。
- 前付けと設定：作品ごとのタイトル上書き・副題・著者名・表紙／目次設定を `.then/project.json` の `exportFrontMatter` に、表紙画像を `.then/export/cover.<ext>` に他の未知項目を保ったまま保存（`toc.depth` も Tauri 互換の `"file"`／数値 `1`・`2` 形式で往復）。前回レイアウト・保存済みプリセット・直前の前付け・投稿用設定は `app-state.json` に保存。入口はトップバー画面モード切替「書き出し」とファイルメニュー「エクスポート」。

比較と確認：固定版の TS を Node で直接実行した結果（`.tmp/aux/tauri-export-check.mjs` → `testdata/tauri_export_expected.json`）と、ソース読み込み（BOM・フロントマター・未閉じ判定・字数）、投稿用テキスト5通り（本文・字数・全警告）、連結ドキュメント3通り（推定ページ数・Vivliostyle HTML・DOCX ZIP 内の全 XML および画像エントリ）がバイト単位で完全一致した（`TestExportMatchesTauri6b8766b`）。画面操作・未保存タブ反映・素材除外・欠損画像警告・DOCX/PDF/投稿保存・プリセットと `.then/project.json` 永続化・再起動復元は `TestExportStudioPrintDocxPdfAndSubmission`・`TestExportFrontMatterPersistence` と PNG 5枚で確認した。さらに Windows 実機の WebView2 で `TestLiveVivliostylePrintToPDF`（`THEN_VERIFY_LIVE_PDF=1`）を実行し、同梱 Vivliostyle Viewer と `Page().PrintToPDF` により B6 縦書き・表紙・目次（自動ページ番号）・ルビ・ごま傍点・縦中横・太字を含む6ページの PDF（105,173 bytes）が生成されることを `go-pdfium` レンダリング PNG で目視確認した。

コードだけで確認した経路：OS の保存／ファイル選択ダイアログの実機表示、WebView2 埋め込みプレビューの実画面操作、外部 HTTP/HTTPS 画像の読み込み。残る違い：大容量の Noto CJK OTF（計約 39 MB）はバイナリ肥大を避けるため未同梱とし、実行ファイル隣の `fonts/` に配置されていれば自動配信し、未配置時はシステム日本語フォントスタック（游明朝／游ゴシック・ヒラギノ等）へフォールバックする点、別ウィンドウ起動（`exportOpensInWindow`）はメイン画面内スタジオ表示に統一している点。ファイル一覧の並び替えは `⋮⋮` ハンドル付き行のドラッグ＆ドロップ（上／下挿入線表示）と `▲`/`▼` ボタンの両方に対応し、上下方向のドラッグ並べ替えを `TestExportStudioPrintDocxPdfAndSubmission` と PNG で確認した。 [印刷初期（ライト）](.tmp/export-20261201/go-export-print-initial-light.png) · [プレビューと表紙・目次](.tmp/export-20261201/go-export-print-preview-frontmatter.png) · [ドラッグ並べ替え](.tmp/export-20261201/go-export-drag-reorder.png) · [投稿用テキスト（ライト）](.tmp/export-20261201/go-export-submission-light.png) · [書き出し完了（ダーク）](.tmp/export-20261201/go-export-complete-dark.png) · [狭幅ファイル一覧](.tmp/export-20261201/go-export-narrow-files.png) · [実機PDF 表紙](.tmp/export-20261201/live-pdf-page-1.png) · [実機PDF 目次](.tmp/export-20261201/live-pdf-page-3.png) · [実機PDF 本文1](.tmp/export-20261201/live-pdf-page-5.png) · [実機PDF 本文2](.tmp/export-20261201/live-pdf-page-6.png)

### Go ネイティブプラグイン基盤と Ticket プラグイン移植（2026年12月1日）

利用方針に合わせ、WebView／iframe を前提とする JS プラグイン実行系を廃し、MyGo Native UI で直接描画する **Go ネイティブプラグイン基盤**（`internal/plugin/`・`plugins_host.go`・`plugins_modal.go`）と、実運用中の `Ticket` プラグイン（`../then/docs/ticket`、ID `example.todo-board` v2.2.4）の完全 Go 移植版（`internal/plugin/ticket/`）を実装した。

- アーキテクチャ（WebView 不使用）：各プラグインは `plugin.NativePlugin` を実装し、ホストから権限付き `plugin.Host` を受け取る。ビュー・全画面・モーダルは HTML/CSS/JS ではなく MyGo の `func(c *ui.Context)` でネイティブ描画し、テーマ（ライト／ダーク66種）とフォント設定を自動で引き継ぐ。有効・無効は `app-state.json` の `disabledPlugins` に保存し、管理モーダル（`Ctrl/⌘+P` →「プラグインを管理…」）から切り替え・再読み込みできる。
- データ・権限・アンカー互換：Tauri 固定版 `6b8766b` の `src/plugins/` と同じ8権限（`document:read`・`document:selection`・`document:navigate`・`document:anchors`・`views`・`statusbar`・`storage`・`commands`）をホスト側で強制する。プロジェクトデータは `<project>/.then/plugin-data/<id>/storage.json`（プラグイン単位の直列化書き込み）、永続アンカーは `<project>/.then/anchors.json`（UTF-16 オフセット・180 ms デバウンス保存・作品切替/終了時フラッシュ・読めない/未知バージョンファイルの上書き抑止・ファイル/フォルダー改名移動時のパス追従）に Tauri 版と同一形式で保存するため、Tauri 版との往復互換を保ち、無効化しても作品側データは残る。
- Ticket プラグイン移植（`internal/plugin/ticket/`）：`../then/docs/ticket/main.js`（v2.2.4）の全機能を Go で再実装した。既存の `todoBoard.v1`・`ticket.current.v1`・`ticket.next-number.v1` スキーマをそのまま読み書きし、連番採番（削除後も再利用しない）、3列カンバンボード（検索・状態移動ボタン・ポインタードラッグによる列内/列間並べ替え・`＋ カードを追加`・再読込・赤バッジ付きゴミ箱モーダルでの復旧および2段階完全削除）、サイドバー浮動パネル（「未着手チケット」「進行中チケット」とインライン状態ドロップダウン）、中央配置の「チケット詳細」モーダル（タイトル・種別・状態・対象・詳細・現在のチケット指定・2段階削除・Esc/背景クリック閉じ）、本文選択からのチケット作成（右クリック「プラグイン」サブメニューおよび `Mod+Alt+T`）、ステータスバー中央の現在のチケット表示（クリックで詳細モーダルを開く）、作品切替時の自動再読込を実装した。既定で有効化される。

比較と確認：固定版の TS（`anchors.ts`・`keybindings.ts`・`pluginHostModel.ts`）を esbuild 経由で実行した結果（`.tmp/aux/tauri-plugin-check.mjs` → `testdata/tauri_plugin_expected.json`）と、UTF-16 サロゲートペアを含む差分計算5通り・アンカー作成/追従/再接続6通り（同点タイの `null` 返却含む）・キーバインド判定11通り・相対パス変換5通り・権限対応20通り・ビューアイコン検証7通りが完全一致した（`TestPluginCoreMatchesTauri6b8766b`）。Ticket の Tauri 互換 `storage.json` 読み込み・採番・CRUD・並び替え・ソフト削除/復旧/完全削除・現在のチケット同期・作品切替は `TestTicketLifecycleAndTauriStorageCompat` で確認した。ホストの8権限強制・永続アンカー追跡/破損保護・リネーム追従、管理モーダル（ライト/ダーク・無効化/再有効化とデータ保持）、選択範囲からの詳細モーダル・サイドバー浮動パネル・ステータスバー・カンバン画面（ライト/ダーク）・ゴミ箱モーダルは `TestNativePluginHostPermissionsAndAnchors`・`TestNativeTicketPluginEndToEndWithPNGs` と PNG 7枚で確認した。

コードだけで確認した経路：ポインタードラッグによるカンバンカードの列間移動の実機操作（ロジックは `ReorderTask` 単体テストで確認済み）。残る違い：サードパーティの WebView/JS プラグインの動的読み込みは行わず Go ネイティブプラグイン方式としている点、およびプラグインパネルの最小化・復元アニメーション（190 ms）と浮動パネルの透過フェード（140 ms）が Go では即時切替である点。 [管理モーダル（ライト）](.tmp/native-plugins-20261201/native-plugin-manager-light.png) · [管理モーダル（ダーク）](.tmp/native-plugins-20261201/native-plugin-manager-dark.png) · [チケット詳細モーダル](.tmp/native-plugins-20261201/native-ticket-detail-modal-over-editor.png) · [サイドバーパネルとステータスバー](.tmp/native-plugins-20261201/native-ticket-sidebar-panel-light.png) · [カンバン画面（ライト）](.tmp/native-plugins-20261201/native-ticket-board-light.png) · [カンバン画面（ダーク）](.tmp/native-plugins-20261201/native-ticket-board-dark.png) · [ゴミ箱モーダル](.tmp/native-plugins-20261201/native-ticket-trash-modal.png)

### 段階6：Tauri 版からの設定・履歴引き継ぎと Windows 配布・共存手順（2026年12月2日）

Tauri 版 Then（識別子 `local.then`、`%AppData%\local.then\app-state.json`）から Go 版 Then Native（`%AppData%\ThenNative\app-state.json`）へ乗り換えるための読み取り専用・選択式引き継ぎ機能（`tauri_migration.go`・`tauri_migration_ui.go`・`version.go`）と、Windows のインストール・更新・共存・アンインストール・配布パッケージ生成手順（`scripts/install-windows.ps1`・`scripts/uninstall-windows.ps1`・`scripts/build-release.ps1`・`DISTRIBUTION.md`）を整備した。

- 読み取り専用の選択式引き継ぎ：Tauri 側の `app-state.json` と `templates/` を読み取り専用で検査し、5カテゴリ（最近開いた作品・ライブラリ、フォント・テーマ・エディタ設定、前回開いていたタブ・カーソル位置・ツリー開閉、共通の校正辞書、共通テンプレート）からチェックボックスで選んだ項目だけを Go 版へコピー・統合する。設定は Go 版が使用する既知キーのみをホワイトリストで正規化（ヒラギノ系フォント別名解決・未インストールフォント警告・66テーマ正規化を含む）し、`sidebarHoverMode` や `zoneModeOpacity` 等の Tauri 固有キーは Go 版へ持ち込まない。テンプレートは既存同名ファイル（Windows 大文字小文字非区別）を上書きせずスキップする。
- 入口と復旧経路：初回起動の「ライブラリを準備します」、起動ポータル、設定「ファイルと起動」、コマンドパレット（`Ctrl/⌘+P`）の4か所から開ける。実行前に既存の Go 版 `app-state.json` を同フォルダーへ `app-state.before-tauri-import-YYYYMMDD-HHMMSS.json` として自動バックアップし、完了画面に項目別の取り込み件数・注意事項・バックアップパスを表示する。完了画面の「取り込み前の状態に戻す」で、Go 版の `app-state.json`・適用済み設定・新規コピーしたテンプレートを1クリックで取り込み前へ戻せる。初回準備画面からライブラリを含む履歴を引き継いだ場合は、閉じた後に起動ポータルへ遷移して引き継いだ作品をすぐ開ける。あわせてコマンドパレットで長いファイルパスをヒントに表示した際に狭幅で行高が縦に伸びる不具合も修正した（`table_palette.go`）。
- Windows インストール・更新・共存・配布：`scripts/install-windows.ps1` は管理者権限不要で `%LocalAppData%\ThenNative\ThenNative.exe` へ配置し、Tauri 版（`%LocalAppData%\Then`・`%AppData%\local.then`）と完全に分離して共存する。既存配置がある場合は実行中プロセスを検知したうえで一時ファイル経由の原子的置換による上書き更新を行い、設定と復旧データを保持する。`scripts/uninstall-windows.ps1` は既定で設定と復旧データを保護し、`-RemoveUserData` 指定時のみ削除する。`scripts/build-release.ps1` はバージョン埋め込み付きビルド・ポータブル Windows ZIP・`SHA256SUMS.txt` を生成する。

比較と確認：固定版 `6b8766b` の `storedStateModel.ts`（`normalizeState`）を esbuild 経由で実行した結果（`.tmp/aux/tauri-migration-check.mjs` → `testdata/tauri_migration_expected.json`）と、設定・履歴・タブ・カーソル・校正辞書の読み込みと適用結果が一致し、Tauri 固有キーが持ち込まれないこと、Tauri 側ファイルの SHA-256 が不変であること、自動バックアップとロールバックが元のバイト列を復元することを単体テスト（`TestTauriMigrationMatchesTauri6b8766b`・`TestTauriMigrationReadOnlySelectiveAndTemplates`・`TestTauriMigrationInvalidAndMissingSource`・`TestTauriMigrationBackupAndRollback`）で確認した。MyGo Tester（`TestTauriMigrationSetupToPortalAndSessionRestore`・`TestTauriMigrationSettingsEntryRollbackAndNarrowPalette`）と PNG 6枚で、初回準備画面からの引き継ぎ→ライブテーマ切替→ポータル遷移→タブとカーソル位置復元、設定からの起動とロールバック、狭幅 540×520 のコマンドパレット起動を確認した。`install-windows.ps1` / `uninstall-windows.ps1` は隔離一時フォルダーで新規導入→上書き更新→設定保持アンインストールを実行して確認した。

コードだけで確認した経路：OS ファイル選択ダイアログで任意の `app-state.json` を選ぶ経路、実 Windows 環境でのスタートメニューショートカット作成と `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\ThenNative` 登録。残る違い・対象外：Tauri 版が WebView2 プロファイル（LevelDB）に持つ浮動パネル配置、および未保存編集の復旧記録は引き継ぎ対象外として画面と `DISTRIBUTION.md` に明記した。 [選択画面（ライト）](.tmp/stage6-migration-20261202/go-migration-configure-light.png) · [完了画面（ダーク即時反映）](.tmp/stage6-migration-20261202/go-migration-result-dark-theme.png) · [引き継ぎ後のポータル](.tmp/stage6-migration-20261202/go-migration-portal-after.png) · [設定「ファイルと起動」入口](.tmp/stage6-migration-20261202/go-settings-file-migration-entry.png) · [ロールバック完了](.tmp/stage6-migration-20261202/go-migration-rolled-back.png) · [狭幅 540×520](.tmp/stage6-migration-20261202/go-migration-narrow.png)

### Tauri 版ロゴ・Then Serif・OS アプリアイコンの統一（2026年12月2日）

Tauri 固定版 `6b8766b` のブランド資産（`src/assets/brand/then-logo.svg`・`src/assets/brand/ThenSerif-Oblique.woff`・`src-tauri/icons/icon.ico`・`128x128@2x.png`）を Go 版へ受け継ぎ、OS 側の実行ファイル／タスクバー／ウィンドウアイコンとポータル画面のロゴ・ワードマークを統一した（`internal/brand/`・`cmd/genwinres/`・`rsrc_windows_amd64.syso`・`rsrc_windows_arm64.syso`・`main.go`・`portal.go`・`idea_board.go`・`scripts/install-windows.ps1`）。

- `Then Serif` の埋め込みと登録：`ThenSerif-Oblique.woff`（6,920 バイト）を `//go:embed` で同梱し、純 Go の WOFF 1.0 → SFNT デコーダ（`internal/brand/woff.go`）で TrueType フォントへ展開して `ui.RegisterFont(ttf, "Then Serif")` で登録する。本文・UI フォント選択候補（`main.go` の `ui.FontFamilies()` 列挙）からは `brand.IsInternalFont` で除外し、Tauri 版と同じくロゴ専用書体として扱う。
- 起動ポータルのロゴ統一：`portal.go` のヘッダーワードマーク `"Then"` に `Font("Then Serif").FontSize(24).FontWeight(400).Italic().LineHeight(1)` を適用し（「作品一覧・スタート画面のフォント：本文フォント」選択時も `Then Serif` を維持）、左イントロの 58×58 DIP マークを従来の仮箱＋テキストから `ui.Image(c, brand.LogoSVG()).Size(58, 58)` に置き換えた。
- OS 側のアプリアイコン統一：`cmd/genwinres` で Tauri 版 `icon.ico` の全6サイズ（16・24・32・48・64・256 px PNG）を `RT_ICON`／`RT_GROUP_ICON`（ID 1）として PerMonitorV2 マニフェスト・バージョン情報とともに COFF `.syso` へ生成し、Windows ビルドへ自動リンクする。さらにランタイムでは `main.go` の `mygo.App.Dock.SetIcon(brand.AppIconPNG())` と、メインウィンドウおよび別ウィンドウキャンバス（`idea_board.go`）の `window.SetIcon(brand.AppIconPNG())` を呼び出し、Windows の DPI 対応大小タスクバーアイコン・macOS の Dock アイコン・Linux の GTK ウィンドウアイコンを統一した。`scripts/install-windows.ps1` のショートカット作成にも `IconLocation = "$TargetPath,0"` を明示した。

比較と確認：`internal/brand` 単体テスト（`TestLogoSVGAndAppIcon`・`TestWordmarkTTFAndRegisterFont`）で SVG パース・`Unsupported()` ゼロ・WOFF 1.0→SFNT 展開・`ui.RegisterFont` 登録を確認し、`cmd/genwinres` 単体テスト（`TestBuildWinResSyso`）で amd64／arm64 の `.syso` 生成を検証した。MyGo Tester（`TestBrandPortalLogoAndThenSerif`）と PNG 4枚で、ライト標準幅・開始画面本文フォント設定時・ダーク標準幅・ダーク狭幅 125% のヘッダー `Then Serif` ワードマーク（非登録フォントとの差異と設定不変性）および `then-logo.svg`（`#10233e`／`#fffbee` 画素）を確認した。またビルド済み `dist/ThenNative-writing.exe` から Windows API（`Icon.ExtractAssociatedIcon`・`FileVersionInfo`）で埋め込みアイコンとバージョン情報を実抽出し、PNG 目視確認および macOS arm64／Linux amd64 クロスビルド成功を確認した。

コードだけで確認した経路：macOS の Dock アイコン表示・Linux の GTK ウィンドウアイコン表示。 [ポータル（ライト標準幅）](.tmp/brand-logo-20261202/portal-light-standard.png) · [ポータル（開始画面本文フォント）](.tmp/brand-logo-20261202/portal-light-editor-font.png) · [ポータル（ダーク標準幅）](.tmp/brand-logo-20261202/portal-dark-standard.png) · [ポータル（ダーク狭幅 125%）](.tmp/brand-logo-20261202/portal-dark-narrow-125.png) · [EXE 抽出アイコン 32px](.tmp/brand-logo-20261202/exe-extracted-icon-32.png)

同日追加修正（ポータルロゴ位置・Windows タスクバーアイコン解像度・ソフト表記の「Then」統一）：起動ポータル 44 DIP ヘッダーでメニューアイコンの 24×24 ボックスに中央揃え（`AlignItems(ui.Center).Justify(ui.Center)`）を足し、`Then Serif`（アセント 1100/1000・ディセンダなし）の視覚中央が 43px 内側領域の中央（21.0px）へ来るよう `Margin(6, 0, 0, 0)` で補正した（補正前：メニュー y=13..23 中央 18.0・ロゴ y=7..30 中央 18.5 → 補正後：メニュー y=16..26 中央 21.0・ロゴ y=10..33 中央 21.5、`TestBrandPortalLogoAndThenSerif` で回帰検証）。Windows 実機のタスクバーでアイコンが粗く見えた原因は、実行時に `Dock.SetIcon` / `window.SetIcon` へ 256px PNG を渡していたため MyGo が `CreateIconFromResourceEx` で 32px/40px へ GDI 縮小し、`.syso` の複数サイズ `RT_GROUP_ICON`（16〜256px）を上書きしていたことだった。Windows ではランタイムの `SetIcon` を呼ばず `.syso` 由来の `LoadIconW(instance(), 1)` をそのまま使うよう修正し（macOS/Linux は継続）、`LoadIconW`/`LoadImageW` との描画比較で滑らかなアンチエイリアスを確認した。利用者向け表記はウィンドウタイトル・ポータル版表示（`Then 0.7.0`）・Tauri 引き継ぎ画面・Windows バージョン情報の `ProductName`/`FileDescription` を「Then」へ統一した。残る違い：Tauri 版との共存境界を保つため、実行ファイル名・インストール先・`%AppData%\ThenNative` はリポジトリ名と完全切替の方針確定まで維持している。 [補正後ポータル（ライト標準幅）](.tmp/brand-logo-fix-20261202/portal-light-standard.png) · [補正後ポータル（ダーク狭幅 125%）](.tmp/brand-logo-fix-20261202/portal-dark-narrow-125.png)

Go テストで、旧データの移行・資料パス・重複防止・失敗後の再試行、見出しのドロップ、線の編集、投稿化と Undo・Redo を確認した。別ウィンドウの画面は Tester で描画した。ネイティブウィンドウ間のドラッグは MyGo のプロセス内転送を使用し、実機の操作確認は次の節目に残した。 [見出しカードと接続線](.tmp/canvas-idea-migration-20261129/canvas-headings-connections.png) · [別ウィンドウの表示](.tmp/canvas-idea-migration-20261129/canvas-detached-view.png)

投稿本文の編集欄は、固定版の `contentEditable` と同様に表示幅で折り返した行数に追従する。Go では短い投稿でも3行分を確保し、10行を超えた分は欄内でスクロールする。改行を含まない長文の入力中に高さが広がることと、フォーカスを外したときの保存を Go Tester で確認した。 [投稿本文の編集中](.tmp/idea-inline-edit-20261129/go-idea-edit-wrapped.png)

## Windows の IME 候補位置と再変換（2026年11月29日）

固定版の `VerticalTextEditor.tsx` は選択を置き換える IME キーで装飾を外し、候補位置は WebView の入力処理から OS へ渡す。Go では MyGo v0.10.0 がキャレット矩形の右側に幅1 pxの候補除外矩形を渡し、その下端を候補位置に使う。縦書きでは、未確定範囲と変換開始前の選択範囲のうち画面内で見える各セルから右端・上端・下端を求め、候補の基準点を右下に移した。文字範囲そのものの問い合わせは、最初の行の実際の字幅で返す。Windows Tester で単一列・折り返し・ページ表示・前後方向の選択・横書き・取消時の座標を検証した。PNG は未確定文字の描画。 [変換中の描画](.tmp/ime-reconversion-20261129/go-ime-marked-across-columns.png) · [Microsoft の候補位置 API](https://learn.microsoft.com/en-us/windows/win32/api/immdev/ns-immdev-candidateform)

Windows への再変換用の本文は、選択を含む文脈の要求に対し、選択箇所を含む原文行の前後それぞれ最大64 UTF-16単位を返す。サロゲートペア境界では文字を二分しない。範囲と戻り値の絶対オフセット、改行を含む選択をテストした。変換中のツリー、見出し、字数と検索は変換前の確定済みスナップショットを使い、仮入力ごとの全文再解析を省いた。確定後の索引更新をテストした。Microsoft IME と Google 日本語入力が実際に表示する候補ウィンドウの座標、IME 自体が応答するまでの時間は今回未計測。 [Microsoft の再変換 API](https://learn.microsoft.com/en-us/windows/win32/intl/imr-reconvertstring)

### Windows 実機での候補画面と再変換時間

表示倍率125%の同じ Windows 環境で、縦書きの「日本」2文字を選択し、変換キーで再変換した。Go では両 IME とも候補一覧が選択語のすぐ下に出た。固定版 Tauri は Microsoft IME が選択語の左に縦書きで、Google 日本語入力が右に横書きで表示した。隔離 Tauri は1回起動し、配信 JS の SHA-256 を照合して、終了時に隔離 QA の設定を復元した。 [Go・Microsoft IME](.tmp/ime-native-milestone-20261129/go-microsoft-reconvert-2.png) · [Go・Google 日本語入力](.tmp/ime-native-milestone-20261129/go-google-reconvert-2.png) · [Tauri・Microsoft IME](.tmp/ime-native-milestone-20261129/tauri-microsoft-reconvert-1.png) · [Tauri・Google 日本語入力](.tmp/ime-native-milestone-20261129/tauri-google-reconvert-2.png)

変換キーを送ってから、5 ms の待機を挟んで画面を取り込み、候補が現れる位置の画素の変化を検出するまでを測った。値には IME、画面描画、画面取得と検出の時間が含まれる。各3回で、最初の試行も含む。Go の再変換では先頭候補の「日本」を確定し、同じ原稿を維持できることを確認した。通常の変換でも、両 IME の候補一覧は未確定語の下に出た。 [Go・Microsoft IME の通常変換](.tmp/ime-native-milestone-20261129/go-microsoft-compose.png) · [Go・Google 日本語入力の通常変換](.tmp/ime-native-milestone-20261129/go-google-compose.png)

| IME | Go の3回（ms） | 固定版 Tauri の3回（ms） |
| --- | --- | --- |
| Microsoft IME | 398、366、303（中央値366） | 候補を撮影。左側に出たため、右側を見ていた計測では未取得 |
| Google 日本語入力 | 232、133、131（中央値133） | 215、142、205（中央値205） |

Tauri の Microsoft IME 試行では、候補を検出できなかった場合のキー送信後に試料本文が変わった。候補位置の比較には、同じ語句を選択できていた初回の PNG を用いた。残る計測は次の節目で候補の左側と右側を監視して行う。 [固定版の配信資産・入力イベント・設定復元の記録](.tmp/ime-native-milestone-20261129/tauri-result.json)

## 早期に検証する依存関係

### 日本語IMEとウィンドウ

MyGoの `TextInputClient` を使い、キャレット、選択、未確定範囲、候補位置を同じ組版結果から求める。WindowsではMicrosoft IMEで候補・予測・再変換、選択範囲の置換、取消、フォーカス移動、折り返し、表示倍率の変更を確認する。MyGo Tester の合成入力と実機での候補表示をそれぞれ記録する。タイトルバーや別ウィンドウにはMyGoの公開APIを優先する。 [入力API](https://mygo.run/docs/ui/text-input-client) · [ネイティブウィンドウAPI](https://mygo.run/docs/ui/windows)

### PDF

Tauri版はVivliostyleで組版し、WebView2の `PrintToPdf` で出力する。HTML・CSS・JavaScript・WebViewを使わない条件を維持する場合、Go版には別の組版・描画経路が必要になる。縦書き、ルビ、画像、表紙、目次、ページ番号が入った複数ページを試料に、ページ数、改ページ位置、文字選択、字形欠落、プレビューとの一致を比較する。投稿用テキストとDOCXはそれぞれ独立した出力試験を作る。 [Tauri版のPDF出力処理](../then/src-tauri/src/lib.rs) · [Vivliostyleの仕様](https://docs.vivliostyle.org/en/) · [日本語組版処理の要件](https://www.w3.org/TR/jlreq/)

### 既存プラグイン

Tauri版のPlugin API v1はJavaScriptエントリを隔離したiframeで実行する。既存のプラグインをそのまま動かすには、JavaScriptと画面を実行する互換環境が必要になる。ネイティブ限定を維持する案では、保存データ・永続アンカー・コマンドなどの仕様を再利用し、拡張の画面と実行部分を移植する。既存プラグインの無改修動作まで必要な場合は、隔離実行に限って元の技術制約を変更するかを決める。どちらの場合もSelection NotesとTicketで、保存、再導入、権限外アクセスの拒否を検証する。 [Then Plugin API v1](../then/docs/PLUGIN_API_V1.md)

## Go側の設計

- 本文と編集履歴、記法と文書索引、縦横の組版、保存を共通コードに置く。MyGoの画面とOS別IME・ファイルダイアログを境界に置き、原稿と操作列だけで編集結果をテストできるようにする。
- 画面の色・寸法・文字・フォーカス表示と、メニュー・パレット・ショートカットが呼ぶコマンドを共通に定義する。同じ操作の状態やラベルが画面ごとにずれるのを防ぐ。
- ライブラリの可搬データと端末ごとの設定を分ける。原稿と `.then` の書き込みは個別に有効にし、既存データの移行はまず複製で照合する。端末設定は取り込みで対応し、試作中のTauri版とGo版は別のアプリデータ領域を使う。 [現行版の保存境界](../then/docs/PROJECT_PORTABILITY_IMPLEMENTATION_PLAN.md)

段階0で画面・機能の件数とPDF・プラグインの検証結果を揃え、工程ごとの見積もりを出す。実装済みの表示、テストでの互換確認、実機での互換確認を進捗上で区別する。

## 縦書きの行番号とタブの中クリック（2026年12月3日）

固定版の `VerticalTextEditor.tsx` と `base.css` では、縦書きの行番号の中心は段落やページ内の表示列の上端から18 CSS px 上にある。Go は番号のベースラインを9 DIP 上げ、番号の中心が列の約18 DIP 上に来るようにした。番号の書体や大きさは各版の設定に従う。

固定版の `DocumentTabs.tsx` は中ボタンの `auxclick` で対象タブを閉じる。Go も同じタブの上で押して離したときに、既存のタブを閉じる処理を呼ぶ。未保存の変更がある場合は既存の確認を表示する。

MyGo Tester で、別タブで離す・操作を取り消す・背景タブを閉じる・ホバー表示中に選択中のタブを閉じる操作を確認した。描画テストで縦書きの行番号の位置を計測し、PNG でも確認した。 [縦書きの描画](.tmp/tab-middle-line-numbers-20261203/go-vertical-line-numbers.png)

執筆画面の今後の候補は、複数の原稿を連続して編集する表示。

## 起動ポータルの右ペインスクロールと同一ファイル分割表示（2026年12月3日）

- 起動ポータルの左右独立スクロール（`portal.go`）：標準幅（760 DIP 以上）で左側のロゴ・見出し・操作ボタン列を中央固定とし、右側の「最近のライブラリ・プロジェクト」の見出しを上部固定のまま一覧部分だけを縦スクロールするように変更した（スクロールバーは右 12 DIP の余白に配置し、カード右端の矢印と重ならないようにした）。狭幅（760 DIP 未満）は従来どおり縦積みの全体スクロールを維持する。`TestStartupPortalFixedLeftAndScrollableRecentList` で 12 件の履歴に対するホイールスクロール中も左側の座標が変わらないこと、12 件目が画面内へ移動してクリックで開けること、既存の `TestStartupPortalComparison`・`TestBrandPortalLogoAndThenSerif` が通ることを検証し、ライト（先頭・スクロール後）・ダーク PNG を目視確認した。 [先頭](.tmp/portal-same-file-split-20261203/go-portal-many-top.png) · [スクロール後](.tmp/portal-same-file-split-20261203/go-portal-many-scrolled.png) · [ダーク](.tmp/portal-same-file-split-20261203/go-portal-many-dark.png)
- 同一ファイルの一時分割表示（`internal/editor/mirror.go`・`split.go`・`body_links.go`・`app.go`・`panels.go`・`table_palette.go`）：タブの右クリックメニューとコマンドパレット（`Ctrl/⌘+P`）に「同じファイルを並べて表示」を追加した。単一の `*document.Document`（本文・Undo/Redo 履歴・未保存状態）を左右の `*editor.Editor` で共有しつつ、各ペインが独立したカーソル・選択範囲・スクロール位置を保持する。非アクティブ側ペインは他方の編集時に共通前後一致のスプライス写像（`mapSpliceOffset`）でカーソル位置を補正しつつ自身のスクロール位置を維持し、クリックまたは見出し押下でアクティブ側を入れ替える（`tab.editor` が常に操作中のペインを指すため、Ctrl/⌘+F・アウトライン・書式操作・IME・自動保存・復旧がそのまま機能する）。ペイン見出しに「同一ファイル」バッジを添え、入れ替えと「分割表示を解除」（×）を既存分割と共通化した（状態ファイルには保存しない）。あわせて、連続表示の本文描画が MyGo の `.Clip()` では要素自身の `Draw` コールバックをクリップせず横書き分割時に上部のはみ出し行がペイン見出しへ透けて重なっていた不具合を、`internal/editor/editor.go` の `p.Clip(bounds, 0, ...)` で修正した。`TestMirrorSharedDocumentEditsSelectionsUndoAndLoad`（単体：独立カーソル・編集反映・オフセット追従・IME 未確定の確定切替・Undo・Load・解除）および `TestSameFileSplitEditing`（縦書きライト・横書きダーク：タブメニュー・離れた行への移動と双方編集・クリック切替・ペイン見出しへのはみ出し非発生の画素検証・Ctrl+F・入れ替え・Undo/Redo・解除・BOM/CRLF/フロントマター保持の自動保存・コマンドパレット）と PNG 2枚で確認した。コードだけで確認した経路：ページ表示中の同一ファイル分割と外部変更競合の再読込。Tauri との違い：Go 版独自の先行機能（Tauri 固定版は同じ原稿の左右同時表示を持たない）。 [縦書きライト](.tmp/portal-same-file-split-20261203/go-same-file-split-vertical.png) · [横書きダーク](.tmp/portal-same-file-split-20261203/go-same-file-split-horizontal-dark.png)
- 左右分割中のタブ切替クラッシュ修正（`app.go`・`split.go`）：`app.view` が `a.tabbar` 実行前に `tab := a.active` を保持していたため、2ファイル左右分割中にタブバーから他方のペインのタブをクリックすると `a.active` と `a.split.other` が入れ替わった同フレーム内で古い `tab` と `a.besideTab()` が同一になり、MyGo の重複キーでパニックしていた。`a.tabbar` 後に `a.dropStaleSplit()` と最新の `a.active` を取得し、`documentPanes` でも `a.active` 再取得・`beside == tab` 防御・専用キー型 `splitPaneKey` を適用した。`TestSplitTabSwitchDoesNotCrash`（ライト・Flat Light・ダークで他方タブ／第3タブ／Ctrl+Tab／ペイン見出し／閉じる／同一ファイル分割離脱）で確認。
- バージョン `0.8.0` と exe 形式インストーラー（`version.go`・`cmd/genwinres/main.go`・`rsrc_windows_*.syso`・`scripts/build-windows-installer.ps1`・`scripts/windows-installer.nsi`・`scripts/install-windows.ps1`・`scripts/uninstall-windows.ps1`・`THIRD_PARTY_LICENSES/`）：製品バージョンを `0.8.0` へ更新し、作業終了時のコミット後に Windows x64 向け NSIS セットアップ EXE（`dist/Then-0.8.0-windows-amd64-setup.exe`）をリポジトリ内のスクリプト単体で生成・検証できる手順を `AGENTS.md` と `README.md` へ組み込んだ。
- 縦書きの矢印の向き（`internal/editor/glyphs.go`・`internal/editor/glyphs_windows_test.go`）：Tauri 固定版の `writing-mode: vertical-rl` + `text-orientation: mixed`（`base.css`）および Unicode UAX #50（`Vertical_Orientation = R`）に合わせ、矢印ブロック（`U+2190..U+21FF`、`U+2794`・`U+2798..U+27AF`・`U+27B1..U+27BE`、`U+27F0..U+27FF`、`U+2900..U+297F`、`U+2B00..U+2B11`・`U+2B30..U+2B4F`、`U+FFE9..U+FFEC`）を縦書き時に `vert` を掛けず時計回りに90度回転して描画するようにした（横書き・縦中横・`\uFE0F` 付き絵文字矢印は正立を維持）。`TestVerticalArrows`（既定フォント・MS Mincho・Yu Gothic の3書体で `← ↑ → ↓` の矢じり方向と横書き・縦中横を検証）および PNG 2枚で確認した。コードだけで確認した経路：キャンバス上の縦書きカード（共通の `internal/editor` を使用）。 [縦書き](.tmp/vertical-arrows-20261203/go-arrows-vertical.png) · [横書き](.tmp/vertical-arrows-20261203/go-arrows-horizontal.png)
- 前後の原稿リンク表示（`adjacent_links.go`・`adjacent_links_windows_test.go`・`internal/editor/scroll.go`・`body_links.go`・`settings.go`・`settings_state.go`・`table_palette.go`・`app.go`）：Go 版独自の先行機能（Tauri 固定版には存在しない）。設定「執筆サポート」の「前後の原稿へのリンクを表示」（`showAdjacentManuscriptLinks`、既定オン、資料ノートでは非表示）により、本文の先頭／末尾が画面内にあるとき（ページ表示では最初／最終ページ）にバインダー順の前後原稿へ移動できる控えめなピルを表示し、`Alt+PageUp` / `Alt+PageDown` およびコマンドパレットからも移動できるようにした。`TestAdjacentManuscriptLinks`・`TestWritingSettingsRoundTrip` および PNG 4枚で確認した。コードだけで確認した経路：分割ペインの非アクティブ側での前後リンククリック。 [縦書き短文](.tmp/adjacent-links-20261203/go-adjacent-vertical-short.png) · [縦書き末尾](.tmp/adjacent-links-20261203/go-adjacent-vertical-end.png) · [横書きダーク短文](.tmp/adjacent-links-20261203/go-adjacent-horizontal-short.png) · [横書きダーク末尾](.tmp/adjacent-links-20261203/go-adjacent-horizontal-end.png)
- フォルダー単位の連続編集モード（`internal/editor/continuous.go`・`continuous.go`・`continuous_mode_windows_test.go`・`app.go`・`autosave.go`・`panels.go`・`search.go`・`properties_panel.go`・`outline.go`・`breadcrumbs.go`・`project_tree.go`・`fileops.go`・`split.go`・`table_palette.go`・`notation_dialog.go`・`tidy_dialog.go`）：Go 版独自の先行機能（Tauri 固定版には存在しない）。タブとの競合を避けるためコルクボードと同列のタブバー非表示モードとして実装し、トップバー画面モード切替「連続編集」、フォルダー右クリック「連続編集で開く」、コマンドパレット「連続編集を開く」から開ける。データ層はファイルごとの `*manuscriptTab` / `*document.Document`（既開タブはそのまま共有、未開ファイルも含め 700ms 自動保存・BOM/CRLF/フロントマター保持・外部変更競合・復旧へ統合）を正とし、表示・操作層を単一キャンバス `editor.ContinuousView` に統合。境界罫線＋ファイル名を表示し、境界横断はカーソル移動のみ（選択・削除・Undo/Redo はファイル単位）、原稿用紙・ページ表示はファイルごとに新しいページから開始。カーソル移動に追従してプロパティ・見出し・この場面・つながり・校正・パンくず・ステータスバー（`現在ファイル字数 / 合計字数`）が自動更新され、`Ctrl/⌘+F` で連続表示内の全ファイル横断検索・置換ができる。縦書き行番号表示時はファイル名を行番号より上（上余白が狭いときは下余白）へ退避させ、`Editor.reveal` / `revealImmediately` を `ContinuousView` へ委譲してクリック・設定変更・リサイズ・滑らか追従を含むタイプライタースクロールを連動させた。`TestContinuousEditingMode`・`TestContinuousTypewriterAndLineNumbers` および PNG 5枚で確認した。コードだけで確認した経路：連続編集モード中での集中表示（フルスクリーン）および外部変更競合ダイアログ。 [縦書きライト](.tmp/continuous-mode-20261203/go-continuous-vertical-light.png) · [横書きダーク・横断検索](.tmp/continuous-mode-20261203/go-continuous-horizontal-dark-find.png) · [縦書き原稿用紙ページ表示](.tmp/continuous-mode-20261203/go-continuous-manuscript-paged.png) · [縦書きタイプライター＋行番号](.tmp/continuous-mode-20261204/go-continuous-tw-linenum-vertical.png) · [横書きタイプライター＋行番号](.tmp/continuous-mode-20261204/go-continuous-tw-linenum-horizontal.png)
- 分離配色テーマのライブラリ／作品ホーム配色修正（`scope_home.go`・`theme_picker.go`・`scope_home_windows_test.go`）：Tauri 固定版の `night-library.css`・`aplil-blossom.css` では `.editorColumn` 配下（`LibraryHome`・`ScopeStartPage` を含む）が原稿面側の配色変数で解決されるのに対し、Go 版はフローティングカード背景だけ `colors.editor.Background` を塗りつつ `scopeHome` を操作部側の `theme` で描画していたため、Night Library・Blossom（Dark/Light）で文字と背景の明暗が衝突していた。`scopeHome` を `a.editorTheme` の `ui.Themed` コンテナ内で描画し、分離配色3テーマの `editorTheme` に原稿面用の `TextMuted`・`Border`・`SurfaceHover`・`Scrollbar` を設定した。`TestLibraryHomeSplitColorThemes`（3テーマで見出し文字の画素明度コントラスト ≥ 0.35 を検証）および PNG 3枚で確認した。コードだけで確認した経路：分離配色テーマでの作品ホーム（`projectHome`）および集中表示からのホーム表示。 [Night Library](.tmp/library-home-split-themes-20261204/go-library-home-night-library-dark.png) · [Blossom Dark](.tmp/library-home-split-themes-20261204/go-library-home-blossom-dark.png) · [Blossom Light](.tmp/library-home-split-themes-20261204/go-library-home-blossom-light.png)
- Go 版向けテーマ配色見直しと重複テーマ整理（`themes_data.go`・`theme_picker.go`・`chrome.go`・`app.go`・`panels.go`・`body_links.go`・`continuous.go`・`appearance_focus_windows_test.go`・`settings_state_test.go`）：Tauri 固定版（66テーマ）から Go 版の新しいレイアウトに合わせた見直しを行った。`Default`（ライト）はコントラスト比ベースで再設計し、`textMuted: #536074` を全サーフェス上で 5.22:1〜6.38:1（WCAG AA 4.5:1 以上）、`scrollbar: #8896a8` を 3.01:1、`border: #c4cdd9` およびトップバー／タブ／サイドバー／ホバーの面階層を分離した。`Orchestrating`（ライト・ダーク）は面への全面グラデーションを避けた独自の「プリズム・ヘアライン（光のライン）」設計とし、面はフラットに保ちながらトップバー下端・アクティブタブ下線・アクティブタスクバー下線（各 2px）・アクションボタン・スウォッチに NEC ブルーのグラデーションライン（`topbarAccentGrad`）を通した。また `editorBg` を持つ既存ダークグラデーションテーマで `ui.Themed` の不透明背景がエディタグラデーションを覆っていた不具合も `.Background(ui.Transparent)` で修正した。`Promise`（ライト）はエディタ背景を白基調（`#ffffff`→`#fcfdfc`→`#f3f6f4`・ラジアル `alpha: 0.055`・`canvasBg: #e4ebe7`）へ落ち着かせ、`Promise`（ダーク）はトップバーグラデーションを落ち着いた深緑（`#071b12`→`#0c3322`→`#174d36`・`topbarCaptionDark: true`）へ変更した。類似・不要の3テーマ（`Shuboku` ライト `sen-light`・`Newsroom` ダーク `newsroom-dark`・`Education` ライト `education-light`）を廃止して全63テーマ（ライト34・ダーク29）とし、旧設定との互換性のため `legacyThemeAliases` で `sen-light`→`newsroom-light`、`newsroom-dark`/`skeuo-dark`→`sen-dark`、`education-light`→`default` へ自動フォールバックする。`TestThemeRevisionsContrastGradientsAndRetirements`・`TestAppearanceSettingsAndThemePicker`・`TestWritingSettingsRoundTrip` および PNG で確認した。コードだけで確認した経路：連続編集モードでのダークグラデーション透過および実ウィンドウでの `SetWindowButtonsTheme` キャプション切替。 [Default ライト](.tmp/theme-review-20261205-prism/01-default-light.png) · [Orchestrating ライト](.tmp/theme-review-20261205-prism/02-orchestrating-light.png) · [Orchestrating ダーク](.tmp/theme-review-20261205-prism/03-orchestrating-dark.png) · [Promise ライト](.tmp/theme-review-20261205-prism/04-promise-light.png) · [Promise ダーク](.tmp/theme-review-20261205-prism/05-promise-dark.png)
- 縦書き・横書きの文字表示幅の個別設定 UI（`settings.go`・`internal/editor/editor.go`・`internal/editor/scrollbar.go`・`appearance_focus_windows_test.go`・`settings_windows_test.go`・`settings_state_test.go`）：内部の保存キー（`editorMeasureVertical`・`editorMeasureHorizontal`、30〜100%）は Tauri 固定版と同一のまま、設定「本文」に「文字表示幅（縦書き）」と「文字表示幅（横書き）」の2本のスライダーを常時並べて表示し、現在の本文方向を切り替えずに縦書き・横書き（および常に横書きの資料ノート）の文字表示幅を別々に調整できるようにした。あわせて `Editor.MeasureLimit(horizontal bool)` が `WritingView` のスクロールバー軸を含めたペイン外形（`paneWidth`・`paneHeight`）から連続表示時のスクロールバー幅（10 DIP）を差し引いて基準 px を計算するよう修正し、縦横切替の前後で px 換算値がぶれず実描画幅と一致するようにした。`TestBodySettingsMeasurePx`・`TestBodySettingsDirectionAndManuscriptWidth`・`TestWritingSettingsRoundTrip` および PNG 3枚で確認した。コードだけで確認した経路：資料ノートを開いた状態や分割ペイン表示中でのスライダー操作。Tauri との違い：Tauri 固定版は現在の本文方向に対応する片方のスライダーのみを表示する（Go 版は両方を常時表示）。 [縦書き設定](.tmp/measure-split-20261205/go-body-settings-px-vertical.png) · [独立変更後・横書き](.tmp/measure-split-20261205/go-body-settings-px.png) · [原稿用紙モード](.tmp/measure-split-20261205/go-body-settings-horizontal-manuscript.png)


## 文章テンプレート（2026年12月10日）

固定版 Tauri の `templateActions.ts` はファイルテンプレートの登録を扱う。固定版の `paletteCommands.ts` と `EditorContextMenu.tsx` を確認し、文章の保存・挿入は Go 版の追加機能として実装した。既存の新規ファイル用テンプレートとは保存先と入口を分けた。

ライブラリ直下の `.then/text-templates.json` にタイトル・本文・一階層のフォルダーを保存する。ライブラリに属さない単独の作品では、パネルに保存先の案内を出す。フォルダーを削除したときは、登録した文章を「未分類」へ移す。パネルのプレビューとコマンドパレットから、編集中の原稿の選択範囲またはカーソル位置へ挿入する。

検証には `TestTextTemplateLibraryStorage`・`TestTextTemplatePanelAndPalette`・`TestTextTemplateTargetsActiveManuscript` を使う。描画は [登録](.tmp/text-templates-20261210/text-template-register.png)・[パネル](.tmp/text-templates-20261210/text-template-panel.png)・[パレット](.tmp/text-templates-20261210/text-template-palette.png) を確認。Windows 実機での操作は次の QA に含める。

2026年12月11日、選択中の行の再クリックと「選択解除」ボタンでプレビューを閉じられるようにした。プレビューは最大96 DIPで、長い文章は枠内でスクロールできる。パネルの残りの高さは一覧に使う。プレビューの高さ、両方の入口からの解除、選び直して挿入する操作を `TestTextTemplatePanelAndPalette` と PNG で確認した。 [選択中](.tmp/text-templates-preview-20261211/text-template-panel.png) · [選択解除後](.tmp/text-templates-preview-20261211/text-template-list-only.png)

文章テンプレートのフォルダー順をライブラリごとに保存できるようにした。並べ替えモーダルの上下ボタンは「未分類」にも使える。順番を保存していないライブラリでは従来の表示順を使う。保存後はフォルダー名を変えても位置を保ち、新しいフォルダーを末尾に追加する。旧データの読み込み、保存とキャンセル、プルダウンへの反映は `TestTextTemplateFolderOrderStorage` と `TestTextTemplateFolderOrder` で確認した。 [並べ替え](.tmp/text-template-folder-order-20261211/text-template-folder-order.png)

## 脚注と側注（2026年12月12日）

固定版 `6b8766b` に脚注記法はなく、Go 独自の機能として追加した。脚注のない原稿では、投稿用テキスト・DOCX・Vivliostyle HTML の出力が固定版とバイト単位で一致することを既存の照合テストで確かめた。記法の解析・採番は `internal/notation/footnotes_test.go`、組版は `internal/vertical/footnotes_test.go`、側注の編集は `internal/editor/sidenote_windows_test.go`・`sidenote_app_windows_test.go`、出力は `internal/export/footnotes_test.go` で確かめた。PNG は `.tmp/sidenote-20261212/` と `.tmp/vivliostyle-footnotes-20261212/`。Windows 実機での側注の日本語 IME と WebView2 からの PDF 出力は未確認。


## 2026年12月19日　ファイル名による表示切り替え

固定版の常時表示・ホバー表示を残し、添付HTMLに合わせてファイル名でパンくずとタブを切り替える方式を追加した。配色とタブの操作はPR #93の実装を使用。TestTitleNavigation で往復操作、新規タブ、本文の位置を検証する。通常幅と幅480の描画を確認。OSのタイトルバーのドラッグは実機確認が残る。

Default ライトと Fluent のライト・ダークでは、ファイル名でタブを開いた場合も常時表示と同じ上角の丸みと下端の枠線なしの形状を使う。3種類の描画と下端の画素を確認。ホバー表示は変更しない。

## 2026年12月22日　表記の統一と一覧の整理

固定版と意図的に変えた点：画面の表記は「フォルダ」「リネーム」「書き出し」を「フォルダー」「名前を変更」「エクスポート」に統一した（チェックポイント比較の要約文は、照合テスト側で表記だけ読み替える）。コルクボードの進捗は文字（執・推・完・未・ア）ではなくファイルツリーと同じアイコンで示す。作品のファイルツリー下端の合計は「原稿」見出しの字数と重なるため表示せず、見出し行の字数はファイル行と右端をそろえた。

2026-12-30 行移動。固定版 6b8766b の nativeIme.ts は Selection.modify の line を使用。Go は行内の距離を字幅と見出し倍率から求め、RowAt で移動先を決める。TestVisualArrowGoal と .tmp/arrow30a/ で縦横の混在文、短行、Shift 往復を確認。側注・連続編集の境界・ページ移動への適用はコード確認。書体によって着地点の文字は変わる。
