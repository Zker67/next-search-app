package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Tool is a command that the server offers.
type Tool struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Positional  string   `json:"positional"` // the parameter written without its name, or ""
	Examples    []string `json:"examples"`
	Counted     bool     `json:"counted"` // each use counts towards the daily limit
	Input       Schema   `json:"inputSchema"`
}

func (t Tool) has(param string) bool {
	_, ok := t.Input.get(param)
	return ok
}

// Schema is the part of JSON Schema that the server uses.
type Schema struct {
	Type        string     `json:"type"`
	Description string     `json:"description"`
	Default     any        `json:"default"`
	Enum        []any      `json:"enum"`
	Minimum     *float64   `json:"minimum"`
	Maximum     *float64   `json:"maximum"`
	MaxItems    *int       `json:"maxItems"`
	Items       *Schema    `json:"items"`
	Properties  Properties `json:"properties"`
	Required    []string   `json:"required"`
}

type Property struct {
	Name string
	Schema
}

// Properties keeps the order of the server, the one help shows.
type Properties []Property

func (p *Properties) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return fmt.Errorf("properties: want an object: %v", err)
	}
	*p = nil
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return err
		}
		one := Property{Name: name.(string)}
		if err := d.Decode(&one.Schema); err != nil {
			return err
		}
		*p = append(*p, one)
	}
	return nil
}

func (s Schema) get(name string) (Property, bool) {
	i := slices.IndexFunc(s.Properties, func(p Property) bool { return p.Name == name })
	if name == "" || i < 0 {
		return Property{}, false
	}
	return s.Properties[i], true
}

// notes tells what a value may be, after its description.
func (s Schema) notes() string {
	var notes []string
	if len(s.Enum) > 0 {
		var words []string
		for _, v := range s.Enum {
			words = append(words, fmt.Sprint(v))
		}
		notes = append(notes, "可选 "+strings.Join(words, "、"))
	}
	if s.Minimum != nil && s.Maximum != nil {
		notes = append(notes, fmt.Sprintf("%v–%v", *s.Minimum, *s.Maximum))
	}
	if s.Default != nil && s.Default != false {
		notes = append(notes, fmt.Sprintf("默认 %v", s.Default))
	}
	if len(notes) == 0 {
		return ""
	}
	return "（" + strings.Join(notes, "，") + "）"
}

// managed parameters are filled in by the program, not by the user.
func managed(param string) bool { return param == "waitSeconds" || param == "requestId" }

func kebab(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsUpper(r) {
			b.WriteByte('-')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

type catalog struct {
	Tools []Tool `json:"tools"`
	fresh bool   // came from the server just now
}

func (c catalog) find(name string) (Tool, bool) {
	i := slices.IndexFunc(c.Tools, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return c.Tools[i], true
}

// builtin is the list when this version was made, for help before signing in
// or without a network. Written by export:agent-catalog of next-search.
//
//go:embed catalog.json
var builtin []byte

const catalogAge = 10 * time.Minute

// catalog returns the tools there are: those kept from the server unless they
// are old or refresh is set, or the best list at hand when it cannot be asked.
func (a *App) catalog(ctx context.Context, refresh bool) catalog {
	var list catalog
	file := catalogFile()
	kept, _ := os.ReadFile(file)
	info, err := os.Stat(file)
	if err == nil && !refresh && time.Since(info.ModTime()) < catalogAge && json.Unmarshal(kept, &list) == nil && len(list.Tools) > 0 {
		return list
	}
	if client, err := a.client(); err == nil {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if raw, err := client.get(ctx, "/api/agent/tools"); err == nil && json.Unmarshal(raw, &list) == nil && len(list.Tools) > 0 {
			_ = writeFile(file, raw)
			list.fresh = true
			return list
		}
	}
	for _, raw := range [][]byte{kept, builtin} {
		list = catalog{}
		if json.Unmarshal(raw, &list) == nil && len(list.Tools) > 0 {
			return list
		}
	}
	return list
}

// catalogFile is per server, which may be another version.
func catalogFile() string {
	dir := os.Getenv(dirEnv)
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(cache, "next-search-cli")
	}
	return filepath.Join(dir, fmt.Sprintf("tools-%.4x.json", sha256.Sum256([]byte(serverURL()))))
}

// writeFile writes a file only this user can read, whole or not at all.
func writeFile(file string, data []byte) error {
	if file == "" {
		return os.ErrNotExist
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
