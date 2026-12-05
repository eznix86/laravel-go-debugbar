package debugbar

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
)

// Storage keeps records. Implement it to keep records somewhere else, and
// set it with Config.Storage.
type Storage interface {
	Save(ctx context.Context, rec *Record) error
	// Find returns the record with id, or nil.
	Find(ctx context.Context, id uint64) (*Record, error)
	// Summaries returns every summary, newest first.
	Summaries(ctx context.Context) ([]Summary, error)
	Clear(ctx context.Context) error
	// Prune keeps the newest keep records and deletes those with an ID below oldest.
	Prune(ctx context.Context, keep int, oldest uint64) error
}

// MemoryStorage keeps records in the process. They are lost on restart.
type MemoryStorage struct {
	mu      sync.Mutex
	records []*Record
}

func (m *MemoryStorage) Save(_ context.Context, rec *Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = append(m.records, rec)

	return nil
}

func (m *MemoryStorage) Find(_ context.Context, id uint64) (*Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rec := range m.records {
		if rec.ID == id {
			return rec, nil
		}
	}

	return nil, nil
}

func (m *MemoryStorage) Summaries(_ context.Context) ([]Summary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	summaries := make([]Summary, 0, len(m.records))
	for _, rec := range slices.Backward(m.records) {
		summaries = append(summaries, rec.Summary())
	}

	return summaries, nil
}

func (m *MemoryStorage) Clear(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = nil

	return nil
}

func (m *MemoryStorage) Prune(_ context.Context, keep int, oldest uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for len(m.records) > 0 && (len(m.records) > keep || m.records[0].ID < oldest) {
		m.records = m.records[1:]
	}

	return nil
}

// FileStorage keeps each record in a JSON file, with an index of summaries,
// so commands and queue workers can add their records and they survive a restart.
type FileStorage struct {
	Directory string

	mu sync.Mutex
}

func (f *FileStorage) index() string {
	return filepath.Join(f.Directory, "index.jsonl")
}

func (f *FileStorage) file(id uint64) string {
	return filepath.Join(f.Directory, strconv.FormatUint(id, 10)+".json")
}

func (f *FileStorage) Save(_ context.Context, rec *Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(f.Directory, 0o755); err != nil {
		return err
	}
	encoded, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.WriteFile(f.file(rec.ID), encoded, 0o644); err != nil {
		return err
	}
	line, err := json.Marshal(rec.Summary())
	if err != nil {
		return err
	}
	index, err := os.OpenFile(f.index(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = index.Write(append(line, '\n'))

	return errors.Join(err, index.Close())
}

func (f *FileStorage) Find(_ context.Context, id uint64) (*Record, error) {
	encoded, err := os.ReadFile(f.file(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec Record
	if json.Unmarshal(encoded, &rec) != nil {
		return nil, nil
	}

	return &rec, nil
}

func (f *FileStorage) oldestFirst() ([]Summary, error) {
	index, err := os.Open(f.index())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer index.Close()

	var summaries []Summary
	lines := bufio.NewScanner(index)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var summary Summary
		if json.Unmarshal(lines.Bytes(), &summary) == nil {
			summaries = append(summaries, summary)
		}
	}

	return summaries, lines.Err()
}

func (f *FileStorage) Summaries(_ context.Context) ([]Summary, error) {
	summaries, err := f.oldestFirst()
	slices.Reverse(summaries)

	return orEmpty(summaries), err
}

func (f *FileStorage) Clear(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	return os.RemoveAll(f.Directory)
}

func (f *FileStorage) Prune(_ context.Context, keep int, oldest uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	summaries, err := f.oldestFirst()
	if err != nil {
		return err
	}
	expired := 0
	for expired < len(summaries) && summaries[expired].ID < oldest {
		expired++
	}
	if expired == 0 && len(summaries) <= keep+keep/5 {
		return nil
	}

	cut := max(expired, len(summaries)-keep)
	for _, summary := range summaries[:cut] {
		os.Remove(f.file(summary.ID))
	}
	var index []byte
	for _, summary := range summaries[cut:] {
		line, err := json.Marshal(summary)
		if err != nil {
			return err
		}
		index = append(append(index, line...), '\n')
	}
	temporary := f.index() + ".tmp"
	if err := os.WriteFile(temporary, index, 0o644); err != nil {
		return err
	}

	return os.Rename(temporary, f.index())
}
