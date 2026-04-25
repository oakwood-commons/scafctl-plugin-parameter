// Package main is the entry point for the scafctl-plugin-parameter plugin.
package main

import (
	"github.com/oakwood-commons/scafctl-plugin-parameter/internal/parameter"

	sdkplugin "github.com/oakwood-commons/scafctl-plugin-sdk/plugin"
)

func main() {
	sdkplugin.Serve(parameter.NewPlugin())
}
