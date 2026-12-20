package hris

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/platform"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/hris/employees", h.listEmployees)
	r.Get("/hris/employees/me", h.getMyProfile)
	r.Patch("/hris/employees/{userId}", h.updateEmployee)
	r.Get("/hris/employees/{userId}/mutations", h.listMutations)

	r.Get("/hris/attendance/today", h.getTodayAttendance)
	r.Post("/hris/attendance/clock-in", h.clockIn)
	r.Post("/hris/attendance/clock-out", h.clockOut)
	r.Get("/hris/attendance", h.listAttendance)

	r.Get("/hris/summary", h.getSummary)

	r.Get("/hris/leaves", h.listLeaves)
	r.Get("/hris/leaves/balance", h.getLeaveBalance)
	r.Post("/hris/leaves", h.createLeave)

	r.Get("/hris/payrolls", h.listPayrolls)
	r.Post("/hris/payrolls", h.createPayroll)
	r.Get("/hris/payrolls/{periodId}", h.getPayroll)
	r.Patch("/hris/payrolls/{periodId}/items/{itemId}", h.updatePayrollItem)
	r.Post("/hris/payrolls/{periodId}/finalize", h.finalizePayroll)

	r.Get("/hris/payslips/me", h.listMyPayslips)
	r.Get("/hris/payslips/me/{payslipId}", h.getMyPayslip)
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

type noteRequest struct {
	Note string `json:"note"`
}

func pathUUID(r *http.Request, name string) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *Handler) listEmployees(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListEmployees(r.Context(), actor, r.URL.Query().Get("division_id"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, itemsResponse[Employee]{Items: items})
}

func (h *Handler) getMyProfile(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	emp, err := h.svc.GetMyProfile(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, emp)
}

func (h *Handler) updateEmployee(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in UpdateEmployeeInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	emp, err := h.svc.UpdateEmployee(r.Context(), actor, pathUUID(r, "userId"), in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, emp)
}

func (h *Handler) listMutations(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListMutations(r.Context(), actor, pathUUID(r, "userId"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, itemsResponse[EmployeeMutation]{Items: items})
}

func (h *Handler) getTodayAttendance(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	res, err := h.svc.GetTodayAttendance(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, res)
}

func (h *Handler) clockIn(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var req noteRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	rec, err := h.svc.ClockIn(r.Context(), actor, req.Note)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, rec)
}

func (h *Handler) clockOut(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var req noteRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	rec, err := h.svc.ClockOut(r.Context(), actor, req.Note)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, rec)
}

func (h *Handler) listAttendance(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAttendance(r.Context(), actor, q.Get("scope"), q.Get("month"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, itemsResponse[AttendanceRecord]{Items: items})
}

func (h *Handler) getSummary(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	summary, err := h.svc.GetSummary(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, summary)
}

func (h *Handler) listLeaves(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListLeaves(r.Context(), actor, r.URL.Query().Get("scope"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, itemsResponse[LeaveRequest]{Items: items})
}

func (h *Handler) getLeaveBalance(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	balance, err := h.svc.GetLeaveBalance(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, balance)
}

func (h *Handler) createLeave(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in CreateLeaveInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	lr, err := h.svc.CreateLeave(r.Context(), actor, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, lr)
}

func (h *Handler) listPayrolls(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListPayrolls(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, itemsResponse[PayrollPeriod]{Items: items})
}

func (h *Handler) createPayroll(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in CreatePayrollInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	detail, err := h.svc.CreatePayroll(r.Context(), actor, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, detail)
}

func (h *Handler) getPayroll(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	detail, err := h.svc.GetPayroll(r.Context(), actor, pathUUID(r, "periodId"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, detail)
}

func (h *Handler) updatePayrollItem(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in UpdatePayrollItemInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	item, err := h.svc.UpdatePayrollItem(r.Context(), actor, pathUUID(r, "periodId"), pathUUID(r, "itemId"), in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, item)
}

func (h *Handler) finalizePayroll(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	period, err := h.svc.FinalizePayroll(r.Context(), actor, pathUUID(r, "periodId"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, period)
}

func (h *Handler) listMyPayslips(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListMyPayslips(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, itemsResponse[Payslip]{Items: items})
}

func (h *Handler) getMyPayslip(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	slip, err := h.svc.GetMyPayslip(r.Context(), actor, pathUUID(r, "payslipId"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, slip)
}
