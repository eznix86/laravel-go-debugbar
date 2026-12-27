package debugbar

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"
)

func (d *Debugbar) annotationStore(r *web.Request) (AnnotationStorage, *web.Response) {
	if !d.cfg.allowsHistoryFrom(r.IP()) {
		return nil, web.Abort(http.StatusForbidden)
	}
	store := d.history.annotations()
	if store == nil {
		return nil, web.Abort(http.StatusNotFound)
	}

	return store, nil
}

func (d *Debugbar) annotationIndex(r *web.Request) *web.Response {
	store, failed := d.annotationStore(r)
	if failed != nil {
		return failed
	}
	annotations, err := store.Annotations(r)
	if err != nil {
		return web.Fail(err)
	}
	if r.URL.Query().Get("format") == "markdown" {
		if id := r.URL.Query().Get("id"); id != "" {
			annotations = slices.DeleteFunc(annotations, func(a Annotation) bool { return strconv.FormatUint(a.ID, 10) != id })
		} else {
			annotations = pendingAnnotations(annotations)
		}
		return web.Text(annotationsMarkdown(annotations))
	}

	return web.JSON(orEmpty(annotations))
}

func (d *Debugbar) annotationCreate(r *web.Request) *web.Response {
	store, failed := d.annotationStore(r)
	if failed != nil {
		return failed
	}
	var annotation Annotation
	if err := r.JSONInto(&annotation); err != nil {
		return unprocessable("The body must be an annotation in JSON.")
	}
	annotation.Note = strings.TrimSpace(annotation.Note)
	annotation.Selector = strings.TrimSpace(annotation.Selector)
	if annotation.Note == "" {
		return unprocessable("A note is required.")
	}
	if annotation.Selector == "" {
		return unprocessable("A selector is required.")
	}
	now := time.Now().UnixMilli()
	annotation.ID = d.history.nextID()
	annotation.Status = AnnotationPending
	annotation.CreatedMS, annotation.ResolvedMS = now, nil
	annotation.Element.Classes = orEmpty(annotation.Element.Classes)
	if annotation.Component != nil {
		annotation.Component.File = d.relativeFile(annotation.Component.File)
	}
	annotation.URL = d.cfg.maskQuery(annotation.URL)
	d.fillFromRecord(r, &annotation)
	if err := store.SaveAnnotation(r, &annotation); err != nil {
		return web.Fail(err)
	}

	return web.Created(annotation)
}

func (d *Debugbar) annotationUpdate(r *web.Request) *web.Response {
	store, failed := d.annotationStore(r)
	if failed != nil {
		return failed
	}
	var changes map[string]any
	if err := r.JSONInto(&changes); err != nil {
		return unprocessable("The body must be JSON with a note or a status.")
	}
	annotation, failed := d.findAnnotation(r, store)
	if failed != nil {
		return failed
	}
	if value, present := changes["note"]; present {
		note, _ := value.(string)
		note = strings.TrimSpace(note)
		if note == "" {
			return unprocessable("A note is required.")
		}
		annotation.Note = note
	}
	if value, present := changes["status"]; present {
		status, _ := value.(string)
		if status != AnnotationPending && status != AnnotationResolved {
			return unprocessable("The status must be pending or resolved.")
		}
		setAnnotationStatus(annotation, status)
	}
	if err := store.SaveAnnotation(r, annotation); err != nil {
		return web.Fail(err)
	}

	return web.JSON(annotation)
}

func (d *Debugbar) annotationDestroy(r *web.Request) *web.Response {
	store, failed := d.annotationStore(r)
	if failed != nil {
		return failed
	}
	annotation, failed := d.findAnnotation(r, store)
	if failed != nil {
		return failed
	}
	if err := store.DeleteAnnotation(r, annotation.ID); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func (d *Debugbar) findAnnotation(r *web.Request, store AnnotationStorage) (*Annotation, *web.Response) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	annotations, err := store.Annotations(r)
	if err != nil {
		return nil, web.Fail(err)
	}
	for _, annotation := range annotations {
		if annotation.ID == id {
			return &annotation, nil
		}
	}

	return nil, web.Abort(http.StatusNotFound)
}

func setAnnotationStatus(annotation *Annotation, status string) {
	annotation.Status = status
	annotation.ResolvedMS = nil
	if status == AnnotationResolved {
		now := time.Now().UnixMilli()
		annotation.ResolvedMS = &now
	}
}
