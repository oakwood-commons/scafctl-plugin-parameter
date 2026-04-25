// Copyright 2025-2026 Oakwood Commons
// SPDX-License-Identifier: Apache-2.0

package parameter

import (
	"context"
	"errors"
	"net/http"
	"testing"

	sdkplugin "github.com/oakwood-commons/scafctl-plugin-sdk/plugin"
	sdkprovider "github.com/oakwood-commons/scafctl-plugin-sdk/provider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockHTTPClient is a mock HTTP client for testing.
type mockHTTPClient struct {
	Response *http.Response
	Err      error
}

func (m *mockHTTPClient) Get(_ context.Context, _ string) (*http.Response, error) {
	return m.Response, m.Err
}

// mockFileOps is a mock file operations for testing.
type mockFileOps struct {
	Content []byte
	Err     error
}

func (m *mockFileOps) ReadFile(_ string) ([]byte, error) {
	return m.Content, m.Err
}

func TestGetProviders(t *testing.T) {
	p := NewPlugin()
	providers, err := p.GetProviders(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{ProviderName}, providers)
}

func TestGetProviderDescriptor(t *testing.T) {
	p := NewPlugin()
	d, err := p.GetProviderDescriptor(context.Background(), ProviderName)
	require.NoError(t, err)
	assert.Equal(t, ProviderName, d.Name)
	assert.Equal(t, "CLI Parameters", d.DisplayName)
	assert.Equal(t, "v1", d.APIVersion)
	assert.NotNil(t, d.Schema)
	assert.Len(t, d.Capabilities, 1)
	assert.Equal(t, sdkprovider.CapabilityFrom, d.Capabilities[0])
	assert.NotEmpty(t, d.Examples)
}

func TestGetProviderDescriptor_UnknownProvider(t *testing.T) {
	p := NewPlugin()
	_, err := p.GetProviderDescriptor(context.Background(), "unknown")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown provider")
}

func TestExecuteProvider_StringParameter(t *testing.T) {
	p := NewPlugin()
	ctx := sdkprovider.WithParameters(context.Background(), map[string]any{
		"env": "prod",
	})

	output, err := p.ExecuteProvider(ctx, ProviderName, map[string]any{
		"key": "env",
	})

	require.NoError(t, err)
	assert.NotNil(t, output)
	assert.Equal(t, "prod", output.Data)
	assert.Equal(t, true, output.Metadata["exists"])
	assert.Equal(t, "string", output.Metadata["type"])
}

func TestExecuteProvider_MissingParameter(t *testing.T) {
	p := NewPlugin()
	ctx := sdkprovider.WithParameters(context.Background(), map[string]any{})

	_, err := p.ExecuteProvider(ctx, ProviderName, map[string]any{
		"key": "env",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not provided")
}

func TestExecuteProvider_NoKey(t *testing.T) {
	p := NewPlugin()
	ctx := sdkprovider.WithParameters(context.Background(), map[string]any{})

	_, err := p.ExecuteProvider(ctx, ProviderName, map[string]any{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "key is required")
}

func TestExecuteProvider_UnknownProvider(t *testing.T) {
	p := NewPlugin()
	_, err := p.ExecuteProvider(context.Background(), "unknown", map[string]any{"key": "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown provider")
}

func TestParseValue_Boolean(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"lowercase true", "true", true},
		{"uppercase TRUE", "TRUE", true},
		{"lowercase false", "false", false},
		{"uppercase FALSE", "FALSE", false},
		{"mixed case True", "True", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.parseValue(ctx, tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseValue_Integer(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	tests := []struct {
		name     string
		input    string
		expected int64
	}{
		{"positive", "42", 42},
		{"negative", "-10", -10},
		{"zero", "0", 0},
		{"large", "9999999", 9999999},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.parseValue(ctx, tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseValue_Float(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	tests := []struct {
		name     string
		input    string
		expected float64
	}{
		{"decimal", "3.14", 3.14},
		{"negative", "-2.5", -2.5},
		{"scientific", "1e10", 1e10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.parseValue(ctx, tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseValue_CSV(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{"simple list", "a,b,c", []string{"a", "b", "c"}},
		{"with spaces", "a, b, c", []string{"a", "b", "c"}},
		{"mixed", "us-east1,us-west1,eu-west1", []string{"us-east1", "us-west1", "eu-west1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.parseValue(ctx, tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseValue_QuotedString_NoCSVParsing(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	result, err := p.parseValue(ctx, `"a,b,c"`)
	require.NoError(t, err)
	assert.Equal(t, "a,b,c", result)
}

func TestParseValue_JSON_Object(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	result, err := p.parseValue(ctx, `{"key":"value","num":42}`)
	require.NoError(t, err)

	obj, ok := result.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "value", obj["key"])
	assert.Equal(t, float64(42), obj["num"])
}

func TestParseValue_JSON_Array(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	result, err := p.parseValue(ctx, `["a","b","c"]`)
	require.NoError(t, err)

	arr, ok := result.([]any)
	require.True(t, ok)
	assert.Len(t, arr, 3)
	assert.Equal(t, "a", arr[0])
}

func TestParseValue_FileProtocol(t *testing.T) {
	mockFile := &mockFileOps{
		Content: []byte("file content"),
	}

	p := NewPlugin(WithFileOps(mockFile))
	ctx := context.Background()

	result, err := p.parseValue(ctx, "file:///path/to/file.txt")
	require.NoError(t, err)
	assert.Equal(t, "file content", result)
}

func TestParseValue_FileProtocol_Error(t *testing.T) {
	mockFile := &mockFileOps{
		Err: errors.New("file not found"),
	}

	p := NewPlugin(WithFileOps(mockFile))
	ctx := context.Background()

	result, err := p.parseValue(ctx, "file:///path/to/missing.txt")
	require.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "failed to read file")
}

func TestParseValue_LiteralString(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"simple", "hello", "hello"},
		{"with spaces", "hello world", "hello world"},
		{"url-like but quoted", `"https://example.com"`, "https://example.com"},
		{"number-like string", "042x", "042x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.parseValue(ctx, tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseValue_Stdin_ShouldError(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	result, err := p.parseValue(ctx, "-")
	require.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "stdin value")
}

func TestParseValue_AlreadyParsed(t *testing.T) {
	p := NewPlugin()
	ctx := context.Background()

	// Non-string value should pass through.
	result, err := p.parseValue(ctx, []string{"a", "b", "c"})
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, result)
}

func TestExecuteProvider_DryRun(t *testing.T) {
	p := NewPlugin()
	ctx := sdkprovider.WithDryRun(context.Background(), true)
	ctx = sdkprovider.WithParameters(ctx, map[string]any{})

	output, err := p.ExecuteProvider(ctx, ProviderName, map[string]any{
		"key": "env",
	})

	require.NoError(t, err)
	assert.NotNil(t, output)
	assert.Equal(t, "[DRY-RUN] Not retrieved", output.Data)
	assert.True(t, output.Metadata["dryRun"].(bool))
}

func TestExecuteProvider_AlreadyParsedValue(t *testing.T) {
	p := NewPlugin()

	ctx := sdkprovider.WithParameters(context.Background(), map[string]any{
		"items": []string{"a", "b", "c"},
	})

	output, err := p.ExecuteProvider(ctx, ProviderName, map[string]any{
		"key": "items",
	})

	require.NoError(t, err)
	assert.NotNil(t, output)
	arr, ok := output.Data.([]string)
	require.True(t, ok)
	assert.Equal(t, []string{"a", "b", "c"}, arr)
}

func TestDetectType(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		expected string
	}{
		{"nil", nil, "null"},
		{"bool", true, "boolean"},
		{"int", 42, "integer"},
		{"int64", int64(42), "integer"},
		{"float64", 3.14, "float"},
		{"string", "hello", "string"},
		{"array", []string{"a", "b"}, "array"},
		{"map", map[string]any{"key": "value"}, "object"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detectType(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsQuoted(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"quoted", `"hello"`, true},
		{"not quoted", "hello", false},
		{"single char", `"a"`, true},
		{"empty quotes", `""`, true},
		{"one quote", `"hello`, false},
		{"trailing quote", `hello"`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isQuoted(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDescribeWhatIf(t *testing.T) {
	p := NewPlugin()

	tests := []struct {
		name     string
		input    map[string]any
		contains string
	}{
		{
			name:     "with key",
			input:    map[string]any{"key": "env"},
			contains: "parameter \"env\"",
		},
		{
			name:     "no key",
			input:    map[string]any{},
			contains: "parameter from CLI",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			desc, err := p.DescribeWhatIf(context.Background(), ProviderName, tt.input)
			require.NoError(t, err)
			assert.Contains(t, desc, tt.contains)
		})
	}
}

func TestDescribeWhatIf_UnknownProvider(t *testing.T) {
	p := NewPlugin()
	_, err := p.DescribeWhatIf(context.Background(), "unknown", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown provider")
}

func TestExecuteProviderStream_NotSupported(t *testing.T) {
	p := NewPlugin()
	err := p.ExecuteProviderStream(context.Background(), ProviderName, nil, nil)
	assert.ErrorIs(t, err, sdkplugin.ErrStreamingNotSupported)
}

func TestExtractDependencies(t *testing.T) {
	p := NewPlugin()
	deps, err := p.ExtractDependencies(context.Background(), ProviderName, nil)
	require.NoError(t, err)
	assert.Nil(t, deps)
}

func TestStopProvider(t *testing.T) {
	p := NewPlugin()
	err := p.StopProvider(context.Background(), ProviderName)
	require.NoError(t, err)
}

func TestPluginInterface(t *testing.T) {
	var _ sdkplugin.ProviderPlugin = (*Plugin)(nil)
}

func TestConfigureProvider(t *testing.T) {
	p := NewPlugin()
	err := p.ConfigureProvider(context.Background(), ProviderName, sdkplugin.ProviderConfig{})
	require.NoError(t, err)
}

func TestConfigureProvider_UnknownProvider(t *testing.T) {
	p := NewPlugin()
	err := p.ConfigureProvider(context.Background(), "unknown", sdkplugin.ProviderConfig{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown provider")
}
