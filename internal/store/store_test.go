package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return Open(filepath.Join(t.TempDir(), "inbox.json"))
}

func TestCreateDuplicateCaseInsensitiveAndUUIDLookup(t *testing.T) {
	st := newTestStore(t)

	created, err := st.Create("Newton")
	if err != nil {
		t.Fatalf("Create Newton: %v", err)
	}
	if created.Name != "Newton" || len(created.ID) != 36 {
		t.Fatalf("unexpected created mailbox: %+v", created)
	}

	// Duplicate with different casing should fail with MailboxExistsError.
	_, err = st.Create("newton")
	var existsErr *MailboxExistsError
	if !errors.As(err, &existsErr) {
		t.Fatalf("expected MailboxExistsError, got %v", err)
	}
	if existsErr.Name != "Newton" || existsErr.ID != created.ID {
		t.Fatalf("unexpected exists error: %+v", existsErr)
	}

	// Send via lowercase name, read via uppercase UUID.
	msg, err := st.Post("newton", "worker1", "done", "gravity works", "/tmp")
	if err != nil {
		t.Fatalf("Post via lowercase name: %v", err)
	}
	if msg.Mailbox != "Newton" || msg.MailboxID != created.ID {
		t.Fatalf("unexpected message metadata: %+v", msg)
	}

	msgs, err := st.List(strings.ToUpper(created.ID), 0, false)
	if err != nil || len(msgs) != 1 || msgs[0].Message != "gravity works" {
		t.Fatalf("List via UUID failed: msgs=%+v err=%v", msgs, err)
	}
}

func TestUnregisteredMailboxReturnsNotFound(t *testing.T) {
	st := newTestStore(t)

	var notFound *MailboxNotFoundError
	if _, err := st.Post("ghost", "w1", "message", "hi", ""); !errors.As(err, &notFound) {
		t.Fatalf("Post expected MailboxNotFoundError, got %v", err)
	}
	if _, err := st.List("ghost", 0, true); !errors.As(err, &notFound) {
		t.Fatalf("List expected MailboxNotFoundError, got %v", err)
	}
	if _, err := st.Wait(context.Background(), "ghost", "", 0, true); !errors.As(err, &notFound) {
		t.Fatalf("Wait expected MailboxNotFoundError, got %v", err)
	}
}

func TestPostListPopAndPeek(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.Create("main"); err != nil {
		t.Fatalf("Create main: %v", err)
	}

	m1, err := st.Post("main", "worker1", "done", "build passed", "/tmp")
	if err != nil {
		t.Fatalf("Post m1: %v", err)
	}
	m2, err := st.Post("main", "worker2", "message", "ready", "/tmp")
	if err != nil {
		t.Fatalf("Post m2: %v", err)
	}
	if m1.Seq != 1 || m2.Seq != 2 {
		t.Fatalf("unexpected seqs: %d, %d", m1.Seq, m2.Seq)
	}

	peeked, err := st.List("main", 0, false)
	if err != nil || len(peeked) != 2 {
		t.Fatalf("peek expected 2 messages, got %d (err=%v)", len(peeked), err)
	}

	after1, err := st.List("main", 1, true)
	if err != nil || len(after1) != 1 || after1[0].Seq != 2 {
		t.Fatalf("expected only seq 2, got %+v (err=%v)", after1, err)
	}

	rest, err := st.List("main", 0, true)
	if err != nil || len(rest) != 1 || rest[0].Seq != 1 {
		t.Fatalf("expected remaining seq 1, got %+v (err=%v)", rest, err)
	}

	// Mailbox stays registered even when empty.
	empty, err := st.List("main", 0, true)
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty registered mailbox, got %d (err=%v)", len(empty), err)
	}
}

func TestConcurrentPopSingleConsumer(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.Create("jobs"); err != nil {
		t.Fatalf("Create jobs: %v", err)
	}
	if _, err := st.Post("jobs", "boss", "task", "run-once", ""); err != nil {
		t.Fatalf("Post: %v", err)
	}

	const workers = 12
	var wg sync.WaitGroup
	var mu sync.Mutex
	consumed := 0

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			msgs, err := st.List("jobs", 0, true)
			if err != nil {
				t.Errorf("List error: %v", err)
				return
			}
			mu.Lock()
			consumed += len(msgs)
			mu.Unlock()
		}()
	}
	wg.Wait()

	if consumed != 1 {
		t.Fatalf("expected exactly 1 consumer to pop the message, got %d", consumed)
	}
}

func TestWaitDeliveryAndTimeout(t *testing.T) {
	st := newTestStore(t)
	created, err := st.Create("Newton")
	if err != nil {
		t.Fatalf("Create Newton: %v", err)
	}

	ctxTimeout, cancelTimeout := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancelTimeout()
	if _, err := st.Wait(ctxTimeout, "newton", "", 0, true); !errors.Is(err, ErrTimeout) {
		t.Fatalf("expected ErrTimeout, got %v", err)
	}

	ctxWait, cancelWait := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelWait()

	go func() {
		time.Sleep(80 * time.Millisecond)
		_, _ = st.Post(created.ID, "other", "info", "ignore me", "")
		time.Sleep(60 * time.Millisecond)
		_, _ = st.Post("NEWTON", "target", "done", "finished", "")
	}()

	got, err := st.Wait(ctxWait, "newton", "target", 0, true)
	if err != nil {
		t.Fatalf("Wait failed: %v", err)
	}
	if got.From != "target" || got.Message != "finished" {
		t.Fatalf("unexpected message: %+v", got)
	}

	rest, err := st.List("Newton", 0, false)
	if err != nil || len(rest) != 1 || rest[0].From != "other" {
		t.Fatalf("expected only 'other' remaining, got %+v (err=%v)", rest, err)
	}
}

func TestListMailboxes(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.Create("Newton"); err != nil {
		t.Fatalf("Create Newton: %v", err)
	}
	if _, err := st.Create("EmptyBox"); err != nil {
		t.Fatalf("Create EmptyBox: %v", err)
	}
	if _, err := st.Post("newton", "w1", "message", "hello", ""); err != nil {
		t.Fatalf("Post: %v", err)
	}

	// Both non-empty and empty registered mailboxes appear.
	boxes, err := st.ListMailboxes()
	if err != nil || len(boxes) != 2 || boxes[0].Name != "Newton" || boxes[1].Name != "EmptyBox" {
		t.Fatalf("unexpected mailboxes: %+v (err=%v)", boxes, err)
	}
}

func TestRetentionPruningKeepsMailbox(t *testing.T) {
	st := newTestStore(t)
	base := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	st.nowFunc = func() time.Time { return base }

	if _, err := st.Create("OldBox"); err != nil {
		t.Fatalf("Create OldBox: %v", err)
	}
	if _, err := st.Post("oldbox", "w1", "message", "stale", ""); err != nil {
		t.Fatalf("Post old: %v", err)
	}

	// Advance 8 days -> expired messages pruned, but OldBox remains registered.
	st.nowFunc = func() time.Time { return base.Add(8 * 24 * time.Hour) }
	msgs, err := st.List("oldbox", 0, false)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("expected expired messages to be pruned, got %+v (err=%v)", msgs, err)
	}
	boxes, err := st.ListMailboxes()
	if err != nil || len(boxes) != 1 || boxes[0].Name != "OldBox" || boxes[0].Count != 0 {
		t.Fatalf("expected OldBox to stay registered with 0 messages, got %+v", boxes)
	}
}
