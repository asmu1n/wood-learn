package knowledge

import (
	"errors"
	"io"

	"github.com/labstack/echo/v5"

	domain "wood-learn/backend/internal/module/knowledge"
	"wood-learn/backend/internal/pkg/response"
)

type documentPathParams struct {
	DocumentID string `param:"documentId" validate:"uuid_text"`
}

type uploadParams struct {
	name string
	data []byte
}

// bindUploadParams 从表单读取 file 字段的第一个文件。
func bindUploadParams(c *echo.Context) (uploadParams, error) {
	file, err := c.FormFile("file")
	if err != nil {
		if errors.Is(err, echo.ErrStatusRequestEntityTooLarge) {
			return uploadParams{}, err
		}
		return uploadParams{}, invalidUpload()
	}

	if file.Size > domain.MaxBytes {
		return uploadParams{}, echo.ErrStatusRequestEntityTooLarge
	}

	name := file.Filename
	if names := c.Request().PostForm["fileName"]; len(names) > 0 {
		name = names[0]
		if len(name) == 0 || len(name) > 255 {
			return uploadParams{}, invalidUpload()
		}
	}

	reader, err := file.Open()
	if err != nil {
		return uploadParams{}, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return uploadParams{}, err
	}
	return uploadParams{name: name, data: data}, nil
}

func invalidUpload() error {
	return response.NewBizErrorWithDetail(response.ParamsError, "请用 multipart/form-data 的 file 字段上传一个文档")
}
