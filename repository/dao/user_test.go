package dao

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/muxi-Infra/auditor-Backend/api/request"
	"github.com/muxi-Infra/auditor-Backend/repository/model"
)

func newDryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB, err := sql.Open("mysql", "user:pass@tcp(127.0.0.1:3306)/dryrun")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)
	return db
}

func TestBuildSelectQuery_TagsParameterized(t *testing.T) {
	d := NewUserDAO(newDryRunDB(t))

	maliciousTag := `foo"') OR 1=1 -- `
	req := request.SelectReq{
		ProjectID: 7,
		Tags:      []string{"news", maliciousTag},
		Page:      1,
		PageSize:  10,
	}

	q, err := d.buildSelectQuery(context.Background(), req)
	require.NoError(t, err)

	var items []model.Item
	stmt := q.Find(&items).Statement

	sqlStr := stmt.SQL.String()
	// SQL 模板中必须使用占位符，不能拼接用户输入
	assert.Contains(t, sqlStr, "JSON_CONTAINS(tags, ?)")
	assert.NotContains(t, sqlStr, "OR 1=1")
	assert.NotContains(t, sqlStr, "news")

	// 参数列表中应包含合法的 JSON 字符串绑定值
	assert.Contains(t, stmt.Vars, `"news"`)
	assert.Contains(t, stmt.Vars, `"foo\"') OR 1=1 -- "`)
}
