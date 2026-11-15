package app

// NewKeyDialogState 保存新建 Key 弹窗的局部反馈、忙碌状态与异步代次。
type NewKeyDialogState struct {
	// NewKeyError 是当前弹窗显示的校验或创建错误。
	NewKeyError string
	// NewKeyBusy 表示创建命令正在执行。
	NewKeyBusy bool
	// NewKeyGeneration 用于忽略已关闭或重开的弹窗对应的旧回调。
	NewKeyGeneration uint64
}
