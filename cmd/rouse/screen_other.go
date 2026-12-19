//go:build !windows

package main

import "github.com/yozway/rouse/internal/agent"

func startScreenHelper(*agent.Agent) {}
func runScreenHelper()               {}
