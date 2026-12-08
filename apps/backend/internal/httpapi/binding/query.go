package binding

import (
	"strconv"

	"wood-learn/backend/internal/pkg/response"
)

// ParsePagination 对缺省或空字符串使用默认分页值。
func ParsePagination(rawPage, rawPageSize string) (page, pageSize int, err error) {
	page, err = queryInt(rawPage, "page", 1)
	if err != nil {
		return 0, 0, err
	}
	pageSize, err = queryInt(rawPageSize, "pageSize", 10)
	return page, pageSize, err
}

func queryInt(text, key string, fallback int) (int, error) {
	if text == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, response.NewBizErrorWithDetail(response.ParamsError, key+" 必须是整数")
	}
	return value, nil
}
