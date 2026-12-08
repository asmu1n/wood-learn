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

type listQueryParams struct {
	Page     string `query:"page"`
	PageSize string `query:"pageSize"`
}

type uploadParams struct {
	name string
	data []byte
}

// bindUploadParams 逐个读取 multipart 字段，并在读取时限制单个字段的大小。
func bindUploadParams(c *echo.Context) (uploadParams, error) {
	reader, err := c.Request().MultipartReader()
	if err != nil {
		return uploadParams{}, invalidUpload()
	}
	var data []byte
	var name, originalName string
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, echo.ErrStatusRequestEntityTooLarge) {
				return uploadParams{}, err
			}
			return uploadParams{}, invalidUpload()
		}
		switch {
		case part.FormName() == "file" && part.FileName() != "" && name == "":
			name = part.FileName()
			data, err = io.ReadAll(io.LimitReader(part, domain.MaxBytes+1))
			if len(data) > domain.MaxBytes {
				return uploadParams{}, echo.ErrStatusRequestEntityTooLarge
			}
		case part.FormName() == "fileName" && part.FileName() == "" && originalName == "":
			var raw []byte
			raw, err = io.ReadAll(io.LimitReader(part, 256))
			if len(raw) == 0 || len(raw) > 255 {
				return uploadParams{}, invalidUpload()
			}
			originalName = string(raw)
		default:
			return uploadParams{}, invalidUpload()
		}
		if err != nil {
			return uploadParams{}, err
		}
	}
	if name == "" {
		return uploadParams{}, invalidUpload()
	}
	if originalName != "" {
		name = originalName
	}
	return uploadParams{name: name, data: data}, nil
}

func invalidUpload() error {
	return response.NewBizErrorWithDetail(response.ParamsError, "请用 multipart/form-data 的 file 字段上传一个文档")
}
