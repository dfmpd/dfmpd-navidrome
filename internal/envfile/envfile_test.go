// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package envfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateLiteralFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	content := "# comment\nexport NAVIDROME_URL=https://example.invalid\nNAVIDROME_USERNAME='user'\nNAVIDROME_PASSWORD=\"literal $HOME # value\"\n"
	if e := os.WriteFile(p, []byte(content), 0600); e != nil {
		t.Fatal(e)
	}
	v, e := Read(p)
	if e != nil || v["NAVIDROME_PASSWORD"] != "literal $HOME # value" {
		t.Fatal("literal settings changed", e)
	}
	if e := os.Chmod(p, 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := Read(p); e == nil {
		t.Fatal("public credentials accepted")
	}
	for _, raw := range []string{"A=1\nA=2\n", "invalid line", "1KEY=value", "A='unterminated"} {
		os.WriteFile(p, []byte(raw), 0600)
		os.Chmod(p, 0600)
		if _, e := Read(p); e == nil {
			t.Fatal("invalid file accepted")
		}
	}
}
