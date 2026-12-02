package agent

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
)

const maxGoSourceBytes = 1 << 20

type goFunction struct {
	name                          string
	line, start, end, open, close int
}

func parseGoFunctions(path string, data []byte) ([]goFunction, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, data, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var functions []goFunction
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil {
			if len(fn.Recv.List) != 1 {
				continue
			}
			receiver := ast.Unparen(fn.Recv.List[0].Type)
			if pointer, ok := receiver.(*ast.StarExpr); ok {
				receiver = ast.Unparen(pointer.X)
			}
			switch instance := receiver.(type) {
			case *ast.IndexExpr:
				receiver = instance.X
			case *ast.IndexListExpr:
				receiver = instance.X
			}
			id, ok := receiver.(*ast.Ident)
			if !ok {
				continue
			}
			name = id.Name + "." + name
		}
		pos := func(p token.Pos) int { return fset.PositionFor(p, false).Offset }
		functions = append(functions, goFunction{
			name: name, line: fset.PositionFor(fn.Pos(), false).Line, start: pos(fn.Pos()), end: pos(fn.End()),
			open: pos(fn.Body.Lbrace), close: pos(fn.Body.Rbrace),
		})
	}
	return functions, nil
}

func goSourceRevision(path string, data []byte) string {
	digest := sha256.New()
	digest.Write([]byte(path + "\x00"))
	digest.Write(data)
	return fmt.Sprintf("%x", digest.Sum(nil))
}

func (a *Agent) readGoSource(path string) (string, []byte, error) {
	if filepath.Ext(path) != ".go" {
		return "", nil, fmt.Errorf("expected a .go file")
	}
	full, err := safeJoin(a.Workdir, path)
	if err != nil {
		return "", nil, err
	}
	info, err := a.fileSystem().Stat(full)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxGoSourceBytes {
		return "", nil, fmt.Errorf("expected a regular Go file of at most 1 MiB")
	}
	data, err := a.fileSystem().ReadFile(full)
	if len(data) > maxGoSourceBytes {
		return "", nil, fmt.Errorf("Go file exceeds 1 MiB")
	}
	return full, data, err
}

func (a *Agent) toolReadGoFunction(path, symbol string) (string, error) {
	symbol = strings.TrimSpace(symbol)
	receiver, name, qualified := strings.Cut(symbol, ".")
	if (!qualified && !token.IsIdentifier(symbol)) || (qualified && (!token.IsIdentifier(receiver) || !token.IsIdentifier(name))) {
		return "", fmt.Errorf("give a Go function name or Receiver.Method")
	}
	needle := symbol
	if qualified {
		needle = name
	}
	var matches []string
	inspect := func(path string) error {
		full, data, err := a.readGoSource(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte(needle)) {
			return nil
		}
		functions, err := parseGoFunctions(path, data)
		if err != nil {
			return err
		}
		for _, fn := range functions {
			if fn.name == symbol || (!qualified && strings.HasSuffix(fn.name, "."+symbol)) {
				matches = append(matches, fmt.Sprintf("Path: %s\nSymbol: %s\nLine: %d\nRevision: %s\n%s",
					path, fn.name, fn.line, goSourceRevision(full, data), normalizeNewlines(string(data[fn.start:fn.end]))))
			}
		}
		return nil
	}

	if path != "" {
		if err := inspect(path); err != nil {
			return "", err
		}
	} else {
		if err := a.findGoFunctions(inspect); err != nil {
			return "", err
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("Go function %q was not found; use search_code or give its file path", symbol)
	case 1:
		return matches[0], nil
	default:
		locations := make([]string, 0, len(matches))
		for _, match := range matches {
			header, _, _ := strings.Cut(match, "\nLine:")
			locations = append(locations, header)
		}
		return "", fmt.Errorf("Go function %q is ambiguous; specify its path and exact symbol:\n%s", symbol, strings.Join(locations, "\n"))
	}
}

func (a *Agent) findGoFunctions(inspect func(string) error) error {
	total := 0
	return filepath.WalkDir(a.Workdir, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := a.context().Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if full != a.Workdir && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "node_modules" || entry.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() && filepath.Ext(full) == ".go" {
			total++
			if total > 1024 {
				return fmt.Errorf("Go search reached 1,024 files; use search_code to find a path and specify it")
			}
			path, err := filepath.Rel(a.Workdir, full)
			if err != nil {
				return err
			}
			// Generated, unreadable, or incomplete sources can be inspected directly.
			_ = inspect(filepath.ToSlash(path))
		}
		return nil
	})
}

func (a *Agent) toolEditGoFunction(id string, input map[string]string) ToolResult {
	result := ToolResult{ToolUseID: id}
	content, diff, err := a.editGoFunction(input["path"], input["symbol"], input["revision"], input["operation"], input["content"])
	if err != nil {
		result.IsError, result.Content = true, err.Error()
		return result
	}
	result.Content, result.Diff = content, diff
	return result
}

func (a *Agent) editGoFunction(path, symbol, revision, operation, content string) (string, string, error) {
	full, data, err := a.readGoSource(path)
	if err != nil {
		return "", "", err
	}
	if revision != goSourceRevision(full, data) {
		return "", "", fmt.Errorf("Go source revision changed in %s; call read_go_function again before editing", path)
	}
	functions, err := parseGoFunctions(path, data)
	if err != nil {
		return "", "", err
	}
	var target []goFunction
	for _, fn := range functions {
		if fn.name == symbol {
			target = append(target, fn)
		}
	}
	if len(target) != 1 {
		return "", "", fmt.Errorf("expected one body for %q in %s", symbol, path)
	}
	fn := target[0]
	start, end := fn.open+1, fn.close
	content = normalizeNewlines(content)
	replacement := "\n" + strings.Trim(content, "\n") + "\n"
	switch operation {
	case "insert_start":
		if strings.TrimSpace(content) == "" {
			return "", "", fmt.Errorf("insert_start needs Go statements")
		}
		end = start
		if bytes.HasPrefix(data[start:], []byte("\n")) || bytes.HasPrefix(data[start:], []byte("\r\n")) {
			replacement = strings.TrimSuffix(replacement, "\n")
		}
	case "replace_body":
	default:
		return "", "", fmt.Errorf("operation must be insert_start or replace_body")
	}
	// Parsing a standalone body prevents an extra brace in content from
	// escaping the chosen function and editing another declaration.
	if _, err := parser.ParseExpr("func() {" + replacement + "\n}"); err != nil {
		return "", "", fmt.Errorf("invalid Go function body: %w", err)
	}
	source := string(data)
	next := source[:start] + strings.ReplaceAll(replacement, "\n", localNewline(source, start)) + source[end:]
	if _, err := parseGoFunctions(path, []byte(next)); err != nil {
		return "", "", fmt.Errorf("edit would leave invalid Go syntax: %w", err)
	}
	if err := a.saveSourceEdit(full, data, next); err != nil {
		return "", "", fmt.Errorf("%w; call read_go_function again before retrying", err)
	}
	return fmt.Sprintf("edited %s in %s (Go syntax checked)", symbol, path), simpleDiff(normalizeNewlines(source[start:end]), replacement, 4), nil
}
