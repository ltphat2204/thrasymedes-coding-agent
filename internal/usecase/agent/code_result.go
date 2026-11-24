package agent

import (
	"encoding/json"

	"thrasymedes/internal/domain/textsafe"
)

const codeResultBytes = 8 << 10

// BoundCodeResult budgets the serialized result, including JSON escaping and
// the receipt. Apply again if provider-side redaction can expand the summary.
func (r *ToolResult) BoundCodeResult() {
	if r.Code == nil {
		return
	}
	// Receipt IDs and counters are broker-generated and bounded. Reserve room
	// for them by bounding both untrusted text fields.
	var errorClipped bool
	r.Error, errorClipped = textsafe.CapUTF8(r.Error, 512)
	r.Truncated = r.Truncated || errorClipped
	encoded, _ := json.Marshal(r)
	if len(encoded) <= codeResultBytes {
		return
	}
	summary := r.Content
	r.Truncated = true
	lo, hi := 0, len(summary)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		r.Content, _ = textsafe.CapUTF8(summary, mid)
		encoded, _ := json.Marshal(r)
		if len(encoded) > codeResultBytes {
			hi = mid - 1
		} else {
			lo = mid
		}
	}
	r.Content, _ = textsafe.CapUTF8(summary, lo)
}
