package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// renderImportExportModal 绘制连接配置 JSON 导入与导出弹窗。
func (app *Application) renderImportExportModal(c *ui.Context, pal Palette) {
	ui.Modal(c, &app.ShowImportExportModal, func() {
		dialogSurface(c, pal, 660, 600).Children(func() {
			dialogHeader(c, pal, "连接配置导入与导出", "通过 JSON 备份或合并连接配置。", func() {
				app.ShowImportExportModal = false
			})

			ui.Scroll(c).Key("import-export-body").FillWidth().Grow(1).MinHeight(120).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					ui.Text(c, "导入按连接 ID 合并；同 ID 的连接会被新配置覆盖。导出的 JSON 包含 Redis、SSH 凭据及 TLS 配置，请妥善保管。").
						FontSize(12).
						TextColor(pal.TextSecondary).
						MaxLines(3)

					ui.Field(c, "JSON 配置", func() {
						ui.TextArea(c, &app.ImportExportText).
							Height(300).
							FillWidth().
							Font("Consolas")
					}).FillWidth()
				})
			})

			dialogFeedback(c, pal, app.ImportExportMsg, app.ImportExportError)
			ui.Divider(c)
			ui.Row(c).FillWidth().Shrink(0).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					if actionButton(c, "复制 JSON").Clicked() {
						c.WriteClipboard(app.ImportExportText)
						app.ImportExportError = false
						app.ImportExportMsg = "已复制连接配置 JSON；剪贴板内容可能包含凭据。"
					}
					if actionButton(c, "粘贴 JSON").Clicked() {
						clip := c.ReadClipboard()
						if strings.TrimSpace(clip) != "" {
							app.ImportExportText = clip
							app.ImportExportError = false
							app.ImportExportMsg = "已读取剪贴板文本，请检查内容后导入。"
						}
					}
				})

				ui.Row(c).Gap(8).Children(func() {
					if actionButton(c, "关闭").Disabled(app.ImportExportBusy).Clicked() {
						app.ShowImportExportModal = false
					}
					if primaryActionButton(c, "导入并合并").Disabled(app.ImportExportBusy).Clicked() {
						app.importConnectionsJSON()
					}
				})
			})
		})
	})
}

// importConnectionsJSON 校验并合并连接配置；持久化失败时还原内存列表。
func (app *Application) importConnectionsJSON() {
	if app.ImportExportBusy {
		app.ImportExportError = true
		app.ImportExportMsg = "已有导入操作正在进行。"
		return
	}
	app.ImportExportBusy = true
	app.ImportExportError = false
	app.ImportExportMsg = ""
	defer func() { app.ImportExportBusy = false }()

	var imported []model.ConnectionConfig
	if err := json.Unmarshal([]byte(app.ImportExportText), &imported); err != nil {
		app.ImportExportError = true
		app.ImportExportMsg = "JSON 格式无效：" + err.Error()
		return
	}
	if app.Store == nil {
		app.ImportExportError = true
		app.ImportExportMsg = "导入失败：本地配置存储不可用。"
		return
	}

	previous := append([]model.ConnectionConfig(nil), app.Store.Config.Connections...)
	count, err := app.Store.ImportConnectionsJSON(app.ImportExportText)
	if err != nil {
		app.Store.Config.Connections = previous
		app.ImportExportError = true
		app.ImportExportMsg = "导入失败，未保存配置：" + err.Error()
		return
	}

	for _, conn := range app.Store.Config.Connections {
		app.ensureRuntime(conn.ID)
	}
	app.ImportExportMsg = fmt.Sprintf("已导入并合并 %d 个连接。", count)
	app.SetStatus("已成功导入 %d 个连接配置", count)
}

// renderBatchDeleteModal 绘制按模式扫描并确认删除当前预览批次的弹窗。
func (app *Application) renderBatchDeleteModal(c *ui.Context, pal Palette) {
	if ui.Modal(c, &app.ShowBatchDeleteModal, func() {
		dialogSurface(c, pal, 660, 600).Children(func() {
			dialogHeader(c, pal, "批量删除 Keys", "核对连接、数据库和键名预览后，确认删除本次列出的键。", func() {
				app.closeBatchDeleteModal()
			})

			ui.Scroll(c).Key("batch-delete-body").FillWidth().Grow(1).MinHeight(120).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					connName, db, connected := app.batchDeleteScope()
					dbText := "未知"
					if db >= 0 {
						dbText = strconv.Itoa(db)
					}
					if !connected {
						connName += "（离线）"
					}
					scope := fmt.Sprintf("连接：%s    DB：%s", connName, dbText)
					ui.Text(c, scope).FontSize(12).Bold().TextColor(pal.TextPrimary).MaxLines(2).Tooltip(scope)

					ui.Field(c, "匹配模式", func() {
						if ui.TextInput(c, &app.BatchDeletePattern).
							Placeholder("例如 cache:* 或 session:*").
							Disabled(app.BatchDeleteBusy).
							FillWidth().Changed() {
							app.invalidateBatchDeletePreview()
						}
					}).FillWidth()

					if actionButton(c, batchPreviewButtonLabel(app.BatchDeletePreviewBusy)).
						Disabled(app.BatchDeleteBusy || app.BatchDeletePreviewBusy).
						Clicked() {
						app.previewBatchDeleteKeysAsync()
					}

					if app.BatchDeletePreviewBusy {
						ui.Text(c, "正在预览本次 SCAN 批次…").FontSize(12).TextColor(pal.TextSecondary)
					} else if app.BatchDeletePreviewPartial {
						ui.Text(c, "仅预览本批次，可删除这些键，非全部匹配。").
							FontSize(12).
							Bold().
							TextColor(pal.Warning)
					} else if len(app.BatchDeletePreview) > 0 {
						ui.Text(c, fmt.Sprintf("本次 SCAN 返回游标为 0；当前预览包含 %d 个键。", len(app.BatchDeletePreview))).
							FontSize(12).
							TextColor(pal.TextSecondary)
					} else {
						ui.Text(c, "扫描一次 SCAN 批次，结果会列在下方供核对。未显示的匹配键不会被本次操作删除。").
							FontSize(12).
							TextColor(pal.TextSecondary).
							MaxLines(2)
					}

					previewText := strings.Join(app.BatchDeletePreview, "\n")
					ui.Field(c, fmt.Sprintf("当前预览（%d 个键）", len(app.BatchDeletePreview)), func() {
						ui.TextArea(c, &previewText).
							Height(180).
							FillWidth().
							ReadOnly(true).
							Font("Consolas")
					}).FillWidth()

				})
			})
			ui.Checkbox(c, &app.BatchDeleteConfirmed, "我已核对上述键名，并确认删除当前预览列出的键（不可撤销）").
				FillWidth().Height(32).Shrink(0).
				Disabled(app.BatchDeleteBusy || !app.batchPreviewValid())

			feedback := app.BatchDeleteError
			if feedback == "" {
				feedback = app.batchDeleteBlockedMessage()
			}
			dialogFeedback(c, pal, feedback, app.BatchDeleteError != "")
			ui.Divider(c)
			ui.Row(c).FillWidth().Height(34).Shrink(0).Justify(ui.End).AlignItems(ui.Center).Gap(8).Children(func() {
				if actionButton(c, "取消").Disabled(app.BatchDeleteBusy).Clicked() {
					app.closeBatchDeleteModal()
				}
				label := fmt.Sprintf("删除当前预览的 %d 个键", len(app.BatchDeletePreview))
				if app.BatchDeleteBusy {
					label = "正在删除…"
				}
				if primaryActionButton(c, label).
					Width(max(230, 205+float32(len(strconv.Itoa(len(app.BatchDeletePreview))))*8)).
					Background(pal.Danger).
					Disabled(!app.batchDeleteCanExecute()).
					Clicked() {
					app.executeBatchDeleteAsync()
				}
			})
		})
	}).Dismissed() {
		if app.BatchDeleteBusy {
			app.ShowBatchDeleteModal = true
			app.BatchDeleteError = "删除正在进行，请等待操作完成。"
		} else {
			app.invalidateBatchDeletePreview()
		}
	}
}

// batchDeleteScope 返回弹窗当前目标连接及会话中的 DB 编号。
func (app *Application) batchDeleteScope() (string, int, bool) {
	name := app.BatchDeleteConnID
	if cfg, ok := app.findConnectionConfig(app.BatchDeleteConnID); ok && cfg.Name != "" {
		name = cfg.Name
	}
	db := -1
	rt, ok := app.Runtimes[app.BatchDeleteConnID]
	if ok && rt.Client != nil {
		db = rt.Client.CurrentDB
	}
	return name, db, ok && rt.Connected && rt.Client != nil
}

// batchPreviewButtonLabel 保持忙碌状态下按钮宽度和操作含义稳定。
func batchPreviewButtonLabel(busy bool) string {
	if busy {
		return "扫描中…"
	}
	return "扫描一次并预览"
}

// batchDeleteCanExecute 汇总删除操作的确认、预览和连接安全条件。
func (app *Application) batchDeleteCanExecute() bool {
	return !app.BatchDeleteBusy &&
		!app.BatchDeletePreviewBusy &&
		app.BatchDeleteConfirmed &&
		app.batchPreviewValid() &&
		app.batchDeleteBlockedMessage() == ""
}

// batchDeleteBlockedMessage 提供当前不能删除的明确原因。
func (app *Application) batchDeleteBlockedMessage() string {
	if !app.ShowBatchDeleteModal {
		return ""
	}
	if app.BatchDeleteBusy {
		return "正在删除已捕获的键，请等待操作完成。"
	}
	if app.BatchDeletePreviewBusy {
		return "正在扫描预览，请等待本次扫描完成。"
	}
	if len(app.BatchDeletePreview) == 0 {
		return ""
	}
	if !app.batchPreviewValid() {
		return "预览范围已变化或失效，请重新扫描后核对键名。"
	}
	if _, ok := app.findConnectionConfig(app.BatchDeleteConnID); !ok {
		return "目标连接配置已不存在，无法删除。"
	}
	cfg, _ := app.findConnectionConfig(app.BatchDeleteConnID)
	if cfg.ReadOnly || app.BatchDeletePreviewClient.Config.ReadOnly {
		return "目标连接处于只读模式，无法删除。"
	}
	rt, ok := app.Runtimes[app.BatchDeleteConnID]
	if !ok || !rt.Connected || rt.Client == nil {
		return "目标连接已离线，无法删除。"
	}
	if rt.Connecting {
		return "目标连接正在连接、扫描或切换数据库，请完成后重新预览。"
	}
	if !app.BatchDeleteConfirmed {
		return "确认框勾选后，才能删除当前预览列出的键。"
	}
	return ""
}

// invalidateBatchDeletePreview 使正在进行的旧模式扫描结果不能再被使用。
func (app *Application) invalidateBatchDeletePreview() {
	app.BatchDeleteGeneration++
	app.BatchDeletePreviewBusy = false
	app.BatchDeletePreview = nil
	app.BatchDeletePreviewConnID = ""
	app.BatchDeletePreviewDB = -1
	app.BatchDeletePreviewPattern = ""
	app.BatchDeletePreviewClient = nil
	app.BatchDeletePreviewPartial = false
	app.BatchDeleteConfirmed = false
	app.BatchDeleteError = ""
}

// closeBatchDeleteModal 关闭弹窗并使未完成的预览扫描失效。
func (app *Application) closeBatchDeleteModal() {
	if app.BatchDeleteBusy {
		app.BatchDeleteError = "删除正在进行，请等待完成后再关闭。"
		return
	}
	app.ShowBatchDeleteModal = false
	app.invalidateBatchDeletePreview()
}

// previewBatchDeleteKeysAsync 执行一次 SCAN COUNT 2000 以预览当前批次。
func (app *Application) previewBatchDeleteKeysAsync() {
	if app.BatchDeleteBusy || app.BatchDeletePreviewBusy {
		app.BatchDeleteError = "已有批量删除或预览操作正在进行。"
		return
	}
	app.BatchDeleteGeneration++
	app.BatchDeletePreview = nil
	app.BatchDeletePreviewConnID = ""
	app.BatchDeletePreviewDB = -1
	app.BatchDeletePreviewPattern = ""
	app.BatchDeletePreviewClient = nil
	app.BatchDeletePreviewPartial = false
	app.BatchDeleteConfirmed = false
	app.BatchDeleteError = ""

	connID := app.BatchDeleteConnID
	pattern := strings.TrimSpace(app.BatchDeletePattern)
	if pattern == "" {
		app.BatchDeleteError = "请输入 Redis 匹配模式后再扫描。"
		return
	}
	if _, ok := app.findConnectionConfig(connID); !ok {
		app.BatchDeleteError = "目标连接配置不存在。"
		return
	}
	rt, ok := app.Runtimes[connID]
	if !ok || !rt.Connected || rt.Client == nil {
		app.BatchDeleteError = "目标连接已离线，无法预览。"
		return
	}
	if rt.Connecting {
		app.BatchDeleteError = "目标连接正在连接、扫描或切换数据库，请完成后重试。"
		return
	}
	client := rt.Client
	db := client.CurrentDB
	generation := app.BatchDeleteGeneration
	app.BatchDeletePreviewBusy = true

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		keys, nextCursor, err := client.ScanKeys(ctx, pattern, false, 0, 2000)
		app.RunUI(func() {
			if generation != app.BatchDeleteGeneration {
				return
			}
			app.BatchDeletePreviewBusy = false
			if !app.ShowBatchDeleteModal {
				return
			}
			if err != nil {
				app.BatchDeleteError = "预览扫描失败：" + err.Error()
				return
			}
			current, ok := app.Runtimes[connID]
			if !ok || !current.Connected || current.Connecting || current.Client != client || client.CurrentDB != db ||
				app.BatchDeleteConnID != connID || strings.TrimSpace(app.BatchDeletePattern) != pattern {
				app.BatchDeleteError = "预览期间连接、数据库或匹配模式发生变化，请重新扫描。"
				return
			}

			app.BatchDeletePreview = append([]string(nil), keys...)
			app.BatchDeletePreviewConnID = connID
			app.BatchDeletePreviewDB = db
			app.BatchDeletePreviewPattern = pattern
			app.BatchDeletePreviewClient = client
			app.BatchDeletePreviewPartial = nextCursor != 0
		})
	}()
}

// executeBatchDeleteAsync 只删除确认时捕获的当前预览键名快照。
func (app *Application) executeBatchDeleteAsync() {
	if app.BatchDeleteBusy || app.BatchDeletePreviewBusy {
		app.BatchDeleteError = "已有批量删除或预览操作正在进行。"
		return
	}
	if !app.batchPreviewValid() {
		app.BatchDeleteConfirmed = false
		app.BatchDeleteError = "预览范围已变化或失效，请重新扫描后核对键名。"
		return
	}
	if message := app.batchDeleteBlockedMessage(); message != "" {
		app.BatchDeleteError = message
		return
	}
	if !app.BatchDeleteConfirmed {
		app.BatchDeleteError = "请先勾选不可撤销删除确认框。"
		return
	}

	client := app.BatchDeletePreviewClient
	connID := app.BatchDeletePreviewConnID
	keys := append([]string(nil), app.BatchDeletePreview...)
	generation := app.BatchDeleteGeneration
	app.BatchDeleteBusy = true
	app.BatchDeleteError = ""

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		deletedCount, err := client.DeleteKeys(ctx, keys...)
		app.RunUI(func() {
			if generation != app.BatchDeleteGeneration {
				return
			}
			app.BatchDeleteBusy = false
			if !app.ShowBatchDeleteModal {
				return
			}
			if err != nil {
				app.BatchDeleteConfirmed = false
				app.BatchDeleteError = "批量删除失败：" + err.Error()
				return
			}
			app.closeBatchDeleteModal()
			app.ScanKeysAsync(connID, true, false)
			app.SetStatus("成功批量删除 %d 个 Key", deletedCount)
		})
	}()
}
