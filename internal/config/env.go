package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Env holds the env defaults: settings that are not secret, which the binary
// embeds. The config gives them as an object, or as the path of a file in the
// .env format.
type Env struct {
	Values map[string]string
	// File is the path of the env file, from the root of the app, or "".
	File string
}

func (e *Env) UnmarshalJSON(data []byte) error {
	var file string
	if err := json.Unmarshal(data, &file); err == nil {
		e.File = cleanPath(file, "")
		return nil
	}
	return json.Unmarshal(data, &e.Values)
}

func (e Env) MarshalJSON() ([]byte, error) {
	if e.File != "" {
		return json.Marshal(e.File)
	}
	return json.Marshal(e.Values)
}

// check adds a problem for each value that breaks a rule, and for a file that
// is .env itself, which holds the app key and the secrets.
func (e Env) check(add func(field, rule string)) {
	if e.File != "" {
		// macOS and Windows match file names in any case.
		if strings.EqualFold(path.Base(e.File), ".env") {
			add("env", "is .env, which holds the app key and the secrets, and the binary would show them: use a file of defaults, such as .env.desktop")
		}
		return
	}
	for _, name := range slices.Sorted(maps.Keys(e.Values)) {
		if rule := envRule(name, e.Values[name]); rule != "" {
			add("env."+name, rule)
		}
	}
}

// EnvDefaults returns the env defaults. For an env file, it reads the file
// with read, and checks each line.
func (c Config) EnvDefaults(read func(name string) ([]byte, error)) (map[string]string, error) {
	if c.Env.File == "" {
		return maps.Clone(c.Env.Values), nil
	}
	data, err := read(c.Env.File)
	if err != nil {
		return nil, fmt.Errorf("env: %w", err)
	}
	return parseEnvFile(c.Env.File, data)
}

// parseEnvFile reads lines of NAME=value. A line that starts with # is a
// comment. A value in single or double quotes is taken as it is; an unquoted
// value ends at " #".
func parseEnvFile(name string, data []byte) (map[string]string, error) {
	values := map[string]string{}
	var problems []error
	for i, line := range bytes.Split(data, []byte("\n")) {
		text := strings.TrimSpace(string(line))
		at := fmt.Sprintf("%s:%d", name, i+1)
		if comment, found := strings.CutPrefix(text, "#"); found {
			// A Go binary embeds the file as it is, so a secret in a comment
			// ships too.
			key, value, ok := strings.Cut(comment, "=")
			key = strings.TrimSpace(key)
			if ok && envNamePattern.MatchString(key) {
				if rule := envRule(key, envValue(strings.TrimSpace(value))); rule != "" {
					problems = append(problems, fmt.Errorf("%s: a comment holds %s, which %s", at, key, rule))
				}
			}
			continue
		}
		if text == "" {
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		key = strings.TrimSpace(key)
		if !ok {
			problems = append(problems, fmt.Errorf("%s: is not NAME=value", at))
			continue
		}
		value = envValue(strings.TrimSpace(value))
		if rule := envRule(key, value); rule != "" {
			problems = append(problems, fmt.Errorf("%s: %s %s", at, key, rule))
			continue
		}
		values[key] = value
	}
	return values, errors.Join(problems...)
}

func envValue(value string) string {
	for _, quote := range []string{`"`, `'`} {
		if len(value) >= 2 && strings.HasPrefix(value, quote) {
			if end := strings.Index(value[1:], quote); end >= 0 {
				return value[1 : end+1]
			}
		}
	}
	if comment := strings.Index(value, " #"); comment >= 0 {
		value = value[:comment]
	}
	return strings.TrimSpace(value)
}
