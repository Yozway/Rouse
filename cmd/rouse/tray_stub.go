//go:build android || (darwin && !cgo)

package main

import "github.com/yozway/rouse/internal/agent"

func runTray(hc *agent.HelperClient) { hc.Run() }
