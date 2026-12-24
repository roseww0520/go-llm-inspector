package apperror

import (
	"context"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestPublic(t *testing.T) {
	for in, want := range map[error]*Error{fmt.Errorf("hidden: %w", Forbidden): Forbidden, gorm.ErrRecordNotFound: Missing, context.DeadlineExceeded: Unavailable, &mysql.MySQLError{Number: 1062}: Conflict, fmt.Errorf("private"): Internal} {
		if Public(in) != want {
			t.Error("unexpected mapping")
		}
	}
}
