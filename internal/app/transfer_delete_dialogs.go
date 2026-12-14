package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// renderImportExportModal 绘制连接配置 JSON 导入与导出弹窗。
func (app *Application) renderImportExportModal() {
	c := ui.Current()
	ui.Dialog(app.ShowImportExportModal, func(panel ui.Element) {
		dialogSurface(panel, 660, 600)
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			if !app.ImportExportBusy.Peek() {
				app.ShowImportExportModal.Set(false)
			}
		})

		dialogHeader("连接配置导入与导出", "通过 JSON 备份或合并连接配置。", func() {
			if !app.ImportExportBusy.Peek() {
				app.ShowImportExportModal.Set(false)
			}
		})

		ui.ScrollView().Key("import-export-body").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(120)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Text("导入按连接 ID 合并；同 ID 的连接会被新配置覆盖。导出的 JSON 包含 Redis、SSH 凭据及 TLS 配置，请妥善保管。").
					Style(s.FontSize(12), s.TextColor(colTextSecondary), s.MaxLines(3))

				ui.Field("JSON 配置", func() {
					ui.TextArea(app.ImportExportText).
						Style(s.Height(300), s.Width(s.Fill), s.Font("Consolas"))
				}).Style(s.Width(s.Fill))
			})
		})

		dialogFeedback(app.ImportExportMsg.Get, app.ImportExportError.Get)
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				actionButton("复制 JSON").OnClick(func() {
					c.WriteClipboard(app.ImportExportText.Peek())
					app.ImportExportError.Set(false)
					app.ImportExportMsg.Set("已复制连接配置 JSON；剪贴板内容可能包含凭据。")
				})
				actionButton("粘贴 JSON").OnClick(func() {
					clip := c.Clipboard().Text()
					if strings.TrimSpace(clip) != "" {
						app.ImportExportText.Set(clip)
						app.ImportExportError.Set(false)
						app.ImportExportMsg.Set("已读取剪贴板文本，请检查内容后导入。")
					}
				})
			})

			ui.Row().Style(s.Gap(8)).Children(func() {
				actionButton("关闭").Disabled(app.ImportExportBusy.Get).OnClick(func() {
					app.ShowImportExportModal.Set(false)
				})
				primaryActionButton("导入并合并").Disabled(app.ImportExportBusy.Get).OnClick(func() {
					app.importConnectionsJSON()
				})
			})
		})
	})
}

// importConnectionsJSON 校验并合并连接配置；持久化失败时还原内存列表。
func (app *Application) importConnectionsJSON() {
	if app.ImportExportBusy.Peek() {
		app.ImportExportError.Set(true)
		app.ImportExportMsg.Set("已有导入操作正在进行。")
		return
	}
	app.ImportExportBusy.Set(true)
	app.ImportExportError.Set(false)
	app.ImportExportMsg.Set("")
	defer func() { app.ImportExportBusy.Set(false) }()

	rawText := app.ImportExportText.Peek()
	var imported []model.ConnectionConfig
	if err := json.Unmarshal([]byte(rawText), &imported); err != nil {
		app.ImportExportError.Set(true)
		app.ImportExportMsg.Set("JSON 格式无效：" + err.Error())
		return
	}
	if app.Store == nil {
		app.ImportExportError.Set(true)
		app.ImportExportMsg.Set("导入失败：本地配置存储不可用。")
		return
	}

	previous := append([]model.ConnectionConfig(nil), app.Store.Config.Connections...)
	count, err := app.Store.ImportConnectionsJSON(rawText)
	if err != nil {
		app.Store.Config.Connections = previous
		app.ImportExportError.Set(true)
		app.ImportExportMsg.Set("导入失败，未保存配置：" + err.Error())
		return
	}

	for _, conn := range app.Store.Config.Connections {
		app.ensureRuntime(conn.ID)
	}
	app.syncConnections()
	app.ImportExportMsg.Set(fmt.Sprintf("已导入并合并 %d 个连接。", count))
	app.SetStatus("已成功导入 %d 个连接配置", count)
}

// renderBatchDeleteModal 绘制按模式扫描并确认删除当前预览批次的弹窗。
func (app *Application) renderBatchDeleteModal() {
	// 遮罩点击或外部关闭弹窗时，若正在删除则保留弹窗，否则使旧预览失效
	ui.Watch(app.ShowBatchDeleteModal.Get, func(open, prev bool) {
		if prev && !open {
			if app.BatchDeleteBusy.Peek() {
				app.ShowBatchDeleteModal.Set(true)
				app.BatchDeleteError.Set("删除正在进行，请等待操作完成。")
			} else {
				app.invalidateBatchDeletePreview()
			}
		}
	})

	ui.Dialog(app.ShowBatchDeleteModal, func(panel ui.Element) {
		dialogSurface(panel, 660, 600)
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			if app.BatchDeleteBusy.Peek() {
				app.BatchDeleteError.Set("删除正在进行，请等待操作完成。")
				return
			}
			app.closeBatchDeleteModal()
		})

		dialogHeader("批量删除 Keys", "核对连接、数据库和键名预览后，确认删除本次列出的键。", app.closeBatchDeleteModal)

		ui.ScrollView().Key("batch-delete-body").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(120)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				scopeFn := func() string {
					connName, db, connected := app.batchDeleteScope()
					dbText := "未知"
					if db >= 0 {
						dbText = strconv.Itoa(db)
					}
					if !connected {
						connName += "（离线）"
					}
					return fmt.Sprintf("连接：%s    DB：%s", connName, dbText)
				}
				ui.Text(scopeFn).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.MaxLines(2)).Tooltip(scopeFn)

				ui.Field("匹配模式", func() {
					ui.TextInput(app.BatchDeletePattern).
						Placeholder("例如 cache:* 或 session:*").
						Disabled(app.BatchDeleteBusy.Get).
						OnChange(func() {
							app.invalidateBatchDeletePreview()
						}).
						Style(s.Width(s.Fill))
				}).Style(s.Width(s.Fill))

				dynamicActionButton(func() string {
					return batchPreviewButtonLabel(app.BatchDeletePreviewBusy.Get())
				}).
					Disabled(func() bool {
						return app.BatchDeleteBusy.Get() || app.BatchDeletePreviewBusy.Get()
					}).
					OnClick(func() {
						app.previewBatchDeleteKeysAsync()
					})

				type batchStatusKey struct {
					busy    bool
					partial bool
					count   int
				}
				ui.DynamicOn(func() batchStatusKey {
					return batchStatusKey{
						busy:    app.BatchDeletePreviewBusy.Get(),
						partial: app.BatchDeletePreviewPartial.Get(),
						count:   len(app.BatchDeletePreview.Get()),
					}
				}, func(st batchStatusKey) {
					switch {
					case st.busy:
						ui.Text("正在预览本次 SCAN 批次…").Style(styleLabelMuted)
					case st.partial:
						ui.Text("仅预览本批次，可删除这些键，非全部匹配。").
							Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colWarning))
					case st.count > 0:
						ui.Textf("本次 SCAN 返回游标为 0；当前预览包含 %d 个键。", st.count).
							Style(styleLabelMuted)
					default:
						ui.Text("扫描一次 SCAN 批次，结果会列在下方供核对。未显示的匹配键不会被本次操作删除。").
							Style(s.FontSize(12), s.TextColor(colTextSecondary), s.MaxLines(2))
					}
				})

				previewTextSig := ui.NewSignal("")
				ui.Watch(func() string {
					return strings.Join(app.BatchDeletePreview.Get(), "\n")
				}, func(v, _ string) {
					previewTextSig.Set(v)
				})
				ui.DynamicOn(func() int {
					return len(app.BatchDeletePreview.Get())
				}, func(n int) {
					ui.Field(fmt.Sprintf("当前预览（%d 个键）", n), func() {
						ui.TextArea(previewTextSig).
							ReadOnly(true).
							Style(s.Height(180), s.Width(s.Fill), s.Font("Consolas"))
					}).Style(s.Width(s.Fill))
				})
			})
		})

		ui.Checkbox(app.BatchDeleteConfirmed, "我已核对上述键名，并确认删除当前预览列出的键（不可撤销）").
			Disabled(func() bool {
				return app.BatchDeleteBusy.Get() || !app.batchPreviewValid()
			}).
			Style(s.Width(s.Fill), s.Height(32), s.NoShrink(true))

		feedbackFn := func() string {
			if msg := app.BatchDeleteError.Get(); msg != "" {
				return msg
			}
			return app.batchDeleteBlockedMessage()
		}
		isErrorFn := func() bool {
			return app.BatchDeleteError.Get() != ""
		}
		dialogFeedback(feedbackFn, isErrorFn)
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
			actionButton("取消").Disabled(app.BatchDeleteBusy.Get).OnClick(func() {
				app.closeBatchDeleteModal()
			})
			dynamicPrimaryActionButton(func() string {
				if app.BatchDeleteBusy.Get() {
					return "正在删除…"
				}
				return fmt.Sprintf("删除当前预览的 %d 个键", len(app.BatchDeletePreview.Get()))
			}).
				Style(
					s.Width(func() float32 {
						n := len(app.BatchDeletePreview.Get())
						return max(230, 205+float32(len(strconv.Itoa(n)))*8)
					}),
					s.Background(colDanger),
				).
				Disabled(func() bool {
					return !app.batchDeleteCanExecute()
				}).
				OnClick(func() {
					app.executeBatchDeleteAsync()
				})
		})
	})
}

// batchDeleteScope 返回弹窗当前目标连接及会话中的 DB 编号。
func (app *Application) batchDeleteScope() (string, int, bool) {
	connID := app.BatchDeleteConnID.Get()
	_ = app.ConnectionsVersion.Get()
	name := connID
	if cfg, ok := app.findConnectionConfig(connID); ok && cfg.Name != "" {
		name = cfg.Name
	}
	db := -1
	rt, ok := app.Runtimes[connID]
	connected := ok && rt.Connected.Get() && rt.Client != nil
	if ok && rt.Client != nil {
		db = rt.Client.CurrentDB
	}
	return name, db, connected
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
	return !app.BatchDeleteBusy.Get() &&
		!app.BatchDeletePreviewBusy.Get() &&
		app.BatchDeleteConfirmed.Get() &&
		app.batchPreviewValid() &&
		app.batchDeleteBlockedMessage() == ""
}

// batchDeleteBlockedMessage 提供当前不能删除的明确原因。
func (app *Application) batchDeleteBlockedMessage() string {
	if !app.ShowBatchDeleteModal.Get() {
		return ""
	}
	if app.BatchDeleteBusy.Get() {
		return "正在删除已捕获的键，请等待操作完成。"
	}
	if app.BatchDeletePreviewBusy.Get() {
		return "正在扫描预览，请等待本次扫描完成。"
	}
	if len(app.BatchDeletePreview.Get()) == 0 {
		return ""
	}
	if !app.batchPreviewValid() {
		return "预览范围已变化或失效，请重新扫描后核对键名。"
	}
	connID := app.BatchDeleteConnID.Get()
	_ = app.ConnectionsVersion.Get()
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return "目标连接配置已不存在，无法删除。"
	}
	if cfg.ReadOnly || app.BatchDeletePreviewClient.Config.ReadOnly {
		return "目标连接处于只读模式，无法删除。"
	}
	rt, ok := app.Runtimes[connID]
	if !ok || !rt.Connected.Get() || rt.Client == nil {
		return "目标连接已离线，无法删除。"
	}
	if rt.Connecting.Get() {
		return "目标连接正在连接、扫描或切换数据库，请完成后重新预览。"
	}
	if !app.BatchDeleteConfirmed.Get() {
		return "确认框勾选后，才能删除当前预览列出的键。"
	}
	return ""
}

// invalidateBatchDeletePreview 使正在进行的旧模式扫描结果不能再被使用。
func (app *Application) invalidateBatchDeletePreview() {
	app.BatchDeleteGeneration++
	app.BatchDeletePreviewBusy.Set(false)
	app.BatchDeletePreview.Set(nil)
	app.BatchDeletePreviewConnID = ""
	app.BatchDeletePreviewDB = -1
	app.BatchDeletePreviewPattern = ""
	app.BatchDeletePreviewClient = nil
	app.BatchDeletePreviewPartial.Set(false)
	app.BatchDeleteConfirmed.Set(false)
	app.BatchDeleteError.Set("")
}

// closeBatchDeleteModal 关闭弹窗并使未完成的预览扫描失效。
func (app *Application) closeBatchDeleteModal() {
	if app.BatchDeleteBusy.Peek() {
		app.BatchDeleteError.Set("删除正在进行，请等待完成后再关闭。")
		return
	}
	app.ShowBatchDeleteModal.Set(false)
	app.invalidateBatchDeletePreview()
}

// previewBatchDeleteKeysAsync 执行一次 SCAN COUNT 2000 以预览当前批次。
func (app *Application) previewBatchDeleteKeysAsync() {
	if app.BatchDeleteBusy.Peek() || app.BatchDeletePreviewBusy.Peek() {
		app.BatchDeleteError.Set("已有批量删除或预览操作正在进行。")
		return
	}
	app.BatchDeleteGeneration++
	app.BatchDeletePreview.Set(nil)
	app.BatchDeletePreviewConnID = ""
	app.BatchDeletePreviewDB = -1
	app.BatchDeletePreviewPattern = ""
	app.BatchDeletePreviewClient = nil
	app.BatchDeletePreviewPartial.Set(false)
	app.BatchDeleteConfirmed.Set(false)
	app.BatchDeleteError.Set("")

	connID := app.BatchDeleteConnID.Peek()
	pattern := strings.TrimSpace(app.BatchDeletePattern.Peek())
	if pattern == "" {
		app.BatchDeleteError.Set("请输入 Redis 匹配模式后再扫描。")
		return
	}
	if _, ok := app.findConnectionConfig(connID); !ok {
		app.BatchDeleteError.Set("目标连接配置不存在。")
		return
	}
	rt, ok := app.Runtimes[connID]
	if !ok || !rt.Connected.Peek() || rt.Client == nil {
		app.BatchDeleteError.Set("目标连接已离线，无法预览。")
		return
	}
	if rt.Connecting.Peek() {
		app.BatchDeleteError.Set("目标连接正在连接、扫描或切换数据库，请完成后重试。")
		return
	}
	client := rt.Client
	db := client.CurrentDB
	generation := app.BatchDeleteGeneration
	app.BatchDeletePreviewBusy.Set(true)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		keys, nextCursor, err := client.ScanKeys(ctx, pattern, false, 0, 2000)
		app.RunUI(func() {
			if generation != app.BatchDeleteGeneration {
				return
			}
			app.BatchDeletePreviewBusy.Set(false)
			if !app.ShowBatchDeleteModal.Peek() {
				return
			}
			if err != nil {
				app.BatchDeleteError.Set("预览扫描失败：" + err.Error())
				return
			}
			current, ok := app.Runtimes[connID]
			if !ok || !current.Connected.Peek() || current.Connecting.Peek() || current.Client != client || client.CurrentDB != db ||
				app.BatchDeleteConnID.Peek() != connID || strings.TrimSpace(app.BatchDeletePattern.Peek()) != pattern {
				app.BatchDeleteError.Set("预览期间连接、数据库或匹配模式发生变化，请重新扫描。")
				return
			}

			app.BatchDeletePreview.Set(append([]string(nil), keys...))
			app.BatchDeletePreviewConnID = connID
			app.BatchDeletePreviewDB = db
			app.BatchDeletePreviewPattern = pattern
			app.BatchDeletePreviewClient = client
			app.BatchDeletePreviewPartial.Set(nextCursor != 0)
		})
	}()
}

// executeBatchDeleteAsync 只删除确认时捕获的当前预览键名快照。
func (app *Application) executeBatchDeleteAsync() {
	if app.BatchDeleteBusy.Peek() || app.BatchDeletePreviewBusy.Peek() {
		app.BatchDeleteError.Set("已有批量删除或预览操作正在进行。")
		return
	}
	if !app.batchPreviewValid() {
		app.BatchDeleteConfirmed.Set(false)
		app.BatchDeleteError.Set("预览范围已变化或失效，请重新扫描后核对键名。")
		return
	}
	if message := app.batchDeleteBlockedMessage(); message != "" {
		app.BatchDeleteError.Set(message)
		return
	}
	if !app.BatchDeleteConfirmed.Peek() {
		app.BatchDeleteError.Set("请先勾选不可撤销删除确认框。")
		return
	}

	client := app.BatchDeletePreviewClient
	connID := app.BatchDeletePreviewConnID
	keys := append([]string(nil), app.BatchDeletePreview.Peek()...)
	generation := app.BatchDeleteGeneration
	app.BatchDeleteBusy.Set(true)
	app.BatchDeleteError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		deletedCount, err := client.DeleteKeys(ctx, keys...)
		app.RunUI(func() {
			if generation != app.BatchDeleteGeneration {
				return
			}
			app.BatchDeleteBusy.Set(false)
			if !app.ShowBatchDeleteModal.Peek() {
				return
			}
			if err != nil {
				app.BatchDeleteConfirmed.Set(false)
				app.BatchDeleteError.Set("批量删除失败：" + err.Error())
				return
			}
			app.closeBatchDeleteModal()
			app.ScanKeysAsync(connID, true, false)
			app.SetStatus("成功批量删除 %d 个 Key", deletedCount)
		})
	}()
}

// renderSingleDeleteModal 绘制单个 Key 的删除确认弹窗，防止误删。
func (app *Application) renderSingleDeleteModal() {
	ui.Watch(app.ShowSingleDeleteModal.Get, func(open, prev bool) {
		if prev && !open {
			if app.SingleDeleteBusy.Peek() {
				app.ShowSingleDeleteModal.Set(true)
				app.SingleDeleteError.Set("删除正在进行，请等待操作完成。")
			} else {
				app.closeSingleDeleteModal()
			}
		}
	})

	ui.Dialog(app.ShowSingleDeleteModal, func(panel ui.Element) {
		dialogSurface(panel, 500, 300)
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			if app.SingleDeleteBusy.Peek() {
				app.SingleDeleteError.Set("删除正在进行，请等待操作完成。")
				return
			}
			app.closeSingleDeleteModal()
		})

		dialogHeader("确认删除 Key", "此操作不可撤销，请核对目标连接、数据库与键名后再删除。", app.closeSingleDeleteModal)

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(10)).Children(func() {
			scopeFn := func() string {
				connName, db, connected := app.singleDeleteScope()
				dbText := "未知"
				if db >= 0 {
					dbText = strconv.Itoa(db)
				}
				if !connected {
					connName += "（离线）"
				}
				return fmt.Sprintf("连接：%s    DB：%s", connName, dbText)
			}
			ui.Text(scopeFn).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.MaxLines(2)).Tooltip(scopeFn)

			ui.Column().
				Style(s.Width(s.Fill), s.Background(colElevatedBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(6), s.Padding(10), s.Gap(4)).
				Children(func() {
					ui.Text("将永久删除以下 Key：").Style(s.FontSize(11), s.TextColor(colTextSecondary))
					ui.Text(app.SingleDeleteKey).
						Style(s.Font("Consolas"), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colDanger), s.MaxLines(3)).
						Tooltip(app.SingleDeleteKey)
				})
		})

		feedbackFn := func() string {
			if msg := app.SingleDeleteError.Get(); msg != "" {
				return msg
			}
			return app.singleDeleteBlockedMessage()
		}
		isErrorFn := func() bool {
			return app.SingleDeleteError.Get() != ""
		}
		dialogFeedback(feedbackFn, isErrorFn)
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
			actionButton("取消").Disabled(app.SingleDeleteBusy.Get).OnClick(func() {
				app.closeSingleDeleteModal()
			})
			dynamicPrimaryActionButton(func() string {
				if app.SingleDeleteBusy.Get() {
					return "正在删除…"
				}
				return "确认删除"
			}).
				Style(s.Background(colDanger)).
				Disabled(func() bool {
					return !app.singleDeleteCanExecute()
				}).
				OnClick(func() {
					app.executeSingleDeleteAsync()
				})
		})
	})
}

// singleDeleteScope 返回单键删除弹窗的目标连接名称、DB 编号及在线状态。
func (app *Application) singleDeleteScope() (string, int, bool) {
	connID := app.SingleDeleteConnID.Get()
	_ = app.ConnectionsVersion.Get()
	name := connID
	if cfg, ok := app.findConnectionConfig(connID); ok && cfg.Name != "" {
		name = cfg.Name
	}
	db := app.SingleDeleteDB
	rt, ok := app.Runtimes[connID]
	connected := ok && rt.Connected.Get() && rt.Client != nil
	if ok && rt.Client != nil {
		db = rt.Client.CurrentDB
	}
	return name, db, connected
}

// singleDeleteCanExecute 汇总单个 Key 删除的会话与权限条件。
func (app *Application) singleDeleteCanExecute() bool {
	return !app.SingleDeleteBusy.Get() &&
		app.SingleDeleteKey.Get() != "" &&
		app.singleDeleteBlockedMessage() == ""
}

// singleDeleteBlockedMessage 返回当前不能删除该 Key 的明确原因。
func (app *Application) singleDeleteBlockedMessage() string {
	if !app.ShowSingleDeleteModal.Get() {
		return ""
	}
	if app.SingleDeleteBusy.Get() {
		return "正在删除该 Key，请等待操作完成。"
	}
	if app.SingleDeleteKey.Get() == "" {
		return "未指定待删除的 Key。"
	}
	connID := app.SingleDeleteConnID.Get()
	_ = app.ConnectionsVersion.Get()
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return "目标连接配置已不存在，无法删除。"
	}
	if cfg.ReadOnly {
		return "目标连接处于只读模式，无法删除。"
	}
	rt, ok := app.Runtimes[connID]
	if !ok || !rt.Connected.Get() || rt.Client == nil {
		return "目标连接已离线，无法删除。"
	}
	if rt.Client.Config.ReadOnly {
		return "目标连接处于只读模式，无法删除。"
	}
	if rt.Connecting.Get() {
		return "目标连接正在连接、扫描或切换数据库，请稍后重试。"
	}
	if app.SingleDeleteClient != nil && (rt.Client != app.SingleDeleteClient || rt.Client.CurrentDB != app.SingleDeleteDB) {
		return "目标连接会话或数据库已变化，请关闭后重新确认。"
	}
	return ""
}

// closeSingleDeleteModal 关闭单键删除确认弹窗并使旧异步回调失效。
func (app *Application) closeSingleDeleteModal() {
	if app.SingleDeleteBusy.Peek() {
		app.SingleDeleteError.Set("删除正在进行，请等待完成后再关闭。")
		return
	}
	app.SingleDeleteGeneration++
	app.ShowSingleDeleteModal.Set(false)
	app.SingleDeleteConnID.Set("")
	app.SingleDeleteKey.Set("")
	app.SingleDeleteDB = -1
	app.SingleDeleteClient = nil
	app.SingleDeleteError.Set("")
}

// executeSingleDeleteAsync 执行单个 Key 的确认删除，成功后关闭对应详情标签并刷新键列表。
func (app *Application) executeSingleDeleteAsync() {
	if app.SingleDeleteBusy.Peek() {
		app.SingleDeleteError.Set("已有删除操作正在进行。")
		return
	}
	if message := app.singleDeleteBlockedMessage(); message != "" {
		app.SingleDeleteError.Set(message)
		return
	}
	connID := app.SingleDeleteConnID.Peek()
	rt := app.Runtimes[connID]
	client := rt.Client
	db := client.CurrentDB
	key := app.SingleDeleteKey.Peek()
	generation := app.SingleDeleteGeneration
	app.SingleDeleteBusy.Set(true)
	app.SingleDeleteError.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_, err := client.DeleteKeys(ctx, key)
		app.RunUI(func() {
			if generation != app.SingleDeleteGeneration {
				return
			}
			app.SingleDeleteBusy.Set(false)
			if !app.ShowSingleDeleteModal.Peek() {
				return
			}
			if err != nil {
				app.SingleDeleteError.Set("删除失败：" + err.Error())
				app.SetStatus("删除键 [%s] 失败: %v", key, err)
				return
			}
			app.closeKeyDetailTabs(connID, db, key)
			app.closeSingleDeleteModal()
			app.ScanKeysAsync(connID, true, false)
			app.SetStatus("已删除键 [%s]", key)
		})
	}()
}

// closeKeyDetailTabs 关闭已打开且匹配指定连接、数据库与键名的详情标签页。
func (app *Application) closeKeyDetailTabs(connID string, db int, key string) {
	tabID := fmt.Sprintf("key:%s:%d:%s", connID, db, key)
	var toClose []string
	for _, t := range app.Tabs.Peek() {
		if t.Kind != TabKindKeyDetail || t.ConnID != connID || t.DB.Peek() != db {
			continue
		}
		detail := t.Detail.Peek()
		if t.ID == tabID || (detail != nil && detail.Key == key) || t.KeyRenameInput.Peek() == key {
			toClose = append(toClose, t.ID)
		}
	}
	for _, id := range toClose {
		app.CloseTabByID(id)
	}
}
