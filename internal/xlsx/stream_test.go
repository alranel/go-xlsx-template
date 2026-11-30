package xlsx

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/xuri/excelize/v2"
)

func TestExpandTRForReplaceSmall(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "tpl.xlsx")
	out := filepath.Join(dir, "out.xlsx")

	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "Header")
	_ = f.SetCellValue(sheet, "A2", "{%tr for item in items %}")
	_ = f.SetCellValue(sheet, "A3", "{{ item.name }}")
	_ = f.SetCellValue(sheet, "B3", "{{ item.qty }}")
	_ = f.SetCellValue(sheet, "A4", "{%tr endfor %}")
	if err := f.SaveAs(tpl); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	items := make([]any, 5)
	for i := 0; i < 5; i++ {
		items[i] = map[string]any{"name": fmt.Sprintf("n%d", i), "qty": i}
	}
	ctx := exec.NewContext(map[string]any{"items": items})
	if err := RenderFile(tpl, out, ctx); err != nil {
		t.Fatal(err)
	}
	h, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	v, _ := h.GetCellValue(sheet, "A1")
	if v != "Header" {
		t.Fatalf("A1=%q", v)
	}
	v, _ = h.GetCellValue(sheet, "A2")
	if v != "n0" {
		t.Fatalf("A2=%q want n0", v)
	}
	v, _ = h.GetCellValue(sheet, "A6")
	if v != "n4" {
		t.Fatalf("A6=%q want n4", v)
	}
}

func TestExpandTRForStreamLarge(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "tpl.xlsx")
	out := filepath.Join(dir, "out.xlsx")

	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "H")
	_ = f.SetCellValue(sheet, "A2", "{%tr for item in items %}")
	_ = f.SetCellValue(sheet, "A3", "{{ item.n }}")
	_ = f.SetCellValue(sheet, "A4", "{%tr endfor %}")
	if err := f.SaveAs(tpl); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	const n = 2500 // above streamReplaceMinItems
	items := make([]any, n)
	for i := 0; i < n; i++ {
		items[i] = map[string]any{"n": i}
	}
	ctx := exec.NewContext(map[string]any{"items": items})
	if err := RenderFile(tpl, out, ctx); err != nil {
		t.Fatal(err)
	}
	h, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	v, _ := h.GetCellValue(sheet, "A1")
	if v != "H" {
		t.Fatalf("header A1=%q", v)
	}
	v, _ = h.GetCellValue(sheet, "A2")
	if v != "0" {
		t.Fatalf("first data A2=%q", v)
	}
	last, _ := excelize.CoordinatesToCellName(1, 1+n)
	v, _ = h.GetCellValue(sheet, last)
	if v != fmt.Sprintf("%d", n-1) {
		t.Fatalf("last %s=%q", last, v)
	}
}

func TestContentBelowStillWorks(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "tpl.xlsx")
	out := filepath.Join(dir, "out.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "{%tr for item in items %}")
	_ = f.SetCellValue(sheet, "A2", "{{ item.n }}")
	_ = f.SetCellValue(sheet, "A3", "{%tr endfor %}")
	_ = f.SetCellValue(sheet, "A4", "FOOTER")
	if err := f.SaveAs(tpl); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	ctx := exec.NewContext(map[string]any{
		"items": []any{
			map[string]any{"n": "a"},
			map[string]any{"n": "b"},
		},
	})
	if err := RenderFile(tpl, out, ctx); err != nil {
		t.Fatal(err)
	}
	h, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	v, _ := h.GetCellValue(sheet, "A1")
	if v != "a" {
		t.Fatalf("A1=%q", v)
	}
	v, _ = h.GetCellValue(sheet, "A3")
	if v != "FOOTER" {
		t.Fatalf("footer A3=%q", v)
	}
}
