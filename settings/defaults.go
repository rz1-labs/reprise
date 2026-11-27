package settings

import (
	"fmt"
	"strings"
)

func (s *Store) readDefaults(d Defaults) (*string, error) {
	out, stderr, err := s.R.Output("defaults", "read", d.Domain, d.Key)
	if err != nil {
		// defaults prints "does not exist" when the setting was never changed.
		if strings.Contains(string(stderr), "does not exist") {
			return nil, nil
		}
		return nil, fmt.Errorf("defaults read: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	v := strings.TrimSpace(string(out))
	return &v, nil
}

func (s *Store) writeDefaults(d Defaults, value *string) error {
	args := []string{"delete", d.Domain, d.Key}
	if value != nil {
		v := *value
		if d.Type == "bool" { // defaults read prints 1 or 0 for true or false
			switch v {
			case "1":
				v = "true"
			case "0":
				v = "false"
			}
		}
		args = []string{"write", d.Domain, d.Key, "-" + d.Type, v}
	}
	_, stderr, err := s.R.Output("defaults", args...)
	if err != nil && !(value == nil && strings.Contains(string(stderr), "does not exist")) {
		return fmt.Errorf("defaults %s: %w: %s", args[0], err, strings.TrimSpace(string(stderr)))
	}
	if d.Restart != "" {
		s.restarts = append(s.restarts, d.Restart)
	}
	return nil
}
