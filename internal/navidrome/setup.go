// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import "github.com/dfmpd/dfmpd-sdk/setup"

// Setup is static: inspecting forms performs no network or authentication work.
func Setup() setup.Descriptor {
	server := setup.Field{Name: "server", Label: "Server URL", Type: "url", Required: true}
	return setup.Descriptor{Version: setup.Version, Name: PluginID, Label: "Navidrome", Forms: []setup.Form{
		{ID: "password", Label: "Username and password", Fields: []setup.Field{server, {Name: "username", Label: "Username", Type: "text", Required: true}, {Name: "password", Label: "Password", Type: "secret", Required: true}}},
		{ID: "api-key", Label: "API key", Fields: []setup.Field{server, {Name: "api_key", Label: "API key", Type: "secret", Required: true}}},
	}}
}
