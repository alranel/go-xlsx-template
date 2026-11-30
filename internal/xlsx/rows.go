package xlsx

import (
	"fmt"
	"sort"
	"strings"

	"github.com/alranel/go-xlsx-template/internal/render"
	"github.com/alranel/go-xlsx-template/internal/template"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/xuri/excelize/v2"
)

type trBlock struct {
	kind     template.TRMarkerKind
	startRow int
	endRow   int
	forVar   string
	forExpr  string
	ifExpr   string
}

func expandTRBlocks(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, skipRows map[int]struct{}) error {
	for {
		blocks, err := findTRBlocks(f, sheet)
		if err != nil {
			return err
		}
		if len(blocks) == 0 {
			return nil
		}
		// Process outermost block first (lowest start row).
		b := blocks[0]
		if err := processTRBlock(f, sheet, r, ctx, rep, b, skipRows); err != nil {
			return err
		}
	}
}

func findTRBlocks(f *excelize.File, sheet string) ([]trBlock, error) {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	return findTRBlocksFromRows(sheet, rows)
}

func findTRBlocksFromRows(sheet string, rows [][]string) ([]trBlock, error) {
	maxRow := len(rows)
	type frame struct {
		kind    template.TRMarkerKind
		row     int
		forVar  string
		forExpr string
		ifExpr  string
	}
	var stack []frame
	var blocks []trBlock

	for row := 1; row <= maxRow; row++ {
		text := rowTextFromRows(rows, row)
		marker, ok := template.FindTRMarker(text)
		if !ok {
			continue
		}
		marker.Row = row
		switch marker.Kind {
		case template.TRFor:
			stack = append(stack, frame{
				kind:    template.TRFor,
				row:     row,
				forVar:  marker.ForVar,
				forExpr: marker.ForExpr,
			})
		case template.TRIf:
			stack = append(stack, frame{
				kind:   template.TRIf,
				row:    row,
				ifExpr: marker.IfExpr,
			})
		case template.TREndFor:
			if len(stack) == 0 || stack[len(stack)-1].kind != template.TRFor {
				return nil, fmt.Errorf("sheet %q row %d: unexpected {%%tr endfor %%}", sheet, row)
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			blocks = append(blocks, trBlock{
				kind:     template.TRFor,
				startRow: top.row,
				endRow:   row,
				forVar:   top.forVar,
				forExpr:  top.forExpr,
			})
		case template.TREndIf:
			if len(stack) == 0 || stack[len(stack)-1].kind != template.TRIf {
				return nil, fmt.Errorf("sheet %q row %d: unexpected {%%tr endif %%}", sheet, row)
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			blocks = append(blocks, trBlock{
				kind:     template.TRIf,
				startRow: top.row,
				endRow:   row,
				ifExpr:   top.ifExpr,
			})
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("sheet %q: unclosed {%%tr %%} block starting at row %d", sheet, stack[0].row)
	}
	sort.Slice(blocks, func(i, j int) bool {
		return blocks[i].startRow < blocks[j].startRow
	})
	return blocks, nil
}

func processTRBlock(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, b trBlock, skipRows map[int]struct{}) error {
	switch b.kind {
	case template.TRFor:
		return expandTRFor(f, sheet, r, ctx, rep, b, skipRows)
	case template.TRIf:
		return expandTRIf(f, sheet, r, ctx, rep, b)
	default:
		return nil
	}
}

func expandTRFor(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, b trBlock, skipRows map[int]struct{}) error {
	below, err := hasContentBelow(f, sheet, b.endRow)
	if err != nil {
		return err
	}
	if below {
		return expandTRForIncremental(f, sheet, r, ctx, rep, b, skipRows)
	}
	return expandTRForReplace(f, sheet, r, ctx, rep, b, skipRows)
}

func expandTRForReplace(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, b trBlock, skipRows map[int]struct{}) error {
	loc := render.Location{Sheet: sheet, Row: b.startRow}
	items, ok := r.EvalIterableLenient(b.forExpr, loc, ctx, rep)
	if !ok {
		return nil
	}
	bodyStart := b.startRow + 1
	bodyEnd := b.endRow - 1

	if len(items) == 0 {
		return removeRows(f, sheet, b.startRow, b.endRow)
	}

	if len(items) >= streamReplaceMinItems {
		return expandTRForStream(f, sheet, r, ctx, rep, b, skipRows, items)
	}

	templateRows, err := snapshotRowBlock(f, sheet, bodyStart, bodyEnd)
	if err != nil {
		return err
	}

	rendered := make([][]rowSnapshot, len(items))
	for i, item := range items {
		child := ctx.Inherit()
		child.Set(b.forVar, item)
		rows, err := cloneSnapshots(templateRows)
		if err != nil {
			return err
		}
		rows, err = expandTRSnapshots(rows, f, sheet, r, child, rep, loc)
		if err != nil {
			return err
		}
		if err := renderSnapshots(f, sheet, rows, r, child, rep); err != nil {
			return err
		}
		rendered[i] = rows
	}

	if err := removeRows(f, sheet, b.startRow, b.endRow); err != nil {
		return err
	}

	dst := b.startRow
	for _, block := range rendered {
		if err := applySnapshots(f, sheet, dst, block); err != nil {
			return err
		}
		markSkipRows(skipRows, dst, dst+len(block)-1)
		dst += len(block)
	}
	return nil
}

func expandTRForIncremental(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, b trBlock, skipRows map[int]struct{}) error {
	loc := render.Location{Sheet: sheet, Row: b.startRow}
	items, ok := r.EvalIterableLenient(b.forExpr, loc, ctx, rep)
	if !ok {
		return nil
	}
	bodyStart := b.startRow + 1
	bodyEnd := b.endRow - 1
	height := bodyEnd - bodyStart + 1

	if len(items) == 0 {
		return removeRows(f, sheet, b.startRow, b.endRow)
	}

	templateRows, err := snapshotRowBlock(f, sheet, bodyStart, bodyEnd)
	if err != nil {
		return err
	}

	applyItem := func(item any, dstStart int) error {
		child := ctx.Inherit()
		child.Set(b.forVar, item)
		rows, err := cloneSnapshots(templateRows)
		if err != nil {
			return err
		}
		rows, err = expandTRSnapshots(rows, f, sheet, r, child, rep, loc)
		if err != nil {
			return err
		}
		if err := renderSnapshots(f, sheet, rows, r, child, rep); err != nil {
			return err
		}
		return applySnapshots(f, sheet, dstStart, rows)
	}

	extraRows := (len(items) - 1) * height
	if extraRows > 0 {
		if err := f.InsertRows(sheet, bodyEnd, extraRows); err != nil {
			return err
		}
		if err := shiftComments(f, sheet, bodyEnd, extraRows); err != nil {
			return err
		}
	}

	for i, item := range items {
		dst := bodyStart + i*height
		if err := applyItem(item, dst); err != nil {
			return err
		}
		markSkipRows(skipRows, dst, dst+height-1)
	}

	// After InsertRows(extra) at bodyEnd, endfor sits at b.endRow+(n-1)*height
	// and the for marker remains at b.startRow. Remove by index — never rescan
	// the expanded sheet (O(n^2) GetRows / GetCellValue).
	endMarkerRow := b.endRow + (len(items)-1)*height
	if err := removeSingleRow(f, sheet, endMarkerRow); err != nil {
		return err
	}
	return removeSingleRow(f, sheet, b.startRow)
}

func markSkipRows(skipRows map[int]struct{}, start, end int) {
	if skipRows == nil || end < start {
		return
	}
	for row := start; row <= end; row++ {
		skipRows[row] = struct{}{}
	}
}

func hasContentBelow(f *excelize.File, sheet string, afterRow int) (bool, error) {
	maxRow, err := sheetMaxRow(f, sheet)
	if err != nil {
		return false, err
	}
	return afterRow < maxRow, nil
}

func expandTRIf(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, b trBlock) error {
	loc := render.Location{Sheet: sheet, Row: b.startRow}
	ok, evaluated := r.EvalConditionLenient(b.ifExpr, loc, ctx, rep)
	if !evaluated {
		return fmt.Errorf("sheet %q row %d: cannot evaluate {%%tr if %%} condition %q", sheet, b.startRow, b.ifExpr)
	}
	if !ok {
		return removeRows(f, sheet, b.startRow, b.endRow)
	}
	if err := removeSingleRow(f, sheet, b.endRow); err != nil {
		return err
	}
	return removeSingleRow(f, sheet, b.startRow)
}

func removeRows(f *excelize.File, sheet string, startRow, endRow int) error {
	for row := endRow; row >= startRow; row-- {
		if err := removeSingleRow(f, sheet, row); err != nil {
			return err
		}
	}
	return nil
}

func removeSingleRow(f *excelize.File, sheet string, row int) error {
	if err := shiftComments(f, sheet, row, -1); err != nil {
		return err
	}
	return f.RemoveRow(sheet, row)
}

// rowTextFromRows builds concatenated non-empty cell text for a 1-based row.
// {%tr %} markers are stored as cell values; avoid per-row GetCols/GetCellFormula
// which can make excelize pathologically slow on some workbooks.
func rowTextFromRows(rows [][]string, row int) string {
	if row < 1 || row > len(rows) {
		return ""
	}
	r := rows[row-1]
	parts := make([]string, 0, len(r))
	for _, v := range r {
		if v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " ")
}

func sheetMaxRow(f *excelize.File, sheet string) (int, error) {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return len(rows), nil
}
