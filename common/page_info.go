package common

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

type PageInfo struct {
	Page     int `json:"page"`      // page num 页码
	PageSize int `json:"page_size"` // page size 页大小

	Total int `json:"total"` // 总条数，后设置
	Items any `json:"items"` // 数据，后设置
}

func (p *PageInfo) GetStartIdx() int {
	return (p.Page - 1) * p.PageSize
}

func (p *PageInfo) GetEndIdx() int {
	return p.Page * p.PageSize
}

func (p *PageInfo) GetPageSize() int {
	return p.PageSize
}

func (p *PageInfo) GetPage() int {
	return p.Page
}

func (p *PageInfo) SetTotal(total int) {
	p.Total = total
}

func (p *PageInfo) SetItems(items any) {
	p.Items = items
}

func GetPageQuery(c *gin.Context) *PageInfo {
	pageInfo := &PageInfo{}
	// 手动获取并处理每个参数，拒绝 0 和负数，避免 GORM Limit(-1) 触发无界全表查询或 PostgreSQL 负 OFFSET 报错
	if page, err := strconv.Atoi(c.Query("p")); err == nil && page >= 1 {
		pageInfo.Page = page
	} else {
		pageInfo.Page = 1
	}

	if pageSize, err := strconv.Atoi(c.Query("page_size")); err == nil && pageSize > 0 {
		pageInfo.PageSize = pageSize
	}
	if pageInfo.PageSize <= 0 {
		if pageSize, err := strconv.Atoi(c.Query("ps")); err == nil && pageSize > 0 {
			pageInfo.PageSize = pageSize
		}
	}
	if pageInfo.PageSize <= 0 {
		if pageSize, err := strconv.Atoi(c.Query("size")); err == nil && pageSize > 0 {
			pageInfo.PageSize = pageSize
		}
	}
	if pageInfo.PageSize <= 0 {
		pageInfo.PageSize = ItemsPerPage
	}

	if pageInfo.PageSize > 100 {
		pageInfo.PageSize = 100
	}

	return pageInfo
}
