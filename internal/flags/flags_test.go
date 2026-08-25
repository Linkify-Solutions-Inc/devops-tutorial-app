package flags

import (
	"context"
	"testing"

	"github.com/open-feature/go-sdk/openfeature"
)

func TestEnvProviderStringEvaluation(t *testing.T) {
	p := envProvider{}
	ctx := context.Background()
	empty := openfeature.FlattenedContext{}

	// Unset flag -> default value, DEFAULT reason.
	t.Setenv("FLAG_GREETING_STYLE", "")
	got := p.StringEvaluation(ctx, FlagGreetingStyle, "casual", empty)
	if got.Value != "casual" {
		t.Fatalf("unset flag: got %q, want %q", got.Value, "casual")
	}
	if got.Reason != openfeature.DefaultReason {
		t.Fatalf("unset flag reason: got %q, want %q", got.Reason, openfeature.DefaultReason)
	}

	// Set flag -> env value, STATIC reason.
	t.Setenv("FLAG_GREETING_STYLE", "formal")
	got = p.StringEvaluation(ctx, FlagGreetingStyle, "casual", empty)
	if got.Value != "formal" {
		t.Fatalf("set flag: got %q, want %q", got.Value, "formal")
	}
	if got.Reason != openfeature.StaticReason {
		t.Fatalf("set flag reason: got %q, want %q", got.Reason, openfeature.StaticReason)
	}
}

func TestEnvProviderBooleanEvaluation(t *testing.T) {
	p := envProvider{}
	ctx := context.Background()
	empty := openfeature.FlattenedContext{}

	t.Setenv("FLAG_SHOW_BETA_BANNER", "true")
	if got := p.BooleanEvaluation(ctx, FlagShowBetaBanner, false, empty); got.Value != true {
		t.Fatalf("true flag: got %v, want true", got.Value)
	}

	// A non-boolean value is a type mismatch: default value plus an ERROR reason.
	t.Setenv("FLAG_SHOW_BETA_BANNER", "not-a-bool")
	got := p.BooleanEvaluation(ctx, FlagShowBetaBanner, false, empty)
	if got.Value != false {
		t.Fatalf("bad flag value: got %v, want default false", got.Value)
	}
	if got.Reason != openfeature.ErrorReason {
		t.Fatalf("bad flag reason: got %q, want %q", got.Reason, openfeature.ErrorReason)
	}
}

func TestToEnvName(t *testing.T) {
	if got := toEnvName("greeting-style"); got != "GREETING_STYLE" {
		t.Fatalf("toEnvName = %q, want %q", got, "GREETING_STYLE")
	}
	if got := toEnvName("show-beta-banner"); got != "SHOW_BETA_BANNER" {
		t.Fatalf("toEnvName = %q, want %q", got, "SHOW_BETA_BANNER")
	}
}
