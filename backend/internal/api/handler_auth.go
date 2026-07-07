package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"muilAgent/backend/internal/auth"
	backendmodel "muilAgent/backend/internal/model"
	"muilAgent/internal/agent"
	"muilAgent/internal/orchestrator"
)

// Handler serves the recruitment evaluation HTTP API.
type Handler struct {
	db      *gorm.DB
	orch    *orchestrator.Orchestrator
	jdAgent *agent.JDAnalysisAgent
}

// Register handles POST /api/v1/auth/register
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req backendmodel.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Password = strings.TrimSpace(req.Password)

	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username or password is empty")
		return
	}

	// Check for duplicate username
	var existing backendmodel.User
	if result := h.db.Where("username = ?", req.Username).First(&existing); result.Error == nil {
		writeError(w, http.StatusConflict, "username \""+req.Username+"\" already exists")
		return
	}

	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	name := req.Name
	if name == "" {
		name = req.Username
	}

	user := backendmodel.User{
		Username:     req.Username,
		PasswordHash: passwordHash,
		Name:         name,
	}
	if result := h.db.Create(&user); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	token, err := auth.GenerateToken(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	writeJSON(w, http.StatusCreated, backendmodel.AuthResponse{
		Token: token,
		User:  user,
	})
}

// Login handles POST /api/v1/auth/login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req backendmodel.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	var user backendmodel.User
	if result := h.db.Where("username = ?", req.Username).First(&user); result.Error != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	token, err := auth.GenerateToken(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	writeJSON(w, http.StatusOK, backendmodel.AuthResponse{
		Token: token,
		User:  user,
	})
}

// Me handles GET /api/v1/auth/me
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)
	var user backendmodel.User
	if result := h.db.First(&user, userID); result.Error != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, backendmodel.MeResponse{User: user})
}
