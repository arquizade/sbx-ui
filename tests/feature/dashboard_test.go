package feature_test

import (
	"testing"

	"sbx-ui/handlers/api"
	"sbx-ui/tests"
)

func TestTheDashboardRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").
		AssertOK().
		AssertInertia("Dashboard").
		AssertProp("uiVersion", api.Version)
}

func TestADeepLinkBootsTheDashboard(t *testing.T) {
	client := tests.New(t)

	client.Get("/sandboxes/anything").AssertOK().AssertInertia("Dashboard")
}
