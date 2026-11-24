package session

import (
	"encoding/json"
	"errors"
	"os"

	"golang.org/x/sys/unix"
	"thrasymedes/internal/usecase/agent"
)

const (
	ExplorerChild = "explorer"
	WriterChild   = "writer"
	ReviewerChild = "reviewer"
)

type DelegationScope struct {
	Parent     string   `json:"parent_session_id"`
	ParentTask string   `json:"parent_task_id"`
	Mode       string   `json:"mode"`
	Assignment string   `json:"assignment"`
	Paths      []string `json:"paths,omitempty"`
}

type requestUsage struct {
	Request  string       `json:"request_event"`
	Response string       `json:"response_event,omitempty"`
	Usage    *agent.Usage `json:"usage"`
	Source   string       `json:"source,omitempty"`
}

type delegatedRun struct {
	Session  string           `json:"session_id"`
	Scope    *DelegationScope `json:"scope,omitempty"`
	Status   string           `json:"status"`
	Evidence string           `json:"evidence,omitempty"`
	Requests []requestUsage   `json:"requests"`
	Usage    *agent.Usage     `json:"usage_total"`
	Unknown  []Unknown        `json:"unknown_tool_outcomes,omitempty"`
}

type DelegationReport struct {
	Run         delegatedRun   `json:"run"`
	Children    []delegatedRun `json:"children,omitempty"`
	Provider    string         `json:"provider"`
	Endpoint    string         `json:"endpoint,omitempty"`
	Model       string         `json:"model"`
	Account     string         `json:"account,omitempty"`
	OutputLimit string         `json:"child_output_limit"`
	Usage       *agent.Usage   `json:"usage_total"`
	Cost        string         `json:"cost"`
}

func InspectDelegation(id string, workspace os.FileInfo) (Header, DelegationReport, error) {
	var report DelegationReport
	l, err := openInspection(id, workspace)
	if err != nil {
		return Header{}, report, err
	}
	defer l.Close()
	h := l.Header
	if !h.DelegationEnabled && h.Delegated == nil {
		return h, report, errors.New("session was not opted into delegation")
	}
	report.Provider, report.Endpoint, report.Model, report.Account = h.Provider, h.Endpoint, h.Model, h.Account
	report.OutputLimit, report.Cost = "provider token cap plus local output bound", "unknown"
	if h.Provider == "chatgpt" {
		report.OutputLimit = "local only: 2 KiB streamed text, 8 KiB per response envelope (not provider-enforced)"
	}
	report.Run, err = l.delegatedRun()
	if err != nil {
		return h, report, err
	}
	usage := append([]requestUsage(nil), report.Run.Requests...)
	seen := make(map[string]bool)
	for _, event := range l.events {
		if event.Type != "delegation.admitted" {
			continue
		}
		var childID string
		if json.Unmarshal(event.Data, &childID) != nil || childID == id || seen[childID] {
			return h, report, invalidLog
		}
		seen[childID] = true
		child, err := openInspection(childID, workspace)
		if err != nil {
			return h, report, err
		}
		ch := child.Header
		if ch.Delegated == nil || ch.Delegated.Parent != id || ch.Delegated.ParentTask != event.TaskID ||
			ch.Provider != h.Provider || ch.Model != h.Model || ch.Account != h.Account || ch.Endpoint != h.Endpoint ||
			ch.Device != h.Device || ch.Inode != h.Inode || ch.Workspace != h.Workspace {
			child.Close()
			return h, report, invalidLog
		}
		run, err := child.delegatedRun()
		child.Close()
		if err != nil {
			return h, report, err
		}
		report.Children = append(report.Children, run)
		usage = append(usage, run.Requests...)
	}
	report.Usage = sumUsage(usage)
	return h, report, nil
}

func (l *Log) delegatedRun() (delegatedRun, error) {
	run := delegatedRun{Session: l.ID, Scope: l.Header.Delegated, Status: "interrupted", Requests: []requestUsage{}}
	locked := unix.Flock(int(l.file.Fd()), unix.LOCK_SH|unix.LOCK_NB)
	if locked == nil {
		defer unix.Flock(int(l.file.Fd()), unix.LOCK_UN)
	}
	if errors.Is(locked, unix.EWOULDBLOCK) {
		run.Status = "running"
	}
	var task string
	var pending bool
	compactions := make(map[string]int)
	for _, e := range l.events {
		if e.Type == reviewFindings && l.Header.PinnedReview {
			if _, err := assembleReview(l.events[1], e); err != nil {
				return run, err
			}
			run.Status, run.Evidence = "completed", e.ID
			continue
		}
		if e.Type == "task.started" && task == "" {
			task = e.TaskID
		}
		if task == "" || e.TaskID != task {
			continue
		}
		switch e.Type {
		case compactionStarted:
			compactions[e.ID] = len(run.Requests)
			run.Requests = append(run.Requests, requestUsage{Request: e.ID})
		case "compaction.usage":
			index, ok := compactions[e.Parent]
			if !ok {
				return run, invalidLog
			}
			current := &run.Requests[index]
			var response agent.ModelResponse
			if json.Unmarshal(e.Data, &response) != nil {
				return run, invalidLog
			}
			current.Response, current.Usage, current.Source = e.ID, response.Usage, response.UsageSource
		case "task.finished":
			var out agent.Outcome
			if json.Unmarshal(e.Data, &out) != nil {
				return run, invalidLog
			}
			if l.Header.PinnedReview && out.Status == "completed" {
				// A successful review is not durable until its fingerprint receipt.
				continue
			}
			run.Status, run.Evidence = out.Status, e.ID
		case "model.requested":
			run.Requests = append(run.Requests, requestUsage{Request: e.ID})
			pending = true
		case "model.response":
			if !pending {
				continue
			}
			var response agent.ModelResponse
			if json.Unmarshal(e.Data, &response) != nil {
				return run, invalidLog
			}
			current := &run.Requests[len(run.Requests)-1]
			current.Response, current.Usage, current.Source = e.ID, response.Usage, response.UsageSource
			pending = false
		}
	}
	run.Usage = sumUsage(run.Requests)
	_, unknown, err := l.History()
	run.Unknown = unknown
	return run, err
}

func sumUsage(requests []requestUsage) *agent.Usage {
	if len(requests) == 0 {
		return nil
	}
	result := &agent.Usage{}
	// A subtotal with a missing request or missing field is not a total.
	for _, field := range []func(*agent.Usage) **int64{
		func(u *agent.Usage) **int64 { return &u.InputTokens }, func(u *agent.Usage) **int64 { return &u.OutputTokens },
		func(u *agent.Usage) **int64 { return &u.TotalTokens }, func(u *agent.Usage) **int64 { return &u.CachedTokens },
		func(u *agent.Usage) **int64 { return &u.CacheWriteTokens }, func(u *agent.Usage) **int64 { return &u.ReasoningTokens },
	} {
		var total int64
		known := true
		for _, request := range requests {
			if request.Usage == nil || *field(request.Usage) == nil {
				known = false
				break
			}
			n := **field(request.Usage)
			if n < 0 || n > int64(^uint64(0)>>1)-total {
				known = false
				break
			}
			total += n
		}
		if known {
			*field(result) = &total
		}
	}
	return result
}
