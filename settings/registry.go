package settings

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// regLine matches a value line printed by "reg query", like:
//
//	AppsUseLightTheme    REG_DWORD    0x0
var regLine = regexp.MustCompile(`^\s*(.+?)\s+(REG_[A-Z_]+)\s*(.*)$`)

func (s *Store) readRegistry(r Registry) (*string, error) {
	out, stderr, err := s.R.Output("reg", "query", r.Key, "/v", r.Value)
	if err != nil {
		// reg prints "unable to find" when the key or value doesn't exist.
		if strings.Contains(strings.ToLower(string(out)+string(stderr)), "unable to find") {
			return nil, nil
		}
		return nil, fmt.Errorf("reg query: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return parseRegQuery(string(out), r.Value)
}

func parseRegQuery(out, name string) (*string, error) {
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		m := regLine.FindStringSubmatch(l)
		if m != nil && strings.EqualFold(m[1], name) {
			v := strings.TrimSpace(m[3])
			return &v, nil
		}
	}
	return nil, nil
}

func (s *Store) writeRegistry(r Registry, value *string) error {
	s.registryChanged = true
	if value == nil {
		_, stderr, err := s.R.Output("reg", "delete", r.Key, "/v", r.Value, "/f")
		if err != nil && !strings.Contains(strings.ToLower(string(stderr)), "unable to find") {
			return fmt.Errorf("reg delete: %w: %s", err, strings.TrimSpace(string(stderr)))
		}
		return nil
	}
	data := *value
	if r.Type == "REG_DWORD" {
		n, err := parseNumber(data)
		if err != nil {
			return fmt.Errorf("%s isn't a number: %q", r.Value, data)
		}
		data = strconv.FormatUint(n, 10)
	}
	_, stderr, err := s.R.Output("reg", "add", r.Key, "/v", r.Value, "/t", r.Type, "/d", data, "/f")
	if err != nil {
		return fmt.Errorf("reg add: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return nil
}

// parseNumber reads numbers written as 0x1F (hexadecimal) or 31.
func parseNumber(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "0x") {
		return strconv.ParseUint(s[2:], 16, 32)
	}
	return strconv.ParseUint(s, 10, 32)
}
