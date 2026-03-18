package sprite

import (
	"bytes"
	"context"
	"log"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/superfly/sprites-go"
)

type ExecBashInput struct {
	Cmd  string   `json:"cmd" jsonschema:"cmd to execute"`
	Args []string `json:"args" jsonschema:"args to the cmd"`
}

type ExecBashOutput struct {
	Stdout string `json:"stdout" jsonschema:"stdout from the bash command"`
	Stderr string `json:"stderr" jsonschema:"stderr from the bash command"`
}

type SandboxInstance struct {
	sandbox *sprites.Sprite
}

func NewSandboxInstance(sandbox *sprites.Sprite) *SandboxInstance {
	return &SandboxInstance{
		sandbox,
	}
}

// execCmd runs a command directly in the sandbox without shell interpretation.
// Used by internal tools (grep, glob, read, edit) that build proper arg lists.
func (s *SandboxInstance) execCmd(name string, args ...string) (ExecBashOutput, error) {
	log.Printf("[exec] %s %s", name, strings.Join(args, " "))
	cmd := s.sandbox.Command(name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		log.Printf("[exec] error: %v | stderr: %s", err, stderr.String())
		return ExecBashOutput{}, err
	}
	log.Printf("[exec] ok | stdout: %d bytes | stderr: %d bytes", stdout.Len(), stderr.Len())
	return ExecBashOutput{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}, nil
}

func (s *SandboxInstance) ExecBash(ctx context.Context, req *mcp.CallToolRequest, input ExecBashInput) (*mcp.CallToolResult, ExecBashOutput, error) {
	// Run through sh -c so that LLMs can pass full command strings in Cmd
	// (e.g. "ls -la") and it still works correctly.
	cmdStr := input.Cmd
	if len(input.Args) > 0 {
		cmdStr += " " + strings.Join(input.Args, " ")
	}
	out, err := s.execCmd("sh", "-c", cmdStr)
	if err != nil {
		return nil, ExecBashOutput{}, err
	}
	return nil, out, nil
}

type GrepInput struct {
	Pattern         string `json:"pattern" jsonschema:"required,regex pattern to search for"`
	Path            string `json:"path" jsonschema:"file or directory to search in"`
	Glob            string `json:"glob" jsonschema:"glob pattern to filter files e.g. *.go"`
	FileType        string `json:"type" jsonschema:"file type filter e.g. go, py"`
	OutputMode      string `json:"output_mode" jsonschema:"content, files_with_matches, or count"`
	After           int    `json:"after" jsonschema:"lines of context after each match"`
	Before          int    `json:"before" jsonschema:"lines of context before each match"`
	Context         int    `json:"context" jsonschema:"lines of context around each match"`
	CaseInsensitive bool   `json:"case_insensitive" jsonschema:"case insensitive search"`
	ShowLineNumbers bool   `json:"show_line_numbers" jsonschema:"show line numbers in output"`
	Multiline       bool   `json:"multiline" jsonschema:"enable multiline matching"`
	MaxDepth        int    `json:"max_depth" jsonschema:"max directory depth to recurse into, 0 for no limit, 1 for current dir only"`
}

func (g GrepInput) ToExecBashInput() ExecBashInput {
	args := []string{}

	if g.CaseInsensitive {
		args = append(args, "-i")
	}
	if g.ShowLineNumbers {
		args = append(args, "-n")
	}
	if g.Multiline {
		args = append(args, "-U", "--multiline-dotall")
	}
	if g.After > 0 {
		args = append(args, "-A", strconv.Itoa(g.After))
	}
	if g.Before > 0 {
		args = append(args, "-B", strconv.Itoa(g.Before))
	}
	if g.Context > 0 {
		args = append(args, "-C", strconv.Itoa(g.Context))
	}
	if g.Glob != "" {
		args = append(args, "--glob", g.Glob)
	}
	if g.FileType != "" {
		args = append(args, "--type", g.FileType)
	}
	if g.MaxDepth > 0 {
		args = append(args, "--max-depth", strconv.Itoa(g.MaxDepth))
	}

	switch g.OutputMode {
	case "files_with_matches":
		args = append(args, "--files-with-matches")
	case "count":
		args = append(args, "--count")
	}

	args = append(args, g.Pattern)

	if g.Path != "" {
		args = append(args, g.Path)
	}

	return ExecBashInput{
		Cmd:  "rg",
		Args: args,
	}
}

func (s *SandboxInstance) Grep(ctx context.Context, req *mcp.CallToolRequest, input GrepInput) (*mcp.CallToolResult, ExecBashOutput, error) {
	bi := input.ToExecBashInput()
	out, err := s.execCmd(bi.Cmd, bi.Args...)
	if err != nil {
		return nil, ExecBashOutput{}, err
	}
	return nil, out, nil
}

type GlobInput struct {
	Pattern string `json:"pattern" jsonschema:"required,glob pattern to match files e.g. **/*.go"`
	Path    string `json:"path" jsonschema:"directory to search in"`
}

func (g GlobInput) ToExecBashInput() ExecBashInput {
	path := g.Path
	if path == "" {
		path = "."
	}
	return ExecBashInput{
		Cmd:  "find",
		Args: []string{path, "-name", g.Pattern},
	}
}

func (s *SandboxInstance) Glob(ctx context.Context, req *mcp.CallToolRequest, input GlobInput) (*mcp.CallToolResult, ExecBashOutput, error) {
	bi := input.ToExecBashInput()
	out, err := s.execCmd(bi.Cmd, bi.Args...)
	if err != nil {
		return nil, ExecBashOutput{}, err
	}
	return nil, out, nil
}

type ReadFileInput struct {
	FilePath string `json:"file_path" jsonschema:"required,absolute path to the file"`
	Offset   int    `json:"offset" jsonschema:"line number to start reading from"`
	Limit    int    `json:"limit" jsonschema:"number of lines to read"`
}

func (r ReadFileInput) ToExecBashInput() ExecBashInput {
	args := []string{"-n"}
	if r.Offset > 0 || r.Limit > 0 {
		start := r.Offset
		if start <= 0 {
			start = 1
		}
		if r.Limit > 0 {
			end := start + r.Limit - 1
			args = append(args, strconv.Itoa(start)+","+strconv.Itoa(end)+"p")
		} else {
			args = append(args, strconv.Itoa(start)+",$p")
		}
		// Use sed -n for line range selection with line numbers via cat -n piping
		// Instead, use sed directly and prepend line numbers
		return ExecBashInput{
			Cmd:  "sed",
			Args: append(args, r.FilePath),
		}
	}
	return ExecBashInput{
		Cmd:  "cat",
		Args: []string{"-n", r.FilePath},
	}
}

func (s *SandboxInstance) ReadFile(ctx context.Context, req *mcp.CallToolRequest, input ReadFileInput) (*mcp.CallToolResult, ExecBashOutput, error) {
	bi := input.ToExecBashInput()
	out, err := s.execCmd(bi.Cmd, bi.Args...)
	if err != nil {
		return nil, ExecBashOutput{}, err
	}
	return nil, out, nil
}

type WriteFileInput struct {
	FilePath string `json:"file_path" jsonschema:"required,absolute path to the file"`
	Content  string `json:"content" jsonschema:"required,content to write to the file"`
}

func (w WriteFileInput) ToExecBashInput() ExecBashInput {
	return ExecBashInput{
		Cmd:  "tee",
		Args: []string{w.FilePath},
	}
}

func (s *SandboxInstance) WriteFile(ctx context.Context, req *mcp.CallToolRequest, input WriteFileInput) (*mcp.CallToolResult, ExecBashOutput, error) {
	log.Printf("[exec] tee %s (%d bytes)", input.FilePath, len(input.Content))
	cmd := s.sandbox.Command("tee", input.FilePath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, ExecBashOutput{}, err
	}

	if err := cmd.Start(); err != nil {
		return nil, ExecBashOutput{}, err
	}

	_, err = stdin.Write([]byte(input.Content))
	if err != nil {
		return nil, ExecBashOutput{}, err
	}
	stdin.Close()

	err = cmd.Wait()
	if err != nil {
		log.Printf("[exec] error: %v | stderr: %s", err, stderr.String())
		return nil, ExecBashOutput{}, err
	}
	log.Printf("[exec] ok | stdout: %d bytes | stderr: %d bytes", stdout.Len(), stderr.Len())
	return nil, ExecBashOutput{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}, nil
}

type EditFileInput struct {
	FilePath  string `json:"file_path" jsonschema:"required,absolute path to the file"`
	OldString string `json:"old_string" jsonschema:"required,exact text to find and replace"`
	NewString string `json:"new_string" jsonschema:"required,replacement text"`
}

func (e EditFileInput) ToExecBashInput() ExecBashInput {
	// sd -F -A: fixed strings, across mode (multiline)
	return ExecBashInput{
		Cmd:  "sd",
		Args: []string{"-F", "-A", e.OldString, e.NewString, e.FilePath},
	}
}

func (s *SandboxInstance) EditFile(ctx context.Context, req *mcp.CallToolRequest, input EditFileInput) (*mcp.CallToolResult, ExecBashOutput, error) {
	log.Printf("[edit] %s: replace %q -> %q", input.FilePath, input.OldString, input.NewString)
	bi := input.ToExecBashInput()
	out, err := s.execCmd(bi.Cmd, bi.Args...)
	if err != nil {
		return nil, ExecBashOutput{}, err
	}
	return nil, out, nil
}
