package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// defaultWait stays under the two minutes after which Claude Code gives up on
// a command.
const defaultWait = 100 * time.Second

const maxStdin = 256 << 10

// call is a command line understood.
type call struct {
	input     map[string]any
	wait      time.Duration
	json      bool
	readStdin bool
}

func parse(t Tool, args []string, stdin io.Reader) (call, error) {
	c := call{input: map[string]any{}, wait: defaultWait}
	var words []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
			continue
		}
		flag, value, inline := strings.Cut(arg, "=")
		next := func() error {
			if inline {
				return nil
			}
			if i++; i >= len(args) {
				return fmt.Errorf("%s 缺少值", flag)
			}
			value = args[i]
			return nil
		}
		switch {
		case flag == "--json" && !inline:
			c.json = true
			continue
		case flag == "--wait" && t.has("waitSeconds"):
			if err := next(); err != nil {
				return c, err
			}
			seconds, err := strconv.Atoi(value)
			if err != nil || seconds < 0 || seconds > 3600 {
				return c, errors.New("--wait 要写 0–3600 的秒数")
			}
			c.wait = time.Duration(seconds) * time.Second
			continue
		}
		at := slices.IndexFunc(t.Input.Properties, func(p Property) bool { return !managed(p.Name) && "--"+kebab(p.Name) == flag })
		if at < 0 {
			return c, fmt.Errorf("没有 %s 这个参数", flag)
		}
		p := t.Input.Properties[at]
		if p.Type == "boolean" {
			on, err := strconv.ParseBool(value)
			if inline && err != nil {
				return c, fmt.Errorf("%s 只能是 true 或 false", flag)
			}
			c.input[p.Name] = on || !inline
			continue
		}
		if err := next(); err != nil {
			return c, err
		}
		if err := c.set(p, flag, value); err != nil {
			return c, err
		}
	}

	if len(words) > 0 {
		p, ok := t.Input.get(t.Positional)
		if !ok {
			return c, fmt.Errorf("多余的内容 %s", words[0])
		}
		switch {
		case p.Type == "array":
			for _, word := range words {
				if err := c.set(p, p.Name, word); err != nil {
					return c, err
				}
			}
		case len(words) == 1 && words[0] == "-":
			c.readStdin = true
			text, err := readText(stdin)
			if err != nil {
				return c, err
			}
			c.input[p.Name] = text
		default:
			// Words without quotes around them are one text.
			c.input[p.Name] = strings.Join(words, " ")
		}
	}
	for _, name := range t.Input.Required {
		if v, ok := c.input[name]; !ok || v == "" {
			return c, fmt.Errorf("缺少 <%s>", kebab(name))
		}
	}
	return c, nil
}

func (c *call) set(p Property, flag, value string) error {
	schema := p.Schema
	if p.Type == "array" && p.Items != nil {
		schema = *p.Items
	}
	var v any = value
	if schema.Type == "integer" || schema.Type == "number" {
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("%s 要写数字", flag)
		}
		v = n
	}
	if len(schema.Enum) > 0 && !slices.Contains(schema.Enum, v) {
		return fmt.Errorf("%s 没有 %s 这个值%s", flag, value, Schema{Enum: schema.Enum}.notes())
	}
	if p.Type == "array" {
		list, _ := c.input[p.Name].([]any)
		v = append(list, v)
	}
	c.input[p.Name] = v
	return nil
}

func readText(r io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxStdin+1))
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff"))
	switch {
	case len(raw) > maxStdin:
		return "", errors.New("标准输入太长，最多 256 KB")
	case !utf8.ValidString(text):
		return "", errors.New("标准输入不是 UTF-8 文本")
	}
	return text, nil
}
