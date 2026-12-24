package upstream

import (
	"crypto/rand"
	"encoding/json"
	"testing"
)

func TestBeijingIsolation(t *testing.T) {
	for _, ws := range []string{"example.org", "workspace/", "a@b", "a:443", "a?b"} {
		if _, _, err := NewBailian(ws, rand.Text()); err == nil {
			t.Fatal("workspace not rejected")
		}
	}
	for ws, expected := range map[string]string{"": "https://dashscope.aliyuncs.com", "ws-123": "https://ws-123.cn-beijing.maas.aliyuncs.com"} {
		origin, c, err := NewBailian(ws, rand.Text())
		if err != nil || origin != expected || c.cfg.BaseURL+chatPath != expected+"/compatible-mode/v1/chat/completions" {
			t.Fatal("invalid endpoint")
		}
		for _, model := range []string{"qwen-max", "qwen3.7-plus", "kimi-k3.1-pro"} {
			temp := 0.7
			b, err := c.chatBody(Request{Temperature: &temp, Model: model, Messages: []Message{{Role: "user", Content: "OK"}}}, true)
			var v map[string]any
			if err != nil || json.Unmarshal(b, &v) != nil || v["stream_options"] == nil || model != "qwen-max" && v["enable_thinking"] != false || model == "qwen-max" && v["enable_thinking"] != nil {
				t.Fatal(model)
			}
			if model == "kimi-k3.1-pro" && v["temperature"] != nil || model != "kimi-k3.1-pro" && v["temperature"] != temp {
				t.Fatal("unexpected temperature", model)
			}
			b, err = c.chatBody(Request{Temperature: &temp, Model: model, Messages: []Message{{Role: "user", Content: "OK"}}}, false)
			v = nil
			if err != nil || json.Unmarshal(b, &v) != nil || model == "kimi-k3.1-pro" && v["temperature"] != nil {
				t.Fatal("non-stream temperature", model)
			}
		}
		c.CloseIdleConnections()
	}
}
