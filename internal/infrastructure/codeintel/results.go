package codeintel

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"thrasymedes/internal/domain/textsafe"
)

type location struct {
	URI                  string `json:"uri"`
	Range                *Range `json:"range"`
	TargetURI            string `json:"targetUri"`
	TargetSelectionRange *Range `json:"targetSelectionRange"`
}

type symbol struct {
	Name           string   `json:"name"`
	Kind           int      `json:"kind"`
	Location       location `json:"location"`
	SelectionRange *Range   `json:"selectionRange"`
	Children       []symbol `json:"children"`
}

// Scope all result locations by parsing file URIs, then rechecking regular
// workspace paths (including symlink, hard link, and Git metadata exclusions).
func (c *Client) fromURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || u.Host != "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !filepath.IsAbs(u.Path) || filepath.Clean(u.Path) != u.Path {
		return ""
	}
	path, err := filepath.Rel(c.workspace, u.Path)
	if err != nil || textsafe.ContainsSecret(path, c.secrets...) {
		return ""
	}
	path = filepath.ToSlash(path)
	f, err := c.regular(path)
	if err != nil {
		return ""
	}
	f.Close()
	return path
}

func validRange(r *Range) bool {
	return r != nil && r.Start.Line >= 0 && r.End.Line >= r.Start.Line && r.Start.Character >= 0 && r.End.Character >= 0 && (r.End.Line != r.Start.Line || r.End.Character >= r.Start.Character)
}

func (c *Client) add(result *Result, item Item) bool {
	if len(result.Items) >= maxItems {
		result.Truncated = true
		return false
	}
	clean := func(s string, limit int) string {
		s = strings.Map(func(r rune) rune {
			if !unicode.IsPrint(r) && r != '\n' && r != '\t' {
				return -1
			}
			return r
		}, s)
		s, cut := textsafe.CapUTF8(textsafe.Redact(s, c.secrets...), limit)
		result.Truncated = result.Truncated || cut
		return s
	}
	item.Name, item.Text, item.Code = clean(item.Name, 512), clean(item.Text, 2048), clean(item.Code, 128)
	items := append(result.Items, item)
	data, _ := json.Marshal(items)
	// Reserve space for the result envelope (including the truncation flag).
	if len(data) > maxResult-40 {
		result.Truncated = true
		return false
	}
	result.Items = items
	return true
}

func listOrOne[T any](raw json.RawMessage, acceptOne bool) ([]T, error) {
	var items []T
	if string(raw) == "null" {
		return nil, nil
	}
	if len(raw) > 0 && raw[0] == '[' && json.Unmarshal(raw, &items) == nil {
		return items, nil
	}
	if acceptOne && len(raw) > 0 && raw[0] == '{' {
		var item T
		if json.Unmarshal(raw, &item) == nil {
			return []T{item}, nil
		}
	}
	return nil, errProtocol
}

func (c *Client) navigation(ctx context.Context, p *transport, request Request, docs []document, result *Result) error {
	method := ""
	params := map[string]any{}
	if len(docs) != 0 && request.Operation != WorkspaceSymbols {
		params["textDocument"] = map[string]string{"uri": docs[0].uri}
	}
	switch request.Operation {
	case Definition:
		method = "textDocument/definition"
	case References:
		method = "textDocument/references"
		params["context"] = map[string]bool{"includeDeclaration": true}
	case Hover:
		method = "textDocument/hover"
	case DocumentSymbols:
		method = "textDocument/documentSymbol"
	case WorkspaceSymbols:
		method = "workspace/symbol"
		params["query"] = request.Query
	}
	if request.Operation == Definition || request.Operation == References || request.Operation == Hover {
		params["position"] = Position{request.Line, request.Character}
	}
	if err := p.send(ctx, 2, method, params); err != nil {
		return err
	}
	raw, err := p.response(ctx, 2)
	if err != nil {
		return err
	}
	switch request.Operation {
	case Definition, References:
		locations, err := listOrOne[location](raw, request.Operation == Definition)
		if err != nil {
			return err
		}
		for _, loc := range locations {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if loc.URI == "" {
				loc.URI, loc.Range = loc.TargetURI, loc.TargetSelectionRange
			}
			if !validRange(loc.Range) {
				continue
			}
			if path := c.fromURI(loc.URI); path != "" && !c.add(result, Item{Path: path, Range: loc.Range}) {
				break
			}
		}
	case Hover:
		var hover *struct {
			Contents json.RawMessage `json:"contents"`
			Range    *Range          `json:"range"`
		}
		if json.Unmarshal(raw, &hover) != nil {
			return errProtocol
		}
		if hover == nil {
			break
		}
		parts, err := hoverContents(hover.Contents)
		if err != nil {
			return err
		}
		if !validRange(hover.Range) {
			hover.Range = nil
		}
		if path := c.fromURI(docs[0].uri); path != "" {
			c.add(result, Item{Path: path, Range: hover.Range, Text: strings.Join(parts, "\n")})
		}
	case WorkspaceSymbols, DocumentSymbols:
		symbols, err := listOrOne[symbol](raw, false)
		if err != nil {
			return err
		}
		var uri string
		if request.Operation == DocumentSymbols {
			uri = docs[0].uri
		}
		c.symbols(ctx, symbols, uri, 0, result)
	}
	return nil
}

func hoverContents(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, errProtocol
	}
	values := []json.RawMessage{raw}
	if raw[0] == '[' && json.Unmarshal(raw, &values) != nil {
		return nil, errProtocol
	}
	var parts []string
	for _, v := range values {
		var plain string
		if len(v) != 0 && v[0] == '"' && json.Unmarshal(v, &plain) == nil {
			parts = append(parts, plain)
			continue
		}
		var marked struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(v, &marked) != nil || marked.Value == nil {
			return nil, errProtocol
		}
		parts = append(parts, *marked.Value)
	}
	return parts, nil
}

func (c *Client) symbols(ctx context.Context, symbols []symbol, docURI string, depth int, result *Result) bool {
	if depth > 32 {
		result.Truncated = true
		return true
	}
	for _, sym := range symbols {
		if ctx.Err() != nil {
			return false
		}
		uri, r := sym.Location.URI, sym.Location.Range
		if uri == "" && sym.SelectionRange != nil {
			uri, r = docURI, sym.SelectionRange
		}
		if path := c.fromURI(uri); path != "" && validRange(r) && sym.Name != "" && !c.add(result, Item{Path: path, Range: r, Name: sym.Name, Kind: sym.Kind}) {
			return false
		}
		if len(sym.Children) > 0 && !c.symbols(ctx, sym.Children, docURI, depth+1, result) {
			return false
		}
	}
	return true
}

const diagnosticCommand = "typescript.tsserverRequest"

func (c *Client) diagnostics(ctx context.Context, p *transport, doc document, result *Result) error {
	// TSLS pushes syntax and semantic batches without a completion marker.
	// Only these fixed read-only requests may use its tsserver bridge. Never
	// accept an arbitrary command from the caller or from the server.
	path := c.fromURI(doc.uri)
	if path == "" {
		return errPath
	}
	type tsPosition struct{ Line, Offset int }
	type diagnostic struct {
		StartLocation, EndLocation tsPosition
		Message, Category          string
		Code                       int
	}
	for i, phase := range []string{"syntacticDiagnosticsSync", "semanticDiagnosticsSync", "suggestionDiagnosticsSync"} {
		id := i + 2
		params := map[string]any{"command": diagnosticCommand, "arguments": []any{phase, map[string]any{
			"file": doc.uri, "includeLinePosition": true,
		}}}
		if err := p.send(ctx, id, "workspace/executeCommand", params); err != nil {
			return err
		}
		raw, err := p.response(ctx, id)
		if err != nil {
			return err
		}
		var reply struct {
			Success bool
			Body    []diagnostic
		}
		if json.Unmarshal(raw, &reply) != nil || !reply.Success || reply.Body == nil {
			return errors.New("TypeScript LSP diagnostics unavailable: analysis did not complete")
		}
		for _, item := range reply.Body {
			r := &Range{Position{item.StartLocation.Line - 1, item.StartLocation.Offset - 1}, Position{item.EndLocation.Line - 1, item.EndLocation.Offset - 1}}
			if !validRange(r) || item.Message == "" {
				return errProtocol
			}
			severity := map[string]int{"error": 1, "warning": 2, "message": 3, "suggestion": 4}[item.Category]
			if !c.add(result, Item{Path: path, Range: r, Severity: severity, Code: strconv.Itoa(item.Code), Text: item.Message}) {
				break
			}
		}
	}
	current, err := c.document(path)
	if err != nil || current.text != doc.text {
		return errors.New("TypeScript LSP diagnostics unavailable: the document changed during the query")
	}
	return nil
}
