package api

import (
	"net/http"

	"gorm.io/gorm"

	"muilAgent/internal/agent"
	"muilAgent/internal/orchestrator"
)

func NewRouter(db *gorm.DB, orch *orchestrator.Orchestrator, jdAgent *agent.JDAnalysisAgent) http.Handler {
	h := &Handler{
		db:      db,
		orch:    orch,
		jdAgent: jdAgent,
	}

	mux := http.NewServeMux()

	// Auth（不需要认证）
	mux.HandleFunc("POST /api/v1/auth/register", h.Register)
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("GET /api/v1/auth/me", h.Me)

	// Jobs
	mux.HandleFunc("POST /api/v1/jobs", h.CreateJob)
	mux.HandleFunc("GET /api/v1/jobs", h.ListJobs)
	mux.HandleFunc("GET /api/v1/jobs/{jobID}", h.GetJob)

	// Candidates
	mux.HandleFunc("POST /api/v1/jobs/{jobID}/candidates", h.CreateCandidate)
	mux.HandleFunc("GET /api/v1/jobs/{jobID}/candidates", h.ListCandidates)
	mux.HandleFunc("GET /api/v1/jobs/{jobID}/candidates/{candidateID}", h.GetCandidate)
	mux.HandleFunc("DELETE /api/v1/jobs/{jobID}/candidates/{candidateID}", h.DeleteCandidate)

	// Report
	mux.HandleFunc("GET /api/v1/jobs/{jobID}/report", h.GetReport)
	mux.HandleFunc("POST /api/v1/jobs/{jobID}/decide", h.Decide)

	// Health
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// 中间件链：CORS → Auth（auth 路由跳过认证已在 middleware 处理）
	// Auth 路由不需要认证中间件，用 wrap 区分
	return corsMiddleware(authWrapper(mux))
}

// authWrapper 对不需要认证的路由跳过 authMiddleware
func authWrapper(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 不需要认证的路径
		publicPaths := map[string]bool{
			"/api/v1/auth/register": true,
			"/api/v1/auth/login":    true,
			"/health":               true,
		}
		// OPTIONS 预检请求不检查认证
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if publicPaths[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		authMiddleware(next).ServeHTTP(w, r)
	})
}
