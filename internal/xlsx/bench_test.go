package xlsx

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/xuri/excelize/v2"
)

func BenchmarkTRFor10k(b *testing.B) {
	const n = 10000
	const cols = 20
	dir := b.TempDir()
	tplPath := filepath.Join(dir, "tpl.xlsx")
	outPath := filepath.Join(dir, "out.xlsx")

	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "{%tr for item in items %}")
	for c := 0; c < cols; c++ {
		cell, _ := excelize.CoordinatesToCellName(c+1, 2)
		_ = f.SetCellValue(sheet, cell, fmt.Sprintf("{{ item.c%d }}", c))
	}
	_ = f.SetCellValue(sheet, "A3", "{%tr endfor %}")
	if err := f.SaveAs(tplPath); err != nil {
		b.Fatal(err)
	}
	_ = f.Close()

	items := make([]any, n)
	for i := 0; i < n; i++ {
		row := make(map[string]any, cols)
		for c := 0; c < cols; c++ {
			row[fmt.Sprintf("c%d", c)] = i*cols + c
		}
		items[i] = row
	}
	ctx := exec.NewContext(map[string]any{"items": items})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		if _, err := RenderFileWithResult(tplPath, outPath, ctx, DefaultRenderOptions()); err != nil {
			b.Fatal(err)
		}
		elapsed := time.Since(start)
		if elapsed > 90*time.Second {
			b.Fatalf("10k×20 render took %s (ceiling 90s)", elapsed)
		}
	}
}
