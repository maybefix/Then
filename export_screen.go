package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/export"
)

func (a *application) exportStudioView(width float32) {
	s := a.exportStudio
	if s == nil {
		return
	}
	a.tickExportFrontMatterSave()

	narrow := width <= 1100
	compact := width <= 620

	ui.Box().Key("export studio root").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface)).Children(func() {
		ui.Column().Key("export studio col").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.exportTopbarView(s, narrow, compact)
			if narrow {
				a.exportMobileTabsView(s)
			}
			ui.Row().Key("export layout").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
				if !narrow || s.mobileTab == "files" {
					a.exportSourceSelectorView(s, narrow)
				}
				if !narrow || s.mobileTab == "preview" {
					if s.purpose == "submission" {
						a.exportSubmissionMainView(s)
					} else {
						a.exportPrintMainView(s)
					}
				}
				if !narrow || s.mobileTab == "settings" {
					if s.purpose == "submission" {
						a.exportSubmissionSettingsView(s, narrow)
					} else {
						a.exportPrintSettingsView(s, narrow)
					}
				}
			})
		})

		if s.viewState == "pdf-generating" {
			a.exportProgressOverlayView(s)
		} else if s.viewState == "pdf-complete" && s.completed != nil {
			a.exportCompleteOverlayView(s)
		}
	})
}

func (a *application) exportTopbarView(s *exportStudioState, narrow, compact bool) {
	padL := float32(20)
	padR := float32(16)
	if compact {
		padL, padR = 12, 12
	}
	ui.Row().Key("export topbar").Style(style.Width(style.Fill), style.MinHeight(52), style.NoShrink(true), style.Padding(6, padR, 6, padL), style.Gap(12), style.Align(style.Center), style.Background(style.Palette.
		Surface), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// Back button.
		backBtn := ui.ButtonBase().Key("export back").Role(ui.RoleButton).Label("本文へ戻る").
			Style(
				style.Height(34), style.Padding(0, 10, 0, 6), style.Gap(4), buttonRadius(8), style.Align(style.Center), style.NoShrink(true),
				styleHoverPressed(style.Background(style.Palette.SurfaceHover)),
			)
		backBtn.Children(func() {
			if icon := writingIcons["back"]; icon != nil {
				ui.Icon(icon).Style(style.Width(16), style.Height(16), style.TextColor(style.Palette.Text))
			}
			ui.Text("本文へ戻る").Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
		})
		backBtn.OnClick(func() {
			a.closeExportStudio()
			a.focusManuscript()
			a.bumpApp()
		})

		if !compact {
			ui.Text("エクスポート").Style(style.FontSize(16), style.FontWeight(700), style.TextColor(style.Palette.Text), style.NoShrink(true))
		}

		// Purpose segmented control.
		exportSegmented(s.busy || s.subBusy, []exportSegItem{
			{label: "印刷・文書", active: s.purpose == "print", onClick: func() {
				s.purpose = "print"
				a.bumpScreen()
			}},
			{label: "投稿用テキスト", active: s.purpose == "submission", onClick: func() {
				s.purpose = "submission"
				a.recomputeSubmissionPreview()
				a.bumpScreen()
			}},
		}).Key("export purpose seg")

		ui.Box().Style(style.Grow(1), style.MinWidth(0))

		if !narrow {
			statusText, tone := s.currentStatusText(a.now())
			if s.purpose == "submission" {
				if s.subNotice != "" {
					statusText = s.subNotice
					if s.subNoticeErr {
						tone = "error"
					} else {
						tone = "ok"
					}
				} else {
					chars, count := 0, 0
					if s.subResult != nil {
						chars, count = s.subResult.Chars, s.subResult.SourceCount
					}
					statusText = fmt.Sprintf("%s・%s字・%dファイル", submissionTargetLabel(s.subOpts.Target), formatIntComma(chars), count)
					tone = ""
				}
			}
			ink := style.Palette.TextMuted
			if tone == "ok" {
				ink = style.Palette.Success
			} else if tone == "error" {
				ink = style.Palette.Danger
			}
			ui.Text(statusText).Style(style.FontSize(12), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		}

		// Right action buttons.
		ui.Row().Key("export actions").Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			if s.purpose == "print" {
				includedCount, _ := s.includedStats()
				moreBtn := ui.ButtonBase().Key("export more").Role(ui.RoleButton).Label("その他の操作").
					Style(
						style.Width(36), style.Height(36), buttonRadius(8), style.Align(style.Center), style.Justify(style.Center),
						style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface),
						styleHoverPressed(style.Background(style.Palette.SurfaceHover)),
					)
				moreBtn.Children(func() {
					if icon := writingIcons["idea-more"]; icon != nil {
						ui.Icon(icon).Style(style.Width(16), style.Height(16), style.TextColor(style.Palette.Text))
					}
				})
				moreBtn.PopoverMenuButton(func(m *ui.Menu) {
					m.Item("DOCXをエクスポート").Disabled(includedCount == 0 || s.busy).OnClick(func() {
						a.runPrintExport(export.FormatDOCX)
						a.bumpScreen()
					})
					m.Separator()
					m.Item("今の設定をプリセットに保存…").OnClick(func() {
						s.presetFormOpen = true
						s.mobileTab = "settings"
						a.bumpScreen()
					})
				})

				exportPrimaryButton("PDFをエクスポート", includedCount == 0 || s.busy, func() {
					a.runPrintExport(export.FormatPDF)
					a.bumpScreen()
				}).Key("export pdf btn")
			} else {
				copyLabel := "クリップボードへコピー"
				saveLabel := "テキストファイルに保存"
				if s.subBusy {
					saveLabel = "保存中…"
				}
				exportLineButton(copyLabel, s.subResult == nil || s.subBusy, func() {
					a.copySubmissionToClipboard()
					a.bumpScreen()
				}).Key("export sub copy")
				exportPrimaryButton(saveLabel, s.subResult == nil || s.subBusy, func() {
					a.saveSubmissionToFile()
					a.bumpScreen()
				}).Key("export sub save")
			}
		})
	})
}

func (a *application) exportMobileTabsView(s *exportStudioState) {
	ui.Row().Key("export mobile tabs").Style(style.Width(style.Fill), style.Padding(8, 16, 0, 16), style.NoShrink(true)).Children(func() {
		exportSegmentedFullWidth(false, []exportSegItem{
			{label: "ファイル", active: s.mobileTab == "files", onClick: func() { s.mobileTab = "files"; a.bumpScreen() }},
			{label: "プレビュー", active: s.mobileTab == "preview", onClick: func() { s.mobileTab = "preview"; a.bumpScreen() }},
			{label: "設定", active: s.mobileTab == "settings", onClick: func() { s.mobileTab = "settings"; a.bumpScreen() }},
		}).Key("export mobile seg")
	})
}

func (a *application) exportSourceSelectorView(s *exportStudioState, narrow bool) {
	includedCount, _ := s.includedStats()
	col := ui.Column().Key("export files col").Style(style.Height(style.Fill), style.MinHeight(0), style.Background(style.Palette.
		SurfaceHover.Alpha(.38)), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 1, 0, 0))
	if narrow {
		col.Style(style.Grow(1), style.MinWidth(0), style.BorderWidth(0))
	} else {
		col.Style(style.Width(300), style.Shrink(0))
	}
	col.Children(func() {
		// Heading.
		ui.Column().Key("export files head").Style(style.Width(style.Fill), style.Padding(14, 14, 10, 14), style.Gap(8), style.BorderColor(style.Palette.
			Border), style.NoShrink(true), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text("出力対象ファイル").Style(style.FontSize(13), style.FontWeight(700), style.TextColor(style.Palette.Text))
				ui.Box().Style(style.Grow(1))
				ui.Textf("%d / %d", includedCount, len(s.sources)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				exportSmallButton("すべて選択", includedCount == len(s.sources), func() {
					for i := range s.sources {
						s.sources[i].Enabled = true
					}
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
					a.bumpScreen()
				}).Key("export select all")
				exportSmallButton("すべて解除", includedCount == 0, func() {
					for i := range s.sources {
						s.sources[i].Enabled = false
					}
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
					a.bumpScreen()
				}).Key("export select none")
			})
		})

		// Scrollable source list.
		ui.ScrollView().Key("export files scroll").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).TrackScroll(a.scrollState("export:files")).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 16, 10), style.Gap(8)).Children(func() {
				for i := range s.sources {
					a.exportSourceRowView(s, i)
				}
			})
		})

		// Footer.
		ui.Row().Key("export files foot").Style(style.Width(style.Fill), style.Padding(8, 14), style.Align(style.Center), style.BorderColor(style.Palette.
			Border), style.NoShrink(true), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Textf("出力 %d / 全 %d ファイル", includedCount, len(s.sources)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Grow(1))
			ui.Text("連結順 = 上から").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
	})
}

var startModeLabelList = []string{"前の続き", "改ページ", "奇数ページ開始", "偶数ページ開始"}

func startModeToLabel(m export.StartMode) string {
	switch m {
	case export.StartNewPage:
		return "改ページ"
	case export.StartOddPage:
		return "奇数ページ開始"
	case export.StartEvenPage:
		return "偶数ページ開始"
	default:
		return "前の続き"
	}
}

func labelToStartMode(label string) export.StartMode {
	switch label {
	case "改ページ":
		return export.StartNewPage
	case "奇数ページ開始":
		return export.StartOddPage
	case "偶数ページ開始":
		return export.StartEvenPage
	default:
		return export.StartContinue
	}
}

type exportSourceDrag struct {
	id string
}

func (a *application) exportSourceRowView(s *exportStudioState, index int) {
	src := &s.sources[index]
	srcID := src.ID
	srcPath := src.Path
	rowBg := style.Palette.Surface
	if !src.Enabled {
		rowBg = style.Palette.Surface.Alpha(.55)
	}
	dragging := ui.NewSignal(false)
	row := ui.Column().Key("src-"+srcID).Role(ui.RoleGroup).Label(src.DisplayName).
		Style(
			style.Width(style.Fill), style.Padding(8, 10), style.Gap(6), buttonRadius(8),
			style.Background(rowBg), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Opacity(func() float32 {
				if dragging.Get() {
					return 0.45
				}
				return 1
			}),
		)
	if !s.busy && !s.subBusy {
		row.Drag(exportSourceDrag{id: srcID}).OnDragging(dragging.Set)
	}
	var overState int // 0 = none, 1 = before, 2 = after
	dropBeforeAt := func(at ui.Point) bool {
		r := row.LayoutBounds()
		y := at.Y - r.Y
		if r.H > 0 {
			return y < r.H/2
		}
		return y < 30
	}
	row.OnDragOver(func(drag exportSourceDrag, over bool) {
		if !over || drag.id == srcID {
			if overState != 0 {
				overState = 0
				row.Repaint()
			}
		}
	}).OnDragMove(func(drag exportSourceDrag, at ui.Point) {
		if drag.id != srcID {
			next := 2
			if dropBeforeAt(at) {
				next = 1
			}
			if next != overState {
				overState = next
				row.Repaint()
			}
		}
	}).OnDrop(func(drag exportSourceDrag, at ui.Point) {
		overState = 0
		row.Repaint()
		if drag.id != srcID {
			a.moveExportSourceByID(drag.id, srcID, dropBeforeAt(at))
			a.bumpScreen()
		}
	})
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if overState == 0 {
			return
		}
		y := r.Y + r.H + 3
		if overState == 1 {
			y = r.Y - 5
		}
		p.Fill(ui.Rect{X: r.X + 4, Y: y, W: max(0, r.W-8), H: 2}, style.Palette.Accent, 1)
	})

	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Text("⋮⋮").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).
				Tooltip("ドラッグまたは ▲▼ で並べ替え").Role(ui.RoleNone)
			checkedSig := ui.NewSignal(src.Enabled)
			ui.Checkbox(checkedSig, "").Key("cb-" + srcID).Label(src.DisplayName + "を出力に含める").OnChange(func() {
				if index < len(s.sources) && s.sources[index].ID == srcID {
					s.sources[index].Enabled = checkedSig.Peek()
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
					a.bumpScreen()
				}
			})
			nameBtn := ui.ButtonBase().Key("open-"+srcID).Role(ui.RoleButton).Label(src.DisplayName).Tooltip(srcPath).
				Style(style.Grow(1), style.MinWidth(0), style.Height(24), style.Align(style.Center), style.Justify(style.Start), style.Padding(0, 2))
			nameBtn.Children(func() {
				ink := style.Palette.Text
				if !src.Enabled {
					ink = style.Palette.TextMuted
				}
				ui.Text(src.DisplayName).Style(style.FontSize(13), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
			})
			nameBtn.OnClick(func() {
				if srcPath != "" {
					a.openExportSourceFile(srcPath)
					a.bumpApp()
				}
			})

			// Extension badge.
			ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.Background(style.Palette.SurfaceHover), style.NoShrink(true)).Children(func() {
				ui.Text(strings.ToUpper(src.Extension)).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
			})

			// Move up / down buttons.
			exportTinyIconButton("▲", "上へ移動", index == 0, func() {
				if index > 0 && index < len(s.sources) {
					s.sources[index-1], s.sources[index] = s.sources[index], s.sources[index-1]
					s.reindexSources()
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
					a.bumpScreen()
				}
			}).Key("up-" + srcID)
			exportTinyIconButton("▼", "下へ移動", index == len(s.sources)-1, func() {
				if index >= 0 && index+1 < len(s.sources) {
					s.sources[index], s.sources[index+1] = s.sources[index+1], s.sources[index]
					s.reindexSources()
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
					a.bumpScreen()
				}
			}).Key("down-" + srcID)
		})

		// Meta row: char count + start mode (print only).
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Textf("%s字", formatIntComma(src.Chars)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			ui.Box().Style(style.Grow(1))
			if s.purpose == "print" {
				ui.Text("開始").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				curSig := ui.NewSignal(startModeToLabel(src.StartMode))
				ui.Select(curSig, startModeLabelList).Key("start-"+srcID).
					Label(src.DisplayName+"の開始位置").Style(style.Width(122), style.Height(26), style.FontSize(11)).
					OnChange(func() {
						if index < len(s.sources) && s.sources[index].ID == srcID {
							s.sources[index].StartMode = labelToStartMode(curSig.Peek())
							s.markPreviewStale()
							a.bumpScreen()
						}
					})
			}
		})

		// Front matter issue warning.
		if src.FrontMatterIssue != "" {
			msg := "プロパティのYAMLにエラーがあります"
			if src.FrontMatterIssue == "unclosed" {
				msg = "閉じの---がなく、先頭のプロパティも本文として出力されます"
			}
			ui.Box().Style(style.Width(style.Fill), style.Padding(5, 8), style.Radius(6), style.Background(style.Palette.Warning.Alpha(.14))).Children(func() {
				ui.Text(msg).Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.Warning))
			})
		}
	})
}

func (a *application) exportPrintMainView(s *exportStudioState) {
	includedCount, _ := s.includedStats()

	ui.Column().Key("export print main").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Height(style.Fill), style.Background(style.Palette.
		Background)).Children(func() {
		// Main bar.
		ui.Row().Key("export main bar").Style(style.Width(style.Fill), style.MinHeight(52), style.NoShrink(true), style.Padding(6, 16), style.Gap(8), style.Align(style.Center), style.Wrap(true), style.Background(style.Palette.
			Surface), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("プレビュー").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Palette.Text), style.NoShrink(true))
			layoutName := s.layout.Name
			if layoutName == "" {
				layoutName = "カスタム"
			}
			ui.Text(layoutName).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))

			// Binding direction badge.
			bindLabel := "右綴じ"
			if s.layout.Body.WritingMode == export.WritingHorizontal {
				bindLabel = "左綴じ"
			}
			ui.Box().Key("export bind badge").Style(style.Padding(2, 8), style.Radius(6), style.Background(style.Palette.SurfaceHover), style.NoShrink(true)).Children(func() {
				ui.Text(bindLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})

			// Page count badge: prioritize laid-out actual count; label estimates and stale state explicitly.
			if s.viewState == "preview-ready" || s.previewDocToken != "" {
				pageLabel := ""
				if s.previewStale {
					pageLabel = fmt.Sprintf("更新前・推定 %d 頁", s.previewPageCount)
				} else if s.previewActualPages > 0 {
					pageLabel = fmt.Sprintf("全 %d 頁", s.previewActualPages)
				} else if s.previewPageCount > 0 {
					pageLabel = fmt.Sprintf("推定 %d 頁", s.previewPageCount)
				}
				if pageLabel != "" {
					ui.Box().Key("export page badge").Style(style.Padding(2, 8), style.Radius(6), style.Background(style.Palette.SurfaceHover), style.NoShrink(true)).Children(func() {
						ui.Text(pageLabel).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true))
					})
				}
			}

			ui.Box().Style(style.Grow(1))

			// Spread / single page toggle.
			exportSegmented(false, []exportSegItem{
				{label: "見開き", active: s.previewSpread, onClick: func() {
					a.setExportPreviewSpread(true)
					a.bumpScreen()
				}},
				{label: "単ページ", active: !s.previewSpread, onClick: func() {
					a.setExportPreviewSpread(false)
					a.bumpScreen()
				}},
			}).Key("export spread seg")

			if len(s.previewBlankPages) > 0 && !s.previewStale && s.viewState == "preview-ready" {
				exportSmallButton(fmt.Sprintf("白紙候補 %d件", len(s.previewBlankPages)), false, func() {
					s.blankListOpen = !s.blankListOpen
					a.bumpScreen()
				}).Key("export blank toggle")
			}
		})

		// Stale preview banner (below main bar so buttons never clip at narrower widths).
		if s.previewStale && s.viewState == "preview-ready" {
			ui.Box().Key("export stale wrap").Style(style.Width(style.Fill), style.Padding(10, 16, 0, 16), style.NoShrink(true)).Children(func() {
				ui.Row().Key("export stale").Style(style.Width(style.Fill), style.Padding(6, 8, 6, 14), style.Gap(10), style.Radius(10), style.Background(style.Palette.
					SurfaceHover), style.Align(style.Center)).Children(func() {
					ui.Text("設定が変わりました").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
					exportSmallButton("プレビューを更新", includedCount == 0, func() {
						a.refreshExportPreview()
						a.bumpScreen()
					}).Key("export refresh preview")
				})
			})
		}

		// Blank page candidates bar (chapter-start blanks are preserved, never auto-deleted).
		if s.blankListOpen && len(s.previewBlankPages) > 0 && !s.previewStale && s.viewState == "preview-ready" {
			ui.Box().Key("export blank bar wrap").Style(style.Width(style.Fill), style.Padding(10, 16, 0, 16), style.NoShrink(true)).Children(func() {
				ui.Row().Key("export blank bar").Style(style.Width(style.Fill), style.Padding(6, 10, 6, 12), style.Gap(8), style.Align(style.Center), style.Wrap(true), style.Radius(10), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
					ui.Text("白紙候補").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					for _, pNum := range s.previewBlankPages {
						pg := pNum
						exportSmallButton(fmt.Sprintf("p.%d", pg), false, func() {
							a.jumpExportPreviewPage(pg)
							a.bumpScreen()
						}).Key("blank-jump-" + strconv.Itoa(pg))
					}
					ui.Box().Style(style.Grow(1))
					exportSmallButton("閉じる", false, func() {
						s.blankListOpen = false
						a.bumpScreen()
					}).Key("export blank close")
				})
			})
		}

		// Missing device font warning banner.
		if missingNotices, _ := a.exportMissingFontNotices(s.layout); len(missingNotices) > 0 {
			ui.Box().Key("export font notice wrap").Style(style.Width(style.Fill), style.Padding(10, 16, 0, 16), style.NoShrink(true)).Children(func() {
				ui.Column().Key("export font notice").Style(style.Width(style.Fill), style.Padding(8, 12), style.Gap(4), style.Radius(10), style.Background(style.Palette.Warning.Alpha(.14))).Children(func() {
					for idx, msg := range missingNotices {
						ui.Text(msg).Key("fwarn-"+strconv.Itoa(idx)).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.Text))
					}
				})
			})
		}

		// Unavailable images warning banner.
		if s.viewState == "preview-ready" && len(s.unavailableImages) > 0 {
			ui.Box().Key("export img notice wrap").Style(style.Width(style.Fill), style.Padding(12, 16, 0, 16), style.NoShrink(true)).Children(func() {
				ui.Column().Key("export img notice").Style(style.Width(style.Fill), style.Radius(10), style.Background(style.Palette.
					Warning.Alpha(.14))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Padding(6, 6, 6, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
						ui.Textf("画像%d件を読み込めません", len(s.unavailableImages)).
							Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.Grow(1))
						toggleLabel := "どの画像か見る"
						if s.imageListOpen {
							toggleLabel = "閉じる"
						}
						exportSmallButton(toggleLabel, false, func() {
							s.imageListOpen = !s.imageListOpen
							a.bumpScreen()
						}).Key("export img toggle")
					})
					if s.imageListOpen {
						ui.Column().Style(style.Width(style.Fill), style.Padding(0, 14, 10, 20), style.Gap(4)).Children(func() {
							for idx, rawURL := range s.unavailableImages {
								label := rawURL
								if s.imageSchemeBase != "" && strings.HasPrefix(label, s.imageSchemeBase) {
									if unesc, err := url.QueryUnescape(strings.TrimPrefix(label, s.imageSchemeBase)); err == nil {
										label = unesc
									}
								}
								ui.Text("• "+label).Key("uimg-"+strconv.Itoa(idx)).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Palette.TextMuted))
							}
						})
					}
				})
			})
		}

		// Preview stage.
		ui.Box().Key("export stage").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(12, 16, 16, 16)).Children(func() {
			switch s.viewState {
			case "no-preview":
				ui.Column().Key("ex empty").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(12), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center), style.Justify(style.Center), style.Gap(12), style.Padding(24)).Children(func() {
					ui.Text("まだプレビューがありません").Style(style.FontSize(15), style.FontWeight(700), style.TextColor(style.Palette.Text))
					exportPrimaryButton("プレビューを表示", includedCount == 0, func() {
						a.refreshExportPreview()
						a.bumpScreen()
					}).Key("export show preview")
				})
			case "preview-loading":
				ui.Column().Key("ex loading").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(12), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
					ui.Text("組版しています…").Style(style.FontSize(15), style.FontWeight(700), style.TextColor(style.Palette.Text))
				})
			case "preview-ready":
				if s.previewWV != nil {
					ui.Box().Key("ex wv frame").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Hex("#ffffff")), style.Overflow(style.Clip)).Children(func() {
						ui.WebView(s.previewWV).Style(style.Width(style.Fill), style.Height(style.Fill))
					})
				} else {
					a.exportFallbackPreviewCard(s)
				}
			case "preview-error":
				ui.Column().Key("ex error").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(12), style.BorderWidth(1), style.BorderColor(style.Palette.Danger.Alpha(.5)), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(24)).Children(func() {
					ui.Text(s.failureMessage).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(style.Palette.Danger))
					detailLabel := "詳細を表示"
					if s.showErrorDetail {
						detailLabel = "詳細を隠す"
					}
					exportSmallButton(detailLabel, false, func() {
						s.showErrorDetail = !s.showErrorDetail
						a.bumpScreen()
					}).Key("export err detail")
					if s.showErrorDetail {
						ui.Box().Style(style.Width(style.Fill), style.MaxWidth(480), style.Padding(10, 12), style.Radius(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
							ui.Textf("[%s] %s", s.failureKind, s.failureDetail).Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(style.Palette.Danger))
						})
					}
					ui.Row().Style(style.Gap(8)).Children(func() {
						if s.failureSourcePath != "" {
							exportLineButton("該当ファイルを開く", false, func() {
								a.openExportSourceFile(s.failureSourcePath)
								a.bumpApp()
							}).Key("export err open")
						}
						exportPrimaryButton("もう一度試す", includedCount == 0, func() {
							a.refreshExportPreview()
							a.bumpScreen()
						}).Key("export err retry")
					})
				})
			default:
				// pdf-generating / pdf-complete keeps the preview behind the overlay.
				if s.previewWV != nil {
					ui.Box().Key("ex wv behind").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Hex("#ffffff")), style.Overflow(style.Clip)).Children(func() {
						ui.WebView(s.previewWV).Style(style.Width(style.Fill), style.Height(style.Fill))
					})
				} else if s.previewDocToken != "" {
					a.exportFallbackPreviewCard(s)
				}
			}
		})
	})
}

func exportFontDisplayLabel(family string) string {
	switch strings.TrimSpace(family) {
	case "", export.FontNotoSerif:
		return "源ノ明朝"
	case export.FontNotoSans:
		return "源ノ角ゴシック"
	default:
		return family
	}
}

// exportFallbackPreviewCard renders a clean print-sheet summary when running
// without a native WebView (for example, under MyGo Tester).
func (a *application) exportFallbackPreviewCard(s *exportStudioState) {
	wMm, hMm := export.ResolvePageDimensions(s.layout)
	pdfW, pdfH := export.ResolvePDFPageDimensions(s.layout)
	metrics := export.ComputeBodyMetrics(s.layout)
	dirLabel := "縦書き・右綴じ"
	if s.layout.Body.WritingMode == export.WritingHorizontal {
		dirLabel = "横書き・左綴じ"
	}
	fontLabel := exportFontDisplayLabel(s.layout.Body.FontFamily)
	viewModeLabel := "見開き表示"
	if !s.previewSpread {
		viewModeLabel = "単ページ表示"
	}
	pageSummary := fmt.Sprintf("組版準備完了（推定 %d 頁）", s.previewPageCount)
	if s.previewStale {
		pageSummary = fmt.Sprintf("更新前（推定 %d 頁）", s.previewPageCount)
	} else if s.previewActualPages > 0 {
		pageSummary = fmt.Sprintf("組版完了（全 %d 頁）", s.previewActualPages)
	}
	ui.Column().Key("ex preview fallback").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Hex("#f5f4f0")), style.Align(style.Center), style.Justify(style.Center), style.Padding(20), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Width(310), style.MaxWidth(360), style.Padding(24), style.Gap(10), style.Radius(4), style.Background(style.Hex("#ffffff")), style.BorderWidth(1), style.BorderColor(style.Hex("#d8d5ce"))).Children(func() {
			ui.Text(s.workTitle()).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(style.Hex("#1a1a1a")), style.LineHeight(1.4))
			if strings.TrimSpace(s.frontSubtitle) != "" {
				ui.Text(s.frontSubtitle).Style(style.FontSize(12), style.TextColor(style.Hex("#555555")), style.LineHeight(1.4))
			}
			if strings.TrimSpace(s.frontAuthor) != "" {
				ui.Text(s.frontAuthor).Style(style.FontSize(12), style.TextColor(style.Hex("#444444")))
			}
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Hex("#e6e4de")))
			ui.Text(pageSummary).
				Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Hex("#2b5d3f")), style.LineHeight(1.45))
			ui.Textf("%s (%s×%smm)・%s・%s",
				string(s.layout.Page.Size), formatFloatCompact(wMm), formatFloatCompact(hMm),
				dirLabel, viewModeLabel).
				Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Hex("#555555")))
			if s.layout.Page.BleedMm > 0 {
				ui.Textf("塗り足し %smm（PDF用紙 %s×%smm）", formatFloatCompact(s.layout.Page.BleedMm), formatFloatCompact(pdfW), formatFloatCompact(pdfH)).
					Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Hex("#555555")))
			}
			ui.Textf("%s %s%s・%d字×%d行×%d段（最大%d字/頁）",
				fontLabel, formatFloatCompact(s.layout.Body.FontSize), s.layout.Body.FontSizeUnit,
				metrics.CharsPerLine, metrics.LinesPerPage, metrics.Columns, metrics.MaxCharsPerPage).
				Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Hex("#555555")))
			if s.layout.FrontMatter.Cover.Enabled || s.layout.FrontMatter.Toc.Enabled {
				ui.Text("前付け："+exportFrontSummary(s.layout.FrontMatter)).Style(style.FontSize(11), style.TextColor(style.Hex("#555555")))
			}
			if s.layout.Colophon.Enabled {
				ui.Text("奥付：末尾に追加").Style(style.FontSize(11), style.TextColor(style.Hex("#555555")))
			}
		})
	})
}

func (a *application) exportSubmissionMainView(s *exportStudioState) {
	chars, count := 0, 0
	if s.subResult != nil {
		chars, count = s.subResult.Chars, s.subResult.SourceCount
	}
	summary := fmt.Sprintf("%s・%s字・%dファイル", submissionTargetLabel(s.subOpts.Target), formatIntComma(chars), count)
	warnCount := s.submissionWarningCount()

	ui.Column().Key("export sub main").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Height(style.Fill), style.Background(style.Palette.
		Background)).Children(func() {
		ui.Row().Key("sub main bar").Style(style.Width(style.Fill), style.MinHeight(52), style.NoShrink(true), style.Padding(6, 16), style.Gap(10), style.Align(style.Center), style.Background(style.Palette.
			Surface), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("投稿用テキスト").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Palette.Text))
			ui.Text(summary).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})

		if warnCount > 0 {
			ui.Box().Key("sub warn wrap").Style(style.Width(style.Fill), style.Padding(12, 16, 0, 16), style.NoShrink(true)).Children(func() {
				ui.Column().Key("sub warn box").Style(style.Width(style.Fill), style.Radius(10), style.Background(style.Palette.
					Warning.Alpha(.14))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Padding(6, 6, 6, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
						ui.Textf("変換の警告が%d件あります。", warnCount).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.Grow(1))
						btnLabel := "内容を見る"
						if s.subWarningsOpen {
							btnLabel = "閉じる"
						}
						exportSmallButton(btnLabel, false, func() {
							s.subWarningsOpen = !s.subWarningsOpen
							a.bumpScreen()
						}).Key("sub warn toggle")
					})
					if s.subWarningsOpen {
						ui.ScrollView().Key("sub warn scroll").Style(style.Width(style.Fill), style.MaxHeight(160)).TrackScroll(a.scrollState("export:sub-warn")).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Padding(0, 14, 10, 18), style.Gap(4)).Children(func() {
								if s.sourceError != "" {
									for idx, line := range strings.Split(s.sourceError, "\n") {
										if strings.TrimSpace(line) == "" {
											continue
										}
										ui.Text("読み込み失敗: "+line).Key("rwarn-"+strconv.Itoa(idx)).
											Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(style.Palette.Text))
									}
								}
								if s.subResult != nil {
									for idx, w := range s.subResult.Warnings {
										warn := w
										var srcPath string
										for _, src := range s.sources {
											if src.ID == warn.SourceID {
												srcPath = src.Path
												break
											}
										}
										ui.Row().Key("swarn-"+strconv.Itoa(idx)).Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
											if srcPath != "" {
												link := ui.ButtonBase().Key("swarn-open-" + strconv.Itoa(idx)).Role(ui.RoleButton).
													Label(warn.SourceName).Style(style.Padding(0, 2))
												link.Children(func() {
													ui.Text(warn.SourceName).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Accent)).Role(ui.RoleNone)
												})
												link.OnClick(func() {
													a.openExportSourceFile(srcPath)
													a.bumpApp()
												})
											} else {
												ui.Text(warn.SourceName).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Text))
											}
											loc := ""
											if warn.Line > 0 {
												loc = fmt.Sprintf(" %d行", warn.Line)
											}
											ui.Text(loc+": "+warn.Message).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0))
										})
									}
								}
							})
						})
					}
				})
			})
		}

		ui.Box().Key("sub stage").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(12, 16, 16, 16)).Children(func() {
			if s.subError != "" {
				ui.Column().Key("sub err").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(12), style.BorderWidth(1), style.BorderColor(style.Palette.Danger.Alpha(.5)), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(24)).Children(func() {
					ui.Text("変換できませんでした").Style(style.FontSize(15), style.FontWeight(700), style.TextColor(style.Palette.Danger))
					ui.Text(s.subError).Style(style.FontSize(13), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted))
					exportPrimaryButton("もう一度試す", false, func() {
						a.recomputeSubmissionPreview()
						a.bumpScreen()
					}).Key("sub err retry")
				})
				return
			}
			previewText := ""
			if s.subResult != nil {
				previewText = s.subResult.Text
			}
			ui.TextArea(ui.NewSignal(previewText)).ReadOnly(true).
				Key("sub preview text").Label("変換後テキスト").
				Style(style.Width(style.Fill), style.Height(style.Fill), style.FontSize(13), style.LineHeight(1.7))
		})
	})
}

func (a *application) exportPrintSettingsView(s *exportStudioState, narrow bool) {
	col := ui.Column().Key("export settings col").Style(style.Height(style.Fill), style.MinHeight(0), style.Background(style.Palette.
		SurfaceHover.Alpha(.38)), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 0, 0, 1))
	if narrow {
		col.Style(style.Grow(1), style.MinWidth(0), style.BorderWidth(0))
	} else {
		col.Style(style.Width(340), style.Shrink(0))
	}
	col.Children(func() {
		ui.ScrollView().Key("export settings scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(a.scrollState("export:print-settings")).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(16, 16, 32, 16), style.Gap(10)).Children(func() {
				a.exportPresetSelectorView(s)
				a.exportPageCardView(s)
				a.exportBodyCardView(s)
				a.exportHeadingsCardView(s)
				a.exportHeaderCardView(s)
				a.exportFooterCardView(s)
				a.exportFrontMatterCardView(s)
				a.exportColophonCardView(s)
			})
		})
	})
}

func (a *application) exportPresetSelectorView(s *exportStudioState) {
	ui.Column().Key("export preset").Style(style.Width(style.Fill), style.Gap(8), style.Padding(0, 2, 6, 2)).Children(func() {
		curName := s.layout.Name
		if curName == "" {
			curName = "カスタム"
		}
		currentOpt := curName + "（現在の設定）"
		options := []string{
			currentOpt,
			"標準・縦書き文庫",
			"同人誌 B6・1段",
			"A5・2段組",
			"A4・横書き",
		}
		values := []string{"", "builtin:standard", "builtin:doujin", "builtin:a5-2col", "builtin:a4-horizontal"}
		if a.state.ExportLastLayout != nil {
			options = append(options, "前回のエクスポート設定")
			values = append(values, "last")
		}
		for _, p := range a.state.ExportPresets {
			options = append(options, "保存："+p.Name)
			values = append(values, "saved:"+p.Name)
		}

		selectedLabel := currentOpt
		for i, v := range values {
			if v == s.presetChoice && v != "" {
				selectedLabel = options[i]
				break
			}
		}

		ui.Text("プリセット").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		selSig := ui.NewSignal(selectedLabel)
		ui.Select(selSig, options).Key("preset select").Label("プリセット").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				chosen := selSig.Peek()
				for i, opt := range options {
					if opt == chosen {
						a.applyExportPresetChoice(values[i])
						a.bumpScreen()
						break
					}
				}
			})

		if strings.HasPrefix(s.presetChoice, "saved:") && !s.presetFormOpen {
			savedName := strings.TrimPrefix(s.presetChoice, "saved:")
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				btn := ui.ButtonBase().Key("del preset").Role(ui.RoleButton).Label("「"+savedName+"」を削除").
					Style(
						style.Height(28), style.Padding(0, 10), buttonRadius(6), style.Align(style.Center),
						styleHoverPressed(style.Background(style.Palette.Danger.Alpha(.12))),
					)
				btn.Children(func() {
					ui.Text("「"+savedName+"」を削除").Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Role(ui.RoleNone)
				})
				btn.OnClick(func() {
					a.deleteExportPreset()
					a.bumpScreen()
				})
			})
		}

		if s.presetFormOpen {
			ui.Column().Key("preset form").Style(style.Width(style.Fill), style.Padding(12), style.Gap(8), style.Radius(10), style.Background(style.Palette.
				Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border)).Children(func() {
				ui.Text("今の設定に名前を付けて保存").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				nameSig := bindField(&s.presetName)
				ui.TextInput(nameSig).
					Placeholder("例：文庫用").
					OnSubmit(func() {
						if strings.TrimSpace(s.presetName) != "" {
							a.saveExportPreset()
							a.bumpScreen()
						}
					}).
					Key("preset name input").
					Label("プリセット名").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13))
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8)).Children(func() {
					exportSmallButton("やめる", false, func() {
						s.presetFormOpen = false
						s.presetName = ""
						a.bumpScreen()
					}).Key("preset cancel")
					ui.Dynamic(func() {
						trimmed := strings.TrimSpace(nameSig.Get())
						saveLabel := "保存する"
						for _, p := range a.state.ExportPresets {
							if p.Name == trimmed {
								saveLabel = "上書き保存する"
								break
							}
						}
						exportPrimarySmallButton(saveLabel, trimmed == "", func() {
							a.saveExportPreset()
							a.bumpScreen()
						}).Key("preset save")
					})
				})
			})
		}
	})
}

func (a *application) exportAccordionCard(s *exportStudioState, id, title, summary string, body func()) {
	open := s.openSections[id]
	ui.Column().Key("card-"+id).Style(style.Width(style.Fill), style.Radius(12), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Overflow(style.Clip)).Children(func() {
		toggle := ui.ButtonBase().Key("toggle-"+id).Role(ui.RoleButton).Label(title).
			Style(
				style.Width(style.Fill), style.MinHeight(46), style.Padding(0, 14, 0, 10), style.Gap(8), style.Align(style.Center),
				styleHoverPressed(style.Background(style.Palette.SurfaceHover.Alpha(.6))),
			)
		toggle.Children(func() {
			iconKey := "chevronRight"
			if open {
				iconKey = "chevronDown"
			}
			if icon := writingIcons[iconKey]; icon != nil {
				ui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			}
			ui.Text(title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Palette.Text), style.NoShrink(true)).Role(ui.RoleNone)
			ui.Box().Style(style.Grow(1))
			ui.Text(summary).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleNone)
		})
		toggle.OnClick(func() {
			s.openSections[id] = !open
			a.bumpScreen()
		})
		if open {
			ui.Column().Key("body-"+id).Style(style.Width(style.Fill), style.Padding(14), style.Gap(10), style.BorderColor(style.Palette.
				Border), style.BorderWidth(1, 0, 0, 0)).Children(body)
		}
	})
}

func (a *application) patchExportLayout(mutate func(l *export.LayoutProfile)) {
	s := a.exportStudio
	if s == nil {
		return
	}
	mutate(&s.layout)
	s.presetChoice = ""
	s.markPreviewStale()
}

func (a *application) exportPageCardView(s *exportStudioState) {
	sizeLabel := string(s.layout.Page.Size)
	if s.layout.Page.Size == export.PageCustom {
		sizeLabel = "カスタム"
	}
	summary := fmt.Sprintf("%s・余白 %smm", sizeLabel, formatFloatCompact(s.layout.Page.MarginTopMm))
	if s.layout.Page.BleedMm > 0 {
		summary += fmt.Sprintf("・塗り足し %smm", formatFloatCompact(s.layout.Page.BleedMm))
	}

	a.exportAccordionCard(s, "page", "ページ", summary, func() {
		sizeOptions := []string{"B6", "A5", "A6", "B5", "A4", "カスタム"}
		sizeSig := ui.NewSignal(sizeLabel)
		ui.Text("仕上がりサイズ").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Select(sizeSig, sizeOptions).Key("page size").Label("サイズ").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				curSize := sizeSig.Peek()
				a.patchExportLayout(func(l *export.LayoutProfile) {
					if curSize == "カスタム" {
						w, h := export.ResolvePageDimensions(*l)
						l.Page.Size = export.PageCustom
						l.Page.WidthMm = w
						l.Page.HeightMm = h
					} else {
						l.Page.Size = export.PageSize(curSize)
					}
				})
				s.syncNumInputsFromLayout()
				a.bumpScreen()
			})

		custom := s.layout.Page.Size == export.PageCustom
		ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			a.exportNumField("page w", "仕上がり幅 mm", &s.nums.widthMm, !custom, func(v float64) {
				if v > 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.WidthMm = v })
				}
			})
			a.exportNumField("page h", "仕上がり高さ mm", &s.nums.heightMm, !custom, func(v float64) {
				if v > 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.HeightMm = v })
				}
			})
		})

		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.End)).Children(func() {
			a.exportNumField("page bleed", "塗り足し mm", &s.nums.bleedMm, false, func(v float64) {
				if v >= 0 && v <= 20 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.BleedMm = v })
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				pdfW, pdfH := export.ResolvePDFPageDimensions(s.layout)
				ui.Text("PDF用紙寸法").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Height(34), style.Padding(0, 10), style.Radius(6), style.Background(style.Palette.SurfaceHover), style.Align(style.Center)).Children(func() {
					ui.Textf("%s × %s mm", formatFloatCompact(pdfW), formatFloatCompact(pdfH)).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true))
				})
			})
		})

		ui.Text("余白 mm").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			a.exportNumField("m top", "天", &s.nums.marginTopMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginTopMm = v })
				}
			})
			a.exportNumField("m bot", "地", &s.nums.marginBottomMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginBottomMm = v })
				}
			})
			a.exportNumField("m in", "ノド", &s.nums.marginInnerMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginInnerMm = v })
				}
			})
			a.exportNumField("m out", "小口", &s.nums.marginOuterMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginOuterMm = v })
				}
			})
		})

		facingSig := ui.NewSignal(s.layout.Page.FacingPages)
		ui.Checkbox(facingSig, "見開き印刷（左右対称余白）").Key("page facing").OnChange(func() {
			val := facingSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.FacingPages = val })
			a.bumpScreen()
		})
	})
}

func (a *application) buildExportFontOptions(selected string, includeInherit bool) (labels, values []string, currentLabel string) {
	if includeInherit {
		labels = append(labels, "本文と同じ")
		values = append(values, "")
	}
	labels = append(labels, "源ノ明朝（明朝体）", "源ノ角ゴシック（ゴシック体）")
	values = append(values, export.FontNotoSerif, export.FontNotoSans)

	seen := map[string]bool{
		"":                   true,
		export.FontNotoSerif: true,
		export.FontNotoSans:  true,
	}
	for _, f := range a.exportSystemFonts() {
		if seen[f] {
			continue
		}
		seen[f] = true
		labels = append(labels, f)
		values = append(values, f)
	}
	sel := strings.TrimSpace(selected)
	if sel != "" && !seen[sel] {
		missingLabel := sel + "（端末にありません）"
		// Insert right after builtin fonts so the saved choice stays visible and preserved.
		insertAt := len(labels)
		labels = append(labels, missingLabel)
		values = append(values, sel)
		_ = insertAt
	}
	currentLabel = labels[0]
	for i, v := range values {
		if v == sel {
			currentLabel = labels[i]
			break
		}
	}
	return labels, values, currentLabel
}

func (a *application) exportBodyCardView(s *exportStudioState) {
	dirLabel := "縦書き"
	if s.layout.Body.WritingMode == export.WritingHorizontal {
		dirLabel = "横書き"
	}
	metrics := export.ComputeBodyMetrics(s.layout)
	summary := fmt.Sprintf("%s・%s %s%s・%d×%d×%d段",
		dirLabel, exportFontDisplayLabel(s.layout.Body.FontFamily),
		formatFloatCompact(s.layout.Body.FontSize), s.layout.Body.FontSizeUnit,
		metrics.CharsPerLine, metrics.LinesPerPage, metrics.Columns)

	a.exportAccordionCard(s, "body", "本文", summary, func() {
		ui.Text("組み方向").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		exportSegmented(false, []exportSegItem{
			{label: "縦書き", active: s.layout.Body.WritingMode == export.WritingVertical, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.WritingMode = export.WritingVertical })
				a.bumpScreen()
			}},
			{label: "横書き", active: s.layout.Body.WritingMode == export.WritingHorizontal, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.WritingMode = export.WritingHorizontal })
				a.bumpScreen()
			}},
		}).Key("body dir seg")

		ui.Text("書体").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		fontLabels, fontVals, curFont := a.buildExportFontOptions(s.layout.Body.FontFamily, false)
		fontSig := ui.NewSignal(curFont)
		ui.Select(fontSig, fontLabels).Key("body font").Label("書体").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				chosen := fontSig.Peek()
				for i, lbl := range fontLabels {
					if lbl == chosen {
						val := fontVals[i]
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FontFamily = val })
						a.bumpScreen()
						break
					}
				}
			})
		if ok, fb := a.resolveExportFontAvailability(s.layout.Body.FontFamily); !ok {
			ui.Box().Key("body font missing").Style(style.Width(style.Fill), style.Padding(6, 8), style.Radius(6), style.Background(style.Palette.Warning.Alpha(.14))).Children(func() {
				ui.Textf("端末にないため「%s」で代替中", fb).
					Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.Warning))
			})
		}

		// Live character / line / max-per-page summary box.
		ui.Column().Key("body metrics box").Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(3), style.Radius(8), style.Background(style.Palette.SurfaceHover)).Children(func() {
			prefix := "目安 "
			if metrics.IsGridMode {
				prefix = ""
			}
			ui.Textf("%s%d字 × %d行 × %d段（最大 %s字/頁）",
				prefix, metrics.CharsPerLine, metrics.LinesPerPage, metrics.Columns, formatIntComma(metrics.MaxCharsPerPage)).
				Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Text), style.LineHeight(1.45))
			if metrics.AutoAdjusted != "" {
				ui.Text(metrics.AutoAdjusted).
					Style(style.FontSize(11), style.TextColor(style.Palette.Accent), style.LineHeight(1.4))
			}
		})
		if len(metrics.Issues) > 0 {
			ui.Column().Key("body metrics issues").Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(4), style.Radius(8), style.Background(style.Palette.Danger.Alpha(.12))).Children(func() {
				for idx, issue := range metrics.Issues {
					ui.Text("• "+issue).Key("bissue-"+strconv.Itoa(idx)).Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.Danger))
				}
			})
		}

		// Layout basis switcher: spacing-driven vs char/line-grid-driven.
		ui.Text("レイアウト基準").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		exportSegmented(false, []exportSegItem{
			{label: "行間・字間で指定", active: !metrics.IsGridMode, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.LayoutMode = "" })
				s.syncNumInputsFromLayout()
				a.bumpScreen()
			}},
			{label: "字数・行数で指定", active: metrics.IsGridMode, onClick: func() {
				cur := export.ComputeBodyMetrics(s.layout)
				a.patchExportLayout(func(l *export.LayoutProfile) {
					l.Body.LayoutMode = export.LayoutModeGrid
					if l.Body.CharsPerLine <= 0 {
						l.Body.CharsPerLine = max(1, cur.CharsPerLine)
					}
					if l.Body.LinesPerPage <= 0 {
						l.Body.LinesPerPage = max(1, cur.LinesPerPage)
					}
				})
				s.syncNumInputsFromLayout()
				a.bumpScreen()
			}},
		}).Key("body layout mode seg")

		// Font size + unit (Q / pt).
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.End)).Children(func() {
			a.exportNumField("font sz", "文字サイズ "+s.layout.Body.FontSizeUnit, &s.nums.fontSize, false, func(v float64) {
				if v >= 5 {
					a.patchExportLayout(func(l *export.LayoutProfile) {
						l.Body.FontSize = v
					})
				}
			})
			ui.Column().Style(style.NoShrink(true), style.Gap(5)).Children(func() {
				ui.Text("単位").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				exportSegmented(false, []exportSegItem{
					{label: "Q", active: s.layout.Body.FontSizeUnit != "pt", onClick: func() {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FontSizeUnit = "Q" })
						a.bumpScreen()
					}},
					{label: "pt", active: s.layout.Body.FontSizeUnit == "pt", onClick: func() {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FontSizeUnit = "pt" })
						a.bumpScreen()
					}},
				}).Key("body font unit")
			})
		})

		if metrics.IsGridMode {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				a.exportNumField("grid chars", "1段の字数", &s.nums.charsPerLine, false, func(v float64) {
					if v >= 1 {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.CharsPerLine = int(v) })
					}
				})
				a.exportNumField("grid lines", "1段の行数", &s.nums.linesPerPage, false, func(v float64) {
					if v >= 1 {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.LinesPerPage = int(v) })
					}
				})
			})
			// Read-only auto-computed letter spacing and line feed.
			autoLS := formatFloatCompact(metrics.LetterSpacingMm)
			autoLF := formatFloatCompact(metrics.LineFeedMm)
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				a.exportNumField("auto ls", "字間 mm（自動）", &autoLS, true, func(float64) {})
				a.exportNumField("auto lf", "行送り mm（自動）", &autoLF, true, func(float64) {})
			})
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				a.exportNumField("line h", "行間（倍率）", &s.nums.lineHeight, false, func(v float64) {
					if v >= 1 {
						a.patchExportLayout(func(l *export.LayoutProfile) {
							l.Body.LineHeight = v
							l.Body.LineFeedMm = 0
						})
						s.nums.lineFeedMm = ""
					}
				})
				a.exportNumField("line feed", "行送り mm", &s.nums.lineFeedMm, false, func(v float64) {
					if v >= 0 {
						a.patchExportLayout(func(l *export.LayoutProfile) {
							l.Body.LineFeedMm = v
						})
					}
				})
			})
			a.exportNumField("letter sp", "字間 mm", &s.nums.letterSpacingMm, false, func(v float64) {
				if v >= -2 && v <= 10 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.LetterSpacingMm = v })
				}
			})
		}

		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.End)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text("段組").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				exportSegmented(false, []exportSegItem{
					{label: "1段", active: s.layout.Body.Columns == 1, onClick: func() {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.Columns = 1 })
						a.bumpScreen()
					}},
					{label: "2段", active: s.layout.Body.Columns == 2, onClick: func() {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.Columns = 2 })
						a.bumpScreen()
					}},
				}).Key("body col seg")
			})
			a.exportNumField("col gap", "段間 mm", &s.nums.columnGapMm, s.layout.Body.Columns == 1, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.ColumnGapMm = v })
				}
			})
		})

		fnPlacement := s.layout.Body.EffectiveFootnotePlacement()
		ui.Text("脚注の配置").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		exportSegmented(false, []exportSegItem{
			{label: "ページ脚注", active: fnPlacement == export.FootnotePage, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FootnotePlacement = export.FootnotePage })
				a.bumpScreen()
			}},
			{label: "章末注", active: fnPlacement == export.FootnoteSection, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FootnotePlacement = export.FootnoteSection })
				a.bumpScreen()
			}},
			{label: "巻末注", active: fnPlacement == export.FootnoteDocument, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FootnotePlacement = export.FootnoteDocument })
				a.bumpScreen()
			}},
		}).Key("body footnote seg")

		capSig := ui.NewSignal(s.layout.Body.ShowFigureCaptions())
		ui.Checkbox(capSig, "図版の説明をキャプションとして印字").Key("fig cap").OnChange(func() {
			val := capSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FigureCaptions = &val })
			a.bumpScreen()
		})
	})
}

func (a *application) ensureExportHeadings(l *export.LayoutProfile) *export.HeadingStylesLayout {
	if l.Headings == nil {
		l.Headings = &export.HeadingStylesLayout{}
	}
	return l.Headings
}

var headingAlignOpts = []struct{ val, label string }{
	{"", "既定（先頭）"},
	{"start", "先頭揃え"},
	{"center", "中央揃え"},
	{"end", "末尾揃え"},
}

func (a *application) exportHeadingsCardView(s *exportStudioState) {
	summary := "既定"
	if hs := s.layout.Headings; hs != nil {
		var parts []string
		if hs.Chapter.ChapterPage {
			parts = append(parts, "章扉あり")
		}
		if hs.Chapter.FontFamily != "" {
			parts = append(parts, exportFontDisplayLabel(hs.Chapter.FontFamily))
		}
		if hs.Chapter.SizeEm > 0 {
			parts = append(parts, formatFloatCompact(hs.Chapter.SizeEm)+"em")
		}
		if len(parts) > 0 {
			summary = strings.Join(parts, "・")
		}
	}

	a.exportAccordionCard(s, "headings", "章扉・見出し", summary, func() {
		var chStyle, subStyle export.HeadingStyle
		if s.layout.Headings != nil {
			chStyle = s.layout.Headings.Chapter
			subStyle = s.layout.Headings.Subheading
		}

		// --- Chapter / H1 ---
		ui.Text("章扉・見出し1（#）").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Text))
		chPageSig := ui.NewSignal(chStyle.ChapterPage)
		ui.Checkbox(chPageSig, "章扉を独立ページにする").Key("hd ch page").OnChange(func() {
			val := chPageSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Chapter.ChapterPage = val })
			a.bumpScreen()
		})

		ui.Text("書体").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		chFontLabels, chFontVals, chCurFont := a.buildExportFontOptions(chStyle.FontFamily, true)
		chFontSig := ui.NewSignal(chCurFont)
		ui.Select(chFontSig, chFontLabels).Key("hd ch font").Label("章扉書体").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				chosen := chFontSig.Peek()
				for i, lbl := range chFontLabels {
					if lbl == chosen {
						val := chFontVals[i]
						a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Chapter.FontFamily = val })
						a.bumpScreen()
						break
					}
				}
			})

		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.End)).Children(func() {
			a.exportNumField("hd ch sz", "サイズ em", &s.nums.chSizeEm, false, func(v float64) {
				if v >= 0.5 && v <= 5 {
					a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Chapter.SizeEm = v })
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
				ui.Text("配置").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				aLabels := make([]string, len(headingAlignOpts))
				curA := headingAlignOpts[0].label
				for i, opt := range headingAlignOpts {
					aLabels[i] = opt.label
					if opt.val == chStyle.Align {
						curA = opt.label
					}
				}
				aSig := ui.NewSignal(curA)
				ui.Select(aSig, aLabels).Key("hd ch align").Label("章扉配置").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
					OnChange(func() {
						chosen := aSig.Peek()
						for _, opt := range headingAlignOpts {
							if opt.label == chosen {
								val := opt.val
								a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Chapter.Align = val })
								a.bumpScreen()
								break
							}
						}
					})
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			a.exportNumField("hd ch before", "前の余白 em", &s.nums.chSpaceBeforeEm, false, func(v float64) {
				if v >= 0 && v <= 10 {
					val := v
					a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Chapter.SpaceBeforeEm = &val })
				}
			})
			a.exportNumField("hd ch after", "後の余白 em", &s.nums.chSpaceAfterEm, false, func(v float64) {
				if v >= 0 && v <= 10 {
					val := v
					a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Chapter.SpaceAfterEm = &val })
				}
			})
		})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))

		// --- Subheading / H2 ---
		ui.Text("小見出し・見出し2（##）").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Text))
		ui.Text("書体").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		subFontLabels, subFontVals, subCurFont := a.buildExportFontOptions(subStyle.FontFamily, true)
		subFontSig := ui.NewSignal(subCurFont)
		ui.Select(subFontSig, subFontLabels).Key("hd sub font").Label("小見出し書体").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				chosen := subFontSig.Peek()
				for i, lbl := range subFontLabels {
					if lbl == chosen {
						val := subFontVals[i]
						a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Subheading.FontFamily = val })
						a.bumpScreen()
						break
					}
				}
			})

		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.End)).Children(func() {
			a.exportNumField("hd sub sz", "サイズ em", &s.nums.subSizeEm, false, func(v float64) {
				if v >= 0.5 && v <= 5 {
					a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Subheading.SizeEm = v })
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
				ui.Text("配置").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				aLabels := make([]string, len(headingAlignOpts))
				curA := headingAlignOpts[0].label
				for i, opt := range headingAlignOpts {
					aLabels[i] = opt.label
					if opt.val == subStyle.Align {
						curA = opt.label
					}
				}
				aSig := ui.NewSignal(curA)
				ui.Select(aSig, aLabels).Key("hd sub align").Label("小見出し配置").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
					OnChange(func() {
						chosen := aSig.Peek()
						for _, opt := range headingAlignOpts {
							if opt.label == chosen {
								val := opt.val
								a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Subheading.Align = val })
								a.bumpScreen()
								break
							}
						}
					})
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			a.exportNumField("hd sub before", "前の余白 em", &s.nums.subSpaceBeforeEm, false, func(v float64) {
				if v >= 0 && v <= 10 {
					val := v
					a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Subheading.SpaceBeforeEm = &val })
				}
			})
			a.exportNumField("hd sub after", "後の余白 em", &s.nums.subSpaceAfterEm, false, func(v float64) {
				if v >= 0 && v <= 10 {
					val := v
					a.patchExportLayout(func(l *export.LayoutProfile) { a.ensureExportHeadings(l).Subheading.SpaceAfterEm = &val })
				}
			})
		})
	})
}

var headerContentOpts = []struct{ val, short, label string }{
	{"none", "なし", "なし"},
	{"title", "作品名", "作品名"},
	{"chapter", "章タイトル", "現在の章タイトル"},
	{"file", "ファイル名", "現在のファイル名"},
	{"custom", "任意", "任意テキスト"},
}

func (a *application) exportHeaderCardView(s *exportStudioState) {
	summary := "なし"
	if s.layout.Header.Enabled && s.layout.Header.Content != "none" {
		for _, opt := range headerContentOpts {
			if opt.val == s.layout.Header.Content {
				summary = opt.short
				break
			}
		}
		var hidden []string
		if s.layout.Header.HideOnTitlePage {
			hidden = append(hidden, "章扉")
		}
		if s.layout.Header.HideOnFirstPage {
			hidden = append(hidden, "先頭")
		}
		if len(hidden) > 0 {
			summary += "・" + strings.Join(hidden, "・") + "非表示"
		}
	}

	a.exportAccordionCard(s, "header", "ヘッダー", summary, func() {
		ui.Text("表示内容").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		labels := make([]string, len(headerContentOpts))
		cur := headerContentOpts[0].label
		for i, opt := range headerContentOpts {
			labels[i] = opt.label
			if opt.val == s.layout.Header.Content {
				cur = opt.label
			}
		}
		hdrSig := ui.NewSignal(cur)
		ui.Select(hdrSig, labels).Key("hdr content").Label("ヘッダー表示内容").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				chosen := hdrSig.Peek()
				for _, opt := range headerContentOpts {
					if opt.label == chosen {
						val := opt.val
						a.patchExportLayout(func(l *export.LayoutProfile) {
							l.Header.Content = val
							l.Header.Enabled = val != "none"
						})
						a.bumpScreen()
						break
					}
				}
			})
		if s.layout.Header.Content == "custom" {
			ui.Text("ヘッダーに表示する文字列").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			customSig := ui.NewSignal(s.layout.Header.CustomText)
			ui.TextInput(customSig).
				Placeholder("例：作品タイトル・章の名前など").
				OnChange(func() {
					val := customSig.Peek()
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.CustomText = val })
				}).
				OnSubmit(func() { a.bumpScreen() }).
				Key("hdr custom").Label("ヘッダー文字列").
				Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
				OnFocusLeave(func() { a.bumpScreen() })
		}
		hTitleSig := ui.NewSignal(s.layout.Header.HideOnTitlePage)
		ui.Checkbox(hTitleSig, "章扉では表示しない").Key("hdr hide title").OnChange(func() {
			val := hTitleSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.HideOnTitlePage = val })
			a.bumpScreen()
		})
		hFirstSig := ui.NewSignal(s.layout.Header.HideOnFirstPage)
		ui.Checkbox(hFirstSig, "先頭ページでは表示しない").Key("hdr hide first").OnChange(func() {
			val := hFirstSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.HideOnFirstPage = val })
			a.bumpScreen()
		})
		hDiffSig := ui.NewSignal(s.layout.Header.DifferentOddEven)
		ui.Checkbox(hDiffSig, "奇数・偶数ページで出し分ける").Key("hdr odd even").OnChange(func() {
			val := hDiffSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.DifferentOddEven = val })
			a.bumpScreen()
		})
	})
}

var footerContentOpts = []struct{ val, short, label string }{
	{"none", "なし", "なし"},
	{"page-number", "ページ番号", "ページ番号"},
	{"title", "作品名", "作品名"},
	{"custom", "任意", "任意テキスト"},
}

var pageNumPosOpts = []struct{ val, label string }{
	{"bottom-center", "下中央"},
	{"top-center", "上中央"},
	{"outer", "外側"},
	{"inner", "内側"},
}

func (a *application) exportFooterCardView(s *exportStudioState) {
	summary := "なし"
	if s.layout.Footer.Enabled && s.layout.Footer.Content != "none" {
		cLabel := ""
		for _, opt := range footerContentOpts {
			if opt.val == s.layout.Footer.Content {
				cLabel = opt.short
				break
			}
		}
		pLabel := ""
		for _, opt := range pageNumPosOpts {
			if opt.val == s.layout.Footer.PageNumberPosition {
				pLabel = opt.label
				break
			}
		}
		summary = cLabel + "・" + pLabel
		var hidden []string
		if s.layout.Footer.HideOnTitlePage {
			hidden = append(hidden, "章扉")
		}
		if s.layout.Footer.HideOnFirstPage {
			hidden = append(hidden, "先頭")
		}
		if len(hidden) > 0 {
			summary += "・" + strings.Join(hidden, "・") + "非表示"
		}
	}

	a.exportAccordionCard(s, "footer", "フッター・ノンブル", summary, func() {
		enSig := ui.NewSignal(s.layout.Footer.Enabled)
		ui.Checkbox(enSig, "フッターを表示する").Key("ftr en").OnChange(func() {
			val := enSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.Enabled = val })
			a.bumpScreen()
		})

		ui.Text("表示内容").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		labels := make([]string, len(footerContentOpts))
		cur := footerContentOpts[0].label
		for i, opt := range footerContentOpts {
			labels[i] = opt.label
			if opt.val == s.layout.Footer.Content {
				cur = opt.label
			}
		}
		ftrSig := ui.NewSignal(cur)
		ui.Select(ftrSig, labels).Key("ftr content").Label("フッター表示内容").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnChange(func() {
				chosen := ftrSig.Peek()
				for _, opt := range footerContentOpts {
					if opt.label == chosen {
						val := opt.val
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.Content = val })
						a.bumpScreen()
						break
					}
				}
			})
		if s.layout.Footer.Content == "custom" {
			ui.Text("フッターに表示する文字列").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			customSig := ui.NewSignal(s.layout.Footer.CustomText)
			ui.TextInput(customSig).
				Placeholder("例：作品タイトル・発行情報など").
				OnChange(func() {
					val := customSig.Peek()
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.CustomText = val })
				}).
				OnSubmit(func() { a.bumpScreen() }).
				Key("ftr custom").Label("フッター文字列").
				Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
				OnFocusLeave(func() { a.bumpScreen() })
		}

		ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			a.exportNumField("start pg", "開始番号", &s.nums.startPageNumber, false, func(v float64) {
				if v >= 1 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.StartPageNumber = int(v) })
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text("位置").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				posLabels := make([]string, len(pageNumPosOpts))
				curPos := pageNumPosOpts[0].label
				for i, opt := range pageNumPosOpts {
					posLabels[i] = opt.label
					if opt.val == s.layout.Footer.PageNumberPosition {
						curPos = opt.label
					}
				}
				posSig := ui.NewSignal(curPos)
				ui.Select(posSig, posLabels).Key("ftr pos").Label("ページ番号位置").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
					OnChange(func() {
						chosen := posSig.Peek()
						for _, opt := range pageNumPosOpts {
							if opt.label == chosen {
								val := opt.val
								a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.PageNumberPosition = val })
								a.bumpScreen()
								break
							}
						}
					})
			})
		})

		fTitleSig := ui.NewSignal(s.layout.Footer.HideOnTitlePage)
		ui.Checkbox(fTitleSig, "章扉では表示しない").Key("ftr hide title").OnChange(func() {
			val := fTitleSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.HideOnTitlePage = val })
			a.bumpScreen()
		})
		fFirstSig := ui.NewSignal(s.layout.Footer.HideOnFirstPage)
		ui.Checkbox(fFirstSig, "先頭ページでは表示しない").Key("ftr hide first").OnChange(func() {
			val := fFirstSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.HideOnFirstPage = val })
			a.bumpScreen()
		})
	})
}

var tocDepthOpts = []struct{ val, label string }{
	{"file", "ファイル単位"},
	{"1", "見出し1まで"},
	{"2", "見出し2まで"},
}

func exportFrontSummary(fm export.FrontMatterLayout) string {
	var parts []string
	if fm.Cover.Enabled {
		kind := "文字"
		if fm.Cover.Kind == "image" {
			if fm.Cover.OverlayText {
				kind = "画像＋文字"
			} else {
				kind = "画像"
			}
		}
		parts = append(parts, "表紙（"+kind+"）")
	}
	if fm.Toc.Enabled {
		dLabel := "ファイル単位"
		for _, opt := range tocDepthOpts {
			if opt.val == fm.Toc.Depth {
				dLabel = opt.label
				break
			}
		}
		parts = append(parts, "目次（"+dLabel+"）")
	}
	if len(parts) == 0 {
		return "なし"
	}
	return strings.Join(parts, "・")
}

func (a *application) exportFrontMatterCardView(s *exportStudioState) {
	fm := s.layout.FrontMatter
	summary := exportFrontSummary(fm)

	patchFM := func(mutate func(f *export.FrontMatterLayout)) {
		a.patchExportLayout(func(l *export.LayoutProfile) { mutate(&l.FrontMatter) })
		a.scheduleFrontMatterSave(false, true)
	}

	a.exportAccordionCard(s, "frontmatter", "表紙・目次", summary, func() {
		ui.Text("作品名").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		titleSig := bindField(&s.frontTitle)
		ui.TextInput(titleSig).Placeholder(s.title).
			OnChange(func() {
				s.frontTitle = titleSig.Peek()
				s.markPreviewStale()
				a.scheduleFrontMatterSave(true, false)
			}).
			OnSubmit(func() { a.bumpScreen() }).
			Key("fm title").Label("作品名").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			OnFocusLeave(func() { a.bumpScreen() })

		coverEnSig := ui.NewSignal(fm.Cover.Enabled)
		ui.Checkbox(coverEnSig, "表紙を付ける").Key("fm cover en").OnChange(func() {
			val := coverEnSig.Peek()
			patchFM(func(f *export.FrontMatterLayout) { f.Cover.Enabled = val })
			a.bumpScreen()
		})

		if fm.Cover.Enabled {
			exportSegmented(false, []exportSegItem{
				{label: "文字", active: fm.Cover.Kind == "text", onClick: func() {
					patchFM(func(f *export.FrontMatterLayout) { f.Cover.Kind = "text" })
					a.bumpScreen()
				}},
				{label: "画像", active: fm.Cover.Kind == "image", onClick: func() {
					patchFM(func(f *export.FrontMatterLayout) { f.Cover.Kind = "image" })
					a.bumpScreen()
				}},
			}).Key("fm cover kind")

			if fm.Cover.Kind == "image" {
				if s.coverBitmap != nil {
					ui.Box().Key("cover thumb").Style(style.Width(120), style.Height(150), style.Radius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Overflow(style.Clip)).Children(func() {
						ui.Image(s.coverBitmap).Fit(ui.ScaleDown).Style(style.Width(style.Fill), style.Height(style.Fill)).Label("表紙画像")
					})
				}
				ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					pickLabel := "画像を選ぶ…"
					if s.coverImage != nil {
						pickLabel = "画像を差し替える…"
					}
					exportSmallButton(pickLabel, s.projectPath == "", func() {
						a.chooseExportCoverImage()
					}).Key("fm cover pick")
					if s.coverImage != nil {
						exportSmallButton("外す", s.projectPath == "", func() {
							a.clearExportCoverImage()
							a.bumpScreen()
						}).Key("fm cover clear")
					}
				})

				overlaySig := ui.NewSignal(fm.Cover.OverlayText)
				ui.Checkbox(overlaySig, "画像の上にタイトルを重ねる").Key("fm overlay").OnChange(func() {
					val := overlaySig.Peek()
					patchFM(func(f *export.FrontMatterLayout) { f.Cover.OverlayText = val })
					a.bumpScreen()
				})
				if fm.Cover.OverlayText {
					exportSegmented(false, []exportSegItem{
						{label: "白い文字", active: fm.Cover.TextColor == "light", onClick: func() {
							patchFM(func(f *export.FrontMatterLayout) { f.Cover.TextColor = "light" })
							a.bumpScreen()
						}},
						{label: "黒い文字", active: fm.Cover.TextColor == "dark", onClick: func() {
							patchFM(func(f *export.FrontMatterLayout) { f.Cover.TextColor = "dark" })
							a.bumpScreen()
						}},
					}).Key("fm cover color")
				}
			}

			if fm.Cover.Kind == "text" || fm.Cover.OverlayText {
				ui.Text("副題").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				subSig := bindField(&s.frontSubtitle)
				ui.TextInput(subSig).
					OnChange(func() {
						s.frontSubtitle = subSig.Peek()
						s.markPreviewStale()
						a.scheduleFrontMatterSave(true, false)
					}).
					OnSubmit(func() { a.bumpScreen() }).
					Key("fm sub").Label("副題").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
					OnFocusLeave(func() { a.bumpScreen() })
				ui.Text("著者名").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				authSig := bindField(&s.frontAuthor)
				ui.TextInput(authSig).
					OnChange(func() {
						s.frontAuthor = authSig.Peek()
						s.markPreviewStale()
						a.scheduleFrontMatterSave(true, false)
					}).
					OnSubmit(func() { a.bumpScreen() }).
					Key("fm auth").Label("著者名").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
					OnFocusLeave(func() { a.bumpScreen() })
				ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
						ui.Text("配置").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						alignOpts := []string{"天地中央", "やや上寄せ"}
						curAlign := alignOpts[0]
						if fm.Cover.Align == "upper" {
							curAlign = alignOpts[1]
						}
						alignSig := ui.NewSignal(curAlign)
						ui.Select(alignSig, alignOpts).Key("fm align").Label("表紙配置").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
							OnChange(func() {
								chosen := alignSig.Peek()
								patchFM(func(f *export.FrontMatterLayout) {
									if chosen == alignOpts[1] {
										f.Cover.Align = "upper"
									} else {
										f.Cover.Align = "center"
									}
								})
								a.bumpScreen()
							})
					})
					a.exportNumField("fm scale", "タイトル倍率", &s.nums.titleScale, false, func(v float64) {
						if v >= 1 && v <= 5 {
							patchFM(func(f *export.FrontMatterLayout) { f.Cover.TitleScale = v })
						}
					})
				})
			}
		}

		tocEnSig := ui.NewSignal(fm.Toc.Enabled)
		ui.Checkbox(tocEnSig, "目次を付ける").Key("fm toc en").OnChange(func() {
			val := tocEnSig.Peek()
			patchFM(func(f *export.FrontMatterLayout) { f.Toc.Enabled = val })
			a.bumpScreen()
		})
		if fm.Toc.Enabled {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Text("収録範囲").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					dLabels := make([]string, len(tocDepthOpts))
					curDepth := tocDepthOpts[0].label
					for i, opt := range tocDepthOpts {
						dLabels[i] = opt.label
						if opt.val == fm.Toc.Depth {
							curDepth = opt.label
						}
					}
					depthSig := ui.NewSignal(curDepth)
					ui.Select(depthSig, dLabels).Key("fm toc depth").Label("目次収録範囲").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
						OnChange(func() {
							chosen := depthSig.Peek()
							for _, opt := range tocDepthOpts {
								if opt.label == chosen {
									val := opt.val
									patchFM(func(f *export.FrontMatterLayout) { f.Toc.Depth = val })
									a.bumpScreen()
									break
								}
							}
						})
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Text("目次見出し").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					tocTitleSig := ui.NewSignal(fm.Toc.Title)
					ui.TextInput(tocTitleSig).
						OnChange(func() {
							val := tocTitleSig.Peek()
							patchFM(func(f *export.FrontMatterLayout) { f.Toc.Title = val })
						}).
						OnSubmit(func() { a.bumpScreen() }).
						Key("fm toc title").Label("目次見出し").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
						OnFocusLeave(func() { a.bumpScreen() })
				})
			})
		}
	})
}

func (a *application) exportColophonCardView(s *exportStudioState) {
	summary := "なし"
	if s.layout.Colophon.Enabled {
		summary = "末尾に追加"
	}
	a.exportAccordionCard(s, "colophon", "奥付", summary, func() {
		enSig := ui.NewSignal(s.layout.Colophon.Enabled)
		ui.Checkbox(enSig, "末尾に奥付を追加").Key("col en").OnChange(func() {
			val := enSig.Peek()
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Colophon.Enabled = val })
			a.scheduleColophonSave()
			a.bumpScreen()
		})

		if s.layout.Colophon.Enabled {
			colField := func(key, label, placeholder string, target *string) {
				ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				sig := bindField(target)
				ui.TextInput(sig).Placeholder(placeholder).
					OnChange(func() {
						*target = sig.Peek()
						s.markPreviewStale()
						a.scheduleColophonSave()
					}).
					OnSubmit(func() { a.bumpScreen() }).
					Key(key).Label(label).Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
					OnFocusLeave(func() { a.bumpScreen() })
			}
			colField("col title", "書名", s.workTitle(), &s.colophonTitle)
			colField("col author", "著者", s.frontAuthor, &s.colophonAuthor)
			colField("col date", "発行日", "例：2026年12月29日 初版発行", &s.colophonIssueDate)
			colField("col pub", "発行者", "例：サークル名・発行者名", &s.colophonPublisher)
			colField("col printer", "印刷所", "例：○○印刷株式会社", &s.colophonPrinter)

			ui.Text("任意文").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			noteSig := bindField(&s.colophonNote)
			ui.TextArea(noteSig).
				OnChange(func() {
					s.colophonNote = noteSig.Peek()
					s.markPreviewStale()
					a.scheduleColophonSave()
				}).
				OnSubmit(func() { a.bumpScreen() }).
				Key("col note").Label("奥付任意文").
				Style(style.Width(style.Fill), style.Height(68), style.FontSize(12), style.LineHeight(1.5)).
				OnFocusLeave(func() { a.bumpScreen() })
		}
	})
}

func (a *application) exportSubmissionSettingsView(s *exportStudioState, narrow bool) {
	col := ui.Column().Key("export sub settings col").Style(style.Height(style.Fill), style.MinHeight(0), style.Background(style.Palette.
		SurfaceHover.Alpha(.38)), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 0, 0, 1))
	if narrow {
		col.Style(style.Grow(1), style.MinWidth(0), style.BorderWidth(0))
	} else {
		col.Style(style.Width(340), style.Shrink(0))
	}
	col.Children(func() {
		ui.ScrollView().Key("export sub settings scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(a.scrollState("export:sub-settings")).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(16, 16, 32, 16), style.Gap(10)).Children(func() {
				// Card 1: 記法の変換
				ui.Column().Key("sub card notation").Style(style.Width(style.Fill), style.Padding(14), style.Gap(10), style.Radius(12), style.Background(style.Palette.
					Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
					Border)).Children(func() {
					ui.Text("記法の変換").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Palette.Text))

					ui.Text("投稿先").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					targetLabels := []string{"カクヨム", "小説家になろう", "プレーンテキスト"}
					targetSig := ui.NewSignal(submissionTargetLabel(s.subOpts.Target))
					ui.Select(targetSig, targetLabels).Key("sub target").Label("投稿先").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).Disabled(s.subBusy).
						OnChange(func() {
							chosen := targetSig.Peek()
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
								switch chosen {
								case "小説家になろう":
									o.Target = export.TargetNarou
								case "プレーンテキスト":
									o.Target = export.TargetPlain
								default:
									o.Target = export.TargetKakuyomu
								}
							})
							a.bumpScreen()
						})

					ui.Text("見出し").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					headingLabels := []string{"記号のみ除去", "各ファイルの先頭見出しを除外", "すべて除外"}
					curHeading := headingLabels[0]
					switch s.subOpts.HeadingMode {
					case export.HeadingRemoveFirst:
						curHeading = headingLabels[1]
					case export.HeadingRemoveAll:
						curHeading = headingLabels[2]
					}
					headingSig := ui.NewSignal(curHeading)
					ui.Select(headingSig, headingLabels).Key("sub heading").Label("見出し").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).Disabled(s.subBusy).
						OnChange(func() {
							chosen := headingSig.Peek()
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
								switch chosen {
								case headingLabels[1]:
									o.HeadingMode = export.HeadingRemoveFirst
								case headingLabels[2]:
									o.HeadingMode = export.HeadingRemoveAll
								default:
									o.HeadingMode = export.HeadingKeepText
								}
							})
							a.bumpScreen()
						})

					if s.subOpts.Target == export.TargetNarou {
						ui.Text("なろうの傍点").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						emLabels := []string{"1文字ずつルビ化", "解除"}
						curEm := emLabels[0]
						if s.subOpts.NarouEmphasisMode == export.NarouEmphasisPlain {
							curEm = emLabels[1]
						}
						emSig := ui.NewSignal(curEm)
						ui.Select(emSig, emLabels).Key("sub narou em").Label("なろうの傍点").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).Disabled(s.subBusy).
							OnChange(func() {
								chosen := emSig.Peek()
								a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
									if chosen == emLabels[1] {
										o.NarouEmphasisMode = export.NarouEmphasisPlain
									} else {
										o.NarouEmphasisMode = export.NarouEmphasisRubyDots
									}
								})
								a.bumpScreen()
							})
					}
				})

				// Card 2: ファイルの区切り
				ui.Column().Key("sub card sep").Style(style.Width(style.Fill), style.Padding(14), style.Gap(10), style.Radius(12), style.Background(style.Palette.
					Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
					Border)).Children(func() {
					ui.Text("ファイルの区切り").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Palette.Text))

					ui.Text("ファイル間区切り").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					sepLabels := []string{"空行2行", "＊　＊　＊", "任意の文字列"}
					curSep := sepLabels[0]
					switch s.subSepMode {
					case "stars":
						curSep = sepLabels[1]
					case "custom":
						curSep = sepLabels[2]
					}
					sepSig := ui.NewSignal(curSep)
					ui.Select(sepSig, sepLabels).Key("sub sep mode").Label("ファイル間区切り").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).Disabled(s.subBusy).
						OnChange(func() {
							switch sepSig.Peek() {
							case sepLabels[0]:
								s.subSepMode = "blank"
								a.updateSubmissionOptions(func(o *export.SubmissionOptions) { o.SourceSeparator = exportSepBlank })
							case sepLabels[1]:
								s.subSepMode = "stars"
								a.updateSubmissionOptions(func(o *export.SubmissionOptions) { o.SourceSeparator = exportSepStars })
							default:
								s.subSepMode = "custom"
							}
							a.bumpScreen()
						})

					if s.subSepMode == "custom" {
						ui.Text("区切りの文字列（改行を含めて入力）").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						customSepSig := ui.NewSignal(s.subOpts.SourceSeparator)
						ui.TextArea(customSepSig).
							OnChange(func() {
								val := customSepSig.Peek()
								a.updateSubmissionOptions(func(o *export.SubmissionOptions) { o.SourceSeparator = val })
							}).
							OnSubmit(func() { a.bumpScreen() }).
							Key("sub sep custom").Label("区切りの文字列").
							Style(style.Width(style.Fill), style.Height(72), style.FontSize(13), style.LineHeight(1.5)).
							Disabled(s.subBusy).
							OnFocusLeave(func() { a.bumpScreen() })
					}

					ui.Text("改行コード").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					eolLabels := []string{"Windows（CRLF）", "LF"}
					curEOL := eolLabels[0]
					if s.subOpts.LineEnding == export.LineEndingLF {
						curEOL = eolLabels[1]
					}
					eolSig := ui.NewSignal(curEOL)
					ui.Select(eolSig, eolLabels).Key("sub eol").Label("改行コード").Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).Disabled(s.subBusy).
						OnChange(func() {
							chosen := eolSig.Peek()
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
								if chosen == eolLabels[1] {
									o.LineEnding = export.LineEndingLF
								} else {
									o.LineEnding = export.LineEndingCRLF
								}
							})
							a.bumpScreen()
						})
				})
			})
		})
	})
}

func (a *application) exportProgressOverlayView(s *exportStudioState) {
	ui.Box().Key("export progress overlay").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(40), style.Background(style.Hex("#141412").Alpha(.38)), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
		ui.Column().Key("export progress dlg").Style(style.Width(style.Fill), style.MaxWidth(460), style.Padding(24), style.Gap(12), style.Radius(14), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border)).Children(func() {
			ui.Text(strings.ToUpper(string(s.activeFormat))+"をエクスポートしています").
				Style(style.FontSize(18), style.FontWeight(700), style.TextColor(style.Palette.Text))
			ui.Text(s.progressMessage).Style(style.FontSize(14), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted))
			pct := float32(max(0, min(100, s.progressPercent))) / 100
			ui.Box().Style(style.Width(style.Fill), style.Height(6), style.Radius(3), style.Background(style.Palette.SurfaceHover), style.Overflow(style.Clip)).Children(func() {
				ui.Box().Style(style.Height(6), style.Width(412*pct), style.Background(style.Palette.Text))
			})
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				ui.Textf("%d / %d ページ", s.progressCurrent, s.progressTotal).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Box().Style(style.Grow(1))
				ui.Textf("%d%%", s.progressPercent).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
}

func (a *application) exportCompleteOverlayView(s *exportStudioState) {
	comp := s.completed
	includedCount, _ := s.includedStats()
	ui.Box().Key("export complete overlay").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(40), style.Background(style.Hex("#141412").Alpha(.38)), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
		ui.Column().Key("export complete dlg").Style(style.Width(style.Fill), style.MaxWidth(540), style.MaxHeight(640), style.Padding(24), style.Gap(12), style.Radius(14), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border)).Children(func() {
			ui.Text(strings.ToUpper(string(comp.format))+"をエクスポートしました").
				Style(style.FontSize(18), style.FontWeight(700), style.TextColor(style.Palette.Text))

			ui.Textf("%s（%dファイル）", comp.name, includedCount).
				Style(style.FontSize(13), style.LineHeight(1.5), style.TextColor(style.Palette.TextMuted))

			if comp.format == export.FormatPDF {
				if comp.pageCountErr != "" {
					ui.Column().Key("export page err box").Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(4), style.Radius(8), style.Background(style.Palette.Warning.Alpha(.14))).Children(func() {
						ui.Text("保存は完了しましたが、総ページ数を取得できませんでした").
							Style(style.FontSize(13), style.FontWeight(600), style.TextColor(style.Palette.Warning), style.LineHeight(1.45))
						ui.Text(comp.pageCountErr).Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted))
					})
				} else {
					ui.Textf("全 %d ページ", comp.pageCount).
						Style(style.FontSize(15), style.FontWeight(700), style.LineHeight(1.4), style.TextColor(style.Palette.Text))
				}
			} else {
				ui.Textf("推定 全 %d ページ", comp.pageCount).
					Style(style.FontSize(14), style.LineHeight(1.5), style.TextColor(style.Palette.TextMuted))
			}

			if comp.inspection != nil || len(comp.fontNotices) > 0 {
				ui.ScrollView().Key("export inspect scroll").Style(style.Width(style.Fill), style.MaxHeight(300)).TrackScroll(a.scrollState("export:inspect")).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						if ins := comp.inspection; ins != nil {
							ui.Column().Key("export inspect card").Style(style.Width(style.Fill), style.Padding(12), style.Gap(6), style.Radius(10), style.Background(style.Palette.SurfaceHover)).Children(func() {
								ui.Text("PDF検査").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(style.Palette.Text))

								// Page dimensions summary.
								if len(ins.DimensionMismatches) == 0 {
									if len(ins.Pages) > 0 {
										p0 := ins.Pages[0]
										ui.Textf("• 寸法：全 %d 頁一致（%.1f × %.1f mm）", ins.PageCount, p0.WidthMm, p0.HeightMm).
											Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.Success))
									}
								} else {
									var parts []string
									for _, mm := range ins.DimensionMismatches {
										parts = append(parts, fmt.Sprintf("p.%d (%.1f×%.1fmm)", mm.Page, mm.WidthMm, mm.HeightMm))
									}
									ui.Text("• 寸法不一致："+strings.Join(parts, "、")).
										Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.Danger))
								}

								// Font embedding summary.
								if len(ins.Fonts) == 0 {
									ui.Text("• フォント：検出なし").
										Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted))
								} else if len(ins.UnembeddedFonts) == 0 {
									subsetCount := 0
									var names []string
									for _, f := range ins.Fonts {
										tag := "埋込"
										if f.Subset {
											subsetCount++
											tag = "サブセット"
										}
										names = append(names, f.DisplayName+"（"+tag+"）")
									}
									ui.Textf("• フォント：全 %d 件埋込済み（サブセット %d）", len(ins.Fonts), subsetCount).
										Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.Success))
									ui.Text("  "+strings.Join(names, " / ")).
										Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted))
								} else {
									ui.Text("• 未埋込フォント："+strings.Join(ins.UnembeddedFonts, "、")).
										Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.Danger))
								}

								// Blank page candidates.
								if len(ins.BlankCandidatePages) > 0 {
									var bp []string
									for _, n := range ins.BlankCandidatePages {
										bp = append(bp, fmt.Sprintf("p.%d", n))
									}
									ui.Text("• 白紙候補："+strings.Join(bp, "、")).
										Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted))
								}

								// Unchecked items.
								if len(ins.UncheckedItems) > 0 {
									ui.Text("• 未検査項目：").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Warning))
									for idx, item := range ins.UncheckedItems {
										ui.Text("  - "+item).Key("unchk-"+strconv.Itoa(idx)).Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.Warning))
									}
								}
							})
						}

						if len(comp.fontNotices) > 0 {
							ui.Column().Key("export complete font notices").Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(4), style.Radius(8), style.Background(style.Palette.Warning.Alpha(.14))).Children(func() {
								ui.Text("書体の代替").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(style.Palette.Warning))
								for idx, msg := range comp.fontNotices {
									ui.Text("• "+msg).Key("cfn-"+strconv.Itoa(idx)).Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.Text))
								}
							})
						}
					})
				})
			}

			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8), style.Margin(6, 0, 0, 0)).Children(func() {
				exportSmallButton("閉じる", false, func() {
					a.closeExportStudio()
					a.focusManuscript()
					a.bumpApp()
				}).Key("export done close")
				exportLineButton("エクスポート画面に戻る", false, func() {
					s.completed = nil
					if s.previewDocToken != "" {
						s.viewState = "preview-ready"
					} else {
						s.viewState = "no-preview"
					}
					a.bumpScreen()
				}).Key("export done back")
				exportPrimarySmallButton("保存先を開く", false, func() {
					if a.revealFolder != nil && comp.path != "" {
						a.revealFolder(comp.path)
					}
				}).Key("export done reveal")
			})
		})
	})
}

func (a *application) exportNumField(key, label string, buf *string, disabled bool, apply func(float64)) {
	ui.Column().Key("nf-"+key).Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		sig := bindField(buf)
		ui.TextInput(sig).
			OnChange(func() {
				*buf = sig.Peek()
				if v, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
					apply(v)
				}
			}).
			OnSubmit(func() { a.bumpScreen() }).
			Key("nfi-"+key).Label(label).
			Style(style.Width(style.Fill), style.Height(34), style.FontSize(13)).
			Disabled(disabled).
			OnFocusLeave(func() { a.bumpScreen() })
	})
}

type exportSegItem struct {
	label   string
	active  bool
	onClick func()
}

func exportSegmented(disabled bool, items []exportSegItem) ui.Element {
	return exportSegmentedImpl(disabled, false, items)
}

func exportSegmentedFullWidth(disabled bool, items []exportSegItem) ui.Element {
	return exportSegmentedImpl(disabled, true, items)
}

func exportSegmentedImpl(disabled, fullWidth bool, items []exportSegItem) ui.Element {
	row := ui.Row().Style(style.Padding(2), style.Gap(2), style.Radius(8), style.Background(style.Palette.SurfaceHover), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.NoShrink(true))
	if fullWidth {
		row.Style(style.Width(style.Fill))
	}
	return row.Children(func() {
		for idx, item := range items {
			it := item
			hovered := ui.NewSignal(false)
			btn := ui.ButtonBase().Key("seg-"+strconv.Itoa(idx)).Role(ui.RoleButton).Label(it.label).
				Style(style.Height(28), style.Padding(0, 10), buttonRadius(6), style.Align(style.Center), style.Justify(style.Center)).
				Disabled(disabled).OnHover(hovered.Set)
			if fullWidth {
				btn.Style(style.Grow(1), style.Basis(0))
			}
			if it.active {
				btn.Style(style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
			}
			ink := func() style.Color {
				if it.active || hovered.Get() {
					return style.Palette.Text
				}
				return style.Palette.TextMuted
			}
			btn.Children(func() {
				w := 400
				if it.active {
					w = 600
				}
				ui.Text(it.label).Style(style.FontSize(12), style.FontWeight(style.Weight(w)), style.TextColor(ink), style.SingleLine(true)).Role(ui.RoleNone)
			})
			btn.OnClick(func() {
				if !disabled && it.onClick != nil {
					it.onClick()
				}
			})
		}
	})
}

func exportPrimaryButton(label string, disabled bool, onClick func()) ui.Element {
	p := studioPalette()
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).
		Style(style.Height(36), style.Padding(0, 14), buttonRadius(9), style.Align(style.Center), style.Justify(style.Center), style.Background(p.accent), style.NoShrink(true)).Disabled(disabled)
	if disabled {
		btn.Style(style.Opacity(float32(.45)))
	} else {
		btn.Style(styleHoverPressed(style.Background(p.accent.Alpha(.88))))
	}
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(style.Palette.Background), style.SingleLine(true)).Role(ui.RoleNone)
	})
	return btn.OnClick(func() {
		if !disabled && onClick != nil {
			onClick()
		}
	})
}

func exportPrimarySmallButton(label string, disabled bool, onClick func()) ui.Element {
	p := studioPalette()
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).
		Style(style.Height(32), style.Padding(0, 12), buttonRadius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(p.accent), style.NoShrink(true)).Disabled(disabled)
	if disabled {
		btn.Style(style.Opacity(float32(.45)))
	} else {
		btn.Style(styleHoverPressed(style.Background(p.accent.Alpha(.88))))
	}
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Background), style.SingleLine(true)).Role(ui.RoleNone)
	})
	return btn.OnClick(func() {
		if !disabled && onClick != nil {
			onClick()
		}
	})
}

func exportLineButton(label string, disabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).
		Style(style.Height(36), style.Padding(0, 12), buttonRadius(9), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border), style.NoShrink(true)).Disabled(disabled)
	if disabled {
		btn.Style(style.Opacity(float32(.45)))
	} else {
		btn.Style(styleHoverPressed(style.Background(style.Palette.SurfaceHover)))
	}
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
	})
	return btn.OnClick(func() {
		if !disabled && onClick != nil {
			onClick()
		}
	})
}

func exportSmallButton(label string, disabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).
		Style(style.Height(28), style.Padding(0, 10), buttonRadius(7), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border), style.NoShrink(true)).Disabled(disabled)
	if disabled {
		btn.Style(style.Opacity(float32(.45)))
	} else {
		btn.Style(styleHoverPressed(style.Background(style.Palette.SurfaceHover)))
	}
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
	})
	return btn.OnClick(func() {
		if !disabled && onClick != nil {
			onClick()
		}
	})
}

func exportTinyIconButton(glyph, label string, disabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).Tooltip(label).
		Style(style.Width(22), style.Height(22), buttonRadius(5), style.Align(style.Center), style.Justify(style.Center), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border), style.Background(style.Palette.
			Surface), style.NoShrink(true)).Disabled(disabled)
	if disabled {
		btn.Style(style.Opacity(float32(.35)))
	} else {
		btn.Style(styleHoverPressed(style.Background(style.Palette.SurfaceHover)))
	}
	btn.Children(func() {
		ui.Text(glyph).Style(style.FontSize(9), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
	})
	return btn.OnClick(func() {
		if !disabled && onClick != nil {
			onClick()
		}
	})
}
