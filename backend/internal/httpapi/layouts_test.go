package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
)

// This is the full workspace tree before hiding panels or projecting it into a
// narrow viewport. It includes leaves that are not visible in the initial UI.
const savedWorkspaceExample = `{
  "version": 1, "preset": "custom", "railWidth": 162.5,
  "hiddenPanels": ["context", "diagnostics", "chat"],
  "tree": {
    "kind": "split", "id": "context-width", "axis": "horizontal", "ratio": 0.22,
    "first": {"kind": "panel", "id": "context"},
    "second": {
      "kind": "split", "id": "chat-width", "axis": "horizontal", "ratio": 0.76,
      "first": {
        "kind": "split", "id": "editor-height", "axis": "vertical", "ratio": 0.66,
        "first": {
          "kind": "split", "id": "diagnostics-width", "axis": "horizontal", "ratio": 0.76,
          "first": {
            "kind": "split", "id": "board-width", "axis": "horizontal", "ratio": 0.55,
            "first": {"kind": "panel", "id": "editor"}, "second": {"kind": "panel", "id": "board"}
          },
          "second": {"kind": "panel", "id": "diagnostics"}
        },
        "second": {
          "kind": "split", "id": "results-width", "axis": "horizontal", "ratio": 0.5,
          "first": {"kind": "panel", "id": "console"}, "second": {"kind": "panel", "id": "tests"}
        }
      },
      "second": {"kind": "panel", "id": "chat"}
    }
  }
}`

type layoutWire struct {
	Context   string         `json:"context"`
	Layout    map[string]any `json:"layout"`
	UpdatedAt *time.Time     `json:"updatedAt"`
}

func TestWorkspaceLayoutsRoundTripIsolationAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layouts.db")
	h := newAuthorshipAPI(t, path)
	ana, a := h.account(t, "Ana", identity.RoleStudent)
	_, b := h.account(t, "Bia", identity.RoleTeacher)
	guest := &http.Client{Timeout: 10 * time.Second}
	const base = "/api/me/layouts/"
	read := func(client *http.Client, workspace string) layoutWire {
		return decodeAuthorship[layoutWire](t, h.call(t, client, "GET", base+workspace, "", nil, 200))
	}
	save := func(client *http.Client, workspace, encoded string) layoutWire {
		return decodeAuthorship[layoutWire](t, h.call(t, client, "PUT", base+workspace, "", json.RawMessage(encoded), 200))
	}
	assertDefault := func(got layoutWire, workspace string) {
		t.Helper()
		if got.Context != workspace || got.Layout != nil || got.UpdatedAt != nil {
			t.Fatal("workspace could not restore default", got)
		}
	}

	for _, method := range []string{"GET", "PUT", "DELETE"} {
		h.call(t, guest, method, base+"free", "", nil, 401)
	}
	h.call(t, a, "PUT", base+"free", "", json.RawMessage(savedWorkspaceExample), 403, map[string]string{"Origin": "https://other.test"})
	h.call(t, a, "GET", base+"free?userId="+ana.ID, "", nil, 400)
	h.call(t, a, "GET", base+"desconhecido", "", nil, 404)
	h.call(t, a, "POST", base+"free", "", nil, 405)
	assertDefault(read(a, "free"), "free")

	want := decodeAuthorship[map[string]any](t, []byte(savedWorkspaceExample))
	free := save(a, "free", savedWorkspaceExample)
	if free.Context != "free" || free.UpdatedAt == nil || !reflect.DeepEqual(free.Layout, want) {
		t.Fatal("saved layout lost placement, ratios or visibility", free)
	}
	assertDefault(read(a, "challenge"), "challenge")
	assertDefault(read(b, "free"), "free")
	room := save(a, "room", strings.Replace(savedWorkspaceExample, "162.5", "320", 1))
	other := save(b, "free", strings.Replace(savedWorkspaceExample, "162.5", "56", 1))
	if room.Layout["railWidth"] != float64(320) || other.Layout["railWidth"] != float64(56) || !reflect.DeepEqual(read(a, "free"), free) {
		t.Fatal("preferences were not isolated by account and context")
	}
	h.close(t)
	h = newAuthorshipAPI(t, path)
	if !reflect.DeepEqual(read(a, "free"), free) || !reflect.DeepEqual(read(a, "room"), room) || !reflect.DeepEqual(read(b, "free"), other) {
		t.Fatal("preferences did not survive database reopen")
	}

	for _, invalid := range []string{
		strings.Replace(savedWorkspaceExample, `"version": 1`, `"version": 99`, 1),
		strings.Replace(savedWorkspaceExample, `"id": "editor"`, `"id": "future-panel"`, 1),
		"{damaged",
	} {
		if _, err := h.db.SQL().Exec("UPDATE workspace_layouts SET layout_json = ? WHERE user_id = ? AND context = 'room'", invalid, ana.ID); err != nil {
			t.Fatal(err)
		}
		assertDefault(read(a, "room"), "room")
		var kept string
		if err := h.db.SQL().QueryRow("SELECT layout_json FROM workspace_layouts WHERE user_id = ? AND context = 'room'", ana.ID).Scan(&kept); err != nil || kept != invalid {
			t.Fatal("a read rewrote an unreadable preference", err)
		}
	}
	room = save(a, "room", savedWorkspaceExample)
	h.call(t, a, "DELETE", base+"free", "", map[string]any{"userId": ana.ID}, 400)
	h.call(t, a, "DELETE", base+"free", "", nil, 204)
	h.call(t, a, "DELETE", base+"free", "", nil, 204)
	assertDefault(read(a, "free"), "free")
	if !reflect.DeepEqual(read(a, "room"), room) || !reflect.DeepEqual(read(b, "free"), other) {
		t.Fatal("reset cleared other preference rows")
	}
	h.call(t, a, "POST", "/api/auth/logout", "", nil, 204)
	h.call(t, a, "GET", base+"room", "", nil, 401)
}

func TestWorkspaceLayoutRejectsInvalidTreeWithoutReplacingSavedLayout(t *testing.T) {
	h := newAuthorshipAPI(t, filepath.Join(t.TempDir(), "invalid-layouts.db"))
	_, a := h.account(t, "Ana", identity.RoleStudent)
	const path = "/api/me/layouts/free"
	stored := decodeAuthorship[layoutWire](t, h.call(t, a, "PUT", path, "", json.RawMessage(savedWorkspaceExample), 200))
	replace := func(from, to string) json.RawMessage {
		return json.RawMessage(strings.Replace(savedWorkspaceExample, from, to, 1))
	}
	for _, invalid := range []struct {
		name string
		body json.RawMessage
	}{
		{"unknown panel", replace(`"id": "editor"`, `"id": "future-panel"`)},
		{"reserved split id", replace(`"id": "context-width"`, `"id": "context"`)},
		{"duplicate split id", replace(`"id": "context-width"`, `"id": "chat-width"`)},
		{"duplicate panel", replace(`"id": "board"`, `"id": "editor"`)},
		{"invalid split id", replace(`"id": "context-width"`, `"id": "bad/name"`)},
		{"invalid axis", replace(`"axis": "horizontal"`, `"axis": "diagonal"`)},
		{"invalid ratio", replace(`"ratio": 0.22`, `"ratio": 0.99`)},
		{"missing child", replace(`{"kind": "panel", "id": "context"}`, "null")},
		{"unexpected node field", replace(`"id": "context"}`, `"id": "context", "label": "x"}`)},
		{"panel with split property", replace(`"id": "context"}`, `"id": "context", "ratio": 0}`)},
		{"hides editor", replace(`["context", "diagnostics", "chat"]`, `["editor"]`)},
		{"duplicate hidden", replace(`["context", "diagnostics", "chat"]`, `["chat", "chat"]`)},
		{"missing hidden list", replace(`["context", "diagnostics", "chat"]`, "null")},
		{"invalid rail width", replace("162.5", "321")},
		{"invalid preset", replace(`"preset": "custom"`, `"preset": "other"`)},
		{"payload claiming another account", replace(`"version": 1`, `"version": 1, "userId": "other"`)},
		{"invalid version", replace(`"version": 1`, `"version": 2`)},
		{"empty payload", json.RawMessage("null")},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			h.call(t, a, "PUT", path, "", invalid.body, 400)
		})
	}
	h.call(t, a, "PUT", path, "", replace("context-width", strings.Repeat("x", 16<<10)), 413)
	got := decodeAuthorship[layoutWire](t, h.call(t, a, "GET", path, "", nil, 200))
	if !reflect.DeepEqual(got, stored) {
		t.Fatal("invalid update replaced a valid layout", got)
	}
}
