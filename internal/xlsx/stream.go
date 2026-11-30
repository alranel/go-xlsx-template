package xlsx

import (
	"fmt"

	"github.com/alranel/go-xlsx-template/internal/render"
	"github.com/alranel/go-xlsx-template/internal/template"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/xuri/excelize/v2"
)

// streamReplaceMinItems: use StreamWriter rebuild instead of applySnapshots
// when the replace-path loop is at least this large.
const streamReplaceMinItems = 2000

func expandTRForStream(f *excelize.File, sheet string, r *template.Renderer, ctx *exec.Context, rep *render.Report, b trBlock, skipRows map[int]struct{}, items []any) error {
	bodyStart := b.startRow + 1
	bodyEnd := b.endRow - 1
	loc := render.Location{Sheet: sheet, Row: b.startRow}

	headerRows, err := snapshotRowBlock(f, sheet, 1, b.startRow-1)
	if err != nil {
		return err
	}
	if err := renderSnapshots(f, sheet, headerRows, r, ctx, rep); err != nil {
		return err
	}

	templateRows, err := snapshotRowBlock(f, sheet, bodyStart, bodyEnd)
	if err != nil {
		return err
	}

	maxCol := maxColInSnapshots(headerRows)
	if m := maxColInSnapshots(templateRows); m > maxCol {
		maxCol = m
	}
	if maxCol < 1 {
		maxCol = 1
	}

	headerMerges, err := headerMergeRanges(f, sheet, b.startRow-1)
	if err != nil {
		return err
	}

	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return fmt.Errorf("stream writer: %w", err)
	}

	for _, hm := range headerMerges {
		_ = sw.MergeCell(hm[0], hm[1])
	}

	outRow := 1
	for _, row := range headerRows {
		cell, err := excelize.CoordinatesToCellName(1, outRow)
		if err != nil {
			return err
		}
		if err := sw.SetRow(cell, rowToStreamValues(row, maxCol)); err != nil {
			return err
		}
		outRow++
	}

	firstDataRow := outRow
	for _, item := range items {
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
		for _, row := range rows {
			cell, err := excelize.CoordinatesToCellName(1, outRow)
			if err != nil {
				return err
			}
			if err := sw.SetRow(cell, rowToStreamValues(row, maxCol)); err != nil {
				return err
			}
			outRow++
		}
	}

	if err := sw.Flush(); err != nil {
		return fmt.Errorf("stream flush: %w", err)
	}

	if outRow > firstDataRow {
		markSkipRows(skipRows, firstDataRow, outRow-1)
	}
	if firstDataRow > 1 {
		markSkipRows(skipRows, 1, firstDataRow-1)
	}
	return nil
}

func maxColInSnapshots(rows []rowSnapshot) int {
	max := 0
	for _, row := range rows {
		for _, c := range row.cells {
			col, _, err := excelize.CellNameToCoordinates(c.ref)
			if err != nil {
				continue
			}
			if col > max {
				max = col
			}
		}
	}
	return max
}

func rowToStreamValues(row rowSnapshot, maxCol int) []interface{} {
	out := make([]interface{}, maxCol)
	for _, c := range row.cells {
		col, _, err := excelize.CellNameToCoordinates(c.ref)
		if err != nil || col < 1 || col > maxCol {
			continue
		}
		if len(c.rich) > 0 {
			out[col-1] = c.rich
			continue
		}
		cell := excelize.Cell{StyleID: c.styleID}
		if c.formula != "" {
			cell.Formula = c.formula
		} else if !isEmptyScalar(c.value) {
			cell.Value = c.value
		}
		out[col-1] = cell
	}
	return out
}

func headerMergeRanges(f *excelize.File, sheet string, lastHeaderRow int) ([][2]string, error) {
	if lastHeaderRow < 1 {
		return nil, nil
	}
	merges, err := f.GetMergeCells(sheet)
	if err != nil {
		return nil, err
	}
	var out [][2]string
	for _, m := range merges {
		_, startRow, err := excelize.CellNameToCoordinates(m.GetStartAxis())
		if err != nil {
			continue
		}
		_, endRow, err := excelize.CellNameToCoordinates(m.GetEndAxis())
		if err != nil {
			continue
		}
		if startRow >= 1 && endRow <= lastHeaderRow {
			out = append(out, [2]string{m.GetStartAxis(), m.GetEndAxis()})
		}
	}
	return out, nil
}
