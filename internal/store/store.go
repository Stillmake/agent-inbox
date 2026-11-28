package store

import (
	"context"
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

// Message represents a single asynchronous message in a named mailbox.
type Message struct {
	Seq       uint64 `json:"seq"`
	Mailbox   string `json:"mailbox"`
	From      string `json:"from,omitempty"`
	Type      string `json:"type"`
	Message   string `json:"message"`
	Cwd       string `json:"cwd,omitempty"`
	Timestamp string `json:"timestamp"`
}

// MailboxSummary summarizes a non-empty mailbox.
type MailboxSummary struct {
	Name      string `json:"name"`
	Count     int    `json:"count"`
	LatestSeq uint64 `json:"latestSeq"`
}

type persistedState struct {
	NextSeq   uint64               `json:"nextSeq"`
	Mailboxes map[string][]Message `json:"mailboxes"`
}

// Store is a file-backed, flock-synchronized mailbox store with atomic writes
// and automatic 7-day retention pruning.
type Store struct {
	path      string
	retention time.Duration
	maxPerBox int
	nowFunc   func() time.Time
}

// DefaultPath resolves the default inbox.json path.
func DefaultPath() (string, error) {
	if env := strings.TrimSpace(os.Getenv("AGENT_INBOX_FILE")); env != "" {
		return env, nil
	}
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

// ShortID normalizes a standard 36-char UUID into its 8-char lowercase hex
// prefix (matching Actor's session short IDs). Non-UUID strings are returned
// trimmed as-is.
func ShortID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if isUUID(trimmed) {
		hex := strings.ReplaceAll(trimmed, "-", "")
		return strings.ToLower(hex[:8])
	}
	return trimmed
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// Post appends a message to mailbox.
func (s *Store) Post(mailbox, from, msgType, body, cwd string) (Message, error) {
	mailbox = ShortID(mailbox)
	if mailbox == "" {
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
		entry = Message{
			Seq:       st.NextSeq,
			Mailbox:   mailbox,
			From:      ShortID(from),
			Type:      strings.TrimSpace(msgType),
			Message:   body,
			Cwd:       strings.TrimSpace(cwd),
			Timestamp: s.nowFunc().UTC().Format(time.RFC3339Nano),
		}
		st.NextSeq++

		queue := append(st.Mailboxes[mailbox], entry)
		if len(queue) > s.maxPerBox {
			queue = queue[len(queue)-s.maxPerBox:]
		}
		st.Mailboxes[mailbox] = queue
		return true, nil
	})
	return entry, err
}

// List reads messages from mailbox with seq > since. When consume is true,
// matched messages are atomically removed so concurrent agents do not
// double-process them.
func (s *Store) List(mailbox string, since uint64, consume bool) ([]Message, error) {
	mailbox = ShortID(mailbox)
	var matched []Message
	err := s.withLock(func(st *persistedState) (bool, error) {
		queue := st.Mailboxes[mailbox]
		if len(queue) == 0 {
			return false, nil
		}

		var remaining []Message
		for _, m := range queue {
			if m.Seq > since {
				matched = append(matched, m)
			} else if consume {
				remaining = append(remaining, m)
			}
		}

		if consume && len(matched) > 0 {
			if len(remaining) == 0 {
				delete(st.Mailboxes, mailbox)
			} else {
				st.Mailboxes[mailbox] = remaining
			}
			return true, nil
		}
		return false, nil
	})
	return matched, err
}

// Wait blocks until a matching message (seq > since, optional sender match)
// arrives in mailbox, or ctx expires (returning ErrTimeout).
func (s *Store) Wait(ctx context.Context, mailbox, from string, since uint64, consume bool) (Message, error) {
	mailbox = ShortID(mailbox)
	normalizedFrom := strings.ToLower(ShortID(from))

	tryPop := func() (Message, bool, error) {
		var found Message
		var ok bool
		err := s.withLock(func(st *persistedState) (bool, error) {
			queue := st.Mailboxes[mailbox]
			for i, m := range queue {
				if m.Seq <= since {
					continue
				}
				if normalizedFrom != "" && strings.ToLower(m.From) != normalizedFrom {
					continue
				}
				found = m
				ok = true
				if consume {
					next := append(queue[:i], queue[i+1:]...)
					if len(next) == 0 {
						delete(st.Mailboxes, mailbox)
					} else {
						st.Mailboxes[mailbox] = next
					}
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

// Clear removes all messages from mailbox.
func (s *Store) Clear(mailbox string) (int, error) {
	mailbox = ShortID(mailbox)
	var removed int
	err := s.withLock(func(st *persistedState) (bool, error) {
		msgs, hadMsgs := st.Mailboxes[mailbox]
		if hadMsgs {
			removed = len(msgs)
			delete(st.Mailboxes, mailbox)
		}
		return hadMsgs, nil
	})
	return removed, err
}

// ListMailboxes returns all non-empty mailboxes sorted by latestSeq descending.
func (s *Store) ListMailboxes() ([]MailboxSummary, error) {
	var out []MailboxSummary
	err := s.withLock(func(st *persistedState) (bool, error) {
		for name, msgs := range st.Mailboxes {
			if len(msgs) == 0 {
				continue
			}
			out = append(out, MailboxSummary{
				Name:      name,
				Count:     len(msgs),
				LatestSeq: msgs[len(msgs)-1].Seq,
			})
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
		Mailboxes: make(map[string][]Message),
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
		st.Mailboxes = make(map[string][]Message)
	}
	var maxSeq uint64
	for _, msgs := range st.Mailboxes {
		for _, m := range msgs {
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
	for name, msgs := range st.Mailboxes {
		var kept []Message
		for _, m := range msgs {
			ts, err := time.Parse(time.RFC3339Nano, m.Timestamp)
			if err != nil {
				ts, err = time.Parse(time.RFC3339, m.Timestamp)
			}
			if err == nil && !ts.Before(cutoff) {
				kept = append(kept, m)
			}
		}
		if len(kept) != len(msgs) {
			changed = true
			if len(kept) == 0 {
				delete(st.Mailboxes, name)
			} else {
				st.Mailboxes[name] = kept
			}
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
