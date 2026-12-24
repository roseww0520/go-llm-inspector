package upstream

import (
	"regexp"
	"time"
)

const BailianKey = "BAILIAN_API_KEY"

// BailianTemperature 返回供应商明确固定的温度，nil 表示允许交互设置。
func BailianTemperature(code string) *float64 {
	if code != "kimi-k3.1-pro" {
		return nil
	}
	v := 1.0
	return &v
}

var workspaceID = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")

// 固定北京区域。域名由部署参数构造，不能由管理端或聊天请求指定。
func NewBailian(workspace, key string) (string, *OpenAI, error) {
	origin := "https://dashscope.aliyuncs.com"
	if workspace != "" {
		if !workspaceID.MatchString(workspace) {
			return "", nil, &Error{Kind: Configuration}
		}
		origin = "https://" + workspace + ".cn-beijing.maas.aliyuncs.com"
	}
	cl, err := NewGateway(Config{BaseURL: origin, Timeout: 120 * time.Second}, key)
	if err != nil {
		return "", nil, err
	}
	cl.cfg.BaseURL += "/compatible-mode"
	cl.bailian = true
	return origin, cl, nil
}
