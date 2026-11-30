package xlsx

import (
	"regexp"
	"sort"
	"strings"

	"github.com/alranel/go-xlsx-template/internal/template"
	"github.com/xuri/excelize/v2"
)

var (
	rePlainIfTag  = regexp.MustCompile(`(?i)\{%\s*if\s+([^%]+?)\s*%\}`)
	rePlainForTag = regexp.MustCompile(`(?i)\{%\s*for\s+(\w+)\s+in\s+([^%]+?)\s*%\}`)
)

// TableDeps describes fields referenced on items of a {%tr for%} loop.
type TableDeps struct {
	LoopVar string   `json:"loop_var"`
	Fields  []string `json:"fields"`
}

// DepsResult is the machine-readable outcome of ListDepsFile.
type DepsResult struct {
	Scalars  []string             `json:"scalars"`
	Tables   map[string]TableDeps `json:"tables"`
	Complete bool                 `json:"complete"`
}

type depsCollector struct {
	scalars  map[string]struct{}
	tables   map[string]*tableAccum
	loopVars map[string]string // loopVar -> table name (simple ident forExpr only)
	complete bool
}

type tableAccum struct {
	loopVar string
	fields  map[string]struct{}
}

// ListDepsFile walks the workbook and reports referenced scalars and table fields.
func ListDepsFile(path string) (DepsResult, error) {
	f, err := openTemplate(path)
	if err != nil {
		return DepsResult{}, err
	}
	defer f.Close()

	c := &depsCollector{
		scalars:  make(map[string]struct{}),
		tables:   make(map[string]*tableAccum),
		loopVars: make(map[string]string),
		complete: true,
	}

	for _, sheet := range f.GetSheetList() {
		if err := collectSheetDeps(f, sheet, c); err != nil {
			return DepsResult{}, err
		}
		if template.HasSyntax(sheet) {
			collectTemplateTextDeps(sheet, c)
		}
	}

	return c.result(), nil
}

func (c *depsCollector) result() DepsResult {
	scalars := make([]string, 0, len(c.scalars))
	for s := range c.scalars {
		scalars = append(scalars, s)
	}
	sort.Strings(scalars)

	tables := make(map[string]TableDeps, len(c.tables))
	for name, t := range c.tables {
		fields := make([]string, 0, len(t.fields))
		for f := range t.fields {
			fields = append(fields, f)
		}
		sort.Strings(fields)
		tables[name] = TableDeps{LoopVar: t.loopVar, Fields: fields}
	}
	return DepsResult{
		Scalars:  scalars,
		Tables:   tables,
		Complete: c.complete,
	}
}

func (c *depsCollector) markIncomplete() {
	c.complete = false
}

func (c *depsCollector) ensureTable(name, loopVar string) *tableAccum {
	t, ok := c.tables[name]
	if !ok {
		t = &tableAccum{loopVar: loopVar, fields: make(map[string]struct{})}
		c.tables[name] = t
	}
	if t.loopVar == "" && loopVar != "" {
		t.loopVar = loopVar
	}
	return t
}

func collectSheetDeps(f *excelize.File, sheet string, c *depsCollector) error {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return err
	}

	blocks, err := findTRBlocksFromRows(sheet, rows)
	if err != nil {
		c.markIncomplete()
	} else {
		for _, b := range blocks {
			if b.kind != template.TRFor {
				if b.kind == template.TRIf {
					collectExprDeps(b.ifExpr, c)
				}
				continue
			}
			registerForLoop(b.forVar, b.forExpr, c)
		}
	}

	if err := forEachUsedCell(f, sheet, func(cell string) error {
		collectCellDeps(f, sheet, cell, c)
		return nil
	}); err != nil {
		return err
	}

	comments, err := f.GetComments(sheet)
	if err != nil {
		return err
	}
	for _, cm := range comments {
		if template.HasSyntax(cm.Text) {
			collectTemplateTextDeps(cm.Text, c)
		}
		for _, p := range cm.Paragraph {
			if template.HasSyntax(p.Text) {
				collectTemplateTextDeps(p.Text, c)
			}
		}
	}
	return nil
}

func registerForLoop(forVar, forExpr string, c *depsCollector) {
	forExpr = strings.TrimSpace(forExpr)
	if template.IsSimpleIdent(forExpr) {
		c.loopVars[forVar] = forExpr
		c.ensureTable(forExpr, forVar)
		return
	}
	c.markIncomplete()
	c.loopVars[forVar] = ""
}

func collectCellDeps(f *excelize.File, sheet, cell string, c *depsCollector) {
	val, err := f.GetCellValue(sheet, cell)
	if err != nil {
		c.markIncomplete()
		return
	}
	if raw, ok := UnwrapEscapedFormula(val); ok {
		collectTemplateTextDeps(raw, c)
		return
	}
	if runs, err := f.GetCellRichText(sheet, cell); err == nil && len(runs) > 0 {
		combined := ""
		for _, run := range runs {
			combined += run.Text
		}
		collectTemplateTextDeps(combined, c)
		return
	}
	formula, _ := f.GetCellFormula(sheet, cell)
	raw := formula
	if raw == "" {
		raw = val
	}
	if raw != "" {
		collectTemplateTextDeps(raw, c)
	}
}

func collectTemplateTextDeps(s string, c *depsCollector) {
	if !template.HasSyntax(s) {
		return
	}
	if template.IsTRMarkerCell(s) {
		m, ok := template.FindTRMarker(s)
		if !ok {
			c.markIncomplete()
			return
		}
		switch m.Kind {
		case template.TRFor:
			registerForLoop(m.ForVar, m.ForExpr, c)
		case template.TRIf:
			collectExprDeps(m.IfExpr, c)
		}
		return
	}
	template.EachVarExpression(s, func(expr string) {
		collectExprDeps(expr, c)
	})
	collectControlTagDeps(s, c)
}

func collectControlTagDeps(s string, c *depsCollector) {
	for _, m := range rePlainIfTag.FindAllStringSubmatch(s, -1) {
		if len(m) == 2 {
			collectExprDeps(m[1], c)
		}
	}
	for _, m := range rePlainForTag.FindAllStringSubmatch(s, -1) {
		if len(m) == 3 {
			registerForLoop(m[1], m[2], c)
		}
	}
}

func collectExprDeps(expr string, c *depsCollector) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return
	}
	base := template.SplitFilterBase(expr)
	if template.IsSimpleIdent(base) {
		if table, isLoop := c.loopVars[base]; isLoop {
			// Bare loop var (e.g. {{ item }}) — need whole row; cannot prune fields.
			if table != "" {
				c.ensureTable(table, base)
			}
			c.markIncomplete()
			return
		}
		c.scalars[base] = struct{}{}
		return
	}
	if obj, field, ok := template.ParseAttrAccess(base); ok {
		if table, isLoop := c.loopVars[obj]; isLoop {
			if table == "" {
				c.markIncomplete()
				return
			}
			c.ensureTable(table, obj).fields[field] = struct{}{}
			return
		}
		// parent.child at top level — treat parent as scalar table-ish; mark incomplete for pruning.
		c.scalars[obj] = struct{}{}
		c.markIncomplete()
		return
	}
	c.markIncomplete()
}
