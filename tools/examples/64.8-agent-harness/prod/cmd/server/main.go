// mcp-server：生产版示例的「工具服务端」。
//
// 它是一个真实的 MCP（Model Context Protocol）server，走 stdio 传输，
// 用官方 Go SDK 的 mcp.AddTool 注册四个工具：
//
//	search_docs  只读，在 workspace 里搜 .md/.txt
//	read_file    只读，只能读 workspace 之内、不以 .. 越界的文件
//	write_note   写，需要 harness 侧审批；READONLY=1 时服务端也拒绝
//	run_shell    写，在 workspace 内执行 sh -c，带超时；READONLY=1 时拒绝
//
// 服务端只写 stderr，stdout 留给 MCP 的 JSON-RPC 帧。
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type searchArgs struct {
	Query string `json:"query" jsonschema:"keywords to look for in workspace docs; every word must appear on the same line"`
}

type readArgs struct {
	Path  string `json:"path" jsonschema:"relative path inside the workspace root"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum number of lines to return (1-2000); 0 means 2000"`
}

type writeArgs struct {
	Path    string `json:"path" jsonschema:"relative path inside the workspace root"`
	Content string `json:"content" jsonschema:"UTF-8 text to write to the file"`
}

type shellArgs struct {
	Command string `json:"command" jsonschema:"shell command to run inside the workspace"`
}

type sandbox struct {
	root     string
	readonly bool
	timeout  time.Duration
}

// resolve 是文件工具的沙箱边界：只接受 workspace 之内的相对路径。
func (s *sandbox) resolve(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", errors.New("ERROR: path is required")
	}
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("ERROR: path escapes workspace root: %q", rel)
	}
	full := filepath.Join(s.root, clean)
	back, err := filepath.Rel(s.root, full)
	if err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("ERROR: path escapes workspace root: %q", rel)
	}
	return full, nil
}

func (s *sandbox) search(query string) (string, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return "", errors.New("ERROR: query is empty")
	}
	var hits []string
	_ = filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".md" && ext != ".txt" {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		rel, _ := filepath.Rel(s.root, p)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			low := strings.ToLower(sc.Text())
			matched := true
			for _, w := range words {
				if !strings.Contains(low, w) {
					matched = false
					break
				}
			}
			if matched && len(hits) < 6 {
				hits = append(hits, fmt.Sprintf("%s:%d: %s", filepath.ToSlash(rel), lineNo, strings.TrimSpace(sc.Text())))
			}
		}
		return nil
	})
	if len(hits) == 0 {
		return "no matches for: " + query, nil
	}
	return strings.Join(hits, "\n"), nil
}

func (s *sandbox) readFile(rel string, limit int) (string, error) {
	full, err := s.resolve(rel)
	if err != nil {
		return "", err
	}
	if limit == 0 {
		limit = 2000
	}
	if limit < 1 || limit > 2000 {
		return "", fmt.Errorf("ERROR: limit must be between 1 and 2000, got %d", limit)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("ERROR: cannot read %q: %v", rel, err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) > limit {
		lines = lines[:limit]
	}
	return strings.Join(lines, "\n"), nil
}

func (s *sandbox) writeNote(rel, content string) (string, error) {
	if s.readonly {
		return "", errors.New("DENIED: server is read-only (READONLY=1); write_note is disabled")
	}
	full, err := s.resolve(rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", fmt.Errorf("ERROR: mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("ERROR: write: %v", err)
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), rel), nil
}

func (s *sandbox) runShell(command string) (string, error) {
	if s.readonly {
		return "", errors.New("DENIED: server is read-only (READONLY=1); run_shell is disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = s.root
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("TIMEOUT: command exceeded %s and was killed; output so far: %q", s.timeout, text)
	}
	if err != nil {
		return "", fmt.Errorf("EXIT_ERROR: %v; output: %q", err, text)
	}
	if text == "" {
		text = "(no output)"
	}
	return text, nil
}

func textResult(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func main() {
	root := os.Getenv("WORKSPACE_ROOT")
	if root == "" {
		root = "/work/workspace"
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bad WORKSPACE_ROOT: %v\n", err)
		os.Exit(1)
	}
	s := &sandbox{root: abs, readonly: os.Getenv("READONLY") == "1", timeout: 2 * time.Second}
	if v := os.Getenv("SHELL_TIMEOUT_MS"); v != "" {
		if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
			s.timeout = time.Duration(ms) * time.Millisecond
		}
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "luban648-tools", Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: "Workspace tools. Writes need approval from the harness; READONLY=1 disables write_note and run_shell.",
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "search_docs",
		Description: "Search .md and .txt files under the workspace root; returns up to 6 matching lines as path:line: text",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in searchArgs) (*mcp.CallToolResult, any, error) {
		out, err := s.search(in.Query)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_file",
		Description: "Read a UTF-8 text file under the workspace root",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in readArgs) (*mcp.CallToolResult, any, error) {
		out, err := s.readFile(in.Path, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "write_note",
		Description: "Write a UTF-8 text file under the workspace root (needs approval)",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in writeArgs) (*mcp.CallToolResult, any, error) {
		out, err := s.writeNote(in.Path, in.Content)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "run_shell",
		Description: "Run a shell command inside the workspace root with a timeout (needs approval)",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in shellArgs) (*mcp.CallToolResult, any, error) {
		out, err := s.runShell(in.Command)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintf(os.Stderr, "server failed: %v\n", err)
		os.Exit(1)
	}
}

func boolPtr(b bool) *bool { return &b }
