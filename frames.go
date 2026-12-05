package debugbar

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const snippetRadius = 5

var ownPackage = func() string {
	pc, _, _, _ := runtime.Caller(0)

	return packageOf(runtime.FuncForPC(pc).Name())
}()

// packageOf returns the import path of a function name such as
// github.com/a/b.(*T).Method.
func packageOf(function string) string {
	slash := strings.LastIndex(function, "/")
	if dot := strings.Index(function[slash+1:], "."); dot >= 0 {
		return function[:slash+1+dot]
	}

	return function
}

// frames finds the callers of the current goroutine in the application,
// skipping the framework, the standard library and this package.
type frames struct {
	root    string
	exclude []string
}

func (f frames) of(pcs []uintptr) (app []string, first string) {
	var all []runtime.Frame
	callers := runtime.CallersFrames(pcs)
	for {
		frame, more := callers.Next()
		all = append(all, frame)
		if !more {
			break
		}
	}
	for i, frame := range all {
		if strings.HasPrefix(frame.Function, "log/slog.") {
			all = all[i+1:]
			break
		}
	}
	for _, frame := range all {
		if frame.File != "" && !f.framework(frame.Function) {
			at := f.short(frame.File) + ":" + strconv.Itoa(frame.Line)
			if first == "" {
				first = at
			}
			if f.inApp(frame.File) && !f.excluded(f.short(frame.File)) {
				app = append(app, at)
			}
		}
	}

	return app, first
}

// caller returns the first frame of pcs outside this package.
func (f frames) caller(pcs []uintptr) string {
	callers := runtime.CallersFrames(pcs)
	for {
		frame, more := callers.Next()
		if frame.File != "" && !strings.HasPrefix(frame.Function, ownPackage+".") {
			return f.short(frame.File) + ":" + strconv.Itoa(frame.Line)
		}
		if !more {
			return ""
		}
	}
}

func (f frames) framework(function string) bool {
	return strings.HasPrefix(function, ownPackage+".") ||
		strings.HasPrefix(function, "runtime.") ||
		strings.HasPrefix(function, "log/slog.") ||
		strings.HasPrefix(function, "database/sql.") ||
		strings.HasPrefix(function, "go.laravel.com/db.") ||
		strings.HasPrefix(function, "go.laravel.com/internal/")
}

func (f frames) inApp(file string) bool {
	return strings.HasPrefix(file, f.root+string(filepath.Separator)) && !strings.Contains(file, "/pkg/mod/")
}

func (f frames) excluded(file string) bool {
	for _, path := range f.exclude {
		if strings.HasPrefix(file, path) {
			return true
		}
	}

	return false
}

// short returns file relative to the application, or module/path for a file
// in the module cache.
func (f frames) short(file string) string {
	if rest, ok := strings.CutPrefix(file, f.root+string(filepath.Separator)); ok {
		return rest
	}
	if _, rest, ok := strings.Cut(file, "/pkg/mod/"); ok {
		module, path, _ := strings.Cut(rest, "/")
		for !strings.Contains(module, "@") && path != "" {
			var next string
			next, path, _ = strings.Cut(path, "/")
			module += "/" + next
		}
		name, _, _ := strings.Cut(module, "@")

		return name + "/" + path
	}

	return file
}

func (f frames) location(pc uintptr) string {
	if pc == 0 {
		return ""
	}
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	if frame.File == "" {
		return ""
	}

	return f.short(frame.File) + ":" + strconv.Itoa(frame.Line)
}

// target is the package that logged at pc, such as go.laravel.com/cache.
func target(pc uintptr) string {
	if pc == 0 {
		return "app"
	}
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()

	return packageOf(frame.Function)
}

func (f frames) snippet(location string) *CodeSnippet {
	file, lineText, ok := cutLast(location, ":")
	if !ok {
		return nil
	}
	line, err := strconv.Atoi(lineText)
	if err != nil || line <= 0 {
		return nil
	}
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(f.root, file)
	}
	if !f.inApp(path) {
		return nil
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(source), "\n")
	start := max(line-snippetRadius, 1)
	end := min(start-1+snippetRadius*2+1, len(lines))
	if start > end {
		return nil
	}

	return &CodeSnippet{File: f.short(path), Line: line, StartLine: start, Lines: lines[start-1 : end]}
}

func cutLast(s, sep string) (before, after string, found bool) {
	at := strings.LastIndex(s, sep)
	if at < 0 {
		return s, "", false
	}

	return s[:at], s[at+len(sep):], true
}
