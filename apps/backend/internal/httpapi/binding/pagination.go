package binding

// PaginationParams 定义列表接口共用的分页查询参数。
type PaginationParams struct {
	Page     int `query:"page" validate:"min=1,max=1000000"`
	PageSize int `query:"pageSize" validate:"min=1,max=50"`
}

// NewPaginationParams 初始化查询参数省略时使用的默认值。
func NewPaginationParams() PaginationParams {
	return PaginationParams{Page: 1, PageSize: 10}
}
