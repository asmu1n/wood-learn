package document

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os/exec"
	"strings"
	"unicode/utf8"
)

const maxText = 512 * 1024

var (
	errTooLong     = errors.New("文档提取的文本超过 512 KiB")
	errInvalidDOCX = errors.New("DOCX 无法解析")
	errInvalidPDF  = errors.New("PDF 无法解析或未包含可提取的文本")
)

type Parser struct {
	PDFCommand string
}

func (p Parser) Text(ctx context.Context, kind string, data []byte) (string, error) {
	switch kind {
	case "txt", "md":
		if !utf8.Valid(data) {
			return "", errors.New("请上传 UTF-8 编码的文本文件")
		}
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		if len(data) > maxText {
			return "", errTooLong
		}
		return string(data), nil
	case "docx":
		return docxText(ctx, data)
	case "pdf":
		return p.pdfText(ctx, data)
	default:
		return "", errors.New("文档格式不受支持")
	}
}

type boundedText struct {
	buffer bytes.Buffer
}

func (b *boundedText) Write(data []byte) (int, error) {
	if len(data) > maxText-b.buffer.Len() {
		return 0, errTooLong
	}
	return b.buffer.Write(data)
}

func (p Parser) pdfText(ctx context.Context, data []byte) (string, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return "", errInvalidPDF
	}
	binary, err := exec.LookPath(p.PDFCommand)
	if err != nil {
		return "", errors.New("PDF 解析工具 pdftotext 不可用")
	}
	output := &boundedText{}
	cmd := exec.CommandContext(ctx, binary, "-nopgbrk", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = output
	if err := cmd.Run(); err != nil {
		if errors.Is(err, errTooLong) {
			return "", errTooLong
		}
		return "", errInvalidPDF
	}
	if strings.TrimSpace(output.buffer.String()) == "" || !utf8.Valid(output.buffer.Bytes()) {
		return "", errInvalidPDF
	}
	return output.buffer.String(), nil
}

func docxText(ctx context.Context, data []byte) (string, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", errInvalidDOCX
	}
	body, err := reader.Open("word/document.xml")
	if err != nil {
		return "", errInvalidDOCX
	}
	defer body.Close()

	const maxXML = 8 * 1024 * 1024
	limited := &io.LimitedReader{R: body, N: maxXML + 1}
	decoder := xml.NewDecoder(limited)
	output := &boundedText{}
	inText := false
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		token, err := decoder.Token()
		if err == io.EOF {
			if limited.N == 0 {
				return "", errInvalidDOCX
			}
			return output.buffer.String(), nil
		}
		if err != nil {
			return "", errInvalidDOCX
		}
		switch element := token.(type) {
		case xml.StartElement:
			if wordXML(element.Name, "t") {
				inText = true
			}
		case xml.EndElement:
			if wordXML(element.Name, "t") {
				inText = false
			}
			if wordXML(element.Name, "p") || wordXML(element.Name, "tab") || wordXML(element.Name, "br") {
				if _, err := output.Write([]byte(" ")); err != nil {
					return "", err
				}
			}
		case xml.CharData:
			if inText {
				if _, err := output.Write(element); err != nil {
					return "", err
				}
			}
		}
	}
}

func wordXML(name xml.Name, local string) bool {
	return name.Local == local && (name.Space == "http://schemas.openxmlformats.org/wordprocessingml/2006/main" ||
		name.Space == "http://purl.oclc.org/ooxml/wordprocessingml/main")
}
