package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"parbin/backend/internal/config"
	"parbin/backend/internal/service"
	"parbin/backend/internal/store"
)

const adminContextKey = "currentAdmin"

type Server struct {
	cfg          config.Config
	authService  *service.AuthService
	eventService *service.EventService
}

type eventRequest struct {
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Date            string   `json:"date"`
	EndDate         string   `json:"endDate"`
	Location        string   `json:"location"`
	Image           string   `json:"image"`
	Tags            []string `json:"tags"`
	SourceEventPage string   `json:"sourceEventPage"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type mfaSetupRequest struct {
	MFAToken string `json:"mfaToken"`
}

type mfaCodeRequest struct {
	MFAToken string `json:"mfaToken"`
	Code     string `json:"code"`
}

type mfaDisableRequest struct {
	Code string `json:"code"`
}

type tagResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type eventResponse struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Date            string   `json:"date"`
	EndDate         string   `json:"endDate"`
	Location        string   `json:"location"`
	Image           string   `json:"image"`
	Tags            []string `json:"tags"`
	SourceEventPage *string  `json:"sourceEventPage"`
}

type suggestionResponse struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Date            string   `json:"date"`
	EndDate         string   `json:"endDate"`
	Location        string   `json:"location"`
	Image           string   `json:"image"`
	Tags            []string `json:"tags"`
	Status          string   `json:"status"`
	SourceEventID   *string  `json:"sourceEventId"`
	SourceEventPage *string  `json:"sourceEventPage"`
	CreatedAt       string   `json:"createdAt"`
	ReviewedAt      *string  `json:"reviewedAt"`
	ReviewedBy      *string  `json:"reviewedBy"`
}

func NewRouter(cfg config.Config, authService *service.AuthService, eventService *service.EventService) *gin.Engine {
	server := &Server{
		cfg:          cfg,
		authService:  authService,
		eventService: eventService,
	}

	corsConfig := cors.Config{
		AllowOrigins:     []string{cfg.FrontendOrigin},
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodOptions},
		AllowHeaders:     []string{"Content-Type"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
	if cfg.CORSAllowExtensions {
		corsConfig.AllowOriginWithContextFunc = allowExtensionOrigin
	}

	router := gin.Default()
	router.Use(cors.New(corsConfig))

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := router.Group("/api")
	api.GET("/tags", server.listTags)
	api.GET("/events", server.listEvents)
	api.GET("/events/past", server.listPastEvents)
	api.GET("/events/:id", server.getEvent)
	api.GET("/event-suggestions/source-urls", server.listSourceEventPages)
	api.POST("/event-suggestions", server.createSuggestion)
	api.POST("/auth/login", server.login)
	api.POST("/auth/logout", server.logout)
	api.POST("/auth/mfa/setup", server.beginMFASetup)
	api.POST("/auth/mfa/setup/confirm", server.confirmMFASetup)
	api.POST("/auth/mfa/verify", server.verifyMFA)
	api.GET("/auth/me", server.requireAdmin(), server.me)

	admin := api.Group("/")
	admin.Use(server.requireAdmin())
	admin.POST("/auth/mfa/disable", server.disableMFA)
	admin.POST("/auth/mfa/reset", server.resetMFA)
	admin.POST("/events", server.createEvent)
	admin.PUT("/events/:id", server.updateEvent)
	admin.GET("/admin/dashboard", server.getDashboard)
	admin.GET("/admin/event-suggestions", server.listSuggestions)
	admin.POST("/admin/event-suggestions/:id/approve", server.approveSuggestion)
	admin.POST("/admin/event-suggestions/:id/reject", server.rejectSuggestion)

	return router
}

// Browser extensions get unique per-install origins, so they are matched by
// scheme and limited to the public endpoints the Parbin extension calls.
var extensionPublicPaths = map[string]struct{}{
	"/healthz":                           {},
	"/api/tags":                          {},
	"/api/event-suggestions":             {},
	"/api/event-suggestions/source-urls": {},
}

func allowExtensionOrigin(c *gin.Context, origin string) bool {
	if _, ok := extensionPublicPaths[c.Request.URL.Path]; !ok {
		return false
	}
	for _, scheme := range cors.ExtensionSchemas {
		if strings.HasPrefix(origin, scheme) {
			return true
		}
	}
	return false
}

func (s *Server) listTags(c *gin.Context) {
	tags, err := s.eventService.ListTags(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	response := make([]tagResponse, 0, len(tags))
	for _, tag := range tags {
		response = append(response, tagResponse{ID: tag.ID, Name: tag.Name})
	}

	c.JSON(http.StatusOK, gin.H{"tags": response})
}

func (s *Server) listEvents(c *gin.Context) {
	events, err := s.eventService.ListEvents(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	response := make([]eventResponse, 0, len(events))
	for _, event := range events {
		response = append(response, s.toEventResponse(event))
	}

	c.JSON(http.StatusOK, gin.H{"events": response})
}

func (s *Server) listPastEvents(c *gin.Context) {
	events, err := s.eventService.ListPastEvents(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	response := make([]eventResponse, 0, len(events))
	for _, event := range events {
		response = append(response, s.toEventResponse(event))
	}

	c.JSON(http.StatusOK, gin.H{"events": response})
}

func (s *Server) getEvent(c *gin.Context) {
	event, err := s.eventService.GetEvent(c.Request.Context(), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"event": s.toEventResponse(event)})
}

func (s *Server) createEvent(c *gin.Context) {
	var req eventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	event, err := s.eventService.CreateEvent(c.Request.Context(), service.EventPayload(req))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"event": s.toEventResponse(event)})
}

func (s *Server) updateEvent(c *gin.Context) {
	var req eventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	event, err := s.eventService.UpdateEvent(c.Request.Context(), c.Param("id"), service.EventPayload(req))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"event": s.toEventResponse(event)})
}

func (s *Server) listSourceEventPages(c *gin.Context) {
	urls, err := s.eventService.ListDistinctSourceEventPages(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{"urls": urls})
}

func (s *Server) createSuggestion(c *gin.Context) {
	var req eventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	suggestion, err := s.eventService.CreateSuggestion(c.Request.Context(), service.EventPayload(req))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"suggestion": s.toSuggestionResponse(suggestion)})
}

func (s *Server) getDashboard(c *gin.Context) {
	stats, err := s.eventService.GetDashboard(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, stats)
}

func (s *Server) listSuggestions(c *gin.Context) {
	suggestions, err := s.eventService.ListSuggestions(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	response := make([]suggestionResponse, 0, len(suggestions))
	for _, suggestion := range suggestions {
		response = append(response, s.toSuggestionResponse(suggestion))
	}

	c.JSON(http.StatusOK, gin.H{"suggestions": response})
}

func (s *Server) approveSuggestion(c *gin.Context) {
	admin := currentAdmin(c)
	suggestion, event, err := s.eventService.ApproveSuggestion(
		c.Request.Context(),
		c.Param("id"),
		admin.ID,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"suggestion": s.toSuggestionResponse(suggestion),
		"event":      s.toEventResponse(event),
	})
}

func (s *Server) rejectSuggestion(c *gin.Context) {
	admin := currentAdmin(c)
	suggestion, err := s.eventService.RejectSuggestion(
		c.Request.Context(),
		c.Param("id"),
		admin.ID,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"suggestion": s.toSuggestionResponse(suggestion)})
}

func (s *Server) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := s.authService.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	if result.MFARequired {
		c.JSON(http.StatusOK, mfaChallengeResponse(result))
		return
	}

	setSessionCookie(c, s.cfg, result.Token, result.ExpiresAt)
	c.JSON(http.StatusOK, gin.H{"admin": sanitizeAdmin(result.Admin)})
}

func (s *Server) beginMFASetup(c *gin.Context) {
	var req mfaSetupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	secret, otpauthURL, err := s.authService.BeginMFASetup(c.Request.Context(), req.MFAToken)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"secret":     secret,
		"otpauthUrl": otpauthURL,
	})
}

func (s *Server) confirmMFASetup(c *gin.Context) {
	var req mfaCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	admin, token, expiresAt, err := s.authService.ConfirmMFASetup(
		c.Request.Context(),
		req.MFAToken,
		req.Code,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	setSessionCookie(c, s.cfg, token, expiresAt)
	c.JSON(http.StatusOK, gin.H{"admin": sanitizeAdmin(admin)})
}

func (s *Server) verifyMFA(c *gin.Context) {
	var req mfaCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	admin, token, expiresAt, err := s.authService.VerifyMFA(
		c.Request.Context(),
		req.MFAToken,
		req.Code,
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	setSessionCookie(c, s.cfg, token, expiresAt)
	c.JSON(http.StatusOK, gin.H{"admin": sanitizeAdmin(admin)})
}

func (s *Server) disableMFA(c *gin.Context) {
	var req mfaDisableRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	admin := currentAdmin(c)
	if err := s.authService.DisableMFA(c.Request.Context(), admin.ID, req.Code); err != nil {
		handleServiceError(c, err)
		return
	}

	clearSessionCookie(c, s.cfg)
	c.Status(http.StatusNoContent)
}

func (s *Server) resetMFA(c *gin.Context) {
	var req mfaDisableRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid request body")
		return
	}

	admin := currentAdmin(c)
	result, err := s.authService.ResetMFA(c.Request.Context(), admin.ID, req.Code)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	clearSessionCookie(c, s.cfg)
	c.JSON(http.StatusOK, mfaChallengeResponse(result))
}

func (s *Server) logout(c *gin.Context) {
	token, _ := c.Cookie(s.cfg.SessionCookieName)
	if err := s.authService.Logout(c.Request.Context(), token); err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	clearSessionCookie(c, s.cfg)
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"admin": sanitizeAdmin(currentAdmin(c))})
}

func (s *Server) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(s.cfg.SessionCookieName)
		if err != nil {
			respondError(c, http.StatusUnauthorized, "authentication required")
			c.Abort()
			return
		}

		admin, err := s.authService.GetAdminFromToken(c.Request.Context(), token)
		if err != nil {
			handleServiceError(c, err)
			c.Abort()
			return
		}

		c.Set(adminContextKey, admin)
		c.Next()
	}
}

func currentAdmin(c *gin.Context) store.Admin {
	value, _ := c.Get(adminContextKey)
	admin, _ := value.(store.Admin)
	return admin
}

func sanitizeAdmin(admin store.Admin) gin.H {
	return gin.H{
		"id":         admin.ID,
		"email":      admin.Email,
		"mfaEnabled": admin.MFAEnabled,
		"createdAt":  admin.CreatedAt.Format(time.RFC3339),
	}
}

func mfaChallengeResponse(result service.LoginResult) gin.H {
	return gin.H{
		"mfaToken":         result.MFAToken,
		"mfaSetupRequired": result.MFASetupRequired,
		"expiresAt":        result.MFATokenExpiresAt.Format(time.RFC3339),
	}
}

func (s *Server) toEventResponse(event store.Event) eventResponse {
	return eventResponse{
		ID:              event.ID,
		Title:           event.Title,
		Description:     event.Description,
		Date:            formatLocalDateTime(event.StartsAt, s.cfg.Location),
		EndDate:         formatLocalDateTime(event.EndsAt, s.cfg.Location),
		Location:        event.Location,
		Image:           event.ImageURL,
		Tags:            nonNilTags(event.Tags),
		SourceEventPage: event.SourceEventPage,
	}
}

func (s *Server) toSuggestionResponse(suggestion store.EventSuggestion) suggestionResponse {
	var reviewedAt *string
	if suggestion.ReviewedAt != nil {
		formatted := formatLocalDateTime(*suggestion.ReviewedAt, s.cfg.Location)
		reviewedAt = &formatted
	}

	return suggestionResponse{
		ID:              suggestion.ID,
		Title:           suggestion.Title,
		Description:     suggestion.Description,
		Date:            formatLocalDateTime(suggestion.StartsAt, s.cfg.Location),
		EndDate:         formatLocalDateTime(suggestion.EndsAt, s.cfg.Location),
		Location:        suggestion.Location,
		Image:           suggestion.ImageURL,
		Tags:            nonNilTags(suggestion.Tags),
		Status:          suggestion.Status,
		SourceEventID:   suggestion.SourceEventID,
		SourceEventPage: suggestion.SourceEventPage,
		CreatedAt:       formatLocalDateTime(suggestion.CreatedAt, s.cfg.Location),
		ReviewedAt:      reviewedAt,
		ReviewedBy:      suggestion.ReviewedBy,
	}
}

func nonNilTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func formatLocalDateTime(value time.Time, location *time.Location) string {
	return value.In(location).Format("2006-01-02T15:04:05")
}

func setSessionCookie(c *gin.Context, cfg config.Config, token string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}

	c.SetSameSite(http.SameSiteNoneMode)
	c.SetCookie(
		cfg.SessionCookieName,
		token,
		maxAge,
		"/",
		"",
		cfg.SessionSecureCookies,
		true,
	)
}

func clearSessionCookie(c *gin.Context, cfg config.Config) {
	c.SetSameSite(http.SameSiteNoneMode)
	c.SetCookie(cfg.SessionCookieName, "", -1, "/", "", cfg.SessionSecureCookies, true)
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrValidation):
		respondError(c, http.StatusBadRequest, trimErrorPrefix(err.Error()))
	case errors.Is(err, service.ErrInvalidCredentials):
		respondError(c, http.StatusUnauthorized, "invalid credentials")
	case errors.Is(err, service.ErrInvalidMFACode):
		respondError(c, http.StatusUnauthorized, "invalid authentication code")
	case errors.Is(err, service.ErrMFATokenInvalid):
		respondError(c, http.StatusUnauthorized, "authentication challenge expired, sign in again")
	case errors.Is(err, service.ErrMFALockedOut):
		respondError(c, http.StatusTooManyRequests, "too many authentication attempts")
	case errors.Is(err, service.ErrUnauthorized):
		respondError(c, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, store.ErrNotFound):
		respondError(c, http.StatusNotFound, "resource not found")
	case errors.Is(err, store.ErrConflict):
		respondError(c, http.StatusConflict, "resource already processed")
	default:
		respondError(c, http.StatusInternalServerError, err.Error())
	}
}

func respondError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": strings.TrimSpace(message)})
}

func trimErrorPrefix(message string) string {
	parts := strings.Split(message, ":")
	return strings.TrimSpace(parts[len(parts)-1])
}
