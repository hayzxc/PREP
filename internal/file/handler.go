package file

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

const (
	maxFieldBytes = 64 << 10
	formOverhead  = 1 << 20
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Post("/files", h.upload)
	r.Get("/files/{id}", h.get)
	r.Get("/files/{id}/download", h.download)
	r.Delete("/files/{id}", h.revoke)
	r.Delete("/files/{id}/recipients/{userId}", h.revokeRecipient)
}

func pathUUID(r *http.Request, name string) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.svc.MaxUploadBytes()+formOverhead)
	mr, err := r.MultipartReader()
	if err != nil {
		platform.WriteError(w, r, platform.Validation("Content-Type harus multipart/form-data."))
		return
	}
	result, created, err := h.receive(r.Context(), actor, mr)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	platform.WriteJSON(w, r, status, result)
}

func (h *Handler) receive(ctx context.Context, actor contract.Actor, mr *multipart.Reader) (UploadResult, bool, error) {
	var form uploadForm
	var up *Upload
	defer func() {
		if up == nil {
			return
		}
		if err := up.Discard(); err != nil {
			slog.ErrorContext(ctx, "discard upload", "error", err)
		}
	}()
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return UploadResult{}, false, multipartError(err)
		}
		err = h.handlePart(ctx, actor, part, &form, &up)
		cerr := part.Close()
		if err != nil {
			return UploadResult{}, false, err
		}
		if cerr != nil {
			return UploadResult{}, false, multipartError(cerr)
		}
	}
	if up == nil {
		return UploadResult{}, false, platform.Validation("File wajib diisi.")
	}
	return up.Commit(ctx)
}

func (h *Handler) handlePart(ctx context.Context, actor contract.Actor, part *multipart.Part, form *uploadForm, up **Upload) error {
	if *up != nil {
		return platform.Validation("Semua field harus dikirim sebelum file, dan hanya satu file per upload.")
	}
	if part.FormName() == "file" {
		if part.FileName() == "" {
			return platform.Validation("Field file harus berisi file.")
		}
		u, err := h.svc.Prepare(ctx, actor, form.request())
		if err != nil {
			return err
		}
		*up = u
		return u.Stage(part.FileName(), part)
	}
	value, err := readField(part)
	if err != nil {
		return err
	}
	return form.set(part.FormName(), value)
}

func readField(part *multipart.Part) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(part, maxFieldBytes+1))
	if err != nil {
		return "", multipartError(err)
	}
	if len(raw) > maxFieldBytes {
		return "", platform.Validation("Isi field terlalu panjang.")
	}
	if !utf8.Valid(raw) {
		return "", platform.Validation("Isi field harus UTF-8.")
	}
	return string(raw), nil
}

func multipartError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return platform.ErrFileTooLarge
	}
	return platform.Validation("Format multipart tidak valid.")
}

type uploadForm struct {
	recipientIDs   []uuid.UUID
	conversationID *uuid.UUID
	taskID         *uuid.UUID
	clientMsgID    *uuid.UUID
	body           *string
}

func (f *uploadForm) request() UploadRequest {
	req := UploadRequest{
		RecipientIDs:   f.recipientIDs,
		ConversationID: f.conversationID,
		TaskID:         f.taskID,
		ClientMsgID:    f.clientMsgID,
	}
	if f.body != nil {
		req.Body = *f.body
	}
	return req
}

func (f *uploadForm) set(name, value string) error {
	switch name {
	case "recipient_ids":
		for raw := range strings.SplitSeq(value, ",") {
			id, err := uuid.Parse(strings.TrimSpace(raw))
			if err != nil {
				return platform.Validation("recipient_ids harus berisi ID user yang valid.")
			}
			f.recipientIDs = append(f.recipientIDs, id)
		}
		return nil
	case "conversation_id":
		return setOnce(&f.conversationID, name, value)
	case "task_id":
		return setOnce(&f.taskID, name, value)
	case "client_msg_id":
		return setOnce(&f.clientMsgID, name, value)
	case "body":
		if f.body != nil {
			return platform.Validation("Field body dikirim lebih dari sekali.")
		}
		f.body = &value
		return nil
	default:
		return platform.Validation("Field tidak dikenal.")
	}
}

func setOnce(dst **uuid.UUID, name, value string) error {
	if *dst != nil {
		return platform.Validation("Field " + name + " dikirim lebih dari sekali.")
	}
	id, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return platform.Validation("Field " + name + " harus berisi ID yang valid.")
	}
	*dst = &id
	return nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	info, err := h.svc.Get(r.Context(), actor, pathUUID(r, "id"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, info)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		platform.WriteError(w, r, platform.ErrForbidden)
		return
	}
	ctx := r.Context()
	content, err := h.svc.Open(ctx, actor, pathUUID(r, "id"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	defer closeBody(ctx, content.Body)
	header := w.Header()
	header.Set("Content-Type", "application/octet-stream")
	header.Set("Content-Length", strconv.FormatInt(content.Size, 10))
	header.Set("Content-Disposition", ContentDisposition(content.Name))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	header.Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, content.Body); err != nil {
		slog.WarnContext(ctx, "stream download", "error", err)
	}
}

func closeBody(ctx context.Context, body io.Closer) {
	if err := body.Close(); err != nil {
		slog.ErrorContext(ctx, "close download body", "error", err)
	}
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if err := h.svc.Revoke(r.Context(), actor, pathUUID(r, "id")); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeRecipient(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if err := h.svc.RevokeRecipient(r.Context(), actor, pathUUID(r, "id"), pathUUID(r, "userId")); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func ContentDisposition(name string) string {
	var fallback strings.Builder
	for _, r := range name {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' || r == '%' {
			fallback.WriteByte('_')
			continue
		}
		fallback.WriteRune(r)
	}
	return `attachment; filename="` + fallback.String() + `"; filename*=UTF-8''` + encodeExtValue(name)
}

func encodeExtValue(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAttrChar(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0x0f])
	}
	return b.String()
}

func isAttrChar(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	return strings.IndexByte("!#$&+-.^_`|~", c) >= 0
}
