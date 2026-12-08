package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// field is one field of a JSON object, in the order of the file.
type field struct {
	name  string
	value json.RawMessage
}

// moveConfig moves a config of an older shape to the new one, and keeps the
// order of its fields. It returns nil when raw is in the new shape, and else
// the moved config and a list of what changed:
//   - "mode": "desktop" becomes a "window" block, and "mode": "embed" goes;
//   - the "android" and "ios" blocks go;
//   - "assets.embed" is true, as an older build embedded the assets.
func moveConfig(raw []byte) ([]byte, []string, error) {
	fields, err := readObject(raw)
	if err != nil {
		return nil, nil, err
	}
	has := func(name string) bool {
		return slices.ContainsFunc(fields, func(f field) bool { return f.name == name })
	}
	if !slices.ContainsFunc(fields, func(f field) bool { return config.IsOldField(f.name) }) {
		return nil, nil, nil
	}

	var moved []field
	var changes []string
	const embedded = `"assets.embed" is true, so the build stays one file`
	for _, f := range fields {
		switch f.name {
		case "mode":
			var mode string
			if err := json.Unmarshal(f.value, &mode); err != nil {
				return nil, nil, fmt.Errorf("mode: %w", err)
			}
			if mode == "desktop" && !has("window") {
				moved = append(moved, field{"window", json.RawMessage("{}")})
			}
			if mode == "desktop" {
				changes = append(changes, `"mode": "desktop" is now the "window" block`)
			} else {
				changes = append(changes, `"mode" went: a config with no "window" block builds a server`)
			}
		case "android", "ios":
			changes = append(changes, fmt.Sprintf("the %s block went: laravel-pack builds nothing for %s yet", f.name, f.name))
		case "assets":
			assets, err := readObject(f.value)
			if err != nil {
				return nil, nil, fmt.Errorf("assets: %w", err)
			}
			if !slices.ContainsFunc(assets, func(a field) bool { return a.name == "embed" }) {
				assets = append(assets, field{"embed", json.RawMessage("true")})
				changes = append(changes, embedded)
			}
			moved = append(moved, field{"assets", writeObject(assets)})
		default:
			moved = append(moved, f)
		}
	}
	if !has("assets") {
		at := len(moved)
		if i := slices.IndexFunc(moved, func(f field) bool { return f.name == "icon" }); i >= 0 {
			at = i + 1
		}
		moved = slices.Insert(moved, at, field{"assets", json.RawMessage(`{"embed": true}`)})
		changes = append(changes, embedded)
	}

	var out bytes.Buffer
	if err := json.Indent(&out, writeObject(moved), "", "  "); err != nil {
		return nil, nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), changes, nil
}

// readObject reads the fields of a JSON object, in order.
func readObject(raw []byte) ([]field, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("is not a JSON object")
	}
	var fields []field
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields = append(fields, field{token.(string), value})
	}
	return fields, nil
}

// writeObject writes fields as a JSON object, in order.
func writeObject(fields []field) json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			out.WriteByte(',')
		}
		name, _ := json.Marshal(f.name)
		out.Write(name)
		out.WriteByte(':')
		out.Write(f.value)
	}
	out.WriteByte('}')
	return out.Bytes()
}
