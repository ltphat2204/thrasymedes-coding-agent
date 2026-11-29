package provider

import (
	"context"
	"errors"

	"thrasymedes/internal/domain/modelroute"
	"thrasymedes/internal/domain/textsafe"
)

// ReadPlanDefault uses the same trusted comparison and publication path as API defaults.
func ReadPlanDefault(workspace string) (func(context.Context, modelroute.ChatGPTDefault) error, error) {
	return readConfigBinding(productionConfigPublication(), workspace, "chatgpt_default", func(route modelroute.ChatGPTDefault) error {
		conn, err := LoadChatGPTConnection(workspace)
		if err != nil || !route.Valid() || conn.AccountID() != route.Account || conn.RequirePlan() != nil || textsafe.ContainsSecret(route.Model, conn.Secrets()...) {
			return errors.New("ChatGPT route is no longer locally ready; restore the selected connection and reselect the account and model")
		}
		return nil
	})
}
