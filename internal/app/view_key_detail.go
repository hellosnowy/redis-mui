package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/util"
)

// OpenAndLoadKeyTab 打开或切换到指定 Key 的详情标签页，并在后台异步加载最新键值与元数据
func (app *Application) OpenAndLoadKeyTab(connID string, key string) {
	cfg, ok := app.findConnectionConfig(connID)
	if !ok {
		return
	}
	rt := app.ensureRuntime(connID)
	if !rt.Connected || rt.Client == nil {
		app.SetStatus("连接尚未就绪")
		return
	}

	tabID := fmt.Sprintf("key:%s:%d:%s", connID, rt.Client.CurrentDB, key)
	var targetTab *WorkspaceTab
	for idx, t := range app.Tabs {
		if t.ID == tabID {
			targetTab = t
			app.activateTab(idx)
			break
		}
	}

	if targetTab == nil {
		shortTitle := keyTabTitle(key)
		targetTab = &WorkspaceTab{
			ID:               tabID,
			Title:            shortTitle,
			Kind:             TabKindKeyDetail,
			ConnID:           connID,
			ConnName:         cfg.Name,
			DB:               rt.Client.CurrentDB,
			KeyRenameInput:   key,
			StringFormatMode: string(util.FormatPlainText),
			SelectedRow:      -1,
			EditFieldTTL:     "-1",
			EditZSetScore:    "1.0",
		}
		app.Tabs = append(app.Tabs, targetTab)
		app.activateTab(len(app.Tabs) - 1)
	}

	app.ReloadKeyTabAsync(targetTab)
}

// ReloadKeyTabAsync 异步刷新指定 Key 标签页的数据内容与内存占用
func (app *Application) ReloadKeyTabAsync(tab *WorkspaceTab) {
	if tab == nil {
		return
	}
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		tab.ErrorMsg = "Redis 连接已断开"
		return
	}

	keyToLoad := tab.KeyRenameInput
	if tab.Detail != nil && tab.Detail.Key != "" {
		keyToLoad = tab.Detail.Key
	}
	subFilter := tab.SubFilterInput
	tab.Loading = true
	tab.ErrorMsg = ""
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
			tab.Loading = false
			if err != nil {
				tab.ErrorMsg = err.Error()
				app.SetStatus("加载键 [%s] 失败: %v", keyToLoad, err)
				return
			}
			applyLoadedKeyDetail(tab, detail)
			if detail.Type == model.KeyTypeString {
				// 若内容看起来像 JSON 对象或数组且尚未手动切换格式，自动美化为 JSON 预览
				trimmed := strings.TrimSpace(detail.StringVal)
				if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
					(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
					if formatted, fErr := util.FormatValue(detail.StringVal, util.FormatJSON); fErr == nil {
						tab.StringFormatMode = string(util.FormatJSON)
						tab.StringEditorText = formatted
						tab.FormatErrMsg = ""
						app.SetStatus("已加载键 [%s] (自动识别为 JSON)", detail.Key)
						return
					}
				}
				formatted, fErr := util.FormatValue(detail.StringVal, util.FormatMode(tab.StringFormatMode))
				tab.StringEditorText = formatted
				if fErr != nil {
					tab.FormatErrMsg = fErr.Error()
				} else {
					tab.FormatErrMsg = ""
				}
			}
			app.SetStatus("已刷新键 [%s] (%s, TTL=%ds, Memory=%s)", detail.Key, strings.ToUpper(string(detail.Type)), detail.TTL, util.FormatBytes(detail.MemoryBytes))
		})
	}()
}

// applyLoadedKeyDetail 更新数据时清理旧行的编辑身份，避免把旧值写入新结果行。
func applyLoadedKeyDetail(tab *WorkspaceTab, detail *model.KeyDetail) {
	tab.Detail = detail
	tab.KeyRenameInput = detail.Key
	tab.KeyTTLInput = strconv.FormatInt(detail.TTL, 10)
	tab.SelectedRow = -1
	tab.EditOriginalKey = ""
	tab.EditFieldKey = ""
	tab.EditFieldVal = ""
	tab.EditFieldTTL = "-1"
	tab.EditZSetScore = "1.0"
}

func keyTabTitle(key string) string {
	runes := []rune(key)
	if len(runes) > 22 {
		return "…" + string(runes[len(runes)-19:])
	}
	return key
}

func (app *Application) keyDetailReadOnly(tab *WorkspaceTab) bool {
	cfg, ok := app.findConnectionConfig(tab.ConnID)
	return ok && cfg.ReadOnly
}

// renderKeyDetailTab 绘制右侧键详情与六大类型编辑器视图
func (app *Application) renderKeyDetailTab(c *ui.Context, pal Palette, tab *WorkspaceTab) {
	if tab.Loading && tab.Detail == nil {
		ui.Column(c).Fill().Center().Gap(10).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "正在加载键值与内存元数据...").FontSize(13).TextColor(pal.TextSecondary)
		})
		return
	}

	if tab.ErrorMsg != "" {
		ui.Row(c).
			FillWidth().
			Background(pal.Danger.Alpha(0.15).Over(pal.CardBg)).
			Border(1, pal.Danger).
			Radius(6).
			Padding(10).
			Justify(ui.SpaceBetween).
			AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, "错误: "+tab.ErrorMsg).FontSize(12).TextColor(pal.Danger)
				if actionButton(c, "重试").Clicked() {
					app.ReloadKeyTabAsync(tab)
				}
			})
	}

	if tab.Detail == nil {
		return
	}
	d := tab.Detail
	windowWidth, windowHeight := c.Size()
	contentHeight := max(float32(620), windowHeight-205)
	// 窄窗口的表单会换行，保留表格和选中值编辑区各自的可见高度。
	if d.Type != model.KeyTypeString && windowWidth-app.SidebarWidth < 800 {
		contentHeight = max(contentHeight, 840)
	}

	ui.Scroll(c).Key("key-detail:" + tab.ID).Fill().Children(func() {
		ui.Column(c).FillWidth().Height(contentHeight).Gap(10).Children(func() {
			// 1. 顶部通用元数据操作栏（类型徽章、Key 名称重命名、TTL 修改、内存占用、复制、刷新、删除）
			app.renderKeyMetadataBar(c, pal, tab, d)

			// 2. 根据具体 Redis 数据类型分发对应的专用编辑器
			switch d.Type {
			case model.KeyTypeString:
				app.renderStringEditor(c, pal, tab, d)
			case model.KeyTypeHash:
				app.renderHashEditor(c, pal, tab, d)
			case model.KeyTypeList:
				app.renderListEditor(c, pal, tab, d)
			case model.KeyTypeSet:
				app.renderSetEditor(c, pal, tab, d)
			case model.KeyTypeZSet:
				app.renderZSetEditor(c, pal, tab, d)
			case model.KeyTypeStream:
				app.renderStreamEditor(c, pal, tab, d)
			default:
				ui.Text(c, fmt.Sprintf("暂不支持的数据类型视图: %s", d.Type)).TextColor(pal.TextSecondary)
			}
		})
	})
}

// renderKeyMetadataBar 绘制键头部元数据操作条（复刻 ARDM 顶部 Key 栏）
func (app *Application) renderKeyMetadataBar(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				RenderTypeBadge(c, d.Type)
				ui.Text(c, "键元数据").FontSize(14).Bold().TextColor(pal.TextPrimary)
				if readOnly {
					ui.Text(c, "只读连接").FontSize(11).TextColor(pal.Warning)
				}
			})

			ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.End).Children(func() {
				ui.Field(c, "Key 名称", func() {
					ui.TextInput(c, &tab.KeyRenameInput).Placeholder("Key 名称").FillWidth().Disabled(readOnly)
				}).Grow(2).Basis(220).MinWidth(220)
				ui.Toolbar(c, func() {
					if tab.KeyRenameInput != d.Key && strings.TrimSpace(tab.KeyRenameInput) != "" {
						if primaryActionButton(c, "重命名").Disabled(readOnly).Clicked() {
							app.renameKeyAsync(tab, d.Key, strings.TrimSpace(tab.KeyRenameInput))
						}
					}
					if actionButton(c, "复制键名").Clicked() {
						c.WriteClipboard(d.Key)
						c.Toast("已复制 Key 名称到剪贴板")
					}
					if actionButton(c, "刷新").Clicked() {
						app.ReloadKeyTabAsync(tab)
					}
					ui.Spacer(c)
					if actionButton(c, "删除 Key").TextColor(pal.Danger).Disabled(readOnly).Clicked() {
						app.deleteSingleKeyAsync(tab, d.Key)
					}
				}).Grow(1).Basis(180).MinWidth(180).Label("键操作")

				// TTL 输入与提交保持为一组，只有整组放不下时才换行。
				ui.Row(c).Gap(10).AlignItems(ui.End).Shrink(0).Children(func() {
					ui.Field(c, "TTL 秒（-1 永不过期）", func() {
						ui.TextInput(c, &tab.KeyTTLInput).Width(130).Disabled(readOnly)
					})
					if actionButton(c, "设置 TTL").Disabled(readOnly).Clicked() {
						ttlVal, err := strconv.ParseInt(strings.TrimSpace(tab.KeyTTLInput), 10, 64)
						if err != nil {
							c.Toast("请输入合法的整数秒数（-1 表示永不过期）")
						} else {
							app.updateTTLAsync(tab, d.Key, ttlVal)
						}
					}
				})
			})

			// 第二行：统计摘要信息（所属连接、数据库、内存占用、元素长度、最后刷新时间）
			ui.Row(c).FillWidth().Gap(14).Wrap().Children(func() {
				ui.Text(c, "连接: "+tab.ConnName).FontSize(11).TextColor(pal.TextSecondary).Tooltip(tab.ConnName)
				ui.Text(c, fmt.Sprintf("DB%d", tab.DB)).Font("Consolas").FontSize(11).TextColor(pal.TextSecondary)
				ui.Text(c, "内存: "+util.FormatBytes(d.MemoryBytes)).FontSize(11).TextColor(pal.TextSecondary)
				ui.Text(c, fmt.Sprintf("元素: %d", d.Length)).Font("Consolas").FontSize(11).TextColor(pal.TextSecondary)
				ui.Text(c, "更新于: "+d.LoadedAt.Format("15:04:05")).Font("Consolas").FontSize(11).TextColor(pal.TextSecondary)
			})
		})
}

// renderStringEditor 绘制 String 类型键值查看与多格式（Text/JSON/Hex/Base64）编辑器
func (app *Application) renderStringEditor(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		Grow(1).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.End).Children(func() {
				modes := util.AllFormatModes()
				ui.Field(c, "格式", func() {
					if ui.Select(c, &tab.StringFormatMode, modes).Width(125).Changed() {
						formatted, err := util.FormatValue(d.StringVal, util.FormatMode(tab.StringFormatMode))
						tab.StringEditorText = formatted
						if err != nil {
							tab.FormatErrMsg = err.Error()
						} else {
							tab.FormatErrMsg = ""
						}
					}
				})
				ui.Toolbar(c, func() {
					if actionButton(c, "JSON 美化").Clicked() {
						if pretty, err := util.FormatValue(tab.StringEditorText, util.FormatJSON); err == nil {
							tab.StringEditorText = pretty
							tab.FormatErrMsg = ""
						} else {
							tab.FormatErrMsg = err.Error()
						}
					}
					if actionButton(c, "JSON 压缩").Clicked() {
						if compact, err := util.CompactJSON(tab.StringEditorText); err == nil {
							tab.StringEditorText = compact
							tab.FormatErrMsg = ""
						} else {
							tab.FormatErrMsg = err.Error()
						}
					}
					if actionButton(c, "还原初始值").Clicked() {
						tab.StringEditorText = d.StringVal
						tab.StringFormatMode = string(util.FormatPlainText)
						tab.FormatErrMsg = ""
					}
					ui.Spacer(c)
					if actionButton(c, "复制内容").Clicked() {
						c.WriteClipboard(tab.StringEditorText)
						c.Toast("已复制内容到剪贴板")
					}
				}).Grow(1).MinWidth(0).Label("字符串格式工具")
				if primaryActionButton(c, "保存 (SET)").Disabled(readOnly).Clicked() {
					app.saveStringValueAsync(tab, d.Key, tab.StringEditorText)
				}
			})

			if tab.FormatErrMsg != "" {
				ui.Text(c, "提示: "+tab.FormatErrMsg).FontSize(11).TextColor(pal.Warning)
			}

			// 多行内容编辑框
			ui.TextArea(c, &tab.StringEditorText).
				Grow(1).
				FillWidth().
				Font("Consolas")
		})
}

// renderHashEditor 绘制 Hash 类型字段分页表格、字段级 TTL 显示（Redis 7.4+）及增删改面板
func (app *Application) renderHashEditor(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		Grow(1).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "Hash 字段 · "+strconv.Itoa(len(d.HashItems))).FontSize(13).Bold().TextColor(pal.TextPrimary)
				ui.Field(c, "搜索字段", func() {
					if ui.TextInput(c, &tab.SubFilterInput).
						Placeholder("HSCAN 搜索字段名 (例如 profile*)").
						Width(240).
						Submitted() {
						app.ReloadKeyTabAsync(tab)
					}
				})
				if actionButton(c, "过滤字段").Clicked() {
					app.ReloadKeyTabAsync(tab)
				}
			})

			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.End).Children(func() {
				ui.Field(c, "字段名", func() {
					ui.TextInput(c, &tab.EditFieldKey).FillWidth().Disabled(readOnly)
				}).Width(180)
				ui.Field(c, "字段值", func() {
					ui.TextInput(c, &tab.EditFieldVal).FillWidth().Placeholder("支持 JSON").Disabled(readOnly)
				}).Grow(1).MinWidth(220)
				ui.Field(c, "字段 TTL 秒", func() {
					ui.TextInput(c, &tab.EditFieldTTL).Placeholder("-1").Width(100).Disabled(readOnly)
				})

				btnLabel := "+ 新增 / 保存字段 (HSET)"
				if tab.EditOriginalKey != "" {
					btnLabel = "保存字段修改"
				}
				if primaryActionButton(c, btnLabel).Disabled(readOnly).Clicked() {
					fKey := strings.TrimSpace(tab.EditFieldKey)
					if fKey == "" {
						c.Toast("Hash 字段名不能为空")
					} else {
						fTTL, _ := strconv.ParseInt(strings.TrimSpace(tab.EditFieldTTL), 10, 64)
						app.hsetFieldAsync(tab, d.Key, tab.EditOriginalKey, fKey, tab.EditFieldVal, fTTL)
					}
				}
				if tab.EditOriginalKey != "" {
					if actionButton(c, "取消选中").Clicked() {
						tab.EditOriginalKey = ""
						tab.EditFieldKey = ""
						tab.EditFieldVal = ""
						tab.EditFieldTTL = "-1"
						tab.SelectedRow = -1
					}
				}
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(d.HashItems) {
					selItem := d.HashItems[tab.SelectedRow]
					if actionButton(c, "删除字段").TextColor(pal.Danger).Disabled(readOnly).Clicked() {
						app.hdelFieldAsync(tab, d.Key, selItem.Field)
					}
				}
			})

			// Hash 字段虚拟化表格（含 Redis 7.4+ 字段 TTL 列）
			cols := []ui.TableColumn{
				{Title: "#", Width: 55, Fixed: true},
				{Title: "Field (字段名)", Width: 220, Sortable: true},
				{Title: "Value (字段值)", Width: 0, Sortable: true},
				{Title: "Field TTL (s)", Width: 110, Align: ui.End},
			}
			items := d.HashItems
			tab.TableState.Selected = &tab.SelectedRow

			if ui.Table(c, &tab.TableState, cols, len(items), func(row, col int) {
				if row < 0 || row >= len(items) {
					return
				}
				it := items[row]
				switch col {
				case 0:
					ui.Text(c, strconv.Itoa(row+1)).Font("Consolas").FontSize(12).TextColor(keyCellTextColor(c, tab, row, pal.TextSecondary))
				case 1:
					ui.Text(c, it.Field).FontSize(12).Bold().SingleLine().TextColor(keyCellTextColor(c, tab, row, pal.TextPrimary))
				case 2:
					ui.Text(c, it.Value).FontSize(12).SingleLine().TextColor(keyCellTextColor(c, tab, row, pal.TextPrimary))
				case 3:
					ttlStr := "永久 (-1)"
					if it.TTL > 0 {
						ttlStr = fmt.Sprintf("%d s", it.TTL)
					}
					ui.Text(c, ttlStr).Font("Consolas").FontSize(12).TextColor(keyCellTextColor(c, tab, row, pal.TextSecondary))
				}
			}).Grow(1).FillWidth().Changed() {
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
					chosen := items[tab.SelectedRow]
					tab.EditOriginalKey = chosen.Field
					tab.EditFieldKey = chosen.Field
					tab.EditFieldVal = chosen.Value
					tab.EditFieldTTL = strconv.FormatInt(chosen.TTL, 10)
				}
			}

			// 底部选中字段多行详情预览与编辑区
			if tab.EditFieldKey != "" {
				app.renderSubValueInspector(c, pal, "当前编辑字段: "+tab.EditFieldKey, &tab.EditFieldVal)
			}
		})
}

// renderListEditor 绘制 List 类型元素表格、LPUSH/RPUSH 插入、LSET 修改与 LREM 删除面板
func (app *Application) renderListEditor(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		Grow(1).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "List 元素 · "+strconv.Itoa(len(d.ListItems))).FontSize(13).Bold().TextColor(pal.TextPrimary)
				ui.Field(c, "搜索元素", func() {
					if ui.TextInput(c, &tab.SubFilterInput).
						Placeholder("过滤列表元素内容").
						Width(240).
						Submitted() {
						app.ReloadKeyTabAsync(tab)
					}
				})
				if actionButton(c, "过滤").Clicked() {
					app.ReloadKeyTabAsync(tab)
				}
			})

			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.End).Children(func() {
				ui.Field(c, "元素值", func() {
					ui.TextInput(c, &tab.EditFieldVal).FillWidth().Disabled(readOnly)
				}).Grow(1).MinWidth(240)

				if primaryActionButton(c, "头部插入 (LPUSH)").Disabled(readOnly).Clicked() {
					app.pushListAsync(tab, d.Key, tab.EditFieldVal, true)
				}
				if primaryActionButton(c, "尾部插入 (RPUSH)").Disabled(readOnly).Clicked() {
					app.pushListAsync(tab, d.Key, tab.EditFieldVal, false)
				}

				if tab.SelectedRow >= 0 && tab.SelectedRow < len(d.ListItems) {
					selItem := d.ListItems[tab.SelectedRow]
					if actionButton(c, fmt.Sprintf("保存索引 #%d", selItem.Index)).Disabled(readOnly).Clicked() {
						app.lsetElementAsync(tab, d.Key, selItem.Index, tab.EditFieldVal)
					}
					if actionButton(c, "删除行").TextColor(pal.Danger).Disabled(readOnly).Clicked() {
						app.lremElementAsync(tab, d.Key, selItem.Value)
					}
				}
			})

			cols := []ui.TableColumn{
				{Title: "索引", Width: 100, Fixed: true},
				{Title: "元素值", Width: 0},
			}
			items := d.ListItems
			tab.TableState.Selected = &tab.SelectedRow

			if ui.Table(c, &tab.TableState, cols, len(items), func(row, col int) {
				if row < 0 || row >= len(items) {
					return
				}
				it := items[row]
				switch col {
				case 0:
					ui.Text(c, strconv.FormatInt(it.Index, 10)).Font("Consolas").FontSize(12).Bold().TextColor(keyCellTextColor(c, tab, row, pal.Accent))
				case 1:
					ui.Text(c, it.Value).FontSize(12).SingleLine().TextColor(keyCellTextColor(c, tab, row, pal.TextPrimary))
				}
			}).Grow(1).FillWidth().Changed() {
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
					tab.EditFieldVal = items[tab.SelectedRow].Value
				}
			}

			if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
				app.renderSubValueInspector(c, pal, fmt.Sprintf("编辑列表索引 #%d", items[tab.SelectedRow].Index), &tab.EditFieldVal)
			}
		})
}

// renderSetEditor 绘制 Set 无序集合成员搜索、SADD 新增、成员替换与 SREM 移除面板
func (app *Application) renderSetEditor(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		Grow(1).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "Set 成员 · "+strconv.Itoa(len(d.SetItems))).FontSize(13).Bold().TextColor(pal.TextPrimary)
				ui.Field(c, "搜索成员", func() {
					if ui.TextInput(c, &tab.SubFilterInput).
						Placeholder("SSCAN 搜索集合成员").
						Width(240).
						Submitted() {
						app.ReloadKeyTabAsync(tab)
					}
				})
				if actionButton(c, "搜索").Clicked() {
					app.ReloadKeyTabAsync(tab)
				}
			})

			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.End).Children(func() {
				ui.Field(c, "成员值", func() {
					ui.TextInput(c, &tab.EditFieldVal).FillWidth().Disabled(readOnly)
				}).Grow(1).MinWidth(240)
				if primaryActionButton(c, "添加成员 (SADD)").Disabled(readOnly).Clicked() {
					if strings.TrimSpace(tab.EditFieldVal) != "" {
						app.saddMemberAsync(tab, d.Key, "", tab.EditFieldVal)
					}
				}
				if tab.EditOriginalKey != "" {
					if actionButton(c, "替换成员").Disabled(readOnly).Clicked() {
						app.saddMemberAsync(tab, d.Key, tab.EditOriginalKey, tab.EditFieldVal)
					}
					if actionButton(c, "移除成员").TextColor(pal.Danger).Disabled(readOnly).Clicked() {
						app.sremMemberAsync(tab, d.Key, tab.EditOriginalKey)
					}
				}
			})

			cols := []ui.TableColumn{
				{Title: "#", Width: 70, Fixed: true},
				{Title: "成员值", Width: 0, Sortable: true},
			}
			items := d.SetItems
			tab.TableState.Selected = &tab.SelectedRow

			if ui.Table(c, &tab.TableState, cols, len(items), func(row, col int) {
				if row < 0 || row >= len(items) {
					return
				}
				switch col {
				case 0:
					ui.Text(c, strconv.Itoa(row+1)).Font("Consolas").FontSize(12).TextColor(keyCellTextColor(c, tab, row, pal.TextSecondary))
				case 1:
					ui.Text(c, items[row]).FontSize(12).SingleLine().TextColor(keyCellTextColor(c, tab, row, pal.TextPrimary))
				}
			}).Grow(1).FillWidth().Changed() {
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
					tab.EditOriginalKey = items[tab.SelectedRow]
					tab.EditFieldVal = items[tab.SelectedRow]
				}
			}

			if tab.EditOriginalKey != "" {
				app.renderSubValueInspector(c, pal, "当前选中集合成员", &tab.EditFieldVal)
			}
		})
}

// renderZSetEditor 绘制 Sorted Set (ZSet) 成员与分值表格、ZADD 更新与 ZREM 移除面板
func (app *Application) renderZSetEditor(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		Grow(1).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "ZSet 成员 · "+strconv.Itoa(len(d.ZSetItems))).FontSize(13).Bold().TextColor(pal.TextPrimary)
				ui.Field(c, "搜索成员", func() {
					if ui.TextInput(c, &tab.SubFilterInput).
						Placeholder("ZSCAN 搜索成员").
						Width(240).
						Submitted() {
						app.ReloadKeyTabAsync(tab)
					}
				})
				if actionButton(c, "搜索").Clicked() {
					app.ReloadKeyTabAsync(tab)
				}
			})

			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.End).Children(func() {
				ui.Field(c, "Score", func() {
					ui.TextInput(c, &tab.EditZSetScore).Placeholder("1.0").Width(120).Disabled(readOnly)
				})
				ui.Field(c, "成员值", func() {
					ui.TextInput(c, &tab.EditFieldVal).FillWidth().Disabled(readOnly)
				}).Grow(1).MinWidth(220)

				if primaryActionButton(c, "新增 / 更新 (ZADD)").Disabled(readOnly).Clicked() {
					score, err := strconv.ParseFloat(strings.TrimSpace(tab.EditZSetScore), 64)
					if err != nil {
						c.Toast("Score 必须是合法的浮点数")
					} else if strings.TrimSpace(tab.EditFieldVal) != "" {
						app.zaddMemberAsync(tab, d.Key, tab.EditOriginalKey, tab.EditFieldVal, score)
					}
				}
				if tab.EditOriginalKey != "" {
					if actionButton(c, "删除成员").TextColor(pal.Danger).Disabled(readOnly).Clicked() {
						app.zremMemberAsync(tab, d.Key, tab.EditOriginalKey)
					}
				}
			})

			cols := []ui.TableColumn{
				{Title: "Rank", Width: 65, Fixed: true},
				{Title: "Score", Width: 140, Sortable: true},
				{Title: "成员值", Width: 0, Sortable: true},
			}
			items := d.ZSetItems
			tab.TableState.Selected = &tab.SelectedRow

			if ui.Table(c, &tab.TableState, cols, len(items), func(row, col int) {
				if row < 0 || row >= len(items) {
					return
				}
				it := items[row]
				switch col {
				case 0:
					ui.Text(c, strconv.Itoa(it.Rank)).Font("Consolas").FontSize(12).TextColor(keyCellTextColor(c, tab, row, pal.TextSecondary))
				case 1:
					ui.Text(c, strconv.FormatFloat(it.Score, 'f', -1, 64)).Font("Consolas").FontSize(12).Bold().TextColor(keyCellTextColor(c, tab, row, pal.Accent))
				case 2:
					ui.Text(c, it.Member).FontSize(12).SingleLine().TextColor(keyCellTextColor(c, tab, row, pal.TextPrimary))
				}
			}).Grow(1).FillWidth().Changed() {
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
					chosen := items[tab.SelectedRow]
					tab.EditOriginalKey = chosen.Member
					tab.EditFieldVal = chosen.Member
					tab.EditZSetScore = strconv.FormatFloat(chosen.Score, 'f', -1, 64)
				}
			}

			if tab.EditOriginalKey != "" {
				app.renderSubValueInspector(c, pal, "当前选中 ZSet 成员 (Score="+tab.EditZSetScore+")", &tab.EditFieldVal)
			}
		})
}

// renderStreamEditor 绘制 Stream 消息流列表、XADD 消息发布、XDEL 删除与消费组摘要视图
func (app *Application) renderStreamEditor(c *ui.Context, pal Palette, tab *WorkspaceTab, d *model.KeyDetail) {
	readOnly := app.keyDetailReadOnly(tab)
	ui.Column(c).
		Grow(1).
		FillWidth().
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(10).
		Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, "Stream 消息 · "+strconv.Itoa(len(d.StreamItems))).FontSize(13).Bold().TextColor(pal.TextPrimary)
			})

			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.End).Children(func() {
				if tab.EditFieldKey == "" {
					tab.EditFieldKey = "*"
				}
				ui.Field(c, "消息 ID", func() {
					ui.TextInput(c, &tab.EditFieldKey).Placeholder("*").Width(150).Disabled(readOnly)
				})
				ui.Field(c, "字段内容", func() {
					ui.TextInput(c, &tab.EditFieldVal).FillWidth().Placeholder(`JSON 或普通文本`).Disabled(readOnly)
				}).Grow(1).MinWidth(240)

				if primaryActionButton(c, "投递消息 (XADD)").Disabled(readOnly).Clicked() {
					app.xaddEntryAsync(tab, d.Key, tab.EditFieldKey, tab.EditFieldVal)
				}
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(d.StreamItems) {
					selID := d.StreamItems[tab.SelectedRow].ID
					if actionButton(c, "删除消息").TextColor(pal.Danger).Disabled(readOnly).Clicked() {
						app.xdelEntryAsync(tab, d.Key, selID)
					}
				}
			})

			// 若存在 Consumer Groups，展示消费组信息条
			if len(d.StreamGroups) > 0 {
				ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
					for _, g := range d.StreamGroups {
						ui.Row(c).
							Background(pal.ElevatedBg).
							Border(1, pal.Border).
							Radius(4).
							PaddingX(8).
							PaddingY(4).
							Children(func() {
								info := fmt.Sprintf("消费组 [%s]: Consumers=%d, Pending=%d, LastID=%s", g.Name, g.Consumers, g.Pending, g.LastDeliveredID)
								ui.Text(c, info).FontSize(11).TextColor(pal.TextSecondary)
							})
					}
				})
			}

			cols := []ui.TableColumn{
				{Title: "消息 ID", Width: 190, Fixed: true},
				{Title: "字段内容", Width: 0},
			}
			items := d.StreamItems
			tab.TableState.Selected = &tab.SelectedRow

			if ui.Table(c, &tab.TableState, cols, len(items), func(row, col int) {
				if row < 0 || row >= len(items) {
					return
				}
				it := items[row]
				switch col {
				case 0:
					ui.Text(c, it.ID).Font("Consolas").FontSize(12).Bold().TextColor(keyCellTextColor(c, tab, row, pal.Accent))
				case 1:
					ui.Text(c, it.FieldsJson).FontSize(12).SingleLine().TextColor(keyCellTextColor(c, tab, row, pal.TextPrimary))
				}
			}).Grow(1).FillWidth().Changed() {
				if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
					if pretty, err := util.FormatValue(items[tab.SelectedRow].FieldsJson, util.FormatJSON); err == nil {
						tab.EditFieldVal = pretty
					} else {
						tab.EditFieldVal = items[tab.SelectedRow].FieldsJson
					}
				}
			}

			if tab.SelectedRow >= 0 && tab.SelectedRow < len(items) {
				app.renderSubValueInspector(c, pal, "Stream 消息详情 ID: "+items[tab.SelectedRow].ID, &tab.EditFieldVal)
			}
		})
}

func keyCellTextColor(c *ui.Context, tab *WorkspaceTab, row int, normal ui.Color) ui.Color {
	if tab.SelectedRow == row {
		return c.Theme().AccentText
	}
	return normal
}

// renderSubValueInspector 在表格底部渲染选中行的值详情与 JSON 美化检查器
func (app *Application) renderSubValueInspector(c *ui.Context, pal Palette, title string, valuePtr *string) {
	ui.Column(c).
		FillWidth().
		Height(190).
		Background(pal.ElevatedBg).
		Border(1, pal.Border).
		Radius(6).
		Padding(8).
		Gap(6).
		Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(12).Bold().TextColor(pal.TextPrimary)
				ui.Row(c).Gap(6).Children(func() {
					if actionButton(c, "JSON 美化").Clicked() {
						if pretty, err := util.FormatValue(*valuePtr, util.FormatJSON); err == nil {
							*valuePtr = pretty
						}
					}
					if actionButton(c, "JSON 压缩").Clicked() {
						if compact, err := util.CompactJSON(*valuePtr); err == nil {
							*valuePtr = compact
						}
					}
					if actionButton(c, "复制值").Clicked() {
						c.WriteClipboard(*valuePtr)
						c.Toast("已复制选中项内容")
					}
				})
			})
			ui.TextArea(c, valuePtr).Grow(1).FillWidth().Font("Consolas")
		})
}

// --- 异步写操作实现 ---

// renameKeyAsync 异步执行 RENAME 并刷新左侧键树与当前标签页
func (app *Application) renameKeyAsync(tab *WorkspaceTab, oldKey, newKey string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.RenameKey(ctx, oldKey, newKey)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				app.SetStatus("重命名失败: %v", err)
				return
			}
			if tab.Detail != nil {
				tab.Detail.Key = newKey
			}
			tab.KeyRenameInput = newKey
			tab.Title = keyTabTitle(newKey)
			app.ScanKeysAsync(tab.ConnID, true, false)
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// updateTTLAsync 异步更新 Key 的过期时间
func (app *Application) updateTTLAsync(tab *WorkspaceTab, key string, ttlSec int64) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.UpdateKeyTTL(ctx, key, ttlSec)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// deleteSingleKeyAsync 异步删除当前标签页对应的 Key 并关闭标签页
func (app *Application) deleteSingleKeyAsync(tab *WorkspaceTab, key string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_, err := rt.Client.DeleteKeys(ctx, key)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			app.CloseTabByID(tab.ID)
			app.ScanKeysAsync(tab.ConnID, true, false)
			app.SetStatus("已删除键 [%s]", key)
		})
	}()
}

// saveStringValueAsync 异步保存修改后的 String 键值
func (app *Application) saveStringValueAsync(tab *WorkspaceTab, key, val string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.SetStringValue(ctx, key, val)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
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
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.HSetField(ctx, key, oldField, newField, val, fieldTTL)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.EditOriginalKey = newField
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// hdelFieldAsync 异步删除 Hash 指定字段
func (app *Application) hdelFieldAsync(tab *WorkspaceTab, key, field string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.HDelField(ctx, key, field)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.SelectedRow = -1
			tab.EditOriginalKey = ""
			tab.EditFieldKey = ""
			tab.EditFieldVal = ""
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// pushListAsync 异步向 List 头部或尾部推入新元素
func (app *Application) pushListAsync(tab *WorkspaceTab, key, val string, left bool) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.PushListElement(ctx, key, val, left)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// lsetElementAsync 异步更新 List 指定索引的元素值
func (app *Application) lsetElementAsync(tab *WorkspaceTab, key string, index int64, val string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.LSetElement(ctx, key, index, val)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// lremElementAsync 异步从 List 中删除匹配元素
func (app *Application) lremElementAsync(tab *WorkspaceTab, key, val string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.LRemElement(ctx, key, val)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.SelectedRow = -1
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// saddMemberAsync 异步添加或替换 Set 成员
func (app *Application) saddMemberAsync(tab *WorkspaceTab, key, oldMember, newMember string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.SAddOrReplaceMember(ctx, key, oldMember, newMember)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.EditOriginalKey = newMember
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// sremMemberAsync 异步移除 Set 成员
func (app *Application) sremMemberAsync(tab *WorkspaceTab, key, member string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.SRemMember(ctx, key, member)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.SelectedRow = -1
			tab.EditOriginalKey = ""
			tab.EditFieldVal = ""
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// zaddMemberAsync 异步添加或修改 ZSet 成员及分值
func (app *Application) zaddMemberAsync(tab *WorkspaceTab, key, oldMember, newMember string, score float64) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.ZAddOrReplaceMember(ctx, key, oldMember, newMember, score)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.EditOriginalKey = newMember
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// zremMemberAsync 异步移除 ZSet 成员
func (app *Application) zremMemberAsync(tab *WorkspaceTab, key, member string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.ZRemMember(ctx, key, member)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.SelectedRow = -1
			tab.EditOriginalKey = ""
			tab.EditFieldVal = ""
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// xaddEntryAsync 异步向 Stream 投递新消息
func (app *Application) xaddEntryAsync(tab *WorkspaceTab, key, entryID, fieldOrJSON string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_, err := rt.Client.XAddStreamEntry(ctx, key, entryID, fieldOrJSON, fieldOrJSON)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			app.ReloadKeyTabAsync(tab)
		})
	}()
}

// xdelEntryAsync 异步删除 Stream 指定消息
func (app *Application) xdelEntryAsync(tab *WorkspaceTab, key, entryID string) {
	rt := app.ensureRuntime(tab.ConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.XDelStreamEntry(ctx, key, entryID)
		app.RunUI(func() {
			if err != nil {
				tab.ErrorMsg = err.Error()
				return
			}
			tab.SelectedRow = -1
			app.ReloadKeyTabAsync(tab)
		})
	}()
}
