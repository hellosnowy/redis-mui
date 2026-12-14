package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/util"
)

// activeKeyBrowserState 描述第二栏键空间面板随连接切换、配置变更及在线状态重建的键值
type activeKeyBrowserState struct {
	connID      string
	connVersion uint64
	connected   bool
}

// connListRow 表示第一栏连接树中的单条可见行（分组折叠头或连接项）
type connListRow struct {
	rowID    string
	isGroup  bool
	group    string
	count    int
	expanded bool
	conn     model.ConnectionConfig
}

// connDBItem 表示第一栏活动连接下展示的逻辑数据库条目
type connDBItem struct {
	dbIndex int
	keys    int64
	active  bool
}

// indexedTreeRow 为前缀树虚拟列表提供带行号索引的值快照，确保选中状态与内容变更均可精确比对
type indexedTreeRow struct {
	index    int
	name     string
	fullPath string
	keyCount int
	depth    int
	isFolder bool
	expanded bool
}

// indexedKeyItem 为平铺键虚拟列表提供带行号索引的键值项
type indexedKeyItem struct {
	index int
	key   string
}

// renderConnectionsPane 绘制首页第一栏：连接搜索框、分组连接树、连接快捷动作与在线数据库子项
func (app *Application) renderConnectionsPane() {
	connRows := ui.NewMemoFunc(func() []connListRow {
		conns := app.Connections.Get()
		q := strings.ToLower(strings.TrimSpace(app.ConnFilter.Get()))
		_ = app.ConnGroupVersion.Get()

		var filtered []model.ConnectionConfig
		hasAnyGroup := false
		for _, c := range conns {
			if strings.TrimSpace(c.Group) != "" {
				hasAnyGroup = true
			}
			if q != "" {
				addr := fmt.Sprintf("%s:%d", c.Host, c.Port)
				if !strings.Contains(strings.ToLower(c.Name), q) &&
					!strings.Contains(strings.ToLower(c.Group), q) &&
					!strings.Contains(strings.ToLower(addr), q) {
					continue
				}
			}
			filtered = append(filtered, c)
		}
		if len(filtered) == 0 {
			return nil
		}
		if !hasAnyGroup {
			out := make([]connListRow, len(filtered))
			for i, c := range filtered {
				out[i] = connListRow{rowID: "conn:" + c.ID, conn: c}
			}
			return out
		}

		// 存在分组时按首次出现顺序聚合同组连接，未指定分组归入“未分组”
		var groupOrder []string
		grouped := make(map[string][]model.ConnectionConfig)
		for _, c := range filtered {
			g := strings.TrimSpace(c.Group)
			if g == "" {
				g = "未分组"
			}
			if _, ok := grouped[g]; !ok {
				groupOrder = append(groupOrder, g)
			}
			grouped[g] = append(grouped[g], c)
		}

		out := make([]connListRow, 0, len(filtered)+len(groupOrder))
		for _, g := range groupOrder {
			items := grouped[g]
			// 检索时自动展开含匹配结果的分组，保持搜索即见
			expanded := q != "" || !app.collapsedConnGroups[g]
			out = append(out, connListRow{
				rowID:    "group:" + g,
				isGroup:  true,
				group:    g,
				count:    len(items),
				expanded: expanded,
			})
			if expanded {
				for _, c := range items {
					out = append(out, connListRow{
						rowID: "conn:" + c.ID,
						group: g,
						conn:  c,
					})
				}
			}
		}
		return out
	}, slices.Equal)

	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colSidebarBg), s.Padding(10), s.Gap(8)).
		Children(func() {
			// 顶部标题与快捷新建图标按钮
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("连接 (%d)", len(app.Connections.Get()))
				}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))

				ui.Button("").
					Label("添加连接").
					Tooltip("新建连接 (Ctrl+N)").
					Style(s.Width(28), s.Height(28), s.Padding(0), s.NoShrink(true)).
					Children(func() {
						ui.Icon(actionButtonIcons["plus"]).Style(s.FontSize(14))
					}).
					OnClick(func() {
						app.OpenNewConnectionModal()
					})
			})

			// 连接搜索筛选框
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.TextInput(app.ConnFilter).
					Placeholder("搜索连接或地址...").
					Label("搜索连接").
					Style(s.Grow(1), s.MinWidth(0))

				ui.Show(func() bool { return app.ConnFilter.Get() != "" }, func() {
					ui.Button("").
						Label("清除连接筛选").
						Tooltip("清除连接筛选").
						Style(s.Width(28), s.Height(28), s.Padding(0), s.NoShrink(true)).
						Children(func() {
							ui.Icon(actionButtonIcons["x"]).Style(s.FontSize(14))
						}).
						OnClick(func() {
							app.ConnFilter.Set("")
						})
				})
			})

			// 连接树形/分组滚动列表
			hasRows := ui.NewMemo(func() bool { return len(connRows.Get()) > 0 })
			ui.Show(
				hasRows,
				func() {
					ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.For(
								connRows,
								func(row connListRow) string { return row.rowID },
								func(row connListRow) {
									if row.isGroup {
										app.renderConnGroupHeader(row)
										return
									}
									app.renderConnectionItem(row.conn, row.group != "")
								},
							)
						})
					})
				},
				func() {
					ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
						ui.Text(func() string {
							if strings.TrimSpace(app.ConnFilter.Get()) != "" {
								return "未找到匹配的连接"
							}
							return "暂无 Redis 连接"
						}).Style(s.FontSize(12), s.TextColor(colTextSecondary))
					})
				},
			)
		})
}

// renderConnGroupHeader 绘制第一栏中的可折叠连接分组头
func (app *Application) renderConnGroupHeader(row connListRow) {
	arrow := "▶"
	if row.expanded {
		arrow = "▼"
	}
	label := fmt.Sprintf("%s %s (%d)", arrow, row.group, row.count)
	ui.Row().
		Key(row.rowID).
		Style(s.Width(s.Fill), s.Padding(4, 6, 4, 6), s.Radius(5), s.Align(s.Center)).
		Children(func() {
			ui.Text(label).
				Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary), s.SingleLine(true)).
				Tooltip(row.group)
		}).
		OnClick(func() {
			app.collapsedConnGroups[row.group] = !app.collapsedConnGroups[row.group]
			app.ConnGroupVersion.Update(func(v uint64) uint64 { return v + 1 })
		})
}

// renderConnectionItem 绘制第一栏中的单条连接项、活动操作行及在线数据库子列表
func (app *Application) renderConnectionItem(conn model.ConnectionConfig, indented bool) {
	c := ui.Current()
	rt := app.ensureRuntime(conn.ID)
	isActive := func() bool { return app.ActiveConnID.Get() == conn.ID }

	padLeft := float32(8)
	if indented {
		padLeft = 14
	}

	ui.Column().
		Key("conn-item:"+conn.ID).
		Style(
			s.Width(s.Fill),
			s.Background(func() s.Color {
				if isActive() {
					return colAccentSoft
				}
				return colSidebarBg
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if isActive() {
					return colAccent
				}
				return colSidebarBg
			}),
			s.Radius(6),
			s.Padding(7, 8, 7, padLeft),
			s.Gap(5),
		).
		ContextMenu(func(m *ui.Menu) {
			if rt.Connected.Peek() {
				m.Item("断开连接").OnClick(func() {
					app.Disconnect(conn.ID)
				})
				m.Item("实例监控").OnClick(func() {
					app.ActiveConnID.Set(conn.ID)
					app.RefreshServerStatusAsync(conn.ID)
				})
				m.Item("CLI 控制台").OnClick(func() {
					app.ActiveConnID.Set(conn.ID)
					app.OpenCLITab(conn.ID)
				})
			} else {
				m.Item("连接").Disabled(rt.Connecting.Peek()).OnClick(func() {
					app.ConnectAndLoad(conn.ID)
				})
			}
			m.Separator()
			m.Item("编辑").OnClick(func() {
				app.OpenEditConnectionModal(conn)
			})
			m.Item("克隆").OnClick(func() {
				app.cloneConnection(conn)
			})
			m.Separator()
			m.Item("删除").Danger().OnClick(func() {
				app.deleteConnection(conn)
			})
		}).
		Children(func() {
			// 第一行：状态圆点 + 连接名（点击选中并按需连接） + 紧凑连接/断开按钮
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).
					OnClick(func() {
						app.ActiveConnID.Set(conn.ID)
						if !rt.Connected.Peek() && !rt.Connecting.Peek() {
							app.ConnectAndLoad(conn.ID)
						}
					}).
					Children(func() {
						ui.Box().Style(
							s.Width(8),
							s.Height(8),
							s.Radius(4),
							s.NoShrink(true),
							s.Background(func() s.Color {
								if rt.Connecting.Get() {
									return colWarning
								}
								if rt.Connected.Get() {
									return colSuccess
								}
								return colTextSecondary
							}),
						)

						ui.Text(conn.Name).
							Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.SingleLine(true)).
							Tooltip(conn.Name)
					})

				ui.DynamicOn(
					func() int {
						if rt.Connecting.Get() {
							return 1
						}
						if rt.Connected.Get() {
							return 2
						}
						return 0
					},
					func(state int) {
						switch state {
						case 1:
							ui.Text("连接中").Style(s.FontSize(11), s.TextColor(colWarning), s.NoShrink(true))
						case 2:
							actionButton("断开").Style(s.NoShrink(true)).OnClick(func() {
								app.Disconnect(conn.ID)
							})
						default:
							primaryActionButton("连接").Style(s.NoShrink(true)).OnClick(func() {
								app.ConnectAndLoad(conn.ID)
							})
						}
					},
				)
			})

			// 第二行：地址与拓扑/安全摘要（点击同步选中）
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
			ui.Text(addrInfo).
				Style(s.Width(s.Fill), s.Font("Consolas"), s.FontSize(11), s.TextColor(colTextSecondary), s.SingleLine(true)).
				Tooltip(addrInfo).
				OnClick(func() {
					app.ActiveConnID.Set(conn.ID)
					if !rt.Connected.Peek() && !rt.Connecting.Peek() {
						app.ConnectAndLoad(conn.ID)
					}
				})

			// 仅活动连接展开管理操作与在线 DB 子列表，保持其他行紧凑易扫描
			ui.Show(isActive, func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Show(rt.Connected, func() {
						actionButton("CLI").OnClick(func() {
							app.ActiveConnID.Set(conn.ID)
							app.OpenCLITab(conn.ID)
						})
					})
					actionButton("编辑").OnClick(func() {
						app.OpenEditConnectionModal(conn)
					})
					actionButton("克隆").OnClick(func() {
						app.cloneConnection(conn)
						c.Toast("已克隆连接")
					})
					actionButton("删除").OnClick(func() {
						app.deleteConnection(conn)
					})
				})

				ui.Show(rt.Connected, func() {
					dbItems := ui.NewMemoFunc(func() []connDBItem {
						counts := rt.DBCounts.Get()
						curDB := parseDBIndexFromOption(rt.SelectedDBOption.Get())
						seen := map[int]bool{curDB: true}
						indices := []int{curDB}
						for db, cnt := range counts {
							if cnt > 0 && !seen[db] {
								seen[db] = true
								indices = append(indices, db)
							}
						}
						sort.Ints(indices)
						out := make([]connDBItem, len(indices))
						for i, db := range indices {
							out[i] = connDBItem{
								dbIndex: db,
								keys:    counts[db],
								active:  db == curDB,
							}
						}
						return out
					}, slices.Equal)

					ui.Column().Style(s.Width(s.Fill), s.PaddingStart(10), s.Gap(2)).Children(func() {
						ui.For(
							dbItems,
							func(it connDBItem) int { return it.dbIndex },
							func(it connDBItem) {
								textColor := colTextSecondary
								weight := s.Regular
								bg := s.Transparent
								borderColor := s.Transparent
								dotColor := colTextSecondary
								if it.active {
									textColor = colAccent
									weight = s.Bold
									bg = colCardBg
									borderColor = colAccent
									dotColor = colAccent
								}
								label := fmt.Sprintf("db%d (%d)", it.dbIndex, it.keys)
								ui.Row().
									Style(
										s.Width(s.Fill),
										s.Padding(3, 6, 3, 6),
										s.Radius(4),
										s.Background(bg),
										s.BorderWidth(1),
										s.BorderColor(borderColor),
										s.Align(s.Center),
										s.Gap(6),
									).
									OnClick(func() {
										app.ActiveConnID.Set(conn.ID)
										app.SwitchDatabaseAsync(conn.ID, it.dbIndex)
									}).
									Children(func() {
										ui.Box().Style(
											s.Width(6),
											s.Height(6),
											s.Radius(3),
											s.NoShrink(true),
											s.Background(dotColor),
										)
										ui.Text(label).
											Style(s.Grow(1), s.MinWidth(0), s.Font("Consolas"), s.FontSize(11), s.FontWeight(weight), s.TextColor(textColor), s.SingleLine(true))
									})
							},
						)
					})
				})
			})

			ui.Show(func() bool { return rt.LastError.Get() != "" }, func() {
				ui.Text(func() string { return "错误: " + rt.LastError.Get() }).
					Style(s.FontSize(11), s.TextColor(colDanger), s.MaxLines(2)).
					Tooltip(rt.LastError)
			})
		})
}

// cloneConnection 复制指定连接配置并保存为副本
func (app *Application) cloneConnection(conn model.ConnectionConfig) {
	cloned := conn.Clone()
	cloned.ID = fmt.Sprintf("conn-%d", time.Now().UnixNano())
	cloned.Name = conn.Name + " (副本)"
	_ = app.Store.UpsertConnection(cloned)
	app.syncConnections()
	app.ensureRuntime(cloned.ID)
	app.SetStatus("已克隆连接 [%s]", cloned.Name)
}

// deleteConnection 断开指定连接并从持久化配置中删除
func (app *Application) deleteConnection(conn model.ConnectionConfig) {
	app.Disconnect(conn.ID)
	_ = app.Store.DeleteConnection(conn.ID)
	app.syncConnections()
	if app.ActiveConnID.Peek() == conn.ID {
		app.ActiveConnID.Set("")
	}
	app.SetStatus("已删除连接 [%s]", conn.Name)
}

// renderKeyspacePane 绘制首页第二栏：当前选定连接的数据库选择、搜索过滤、树形/列表键空间与扫描控制
func (app *Application) renderKeyspacePane() {
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colKeyspaceBg), s.Padding(10), s.Gap(8)).
		Children(func() {
			ui.DynamicOn(
				func() activeKeyBrowserState {
					id := app.ActiveConnID.Get()
					ver := app.ConnectionsVersion.Get()
					if id == "" {
						return activeKeyBrowserState{connVersion: ver}
					}
					rt := app.ensureRuntime(id)
					return activeKeyBrowserState{
						connID:      id,
						connVersion: ver,
						connected:   rt.Connected.Get(),
					}
				},
				func(state activeKeyBrowserState) {
					if state.connID == "" {
						ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
							ui.Text("键空间").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
							ui.Text("从左侧选择一个连接后浏览键空间").
								Style(s.FontSize(12), s.TextColor(colTextSecondary))
						})
						return
					}

					cfg, exists := app.findConnectionConfig(state.connID)
					if !exists {
						return
					}
					rt := app.ensureRuntime(state.connID)

					ui.Column().
						Style(s.Grow(1), s.Width(s.Fill), s.Gap(8)).
						Children(func() {
							if !state.connected {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
									ui.Text(cfg.Name).
										Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.SingleLine(true)).
										Tooltip(cfg.Name)
									ui.Text("连接尚未就绪").
										Style(s.FontSize(12), s.TextColor(colTextSecondary))
									ui.Show(rt.Connecting, func() {
										ui.Spinner()
										ui.Text("正在建立连接并扫描键空间...").Style(s.FontSize(12), s.TextColor(colTextSecondary))
									}, func() {
										primaryActionButton("连接").OnClick(func() {
											app.ConnectAndLoad(cfg.ID)
										})
									})
								})
								return
							}

							// 顶部标题与独立的低强调批量删除入口
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text("键空间").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.NoShrink(true))
									ui.Text(cfg.Name).
										Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(colTextSecondary), s.SingleLine(true)).
										Tooltip(cfg.Name)
								})
								actionButton("批量删").
									Style(s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.TextColor(colDanger), s.NoShrink(true)).
									Disabled(func() bool { return rt.Connecting.Get() || cfg.ReadOnly }).
									OnClick(func() {
										app.OpenBatchDeleteModal(cfg.ID, rt.KeyPattern.Peek())
									})
							})

							// 第 1 行：数据库选择器 + 新建 Key + 图标刷新
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
								dbOptions := ui.NewMemoFunc(func() []string {
									counts := rt.DBCounts.Get()
									opts := make([]string, 16)
									for i := 0; i < 16; i++ {
										opts[i] = formatDBOption(i, counts[i])
									}
									return opts
								}, slices.Equal)
								ui.Select(rt.SelectedDBOption, dbOptions).
									Label("数据库").
									Disabled(rt.Connecting).
									OnChange(func() {
										newDB := parseDBIndexFromOption(rt.SelectedDBOption.Peek())
										app.SwitchDatabaseAsync(cfg.ID, newDB)
									}).
									Style(s.Grow(1), s.MinWidth(80))

								actionButton("+ 新建Key").
									Style(s.NoShrink(true)).
									Disabled(func() bool { return rt.Connecting.Get() || cfg.ReadOnly }).
									OnClick(func() {
										app.OpenNewKeyModal(cfg.ID, "")
									})
								ui.Button("").
									Label("刷新键空间").
									Tooltip("刷新键空间").
									Style(s.Width(28), s.Height(28), s.Padding(0), s.NoShrink(true)).
									Children(func() {
										ui.Icon(actionButtonIcons["refresh"]).Style(s.FontSize(14))
									}).
									OnClick(func() {
										app.ScanKeysAsync(cfg.ID, true, false)
									})
							})

							// 第 2 行：键搜索筛选框（通配符 * 与精确匹配）
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.TextInput(rt.KeyPattern).
									Placeholder("筛选键名 (如 user:* 或 *)").
									OnSubmit(func() {
										app.ScanKeysAsync(cfg.ID, true, false)
									}).
									Label("搜索键名").
									Style(s.Grow(1), s.MinWidth(0))

								ui.Checkbox(rt.ExactMatch, "精确")
								actionButton("搜索").Style(s.NoShrink(true)).OnClick(func() {
									app.ScanKeysAsync(cfg.ID, true, false)
								})
							})

							// 第 3 行：树形/列表视图切换与展开/折叠
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(4)).Children(func() {
								ui.Segmented(rt.ViewMode, "树形", "列表").OnChange(func() {
									rt.SelectedRowIdx.Set(-1)
								})

								ui.Show(func() bool { return rt.ViewMode.Get() == 0 }, func() {
									ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
										actionButton("展开").OnClick(func() {
											expandAllFolders(rt.TreeRoots, rt.ExpandedFolders, true)
											rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
										})
										actionButton("折叠").OnClick(func() {
											rt.ExpandedFolders = make(map[string]bool)
											rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
										})
									})
								})
							})

							// 加载统计摘要条
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(func() string {
									loaded := len(rt.Keys.Get())
									curDB := parseDBIndexFromOption(rt.SelectedDBOption.Get())
									totalInDB := rt.DBCounts.Get()[curDB]
									statusTxt := fmt.Sprintf("已加载 %d 个键", loaded)
									if totalInDB > 0 {
										statusTxt = fmt.Sprintf("已加载 %d / 共 %d 个键", loaded, totalInDB)
									}
									if rt.HasMoreKeys.Get() {
										statusTxt += " · 可继续"
									}
									return statusTxt
								}).Style(s.FontSize(11), s.TextColor(colTextSecondary), s.SingleLine(true), s.MinWidth(0))
								ui.Text(fmt.Sprintf("分隔符 '%s'", cfg.EffectiveSeparator())).
									Style(s.FontSize(11), s.TextColor(colTextSecondary), s.NoShrink(true))
							})

							// 中间核心虚拟化键列表（占据剩余全部高度）
							hasKeys := ui.NewMemo(func() bool { return len(rt.Keys.Get()) > 0 })
							ui.Show(
								hasKeys,
								func() {
									ui.DynamicOn(rt.ViewMode.Get, func(mode int) {
										if mode == 0 {
											app.renderTreeKeyList(cfg, rt)
										} else {
											app.renderFlatKeyList(cfg, rt)
										}
									})
								},
								func() {
									ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
										ui.Text("当前过滤条件下暂无 Redis Key").Style(s.FontSize(12), s.TextColor(colTextSecondary))
									})
								},
							)

							// 底部固定 SCAN 增量加载栏（完成后保留禁用状态，防止列表位置跳动）
							ui.Divider()
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
								actionButton("继续扫描").
									Style(s.Grow(1)).
									Disabled(func() bool { return !rt.HasMoreKeys.Get() }).
									OnClick(func() {
										app.ScanKeysAsync(cfg.ID, false, false)
									})
								actionButton("批量扫描").
									Style(s.Grow(1)).
									Disabled(func() bool { return !rt.HasMoreKeys.Get() }).
									Tooltip("继续扫描最多 25 批次；是否完成以游标为准").
									OnClick(func() {
										app.ScanKeysAsync(cfg.ID, false, true)
									})
							})
						})
				},
			)
		})
}

// renderTreeKeyList 使用虚拟列表渲染命名空间前缀树（支持点击目录展开/折叠、在目录内新建或按目录批量删除）
func (app *Application) renderTreeKeyList(cfg model.ConnectionConfig, rt *ConnectionRuntime) {
	c := ui.Current()
	treeItems := ui.NewMemoFunc(func() []indexedTreeRow {
		rows := rt.FlatRows.Get()
		out := make([]indexedTreeRow, len(rows))
		for i, row := range rows {
			out[i] = indexedTreeRow{
				index:    i,
				name:     row.Node.Name,
				fullPath: row.Node.FullPath,
				keyCount: row.Node.KeyCount,
				depth:    row.Node.Depth,
				isFolder: row.IsFolder,
				expanded: row.Expanded,
			}
		}
		return out
	}, slices.Equal)

	ui.List(treeItems, func(it indexedTreeRow) int { return it.index }, func(it indexedTreeRow, _ ui.ListRow) {
		// 使用独立 PaddingY + PaddingStart 避免四边 Padding 覆写左缩进，每下一层递进 18 DIP
		indentPx := float32(it.depth * 18)

		if it.isFolder {
			ui.Row().
				Style(s.Width(s.Fill), s.PaddingY(5), s.PaddingStart(indentPx+4), s.PaddingEnd(4), s.Gap(4), s.Align(s.Center), s.Justify(s.SpaceBetween)).
				Children(func() {
					arrow := "▶"
					if it.expanded {
						arrow = "▼"
					}
					folderLabel := fmt.Sprintf("%s %s (%d)", arrow, it.name, it.keyCount)
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
						ui.Text(folderLabel).
							Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colAccent), s.SingleLine(true)).
							Tooltip(it.fullPath)
					}).OnClick(func() {
						rt.SelectedRowIdx.Set(it.index)
						rt.ExpandedFolders[it.fullPath] = !rt.ExpandedFolders[it.fullPath]
						rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
					})

					// 目录右侧快捷按钮：在此命名空间下新建 Key / 删除整目录
					ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						actionButton("+").
							Label("在此目录新建 Key").
							Tooltip("在此目录新建 Key").
							Disabled(func() bool { return rt.Connecting.Get() || cfg.ReadOnly }).
							OnClick(func() {
								prefix := it.fullPath + cfg.EffectiveSeparator()
								app.OpenNewKeyModal(cfg.ID, prefix)
							})
						actionButton("删").
							Tooltip("预览并删除此目录中的键").
							Disabled(func() bool { return rt.Connecting.Get() || cfg.ReadOnly }).
							OnClick(func() {
								pattern := it.fullPath + cfg.EffectiveSeparator() + "*"
								app.OpenBatchDeleteModal(cfg.ID, pattern)
							})
					})
				})
			return
		}

		// 叶子键节点：左键加载详情标签页，右键打开上下文菜单支持复制与删除 Key
		ui.Row().
			Style(s.Width(s.Fill), s.PaddingY(5), s.PaddingStart(indentPx+6), s.PaddingEnd(4), s.Gap(6), s.Align(s.Center), s.Justify(s.SpaceBetween)).
			Children(func() {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.NoShrink(true), s.Background(colTextSecondary))
				ui.Text(it.name).
					Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colTextPrimary), s.SingleLine(true)).
					Tooltip(it.fullPath)
			}).
			ContextMenu(func(m *ui.Menu) {
				m.Item("复制键名").OnClick(func() {
					c.WriteClipboard(it.fullPath)
					c.Toast("已复制 Key 名称到剪贴板")
				})
				m.Separator()
				m.Item("删除 Key").Danger().Disabled(rt.Connecting.Peek() || cfg.ReadOnly).OnClick(func() {
					app.OpenSingleDeleteModal(cfg.ID, it.fullPath)
				})
			}).
			OnClick(func() {
				rt.SelectedRowIdx.Set(it.index)
				app.OpenAndLoadKeyTab(cfg.ID, it.fullPath)
			})
	}).
		Select(rt.SelectedRowIdx).
		SelectionColor(colAccentSoft).
		SelectionTextColor(colTextPrimary).
		OnActivate(func(it indexedTreeRow) {
			if !it.isFolder {
				app.OpenAndLoadKeyTab(cfg.ID, it.fullPath)
			}
		}).
		Style(s.Grow(1), s.Width(s.Fill))
}

// renderFlatKeyList 使用虚拟列表渲染平铺键列表
func (app *Application) renderFlatKeyList(cfg model.ConnectionConfig, rt *ConnectionRuntime) {
	c := ui.Current()
	flatItems := ui.NewMemoFunc(func() []indexedKeyItem {
		keys := rt.Keys.Get()
		out := make([]indexedKeyItem, len(keys))
		for i, k := range keys {
			out[i] = indexedKeyItem{index: i, key: k}
		}
		return out
	}, slices.Equal)

	// 键盘导航改变选中索引时加载详情，挂载初始化读跳过以避免预置索引触发打开
	initialized := false
	ui.Watch(
		func() int { return rt.SelectedRowIdx.Get() },
		func(idx, _ int) {
			if !initialized {
				initialized = true
				return
			}
			keys := rt.Keys.Peek()
			if idx >= 0 && idx < len(keys) {
				app.OpenAndLoadKeyTab(cfg.ID, keys[idx])
			}
		},
	)

	ui.List(flatItems, func(it indexedKeyItem) int { return it.index }, func(it indexedKeyItem, _ ui.ListRow) {
		ui.Row().
			Style(s.Width(s.Fill), s.Padding(5, 6, 5, 6), s.Align(s.Center), s.Justify(s.SpaceBetween)).
			Children(func() {
				ui.Text(it.key).
					Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colTextPrimary), s.SingleLine(true)).
					Tooltip(it.key)
			}).
			ContextMenu(func(m *ui.Menu) {
				m.Item("复制键名").OnClick(func() {
					c.WriteClipboard(it.key)
					c.Toast("已复制 Key 名称到剪贴板")
				})
				m.Separator()
				m.Item("删除 Key").Danger().Disabled(rt.Connecting.Peek() || cfg.ReadOnly).OnClick(func() {
					app.OpenSingleDeleteModal(cfg.ID, it.key)
				})
			}).
			OnClick(func() {
				if rt.SelectedRowIdx.Peek() == it.index {
					app.OpenAndLoadKeyTab(cfg.ID, it.key)
				} else {
					rt.SelectedRowIdx.Set(it.index)
				}
			})
	}).
		Select(rt.SelectedRowIdx).
		SelectionColor(colAccentSoft).
		SelectionTextColor(colTextPrimary).
		OnActivate(func(it indexedKeyItem) {
			app.OpenAndLoadKeyTab(cfg.ID, it.key)
		}).
		Style(s.Grow(1), s.Width(s.Fill))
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
