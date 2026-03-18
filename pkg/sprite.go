package sprite

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	sprites "github.com/superfly/sprites-go"
)

// NewMCPServer creates a sprite sandbox and returns an MCP server with all tools registered.
// The caller is responsible for calling cleanup when done to destroy the sandbox.
func NewMCPServer(ctx context.Context, token string) (server *mcp.Server, cleanup func(), err error) {
	client := sprites.New(token)
	var sp *sprites.Sprite
	sprite, err := client.GetSprite(ctx, "sprite-bash")
	if err != nil {
		sp, err = client.CreateSprite(ctx, "sprite-bash", nil)
		if err != nil {
			return nil, nil, err
		}
	} else {
		sp = sprite
	}

	sandbox := NewSandboxInstance(sp)

	server = mcp.NewServer(&mcp.Implementation{
		Name:    "sprite-bash",
		Version: "v0.1.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "exec_bash",
		Description: `Execute a shell command in the sandbox via sh -c. The cmd field is passed directly to the shell, so pipes, redirects, and chained commands (&&, ||) all work. Args are appended space-separated if provided. Working directory is /home/sprite.`,
	}, sandbox.ExecBash)

	mcp.AddTool(server, &mcp.Tool{
		Name: "grep",
		Description: `Search file contents using ripgrep (rg). Searches recursively by default when given a directory. Supports regex by default. Key fields: pattern (required), path (file or directory), glob (filter files e.g. "*.go"), type (file type e.g. "go"), max_depth (limit recursion depth, 1 = current dir only), case_insensitive, show_line_numbers, multiline (match across lines), output_mode ("content" for matching lines, "files_with_matches" for paths only, "count" for match counts), and after/before/context for surrounding lines.`,
	}, sandbox.Grep)

	mcp.AddTool(server, &mcp.Tool{
		Name: "glob",
		Description: `Find files by name pattern using find -name. The pattern field supports shell glob syntax (e.g. "*.go", "Makefile"). Does NOT support recursive "**" patterns — use a simple filename pattern and set path to the root directory to search. Returns matching file paths.`,
	}, sandbox.Glob)

	mcp.AddTool(server, &mcp.Tool{
		Name: "read_file",
		Description: `Read file contents with optional line range. Returns file content with line numbers (cat -n). Use offset to start at a specific line and limit to cap the number of lines returned. Without offset/limit, reads the entire file.`,
	}, sandbox.ReadFile)

	mcp.AddTool(server, &mcp.Tool{
		Name: "write_file",
		Description: `Write content to a file, creating it if it doesn't exist or overwriting if it does. The content field is written exactly as provided. Parent directories must already exist.`,
	}, sandbox.WriteFile)

	mcp.AddTool(server, &mcp.Tool{
		Name: "edit_file",
		Description: `Find and replace text in a file using sd. Uses literal string matching by default (no regex, no escaping needed). Supports multiline patterns — newlines in old_string/new_string are matched across line boundaries. All occurrences of old_string are replaced with new_string. The match is exact — whitespace and newlines must match precisely. Syntax is simply: old_string → new_string applied to the file in-place.`,
	}, sandbox.EditFile)

	cleanup = func() { sp.Destroy() }
	return server, cleanup, nil
}
