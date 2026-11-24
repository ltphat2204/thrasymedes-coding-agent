package agent

import "context"

const ApprovalUnavailable = "approval requires interactive input and a prompt on the same terminal"

type ApprovalDecision struct {
	Decision Decision `json:"decision"`
}

// PreparedAction is produced by an adapter after validation. Run must record
// start before any effect, and may refuse without recording a start.
type PreparedAction struct {
	Title   string
	Review  string
	Warning string
	Lock    func(context.Context) (func(), error)
	Paused  bool
	Run     func(ctx context.Context, start func() (string, error)) (ToolResult, error)
}

// ExecutePreparedAction owns approval and durable event ordering for workspace tools.
func ExecutePreparedAction(ctx context.Context, call Call, parent string, approve Approve, emit Emit, action PreparedAction, result ToolResult) (Message, bool, error) {
	blocked := action.Paused
	if action.Review != "" {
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
				result, err = action.Run(ctx, func() (string, error) {
					id, err := emit("tool.started", parent, call)
					if err == nil {
						parent = id
					}
					return id, err
				})
				if err != nil {
					return Message{}, false, err
				}
			}
		}
	}
	if result.Check != nil && call.Name == "run_project_check" {
		result.Check.RunID = parent
	}
	message := Message{Role: "tool", CallID: call.ID, Result: &result}
	_, err := emit("tool.completed", parent, message)
	return message, blocked, err
}
