package debugbar

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	AnnotationPending  = "pending"
	AnnotationResolved = "resolved"
)

// Annotation is a note that a developer pinned to an element of a page.
type Annotation struct {
	ID         uint64               `json:"id"`
	Status     string               `json:"status"`
	CreatedMS  int64                `json:"created_ms"`
	ResolvedMS *int64               `json:"resolved_ms"`
	Note       string               `json:"note"`
	URL        string               `json:"url"`
	Path       string               `json:"path"`
	Selector   string               `json:"selector"`
	Element    AnnotationElement    `json:"element"`
	RequestID  uint64               `json:"request_id"`
	Request    string               `json:"request"`
	ViewFile   string               `json:"view_file"`
	PageFile   string               `json:"page_file"`
	Component  *AnnotationComponent `json:"component"`
}

// AnnotationElement describes the element that an annotation points at.
type AnnotationElement struct {
	Tag     string   `json:"tag"`
	Text    string   `json:"text"`
	ID      *string  `json:"id"`
	Classes []string `json:"classes"`
}

// AnnotationComponent is the front-end component that rendered the element.
type AnnotationComponent struct {
	Framework string `json:"framework"`
	Name      string `json:"name"`
	File      string `json:"file"`
}

// AnnotationStorage keeps annotations. A [Storage] that also implements it turns the annotations on.
type AnnotationStorage interface {
	// SaveAnnotation inserts the annotation, or replaces the one with the same ID.
	SaveAnnotation(ctx context.Context, annotation *Annotation) error
	// Annotations returns every annotation, oldest first.
	Annotations(ctx context.Context) ([]Annotation, error)
	DeleteAnnotation(ctx context.Context, id uint64) error
}

func (h *History) annotations() AnnotationStorage {
	storage, _ := h.storage.(AnnotationStorage)

	return storage
}

func (d *Debugbar) fillFromRecord(ctx context.Context, annotation *Annotation) {
	annotation.Request, annotation.ViewFile, annotation.PageFile = "", "", ""
	if annotation.RequestID == 0 {
		return
	}
	rec, err := d.history.Find(ctx, annotation.RequestID)
	if err != nil || rec == nil {
		return
	}
	annotation.Request = rec.Method + " " + rec.URI
	if rec.InertiaPageFile != nil {
		annotation.PageFile = *rec.InertiaPageFile
	}
	for _, activity := range rec.Activity {
		if file := activity.Fields.Value("file"); activity.Kind == ActivityViews && file != "" {
			annotation.ViewFile = file
			break
		}
	}
}

func (d *Debugbar) relativeFile(file string) string {
	if filepath.IsAbs(file) {
		if relative, err := filepath.Rel(d.root, file); err == nil && !strings.HasPrefix(relative, "..") {
			return filepath.ToSlash(relative)
		}
	}
	path, _, _ := strings.Cut(file, "?")
	if trimmed := strings.TrimPrefix(path, "/"); trimmed != path {
		if _, err := os.Stat(filepath.Join(d.root, filepath.FromSlash(trimmed))); err == nil {
			return trimmed
		}
	}

	return file
}

func sortAnnotations(annotations []Annotation) []Annotation {
	slices.SortFunc(annotations, func(a, b Annotation) int { return cmp.Compare(a.ID, b.ID) })

	return annotations
}

func upsertAnnotation(annotations []Annotation, annotation Annotation) []Annotation {
	if at := slices.IndexFunc(annotations, func(a Annotation) bool { return a.ID == annotation.ID }); at >= 0 {
		annotations[at] = annotation
		return annotations
	}

	return append(annotations, annotation)
}

func annotationsMarkdown(annotations []Annotation) string {
	var out strings.Builder
	out.WriteString("# Debugbar annotations\n")
	for i, annotation := range annotations {
		out.WriteString("\n" + annotation.markdown(i+1))
	}

	return out.String()
}

func (a Annotation) markdown(number int) string {
	var out strings.Builder
	heading, rest, _ := strings.Cut(strings.TrimSpace(a.Note), "\n")
	fmt.Fprintf(&out, "## %d. %s\n\n", number, strings.TrimSpace(heading))
	if rest = strings.TrimSpace(rest); rest != "" {
		out.WriteString(rest + "\n\n")
	}
	for _, line := range a.markdownLines() {
		out.WriteString("- " + line + "\n")
	}

	return out.String()
}

func (a Annotation) markdownLines() []string {
	var lines []string
	add := func(label, value string) {
		if value != "" {
			lines = append(lines, label+": "+value)
		}
	}

	page := a.Request
	switch {
	case a.Request != "" && a.URL != "":
		page = fmt.Sprintf("%s (%s)", a.Request, a.URL)
	case a.Request == "":
		page = a.URL
	}
	add("Page", page)
	if a.Element.Tag != "" {
		element := "`" + a.Element.Tag + "`"
		if a.Element.Text != "" {
			element += fmt.Sprintf(" %q", a.Element.Text)
		}
		add("Element", element)
	}
	if a.Selector != "" {
		add("Selector", "`"+a.Selector+"`")
	}
	if c := a.Component; c != nil && c.Name != "" {
		component := c.Name
		if c.Framework != "" {
			component += " (" + c.Framework + ")"
		}
		if c.File != "" {
			component += ", " + c.File
		}
		add("Component", component)
	}
	add("Page file", a.PageFile)
	add("View", a.ViewFile)
	if a.RequestID != 0 {
		add("Debugbar record", fmt.Sprintf("%d (`debugbar:get %d`)", a.RequestID, a.RequestID))
	}
	add("Annotation", fmt.Sprintf("%d (resolve with `debugbar:annotations:resolve %d`)", a.ID, a.ID))

	return lines
}

func pendingAnnotations(annotations []Annotation) []Annotation {
	return slices.DeleteFunc(slices.Clone(annotations), func(a Annotation) bool { return a.Status != AnnotationPending })
}

func unseenPending(printed map[uint64]bool, annotations []Annotation) []Annotation {
	var fresh []Annotation
	for _, annotation := range annotations {
		switch {
		case annotation.Status != AnnotationPending:
			delete(printed, annotation.ID)
		case !printed[annotation.ID]:
			printed[annotation.ID] = true
			fresh = append(fresh, annotation)
		}
	}

	return fresh
}
