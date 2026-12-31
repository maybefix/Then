# thennative の作業指示（常設）

この文書は、このフォルダーで作業するエージェント（Codex・Claude・Gemini など）への常設の指示です。毎回の作業の前に読み、ここに書いた方針に従ってください。作業の区切りでは、末尾の「現在地」と「次の作業」を最新の状態に書き換えてください。

## 目的と優先順位

- 執筆アプリ Then は Go と MyGo で実装します。旧実装は `legacy/tauri` に保存しています。
- **最優先は、現行の Tauri 版でできることをすべて同じようにできるようにすること**です。Go 独自の機能は、その後に足します。
- 中でも、原稿を書く画面（エディタの組版・表示・入力）を最優先にします。周辺の機能（投稿・コルクボード・Canvas など）は、そのあとに回します。
- 旧版と比較する場合は Tauri の `6b8766b2db1187a3ac7996ca0dd975b9b0a15b95` のソースを使います。`git show 6b8766b:<path>` で参照できます。`.tmp/tauri-6b8766b-read` がある環境では、展開済みのソースも使えます。
  - `../then` の作業ツリー・ブランチには触れません。fetch も checkout もしません。
  - 参照先が進んでいた場合は、差分のファイル名だけを報告します。

## 進め方（重要）

利用者は、作業に時間がかかりすぎて Tauri に合わせる項目が進まないことを問題にしています。確認の手間は、項目の重さに合わせて小さくしてください。

- 次の流れで進めます。
  1. Tauri 固定版のコード（TS・CSS）を読んで仕様を確かめる
  2. Go に実装する
  3. Go のテストを書いて通す
  4. 描画した PNG を自分の目で確かめる
  5. 次の項目へ進む
- 隔離 Tauri をネイティブで動かす試行は、項目ごとにはやりません。まとまった節目に1回だけ行います（手順は COMPATIBILITY_PLAN.md の過去の記録を参照）。
- 固定版の TS を実際に動かして照合するのは、数え方や判定規則のように値で比べられるものに限ります。`../then/node_modules` の esbuild を読み取り専用で使います（例：`.tmp/aux/tauri-char-count-check.mjs`）。
- 利用者に確認を求めるのは、方針の分かれ目だけにします。「続けて」と言われた範囲は、止まらずに進めます。
- 報告は短くします。やったこと、確かめた方法、Tauri と違う点、残りの4点です。

## 作業の約束

- C: の空きを最初に確認します。作業前や容量不足時は `go clean -cache -testcache` や再生成可能な一時ビルド出力を整理して容量を確保し、1 GB を切りそうなら止めて相談します。
- 変更した Go ファイルは gofmt をかけ、LF で保存します。
- テスト文字列の BOM は `\uFEFF` のエスケープで書きます。
  - 書き込みツールがエスケープを BOM の文字そのものに変えることがあります。書いた後にバイトを確かめ、混入していたら node でエスケープに戻します。
  - 置換後の文字列は `String.fromCharCode(92)+"uFEFF"` のように組み立てます。シェルのエスケープ経由だと元に戻ってしまいます。
- Windows の Git Bash では、ヒアドキュメントやバッククォートを含む node・sed のワンライナーが壊れやすいです。編集用スクリプトはファイルに書いてから実行します。
  - JS のテンプレート文字列の中では、Go の正規表現の `\[` などが落ちます。書いた後に確認してください。
  - node スクリプトの文字列に書いた `\\n` が、実際の改行になって書き込まれたことがあります。エスケープを含む文字列は、既存の定数から切り出すか、`String.fromCharCode(92)` などで組み立てます。
  - JS の `replace` の置換文字列では、`$'` や `$&` が特別な意味を持ちます（`$'` は一致した箇所より後ろの全文に置き換わります）。`$` を含む文字列を入れるときは、`s.replace(a, () => b)` のように関数で渡します。
- C: が足りないときは、何も消さずに `GOCACHE`・`GOTMPDIR`・`TMP`・`TEMP` とビルドの `-OutDir` を E: に向ける（`E:\then-build-work`）。E: は exFAT でハードリンクを作れず、`go test` は一時フォルダーに GOTMPDIR を使うので、テストは `go test -c -o E:\...` で作ったバイナリをパッケージのフォルダーで `GOTMPDIR` なしに実行する（`E:\then-build-work\runall.sh`）。ページファイルも C: にあり、コンパイラーがメモリ不足（errno 1455）で落ちるときは `GOFLAGS=-p=1`・`GOMAXPROCS=1`・`GOGC=25` にする。NSIS は `.tmp/nsis-3.13-portable/nsis-3.13/makensis.exe` を `-Makensis` で渡す。
- 変更したファイルの改行（LF）や BOM は、node でバイトを数えて確かめます（Git Bash の grep は CR を正しく数えないことがあります）。
- 仕上げの手順（現在の開発版は `0.8.2`）
  - `go test -count=1 ./...` を通す
  - 更新した内容（`AGENTS.md`・`README.md`・`COMPATIBILITY_PLAN.md` の更新を含む）をコミットする
  - `scripts/build-release.ps1 -AllPlatforms` で `dist/Then.exe` と Windows x64 配布 ZIP を作成し、`scripts/build-windows-installer.ps1 -PackagePath <ZIP>` で NSIS セットアップ EXE をビルドする。版番号は `internal/release/VERSION` で管理し、変更時は先に `go generate .` で `.syso` を更新する。
  - macOS arm64 と Linux amd64 のクロスビルドも確認する（手順は CONTRIBUTING.md）
- 記録の書き方
  - README.md はアプリの紹介、導入、主要機能と案内先に絞ります。作業ごとの追記はせず、版ごとの変更は CHANGELOG.md と docs/RELEASE_<版番号>.md、操作手順は docs/QUICKSTART.md、実験や検証の記録は COMPATIBILITY_PLAN.md に書きます。
  - COMPATIBILITY_PLAN.md には、比較の結果、コードだけで確かめた経路、残る違いを書きます。
  - PNG とログは、前回のものと取り違えない名前にします。

## MyGo の注意

- `ui.Text(...).LineHeight(v)` や TextArea の `LineHeight` は、文字サイズに対する倍率です。Tauri の CSS の `line-height: 18px` を移すときは、文字サイズで割ります（12px の文字なら 1.5）。px のまま渡すと、行が極端に高くなります。テストでは気づきにくく、PNG で見つかりました。
- 要素の大きさがおかしいときは、使い捨てのテストで `AccessAll()` の範囲を出して確かめます。
- パレットやメニューのボタンの `OnClick` は、フレームの外で実行されます（コマンドパレットの app 系コマンドで再発。`stay` の付いたものだけ本文へ戻す）。閉じたときの後始末を描画の中に書くと、次のフレームで早期 return されて届きません。本文へフォーカスを戻すなどの処理は、実行する関数の中で行います。
- `style.Width(style.Fill)` と横方向の `style.Margin` を同じ要素に付けると親幅から右へはみ出します。内側の余白は外側コンテナの `style.Padding` で取ります。

## MyGo Tester の注意

- `HoldModifiers` は、ポインター操作の修飾キーに反映されません。
  - 修飾キー付きのクリックは `ClickWith` / `ClickAtWith` を使います。
  - 修飾キー付きのドラッグは、単体テストか editor パッケージ内で確かめます。
- `Press` / `Release` は修飾キーを0として送ります（`HoldModifiers` の後でも、押した時点で上書きされる）。修飾キー付きの余白ドラッグ（Canvas の範囲選択など）は、確定処理を直接呼んで確かめます。
- `Pressed()` はポインターが要素の外へ出ると false になります。ドラッグの継続は `PressedButton()` で判定します（Canvas の `canvasHeld`）。
- 飾りとして `Position(Absolute)` で重ねる枠や線には `PassThrough(true)` を付けます。付けないと下の本文へホイールやクリックが届きません（Modus・Console の `tuiFocusLine` で、本文がスクロールしなくなった）。
- `HandleInput` は押下を祖先の要素へ渡すので、子のボタンの押下まで奪います。ホイール専用にし、押下は要素ごとの `Pressed` で扱います。
- `c.Key(...)` は入れ子になりません。同じ親の下に並ぶ要素には、ID を含む別々のキーを付けます。
- MyGo の `Transform` の下の文字は画像として置かれ、平行移動が端数だとぼけます。倍率1倍なら変形をかけず、位置をデバイスピクセルに揃えます。
- 縦書きの文字表示は MyGo にはありません。縦書きが要るときは本文の組版（`internal/editor` の Editor）を使います（Canvas の縦書きカードが例）。
- Tester の時計は止まっています。`c.After` / `c.Now` に頼る処理は `view.Advance(d)` で進めます。
- `AccessByRole` で取る行ボタンの Description には、行の名前と改行が前に付きます。ツリーの行はパス（Tooltip）で探します（`portalHarness.treeRow`）。
- 単体テストを1つだけ流すときは `-run` を使います。全体では約70〜90秒かかります。
- `TestBinderNoteMentions` は、索引の待ち方の都合でまれに1回落ちます。単独で再実行して確かめてください。

## 隔離 Tauri の QA ビルド（節目の照合で使う）

- `.tmp/tauri-replace-src` は固定版 `6b8766b` から作ったものです（フロントエンドは `.tmp/tauri-6b8766b-src` の `git archive` から作り直したもの）。古い 0f39abe 版は `dist-0f39abe` と `source-0f39abe.tar` に残しています。
- 配信される入口の JS は `/assets/index-ATn9X4hE.js`、SHA-256 は `9c0b44db…1991` で始まり終わります。試行のたびに、配信された JS がこの値と一致することを確かめます。
- 作り直すときは `src-tauri` で `cargo build --release --features tauri/custom-protocol` を使います。素の `cargo build --release` だと資産を埋め込まない開発版（localhost:1420 を見に行く）になります。
- `.tmp/session/probe-session.mjs` は新しい値を持っています。`.tmp/portal/cdp.mjs` は古い 0f39abe の値のままです。
- 利用者の実際の Then（`%LOCALAPPDATA%\Then\Then.exe`）が動いていることがよくあります。止めるのは、自分で起動した QA のプロセスだけにし、PID で指定します。

## エディタの作り（2026年11月29日時点）

- `internal/vertical`（レイアウト）
  - 1つの書記素を1つのセル（`Cell`）にし、表示行（列）に割り付けます。
  - セルの幅は `Cell.Advance()` で、全角1マスを1とする単位です。
    - 欧文・数字・半角空白（`Narrow`）は、エディタが渡す `Layout.Measure` で実際の字幅を持ちます。縦書きでは横倒しで描きます（Tauri の `text-orientation: mixed`）。
    - `Spacer` は、幅だけ持って描かないセルです（表の `|` やセルの余白）。
    - `Pad` は、字形の後ろに足す送りです（原稿用紙で欧文のまとまりの末尾をマスの境目にそろえる）。
  - 行の書式は `lineStyle` で持ちます（箇条書き、揃え・地付き、両端揃え、`>>`）。表示行の開始位置と字間は `Layout.place` が決め、`Column.Inset` / `Column.Gap` に入ります。
  - 行の役割は `Column.Role` です（`comment` / `code` / `fence`）。判定は `notation.Roles` を使います。
  - 表は `tables.go` です。表全体で列幅を共有し、セルごとに折り返して表示行に並べます。各表示行は原文位置を保持します。区切り行は表示上の高さが0です。
  - 原稿用紙は `Layout.Manuscript` と `Geometry.Chars` です。ぶら下げは `hangingEnd`、欧文のマス揃えは `latinCells` です。
  - 座標は `Geometry.Cell` / `Hit` が `Layout.Offset` / `RowAt` を通して求めます。セル幅が一定だという前提は置かないでください。
- `internal/notation`（記法の解析）
  - `Parse` は、Tauri の AST と照合するテスト用の基準です。出力を変えないでください。
  - 表示用は `Display` を使います。太字・行内コード・注記・揃え指定を含みます。
  - 画像記法は `Images`、文字数は `CountCharacters` です。
- `internal/editor`（描画と入力）
  - 描画は draw.go です（升目、ページ境界、表の罫線、改行記号、現在行、鉤括弧の色）。
  - 画像のホバープレビューは images.go です。読み込みはアプリ側の `editor_images.go` が担います。
- 設定
  - 中身は `writingSettings`（app.go）、画面は settings.go です。
  - 保存は settings_state.go で、Tauri の `EditorSettings` と同じキー名を使います。設定を足したら、ここにも足してください。

## 現在地（2026年12月31日）

- main は PR と最新の main に対する GitHub Actions の build 成功が必須。リリースは CONTRIBUTING.md の手順で main から手動実行し、Actions が検証済みの NSIS セットアップを下書きへ添付する。正式公開は人が行う。

- README.md を初めて使う人向けに整理し、0.8.2 の更新内容を CHANGELOG.md と docs/RELEASE_0.8.2.md に集約した。

- v0.8.2 は 1ac2cd1 からローカルで全テスト・3環境のビルド・NSIS 作成を行い、GitHub Releases で Windows x64 セットアップを公開済み。Actions の実行待ちに伴う今回限りの手順。dist/release-1ac2cd1/ と .tmp/release082-1ac2cd1.log を参照。

- main に experiment/all-theme-winui-1228（4451378 まで）を統合。全テーマの操作部品、本文カーソル、セクションボード、資料 PDF と書き出しの変更を含む。

- パネルヘッダーのアイコン縦位置は `fluentGlyphTopMargin`（`files`/`snap`/`minimize`/`close` の上寄せ補正）、`snap` の 14 DIP 化、`panelIconDraw` の `chevron-down` 中央揃えで横軸を統一。`TestPanelHeaderAlignment` と `.tmp/panel-header-after2/` を参照。

- 名前付きパネルボタンの余白はテーマ適用後に幅計算と同じ値を指定。`TestTaskbarLabelInset`（100%・125% 倍率、`アイデア` ボタンの実ピクセル検査含む）と `.tmp/task30fixed/` を参照。

- 本文・側注・連続編集の行移動は preferredOffset で行の先頭基準の距離を保持。TestVisualArrowGoal と .tmp/arrow30a/ を参照。

- カーソルは caretMotion.frame で表示行の差から移動を判定する。折り返し・改行ともに前回の lastTarget をスクロール量で補正する。TestWrappedCaretMotion、TestEnterCaretMotion、TestBackspaceMotion と .tmp/wrap30a/ を参照。

- 本文のクリックは押下時からカーソルを補間し、範囲選択時に止める。TestClickCaretMotion と .tmp/click30a/click.png を参照。

- Backspace で削除した文字の幅は caretMotion.lastTarget から求める。TestBackspaceMotion と .tmp/backspace30/backspace.png を参照。

- 本文カーソルは文字入力・IME 入力時も描画位置だけを補間する。TestCaretMotion と .tmp/typing30b/ を参照。セクション概要の下書きは flushSectionEdit で保存する。TestSectionSynopsisRestart と .tmp/corkboard-20261130/sections34-reopened.png を参照。

- アプリ本体とテストは internal/app に移動。以下の旧直下 Go ファイル名は同フォルダーを参照。go generate . と go build . は従来どおり。ツリーの見出し行と開閉ボタンの中央位置は TestWritingTreeNavigation と .tmp/layout30tree/ で確認する。

- コルクボードのファイルカードとツリーの進捗変更は fileProgressMenu を共有。TestCorkboardViewEditReorderAndNavigation と .tmp/corkboard-20261130/progress30-menu.png を参照。

- パネルバーのアイコン単独表示は余白ゼロで中央配置。名前付きは幅不足でも余白と間隔を維持。TestTaskbarIconCenters、TestTabAndSettingsInk、.tmp/center30fixed/ を参照。

- セクションボードのカード上でセクション名（見出し）を直接インライン編集できるようにした（`corkboard.go`・`corkboard_sections.go`：カードフッター「名前」ボタン・右クリックメニュー「セクション名を変更」・F2、Enter 確定／Esc キャンセル・IME 対応・`#` 見出し記号保持・Ctrl+Z 復元・セクション概要自動追従）。`TestCorkSectionInlineRename` と `.tmp/corkboard-20261130/sections33-rename-editing.png`・`sections33-renamed.png` を参照。

- 小説本向け PDF 出力を全面改善した。純 Go PDF 解析・検査器（`internal/export/pdfinspect.go`）を追加し、書き出し完了時に保存した PDF から実ページ数（前付け・白紙・奥付含む）、全ページの用紙寸法、使用フォントの埋め込み状態（サブセット認識含む）、白紙候補、検査できなかった項目、代替書体を検査して表示し、解析失敗時はファイル保存成功とページ数取得失敗を分けて通知する。プレビュー（`export_pdf.go`）は Vivliostyle Viewer の `spread=true/false` 切替・綴じ方向表示・組版完了後の実ページ数優先表示（設定変更時は古いページ数を無効化して更新前と明記、推定値には「推定」明記）・白紙候補一覧からのページ移動（章開始の白紙は自動削除しない）に対応した。`internal/export/vivliostyle.go` の `:recto`/`:verso` による左右反転バグを物理 `:left`/`:right` へ修正し、縦書き右綴じ・横書き左綴じともノド 25mm・小口 10mm・外側ノンブル・白紙挟み・開始番号 3→4 の不反転を実 PDF で検証した。字数・行数計算（`internal/export/grid.go`：従来方式と字数・行数指定方式の切替、自動計算中の字間・行送り読み取り専用、従来方式復元、物理的困難理由表示、40字×16行×1段＝640字収容）、端末任意書体の保持と不在・代替通知、塗り足し（仕上がり基準維持・A6+3mm→111×154mm・改行位置維持）、章扉・見出し設定のプリセット保存復元、奥付の作品別保存（初期無効・目次非掲載・原稿非変更、`.then/project.json` の `exportColophon`）を実装し、DOCX・投稿用テキストへの非干渉を確認した。`TestInspectPDF*`・`TestLeftRightMarginsAndOuterPageNumbers`・`TestBodyMetricsLegacyAndGridMode`・`TestBleedMaintainsContentAreaAndExpandsPDFSheet`・`TestCustomFontHeadingsColophonAndNonInterference`・`TestExportPDFImprovementsUIAndPreflight`・`TestLiveVivliostyleBookVerification` と `.tmp/export-pdf-20261229/` の UI・実 PDF PNG を参照。

- コルクボード・セクションボードの上部ツールバーを固定（一体型セグメント「ファイル / セクション」、統合原稿ピッカー、「概要 / 本文」表示切替、「+ 追加」）し、下のカード一覧だけをスクロール可能にした。カード・セグメント・ボタン・入力欄の角丸はテーマ定義（corkRadii / squareControls）へ連動し、Index・Shaping・Paper 等の四角系テーマでは直角になる。セクションカードは概要を主役とし、概要設定済みは左アクセント縦線付きで表示、未入力時は本文冒頭を自動プレビュー表示してクリックで即概要編集に入れる。ホバー／選択時に「ここだけ書く」と「原稿全体で開く」アイコン、右クリックメニュー（「このセクションを削除…」確認・子見出し有無の選択・Ctrl+Z 復元・概要追従を含む）を出し、コマンドパレット（table_palette.go）からも「セクションボードを開く」を追加した。TestCorkboardSections、TestCorkSectionDrag、TestCorkNewSection、TestCorkSectionSynopsisAndFocusEdit、TestCorkSectionFixedHeaderScrollAndDenseGrid、TestCorkSectionDelete、TestCorkThemeRadiiSquareAndRounded と .tmp/corkboard-20261130/sections31-dense.png・sections31-scrolled.png・sections31-editing.png・sections32-contextmenu.png・sections32-square-index.png・sections32-square-shaping.png・go-corkboard-light.png を参照。

- コルクボードの見出し表示を「セクションボード」（画面内切替「ファイル / セクション」）へ改称し、corkboard_sections.go で見出しごとの概要（.then/section-synopses.json、本文 Markdown 非汚染、並べ替え・切り出し・タイトル変更時に自動追従）と本文抜粋、および見出し単独の集中編集画面（概要バー・見出し名編集・前後セクション移動・ボード復帰・元タブ同期）を実装した。TestCorkboardSections、TestCorkSectionDrag、TestCorkNewSection、TestCorkSectionSynopsisAndFocusEdit、TestSectionBodyReplaceEdges と .tmp/corkboard-20261130/sections30-cards.png・sections30-synopses.png・section30-focus-edit.png・sections30-after-edit.png を参照。

- PDF の入力は panels.go の外枠で遮断し、内容だけを ui.Dynamic で更新する。pdfReader.wheel は精密入力と上下端も受け取る。PDFium 2系統で長辺1280pxを維持。TestPDFContinuousScroll、.tmp/scan29/midpoint.log と stress1.log、stress1after.png を参照。

- PDF 初期の単一ワーカー版では通常ホイールのみ直接移動していた。Windows 実機の計測は .tmp/scan29/ の probe.txt と follow.log（長辺1280px の採用版） を参照。セクション追加は H1〜H6 を選択可能。TestCorkNewSection と .tmp/corkboard-20261130/level29-choice.png を参照。

- 資料 PDF は pdf_reader.go の連続表示と前後の先読みを使用。PDFium の Cleanup 前に必ず Pix を複製する。Windows セットアップは --prepare-pdf で ThenNative のキャッシュを準備。TestPDFContinuousScroll、TestReferencePDFLocal と .tmp/corkboard-20261130/pdf30-guide-fixed.png を参照。コルクボードの等幅列と見出し追加は TestCorkNewSection、同 sections30-new.png を参照。

- コルクボードの見出しドラッグは corkDrop と moveTreeHeadings を共有。TestCorkSectionDrag と .tmp/corkboard-20261130/sections29-moved.png を参照。PDFium の Stdout と Stderr は Windows GUI 版で標準ハンドルが無効なため io.Discard を維持する。TestPDFWithoutConsole を参照。

- コルクボードの「見出し別」は notation.Headings と treeHeadingLine を使用。TestCorkboardSections と .tmp/corkboard-20261130/sections29.png を参照。資料 PDF は readPDFSource で読み取り失敗時にメモリ経由で再試行する。TestReferencePDFRetry を参照。

- タブの種類アイコンはファイル名の色を継承。設定カテゴリの色は settingsNavColors、メニュー背景は呼び出し元の Palette.Background。パネル名は幅不足でも表示し、余白と名前を詰める。TestTabAndSettingsInk、TestPanelTaskbarLabelModes と .tmp/tab-ink28final/ を参照。

- main の d66c209 から experiment/all-theme-winui-1228 を作成。writingColorsForTheme で全テーマに WinUI の操作部品を適用。THEN_WINUI_READING=.tmp/alltheme-final28 で TestWinUIReadingChrome を実行すると全テーマのツリーと見出し一覧を出力する。比較は同フォルダーの index.html。exFAT では投稿テストのハードリンクが失敗するため、テスト実行時は TMP と TEMP も NTFS に戻す。

- 「この文書の見出し」とツリーで headingExtractMenu を共有。TestOutlineHeadingExtract と .tmp/outline-extract28b.png を参照。

- ファイルツリーの見出しに「別ファイルへ切り出す…」を追加。heading_move.go、TestTreeHeadingExtract を参照。

- 実験ブランチの WinUI 明暗は「シンプル」から選択。ツリーのファイル名、フォルダー名、見出し、単独の見出し一覧とパンくずは 13 DIP、字数は 11 DIP。背景を無彩色に調整。TestWinUIReadingChrome と .tmp/winui-reading27-13/ を参照。出力は dist/winui-13dip-1227/。

- 執筆計画 1.6.0 は行左端の6点で工程・締切・イベントを並べ替える。rowDrag は日程変更の drag と区別。TestPlanReorder と .tmp/plan25order2.png.drag.png を参照。

- Default ライトの上部バー・タブ列・下端バーをロゴの濃紺 `#10233e`、文字をロゴの生成り `#fffbee` 系に変更（作業面は利用者の選択で白 `#ffffff`、パネル `#f8f9fb`、本文とキャンバスの盤面も白。面は細い枠線で分ける）。上下のバーから開くポップオーバーは `popoverThemed` で明るい配色に戻す（ファイルメニューはバーと同じ濃紺）。起動ポータルは独自の明るいヘッダーなので、キャプションボタンはアプリの明暗に合わせる。`TestDefaultLightSeamlessFolio`・`TestDefaultLightNavyShellChrome` と `.tmp/default-white-1225/` を参照。

- パネルタスクバーのファイル名は 72〜160 DIP で省略し、長い名前で他のパネルの名前がアイコンに変わらないようにした。`taskFileCap`、`TestPanelTaskbarLongFileName` を参照。

- 執筆計画 1.5.0 の新規イベントは「執筆に影響なし」。既存データは NoImpact 未設定なら以前の休みを維持。TestPlanResize、TestEventCapacity、.tmp/plan25neutral.png.event.png を参照。

- 執筆計画 1.4.0 は幅885px以上で下端を1行にし、その他の操作は上向きの Popover にまとめた。TestPlan と .tmp/plan25row.png.menu.png を参照。

- 執筆計画 1.3.0 は専用画面・パネルともにチャート下で編集。日付欄の Popover と liveTasks、TestPlan・TestPlanResize、.tmp/plan25below.png.wide.edit.png を参照。

- 12月25日、別配布の執筆計画 1.2.0 に休みのイベント、カレンダーと伸縮表示を追加。internal/plugin/bridge でカーソルを転送。TestPlanResize・TestEventCapacity・TestSurfaceCursor、.tmp/plan25.png.event.png と .tmp/plan25.png.wide.edit.png を参照。

- 執筆計画 1.1.0 は external/plan/chart.go の共通日付軸で7・14・21日を表示。TestPlan と .tmp/plan24grid.png、同 .wide.png、.edit.png を参照。

- 執筆計画は external/plan から別配布する。公式同梱には追加しない。TestPlan、.tmp/plan24.png、.tmp/native-plugins-20261201/plan24-local.png を参照。

- 0.8.2 のメインウィンドウは MyGo の StateKey を使い、設定と同じフォルダーの window-state.json から復元する。TestMainWindowState と docs/RELEASE_0.8.2.md を参照。

- 右クリックメニューは main.go の PopoverMenus と internal/menuui で表示。TestContextMenuAccess・TestCardMenuAccess、.tmp/menuaccess24/ を参照。Tester で描画する場合は ctx.SetMenuPresentation(ui.PopoverMenus) を指定する。同名の「次の原稿」ボタンに Focus が移る場合があるので、ツリーのテストでは一意な行名を使う。

- 左下のパネル一覧の展開に panelMotion を使用。TestPanelLauncherMotion と .tmp/launcher23/ を参照。

- Graph の紙を参考動画に合わせ、傾きと影が収まってから本文が現れるようにした。TestGraphPaper・TestGraphSheetPose と .tmp/graph-motion23/ を参照。

- Graph にダーク版を追加（77テーマ、49ファミリー）。TestGraphPaper と .tmp/graph-dark23/ でライトからの切り替えとページ送りを確認。

- Index・Shaping などの文書タブとボタンを直角にし、Graph を追加（76テーマ、49ファミリー）。theme_graph.go、TestGraphPaper、.tmp/graph23/ を参照。

- 文書タブの開閉、タイトルのファイル名クリックによるタブとパンくずの切り替え、通知、ファイル単位と親見出し単位の開閉に動きを追加。workspace_motion.go、TestTabToastHeadingMotion と .tmp/motion23b/ を参照。文書タブの表示用ラベルは閉じた文書を保持しない。

- パネルの新規表示・最小化と復元・ドッキング、ファイルツリー開閉、コマンドパレット表示に短い動きを追加。motion.go と TestWorkspaceMotion を参照。portal と session のテストでは停止時計で最終状態を読めるよう ReduceMotion を有効にし、動きを検証するときだけ解除する。

- 画面の表記を「エクスポート」「名前を変更」「フォルダー」に統一した。「チェックポイント」と「保存点」の使い分けは意図したもので、統一しない。設定検索は一致した項目だけを表示する（`settings_search.go`。設定を足したら `settingsRows` にも足す）。コマンドパレットの初期表示は最近使ったコマンドと表示中の画面を重ねて出さない。作品のファイルツリー下端の合計を外し、字数の右端をそろえた。コルクボードの進捗はツリーと同じアイコンにした。`TestSearchSettingsRows` ほか全パッケージのテストと `.tmp/ui-1222/` で確認。

- ライブラリ・作品の移動時および再起動時に、開いていた資料パネル（画像・PDF・ノート・原稿）をワークスペース単位で記憶・復元するようにした（`appstate.go`・`project_tree_reference.go`・`files.go`・`portal.go`・`project_search.go`・`project_tree_data.go`・`session.go`・`autosave.go`）。別ライブラリや別作品へ移動する際は現在の資料パネルの状態（位置・サイズ・ドッキング・最小化・PDF ページ／拡大率・重ね順）を `referencePanelsByWorkspace` に保存してから閉じ、元のライブラリ／作品を開き直すと自動で復元する。ワークスペース切替中の `syncSession` による上書き防止、移動先ライブラリ側で既に配置されているドックパネルを押し潰さずに空きスロットのみ結合／競合時は重なり回避付きフロートへ退避する復元、スコープ外／種別不一致／削除済みファイルのスキップ、PDF ページ減少時の最終ページ退避、復元枚数上限（16件）、`panelOnly` テキストパネルの外部変更競合ダイアログ対応、既存タブとのミラー共有にも対応。`TestReferencePanelsPersistAcrossLibrariesAndRestart`・`TestReferencePanelPersistenceEdgeCases` ほか関連テストと `.tmp/ref-persist-20261220/` で確認。

- コマンドパレットを整理し、設定UIを再編した（`table_palette.go`・`settings.go`・`app.go`・`panels.go`・`editing_display.go`・`help_dialog.go`）。コマンドパレットは本文以外の全画面（キャンバス・コルクボード・書き出し・チェックポイント・プラグイン画面・作品ホーム）からも `Ctrl+P` で開けるようにし、セクション見出し（最近使ったコマンド／この位置の操作／画面を切り替え／パネル／表示・設定／書式・挿入／原稿・作品／プラグイン）、画面モード切替・全パネル開閉・表示補助トグル・設定カテゴリ直通・AND検索・表外の無効コマンド非表示を実装。また矢印キー操作中に `ScrollIntoView` でマウス下に別行が滑り込んで `OnHover` が選択を引き戻す不具合をポインタロック解除方式で修正。設定UIは7カテゴリ（外観／画面構成／フォント・書式／本文表示／執筆サポート／起動とツール／Then について）へ再編し、カード型レイアウト、本文表示の5形式ラジオカード、ヘッダーの横断検索（`Ctrl+F`）、校正パネル／プラグインストアへの導線を実装。`TestPaletteArrowKeysIgnoreStationaryHover`・`TestPaletteScreenSwitchingPanelsAndSettingsIntegration`・`TestSettingsCategoriesSearchAndLinks` ほか関連25テストと `.tmp/palette-settings-20261219/` で確認。

- 保存完了時の bumpAll でパネルの IME が切れる問題を修正。textPanelLayer は ui.For で入力欄を保持する。TestPanelIMEDuringSave と .tmp/panel-ime-1219/ で確認。

- 縦書きで側注モードまたはコメント非表示を使う場合のパネル初期化クラッシュを修正。NewMirror で先に行位置を計算する。TestMirrorInitialFolding・TestWritingTreeNavigation と .tmp/panel-crash-1219/native-result.txt.png で確認。

- ノートと原稿の編集パネルは本文と同じ Editor の NewMirror を使用。原稿は本文の書字方向、ノートは横書き。TestPanelMirrorMarkdownAndComposition・TestWritingTreeNavigation・TestContinuousEditingMode と .tmp/note-md-1219/ で確認。

- 行間変更後に側注が以前の位置に残る問題を修正。TestSidenoteFollowsLineHeight と .tmp/spacing-1219/ で縦横を確認。

- 素材ノートの「パネルで開く」と画像・PDFの複数表示を追加。ファイル名をタスクバーに表示し、ノートは panelOnly のタブで既存の保存処理を共有する。TestWritingTreeNavigation と .tmp/refs-1219/ で確認。

- 縦書き記号の向きを修正。TestVerticalSymbolOrientation と .tmp/orientation19/ で確認。

- Default ライトと Fluent のタブ形状を常時表示と切り替え表示で統一。TestTitleTabsJoinWorkspace で下端の色を確認する。

- PR #93 を基に、文書タブの表示方法に「ファイル名で切り替え」を追加。未設定時はこの方式を使い、保存済みの常時表示とホバー表示は維持する。

- 用紙編集、素材の取り込みと移動、分割幅の調整、キャンバス操作の変更を main への統合対象にまとめ、入門資料を追加した。

- キャンバスのカード上部フローティングバーで「投稿にする（→）」と接続線ボタンが誤爆しやすかった問題を改善（案 A + 案 C）。バーから接続線ボタンと直接の `→` ボタンを外し、出力系を「送る ▾」メニューボタン（「投稿にする」「この順で原稿を作る」）に統合。あわせてカードの四辺にホバー／選択／接続ドラッグ時だけ現れる接続ポート（丸ハンドル）を追加し、ポートからのドラッグ＆ドロップ（リアルタイムのベジェ曲線プレビュー・ポート／カード本体スナップ付き）で他のカードへ接続線を引けるようにした（`idea_board_selection.go`・`idea_board_edges.go`・`canvas_board.go`・`canvas_board_windows_test.go`）。`TestCanvasSendMenuAndPortDragConnect`・`TestCanvasManuscriptFromCards`・`TestCanvasThreads` と `.tmp/canvas-send-ports-20261217/` で確認。

- ファイルツリーの「資料を取り込む」「移動・コピー」（省略記号「…」なし）を実装。素材見出し（未設定・設定済み両方）・素材内サブフォルダ・ライブラリ直下フォルダの右クリックメニューから画像・PDF・テキストを `<素材>/資料`（またはライブラリ直下 `資料`）へ取り込み、資料パネルで開くようにした。また素材内のノート・画像・PDF（およびライブラリ直下のファイル・資料）の右クリックメニューから同じライブラリ内の別作品・ライブラリ直下へコピー／移動でき、複数選択の一括送信・同時送信ファイル間の `@[[...]]` パスリンク書き換え・トーストからの「元に戻す」・資料行の右クリックメニュー（開く／リネーム／移動・コピー／削除）にも対応（`internal/document/canvas_references.go`・`internal/document/entry_transfer.go`・`internal/document/fileops.go`・`checkpoint.go`・`fileops.go`・`project_tree.go`）。`TestImportReferenceFiles`・`TestTransferProjectEntriesAndUndo`・`TestMaterialsImportAndEntryTransfer` と `.tmp/materials-transfer-20261217/` で確認。

- ファイルツリーの「素材」で右クリックメニューからフォルダを作れなかった不具合と、左右分割時のペイン幅変更が即時反映されなかった不具合を修正。素材フォルダ未設定の作品では「素材」見出しに「素材フォルダを作る」ボタンと右クリックメニュー「素材フォルダを作成」を追加し、作品直下の既存フォルダの右クリックメニューに「素材フォルダにする」を追加。素材フォルダ設定済みの「素材」見出し右クリックには「ファイルを追加」「フォルダを追加」「リネーム」を出し、作成先が折りたたまれていても自動展開するようにした（`internal/document/fileops.go`・`fileops.go`・`project_tree.go`）。左右分割は `a.ui.split` シグナルと動的スタイル関数（左ペイン幅・ディバイダ位置・値・検索ポップオーバー位置）でリサイズし、ドラッグ中・矢印キー・ダブルクリックが即時反映されるようにした（`reactive.go`・`split.go`・`app.go`・`panels.go`）。`TestMaterialsFolderCreateAndSet`・`TestMaterialsTreeRightClickAndFolderCreation`・`TestSplitPaneWidthUpdatesImmediately` と `.tmp/materials-split-20261217/` で確認。

- キャンバスの縦書きカードで空カードのプレースホルダー「アイデアを書く…」が本文に混入して非編集時にも編集可能になり、消して入力すると半透明グレー表示になる不具合を修正。`internal/editor` に描画専用の `SetPlaceholder` と非対話表示 `DisplayView` を追加し、`canvas_vertical.go`・`canvas_board.go` で使用。`TestCanvasVerticalEmptyCardPlaceholder`・`TestPlaceholderAndDisplayView` と `.tmp/canvas-vertical-placeholder-20261216/` で確認。

- 階層メニューは MyGo の PopoverMenu / PopoverMenuButton に統一。文章テンプレートの折りたたみ・展開時の右クリックも対象。TestEditorMenuAim・TestTextTemplateMenuAim と .tmp/menu-aim-20261216/ で確認。

- 「設定 → 編集表示」に原稿用紙を含む5形式を集約。「フォントと行間」は別項目。Ctrl+P から使用中の形式を確認し、各形式への切替と詳細設定の表示ができる。TestEditingDisplayPalette と .tmp/editing-display-20261215/ で確認。

- 用紙編集の操作バーをパネル共通のボタン、テーマ色、細い倍率スライダーに変更。TestPaperToolbarDocked と .tmp/paper-toolbar-20261215/ の docked.png、dark.png で確認。

- codex/paper-editing で用紙編集の縦横2段組・段間指定、通常タブの倍率操作と横スクロールを追加。TestPaperColumnsAndPan・TestPaperToolbarDocked と .tmp/paper-columns-20261215/ で確認。

- main の 57a195c から codex/paper-editing を作成。従来のページ表示を残し、通常タブの用紙編集を追加した。paper_settings.go・internal/editor/paper.go、TestPaperEditing・TestPaperSettings、PNG は .tmp/paper-20261215/。

- プラグインパネルを複数同時に開けるようにした。初期位置は既存パネルとの重なりを抑える。TestOfficialIPC と .tmp/native-plugins-20261201/ipc-multi-saved-20261215.png で伏線管理と執筆セッションの併用を確認。

- 公式3件と外部プラグインは pluginsdk.Serve を共有し、各子プロセスで MyGo を描画して IPC で合成する。cmd/then-plugin は対象 OS・CPU の実行ファイルを梱包し、旧 WebAssembly 版は読み込まない。仕様は docs/EXTERNAL_PLUGINS.md、検証は TestOfficialIPC・TestExternalStore・TestBuild と .tmp/native-plugins-20261201/ipc-*.png。

- プラグイン管理を同梱3本のストアに変更（plugin_store.go・plugin_store_preview.go）。パネル一覧「プラグイン」とパレットから開く。伏線の新規登録は名前を空欄にし、引用だけ選択文を使う。PNG は .tmp/native-plugins-20261201/store-20261214-*.png と grass-20261214-blank-title.png。

- 執筆セッションをプリセットと進捗リング、作品別の草（最大25週）に変更した。表示設定で時間／純増を切り替える。TestWritingPlugins と TestGrass、架空の履歴を使った .tmp/native-plugins-20261201/grass-20261214-*.png で確認。

- 組み込みの執筆セッションと伏線管理を追加した（internal/plugin/writing・plugins_host.go・panels.go）。時計の外周は目標の進捗、隣は純増文字数。手動のアイコン表示では単位を省略。伏線は件数タブと折りたたみ式の一覧で布石・補強・回収を縦線でつなぐ。検証は TestWritingPlugins と .tmp/native-plugins-20261201/writing-20261214-*.png。

- Glass テーマ（`glass-light`・`glass-dark`、全75テーマ／48ファミリー）と、ベクター描画ミニチュア付きの即適用テーマギャラリーを実装した（`theme_glass.go`・`theme_gallery.go`・`theme_gallery_ui.go`・`theme_gallery_windows_test.go`・`theme_picker.go`・`themes_data.go`・`app.go`・`panels.go`・`breadcrumbs.go`・`panel_dock.go`・`project_tree.go`・`project_tree_outline.go`・`settings_state.go`）。Glass は白い／チャコールの原稿面に透過ガラス素材のパネル・ピル型ツールバー・下端バーを重ねる Go 独自テーマ。テーマギャラリーは同梱 PNG を使わず `themeDefinition` から直接描く文字なしのミニチュア画面プレビューで、カードはテーマ名のみ（`☀/☾` 切替はライト・ダーク両方あるテーマのみ表示）。クリックで即適用・自動保存し、スタイル分類・明るさ絞り込み・名前/色検索・お気に入り（`themeFavorites`）・最近使用（`themeRecent`）・原稿で比較（Space 切替・前後送り）・「元に戻す」・「閉じる」（Esc で選択維持）に対応する。全パッケージ `go test -count=1 ./...` および PNG（`.tmp/gallery-vector-20261213/`）で確認。

- `codex/tabs-first-workspace` の21件をローカルの `main` に統合した。GitHub の `673c986` 以降の差分には、先行する文章テンプレート・改ページなどの12件も含む。

- 文章テンプレート・フォルダーの削除確認で、キャンセルボタンが空白になっていた不具合を修正した。`deleteTextTemplateItem` が `secondLabel` を渡していなかったため。確認ダイアログ（`autosave.go`）側でも空なら「キャンセル」を出す。テーマとは無関係。`TestTextTemplatePanelAndPalette` と PNG（`.tmp/template-delete-cancel-20261213/`）で確認。
- Modus・Console で本文がホイールでスクロールしなかった不具合を修正した。本文カードに重ねた端末風の枠線（`app.go` の `tuiFocusLine`）がホイールを受け取っていたため、パネルの枠と合わせて `PassThrough(true)` にした。脚注・側注の有無とは関係なく起きていた。`TestTUIFrameThemesKeepBodyWheel` で4テーマ×縦横×側注の有無を確認。
- Fluent のタブを Default（ライト）と同じく、選択中のタブがパンくずの面につながる形にした（`app.go` の `connectedTabs`、`breadcrumbs.go`）。タブ列は Mica 色、選択タブ・パンくず・作業面は一段明るい面（ライト `#f9f9f9`、ダーク `#282828`）。Mica 上の実機確認は未実施。
- Mono Press の配色と名前を Monochrome に置き換えた（ID は `mono-press-light`、旧 `tui-ivory-light` は別名で読み替え）。端末風の Modus（`modus-light`）と Console（`console-light`）、Islands（`islands-light`）を追加し、全73テーマとした（Modus・Console はライトとダーク）。端末風の描画は `themeDefinition.tuiFrame` と `statusText`。文書タブの種類アイコンを設定「タブにファイルの種類のアイコンを表示」（`showDocumentTabIcons`、既定オフ）で出せるようにした。PNG は `.tmp/tui-themes-final-20261213/`・`.tmp/tab-icons-setting-20261213/`。

- Vivliostyle（PDF）出力の脚注組版を実装した（`internal/export/types.go`・`internal/export/vivliostyle.go`・`internal/export/footnotes_test.go`・`export_screen.go`・`export_windows_test.go`）。出力設定の「本文」に「脚注の配置（ページ脚注／章末注／巻末注、既定はページ脚注）」を追加。ページ脚注は CSS GCPM の `float: footnote` / `@footnote` で横書きはページ下端・縦書きはページ左端へ区切り線・ぶら下げインデント付きで自動配置し、縦書き参照記号は縦中横の上付き、行頭禁則（`&#x2060;`）および複数回参照の重複防止に対応。脚注なし原稿の Tauri バイト一致は維持。実 Vivliostyle＋pdfium の PNG（`.tmp/vivliostyle-footnotes-20261212/`）で確認。

- 脚注記法（`[^識別子]`・`[^識別子]: 内容`）および側注モードを実装した（`internal/notation/footnotes.go`・`internal/vertical/layout.go`・`internal/vertical/notation.go`・`internal/editor/sidenote.go`・`settings.go`・`settings_state.go`・`table_palette.go`・`internal/export/`）。参照順の自動採番（数字 ID の出現順自動振り直し＋末尾定義行ソート、カット＆ペースト途中の保護）・孤立定義行の安全な削除・側注モード ON 時の脚注挿入で本文スクロールを保持したままガターへフォーカス移動・複数箇所参照・任意位置定義・ルビ／傍点／縦中横との併用・行頭禁則・ガター内直接編集＋日本語 IME＋本文と共通の Undo/Redo・脚注番号⇔側注の双方向ジャンプ・ドラッグおよび設定からのガター寸法変更・コマンドパレットおよび設定「執筆サポート」からの切替・既存エクスポート（投稿用テキスト／DOCX／Vivliostyle HTML）との整合性を実装。Go テストおよび PNG 8 枚（`.tmp/sidenote-20261212/`）で確認。コミット `b23925a`（校正パネル）・`f12d55e`（脚注・側注）。C: の空き不足のため、全プラットフォームのビルドとセットアップ EXE は `E:\then-build-work\dist\footnotes-sidenote-20261212\` に置いた。

- Ivory を白い原稿面と無彩色の操作面に変更し、表示名を Monochrome に改めた。保存済みのテーマ ID は `tui-ivory-light`。選択中のタブとフォーカス中の原稿・パネルをチャコールの枠で示す。

- ファイルツリーは案1を採用し、字数を右揃え、進捗アイコンを同じ大きさで配置した。未着手のファイルの○はホバー・フォーカス時に出す。行メニューは操作中の行の名前欄の後ろに出す。設定「ファイルと起動」で、ファイルの字数をホバー・選択・フォーカス中だけの表示に切り替えられる（既定オフ）。

- アイデアパネルは最上段に「受信箱・この作品・すべて」と虫眼鏡を並べ、記入欄をその下に常時表示する。検索欄は切替と記入欄の間に開き、閉じると検索語を消して選んでいた一覧に戻る。

- 試作版の右端を「保存状態 → 文字数 ｜ 保存点 → パネルの一括最小化・復元」の順にした。自動保存処理中だけ「自動保存中」を表示し、手動の保存点は区切り線で示す。PNG は `.tmp/footer-order-20261212/`。

- 試作版のパネルバーに名前表示・アイコンのみの設定を追加し、収まらない幅ではアイコンへ切り替えるようにした。一括最小化・復元と保存点は右寄せ。タブ切替で既存のタブを保持し、Promise など色付きヘッダー上の選択タブに読める配色を適用した。PNG は `.tmp/panel-tabs-fixes-20261212/`。

- 試作ブランチで Default ライトの選択タブをパンくずの面につなぎ、Standard のタブ列とパンくずは同じ白に揃えた。境目の描画は `.tmp/tabs-first-theme-refine-20261212/`。

- `codex/tabs-first-workspace` で「タブの下に現在地」を試作した。常時表示のタブを最上段、パンくずをその下に置き、下端では左のパネル切替と右の保存状態・文字数を一段にまとめた。Ivory と Plum の PNG は `.tmp/tabs-first-20261212/`。

- TUI風の Ivory（ライト）と Plum（ダーク）をテーマ一覧に追加した。小さい角丸と細い枠を使い、選択中のタブとフォーカス中の原稿・パネルをアクセント色で囲む。Windows Tester の PNG は `.tmp/tui-themes-20261212/`。

- 独立行の `[(pb)]` と `［＃改ページ］` を実装した。縦書き・横書きのページ表示、スクロール表示の区切り線、文字数、コマンドパレットと右クリックからの挿入、Vivliostyle・PDF・DOCX・推定ページ数・目次に反映する。連続命令とファイル境界の改ページはまとめる。見開きオフの DOCX で目次後に空白ページが入る問題を修正した。Word 実機で縦書き・横書き、複数ページの目次、奇偶別の柱とノンブルを確認した。見開きオフでは目次の次に本文が1ページから始まり、本文の空白は奇偶調整が必要な場合だけ入る。確認記録は `.tmp/word-facing-fix-20261212/`。

- 校正パネルのスクロールが極端に重くなる不具合を修正した（`proofread_panel.go`・`proofread_windows_test.go`）。`proofreadPanelView` が `ui.Dynamic` 内で `p.bodyScroll.Y()`（リアクティブ読取り）と `p.bodyScroll.ScrollTo(...)` を呼んでいたため、スクロールのたびに `ui.Dynamic` が発火して全指摘カードの再生成・再計測が走り、さらに `ScrollTo` でスクロール進行が阻害されていた。MyGo 1.0 では `TrackScroll(p.bodyScroll)` が `Peek()` で位置を自動復元するため冗長な読取り・復元コードを削除。48件指摘の 8 ステップスクロールで `Made=7376 → 0`・`Measured=18472 → 0`・`Arranged=3800 → 0`、および `bumpPanels()` 後のスクロール位置維持を `TestProofreadPanelScrollRetainedWorkBudget` と PNG（`.tmp/proofread-scroll-20261211/proofread-scroll.png`）で確認。最新の Windows x64 セットアップ EXE（全プラットフォームビルド含む）は `dist/proofread-scroll-fix-20261211/`。

- 全 66 テーマ（大角丸ピル型・直角・暖色・ダーク・グラデーション・Fluent/Acrylic）で文章テンプレートパネルおよびアイデア返信カードのデザインが破綻しないよう統一修正した（`text_templates.go`・`ideas.go`・`text_templates_windows_test.go`）。カードに `radiusCard`、内側プレビュー・入力枠に同心角丸 `min(radiusControl, card-4)`、全ボタン・ダイアログに `radiusBtn` / `radiusControl` / `shadowModal` を適用し、固定の青グレー（`panelTheme().secondary`/`faint`）を `s.Palette.TextMuted` 系へ置換して暖色・モノクロ・ダークに完全追従。さらに `actionGrad` 付きテーマのプライマリボタン（挿入・保存・作成）にグラデーション＋`actionText` を適用し、展開カードの左縦棒をアクセント色アイコンへ変更。アイデア返信カードの縦ガイド線もカード外側のインデント領域へ移動して大角丸からのはみ出しを解消した。全パッケージテストおよび代表 8 テーマ（`default`・`standard`・`coral-light`・`drive-light`・`blue-sky-dark`・`promise-light`・`rose-dark`・`fluent-dark`）の PNG（`.tmp/theme-matrix-20261211/`）で確認。最新の Windows x64 セットアップ EXE は `dist/text-template-all-themes-20261211/`。

- パンくずのプロジェクト切替ポップオーバー（`breadcrumbs.go`）およびチェックポイント比較カード（`checkpoint_view.go`）の折りたたみ矢印（Unicode 文字 `"›"` / `"⌄"` および戻る矢印 `"‹"`）を、幾何学的中心の揃った SVG アイコン（`writingIcons["chevronRight"]` / `writingIcons["chevronDown"]` / `writingIcons["back"]`）へ置換し、展開時の縦位置・サイズズレを解消した。`TestScopeHomeAndBreadcrumbs`・`TestCheckpoint*`・PNG（`.tmp/breadcrumb-chevron-fix-20261211/`）で確認。最新の Windows x64 セットアップ EXE（文章テンプレート刷新＋シェブロン修正）は `dist/text-template-and-chevron-20261211/`。

- 文章テンプレートの UI・操作性を「ツリー折りたたみ型（案A）」へ刷新した（`text_templates.go`・`internal/document/text_templates.go`・`internal/document/text_templates_test.go`・`chrome.go`・`panels.go`・`table_palette.go`・`body_links.go`・`continuous.go`・`internal/editor/editor.go`・`internal/editor/input.go`・`text_templates_windows_test.go`）。プルダウンを廃止して全フォルダーの折りたたみツリー（フォルダーアイコン付きスレート見出し＋縦ガイド線＋枠付きテンプレートカード＋本文1行スニペット）・検索欄・ホバー即挿入・ダブルクリック即挿入・インライン展開プレビュー（右上 `×` 閉じ＋プライマリ挿入ボタン＋複製/移動/削除メニュー分離）を実装。さらに、フォルダー見出しおよびテンプレートカードのドラッグ＆ドロップによる並べ替え・フォルダー間移動（テンプレートの手動並び順を保持）、ならびにパネル内インライン編集・インライン新規作成・インラインフォルダー作成／改名（`ScrollIntoView` 自動追従付き）を実装した。コマンドパレットの本文検索・1行スニペット・フォルダー順表示、本文右クリックの「文章テンプレート」サブメニュー、専用アイコン `textTemplate` も導入。Go 全テスト・`TestAppTypingRetainedWorkBudget`（`Made=0`）・PNG（`.tmp/text-template-planA-v3-20261211/`）で確認。手元用の Windows x64 セットアップ EXE は `dist/text-template-planA-v3-20261211/`。

- 文章テンプレートパネルの「フォルダーを並べ替え…」で、「未分類」を含むフォルダーを上下に移動し、ライブラリごとに順番を保存できるようにした。検証用 PNG は `.tmp/text-template-folder-order-20261211/`。

- 文章テンプレートの選択中の行をもう一度クリックするか「選択解除」を押すと、プレビューを閉じて一覧だけ表示するようにした。選択中もプレビューを約4行に抑え、一覧の表示領域を確保した。検証用 PNG は `.tmp/text-templates-preview-20261211/`。

- 文章テンプレートを本体機能として追加した。ライブラリの `.then/text-templates.json` にタイトル・本文・一階層のフォルダーを保存し、パネルまたはコマンドパレットから挿入する。選択範囲の登録、プレビュー、移動、フォルダー管理に対応。検証用 PNG は `.tmp/text-templates-20261210/`。

- MyGo 1.0 移行後、キャンバスを拡大・縮小するとカードと接続線が画面外へずれる問題を修正した。MyGo の `Pose` に左上の拡縮原点を直接指定する。`TestCanvasCardsPaintAtReducedZoom` と修正前後の PNG（`.tmp/canvas-zoom-20261210/`）で確認した。手元用の Windows x64 セットアップ EXE は `dist/canvas-fix-installer-20261210/`。

- 0.8.1 の公開対象は、MyGo 1.0 beta.4 移行後の変更と PR #91 の復元タブの自動保存修正を含む。GitHub Releases 向けの配布物は Windows x64 の NSIS セットアップ EXE。
- MyGo 1.0 移行後、前回のセッションから復元した原稿タブで、入力しても「保存済み」と文字数が変わらず、自動保存が始まらないことがあった。復元時にも通常のタブと同じ `newTab` を使い、本文の変更通知を登録するよう修正した。`TestRestoredTabsAutosave` で縦書き・横書きの IME 入力、保存状態、文字数、ディスクへの書き込みを確認した。描画 PNG は `.tmp/autosave-status-20261209/`。
- MyGo 1.0 beta.4 への移行と、その後の回帰修正・画面調整を `main` へ統合する対象にまとめた。Windows 実機での日本語 IME・長文の操作感・OS 背景素材・WebView2 の確認項目は「次の作業」に記載した。
- 連続編集モードで別ファイルへ移動したときにパンくずリスト（ファイル・見出し）とファイルツリーの選択中ファイル・補助パネル（見出し・検索パネル等）が連動するよう修正した（`continuous.go`・`panels.go`・`reactive.go`・`breadcrumbs.go`・`project_tree_outline.go`・`search.go`・`continuous_mode_windows_test.go`）。`OnActiveChange` および連続編集内のファイル／フォルダ／見出しクリック時に `topbar`・`panels`・`search` シグナルとプラグインホストを更新し、`panelLayer` の `ui.Dynamic` 内と `panelSearchView` が古い `tab` を掴んでいた問題を `a.currentEditingTab()` 参照へ修正。パンくず・ファイルツリー見出しクリックも連続編集対象ファイルなら連続編集のままジャンプし、裏の通常タブ（`a.active`）や通常タブモードの挙動には影響しない。あわせて、縦書き時の全角「＝」（`U+FF1D`）およびダブルハイフン「゠」（`U+30A0`）を縦向き（OpenType `vert` 優先・非対応時は90度回転、横書き・縦中横は正立維持）に修正した（`internal/editor/glyphs.go`・`internal/editor/glyphs_windows_test.go`）。`TestContinuousBreadcrumbsAndTreeSync`・`TestContinuousEditingMode`・`TestAppTypingRetainedWorkBudget`・`TestVerticalFullwidthEqualsOrientation`・`mygo vet ./...` 0 件および PNG（`.tmp/continuous-sync-equals-20261209/`）で確認。
- Default（ライト：`id: "default"`）の配色およびデザインを「Seamless Folio」構成へ刷新した（`theme_default.go`・`themes_data.go`・`chrome.go`・`theme_picker.go`・`app.go`・`panels.go`・`project_tree.go`・`project_tree_outline.go`・`theme_default_windows_test.go`）。外殻 `#dde3ec`（トップバー・タブ帯・タスクバー・ステータスバー）→ 接続アクティブタブ＆作業面レイヤー `#eef2f7` → ドックパネル `#fafbfd` → 純白原稿シート `#ffffff` の 4 段階レイヤーで OS 非依存に立体構造を揃え、ファイルツリー行／見出し行のインセット角丸選択＋左縦ピル、およびタスクバーの枠付き丸チップを実装した（Default ダーク `id: "dark"` は現状維持）。あわせて Fluent テーマ（ライト・ダーク／Mica・フォールバック両方）のパネルタスクバーチップに 1px 枠線と面差を追加して隣接チップの境界を明確化した（`theme_material.go`・`panels.go`）。`mygo vet ./...` 0 件・`TestDefaultLightSeamlessFolio`・`TestFluentTaskbarChipBorders` および PNG（`.tmp/default-folio-verify-20261209/`）で確認。
- ファイルツリーのファイル名を進捗の色で表示するかを設定「ファイルと起動」の「ファイルツリーのファイル名を進捗の色で表示」（`colorizeFileTreeNames`、既定オフ）で切り替えられるようにした（`settings.go`・`project_tree.go`・`settings_state_test.go`・`file_settings_windows_test.go`）。既定オフではファイル名を通常の本文色（`s.Palette.Text`）で統一し、右端の進捗記号・フォルダドット・凡例のみ進捗色とする。オンにすると進捗ごとの色分けを有効化する。Go テストと PNG（`.tmp/tree-name-color-20261209/`）で確認。
- ブランチ `migrate/mygo-v1.0.0-beta.4` で MyGo を `v0.10.0` から `v1.0.0-beta.4`（retained・signal 駆動エンジン）へ全面移行した（`go.mod`・`reactive.go`・`internal/editor`・`internal/plugin`・`package main`・全テスト）。
  - ドメイン分割シグナル（`app`・`topbar`・`tabs`・`dock`・`panels`・`taskbar`・`status`・`adjLinks`・`modals`・`screen`）と `centerStageKey` により、本文の入力・IME 変換・キャレット移動・スクロールで本文キャンバス・タブ・トップバー・パネルを再構築しない構成にした。あわせて、ファイルツリーの `TrackScroll` 保持、検索／連続クイック検索／アイデア検索欄の入力中フォーカス維持、モーダル開閉時の `navigationDisabled` 同期を整備した。
  - `mygo vet ./...` は指摘 0 件、`go test -count=1 ./...` は全パッケージ通過。保持型パフォーマンス予算テスト（`TestEditorRetainedWorkBudget`・`TestAppTypingRetainedWorkBudget`）で、定常入力 10 文字・IME 変換確定・キャレット移動＋スクロールのすべてで `Made=0`（UI ノード新規生成 0）、`Untracked=0`・`StaticEffects=0`・`OwnedWrites=0` を検証した。
  - Windows amd64・macOS arm64・Linux amd64 の 3 プラットフォームビルド通過、および 9 画面の PNG（`.tmp/mygo10-verify/`：ポータル・縦書き本文・コマンドパレット・原稿用紙・ドックパネル・Canvas・コルクボード・テーマ選択・書き出し）を目視確認した。
  - MyGo 1.0 移行リグレッション調査（`.tmp/mygo10-regressions/REPORT.md`）の R1〜R4・C1〜C3 および追加監査で見つかった `heading_move.go` の `p.Border` 引数順誤りを修正した：`s.Palette.Accent` の `.Over()` 黒混色解消、`ScrollState` 共通管理によるパネル・モーダル・各画面・Ticket の `TrackScroll` 保持（`theme_picker.go` のビルド時 `.Y()` 読み出し除去を含む）、`golang.org/x/image/webp`・`bmp` デコーダ登録、ウィンドウリサイズ時のトップバー／タスクバー／パネル層／テーマ選択の再構築ゼロ化（`NewMemo`＋スタイルバインディング化）、`"システム"` テーマでの `c.SetThemes` 追従と設定モーダル等のリアルタイム更新。正式回帰テスト 7 本（`mygo10_regressions_windows_test.go`）・`mygo vet ./...` 0 件・全パッケージテスト・PNG 6 枚（`.tmp/mygo10-regressions-verify/`）で確認済み。
- 0.8.1 で、Canvas の「投稿を追加」「資料を追加」をフォルダーの追加アイコンに変更した。「この順で原稿を作る」は原稿アイコンを使う。
- 設定「Then について」にバージョンを表示する。通常版は GitHub Releases の公開版を確認してセットアップのダウンロードに進み、MSIX 版は Microsoft Store の更新画面を開く。`0.8.01` と `0.8.02` は `0.8.1` より前の公開版として比較する。
- Microsoft Store 用の x64 MSIX を生成する `scripts/build-store-msix.ps1` を追加した。検証用 ID で MakeAppx による生成・展開と実行ファイルの SHA-256 一致を確認した。正式パッケージの生成には Partner Center の製品 ID が必要。
- MyGo 1.0 beta.4 は旧 UI API との互換がなく、本文の描画と Ticket でコンパイルが止まった。0.8.1 は MyGo 0.10.0 でビルドする。Default は現行と3案を `.tmp/default-081-options/` で比較し、製品の配色は案の決定後に更新する。
- Microsoft Store への対応は延期。MyGo 1.0 beta.4 の公式移行ツールでアプリ全体に74ファイル・1,960件、本文エディタ内に15ファイル・91件の指摘が出た。件数には同じ種類のスタイル変更を含む。Default（ライト）は既存の画面構成で、濃紺のトップバーと淡い緑灰色の操作面の2案を `.tmp/default-081-refined/` で比較する。
- Default（ライト）の検討は保留。MyGo 1.0 beta.4 の移行工数は未測定。公式ツールの指摘件数は移行範囲を調べるための値として扱う。

- 0.8.02 で、縦書きの「─」を縦向きに表示し、連続する線をつなげるように修正した。
- 0.8.01 で、ファイルツリーの進捗記号から原稿を開かずに進捗を変えられるようにした。
- スクリーンショット付きの利用者向けクイックスタートガイド（`docs/QUICKSTART.md`・`docs/images/quickstart/*.png` 9枚）を作成し、`README.md` からリンクを追加した。スクリーンショットの本文サンプルには青空文庫の宮沢賢治『銀河鉄道の夜』ほかを使用し、`THEN_QUICKSTART_SHOTS=docs\images\quickstart go test -run TestGenerateQuickstartScreenshots .`（`quickstart_screenshots_windows_test.go`）で再生成できる。
- 0.8.0 の Windows x64 向け NSIS セットアップに著作権情報を追加した。公開用のダウンロード案内はセットアップ EXE に揃え、開発構成は `CONTRIBUTING.md`、機能追加と改善は `CHANGELOG.md` にまとめた。
- Fluent テーマの通常のタブ表示で、Mica 上の選択タブと共通の背景面をつなぎ、その内側で編集面と左右の固定パネルの上下端を揃えた（`app.go`、`TestFluentWorkspaceAlignsWithDockedPanels`）。
- 文書タブが溢れたときに横スクロールできるようにした（`app.go` の `tabStripWheel`・`tabStripItemWidth`、`tab_scroll_windows_test.go`）。固定版 `DocumentTabs.tsx` と同じく縦ホイールを横送りにし、スクロールバーは出さず、タブは 210〜116 DIP で縮めてから溢れさせる。
- Go 独自テーマ「Fluent」（`fluent-light`/`fluent-dark`）と「Acrylic」（`acrylic-glass-light`/`acrylic-glass-dark`、`theme_acrylic.go`）を追加し全67テーマ（ライト36・ダーク31）とした。Acrylic は `themeDefinition.acrylic` の壁紙をルートに描き、各面を `plugins/glass` の `glass.Glass`（`Material`）で描く。ID の `acrylic-light`/`acrylic-dark` は旧 Tauri の廃止テーマの別名として使用済みなので使わない。
  - 利用者の指示：Acrylic は OS の本物の背景素材（デスクトップが透ける）でなければならず、Fluent は配色だけでなく Fluent 2 の規則（素材・レイヤー・TabView・選択ピル・フォーカス）に従うこと。テーマで UI フォントを指定しない（不具合の元になるため外すよう指示あり）。ウィンドウは Windows では常に Mica 付きで作り、`syncWindowMaterial` でテーマごとに切り替える（`theme_material.go`）。素材の有無は `ui.Context.Vibrancy` と `writingPalette.backdrop` で判定し、素材なしの環境ではアプリ描画の代替に戻る。実機の画面取得は `.tmp/material-qa-20261205/run.ps1`（隔離設定で起動し、ウィンドウ範囲を取得）。`TestFluentAndAcrylicThemes` と PNG（`.tmp/theme-fluent-acrylic-20261205/`）で確認。

- 設定「本文」で縦書きと横書きのエディタ文字表示幅を常に並べて個別に設定できるようにした（`settings.go`・`internal/editor/editor.go`・`internal/editor/scrollbar.go`・`appearance_focus_windows_test.go`・`settings_windows_test.go`・`settings_state_test.go`）。従来は現在の本文方向に対応する片方のスライダーしか表示されていなかったが、`文字表示幅（縦書き）`（`editorMeasureVertical`）と `文字表示幅（横書き）`（`editorMeasureHorizontal`、横書き本文および資料ノートへ適用）の2本を常時表示し、本文方向を切り替えずに独立して調整できるようにした。あわせて `Editor.MeasureLimit` がスクロールバー込みのペイン外形（`paneWidth`・`paneHeight`）から連続表示時のスクロールバー軸を差し引いて基準 px を求めるようにし、縦横切替の前後でも両方の px 換算がぶれず実描画幅と一致するよう修正した。Go テスト（`TestBodySettingsMeasurePx`・`TestBodySettingsDirectionAndManuscriptWidth`・`TestWritingSettingsRoundTrip`）および PNG 3枚（`.tmp/measure-split-20261205/`）で確認。
- Go 版向けテーマラインナップと配色を見直した（`themes_data.go`・`theme_picker.go`・`chrome.go`・`app.go`・`panels.go`・`body_links.go`・`continuous.go`・`appearance_focus_windows_test.go`・`settings_state_test.go`）。
  - `Default`（ライト）：コントラスト比ベースで配色を再設計し、補助文字（`textMuted: #536074`）を全サーフェス上で WCAG AA 4.5:1 以上（5.22:1〜6.38:1）、スクロールバー（`#8896a8`）を 3.01:1、境界線（`#c4cdd9`）およびトップバー・タブバー・サイドバー・ホバーの面階層を明確化。
  - `Orchestrating`（ライト・ダーク）：面への全面グラデーションを避けた独自の「プリズム・ヘアライン（光のライン）」設計を採用。トップバー・エディタ・サイドバーは静かなフラットに抑えつつ、トップバー下端（2px）・アクティブタブ下線（2px）・アクティブタスクバー下線（2px）・アクションボタン・スウォッチに NEC ブルー（深いインディゴ→ロイヤルブルー→ブライトブルー）のグラデーションラインを配した（`topbarAccentGrad`、カード角丸 12px、ダークは 1px 枠線付き）。あわせて、`editorBg` を持つ既存ダークグラデーションテーマで `ui.Themed` の不透明背景がエディタグラデーションを覆っていた不具合も修正（`body_links.go`・`continuous.go` に `.Background(ui.Transparent)` を追加）。
  - `Promise`（ライト）：エディタ背景の緑の主張を抑えるため、紙面グラデーションを白基調（`#ffffff`→`#fcfdfc`→`#f3f6f4`）、右上ラジアル光を低彩度・`alpha: 0.055`、周囲キャンバスを `#e4ebe7` へ落ち着かせた。
  - `Promise`（ダーク）：トップバーのグラデーション右端の明るいミントを廃止し、深いフォレストグリーン（`#071b12`→`#0c3322`→`#174d36`）へ落ち着かせ、白文字コントラスト全域 8.99:1 以上・`topbarCaptionDark: true` とした。
  - テーマ整理：`Shuboku`（ライト、`sen-light`）・`Newsroom`（ダーク、`newsroom-dark`）・`Education`（ライト、`education-light`）を廃止し全63テーマ（ライト34・ダーク29、のちに Fluent・Acrylic を足して67）とした（`Newsroom` ライト・`Shuboku` ダーク・`Education` ダークは存続）。既存設定互換のため `legacyThemeAliases` で `sen-light`→`newsroom-light`、`newsroom-dark`/`skeuo-dark`→`sen-dark`、`education-light`→`default` へ自動フォールバックする。
  - WCAG コントラスト検証・廃止フォールバック検証・描画テスト（`TestThemeRevisionsContrastGradientsAndRetirements`・`TestAppearanceSettingsAndThemePicker`・`TestWritingSettingsRoundTrip`）および PNG（`.tmp/theme-review-20261205/`・`.tmp/theme-review-20261205-prism/`）で目視確認。
- 箇条書き（リスト行・ぶら下げ折り返し）や揃え・地付き（`>>`・`［＃地付き］`・`[(al:...)]`）のようにインセットを持つ行で、行番号まで本文の字下げに引きずられてずれる不具合を修正した（`internal/editor/draw.go`・`internal/editor/typesetting_options_windows_test.go`）。Tauri 固定版 `6b8766b`（`VerticalTextEditor.tsx` の `blockRect.left` / `blockRect.top` 基準）に合わせ、`drawLineNumber` が `firstCell` のインセット後座標ではなく `e.geometry.InlineStart()` を基準に行番号を描画するよう変更し、リスト行の字下げ・ぶら下げ体裁はそのまま維持しつつ行番号だけを全行で揃えた。横書き・縦書き・各ページ表示の Go テスト（`TestLineNumbersStayAlignedOnIndentedLines`）および PNG 4枚（`.tmp/list-line-numbers-20261205/`）で確認。
- Word（DOCX）書き出しの目次生成を修正した（`internal/export/docx.go`・`internal/export/docx_toc_test.go`・`internal/export/export_test.go`）。Tauri 固定版 `6b8766b` 由来で本文側の `TC` フィールドに `<w:rPr><w:vanish/></w:rPr>` が付いていたため Microsoft Word の目次更新で「目次項目が見つかりません。」になる問題と、Word の編集記号表示（¶）オン時に見出し先頭に `{ TC "..." \l N }` が表示される問題をあわせて解消した。見出し段落に対応する目次項目は `Heading1`〜`Heading6` を継承した専用スタイル（`ThenTocH<h>L<t>`）＋ `TOC \t "..." \h \z` で収集して `TC` フィールドを一切埋め込まない方式とし、先頭見出しを持たないファイルのみ `<w:vanish/>` なしの `TC` フィールド（`\f \l "1-3"`）でフォールバックする。Go 単体テスト（`TestDocxTocStyleMappedAndFallback`・`TestExportMatchesTauri6b8766b`）および Microsoft Word 実機での目次自動更新・PDF 出力（横書き A4・縦書き B6・複数ファイル 3階層・見出し無し混在）の目視確認で検証した。
- パネルのウィンドウスナップ風 6ゾーン擬似サイドバー＋上下分割（押し出し方式）を実装した（`panel_dock.go`・`panels.go`・`panel_chrome.go`・`chrome.go`・`app.go`・`appstate.go`・`session.go`・`project_tree.go`・`project_tree_reference.go`・`panel_dock_windows_test.go`）。全パネル（標準7種・資料・プラグイン）で、左右端／四隅ドラッグ時の半透明ゴースト枠プレビューによる6ゾーン（左・左上・左下・右・右上・右下）スナップ、2枚目配置時の自動上下分割、押し出しレイアウト（狭幅時は本文幅確保のためオーバーレイへ自動退避）、サイドバー幅・上下分割比率の境界ドラッグ＆ダブルクリック初期化、片方を閉じる／最小化時の自動全高展開と復元時の再分割、タイトルバーからの引き剥がし（アンスナップ）・6ゾーン配置ポップオーバー・右クリックメニュー、および `app-state.json` への保存・復元に対応。さらに Flat・Promise・Standard 等のフローティングカード系角丸テーマでは Tauri `shared-variants.css` に合わせて `--canvas-bg` 上に 8 DIP 余白・`--radius-card` 角丸・`--card-float-shadow` 影付きカードとしてサイドバーを描画し、配置ボタンには Lucide 風 SVG アイコン（`writingIcons["snap"]`）を採用、あわせて「ファイルツリー」切替ボタンの不要な省略表示も解消した。また、アイデアパネルのダークモード配色をアクティブテーマの `sidebarBg` 基準の控えめな明度差へ修正し（`ideas.go`・`panels.go`）、連続編集画面の上部ヘッダーを角丸テーマ時はカード内へ統合（`continuous.go`）、設定「ファイルと起動」に「タブの高さ」（`documentTabsHeight` 24〜48px、既定 35px）と角丸テーマ向け角丸タブを追加した（`settings.go`・`app.go`）。`TestPanelSnapAndDockWorkflow`・`TestPanelDockUnitTransitions`・`TestIdeaDarkContinuousCardAndTabHeight`・関連テストおよび PNG（`.tmp/panel-dock-20261205/`・`v2`・`v3`）で確認。
- 分離配色テーマ（`night-library-dark`・`blossom-dark`・`blossom-light`）でライブラリ画面・作品ホーム画面が操作部側の文字色と原稿面側の背景色で食い違い文字が見えなくなる不具合を修正した（`scope_home.go`・`theme_picker.go`）。Tauri 固定版の `.editorColumn` 配色に合わせ、`scopeHome` 全体を `a.editorTheme` で描画し、3テーマの `editorTheme` に原稿面用の `TextMuted`・`Border`・`SurfaceHover`・`Scrollbar` を設定。`TestLibraryHomeSplitColorThemes` と PNG 3枚（`.tmp/library-home-split-themes-20261204/`）で確認。
- 複数ファイルの連続編集として、案D（前後原稿リンク表示）と案C（フォルダー単位の連続編集モード）の両方を実装した。
  - 前後原稿リンク（`adjacent_links.go`・`internal/editor/scroll.go`・`body_links.go`・`settings.go`・`settings_state.go`・`table_palette.go`・`app.go`）：設定「執筆サポート」の「前後の原稿へのリンクを表示」（`showAdjacentManuscriptLinks`、既定オン、資料ノートでは非表示）により、本文の先頭／末尾が可視範囲にあるとき（ページ表示では最初／最終ページ）にバインダー順の前後原稿への移動ピルを表示する。`Alt+PageUp` / `Alt+PageDown`・コマンドパレットからも移動可能。Go テスト（`TestAdjacentManuscriptLinks`・`TestWritingSettingsRoundTrip`）と縦横 PNG 4枚（`.tmp/adjacent-links-20261203/`）で確認。
  - フォルダー連続編集モード（`internal/editor/continuous.go`・`continuous.go`・`app.go`・`autosave.go`・`panels.go`・`search.go`・`properties_panel.go`・`outline.go`・`breadcrumbs.go`・`project_tree.go`・`fileops.go`・`split.go`・`table_palette.go`・`notation_dialog.go`・`tidy_dialog.go`）：トップバー画面モード切替「連続編集」、フォルダー右クリック「連続編集で開く」、コマンドパレット「連続編集を開く」から開くコルクボード同列のタブバー非表示モード。フォルダー配下の原稿（素材除外・バインダー順）を境界罫線＋ファイル名付きで1本の連続キャンバスに描画し、境界をまたぐ操作はカーソル移動のみ（選択・削除・Undo/Redo はファイル単位）、原稿用紙・ページ表示ではファイルごとに新しいページから開始。既開タブとは同一 `*manuscriptTab` を共有し、未開ファイルも含め 700ms 自動保存（BOM/CRLF/フロントマター保持・外部変更競合・復旧）と周辺パネル（プロパティ・見出し・この場面・つながり・校正）・パンくず・ステータスバー（`現在ファイル字数 / 合計字数`）・`Ctrl/⌘+F` 横断検索／置換を連動させた。縦書き行番号表示時のファイル名ラベル位置回避（上余白確保・狭幅時下余白退避）と、クリック・設定変更・リサイズを含むタイプライタースクロール追従も修正し、Go テスト（`TestContinuousEditingMode`・`TestContinuousTypewriterAndLineNumbers`）と PNG 5枚（`.tmp/continuous-mode-20261203/`・`.tmp/continuous-mode-20261204/`）で確認。
- 縦書きの矢印記号（`← ↑ → ↓ ↔ ⇒ ⇐ ⇔` など UAX #50 `Vertical_Orientation = R` の矢印ブロック `U+2190..U+21FF` ほか）を、Tauri 固定版の `text-orientation: mixed` に合わせて時計回りに90度回転して描画するようにした（`internal/editor/glyphs.go`、横書き・縦中横・異体字セレクタ `\uFE0F` 付き絵文字矢印は正立を維持）。3書体の画素方向テスト（`TestVerticalArrows`）と縦横 PNG（`.tmp/vertical-arrows-20261203/`）で確認。
- 起動ポータルの標準幅レイアウトを変更し、左半分のロゴ・操作ボタン列を固定、右半分の「最近のライブラリ・プロジェクト」一覧を独立して縦スクロールできるようにした（狭幅は従来どおり縦積み全体スクロール）。Go Tester と PNG（`.tmp/portal-same-file-split-20261203/`）で確認。
- 同じファイルの離れた箇所を一時的に並べて編集できる同一ファイル分割表示を実装した（`internal/editor/mirror.go`・`split.go`・`body_links.go`・`app.go`・`panels.go`・`table_palette.go`）。タブの右クリックメニューおよびコマンドパレットの「同じファイルを並べて表示」から開き、単一の `*document.Document`（本文・Undo/Redo・未保存状態）を共有しつつ左右ペインごとに独立したカーソル・選択・スクロール位置を保持する。ペインのクリック切替・入れ替え・Ctrl/⌘+F・解除・自動保存（BOM/CRLF/フロントマター保持）を単体テスト・E2E テスト・縦書き／横書き PNG で確認。あわせて左右分割中にタブバーから別ファイルへ切り替えると古い `tab` と `besideTab()` が重複キーでクラッシュしていた不具合を修正（`app.go`・`split.go`、`TestSplitTabSwitchDoesNotCrash`）。
- アプリバージョンを `0.8.0` に更新し（`version.go`・`cmd/genwinres`・`rsrc_windows_*.syso`）、リポジトリ内の `scripts/build-windows-installer.ps1`・`scripts/windows-installer.nsi`・`scripts/install-windows.ps1`・`scripts/uninstall-windows.ps1`・`THIRD_PARTY_LICENSES/` から Windows x64 向け exe 形式インストーラー（`dist/Then-0.8.0-windows-amd64-setup.exe`）をビルドできるよう整備した。
- 縦書きの行番号を9 DIP 上げ、タブの中クリックで対象タブを閉じる操作を追加した。固定版のソースと照合し、Go の描画 PNG と操作テストで確認した。
- `maybefix/Then` の `main` は Go 版に切り替わり、旧 Tauri 版は `legacy/tauri` に保存済み。ここでの移行前の Go 実装はローカルコミット `d4004a9` に記録している。
- 固定版に合わせ、資料ノートは分割ペインでも横書き・連続表示とし、原稿用紙とタイプライター追従を解除した。設定「執筆サポート」に、原稿のタイプライター追従の補間を切り替える「固定位置への移動を滑らかにする」（既定オフ）を追加した。
- 資料ノートとタイプライター追従の変更は `maybefix/Then` の PR #82 で CI 通過後に `main` へマージ済み（`eaa295d`）。`dist/then-note-typewriter-0.8.0/` に Windows x64 の NSIS セットアップ EXE を作り、隔離フォルダーで導入と実行ファイルの SHA-256 一致を確認した。
- GitHub の `legacy/tauri` を `6b8766b2` で作成済み。Go 版の統合元は `d4004a9`。0.8.0 の版番号は `internal/release/VERSION` に置く。
- Windows で利用者に表示するアプリ名を「Then」、配布・インストールする実行ファイル名を `Then.exe` に統一する。以前の Go 版から更新するときは旧実行ファイルと自身の旧ショートカットを置き換える。共存用のインストール先・設定先は維持する。
- 済み（Go テストと PNG で確認し、README.md と COMPATIBILITY_PLAN.md に記録）
  - ルビの位置、太字、欧文・半角空白の幅と横倒し
  - 箇条書きの字下げとぶら下げ
  - コメント行（色、畳み、Ctrl+Shift+/）
  - 折り畳み中のコメントをキャレットのあるまとまり単位で開く。切替時にコメント内のキャレットを隣の表示行へ移す
  - 折り畳んだコメントをまたぐ Backspace・Delete の行結合と Undo・Redo。切替時は連続表示のキャレットの行送り方向の位置、ページ表示の先頭の原文位置を基準に表示を補正する
  - 縦中横の数字の `fwid`、感嘆符・疑問符のサイズと下寄せ、その他の組の `tnum`
  - コードブロックと行内コード
  - 青空文庫の注記、`[(al:…)]`・`>>`・`［＃地付き］` の揃え、両端揃え
  - 改行記号、現在行のハイライト、「」内の色分け
  - Markdown の表、画像のホバープレビュー（ローカルと http/https）
  - 表のセル内折り返し、空セルの直接入力と日本語 IME の確定・Undo・Redo、Ctrl/⌘+P からの表の挿入と列揃え。縦書き・横書きの連続表示とページ表示を確認。
  - 原稿用紙モード（字詰め・行数・升目・ページ境界・欧文のマス揃え・ぶら下げ・枚数表示・専用の文字サイズ）
  - ステータスバーの文字数（固定版の TS と8通り一致）
  - 書式の設定の保存と復元
  - 設定を中央のモーダルに変更。外観、ファイルと起動、本文、原稿用紙、執筆サポートを左のカテゴリから選ぶ。本文方向の変更、原稿用紙での文字表示幅の無効化、チェックポイントの表示設定を追加
  - 横倒しの欧文・数字のぼやけを修正。デバイスピクセルに合わせ、100%・125%・150%で検証
  - 編集画面のページ表示、横・縦のページ送り、ページ内のクリックとキャレット追従、原稿用紙の空欄の升目
  - Windows で固定版と Go の縦中横、コメント切替、ページ送り、Markdown の表を同じ試料で表示。Google 日本語入力の確定と取消を実機で確認。Go の縦書きで候補が入力位置に重なるため、未確定範囲のある列のすぐ下に基準点を調整
  - 見出し・太字フォント（設定・保存・字幅と折り返し・原稿用紙）
  - 本文の書式操作：Ctrl/⌘+B 太字、Ctrl/⌘+I 圏点、Ctrl/⌘+0〜6 見出し、Ctrl/⌘+/ 行コメント化。コマンドパレットと右クリック（圏点）からも同じ処理を呼ぶ。固定版の TS と39通り一致（`.tmp/aux/tauri-format-check.mjs`）
  - 右クリックの「独自記法」（ルビ...・縦中横・圏点・記法をクリア）と「行の操作」（文章方向...）、コマンドパレットのルビ…・縦中横・文章方向…・記法をクリア。ルビと行指示のダイアログ。固定版の TS と53通り一致（`.tmp/aux/tauri-notation-check.mjs`）
  - 原稿を整える（右クリックの「行の操作」とコマンドパレット）。固定版の TS と10通り、全オフセットのキャレットまで一致（`.tmp/aux/tauri-tidy-check.mjs`）。キャレットの移し方 `notation.MapOffset` は固定版の `mapTextOffsetThroughChange` の移植で、本文全体を差し替える他の処理にも使える
  - コマンドパレットを固定版の配置・行の見た目（使えない理由とヒント）に合わせ、保存点・チェックポイント・別のプロジェクト・最近の作品を開くを登録。アイデアと Idea Board、プラグインは Go に機能がないため未登録
  - 設定の「ファイルと起動」を固定版の文言に合わせ、「プロジェクト切替にパスを表示」（`showWorkspacePaths`）を追加。プロジェクト切替とコマンドパレットに反映
  - 隔離 Tauri QA ビルド（`6b8766b`）で、右クリックの下位メニュー、ルビ・行指示・原稿を整えるの各ダイアログ、コマンドパレットを実機撮影・計測し、Go 版と見比べた（18秒、QA 状態の復元確認済み）
  - 設定の「ファイルと起動」の残り（見出しのガイド線 `showOutlineGuides`、文書タブの表示 `showDocumentTabs`、表示方法 `documentTabsDisplayMode` の常に表示／上端ホバー表示）を移植。Go テストと PNG で確認
  - ファイルメニューの未移植項目（テンプレートに登録・新規ファイル作成のテンプレート選択・原稿を整える・ヘルプ「基本の操作」）を固定版 `TopbarFileMenu.tsx`・`templateActions.ts`・`HelpModal.tsx` に合わせて移植。Go テストと PNG で確認（エクスポートは未実装のため未登録）
  - 設定「本文」（文字表示幅の px 表示）および「外観」（ライト36・ダーク30の66テーマ一覧モーダル、グラデーション・角丸・固有の影・トップバー配色・分離配色・スウォッチ角丸クリップ、Windows キャプションボタンの明暗連動、UI フォント `uiFontFamily`、開始画面フォント `startPageFontSource`、UI 表示サイズ `uiFontScale` 85%〜130%、集中表示と完全フルスクリーン `focusModeUsesNativeFullscreen`）を移植。Go テストと PNG で確認
  - 執筆サポート「行罫線を表示」（`showLineRules`、Tauri 後続コミット `ff2d1cf5` を取り込み）と、トップバー右上の画面切り替え UI（Tauri 準拠の `.modeMenuButton` 形状、アイコン＋画面名＋下矢印で本文・キャンバス・チェックポイントを切替）を実装。Go テストと PNG で確認
  - 隔離 Tauri QA ビルド（`6b8766b`、配信 JS SHA-256 `9c0b44db…1991` 照合済み、21秒）で、トップバー画面切り替え、ファイルメニュー、テンプレート登録、ヘルプ「基本の操作」、設定モーダル（外観・66テーマ一覧・ファイルと起動・本文 px 表示・執筆サポート）、集中表示を実機撮影・計測し、Go 版と見比べた（QA 状態復元確認済み）
  - IME 変換待機中（未確定入力中）にパネル・パンくず・タスクバーが薄くなる不具合を修正（`navigationDisabled()` から `MarkedRange()` を外し、ショートカット・置換・リンク起動だけ `activeComposing()` / `Composing()` で保護）。Go テストと PNG で確認
  - 文字列確定後の自動保存・保存・プロパティ編集でファイルツリーの見出し一覧と字数が一瞬リセットされる不具合を修正（単一ファイルの保存は `updateTreeTab` で該当ファイルだけ更新し、プロジェクト全体の再読込時も `invalidateTreeData` と `loadTreeData` の stale-while-revalidate で既存の見出し・字数を保持）。Go テストで確認
  - それ以前の BINDER 系（素材の複数選択ドロップ、閉じたタブからのリンク修正の取り消しなど）は、COMPATIBILITY_PLAN.md に記録済みです。
  - ファイルツリーから子見出しごとドラッグ移動（同一・別ファイル、見出し行の前後、ファイルの末尾、Ctrl/⌘ 複数選択）。外部変更時は中止し、書き込み失敗時は書き込み済みファイルの復元を試みる。
  - アイデアの投稿・返信・編集・削除・検索・受信箱、クイック投稿、ノート化と逆引き、共有 JSONL と既存の作品投稿の取り込み、本文へのドロップ、Idea Board の投稿カードと既存テキストカードの投稿化を実装。固定版を隔離 Edge で描画し、Go のパネル寸法、空のときに畳まれる投稿欄、絞り込み・検索、カードを PNG で照合。
  - アイデアの投稿本文を編集するときは3行分以上を確保し、折り返しに応じて10行分まで広がる。残りは欄内スクロール。Go Tester と PNG で確認。
  - Windows の縦書きで選択・未確定テキストの候補基準点を範囲全体の右下に変更。再変換の周辺文脈を絞り、補助パネルと検索は確定本文で索引化する。座標・文脈・索引のテストと描画 PNG で確認。
  - Windows の実機 QA（表示倍率125%）で Microsoft IME と Google 日本語入力の再変換候補を撮影。Go の候補は選択語の下に出て、固定版 Tauri は Microsoft IME が左、Google 日本語入力が右に出た。再変換キーから画面上の候補表示までは Go で各3回、固定版では Google 日本語入力で3回を記録。詳しくは COMPATIBILITY_PLAN.md。
  - 旧 Idea の受信箱・名前付きスレッド・付箋と取り込み資料を移行。Canvas に見出しカード、接続線、複数カードの操作、Undo・Redo、別ウィンドウ表示を追加。Go テストと PNG で確認。
  - Canvas の画面を固定版に合わせて作り直した（canvas_board.go）。方眼・パン・ホイール拡縮、見出し帯のないカードと四隅のリサイズ、固定版の接続線の形、上のバー、作成ツール、保存状態・履歴・拡大率の角、選択ツールバー、範囲選択。キャンバス中は文書タブを出さない。隔離 Edge の固定版 PNG と Go の PNG で照合。
  - Canvas の表示設定（色・書字方向・フォント・タイトル）、設定「キャンバス」、ボードの並べ替え・ゴミ箱・名前の変更と作成のモーダルを移植。縦書きカードは本文の縦書き組版（internal/editor）で表示・編集する。
  - Canvas の 100% で文字がぼける不具合を修正（100% は変形なし、パンはデバイスピクセルに揃える）。「この順で原稿を作る」を移植し、固定版の TS と11通り一致（`.tmp/aux/tauri-canvas-manuscript-check.mjs`）。
  - Canvas のスレッド（カードを重ねて入れる・外す・戻す、開閉、線と表示）を移植。固定版の TS と21通り一致（`.tmp/aux/tauri-canvas-threads-check.mjs`）。
  - Canvas の資料カード（画像・PDF・テキストのプレビュー、欠損表示、ツリーからのドロップ、別ウィンドウの「資料を追加」ポップオーバー、改名・移動時のパス追従）、ノートのファイルカードとインライン編集（素材フォルダー判定、閉じたノートの本文／原稿の概要編集と BOM・CRLF・フロントマター保持、開いているノートへのジャンプ）、他の作品・ライブラリ直下へのボードの移動・コピー（ファイルカードのテキスト化、資料コピーと欠損除外、移動時のゴミ箱移動）を移植。固定版の TS（`libraryTransfer.ts`・`retargetCanvasReferenceNodes`）と一致（`.tmp/aux/tauri-canvas-transfer-check.mjs`）、Go テストと PNG で確認。
  - コルクボードを移植（`corkboard.go`）。トップバー画面モード切替、フォルダー直下の原稿カード一覧（素材・サブフォルダー除外、進捗マーク、概要、字数と合計）、概要のインライン編集（タブ／閉じたファイルの BOM・CRLF・フロントマター保持、外部変更競合ダイアログと上書き）、ドラッグ＆ドロップ並べ替え、バインダー・パンくずからのフォルダー切替、ダブルクリック／Enter での本文遷移。固定版の TS（`synopsis.ts`・`synopsisWriter.ts`）と一致（`.tmp/aux/tauri-corkboard-check.mjs`）、Go テストと PNG（ライト・編集中・ダーク・狭幅）で確認。
  - グラデーション＋ラジアルグロー付きテーマ（Flat・Promise・Bronze・Moss・Violet・Rose）で `Absolute()` なラジアル層が本文の前面に重なってクリック・フォーカス・矢印キー・スクロールを奪う不具合を修正（`body_links.go`・`split.go`）。Flat・Promise・Standard・Minimal ほか32種のフローティングカード系テーマに `--canvas-bg` の 8 DIP 余白・`--radius-card` 角丸クリップ・`--card-float-shadow` を適用し、タブのアクティブ下線を 1 DIP に細く調整。角丸カード内のエディタスクロールバーは角丸半径に応じて両端を内側へインセットし、グラデーションテーマのガター背景と通常時トラックを透過にした（`internal/editor/scrollbar.go`）。行罫線とタイプライターガイドを物理 1px 幅でデバイスピクセル境界へスナップし、125% 等の高 DPI での行ごとの太さムラを解消（`internal/editor/draw.go`）。キャンバス初回表示時の画面外カード自動フィット、`boardSelected` 初フレームの 0×0 中央寄せ防止、ポインター不在時の誤パン防止を修正。Go テストと PNG で確認。
  - 校正（`internal/proofread/`・`internal/document/proofread.go`・`proofread_panel.go`）を移植。固定版の全13ルール（異字同訓128項目1,220語・同音異義語34組を含む）、辞書の一括入力・マージ・書き出し・候補抽出、3タブ校正パネル（指摘・ルール・辞書）、ジャンプ・置換・無視、設定と共通辞書の `app-state.json` 保存、プロジェクト辞書と無視リストの `.then/project.json` 保存および改名・移動・削除時のパス追従、TSV ファイル入出力を実装。選択カードと出典ボックスの左アクセント線は角丸クリップ内の子要素として描画するよう修正。固定版の TS と13ケース112指摘・辞書・候補抽出が一致（`.tmp/aux/tauri-proofread-check.mjs`）、Go テストと PNG で確認。
  - エクスポート（投稿用テキスト・DOCX・PDF：`internal/export/`・`internal/export/vivliostyle/`・`internal/document/export.go`・`export_pdf.go`・`export_actions.go`・`export_screen.go`）を移植。投稿用テキスト（カクヨム・なろう・プレーンテキスト、警告5種、書記素分割、コピー＆保存）、Go 標準 `archive/zip` による自前 OOXML DOCX 生成（縦横・ルビ・傍点・縦中横・表紙・画像表紙・目次・柱・ノンブル）、`embed.FS` 同梱 Vivliostyle Viewer（約 1.13 MB）＋ `mygo.Protocol` カスタムスキーム＋ MyGo `ui.WebView` プレビュー＆隠しウィンドウ `Page().PrintToPDF` による外部ブラウザ非依存 PDF 出力を実装。トップバー画面モード切替「書き出し」とファイルメニュー「エクスポート」から起動し、前付けと表紙画像を `.then/project.json`・`.then/export/cover.<ext>` に、プリセット・前回レイアウト・投稿用設定を `app-state.json` に保存。固定版 TS と投稿用5通り・連結/Vivliostyle HTML/DOCX 全XMLエントリ3通りがバイト一致（`.tmp/aux/tauri-export-check.mjs`）、Go テストと PNG 5枚に加え、Windows 実機 WebView2 での Vivliostyle PDF 生成（6ページ、表紙・目次・ルビ・傍点・縦中横）を `go-pdfium` レンダリング PNG で確認。
  - Go ネイティブプラグイン基盤と Ticket プラグイン移植（`internal/plugin/`・`internal/plugin/ticket/`・`plugins_host.go`・`plugins_modal.go`）。WebView を使わない純 Go 設計（`plugin.Host`・`plugin.NativePlugin`・MyGo Native UI 描画）へ置き換え、全8権限・プロジェクト別保存（`.then/plugin-data/<id>/storage.json`）・UTF-16 永続アンカー（`.then/anchors.json`、180 ms デバウンス・破損ファイル保護・改名移動追従）・管理モーダル（`disabledPlugins` の `app-state.json` 保存・有効/無効切替・再読み込み）・コマンドパレット・浮動パネル（単一表示制限・レイアウト保存）・トップバー画面モード・中央配置モーダル（Esc/背景クリック閉じ）・ステータスバー中央項目・選択時右クリック「プラグイン」サブメニュー・ショートカットを実装。実運用中の `Ticket`（`example.todo-board` v2.2.4、既存 `todoBoard.v1` / `ticket.current.v1` / `ticket.next-number.v1` 形式と完全互換、既定で有効）をカンバン（検索・状態移動・ドラッグ並べ替え・ゴミ箱復旧/2段階完全削除）・サイドバー2パネル・詳細モーダル・選択範囲からの作成（`Mod+Alt+T`）まで Go で移植。固定版 TS とのコアロジック照合（`.tmp/aux/tauri-plugin-check.mjs`）、Ticket ストレージ互換・ホスト権限・E2E UI テストおよび PNG 7枚（`.tmp/native-plugins-20261201/`）で確認。
  - 「ファイル・見出し」パネルのチェックポイント欄（`checkpoint_view.go`）の折りたたみ矢印（Unicode 文字から 11px SVG シェブロンへ置換）と「＋」ボタンのアイコン寸法（20px から展開時 13px／折りたたみ時 12px へ修正、Tauri `base.css` 準拠）を修正。また、配布準備としてファイルメニューから測定用の「性能試料を開く」「計測」（および F8 ショートカット・計測バー）を削除（`app.go`・`files.go`）。Go テストと PNG 3枚（`.tmp/checkpoint-dock-fix-20261201/`）で確認。
  - 段階6（配布と切替）：Tauri 版 Then（`%AppData%\local.then\app-state.json`・`templates/`）から Go 版へ読み取り専用で選択コピーする引き継ぎ機能（`tauri_migration.go`・`tauri_migration_ui.go`・`version.go`：最近開いた作品・フォントやテーマなど Go 対応設定のみ・タブ/カーソル/ツリー開閉・共通校正辞書・共通テンプレート、自動バックアップと1クリックの「取り込み前の状態に戻す」、初回準備画面・起動ポータル・設定「ファイルと起動」・コマンドパレットの4入口）と、コマンドパレット狭幅での長いパスヒント行崩れ修正（`table_palette.go`）を実装。Windows の共存インストール・上書き更新・アンインストール・配布 ZIP／SHA256SUMS 生成スクリプト（`scripts/install-windows.ps1`・`scripts/uninstall-windows.ps1`・`scripts/build-release.ps1`）と配布ガイド（`DISTRIBUTION.md`）を整備。固定版 TS（`storedStateModel.ts` の `normalizeState`、`.tmp/aux/tauri-migration-check.mjs` → `testdata/tauri_migration_expected.json`）との照合、Go 単体・E2E テスト、PNG 6枚（`.tmp/stage6-migration-20261202/`）、および隔離一時フォルダーでの Windows 導入・更新・削除スクリプト実行で確認。
  - Tauri 版ロゴ・`Then Serif`・OS アプリアイコンの統一（`internal/brand/`・`cmd/genwinres/`・`rsrc_windows_amd64.syso`・`rsrc_windows_arm64.syso`・`main.go`・`portal.go`・`idea_board.go`・`scripts/install-windows.ps1`）。固定版 `6b8766b` の `then-logo.svg`・`ThenSerif-Oblique.woff`（純 Go WOFF 1.0→SFNT 変換＋`ui.RegisterFont`、`ui.FontFamilies()` 候補からは除外）・`icon.ico`（16〜256px 全6サイズ）・`128x128@2x.png` を受け継ぎ、Windows `.syso` 埋め込み（`RT_GROUP_ICON` ID 1・PerMonitorV2 マニフェスト・バージョン情報）、非 Windows 向けのランタイム `Dock.SetIcon` / `window.SetIcon`（Windows は `.syso` 埋め込みの複数サイズ `RT_GROUP_ICON` を `LoadIconW` でそのまま使用し、256px PNG からの `CreateIconFromResourceEx` 縮小によるタスクバーアイコンの粗さを解消）、Windows インストーラのショートカット `IconLocation`、起動ポータルヘッダーの `Then Serif` ワードマーク（44 DIP ヘッダー中央へメニューアイコンと揃えて配置）と 58×58 DIP `then-logo.svg` マークを統一。アプリ画面上の利用者向け表記（ウィンドウタイトル・ポータル版表示 `Then 0.7.0`・引き継ぎダイアログ・Windows バージョン情報の ProductName/FileDescription）を「Then」へ統一（共存用の保存先・ファイル名はリポジトリ／切替方針確定まで維持）。Go テスト、ポータル PNG（`.tmp/brand-logo-fix-20261202/`）および `LoadIconW`／`LoadImageW` 描画比較で確認。
- Tauri との既知の違い（★は今後埋める）
  - 表：ブラウザーとネイティブの字幅・禁則・行送りにより、セル内の折り返し箇所と余白に差が残る。
  - 縦中横：Tauri の通常表示は前後に余白が付く。Go は常に1セル。横書きでは Tauri の記法内にも字形指定が効く。
  - コメントの折り畳み：連続表示の補正は Tauri が縦横両軸、Go がスクロール可能な行送り方向。固定版との実機画面の照合は次の節目で行う。
  - 原稿用紙：記法の中の欧文も Go はマスにそろえる（Tauri はそろえないため、後続がずれる。Go の方が整う意図的な違い）。
  - 集中表示：集中表示のアニメーション（280 ms）は Go では即時切替。
  - エクスポート：Noto CJK OTF（計約 39 MB）はバイナリ肥大を避けて未同梱（実行ファイル隣の `fonts/` にあれば自動配信、なければシステム日本語フォントスタックを使用）。別ウィンドウ起動はメイン画面内スタジオに統一。DOCX の目次は、Tauri 固定版 `6b8766b` の `<w:vanish/>` 付き `TC` フィールド方式だと Word で目次更新失敗や編集記号表示時の `{ TC ... }` 露出が起きるため、Go 版は見出しを `ThenTocH<h>L<t>` スタイル＋ `TOC \t` で収集し、見出し無しファイルのみ `<w:vanish/>` なし `TC` でフォールバックする。
  - プラグイン：WebView を使わない Go ネイティブプラグイン方式を採用（既存 JS/WebView プラグインの動的読み込みは対象外とし、実運用中の Ticket を Go ネイティブ移植。`.then/plugin-data/<id>/storage.json` と `.then/anchors.json` の保存形式は Tauri 版と完全互換）。パネルの最小化・復元アニメーション（190 ms）と透過フェード（140 ms）は Go では即時切替。
  - 固定版の設定・メニュー・ショートカットは COMPATIBILITY_PLAN.md に照合結果を記録。設定「ファイルと起動」「本文」「外観」「執筆サポート」は全項目に対応済み。
  - ページ送りは Tauri が滑らかにスクロールし、Go は用紙単位で即時に切り替える。

## 次の作業

- 次のリリースでは CHANGELOG.md から版別リリースノートへのリンクと、README.md の導入手順が現状に合っているか確認する。

- 次回の未公開版で初回の下書き作成を確認する。対象 SHA と添付 EXE のハッシュを照合し、正式公開は手動で行う。

- 統合版でセクション概要の保存・再起動後の復元と、資料 PDF を開いたままの本文入力を実機確認する。

- Windows の表示倍率125%で、名前付きパネルボタンの省略前後の位置と、パネル上部のアイコン横軸（ファイルツリー・アイデア・検索）を実機でも確認する。

- Windows 実機で英字混じりの原稿の矢印移動を、見開きや原稿の境界でも確認する。

- Windows 実機で折り返しとスクロールが重なる位置での連続入力・日本語変換・連続削除、セクション概要の IME 確定直後に終了した場合の復元を確認する。

- 次の実機確認で、Windows の表示倍率を変えても深い階層の見出しと開閉矢印が中央に揃うか確認する。

- 実作品のコルクボードでカード右上の進捗を変更し、ツリーの進捗フィルターと再起動後の表示を確認する。

- Windows の表示倍率125%で、BIZ UDゴシックのアイコン中央配置と長い資料名の収まりを確認する。

- エクスポート画面の WebView2 埋め込みプレビュー実機で、見開き／単ページ切替、白紙候補リストからのページジャンプ、任意書体選択時のライブ組版完了通知（実ページ数更新）を Windows 実機操作で確認する。

- セクションボードの概要インライン編集と見出し単独編集画面で、Windows 実機の日本語 IME・自動保存・ドラッグ並べ替え後の概要追従を確認する。

- 大容量の資料 PDF を2枚以上同時に開いた状態のメモリ使用量と、ドッキング時の横スクロールを実機で確認する。

- Windows の新規セットアップ直後に、縦横の混在したカラー資料のスクロールバー移動を確認する。コルクボードでは追加後の並べ替えと再起動後の保存状態を確認する。

- 次回の配布版の実機確認で、エクスプローラーから起動した Then.exe で資料 PDF と見出し別ボードのドラッグを確認する。

- 実際の作品で BIZ UDゴシックと Yu Gothic UI のパネル名の省略位置を比較する。

- 全テーマ共通の文字サイズとアイコンを main と比較し、採用範囲を決める。

- 「この文書の見出し」とツリーで、保存中の再操作と同名ファイルの通知を実機確認する。

- WinUI は実験ブランチに留める。実際の作品で長いファイル名の収まりを確認する。ツリーの構造、パンくずの階層省略規則、パネルのタイトルバーと下端バーは維持する。

- 執筆計画の行の並べ替えを実機の長い工程表で確認する。

- 執筆計画の更新時に既存の休みと新規イベントの表示を実作品で確認する。

- 執筆計画の1行編集バーと上向きメニューの操作を高 DPI の実機で確認する。

- 執筆計画の下部編集欄で、端末の表示倍率を変えたときの日付ポップオーバーと日本語入力を確認する。

- 執筆計画を実際の作品で更新し、異なる DPI で日付選択とカーソルを確認する。

- 執筆計画 1.0.0 からの更新後、保存済みの予定、狭いパネルの文字とバーの操作を実機で確認する。

- 執筆計画の原稿連携と日程のドラッグを Windows 実機で確認する。

- DPI が異なるモニター間を移動した後と、外部モニターを外した後の起動位置を実機で確認する。

- Windows のナレーターと高 DPI で、文書タブ・資料行・カードのメニューの読み上げとフォーカス表示を確認する。

- Windows の高 DPI 環境で Graph のタブを連続して切り替え、紙の傾きと文字が現れるタイミングを確認する。

- Windows 実機で多数のタブを開いたときの横スクロールと連続開閉、ファイル名クリック、通知の「元に戻す」、ツリーと「この文書の見出し」の多段開閉を確認する。

- Windows 実機でパネルの一括最小化と復元、ドッキング、ツリーの連続開閉、パレット表示中の即時入力、OS のアニメーション設定への追従を確認する。

- Windows 実機で、複数ライブラリや作品を往復した際の資料パネル（画像・PDF・ノート・原稿、ドッキング・最小化含む）の閉じ・復元と再起動復元を確認する。

- 日本語 IME の候補一覧を開いた状態で原稿・ノートパネルの自動保存をまたぎ、候補選択と確定を実機で確認する。

- 編集パネルの検証では、縦書きと側注モードの併用、タブにない原稿の右クリック、開いた後の入力を含める。

- Windows 実機で、同じ原稿をタブとパネルで開き、日本語変換中のフォーカス切替とスクロール位置を確認する。

- Windows 実機で長い原稿をスクロールしたまま行間を変更し、側注の追従を確認する。

- Windows 実機でノートパネルの日本語 IME 入力と、複数の資料をドッキングした状態での操作を確認する。

- 縦書きの記号を macOS のフォントでも確認する。

- Fluent の OS 背景素材を有効にした実機でも選択タブと作業面のつながりを確認する。

- Windows 実機でファイル名の左右の余白からウィンドウを移動できることと、長いファイル名の省略表示を確認する。

- Windows 実機で素材の一括移動後のリンクと取り消し、キャンバスの接続ポートの操作感を確認する。

- 階層メニューの斜め移動は実機の高 DPI・タッチパッドでも操作感を確認する。

- 編集表示のパレットは狭い実機で長いカスタム用紙情報の省略位置を確認する。

- 用紙編集の操作バーは実機の高 DPI と狭い分割ペインで操作性を確認する。

- 2段組の段境界での実機 IME と、複数ファイルの連続編集への表示操作の拡張を確認する。

- 用紙編集の改ページ際で実機 IME を確認する。複数ファイルの連続編集は既存のページ送りのまま。出力設定との連動は別途検討する。

- 狭い実機画面でプラグインを3枚以上並べたときの操作感を確認する。

- 子プロセスの実機 IME、クリップボード、読み上げ、長時間描画の負荷と Windows ファイル選択を確認する。

- 外部プラグインはローカル HTTPS で検証済み。実配布先の疎通と、署名付き配布・カタログの要否を次の節目で確認する。

- Windows 実機でストア検索と伏線名の日本語入力、狭い画面でのカード操作を確認する。

- 実際の作品で日をまたいだ執筆の集計、草の濃さ、長時間のタイマーを確認する。

- 執筆セッションと伏線管理を Windows 実機で長文・IME・狭いパネルバー・連続編集のファイル切替を含めて確認する。

1. MyGo 1.0 beta.4 に移行した開発版を Windows 実機で確認する（復元したタブでの日本語 IME と自動保存、10万字の原稿での入力・スクロール、Default ライト、Fluent/Acrylic の OS 背景素材とタスクバー、WebView2 の PDF プレビュー）。Microsoft Store 対応は保留中。
2. キャンバス縮小表示の修正と文章テンプレートを次の Windows 配布に含める。Windows 実機でフォルダーの並べ替え、パネルの選択解除、パネル・パレットからの挿入を確認し、更新、復元タブの自動保存、縦書きとパネル配置に関する報告を確認する。
3. 次の Windows の節目の QA で、Canvas のネイティブウィンドウ間ドラッグ、コメント折り畳み連続表示の補正、エクスポート画面の WebView2 埋め込みプレビュー、プラグインの実機操作、Windows ユーザー領域インストーラの実機導入・更新・共存確認、および固定版 Tauri の Microsoft IME 再変換時間を確認する。IME は選択語の左に出る候補を含む範囲で測る。
4. macOS arm64 と Linux amd64 の実機環境で起動・日本語 IME・描画・保存を確認する。タイプライター追従では、補間と IME 候補の位置も確認する。確認できた組み合わせから公開対象へ加える。
5. タブのドラッグ並べ替えを移植するときに、固定版と同様にタブ列の端で自動スクロールさせる。
6. 次の Windows 実機確認で、Monochrome・Plum・Modus・Console のフォーカス枠が本文・パネル間の移動に追従することを確認する。
7. 統合後の main を Windows 実機で確認する。既存テーマのタブとパンくず、タブの切替、狭いウィンドウでのパネル操作と原稿保存・保存点の表示を確認する。
8. アイデアパネルを狭くしたときのタブの収まりと、開いた検索欄への日本語 IME 入力を確認する。
9. 実際の作品で、狭いファイルツリーの原稿名と、字数表示の設定を切り替えた際の見やすさを確認する。
10. 脚注・側注を作品で確認する。Windows で側注の日本語 IME と、WebView2 プレビューからの縦書き・横書き PDF 出力を試す。
11. Glass（ライト・ダーク）の透過ガラス描画と、新しいテーマギャラリー（一覧／大きく表示・検索・原稿で比較・お気に入り・最近使用）を Windows 実機で確認する。
