package agent

import "context"

func dispatch(ctx context.Context, broker Broker, approve Approve, call Call, modelID string, emit Emit) (Message, bool, error) {
	action, result := broker.Prepare(ctx, call)
	parent := modelID
	var blocked bool
	if action.Review != "" {
		requestID, err := emit("approval.requested", parent, struct {
			Call   Call   `json:"call"`
			Review string `json:"review"`
		}{call, action.Review})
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
		parent, err = emit("approval.decided", requestID, struct {
			Decision Decision `json:"decision"`
		}{decision})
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
			result.Error = "approval requires interactive input and a prompt on the same terminal"
			blocked = true
		}
	}
	if action.Run != nil {
		if ctx.Err() != nil {
			result.Error = "turn stopped before the tool started"
		} else {
			var err error
			result, err = action.Run(ctx, func() error {
				id, err := emit("tool.started", parent, call)
				if err == nil {
					parent = id
				}
				return err
			})
			if err != nil {
				return Message{}, false, err
			}
		}
	}
	message := Message{Role: "tool", CallID: call.ID, Result: &result}
	_, err := emit("tool.completed", parent, message)
	return message, blocked, err
}
