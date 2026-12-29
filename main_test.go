package main

import (
	"io/fs"
	"testing"
)

func TestEmbeddedAssets(t *testing.T) {
	assets, err := fs.Sub(embedded, "frontend")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "style.css", "app.js", "wailsjs/wailsjs/go/main/App.js"} {
		if _, err := fs.ReadFile(assets, name); err != nil {
			t.Fatalf("missing asset %s: %v", name, err)
		}
	}
}
