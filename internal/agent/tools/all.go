package tools

import "gin-learn/internal/agent/sandbox"

// NewSandboxRegistry 组装整套工具：6 个文件工具 + bash，全部在容器里执行。
func NewSandboxRegistry(box *sandbox.Docker) *Registry {
	ft := newFileTools(box)

	return NewRegistry().
		Add("read_file", "读取文本文件内容，返回带行号的文本。", ft.ReadFile).
		Add("write_file", "把内容写入文件（默认覆盖，append=true 追加）。", ft.WriteFile).
		Add("edit_file", "把文件里唯一出现的一段文本替换成新内容；改已有文件优先用它，整篇重写才用 write_file。", ft.EditFile).
		Add("list_dir", "列出目录下的文件和子目录。", ft.ListDir).
		Add("search_files", "在文本文件里搜索子串，返回 文件:行号: 内容。", ft.SearchFiles).
		Add("file_info", "查看文件或目录的元信息（大小、权限、修改时间、行数）。", ft.FileInfo).
		Add("bash", "在隔离沙箱里执行 shell 命令。沙箱断网、非 root、根只读，只有 /workspace 可写。"+
			"不支持交互式命令；每次执行是独立进程，不保留 cd/export 状态，要持久化请写文件。", newBashTool(box))
}
