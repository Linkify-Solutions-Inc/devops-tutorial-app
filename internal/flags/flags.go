// Package flags is the OpenFeature integration. The application evaluates flags
// through this package rather than reading environment variables directly, so
// the flag-management backend can be swapped without touching business logic.
package flags

import (
	"context"

	"github.com/open-feature/go-sdk/openfeature"
)

// Flag names are grouped here so the flag surface is discoverable in one place.
const (
	// FlagGreetingStyle selects how the worker phrases a greeting:
	// "casual" (default) or "formal". Both code paths ship in the same binary.
	FlagGreetingStyle = "greeting-style"

	// FlagShowBetaBanner shows a "BETA" badge on the home page when true.
	FlagShowBetaBanner = "show-beta-banner"
)

var client *openfeature.Client

// Init installs the environment-backed provider and creates the default client.
// Call it once at startup, before any flag is evaluated.
func Init() error {
	if err := openfeature.SetProvider(envProvider{}); err != nil {
		return err
	}
	client = openfeature.NewClient("devops-app")
	return nil
}

// GreetingStyle returns the active greeting style. The flag ships both code
// paths; flipping FLAG_GREETING_STYLE selects one without a code change.
func GreetingStyle(ctx context.Context) string {
	if client == nil {
		return "casual"
	}
	v, err := client.StringValue(ctx, FlagGreetingStyle, "casual", openfeature.EvaluationContext{})
	if err != nil {
		return "casual"
	}
	return v
}

// ShowBetaBanner reports whether the beta badge should be rendered.
func ShowBetaBanner(ctx context.Context) bool {
	if client == nil {
		return false
	}
	v, err := client.BooleanValue(ctx, FlagShowBetaBanner, false, openfeature.EvaluationContext{})
	if err != nil {
		return false
	}
	return v
}
