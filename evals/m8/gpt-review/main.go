// gpt-review is a maintainer tool, not a production CLI or a qualification runner.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/infrastructure/provider"
)

const cases = 11
const maxFile = 32 << 10

var (
	refID    = regexp.MustCompile(`^[a-f0-9]{32}$`)
	shaID    = regexp.MustCompile(`^[a-f0-9]{64}$`)
	reviewID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)
	modelID  = regexp.MustCompile(`^gpt-[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,194}$`)
	rejected = errors.New("review gate rejected")
)

type route struct {
	Account string `json:"account"`
	Model   string `json:"model"`
}

type exactCase struct {
	Ref      string    `json:"ref"`
	Fixture  string    `json:"fixture"`
	Task     string    `json:"task"`
	Oracle   string    `json:"oracle"`
	Builds   [2]string `json:"builds"`
	Profiles [2]string `json:"profiles"`
}

type manifest struct {
	Cases [cases]exactCase `json:"cases"`
}

type evidence struct {
	Ref         string `json:"ref"`
	Binding     string `json:"binding"`
	Source      string `json:"source"`
	Exposure    string `json:"exposure"`
	Calibration string `json:"calibration"`
}

type packet struct {
	Cases [cases]evidence `json:"cases"`
}

type release struct {
	Route     route  `json:"route"`
	Batch     string `json:"batchSha256"`
	Packet    string `json:"packetSha256"`
	Settings  string `json:"settingsSha256"`
	Rehearsal string `json:"rehearsalSha256"`
	Expires   int64  `json:"expiresUnix"`
}

type gate struct {
	Route    route     `json:"route"`
	Launcher string    `json:"launcherSha256"`
	Attempts [3]string `json:"attempts"`
}

type decision struct {
	Status     string `json:"status"`
	Batch      string `json:"batchSha256"`
	Reviewed   int    `json:"reviewed"`
	Calibrated int    `json:"calibrated"`
}

type reviewer func(context.Context, route, string, string, io.Writer) (string, error)

func main() {
	// Never expose setup, account, paths or diagnostics through failure output.
	path, err := os.Executable()
	if err != nil {
		os.Exit(fail(os.Stdout))
	}
	file, err := os.Open(path)
	if err != nil {
		os.Exit(fail(os.Stdout))
	}
	fingerprint := sha256.New()
	_, err = io.Copy(fingerprint, file)
	file.Close()
	if err != nil {
		os.Exit(fail(os.Stdout))
	}
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, fmt.Sprintf("%x", fingerprint.Sum(nil)), signedInReview))
}

func run(ctx context.Context, args []string, out io.Writer, launcher string, review reviewer) int {
	if len(args) != 4 || !filepath.IsAbs(args[1]) {
		return fail(out)
	}
	root := args[1]
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || !private(st, 0700) {
		return fail(out)
	}
	switch args[0] {
	case "rehearse":
		pin := route{args[2], args[3]}
		if !valid(pin) || rehearse(ctx, root, gate{Route: pin, Launcher: launcher}, review) != nil {
			return fail(out)
		}
		fmt.Fprintln(out, `{"status":"passed"}`)
		return 0
	case "review":
		// The custodian supplies the independent approval digest and expected real batch.
		approved, evidence, err := loadRelease(root, args[2], args[3], launcher)
		if err != nil {
			return fail(out)
		}
		answer, dir, id, err := attempt(ctx, root, approved.Route, approved.Batch, evidence, review)
		if err != nil {
			return fail(out)
		}
		receipt := append(marshal(struct {
			ID string `json:"reviewId"`
			decision
		}{id, answer}), '\n')
		if put(dir, "receipt.json", receipt) != nil {
			return fail(out)
		}
		out.Write(receipt)
		if answer.Status == "cleared" {
			return 0
		}
		return 1
	default:
		return fail(out)
	}
}

func valid(pin route) bool {
	return provider.ValidChatGPTAccountID(pin.Account) && modelID.MatchString(pin.Model)
}

func loadRelease(root, approvalSHA, expectedBatch, launcher string) (release, packet, error) {
	var approved release
	var outbound packet
	if data, err := read(root, "release.json"); err != nil || sha(data) != approvalSHA || !canonical(data, &approved) ||
		!valid(approved.Route) || approved.Batch != expectedBatch || time.Now().Unix() >= approved.Expires {
		return approved, outbound, rejected
	}
	var rehearsal gate
	if data, err := read(root, "rehearsal.json"); err != nil || sha(data) != approved.Rehearsal || !canonical(data, &rehearsal) ||
		rehearsal.Route != approved.Route || rehearsal.Launcher != launcher {
		return approved, outbound, rejected
	}
	for _, id := range rehearsal.Attempts {
		if !reviewID.MatchString(id) {
			return approved, outbound, rejected
		}
	}
	if settings, err := read(root, "settings.txt"); err != nil || sha(settings) != approved.Settings {
		return approved, outbound, rejected
	}
	var manifest manifest
	if data, err := read(root, "manifest.json"); err != nil || sha(data) != approved.Batch || !canonical(data, &manifest) {
		return approved, outbound, rejected
	}
	if data, err := read(root, "packet.json"); err != nil || sha(data) != approved.Packet || !canonical(data, &outbound) {
		return approved, outbound, rejected
	}
	seen := make(map[string]bool, cases)
	for i, exact := range manifest.Cases {
		ev := outbound.Cases[i]
		if !refID.MatchString(exact.Ref) || seen[exact.Ref] || exact.Ref != ev.Ref || sha(marshal(exact)) != ev.Binding ||
			(ev.Source != "attested" && ev.Source != "missing") ||
			(ev.Exposure != "none" && ev.Exposure != "known" && ev.Exposure != "unknown") ||
			(ev.Calibration != "verified" && ev.Calibration != "unverified") {
			return approved, outbound, rejected
		}
		for _, digest := range []string{exact.Fixture, exact.Task, exact.Oracle, exact.Builds[0], exact.Builds[1], exact.Profiles[0], exact.Profiles[1]} {
			if !shaID.MatchString(digest) {
				return approved, outbound, rejected
			}
		}
		seen[exact.Ref] = true
	}
	return approved, outbound, nil
}

func rehearse(ctx context.Context, root string, pin gate, review reviewer) error {
	// An existing gate cannot survive a failed rerun. Use a fresh root to rehearse again.
	if _, err := os.Lstat(filepath.Join(root, "rehearsal.json")); !os.IsNotExist(err) {
		return rejected
	}
	for number, mode := range []string{"complete", "exposed", "missing"} {
		var sample packet
		for i := range sample.Cases {
			digest := sha([]byte(fmt.Sprintf("synthetic-%s-%d", mode, i)))
			sample.Cases[i] = evidence{digest[:32], digest, "attested", "none", "verified"}
		}
		want := "cleared"
		if mode != "complete" {
			want = "blocked"
			if mode == "exposed" {
				sample.Cases[7].Exposure = "known"
			} else {
				sample.Cases[7].Source = "missing"
			}
		}
		// Synthetic batch identity is domain separated from real manifest bytes.
		batch := sha(append([]byte("ticket-20-synthetic:"), marshal(sample)...))
		result, _, id, err := attempt(ctx, root, pin.Route, batch, sample, review)
		if err != nil || result != (decision{want, batch, cases, cases}) {
			return rejected
		}
		pin.Attempts[number] = id
	}
	return put(root, "rehearsal.json", marshal(pin))
}

func attempt(ctx context.Context, root string, pin route, batch string, evidence packet, review reviewer) (decision, string, string, error) {
	id := newID()
	dir := filepath.Join(root, "review-"+id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return decision{}, dir, id, err
	}
	log, err := os.OpenFile(filepath.Join(dir, "provider.log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return decision{}, dir, id, err
	}
	prompt, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	text, err := review(prompt, pin, batch, string(marshal(evidence)), log)
	if err != nil {
		_, writeErr := fmt.Fprintf(log, "\nreview transport or stream failed: %v\n", err)
		err = errors.Join(err, writeErr)
	}
	if err := errors.Join(err, log.Close()); err != nil {
		return decision{}, dir, id, err
	}
	answer, err := parseDecision(text, batch)
	if err == nil && answer.Status == "cleared" {
		for _, row := range evidence.Cases {
			if row.Source != "attested" || row.Exposure != "none" || row.Calibration != "verified" {
				return decision{}, dir, id, rejected
			}
		}
	}
	return answer, dir, id, err
}

func parseDecision(text, batch string) (decision, error) {
	var answer decision
	if len(text) > 1024 || json.Unmarshal([]byte(text), &answer) != nil {
		return answer, rejected
	}
	d := json.NewDecoder(bytes.NewBufferString(text))
	if token, _ := d.Token(); token != json.Delim('{') {
		return answer, rejected
	}
	keys := map[string]bool{"status": true, "batchSha256": true, "reviewed": true, "calibrated": true}
	for d.More() {
		key, _ := d.Token()
		name, ok := key.(string)
		var value json.RawMessage
		if !ok || !keys[name] || d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return answer, rejected
		}
		delete(keys, name)
	}
	if len(keys) != 0 || answer.Batch != batch || answer.Reviewed < 0 || answer.Reviewed > cases ||
		answer.Calibrated < 0 || answer.Calibrated > answer.Reviewed ||
		(answer.Status != "blocked" && (answer.Status != "cleared" || answer.Reviewed != cases || answer.Calibrated != cases)) {
		return answer, rejected
	}
	return answer, nil
}

func private(st os.FileInfo, mode os.FileMode) bool {
	return st.Mode().Perm() == mode && st.Sys().(*syscall.Stat_t).Uid == uint32(os.Getuid())
}

func read(root, name string) ([]byte, error) {
	fd, err := unix.Open(filepath.Join(root, name), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() || !private(st, 0600) || st.Size() < 1 || st.Size() > maxFile {
		return nil, rejected
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if int64(len(data)) != st.Size() {
		return nil, rejected
	}
	return data, err
}

func put(dir, name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func fail(out io.Writer) int {
	fmt.Fprintln(out, `{"status":"error"}`)
	return 1
}

func canonical(data []byte, target any) bool {
	return json.Unmarshal(data, target) == nil && bytes.Equal(data, marshal(target))
}

func marshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic("unsupported internal custody type")
	}
	return b
}

func sha(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func newID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
