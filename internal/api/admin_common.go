package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/auth"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

func validateHTTPSURL(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}
	return strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "/")
}

func (s *Server) handleAdminGetChurch(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetChurch(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "church settings")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleAdminUpdateChurch(w http.ResponseWriter, r *http.Request) {
	current, err := s.store.GetChurch(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "church settings")
		return
	}
	var input models.ChurchSettings
	if apiErr := decodeJSON(w, r, &input, 64<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	fields := map[string]string{}
	if v, msg := trimRequired(input.ChurchName, 160); msg != "" {
		fields["church_name"] = msg
	} else {
		input.ChurchName = v
	}
	if v, msg := trimOptional(input.Alias, 160); msg != "" {
		fields["alias"] = msg
	} else {
		input.Alias = v
	}
	input.Tagline, _ = trimOptional(input.Tagline, 200)
	input.Address, _ = trimOptional(input.Address, 400)
	if v, msg := trimRequired(input.Address, 400); msg != "" {
		fields["address"] = msg
	} else {
		input.Address = v
	}
	input.Phone, _ = trimOptional(input.Phone, 60)
	input.Email, _ = trimOptional(input.Email, 254)
	if input.Email != "" && !validEmail(input.Email) {
		fields["email"] = "Enter a valid email address."
	}
	input.GivingInfo, _ = trimOptional(input.GivingInfo, 2000)
	input.OfficeHours, _ = trimOptional(input.OfficeHours, 300)
	input.ProgrammeNote, _ = trimOptional(input.ProgrammeNote, 1000)
	urls := map[string]*string{
		"map_url": &input.MapURL, "facebook_url": &input.FacebookURL,
		"youtube_url": &input.YouTubeURL, "instagram_url": &input.InstagramURL,
		"x_url": &input.XURL, "domi_radio_url": &input.DomiRadioURL,
		"domi_radio_app_url": &input.DomiRadioAppURL, "domi_radio_play_url": &input.DomiRadioPlayURL,
	}
	for name, ptr := range urls {
		trimmed, msg := trimOptional(*ptr, 500)
		if msg != "" {
			fields[name] = msg
		} else if !validateHTTPSURL(trimmed) {
			fields[name] = "Enter a full http(s) URL or a path beginning with /."
		} else {
			*ptr = trimmed
		}
	}
	if len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	current = input
	if err := s.store.UpdateChurch(r.Context(), current); err != nil {
		writeStoreError(w, r, s, err, "church settings")
		return
	}
	updated, err := s.store.GetChurch(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "church settings")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type adminUserInput struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Password string `json:"password"`
	IsActive *bool  `json:"is_active"`
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListAdminUsers(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "admin users")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": users})
}

func validateAdminUserInput(input *adminUserInput) map[string]string {
	fields := map[string]string{}
	input.Email, _ = trimRequired(strings.ToLower(input.Email), 254)
	if input.Email == "" {
		fields["email"] = "This field is required."
	} else if !validEmail(input.Email) {
		fields["email"] = "Enter a valid email address."
	}
	input.Name, _ = trimRequired(input.Name, 120)
	if input.Name == "" {
		fields["name"] = "This field is required."
	}
	if input.Role != "admin" && input.Role != "editor" {
		fields["role"] = "Role must be admin or editor."
	}
	return fields
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var input adminUserInput
	if apiErr := decodeJSON(w, r, &input, 16<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if input.IsActive == nil {
		active := true
		input.IsActive = &active
	}
	fields := validateAdminUserInput(&input)
	if len(input.Password) < 10 {
		fields["password"] = "Password must be at least 10 characters."
	}
	if len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		s.logError(r, err, "password hash failed")
		writeError(w, internalError())
		return
	}
	user := &models.AdminUser{Email: input.Email, Name: input.Name, Role: input.Role, IsActive: *input.IsActive}
	if err := s.store.CreateAdminUser(r.Context(), user, hash); err != nil {
		writeStoreError(w, r, s, err, "admin user")
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Admin user not found."))
		return
	}
	existing, err := s.store.GetAdminUser(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "admin user")
		return
	}
	var input adminUserInput
	if apiErr := decodeJSON(w, r, &input, 16<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if input.IsActive == nil {
		active := existing.IsActive
		input.IsActive = &active
	}
	fields := validateAdminUserInput(&input)
	if input.Password != "" && len(input.Password) < 10 {
		fields["password"] = "Password must be at least 10 characters."
	}
	if len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if existing.Role == "admin" && existing.IsActive && (input.Role != "admin" || !*input.IsActive) {
		users, err := s.store.ListAdminUsers(r.Context())
		if err != nil {
			writeStoreError(w, r, s, err, "admin users")
			return
		}
		count := 0
		for _, u := range users {
			if u.Role == "admin" && u.IsActive && u.ID != existing.ID {
				count++
			}
		}
		if count == 0 {
			writeError(w, conflict("At least one active administrator is required."))
			return
		}
	}
	var hash *string
	if input.Password != "" {
		h, err := auth.HashPassword(input.Password)
		if err != nil {
			s.logError(r, err, "password hash failed")
			writeError(w, internalError())
			return
		}
		hash = &h
	}
	existing.Email = input.Email
	existing.Name = input.Name
	existing.Role = input.Role
	existing.IsActive = *input.IsActive
	if err := s.store.UpdateAdminUser(r.Context(), &existing, hash); err != nil {
		writeStoreError(w, r, s, err, "admin user")
		return
	}
	if hash != nil || !existing.IsActive {
		if err := s.store.DeleteSessionsForAdminUser(r.Context(), existing.ID); err != nil {
			s.logError(r, err, "revoke updated user sessions failed")
		}
	}
	updated, err := s.store.GetAdminUser(r.Context(), existing.ID)
	if err != nil {
		writeStoreError(w, r, s, err, "admin user")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Admin user not found."))
		return
	}
	if me := currentAdmin(r); me != nil && me.ID == id {
		writeError(w, conflict("You cannot delete your own account."))
		return
	}
	target, err := s.store.GetAdminUser(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "admin user")
		return
	}
	if target.Role == "admin" && target.IsActive {
		users, err := s.store.ListAdminUsers(r.Context())
		if err != nil {
			writeStoreError(w, r, s, err, "admin users")
			return
		}
		count := 0
		for _, u := range users {
			if u.Role == "admin" && u.IsActive && u.ID != id {
				count++
			}
		}
		if count == 0 {
			writeError(w, conflict("At least one active administrator is required."))
			return
		}
	}
	if err := s.store.DeleteAdminUser(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, notFound("Admin user not found."))
			return
		}
		s.logError(r, err, "delete admin user failed")
		writeError(w, internalError())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
