package flags

import (
	"context"
	"os"
	"strconv"

	"github.com/open-feature/go-sdk/openfeature"
)

// envProvider is a minimal OpenFeature provider that reads flags straight from
// environment variables, so the app runs with no flag server. A flag named
// "greeting-style" is read from FLAG_GREETING_STYLE.
//
// Part 5 swaps this for a real provider (flagd/Flipt) to get runtime toggling
// without a redeploy. The point is that the *evaluation* code in flags.go does
// not change when the provider does — that indirection is the OpenFeature
// contract.
type envProvider struct{}

func (envProvider) Metadata() openfeature.Metadata {
	return openfeature.Metadata{Name: "env"}
}

func (envProvider) Hooks() []openfeature.Hook { return nil }

// envKey maps a flag name to its environment variable.
func envKey(flag string) string {
	return "FLAG_" + toEnvName(flag)
}

func (envProvider) BooleanEvaluation(_ context.Context, flag string, defaultValue bool, _ openfeature.FlattenedContext) openfeature.BoolResolutionDetail {
	raw := os.Getenv(envKey(flag))
	if raw == "" {
		return openfeature.BoolResolutionDetail{
			Value:                    defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.DefaultReason},
		}
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return openfeature.BoolResolutionDetail{
			Value: defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
				ResolutionError: openfeature.NewTypeMismatchResolutionError(err.Error()),
				Reason:          openfeature.ErrorReason,
			},
		}
	}
	return openfeature.BoolResolutionDetail{
		Value:                    v,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.StaticReason, Variant: raw},
	}
}

func (envProvider) StringEvaluation(_ context.Context, flag string, defaultValue string, _ openfeature.FlattenedContext) openfeature.StringResolutionDetail {
	raw := os.Getenv(envKey(flag))
	if raw == "" {
		return openfeature.StringResolutionDetail{
			Value:                    defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.DefaultReason},
		}
	}
	return openfeature.StringResolutionDetail{
		Value:                    raw,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.StaticReason, Variant: raw},
	}
}

func (envProvider) IntEvaluation(_ context.Context, flag string, defaultValue int64, _ openfeature.FlattenedContext) openfeature.IntResolutionDetail {
	raw := os.Getenv(envKey(flag))
	if raw == "" {
		return openfeature.IntResolutionDetail{
			Value:                    defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.DefaultReason},
		}
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return openfeature.IntResolutionDetail{
			Value: defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
				ResolutionError: openfeature.NewTypeMismatchResolutionError(err.Error()),
				Reason:          openfeature.ErrorReason,
			},
		}
	}
	return openfeature.IntResolutionDetail{
		Value:                    v,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.StaticReason, Variant: raw},
	}
}

func (envProvider) FloatEvaluation(_ context.Context, flag string, defaultValue float64, _ openfeature.FlattenedContext) openfeature.FloatResolutionDetail {
	raw := os.Getenv(envKey(flag))
	if raw == "" {
		return openfeature.FloatResolutionDetail{
			Value:                    defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.DefaultReason},
		}
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return openfeature.FloatResolutionDetail{
			Value: defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{
				ResolutionError: openfeature.NewTypeMismatchResolutionError(err.Error()),
				Reason:          openfeature.ErrorReason,
			},
		}
	}
	return openfeature.FloatResolutionDetail{
		Value:                    v,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.StaticReason, Variant: raw},
	}
}

func (envProvider) ObjectEvaluation(_ context.Context, flag string, defaultValue any, _ openfeature.FlattenedContext) openfeature.InterfaceResolutionDetail {
	raw := os.Getenv(envKey(flag))
	if raw == "" {
		return openfeature.InterfaceResolutionDetail{
			Value:                    defaultValue,
			ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.DefaultReason},
		}
	}
	return openfeature.InterfaceResolutionDetail{
		Value:                    raw,
		ProviderResolutionDetail: openfeature.ProviderResolutionDetail{Reason: openfeature.StaticReason, Variant: raw},
	}
}

// toEnvName converts a kebab-case flag name to SCREAMING_SNAKE_CASE.
func toEnvName(s string) string {
	b := make([]byte, 0, len(s)+4)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '-':
			b = append(b, '_')
		case c >= 'a' && c <= 'z':
			b = append(b, c-('a'-'A'))
		default:
			b = append(b, c)
		}
	}
	return string(b)
}
