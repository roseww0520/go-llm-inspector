package upstream

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// NewGateway 仅从部署清单构建，固定 origin 和凭据。无需按请求读取环境。
func NewGateway(c Config, key string) (*OpenAI, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || "https://"+u.Host != c.BaseURL || strings.HasSuffix(u.Host, ":") || c.Scenario != "" || key == "" {
		return nil, &Error{Kind: Configuration}
	}
	if port := u.Port(); port != "" {
		if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
			return nil, &Error{Kind: Configuration}
		}
	}
	for _, ch := range key {
		if ch < 33 || ch > 126 {
			return nil, &Error{Kind: Configuration}
		}
	}
	cl, err := newClient(c)
	if err != nil {
		return nil, err
	}
	cl.authorize = func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key) }
	return cl, nil
}
