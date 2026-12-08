package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type CyberShrineHandler struct{ shrine *service.CyberShrineService }

func NewCyberShrineHandler(s *service.CyberShrineService) *CyberShrineHandler {
	return &CyberShrineHandler{shrine: s}
}

func (h *CyberShrineHandler) Status(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	status, err := h.shrine.Status(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, status)
}
func (h *CyberShrineHandler) Offer(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	var req struct {
		Guardian string `json:"guardian" binding:"required"`
		Day      string `json:"day" binding:"required,datetime=2006-01-02"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid guardian or reward day")
		return
	}
	status, err := h.shrine.Offer(c.Request.Context(), subject.UserID, req.Guardian, req.Day)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, status)
}
