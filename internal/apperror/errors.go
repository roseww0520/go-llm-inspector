package apperror

import (
	"context"
	"errors"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type Error struct {
	Status, Code int
	Message      string
}

func (e *Error) Error() string { return e.Message }

func Bad(msg string) *Error { return &Error{400, 10000, msg} }

var (
	Unauthorized = &Error{401, 10001, "登录凭证无效或已过期"}
	Login        = &Error{401, 10002, "用户名或密码错误"}
	Forbidden    = &Error{403, 10003, "权限不足"}
	Missing      = &Error{404, 10004, "资源不存在"}
	Conflict     = &Error{409, 10009, "数据重复、已被引用或状态冲突"}
	Limited      = &Error{429, 10029, "请求过于频繁"}
	Internal     = &Error{500, 20000, "服务内部错误"}
	Upstream     = &Error{502, 20002, "上游服务异常"}
	Timeout      = &Error{504, 20004, "上游调用超时"}
	Cancelled    = &Error{499, 20005, "调用已取消"}
	Unavailable  = &Error{503, 20003, "依赖服务暂不可用"}
)

func Public(err error) *Error {
	var app *Error
	if errors.As(err, &app) {
		return app
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Missing
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return Unavailable
	}
	var db *mysql.MySQLError
	if errors.As(err, &db) {
		switch db.Number {
		case 1062, 1451, 1452, 1213:
			return Conflict
		}
	}
	return Internal
}
