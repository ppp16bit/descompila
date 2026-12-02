package programs

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"
)

func openTestStore(t *testing.T) (*SQLiteStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nested", "caminho.db")
	store, err := OpenSQLite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store, path
}

func TestMigrationsAreAppliedOnce(t *testing.T) {
	store, path := openTestStore(t)
	var migrations int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&migrations); err != nil || migrations != 13 {
		t.Fatalf("migrations=%d err=%v", migrations, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSQLite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := reopened.db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&migrations); err != nil || migrations != 13 {
		t.Fatalf("migrations after reopen=%d err=%v", migrations, err)
	}
}

func TestSQLiteCRUDAndPersistence(t *testing.T) {
	store, path := openTestStore(t)
	values := Values{
		Name: "Rascunho 'incompleto'", Source: "var nome = \"João\n\"\nse", Inputs: []string{"", "  espaços  ", "日本\nlinha"},
	}
	created, err := store.Create(context.Background(), values)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Name != values.Name || created.Source != values.Source || !reflect.DeepEqual(created.Inputs, values.Inputs) || created.CreatedAt.IsZero() || !created.CreatedAt.Equal(created.UpdatedAt) {
		t.Fatalf("created=%+v", created)
	}
	if _, err := store.Create(context.Background(), values); err != nil {
		t.Fatalf("duplicate name rejected: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSQLite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get(context.Background(), created.ID)
	if err != nil || got.ID != created.ID || !reflect.DeepEqual(got.Inputs, values.Inputs) || got.Source != values.Source {
		t.Fatalf("persisted=%+v err=%v", got, err)
	}

	updatedAt := created.UpdatedAt.Add(time.Second)
	reopened.now = func() time.Time { return updatedAt }
	updated, err := reopened.Update(context.Background(), created.ID, Values{Name: "Novo", Source: "", Inputs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID || !updated.CreatedAt.Equal(created.CreatedAt) || !updated.UpdatedAt.Equal(updatedAt) || updated.Source != "" || updated.Inputs == nil || len(updated.Inputs) != 0 {
		t.Fatalf("updated=%+v", updated)
	}
	if err := reopened.Delete(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Get(context.Background(), created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted err=%v", err)
	}
	if _, err := reopened.Update(context.Background(), "missing", values); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing err=%v", err)
	}
	if err := reopened.Delete(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete missing err=%v", err)
	}
}

func TestSQLiteListPaginationAndOrdering(t *testing.T) {
	store, _ := openTestStore(t)
	base := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return base }
	first, _ := store.Create(context.Background(), Values{Name: "A", Source: "", Inputs: []string{}})
	second, _ := store.Create(context.Background(), Values{Name: "B", Source: "", Inputs: []string{}})
	tied := []string{first.ID, second.ID}
	sort.Strings(tied)
	items, err := store.List(context.Background(), 20, 0)
	if err != nil || len(items) != 2 || items[0].ID != tied[0] || items[1].ID != tied[1] {
		t.Fatalf("tied order=%+v err=%v", items, err)
	}

	store.now = func() time.Time { return base.Add(time.Minute) }
	if _, err := store.Update(context.Background(), second.ID, Values{Name: "B2", Source: "", Inputs: []string{}}); err != nil {
		t.Fatal(err)
	}
	items, err = store.List(context.Background(), 1, 0)
	if err != nil || len(items) != 1 || items[0].ID != second.ID || items[0].Name != "B2" {
		t.Fatalf("first page=%+v err=%v", items, err)
	}
	items, err = store.List(context.Background(), 1, 1)
	if err != nil || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("second page=%+v err=%v", items, err)
	}
	items, err = store.List(context.Background(), 20, 20)
	if err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty page=%+v err=%v", items, err)
	}
}

func TestReplacementConnectionPragmas(t *testing.T) {
	s, err := OpenSQLite(context.Background(), filepath.Join(t.TempDir(), "espaço ?#%.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.db.SetMaxIdleConns(0)
	for _, p := range []struct {
		name string
		want int
	}{{"foreign_keys", 1}, {"busy_timeout", 5000}} {
		var got int
		if err := s.db.QueryRow("PRAGMA " + p.name).Scan(&got); err != nil || got != p.want {
			t.Fatalf("%s=%d err=%v", p.name, got, err)
		}
	}
}

func TestOpenSQLiteFailsForDirectory(t *testing.T) {
	s, err := OpenSQLite(t.Context(), t.TempDir())
	if err == nil || s != nil {
		if s != nil {
			s.Close()
		}
		t.Fatalf("store=%v err=%v", s, err)
	}
}
