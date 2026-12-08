package ginparam

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/open-cmi/gobase/pkg/sqlhelper"
)

// ListOption 类型别名，指向 sqlhelper.ListOption
type ListOption = sqlhelper.ListOption
type OrderItem = sqlhelper.OrderItem

const maxPageSize = 1000

// ParseListOption 别名，兼容复数形式调用
// 从 gin.Context 解析出 ListOption (page, page_size, orders)
func ParseListOption(c *gin.Context) ListOption {
	var q ListOption

	// 1. 解析 page (默认第 1 页)
	pagestr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pagestr)
	if err != nil || page <= 0 {
		page = 1
	}
	q.Page = page

	// 2. 解析 page_size (默认 25 条，上限 1000)
	pagesizestr := c.DefaultQuery("page_size", "25")
	pagesize, err := strconv.Atoi(pagesizestr)
	if err != nil || pagesize <= 0 {
		pagesize = 25
	}
	if pagesize > maxPageSize {
		pagesize = maxPageSize
	}
	q.PageSize = pagesize

	fallbackOrder := strings.ToLower(strings.TrimSpace(c.DefaultQuery("order", "desc")))
	if fallbackOrder != "asc" && fallbackOrder != "desc" {
		fallbackOrder = "desc"
	}

	// 3. 解析 orders
	// 3.1 优先解析 JSON 格式: ?orders=[{"field":"created_time","order":"desc"}]
	if ordersJSON := c.Query("orders"); ordersJSON != "" {
		var items []OrderItem
		if err := json.Unmarshal([]byte(ordersJSON), &items); err == nil && len(items) > 0 {
			q.Orders = normalizeOrders(items, fallbackOrder)
			return q
		}
	}

	// 3.2 解析 order_by 参数 (支持多值、逗号分隔: "created_time:desc,username:asc" 及兼容老参数 order=desc 组合)
	q.Orders = normalizeOrders(parseOrderItems(c, fallbackOrder), fallbackOrder)

	return q
}

func normalizeOrders(items []OrderItem, fallbackOrder string) []OrderItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]OrderItem, 0, len(items))
	for _, item := range items {
		field := strings.TrimSpace(item.Field)
		if field == "" {
			continue
		}
		order := strings.ToLower(strings.TrimSpace(item.Order))
		if order != "asc" && order != "desc" {
			order = fallbackOrder
		}
		out = append(out, OrderItem{
			Field: field,
			Order: order,
		})
	}
	return out
}

func parseOrderItems(c *gin.Context, fallbackOrder string) []OrderItem {
	orderBys := c.QueryArray("order_by")
	if len(orderBys) == 0 {
		if ob := c.Query("order_by"); ob != "" {
			orderBys = []string{ob}
		}
	}
	if len(orderBys) == 0 {
		return nil
	}

	var items []OrderItem
	for _, entry := range orderBys {
		parts := strings.Split(entry, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if idx := strings.Index(part, ":"); idx != -1 {
				items = append(items, OrderItem{
					Field: strings.TrimSpace(part[:idx]),
					Order: strings.TrimSpace(part[idx+1:]),
				})
			} else {
				items = append(items, OrderItem{
					Field: part,
					Order: fallbackOrder,
				})
			}
		}
	}
	return items
}
