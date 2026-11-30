package management

import (
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"net/http"
	"strings"
)

func (h *Handler) PreviewPromptRewrite(c *gin.Context) {
	var input struct {
		Rule config.PromptRewriteRule `json:"rule"`
		Text string                   `json:"text"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid preview request"})
		return
	}
	if input.Rule.Mode == "regex" && int64(len(input.Text))*int64(strings.Count(input.Rule.Replacement, "$")) > 16<<20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "preview sample or replacement too large"})
		return
	}
	if err := input.Rule.Compile(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	output, matched := input.Rule.Rewrite(input.Text)
	c.JSON(http.StatusOK, gin.H{"output": output, "matched": matched})
}
