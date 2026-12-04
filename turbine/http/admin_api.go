package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/memran/turbine/turbine/migration"
)

type MigrationAPI struct {
	service *migration.Service
}

func NewMigrationAPI(service *migration.Service) *MigrationAPI {
	return &MigrationAPI{service: service}
}

// RegisterRoutes mounts the migration endpoints.
//
// authorize is mandatory: these endpoints run and roll back migrations (and
// "fresh" drops every table), so they must never be reachable unauthenticated.
// Passing nil rejects every request.
func (api *MigrationAPI) RegisterRoutes(r *Router, authorize func(*Context) error) {
	guard := func(c *Context) bool {
		if authorize == nil {
			c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return false
		}
		if err := authorize(c); err != nil {
			c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return false
		}
		return true
	}
	handle := func(fn func(*Context) error) Handler {
		return func(c *Context) error {
			if !guard(c) {
				return nil
			}
			return fn(c)
		}
	}

	r.Get("/api/migrations/status", handle(func(c *Context) error {
		entries, err := api.service.Status(context.Background())
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, entries)
		return nil
	}))
	r.Get("/api/migrations/list", handle(func(c *Context) error {
		files, err := api.service.List(context.Background())
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, files)
		return nil
	}))
	r.Post("/api/migrations/run", handle(func(c *Context) error {
		var req struct {
			Step   int  `json:"step"`
			DryRun bool `json:"dry_run"`
		}
		if c.Request.Body != nil {
			json.NewDecoder(c.Request.Body).Decode(&req)
		}
		result, err := api.service.Run(context.Background(), migration.RunCommand{
			Step: req.Step, DryRun: req.DryRun, Operator: "web", Source: "api",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	}))
	r.Post("/api/migrations/rollback", handle(func(c *Context) error {
		var req struct {
			Step   int    `json:"step"`
			Name   string `json:"name"`
			DryRun bool   `json:"dry_run"`
		}
		if c.Request.Body != nil {
			json.NewDecoder(c.Request.Body).Decode(&req)
		}
		result, err := api.service.Rollback(context.Background(), migration.RollbackCommand{
			Step: req.Step, Name: req.Name, DryRun: req.DryRun, Operator: "web", Source: "api",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	}))
	r.Post("/api/migrations/preview", handle(func(c *Context) error {
		var req struct {
			Names []string `json:"names"`
		}
		if c.Request.Body != nil {
			json.NewDecoder(c.Request.Body).Decode(&req)
		}
		result, err := api.service.Preview(context.Background(), migration.PreviewCommand{Names: req.Names})
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	}))
	r.Post("/api/migrations/fresh", handle(func(c *Context) error {
		result, err := api.service.Fresh(context.Background(), "web", "api")
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	}))
}
