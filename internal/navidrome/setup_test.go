// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package navidrome

import "testing"

func TestSetupForms(t *testing.T) {
	d := Setup()
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		form            string
		public, secrets map[string]string
	}{
		{"password", map[string]string{"server": "https://music.invalid", "username": "user"}, map[string]string{"password": "fixture"}},
		{"api-key", map[string]string{"server": "https://music.invalid"}, map[string]string{"api_key": "fixture"}},
	} {
		values, e := d.Values(tc.form, tc.public, tc.secrets)
		if e != nil {
			t.Fatal(e)
		}
		s := Settings{Server: values["server"], Username: values["username"], Password: values["password"], APIKey: values["api_key"]}
		c, e := New(s)
		if e != nil {
			t.Fatal(e)
		}
		c.Close(t.Context())
	}
}
