package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"theater-costume/internal/service"
)

// Handler 包装服务并提供 HTTP 接口。
type Handler struct {
	svc *service.Service
}

// NewHandler 创建 HTTP 处理器。
func NewHandler(svc *service.Service) http.Handler {
	h := &Handler{svc: svc}
	mux := http.NewServeMux()
	mux.HandleFunc("/costumes", h.handleCostumes)
	mux.HandleFunc("/costumes/", h.handleCostumeActions)
	mux.HandleFunc("/shows", h.handleShows)
	mux.HandleFunc("/loans", h.handleLoans)
	mux.HandleFunc("/returns", h.handleReturns)
	mux.HandleFunc("/damages/", h.handleDamages)
	mux.HandleFunc("/wash-batches", h.handleWashBatches)
	mux.HandleFunc("/wash-batches/", h.handleWashBatchActions)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (h *Handler) handleCostumes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, service.ErrNotFound)
		return
	}
	var req struct {
		Name       string `json:"name"`
		Size       string `json:"size"`
		Role       string `json:"role"`
		Fabric     string `json:"fabric"`
		WashMethod string `json:"wash_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	c, err := h.svc.CreateCostume(req.Name, req.Size, req.Role, req.Fabric, req.WashMethod)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (h *Handler) handleCostumeActions(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/costumes/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		writeError(w, http.StatusBadRequest, service.ErrNotFound)
		return
	}

	if parts[0] == "available" && r.Method == http.MethodGet {
		h.queryAvailable(w, r)
		return
	}

	costumeID := parts[0]
	if len(parts) >= 2 && parts[1] == "wash-history" && r.Method == http.MethodGet {
		h.washHistory(w, r, costumeID)
		return
	}

	if len(parts) == 1 && r.Method == http.MethodGet {
		c, err := h.svc.GetCostume(costumeID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
		return
	}

	writeError(w, http.StatusNotFound, service.ErrNotFound)
}

func (h *Handler) queryAvailable(w http.ResponseWriter, r *http.Request) {
	showID := r.URL.Query().Get("show_id")
	size := r.URL.Query().Get("size")
	role := r.URL.Query().Get("role")
	list, err := h.svc.QueryAvailableCostumes(showID, size, role)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) washHistory(w http.ResponseWriter, r *http.Request, costumeID string) {
	history, err := h.svc.GetCostumeWashHistory(costumeID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func (h *Handler) handleShows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, service.ErrNotFound)
		return
	}
	var req struct {
		Name      string    `json:"name"`
		StartTime time.Time `json:"start_time"`
		EndTime   time.Time `json:"end_time"`
		Venue     string    `json:"venue"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	sh, err := h.svc.CreateShow(req.Name, req.StartTime, req.EndTime, req.Venue)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, sh)
}

func (h *Handler) handleLoans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, service.ErrNotFound)
		return
	}
	var req struct {
		CostumeID string `json:"costume_id"`
		ShowID    string `json:"show_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	loan, err := h.svc.LoanCostume(req.CostumeID, req.ShowID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, loan)
}

func (h *Handler) handleReturns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, service.ErrNotFound)
		return
	}
	var req struct {
		LoanID            string `json:"loan_id"`
		DamageDescription string `json:"damage_description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	loan, err := h.svc.ReturnCostume(req.LoanID, req.DamageDescription)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, loan)
}

func (h *Handler) handleDamages(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/damages/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "close" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, service.ErrNotFound)
		return
	}
	damageID := parts[0]
	if err := h.svc.CloseDamageInspection(damageID); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "closed"})
}

func (h *Handler) handleWashBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, service.ErrNotFound)
		return
	}
	var req struct {
		Fabric     string `json:"fabric"`
		WashMethod string `json:"wash_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	b, err := h.svc.CreateWashBatch(req.Fabric, req.WashMethod)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (h *Handler) handleWashBatchActions(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/wash-batches/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		writeError(w, http.StatusBadRequest, service.ErrNotFound)
		return
	}
	batchID := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		// 简单返回批次信息，需要从服务获取，暂未实现，可忽略
		writeError(w, http.StatusNotFound, service.ErrNotFound)
		return
	}
	if len(parts) == 2 && parts[1] == "costumes" && r.Method == http.MethodPost {
		var req struct {
			CostumeID string `json:"costume_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.svc.AddCostumeToBatch(batchID, req.CostumeID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "added"})
		return
	}
	if len(parts) == 2 && parts[1] == "wash" && r.Method == http.MethodPost {
		if err := h.svc.ProcessBatchWashing(batchID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "washing"})
		return
	}
	if len(parts) == 2 && parts[1] == "inspect" && r.Method == http.MethodPost {
		var req struct {
			Results map[string]bool `json:"results"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.svc.InspectBatch(batchID, req.Results); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "inspected"})
		return
	}
	if len(parts) == 2 && parts[1] == "cancel" && r.Method == http.MethodPost {
		if err := h.svc.CancelBatch(batchID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
		return
	}

	writeError(w, http.StatusNotFound, service.ErrNotFound)
}
