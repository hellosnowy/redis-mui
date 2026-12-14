package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/util"
)

// indexedHashField 为 Hash 字段表格提供带行号索引的值项
type indexedHashField struct {
	index int
	item  model.HashFieldItem
}

// indexedListItem 为 List 元素表格提供带行号索引的值项
type indexedListItem struct {
	index int
	item  model.ListElementItem
}

// indexedSetMember 为 Set 成员表格提供带行号索引的值项
type indexedSetMember struct {
	index  int
	member string
}

// indexedZSetMember 为 ZSet 成员表格提供带行号索引的值项
type indexedZSetMember struct {
	index int
	item  model.ZSetMemberItem
}

// indexedStreamEntry 为 Stream 消息表格提供可比较的带行号索引的值项
type indexedStreamEntry struct {
	index      int
	id         string
	fieldsJSON string
}

// OpenAndLoadKeyTab 替换打开指定 Key 的详情视图，并在后台异步加载最新键值与元数据
func (app *Application) OpenAndLoadKeyTab(connID string, key string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	if !rt.Connected.Peek() || rt.Client == nil {
		app.SetStatus("连接尚未就绪")
		return
	}

	tabID := fmt.Sprintf("key:%s:%d:%s", connID, rt.Client.CurrentDB, key)
	var targetTab *WorkspaceTab
	for idx, t := range app.Tabs.Peek() {
		if t.ID == tabID {
			targetTab = t
			app.activateTab(idx)
			break
		}
	}

	if targetTab == nil {
		shortTitle := keyTabTitle(key)
		targetTab = NewWorkspaceTab(tabID, shortTitle, TabKindKeyDetail, connID, cfg.Name)
		targetTab.DB.Set(rt.Client.CurrentDB)
		targetTab.KeyRenameInput.Set(key)
		targetTab.StringFormatMode.Set(string(util.FormatPlainText))
		app.replaceActiveTab(targetTab)
	}

	app.ReloadKeyTabAsync(targetTab)
}

// ReloadKeyTabAsync 异步刷新指定 Key 标签页的数据内容与内存占用
func (app *Application) ReloadKeyTabAsync(tab *WorkspaceTab) {
	if tab == nil {
		return
	}
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		tab.ErrorMsg.Set("Redis 连接已断开")
		return
	}

	keyToLoad := tab.KeyRenameInput.Peek()
	if curDetail := tab.Detail.Peek(); curDetail != nil && curDetail.Key != "" {
		keyToLoad = curDetail.Key
	}
	subFilter := tab.SubFilterInput.Peek()
	tab.Loading.Set(true)
	tab.ErrorMsg.Set("")
	tab.KeyLoadGeneration++
	generation := tab.KeyLoadGeneration
	client := rt.Client

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		detail, err := client.LoadKeyDetail(ctx, keyToLoad, subFilter)
		app.RunUI(func() {
			if tab.KeyLoadGeneration != generation {
				return
			}
			tab.Loading.Set(false)
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				app.SetStatus("加载键 [%s] 失败: %v", keyToLoad, err)
				return
			}
			var statusMsg string
			if detail.Type == model.KeyTypeString {
				// 若内容看起来像 JSON 对象或数组且尚未手动切换格式，自动美化为 JSON 预览
				trimmed := strings.TrimSpace(detail.StringVal)
				autoFormatted := false
				if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
					(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
					if formatted, fErr := util.FormatValue(detail.StringVal, util.FormatJSON); fErr == nil {
						tab.StringFormatMode.Set(string(util.FormatJSON))
						tab.StringEditorText.Set(formatted)
						tab.FormatErrMsg.Set("")
						statusMsg = fmt.Sprintf("已加载键 [%s] (自动识别为 JSON)", detail.Key)
						autoFormatted = true
					}
				}
				if !autoFormatted {
					formatted, fErr := util.FormatValue(detail.StringVal, util.FormatMode(tab.StringFormatMode.Peek()))
					tab.StringEditorText.Set(formatted)
					if fErr != nil {
						tab.FormatErrMsg.Set(fErr.Error())
					} else {
						tab.FormatErrMsg.Set("")
					}
				}
			}
			// 将非 Detail 字段先行就绪后再更新 Detail 信号，确保视图切换时一次获得完整状态
			applyLoadedKeyDetail(tab, detail)
			if statusMsg == "" {
				statusMsg = fmt.Sprintf("已刷新键 [%s] (%s, TTL=%ds, Memory=%s)", detail.Key, strings.ToUpper(string(detail.Type)), detail.TTL, util.FormatBytes(detail.MemoryBytes))
			}
			app.SetStatus("%s", statusMsg)
		})
	}()
}

// applyLoadedKeyDetail 更新数据时清理旧行的编辑身份，避免把旧值写入新结果行。
func applyLoadedKeyDetail(tab *WorkspaceTab, detail *model.KeyDetail) {
	tab.KeyRenameInput.Set(detail.Key)
	tab.KeyTTLInput.Set(strconv.FormatInt(detail.TTL, 10))
	tab.SelectedRow.Set(-1)
	tab.EditOriginalKey.Set("")
	if detail.Type == model.KeyTypeStream {
		tab.EditFieldKey.Set("*")
	} else {
		tab.EditFieldKey.Set("")
	}
	tab.EditFieldVal.Set("")
	tab.EditFieldTTL.Set("-1")
	tab.EditZSetScore.Set("1.0")
	tab.Detail.Set(detail)
}

func keyTabTitle(key string) string {
	runes := []rune(key)
	if len(runes) > 22 {
		return "…" + string(runes[len(runes)-19:])
	}
	return key
}

// keyDetailReadOnly 在响应式绑定或显示条件中读取当前连接是否处于只读模式
func (app *Application) keyDetailReadOnly(tab *WorkspaceTab) bool {
	_ = app.ConnectionsVersion.Get()
	cfg, ok := app.findConnectionConfig(tab.ConnID)
	return ok && cfg.ReadOnly
}

// renderKeyDetailTab 绘制右侧键详情与六大类型编辑器视图
func (app *Application) renderKeyDetailTab(tab *WorkspaceTab) {
	windowSize := ui.Current().Size()
	loadingNoDetail := ui.NewMemo(func() bool {
		return tab.Loading.Get() && tab.Detail.Get() == nil
	})

	ui.Show(
		loadingNoDetail,
		func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner()
				ui.Text("正在加载键值与内存元数据...").Style(s.FontSize(13), s.TextColor(colTextSecondary))
			})
		},
		func() {
			ui.Show(func() bool { return tab.ErrorMsg.Get() != "" }, func() {
				ui.Row().
					Style(s.Width(s.Fill), s.Background(colDangerBannerBg), s.BorderWidth(1), s.BorderColor(colDanger), s.Radius(6), s.Padding(10), s.Justify(s.SpaceBetween), s.Align(s.Center)).
					Children(func() {
						ui.Text(func() string { return "错误: " + tab.ErrorMsg.Get() }).
							Style(s.FontSize(12), s.TextColor(colDanger))
						actionButton("重试").OnClick(func() {
							app.ReloadKeyTabAsync(tab)
						})
					})
			})

			ui.DynamicOn(tab.Detail.Get, func(d *model.KeyDetail) {
				if d == nil {
					return
				}

				ui.ScrollView().Key("key-detail:"+tab.ID).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().
						Style(
							s.Width(s.Fill),
							s.Height(func() float32 {
								size := windowSize.Get()
								contentHeight := max(float32(620), size.Height-205)
								// 窄工作区的表单会换行，保留表格和选中值编辑区各自的可见高度。
								if d.Type != model.KeyTypeString && app.workspaceWidth(size.Width) < 800 {
									contentHeight = max(contentHeight, 840)
								}
								return contentHeight
							}),
							s.Gap(10),
						).
						Children(func() {
							// 1. 顶部通用元数据操作栏（类型徽章、Key 名称重命名、TTL 修改、内存占用、复制、刷新、删除）
							app.renderKeyMetadataBar(tab, d)

							// 2. 根据具体 Redis 数据类型分发对应的专用编辑器
							switch d.Type {
							case model.KeyTypeString:
								app.renderStringEditor(tab, d)
							case model.KeyTypeHash:
								app.renderHashEditor(tab, d)
							case model.KeyTypeList:
								app.renderListEditor(tab, d)
							case model.KeyTypeSet:
								app.renderSetEditor(tab, d)
							case model.KeyTypeZSet:
								app.renderZSetEditor(tab, d)
							case model.KeyTypeStream:
								app.renderStreamEditor(tab, d)
							default:
								ui.Text(fmt.Sprintf("暂不支持的数据类型视图: %s", d.Type)).
									Style(s.TextColor(colTextSecondary))
							}
						})
				})
			})
		},
	)
}

// renderKeyMetadataBar 绘制键头部元数据操作条（复刻 ARDM 顶部 Key 栏）
func (app *Application) renderKeyMetadataBar(tab *WorkspaceTab, d *model.KeyDetail) {
	c := ui.Current()
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					RenderTypeBadge(d.Type)
					ui.Text("键元数据").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
					ui.Show(isReadOnly, func() {
						ui.Text("只读连接").Style(s.FontSize(11), s.TextColor(colWarning))
					})
				})
				actionButton("删除 Key").Style(s.TextColor(colDanger)).Disabled(isReadOnly).OnClick(func() {
					app.OpenSingleDeleteModal(tab.ConnID, d.Key)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.End)).Children(func() {
				ui.Field("Key 名称", func() {
					ui.TextInput(tab.KeyRenameInput).
						Placeholder("Key 名称").
						Disabled(isReadOnly).
						Style(s.Width(s.Fill))
				}).Style(s.Grow(2), s.Basis(120), s.MinWidth(120))

				ui.Toolbar(func() {
					showRename := ui.NewMemo(func() bool {
						rename := tab.KeyRenameInput.Get()
						return rename != d.Key && strings.TrimSpace(rename) != ""
					})
					ui.Show(showRename, func() {
						primaryActionButton("重命名").Disabled(isReadOnly).OnClick(func() {
							app.renameKeyAsync(tab, d.Key, strings.TrimSpace(tab.KeyRenameInput.Peek()))
						})
					})
					actionButton("复制键名").OnClick(func() {
						c.WriteClipboard(d.Key)
						c.Toast("已复制 Key 名称到剪贴板")
					})
					actionButton("刷新").OnClick(func() {
						app.ReloadKeyTabAsync(tab)
					})
				}).Style(s.Grow(1), s.Basis(130), s.MinWidth(130), s.Padding(0)).Label("键操作")

				// TTL 输入与提交保持为一组，只有整组放不下时才换行。
				ui.Row().Style(s.Gap(6), s.Align(s.End), s.NoShrink(true)).Children(func() {
					ui.Field("TTL 秒（-1 永不过期）", func() {
						ui.TextInput(tab.KeyTTLInput).Disabled(isReadOnly).Style(s.Width(100))
					})
					actionButton("设置 TTL").Disabled(isReadOnly).OnClick(func() {
						ttlVal, err := strconv.ParseInt(strings.TrimSpace(tab.KeyTTLInput.Peek()), 10, 64)
						if err != nil {
							c.Toast("请输入合法的整数秒数（-1 表示永不过期）")
						} else {
							app.updateTTLAsync(tab, d.Key, ttlVal)
						}
					})
				})
			})

			// 第二行：统计摘要信息（所属连接、数据库、内存占用、元素长度、最后刷新时间）
			ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Wrap(true)).Children(func() {
				ui.Text("连接: "+tab.ConnName).Style(s.FontSize(11), s.TextColor(colTextSecondary)).Tooltip(tab.ConnName)
				ui.Text(func() string { return fmt.Sprintf("DB%d", tab.DB.Get()) }).
					Style(s.Font("Consolas"), s.FontSize(11), s.TextColor(colTextSecondary))
				ui.Text("内存: "+util.FormatBytes(d.MemoryBytes)).Style(s.FontSize(11), s.TextColor(colTextSecondary))
				ui.Text(fmt.Sprintf("元素: %d", d.Length)).Style(s.Font("Consolas"), s.FontSize(11), s.TextColor(colTextSecondary))
				ui.Text("更新于: "+d.LoadedAt.Format("15:04:05")).Style(s.Font("Consolas"), s.FontSize(11), s.TextColor(colTextSecondary))
			})
		})
}

// renderStringEditor 绘制 String 类型键值查看与多格式（Text/JSON/Hex/Base64）编辑器
func (app *Application) renderStringEditor(tab *WorkspaceTab, d *model.KeyDetail) {
	c := ui.Current()
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Grow(1), s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				modes := util.AllFormatModes()
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text("格式").Style(s.FontSize(12), s.TextColor(colTextSecondary), s.NoShrink(true))
					ui.Select(tab.StringFormatMode, modes).
						Label("格式").
						OnChange(func() {
							formatted, err := util.FormatValue(d.StringVal, util.FormatMode(tab.StringFormatMode.Peek()))
							tab.StringEditorText.Set(formatted)
							if err != nil {
								tab.FormatErrMsg.Set(err.Error())
							} else {
								tab.FormatErrMsg.Set("")
							}
						}).
						Style(s.MinWidth(96), s.Width(96))
				})
				ui.Toolbar(func() {
					actionButton("JSON 美化").OnClick(func() {
						if pretty, err := util.FormatValue(tab.StringEditorText.Peek(), util.FormatJSON); err == nil {
							tab.StringEditorText.Set(pretty)
							tab.FormatErrMsg.Set("")
						} else {
							tab.FormatErrMsg.Set(err.Error())
						}
					})
					actionButton("JSON 压缩").OnClick(func() {
						if compact, err := util.CompactJSON(tab.StringEditorText.Peek()); err == nil {
							tab.StringEditorText.Set(compact)
							tab.FormatErrMsg.Set("")
						} else {
							tab.FormatErrMsg.Set(err.Error())
						}
					})
					actionButton("还原初始值").OnClick(func() {
						tab.StringEditorText.Set(d.StringVal)
						tab.StringFormatMode.Set(string(util.FormatPlainText))
						tab.FormatErrMsg.Set("")
					})
					ui.Spacer()
					actionButton("复制内容").OnClick(func() {
						c.WriteClipboard(tab.StringEditorText.Peek())
						c.Toast("已复制内容到剪贴板")
					})
				}).Style(s.Grow(1), s.MinWidth(0), s.Padding(0)).Label("字符串格式工具")
				primaryActionButton("保存 (SET)").Style(s.NoShrink(true)).Disabled(isReadOnly).OnClick(func() {
					app.saveStringValueAsync(tab, d.Key, tab.StringEditorText.Peek())
				})
			})

			ui.Show(func() bool { return tab.FormatErrMsg.Get() != "" }, func() {
				ui.Text(func() string { return "提示: " + tab.FormatErrMsg.Get() }).
					Style(s.FontSize(11), s.TextColor(colWarning))
			})

			// 多行内容编辑框
			ui.TextArea(tab.StringEditorText).
				Style(s.Grow(1), s.Width(s.Fill), s.Font("Consolas"))
		})
}

// renderHashEditor 绘制 Hash 类型字段分页表格、字段级 TTL 显示（Redis 7.4+）及增删改面板
func (app *Application) renderHashEditor(tab *WorkspaceTab, d *model.KeyDetail) {
	c := ui.Current()
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Grow(1), s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text("Hash 字段 · "+strconv.Itoa(len(d.HashItems))).Style(styleHeading13)
				ui.TextInput(tab.SubFilterInput).
					Placeholder("HSCAN 搜索字段名 (例如 profile*)").
					OnSubmit(func() {
						app.ReloadKeyTabAsync(tab)
					}).
					Label("搜索字段").
					Style(s.Width(240))

				actionButton("过滤字段").OnClick(func() {
					app.ReloadKeyTabAsync(tab)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
				ui.Field("字段名", func() {
					ui.TextInput(tab.EditFieldKey).Disabled(isReadOnly).Style(s.Width(s.Fill))
				}).Style(s.Width(180))
				ui.Field("字段值", func() {
					ui.TextInput(tab.EditFieldVal).Placeholder("支持 JSON").Disabled(isReadOnly).Style(s.Width(s.Fill))
				}).Style(s.Grow(1), s.MinWidth(220))
				ui.Field("字段 TTL 秒", func() {
					ui.TextInput(tab.EditFieldTTL).Placeholder("-1").Disabled(isReadOnly).Style(s.Width(100))
				})

				dynamicPrimaryActionButton(func() string {
					if tab.EditOriginalKey.Get() != "" {
						return "保存字段修改"
					}
					return "+ 新增 / 保存字段 (HSET)"
				}).Disabled(isReadOnly).OnClick(func() {
					fKey := strings.TrimSpace(tab.EditFieldKey.Peek())
					if fKey == "" {
						c.Toast("Hash 字段名不能为空")
					} else {
						fTTL, _ := strconv.ParseInt(strings.TrimSpace(tab.EditFieldTTL.Peek()), 10, 64)
						app.hsetFieldAsync(tab, d.Key, tab.EditOriginalKey.Peek(), fKey, tab.EditFieldVal.Peek(), fTTL)
					}
				})

				ui.Show(func() bool { return tab.EditOriginalKey.Get() != "" }, func() {
					actionButton("取消选中").OnClick(func() {
						tab.EditOriginalKey.Set("")
						tab.EditFieldKey.Set("")
						tab.EditFieldVal.Set("")
						tab.EditFieldTTL.Set("-1")
						tab.SelectedRow.Set(-1)
					})
				})

				hasSelectedRow := ui.NewMemo(func() bool {
					idx := tab.SelectedRow.Get()
					return idx >= 0 && idx < len(d.HashItems)
				})
				ui.Show(hasSelectedRow, func() {
					actionButton("删除字段").Style(s.TextColor(colDanger)).Disabled(isReadOnly).OnClick(func() {
						idx := tab.SelectedRow.Peek()
						if idx >= 0 && idx < len(d.HashItems) {
							app.hdelFieldAsync(tab, d.Key, d.HashItems[idx].Field)
						}
					})
				})
			})

			// Hash 字段虚拟化表格（含 Redis 7.4+ 字段 TTL 列）
			cols := []ui.TableColumn{
				{Title: "#", Width: 55, Fixed: true},
				{Title: "Field (字段名)", Width: 220, Sortable: true},
				{Title: "Value (字段值)", Width: 0, Sortable: true},
				{Title: "Field TTL (s)", Width: 110, Align: s.End},
			}
			rows := make([]indexedHashField, len(d.HashItems))
			for i, item := range d.HashItems {
				rows[i] = indexedHashField{index: i, item: item}
			}
			sel := ui.NewSelector(tab.SelectedRow)

			ui.Table(
				rows,
				func(it indexedHashField) int { return it.index },
				cols,
				func(it indexedHashField, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(it.index+1)).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextSecondary) }),
						)
					case 1:
						ui.Text(it.item.Field).Style(
							s.FontSize(12),
							s.FontWeight(s.Bold),
							s.SingleLine(true),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextPrimary) }),
						)
					case 2:
						ui.Text(it.item.Value).Style(
							s.FontSize(12),
							s.SingleLine(true),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextPrimary) }),
						)
					case 3:
						ttlStr := "永久 (-1)"
						if it.item.TTL > 0 {
							ttlStr = fmt.Sprintf("%d s", it.item.TTL)
						}
						ui.Text(ttlStr).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextSecondary) }),
						)
					}
				},
			).
				Select(tab.SelectedRow).
				OnChange(func() {
					idx := tab.SelectedRow.Peek()
					if idx >= 0 && idx < len(d.HashItems) {
						chosen := d.HashItems[idx]
						tab.EditOriginalKey.Set(chosen.Field)
						tab.EditFieldKey.Set(chosen.Field)
						tab.EditFieldVal.Set(chosen.Value)
						tab.EditFieldTTL.Set(strconv.FormatInt(chosen.TTL, 10))
					}
				}).
				Style(s.Grow(1), s.Width(s.Fill))

			// 底部选中字段多行详情预览与编辑区
			ui.Show(func() bool { return tab.EditFieldKey.Get() != "" }, func() {
				app.renderSubValueInspector(func() string {
					return "当前编辑字段: " + tab.EditFieldKey.Get()
				}, tab.EditFieldVal)
			})
		})
}

// renderListEditor 绘制 List 类型元素表格、LPUSH/RPUSH 插入、LSET 修改与 LREM 删除面板
func (app *Application) renderListEditor(tab *WorkspaceTab, d *model.KeyDetail) {
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Grow(1), s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text("List 元素 · "+strconv.Itoa(len(d.ListItems))).Style(styleHeading13)
				ui.TextInput(tab.SubFilterInput).
					Placeholder("过滤列表元素内容").
					OnSubmit(func() {
						app.ReloadKeyTabAsync(tab)
					}).
					Label("搜索元素").
					Style(s.Width(240))
				actionButton("过滤").OnClick(func() {
					app.ReloadKeyTabAsync(tab)
				})
			})

			hasSelectedRow := ui.NewMemo(func() bool {
				idx := tab.SelectedRow.Get()
				return idx >= 0 && idx < len(d.ListItems)
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
				ui.Field("元素值", func() {
					ui.TextInput(tab.EditFieldVal).Disabled(isReadOnly).Style(s.Width(s.Fill))
				}).Style(s.Grow(1), s.MinWidth(240))

				primaryActionButton("头部插入 (LPUSH)").Disabled(isReadOnly).OnClick(func() {
					app.pushListAsync(tab, d.Key, tab.EditFieldVal.Peek(), true)
				})
				primaryActionButton("尾部插入 (RPUSH)").Disabled(isReadOnly).OnClick(func() {
					app.pushListAsync(tab, d.Key, tab.EditFieldVal.Peek(), false)
				})

				ui.Show(hasSelectedRow, func() {
					dynamicActionButton(func() string {
						idx := tab.SelectedRow.Get()
						if idx >= 0 && idx < len(d.ListItems) {
							return fmt.Sprintf("保存索引 #%d", d.ListItems[idx].Index)
						}
						return "保存索引"
					}).Disabled(isReadOnly).OnClick(func() {
						idx := tab.SelectedRow.Peek()
						if idx >= 0 && idx < len(d.ListItems) {
							app.lsetElementAsync(tab, d.Key, d.ListItems[idx].Index, tab.EditFieldVal.Peek())
						}
					})
					actionButton("删除行").Style(s.TextColor(colDanger)).Disabled(isReadOnly).OnClick(func() {
						idx := tab.SelectedRow.Peek()
						if idx >= 0 && idx < len(d.ListItems) {
							app.lremElementAsync(tab, d.Key, d.ListItems[idx].Value)
						}
					})
				})
			})

			cols := []ui.TableColumn{
				{Title: "索引", Width: 100, Fixed: true},
				{Title: "元素值", Width: 0},
			}
			rows := make([]indexedListItem, len(d.ListItems))
			for i, item := range d.ListItems {
				rows[i] = indexedListItem{index: i, item: item}
			}
			sel := ui.NewSelector(tab.SelectedRow)

			ui.Table(
				rows,
				func(it indexedListItem) int { return it.index },
				cols,
				func(it indexedListItem, col int) {
					switch col {
					case 0:
						ui.Text(strconv.FormatInt(it.item.Index, 10)).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.FontWeight(s.Bold),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colAccent) }),
						)
					case 1:
						ui.Text(it.item.Value).Style(
							s.FontSize(12),
							s.SingleLine(true),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextPrimary) }),
						)
					}
				},
			).
				Select(tab.SelectedRow).
				OnChange(func() {
					idx := tab.SelectedRow.Peek()
					if idx >= 0 && idx < len(d.ListItems) {
						tab.EditFieldVal.Set(d.ListItems[idx].Value)
					}
				}).
				Style(s.Grow(1), s.Width(s.Fill))

			ui.Show(hasSelectedRow, func() {
				app.renderSubValueInspector(func() string {
					idx := tab.SelectedRow.Get()
					if idx >= 0 && idx < len(d.ListItems) {
						return fmt.Sprintf("编辑列表索引 #%d", d.ListItems[idx].Index)
					}
					return "编辑列表索引"
				}, tab.EditFieldVal)
			})
		})
}

// renderSetEditor 绘制 Set 无序集合成员搜索、SADD 新增、成员替换与 SREM 移除面板
func (app *Application) renderSetEditor(tab *WorkspaceTab, d *model.KeyDetail) {
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Grow(1), s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text("Set 成员 · "+strconv.Itoa(len(d.SetItems))).Style(styleHeading13)
				ui.TextInput(tab.SubFilterInput).
					Placeholder("SSCAN 搜索集合成员").
					OnSubmit(func() {
						app.ReloadKeyTabAsync(tab)
					}).
					Label("搜索成员").
					Style(s.Width(240))
				actionButton("搜索").OnClick(func() {
					app.ReloadKeyTabAsync(tab)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
				ui.Field("成员值", func() {
					ui.TextInput(tab.EditFieldVal).Disabled(isReadOnly).Style(s.Width(s.Fill))
				}).Style(s.Grow(1), s.MinWidth(240))
				primaryActionButton("添加成员 (SADD)").Disabled(isReadOnly).OnClick(func() {
					val := tab.EditFieldVal.Peek()
					if strings.TrimSpace(val) != "" {
						app.saddMemberAsync(tab, d.Key, "", val)
					}
				})
				ui.Show(func() bool { return tab.EditOriginalKey.Get() != "" }, func() {
					actionButton("替换成员").Disabled(isReadOnly).OnClick(func() {
						app.saddMemberAsync(tab, d.Key, tab.EditOriginalKey.Peek(), tab.EditFieldVal.Peek())
					})
					actionButton("移除成员").Style(s.TextColor(colDanger)).Disabled(isReadOnly).OnClick(func() {
						app.sremMemberAsync(tab, d.Key, tab.EditOriginalKey.Peek())
					})
				})
			})

			cols := []ui.TableColumn{
				{Title: "#", Width: 70, Fixed: true},
				{Title: "成员值", Width: 0, Sortable: true},
			}
			rows := make([]indexedSetMember, len(d.SetItems))
			for i, m := range d.SetItems {
				rows[i] = indexedSetMember{index: i, member: m}
			}
			sel := ui.NewSelector(tab.SelectedRow)

			ui.Table(
				rows,
				func(it indexedSetMember) int { return it.index },
				cols,
				func(it indexedSetMember, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(it.index+1)).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextSecondary) }),
						)
					case 1:
						ui.Text(it.member).Style(
							s.FontSize(12),
							s.SingleLine(true),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextPrimary) }),
						)
					}
				},
			).
				Select(tab.SelectedRow).
				OnChange(func() {
					idx := tab.SelectedRow.Peek()
					if idx >= 0 && idx < len(d.SetItems) {
						tab.EditOriginalKey.Set(d.SetItems[idx])
						tab.EditFieldVal.Set(d.SetItems[idx])
					}
				}).
				Style(s.Grow(1), s.Width(s.Fill))

			ui.Show(func() bool { return tab.EditOriginalKey.Get() != "" }, func() {
				app.renderSubValueInspector(func() string { return "当前选中集合成员" }, tab.EditFieldVal)
			})
		})
}

// renderZSetEditor 绘制 Sorted Set (ZSet) 成员与分值表格、ZADD 更新与 ZREM 移除面板
func (app *Application) renderZSetEditor(tab *WorkspaceTab, d *model.KeyDetail) {
	c := ui.Current()
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Grow(1), s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text("ZSet 成员 · "+strconv.Itoa(len(d.ZSetItems))).Style(styleHeading13)
				ui.TextInput(tab.SubFilterInput).
					Placeholder("ZSCAN 搜索成员").
					OnSubmit(func() {
						app.ReloadKeyTabAsync(tab)
					}).
					Label("搜索成员").
					Style(s.Width(240))
				actionButton("搜索").OnClick(func() {
					app.ReloadKeyTabAsync(tab)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
				ui.Field("Score", func() {
					ui.TextInput(tab.EditZSetScore).Placeholder("1.0").Disabled(isReadOnly).Style(s.Width(120))
				})
				ui.Field("成员值", func() {
					ui.TextInput(tab.EditFieldVal).Disabled(isReadOnly).Style(s.Width(s.Fill))
				}).Style(s.Grow(1), s.MinWidth(220))

				primaryActionButton("新增 / 更新 (ZADD)").Disabled(isReadOnly).OnClick(func() {
					score, err := strconv.ParseFloat(strings.TrimSpace(tab.EditZSetScore.Peek()), 64)
					if err != nil {
						c.Toast("Score 必须是合法的浮点数")
					} else if val := tab.EditFieldVal.Peek(); strings.TrimSpace(val) != "" {
						app.zaddMemberAsync(tab, d.Key, tab.EditOriginalKey.Peek(), val, score)
					}
				})
				ui.Show(func() bool { return tab.EditOriginalKey.Get() != "" }, func() {
					actionButton("删除成员").Style(s.TextColor(colDanger)).Disabled(isReadOnly).OnClick(func() {
						app.zremMemberAsync(tab, d.Key, tab.EditOriginalKey.Peek())
					})
				})
			})

			cols := []ui.TableColumn{
				{Title: "Rank", Width: 65, Fixed: true},
				{Title: "Score", Width: 140, Sortable: true},
				{Title: "成员值", Width: 0, Sortable: true},
			}
			rows := make([]indexedZSetMember, len(d.ZSetItems))
			for i, item := range d.ZSetItems {
				rows[i] = indexedZSetMember{index: i, item: item}
			}
			sel := ui.NewSelector(tab.SelectedRow)

			ui.Table(
				rows,
				func(it indexedZSetMember) int { return it.index },
				cols,
				func(it indexedZSetMember, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(it.item.Rank)).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextSecondary) }),
						)
					case 1:
						ui.Text(strconv.FormatFloat(it.item.Score, 'f', -1, 64)).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.FontWeight(s.Bold),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colAccent) }),
						)
					case 2:
						ui.Text(it.item.Member).Style(
							s.FontSize(12),
							s.SingleLine(true),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextPrimary) }),
						)
					}
				},
			).
				Select(tab.SelectedRow).
				OnChange(func() {
					idx := tab.SelectedRow.Peek()
					if idx >= 0 && idx < len(d.ZSetItems) {
						chosen := d.ZSetItems[idx]
						tab.EditOriginalKey.Set(chosen.Member)
						tab.EditFieldVal.Set(chosen.Member)
						tab.EditZSetScore.Set(strconv.FormatFloat(chosen.Score, 'f', -1, 64))
					}
				}).
				Style(s.Grow(1), s.Width(s.Fill))

			ui.Show(func() bool { return tab.EditOriginalKey.Get() != "" }, func() {
				app.renderSubValueInspector(func() string {
					return "当前选中 ZSet 成员 (Score=" + tab.EditZSetScore.Get() + ")"
				}, tab.EditFieldVal)
			})
		})
}

// renderStreamEditor 绘制 Stream 消息流列表、XADD 消息发布、XDEL 删除与消费组摘要视图
func (app *Application) renderStreamEditor(tab *WorkspaceTab, d *model.KeyDetail) {
	isReadOnly := func() bool { return app.keyDetailReadOnly(tab) }

	ui.Column().
		Style(s.Grow(1), s.Width(s.Fill), styleCardPad14).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				ui.Text("Stream 消息 · "+strconv.Itoa(len(d.StreamItems))).Style(styleHeading13)
			})

			hasSelectedRow := ui.NewMemo(func() bool {
				idx := tab.SelectedRow.Get()
				return idx >= 0 && idx < len(d.StreamItems)
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
				ui.Field("消息 ID", func() {
					ui.TextInput(tab.EditFieldKey).Placeholder("*").Disabled(isReadOnly).Style(s.Width(150))
				})
				ui.Field("字段内容", func() {
					ui.TextInput(tab.EditFieldVal).Placeholder(`JSON 或普通文本`).Disabled(isReadOnly).Style(s.Width(s.Fill))
				}).Style(s.Grow(1), s.MinWidth(240))

				primaryActionButton("投递消息 (XADD)").Disabled(isReadOnly).OnClick(func() {
					app.xaddEntryAsync(tab, d.Key, tab.EditFieldKey.Peek(), tab.EditFieldVal.Peek())
				})
				ui.Show(hasSelectedRow, func() {
					actionButton("删除消息").Style(s.TextColor(colDanger)).Disabled(isReadOnly).OnClick(func() {
						idx := tab.SelectedRow.Peek()
						if idx >= 0 && idx < len(d.StreamItems) {
							app.xdelEntryAsync(tab, d.Key, d.StreamItems[idx].ID)
						}
					})
				})
			})

			// 若存在 Consumer Groups，展示消费组信息条
			if len(d.StreamGroups) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
					for _, g := range d.StreamGroups {
						ui.Row().
							Style(s.Background(colElevatedBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(4), s.Padding(4, 8, 4, 8)).
							Children(func() {
								info := fmt.Sprintf("消费组 [%s]: Consumers=%d, Pending=%d, LastID=%s", g.Name, g.Consumers, g.Pending, g.LastDeliveredID)
								ui.Text(info).Style(s.FontSize(11), s.TextColor(colTextSecondary))
							})
					}
				})
			}

			cols := []ui.TableColumn{
				{Title: "消息 ID", Width: 190, Fixed: true},
				{Title: "字段内容", Width: 0},
			}
			rows := make([]indexedStreamEntry, len(d.StreamItems))
			for i, item := range d.StreamItems {
				rows[i] = indexedStreamEntry{index: i, id: item.ID, fieldsJSON: item.FieldsJson}
			}
			sel := ui.NewSelector(tab.SelectedRow)

			ui.Table(
				rows,
				func(it indexedStreamEntry) int { return it.index },
				cols,
				func(it indexedStreamEntry, col int) {
					switch col {
					case 0:
						ui.Text(it.id).Style(
							s.Font("Consolas"),
							s.FontSize(12),
							s.FontWeight(s.Bold),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colAccent) }),
						)
					case 1:
						ui.Text(it.fieldsJSON).Style(
							s.FontSize(12),
							s.SingleLine(true),
							s.TextColor(func() s.Color { return keyCellTextColor(sel.Is(it.index), colTextPrimary) }),
						)
					}
				},
			).
				Select(tab.SelectedRow).
				OnChange(func() {
					idx := tab.SelectedRow.Peek()
					if idx >= 0 && idx < len(d.StreamItems) {
						raw := d.StreamItems[idx].FieldsJson
						if pretty, err := util.FormatValue(raw, util.FormatJSON); err == nil {
							tab.EditFieldVal.Set(pretty)
						} else {
							tab.EditFieldVal.Set(raw)
						}
					}
				}).
				Style(s.Grow(1), s.Width(s.Fill))

			ui.Show(hasSelectedRow, func() {
				app.renderSubValueInspector(func() string {
					idx := tab.SelectedRow.Get()
					if idx >= 0 && idx < len(d.StreamItems) {
						return "Stream 消息详情 ID: " + d.StreamItems[idx].ID
					}
					return "Stream 消息详情"
				}, tab.EditFieldVal)
			})
		})
}

func keyCellTextColor(selected bool, normal s.Color) s.Color {
	if selected {
		return s.Palette.AccentText
	}
	return normal
}

// renderSubValueInspector 在表格底部渲染选中行的值详情与 JSON 美化检查器
func (app *Application) renderSubValueInspector(titleFn func() string, valueSig *ui.Signal[string]) {
	c := ui.Current()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(190), s.Background(colElevatedBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(6), s.Padding(8), s.Gap(6)).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(titleFn).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
				ui.Row().Style(s.Gap(6)).Children(func() {
					actionButton("JSON 美化").OnClick(func() {
						if pretty, err := util.FormatValue(valueSig.Peek(), util.FormatJSON); err == nil {
							valueSig.Set(pretty)
						}
					})
					actionButton("JSON 压缩").OnClick(func() {
						if compact, err := util.CompactJSON(valueSig.Peek()); err == nil {
							valueSig.Set(compact)
						}
					})
					actionButton("复制值").OnClick(func() {
						c.WriteClipboard(valueSig.Peek())
						c.Toast("已复制选中项内容")
					})
				})
			})
			ui.TextArea(valueSig).Style(s.Grow(1), s.Width(s.Fill), s.Font("Consolas"))
		})
}

// --- 异步写操作实现 ---

// renameKeyAsync 异步执行 RENAME 并刷新左侧键树与当前标签页
func (app *Application) renameKeyAsync(tab *WorkspaceTab, oldKey, newKey string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.RenameKey(ctx, oldKey, newKey)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				app.SetStatus("重命名失败: %v", err)
				return
			}
			tab.KeyRenameInput.Set(newKey)
			tab.Title.Set(keyTabTitle(newKey))
			if cur := tab.Detail.Peek(); cur != nil {
				updated := *cur
				updated.Key = newKey
				tab.Detail.Set(&updated)
			}
			app.ScanKeysAsync(tab.ConnID, true, false)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// updateTTLAsync 异步更新 Key 的过期时间
func (app *Application) updateTTLAsync(tab *WorkspaceTab, key string, ttlSec int64) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.UpdateKeyTTL(ctx, key, ttlSec)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// saveStringValueAsync 异步保存修改后的 String 键值
func (app *Application) saveStringValueAsync(tab *WorkspaceTab, key, val string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.SetStringValue(ctx, key, val)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			app.ReloadKeyTabAsync(tab)
			app.SetStatus("已保存键 [%s] 的新内容", key)
		})
	}()
}

// hsetFieldAsync 异步新增或修改 Hash 字段（支持字段 TTL）
func (app *Application) hsetFieldAsync(tab *WorkspaceTab, key, oldField, newField, val string, fieldTTL int64) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.HSetField(ctx, key, oldField, newField, val, fieldTTL)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.EditOriginalKey.Set(newField)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// hdelFieldAsync 异步删除 Hash 指定字段
func (app *Application) hdelFieldAsync(tab *WorkspaceTab, key, field string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.HDelField(ctx, key, field)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.SelectedRow.Set(-1)
			tab.EditOriginalKey.Set("")
			tab.EditFieldKey.Set("")
			tab.EditFieldVal.Set("")
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// pushListAsync 异步向 List 头部或尾部推入新元素
func (app *Application) pushListAsync(tab *WorkspaceTab, key, val string, left bool) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.PushListElement(ctx, key, val, left)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// lsetElementAsync 异步更新 List 指定索引的元素值
func (app *Application) lsetElementAsync(tab *WorkspaceTab, key string, index int64, val string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.LSetElement(ctx, key, index, val)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// lremElementAsync 异步从 List 中删除匹配元素
func (app *Application) lremElementAsync(tab *WorkspaceTab, key, val string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.LRemElement(ctx, key, val)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.SelectedRow.Set(-1)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// saddMemberAsync 异步添加或替换 Set 成员
func (app *Application) saddMemberAsync(tab *WorkspaceTab, key, oldMember, newMember string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.SAddOrReplaceMember(ctx, key, oldMember, newMember)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.EditOriginalKey.Set(newMember)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// sremMemberAsync 异步移除 Set 成员
func (app *Application) sremMemberAsync(tab *WorkspaceTab, key, member string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.SRemMember(ctx, key, member)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.SelectedRow.Set(-1)
			tab.EditOriginalKey.Set("")
			tab.EditFieldVal.Set("")
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// zaddMemberAsync 异步添加或修改 ZSet 成员及分值
func (app *Application) zaddMemberAsync(tab *WorkspaceTab, key, oldMember, newMember string, score float64) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.ZAddOrReplaceMember(ctx, key, oldMember, newMember, score)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.EditOriginalKey.Set(newMember)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// zremMemberAsync 异步移除 ZSet 成员
func (app *Application) zremMemberAsync(tab *WorkspaceTab, key, member string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.ZRemMember(ctx, key, member)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.SelectedRow.Set(-1)
			tab.EditOriginalKey.Set("")
			tab.EditFieldVal.Set("")
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// xaddEntryAsync 异步向 Stream 投递新消息
func (app *Application) xaddEntryAsync(tab *WorkspaceTab, key, entryID, fieldOrJSON string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	if strings.TrimSpace(entryID) == "" {
		entryID = "*"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_, err := rt.Client.XAddStreamEntry(ctx, key, entryID, fieldOrJSON, fieldOrJSON)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// xdelEntryAsync 异步删除 Stream 指定消息
func (app *Application) xdelEntryAsync(tab *WorkspaceTab, key, entryID string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected.Peek() || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.XDelStreamEntry(ctx, key, entryID)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg.Set(err.Error())
				return
			}
			tab.SelectedRow.Set(-1)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}
