package agent

import "context"

const ApprovalUnavailable = "approval requires interactive input and a prompt on the same terminal"

// EditAuthorization distinguishes an invocation grant from a human decision.
type EditAuthorization string

const (
	SessionAutoWrite EditAuthorization = "session-auto-write"
	HumanApproval    EditAuthorization = "human-approval"
)

type EditAuthorizationReceipt struct {
	Call Call              `json:"call"`
	Mode EditAuthorization `json:"mode"`
}

// EditChange contains the complete validated pre/postimages, not a live-file guess.
type EditChange struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type CompletedEdit struct {
	EditChange
	Authorization EditAuthorization `json:"authorization"`
}

type ApprovalDecision struct {
	Decision Decision `json:"decision"`
}

// PreparedAction is produced by an adapter after validation. Run must record
// start before any effect, and may refuse without recording a start.
type PreparedAction struct {
	Title         string
	Review        string
	Warning       string
	Lock          func(context.Context) (func(), error)
	Paused        bool
	Edit          *EditChange       // Only a validated, prepared file replacement is eligible.
	Authorization EditAuthorization // Selected by shared broker policy, never a callback.
	Run           func(ctx context.Context, start func() (string, error)) (ToolResult, error)
}

// ExecutePreparedAction owns approval and durable event ordering for workspace tools.
func ExecutePreparedAction(ctx context.Context, call Call, parent string, approve Approve, emit Emit, action PreparedAction, result ToolResult) (Message, bool, error) {
	blocked := action.Paused
	if action.Authorization == SessionAutoWrite && action.Edit != nil && action.Run != nil && action.Review != "" && !action.Paused {
		var err error
		parent, err = emit("edit.authorized", parent, EditAuthorizationReceipt{Call: call, Mode: SessionAutoWrite})
		if err != nil {
			return Message{}, false, err
		}
	} else if action.Review != "" {
		requestID, err := emit("approval.requested", parent, ApprovalRequest{Call: call, Title: action.Title})
		if err != nil {
			return Message{}, false, err
		}
		decision := Unavailable
		if approve != nil && ctx.Err() == nil {
			review := action.Review
			if action.Warning != "" {
				review += "\n" + action.Warning
			}
			decision = approve(ctx, review)
		}
		if ctx.Err() != nil {
			decision = Cancelled
		}
		parent, err = emit("approval.decided", requestID, ApprovalDecision{decision})
		if err != nil {
			return Message{}, false, err
		}
		switch decision {
		case Approved:
			action.Authorization = HumanApproval
		case Denied:
			action.Run = nil
			result.Error = "action denied"
		case Cancelled:
			action.Run = nil
			result.Error = "action cancelled before approval"
		default:
			action.Run = nil
			result.Error = ApprovalUnavailable
			blocked = true
		}
	}
	if action.Run != nil {
		if ctx.Err() != nil {
			result.Error = "turn stopped before the tool started"
		} else {
			if action.Lock != nil {
				unlock, err := action.Lock(ctx)
				if err != nil {
					result.Error = err.Error()
				} else {
					defer unlock()
				}
			}
			if result.Error == "" {
				var err error
				started := false
				result, err = action.Run(ctx, func() (string, error) {
					id, err := emit("tool.started", parent, call)
					if err == nil {
						started = true
						parent = id
					}
					return id, err
				})
				if err != nil {
					return Message{}, false, err
				}
				if started && result.Error == "" && action.Edit != nil {
					result.Edit = &CompletedEdit{EditChange: *action.Edit, Authorization: action.Authorization}
					if action.Authorization == SessionAutoWrite {
						result.Content = "session auto-write edit applied"
					}
				}
			}
		}
	}
	message := Message{Role: "tool", CallID: call.ID, Result: &result}
	_, err := emit("tool.completed", parent, message)
	return message, blocked, err
}
