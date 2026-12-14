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
		Port:      app.ConnPortStr.Peek(),
		DefaultDB: app.ConnDefaultDBStr.Peek(),
		ScanCount: app.ConnScanCountStr.Peek(),
		SSHPort:   app.ConnSSHPortStr.Peek(),
		Mode:      app.ConnModeStr.Peek(),
	}
}

func (app *Application) invalidateConnectionTest() {
	app.ConnModalGeneration++
	app.TestingConn.Set(false)
}

func (app *Application) closeConnectionModal() {
	app.invalidateConnectionTest()
	app.ShowConnModal.Set(false)
}

// OpenNewConnectionModal 初始化并打开“新建连接”模态弹窗
func (app *Application) OpenNewConnectionModal() {
	app.invalidateConnectionTest()
	app.IsEditingConn.Set(false)
	app.ConnFormModalTab.Set(0)
	app.loadConnFormSignals(model.ConnectionConfig{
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
	})
	app.ConnPortStr.Set("6379")
	app.ConnDefaultDBStr.Set("0")
	app.ConnScanCountStr.Set("500")
	app.ConnSSHPortStr.Set("22")
	app.ConnModeStr.Set(string(model.ModeStandalone))
	app.TestConnStatus.Set("")
	app.TestingConn.Set(false)
	app.ShowConnModal.Set(true)
}

// OpenEditConnectionModal 使用已有连接数据初始化并打开“编辑连接”模态弹窗
func (app *Application) OpenEditConnectionModal(conn model.ConnectionConfig) {
	app.invalidateConnectionTest()
	app.IsEditingConn.Set(true)
	app.ConnFormModalTab.Set(0)
	cloned := conn.Clone()
	if cloned.Port <= 0 {
		cloned.Port = 6379
	}
	if cloned.SSH.Port <= 0 {
		cloned.SSH.Port = 22
	}
	app.loadConnFormSignals(cloned)
	app.ConnPortStr.Set(strconv.Itoa(cloned.Port))
	app.ConnDefaultDBStr.Set(strconv.Itoa(cloned.DefaultDB))
	app.ConnScanCountStr.Set(strconv.Itoa(int(cloned.EffectiveScanCount())))
	app.ConnSSHPortStr.Set(strconv.Itoa(cloned.SSH.Port))
	mode := string(cloned.Mode)
	if mode == "" {
		mode = string(model.ModeStandalone)
	}
	app.ConnModeStr.Set(mode)
	app.TestConnStatus.Set("")
	app.TestingConn.Set(false)
	app.ShowConnModal.Set(true)
}

// OpenNewKeyModal 打开新建 Redis Key 模态弹窗
func (app *Application) OpenNewKeyModal(connID string, prefix string) {
	if app.NewKeyBusy.Peek() {
		return
	}
	app.NewKeyGeneration++
	app.NewKeyError.Set("")
	app.NewKeyBusy.Set(false)
	app.NewKeyConnID.Set(connID)
	app.NewKeyNameInput.Set(prefix + "new_key")
	app.NewKeyTypeInput.Set(string(model.KeyTypeString))
	app.NewKeyTypeIdx.Set(0)
	app.NewKeyTTLInput.Set("-1")
	app.NewKeyExtraInput.Set("")
	app.NewKeyValueInput.Set("")
	app.ShowNewKeyModal.Set(true)
}

// OpenImportExportModal 打开连接配置 JSON 导入/导出模态弹窗
func (app *Application) OpenImportExportModal() {
	jsonText, _ := app.Store.ExportConnectionsJSON()
	app.ImportExportText.Set(jsonText)
	app.ImportExportMsg.Set("")
	app.ImportExportError.Set(false)
	app.ImportExportBusy.Set(false)
	app.ShowImportExportModal.Set(true)
}

// OpenBatchDeleteModal 打开按匹配模式批量删除 Key 的预览与确认弹窗
func (app *Application) OpenBatchDeleteModal(connID string, defaultPattern string) {
	app.BatchDeleteGeneration++
	app.BatchDeleteError.Set("")
	app.BatchDeleteConfirmed.Set(false)
	app.BatchDeletePreviewBusy.Set(false)
	app.BatchDeleteBusy.Set(false)
	app.BatchDeletePreviewConnID = ""
	app.BatchDeletePreviewDB = -1
	app.BatchDeletePreviewPattern = ""
	app.BatchDeletePreviewClient = nil
	app.BatchDeletePreviewPartial.Set(false)
	app.BatchDeleteConnID.Set(connID)
	if strings.TrimSpace(defaultPattern) == "" {
		defaultPattern = "temp:*"
	}
	app.BatchDeletePattern.Set(defaultPattern)
	app.BatchDeletePreview.Set(nil)
	app.ShowBatchDeleteModal.Set(true)
	app.previewBatchDeleteKeysAsync()
}

// OpenSingleDeleteModal 打开单个 Redis Key 的删除确认弹窗
func (app *Application) OpenSingleDeleteModal(connID string, key string) {
	if app.SingleDeleteBusy.Peek() || key == "" {
		return
	}
	app.SingleDeleteGeneration++
	app.SingleDeleteError.Set("")
	app.SingleDeleteBusy.Set(false)
	app.SingleDeleteConnID.Set(connID)
	app.SingleDeleteKey.Set(key)
	app.SingleDeleteDB = -1
	app.SingleDeleteClient = nil
	if rt, ok := app.Runtimes[connID]; ok && rt.Client != nil {
		app.SingleDeleteDB = rt.Client.CurrentDB
		app.SingleDeleteClient = rt.Client
	}
	app.ShowSingleDeleteModal.Set(true)
}

// renderModals 统一挂载全部模态对话框（由各自内部的 ui.Dialog 控制打开与销毁）
func (app *Application) renderModals() {
	app.renderConnectionModal()
	app.renderNewKeyModal()
	app.renderImportExportModal()
	app.renderBatchDeleteModal()
	app.renderSingleDeleteModal()
}

// syncConnFormNumbers 将字符串输入框中的数值同步回缓存整数
func (app *Application) syncConnFormNumbers() {
	if p, err := strconv.Atoi(strings.TrimSpace(app.ConnPortStr.Peek())); err == nil && p > 0 {
		app.connFormPort = p
	}
	if db, err := strconv.Atoi(strings.TrimSpace(app.ConnDefaultDBStr.Peek())); err == nil && db >= 0 {
		app.connFormDefaultDB = db
	}
	if sc, err := strconv.Atoi(strings.TrimSpace(app.ConnScanCountStr.Peek())); err == nil && sc > 0 {
		app.connFormScanCount = sc
	}
	if sp, err := strconv.Atoi(strings.TrimSpace(app.ConnSSHPortStr.Peek())); err == nil && sp > 0 {
		app.connFormSSHPort = sp
	}
}

func (app *Application) validateConnFormNumbers() string {
	port, err := strconv.Atoi(strings.TrimSpace(app.ConnPortStr.Peek()))
	if err != nil || port < 1 || port > 65535 {
		return "Redis 端口必须是 1 到 65535 之间的整数。"
	}

	db, err := strconv.Atoi(strings.TrimSpace(app.ConnDefaultDBStr.Peek()))
	if err != nil || db < 0 {
		return "默认 DB 必须是非负整数。"
	}

	scanCount, err := strconv.Atoi(strings.TrimSpace(app.ConnScanCountStr.Peek()))
	if err != nil || scanCount <= 0 {
		return "SCAN 数量必须是大于 0 的整数。"
	}

	if app.ConnSSHEnabled.Peek() {
		sshPort, err := strconv.Atoi(strings.TrimSpace(app.ConnSSHPortStr.Peek()))
		if err != nil || sshPort < 1 || sshPort > 65535 {
			return "SSH 端口必须是 1 到 65535 之间的整数。"
		}
	}
	return ""
}

func (app *Application) finishConnectionTest(generation uint64, testedConfig model.ConnectionConfig, testedInputs connectionTestInputs, latency time.Duration, err error) {
	if app.ConnModalGeneration != generation || !app.ShowConnModal.Peek() {
		return
	}

	app.TestingConn.Set(false)
	if app.buildConnFormFromSignals() != testedConfig || app.connectionTestInputs() != testedInputs {
		app.TestConnStatus.Set("连接参数已更改，请重新测试")
		return
	}
	if err != nil {
		app.TestConnStatus.Set(fmt.Sprintf("失败: %v", err))
		return
	}
	app.TestConnStatus.Set(fmt.Sprintf("成功! PONG 响应耗时: %v", latency.Round(time.Millisecond)))
}

// renderConnectionModal 绘制新建/编辑 Redis 连接配置弹窗（含常规、SSH 隧道、TLS、集群/哨兵 4 个子页签）
func (app *Application) renderConnectionModal() {
	ui.Watch(app.ShowConnModal.Get, func(open, prev bool) {
		if prev && !open {
			app.invalidateConnectionTest()
		}
	})

	subtitles := []string{
		"配置服务器地址、认证方式与扫描选项。",
		"配置 SSH 跳板机及登录凭据。",
		"配置 TLS 加密、证书与校验方式。",
		"配置集群节点或 Sentinel 主节点。",
	}

	ui.Dialog(app.ShowConnModal, func(panel ui.Element) {
		dialogSurface(panel, 680, 620)
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			app.closeConnectionModal()
		})

		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				ui.Text(func() string {
					if app.IsEditingConn.Get() {
						return "编辑 Redis 连接"
					}
					return "新建 Redis 连接"
				}).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
				ui.Text(func() string {
					idx := app.ConnFormModalTab.Get()
					if idx < 0 || idx >= len(subtitles) {
						idx = 0
					}
					return subtitles[idx]
				}).Style(s.FontSize(12), s.TextColor(colTextSecondary))
			})
			actionButton("×").Label("关闭连接配置").Tooltip("关闭连接配置").OnClick(func() {
				app.closeConnectionModal()
			})
		})

		// 子页签切换器
		ui.Segmented(app.ConnFormModalTab,
			"常规",
			"SSH 隧道",
			"SSL / TLS",
			"集群 / 哨兵",
		).Style(s.Width(s.Fill))

		ui.Divider()

		// 子页签内容
		ui.DynamicOn(app.ConnFormModalTab.Get, func(tabIdx int) {
			if tabIdx < 0 || tabIdx >= len(subtitles) {
				tabIdx = 0
			}
			ui.ScrollView().Key(fmt.Sprintf("connection-form:%d", tabIdx)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(100)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					switch tabIdx {
					case 0:
						app.renderConnGeneralForm()
					case 1:
						app.renderConnSSHForm()
					case 2:
						app.renderConnTLSForm()
					case 3:
						app.renderConnClusterSentinelForm()
					}
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return app.TestConnStatus.Get() != "" }, func() {
				ui.Text(app.TestConnStatus).
					Style(
						s.Width(s.Fill),
						s.MaxLines(2),
						s.FontSize(12),
						s.FontWeight(s.Bold),
						s.TextColor(func() s.Color {
							status := app.TestConnStatus.Get()
							if strings.HasPrefix(status, "成功") {
								return colSuccess
							}
							if strings.HasPrefix(status, "失败") {
								return colDanger
							}
							return colTextSecondary
						}),
					).
					Tooltip(app.TestConnStatus)
			})
		})

		ui.Divider()

		// 底部按钮栏：测试连接 / 取消 / 保存
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			dynamicActionButton(func() string {
				if app.TestingConn.Get() {
					return "测试中..."
				}
				return "测试连接 (Ping)"
			}).Style(s.Width(150)).Disabled(app.TestingConn.Get).OnClick(func() {
				if validationError := app.validateConnFormNumbers(); validationError != "" {
					app.TestConnStatus.Set("失败: " + validationError)
				} else {
					app.syncConnFormNumbers()
					app.TestingConn.Set(true)
					app.TestConnStatus.Set("正在拨号测试...")
					cfgCopy := app.buildConnFormFromSignals()
					inputsCopy := app.connectionTestInputs()
					generation := app.ConnModalGeneration
					c := ui.Current()
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
						defer cancel()
						latency, err := redis.TestConnection(ctx, cfgCopy)
						fn := func() {
							app.finishConnectionTest(generation, cfgCopy, inputsCopy, latency, err)
						}
						if app.Window != nil {
							app.Window.Update(fn)
						} else {
							c.Post(fn)
						}
					}()
				}
			})

			ui.Row().Style(s.Gap(8)).Children(func() {
				actionButton("取消").OnClick(func() {
					app.closeConnectionModal()
				})
				primaryActionButton("保存连接配置").OnClick(func() {
					app.invalidateConnectionTest()
					if validationError := app.validateConnFormNumbers(); validationError != "" {
						app.TestConnStatus.Set("失败: " + validationError)
					} else {
						app.syncConnFormNumbers()
						cfg := app.buildConnFormFromSignals()
						if strings.TrimSpace(cfg.Name) == "" {
							cfg.Name = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
							app.ConnName.Set(cfg.Name)
						}
						previous := append([]model.ConnectionConfig(nil), app.Store.Config.Connections...)
						if err := app.Store.UpsertConnection(cfg); err != nil {
							app.Store.Config.Connections = previous
							app.TestConnStatus.Set(fmt.Sprintf("失败: 保存连接配置: %v", err))
						} else {
							// 找到最新保存的连接 ID
							savedID := cfg.ID
							if savedID == "" && len(app.Store.Config.Connections) > 0 {
								savedID = app.Store.Config.Connections[len(app.Store.Config.Connections)-1].ID
							}
							app.ensureRuntime(savedID)
							app.syncConnections()
							app.ActiveConnID.Set(savedID)
							app.closeConnectionModal()
							app.SetStatus("已保存连接配置 [%s]", cfg.Name)
						}
					}
				})
			})
		})
	})
}

// renderConnGeneralForm 绘制连接弹窗中的“常规配置”表单项
func (app *Application) renderConnGeneralForm() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("名称", func() {
				ui.TextInput(app.ConnName).Placeholder("例如: 生产环境缓存").Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("分组", func() {
				ui.TextInput(app.ConnGroup).Placeholder("例如: Production / Dev").Style(s.Width(s.Fill))
			}).Style(s.Width(200))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("主机", func() {
				ui.TextInput(app.ConnHost).Placeholder("127.0.0.1").Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("端口", func() {
				ui.TextInput(app.ConnPortStr).Placeholder("6379").Style(s.Width(s.Fill))
			}).Style(s.Width(110))
			ui.Field("连接模式", func() {
				ui.Select(app.ConnModeStr, []string{
					string(model.ModeStandalone),
					string(model.ModeCluster),
					string(model.ModeSentinel),
				}).Style(s.Width(s.Fill))
			}).Style(s.Width(150))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("ACL 用户名", func() {
				ui.TextInput(app.ConnUsername).Placeholder("默认留空 (default)").Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("认证密码 (AUTH)", func() {
				ui.TextInput(app.ConnPassword).Password(true).Placeholder("若无密码请留空").Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field("默认 DB", func() {
				ui.TextInput(app.ConnDefaultDBStr).Placeholder("0").Style(s.Width(s.Fill))
			}).Style(s.Width(120))
			ui.Field("命名空间分隔符", func() {
				ui.TextInput(app.ConnSeparator).Placeholder(":").Style(s.Width(s.Fill))
			}).Style(s.Width(140))
			ui.Field("SCAN 数量", func() {
				ui.TextInput(app.ConnScanCountStr).Placeholder("500").Style(s.Width(s.Fill))
			}).Style(s.Width(150))
			ui.Checkbox(app.ConnReadOnly, "开启只读安全保护")
		})
	})
}

// renderConnSSHForm 绘制连接弹窗中的“SSH 隧道”表单项
func (app *Application) renderConnSSHForm() {
	sshDisabled := func() bool { return !app.ConnSSHEnabled.Get() }
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Checkbox(app.ConnSSHEnabled, "启用 SSH 隧道")

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("SSH 主机", func() {
				ui.TextInput(app.ConnSSHHost).
					Placeholder("bastion.example.com").
					Disabled(sshDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("SSH 端口", func() {
				ui.TextInput(app.ConnSSHPortStr).
					Placeholder("22").
					Disabled(sshDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Width(120))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("登录用户名", func() {
				ui.TextInput(app.ConnSSHUsername).
					Placeholder("root / ubuntu").
					Disabled(sshDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("登录密码", func() {
				ui.TextInput(app.ConnSSHPassword).
					Password(true).
					Disabled(sshDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("PEM 私钥路径", func() {
				ui.TextInput(app.ConnSSHPrivateKeyPath).
					Placeholder("~/.ssh/id_rsa").
					Disabled(sshDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("私钥口令", func() {
				ui.TextInput(app.ConnSSHPassphrase).
					Password(true).
					Disabled(sshDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Width(180))
		})
	})
}

// renderConnTLSForm 绘制连接弹窗中的“SSL/TLS 证书”表单项
func (app *Application) renderConnTLSForm() {
	tlsDisabled := func() bool { return !app.ConnTLSEnabled.Get() }
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Checkbox(app.ConnTLSEnabled, "启用 SSL / TLS 加密传输")
			ui.Checkbox(app.ConnTLSInsecureSkipVerify, "跳过服务端证书域名校验 (InsecureSkipVerify)")
		})

		ui.Field("CA 根证书路径 (可选)", func() {
			ui.TextInput(app.ConnTLSCACertPath).
				Placeholder("/path/to/ca.crt").
				Disabled(tlsDisabled).
				Style(s.Width(s.Fill))
		}).Style(s.Width(s.Fill))

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("客户端证书路径 (可选)", func() {
				ui.TextInput(app.ConnTLSCertPath).
					Placeholder("/path/to/client.crt").
					Disabled(tlsDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("客户端私钥路径 (可选)", func() {
				ui.TextInput(app.ConnTLSKeyPath).
					Placeholder("/path/to/client.key").
					Disabled(tlsDisabled).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})
	})
}

// renderConnClusterSentinelForm 绘制连接弹窗中的“集群与哨兵”配置项
func (app *Application) renderConnClusterSentinelForm() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("常规页选择 cluster 或 sentinel 模式时，以下配置生效：").
			Style(styleLabelMuted)

		ui.Field("节点地址列表 (逗号分隔；留空使用主机地址)", func() {
			ui.TextInput(app.ConnClusterAddrs).
				Placeholder("127.0.0.1:7000, 127.0.0.1:7001, 127.0.0.1:7002").
				Style(s.Width(s.Fill))
		}).Style(s.Width(s.Fill))

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Field("Sentinel 主节点名称 (Master Name)", func() {
				ui.TextInput(app.ConnSentinelMaster).
					Placeholder("mymaster").
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
			ui.Field("Sentinel 节点密码 (可选)", func() {
				ui.TextInput(app.ConnSentinelPassword).
					Password(true).
					Style(s.Width(s.Fill))
			}).Style(s.Grow(1))
		})
	})
}
