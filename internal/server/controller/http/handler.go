package http

import (
	"encoding/csv"
	"fmt"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/dao"
	"github.com/fromiuan/router-api/internal/pkg/pgsql/pgdb"
	nethttp "net/http"
	"strconv"
	"strings"

	"github.com/fromiuan/router-api/internal/server/service"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(r gin.IRouter) {
	r.GET("/healthz", h.health)

	v1 := r.Group("/api/v1")
	v1.POST("/webhook/gitlab/merge", h.webhook)
	v1.GET("/routes", h.listRoutes)
	v1.POST("/routes", h.createRoute)
	v1.GET("/routes/export", h.exportRoutes)
	v1.GET("/routes/:id", h.getRoute)
	v1.PUT("/routes/:id", h.updateRoute)
	v1.GET("/services", h.listServices)
	v1.GET("/scan-tasks", h.listTasks)
	v1.GET("/scan-tasks/:id", h.getTask)
}

func (h *Handler) health(c *gin.Context) {
	c.JSON(nethttp.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) webhook(c *gin.Context) {
	var payload service.WebhookPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	task, err := h.svc.CreateTask(payload)
	if err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(nethttp.StatusAccepted, gin.H{"task_id": task.ID, "status": "accepted"})
}

func (h *Handler) listRoutes(c *gin.Context) {
	filter := routeFilter(c)
	list, total := h.svc.ListRoutes(filter)
	c.JSON(nethttp.StatusOK, gin.H{"total": total, "list": list})
}

func (h *Handler) listServices(c *gin.Context) {
	c.JSON(nethttp.StatusOK, gin.H{"list": h.svc.ListServiceNames()})
}

func (h *Handler) getRoute(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "invalid route id"})
		return
	}
	item, err := h.svc.GetRoute(id)
	if err != nil {
		c.JSON(nethttp.StatusNotFound, gin.H{"error": "route not found"})
		return
	}
	c.JSON(nethttp.StatusOK, item)
}

func (h *Handler) createRoute(c *gin.Context) {
	var payload pgdb.RouteRecord
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item, err := h.svc.CreateRoute(payload)
	if err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(nethttp.StatusCreated, item)
}

func (h *Handler) updateRoute(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "invalid route id"})
		return
	}

	var payload pgdb.RouteRecord
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item, err := h.svc.UpdateRoute(id, payload)
	if err != nil {
		status := nethttp.StatusBadRequest
		if err.Error() == "route not found" {
			status = nethttp.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(nethttp.StatusOK, item)
}

func (h *Handler) getTask(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "invalid task id"})
		return
	}
	task, err := h.svc.GetTask(id)
	if err != nil {
		c.JSON(nethttp.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	c.JSON(nethttp.StatusOK, task)
}

func (h *Handler) listTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	list, total := h.svc.ListTasks(dao.TaskFilter{
		ProjectName: c.Query("project_name"),
		Status:      c.Query("status"),
		Page:        page,
		PageSize:    pageSize,
	})
	c.JSON(nethttp.StatusOK, gin.H{"total": total, "list": list})
}

func (h *Handler) exportRoutes(c *gin.Context) {
	filter := routeFilter(c)
	filter.Page = 1
	filter.PageSize = 20
	list, _ := h.svc.ListRoutes(filter)

	switch strings.ToLower(c.DefaultQuery("format", "csv")) {
	case "md", "markdown":
		exportMarkdown(c, list)
	case "csv":
		exportCSV(c, list)
	default:
		c.JSON(nethttp.StatusBadRequest, gin.H{"error": "unsupported format"})
	}
}

func routeFilter(c *gin.Context) dao.RouteFilter {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	return dao.RouteFilter{
		ServiceName: c.Query("service_name"),
		RouteLike:   c.Query("route_like"),
		Keyword:     c.Query("keyword"),
		RouteMethod: c.Query("route_method"),
		RouteType:   c.Query("route_type"),
		Page:        page,
		PageSize:    pageSize,
	}
}

func exportMarkdown(c *gin.Context, list []pgdb.RouteRecord) {
	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=routes.md")
	_, _ = c.Writer.Write([]byte("| service | type | method | route | file:line |\n|---|---|---|---|---|\n"))
	for _, r := range list {
		line := fmt.Sprintf("| %s | %s | %s | %s | %s:%d |\n", r.ServiceName, r.RouteType, r.RouteMethod, r.Route, r.SourceFile, r.SourceLine)
		_, _ = c.Writer.Write([]byte(line))
	}
}

func exportCSV(c *gin.Context, list []pgdb.RouteRecord) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=routes.csv")
	cw := csv.NewWriter(c.Writer)
	_ = cw.Write([]string{"id", "service_name", "route_type", "route_method", "route", "source_file", "source_line", "updated_at"})
	for _, r := range list {
		_ = cw.Write([]string{
			strconv.FormatInt(r.ID, 10), r.ServiceName, r.RouteType, r.RouteMethod, r.Route,
			r.SourceFile, strconv.Itoa(r.SourceLine), r.UpdatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	cw.Flush()
}
