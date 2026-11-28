package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultRetention    = 7 * 24 * time.Hour
	DefaultMaxPerBox    = 200
	waitPollInterval    = 50 * time.Millisecond
	waitRefreshInterval = 1 * time.Second
)

var ErrTimeout = errors.New("timed out waiting for message")

// MailboxExistsError is returned when attempting to create a mailbox whose name
// (case-insensitive) is already registered.
type MailboxExistsError struct {
	Name string
	ID   string
}

func (e *MailboxExistsError) Error() string {
	return fmt.Sprintf("mailbox already exists: %s %s", e.Name, e.ID)
}

// MailboxNotFoundError is returned when targeting an unregistered mailbox.
type MailboxNotFoundError struct {
	Target string
}

func (e *MailboxNotFoundError) Error() string {
	return fmt.Sprintf("mailbox %q not found (run 'agent-inbox create %s' first)", e.Target, e.Target)
}

// Message represents a single asynchronous message in a registered mailbox.
type Message struct {
	Seq       uint64 `json:"seq"`
	MailboxID string `json:"mailboxId"`
	Mailbox   string `json:"mailbox"`
	From      string `json:"from,omitempty"`
	Type      string `json:"type"`
	Message   string `json:"message"`
	Cwd       string `json:"cwd,omitempty"`
	Timestamp string `json:"timestamp"`
}

// Mailbox represents a registered mailbox identified by a full UUID and a
// unique case-insensitive name.
type Mailbox struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt string    `json:"createdAt"`
	Messages  []Message `json:"messages,omitempty"`
}

// MailboxSummary summarizes a registered mailbox.
type MailboxSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Count     int    `json:"count"`
	LatestSeq uint64 `json:"latestSeq"`
	CreatedAt string `json:"createdAt"`
}

type persistedState struct {
	NextSeq   uint64              `json:"nextSeq"`
	Mailboxes map[string]*Mailbox `json:"mailboxes"`
}

// Store is a file-backed, flock-synchronized mailbox store with atomic writes
// and automatic 7-day message retention pruning.
type Store struct {
	path      string
	retention time.Duration
	maxPerBox int
	nowFunc   func() time.Time
}

// DefaultPath resolves the default inbox.json path.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "agent-inbox", "inbox.json"), nil
}

// Open creates a Store backed by path.
func Open(path string) *Store {
	return &Store{
		path:      path,
		retention: DefaultRetention,
		maxPerBox: DefaultMaxPerBox,
		nowFunc:   time.Now,
	}
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func findMailbox(st *persistedState, target string) *Mailbox {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return nil
	}
	if box, ok := st.Mailboxes[strings.ToLower(trimmed)]; ok {
		return box
	}
	for _, box := range st.Mailboxes {
		if strings.EqualFold(box.Name, trimmed) {
			return box
		}
	}
	return nil
}

func summarize(box *Mailbox) MailboxSummary {
	var latestSeq uint64
	if n := len(box.Messages); n > 0 {
		latestSeq = box.Messages[n-1].Seq
	}
	return MailboxSummary{
		ID:        box.ID,
		Name:      box.Name,
		Count:     len(box.Messages),
		LatestSeq: latestSeq,
		CreatedAt: box.CreatedAt,
	}
}

// Create registers a new empty mailbox with a unique case-insensitive name and
// a generated full UUID v4.
func (s *Store) Create(name string) (MailboxSummary, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return MailboxSummary{}, errors.New("mailbox name cannot be empty")
	}

	var summary MailboxSummary
	err := s.withLock(func(st *persistedState) (bool, error) {
		if existing := findMailbox(st, name); existing != nil {
			return false, &MailboxExistsError{Name: existing.Name, ID: existing.ID}
		}
		id, err := newUUID()
		if err != nil {
			return false, err
		}
		box := &Mailbox{
			ID:        id,
			Name:      name,
			CreatedAt: s.nowFunc().UTC().Format(time.RFC3339Nano),
		}
		st.Mailboxes[id] = box
		summary = summarize(box)
		return true, nil
	})
	return summary, err
}

// Post appends a message to a registered mailbox (matched by UUID or
// case-insensitive name).
func (s *Store) Post(target, from, msgType, body, cwd string) (Message, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return Message{}, errors.New("mailbox cannot be empty")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return Message{}, errors.New("message cannot be empty")
	}
	if strings.TrimSpace(msgType) == "" {
		msgType = "message"
	}

	var entry Message
	err := s.withLock(func(st *persistedState) (bool, error) {
		box := findMailbox(st, target)
		if box == nil {
			return false, &MailboxNotFoundError{Target: target}
		}
		entry = Message{
			Seq:       st.NextSeq,
			MailboxID: box.ID,
			Mailbox:   box.Name,
			From:      strings.TrimSpace(from),
			Type:      strings.TrimSpace(msgType),
			Message:   body,
			Cwd:       strings.TrimSpace(cwd),
			Timestamp: s.nowFunc().UTC().Format(time.RFC3339Nano),
		}
		st.NextSeq++

		box.Messages = append(box.Messages, entry)
		if len(box.Messages) > s.maxPerBox {
			box.Messages = box.Messages[len(box.Messages)-s.maxPerBox:]
		}
		return true, nil
	})
	return entry, err
}

// List reads messages from a registered mailbox with seq > since. When consume
// is true, matched messages are atomically removed while keeping the mailbox
// registered.
func (s *Store) List(target string, since uint64, consume bool) ([]Message, error) {
	target = strings.TrimSpace(target)
	var matched []Message
	err := s.withLock(func(st *persistedState) (bool, error) {
		box := findMailbox(st, target)
		if box == nil {
			return false, &MailboxNotFoundError{Target: target}
		}
		if len(box.Messages) == 0 {
			return false, nil
		}

		var remaining []Message
		for _, m := range box.Messages {
			if m.Seq > since {
				matched = append(matched, m)
			} else if consume {
				remaining = append(remaining, m)
			}
		}

		if consume && len(matched) > 0 {
			box.Messages = remaining
			return true, nil
		}
		return false, nil
	})
	return matched, err
}

// Wait blocks until a matching message (seq > since, optional sender match)
// arrives in a registered mailbox, or ctx expires (returning ErrTimeout).
func (s *Store) Wait(ctx context.Context, target, from string, since uint64, consume bool) (Message, error) {
	target = strings.TrimSpace(target)
	normalizedFrom := strings.ToLower(strings.TrimSpace(from))

	tryPop := func() (Message, bool, error) {
		var found Message
		var ok bool
		err := s.withLock(func(st *persistedState) (bool, error) {
			box := findMailbox(st, target)
			if box == nil {
				return false, &MailboxNotFoundError{Target: target}
			}
			for i, m := range box.Messages {
				if m.Seq <= since {
					continue
				}
				if normalizedFrom != "" && strings.ToLower(m.From) != normalizedFrom {
					continue
				}
				found = m
				ok = true
				if consume {
					box.Messages = append(box.Messages[:i], box.Messages[i+1:]...)
					return true, nil
				}
				return false, nil
			}
			return false, nil
		})
		return found, ok, err
	}

	if msg, ok, err := tryPop(); err != nil || ok {
		return msg, err
	}

	var lastMod time.Time
	var lastSize int64 = -1
	if info, err := os.Stat(s.path); err == nil {
		lastMod = info.ModTime()
		lastSize = info.Size()
	}

	pollTicker := time.NewTicker(waitPollInterval)
	defer pollTicker.Stop()
	refreshTicker := time.NewTicker(waitRefreshInterval)
	defer refreshTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return Message{}, ErrTimeout
		case <-pollTicker.C:
			info, err := os.Stat(s.path)
			if err != nil {
				continue
			}
			if info.ModTime().Equal(lastMod) && info.Size() == lastSize {
				continue
			}
			lastMod = info.ModTime()
			lastSize = info.Size()
			if msg, ok, err := tryPop(); err != nil || ok {
				return msg, err
			}
		case <-refreshTicker.C:
			if msg, ok, err := tryPop(); err != nil || ok {
				return msg, err
			}
		}
	}
}

// ListMailboxes returns all registered mailboxes (including empty ones), sorted
// by latestSeq descending, then createdAt descending, then name ascending.
func (s *Store) ListMailboxes() ([]MailboxSummary, error) {
	var out []MailboxSummary
	err := s.withLock(func(st *persistedState) (bool, error) {
		for _, box := range st.Mailboxes {
			out = append(out, summarize(box))
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LatestSeq != out[j].LatestSeq {
			return out[i].LatestSeq > out[j].LatestSeq
		}
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *Store) withLock(fn func(*persistedState) (bool, error)) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}

	lockPath := s.path + ".lock"
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open lock file: %w", err)
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("acquire file lock: %w", err)
	}
	defer syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)

	state, err := s.loadUnlocked()
	if err != nil {
		return err
	}

	pruned := s.pruneExpired(state)
	dirty, fnErr := fn(state)
	if fnErr != nil {
		if pruned {
			_ = s.saveUnlocked(state)
		}
		return fnErr
	}
	if dirty || pruned {
		if err := s.saveUnlocked(state); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) loadUnlocked() (*persistedState, error) {
	st := &persistedState{
		NextSeq:   1,
		Mailboxes: make(map[string]*Mailbox),
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return st, nil
		}
		return nil, fmt.Errorf("read store: %w", err)
	}
	if len(data) == 0 {
		return st, nil
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("decode store: %w", err)
	}
	if st.Mailboxes == nil {
		st.Mailboxes = make(map[string]*Mailbox)
	}
	var maxSeq uint64
	for _, box := range st.Mailboxes {
		if box == nil {
			continue
		}
		for _, m := range box.Messages {
			if m.Seq > maxSeq {
				maxSeq = m.Seq
			}
		}
	}
	if st.NextSeq <= maxSeq {
		st.NextSeq = maxSeq + 1
	}
	return st, nil
}

func (s *Store) pruneExpired(st *persistedState) bool {
	cutoff := s.nowFunc().Add(-s.retention)
	changed := false
	for _, box := range st.Mailboxes {
		if box == nil || len(box.Messages) == 0 {
			continue
		}
		var kept []Message
		for _, m := range box.Messages {
			ts, err := time.Parse(time.RFC3339Nano, m.Timestamp)
			if err != nil {
				ts, err = time.Parse(time.RFC3339, m.Timestamp)
			}
			if err == nil && !ts.Before(cutoff) {
				kept = append(kept, m)
			}
		}
		if len(kept) != len(box.Messages) {
			changed = true
			box.Messages = kept
		}
	}
	return changed
}

func (s *Store) saveUnlocked(st *persistedState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, "inbox-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}
