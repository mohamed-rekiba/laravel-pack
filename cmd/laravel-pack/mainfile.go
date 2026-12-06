package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

const laravelModule = "go.laravel.com"

// oldModule is the module path before 0.3.0. Its repository URL is the same
// path, so a $schema URL of a release before 0.3.0 starts with it too.
const (
	oldModule      = "github.com/mohamed-rekiba/laravel-pack-go"
	oldModuleUntil = "0.3.0"
)

// errRunsPack means that main.go already calls pack.Run.
var errRunsPack = errors.New("main.go already calls pack.Run")

// edit replaces the bytes from start to end of a file with text.
type edit struct {
	start, end int
	text       string
}

// useRuntime changes the one laravel.Run call of main.go to pack.Run, adds
// the import of the runtime library, and removes the import of the framework
// when nothing else uses it. It changes the text in place, so comments and
// layout stay as they are.
func useRuntime(src []byte) ([]byte, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "main.go", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	if file.Name.Name != "main" {
		return nil, fmt.Errorf("main.go is package %s, not main", file.Name.Name)
	}

	laravelSpec, laravelName := importOf(file, laravelModule, "laravel")
	packSpec, packName := importOf(file, config.Module, "pack")
	if packSpec != nil && len(callsOf(file, packName, "Run")) > 0 {
		return nil, errRunsPack
	}
	if laravelSpec == nil {
		return nil, fmt.Errorf("main.go does not import %s", laravelModule)
	}
	calls := callsOf(file, laravelName, "Run")
	if len(calls) != 1 {
		return nil, fmt.Errorf("main.go calls %s.Run %d times, not once", laravelName, len(calls))
	}

	offset := func(pos token.Pos) int { return files.Position(pos).Offset }
	name := "pack"
	if packSpec != nil {
		name = packName
	}
	call := calls[0].X
	edits := []edit{{offset(call.Pos()), offset(call.End()), name}}

	importLine := "pack " + strconv.Quote(config.Module)
	switch {
	case packSpec != nil:
	case usesOf(file, laravelName) == 1:
		edits = append(edits, edit{offset(laravelSpec.Pos()), offset(laravelSpec.End()), importLine})
	case grouped(file, laravelSpec):
		at := offset(laravelSpec.End())
		edits = append(edits, edit{at, at, "\n" + importLine})
	default:
		at := offset(laravelSpec.End())
		edits = append(edits, edit{at, at, "\n\nimport " + importLine})
	}

	slices.SortFunc(edits, func(a, b edit) int { return b.start - a.start })
	out := slices.Clone(src)
	for _, e := range edits {
		out = slices.Concat(out[:e.start], []byte(e.text), out[e.end:])
	}
	return format.Source(out)
}

// replaceOldModule changes each import of oldModule, and of its packages, to
// config.Module. It reports whether it changed one.
func replaceOldModule(src []byte) ([]byte, bool, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "main.go", src, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return nil, false, err
	}
	out := slices.Clone(src)
	moved := false
	for _, spec := range slices.Backward(file.Imports) {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, false, err
		}
		rest, ok := strings.CutPrefix(path, oldModule)
		if !ok || (rest != "" && !strings.HasPrefix(rest, "/")) {
			continue
		}
		start, end := files.Position(spec.Path.Pos()).Offset, files.Position(spec.Path.End()).Offset
		out = slices.Concat(out[:start], []byte(strconv.Quote(config.Module+rest)), out[end:])
		moved = true
	}
	return out, moved, nil
}

// importOf returns the import of path and the name the file uses for it, or
// nil when the file does not import path.
func importOf(file *ast.File, path, defaultName string) (*ast.ImportSpec, string) {
	for _, spec := range file.Imports {
		if spec.Path.Value != strconv.Quote(path) {
			continue
		}
		if spec.Name != nil {
			return spec, spec.Name.Name
		}
		return spec, defaultName
	}
	return nil, ""
}

// grouped reports whether spec is in an import block with parentheses.
func grouped(file *ast.File, spec *ast.ImportSpec) bool {
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && slices.Contains(gen.Specs, ast.Spec(spec)) {
			return gen.Lparen.IsValid()
		}
	}
	return false
}

// callsOf returns each call of name.function in the file, such as
// laravel.Run.
func callsOf(file *ast.File, name, function string) []*ast.SelectorExpr {
	var calls []*ast.SelectorExpr
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == function {
			if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == name {
				calls = append(calls, sel)
			}
		}
		return true
	})
	return calls
}

// usesOf counts the selectors on name in the file, such as laravel.Options.
func usesOf(file *ast.File, name string) int {
	uses := 0
	ast.Inspect(file, func(node ast.Node) bool {
		if sel, ok := node.(*ast.SelectorExpr); ok {
			if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == name {
				uses++
			}
		}
		return true
	})
	return uses
}
