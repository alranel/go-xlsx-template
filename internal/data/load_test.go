package data

import (
	"strings"
	"testing"
)

func TestLoadContextNDJSON(t *testing.T) {
	raw := strings.Join([]string{
		`{"scalars":{"title":"Hi"},"tables":["items"]}`,
		`{"t":"items","name":"Apples","qty":3}`,
		`{"t":"items","name":"Pears","qty":5}`,
	}, "\n")
	ctx, err := LoadContextNDJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	title, ok := ctx.Get("title")
	if !ok || title != "Hi" {
		t.Fatalf("title=%v ok=%v", title, ok)
	}
	items, ok := ctx.Get("items")
	if !ok {
		t.Fatal("missing items")
	}
	arr, ok := items.([]any)
	if !ok || len(arr) != 2 {
		t.Fatalf("items=%T %#v", items, items)
	}
	row0, ok := arr[0].(map[string]any)
	if !ok || row0["name"] != "Apples" {
		t.Fatalf("row0=%#v", arr[0])
	}
}

func TestLoadContextJSONStillWorks(t *testing.T) {
	raw := `{"title":"Hi","items":[{"name":"A"}]}`
	ctx, err := LoadContextFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	title, _ := ctx.Get("title")
	if title != "Hi" {
		t.Fatalf("title=%v", title)
	}
}
