package programs

import (
	"context"
	"path/filepath"
	"testing"
)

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
