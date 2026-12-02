package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/export"
)

func (a *application) exportStudioView(c *ui.Context, width float32) {
	s := a.exportStudio
	if s == nil {
		return
	}
	a.tickExportFrontMatterSave()

	t := c.Theme()
	narrow := width <= 1100
	compact := width <= 620

	ui.Box(c.Key("export studio root")).Fill().Background(t.Surface).Children(func() {
		ui.Column(c.Key("export studio col")).Fill().Children(func() {
			a.exportTopbarView(c, s, narrow, compact)
			if narrow {
				a.exportMobileTabsView(c, s)
			}
			ui.Row(c.Key("export layout")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() {
				if !narrow || s.mobileTab == "files" {
					a.exportSourceSelectorView(c, s, narrow)
				}
				if !narrow || s.mobileTab == "preview" {
					if s.purpose == "submission" {
						a.exportSubmissionMainView(c, s)
					} else {
						a.exportPrintMainView(c, s)
					}
				}
				if !narrow || s.mobileTab == "settings" {
					if s.purpose == "submission" {
						a.exportSubmissionSettingsView(c, s, narrow)
					} else {
						a.exportPrintSettingsView(c, s, narrow)
					}
				}
			})
		})

		if s.viewState == "pdf-generating" {
			a.exportProgressOverlayView(c, s)
		} else if s.viewState == "pdf-complete" && s.completed != nil {
			a.exportCompleteOverlayView(c, s)
		}
	})
}

func (a *application) exportTopbarView(c *ui.Context, s *exportStudioState, narrow, compact bool) {
	t := c.Theme()
	padL := float32(20)
	padR := float32(16)
	if compact {
		padL, padR = 12, 12
	}
	ui.Row(c.Key("export topbar")).FillWidth().MinHeight(52).Shrink(0).
		Padding(6, padR, 6, padL).Gap(12).AlignItems(ui.Center).
		Background(t.Surface).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
		// Back button.
		backBtn := ui.ButtonBase(c.Key("export back")).Role(ui.RoleButton).Label("本文へ戻る").
			Height(34).Padding(0, 10, 0, 6).Gap(4).Radius(8).AlignItems(ui.Center).Shrink(0)
		if backBtn.Hovered() || backBtn.Pressed() {
			backBtn.Background(t.SurfaceHover)
		}
		backBtn.Children(func() {
			if icon := writingIcons["back"]; icon != nil {
				ui.Icon(c, icon).Size(16, 16).TextColor(t.Text)
			}
			ui.Text(c, "本文へ戻る").FontSize(13).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
		})
		if backBtn.Clicked() {
			a.closeExportStudio()
			a.focusManuscript()
		}

		if !compact {
			ui.Text(c, "書き出し").FontSize(16).FontWeight(700).TextColor(t.Text).Shrink(0)
		}

		// Purpose segmented control.
		exportSegmented(c.Key("export purpose"), s.busy || s.subBusy, []exportSegItem{
			{label: "印刷・文書", active: s.purpose == "print", onClick: func() { s.purpose = "print" }},
			{label: "投稿用テキスト", active: s.purpose == "submission", onClick: func() {
				s.purpose = "submission"
				a.recomputeSubmissionPreview()
			}},
		})

		ui.Box(c).Grow(1).MinWidth(0)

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
			ink := t.TextMuted
			if tone == "ok" {
				ink = t.Success
			} else if tone == "error" {
				ink = t.Danger
			}
			ui.Text(c, statusText).FontSize(12).TextColor(ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		}

		// Right action buttons.
		ui.Row(c.Key("export actions")).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			if s.purpose == "print" {
				includedCount, _ := s.includedStats()
				moreBtn := ui.ButtonBase(c.Key("export more")).Role(ui.RoleButton).Label("その他の操作").
					Size(36, 36).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
					Border(1, t.Border).Background(t.Surface)
				if moreBtn.Hovered() || moreBtn.Pressed() {
					moreBtn.Background(t.SurfaceHover)
				}
				moreBtn.Children(func() {
					if icon := writingIcons["idea-more"]; icon != nil {
						ui.Icon(c, icon).Size(16, 16).TextColor(t.Text)
					}
				})
				moreBtn.PopoverMenuButton(func(m *ui.Menu) {
					if m.Item("DOCXで書き出す").Disabled(includedCount == 0 || s.busy).Chosen() {
						a.runPrintExport(export.FormatDOCX)
					}
					m.Separator()
					if m.Item("今の設定をプリセットに保存…").Chosen() {
						s.presetFormOpen = true
						s.mobileTab = "settings"
					}
				})

				exportPrimaryButton(c.Key("export pdf btn"), "PDFを書き出す", includedCount == 0 || s.busy, func() {
					a.runPrintExport(export.FormatPDF)
				})
			} else {
				copyLabel := "クリップボードへコピー"
				saveLabel := "テキストファイルに保存"
				if s.subBusy {
					saveLabel = "保存中…"
				}
				exportLineButton(c.Key("sub copy btn"), copyLabel, s.subResult == nil || s.subBusy, func() {
					a.copySubmissionToClipboard()
				})
				exportPrimaryButton(c.Key("sub save btn"), saveLabel, s.subResult == nil || s.subBusy, func() {
					a.saveSubmissionToFile()
				})
			}
		})
	})
}

func (a *application) exportMobileTabsView(c *ui.Context, s *exportStudioState) {
	ui.Row(c.Key("export mobile tabs")).FillWidth().Padding(8, 16, 0, 16).Shrink(0).Children(func() {
		exportSegmentedFullWidth(c.Key("export tab seg"), false, []exportSegItem{
			{label: "ファイル", active: s.mobileTab == "files", onClick: func() { s.mobileTab = "files" }},
			{label: "プレビュー", active: s.mobileTab == "preview", onClick: func() { s.mobileTab = "preview" }},
			{label: "設定", active: s.mobileTab == "settings", onClick: func() { s.mobileTab = "settings" }},
		})
	})
}

func (a *application) exportSourceSelectorView(c *ui.Context, s *exportStudioState, narrow bool) {
	t := c.Theme()
	includedCount, _ := s.includedStats()
	col := ui.Column(c.Key("export files col")).FillHeight().MinHeight(0).
		Background(t.SurfaceHover.Alpha(.38)).
		BorderColor(t.Border).BorderWidth(0, 1, 0, 0)
	if narrow {
		col.Grow(1).MinWidth(0).BorderWidth(0)
	} else {
		col.Width(300).Shrink(0)
	}
	col.Children(func() {
		// Heading.
		ui.Column(c.Key("export files head")).FillWidth().Padding(14, 14, 10, 14).Gap(8).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Shrink(0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "出力対象ファイル").FontSize(13).FontWeight(700).TextColor(t.Text)
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("%d / %d", includedCount, len(s.sources))).FontSize(12).TextColor(t.TextMuted)
			})
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				exportSmallButton(c.Key("sel all"), "すべて選択", includedCount == len(s.sources), func() {
					for i := range s.sources {
						s.sources[i].Enabled = true
					}
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
				})
				exportSmallButton(c.Key("sel none"), "すべて解除", includedCount == 0, func() {
					for i := range s.sources {
						s.sources[i].Enabled = false
					}
					s.markPreviewStale()
					a.recomputeSubmissionPreview()
				})
			})
		})

		// Scrollable source list.
		var dropDragID, dropTargetID string
		var dropBeforePos bool
		var swapA, swapB int = -1, -1
		ui.Scroll(c.Key("export files scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(10, 10, 16, 10).Gap(8).Children(func() {
				for i := range s.sources {
					if dID, tID, before, ok := a.exportSourceRowView(c, s, i, &swapA, &swapB); ok {
						dropDragID, dropTargetID, dropBeforePos = dID, tID, before
					}
				}
			})
		})
		if dropDragID != "" && dropTargetID != "" {
			a.moveExportSourceByID(dropDragID, dropTargetID, dropBeforePos)
		} else if swapA >= 0 && swapB >= 0 && swapA < len(s.sources) && swapB < len(s.sources) {
			s.sources[swapA], s.sources[swapB] = s.sources[swapB], s.sources[swapA]
			s.reindexSources()
			s.markPreviewStale()
			a.recomputeSubmissionPreview()
		}

		// Footer.
		ui.Row(c.Key("export files foot")).FillWidth().Padding(8, 14).AlignItems(ui.Center).
			BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Shrink(0).Children(func() {
			ui.Text(c, fmt.Sprintf("出力 %d / 全 %d ファイル", includedCount, len(s.sources))).FontSize(11).TextColor(t.TextMuted)
			ui.Box(c).Grow(1)
			ui.Text(c, "連結順 = 上から").FontSize(11).TextColor(t.TextMuted)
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

func (a *application) exportSourceRowView(c *ui.Context, s *exportStudioState, index int, swapA, swapB *int) (dropDragID, dropTargetID string, dropBeforePos, dropped bool) {
	t := c.Theme()
	src := &s.sources[index]
	srcID := src.ID
	rowBg := t.Surface
	if !src.Enabled {
		rowBg = t.Surface.Alpha(.55)
	}
	row := ui.Column(c.Key("src-"+srcID)).Role(ui.RoleGroup).Label(src.DisplayName).
		FillWidth().Padding(8, 10).Gap(6).
		Radius(8).Background(rowBg).Border(1, t.Border)
	if !s.busy && !s.subBusy {
		row.Drag(exportSourceDrag{id: srcID})
	}
	if row.Dragging() {
		row.Opacity(.45)
	}
	dropBefore := func() bool {
		_, y, _ := row.PointerPosition()
		if h := row.LayoutBounds().H; h > 0 {
			return y < h/2
		}
		return y < 30
	}
	if drag, ok := ui.DragOver[exportSourceDrag](row); ok && drag.id != srcID {
		before := dropBefore()
		accent := t.Accent
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + r.H + 3
			if before {
				y = r.Y - 5
			}
			p.Fill(ui.Rect{X: r.X + 4, Y: y, W: max(0, r.W-8), H: 2}, accent, 1)
		})
	}
	if drag, ok := ui.Drop[exportSourceDrag](row); ok && drag.id != srcID {
		dropDragID, dropTargetID, dropBeforePos, dropped = drag.id, srcID, dropBefore(), true
	}

	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "⋮⋮").FontSize(12).TextColor(t.TextMuted).Shrink(0).
				Tooltip("ドラッグまたは ▲▼ で並べ替え").Role(ui.RoleNone)
			checked := src.Enabled
			if ui.Checkbox(c.Key("cb-"+srcID), &checked, "").Label(src.DisplayName + "を出力に含める").Changed() {
				src.Enabled = checked
				s.markPreviewStale()
				a.recomputeSubmissionPreview()
			}
			nameBtn := ui.ButtonBase(c.Key("open-"+srcID)).Role(ui.RoleButton).Label(src.DisplayName).Tooltip(src.Path).
				Grow(1).MinWidth(0).Height(24).AlignItems(ui.Center).Justify(ui.Start).Padding(0, 2)
			nameBtn.Children(func() {
				ink := t.Text
				if !src.Enabled {
					ink = t.TextMuted
				}
				ui.Text(c, src.DisplayName).FontSize(13).TextColor(ink).SingleLine().Ellipsis("…").Role(ui.RoleNone)
			})
			if nameBtn.Clicked() && src.Path != "" {
				a.openExportSourceFile(src.Path)
			}

			// Extension badge.
			ui.Box(c).Padding(1, 5).Radius(4).Background(t.SurfaceHover).Shrink(0).Children(func() {
				ui.Text(c, strings.ToUpper(src.Extension)).FontSize(10).FontWeight(600).TextColor(t.TextMuted)
			})

			// Move up / down buttons.
			exportTinyIconButton(c.Key("up-"+srcID), "▲", "上へ移動", index == 0, func() {
				*swapA, *swapB = index-1, index
			})
			exportTinyIconButton(c.Key("dn-"+srcID), "▼", "下へ移動", index == len(s.sources)-1, func() {
				*swapA, *swapB = index+1, index
			})
		})

		// Meta row: char count + start mode (print only).
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, fmt.Sprintf("%s字", formatIntComma(src.Chars))).FontSize(11).TextColor(t.TextMuted)
			ui.Box(c).Grow(1)
			if s.purpose == "print" {
				ui.Text(c, "開始").FontSize(11).TextColor(t.TextMuted)
				curLabel := startModeToLabel(src.StartMode)
				if ui.Select(c.Key("start-"+src.ID), &curLabel, startModeLabelList).
					Label(src.DisplayName + "の開始位置").Width(122).Height(26).FontSize(11).Changed() {
					src.StartMode = labelToStartMode(curLabel)
					s.markPreviewStale()
				}
			}
		})

		// Front matter issue warning.
		if src.FrontMatterIssue != "" {
			msg := "プロパティのYAMLにエラーがあります"
			if src.FrontMatterIssue == "unclosed" {
				msg = "閉じの---がなく、先頭のプロパティも本文として出力されます"
			}
			ui.Box(c).FillWidth().Padding(5, 8).Radius(6).Background(t.Warning.Alpha(.14)).Children(func() {
				ui.Text(c, msg).FontSize(11).LineHeight(1.45).TextColor(t.Warning)
			})
		}
	})
	return dropDragID, dropTargetID, dropBeforePos, dropped
}

func (a *application) exportPrintMainView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	includedCount, _ := s.includedStats()

	ui.Column(c.Key("export print main")).Grow(1).MinWidth(0).MinHeight(0).FillHeight().
		Background(t.Background).Children(func() {
		// Main bar.
		ui.Row(c.Key("export main bar")).FillWidth().MinHeight(52).Shrink(0).
			Padding(6, 16).Gap(10).AlignItems(ui.Center).
			Background(t.Surface).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "プレビュー").FontSize(14).FontWeight(700).TextColor(t.Text)
			layoutName := s.layout.Name
			if layoutName == "" {
				layoutName = "カスタム"
			}
			ui.Text(c, layoutName).FontSize(12).TextColor(t.TextMuted)
			ui.Box(c).Grow(1)
			if s.previewStale && s.viewState == "preview-ready" {
				ui.Row(c.Key("export stale")).Padding(3, 4, 3, 12).Gap(10).Radius(10).
					Background(t.SurfaceHover).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "設定が変わりました").FontSize(12).TextColor(t.TextMuted)
					exportSmallButton(c.Key("refresh stale"), "プレビューを更新", includedCount == 0, func() {
						a.refreshExportPreview()
					})
				})
			}
		})

		// Unavailable images warning banner.
		if s.viewState == "preview-ready" && len(s.unavailableImages) > 0 {
			ui.Box(c.Key("export img notice wrap")).FillWidth().Padding(12, 16, 0, 16).Shrink(0).Children(func() {
				ui.Column(c.Key("export img notice")).FillWidth().
					Radius(10).Background(t.Warning.Alpha(.14)).Children(func() {
					ui.Row(c).FillWidth().Padding(6, 6, 6, 14).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("画像%d件を読み込めません", len(s.unavailableImages))).
							FontSize(13).TextColor(t.Text).Grow(1)
						toggleLabel := "どの画像か見る"
						if s.imageListOpen {
							toggleLabel = "閉じる"
						}
						exportSmallButton(c.Key("img list toggle"), toggleLabel, false, func() {
							s.imageListOpen = !s.imageListOpen
						})
					})
					if s.imageListOpen {
						ui.Column(c).FillWidth().Padding(0, 14, 10, 20).Gap(4).Children(func() {
							for idx, rawURL := range s.unavailableImages {
								label := rawURL
								if s.imageSchemeBase != "" && strings.HasPrefix(label, s.imageSchemeBase) {
									if unesc, err := url.QueryUnescape(strings.TrimPrefix(label, s.imageSchemeBase)); err == nil {
										label = unesc
									}
								}
								ui.Text(c.Key("uimg-"+strconv.Itoa(idx)), "• "+label).FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
							}
						})
					}
				})
			})
		}

		// Preview stage.
		ui.Box(c.Key("export stage")).Grow(1).MinHeight(0).FillWidth().Padding(12, 16, 16, 16).Children(func() {
			switch s.viewState {
			case "no-preview":
				ui.Column(c.Key("ex empty")).Fill().Radius(12).Border(1, t.Border).
					AlignItems(ui.Center).Justify(ui.Center).Gap(12).Padding(24).Children(func() {
					ui.Text(c, "まだプレビューがありません").FontSize(15).FontWeight(700).TextColor(t.Text)
					exportPrimaryButton(c.Key("show preview btn"), "プレビューを表示", includedCount == 0, func() {
						a.refreshExportPreview()
					})
				})
			case "preview-loading":
				ui.Column(c.Key("ex loading")).Fill().Radius(12).Border(1, t.Border).
					AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "組版しています…").FontSize(15).FontWeight(700).TextColor(t.Text)
				})
			case "preview-ready":
				if s.previewWV != nil {
					ui.Box(c.Key("ex wv frame")).Fill().Radius(10).Border(1, t.Border).Background(ui.Hex("#ffffff")).Clip().Children(func() {
						ui.WebView(c, s.previewWV).Fill()
					})
				} else {
					a.exportFallbackPreviewCard(c, s)
				}
			case "preview-error":
				ui.Column(c.Key("ex error")).Fill().Radius(12).Border(1, t.Danger.Alpha(.5)).
					AlignItems(ui.Center).Justify(ui.Center).Gap(10).Padding(24).Children(func() {
					ui.Text(c, s.failureMessage).FontSize(15).FontWeight(700).TextColor(t.Danger)
					detailLabel := "詳細を表示"
					if s.showErrorDetail {
						detailLabel = "詳細を隠す"
					}
					exportSmallButton(c.Key("err detail toggle"), detailLabel, false, func() {
						s.showErrorDetail = !s.showErrorDetail
					})
					if s.showErrorDetail {
						ui.Box(c).FillWidth().MaxWidth(480).Padding(10, 12).Radius(8).Background(t.Surface).Border(1, t.Border).Children(func() {
							ui.Text(c, fmt.Sprintf("[%s] %s", s.failureKind, s.failureDetail)).FontSize(12).LineHeight(1.5).TextColor(t.Danger)
						})
					}
					ui.Row(c).Gap(8).Children(func() {
						if s.failureSourcePath != "" {
							exportLineButton(c.Key("err open src"), "該当ファイルを開く", false, func() {
								a.openExportSourceFile(s.failureSourcePath)
							})
						}
						exportPrimaryButton(c.Key("err retry"), "もう一度試す", includedCount == 0, func() {
							a.refreshExportPreview()
						})
					})
				})
			default:
				// pdf-generating / pdf-complete keeps the preview behind the overlay.
				if s.previewWV != nil {
					ui.Box(c.Key("ex wv behind")).Fill().Radius(10).Border(1, t.Border).Background(ui.Hex("#ffffff")).Clip().Children(func() {
						ui.WebView(c, s.previewWV).Fill()
					})
				} else if s.previewDocToken != "" {
					a.exportFallbackPreviewCard(c, s)
				}
			}
		})
	})
}

// exportFallbackPreviewCard renders a clean print-sheet summary when running
// without a native WebView (for example, under MyGo Tester).
func (a *application) exportFallbackPreviewCard(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	wMm, hMm := export.ResolvePageDimensions(s.layout)
	dirLabel := "縦書き"
	if s.layout.Body.WritingMode == export.WritingHorizontal {
		dirLabel = "横書き"
	}
	fontLabel := "源ノ明朝"
	if s.layout.Body.FontFamily == export.FontNotoSans {
		fontLabel = "源ノ角ゴシック"
	}
	ui.Column(c.Key("ex preview fallback")).Fill().Radius(10).Border(1, t.Border).
		Background(ui.Hex("#f5f4f0")).AlignItems(ui.Center).Justify(ui.Center).Padding(20).Gap(12).Children(func() {
		ui.Column(c).Width(280).MaxWidth(340).Padding(24).Gap(10).Radius(4).
			Background(ui.Hex("#ffffff")).Border(1, ui.Hex("#d8d5ce")).Children(func() {
			ui.Text(c, s.workTitle()).FontSize(16).FontWeight(700).TextColor(ui.Hex("#1a1a1a")).LineHeight(1.4)
			if strings.TrimSpace(s.frontSubtitle) != "" {
				ui.Text(c, s.frontSubtitle).FontSize(12).TextColor(ui.Hex("#555555")).LineHeight(1.4)
			}
			if strings.TrimSpace(s.frontAuthor) != "" {
				ui.Text(c, s.frontAuthor).FontSize(12).TextColor(ui.Hex("#444444"))
			}
			ui.Box(c).FillWidth().Height(1).Background(ui.Hex("#e6e4de"))
			ui.Text(c, fmt.Sprintf("Vivliostyle 組版準備完了（推定 %d ページ）", s.previewPageCount)).
				FontSize(12).FontWeight(600).TextColor(ui.Hex("#2b5d3f"))
			ui.Text(c, fmt.Sprintf("%s (%s×%smm)・%s・%s %s%s・%d段",
				string(s.layout.Page.Size), formatFloatCompact(wMm), formatFloatCompact(hMm),
				dirLabel, fontLabel, formatFloatCompact(s.layout.Body.FontSize), s.layout.Body.FontSizeUnit, s.layout.Body.Columns)).
				FontSize(11).LineHeight(1.5).TextColor(ui.Hex("#555555"))
			if s.layout.FrontMatter.Cover.Enabled || s.layout.FrontMatter.Toc.Enabled {
				ui.Text(c, "前付け："+exportFrontSummary(s.layout.FrontMatter)).FontSize(11).TextColor(ui.Hex("#555555"))
			}
		})
	})
}

func (a *application) exportSubmissionMainView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	chars, count := 0, 0
	if s.subResult != nil {
		chars, count = s.subResult.Chars, s.subResult.SourceCount
	}
	summary := fmt.Sprintf("%s・%s字・%dファイル", submissionTargetLabel(s.subOpts.Target), formatIntComma(chars), count)
	warnCount := s.submissionWarningCount()

	ui.Column(c.Key("export sub main")).Grow(1).MinWidth(0).MinHeight(0).FillHeight().
		Background(t.Background).Children(func() {
		ui.Row(c.Key("sub main bar")).FillWidth().MinHeight(52).Shrink(0).
			Padding(6, 16).Gap(10).AlignItems(ui.Center).
			Background(t.Surface).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "投稿用テキスト").FontSize(14).FontWeight(700).TextColor(t.Text)
			ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted)
		})

		if warnCount > 0 {
			ui.Box(c.Key("sub warn wrap")).FillWidth().Padding(12, 16, 0, 16).Shrink(0).Children(func() {
				ui.Column(c.Key("sub warn box")).FillWidth().
					Radius(10).Background(t.Warning.Alpha(.14)).Children(func() {
					ui.Row(c).FillWidth().Padding(6, 6, 6, 14).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("変換の警告が%d件あります。", warnCount)).FontSize(13).TextColor(t.Text).Grow(1)
						btnLabel := "内容を見る"
						if s.subWarningsOpen {
							btnLabel = "閉じる"
						}
						exportSmallButton(c.Key("sub warn toggle"), btnLabel, false, func() {
							s.subWarningsOpen = !s.subWarningsOpen
						})
					})
					if s.subWarningsOpen {
						ui.Scroll(c.Key("sub warn scroll")).FillWidth().MaxHeight(160).Children(func() {
							ui.Column(c).FillWidth().Padding(0, 14, 10, 18).Gap(4).Children(func() {
								if s.sourceError != "" {
									for idx, line := range strings.Split(s.sourceError, "\n") {
										if strings.TrimSpace(line) == "" {
											continue
										}
										ui.Text(c.Key("rwarn-"+strconv.Itoa(idx)), "読み込み失敗: "+line).
											FontSize(12).LineHeight(1.5).TextColor(t.Text)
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
										ui.Row(c.Key("swarn-" + strconv.Itoa(idx))).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
											if srcPath != "" {
												link := ui.ButtonBase(c.Key("swarn-open-"+strconv.Itoa(idx))).Role(ui.RoleButton).
													Label(warn.SourceName).Padding(0, 2)
												link.Children(func() {
													ui.Text(c, warn.SourceName).FontSize(12).FontWeight(600).TextColor(t.Accent).Role(ui.RoleNone)
												})
												if link.Clicked() {
													a.openExportSourceFile(srcPath)
												}
											} else {
												ui.Text(c, warn.SourceName).FontSize(12).FontWeight(600).TextColor(t.Text)
											}
											loc := ""
											if warn.Line > 0 {
												loc = fmt.Sprintf(" %d行", warn.Line)
											}
											ui.Text(c, loc+": "+warn.Message).FontSize(12).LineHeight(1.45).TextColor(t.Text).Grow(1).MinWidth(0)
										})
									}
								}
							})
						})
					}
				})
			})
		}

		ui.Box(c.Key("sub stage")).Grow(1).MinHeight(0).FillWidth().Padding(12, 16, 16, 16).Children(func() {
			if s.subError != "" {
				ui.Column(c.Key("sub err")).Fill().Radius(12).Border(1, t.Danger.Alpha(.5)).
					AlignItems(ui.Center).Justify(ui.Center).Gap(10).Padding(24).Children(func() {
					ui.Text(c, "変換できませんでした").FontSize(15).FontWeight(700).TextColor(t.Danger)
					ui.Text(c, s.subError).FontSize(13).LineHeight(1.6).TextColor(t.TextMuted)
					exportPrimaryButton(c.Key("sub retry"), "もう一度試す", false, func() {
						a.recomputeSubmissionPreview()
					})
				})
				return
			}
			previewText := ""
			if s.subResult != nil {
				previewText = s.subResult.Text
			}
			ui.TextArea(c.Key("sub preview text"), &previewText).Label("変換後テキスト").
				ReadOnly(true).Fill().FontSize(13).LineHeight(1.7)
		})
	})
}

func (a *application) exportPrintSettingsView(c *ui.Context, s *exportStudioState, narrow bool) {
	t := c.Theme()
	col := ui.Column(c.Key("export settings col")).FillHeight().MinHeight(0).
		Background(t.SurfaceHover.Alpha(.38)).
		BorderColor(t.Border).BorderWidth(0, 0, 0, 1)
	if narrow {
		col.Grow(1).MinWidth(0).BorderWidth(0)
	} else {
		col.Width(340).Shrink(0)
	}
	col.Children(func() {
		ui.Scroll(c.Key("export settings scroll")).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(16, 16, 32, 16).Gap(10).Children(func() {
				a.exportPresetSelectorView(c, s)
				a.exportPageCardView(c, s)
				a.exportBodyCardView(c, s)
				a.exportHeaderCardView(c, s)
				a.exportFooterCardView(c, s)
				a.exportFrontMatterCardView(c, s)
			})
		})
	})
}

func (a *application) exportPresetSelectorView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	ui.Column(c.Key("export preset")).FillWidth().Gap(8).Padding(0, 2, 6, 2).Children(func() {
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
			options = append(options, "前回の書き出し設定")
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

		ui.Text(c, "プリセット").FontSize(12).TextColor(t.TextMuted)
		if ui.Select(c.Key("preset select"), &selectedLabel, options).Label("プリセット").FillWidth().Height(34).FontSize(13).Changed() {
			for i, opt := range options {
				if opt == selectedLabel {
					a.applyExportPresetChoice(values[i])
					break
				}
			}
		}

		if strings.HasPrefix(s.presetChoice, "saved:") && !s.presetFormOpen {
			savedName := strings.TrimPrefix(s.presetChoice, "saved:")
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				btn := ui.ButtonBase(c.Key("del preset")).Role(ui.RoleButton).Label("「"+savedName+"」を削除").
					Height(28).Padding(0, 10).Radius(6).AlignItems(ui.Center)
				if btn.Hovered() || btn.Pressed() {
					btn.Background(t.Danger.Alpha(.12))
				}
				btn.Children(func() {
					ui.Text(c, "「"+savedName+"」を削除").FontSize(12).TextColor(t.Danger).Role(ui.RoleNone)
				})
				if btn.Clicked() {
					a.deleteExportPreset()
				}
			})
		}

		if s.presetFormOpen {
			ui.Column(c.Key("preset form")).FillWidth().Padding(12).Gap(8).
				Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Text(c, "今の設定に名前を付けて保存").FontSize(12).TextColor(t.TextMuted)
				inp := ui.TextInput(c.Key("preset name input"), &s.presetName).
					Label("プリセット名").Placeholder("例：文庫用").FillWidth().Height(34).FontSize(13)
				if inp.Submitted() && strings.TrimSpace(s.presetName) != "" {
					a.saveExportPreset()
				}
				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
					exportSmallButton(c.Key("preset cancel"), "やめる", false, func() {
						s.presetFormOpen = false
						s.presetName = ""
					})
					saveLabel := "保存する"
					trimmed := strings.TrimSpace(s.presetName)
					for _, p := range a.state.ExportPresets {
						if p.Name == trimmed {
							saveLabel = "上書き保存する"
							break
						}
					}
					exportPrimarySmallButton(c.Key("preset commit"), saveLabel, trimmed == "", func() {
						a.saveExportPreset()
					})
				})
			})
		}
	})
}

func (a *application) exportAccordionCard(c *ui.Context, s *exportStudioState, id, title, summary string, body func()) {
	t := c.Theme()
	open := s.openSections[id]
	ui.Column(c.Key("card-"+id)).FillWidth().Radius(12).Background(t.Surface).Border(1, t.Border).Clip().Children(func() {
		toggle := ui.ButtonBase(c.Key("toggle-"+id)).Role(ui.RoleButton).Label(title).
			FillWidth().MinHeight(46).Padding(0, 14, 0, 10).Gap(8).AlignItems(ui.Center)
		if toggle.Hovered() || toggle.Pressed() {
			toggle.Background(t.SurfaceHover.Alpha(.6))
		}
		toggle.Children(func() {
			iconKey := "chevronRight"
			if open {
				iconKey = "chevronDown"
			}
			if icon := writingIcons[iconKey]; icon != nil {
				ui.Icon(c, icon).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
			}
			ui.Text(c, title).FontSize(14).FontWeight(700).TextColor(t.Text).Shrink(0).Role(ui.RoleNone)
			ui.Box(c).Grow(1)
			ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).Role(ui.RoleNone)
		})
		if toggle.Clicked() {
			s.openSections[id] = !open
		}
		if open {
			ui.Column(c.Key("body-"+id)).FillWidth().Padding(14).Gap(10).
				BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(body)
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

func (a *application) exportPageCardView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	sizeLabel := string(s.layout.Page.Size)
	if s.layout.Page.Size == export.PageCustom {
		sizeLabel = "カスタム"
	}
	summary := fmt.Sprintf("%s・余白 %smm", sizeLabel, formatFloatCompact(s.layout.Page.MarginTopMm))

	a.exportAccordionCard(c, s, "page", "ページ", summary, func() {
		sizeOptions := []string{"B6", "A5", "A6", "B5", "A4", "カスタム"}
		curSize := sizeLabel
		ui.Text(c, "サイズ").FontSize(12).TextColor(t.TextMuted)
		if ui.Select(c.Key("page size"), &curSize, sizeOptions).Label("サイズ").FillWidth().Height(34).FontSize(13).Changed() {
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
		}

		custom := s.layout.Page.Size == export.PageCustom
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			a.exportNumField(c, "page w", "幅 mm", &s.nums.widthMm, !custom, func(v float64) {
				if v > 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.WidthMm = v })
				}
			})
			a.exportNumField(c, "page h", "高さ mm", &s.nums.heightMm, !custom, func(v float64) {
				if v > 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.HeightMm = v })
				}
			})
		})

		ui.Text(c, "余白 mm").FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			a.exportNumField(c, "m top", "天", &s.nums.marginTopMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginTopMm = v })
				}
			})
			a.exportNumField(c, "m bot", "地", &s.nums.marginBottomMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginBottomMm = v })
				}
			})
			a.exportNumField(c, "m in", "ノド", &s.nums.marginInnerMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginInnerMm = v })
				}
			})
			a.exportNumField(c, "m out", "小口", &s.nums.marginOuterMm, false, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Page.MarginOuterMm = v })
				}
			})
		})
	})
}

func (a *application) exportBodyCardView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	dirLabel := "縦書き"
	if s.layout.Body.WritingMode == export.WritingHorizontal {
		dirLabel = "横書き"
	}
	fontShort := "明朝"
	if s.layout.Body.FontFamily == export.FontNotoSans {
		fontShort = "ゴシック"
	}
	summary := fmt.Sprintf("%s・%s %s%s・%d段", dirLabel, fontShort, formatFloatCompact(s.layout.Body.FontSize), s.layout.Body.FontSizeUnit, s.layout.Body.Columns)

	a.exportAccordionCard(c, s, "body", "本文", summary, func() {
		ui.Text(c, "組み方向").FontSize(12).TextColor(t.TextMuted)
		exportSegmented(c.Key("body dir"), false, []exportSegItem{
			{label: "縦書き", active: s.layout.Body.WritingMode == export.WritingVertical, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.WritingMode = export.WritingVertical })
			}},
			{label: "横書き", active: s.layout.Body.WritingMode == export.WritingHorizontal, onClick: func() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.WritingMode = export.WritingHorizontal })
			}},
		})

		ui.Text(c, "書体").FontSize(12).TextColor(t.TextMuted)
		fontOpts := []string{"源ノ明朝（明朝体）", "源ノ角ゴシック（ゴシック体）"}
		curFont := fontOpts[0]
		if s.layout.Body.FontFamily == export.FontNotoSans {
			curFont = fontOpts[1]
		}
		if ui.Select(c.Key("body font"), &curFont, fontOpts).Label("書体").FillWidth().Height(34).FontSize(13).Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) {
				if curFont == fontOpts[1] {
					l.Body.FontFamily = export.FontNotoSans
				} else {
					l.Body.FontFamily = export.FontNotoSerif
				}
			})
		}

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			a.exportNumField(c, "font sz", "文字サイズ Q", &s.nums.fontSize, false, func(v float64) {
				if v >= 6 {
					a.patchExportLayout(func(l *export.LayoutProfile) {
						l.Body.FontSize = v
						l.Body.FontSizeUnit = "Q"
					})
				}
			})
			a.exportNumField(c, "line h", "行間", &s.nums.lineHeight, false, func(v float64) {
				if v >= 1 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.LineHeight = v })
				}
			})
		})

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, "段組").FontSize(12).TextColor(t.TextMuted)
				exportSegmented(c.Key("body cols"), false, []exportSegItem{
					{label: "1段", active: s.layout.Body.Columns == 1, onClick: func() {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.Columns = 1 })
					}},
					{label: "2段", active: s.layout.Body.Columns == 2, onClick: func() {
						a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.Columns = 2 })
					}},
				})
			})
			a.exportNumField(c, "col gap", "段間 mm", &s.nums.columnGapMm, s.layout.Body.Columns == 1, func(v float64) {
				if v >= 0 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.ColumnGapMm = v })
				}
			})
		})

		captions := s.layout.Body.ShowFigureCaptions()
		if ui.Checkbox(c.Key("fig cap"), &captions, "図版の説明をキャプションとして印字").Changed() {
			val := captions
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Body.FigureCaptions = &val })
		}
	})
}

var headerContentOpts = []struct{ val, short, label string }{
	{"none", "なし", "なし"},
	{"title", "作品名", "作品名"},
	{"chapter", "章タイトル", "現在の章タイトル"},
	{"file", "ファイル名", "現在のファイル名"},
	{"custom", "任意", "任意テキスト"},
}

func (a *application) exportHeaderCardView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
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

	a.exportAccordionCard(c, s, "header", "ヘッダー", summary, func() {
		ui.Text(c, "表示内容").FontSize(12).TextColor(t.TextMuted)
		labels := make([]string, len(headerContentOpts))
		cur := headerContentOpts[0].label
		for i, opt := range headerContentOpts {
			labels[i] = opt.label
			if opt.val == s.layout.Header.Content {
				cur = opt.label
			}
		}
		if ui.Select(c.Key("hdr content"), &cur, labels).Label("ヘッダー表示内容").FillWidth().Height(34).FontSize(13).Changed() {
			for _, opt := range headerContentOpts {
				if opt.label == cur {
					val := opt.val
					a.patchExportLayout(func(l *export.LayoutProfile) {
						l.Header.Content = val
						l.Header.Enabled = val != "none"
					})
					break
				}
			}
		}
		if s.layout.Header.Content == "custom" {
			ui.Text(c, "ヘッダーに表示する文字列").FontSize(12).TextColor(t.TextMuted)
			customText := s.layout.Header.CustomText
			if ui.TextInput(c.Key("hdr custom"), &customText).Label("ヘッダー文字列").
				Placeholder("例：作品タイトル・章の名前など").FillWidth().Height(34).FontSize(13).Changed() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.CustomText = customText })
			}
		}
		hTitle := s.layout.Header.HideOnTitlePage
		if ui.Checkbox(c.Key("hdr hide title"), &hTitle, "章扉では表示しない").Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.HideOnTitlePage = hTitle })
		}
		hFirst := s.layout.Header.HideOnFirstPage
		if ui.Checkbox(c.Key("hdr hide first"), &hFirst, "先頭ページでは表示しない").Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.HideOnFirstPage = hFirst })
		}
		hDiff := s.layout.Header.DifferentOddEven
		if ui.Checkbox(c.Key("hdr odd even"), &hDiff, "奇数・偶数ページで出し分ける").Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Header.DifferentOddEven = hDiff })
		}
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

func (a *application) exportFooterCardView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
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

	a.exportAccordionCard(c, s, "footer", "フッター・ノンブル", summary, func() {
		enabled := s.layout.Footer.Enabled
		if ui.Checkbox(c.Key("ftr en"), &enabled, "フッターを表示する").Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.Enabled = enabled })
		}

		ui.Text(c, "表示内容").FontSize(12).TextColor(t.TextMuted)
		labels := make([]string, len(footerContentOpts))
		cur := footerContentOpts[0].label
		for i, opt := range footerContentOpts {
			labels[i] = opt.label
			if opt.val == s.layout.Footer.Content {
				cur = opt.label
			}
		}
		if ui.Select(c.Key("ftr content"), &cur, labels).Label("フッター表示内容").FillWidth().Height(34).FontSize(13).Changed() {
			for _, opt := range footerContentOpts {
				if opt.label == cur {
					val := opt.val
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.Content = val })
					break
				}
			}
		}
		if s.layout.Footer.Content == "custom" {
			ui.Text(c, "フッターに表示する文字列").FontSize(12).TextColor(t.TextMuted)
			customText := s.layout.Footer.CustomText
			if ui.TextInput(c.Key("ftr custom"), &customText).Label("フッター文字列").
				Placeholder("例：作品タイトル・発行情報など").FillWidth().Height(34).FontSize(13).Changed() {
				a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.CustomText = customText })
			}
		}

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			a.exportNumField(c, "start pg", "開始番号", &s.nums.startPageNumber, false, func(v float64) {
				if v >= 1 {
					a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.StartPageNumber = int(v) })
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, "位置").FontSize(12).TextColor(t.TextMuted)
				posLabels := make([]string, len(pageNumPosOpts))
				curPos := pageNumPosOpts[0].label
				for i, opt := range pageNumPosOpts {
					posLabels[i] = opt.label
					if opt.val == s.layout.Footer.PageNumberPosition {
						curPos = opt.label
					}
				}
				if ui.Select(c.Key("ftr pos"), &curPos, posLabels).Label("ページ番号位置").FillWidth().Height(34).FontSize(13).Changed() {
					for _, opt := range pageNumPosOpts {
						if opt.label == curPos {
							val := opt.val
							a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.PageNumberPosition = val })
							break
						}
					}
				}
			})
		})

		fTitle := s.layout.Footer.HideOnTitlePage
		if ui.Checkbox(c.Key("ftr hide title"), &fTitle, "章扉では表示しない").Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.HideOnTitlePage = fTitle })
		}
		fFirst := s.layout.Footer.HideOnFirstPage
		if ui.Checkbox(c.Key("ftr hide first"), &fFirst, "先頭ページでは表示しない").Changed() {
			a.patchExportLayout(func(l *export.LayoutProfile) { l.Footer.HideOnFirstPage = fFirst })
		}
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

func (a *application) exportFrontMatterCardView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	fm := s.layout.FrontMatter
	summary := exportFrontSummary(fm)

	patchFM := func(mutate func(f *export.FrontMatterLayout)) {
		a.patchExportLayout(func(l *export.LayoutProfile) { mutate(&l.FrontMatter) })
		a.scheduleFrontMatterSave(false, true)
	}

	a.exportAccordionCard(c, s, "frontmatter", "表紙・目次", summary, func() {
		ui.Text(c, "作品名").FontSize(12).TextColor(t.TextMuted)
		if ui.TextInput(c.Key("fm title"), &s.frontTitle).Label("作品名").Placeholder(s.title).FillWidth().Height(34).FontSize(13).Changed() {
			s.markPreviewStale()
			a.scheduleFrontMatterSave(true, false)
		}

		coverEn := fm.Cover.Enabled
		if ui.Checkbox(c.Key("fm cover en"), &coverEn, "表紙を付ける").Changed() {
			patchFM(func(f *export.FrontMatterLayout) { f.Cover.Enabled = coverEn })
		}

		if fm.Cover.Enabled {
			exportSegmented(c.Key("fm cover kind"), false, []exportSegItem{
				{label: "文字", active: fm.Cover.Kind == "text", onClick: func() {
					patchFM(func(f *export.FrontMatterLayout) { f.Cover.Kind = "text" })
				}},
				{label: "画像", active: fm.Cover.Kind == "image", onClick: func() {
					patchFM(func(f *export.FrontMatterLayout) { f.Cover.Kind = "image" })
				}},
			})

			if fm.Cover.Kind == "image" {
				if s.coverBitmap != nil {
					ui.Box(c.Key("cover thumb")).Size(120, 150).Radius(6).Border(1, t.Border).Clip().Children(func() {
						ui.Image(c, s.coverBitmap).Fill().Fit(ui.ScaleDown).Label("表紙画像")
					})
				}
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					pickLabel := "画像を選ぶ…"
					if s.coverImage != nil {
						pickLabel = "画像を差し替える…"
					}
					exportSmallButton(c.Key("cover pick"), pickLabel, s.projectPath == "", func() {
						a.chooseExportCoverImage()
					})
					if s.coverImage != nil {
						exportSmallButton(c.Key("cover clear"), "外す", s.projectPath == "", func() {
							a.clearExportCoverImage()
						})
					}
				})

				overlay := fm.Cover.OverlayText
				if ui.Checkbox(c.Key("fm overlay"), &overlay, "画像の上にタイトルを重ねる").Changed() {
					patchFM(func(f *export.FrontMatterLayout) { f.Cover.OverlayText = overlay })
				}
				if fm.Cover.OverlayText {
					exportSegmented(c.Key("fm color"), false, []exportSegItem{
						{label: "白い文字", active: fm.Cover.TextColor == "light", onClick: func() {
							patchFM(func(f *export.FrontMatterLayout) { f.Cover.TextColor = "light" })
						}},
						{label: "黒い文字", active: fm.Cover.TextColor == "dark", onClick: func() {
							patchFM(func(f *export.FrontMatterLayout) { f.Cover.TextColor = "dark" })
						}},
					})
				}
			}

			if fm.Cover.Kind == "text" || fm.Cover.OverlayText {
				ui.Text(c, "副題").FontSize(12).TextColor(t.TextMuted)
				if ui.TextInput(c.Key("fm sub"), &s.frontSubtitle).Label("副題").FillWidth().Height(34).FontSize(13).Changed() {
					s.markPreviewStale()
					a.scheduleFrontMatterSave(true, false)
				}
				ui.Text(c, "著者名").FontSize(12).TextColor(t.TextMuted)
				if ui.TextInput(c.Key("fm auth"), &s.frontAuthor).Label("著者名").FillWidth().Height(34).FontSize(13).Changed() {
					s.markPreviewStale()
					a.scheduleFrontMatterSave(true, false)
				}
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, "配置").FontSize(12).TextColor(t.TextMuted)
						alignOpts := []string{"天地中央", "やや上寄せ"}
						curAlign := alignOpts[0]
						if fm.Cover.Align == "upper" {
							curAlign = alignOpts[1]
						}
						if ui.Select(c.Key("fm align"), &curAlign, alignOpts).Label("表紙配置").FillWidth().Height(34).FontSize(13).Changed() {
							patchFM(func(f *export.FrontMatterLayout) {
								if curAlign == alignOpts[1] {
									f.Cover.Align = "upper"
								} else {
									f.Cover.Align = "center"
								}
							})
						}
					})
					a.exportNumField(c, "fm scale", "タイトル倍率", &s.nums.titleScale, false, func(v float64) {
						if v >= 1 && v <= 5 {
							patchFM(func(f *export.FrontMatterLayout) { f.Cover.TitleScale = v })
						}
					})
				})
			}
		}

		tocEn := fm.Toc.Enabled
		if ui.Checkbox(c.Key("fm toc en"), &tocEn, "目次を付ける").Changed() {
			patchFM(func(f *export.FrontMatterLayout) { f.Toc.Enabled = tocEn })
		}
		if fm.Toc.Enabled {
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					ui.Text(c, "収録範囲").FontSize(12).TextColor(t.TextMuted)
					dLabels := make([]string, len(tocDepthOpts))
					curDepth := tocDepthOpts[0].label
					for i, opt := range tocDepthOpts {
						dLabels[i] = opt.label
						if opt.val == fm.Toc.Depth {
							curDepth = opt.label
						}
					}
					if ui.Select(c.Key("fm toc depth"), &curDepth, dLabels).Label("目次収録範囲").FillWidth().Height(34).FontSize(13).Changed() {
						for _, opt := range tocDepthOpts {
							if opt.label == curDepth {
								val := opt.val
								patchFM(func(f *export.FrontMatterLayout) { f.Toc.Depth = val })
								break
							}
						}
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					ui.Text(c, "目次見出し").FontSize(12).TextColor(t.TextMuted)
					tocTitle := fm.Toc.Title
					if ui.TextInput(c.Key("fm toc title"), &tocTitle).Label("目次見出し").FillWidth().Height(34).FontSize(13).Changed() {
						patchFM(func(f *export.FrontMatterLayout) { f.Toc.Title = tocTitle })
					}
				})
			})
		}
	})
}

func (a *application) exportSubmissionSettingsView(c *ui.Context, s *exportStudioState, narrow bool) {
	t := c.Theme()
	col := ui.Column(c.Key("export sub settings col")).FillHeight().MinHeight(0).
		Background(t.SurfaceHover.Alpha(.38)).
		BorderColor(t.Border).BorderWidth(0, 0, 0, 1)
	if narrow {
		col.Grow(1).MinWidth(0).BorderWidth(0)
	} else {
		col.Width(340).Shrink(0)
	}
	col.Children(func() {
		ui.Scroll(c.Key("export sub settings scroll")).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(16, 16, 32, 16).Gap(10).Children(func() {
				// Card 1: 記法の変換
				ui.Column(c.Key("sub card notation")).FillWidth().Padding(14).Gap(10).
					Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
					ui.Text(c, "記法の変換").FontSize(14).FontWeight(700).TextColor(t.Text)

					ui.Text(c, "投稿先").FontSize(12).TextColor(t.TextMuted)
					targetLabels := []string{"カクヨム", "小説家になろう", "プレーンテキスト"}
					curTarget := submissionTargetLabel(s.subOpts.Target)
					if ui.Select(c.Key("sub target"), &curTarget, targetLabels).Label("投稿先").FillWidth().Height(34).FontSize(13).Disabled(s.subBusy).Changed() {
						a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
							switch curTarget {
							case "小説家になろう":
								o.Target = export.TargetNarou
							case "プレーンテキスト":
								o.Target = export.TargetPlain
							default:
								o.Target = export.TargetKakuyomu
							}
						})
					}

					ui.Text(c, "見出し").FontSize(12).TextColor(t.TextMuted)
					headingLabels := []string{"記号のみ除去", "各ファイルの先頭見出しを除外", "すべて除外"}
					curHeading := headingLabels[0]
					switch s.subOpts.HeadingMode {
					case export.HeadingRemoveFirst:
						curHeading = headingLabels[1]
					case export.HeadingRemoveAll:
						curHeading = headingLabels[2]
					}
					if ui.Select(c.Key("sub heading"), &curHeading, headingLabels).Label("見出し").FillWidth().Height(34).FontSize(13).Disabled(s.subBusy).Changed() {
						a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
							switch curHeading {
							case headingLabels[1]:
								o.HeadingMode = export.HeadingRemoveFirst
							case headingLabels[2]:
								o.HeadingMode = export.HeadingRemoveAll
							default:
								o.HeadingMode = export.HeadingKeepText
							}
						})
					}

					if s.subOpts.Target == export.TargetNarou {
						ui.Text(c, "なろうの傍点").FontSize(12).TextColor(t.TextMuted)
						emLabels := []string{"1文字ずつルビ化", "解除"}
						curEm := emLabels[0]
						if s.subOpts.NarouEmphasisMode == export.NarouEmphasisPlain {
							curEm = emLabels[1]
						}
						if ui.Select(c.Key("sub narou em"), &curEm, emLabels).Label("なろうの傍点").FillWidth().Height(34).FontSize(13).Disabled(s.subBusy).Changed() {
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
								if curEm == emLabels[1] {
									o.NarouEmphasisMode = export.NarouEmphasisPlain
								} else {
									o.NarouEmphasisMode = export.NarouEmphasisRubyDots
								}
							})
						}
					}
				})

				// Card 2: ファイルの区切り
				ui.Column(c.Key("sub card sep")).FillWidth().Padding(14).Gap(10).
					Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
					ui.Text(c, "ファイルの区切り").FontSize(14).FontWeight(700).TextColor(t.Text)

					ui.Text(c, "ファイル間区切り").FontSize(12).TextColor(t.TextMuted)
					sepLabels := []string{"空行2行", "＊　＊　＊", "任意の文字列"}
					curSep := sepLabels[0]
					switch s.subSepMode {
					case "stars":
						curSep = sepLabels[1]
					case "custom":
						curSep = sepLabels[2]
					}
					if ui.Select(c.Key("sub sep mode"), &curSep, sepLabels).Label("ファイル間区切り").FillWidth().Height(34).FontSize(13).Disabled(s.subBusy).Changed() {
						switch curSep {
						case sepLabels[0]:
							s.subSepMode = "blank"
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) { o.SourceSeparator = exportSepBlank })
						case sepLabels[1]:
							s.subSepMode = "stars"
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) { o.SourceSeparator = exportSepStars })
						default:
							s.subSepMode = "custom"
						}
					}

					if s.subSepMode == "custom" {
						ui.Text(c, "区切りの文字列（改行を含めて入力）").FontSize(12).TextColor(t.TextMuted)
						customSep := s.subOpts.SourceSeparator
						if ui.TextArea(c.Key("sub sep custom"), &customSep).Label("区切りの文字列").
							FillWidth().Height(72).FontSize(13).LineHeight(1.5).Disabled(s.subBusy).Changed() {
							a.updateSubmissionOptions(func(o *export.SubmissionOptions) { o.SourceSeparator = customSep })
						}
					}

					ui.Text(c, "改行コード").FontSize(12).TextColor(t.TextMuted)
					eolLabels := []string{"Windows（CRLF）", "LF"}
					curEOL := eolLabels[0]
					if s.subOpts.LineEnding == export.LineEndingLF {
						curEOL = eolLabels[1]
					}
					if ui.Select(c.Key("sub eol"), &curEOL, eolLabels).Label("改行コード").FillWidth().Height(34).FontSize(13).Disabled(s.subBusy).Changed() {
						a.updateSubmissionOptions(func(o *export.SubmissionOptions) {
							if curEOL == eolLabels[1] {
								o.LineEnding = export.LineEndingLF
							} else {
								o.LineEnding = export.LineEndingCRLF
							}
						})
					}
				})
			})
		})
	})
}

func (a *application) exportProgressOverlayView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	ui.Box(c.Key("export progress overlay")).Absolute().Fill().ZIndex(40).
		Background(ui.Hex("#141412").Alpha(.38)).AlignItems(ui.Center).Justify(ui.Center).Padding(24).Children(func() {
		ui.Column(c.Key("export progress dlg")).FillWidth().MaxWidth(460).Padding(24).Gap(12).
			Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
			ui.Text(c, strings.ToUpper(string(s.activeFormat))+"を書き出しています").
				FontSize(18).FontWeight(700).TextColor(t.Text)
			ui.Text(c, s.progressMessage).FontSize(14).LineHeight(1.6).TextColor(t.TextMuted)
			pct := float32(max(0, min(100, s.progressPercent))) / 100
			ui.Box(c).FillWidth().Height(6).Radius(3).Background(t.SurfaceHover).Clip().Children(func() {
				ui.Box(c).Height(6).Width(412 * pct).Background(t.Text)
			})
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, fmt.Sprintf("%d / %d ページ", s.progressCurrent, s.progressTotal)).FontSize(12).TextColor(t.TextMuted)
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("%d%%", s.progressPercent)).FontSize(12).TextColor(t.TextMuted)
			})
		})
	})
}

func (a *application) exportCompleteOverlayView(c *ui.Context, s *exportStudioState) {
	t := c.Theme()
	comp := s.completed
	includedCount, _ := s.includedStats()
	ui.Box(c.Key("export complete overlay")).Absolute().Fill().ZIndex(40).
		Background(ui.Hex("#141412").Alpha(.38)).AlignItems(ui.Center).Justify(ui.Center).Padding(24).Children(func() {
		ui.Column(c.Key("export complete dlg")).FillWidth().MaxWidth(460).Padding(24).Gap(12).
			Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
			ui.Text(c, strings.ToUpper(string(comp.format))+"を書き出しました").
				FontSize(18).FontWeight(700).TextColor(t.Text)
			ui.Text(c, fmt.Sprintf("%dファイル・全%dページを連結しました。", includedCount, comp.pageCount)).
				FontSize(14).LineHeight(1.6).TextColor(t.TextMuted)
			ui.Text(c, comp.name).FontSize(12).LineHeight(1.5).TextColor(t.TextMuted)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(6, 0, 0, 0).Children(func() {
				exportSmallButton(c.Key("comp close"), "閉じる", false, func() {
					a.closeExportStudio()
					a.focusManuscript()
				})
				exportLineButton(c.Key("comp back"), "書き出し画面に戻る", false, func() {
					s.completed = nil
					if s.previewDocToken != "" {
						s.viewState = "preview-ready"
					} else {
						s.viewState = "no-preview"
					}
				})
				exportPrimarySmallButton(c.Key("comp open"), "保存先を開く", false, func() {
					if a.revealFolder != nil && comp.path != "" {
						a.revealFolder(comp.path)
					}
				})
			})
		})
	})
}

func (a *application) exportNumField(c *ui.Context, key, label string, buf *string, disabled bool, apply func(float64)) {
	t := c.Theme()
	ui.Column(c.Key("nf-" + key)).Grow(1).MinWidth(0).Gap(5).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
		if ui.TextInput(c.Key("nfi-"+key), buf).Label(label).FillWidth().Height(34).FontSize(13).Disabled(disabled).Changed() {
			if v, err := strconv.ParseFloat(strings.TrimSpace(*buf), 64); err == nil {
				apply(v)
			}
		}
	})
}

type exportSegItem struct {
	label   string
	active  bool
	onClick func()
}

func exportSegmented(c *ui.Context, disabled bool, items []exportSegItem) {
	exportSegmentedImpl(c, disabled, false, items)
}

func exportSegmentedFullWidth(c *ui.Context, disabled bool, items []exportSegItem) {
	exportSegmentedImpl(c, disabled, true, items)
}

func exportSegmentedImpl(c *ui.Context, disabled, fullWidth bool, items []exportSegItem) {
	t := c.Theme()
	row := ui.Row(c).Padding(2).Gap(2).Radius(8).Background(t.SurfaceHover).Border(1, t.Border).Shrink(0)
	if fullWidth {
		row.FillWidth()
	}
	row.Children(func() {
		for idx, item := range items {
			it := item
			btn := ui.ButtonBase(c.Key("seg-"+strconv.Itoa(idx))).Role(ui.RoleButton).Label(it.label).
				Height(28).Padding(0, 10).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Disabled(disabled)
			if fullWidth {
				btn.Grow(1).Basis(0)
			}
			ink := t.TextMuted
			if it.active {
				btn.Background(t.Surface).Border(1, t.Border)
				ink = t.Text
			} else if btn.Hovered() {
				ink = t.Text
			}
			btn.Children(func() {
				w := 400
				if it.active {
					w = 600
				}
				ui.Text(c, it.label).FontSize(12).FontWeight(w).TextColor(ink).SingleLine().Role(ui.RoleNone)
			})
			if btn.Clicked() && !disabled {
				it.onClick()
			}
		}
	})
}

func exportPrimaryButton(c *ui.Context, label string, disabled bool, onClick func()) {
	t, p := c.Theme(), studioPalette(c)
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		Height(36).Padding(0, 14).Radius(9).AlignItems(ui.Center).Justify(ui.Center).
		Background(p.accent).Disabled(disabled).Shrink(0)
	if disabled {
		btn.Opacity(.45)
	} else if btn.Hovered() || btn.Pressed() {
		btn.Background(p.accent.Alpha(.88))
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(t.Background).SingleLine().Role(ui.RoleNone)
	})
	if btn.Clicked() && !disabled {
		onClick()
	}
}

func exportPrimarySmallButton(c *ui.Context, label string, disabled bool, onClick func()) {
	t, p := c.Theme(), studioPalette(c)
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		Height(32).Padding(0, 12).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
		Background(p.accent).Disabled(disabled).Shrink(0)
	if disabled {
		btn.Opacity(.45)
	} else if btn.Hovered() || btn.Pressed() {
		btn.Background(p.accent.Alpha(.88))
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(t.Background).SingleLine().Role(ui.RoleNone)
	})
	if btn.Clicked() && !disabled {
		onClick()
	}
}

func exportLineButton(c *ui.Context, label string, disabled bool, onClick func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		Height(36).Padding(0, 12).Radius(9).AlignItems(ui.Center).Justify(ui.Center).
		Background(t.Surface).Border(1, t.Border).Disabled(disabled).Shrink(0)
	if disabled {
		btn.Opacity(.45)
	} else if btn.Hovered() || btn.Pressed() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
	})
	if btn.Clicked() && !disabled {
		onClick()
	}
}

func exportSmallButton(c *ui.Context, label string, disabled bool, onClick func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		Height(28).Padding(0, 10).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
		Background(t.Surface).Border(1, t.Border).Disabled(disabled).Shrink(0)
	if disabled {
		btn.Opacity(.45)
	} else if btn.Hovered() || btn.Pressed() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
	})
	if btn.Clicked() && !disabled {
		onClick()
	}
}

func exportTinyIconButton(c *ui.Context, glyph, label string, disabled bool, onClick func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(label).
		Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
		Border(1, t.Border).Background(t.Surface).Disabled(disabled).Shrink(0)
	if disabled {
		btn.Opacity(.35)
	} else if btn.Hovered() || btn.Pressed() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, glyph).FontSize(9).TextColor(t.TextMuted).Role(ui.RoleNone)
	})
	if btn.Clicked() && !disabled {
		onClick()
	}
}
