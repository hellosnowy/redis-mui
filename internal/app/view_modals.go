package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/redis"
)

type connectionTestInputs struct {
	Port      string
	DefaultDB string
	ScanCount string
	SSHPort   string
	Mode      string
}

func (app *Application) connectionTestInputs() connectionTestInputs {
	return connectionTestInputs{
		Port:      app.ConnPortStr,
		DefaultDB: app.ConnDefaultDBStr,
		ScanCount: app.ConnScanCountStr,
		SSHPort:   app.ConnSSHPortStr,
		Mode:      app.ConnModeStr,
	}
}

func (app *Application) invalidateConnectionTest() {
	app.ConnModalGeneration++
	app.TestingConn = false
}

func (app *Application) closeConnectionModal() {
	app.invalidateConnectionTest()
	app.ShowConnModal = false
}

// OpenNewConnectionModal 初始化并打开“新建连接”模态弹窗
func (app *Application) OpenNewConnectionModal() {
	app.invalidateConnectionTest()
	app.IsEditingConn = false
	app.ConnFormModalTab = 0
	app.ConnForm = model.ConnectionConfig{
		Name:      "New Redis Server",
		Group:     "Default",
		Mode:      model.ModeStandalone,
		Host:      "127.0.0.1",
		Port:      6379,
		DefaultDB: 0,
		Separator: ":",
		ScanCount: 500,
		SSH: model.SSHConfig{
			Port: 22,
		},
	}
	app.ConnPortStr = "6379"
	app.ConnDefaultDBStr = "0"
	app.ConnScanCountStr = "500"
	app.ConnSSHPortStr = "22"
	app.ConnModeStr = string(model.ModeStandalone)
	app.TestConnStatus = ""
	app.TestingConn = false
	app.ShowConnModal = true
}

// OpenEditConnectionModal 使用已有连接数据初始化并打开“编辑连接”模态弹窗
func (app *Application) OpenEditConnectionModal(conn model.ConnectionConfig) {
	app.invalidateConnectionTest()
	app.IsEditingConn = true
	app.ConnFormModalTab = 0
	app.ConnForm = conn.Clone()
	if app.ConnForm.Port <= 0 {
		app.ConnForm.Port = 6379
	}
	if app.ConnForm.SSH.Port <= 0 {
		app.ConnForm.SSH.Port = 22
	}
	app.ConnPortStr = strconv.Itoa(app.ConnForm.Port)
	app.ConnDefaultDBStr = strconv.Itoa(app.ConnForm.DefaultDB)
	app.ConnScanCountStr = strconv.Itoa(int(app.ConnForm.EffectiveScanCount()))
	app.ConnSSHPortStr = strconv.Itoa(app.ConnForm.SSH.Port)
	app.ConnModeStr = string(app.ConnForm.Mode)
	if app.ConnModeStr == "" {
		app.ConnModeStr = string(model.ModeStandalone)
	}
	app.TestConnStatus = ""
	app.TestingConn = false
	app.ShowConnModal = true
}

// OpenNewKeyModal 打开新建 Redis Key 模态弹窗
func (app *Application) OpenNewKeyModal(connID string, prefix string) {
	if app.NewKeyBusy {
		return
	}
	app.NewKeyGeneration++
	app.NewKeyError = ""
	app.NewKeyBusy = false
	app.NewKeyConnID = connID
	app.NewKeyNameInput = prefix + "new_key"
	app.NewKeyTypeInput = string(model.KeyTypeString)
	app.NewKeyTTLInput = "-1"
	app.NewKeyExtraInput = ""
	app.NewKeyValueInput = ""
	app.ShowNewKeyModal = true
}

// OpenImportExportModal 打开连接配置 JSON 导入/导出模态弹窗
func (app *Application) OpenImportExportModal() {
	jsonText, _ := app.Store.ExportConnectionsJSON()
	app.ImportExportText = jsonText
	app.ImportExportMsg = ""
	app.ImportExportError = false
	app.ImportExportBusy = false
	app.ShowImportExportModal = true
}

// OpenBatchDeleteModal 打开按匹配模式批量删除 Key 的预览与确认弹窗
func (app *Application) OpenBatchDeleteModal(connID string, defaultPattern string) {
	app.BatchDeleteGeneration++
	app.BatchDeleteError = ""
	app.BatchDeleteConfirmed = false
	app.BatchDeletePreviewBusy = false
	app.BatchDeleteBusy = false
	app.BatchDeletePreviewConnID = ""
	app.BatchDeletePreviewDB = -1
	app.BatchDeletePreviewPattern = ""
	app.BatchDeletePreviewClient = nil
	app.BatchDeletePreviewPartial = false
	app.BatchDeleteConnID = connID
	if strings.TrimSpace(defaultPattern) == "" {
		defaultPattern = "temp:*"
	}
	app.BatchDeletePattern = defaultPattern
	app.BatchDeletePreview = nil
	app.ShowBatchDeleteModal = true
	app.previewBatchDeleteKeysAsync()
}

// OpenSingleDeleteModal 打开单个 Redis Key 的删除确认弹窗
func (app *Application) OpenSingleDeleteModal(connID string, key string) {
	if app.SingleDeleteBusy || key == "" {
		return
	}
	app.SingleDeleteGeneration++
	app.SingleDeleteError = ""
	app.SingleDeleteBusy = false
	app.SingleDeleteConnID = connID
	app.SingleDeleteKey = key
	app.SingleDeleteDB = -1
	app.SingleDeleteClient = nil
	if rt, ok := app.Runtimes[connID]; ok && rt.Client != nil {
		app.SingleDeleteDB = rt.Client.CurrentDB
		app.SingleDeleteClient = rt.Client
	}
	app.ShowSingleDeleteModal = true
}

// renderModals 统一检查并渲染当前激活的模态对话框
func (app *Application) renderModals(c *ui.Context, pal Palette) {
	if app.ShowConnModal {
		app.renderConnectionModal(c, pal)
	}
	if app.ShowNewKeyModal {
		app.renderNewKeyModal(c, pal)
	}
	if app.ShowImportExportModal {
		app.renderImportExportModal(c, pal)
	}
	if app.ShowBatchDeleteModal {
		app.renderBatchDeleteModal(c, pal)
	}
	if app.ShowSingleDeleteModal {
		app.renderSingleDeleteModal(c, pal)
	}
}

// syncConnFormNumbers 将字符串输入框中的数值同步回 ConnForm 结构体
func (app *Application) syncConnFormNumbers() {
	if p, err := strconv.Atoi(strings.TrimSpace(app.ConnPortStr)); err == nil && p > 0 {
		app.ConnForm.Port = p
	}
	if db, err := strconv.Atoi(strings.TrimSpace(app.ConnDefaultDBStr)); err == nil && db >= 0 {
		app.ConnForm.DefaultDB = db
	}
	if sc, err := strconv.Atoi(strings.TrimSpace(app.ConnScanCountStr)); err == nil && sc > 0 {
		app.ConnForm.ScanCount = sc
	}
	if sp, err := strconv.Atoi(strings.TrimSpace(app.ConnSSHPortStr)); err == nil && sp > 0 {
		app.ConnForm.SSH.Port = sp
	}
	app.ConnForm.Mode = model.ConnectionMode(app.ConnModeStr)
}

func (app *Application) validateConnFormNumbers() string {
	port, err := strconv.Atoi(strings.TrimSpace(app.ConnPortStr))
	if err != nil || port < 1 || port > 65535 {
		return "Redis 端口必须是 1 到 65535 之间的整数。"
	}

	db, err := strconv.Atoi(strings.TrimSpace(app.ConnDefaultDBStr))
	if err != nil || db < 0 {
		return "默认 DB 必须是非负整数。"
	}

	scanCount, err := strconv.Atoi(strings.TrimSpace(app.ConnScanCountStr))
	if err != nil || scanCount <= 0 {
		return "SCAN 数量必须是大于 0 的整数。"
	}

	if app.ConnForm.SSH.Enabled {
		sshPort, err := strconv.Atoi(strings.TrimSpace(app.ConnSSHPortStr))
		if err != nil || sshPort < 1 || sshPort > 65535 {
			return "SSH 端口必须是 1 到 65535 之间的整数。"
		}
	}
	return ""
}

func (app *Application) finishConnectionTest(generation uint64, testedConfig model.ConnectionConfig, testedInputs connectionTestInputs, latency time.Duration, err error) {
	if app.ConnModalGeneration != generation || !app.ShowConnModal {
		return
	}

	app.TestingConn = false
	if app.ConnForm != testedConfig || app.connectionTestInputs() != testedInputs {
		app.TestConnStatus = "连接参数已更改，请重新测试"
		return
	}
	if err != nil {
		app.TestConnStatus = fmt.Sprintf("失败: %v", err)
		return
	}
	app.TestConnStatus = fmt.Sprintf("成功! PONG 响应耗时: %v", latency.Round(time.Millisecond))
}

// renderConnectionModal 绘制新建/编辑 Redis 连接配置弹窗（含常规、SSH 隧道、TLS、集群/哨兵 4 个子页签）
func (app *Application) renderConnectionModal(c *ui.Context, pal Palette) {
	if ui.Modal(c, &app.ShowConnModal, func() {
		_, windowHeight := c.Size()
		dialogHeight := min(float32(620), windowHeight-64)
		ui.Column(c).
			Width(680).
			Height(dialogHeight).
			Background(pal.CardBg).
			Border(1, pal.Border).
			Radius(8).
			Padding(24).
			Gap(10).
			Children(func() {
				title := "新建 Redis 连接"
				if app.IsEditingConn {
					title = "编辑 Redis 连接"
				}
				subtitle := []string{
					"配置服务器地址、认证方式与扫描选项。",
					"配置 SSH 跳板机及登录凭据。",
					"配置 TLS 加密、证书与校验方式。",
					"配置集群节点或 Sentinel 主节点。",
				}
				if app.ConnFormModalTab < 0 || app.ConnFormModalTab >= len(subtitle) {
					app.ConnFormModalTab = 0
				}
				ui.Row(c).FillWidth().Shrink(0).Justify(ui.SpaceBetween).AlignItems(ui.Start).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, title).FontSize(16).Bold().TextColor(pal.TextPrimary)
						ui.Text(c, subtitle[app.ConnFormModalTab]).FontSize(12).TextColor(pal.TextSecondary)
					})
					if actionButton(c, "×").Label("关闭连接配置").Tooltip("关闭连接配置").Clicked() {
						app.closeConnectionModal()
					}
				})

				// 子页签切换器
				ui.Segmented(c, &app.ConnFormModalTab,
					"常规",
					"SSH 隧道",
					"SSL / TLS",
					"集群 / 哨兵",
				).FillWidth()

				ui.Divider(c)

				// 子页签内容
				ui.Scroll(c).Key(fmt.Sprintf("connection-form:%d", app.ConnFormModalTab)).FillWidth().Grow(1).MinHeight(100).Children(func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						switch app.ConnFormModalTab {
						case 0:
							app.renderConnGeneralForm(c, pal)
						case 1:
							app.renderConnSSHForm(c, pal)
						case 2:
							app.renderConnTLSForm(c, pal)
						case 3:
							app.renderConnClusterSentinelForm(c, pal)
						}
					})
				})

				ui.Row(c).FillWidth().Height(34).Shrink(0).AlignItems(ui.Center).Children(func() {
					if app.TestConnStatus == "" {
						return
					}
					statusColor := pal.TextSecondary
					if strings.HasPrefix(app.TestConnStatus, "成功") {
						statusColor = pal.Success
					} else if strings.HasPrefix(app.TestConnStatus, "失败") {
						statusColor = pal.Danger
					}
					ui.Text(c, app.TestConnStatus).FillWidth().MaxLines(2).Tooltip(app.TestConnStatus).
						FontSize(12).Bold().TextColor(statusColor)
				})

				ui.Divider(c)

				// 底部按钮栏：测试连接 / 取消 / 保存
				ui.Row(c).FillWidth().Shrink(0).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					testLabel := "测试连接 (Ping)"
					if app.TestingConn {
						testLabel = "测试中..."
					}
					if actionButton(c, testLabel).Width(150).Disabled(app.TestingConn).Clicked() {
						if validationError := app.validateConnFormNumbers(); validationError != "" {
							app.TestConnStatus = "失败: " + validationError
						} else {
							app.syncConnFormNumbers()
							app.TestingConn = true
							app.TestConnStatus = "正在拨号测试..."
							cfgCopy := app.ConnForm.Clone()
							inputsCopy := app.connectionTestInputs()
							generation := app.ConnModalGeneration
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
								defer cancel()
								latency, err := redis.TestConnection(ctx, cfgCopy)
								app.RunUI(func() {
									app.finishConnectionTest(generation, cfgCopy, inputsCopy, latency, err)
								})
							}()
						}
					}

					ui.Row(c).Gap(8).Children(func() {
						if actionButton(c, "取消").Clicked() {
							app.closeConnectionModal()
						}
						if primaryActionButton(c, "保存连接配置").Clicked() {
							app.invalidateConnectionTest()
							if validationError := app.validateConnFormNumbers(); validationError != "" {
								app.TestConnStatus = "失败: " + validationError
							} else {
								app.syncConnFormNumbers()
								if strings.TrimSpace(app.ConnForm.Name) == "" {
									app.ConnForm.Name = fmt.Sprintf("%s:%d", app.ConnForm.Host, app.ConnForm.Port)
								}
								previous := append([]model.ConnectionConfig(nil), app.Store.Config.Connections...)
								if err := app.Store.UpsertConnection(app.ConnForm); err != nil {
									app.Store.Config.Connections = previous
									app.TestConnStatus = fmt.Sprintf("失败: 保存连接配置: %v", err)
								} else {
									// 找到最新保存的连接 ID
									savedID := app.ConnForm.ID
									if savedID == "" && len(app.Store.Config.Connections) > 0 {
										savedID = app.Store.Config.Connections[len(app.Store.Config.Connections)-1].ID
									}
									app.ensureRuntime(savedID)
									app.ActiveConnID = savedID
									app.closeConnectionModal()
									app.SetStatus("已保存连接配置 [%s]", app.ConnForm.Name)
								}
							}
						}
					})
				})
			})
	}).Dismissed() {
		app.closeConnectionModal()
	}
}

// renderConnGeneralForm 绘制连接弹窗中的“常规配置”表单项
func (app *Application) renderConnGeneralForm(c *ui.Context, pal Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "名称", func() {
				ui.TextInput(c, &app.ConnForm.Name).Placeholder("例如: 生产环境缓存").FillWidth()
			}).Grow(1)
			ui.Field(c, "分组", func() {
				ui.TextInput(c, &app.ConnForm.Group).Placeholder("例如: Production / Dev").FillWidth()
			}).Width(200)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "主机", func() {
				ui.TextInput(c, &app.ConnForm.Host).Placeholder("127.0.0.1").FillWidth()
			}).Grow(1)
			ui.Field(c, "端口", func() {
				ui.TextInput(c, &app.ConnPortStr).Placeholder("6379").FillWidth()
			}).Width(110)
			ui.Field(c, "连接模式", func() {
				ui.Select(c, &app.ConnModeStr, []string{
					string(model.ModeStandalone),
					string(model.ModeCluster),
					string(model.ModeSentinel),
				}).FillWidth()
			}).Width(150)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "ACL 用户名", func() {
				ui.TextInput(c, &app.ConnForm.Username).Placeholder("默认留空 (default)").FillWidth()
			}).Grow(1)
			ui.Field(c, "认证密码 (AUTH)", func() {
				ui.TextInput(c, &app.ConnForm.Password).Password().Placeholder("若无密码请留空").FillWidth()
			}).Grow(1)
		})

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, "默认 DB", func() {
				ui.TextInput(c, &app.ConnDefaultDBStr).Placeholder("0").FillWidth()
			}).Width(120)
			ui.Field(c, "命名空间分隔符", func() {
				ui.TextInput(c, &app.ConnForm.Separator).Placeholder(":").FillWidth()
			}).Width(140)
			ui.Field(c, "SCAN 数量", func() {
				ui.TextInput(c, &app.ConnScanCountStr).Placeholder("500").FillWidth()
			}).Width(150)
			ui.Checkbox(c, &app.ConnForm.ReadOnly, "开启只读安全保护")
		})
	})
}

// renderConnSSHForm 绘制连接弹窗中的“SSH 隧道”表单项
func (app *Application) renderConnSSHForm(c *ui.Context, pal Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Checkbox(c, &app.ConnForm.SSH.Enabled, "启用 SSH 隧道")

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "SSH 主机", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Host).
					Placeholder("bastion.example.com").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "SSH 端口", func() {
				ui.TextInput(c, &app.ConnSSHPortStr).
					Placeholder("22").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Width(120)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "登录用户名", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Username).
					Placeholder("root / ubuntu").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "登录密码", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Password).
					Password().
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "PEM 私钥路径", func() {
				ui.TextInput(c, &app.ConnForm.SSH.PrivateKeyPath).
					Placeholder("~/.ssh/id_rsa").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "私钥口令", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Passphrase).
					Password().
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Width(180)
		})
	})
}

// renderConnTLSForm 绘制连接弹窗中的“SSL/TLS 证书”表单项
func (app *Application) renderConnTLSForm(c *ui.Context, pal Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c, &app.ConnForm.TLS.Enabled, "启用 SSL / TLS 加密传输")
			ui.Checkbox(c, &app.ConnForm.TLS.InsecureSkipVerify, "跳过服务端证书域名校验 (InsecureSkipVerify)")
		})

		ui.Field(c, "CA 根证书路径 (可选)", func() {
			ui.TextInput(c, &app.ConnForm.TLS.CACertPath).
				Placeholder("/path/to/ca.crt").
				Disabled(!app.ConnForm.TLS.Enabled).
				FillWidth()
		}).FillWidth()

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "客户端证书路径 (可选)", func() {
				ui.TextInput(c, &app.ConnForm.TLS.CertPath).
					Placeholder("/path/to/client.crt").
					Disabled(!app.ConnForm.TLS.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "客户端私钥路径 (可选)", func() {
				ui.TextInput(c, &app.ConnForm.TLS.KeyPath).
					Placeholder("/path/to/client.key").
					Disabled(!app.ConnForm.TLS.Enabled).
					FillWidth()
			}).Grow(1)
		})
	})
}

// renderConnClusterSentinelForm 绘制连接弹窗中的“集群与哨兵”配置项
func (app *Application) renderConnClusterSentinelForm(c *ui.Context, pal Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "常规页选择 cluster 或 sentinel 模式时，以下配置生效：").
			FontSize(12).
			TextColor(pal.TextSecondary)

		ui.Field(c, "节点地址列表 (逗号分隔；留空使用主机地址)", func() {
			ui.TextInput(c, &app.ConnForm.ClusterAddrs).
				Placeholder("127.0.0.1:7000, 127.0.0.1:7001, 127.0.0.1:7002").
				FillWidth()
		}).FillWidth()

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "Sentinel 主节点名称 (Master Name)", func() {
				ui.TextInput(c, &app.ConnForm.SentinelMaster).
					Placeholder("mymaster").
					FillWidth()
			}).Grow(1)
			ui.Field(c, "Sentinel 节点密码 (可选)", func() {
				ui.TextInput(c, &app.ConnForm.SentinelPassword).
					Password().
					FillWidth()
			}).Grow(1)
		})
	})
}
