package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

func (s *Server) handleSite(w http.ResponseWriter, r *http.Request) {
	data, err := s.store.GetSite(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "site")
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleChurch(w http.ResponseWriter, r *http.Request) {
	church, err := s.store.GetChurch(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "church settings")
		return
	}
	writeJSON(w, http.StatusOK, church)
}

func (s *Server) handlePublicProgrammes(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListProgrammes(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "programmes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handlePublicServiceUnits(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListServiceUnits(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "service units")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handlePublicAnnouncements(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAnnouncements(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "announcements")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handlePublicPrayerBulletins(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListPrayerBulletins(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "prayer bulletins")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCurrentPrayerBulletin(w http.ResponseWriter, r *http.Request) {
	item, err := s.store.GetCurrentPrayerBulletin(r.Context())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, notFound("No prayer bulletin is currently published."))
			return
		}
		writeStoreError(w, r, s, err, "prayer bulletin")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handlePublicHymns(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListHymns(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "hymns")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handlePublicEvents(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListEvents(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type prayerRequestInput struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

func (s *Server) handlePrayerRequest(w http.ResponseWriter, r *http.Request) {
	s.handleSimpleSubmission(w, r, "prayer_request")
}

func (s *Server) handleTestimony(w http.ResponseWriter, r *http.Request) {
	s.handleSimpleSubmission(w, r, "testimony")
}

func (s *Server) handleSimpleSubmission(w http.ResponseWriter, r *http.Request, kind string) {
	var input prayerRequestInput
	if apiErr := decodeJSON(w, r, &input, 32<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	fields := map[string]string{}
	name, msg := trimRequired(input.Name, 120)
	if msg != "" {
		fields["name"] = msg
	}
	message, msg := trimRequired(input.Message, 5000)
	if msg != "" {
		fields["message"] = msg
	}
	if len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	sub := &models.Submission{Kind: kind, Name: name, Message: message}
	if err := s.store.CreateSubmission(r.Context(), sub); err != nil {
		s.recordSubmissionError(w, r, err)
		return
	}
	confirmation := "Your prayer request has been received. Our team will stand with you in prayer."
	if kind == "testimony" {
		confirmation = "Thank you for sharing your testimony. Our team will review it and may contact you."
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": sub.ID, "message": confirmation})
}

type serviceUnitInterestInput struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	UnitID   string `json:"unit_id"`
	UnitName string `json:"unit_name"`
	Message  string `json:"message"`
}

func (s *Server) handleServiceUnitInterest(w http.ResponseWriter, r *http.Request) {
	var input serviceUnitInterestInput
	if apiErr := decodeJSON(w, r, &input, 32<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	fields := map[string]string{}
	name, msg := trimRequired(input.Name, 120)
	if msg != "" {
		fields["name"] = msg
	}
	phone, msg := trimRequired(input.Phone, 40)
	if msg != "" {
		fields["phone"] = msg
	} else if !validPhone(phone) {
		fields["phone"] = "Enter a valid phone number."
	}
	unitName, msg := trimOptional(input.UnitName, 160)
	if msg != "" {
		fields["unit_name"] = msg
	}
	message, msg := trimOptional(input.Message, 3000)
	if msg != "" {
		fields["message"] = msg
	}
	unitID := strings.TrimSpace(input.UnitID)
	if unitID != "" && !validUUID(unitID) {
		fields["unit_id"] = "Select a valid service unit."
	}
	if unitName == "" && unitID == "" {
		fields["unit_id"] = "Select a service unit."
	}
	if len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	var unitIDPtr *string
	if unitID != "" {
		unitIDPtr = &unitID
	}
	sub := &models.Submission{
		Kind: "service_unit_interest", Name: name, Phone: phone,
		UnitID: unitIDPtr, UnitName: unitName, Message: message,
	}
	if err := s.store.CreateSubmission(r.Context(), sub); err != nil {
		s.recordSubmissionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": sub.ID, "message": "Thank you. The unit leadership will follow up with you about joining."})
}

type fellowshipInterestInput struct {
	Name string `json:"name"`
	Area string `json:"area"`
}

func (s *Server) handleFellowshipInterest(w http.ResponseWriter, r *http.Request) {
	var input fellowshipInterestInput
	if apiErr := decodeJSON(w, r, &input, 16<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	fields := map[string]string{}
	name, msg := trimOptional(input.Name, 120)
	if msg != "" {
		fields["name"] = msg
	}
	if name == "" {
		name = "Website visitor"
	}
	area, msg := trimRequired(input.Area, 200)
	if msg != "" {
		fields["area"] = msg
	}
	if len(fields) > 0 {
		writeError(w, badRequest("Please correct the highlighted fields.", fields))
		return
	}
	sub := &models.Submission{
		Kind: "fellowship_interest", Name: name, Area: area,
		Message: "Please connect me to a Winners’ Satellite Fellowship near " + area + ".",
	}
	if err := s.store.CreateSubmission(r.Context(), sub); err != nil {
		s.recordSubmissionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": sub.ID, "message": "Thank you. Someone from the church will contact you about a fellowship near you."})
}

func (s *Server) recordSubmissionError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, badRequest("Selected service unit was not found.", map[string]string{"unit_id": "Select a valid service unit."}))
		return
	}
	s.logError(r, err, "submission creation failed")
	writeError(w, internalError())
}

func validPhone(value string) bool {
	if len(value) < 5 || len(value) > 40 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9', r == '+', r == ' ', r == '-', r == '(', r == ')':
		default:
			return false
		}
	}
	return true
}

func (s *Server) handleWeeklyPrayerCard(w http.ResponseWriter, r *http.Request) {
	bulletin, err := s.store.GetCurrentPrayerBulletin(r.Context())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, notFound("No prayer bulletin is currently published."))
			return
		}
		writeStoreError(w, r, s, err, "prayer bulletin")
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s — Weekly Prayer Card\nWeek: %s to %s\n\n", bulletin.Title, bulletin.WeekStart, bulletin.WeekEnd)
	for _, day := range bulletin.Days {
		fmt.Fprintf(&b, "%s, %s — %s\n", day.DayName, day.DayDate, day.Theme)
		for i, p := range day.Points {
			fmt.Fprintf(&b, "  %d. %s\n     %s\n     %s\n", i+1, p.PrayerText, p.ScriptureRef, p.ScriptureText)
		}
		b.WriteString("\n")
	}
	if bulletin.Guidelines != "" {
		fmt.Fprintf(&b, "Guidelines: %s\n", bulletin.Guidelines)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="weekly-prayer-card.txt"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) handleAnnouncementBulletin(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAnnouncements(r.Context(), true)
	if err != nil {
		writeStoreError(w, r, s, err, "announcements")
		return
	}
	var b strings.Builder
	b.WriteString("Living Faith Church Otukpo — Announcement Bulletin\n\n")
	for i, a := range items {
		label := a.Label
		if label == "" {
			label = "Announcement"
		}
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, label, stripHTMLTags(a.Title))
		if a.Body != "" {
			fmt.Fprintf(&b, "   %s\n", a.Body)
		}
		for _, pair := range a.Items {
			if len(pair) >= 2 {
				fmt.Fprintf(&b, "   %s — %s\n", pair[0], pair[1])
			}
		}
		if a.Subtitle != "" {
			fmt.Fprintf(&b, "   %s\n", a.Subtitle)
		}
		b.WriteString("\n")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="announcement-bulletin.txt"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(b.String()))
}

func stripHTMLTags(value string) string {
	var b strings.Builder
	inTag := false
	for _, r := range value {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}
