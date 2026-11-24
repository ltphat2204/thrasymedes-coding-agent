package workflow

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

type Ticket struct {
	ID         string   `json:"id"`
	DependsOn  []string `json:"depends_on,omitempty"`
	Spec       string   `json:"spec,omitempty"`
	Acceptance []string `json:"acceptance"`
}

type Manifest struct {
	Standards []string `json:"standards"`
	Tickets   []Ticket `json:"tickets"`
}

var validTicketID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func (p Manifest) Validate(adaptive bool) error {
	if (!adaptive && len(p.Standards) < 1) || len(p.Standards) > 4 || len(p.Tickets) < 1 || len(p.Tickets) > 32 {
		return errors.New("provide up to four standards paths (at least one for a standalone manifest) and one to 32 tickets")
	}
	validPath := func(path string) bool { return fs.ValidPath(path) && path != "." && len(path) <= 256 }
	for _, path := range p.Standards {
		if !validPath(path) {
			return errors.New("standards must be workspace-relative paths")
		}
	}
	seen := map[string]bool{}
	for _, t := range p.Tickets {
		if !validTicketID.MatchString(t.ID) || seen[t.ID] || !(validPath(t.Spec) || adaptive && t.Spec == "") || len(t.Acceptance) == 0 || len(t.Acceptance) > 8 {
			return errors.New("each ticket needs a unique safe ID, a valid spec reference (optional for adaptive plans), and one to eight acceptance criteria")
		}
		seen[t.ID] = true
		for _, c := range t.Acceptance {
			if strings.TrimSpace(c) == "" || len(c) > 512 {
				return errors.New("acceptance criteria must be nonempty and at most 512 bytes each")
			}
		}
	}
	for _, t := range p.Tickets {
		deps := map[string]bool{}
		for _, dep := range t.DependsOn {
			if dep == t.ID || !seen[dep] || deps[dep] {
				return errors.New("dependencies must identify distinct other tickets")
			}
			deps[dep] = true
		}
	}
	done := map[string]bool{}
	for range p.Tickets {
		next := p.Ready(done)
		if next == nil {
			return errors.New("ticket dependencies contain a cycle")
		}
		done[next.ID] = true
	}
	return nil
}

func (p Manifest) Ready(done map[string]bool) *Ticket {
	for i := range p.Tickets {
		t := &p.Tickets[i]
		if done[t.ID] {
			continue
		}
		ready := true
		for _, dep := range t.DependsOn {
			ready = ready && done[dep]
		}
		if ready {
			return t
		}
	}
	return nil
}
