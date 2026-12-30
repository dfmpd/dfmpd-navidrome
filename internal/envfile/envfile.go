// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package envfile loads development credentials without shell evaluation.
// Production connector settings arrive through plugin.initialize instead.
package envfile

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

func Read(path string) (map[string]string, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, errors.New("cannot open credentials file")
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 65536 {
		return nil, errors.New("credentials file must be a regular file with mode 0600 and at most 64 KiB")
	}
	data, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil || len(data) > 65536 {
		return nil, errors.New("cannot read bounded credentials file")
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	result := map[string]string{}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || key == "" {
			return nil, errors.New("invalid credentials file")
		}
		for i, c := range key {
			if !(c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || i > 0 && c >= '0' && c <= '9') {
				return nil, errors.New("invalid environment key")
			}
		}
		if _, ok := result[key]; ok {
			return nil, errors.New("duplicate environment key")
		}
		if strings.HasPrefix(value, "'") {
			if len(value) < 2 || !strings.HasSuffix(value, "'") {
				return nil, errors.New("invalid quoted value")
			}
			value = value[1 : len(value)-1]
		} else if strings.HasPrefix(value, "\"") {
			var e error
			value, e = strconv.Unquote(value)
			if e != nil {
				return nil, errors.New("invalid quoted value")
			}
		}
		result[key] = value
	}
	if scanner.Err() != nil {
		return nil, errors.New("cannot read credentials file")
	}
	return result, nil
}
