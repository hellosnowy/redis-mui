package util

import (
	"sort"
	"strings"
)

// KeyTreeNode 表示键命名空间前缀树中的单个节点（文件夹节点或具体键叶子节点）
type KeyTreeNode struct {
	// Name 当前层级的节点短名称
	Name string
	// FullPath 从根到当前节点的完整路径（对于叶子节点即为完整 Redis Key 名）
	FullPath string
	// IsLeaf 是否为实际存在的 Redis Key 叶子节点
	IsLeaf bool
	// KeyCount 当前节点（含所有子孙节点）包含的 Redis Key 总数
	KeyCount int
	// Depth 节点所在的树层级深度（从 0 开始）
	Depth int
	// Children 子目录或子键节点列表
	Children []*KeyTreeNode
	// childMap 构建阶段用于快速定位子目录节点的内部哈希映射
	childMap map[string]*KeyTreeNode
}

// FlatTreeRow 表示将展开状态的前缀树拍平后供虚拟列表高速渲染的单行结构
type FlatTreeRow struct {
	// Node 指向对应的树节点
	Node *KeyTreeNode
	// IsFolder 是否为命名空间目录行
	IsFolder bool
	// Expanded 目录当前是否处于展开状态
	Expanded bool
}

// BuildKeyTree 将平铺的键名切片按指定分隔符构建为多叉命名空间前缀树
// 核心关键算法：先按字典序排序键名，再沿分隔符逐级拆分路径插入多叉树，并递归汇总各目录的子键数量
func BuildKeyTree(keys []string, separator string) []*KeyTreeNode {
	if len(keys) == 0 {
		return nil
	}
	if separator == "" {
		separator = ":"
	}

	sortedKeys := make([]string, len(keys))
	copy(sortedKeys, keys)
	sort.Strings(sortedKeys)

	root := &KeyTreeNode{
		childMap: make(map[string]*KeyTreeNode),
	}

	for _, fullKey := range sortedKeys {
		parts := strings.Split(fullKey, separator)
		if len(parts) <= 1 {
			// 不含分隔符的顶层键直接作为叶子节点挂载
			leaf := &KeyTreeNode{
				Name:     fullKey,
				FullPath: fullKey,
				IsLeaf:   true,
				KeyCount: 1,
				Depth:    0,
			}
			root.Children = append(root.Children, leaf)
			continue
		}

		curr := root
		var pathBuilder strings.Builder
		// 遍历除最后一段外的命名空间目录层级
		for i := 0; i < len(parts)-1; i++ {
			seg := parts[i]
			if i > 0 {
				pathBuilder.WriteString(separator)
			}
			pathBuilder.WriteString(seg)
			folderPath := pathBuilder.String()

			if curr.childMap == nil {
				curr.childMap = make(map[string]*KeyTreeNode)
			}
			folderNode, exists := curr.childMap[seg]
			if !exists {
				folderNode = &KeyTreeNode{
					Name:     seg,
					FullPath: folderPath,
					IsLeaf:   false,
					Depth:    i,
					childMap: make(map[string]*KeyTreeNode),
				}
				curr.childMap[seg] = folderNode
				curr.Children = append(curr.Children, folderNode)
			}
			folderNode.KeyCount++
			curr = folderNode
		}

		// 最后一段作为实际叶子键节点插入当前目录
		leafName := parts[len(parts)-1]
		if leafName == "" {
			leafName = "(empty)"
		}
		leaf := &KeyTreeNode{
			Name:     leafName,
			FullPath: fullKey,
			IsLeaf:   true,
			KeyCount: 1,
			Depth:    len(parts) - 1,
		}
		curr.Children = append(curr.Children, leaf)
	}

	// 对每一层子节点排序：文件夹排在前面，具体键叶子排在后面，同类按名称字典序排列
	sortTreeChildren(root)
	return root.Children
}

// sortTreeChildren 递归将每个目录节点的子节点按“目录优先、字典序次之”进行排序，并释放临时 childMap
func sortTreeChildren(node *KeyTreeNode) {
	if len(node.Children) == 0 {
		node.childMap = nil
		return
	}
	sort.SliceStable(node.Children, func(i, j int) bool {
		a, b := node.Children[i], node.Children[j]
		if a.IsLeaf != b.IsLeaf {
			return !a.IsLeaf
		}
		return a.Name < b.Name
	})
	for _, child := range node.Children {
		sortTreeChildren(child)
	}
	node.childMap = nil
}

// FlattenVisibleTree 根据展开状态表 expandedMap 将前缀树拍平为可见行切片，支持海量节点下的 O(可见行数) 虚拟列表渲染
func FlattenVisibleTree(roots []*KeyTreeNode, expandedMap map[string]bool) []FlatTreeRow {
	var rows []FlatTreeRow
	var walk func(nodes []*KeyTreeNode)
	walk = func(nodes []*KeyTreeNode) {
		for _, n := range nodes {
			if n.IsLeaf {
				rows = append(rows, FlatTreeRow{
					Node:     n,
					IsFolder: false,
				})
			} else {
				isExp := expandedMap[n.FullPath]
				rows = append(rows, FlatTreeRow{
					Node:     n,
					IsFolder: true,
					Expanded: isExp,
				})
				if isExp {
					walk(n.Children)
				}
			}
		}
	}
	walk(roots)
	return rows
}

// CollectFolderKeys 递归收集指定命名空间目录节点下的所有叶子 Redis Key 全名（用于按目录批量删除或导出）
func CollectFolderKeys(node *KeyTreeNode) []string {
	var result []string
	var walk func(n *KeyTreeNode)
	walk = func(n *KeyTreeNode) {
		if n == nil {
			return
		}
		if n.IsLeaf {
			result = append(result, n.FullPath)
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(node)
	return result
}
