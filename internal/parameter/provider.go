// Package parameter implements the parameter provider plugin.
//
// The parameter provider gives access to CLI parameters passed via -r/--resolver
// flags. It supports type-aware parsing including booleans, integers, floats,
// JSON objects/arrays, CSV lists, file:// protocol, and HTTP/HTTPS URLs.
package parameter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/go-logr/logr"
	"github.com/google/jsonschema-go/jsonschema"
	upstreamhttpc "github.com/oakwood-commons/httpc"
	sdkplugin "github.com/oakwood-commons/scafctl-plugin-sdk/plugin"
	sdkprovider "github.com/oakwood-commons/scafctl-plugin-sdk/provider"
	sdkhelper "github.com/oakwood-commons/scafctl-plugin-sdk/provider/schemahelper"
)

const (
	// ProviderName is the unique identifier for this provider.
	ProviderName = "parameter"

	// Version is the provider version.
	Version = "1.0.0"

	// Default HTTP client settings.
	defaultHTTPTimeout      = 30 * time.Second
	defaultHTTPRetryMax     = 3
	defaultHTTPRetryWaitMin = 1 * time.Second
	defaultHTTPRetryWaitMax = 30 * time.Second
	defaultMaxKeyLength     = 256
	defaultKeyPattern       = `^[A-Za-z_][A-Za-z0-9_.\-]*$`
)

// HTTPClient defines the interface for HTTP operations.
type HTTPClient interface {
	Get(ctx context.Context, url string) (*http.Response, error)
}

// defaultHTTPClient wraps the upstream httpc.Client.
type defaultHTTPClient struct {
	client *upstreamhttpc.Client
}

func (d *defaultHTTPClient) Get(ctx context.Context, url string) (*http.Response, error) {
	return d.client.Get(ctx, url)
}

// FileOps defines the interface for file operations.
type FileOps interface {
	ReadFile(path string) ([]byte, error)
}

// defaultFileOps provides real file operations.
type defaultFileOps struct{}

func (d *defaultFileOps) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path)) //nolint:gosec // path is from trusted plugin configuration
}

// Plugin implements the scafctl ProviderPlugin interface.
type Plugin struct {
	httpClient      HTTPClient
	fileOps         FileOps
	allowPrivateIPs bool
}

// Option is a functional option for configuring Plugin.
type Option func(*Plugin)

// WithHTTPClient sets a custom HTTP client for the provider.
func WithHTTPClient(client HTTPClient) Option {
	return func(p *Plugin) {
		p.httpClient = client
	}
}

// WithFileOps sets custom file operations for the provider.
func WithFileOps(ops FileOps) Option {
	return func(p *Plugin) {
		p.fileOps = ops
	}
}

// NewPlugin creates a new parameter plugin instance.
func NewPlugin(opts ...Option) *Plugin {
	p := &Plugin{
		httpClient: &defaultHTTPClient{client: upstreamhttpc.NewClient(&upstreamhttpc.ClientConfig{
			Timeout:           defaultHTTPTimeout,
			RetryMax:          defaultHTTPRetryMax,
			RetryWaitMin:      defaultHTTPRetryWaitMin,
			RetryWaitMax:      defaultHTTPRetryWaitMax,
			EnableCache:       false,
			EnableCompression: true,
		})},
		fileOps: &defaultFileOps{},
	}

	for _, opt := range opts {
		opt(p)
	}

	return p
}

// GetProviders returns the list of providers exposed by this plugin.
//
//nolint:revive // ctx required by interface
func (p *Plugin) GetProviders(_ context.Context) ([]string, error) {
	return []string{ProviderName}, nil
}

// GetProviderDescriptor returns the descriptor for the named provider.
//
//nolint:revive // ctx required by interface
func (p *Plugin) GetProviderDescriptor(_ context.Context, providerName string) (*sdkprovider.Descriptor, error) {
	if providerName != ProviderName {
		return nil, fmt.Errorf("unknown provider: %s", providerName)
	}

	maxKeyLen := defaultMaxKeyLength

	return &sdkprovider.Descriptor{
		Name:        ProviderName,
		DisplayName: "CLI Parameters",
		Description: "Provider for accessing CLI parameters passed via -r/--resolver flags",
		APIVersion:  "v1",
		Version:     semver.MustParse(Version),
		Category:    "system",
		Tags:        []string{"parameter", "resolver", "input", "cli"},
		Capabilities: []sdkprovider.Capability{
			sdkprovider.CapabilityFrom,
		},
		Schema: sdkhelper.ObjectSchema([]string{"key"}, map[string]*jsonschema.Schema{
			"key": sdkhelper.StringProp("Name of the parameter to retrieve (exact match)",
				sdkhelper.WithMaxLength(maxKeyLen),
				sdkhelper.WithPattern(defaultKeyPattern),
				sdkhelper.WithExample("env")),
		}),
		OutputSchemas: map[sdkprovider.Capability]*jsonschema.Schema{
			sdkprovider.CapabilityFrom: sdkhelper.ObjectSchema(nil, map[string]*jsonschema.Schema{
				"value":  sdkhelper.AnyProp("The parameter value (typed based on parsing rules)", sdkhelper.WithExample("prod")),
				"exists": sdkhelper.BoolProp("Whether the parameter was provided via CLI", sdkhelper.WithExample(true)),
				"type":   sdkhelper.StringProp("Detected type of the value", sdkhelper.WithExample("string")),
			}),
		},
		Examples: []sdkprovider.Example{
			{
				Name:        "Get string parameter",
				Description: "Retrieve a string parameter from CLI",
				YAML:        "provider: parameter\ninputs:\n  key: env",
			},
			{
				Name:        "Get array parameter",
				Description: "Retrieve a comma-separated list as an array",
				YAML:        "provider: parameter\ninputs:\n  key: regions",
			},
			{
				Name:        "Get boolean parameter",
				Description: "Retrieve a boolean parameter from CLI",
				YAML:        "provider: parameter\ninputs:\n  key: dryRun",
			},
		},
	}, nil
}

// ConfigureProvider stores host-side configuration.
func (p *Plugin) ConfigureProvider(_ context.Context, providerName string, cfg sdkplugin.ProviderConfig) error {
	if providerName != ProviderName {
		return fmt.Errorf("unknown provider: %s", providerName)
	}

	// Check if host allows private IPs for HTTP fetches.
	if raw, ok := cfg.Settings["allowPrivateIPs"]; ok {
		var allow bool
		if err := json.Unmarshal(raw, &allow); err == nil {
			p.allowPrivateIPs = allow
		}
	}

	return nil
}

// ExecuteProvider retrieves a parameter from the context.
func (p *Plugin) ExecuteProvider(ctx context.Context, providerName string, input map[string]any) (*sdkprovider.Output, error) {
	if providerName != ProviderName {
		return nil, fmt.Errorf("unknown provider: %s", providerName)
	}

	lgr := logr.FromContextOrDiscard(ctx)
	lgr.V(1).Info("executing provider", "provider", ProviderName)

	key, ok := input["key"].(string)
	if !ok || key == "" {
		return nil, fmt.Errorf("%s: key is required and must be a string", ProviderName)
	}

	// Get parameters from context.
	params, ok := sdkprovider.ParametersFromContext(ctx)
	if !ok {
		params = make(map[string]any)
	}

	// Check for dry-run mode.
	if dryRun := sdkprovider.DryRunFromContext(ctx); dryRun {
		return executeDryRun(key)
	}

	// Look up the parameter.
	rawValue, exists := params[key]
	if !exists {
		return nil, fmt.Errorf("%s: parameter %q not provided", ProviderName, key)
	}

	// Parse the value according to precedence rules.
	parsedValue, err := p.parseValue(ctx, rawValue)
	if err != nil {
		return nil, fmt.Errorf("%s: failed to parse parameter %q: %w", ProviderName, key, err)
	}

	lgr.V(1).Info("provider completed", "provider", ProviderName)
	return &sdkprovider.Output{
		Data: parsedValue,
		Metadata: map[string]any{
			"exists": true,
			"type":   detectType(parsedValue),
		},
	}, nil
}

// DescribeWhatIf returns a description of what the provider would do.
//
//nolint:revive // ctx required by interface
func (p *Plugin) DescribeWhatIf(_ context.Context, providerName string, input map[string]any) (string, error) {
	if providerName != ProviderName {
		return "", fmt.Errorf("unknown provider: %s", providerName)
	}

	key, _ := input["key"].(string)
	if key != "" {
		return fmt.Sprintf("Would retrieve parameter %q from CLI resolver flags", key), nil
	}
	return "Would retrieve a parameter from CLI resolver flags", nil
}

// ExecuteProviderStream is not supported by the parameter provider.
//
//nolint:revive // all params required by interface
func (p *Plugin) ExecuteProviderStream(_ context.Context, _ string, _ map[string]any, _ func(sdkplugin.StreamChunk)) error {
	return sdkplugin.ErrStreamingNotSupported
}

// ExtractDependencies returns resolver keys this input depends on.
//
//nolint:revive // all params required by interface
func (p *Plugin) ExtractDependencies(_ context.Context, _ string, _ map[string]any) ([]string, error) {
	return nil, nil
}

// StopProvider performs cleanup for the named provider.
//
//nolint:revive // all params required by interface
func (p *Plugin) StopProvider(_ context.Context, _ string) error {
	return nil
}

// parseValue applies the parsing precedence rules to a parameter value.
func (p *Plugin) parseValue(ctx context.Context, value any) (any, error) {
	// If value is already parsed (not a string), return as-is.
	str, ok := value.(string)
	if !ok {
		return value, nil
	}

	// 1. Stdin check (should already be resolved at CLI init).
	if str == "-" {
		return nil, fmt.Errorf("stdin value '-' should have been resolved during CLI initialization")
	}

	// 2. File protocol.
	if strings.HasPrefix(str, "file://") {
		path := strings.TrimPrefix(str, "file://")
		content, err := p.fileOps.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read file %q: %w", path, err)
		}
		return string(content), nil
	}

	// 3. HTTP protocol.
	if strings.HasPrefix(str, "http://") || strings.HasPrefix(str, "https://") {
		// Block requests to private/loopback/link-local IP addresses unless explicitly permitted.
		if !p.allowPrivateIPs {
			if err := upstreamhttpc.ValidateURLNotPrivate(str); err != nil {
				return nil, fmt.Errorf("resolver parameter URL blocked: %w", err)
			}
		}
		resp, err := p.httpClient.Get(ctx, str)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch URL %q: %w", str, err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP request to %q failed with status %d", str, resp.StatusCode)
		}

		content, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read response from %q: %w", str, err)
		}
		return string(content), nil
	}

	// 4. JSON parse.
	if strings.HasPrefix(str, "{") || strings.HasPrefix(str, "[") {
		var result any
		if err := json.Unmarshal([]byte(str), &result); err == nil {
			return result, nil
		}
	}

	// 5. Boolean parse.
	lowerStr := strings.ToLower(str)
	if lowerStr == "true" {
		return true, nil
	}
	if lowerStr == "false" {
		return false, nil
	}

	// 6. Number parse.
	if intVal, err := strconv.ParseInt(str, 10, 64); err == nil {
		return intVal, nil
	}
	if floatVal, err := strconv.ParseFloat(str, 64); err == nil {
		return floatVal, nil
	}

	// 7. CSV detection (no surrounding quotes and contains comma).
	if strings.Contains(str, ",") && !isQuoted(str) {
		parts := strings.Split(str, ",")
		result := make([]string, len(parts))
		for i, part := range parts {
			result[i] = strings.TrimSpace(part)
		}
		return result, nil
	}

	// 8. Literal string (fallback).
	if isQuoted(str) {
		return strings.Trim(str, `"`), nil
	}

	return str, nil
}

// isQuoted checks if a string is surrounded by double quotes.
func isQuoted(s string) bool {
	return len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"'
}

// detectType returns a string describing the type of a value.
func detectType(value any) string {
	if value == nil {
		return "null"
	}

	switch value.(type) {
	case bool:
		return "boolean"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return "integer"
	case float32, float64:
		return "float"
	case string:
		return "string"
	case []any, []string:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "unknown"
	}
}

func executeDryRun(key string) (*sdkprovider.Output, error) {
	return &sdkprovider.Output{
		Data: "[DRY-RUN] Not retrieved",
		Metadata: map[string]any{
			"dryRun": true,
			"key":    key,
			"exists": false,
			"type":   "unknown",
		},
	}, nil
}
