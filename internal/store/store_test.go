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

	_, err = st.Create("newton")
	var existsErr *MailboxExistsError
	if !errors.As(err, &existsErr) {
		t.Fatalf("expected MailboxExistsError, got %v", err)
	}
	if existsErr.Name != "Newton" || existsErr.ID != created.ID {
		t.Fatalf("unexpected exists error: %+v", existsErr)
	}

	mail, err := st.Post("newton", "/tmp/lab", "Gravity Report", "apple fell at 9.8m/s^2")
	if err != nil {
		t.Fatalf("Post via lowercase name: %v", err)
	}
	if len(mail.ID) != 4 || mail.Mailbox != "Newton" || mail.MailboxID != created.ID || mail.From != "/tmp/lab" {
		t.Fatalf("unexpected mail metadata: %+v", mail)
	}

	// List via uppercase UUID is read-only and returns headers.
	headers, err := st.List(strings.ToUpper(created.ID))
	if err != nil || len(headers) != 1 || headers[0].Title != "Gravity Report" || headers[0].From != "/tmp/lab" {
		t.Fatalf("List via UUID failed: headers=%+v err=%v", headers, err)
	}
}

func TestUnregisteredMailboxAndMissingMail(t *testing.T) {
	st := newTestStore(t)

	var notFound *MailboxNotFoundError
	if _, err := st.Post("ghost", "/tmp", "T", "B"); !errors.As(err, &notFound) {
		t.Fatalf("Post expected MailboxNotFoundError, got %v", err)
	}
	if _, err := st.List("ghost"); !errors.As(err, &notFound) {
		t.Fatalf("List expected MailboxNotFoundError, got %v", err)
	}
	if _, err := st.Read("ghost", "abcd", false); !errors.As(err, &notFound) {
		t.Fatalf("Read expected MailboxNotFoundError, got %v", err)
	}
	if _, err := st.Wait(context.Background(), "ghost"); !errors.As(err, &notFound) {
		t.Fatalf("Wait expected MailboxNotFoundError, got %v", err)
	}

	if _, err := st.Create("Newton"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	var mailNotFound *MailNotFoundError
	if _, err := st.Read("Newton", "ffff", false); !errors.As(err, &mailNotFound) {
		t.Fatalf("Read missing mail expected MailNotFoundError, got %v", err)
	}
}

func TestListPeekPopAndTimeOrder(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.Create("Newton"); err != nil {
		t.Fatalf("Create: %v", err)
	}

	t1 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	st.nowFunc = func() time.Time { return t1 }
	m1, err := st.Post("newton", "/tmp/a", "First", "body 1")
	if err != nil {
		t.Fatalf("Post m1: %v", err)
	}

	st.nowFunc = func() time.Time { return t1.Add(5 * time.Second) }
	m2, err := st.Post("newton", "/tmp/b", "Second", "body 2")
	if err != nil {
		t.Fatalf("Post m2: %v", err)
	}

	for i := 0; i < 2; i++ {
		headers, err := st.List("Newton")
		if err != nil || len(headers) != 2 || headers[0].ID != m1.ID || headers[1].ID != m2.ID {
			t.Fatalf("List pass %d failed: headers=%+v err=%v", i, headers, err)
		}
	}

	peeked, err := st.Read("Newton", strings.ToUpper(m1.ID), false)
	if err != nil || peeked.Body != "body 1" || peeked.From != "/tmp/a" {
		t.Fatalf("Peek failed: %+v err=%v", peeked, err)
	}
	headers, _ := st.List("Newton")
	if len(headers) != 2 {
		t.Fatalf("expected 2 mails after peek, got %d", len(headers))
	}

	popped, err := st.Read("Newton", m1.ID, true)
	if err != nil || popped.Body != "body 1" {
		t.Fatalf("Pop failed: %+v err=%v", popped, err)
	}
	headers, _ = st.List("Newton")
	if len(headers) != 1 || headers[0].ID != m2.ID {
		t.Fatalf("expected only m2 after pop, got %+v", headers)
	}
}

func TestConcurrentPopSingleConsumer(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.Create("jobs"); err != nil {
		t.Fatalf("Create jobs: %v", err)
	}
	mail, err := st.Post("jobs", "/tmp/boss", "Run Once", "payload")
	if err != nil {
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
			_, err := st.Read("jobs", mail.ID, true)
			if err == nil {
				mu.Lock()
				consumed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if consumed != 1 {
		t.Fatalf("expected exactly 1 consumer to pop mail, got %d", consumed)
	}
}

func TestWaitReturnsListOnNewMailAndTimeout(t *testing.T) {
	st := newTestStore(t)
	created, err := st.Create("Newton")
	if err != nil {
		t.Fatalf("Create Newton: %v", err)
	}
	oldMail, err := st.Post("Newton", "/tmp/old", "Earlier", "already here")
	if err != nil {
		t.Fatalf("Post old: %v", err)
	}

	ctxTimeout, cancelTimeout := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancelTimeout()
	if _, err := st.Wait(ctxTimeout, "newton"); !errors.Is(err, ErrTimeout) {
		t.Fatalf("expected ErrTimeout when no new mail arrives, got %v", err)
	}

	ctxWait, cancelWait := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelWait()

	go func() {
		time.Sleep(80 * time.Millisecond)
		_, _ = st.Post(created.ID, "/tmp/worker", "Finished", "all green")
	}()

	headers, err := st.Wait(ctxWait, "newton")
	if err != nil {
		t.Fatalf("Wait failed: %v", err)
	}
	if len(headers) != 2 || headers[0].ID != oldMail.ID || headers[1].Title != "Finished" {
		t.Fatalf("unexpected headers from Wait: %+v", headers)
	}
	after, err := st.List("Newton")
	if err != nil || len(after) != 2 {
		t.Fatalf("Wait should not consume mails, got %+v (err=%v)", after, err)
	}
}

func TestListMailboxesAndRetentionPruning(t *testing.T) {
	st := newTestStore(t)
	base := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	st.nowFunc = func() time.Time { return base }

	if _, err := st.Create("OldBox"); err != nil {
		t.Fatalf("Create OldBox: %v", err)
	}
	if _, err := st.Create("EmptyBox"); err != nil {
		t.Fatalf("Create EmptyBox: %v", err)
	}
	if _, err := st.Post("oldbox", "/tmp/old", "Stale", "old body"); err != nil {
		t.Fatalf("Post old: %v", err)
	}

	boxes, err := st.ListMailboxes()
	if err != nil || len(boxes) != 2 || boxes[0].Name != "OldBox" || boxes[1].Name != "EmptyBox" {
		t.Fatalf("unexpected mailboxes: %+v (err=%v)", boxes, err)
	}

	st.nowFunc = func() time.Time { return base.Add(8 * 24 * time.Hour) }
	headers, err := st.List("oldbox")
	if err != nil || len(headers) != 0 {
		t.Fatalf("expected expired mails pruned, got %+v (err=%v)", headers, err)
	}
	boxes, err = st.ListMailboxes()
	if err != nil || len(boxes) != 2 {
		t.Fatalf("expected both mailboxes to remain registered, got %+v", boxes)
	}
}
