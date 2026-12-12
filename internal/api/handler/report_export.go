package handler

import (
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"project/internal/api/reportexport"
)

func reportFormat(c *gin.Context) (reportexport.Format, bool) {
	raw := c.DefaultQuery("format", "json")

	format, ok := reportexport.ParseFormat(raw)
	if !ok {
		invalid(c)
	}

	return format, ok
}

func (h *Handler) respondReport(
	c *gin.Context,
	format reportexport.Format,
	name string,
	response any,
	buildTable func() (reportexport.Table, error),
) {
	if format == reportexport.FormatJSON {
		h.respond(c, response, nil)
		return
	}

	table, err := buildTable()
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	file, err := reportexport.Export(format, table)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	disposition := mime.FormatMediaType("attachment", map[string]string{
		"filename": name + "." + file.Extension,
	})

	c.Header("Content-Disposition", disposition)
	c.Data(http.StatusOK, file.ContentType, file.Data)
}
