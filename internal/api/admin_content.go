package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/auth"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

func (s *Server) registerProgrammeRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/programmes", s.admin(nil, s.handleAdminListProgrammes))
	mux.Handle("POST /api/v1/admin/programmes", s.admin(nil, s.handleAdminCreateProgramme))
	mux.Handle("GET /api/v1/admin/programmes/{id}", s.admin(nil, s.handleAdminGetProgramme))
	mux.Handle("PUT /api/v1/admin/programmes/{id}", s.admin(nil, s.handleAdminUpdateProgramme))
	mux.Handle("DELETE /api/v1/admin/programmes/{id}", s.admin(nil, s.handleAdminDeleteProgramme))
}

func validateProgramme(p *models.Programme) map[string]string {
	fields := map[string]string{}
	if p.DayOfWeek < 0 || p.DayOfWeek > 6 {
		fields["day_of_week"] = "Day must be between 0 (Sunday) and 6 (Saturday)."
	}
	p.StartTime = strings.TrimSpace(p.StartTime)
	if _, err := time.Parse("15:04", p.StartTime); err != nil {
		fields["start_time"] = "Enter a time in HH:MM format."
	}
	p.EndTime = strings.TrimSpace(p.EndTime)
	if p.EndTime != "" {
		if _, err := time.Parse("15:04", p.EndTime); err != nil {
			fields["end_time"] = "Enter a time in HH:MM format."
		}
	}
	p.Title, _ = trimRequired(p.Title, 160)
	if p.Title == "" {
		fields["title"] = "This field is required."
	}
	p.Note, _ = trimOptional(p.Note, 500)
	if p.DisplayOrder < 0 {
		fields["display_order"] = "Display order cannot be negative."
	}
	return fields
}

func (s *Server) handleAdminListProgrammes(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListProgrammes(r.Context(), false)
	if err != nil {
		writeStoreError(w, r, s, err, "programmes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminGetProgramme(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Programme not found."))
		return
	}
	item, err := s.store.GetProgramme(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "programme")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminCreateProgramme(w http.ResponseWriter, r *http.Request) {
	var input models.Programme
	if apiErr := decodeJSON(w, r, &input, 32<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if fields := validateProgramme(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.CreateProgramme(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "programme")
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (s *Server) handleAdminUpdateProgramme(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Programme not found."))
		return
	}
	var input models.Programme
	if apiErr := decodeJSON(w, r, &input, 32<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	input.ID = id
	if fields := validateProgramme(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.UpdateProgramme(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "programme")
		return
	}
	item, err := s.store.GetProgramme(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "programme")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminDeleteProgramme(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Programme not found."))
		return
	}
	if err := s.store.DeleteProgramme(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "programme")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- service units ----------------------------------------------------------

func (s *Server) registerServiceUnitRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/service-units", s.admin(nil, s.handleAdminListUnits))
	mux.Handle("POST /api/v1/admin/service-units", s.admin(nil, s.handleAdminCreateUnit))
	mux.Handle("GET /api/v1/admin/service-units/{id}", s.admin(nil, s.handleAdminGetUnit))
	mux.Handle("PUT /api/v1/admin/service-units/{id}", s.admin(nil, s.handleAdminUpdateUnit))
	mux.Handle("DELETE /api/v1/admin/service-units/{id}", s.admin(nil, s.handleAdminDeleteUnit))
}

func validSlug(value string) bool {
	if value == "" || len(value) > 100 {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') {
			return false
		}
	}
	return true
}

func validateStringList(name string, list []string, maxItems, maxLen int, fields map[string]string, requiredEach bool) []string {
	if len(list) > maxItems {
		fields[name] = "Too many entries."
		return list
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" {
			if requiredEach {
				fields[name] = "Entries cannot be empty."
			}
			continue
		}
		if len([]rune(item)) > maxLen {
			fields[name] = "An entry is too long."
			continue
		}
		out = append(out, item)
	}
	return out
}

func validateServiceUnit(u *models.ServiceUnit) map[string]string {
	fields := map[string]string{}
	u.Slug = strings.ToLower(strings.TrimSpace(u.Slug))
	if u.Slug == "" {
		u.Slug = auth.Slugify(u.Name)
	}
	if !validSlug(u.Slug) {
		fields["slug"] = "Slug must use lowercase letters, numbers and hyphens."
	}
	u.Name, _ = trimRequired(u.Name, 160)
	if u.Name == "" {
		fields["name"] = "This field is required."
	}
	switch u.Category {
	case "welcome", "order", "teach", "worship", "tech":
	default:
		fields["category"] = "Choose a valid category."
	}
	u.Icon, _ = trimOptional(u.Icon, 8)
	u.Tagline, _ = trimOptional(u.Tagline, 240)
	u.Description, _ = trimRequired(u.Description, 5000)
	if u.Description == "" {
		fields["description"] = "This field is required."
	}
	u.Responsibilities = validateStringList("responsibilities", u.Responsibilities, 30, 500, fields, true)
	u.Members = validateStringList("members", u.Members, 100, 160, fields, true)
	u.MembershipRequirements = validateStringList("membership_requirements", u.MembershipRequirements, 30, 500, fields, true)
	u.HowToJoin = validateStringList("how_to_join", u.HowToJoin, 20, 500, fields, true)
	if len(u.Leadership) > 30 {
		fields["leadership"] = "Too many leadership entries."
	}
	for i := range u.Leadership {
		u.Leadership[i].Role, _ = trimRequired(u.Leadership[i].Role, 120)
		u.Leadership[i].Name, _ = trimRequired(u.Leadership[i].Name, 160)
		if u.Leadership[i].Role == "" || u.Leadership[i].Name == "" {
			fields["leadership"] = "Every leadership entry needs a role and a name."
		}
	}
	u.MeetingInfo, _ = trimOptional(u.MeetingInfo, 1000)
	u.ContactInfo, _ = trimOptional(u.ContactInfo, 1000)
	if u.DisplayOrder < 0 {
		fields["display_order"] = "Display order cannot be negative."
	}
	return fields
}

func (s *Server) handleAdminListUnits(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListServiceUnits(r.Context(), false)
	if err != nil {
		writeStoreError(w, r, s, err, "service units")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminGetUnit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Service unit not found."))
		return
	}
	item, err := s.store.GetServiceUnit(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "service unit")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminCreateUnit(w http.ResponseWriter, r *http.Request) {
	var input models.ServiceUnit
	if apiErr := decodeJSON(w, r, &input, 128<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if fields := validateServiceUnit(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.CreateServiceUnit(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "service unit")
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (s *Server) handleAdminUpdateUnit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Service unit not found."))
		return
	}
	var input models.ServiceUnit
	if apiErr := decodeJSON(w, r, &input, 128<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	input.ID = id
	if fields := validateServiceUnit(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.UpdateServiceUnit(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "service unit")
		return
	}
	item, err := s.store.GetServiceUnit(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "service unit")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminDeleteUnit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Service unit not found."))
		return
	}
	if err := s.store.DeleteServiceUnit(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "service unit")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- announcements ----------------------------------------------------------

func (s *Server) registerAnnouncementRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/announcements", s.admin(nil, s.handleAdminListAnnouncements))
	mux.Handle("POST /api/v1/admin/announcements", s.admin(nil, s.handleAdminCreateAnnouncement))
	mux.Handle("GET /api/v1/admin/announcements/{id}", s.admin(nil, s.handleAdminGetAnnouncement))
	mux.Handle("PUT /api/v1/admin/announcements/{id}", s.admin(nil, s.handleAdminUpdateAnnouncement))
	mux.Handle("DELETE /api/v1/admin/announcements/{id}", s.admin(nil, s.handleAdminDeleteAnnouncement))
}

func validateAnnouncement(a *models.Announcement) map[string]string {
	fields := map[string]string{}
	a.Label, _ = trimOptional(a.Label, 160)
	a.Title, _ = trimRequired(a.Title, 500)
	if a.Title == "" {
		fields["title"] = "This field is required."
	}
	a.Body, _ = trimOptional(a.Body, 5000)
	if a.SlideType == "" {
		a.SlideType = "content"
	}
	switch a.SlideType {
	case "title", "content", "close":
	default:
		fields["slide_type"] = "Choose title, content or close."
	}
	if a.BGVariant == 0 {
		a.BGVariant = 2
	}
	if a.BGVariant < 1 || a.BGVariant > 5 {
		fields["bg_variant"] = "Choose a background variant between 1 and 5."
	}
	if len(a.Items) > 20 {
		fields["items"] = "Too many items."
	}
	cleanItems := make([][]string, 0, len(a.Items))
	for _, pair := range a.Items {
		if len(pair) != 2 {
			fields["items"] = "Each item must contain a label and a description."
			continue
		}
		left, m1 := trimRequired(pair[0], 160)
		right, m2 := trimRequired(pair[1], 500)
		if m1 != "" || m2 != "" {
			fields["items"] = "Each item needs a label and a description."
			continue
		}
		cleanItems = append(cleanItems, []string{left, right})
	}
	a.Items = cleanItems
	a.Subtitle, _ = trimOptional(a.Subtitle, 500)
	a.ImageURL, _ = trimOptional(a.ImageURL, 500)
	if !validateHTTPSURL(a.ImageURL) {
		fields["image_url"] = "Enter a full http(s) URL or a path beginning with /."
	}
	if a.DisplayOrder < 0 {
		fields["display_order"] = "Display order cannot be negative."
	}
	return fields
}

func (s *Server) handleAdminListAnnouncements(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAnnouncements(r.Context(), false)
	if err != nil {
		writeStoreError(w, r, s, err, "announcements")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminGetAnnouncement(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Announcement not found."))
		return
	}
	item, err := s.store.GetAnnouncement(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "announcement")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	var input models.Announcement
	if apiErr := decodeJSON(w, r, &input, 128<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if fields := validateAnnouncement(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.CreateAnnouncement(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "announcement")
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (s *Server) handleAdminUpdateAnnouncement(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Announcement not found."))
		return
	}
	var input models.Announcement
	if apiErr := decodeJSON(w, r, &input, 128<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	input.ID = id
	if fields := validateAnnouncement(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.UpdateAnnouncement(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "announcement")
		return
	}
	item, err := s.store.GetAnnouncement(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "announcement")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminDeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Announcement not found."))
		return
	}
	if err := s.store.DeleteAnnouncement(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "announcement")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- prayer bulletins -------------------------------------------------------

func (s *Server) registerPrayerBulletinRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/prayer-bulletins", s.admin(nil, s.handleAdminListPrayerBulletins))
	mux.Handle("POST /api/v1/admin/prayer-bulletins", s.admin(nil, s.handleAdminCreatePrayerBulletin))
	mux.Handle("GET /api/v1/admin/prayer-bulletins/{id}", s.admin(nil, s.handleAdminGetPrayerBulletin))
	mux.Handle("PUT /api/v1/admin/prayer-bulletins/{id}", s.admin(nil, s.handleAdminUpdatePrayerBulletin))
	mux.Handle("DELETE /api/v1/admin/prayer-bulletins/{id}", s.admin(nil, s.handleAdminDeletePrayerBulletin))
}

func validatePrayerBulletin(b *models.PrayerBulletin) map[string]string {
	fields := map[string]string{}
	b.Title, _ = trimRequired(b.Title, 200)
	if b.Title == "" {
		fields["title"] = "This field is required."
	}
	start, err := time.Parse("2006-01-02", strings.TrimSpace(b.WeekStart))
	if err != nil {
		fields["week_start"] = "Enter a date in YYYY-MM-DD format."
	}
	end, err2 := time.Parse("2006-01-02", strings.TrimSpace(b.WeekEnd))
	if err2 != nil {
		fields["week_end"] = "Enter a date in YYYY-MM-DD format."
	}
	if err == nil && err2 == nil && end.Before(start) {
		fields["week_end"] = "Week end cannot be before week start."
	}
	b.Guidelines, _ = trimOptional(b.Guidelines, 3000)
	if len(b.Days) > 14 {
		fields["days"] = "Too many days."
	}
	seen := map[string]bool{}
	for i := range b.Days {
		day := &b.Days[i]
		day.DayName, _ = trimRequired(day.DayName, 40)
		if day.DayName == "" {
			fields["days"] = "Each day needs a name."
		}
		day.DayDate = strings.TrimSpace(day.DayDate)
		dayDate, dayErr := time.Parse("2006-01-02", day.DayDate)
		if dayErr != nil {
			fields["days"] = "Each day needs a valid YYYY-MM-DD date."
		} else {
			if err == nil && err2 == nil && (dayDate.Before(start) || dayDate.After(end)) {
				fields["days"] = "Day dates must fall within the bulletin week."
			}
			if seen[day.DayDate] {
				fields["days"] = "Each day date must be unique."
			}
			seen[day.DayDate] = true
		}
		day.Theme, _ = trimOptional(day.Theme, 400)
		if len(day.Points) > 30 {
			fields["points"] = "Too many prayer points on a day."
		}
		for j := range day.Points {
			point := &day.Points[j]
			point.PrayerText, _ = trimRequired(point.PrayerText, 5000)
			if point.PrayerText == "" {
				fields["points"] = "Each prayer point needs text."
			}
			point.ScriptureRef, _ = trimOptional(point.ScriptureRef, 200)
			point.ScriptureText, _ = trimOptional(point.ScriptureText, 5000)
		}
	}
	return fields
}

func (s *Server) handleAdminListPrayerBulletins(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListPrayerBulletins(r.Context(), false)
	if err != nil {
		writeStoreError(w, r, s, err, "prayer bulletins")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminGetPrayerBulletin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Prayer bulletin not found."))
		return
	}
	item, err := s.store.GetPrayerBulletin(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "prayer bulletin")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminCreatePrayerBulletin(w http.ResponseWriter, r *http.Request) {
	var input models.PrayerBulletin
	if apiErr := decodeJSON(w, r, &input, 512<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if fields := validatePrayerBulletin(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.CreatePrayerBulletin(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "prayer bulletin")
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (s *Server) handleAdminUpdatePrayerBulletin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Prayer bulletin not found."))
		return
	}
	var input models.PrayerBulletin
	if apiErr := decodeJSON(w, r, &input, 512<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	input.ID = id
	if fields := validatePrayerBulletin(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.UpdatePrayerBulletin(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "prayer bulletin")
		return
	}
	writeJSON(w, http.StatusOK, input)
}

func (s *Server) handleAdminDeletePrayerBulletin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Prayer bulletin not found."))
		return
	}
	if err := s.store.DeletePrayerBulletin(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "prayer bulletin")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- hymns ------------------------------------------------------------------

func (s *Server) registerHymnRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/hymns", s.admin(nil, s.handleAdminListHymns))
	mux.Handle("POST /api/v1/admin/hymns", s.admin(nil, s.handleAdminCreateHymn))
	mux.Handle("GET /api/v1/admin/hymns/{id}", s.admin(nil, s.handleAdminGetHymn))
	mux.Handle("PUT /api/v1/admin/hymns/{id}", s.admin(nil, s.handleAdminUpdateHymn))
	mux.Handle("DELETE /api/v1/admin/hymns/{id}", s.admin(nil, s.handleAdminDeleteHymn))
}

func validateHymn(h *models.Hymn) map[string]string {
	fields := map[string]string{}
	if h.Number < 1 || h.Number > 9999 {
		fields["number"] = "Hymn number must be between 1 and 9999."
	}
	h.Title, _ = trimRequired(h.Title, 300)
	if h.Title == "" {
		fields["title"] = "This field is required."
	}
	h.Author, _ = trimOptional(h.Author, 200)
	h.GroupLabel, _ = trimOptional(h.GroupLabel, 200)
	if len(h.Verses) == 0 {
		fields["verses"] = "Add at least one verse."
	}
	if len(h.Verses) > 50 {
		fields["verses"] = "Too many verses."
	}
	cleanVerses := make([]string, 0, len(h.Verses))
	for _, verse := range h.Verses {
		verse = strings.TrimSpace(verse)
		if verse == "" {
			fields["verses"] = "Verses cannot be empty."
			continue
		}
		if len([]rune(verse)) > 5000 {
			fields["verses"] = "A verse is too long."
			continue
		}
		cleanVerses = append(cleanVerses, verse)
	}
	h.Verses = cleanVerses
	h.Refrain, _ = trimOptional(h.Refrain, 5000)
	if h.DisplayOrder < 0 {
		fields["display_order"] = "Display order cannot be negative."
	}
	return fields
}

func (s *Server) handleAdminListHymns(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListHymns(r.Context(), false)
	if err != nil {
		writeStoreError(w, r, s, err, "hymns")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminGetHymn(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Hymn not found."))
		return
	}
	item, err := s.store.GetHymn(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "hymn")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminCreateHymn(w http.ResponseWriter, r *http.Request) {
	var input models.Hymn
	if apiErr := decodeJSON(w, r, &input, 128<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if fields := validateHymn(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.CreateHymn(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "hymn")
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (s *Server) handleAdminUpdateHymn(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Hymn not found."))
		return
	}
	var input models.Hymn
	if apiErr := decodeJSON(w, r, &input, 128<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	input.ID = id
	if fields := validateHymn(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.UpdateHymn(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "hymn")
		return
	}
	item, err := s.store.GetHymn(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "hymn")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminDeleteHymn(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Hymn not found."))
		return
	}
	if err := s.store.DeleteHymn(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "hymn")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- events -----------------------------------------------------------------

func (s *Server) registerEventRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/events", s.admin(nil, s.handleAdminListEvents))
	mux.Handle("POST /api/v1/admin/events", s.admin(nil, s.handleAdminCreateEvent))
	mux.Handle("GET /api/v1/admin/events/{id}", s.admin(nil, s.handleAdminGetEvent))
	mux.Handle("PUT /api/v1/admin/events/{id}", s.admin(nil, s.handleAdminUpdateEvent))
	mux.Handle("DELETE /api/v1/admin/events/{id}", s.admin(nil, s.handleAdminDeleteEvent))
}

func validateEvent(e *models.Event) map[string]string {
	fields := map[string]string{}
	e.Title, _ = trimRequired(e.Title, 200)
	if e.Title == "" {
		fields["title"] = "This field is required."
	}
	e.Description, _ = trimOptional(e.Description, 5000)
	if e.StartsAt.IsZero() {
		fields["starts_at"] = "Start date and time are required."
	}
	if e.EndsAt != nil && !e.EndsAt.IsZero() && e.EndsAt.Before(e.StartsAt) {
		fields["ends_at"] = "End cannot be before start."
	}
	e.Location, _ = trimOptional(e.Location, 300)
	e.ImageURL, _ = trimOptional(e.ImageURL, 500)
	if !validateHTTPSURL(e.ImageURL) {
		fields["image_url"] = "Enter a full http(s) URL or a path beginning with /."
	}
	return fields
}

func (s *Server) handleAdminListEvents(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListEvents(r.Context(), false)
	if err != nil {
		writeStoreError(w, r, s, err, "events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminGetEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Event not found."))
		return
	}
	item, err := s.store.GetEvent(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "event")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminCreateEvent(w http.ResponseWriter, r *http.Request) {
	var input models.Event
	if apiErr := decodeJSON(w, r, &input, 64<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if fields := validateEvent(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.CreateEvent(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "event")
		return
	}
	writeJSON(w, http.StatusCreated, input)
}

func (s *Server) handleAdminUpdateEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Event not found."))
		return
	}
	var input models.Event
	if apiErr := decodeJSON(w, r, &input, 64<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	input.ID = id
	if fields := validateEvent(&input); len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	if err := s.store.UpdateEvent(r.Context(), &input); err != nil {
		writeStoreError(w, r, s, err, "event")
		return
	}
	item, err := s.store.GetEvent(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "event")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAdminDeleteEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Event not found."))
		return
	}
	if err := s.store.DeleteEvent(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "event")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
