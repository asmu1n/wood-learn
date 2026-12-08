package binding

import (
	"unicode"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/pkg/response"
)

// Validator 将 go-playground/validator 接到 Echo#Validator。
//
// 这里只注册「通用机制」型 tag（如 hasalpha / hasdigit / hasspecial），
// 具体的请求格式规则写在各 API 模块的 params.go 中。
type Validator struct {
	v *validator.Validate
}

// NewValidator 创建校验器并挂上通用扩展 tag。
func NewValidator() *Validator {
	v := validator.New()

	_ = v.RegisterValidation("hasalpha", validateHasAlpha)
	_ = v.RegisterValidation("hasdigit", validateHasDigit)
	_ = v.RegisterValidation("hasspecial", validateHasSpecial)
	_ = v.RegisterValidation("uuid_text", validateUUIDText)

	return &Validator{v: v}
}

func (cv *Validator) Validate(i any) error {
	return cv.v.Struct(i)
}

// BindAndValidate 先 Bind 再 Validate。
func BindAndValidate(c *echo.Context, dst any) error {
	if err := c.Bind(dst); err != nil {
		return err
	}
	return c.Validate(dst)
}

// BindResourcePath 将资源路径参数的绑定和校验错误统一映射为 404。
func BindResourcePath(c *echo.Context, dst any) error {
	if err := echo.BindPathValues(c, dst); err != nil {
		return response.NewBizError(response.NotFound)
	}
	if err := c.Validate(dst); err != nil {
		return response.NewBizError(response.NotFound)
	}
	return nil
}

func validateUUIDText(fl validator.FieldLevel) bool {
	value := fl.Field().String()
	return len(value) == 36 && uuid.Validate(value) == nil
}

func validateHasAlpha(fl validator.FieldLevel) bool {
	for _, r := range fl.Field().String() {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func validateHasDigit(fl validator.FieldLevel) bool {
	for _, r := range fl.Field().String() {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// validateHasSpecial 判断字符串中是否至少包含一个“特殊字符”。
// 这里把标点符号（Punct）和符号（Symbol）都算作特殊字符。
func validateHasSpecial(fl validator.FieldLevel) bool {
	for _, r := range fl.Field().String() {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return true
		}
	}
	return false
}
