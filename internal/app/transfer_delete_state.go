package app

import (
	"strings"

	"redis-mui/internal/redis"
)

// TransferDeleteState 保存连接导入导出与批量删除弹窗状态。
type TransferDeleteState struct {
	// ShowImportExportModal 控制连接配置 JSON 导入/导出弹窗。
	ShowImportExportModal bool
	// ImportExportText 保存导入或导出的 JSON 文本。
	ImportExportText string
	// ImportExportMsg 保存导入/导出的局部反馈。
	ImportExportMsg string
	// ImportExportError 标记导入/导出反馈是否为错误。
	ImportExportError bool
	// ImportExportBusy 防止重复执行导入。
	ImportExportBusy bool

	// ShowBatchDeleteModal 控制批量删除确认弹窗。
	ShowBatchDeleteModal bool
	// BatchDeleteConnID 是批量删除操作目标连接 ID。
	BatchDeleteConnID string
	// BatchDeletePattern 是待扫描的 Redis 匹配模式。
	BatchDeletePattern string
	// BatchDeletePreview 是最近一次扫描返回的键名快照。
	BatchDeletePreview []string
	// BatchDeleteError 保存批量删除弹窗内的局部错误。
	BatchDeleteError string
	// BatchDeleteConfirmed 记录用户是否确认删除当前预览键。
	BatchDeleteConfirmed bool
	// BatchDeletePreviewBusy 表示正在异步扫描一次预览批次。
	BatchDeletePreviewBusy bool
	// BatchDeleteBusy 表示正在异步删除已确认的预览键。
	BatchDeleteBusy bool
	// BatchDeleteGeneration 用于丢弃旧弹窗或旧模式对应的异步结果。
	BatchDeleteGeneration uint64
	// BatchDeletePreviewConnID 是生成当前预览的连接 ID。
	BatchDeletePreviewConnID string
	// BatchDeletePreviewDB 是生成当前预览时连接选中的 Redis DB。
	BatchDeletePreviewDB int
	// BatchDeletePreviewPattern 是生成当前预览时扫描的匹配模式。
	BatchDeletePreviewPattern string
	// BatchDeletePreviewClient 标记生成当前预览的客户端会话。
	BatchDeletePreviewClient *redis.ClientWrapper
	// BatchDeletePreviewPartial 表示 SCAN 返回了非零游标，预览仅包含本批次。
	BatchDeletePreviewPartial bool

	// ShowSingleDeleteModal 控制单个 Key 删除确认弹窗。
	ShowSingleDeleteModal bool
	// SingleDeleteConnID 是待删除 Key 所属的连接 ID。
	SingleDeleteConnID string
	// SingleDeleteKey 是待删除的完整 Key 名称。
	SingleDeleteKey string
	// SingleDeleteDB 是打开确认弹窗时连接选中的 Redis DB。
	SingleDeleteDB int
	// SingleDeleteClient 标记打开确认弹窗时的客户端会话。
	SingleDeleteClient *redis.ClientWrapper
	// SingleDeleteError 保存单键删除弹窗内的局部错误。
	SingleDeleteError string
	// SingleDeleteBusy 表示正在异步执行单键删除。
	SingleDeleteBusy bool
	// SingleDeleteGeneration 用于丢弃旧弹窗对应的异步结果。
	SingleDeleteGeneration uint64
}

// batchPreviewValid 确认预览仍属于当前弹窗、连接会话、数据库和匹配模式。
func (app *Application) batchPreviewValid() bool {
	if !app.ShowBatchDeleteModal || len(app.BatchDeletePreview) == 0 {
		return false
	}

	pattern := strings.TrimSpace(app.BatchDeletePattern)
	if pattern == "" ||
		app.BatchDeleteConnID == "" ||
		app.BatchDeletePreviewConnID != app.BatchDeleteConnID ||
		app.BatchDeletePreviewPattern != pattern ||
		app.BatchDeletePreviewClient == nil {
		return false
	}

	rt, ok := app.Runtimes[app.BatchDeleteConnID]
	if !ok || rt.Client == nil || rt.Client != app.BatchDeletePreviewClient {
		return false
	}
	return rt.Client.CurrentDB == app.BatchDeletePreviewDB
}
