package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/identity"
	"golang.org/x/time/rate"
)

const SessionCookieName = "caminho_session"
const maxIdentityRequestBytes = 4096

type IdentityOptions struct {
	// Enable behind an HTTPS reverse proxy; direct TLS also enables Secure.
	SecureCookies    bool
	PublicDeployment bool
	OnSessionEnd     func(token string)
}

type identityHTTP struct {
	service     *identity.Service
	options     IdentityOptions
	credentials *rate.Limiter
}

type userDTO struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Role      identity.Role `json:"role"`
	CreatedAt string        `json:"createdAt"`
}

type sessionDTO struct {
	User      userDTO `json:"user"`
	ExpiresAt string  `json:"expiresAt"`
}

// RegisterIdentity adds the account endpoints. Resource handlers opt into
// account resolution separately; the declared profile role grants no privileges.
func RegisterIdentity(mux *http.ServeMux, service *identity.Service, options IdentityOptions) {
	h := &identityHTTP{service: service, options: options, credentials: rate.NewLimiter(rate.Every(2*time.Second), 10)}
	for path, route := range map[string]http.HandlerFunc{
		"/api/auth/register": h.register,
		"/api/auth/login":    h.login,
		"/api/auth/session":  h.current,
		"/api/auth/logout":   h.logout,
	} {
		mux.Handle(path, h.protect(route))
	}
}

func (h *identityHTTP) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Vary", "Cookie, Origin")
		if !h.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross_origin_request", "Use a mesma origem da plataforma para acessar sua conta.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *identityHTTP) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true // Non-browser clients need not supply Origin.
	}
	if len(origins) != 1 {
		return false
	}
	origin, err := url.Parse(origins[0])
	scheme := "http"
	if h.options.SecureCookies || r.TLS != nil {
		scheme = "https"
	}
	return err == nil && origin.Scheme == scheme && strings.EqualFold(origin.Host, r.Host) &&
		origin.User == nil && origin.Path == "" && origin.RawQuery == "" && origin.Fragment == ""
}

func (h *identityHTTP) readCredentials(w http.ResponseWriter, r *http.Request, target any) bool {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return false
	}
	if !acceptsJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxIdentityRequestBytes)
	if err := decodeSingleJSON(r.Body, target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "A requisição de acesso excede o tamanho permitido.")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_json", "Envie um objeto JSON válido somente com os campos esperados.")
		}
		return false
	}
	return true
}

func (h *identityHTTP) allowCredentials(w http.ResponseWriter) bool {
	if !h.credentials.Allow() {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusTooManyRequests, "access_rate_limited", "Aguarde um momento antes de tentar acessar novamente.")
		return false
	}
	return true
}

func (h *identityHTTP) register(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name     *string        `json:"name"`
		Password *string        `json:"password"`
		Role     *identity.Role `json:"role"`
	}
	if !h.readCredentials(w, r, &request) {
		return
	}
	if request.Name == nil || request.Password == nil || request.Role == nil {
		writeError(w, http.StatusBadRequest, "missing_credentials", "Informe name, password e role como texto.")
		return
	}
	if !h.allowCredentials(w) {
		return
	}
	user, err := h.service.Register(r.Context(), *request.Name, *request.Password, *request.Role)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		User userDTO `json:"user"`
	}{mapUser(user)})
}

func (h *identityHTTP) login(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name     *string `json:"name"`
		Password *string `json:"password"`
	}
	if !h.readCredentials(w, r, &request) {
		return
	}
	if request.Name == nil || request.Password == nil {
		writeError(w, http.StatusBadRequest, "missing_credentials", "Informe name e password como texto.")
		return
	}
	previous, err := sessionCookie(r)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	if !h.allowCredentials(w) {
		return
	}
	session, token, err := h.service.Login(r.Context(), *request.Name, *request.Password, previous)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	if previous != "" && h.options.OnSessionEnd != nil {
		h.options.OnSessionEnd(previous)
	}
	h.setCookie(w, r, token, session.ExpiresAt)
	writeJSON(w, http.StatusOK, mapSession(session))
}

func (h *identityHTTP) current(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	token, err := sessionCookie(r)
	var session identity.Session
	if err == nil {
		session, err = h.service.Current(r.Context(), token)
	}
	if err != nil {
		// A delayed lookup must not clear a newer login's cookie. Only login
		// and logout write cookies; browser expiration handles stale cookies.
		writeIdentityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapSession(session))
}

func (h *identityHTTP) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if r.ContentLength != 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "Sair da conta não recebe corpo.")
		return
	}
	token, err := sessionCookie(r)
	if err == nil {
		err = h.service.Logout(r.Context(), token)
	}
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	if token != "" && h.options.OnSessionEnd != nil {
		h.options.OnSessionEnd(token)
	}
	h.setCookie(w, r, "", time.Time{})
	w.WriteHeader(http.StatusNoContent)
}

func sessionCookie(r *http.Request) (string, error) {
	var value string
	found := false
	for _, cookie := range r.Cookies() {
		if cookie.Name == SessionCookieName {
			if found {
				return "", identity.ErrSession
			}
			found, value = true, cookie.Value
		}
	}
	// net/http drops malformed cookie values. A declared but unparseable
	// session cookie must not silently become an anonymous request.
	declared := sessionCookieCount(r)
	if declared > 1 || declared == 1 && !found {
		return "", identity.ErrSession
	}
	return value, nil
}

func sessionCookieCount(r *http.Request) int {
	count := 0
	for _, line := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(line, ";") {
			name, _, _ := strings.Cut(strings.TrimSpace(part), "=")
			if strings.TrimSpace(name) == SessionCookieName {
				count++
			}
		}
	}
	return count
}

func (h *identityHTTP) setCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	cookie := &http.Cookie{
		Name: SessionCookieName, Value: token, Path: "/api", HttpOnly: true,
		Secure: h.options.SecureCookies || r.TLS != nil, SameSite: http.SameSiteLaxMode,
		MaxAge: int(identity.SessionLifetime.Seconds()), Expires: expires,
	}
	if token == "" {
		cookie.MaxAge, cookie.Expires = -1, time.Unix(1, 0).UTC()
	}
	http.SetCookie(w, cookie)
}

func mapUser(user identity.User) userDTO {
	return userDTO{ID: user.ID, Name: user.Name, Role: user.Role, CreatedAt: formatResponseTime(user.CreatedAt)}
}

func mapSession(session identity.Session) sessionDTO {
	return sessionDTO{User: mapUser(session.User), ExpiresAt: formatResponseTime(session.ExpiresAt)}
}

func writeIdentityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrName):
		writeError(w, http.StatusBadRequest, "invalid_name", "Use um nome com 1 a 100 caracteres, sem caracteres de controle.")
	case errors.Is(err, identity.ErrPassword):
		writeError(w, http.StatusBadRequest, "invalid_password",
			fmt.Sprintf("Use uma senha com %d a %d caracteres.", identity.MinPasswordCharacters, identity.MaxPasswordCharacters))
	case errors.Is(err, identity.ErrRole):
		writeError(w, http.StatusBadRequest, "invalid_role", "Selecione aluno ou professor para a identificação do perfil.")
	case errors.Is(err, identity.ErrNameTaken):
		writeError(w, http.StatusConflict, "name_unavailable", "Esse nome de acesso já está em uso.")
	case errors.Is(err, identity.ErrCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Nome ou senha inválidos.")
	case errors.Is(err, identity.ErrSession):
		writeError(w, http.StatusUnauthorized, "invalid_session", "Sua sessão é inválida ou expirou. Entre novamente.")
	case errors.Is(err, identity.ErrBusy):
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "access_busy", "Aguarde um momento antes de tentar acessar novamente.")
	default:
		writeInternalError(w)
	}
}
