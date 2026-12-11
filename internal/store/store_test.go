package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()

	st, err := Open(filepath.Join(t.TempDir(), "links.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

func TestCreateAndGet(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	created, err := st.Create(ctx, "https://go.dev", "golang", "Go")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected a non-zero id")
	}
	if !created.IsActive {
		t.Fatal("expected a new link to be active")
	}

	fetched, err := st.GetByCode(ctx, "golang")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if fetched.TargetURL != "https://go.dev" || fetched.Title != "Go" {
		t.Fatalf("unexpected link: %+v", fetched)
	}
	if fetched.ClickCount != 0 || fetched.LastClickedAt != nil {
		t.Fatalf("unexpected click state: %+v", fetched)
	}
}

func TestDuplicateCode(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.Create(ctx, "https://go.dev", "golang", ""); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := st.Create(ctx, "https://example.com", "golang", ""); !errors.Is(err, ErrCodeExists) {
		t.Fatalf("expected ErrCodeExists, got %v", err)
	}
}

func TestClickIncrementsAtomically(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.Create(ctx, "https://go.dev", "golang", ""); err != nil {
		t.Fatalf("create: %v", err)
	}

	const clicks = 50
	var wg sync.WaitGroup
	errs := make(chan error, clicks)

	for i := 0; i < clicks; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			target, err := st.Click(ctx, "golang")
			if err != nil {
				errs <- err
				return
			}
			if target != "https://go.dev" {
				errs <- errors.New("unexpected target: " + target)
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("click: %v", err)
	}

	link, err := st.GetByCode(ctx, "golang")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if link.ClickCount != clicks {
		t.Fatalf("expected %d clicks, got %d", clicks, link.ClickCount)
	}
	if link.LastClickedAt == nil {
		t.Fatal("expected last_clicked_at to be set")
	}
}

func TestClickMissingCode(t *testing.T) {
	st := newTestStore(t)

	if _, err := st.Click(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListAndDelete(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.Create(ctx, "https://one.dev", "one", ""); err != nil {
		t.Fatalf("create one: %v", err)
	}
	if _, err := st.Create(ctx, "https://two.dev", "two", ""); err != nil {
		t.Fatalf("create two: %v", err)
	}

	links, err := st.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("expected 2 links, got %d", len(links))
	}
	if links[0].Code != "two" || links[1].Code != "one" {
		t.Fatalf("expected newest first, got %q then %q", links[0].Code, links[1].Code)
	}

	deleted, err := st.Delete(ctx, "one")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !deleted {
		t.Fatal("expected link to be deleted")
	}

	if _, err := st.GetByCode(ctx, "one"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	if deleted, err := st.Delete(ctx, "one"); err != nil || deleted {
		t.Fatalf("expected no-op delete, got deleted=%v err=%v", deleted, err)
	}
}
