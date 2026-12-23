package view

import (
	"strings"
	"testing"
	"unicode/utf8"
)

type longCellTextSource struct {
	text string
}

func (s longCellTextSource) RowCount() int           { return 1 }
func (s longCellTextSource) RowID(int) string        { return "1" }
func (s longCellTextSource) Cell(_, _ int) TableCell { return TableCell{Text: s.text} }

func TestResizableTableColumnRevealsMoreTextAsWidthGrows(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 700, 180)
	const code = "8a9e9bc0862835cd6862a126f80eba0cHB1"
	table := NewTableView(ctx).
		SetDataSource(longCellTextSource{text: code}).
		SetColumns([]TableColumn{{ID: "code", Title: "Book code", Width: 96, MinWidth: 82, Resizable: true}})
	root.SetContent(table)
	host := &ViewHost{root: root}

	drawnAt := func(width float32) string {
		table.columns[0].Width = width
		table.View.RequestLayout()
		table.View.Invalidate()
		canvas.calls = nil
		host.Paint(canvas)
		for _, call := range canvas.calls {
			if call.op == "text" && strings.HasPrefix(call.text, "8a9e") {
				return call.text
			}
		}
		return ""
	}

	var visible []int
	fullWidth := float32(0)
	for _, width := range []float32{96, 120, 150, 190, 230, 270, 320, 560} {
		text := drawnAt(width)
		if text == "" {
			t.Fatalf("width %.0f: code text was not drawn", width)
		}
		visible = append(visible, utf8.RuneCountInString(strings.TrimSuffix(text, "…")))
		if text == code {
			if fullWidth == 0 {
				fullWidth = width
			}
		} else if !strings.HasSuffix(text, "…") || len(text) >= len(code) {
			t.Fatalf("width %.0f: narrow cell should be ellipsized, got %q", width, text)
		}
	}
	for i := 1; i < len(visible); i++ {
		if visible[i] < visible[i-1] {
			t.Fatalf("visible characters shrank as the column widened: %v", visible)
		}
	}
	if visible[0] >= visible[len(visible)-1] || fullWidth == 0 || fullWidth == 560 {
		t.Fatalf("widening did not reveal more characters: %v", visible)
	}
	if got := drawnAt(560); got != code {
		t.Fatalf("wide column did not reveal the complete code: got %q want %q", got, code)
	}
}
