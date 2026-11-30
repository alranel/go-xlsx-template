package data

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/nikolalohinski/gonja/v2/exec"
)

// Format names for LoadContextWithFormat.
const (
	FormatJSON   = "json"
	FormatNDJSON = "ndjson"
)

// LoadContext reads a JSON object from path and builds a gonja execution context.
func LoadContext(path string) (*exec.Context, error) {
	return LoadContextWithFormat(path, FormatJSON)
}

// LoadContextWithFormat loads data using format ("json" or "ndjson").
func LoadContextWithFormat(path, format string) (*exec.Context, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", FormatJSON:
		return LoadContextFromReader(f)
	case FormatNDJSON:
		return LoadContextNDJSON(f)
	default:
		return nil, fmt.Errorf("unknown data format %q (want json or ndjson)", format)
	}
}

// LoadContextFromReader decodes a JSON object from r into a gonja context.
func LoadContextFromReader(r io.Reader) (*exec.Context, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode json: %w", err)
	}
	if raw == nil {
		return nil, fmt.Errorf("json root must be an object")
	}
	return exec.NewContext(normalizeMap(raw)), nil
}

// ndjsonHeader is the first line of an NDJSON data file.
type ndjsonHeader struct {
	Scalars map[string]any `json:"scalars"`
	Tables  []string       `json:"tables"`
}

// LoadContextNDJSON reads:
//
//	{"scalars":{...},"tables":["items",...]}
//	{"t":"items", ...row fields...}
//	...
func LoadContextNDJSON(r io.Reader) (*exec.Context, error) {
	br := bufio.NewReader(r)
	line, err := readNonEmptyLine(br)
	if err != nil {
		return nil, fmt.Errorf("ndjson header: %w", err)
	}
	var header ndjsonHeader
	if err := json.Unmarshal(line, &header); err != nil {
		return nil, fmt.Errorf("ndjson header: %w", err)
	}
	if header.Scalars == nil {
		header.Scalars = map[string]any{}
	}
	root := normalizeMap(header.Scalars)
	tables := make(map[string][]any, len(header.Tables))
	for _, name := range header.Tables {
		tables[name] = []any{}
		root[name] = tables[name]
	}

	dec := json.NewDecoder(br)
	dec.UseNumber()
	lineNo := 1
	for {
		var row map[string]any
		if err := dec.Decode(&row); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("ndjson row %d: %w", lineNo+1, err)
		}
		lineNo++
		tVal, ok := row["t"]
		if !ok {
			return nil, fmt.Errorf("ndjson row %d: missing \"t\" table name", lineNo)
		}
		tName, ok := tVal.(string)
		if !ok || tName == "" {
			return nil, fmt.Errorf("ndjson row %d: \"t\" must be a non-empty string", lineNo)
		}
		delete(row, "t")
		item := normalizeMap(row)
		if _, exists := tables[tName]; !exists {
			tables[tName] = []any{}
		}
		tables[tName] = append(tables[tName], item)
		root[tName] = tables[tName]
	}
	return exec.NewContext(root), nil
}

func readNonEmptyLine(br *bufio.Reader) ([]byte, error) {
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			// Trim trailing newline(s) but keep content.
			for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
				line = line[:len(line)-1]
			}
			if len(line) > 0 {
				return line, nil
			}
		}
		if err != nil {
			return nil, err
		}
	}
}

func normalizeMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normalizeValue(v)
	}
	return out
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return normalizeMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = normalizeValue(item)
		}
		return out
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, err := x.Float64()
		if err != nil {
			return x.String()
		}
		return f
	default:
		return v
	}
}

// ToJSONString is a test helper that round-trips values through JSON numbers.
func ToJSONString(v any) string {
	switch x := v.(type) {
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return fmt.Sprint(v)
	}
}
