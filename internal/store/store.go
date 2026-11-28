package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

var ErrTimeout = errors.New("timed out waiting for mail")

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

// MailNotFoundError is returned when a mail ID does not exist in a mailbox.
type MailNotFoundError struct {
	Mailbox string
	MailID  string
}

func (e *MailNotFoundError) Error() string {
	return fmt.Sprintf("mail %q not found in mailbox %q (run 'agent-inbox list %s' to see available mails)", e.MailID, e.Mailbox, e.Mailbox)
}

// Mail represents a full mail item stored inside a mailbox.
type Mail struct {
	ID        string `json:"id"`
	MailboxID string `json:"mailboxId"`
	Mailbox   string `json:"mailbox"`
	From      string `json:"from,omitempty"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Timestamp string `json:"timestamp"`
}

// MailSummary represents a mail header without its body (used by list/wait).
type MailSummary struct {
	ID        string `json:"id"`
	MailboxID string `json:"mailboxId"`
	Mailbox   string `json:"mailbox"`
	From      string `json:"from,omitempty"`
	Title     string `json:"title"`
	Timestamp string `json:"timestamp"`
}

// Mailbox represents a registered mailbox identified by a full UUID and a
// unique case-insensitive name.
type Mailbox struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	Mails     []Mail `json:"mails,omitempty"`
}

// MailboxSummary summarizes a registered mailbox.
type MailboxSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Count     int    `json:"count"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	CreatedAt string `json:"createdAt"`
}

type persistedState struct {
	Mailboxes map[string]*Mailbox `json:"mailboxes"`
}

// Store is a file-backed, flock-synchronized mailbox store with atomic writes
// and automatic 7-day mail retention pruning.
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

func newMailID(existing []Mail) (string, error) {
	used := make(map[string]struct{}, len(existing))
	for _, m := range existing {
		used[strings.ToLower(m.ID)] = struct{}{}
	}
	var b [2]byte
	for i := 0; i < 64; i++ {
		if _, err := rand.Read(b[:]); err != nil {
			return "", fmt.Errorf("generate mail id: %w", err)
		}
		id := hex.EncodeToString(b[:])
		if _, exists := used[id]; !exists {
			return id, nil
		}
	}
	return "", errors.New("failed to allocate unique 4-char mail id")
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

func summarizeMailbox(box *Mailbox) MailboxSummary {
	var updatedAt string
	for _, m := range box.Mails {
		if m.Timestamp > updatedAt {
			updatedAt = m.Timestamp
		}
	}
	return MailboxSummary{
		ID:        box.ID,
		Name:      box.Name,
		Count:     len(box.Mails),
		UpdatedAt: updatedAt,
		CreatedAt: box.CreatedAt,
	}
}

func summarizeMails(mails []Mail) []MailSummary {
	if len(mails) == 0 {
		return nil
	}
	sorted := make([]Mail, len(mails))
	copy(sorted, mails)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Timestamp < sorted[j].Timestamp
	})
	out := make([]MailSummary, len(sorted))
	for i, m := range sorted {
		out[i] = MailSummary{
			ID:        m.ID,
			MailboxID: m.MailboxID,
			Mailbox:   m.Mailbox,
			From:      m.From,
			Title:     m.Title,
			Timestamp: m.Timestamp,
		}
	}
	return out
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
		summary = summarizeMailbox(box)
		return true, nil
	})
	return summary, err
}

// Post appends a new mail with a unique 4-char hex ID to a registered mailbox.
func (s *Store) Post(target, from, title, body string) (Mail, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return Mail{}, errors.New("mailbox cannot be empty")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return Mail{}, errors.New("title cannot be empty")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return Mail{}, errors.New("body cannot be empty")
	}

	var entry Mail
	err := s.withLock(func(st *persistedState) (bool, error) {
		box := findMailbox(st, target)
		if box == nil {
			return false, &MailboxNotFoundError{Target: target}
		}
		mailID, err := newMailID(box.Mails)
		if err != nil {
			return false, err
		}
		entry = Mail{
			ID:        mailID,
			MailboxID: box.ID,
			Mailbox:   box.Name,
			From:      strings.TrimSpace(from),
			Title:     title,
			Body:      body,
			Timestamp: s.nowFunc().UTC().Format(time.RFC3339Nano),
		}
		box.Mails = append(box.Mails, entry)
		if len(box.Mails) > s.maxPerBox {
			box.Mails = box.Mails[len(box.Mails)-s.maxPerBox:]
		}
		return true, nil
	})
	return entry, err
}

// List returns headers of all mails in a registered mailbox, sorted by time
// ascending. It never modifies or deletes mails.
func (s *Store) List(target string) ([]MailSummary, error) {
	target = strings.TrimSpace(target)
	var out []MailSummary
	err := s.withLock(func(st *persistedState) (bool, error) {
		box := findMailbox(st, target)
		if box == nil {
			return false, &MailboxNotFoundError{Target: target}
		}
		out = summarizeMails(box.Mails)
		return false, nil
	})
	return out, err
}

// Read fetches a single mail by its 4-char ID (case-insensitive). When consume
// is true (pop), the mail is atomically removed from the mailbox.
func (s *Store) Read(target, mailID string, consume bool) (Mail, error) {
	target = strings.TrimSpace(target)
	mailID = strings.TrimSpace(mailID)
	var found Mail
	err := s.withLock(func(st *persistedState) (bool, error) {
		box := findMailbox(st, target)
		if box == nil {
			return false, &MailboxNotFoundError{Target: target}
		}
		for i, m := range box.Mails {
			if strings.EqualFold(m.ID, mailID) {
				found = m
				if consume {
					box.Mails = append(box.Mails[:i], box.Mails[i+1:]...)
					return true, nil
				}
				return false, nil
			}
		}
		return false, &MailNotFoundError{Mailbox: box.Name, MailID: mailID}
	})
	return found, err
}

// Wait blocks until a new mail arrives in target after Wait is called and
// returns the mailbox's full header list without consuming any mail. Returns
// ErrTimeout when ctx expires.
func (s *Store) Wait(ctx context.Context, target string) ([]MailSummary, error) {
	target = strings.TrimSpace(target)

	seen := make(map[string]struct{})
	if err := s.withLock(func(st *persistedState) (bool, error) {
		box := findMailbox(st, target)
		if box == nil {
			return false, &MailboxNotFoundError{Target: target}
		}
		for _, m := range box.Mails {
			seen[m.ID] = struct{}{}
		}
		return false, nil
	}); err != nil {
		return nil, err
	}

	checkNew := func() ([]MailSummary, bool, error) {
		var list []MailSummary
		var matched bool
		err := s.withLock(func(st *persistedState) (bool, error) {
			box := findMailbox(st, target)
			if box == nil {
				return false, &MailboxNotFoundError{Target: target}
			}
			for _, m := range box.Mails {
				if _, existed := seen[m.ID]; existed {
					continue
				}
				matched = true
				break
			}
			if matched {
				list = summarizeMails(box.Mails)
			}
			return false, nil
		})
		return list, matched, err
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
			return nil, ErrTimeout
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
			if list, ok, err := checkNew(); err != nil || ok {
				return list, err
			}
		case <-refreshTicker.C:
			if list, ok, err := checkNew(); err != nil || ok {
				return list, err
			}
		}
	}
}

// ListMailboxes returns all registered mailboxes (including empty ones), sorted
// by latest mail timestamp descending, then createdAt descending, then name.
func (s *Store) ListMailboxes() ([]MailboxSummary, error) {
	var out []MailboxSummary
	err := s.withLock(func(st *persistedState) (bool, error) {
		for _, box := range st.Mailboxes {
			out = append(out, summarizeMailbox(box))
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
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
	return st, nil
}

func (s *Store) pruneExpired(st *persistedState) bool {
	cutoff := s.nowFunc().Add(-s.retention)
	changed := false
	for _, box := range st.Mailboxes {
		if box == nil || len(box.Mails) == 0 {
			continue
		}
		var kept []Mail
		for _, m := range box.Mails {
			ts, err := time.Parse(time.RFC3339Nano, m.Timestamp)
			if err != nil {
				ts, err = time.Parse(time.RFC3339, m.Timestamp)
			}
			if err == nil && !ts.Before(cutoff) {
				kept = append(kept, m)
			}
		}
		if len(kept) != len(box.Mails) {
			changed = true
			box.Mails = kept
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
