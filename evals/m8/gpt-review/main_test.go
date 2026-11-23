package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thrasymedes/internal/provider"
)

type wireFunc func(*http.Request) (*http.Response, error)

func (f wireFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSignedInResponsesWire(t *testing.T) {
	for _, scenario := range []string{"approved", "unapproved-packet"} {
		t.Run(scenario, func(t *testing.T) {
			const expected = `{"cases":["opaque-synthetic"]}`
			const response = `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"synthetic decision"}]}]}}` + "\n\n"
			var raw bytes.Buffer
			calls := 0
			transport := &outboundGuard{model: "gpt-review", instructions: "review this evidence", packet: expected, log: &raw}
			transport.next = wireFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				data, err := io.ReadAll(req.Body)
				if err != nil || bytes.Contains(data, []byte("excluded-canary")) || req.URL.String() != "https://api.openai.com/v1/responses" {
					t.Fatal("unexpected outgoing request")
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
			})
			model := provider.NewChatGPTResponses("gpt-review", "synthetic-token", transport)
			actual := expected
			if scenario == "unapproved-packet" {
				actual += "excluded-canary"
			}
			answer, err := oneTurn(context.Background(), model, "review this evidence", actual)
			if scenario == "approved" {
				if err != nil || calls != 1 || answer != "synthetic decision" || raw.String() != response {
					t.Fatal("approved turn did not reach the signed-in Responses wire or retain the response")
				}
			} else if err == nil || calls != 0 || raw.Len() != 0 {
				t.Fatal("unapproved content reached the transport")
			}
		})
	}
}

func TestRehearsalRejectsIncompleteEvidence(t *testing.T) {
	for _, short := range []bool{false, true} {
		root := t.TempDir()
		if err := os.Chmod(root, 0700); err != nil {
			t.Fatal(err)
		}
		calls := 0
		review := func(_ context.Context, _ route, batch, input string, _ io.Writer) (string, error) {
			calls++
			status, count := "cleared", 11
			if calls > 1 {
				status = "blocked"
				if short {
					count--
				}
			}
			return string(marshal(decision{status, batch, 11, count})), nil
		}
		var out bytes.Buffer
		code := run(context.Background(), []string{"rehearse", root, strings.Repeat("a", 64), "gpt-review"}, &out, "test-launcher", review)
		_, err := os.Stat(filepath.Join(root, "rehearsal.json"))
		if short {
			if code != 1 || calls != 2 || !os.IsNotExist(err) {
				t.Fatal("wrong count qualified the route")
			}
		} else if code != 0 || calls != 3 || err != nil || out.String() != "{\"status\":\"passed\"}\n" {
			t.Fatal("complete synthetic rehearsal did not qualify the route")
		}
	}
}

func TestCustodyLaunch(t *testing.T) {
	for _, scenario := range []string{"approved", "excluded-field", "packet-drift", "missing-rehearsal", "different-route", "settings-drift", "provider-failure", "extra-decision-field", "duplicate-decision"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Chmod(root, 0700); err != nil {
				t.Fatal(err)
			}
			selected := route{Account: strings.Repeat("a", 64), Model: "gpt-review"}
			spec := manifest{}
			outbound := packet{}
			for i := range spec.Cases {
				ref := sha([]byte{byte(i)})[:32]
				binding := sha([]byte{byte(i), 1})
				row := exactCase{Ref: ref, Fixture: binding, Task: binding, Oracle: binding, Builds: [2]string{binding, binding}, Profiles: [2]string{binding, binding}}
				spec.Cases[i] = row
				outbound.Cases[i] = evidence{Ref: ref, Binding: sha(marshal(row)), Source: "attested", Exposure: "none", Calibration: "verified"}
			}
			put := func(name string, data []byte) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			packetBytes, manifestBytes, settings := marshal(outbound), marshal(spec), []byte("custody-only-settings-attestation")
			put("manifest.json", manifestBytes)
			put("settings.txt", settings)
			approval := release{Route: selected, Batch: sha(manifestBytes), Packet: sha(packetBytes), Settings: sha(settings)}
			switch scenario {
			case "excluded-field":
				packetBytes = bytes.Replace(packetBytes, []byte(`{"cases"`), []byte(`{"referenceSolution":"synthetic-canary","cases"`), 1)
				approval.Packet = sha(packetBytes)
			case "packet-drift":
				packetBytes = append(packetBytes, '\n')
			case "settings-drift":
				put("settings.txt", []byte("changed"))
			}
			put("packet.json", packetBytes)
			put("release.json", marshal(approval))
			if scenario != "missing-rehearsal" {
				rehearsed := selected
				if scenario == "different-route" {
					rehearsed.Model = "gpt-other"
				}
				put("rehearsal.json", marshal(gate{Route: rehearsed, Launcher: "test-launcher"}))
			}
			calls := 0
			review := func(_ context.Context, actual route, _, request string, output io.Writer) (string, error) {
				calls++
				if actual != selected || request != string(packetBytes) {
					t.Fatal("wrong route or packet")
				}
				io.WriteString(output, "synthetic-raw-canary")
				if scenario == "provider-failure" {
					return "", io.ErrUnexpectedEOF
				}
				reply := marshal(decision{Status: "cleared", Batch: approval.Batch, Reviewed: 11, Calibrated: 11})
				switch scenario {
				case "extra-decision-field":
					reply = append(reply[:len(reply)-1], []byte(`,"detail":"synthetic-canary"}`)...)
				case "duplicate-decision":
					reply = append([]byte(`{"status":"blocked",`), reply[1:]...)
				}
				return string(reply), nil
			}
			var visible bytes.Buffer
			code := run(context.Background(), []string{"review", root, sha(marshal(approval)), approval.Batch}, &visible, "test-launcher", review)
			if strings.Contains(visible.String(), "canary") {
				t.Fatal("raw output escaped")
			}
			if scenario == "approved" {
				var exported map[string]any
				if code != 0 || calls != 1 || json.Unmarshal(visible.Bytes(), &exported) != nil || len(exported) != 5 || exported["status"] != "cleared" || exported["batchSha256"] != approval.Batch {
					t.Fatal("expected only validated receipt metadata")
				}
				path := filepath.Join(root, "review-"+exported["reviewId"].(string), "receipt.json")
				retained, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(retained, visible.Bytes()) {
					t.Fatal("missing retained receipt")
				}
				return
			}
			invoked := scenario == "provider-failure" || scenario == "extra-decision-field" || scenario == "duplicate-decision"
			if code != 1 || visible.String() != "{\"status\":\"error\"}\n" || (calls == 1) != invoked {
				t.Fatal("expected fail-closed dispatch and output")
			}
			if invoked {
				logs, _ := filepath.Glob(filepath.Join(root, "review-*", "provider.log"))
				if len(logs) != 1 {
					t.Fatal("missing retained provider log")
				}
				log, err := os.ReadFile(logs[0])
				st, _ := os.Stat(logs[0])
				if err != nil || st == nil || st.Mode().Perm() != 0600 || !bytes.HasPrefix(log, []byte("synthetic-raw-canary")) {
					t.Fatal("raw diagnostics were not retained privately")
				}
			}
		})
	}
}
