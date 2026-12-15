package messagio

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"
)

// XLSXContentType is the media type of every export.
const XLSXContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

const (
	exportLimit   = 8 * 1024 * 1024
	expandedLimit = 32 * 1024 * 1024
)

var workbookParts = map[string]string{
	"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
	"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
	"xl/workbook.xml":            `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Messages" sheetId="1" r:id="rId1"/><sheet name="Metadata" sheetId="2" r:id="rId2"/></sheets></workbook>`,
	"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/></Relationships>`,
}

// download fetches an export through its generated operation and checks its framing headers
// and the whole workbook.
func (c *Client) download(ctx context.Context, op *operation, query *queryBuilder, filename string, filter MessageFilter) (*Download, error) {
	var data []byte
	var answer response
	if err := c.invoke(ctx, op, call{query: query, out: &data, meta: &answer}); err != nil {
		return nil, err
	}
	h := answer.header
	if h.Get("Content-Type") != XLSXContentType ||
		h.Get("Content-Disposition") != `attachment; filename="`+filename+`"` ||
		h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Content-Length") != strconv.Itoa(len(answer.body)) {
		return nil, protocol()
	}
	if err := validateWorkbook(answer.body, filename == "wallet-ledger.xlsx", filter, c.http.key); err != nil {
		return nil, err
	}
	return &Download{Bytes: answer.body, Filename: filename, ContentType: XLSXContentType}, nil
}

// unzip reads exactly the six canonical parts, bounded in expanded size.
func unzip(data []byte) (map[string]string, bool) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) != 6 {
		return nil, false
	}
	parts := map[string]string{}
	var expanded int64
	for _, file := range archive.File {
		if _, duplicate := parts[file.Name]; duplicate || file.Mode().IsDir() {
			return nil, false
		}
		reader, err := file.Open()
		if err != nil {
			return nil, false
		}
		content, err := io.ReadAll(io.LimitReader(reader, expandedLimit-expanded+1))
		reader.Close()
		expanded += int64(len(content))
		if err != nil || expanded > expandedLimit {
			return nil, false
		}
		parts[file.Name] = string(content)
	}
	return parts, true
}

func validateWorkbook(data []byte, wallet bool, filter MessageFilter, key string) error {
	parts, ok := unzip(data)
	if !ok {
		return protocol()
	}
	for name, xml := range workbookParts {
		if wallet && name == "xl/workbook.xml" {
			xml = strings.Replace(xml, `name="Messages"`, `name="Ledger"`, 1)
		}
		if parts[name] != xml {
			return protocol()
		}
	}
	for _, part := range parts {
		if strings.Contains(part, key) {
			return protocol()
		}
	}
	columns, metaRows := 9, 7
	if wallet {
		columns, metaRows = 4, 5
	}
	rows, ok := sheetRows(parts["xl/worksheets/sheet1.xml"], columns, 10001)
	if !ok || len(rows) == 0 {
		return protocol()
	}
	metadata, ok := sheetRows(parts["xl/worksheets/sheet2.xml"], 2, metaRows)
	if !ok {
		return protocol()
	}
	if wallet {
		return protocolUnless(walletSheet(rows, metadata, filter))
	}
	return protocolUnless(messageSheet(rows, metadata, filter))
}
