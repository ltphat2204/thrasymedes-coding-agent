package provider

import (
	"context"

	"thrasymedes/internal/domain/modelroute"
)

// ReadCustomDefault validates the reviewed pin against the very snapshot
// against which publication will compare. Each save also rechecks local
// credentials; neither check constructs or calls a provider client.
func ReadCustomDefault(workspace string, pin modelroute.CustomDefault, credentialRef string) (func(context.Context) error, error) {
	expected, err := readConfigTree(workspace)
	if err != nil {
		return nil, err
	}
	defer expected.close()
	config, err := decodeCustomConfig(expected.data)
	if err != nil {
		return nil, err
	}
	if err := config.SelectionConfig().CheckCustomSetup(pin, credentialRef); err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		if err := config.SelectionConfig().CheckCustomSetup(pin, credentialRef); err != nil {
			return err
		}
		data, err := defaultRouteDocument(expected.data, "custom_default", pin)
		if err != nil {
			return err
		}
		return productionConfigPublication().saveConfig(ctx, workspace, expected, data)
	}, nil
}
