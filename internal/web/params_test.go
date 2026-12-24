package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParameters(t *testing.T) {
	for _, tc := range []struct {
		query string
		ok    bool
	}{{"", true}, {"?page=3&page_size=100&enabled=false&provider_id=2", true}, {"?page=-1", false}, {"?page_size=101", false}, {"?provider_id=x", false}, {"?enabled=yes", false}, {"?q=" + strings.Repeat("a", 513), false}} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/"+tc.query, nil)
		q, err := query(c)
		if tc.ok != (err == nil) {
			t.Error("pagination")
		}
		if tc.query == "" && (q.Size != 20 || q.Page != 1) {
			t.Error("defaults")
		}
		if q.ProviderID == 2 && (q.Enabled == nil || *q.Enabled) {
			t.Error("false filter")
		}
	}
	for _, s := range []string{`{}`, `{"enabled":false}{}`, `{"enabled":true,"secret":"hidden"}`, `{"enabled":"true"}`, `{"enabled":false}`} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("PATCH", "/", strings.NewReader(s))
		v, err := body[enabledInput](c)
		if (err == nil) != (s == `{"enabled":false}`) || err == nil && *v.Enabled {
			t.Error("strict DTO")
		}
	}
}
