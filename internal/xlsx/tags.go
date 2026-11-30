package xlsx

import (
	"regexp"
	"sort"
	"strings"

	"github.com/alranel/go-xlsx-template/internal/template"
	"github.com/xuri/excelize/v2"
)

var (
	reTagVar = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)
	reTagPct = regexp.MustCompile(`\{%\s*([^%]+?)\s*%\}`)
)

// TagsResult is the machine-readable outcome of ListTagsFile.
type TagsResult struct {
	Tags []string `json:"tags"`
}

// ListTagsFile walks the workbook and returns raw inner texts of {{ }} and {% %} tags.
// No semantic parsing — callers match configured variable names against these strings.
func ListTagsFile(path string) (TagsResult, error) {
	f, err := openTemplate(path)
	if err != nil {
		return TagsResult{}, err
	}
	defer f.Close()

	seen := make(map[string]struct{})
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		seen[s] = struct{}{}
	}
	collect := func(s string) {
		if !template.HasSyntax(s) {
			return
		}
		for _, m := range reTagVar.FindAllStringSubmatch(s, -1) {
			if len(m) == 2 {
				add(m[1])
			}
		}
		for _, m := range reTagPct.FindAllStringSubmatch(s, -1) {
			if len(m) == 2 {
				add(m[1])
			}
		}
	}

	for _, sheet := range f.GetSheetList() {
		collect(sheet)
		if err := forEachUsedCell(f, sheet, func(cell string) error {
			collectCellTags(f, sheet, cell, collect)
			return nil
		}); err != nil {
			return TagsResult{}, err
		}
		comments, err := f.GetComments(sheet)
		if err != nil {
			return TagsResult{}, err
		}
		for _, cm := range comments {
			collect(cm.Text)
			for _, p := range cm.Paragraph {
				collect(p.Text)
			}
		}
	}

	tags := make([]string, 0, len(seen))
	for t := range seen {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	return TagsResult{Tags: tags}, nil
}

func collectCellTags(f *excelize.File, sheet, cell string, collect func(string)) {
	val, err := f.GetCellValue(sheet, cell)
	if err != nil {
		return
	}
	if raw, ok := UnwrapEscapedFormula(val); ok {
		collect(raw)
		return
	}
	if runs, err := f.GetCellRichText(sheet, cell); err == nil && len(runs) > 0 {
		combined := ""
		for _, run := range runs {
			combined += run.Text
		}
		collect(combined)
		return
	}
	formula, _ := f.GetCellFormula(sheet, cell)
	raw := formula
	if raw == "" {
		raw = val
	}
	if raw != "" {
		collect(raw)
	}
}
