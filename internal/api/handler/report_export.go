package handler

import (
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"project/internal/api/export"
)

func reportFormat(c *gin.Context) (export.Format, bool) {
	raw := c.DefaultQuery("format", "json")

	format, ok := export.ParseFormat(raw)
	if !ok {
		invalid(c)
	}

	return format, ok
}

func (h *Handler) respondReport(
	c *gin.Context,
	format export.Format,
	name string,
	response any,
	buildTable func() (export.Table, error),
) {
	if format == export.FormatJSON {
		h.respond(c, response, nil)
		return
	}

	table, err := buildTable()
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	file, err := export.Export(format, table)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	writeReportFile(c, name, file)
}

func writeReportFile(c *gin.Context, name string, file export.File) {
	disposition := mime.FormatMediaType("attachment", map[string]string{
		"filename": name + "." + file.Extension,
	})

	c.Header("Content-Disposition", disposition)
	c.Data(http.StatusOK, file.ContentType, file.Data)
}
