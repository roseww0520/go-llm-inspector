// Package inspection 将一次模型调用与多条协议断言分开。
package inspection

import (
	"errors"
	"strings"
)

type Case struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Kind        string `json:"execution_type"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
	Stream      bool   `json:"supports_stream"`
	Enabled     bool   `json:"enabled"`
	Version     int    `json:"version"`
}

var builtins = []Case{
	{"model_available", "模型可调用", "basic", "chat", "已授权模型返回有效聊天响应", true, false, true, 1},
	{"models_list", "模型目录", "basic", "models", "模型列表包含当前编码", true, false, true, 1},
	{"chat_basic", "普通对话", "chat", "chat", "有效文本和结束原因", true, false, true, 1},
	{"chat_multi_turn", "多轮消息", "chat", "multi", "接受三种角色及多轮消息", true, false, true, 1},
	{"chat_parameters", "参数接受", "chat", "params", "接受显式零温度和输出上限", false, false, true, 1},
	{"stream_basic", "流式文本", "stream", "stream", "至少一个非空文本增量", true, true, true, 1},
	{"stream_delta", "增量结构", "stream", "stream", "有效 UTF-8 及 delta 结构", true, true, true, 1},
	{"stream_done", "结束标记", "stream", "stream", "收到 [DONE]", true, true, true, 1},
	{"stream_finish_reason", "流式结束原因", "stream", "stream", "终止原因有效且后续无正文", true, true, true, 1},
	{"usage_basic", "普通用量", "usage", "chat", "非负且总数与分项相符", false, false, true, 1},
	{"usage_stream", "流式用量", "usage", "stream", "用量完整且位于结束阶段", false, true, true, 1},
	{"ttft", "首字时间", "performance", "stream", "首字毫秒数在总耗时范围内", false, true, true, 1},
	{"latency", "普通调用耗时", "performance", "chat", "成功且未超过慢响应阈值", false, false, true, 1},
}

type Registry struct {
	ordered []Case
	byCode  map[string]Case
}

func register(cases []Case) (Registry, error) {
	r := Registry{append([]Case(nil), cases...), make(map[string]Case)}
	for _, c := range cases {
		if c.Code == "" || c.Kind == "" || r.byCode[c.Code].Code != "" {
			return Registry{}, errors.New("invalid or duplicate inspection case")
		}
		r.byCode[c.Code] = c
	}
	return r, nil
}
func NewRegistry() Registry {
	r, err := register(builtins)
	if err != nil {
		panic(err)
	}
	return r
}
func (r Registry) List(category, word string, enabled *bool) []Case {
	out := []Case{}
	for _, c := range r.ordered {
		if category != "" && c.Category != category || enabled != nil && c.Enabled != *enabled {
			continue
		}
		if strings.Contains(strings.ToLower(c.Code+c.Name+c.Description), strings.ToLower(word)) {
			out = append(out, c)
		}
	}
	return out
}

type Group struct {
	Kind  string `json:"execution_type"`
	Cases []Case `json:"cases"`
}

// 同一模型相同请求形状的断言复用一次执行，保持用户选择顺序。
func (r Registry) Plan(codes []string) ([]Group, error) {
	if len(codes) == 0 {
		return nil, errors.New("empty plan")
	}
	seen := map[string]bool{}
	positions := map[string]int{}
	var groups []Group
	for _, code := range codes {
		c := r.byCode[code]
		if !c.Enabled || seen[code] {
			return nil, errors.New("unknown, disabled or duplicate case")
		}
		seen[code] = true
		i, ok := positions[c.Kind]
		if !ok {
			i = len(groups)
			positions[c.Kind] = i
			groups = append(groups, Group{Kind: c.Kind})
		}
		groups[i].Cases = append(groups[i].Cases, c)
	}
	return groups, nil
}
