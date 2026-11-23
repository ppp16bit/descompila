package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/identity"
	"github.com/ppp16bit/tcc-project/backend/internal/rooms"
)

// optionalUser keeps an absent session anonymous, but never downgrades a
// presented invalid/expired credential to a guest write. A nil receiver is the
// legacy composition without an account service and cannot authenticate cookies.
func (h *identityHTTP) optionalUser(w http.ResponseWriter, r *http.Request) (*identity.User, bool) {
	if sessionCookieCount(r) == 0 {
		return nil, true
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Origin")
	token, err := sessionCookie(r)
	if err != nil {
		writeIdentityError(w, err)
		return nil, false
	}
	if h == nil || h.service == nil {
		writeError(w, http.StatusServiceUnavailable, "identity_unavailable", "O serviço de contas não está disponível nesta composição.")
		return nil, false
	}
	if !h.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross_origin_request", "Use a mesma origem da plataforma para acessar sua conta.")
		return nil, false
	}
	session, err := h.service.Current(r.Context(), token)
	if err != nil {
		writeIdentityError(w, err)
		return nil, false
	}
	return &session.User, true
}

func (h *identityHTTP) requiredUser(w http.ResponseWriter, r *http.Request) (*identity.User, bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Origin")
	user, ok := h.optionalUser(w, r)
	if !ok {
		return nil, false
	}
	if user == nil {
		writeIdentityError(w, identity.ErrSession)
		return nil, false
	}
	return user, true
}

func (h *identityHTTP) resourceCreator(w http.ResponseWriter, r *http.Request) (*identity.User, bool) {
	if h != nil && h.options.PublicDeployment {
		return h.requiredUser(w, r)
	}
	return h.optionalUser(w, r)
}

func (h *identityHTTP) roomUser(w http.ResponseWriter, r *http.Request, manager *rooms.Manager, token string) (*identity.User, bool, bool) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := h.optionalUser(w, r)
	if !ok {
		return nil, false, false
	}
	userID := ""
	if user != nil {
		userID = user.ID
	}
	bound, err := manager.CheckAccount(r.PathValue("id"), token, userID)
	if err != nil {
		writeRoomError(w, err)
		return nil, false, false
	}
	return user, bound, true
}

// Bound the session lookup used at admission and during the socket lifetime.
func (h *identityHTTP) sessionCheck(r *http.Request, userID string) func() error {
	token, _ := sessionCookie(r)
	return func() error {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		session, err := h.service.Current(ctx, token)
		if err != nil {
			return err
		}
		if session.User.ID != userID {
			return identity.ErrSession
		}
		return nil
	}
}

func optionalUserID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}
