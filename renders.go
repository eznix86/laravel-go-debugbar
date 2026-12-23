package debugbar

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	viewRenderFunction = "go.laravel.com/view.Render"
	unnamedRender      = "view.Render"
	stackDepth         = 16
)

// renderNote is the start of one render of a view.
type renderNote struct {
	at   time.Time
	site *renderSite
}

// renderSite is the line of the app that called view.Render.
type renderSite struct {
	file string
	line int
	name string
}

var renderSites sync.Map

// callerOfViewRender returns the app line that called view.Render, or nil when the render did not come from app code through view.Render.
func callerOfViewRender() *renderSite {
	pcs := make([]uintptr, stackDepth)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		frame, more := frames.Next()
		if frame.Function == viewRenderFunction {
			caller, _ := frames.Next()
			if caller.File == "" || strings.HasPrefix(caller.Function, "go.laravel.com/") {
				return nil
			}

			return siteAt(caller.File, caller.Line)
		}
		if !more {
			return nil
		}
	}
}

func siteAt(file string, line int) *renderSite {
	key := file + ":" + strconv.Itoa(line)
	if cached, ok := renderSites.Load(key); ok {
		return cached.(*renderSite)
	}
	site := &renderSite{file: file, line: line, name: viewNameAt(file, line)}
	renderSites.Store(key, site)

	return site
}

// viewNameAt returns the view name literal passed to the view.Render call on line of file, or the neutral name when the source cannot tell.
func viewNameAt(file string, line int) string {
	source, err := os.ReadFile(file)
	if err != nil {
		return unnamedRender
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, source, parser.SkipObjectResolution)
	if err != nil {
		return unnamedRender
	}
	var names []string
	ast.Inspect(parsed, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Render" || fset.Position(call.Pos()).Line > line || fset.Position(call.End()).Line < line {
			return true
		}
		literal, ok := call.Args[1].(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			names = append(names, unnamedRender)
			return true
		}
		name, err := strconv.Unquote(literal.Value)
		if err != nil {
			name = unnamedRender
		}
		names = append(names, name)

		return true
	})
	if len(names) != 1 {
		return unnamedRender
	}

	return names[0]
}
