package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"strconv"
	"strings"

	"gin-learn/internal/agent/sandbox"
)

// 文件工具全部在容器里执行（每条都是一次 docker exec），宿主机不碰任何文件。
type FileTools struct {
	box *sandbox.Docker
}

const (
	maxReadSize  = 1 << 20   // 超过 1MB 不让读
	maxWriteSize = 256 << 10 // 单次写入上限
)

func newFileTools(box *sandbox.Docker) *FileTools {
	return &FileTools{box: box}
}

// resolve 把模型给的路径变成 "/workspace 下的相对路径"。
func (f *FileTools) resolve(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("path 不能为空")
	}
	// /workspace/a.py → a.py
	if p == sandbox.Workspace {
		p = "."
	} else if after, ok := strings.CutPrefix(p, sandbox.Workspace+"/"); ok {
		p = after
	}
	if path.IsAbs(p) {
		return "", fmt.Errorf("路径越界：只允许 %s 内的文件", sandbox.Workspace)
	}
	p = path.Clean(p)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("路径越界：只允许 %s 内的文件", sandbox.Workspace)
	}
	return p, nil
}

// run 执行一段脚本。脚本约定：
//   - 出错时输出一行 "ERR: 原因" 并正常退出
//   - 否则输出文件内容/列表
func (f *FileTools) run(ctx context.Context, script string) (string, error) {
	res, err := f.box.Exec(ctx, script, 0)
	if err != nil {
		return "", err
	}
	out := res.Stdout
	if after, ok := strings.CutPrefix(out, "ERR: "); ok {
		return "", fmt.Errorf("%s", strings.TrimSpace(after))
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("%s", strings.TrimSpace(res.Stderr))
	}
	return out, nil
}

// ---------- read_file ----------

type ReadFileArgs struct {
	Path   string `json:"path" jsonschema:"required" jsonschema_description:"文件路径（相对 /workspace，或写 /workspace/xxx）"`
	Offset int    `json:"offset,omitempty" jsonschema_description:"从第几行开始读，默认 1"`
	Limit  int    `json:"limit,omitempty" jsonschema_description:"最多读多少行，默认 500"`
}

func (f *FileTools) ReadFile(ctx context.Context, in ReadFileArgs) (string, error) {
	rel, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}

	offset := in.Offset
	if offset <= 0 {
		offset = 1
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 500
	}

	script := fmt.Sprintf(`
f=%s
[ -e "$f" ] || { echo "ERR: 文件不存在: %s"; exit 0; }
[ -d "$f" ] && { echo "ERR: %s 是目录，请用 list_dir"; exit 0; }
[ "$(wc -c < "$f")" -gt %d ] && { echo "ERR: 文件超过 1MB，请用 search_files 定位后再读"; exit 0; }
tr -d '\000' < "$f" | cmp -s - "$f" || { echo "ERR: 这是二进制文件"; exit 0; }
awk 'END{print "TOTAL: " NR}' "$f"
awk -v s=%d -v e=%d 'NR>=s && NR<=e {printf "%%d: %%s\n", NR, $0}' "$f"
`, sandbox.Quote("./"+rel), rel, rel, maxReadSize, offset, offset+limit-1)

	out, err := f.run(ctx, script)
	if err != nil {
		return "", err
	}

	var body strings.Builder
	total := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "TOTAL: ") {
			total, _ = strconv.Atoi(strings.TrimPrefix(line, "TOTAL: "))
			continue
		}
		if line == "" {
			continue
		}
		body.WriteString(line)
		body.WriteString("\n")
	}

	end := offset + limit - 1
	if end < total {
		fmt.Fprintf(&body, "... [共 %d 行，读到第 %d 行，可用 offset=%d 继续]\n", total, end, end+1)
	}
	return body.String(), nil
}

// ---------- write_file ----------

type WriteFileArgs struct {
	Path    string `json:"path" jsonschema:"required" jsonschema_description:"文件路径（相对 /workspace）"`
	Content string `json:"content" jsonschema:"required" jsonschema_description:"文件的完整内容"`
	Append  bool   `json:"append,omitempty" jsonschema_description:"true 追加，默认覆盖"`
}

func (f *FileTools) WriteFile(ctx context.Context, in WriteFileArgs) (string, error) {
	rel, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}
	if len(in.Content) > maxWriteSize {
		return "", fmt.Errorf("内容超过 256KB 上限")
	}

	redirect := ">"
	verb := "覆盖写入"
	if in.Append {
		redirect = ">>"
		verb = "追加"
	}

	// 内容用 base64 从 stdin 传进去，避免 shell 转义问题
	script := fmt.Sprintf(`
f=%s
d=$(dirname "$f")
[ "$d" != "." ] && mkdir -p -- "$d"
base64 -d %s "$f" || { echo "ERR: 写入失败"; exit 0; }
echo "已%s，共 $(wc -c < "$f") 字节"
`, sandbox.Quote("./"+rel), redirect, verb)

	res, err := f.box.ExecWithStdin(ctx, script, []byte(base64.StdEncoding.EncodeToString([]byte(in.Content))), 0)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(res.Stdout, "ERR: ") {
		return "", fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(res.Stdout, "ERR: ")))
	}
	return strings.TrimSpace(res.Stdout), nil
}

// ---------- edit_file ----------

type EditFileArgs struct {
	Path    string `json:"path" jsonschema:"required" jsonschema_description:"文件路径（相对 /workspace）"`
	OldText string `json:"old_text" jsonschema:"required" jsonschema_description:"要被替换的原文，必须在文件里唯一出现"`
	NewText string `json:"new_text" jsonschema:"required" jsonschema_description:"替换后的内容，传空串等于删掉这段"`
}

// EditFile 替换文件里唯一出现的一段文本。比 write_file 安全：模型不需要
// 重写整个文件，也就不会在重写时忘掉别的条目。
func (f *FileTools) EditFile(ctx context.Context, in EditFileArgs) (string, error) {
	if in.OldText == "" {
		return "", fmt.Errorf("old_text 不能为空；整篇重写请用 write_file")
	}
	rel, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}

	script := fmt.Sprintf(`
f=%s
[ -e "$f" ] || { echo "ERR: 文件不存在: %s"; exit 0; }
[ -d "$f" ] && { echo "ERR: %s 是目录"; exit 0; }
[ "$(wc -c < "$f")" -gt %d ] && { echo "ERR: 文件超过 1MB，不支持编辑"; exit 0; }
cat -- "$f"
`, sandbox.Quote("./"+rel), rel, rel, maxReadSize)

	original, err := f.run(ctx, script)
	if err != nil {
		return "", err
	}

	switch n := strings.Count(original, in.OldText); n {
	case 0:
		return "", fmt.Errorf("old_text 在 %s 里找不到，先用 read_file 确认原文", rel)
	case 1:
	default:
		return "", fmt.Errorf("old_text 在 %s 里出现了 %d 次，把上下文写长一点保证唯一", rel, n)
	}

	updated := strings.Replace(original, in.OldText, in.NewText, 1)
	if _, err := f.WriteFile(ctx, WriteFileArgs{Path: in.Path, Content: updated}); err != nil {
		return "", err
	}
	return fmt.Sprintf("已修改 %s", rel), nil
}

// ---------- list_dir ----------

type ListDirArgs struct {
	Path      string `json:"path,omitempty" jsonschema_description:"目录路径，默认 /workspace"`
	Recursive bool   `json:"recursive,omitempty" jsonschema_description:"是否递归，默认只列一层"`
}

func (f *FileTools) ListDir(ctx context.Context, in ListDirArgs) (string, error) {
	dir := in.Path
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	rel, err := f.resolve(dir)
	if err != nil {
		return "", err
	}

	extra := "-maxdepth 1"
	if in.Recursive {
		extra = ""
	}

	script := fmt.Sprintf(`
[ -d %s ] || { echo "ERR: 目录不存在: %s"; exit 0; }
find -- %s -mindepth 1 %s -printf '%%y %%10s %%P\n' | sort -k3 | head -n 500
`, sandbox.Quote("./"+rel), rel, sandbox.Quote("./"+rel), extra)

	out, err := f.run(ctx, script)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "（空目录）", nil
	}

	var lines []string
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.HasPrefix(l, "d") {
			l += "/"
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n"), nil
}

// ---------- search_files ----------

type SearchFilesArgs struct {
	Pattern string `json:"pattern" jsonschema:"required" jsonschema_description:"要搜索的子串（区分大小写）"`
	Path    string `json:"path,omitempty" jsonschema_description:"从哪个目录开始搜，默认 /workspace"`
	Glob    string `json:"glob,omitempty" jsonschema_description:"只搜匹配的文件，例如 *.go"`
}

func (f *FileTools) SearchFiles(ctx context.Context, in SearchFilesArgs) (string, error) {
	if in.Pattern == "" {
		return "", fmt.Errorf("pattern 不能为空")
	}
	dir := in.Path
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	rel, err := f.resolve(dir)
	if err != nil {
		return "", err
	}

	include := ""
	if in.Glob != "" {
		include = "--include=" + sandbox.Quote(in.Glob)
	}

	script := fmt.Sprintf(`
[ -d %s ] || { echo "ERR: 目录不存在: %s"; exit 0; }
grep -rnI -F %s -e %s -- %s 2>/dev/null | head -n 51
`, sandbox.Quote("./"+rel), rel, include, sandbox.Quote(in.Pattern), sandbox.Quote("./"+rel))

	out, err := f.run(ctx, script)
	if err != nil {
		return "", err
	}

	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return fmt.Sprintf("没有找到 %q", in.Pattern), nil
	}
	truncated := len(lines) > 50
	if truncated {
		lines = lines[:50]
	}

	res := fmt.Sprintf("共 %d 条命中：\n%s", len(lines), strings.Join(lines, "\n"))
	if truncated {
		res += "\n... [已截断]"
	}
	return res, nil
}

// ---------- file_info ----------

type FileInfoArgs struct {
	Path string `json:"path" jsonschema:"required" jsonschema_description:"文件或目录路径"`
}

func (f *FileTools) FileInfo(ctx context.Context, in FileInfoArgs) (string, error) {
	rel, err := f.resolve(in.Path)
	if err != nil {
		return "", err
	}

	script := fmt.Sprintf(`
f=%s
[ -e "$f" ] || { echo "ERR: 路径不存在: %s"; exit 0; }
stat -c '类型: %%F' -- "$f"
stat -c '大小: %%s 字节' -- "$f"
stat -c '权限: %%A' -- "$f"
stat -c '修改时间: %%y' -- "$f"
[ -f "$f" ] && echo "行数: $(awk 'END{print NR}' "$f")"
`, sandbox.Quote("./"+rel), rel)

	return f.run(ctx, script)
}
