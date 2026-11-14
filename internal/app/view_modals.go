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

// OpenNewConnectionModal 初始化并打开“新建连接”模态弹窗
func (app *Application) OpenNewConnectionModal() {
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
	app.ShowImportExportModal = true
}

// OpenBatchDeleteModal 打开按匹配模式批量删除 Key 的预览与确认弹窗
func (app *Application) OpenBatchDeleteModal(connID string, defaultPattern string) {
	app.BatchDeleteConnID = connID
	if strings.TrimSpace(defaultPattern) == "" {
		defaultPattern = "temp:*"
	}
	app.BatchDeletePattern = defaultPattern
	app.BatchDeletePreview = nil
	app.ShowBatchDeleteModal = true
	app.previewBatchDeleteKeysAsync()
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

// renderConnectionModal 绘制新建/编辑 Redis 连接配置弹窗（含常规、SSH 隧道、TLS、集群/哨兵 4 个子页签）
func (app *Application) renderConnectionModal(c *ui.Context, pal Palette) {
	ui.Modal(c, &app.ShowConnModal, func() {
		ui.Column(c).
			Width(620).
			Background(pal.CardBg).
			Border(1, pal.Border).
			Radius(10).
			Padding(18).
			Gap(12).
			Children(func() {
				title := "新建 Redis 连接"
				if app.IsEditingConn {
					title = "编辑 Redis 连接 — " + app.ConnForm.Name
				}
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, title).FontSize(16).Bold().TextColor(pal.TextPrimary)
					if ui.Button(c, "✕").Clicked() {
						app.ShowConnModal = false
					}
				})

				// 子页签切换器
				ui.Segmented(c, &app.ConnFormModalTab,
					"常规配置 (General)",
					"SSH 隧道 (Tunnel)",
					"SSL / TLS 证书",
					"集群与哨兵 (Cluster/Sentinel)",
				).FillWidth()

				ui.Divider(c)

				// 子页签内容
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

				if app.TestConnStatus != "" {
					statusColor := pal.Success
					if strings.HasPrefix(app.TestConnStatus, "失败") {
						statusColor = pal.Danger
					}
					ui.Text(c, app.TestConnStatus).FontSize(12).Bold().TextColor(statusColor)
				}

				ui.Divider(c)

				// 底部按钮栏：测试连接 / 取消 / 保存
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					if app.TestingConn {
						ui.Text(c, "正在测试连接...").FontSize(12).TextColor(pal.Warning)
					} else {
						if ui.Button(c, "⚡ 测试连接 (Ping)").Clicked() {
							app.syncConnFormNumbers()
							app.TestingConn = true
							app.TestConnStatus = "正在拨号测试..."
							cfgCopy := app.ConnForm.Clone()
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
								defer cancel()
								latency, err := redis.TestConnection(ctx, cfgCopy)
								app.RunUI(func() {
									app.TestingConn = false
									if err != nil {
										app.TestConnStatus = fmt.Sprintf("失败: %v", err)
									} else {
										app.TestConnStatus = fmt.Sprintf("成功! PONG 响应耗时: %v", latency.Round(time.Millisecond))
									}
								})
							}()
						}
					}

					ui.Row(c).Gap(8).Children(func() {
						if ui.Button(c, "取消").Clicked() {
							app.ShowConnModal = false
						}
						if ui.PrimaryButton(c, "保存连接配置").Clicked() {
							app.syncConnFormNumbers()
							if strings.TrimSpace(app.ConnForm.Name) == "" {
								app.ConnForm.Name = fmt.Sprintf("%s:%d", app.ConnForm.Host, app.ConnForm.Port)
							}
							_ = app.Store.UpsertConnection(app.ConnForm)
							// 找到最新保存的连接 ID
							savedID := app.ConnForm.ID
							if savedID == "" && len(app.Store.Config.Connections) > 0 {
								savedID = app.Store.Config.Connections[len(app.Store.Config.Connections)-1].ID
							}
							app.ensureRuntime(savedID)
							app.ActiveConnID = savedID
							app.ShowConnModal = false
							app.SetStatus("已保存连接配置 [%s]", app.ConnForm.Name)
						}
					})
				})
			})
	})
}

// renderConnGeneralForm 绘制连接弹窗中的“常规配置”表单项
func (app *Application) renderConnGeneralForm(c *ui.Context, pal Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "连接名称 (Name)", func() {
				ui.TextInput(c, &app.ConnForm.Name).Placeholder("例如: 生产环境缓存").FillWidth()
			}).Grow(1)
			ui.Field(c, "所属分组 (Group)", func() {
				ui.TextInput(c, &app.ConnForm.Group).Placeholder("例如: Production / Dev").FillWidth()
			}).Width(200)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "主机地址 (Host)", func() {
				ui.TextInput(c, &app.ConnForm.Host).Placeholder("127.0.0.1").FillWidth()
			}).Grow(1)
			ui.Field(c, "端口 (Port)", func() {
				ui.TextInput(c, &app.ConnPortStr).Placeholder("6379").FillWidth()
			}).Width(110)
			ui.Field(c, "连接拓扑模式", func() {
				ui.Select(c, &app.ConnModeStr, []string{
					string(model.ModeStandalone),
					string(model.ModeCluster),
					string(model.ModeSentinel),
				}).FillWidth()
			}).Width(150)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "ACL 用户名 (Redis 6.0+ 可选)", func() {
				ui.TextInput(c, &app.ConnForm.Username).Placeholder("默认留空 (default)").FillWidth()
			}).Grow(1)
			ui.Field(c, "认证密码 (AUTH Password)", func() {
				ui.TextInput(c, &app.ConnForm.Password).Password().Placeholder("若无密码请留空").FillWidth()
			}).Grow(1)
		})

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, "默认 DB (0~15)", func() {
				ui.TextInput(c, &app.ConnDefaultDBStr).Placeholder("0").FillWidth()
			}).Width(120)
			ui.Field(c, "树形命名空间分隔符", func() {
				ui.TextInput(c, &app.ConnForm.Separator).Placeholder(":").FillWidth()
			}).Width(140)
			ui.Field(c, "单次 SCAN 键数量步长", func() {
				ui.TextInput(c, &app.ConnScanCountStr).Placeholder("500").FillWidth()
			}).Width(150)
			ui.Checkbox(c, &app.ConnForm.ReadOnly, "开启只读安全保护")
		})
	})
}

// renderConnSSHForm 绘制连接弹窗中的“SSH 隧道”表单项
func (app *Application) renderConnSSHForm(c *ui.Context, pal Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Checkbox(c, &app.ConnForm.SSH.Enabled, "启用 SSH 隧道跳板机连接 (SSH Tunneling)")

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "SSH 主机地址 (Host)", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Host).
					Placeholder("bastion.example.com").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "SSH 端口 (Port)", func() {
				ui.TextInput(c, &app.ConnSSHPortStr).
					Placeholder("22").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Width(120)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "SSH 登录用户名", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Username).
					Placeholder("root / ubuntu").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "SSH 登录密码 (密码认证时填写)", func() {
				ui.TextInput(c, &app.ConnForm.SSH.Password).
					Password().
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "PEM 私钥文件绝对路径 (密钥认证可选)", func() {
				ui.TextInput(c, &app.ConnForm.SSH.PrivateKeyPath).
					Placeholder("~/.ssh/id_rsa").
					Disabled(!app.ConnForm.SSH.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "私钥解密口令 (Passphrase)", func() {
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

		ui.Field(c, "CA 根证书路径 (ca.crt 可选)", func() {
			ui.TextInput(c, &app.ConnForm.TLS.CACertPath).
				Placeholder("/path/to/ca.crt").
				Disabled(!app.ConnForm.TLS.Enabled).
				FillWidth()
		}).FillWidth()

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Field(c, "客户端证书路径 (client.crt 可选)", func() {
				ui.TextInput(c, &app.ConnForm.TLS.CertPath).
					Placeholder("/path/to/client.crt").
					Disabled(!app.ConnForm.TLS.Enabled).
					FillWidth()
			}).Grow(1)
			ui.Field(c, "客户端私钥路径 (client.key 可选)", func() {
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
		ui.Text(c, "提示：当常规页签中的连接模式选为 cluster 或 sentinel 时，以下配置生效：").
			FontSize(12).
			TextColor(pal.TextSecondary)

		ui.Field(c, "集群或哨兵节点地址列表 (多个地址用英文逗号分隔，为空则使用主 Host:Port)", func() {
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
			ui.Field(c, "Sentinel 节点认证密码 (可选)", func() {
				ui.TextInput(c, &app.ConnForm.SentinelPassword).
					Password().
					FillWidth()
			}).Grow(1)
		})
	})
}

// renderNewKeyModal 绘制新建 Redis Key 模态对话框
func (app *Application) renderNewKeyModal(c *ui.Context, pal Palette) {
	ui.Modal(c, &app.ShowNewKeyModal, func() {
		ui.Column(c).
			Width(520).
			Background(pal.CardBg).
			Border(1, pal.Border).
			Radius(10).
			Padding(18).
			Gap(10).
			Children(func() {
				ui.Text(c, "新建 Redis Key").FontSize(16).Bold().TextColor(pal.TextPrimary)

				ui.Field(c, "Key 名称 (支持以 ':' 划分子目录命名空间)", func() {
					ui.TextInput(c, &app.NewKeyNameInput).Placeholder("app:user:1001").FillWidth()
				}).FillWidth()

				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.Field(c, "数据结构类型 (Type)", func() {
						ui.Select(c, &app.NewKeyTypeInput, []string{
							string(model.KeyTypeString),
							string(model.KeyTypeHash),
							string(model.KeyTypeList),
							string(model.KeyTypeSet),
							string(model.KeyTypeZSet),
							string(model.KeyTypeStream),
						}).FillWidth()
					}).Grow(1)

					ui.Field(c, "TTL 过期时间 (秒, -1 为永久)", func() {
						ui.TextInput(c, &app.NewKeyTTLInput).Placeholder("-1").FillWidth()
					}).Width(180)
				})

				switch model.KeyType(app.NewKeyTypeInput) {
				case model.KeyTypeHash:
					ui.Field(c, "初始 Hash 字段名 (Field)", func() {
						ui.TextInput(c, &app.NewKeyExtraInput).Placeholder("field1").FillWidth()
					}).FillWidth()
				case model.KeyTypeZSet:
					ui.Field(c, "初始 ZSet 成员分值 (Score)", func() {
						ui.TextInput(c, &app.NewKeyExtraInput).Placeholder("1.0").FillWidth()
					}).FillWidth()
				case model.KeyTypeStream:
					ui.Field(c, "初始 Stream 字段名 (Field Key)", func() {
						ui.TextInput(c, &app.NewKeyExtraInput).Placeholder("message").FillWidth()
					}).FillWidth()
				}

				ui.Field(c, "初始键值 / 成员内容 (Value / Member)", func() {
					ui.TextArea(c, &app.NewKeyValueInput).
						Height(110).
						FillWidth().
						Font("Consolas")
				}).FillWidth()

				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						app.ShowNewKeyModal = false
					}
					if ui.PrimaryButton(c, "立即创建 Key").Clicked() {
						app.createNewKeyAsync()
					}
				})
			})
	})
}

// createNewKeyAsync 异步执行新建 Key 并自动打开该 Key 的详情标签页
func (app *Application) createNewKeyAsync() {
	connID := app.NewKeyConnID
	rt := app.ensureRuntime(connID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	keyName := strings.TrimSpace(app.NewKeyNameInput)
	kType := model.KeyType(app.NewKeyTypeInput)
	ttlSec, _ := strconv.ParseInt(strings.TrimSpace(app.NewKeyTTLInput), 10, 64)
	extra := app.NewKeyExtraInput
	val := app.NewKeyValueInput

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		err := rt.Client.CreateNewKey(ctx, keyName, kType, ttlSec, extra, val)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("创建 Key 失败: %v", err)
				return
			}
			app.ShowNewKeyModal = false
			app.ScanKeysAsync(connID, true, false)
			app.OpenAndLoadKeyTab(connID, keyName)
		})
	}()
}

// renderImportExportModal 绘制连接配置 JSON 批量导入与导出备份弹窗
func (app *Application) renderImportExportModal(c *ui.Context, pal Palette) {
	ui.Modal(c, &app.ShowImportExportModal, func() {
		ui.Column(c).
			Width(580).
			Background(pal.CardBg).
			Border(1, pal.Border).
			Radius(10).
			Padding(18).
			Gap(10).
			Children(func() {
				ui.Text(c, "连接配置导入与导出 (JSON)").FontSize(16).Bold().TextColor(pal.TextPrimary)
				ui.Text(c, "可复制下方 JSON 进行备份，或粘贴外部连接 JSON 数组后点击「导入并合并」：").
					FontSize(12).
					TextColor(pal.TextSecondary)

				ui.TextArea(c, &app.ImportExportText).
					Height(260).
					FillWidth().
					Font("Consolas")

				if app.ImportExportMsg != "" {
					ui.Text(c, app.ImportExportMsg).FontSize(12).Bold().TextColor(pal.Accent)
				}

				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(8).Children(func() {
						if ui.Button(c, "复制 JSON 到剪贴板").Clicked() {
							c.WriteClipboard(app.ImportExportText)
							app.ImportExportMsg = "已复制全部连接配置到剪贴板"
						}
						if ui.Button(c, "从剪贴板粘贴").Clicked() {
							clip := c.ReadClipboard()
							if strings.TrimSpace(clip) != "" {
								app.ImportExportText = clip
								app.ImportExportMsg = "已从剪贴板读取文本，请点击右侧「导入并合并」"
							}
						}
					})

					ui.Row(c).Gap(8).Children(func() {
						if ui.Button(c, "关闭").Clicked() {
							app.ShowImportExportModal = false
						}
						if ui.PrimaryButton(c, "导入并合并连接").Clicked() {
							n, err := app.Store.ImportConnectionsJSON(app.ImportExportText)
							if err != nil {
								app.ImportExportMsg = "导入失败: " + err.Error()
							} else {
								for _, conn := range app.Store.Config.Connections {
									app.ensureRuntime(conn.ID)
								}
								app.ImportExportMsg = fmt.Sprintf("成功导入并合并 %d 个连接!", n)
								app.SetStatus("已成功导入 %d 个连接配置", n)
							}
						}
					})
				})
			})
	})
}

// renderBatchDeleteModal 绘制按匹配表达式批量删除 Key 的预览确认弹窗
func (app *Application) renderBatchDeleteModal(c *ui.Context, pal Palette) {
	ui.Modal(c, &app.ShowBatchDeleteModal, func() {
		ui.Column(c).
			Width(520).
			Background(pal.CardBg).
			Border(1, pal.Border).
			Radius(10).
			Padding(18).
			Gap(10).
			Children(func() {
				ui.Text(c, "批量删除 Keys (Batch Delete)").FontSize(16).Bold().TextColor(pal.Danger)

				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &app.BatchDeletePattern).
						Placeholder("匹配模式 (例如 cache:* 或 session:*)").
						Grow(1)
					if ui.Button(c, "扫描预览匹配键").Clicked() {
						app.previewBatchDeleteKeysAsync()
					}
				})

				ui.Text(c, fmt.Sprintf("匹配到待删除的 Key 数量: %d 个", len(app.BatchDeletePreview))).
					FontSize(12).
					Bold().
					TextColor(pal.Warning)

				previewTxt := strings.Join(app.BatchDeletePreview, "\n")
				ui.TextArea(c, &previewTxt).
					Height(180).
					FillWidth().
					ReadOnly(true).
					Font("Consolas")

				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						app.ShowBatchDeleteModal = false
					}
					if ui.PrimaryButton(c, fmt.Sprintf("确认删除 (%d 个键)", len(app.BatchDeletePreview))).
						Disabled(len(app.BatchDeletePreview) == 0).
						Clicked() {
						app.executeBatchDeleteAsync()
					}
				})
			})
	})
}

// previewBatchDeleteKeysAsync 异步扫描匹配批量删除表达式的键列表以供用户确认
func (app *Application) previewBatchDeleteKeysAsync() {
	rt := app.ensureRuntime(app.BatchDeleteConnID)
	if !rt.Connected || rt.Client == nil {
		return
	}
	pattern := strings.TrimSpace(app.BatchDeletePattern)
	if pattern == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		keys, _, err := rt.Client.ScanKeys(ctx, pattern, false, 0, 2000)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("预览匹配键失败: %v", err)
				return
			}
			app.BatchDeletePreview = keys
		})
	}()
}

// executeBatchDeleteAsync 异步执行批量删除并刷新键浏览器
func (app *Application) executeBatchDeleteAsync() {
	connID := app.BatchDeleteConnID
	rt := app.ensureRuntime(connID)
	if !rt.Connected || rt.Client == nil || len(app.BatchDeletePreview) == 0 {
		return
	}
	keysToDelete := make([]string, len(app.BatchDeletePreview))
	copy(keysToDelete, app.BatchDeletePreview)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		deletedCount, err := rt.Client.DeleteKeys(ctx, keysToDelete...)
		app.RunUI(func() {
			if err != nil {
				app.SetStatus("批量删除失败: %v", err)
				return
			}
			app.ShowBatchDeleteModal = false
			app.ScanKeysAsync(connID, true, false)
			app.SetStatus("成功批量删除 %d 个 Key", deletedCount)
		})
	}()
}
