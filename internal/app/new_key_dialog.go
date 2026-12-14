package app

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// renderNewKeyModal 绘制固定头部、滚动表单与固定反馈区的新建 Key 弹窗。
func (app *Application) renderNewKeyModal() {
	types := []model.KeyType{
		model.KeyTypeString,
		model.KeyTypeHash,
		model.KeyTypeList,
		model.KeyTypeSet,
		model.KeyTypeZSet,
		model.KeyTypeStream,
	}
	labels := []string{"String", "Hash", "List", "Set", "ZSet", "Stream"}

	// 保持分段选择索引与字符串类型信号双向一致
	ui.Watch(app.NewKeyTypeIdx.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(types) {
			want := string(types[idx])
			if app.NewKeyTypeInput.Peek() != want {
				app.NewKeyTypeInput.Set(want)
			}
		}
	})
	ui.Watch(app.NewKeyTypeInput.Get, func(val, _ string) {
		wantIdx := newKeyTypeIndex(val, types)
		if app.NewKeyTypeIdx.Peek() != wantIdx {
			app.NewKeyTypeIdx.Set(wantIdx)
		}
	})

	// 弹窗通过点击遮罩关闭时同步清理代次，忙碌期间阻止关闭
	ui.Watch(app.ShowNewKeyModal.Get, func(open, prev bool) {
		if prev && !open {
			if app.NewKeyBusy.Peek() {
				app.ShowNewKeyModal.Set(true)
			} else {
				app.closeNewKeyModal()
			}
		}
	})

	ui.Dialog(app.ShowNewKeyModal, func(panel ui.Element) {
		dialogSurface(panel, 620, 600)
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			if app.NewKeyBusy.Peek() {
				return
			}
			app.closeNewKeyModal()
		})

		dialogHeader("新建 Redis Key", "仅创建新键；同名 Key 不会被覆盖。", app.closeNewKeyModal)
		ui.Divider()

		ui.Text(app.newKeyConnectionContext).
			Style(s.FontSize(12), s.TextColor(colTextSecondary), s.SingleLine(true)).
			Tooltip(app.newKeyConnectionContext)

		ui.ScrollView().Key("new-key-form").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(100)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Field("Key 名称", func() {
					ui.TextInput(app.NewKeyNameInput).
						Placeholder("app:user:1001").
						Disabled(app.NewKeyBusy.Get).
						Style(s.Width(s.Fill))
				}).Style(s.Width(s.Fill))

				ui.Field("数据结构类型（Type）", func() {
					ui.Segmented(app.NewKeyTypeIdx, labels...).
						FillEqually().
						Label("数据结构类型").
						Disabled(app.NewKeyBusy.Get).
						Style(s.Width(s.Fill))
				}).Style(s.Width(s.Fill))

				ui.Field("TTL 过期时间（秒）", func() {
					ui.TextInput(app.NewKeyTTLInput).
						Placeholder("-1").
						Disabled(app.NewKeyBusy.Get).
						Style(s.Width(s.Fill))
				}).Style(s.Width(s.Fill))
				ui.Text("-1 或 0 表示永久；正数表示过期秒数。").
					Style(s.FontSize(11), s.TextColor(colTextSecondary))

				ui.DynamicOn(app.NewKeyTypeInput.Get, func(typeStr string) {
					switch model.KeyType(typeStr) {
					case model.KeyTypeHash:
						ui.Field("初始 Hash 字段名（Field）", func() {
							ui.TextInput(app.NewKeyExtraInput).
								Placeholder("field1").
								Disabled(app.NewKeyBusy.Get).
								Style(s.Width(s.Fill))
						}).Key("new-key-extra").Style(s.Width(s.Fill))
					case model.KeyTypeZSet:
						ui.Field("初始 ZSet 分值（Score）", func() {
							ui.TextInput(app.NewKeyExtraInput).
								Placeholder("1.0").
								Disabled(app.NewKeyBusy.Get).
								Style(s.Width(s.Fill))
						}).Key("new-key-extra").Style(s.Width(s.Fill))
						ui.Text("分值需为有限数字；留空使用 1.0。").
							Style(s.FontSize(11), s.TextColor(colTextSecondary))
					case model.KeyTypeStream:
						ui.Field("初始 Stream 字段名（Field Key）", func() {
							ui.TextInput(app.NewKeyExtraInput).
								Placeholder("message").
								Disabled(app.NewKeyBusy.Get).
								Style(s.Width(s.Fill))
						}).Key("new-key-extra").Style(s.Width(s.Fill))
					}
				})

				// 固定字段身份，切换类型时不复用前一个附加字段的输入状态和占位提示。
				ui.Field("初始内容（Value / Member）", func() {
					ui.TextArea(app.NewKeyValueInput).
						Disabled(app.NewKeyBusy.Get).
						Style(s.Height(120), s.Width(s.Fill), s.Font("Consolas"))
				}).Key("new-key-value").Style(s.Width(s.Fill))

				ui.Text("如需修改已有 Key，请从键列表打开详情后编辑。名称冲突时会保留本表单内容。").
					Style(s.FontSize(11), s.TextColor(colTextSecondary), s.MaxLines(2))
			})
		})

		feedbackFn := func() string {
			if msg := app.NewKeyError.Get(); msg != "" {
				return msg
			}
			if app.NewKeyBusy.Get() {
				return "正在创建 Key…"
			}
			return app.newKeyWriteBlockReason()
		}
		isErrorFn := func() bool {
			if app.NewKeyError.Get() != "" {
				return true
			}
			if app.NewKeyBusy.Get() {
				return false
			}
			return app.newKeyWriteBlockReason() != ""
		}
		dialogFeedback(feedbackFn, isErrorFn)
		ui.Divider()

		ui.Row().Style(s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			actionButton("取消").Disabled(app.NewKeyBusy.Get).OnClick(func() {
				app.closeNewKeyModal()
			})
			dynamicPrimaryActionButton(func() string {
				if app.NewKeyBusy.Get() {
					return "创建中…"
				}
				return "创建 Key"
			}).Style(s.Width(120)).Disabled(func() bool {
				return app.NewKeyBusy.Get() || app.newKeyWriteBlockReason() != ""
			}).OnClick(func() {
				app.createNewKeyAsync()
			})
		})
	})
}

// createNewKeyAsync 校验输入并异步执行新建 Key，成功后刷新列表并打开详情。
func (app *Application) createNewKeyAsync() {
	if app.NewKeyBusy.Peek() {
		return
	}
	app.NewKeyError.Set("")

	keyName := strings.TrimSpace(app.NewKeyNameInput.Peek())
	if keyName == "" {
		app.NewKeyError.Set("Key 名称不能为空。")
		return
	}

	kType := model.KeyType(app.NewKeyTypeInput.Peek())
	if !supportedNewKeyType(kType) {
		app.NewKeyError.Set("请选择有效的数据结构类型。")
		return
	}

	ttlInput := strings.TrimSpace(app.NewKeyTTLInput.Peek())
	ttlSec, err := strconv.ParseInt(ttlInput, 10, 64)
	if err != nil || ttlSec < -1 {
		app.NewKeyError.Set("TTL 需为 -1、0 或正整数秒数。")
		return
	}

	extra := app.NewKeyExtraInput.Peek()
	if kType == model.KeyTypeZSet {
		extra = strings.TrimSpace(extra)
		if extra == "" {
			extra = "1.0"
		}
		score, parseErr := strconv.ParseFloat(extra, 64)
		if parseErr != nil || math.IsNaN(score) || math.IsInf(score, 0) {
			app.NewKeyError.Set("ZSet 分值需为有限数字。")
			return
		}
	}

	connID := app.NewKeyConnID.Peek()
	if blockReason := app.newKeyWriteBlockReason(); blockReason != "" {
		app.NewKeyError.Set(blockReason)
		return
	}
	rt := app.Runtimes[connID]
	client := rt.Client
	value := app.NewKeyValueInput.Peek()
	generation := app.NewKeyGeneration

	app.NewKeyBusy.Set(true)
	app.NewKeyError.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := client.CreateNewKey(ctx, keyName, kType, ttlSec, extra, value)
		app.RunUI(func() {
			if app.NewKeyGeneration != generation || !app.ShowNewKeyModal.Peek() {
				return
			}
			app.NewKeyBusy.Set(false)
			if err != nil {
				app.NewKeyError.Set(fmt.Sprintf("创建失败：%v", err))
				return
			}

			app.NewKeyError.Set("")
			app.closeNewKeyModal()
			app.ScanKeysAsync(connID, true, false)
			app.OpenAndLoadKeyTab(connID, keyName)
			app.SetStatus("已创建 Key [%s]", keyName)
		})
	}()
}

// closeNewKeyModal 关闭当前表单并使尚未返回的旧请求失效。
func (app *Application) closeNewKeyModal() {
	if app.NewKeyBusy.Peek() {
		return
	}
	app.NewKeyGeneration++
	app.NewKeyBusy.Set(false)
	app.NewKeyError.Set("")
	app.ShowNewKeyModal.Set(false)
}

// newKeyConnectionContext 展示目标连接、当前逻辑 DB、在线状态和只读状态。
func (app *Application) newKeyConnectionContext() string {
	connID := app.NewKeyConnID.Get()
	_ = app.ConnectionsVersion.Get()
	cfg, hasConfig := app.newKeyConnectionConfig()
	rt := app.Runtimes[connID]
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		name = connID
	}
	if name == "" {
		name = "未选择连接"
	}

	dbIndex := cfg.DefaultDB
	if rt != nil {
		if rt.Client != nil {
			dbIndex = rt.Client.CurrentDB
		} else if opt := rt.SelectedDBOption.Get(); opt != "" {
			dbIndex = parseDBIndexFromOption(opt)
		}
	}

	status := "离线"
	if rt != nil && rt.Connecting.Get() {
		status = "连接中"
	}
	if rt != nil && rt.Connected.Get() && rt.Client != nil {
		status = "在线"
	}
	if app.newKeyIsReadOnly(cfg, hasConfig, rt) {
		status += " · 只读"
	}
	return fmt.Sprintf("目标连接：%s  ·  DB%d  ·  %s", name, dbIndex, status)
}

// newKeyWriteBlockReason 返回目标连接当前无法写入的原因。
func (app *Application) newKeyWriteBlockReason() string {
	connID := app.NewKeyConnID.Get()
	_ = app.ConnectionsVersion.Get()
	cfg, hasConfig := app.newKeyConnectionConfig()
	rt := app.Runtimes[connID]
	if app.newKeyIsReadOnly(cfg, hasConfig, rt) {
		return "目标连接启用了只读保护，无法创建 Key。"
	}
	if rt == nil || !rt.Connected.Get() || rt.Client == nil {
		return "目标连接当前离线，无法创建 Key。"
	}
	if rt.Connecting.Get() {
		return "目标连接正在连接、扫描或切换数据库，请完成后重试。"
	}
	return ""
}

// newKeyConnectionConfig 查找新建 Key 所属连接的配置。
func (app *Application) newKeyConnectionConfig() (model.ConnectionConfig, bool) {
	if app.Store == nil {
		return model.ConnectionConfig{}, false
	}
	return app.findConnectionConfig(app.NewKeyConnID.Get())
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
