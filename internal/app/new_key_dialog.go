package app

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// renderNewKeyModal 绘制固定头部、滚动表单与固定反馈区的新建 Key 弹窗。
func (app *Application) renderNewKeyModal(c *ui.Context, pal Palette) {
	if ui.Modal(c, &app.ShowNewKeyModal, func() {
		dialogSurface(c, pal, 620, 600).Children(func() {
			dialogHeader(c, pal, "新建 Redis Key", "仅创建新键；同名 Key 不会被覆盖。", app.closeNewKeyModal)
			ui.Divider(c)

			contextText := app.newKeyConnectionContext()
			ui.Text(c, contextText).
				FontSize(12).
				TextColor(pal.TextSecondary).
				SingleLine().
				Tooltip(contextText)
			writeBlockReason := app.newKeyWriteBlockReason()

			ui.Scroll(c).Key("new-key-form").FillWidth().Grow(1).MinHeight(100).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					ui.Field(c, "Key 名称", func() {
						ui.TextInput(c, &app.NewKeyNameInput).
							Placeholder("app:user:1001").
							Disabled(app.NewKeyBusy).
							FillWidth()
					}).FillWidth()

					ui.Field(c, "数据结构类型（Type）", func() {
						types := []model.KeyType{
							model.KeyTypeString,
							model.KeyTypeHash,
							model.KeyTypeList,
							model.KeyTypeSet,
							model.KeyTypeZSet,
							model.KeyTypeStream,
						}
						labels := []string{"String", "Hash", "List", "Set", "ZSet", "Stream"}
						typeIndex := newKeyTypeIndex(app.NewKeyTypeInput, types)
						if ui.Segmented(c, &typeIndex, labels...).
							Label("数据结构类型").
							FillWidth().
							FillEqually().
							Disabled(app.NewKeyBusy).
							Changed() && typeIndex >= 0 && typeIndex < len(types) {
							app.NewKeyTypeInput = string(types[typeIndex])
						}
					}).FillWidth()

					ui.Field(c, "TTL 过期时间（秒）", func() {
						ui.TextInput(c, &app.NewKeyTTLInput).
							Placeholder("-1").
							Disabled(app.NewKeyBusy).
							FillWidth()
					}).FillWidth()
					ui.Text(c, "-1 或 0 表示永久；正数表示过期秒数。").
						FontSize(11).
						TextColor(pal.TextSecondary)

					switch model.KeyType(app.NewKeyTypeInput) {
					case model.KeyTypeHash:
						ui.Field(c.Key("new-key-extra"), "初始 Hash 字段名（Field）", func() {
							ui.TextInput(c, &app.NewKeyExtraInput).
								Placeholder("field1").
								Disabled(app.NewKeyBusy).
								FillWidth()
						}).FillWidth()
					case model.KeyTypeZSet:
						ui.Field(c.Key("new-key-extra"), "初始 ZSet 分值（Score）", func() {
							ui.TextInput(c, &app.NewKeyExtraInput).
								Placeholder("1.0").
								Disabled(app.NewKeyBusy).
								FillWidth()
						}).FillWidth()
						ui.Text(c, "分值需为有限数字；留空使用 1.0。").
							FontSize(11).
							TextColor(pal.TextSecondary)
					case model.KeyTypeStream:
						ui.Field(c.Key("new-key-extra"), "初始 Stream 字段名（Field Key）", func() {
							ui.TextInput(c, &app.NewKeyExtraInput).
								Placeholder("message").
								Disabled(app.NewKeyBusy).
								FillWidth()
						}).FillWidth()
					}

					// 固定字段身份，切换类型时不复用前一个附加字段的输入状态和占位提示。
					ui.Field(c.Key("new-key-value"), "初始内容（Value / Member）", func() {
						ui.TextArea(c, &app.NewKeyValueInput).
							Height(120).
							Disabled(app.NewKeyBusy).
							FillWidth().
							Font("Consolas")
					}).FillWidth()

					ui.Text(c, "如需修改已有 Key，请从键列表打开详情后编辑。名称冲突时会保留本表单内容。").
						FontSize(11).
						TextColor(pal.TextSecondary).
						MaxLines(2)
				})
			})

			feedback := app.NewKeyError
			isError := feedback != ""
			if feedback == "" && app.NewKeyBusy {
				feedback = "正在创建 Key…"
			}
			if feedback == "" && writeBlockReason != "" {
				feedback = writeBlockReason
				isError = true
			}
			dialogFeedback(c, pal, feedback, isError)
			ui.Divider(c)

			ui.Row(c).FillWidth().Height(34).Shrink(0).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				if actionButton(c, "取消").Disabled(app.NewKeyBusy).Clicked() {
					app.closeNewKeyModal()
				}
				createLabel := "创建 Key"
				if app.NewKeyBusy {
					createLabel = "创建中…"
				}
				if primaryActionButton(c, createLabel).Width(120).Disabled(app.NewKeyBusy || writeBlockReason != "").Clicked() {
					app.createNewKeyAsync()
				}
			})
		})
	}).Dismissed() {
		if app.NewKeyBusy {
			app.ShowNewKeyModal = true
		} else {
			app.closeNewKeyModal()
		}
	}
}

// createNewKeyAsync 校验输入并异步执行新建 Key，成功后刷新列表并打开详情。
func (app *Application) createNewKeyAsync() {
	if app.NewKeyBusy {
		return
	}
	app.NewKeyError = ""

	keyName := strings.TrimSpace(app.NewKeyNameInput)
	if keyName == "" {
		app.NewKeyError = "Key 名称不能为空。"
		return
	}

	kType := model.KeyType(app.NewKeyTypeInput)
	if !supportedNewKeyType(kType) {
		app.NewKeyError = "请选择有效的数据结构类型。"
		return
	}

	ttlInput := strings.TrimSpace(app.NewKeyTTLInput)
	ttlSec, err := strconv.ParseInt(ttlInput, 10, 64)
	if err != nil || ttlSec < -1 {
		app.NewKeyError = "TTL 需为 -1、0 或正整数秒数。"
		return
	}

	extra := app.NewKeyExtraInput
	if kType == model.KeyTypeZSet {
		extra = strings.TrimSpace(extra)
		if extra == "" {
			extra = "1.0"
		}
		score, parseErr := strconv.ParseFloat(extra, 64)
		if parseErr != nil || math.IsNaN(score) || math.IsInf(score, 0) {
			app.NewKeyError = "ZSet 分值需为有限数字。"
			return
		}
	}

	connID := app.NewKeyConnID
	if blockReason := app.newKeyWriteBlockReason(); blockReason != "" {
		app.NewKeyError = blockReason
		return
	}
	rt := app.Runtimes[connID]
	client := rt.Client
	value := app.NewKeyValueInput
	generation := app.NewKeyGeneration

	app.NewKeyBusy = true
	app.NewKeyError = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := client.CreateNewKey(ctx, keyName, kType, ttlSec, extra, value)
		app.RunUI(func() {
			if app.NewKeyGeneration != generation || !app.ShowNewKeyModal {
				return
			}
			app.NewKeyBusy = false
			if err != nil {
				app.NewKeyError = fmt.Sprintf("创建失败：%v", err)
				return
			}

			app.NewKeyError = ""
			app.closeNewKeyModal()
			app.ScanKeysAsync(connID, true, false)
			app.OpenAndLoadKeyTab(connID, keyName)
			app.SetStatus("已创建 Key [%s]", keyName)
		})
	}()
}

// closeNewKeyModal 关闭当前表单并使尚未返回的旧请求失效。
func (app *Application) closeNewKeyModal() {
	if app.NewKeyBusy {
		return
	}
	app.NewKeyGeneration++
	app.NewKeyBusy = false
	app.NewKeyError = ""
	app.ShowNewKeyModal = false
}

// newKeyConnectionContext 展示目标连接、当前逻辑 DB、在线状态和只读状态。
func (app *Application) newKeyConnectionContext() string {
	cfg, hasConfig := app.newKeyConnectionConfig()
	rt := app.Runtimes[app.NewKeyConnID]
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		name = app.NewKeyConnID
	}
	if name == "" {
		name = "未选择连接"
	}

	dbIndex := cfg.DefaultDB
	if rt != nil {
		if rt.Client != nil {
			dbIndex = rt.Client.CurrentDB
		} else if rt.SelectedDBOption != "" {
			dbIndex = parseDBIndexFromOption(rt.SelectedDBOption)
		}
	}

	status := "离线"
	if rt != nil && rt.Connecting {
		status = "连接中"
	}
	if rt != nil && rt.Connected && rt.Client != nil {
		status = "在线"
	}
	if app.newKeyIsReadOnly(cfg, hasConfig, rt) {
		status += " · 只读"
	}
	return fmt.Sprintf("目标连接：%s  ·  DB%d  ·  %s", name, dbIndex, status)
}

// newKeyWriteBlockReason 返回目标连接当前无法写入的原因。
func (app *Application) newKeyWriteBlockReason() string {
	cfg, hasConfig := app.newKeyConnectionConfig()
	rt := app.Runtimes[app.NewKeyConnID]
	if app.newKeyIsReadOnly(cfg, hasConfig, rt) {
		return "目标连接启用了只读保护，无法创建 Key。"
	}
	if rt == nil || !rt.Connected || rt.Client == nil {
		return "目标连接当前离线，无法创建 Key。"
	}
	if rt.Connecting {
		return "目标连接正在连接、扫描或切换数据库，请完成后重试。"
	}
	return ""
}

// newKeyConnectionConfig 查找新建 Key 所属连接的配置。
func (app *Application) newKeyConnectionConfig() (model.ConnectionConfig, bool) {
	if app.Store == nil {
		return model.ConnectionConfig{}, false
	}
	return app.findConnectionConfig(app.NewKeyConnID)
}

// newKeyIsReadOnly 同时考虑已保存配置与当前客户端的只读保护。
func (app *Application) newKeyIsReadOnly(cfg model.ConnectionConfig, hasConfig bool, rt *ConnectionRuntime) bool {
	if hasConfig && cfg.ReadOnly {
		return true
	}
	return rt != nil && rt.Client != nil && rt.Client.Config.ReadOnly
}

// newKeyTypeIndex 返回当前类型在原生分段选择器中的位置。
func newKeyTypeIndex(value string, types []model.KeyType) int {
	for index, keyType := range types {
		if value == string(keyType) {
			return index
		}
	}
	return 0
}

// supportedNewKeyType 限定为创建表单支持的六种 Redis 数据结构。
func supportedNewKeyType(keyType model.KeyType) bool {
	switch keyType {
	case model.KeyTypeString, model.KeyTypeHash, model.KeyTypeList, model.KeyTypeSet, model.KeyTypeZSet, model.KeyTypeStream:
		return true
	default:
		return false
	}
}
