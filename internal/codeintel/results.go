package codeintel

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"thrasymedes/internal/textsafe"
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

func (c *Client) diagnostics(ctx context.Context, p *transport, doc document, result *Result) error {
	type diagnostic struct {
		Range    *Range          `json:"range"`
		Severity int             `json:"severity"`
		Message  string          `json:"message"`
		Code     json.RawMessage `json:"code"`
	}
	var items []diagnostic
	var path string
	var quietUntil time.Time
	for {
		// TSLS push notifications are complete replacements, but startup may
		// publish syntax diagnostics before the semantic pass has arrived. It
		// advertises no pull/completion protocol, so settle a bounded quiet
		// interval after the latest snapshot. Never infer clean from silence.
		if !quietUntil.IsZero() {
			if err := p.output.SetReadDeadline(quietUntil); err != nil {
				return errServer
			}
			_, err := p.reader.Peek(1)
			_ = p.output.SetReadDeadline(time.Time{})
			if errors.Is(err, os.ErrDeadlineExceeded) {
				// bufio consumes the deadline error, allowing subsequent reads.
				break
			}
			if err != nil {
				return errServer
			}
		}
		m, err := p.receive(ctx)
		if err != nil {
			return err
		}
		if m.Method != "textDocument/publishDiagnostics" || len(m.ID) != 0 {
			continue
		}
		var params struct {
			URI         string          `json:"uri"`
			Version     *int            `json:"version"`
			Diagnostics json.RawMessage `json:"diagnostics"`
		}
		if json.Unmarshal(m.Params, &params) != nil || params.URI == "" {
			return errProtocol
		}
		candidate := c.fromURI(params.URI)
		if candidate == "" || fileURI(filepath.Join(c.workspace, candidate)) != doc.uri || (params.Version != nil && *params.Version != 1) {
			continue
		}
		if len(params.Diagnostics) == 0 || params.Diagnostics[0] != '[' {
			return errProtocol
		}
		items, err = listOrOne[diagnostic](params.Diagnostics, false)
		if err != nil {
			return err
		}
		path, quietUntil = candidate, time.Now().Add(350*time.Millisecond)
	}
	current, err := c.document(path)
	if err != nil || current.text != doc.text {
		return errors.New("TypeScript LSP diagnostics unavailable: the document changed during the query")
	}
	for _, item := range items {
		if !validRange(item.Range) || item.Message == "" {
			return errProtocol
		}
		var code string
		if len(item.Code) > 0 {
			var number json.Number
			if json.Unmarshal(item.Code, &code) != nil && json.Unmarshal(item.Code, &number) == nil {
				code = number.String()
			}
		}
		if !c.add(result, Item{Path: path, Range: item.Range, Severity: item.Severity, Code: code, Text: item.Message}) {
			break
		}
	}
	return nil
}
