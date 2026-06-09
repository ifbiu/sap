package server

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/server/handlers"
	appmw "github.com/candide/sap/internal/server/middleware"
)

// NewRouter builds the SAP API HTTP handler tree.
func NewRouter() http.Handler {
	r := chi.NewRouter()

	r.Use(appmw.Recoverer)
	r.Use(appmw.RequestID)
	r.Use(appmw.EnsureRequestID)
	r.Use(appmw.Logger)
	r.Use(chimw.RealIP)
	r.Use(chimw.Timeout(60 * time.Second))

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:5173", "http://127.0.0.1:5173", "http://console.candide.local"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	cl, err := k8s.NewClient()
	if err != nil {
		log.Printf("warning: kubernetes client unavailable: %v", err)
	}
	api := handlers.NewAPI(cl)

	r.Get("/health", handlers.Health)

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/git", func(r chi.Router) {
			r.Get("/groups", api.ListGitGroups)
			r.Post("/webhooks/gitlab", api.HandleGitLabWebhook)
			r.Route("/groups/{group}", func(r chi.Router) {
				r.Get("/projects", api.ListGitGroupProjects)
				r.Get("/projects/{repo}", api.GetGitProject)
			})
		})

		r.Route("/projects", func(r chi.Router) {
			r.Get("/", api.ListProjects)
			r.Post("/", api.CreateProject)

			r.Route("/{project}", func(r chi.Router) {
				r.Get("/", api.GetProject)
				r.Patch("/", api.PatchProject)
				r.Delete("/", api.DeleteProject)

				r.Route("/applications", func(r chi.Router) {
					r.Get("/", api.ListApplications)
					r.Post("/", api.CreateApplication)

					r.Route("/{name}", func(r chi.Router) {
						r.Get("/", api.GetApplication)
						r.Patch("/", api.PatchApplication)
						r.Delete("/", api.DeleteApplication)

						r.Route("/builds", func(r chi.Router) {
							r.Get("/", api.ListBuilds)
							r.Post("/", api.CreateBuild)
							r.Get("/{buildID}", api.GetBuild)
						})

						r.Get("/source/status", api.GetApplicationSourceStatus)
						r.Get("/configs", api.ListApplicationConfigFiles)
						r.Put("/configs/files", api.SaveApplicationConfigFile)
						r.Get("/logs/link", api.GetApplicationLogsLink)
						r.Get("/logs", api.GetApplicationLogs)
					})
				})

				r.Route("/functions", func(r chi.Router) {
					r.Get("/", api.ListFunctions)
					r.Post("/drafts", api.CreateFunctionDraft)

					r.Route("/{function}", func(r chi.Router) {
						r.Get("/", api.GetFunction)
						r.Delete("/", api.DeleteFunction)
						r.Post("/generate", api.GenerateFunction)
						r.Post("/workspace", api.StartFunctionWorkspace)
						r.Post("/workspace/sync", api.SyncFunctionWorkspaceFromGit)
						r.Post("/save", api.SaveFunctionWorkspace)
						r.Post("/publish", api.PublishFunction)
						r.Post("/builds", api.TriggerFunctionBuild)
						r.Post("/schedules", api.CreateFunctionSchedule)
						r.Get("/builds", api.ListFunctionBuilds)
						r.Get("/logs/link", api.GetFunctionLogsLink)
						r.Get("/logs", api.GetFunctionLogs)
						r.Handle("/workspace/proxy/*", http.HandlerFunc(api.ProxyFunctionWorkspace))
					})
				})

				r.Route("/schedules", func(r chi.Router) {
					r.Get("/", api.ListSchedules)
					r.Post("/", api.CreateSchedule)

					r.Route("/{schedule}", func(r chi.Router) {
						r.Get("/", api.GetSchedule)
						r.Patch("/", api.PatchSchedule)
						r.Delete("/", api.DeleteSchedule)
						r.Post("/runs", api.TriggerSchedule)
						r.Get("/logs/link", api.GetScheduleLogsLink)
						r.Get("/logs", api.GetScheduleLogs)
					})
				})

				r.Route("/operations", func(r chi.Router) {
					r.Get("/", api.ListOperations)
					r.Post("/", api.CreateOperation)
					r.Route("/{operation}", func(r chi.Router) {
						r.Get("/", api.GetOperation)
						r.Get("/logs/link", api.GetOperationLogsLink)
						r.Get("/logs", api.GetOperationLogs)
					})
				})
			})
		})
	})

	if ch := ConsoleHandler(); ch != nil {
		r.Get("/*", ch.ServeHTTP)
		log.Print("console: serving embedded web/dist at /")
	}

	return r
}

// ListenAddr returns ADDR env or default :8080.
func ListenAddr() string {
	if v := os.Getenv("ADDR"); v != "" {
		return v
	}
	return ":8080"
}
