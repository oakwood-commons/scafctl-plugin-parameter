// Copyright 2025-2026 Oakwood Commons
// SPDX-License-Identifier: Apache-2.0

package parameter

import (
	"context"
	"testing"

	sdkprovider "github.com/oakwood-commons/scafctl-plugin-sdk/provider"
)

func BenchmarkParameterProvider_Execute(b *testing.B) {
	p := NewPlugin()

	b.Run("simple_get", func(b *testing.B) {
		ctx := sdkprovider.WithParameters(context.Background(), map[string]any{
			"env":    "production",
			"region": "us-east-1",
		})
		inputs := map[string]any{
			"key": "env",
		}

		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_, _ = p.ExecuteProvider(ctx, ProviderName, inputs)
		}
	})

	b.Run("with_default", func(b *testing.B) {
		ctx := sdkprovider.WithParameters(context.Background(), map[string]any{
			"missing": "fallback-value",
		})
		inputs := map[string]any{
			"key": "missing",
		}

		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_, _ = p.ExecuteProvider(ctx, ProviderName, inputs)
		}
	})
}

func BenchmarkParameterProvider_DescribeWhatIf(b *testing.B) {
	p := NewPlugin()
	ctx := context.Background()
	inputs := map[string]any{
		"key": "env",
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, _ = p.DescribeWhatIf(ctx, ProviderName, inputs)
	}
}
