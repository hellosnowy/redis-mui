package util

import "testing"

// TestBuildKeyTreeAndFlatten 验证命名空间前缀树构建、子键计数与虚拟列表拍平逻辑
func TestBuildKeyTreeAndFlatten(t *testing.T) {
	keys := []string{
		"app:user:1001",
		"app:user:1002",
		"app:session:abc",
		"config:version",
		"standalone_key",
	}

	roots := BuildKeyTree(keys, ":")
	if len(roots) != 3 {
		t.Fatalf("期望顶层包含 3 个节点 (app, config, standalone_key)，实际为 %d", len(roots))
	}

	// 目录应排在叶子节点之前：roots[0] = app, roots[1] = config, roots[2] = standalone_key
	if roots[0].Name != "app" || roots[0].IsLeaf || roots[0].KeyCount != 3 {
		t.Fatalf("app 目录节点统计不匹配: %+v", roots[0])
	}
	if roots[1].Name != "config" || roots[1].IsLeaf || roots[1].KeyCount != 1 {
		t.Fatalf("config 目录节点统计不匹配: %+v", roots[1])
	}
	if roots[2].Name != "standalone_key" || !roots[2].IsLeaf {
		t.Fatalf("standalone_key 叶子节点不匹配: %+v", roots[2])
	}

	// 默认全部折叠时，可见行应只有 3 行
	expanded := map[string]bool{}
	flat := FlattenVisibleTree(roots, expanded)
	if len(flat) != 3 {
		t.Fatalf("全部折叠时应有 3 行可见，实际为 %d", len(flat))
	}

	// 展开 app 与 app:user 后，应增加 session、user 两个子目录及 1001、1002 两个叶子键（共 3 + 2 + 2 = 7 行）
	expanded["app"] = true
	expanded["app:user"] = true
	flatExpanded := FlattenVisibleTree(roots, expanded)
	if len(flatExpanded) != 7 {
		t.Fatalf("展开后期望 7 行可见，实际为 %d", len(flatExpanded))
	}

	// 验证按目录递归收集所有 Key
	collected := CollectFolderKeys(roots[0])
	if len(collected) != 3 {
		t.Fatalf("期望从 app 目录收集到 3 个 Key，实际为 %d", len(collected))
	}
}
