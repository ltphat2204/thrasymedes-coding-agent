package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"thrasymedes/internal/domain/textsafe"
)

// CustomProbeModel resolves one explicit endpoint and model without allocating a pool slot.
func CustomProbeModel(endpoint, model string, transport http.RoundTripper) (*CustomChat, error) {
	config, err := LoadCustomConfig("")
	if err != nil {
		return nil, err
	}
	route, err := config.catalogRoute(endpoint)
	if err != nil {
		return nil, err
	}
	route, err = route.withModel(model)
	if err != nil {
		return nil, err
	}
	return route.ChatModel("", transport), nil
}

func ListCustomModels(ctx context.Context, endpoint string, transport http.RoundTripper) ([]ListedModel, error) {
	config, err := LoadCustomConfig("")
	if err != nil {
		return nil, err
	}
	route, err := config.catalogRoute(endpoint)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := route.request(ctx, transport, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return nil, fmt.Errorf("custom endpoint does not support model listing (HTTP %d); configure an explicit model ID in a route", res.StatusCode)
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("custom model catalog denied authorization (HTTP %d); check the configured credential and access", res.StatusCode)
	default:
		return nil, fmt.Errorf("custom model catalog is unavailable (HTTP %d); no live models could be listed", res.StatusCode)
	}
	invalid := errors.New("custom endpoint returned an invalid model catalog")
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil || len(body) > maxResponseBytes {
		return nil, invalid
	}
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &catalog) != nil || catalog.Data == nil {
		return nil, invalid
	}
	var models []ListedModel
	for _, model := range catalog.Data {
		if !customModel.MatchString(model.ID) || textsafe.ContainsSecret(model.ID, route.credential) {
			return nil, invalid
		}
		models = append(models, ListedModel{ID: model.ID})
	}
	return models, nil
}
