package mcpapp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/strelov1/freehire/internal/ai/assistant"
)

func TestServerListsEveryToolDirectlyWithAnnotations(t *testing.T) {
	var calls []string
	tools := []assistant.Tool{
		{Name: "my_jobs", Title: "Saved jobs", Effect: assistant.EffectReads,
			Description: "Saved and tracked jobs.", Schema: map[string]any{"type": "object"},
			Run: func(context.Context, int64, json.RawMessage) (any, error) { return map[string]any{"ok": true}, nil }},
		{Name: "unsubscribe", Title: "Stop one alert", Effect: assistant.EffectOverwrites,
			Description: "Stop one job alert by its id.", Schema: map[string]any{"type": "object"},
			Run: func(_ context.Context, uid int64, args json.RawMessage) (any, error) {
				if uid != 42 {
					t.Fatalf("wrong user %d", uid)
				}
				calls = append(calls, string(args))
				return map[string]any{"ok": true}, nil
			}},
	}
	session := connectServer(t, newServer(tools, 42, testOrigin, readerThatFinds(t), false))
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, tool := range listed.Tools {
		seen[tool.Name] = true
		if tool.Name == "call_tool" || tool.Name == "find_tools" {
			t.Errorf("meta-dispatcher %s must not be listed", tool.Name)
		}
		if tool.Name == "my_jobs" || tool.Name == "unsubscribe" {
			if tool.Title == "" || tool.Annotations == nil || tool.Annotations.DestructiveHint == nil {
				t.Errorf("%s missing title or annotations: %+v", tool.Name, tool)
			}
		}
	}
	for _, name := range []string{"my_jobs", "unsubscribe"} {
		if !seen[name] {
			t.Errorf("%s not listed in tools/list", name)
		}
	}

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "unsubscribe", Arguments: map[string]any{"id": float64(7)},
	})
	if err != nil || res.IsError {
		t.Fatalf("direct unsubscribe call failed: %v %+v", err, res)
	}
	if len(calls) != 1 || calls[0] != `{"id":7}` {
		t.Errorf("expected one direct call with id=7, got %v", calls)
	}
}
