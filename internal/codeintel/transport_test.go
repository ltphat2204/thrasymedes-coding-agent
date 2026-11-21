package codeintel

import (
	"bufio"
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestTransportRejectsMalformedOrOversizedFrames(t *testing.T) {
	good := `{"jsonrpc":"2.0","id":1,"result":null}`
	for _, tc := range []struct{ name, wire string }{
		{"missing length", "Content-Type: application/json\r\n\r\n" + good},
		{"duplicate length", fmt.Sprintf("Content-Length: %d\r\nContent-Length: %d\r\n\r\n%s", len(good), len(good), good)},
		{"oversized", fmt.Sprintf("Content-Length: %d\r\n\r\n", maxFrame+1)},
		{"oversized header", "Extra: " + strings.Repeat("x", 4096) + "\r\n\r\n"},
		{"malformed JSON", "Content-Length: 3\r\n\r\n{!!"},
		{"response without id", "Content-Length: 31\r\n\r\n" + `{"jsonrpc":"2.0","result":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &transport{reader: bufio.NewReader(strings.NewReader(tc.wire))}
			if _, err := p.read(context.Background()); err != errProtocol {
				t.Fatalf("wanted protocol refusal, got %v", err)
			}
		})
	}
	p := &transport{reader: bufio.NewReader(strings.NewReader(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(good), good)))}
	if response, err := p.response(context.Background(), 1); err != nil || string(response) != "null" {
		t.Fatalf("valid frame refused: %s (%v)", response, err)
	}
}
