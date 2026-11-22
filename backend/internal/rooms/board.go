package rooms

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"unicode/utf8"
)

const (
	MaxBoardBytes   = 256 << 10
	maxBoardShapes  = 128
	maxDrawingItems = 4096
	maxBoardID      = 1<<53 - 1
)

var (
	ErrBoardInvalid  = errors.New("invalid board change")
	ErrBoardConflict = errors.New("board changed")
	ErrBoardLimit    = errors.New("board limit exceeded")
)

type BoardPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type BoardErasure struct {
	From   BoardPoint `json:"from"`
	To     BoardPoint `json:"to"`
	Radius float64    `json:"radius"`
}

type Drawing struct {
	ID       uint64         `json:"id"`
	Tool     string         `json:"tool"`
	Points   []BoardPoint   `json:"points"`
	Color    string         `json:"color,omitempty"`
	Text     string         `json:"text,omitempty"`
	Erasures []BoardErasure `json:"erasures,omitempty"`
}

type BoardShape struct {
	Drawing
	Revision uint64 `json:"revision"`
}

type Board struct {
	Revision uint64       `json:"revision"`
	Shapes   []BoardShape `json:"shapes"`
}

type BoardChange struct {
	ID       uint64   `json:"id"`
	Revision *uint64  `json:"revision"`
	Drawing  *Drawing `json:"drawing"`
}

type BoardPatch struct {
	Changes       []BoardChange `json:"changes"`
	ClearRevision *uint64       `json:"clearRevision"`
}

func (m *Manager) GetBoard(id, token string, revision *uint64) (Board, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.authorizedLocked(id, token)
	if err != nil {
		return Board{}, false, err
	}
	if revision != nil && r.board.Revision == *revision {
		return Board{}, false, nil
	}
	return copyBoard(r.board), true, nil
}

// Edits to distinct drawings merge. A patch that would overwrite a newer
// version of the same drawing is rejected as a whole.
func (m *Manager) PatchBoard(id, token string, patch BoardPatch) (Board, error) {
	if err := validateBoardPatch(patch); err != nil {
		return Board{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.authorizedLocked(id, token)
	if err != nil {
		return Board{}, err
	}
	next := Board{Revision: r.board.Revision + 1, Shapes: []BoardShape{}}
	if patch.ClearRevision != nil {
		if *patch.ClearRevision != r.board.Revision {
			return Board{}, ErrBoardConflict
		}
	} else {
		next.Shapes = append(next.Shapes, r.board.Shapes...)
		for _, change := range patch.Changes {
			index := slices.IndexFunc(next.Shapes, func(shape BoardShape) bool { return shape.ID == change.ID })
			if index < 0 {
				if *change.Revision != 0 || change.Drawing == nil {
					return Board{}, ErrBoardConflict
				}
				next.Shapes = append(next.Shapes, BoardShape{copyDrawing(*change.Drawing), next.Revision})
				continue
			}
			if *change.Revision != next.Shapes[index].Revision {
				return Board{}, ErrBoardConflict
			}
			if change.Drawing == nil {
				next.Shapes = slices.Delete(next.Shapes, index, index+1)
			} else {
				next.Shapes[index] = BoardShape{copyDrawing(*change.Drawing), next.Revision}
			}
		}
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return Board{}, err
	}
	if len(next.Shapes) > maxBoardShapes || len(encoded) > MaxBoardBytes {
		return Board{}, ErrBoardLimit
	}
	r.board = next
	r.doc.boardChanged(next.Revision)
	return copyBoard(next), nil
}

func validateBoardPatch(patch BoardPatch) error {
	if len(patch.Changes) > maxBoardShapes {
		return ErrBoardLimit
	}
	if (patch.ClearRevision == nil) == (len(patch.Changes) == 0) {
		return ErrBoardInvalid
	}
	seen := make(map[uint64]bool, len(patch.Changes))
	for _, change := range patch.Changes {
		if change.ID == 0 || change.ID > maxBoardID || change.Revision == nil || seen[change.ID] {
			return ErrBoardInvalid
		}
		seen[change.ID] = true
		if change.Drawing == nil {
			if *change.Revision == 0 {
				return ErrBoardInvalid
			}
			continue
		}
		if change.Drawing.ID != change.ID || !validDrawing(*change.Drawing) {
			return ErrBoardInvalid
		}
	}
	return nil
}

func validDrawing(d Drawing) bool {
	switch d.Tool {
	case "text":
		if len(d.Points) != 1 || d.Text == "" || len(d.Text) > 4000 || !utf8.ValidString(d.Text) {
			return false
		}
	case "pencil":
		if len(d.Points) < 2 || d.Text != "" {
			return false
		}
	case "arrow", "rectangle", "ellipse", "triangle", "diamond", "line":
		if len(d.Points) != 2 || d.Text != "" {
			return false
		}
	default:
		return false
	}
	if len(d.Points)+len(d.Erasures) > maxDrawingItems || !validBoardColor(d.Color) {
		return false
	}
	for _, p := range d.Points {
		if !validBoardPoint(p) {
			return false
		}
	}
	for _, e := range d.Erasures {
		if !validBoardPoint(e.From) || !validBoardPoint(e.To) || !(e.Radius > 0 && e.Radius <= 256) {
			return false
		}
	}
	return true
}

func validBoardPoint(p BoardPoint) bool {
	return math.Abs(p.X) <= 1e6 && math.Abs(p.Y) <= 1e6
}

func validBoardColor(color string) bool {
	if color == "" {
		return true
	}
	if len(color) != 7 || color[0] != '#' {
		return false
	}
	for _, c := range color[1:] {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return false
		}
	}
	return true
}

func copyDrawing(drawing Drawing) Drawing {
	drawing.Points = slices.Clone(drawing.Points)
	drawing.Erasures = slices.Clone(drawing.Erasures)
	return drawing
}

func copyBoard(board Board) Board {
	board.Shapes = append([]BoardShape{}, board.Shapes...)
	for index := range board.Shapes {
		board.Shapes[index].Drawing = copyDrawing(board.Shapes[index].Drawing)
	}
	return board
}
