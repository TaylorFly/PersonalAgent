package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 所有文件工具都被限制在 root 目录内。
// 没有这层限制，模型（或任何能影响它的人）可以让它读 ~/.ssh/id_rsa、.env 里的 API key。
type FileTools struct {
	root string
}

const (
	maxReadSource  = 1 << 20   // 单个文件最大 1MB，超过不让读
	maxWriteSize   = 256 << 10 // 单次写入最大 256KB
	maxReadOutput  = 32 << 10  // 单次返回给模型最多 32KB（token 很贵）
	maxWalkEntries = 500       // 目录/搜索结果条数上限
	maxLineLen     = 200       // 搜索结果每行截断长度
)

// NewFileRegistry 组装一个带文件工具集的 Registry。
// root 是允许访问的根目录（空 = 当前工作目录）。
func NewFileRegistry(root string) (*Registry, error) {
	ft, err := newFileTools(root)
	if err != nil {
		return nil, err
	}

	return NewRegistry().
		AddToolAs("read_file",
			"读取文本文件内容，返回带行号的文本。用户要看代码、配置、日志文件时使用。",
			ft.ReadFile).
		AddToolAs("write_file",
			"把内容写入文件（默认覆盖，append=true 时追加）。用户要求修改、创建、保存文件时使用。",
			ft.WriteFile).
		AddToolAs("list_dir",
			"列出目录下的文件和子目录。想知道某个目录里有什么时使用。",
			ft.ListDir).
		AddToolAs("search_files",
			"在目录下的文本文件里搜索子串，返回 文件:行号: 内容。用户要找某个关键词/函数定义在哪时使用。",
			ft.SearchFiles).
		AddToolAs("file_info",
			"查看文件或目录的元信息（大小、权限、修改时间、行数）。",
			ft.FileInfo), nil
}

func newFileTools(root string) (*FileTools, error) {
	if strings.TrimSpace(root) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		root = wd
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("根目录不可用: %w", err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("根目录不是目录: %s", abs)
	}
	return &FileTools{root: abs}, nil
}

// resolve 把模型给的路径解析成绝对路径，并保证没逃出 root。
// 软链接会被解开后再检查，否则 ln -s /etc root/etc 就能绕过。
func (f *FileTools) resolve(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("path 不能为空")
	}

	var abs string
	if filepath.IsAbs(p) {
		abs = filepath.Clean(p)
	} else {
		abs = filepath.Join(f.root, p)
	}

	rootReal := f.root
	if r, err := filepath.EvalSymlinks(f.root); err == nil {
		rootReal = r
	}

	// 文件可能还不存在（写文件场景），那就解析父目录
	real := abs
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		real = r
	} else if r, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		real = filepath.Join(r, filepath.Base(abs))
	}

	rel, err := filepath.Rel(rootReal, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越界：只允许访问 %s 内的文件", rootReal)
	}
	return abs, nil
}

// ---------- read_file ----------

type ReadFileArgs struct {
	Path   string `json:"path" jsonschema:"required" jsonschema_description:"文件路径，相对根目录或绝对路径（必须在根目录内）"`
	Offset int    `json:"offset,omitempty" jsonschema_description:"从第几行开始读（从 1 开始），默认 1"`
	Limit  int    `json:"limit,omitempty" jsonschema_description:"最多读多少行，默认 500"`
}

func (f *FileTools) ReadFile(ctx context.Context, in ReadFileArgs) (string, error) {
	path, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}

	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		return "", fmt.Errorf("%s 是目录，请用 list_dir", in.Path)
	}
	if fi.Size() > maxReadSource {
		return "", fmt.Errorf("文件 %d 字节，超过读取上限 %d，请用 search_files 定位后再读片段", fi.Size(), maxReadSource)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if isBinary(b) {
		return "", errors.New("这是二进制文件，无法按文本读取")
	}

	lines := strings.Split(string(b), "\n")
	total := len(lines)

	offset := in.Offset
	if offset <= 0 {
		offset = 1
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 500
	}
	start := offset - 1
	if start >= total {
		return "", fmt.Errorf("offset %d 超出文件总行数 %d", offset, total)
	}
	end := start + limit
	truncated := end < total
	if end > total {
		end = total
	}

	var sb strings.Builder
	for i := start; i < end; i++ {
		fmt.Fprintf(&sb, "%d: %s\n", i+1, lines[i])
	}
	out := sb.String()

	if truncated {
		out += fmt.Sprintf("... [已截断：共 %d 行，本次读到第 %d 行，可用 offset=%d 继续]\n", total, end, end+1)
	}
	return clamp(out, maxReadOutput), nil
}

// ---------- write_file ----------

type WriteFileArgs struct {
	Path    string `json:"path" jsonschema:"required" jsonschema_description:"要写入的文件路径（必须在根目录内，父目录不存在会自动创建）"`
	Content string `json:"content" jsonschema:"required" jsonschema_description:"文件的完整内容"`
	Append  bool   `json:"append,omitempty" jsonschema_description:"true 时追加到末尾；默认 false 覆盖整个文件"`
}

func (f *FileTools) WriteFile(ctx context.Context, in WriteFileArgs) (string, error) {
	path, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}
	if len(in.Content) > maxWriteSize {
		return "", fmt.Errorf("内容 %d 字节，超过单次写入上限 %d", len(in.Content), maxWriteSize)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}

	flags := os.O_CREATE | os.O_WRONLY
	verb := "覆盖写入"
	if in.Append {
		flags |= os.O_APPEND
		verb = "追加"
	} else {
		flags |= os.O_TRUNC
	}

	fh, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return "", err
	}
	defer fh.Close()

	n, err := fh.WriteString(in.Content)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("已%s %d 字节到 %s", verb, n, path), nil
}

// ---------- list_dir ----------

type ListDirArgs struct {
	Path      string `json:"path,omitempty" jsonschema_description:"目录路径，默认根目录"`
	Recursive bool   `json:"recursive,omitempty" jsonschema_description:"true 时递归列出子目录（最多 500 条）"`
}

func (f *FileTools) ListDir(ctx context.Context, in ListDirArgs) (string, error) {
	dir := in.Path
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	path, err := f.resolve(dir)
	if err != nil {
		return "", err
	}

	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s 不是目录，请用 read_file", dir)
	}

	var lines []string
	truncated := false

	add := func(p string, d os.DirEntry) bool {
		info, err := d.Info()
		if err != nil {
			return true
		}
		rel, _ := filepath.Rel(path, p)
		name := filepath.ToSlash(rel)
		if d.IsDir() {
			lines = append(lines, fmt.Sprintf("d %10s  %s/", "-", name))
		} else {
			lines = append(lines, fmt.Sprintf("f %10d  %s", info.Size(), name))
		}
		if len(lines) >= maxWalkEntries {
			truncated = true
			return false
		}
		return true
	}

	if in.Recursive {
		err = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // 单个条目读不了就跳过
			}
			if p != path && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			if p == path {
				return nil
			}
			if !add(p, d) {
				return filepath.SkipAll
			}
			return nil
		})
	} else {
		var entries []os.DirEntry
		entries, err = os.ReadDir(path)
		if err == nil {
			sort.Slice(entries, func(i, j int) bool {
				if entries[i].IsDir() != entries[j].IsDir() {
					return entries[i].IsDir()
				}
				return entries[i].Name() < entries[j].Name()
			})
			for _, d := range entries {
				if !add(filepath.Join(path, d.Name()), d) {
					break
				}
			}
		}
	}
	if err != nil {
		return "", err
	}

	if len(lines) == 0 {
		return "（空目录）", nil
	}
	out := strings.Join(lines, "\n")
	if truncated {
		out += fmt.Sprintf("\n... [已截断：最多列出 %d 条]", maxWalkEntries)
	}
	return clamp(out, maxReadOutput), nil
}

// ---------- search_files ----------

type SearchFilesArgs struct {
	Pattern string `json:"pattern" jsonschema:"required" jsonschema_description:"要搜索的子串（区分大小写）"`
	Path    string `json:"path,omitempty" jsonschema_description:"从哪个目录开始搜，默认根目录"`
	Glob    string `json:"glob,omitempty" jsonschema_description:"只搜匹配的文件，例如 *.go；默认搜所有文本文件"`
	MaxHits int    `json:"max_hits,omitempty" jsonschema_description:"最多返回多少条命中，默认 50"`
}

func (f *FileTools) SearchFiles(ctx context.Context, in SearchFilesArgs) (string, error) {
	if in.Pattern == "" {
		return "", errors.New("pattern 不能为空")
	}
	dir := in.Path
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	root, err := f.resolve(dir)
	if err != nil {
		return "", err
	}

	maxHits := in.MaxHits
	if maxHits <= 0 {
		maxHits = 50
	}

	var hits []string
	scanned := 0
	truncated := false

	err = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if in.Glob != "" {
			if ok, _ := filepath.Match(in.Glob, d.Name()); !ok {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxReadSource {
			return nil
		}

		b, err := os.ReadFile(p)
		if err != nil || isBinary(b) {
			return nil
		}
		scanned++

		rel, _ := filepath.Rel(root, p)
		for i, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, in.Pattern) {
				continue
			}
			hits = append(hits, fmt.Sprintf("%s:%d: %s",
				filepath.ToSlash(rel), i+1, clamp(strings.TrimSpace(line), maxLineLen)))
			if len(hits) >= maxHits {
				truncated = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}

	if len(hits) == 0 {
		return fmt.Sprintf("在 %d 个文本文件中没有找到 %q", scanned, in.Pattern), nil
	}
	out := fmt.Sprintf("共 %d 条命中（搜索了 %d 个文件）：\n%s", len(hits), scanned, strings.Join(hits, "\n"))
	if truncated {
		out += fmt.Sprintf("\n... [已截断：最多返回 %d 条]", maxHits)
	}
	return clamp(out, maxReadOutput), nil
}

// ---------- file_info ----------

type FileInfoArgs struct {
	Path string `json:"path" jsonschema:"required" jsonschema_description:"文件或目录路径"`
}

func (f *FileTools) FileInfo(ctx context.Context, in FileInfoArgs) (string, error) {
	path, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}

	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}

	out := fmt.Sprintf("路径: %s\n类型: %s\n大小: %d 字节\n权限: %s\n修改时间: %s",
		path, kindOf(fi), fi.Size(), fi.Mode().String(), fi.ModTime().Format("2006-01-02 15:04:05"))

	if !fi.IsDir() && fi.Size() <= maxReadSource {
		if b, err := os.ReadFile(path); err == nil && !isBinary(b) {
			lines := bytes.Count(b, []byte("\n")) + 1
			out += fmt.Sprintf("\n行数: %d", lines)
		}
	}
	return out, nil
}

// ---------- 小工具 ----------

func skipDir(name string) bool {
	switch name {
	case ".git", "node_modules", "vendor", ".idea", ".vscode", "__pycache__", ".venv":
		return true
	}
	return false
}

func isBinary(b []byte) bool {
	n := min(len(b), 8000)
	return bytes.IndexByte(b[:n], 0) >= 0
}

func clamp(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n... [输出过长已截断]"
}

func kindOf(fi os.FileInfo) string {
	if fi.IsDir() {
		return "目录"
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "符号链接"
	}
	return "文件"
}
