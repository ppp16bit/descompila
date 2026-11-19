// Package layouts validates and stores preferences for the workspace. Its tree
// mirrors the frontend's desktop layout before visibility and viewport projection.
package layouts

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"unicode/utf8"
)

const (
	Version  = 1
	MaxBytes = 16 << 10
)

var (
	ErrInvalid = errors.New("invalid workspace layout")
	ErrVersion = errors.New("unsupported workspace layout version")
	ErrContext = errors.New("unknown workspace context")
)

type Context string

const (
	Free      Context = "free"
	Challenge Context = "challenge"
	Room      Context = "room"
)

func (c Context) Valid() bool {
	return c == Free || c == Challenge || c == Room
}

var panelIDs = [...]string{"context", "editor", "console", "tests", "diagnostics", "board", "chat"}

type Node struct {
	Kind   string   `json:"kind"`
	ID     string   `json:"id"`
	Axis   *string  `json:"axis,omitempty"`
	Ratio  *float64 `json:"ratio,omitempty"`
	First  *Node    `json:"first,omitempty"`
	Second *Node    `json:"second,omitempty"`
}

type Layout struct {
	Version      int      `json:"version"`
	Preset       string   `json:"preset"`
	Tree         *Node    `json:"tree"`
	HiddenPanels []string `json:"hiddenPanels"`
	RailWidth    float64  `json:"railWidth"`
}

func Decode(data []byte) (Layout, error) {
	if len(data) > MaxBytes || !utf8.Valid(data) {
		return Layout{}, ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var value *Layout
	if err := decoder.Decode(&value); err != nil || value == nil {
		return Layout{}, ErrInvalid
	}
	var extra json.RawMessage
	if decoder.Decode(&extra) != io.EOF {
		return Layout{}, ErrInvalid
	}
	if err := value.Validate(); err != nil {
		return Layout{}, err
	}
	return *value, nil
}

func (value Layout) Validate() error {
	if value.Version != Version {
		return ErrVersion
	}
	switch value.Preset {
	case "default", "focus", "challenge", "tests", "room", "custom":
	default:
		return ErrInvalid
	}
	if !inRange(value.RailWidth, 56, 320) || value.HiddenPanels == nil || len(value.HiddenPanels) >= len(panelIDs) {
		return ErrInvalid
	}
	hidden := make(map[string]bool, len(value.HiddenPanels))
	for _, id := range value.HiddenPanels {
		if id == "editor" || !knownPanel(id) || hidden[id] {
			return ErrInvalid
		}
		hidden[id] = true
	}

	seen := make(map[string]bool, 2*len(panelIDs)-1)
	leaves, ok := validateNode(value.Tree, 0, seen)
	if !ok || leaves != len(panelIDs) {
		return ErrInvalid
	}
	return nil
}

func validateNode(node *Node, depth int, seen map[string]bool) (int, bool) {
	// A full binary tree with seven distinct panels has at most six splits
	// and six edges on any path from the root to a leaf.
	if node == nil || depth >= len(panelIDs) || !validNodeID(node.ID) || seen[node.ID] {
		return 0, false
	}
	seen[node.ID] = true
	switch node.Kind {
	case "panel":
		return 1, knownPanel(node.ID) && node.Axis == nil && node.Ratio == nil && node.First == nil && node.Second == nil
	case "split":
		if knownPanel(node.ID) || node.Axis == nil || (*node.Axis != "horizontal" && *node.Axis != "vertical") ||
			node.Ratio == nil || !inRange(*node.Ratio, .1, .9) {
			return 0, false
		}
		first, ok := validateNode(node.First, depth+1, seen)
		if !ok {
			return 0, false
		}
		second, ok := validateNode(node.Second, depth+1, seen)
		return first + second, ok && first+second <= len(panelIDs)
	default:
		return 0, false
	}
}

func knownPanel(id string) bool {
	for _, known := range panelIDs {
		if id == known {
			return true
		}
	}
	return false
}

func validNodeID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func inRange(value, min, max float64) bool {
	return !math.IsNaN(value) && value >= min && value <= max
}
