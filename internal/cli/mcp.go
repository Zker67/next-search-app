package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

// mcp is an MCP server on standard input and output, for assistants that
// cannot run commands. It passes messages on to the website's own server and
// adds the token, so no configuration has to hold one.
func (a *App) mcp(ctx context.Context, args []string) (int, error) {
	if err := noArgs(args); err != nil {
		return 0, err
	}
	var output sync.Mutex
	reply := func(message []byte) {
		output.Lock()
		defer output.Unlock()
		_, _ = a.Stdout.Write(append(bytes.TrimSpace(message), '\n'))
	}
	var protocol string // the version agreed on, which later requests name
	var pending sync.WaitGroup
	defer pending.Wait()
	in := bufio.NewReader(a.Stdin)
	for {
		line, err := in.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var head struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if json.Unmarshal(line, &head) != nil {
				reply([]byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"Parse error"}}`))
			} else if head.Method == "initialize" {
				answer := a.forward(ctx, line, head.ID, "")
				var agreed struct {
					Result struct {
						ProtocolVersion string `json:"protocolVersion"`
					} `json:"result"`
				}
				_ = json.Unmarshal(answer, &agreed)
				protocol = agreed.Result.ProtocolVersion
				reply(answer)
			} else {
				version := protocol
				pending.Go(func() { // an answer takes a while; others need not wait
					if answer := a.forward(ctx, line, head.ID, version); answer != nil {
						reply(answer)
					}
				})
			}
		}
		if errors.Is(err, io.EOF) {
			return exitOK, nil
		}
		if err != nil {
			return 0, err
		}
	}
}

// forward returns the server's answer, or nil for a notification.
func (a *App) forward(ctx context.Context, message []byte, id json.RawMessage, protocol string) []byte {
	client, err := a.client() // each time: the user may sign in meanwhile
	var raw json.RawMessage
	if err == nil {
		client.protocol = protocol
		raw, err = client.do(ctx, "POST", "/api/mcp", message)
	}
	if len(id) == 0 || string(id) == "null" {
		return nil
	}
	if err == nil {
		return raw
	}
	text, _ := json.Marshal(err.Error())
	return []byte(`{"jsonrpc":"2.0","id":` + string(id) + `,"error":{"code":-32000,"message":` + string(text) + `}}`)
}
