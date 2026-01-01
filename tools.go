//go:build tools
// +build tools

// This file tracks tool dependencies for go mod vendor
// See: https://github.com/golang/go/wiki/Modules#how-can-i-track-tool-dependencies-for-a-module
package tools

import (
	_ "github.com/mailru/easyjson/easyjson"
	_ "github.com/ethereum/go-ethereum/cmd/abigen"
)