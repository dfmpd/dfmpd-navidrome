// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// dfmpd-navidrome serves connector protocol v2 over stdin/stdout.
package main

import (
	"context"
	"fmt"
	"github.com/dfmpd/dfmpd-navidrome/internal/navidrome"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "dfmpd-navidrome accepts settings through plugin.initialize")
		os.Exit(2)
	}
	ctx, done := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer done()
	if e := protocol.ServeDescribed(ctx, os.Stdin, os.Stdout, navidrome.PluginID, navidrome.Setup(), navidrome.Open); e != nil {
		// Do not print raw transport/server errors or configuration.
		fmt.Fprintln(os.Stderr, "Navidrome connector session ended with an error")
		os.Exit(1)
	}
}
