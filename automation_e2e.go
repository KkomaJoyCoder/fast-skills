//go:build e2e

package main

// The native control tree and screenshot socket are available only in a
// deliberately opted-in end-to-end test binary, never the release app.
import _ "github.com/egoist/mygo/plugins/automation"
