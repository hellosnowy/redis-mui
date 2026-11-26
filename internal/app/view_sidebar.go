package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/util"
)

// renderSidebar 绘制左侧连接管理器与当前活动连接的键浏览器面板
func (app *Application) renderSidebar(c *ui.Context, pal Palette) {
	ui.Column(c).
		Fill().
		Background(pal.SidebarBg).
		Padding(14).
		Gap(16).
		Children(func() {
			// 1. 顶部连接列表区域（可折叠滚动）
			ui.Column(c).
				FillWidth().
				MaxHeight(280).
				Gap(10).
				Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("Redis 连接列表 (%d)", len(app.Store.Config.Connections))).
							FontSize(12).
							Bold().
							TextColor(pal.TextSecondary)
						ui.Text(c, "Ctrl+N 新建").FontSize(11).TextColor(pal.TextSecondary)
					})

					ui.Scroll(c).FillWidth().Grow(1).Children(func() {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							for _, conn := range app.Store.Config.Connections {
								connCopy := conn
								app.renderConnectionItem(c, pal, connCopy)
							}
						})
					})
				})

			ui.Divider(c)

			// 2. 下方当前激活连接的键浏览器（Key Browser & Tree View）
			app.renderActiveKeyBrowser(c, pal)
		})
}

// renderConnectionItem 绘制单条连接卡片及其快捷操作按钮
func (app *Application) renderConnectionItem(c *ui.Context, pal Palette, conn model.ConnectionConfig) {
	rt := app.ensureRuntime(conn.ID)
	isActive := app.ActiveConnID == conn.ID

	bgColor := pal.SidebarBg
	borderColor := pal.SidebarBg
	if isActive {
		bgColor = pal.AccentSoft
		borderColor = pal.Accent
	}

	ui.Column(c).
		Key(conn.ID).
		FillWidth().
		Background(bgColor).
		Border(1, borderColor).
		Radius(6).
		Padding(10).
		Gap(8).
		Children(func() {
			// 第一行：在线状态圆点 + 分组前缀 + 连接名 + 连接/断开主按钮
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Children(func() {
					dotColor := pal.TextSecondary
					if rt.Connecting {
						dotColor = pal.Warning
					} else if rt.Connected {
						dotColor = pal.Success
					}
					ui.Box(c).Size(8, 8).Radius(4).Background(dotColor)

					displayTitle := conn.Name
					if conn.Group != "" {
						displayTitle = fmt.Sprintf("[%s] %s", conn.Group, conn.Name)
					}
					if ui.Text(c, displayTitle).
						Grow(1).
						Tooltip(displayTitle).
						FontSize(13).
						Bold().
						TextColor(pal.TextPrimary).
						SingleLine().
						Clicked() {
						app.ActiveConnID = conn.ID
						if !rt.Connected && !rt.Connecting {
							app.ConnectAndLoad(conn.ID)
						}
					}
				})

				if rt.Connecting {
					ui.Text(c, "连接中...").FontSize(11).TextColor(pal.Warning)
				} else if rt.Connected {
					if actionButton(c, "断开").Clicked() {
						app.Disconnect(conn.ID)
					}
				} else {
					if primaryActionButton(c, "连接").Clicked() {
						app.ConnectAndLoad(conn.ID)
					}
				}
			})

			// 第二行：地址摘要、特性徽章（Cluster/Sentinel/SSH/TLS/RO）与管理操作按钮
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Wrap().Gap(4).Children(func() {
				addrInfo := fmt.Sprintf("%s:%d", conn.Host, conn.Port)
				if conn.Mode != model.ModeStandalone && conn.Mode != "" {
					addrInfo += " · " + strings.ToUpper(string(conn.Mode))
				}
				if conn.SSH.Enabled {
					addrInfo += " · SSH"
				}
				if conn.TLS.Enabled {
					addrInfo += " · TLS"
				}
				if conn.ReadOnly {
					addrInfo += " · 只读"
				}
				ui.Text(c, addrInfo).Font("Consolas").FontSize(11).TextColor(pal.TextSecondary).SingleLine().Tooltip(addrInfo)
			})

			ui.Row(c).FillWidth().Children(func() {

				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					if rt.Connected {
						if actionButton(c, "CLI").Clicked() {
							app.ActiveConnID = conn.ID
							app.OpenCLITab(conn.ID)
						}
					}
					if actionButton(c, "编辑").Clicked() {
						app.OpenEditConnectionModal(conn)
					}
					if actionButton(c, "克隆").Clicked() {
						cloned := conn.Clone()
						cloned.ID = fmt.Sprintf("conn-%d", time.Now().UnixNano())
						cloned.Name = conn.Name + " (副本)"
						_ = app.Store.UpsertConnection(cloned)
						app.ensureRuntime(cloned.ID)
						app.SetStatus("已克隆连接 [%s]", cloned.Name)
					}
					if actionButton(c, "删除").Clicked() {
						app.Disconnect(conn.ID)
						_ = app.Store.DeleteConnection(conn.ID)
						if app.ActiveConnID == conn.ID {
							app.ActiveConnID = ""
						}
						app.SetStatus("已删除连接 [%s]", conn.Name)
					}
				})
			})

			if rt.LastError != "" {
				ui.Text(c, "错误: "+rt.LastError).
					FontSize(11).
					TextColor(pal.Danger).
					MaxLines(2)
			}
		})
}

// renderActiveKeyBrowser 绘制下方活动连接的数据库选择器、搜索栏、树形/列表切换及虚拟键列表
func (app *Application) renderActiveKeyBrowser(c *ui.Context, pal Palette) {
	if app.ActiveConnID == "" {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			ui.Text(c, "选择连接后浏览键空间").
				FontSize(13).
				TextColor(pal.TextSecondary)
		})
		return
	}

	cfg, exists := app.findConnectionConfig(app.ActiveConnID)
	if !exists {
		return
	}
	rt := app.ensureRuntime(app.ActiveConnID)

	ui.Column(c).
		Grow(1).
		FillWidth().
		Gap(10).
		Children(func() {
			// 顶部连接标题与未连接状态引导
			if !rt.Connected {
				ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Children(func() {
					ui.Text(c, "连接尚未就绪").
						FontSize(14).
						Bold().
						TextColor(pal.TextPrimary)
					if rt.Connecting {
						ui.Spinner(c)
						ui.Text(c, "正在建立连接并扫描键空间...").FontSize(12).TextColor(pal.TextSecondary)
					} else {
						if actionButton(c, "连接").Clicked() {
							app.ConnectAndLoad(cfg.ID)
						}
					}
				})
				return
			}

			// 管理区：危险操作独立于数据库、新建与刷新，避免误触。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "键空间").FontSize(13).Bold().TextColor(pal.TextPrimary)
				if actionButton(c, "批量删").Background(ui.Transparent).Border(0, ui.Transparent).
					TextColor(pal.Danger).Disabled(rt.Connecting || cfg.ReadOnly).Clicked() {
					app.OpenBatchDeleteModal(cfg.ID, rt.KeyPattern)
				}
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				dbOptions := make([]string, 16)
				for i := 0; i < 16; i++ {
					dbOptions[i] = formatDBOption(i, rt.DBCounts[i])
				}
				if rt.SelectedDBOption == "" && rt.Client != nil {
					rt.SelectedDBOption = formatDBOption(rt.Client.CurrentDB, rt.DBCounts[rt.Client.CurrentDB])
				}
				if ui.Select(c, &rt.SelectedDBOption, dbOptions).Grow(1).MinWidth(90).Label("数据库").Disabled(rt.Connecting).Changed() {
					newDB := parseDBIndexFromOption(rt.SelectedDBOption)
					app.SwitchDatabaseAsync(cfg.ID, newDB)
				}

				if actionButton(c, "+ 新建Key").Shrink(0).Disabled(rt.Connecting || cfg.ReadOnly).Clicked() {
					app.OpenNewKeyModal(cfg.ID, "")
				}
				if ui.Button(c, "").Label("刷新键空间").Tooltip("刷新键空间").Size(28, 28).Padding(0).Shrink(0).Children(func() {
					ui.Icon(c, actionButtonIcons["refresh"]).FontSize(14)
				}).Clicked() {
					app.ScanKeysAsync(cfg.ID, true, false)
				}
			})

			// 第 2 行：键搜索框（支持通配符 * 与精确匹配切换）
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				if ui.TextInput(c, &rt.KeyPattern).Label("搜索键名").
					Placeholder("搜索键名 (例如 user:* 或 *)").
					Grow(1).
					Submitted() {
					app.ScanKeysAsync(cfg.ID, true, false)
				}
				ui.Checkbox(c, &rt.ExactMatch, "精确")
				if actionButton(c, "搜索").Clicked() {
					app.ScanKeysAsync(cfg.ID, true, false)
				}
			})

			// 视图区只放展示方式，扫描动作在下方独立成组。
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
				if ui.Segmented(c, &rt.ViewMode, "树形", "列表").Changed() {
					rt.SelectedRowIdx = -1
				}

				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					if rt.ViewMode == 0 {
						if actionButton(c, "展开").Clicked() {
							expandAllFolders(rt.TreeRoots, rt.ExpandedFolders, true)
							rt.FlatRows = util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders)
						}
						if actionButton(c, "折叠").Clicked() {
							rt.ExpandedFolders = make(map[string]bool)
							rt.FlatRows = util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders)
						}
					}
				})
			})

			// 扫描区与加载状态相邻，完成后保留禁用按钮，避免列表位置跳动。
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if actionButton(c, "继续扫描").Grow(1).Disabled(!rt.HasMoreKeys).Clicked() {
					app.ScanKeysAsync(cfg.ID, false, false)
				}
				if actionButton(c, "批量扫描").Grow(1).Disabled(!rt.HasMoreKeys).
					Tooltip("继续扫描最多 25 批次；是否完成以游标为准").Clicked() {
					app.ScanKeysAsync(cfg.ID, false, true)
				}
			})

			// 加载统计提示条
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				statusTxt := fmt.Sprintf("已加载: %d 个键", len(rt.Keys))
				if rt.HasMoreKeys {
					statusTxt += "，可继续扫描"
				}
				ui.Text(c, statusTxt).FontSize(11).TextColor(pal.TextSecondary)
				ui.Text(c, fmt.Sprintf("分隔符 '%s'", cfg.EffectiveSeparator())).FontSize(11).TextColor(pal.TextSecondary)
			})

			// 第 5 行：核心虚拟化键列表（支持树形命名空间折叠与平铺列表两种模式）
			if len(rt.Keys) == 0 {
				ui.Column(c).Grow(1).FillWidth().Center().Gap(6).Children(func() {
					ui.Text(c, "当前过滤条件下暂无 Redis Key").FontSize(12).TextColor(pal.TextSecondary)
				})
				return
			}

			ui.Themed(c, keyListTheme(c.Theme(), pal)).Background(ui.Transparent).Grow(1).FillWidth().Children(func() {
				if rt.ViewMode == 0 {
					app.renderTreeKeyList(c, pal, cfg, rt)
				} else {
					app.renderFlatKeyList(c, pal, cfg, rt)
				}
			})
		})
}

// renderTreeKeyList 使用虚拟列表渲染命名空间前缀树（支持点击目录展开/折叠、在目录内新建或按目录批量删除）
func (app *Application) renderTreeKeyList(c *ui.Context, pal Palette, cfg model.ConnectionConfig, rt *ConnectionRuntime) {
	rows := rt.FlatRows
	rt.KeyListState.Selected = &rt.SelectedRowIdx

	ui.List(c, &rt.KeyListState, len(rows), func(i int) {
		if i < 0 || i >= len(rows) {
			return
		}
		row := rows[i]
		node := row.Node
		indentPx := float32(node.Depth * 14)

		if row.IsFolder {
			ui.Row(c).
				FillWidth().
				PaddingStart(indentPx + 4).
				PaddingEnd(4).
				PaddingY(4).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Children(func() {
					arrow := "▶"
					if row.Expanded {
						arrow = "▼"
					}
					folderLabel := fmt.Sprintf("%s %s (%d)", arrow, node.Name, node.KeyCount)
					if ui.Row(c).Grow(1).AlignItems(ui.Center).Children(func() {
						ui.Text(c, folderLabel).
							FontSize(12).
							Bold().
							TextColor(pal.Accent).
							SingleLine()
					}).Clicked() {
						rt.ExpandedFolders[node.FullPath] = !rt.ExpandedFolders[node.FullPath]
						rt.FlatRows = util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders)
					}

					// 目录右侧快捷按钮：在此命名空间下新建 Key / 删除整目录
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						if actionButton(c, "+").Label("在此目录新建 Key").Tooltip("在此目录新建 Key").Disabled(rt.Connecting || cfg.ReadOnly).Clicked() {
							prefix := node.FullPath + cfg.EffectiveSeparator()
							app.OpenNewKeyModal(cfg.ID, prefix)
						}
						if actionButton(c, "删").Tooltip("预览并删除此目录中的键").Disabled(rt.Connecting || cfg.ReadOnly).Clicked() {
							pattern := node.FullPath + cfg.EffectiveSeparator() + "*"
							app.OpenBatchDeleteModal(cfg.ID, pattern)
						}
					})
				})
		} else {
			// 叶子键节点：左键加载详情标签页，右键打开上下文菜单支持复制与删除 Key
			leafRow := ui.Row(c).
				FillWidth().
				PaddingStart(indentPx + 4).
				PaddingEnd(4).
				PaddingY(4).
				Gap(6).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Children(func() {
					ui.Text(c, node.Name).
						FontSize(12).
						TextColor(pal.TextPrimary).
						SingleLine()
				}).
				ContextMenu(func(m *ui.Menu) {
					if m.Item("复制键名").Chosen() {
						c.WriteClipboard(node.FullPath)
						c.Toast("已复制 Key 名称到剪贴板")
					}
					m.Separator()
					if m.Item("删除 Key").Danger().Disabled(rt.Connecting || cfg.ReadOnly).Chosen() {
						app.OpenSingleDeleteModal(cfg.ID, node.FullPath)
					}
				})
			if leafRow.Clicked() {
				app.OpenAndLoadKeyTab(cfg.ID, node.FullPath)
			}
		}
	}).Grow(1).FillWidth()
}

// renderFlatKeyList 使用虚拟列表渲染平铺键列表
func (app *Application) renderFlatKeyList(c *ui.Context, pal Palette, cfg model.ConnectionConfig, rt *ConnectionRuntime) {
	keys := rt.Keys
	rt.KeyListState.Selected = &rt.SelectedRowIdx

	if ui.List(c, &rt.KeyListState, len(keys), func(i int) {
		if i < 0 || i >= len(keys) {
			return
		}
		k := keys[i]
		keyRow := ui.Row(c).
			FillWidth().
			PaddingX(6).
			PaddingY(4).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Children(func() {
				ui.Text(c, k).
					FontSize(12).
					TextColor(pal.TextPrimary).
					SingleLine()
			}).
			ContextMenu(func(m *ui.Menu) {
				if m.Item("复制键名").Chosen() {
					c.WriteClipboard(k)
					c.Toast("已复制 Key 名称到剪贴板")
				}
				m.Separator()
				if m.Item("删除 Key").Danger().Disabled(rt.Connecting || cfg.ReadOnly).Chosen() {
					app.OpenSingleDeleteModal(cfg.ID, k)
				}
			})
		if keyRow.Clicked() {
			app.OpenAndLoadKeyTab(cfg.ID, k)
		}
	}).Grow(1).FillWidth().Changed() {
		if rt.SelectedRowIdx >= 0 && rt.SelectedRowIdx < len(keys) {
			app.OpenAndLoadKeyTab(cfg.ID, keys[rt.SelectedRowIdx])
		}
	}
}

// expandAllFolders 递归设置前缀树中所有目录节点的展开或折叠状态
func expandAllFolders(nodes []*util.KeyTreeNode, expanded map[string]bool, open bool) {
	for _, n := range nodes {
		if !n.IsLeaf {
			expanded[n.FullPath] = open
			expandAllFolders(n.Children, expanded, open)
		}
	}
}
