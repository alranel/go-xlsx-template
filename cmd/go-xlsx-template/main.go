package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/alranel/go-xlsx-template/internal/data"
	"github.com/alranel/go-xlsx-template/internal/render"
	"github.com/alranel/go-xlsx-template/internal/xlsx"
)

func main() {
	templatePath := flag.String("template", "", "path to the .xlsx template file")
	dataPath := flag.String("data", "", "path to the JSON/NDJSON data file")
	outputPath := flag.String("output", "", "path for the rendered .xlsx output")
	reportPath := flag.String("report", "", "write issues as JSON to this path (render mode) or override validation JSON destination")
	dataFormat := flag.String("data-format", data.FormatJSON, "data file format: json (default) or ndjson")
	strict := flag.Bool("strict", false, "exit with error if any recoverable issue was recorded (output is not written)")
	validate := flag.Bool("validate", false, "validate template syntax only (-template required; no -data or -output)")
	listDeps := flag.Bool("list-deps", false, "list referenced scalars/table fields as JSON (-template required)")
	listTags := flag.Bool("list-tags", false, "list raw {{ }}/{% %} tag inner texts as JSON (-template required)")
	flag.Parse()

	if *listTags {
		runListTags(*templatePath, *dataPath, *outputPath, *reportPath)
		return
	}

	if *listDeps {
		runListDeps(*templatePath, *dataPath, *outputPath, *reportPath)
		return
	}

	if *validate {
		runValidate(*templatePath, *dataPath, *outputPath, *reportPath)
		return
	}

	if *templatePath == "" || *dataPath == "" || *outputPath == "" {
		fmt.Fprintln(os.Stderr, "usage: go-xlsx-template -template <file.xlsx> -data <file.json> -output <file.xlsx>")
		fmt.Fprintln(os.Stderr, "       go-xlsx-template -validate -template <file.xlsx>")
		fmt.Fprintln(os.Stderr, "       go-xlsx-template -list-deps -template <file.xlsx>")
		fmt.Fprintln(os.Stderr, "       go-xlsx-template -list-tags -template <file.xlsx>")
		flag.PrintDefaults()
		os.Exit(2)
	}

	ctx, err := data.LoadContextWithFormat(*dataPath, *dataFormat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load data: %v\n", err)
		os.Exit(1)
	}

	opts := xlsx.RenderOptions{Strict: *strict}
	res, err := xlsx.RenderFileWithResult(*templatePath, *outputPath, ctx, opts)
	if err != nil {
		writeRenderReport(*reportPath, res.Issues)
		if summary := render.SummaryFrom(res.Issues); summary != "" {
			fmt.Fprint(os.Stderr, summary)
		}
		fmt.Fprintf(os.Stderr, "render: %v\n", err)
		os.Exit(1)
	}

	writeRenderReport(*reportPath, res.Issues)
	if summary := render.SummaryFrom(res.Issues); summary != "" {
		fmt.Fprint(os.Stderr, summary)
	}
}

func runListTags(templatePath, dataPath, outputPath, reportPath string) {
	if templatePath == "" {
		fmt.Fprintln(os.Stderr, "usage: go-xlsx-template -list-tags -template <file.xlsx>")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if dataPath != "" || outputPath != "" {
		fmt.Fprintln(os.Stderr, "list-tags mode: -data and -output are not used")
		os.Exit(2)
	}

	res, err := xlsx.ListTagsFile(templatePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list-tags: %v\n", err)
		os.Exit(1)
	}

	out := os.Stdout
	if reportPath != "" {
		f, err := os.Create(reportPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "report: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		out = f
	}

	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(1)
	}
}

func runListDeps(templatePath, dataPath, outputPath, reportPath string) {
	if templatePath == "" {
		fmt.Fprintln(os.Stderr, "usage: go-xlsx-template -list-deps -template <file.xlsx>")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if dataPath != "" || outputPath != "" {
		fmt.Fprintln(os.Stderr, "list-deps mode: -data and -output are not used")
		os.Exit(2)
	}

	res, err := xlsx.ListDepsFile(templatePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list-deps: %v\n", err)
		os.Exit(1)
	}

	out := os.Stdout
	if reportPath != "" {
		f, err := os.Create(reportPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "report: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		out = f
	}

	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(1)
	}
}

func runValidate(templatePath, dataPath, outputPath, reportPath string) {
	if templatePath == "" {
		fmt.Fprintln(os.Stderr, "usage: go-xlsx-template -validate -template <file.xlsx>")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if dataPath != "" || outputPath != "" {
		fmt.Fprintln(os.Stderr, "validate mode: -data and -output are not used")
		os.Exit(2)
	}

	res, err := xlsx.ValidateFile(templatePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "validate: %v\n", err)
		os.Exit(1)
	}

	out := os.Stdout
	if reportPath != "" {
		f, err := os.Create(reportPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "report: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		out = f
	}

	if err := json.NewEncoder(out).Encode(res); err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(1)
	}
	if reportPath != "" {
		if !res.Valid {
			fmt.Fprintf(os.Stderr, "invalid: %d issue(s), see %s\n", res.IssueCount, reportPath)
		}
	}

	if !res.Valid {
		os.Exit(1)
	}
}

func writeRenderReport(path string, issues []render.Issue) {
	if path == "" {
		return
	}
	payload := struct {
		IssueCount int            `json:"issue_count"`
		Issues     []render.Issue `json:"issues"`
	}{
		IssueCount: len(issues),
		Issues:     issues,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(1)
	}
}
