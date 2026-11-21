package codeintel

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// TSLS needs open files to load projects before searching workspace symbols.
// Prime one source in each discovered config/package boundary within fixed
// traversal, document count, depth and byte budgets. Ordinary navigation does
// not scan the checkout.
func (c *Client) seedDocuments(ctx context.Context) ([]document, bool) {
	const maxEntries, maxSeeds, maxSeedBytes = 4096, 16, 1 << 20
	seen := make(map[string]bool)
	var docs []document
	entries, bytes := 0, 0
	truncated := false
	var visit func(string, string, int)
	visit = func(dir, project string, depth int) {
		if ctx.Err() != nil || depth > 24 || entries >= maxEntries || len(docs) >= maxSeeds {
			truncated = true
			return
		}
		f, err := c.root.Open(dir)
		if err != nil {
			truncated = true
			return
		}
		list, err := f.ReadDir(maxEntries - entries + 1)
		f.Close()
		if err != nil && !errors.Is(err, io.EOF) {
			truncated = true
			return
		}
		if len(list) > maxEntries-entries {
			list, truncated = list[:maxEntries-entries], true
		}
		entries += len(list)
		slices.SortFunc(list, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		for _, e := range list {
			if e.Type().IsRegular() && (e.Name() == "tsconfig.json" || e.Name() == "jsconfig.json" || e.Name() == "package.json") {
				project = dir
				break
			}
		}
		if !seen[project] {
			for _, e := range list {
				if ctx.Err() != nil {
					return
				}
				if !e.Type().IsRegular() || language(e.Name()) == "" || strings.HasSuffix(e.Name(), ".d.ts") || strings.HasPrefix(e.Name(), ".") {
					continue
				}
				path := filepath.Join(dir, e.Name())
				if doc, err := c.document(path); err == nil && len(doc.text)+bytes <= maxSeedBytes {
					docs, bytes = append(docs, doc), bytes+len(doc.text)
					seen[project] = true
					break
				}
				truncated = true
			}
		}
		for _, e := range list {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.EqualFold(e.Name(), "node_modules") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if validPath(p) {
				visit(p, project, depth+1)
			}
		}
	}
	visit(".", ".", 0)
	return docs, truncated
}
