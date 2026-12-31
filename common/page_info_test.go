package common

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestGetPageQueryBounds(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name         string
		query        string
		wantPage     int
		wantPageSize int
	}{
		{
			name:         "defaults when empty",
			query:        "",
			wantPage:     1,
			wantPageSize: ItemsPerPage,
		},
		{
			name:         "negative page and page_size clamped safely",
			query:        "p=-5&page_size=-1",
			wantPage:     1,
			wantPageSize: ItemsPerPage,
		},
		{
			name:         "zero page and page_size clamped safely",
			query:        "p=0&page_size=0",
			wantPage:     1,
			wantPageSize: ItemsPerPage,
		},
		{
			name:         "oversized page_size capped at 100",
			query:        "p=3&page_size=9999",
			wantPage:     3,
			wantPageSize: 100,
		},
		{
			name:         "fallback ps ignores negative and uses valid size",
			query:        "p=2&page_size=-10&ps=-2&size=25",
			wantPage:     2,
			wantPageSize: 25,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("GET", "/test?"+tc.query, nil)
			pageInfo := GetPageQuery(c)
			assert.Equal(t, tc.wantPage, pageInfo.GetPage())
			assert.Equal(t, tc.wantPageSize, pageInfo.GetPageSize())
			assert.GreaterOrEqual(t, pageInfo.GetStartIdx(), 0)
		})
	}
}
