package handler

import (
	"errors"
	"net/http"

	"github.com/adkham01/goals-hub/internal/model"
)

func (s *server) profileEditForm(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	s.render(w, r, http.StatusOK, "profile_edit", profileEditView{User: user})
}

func (s *server) profileEditSave(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	form := model.ProfileUpdate{
		Username:        r.FormValue("username"),
		DisplayName:     r.FormValue("display_name"),
		Bio:             r.FormValue("bio"),
		BioLink:         r.FormValue("bio_link"),
		LifeAspirations: r.FormValue("life_aspirations"),
		ThingsILikeToDo: r.FormValue("things_i_like_to_do"),
	}.Normalize()

	if problems := form.Validate(); len(problems) > 0 {
		s.profileEditError(w, r, user, form, problems[0].Message)
		return
	}
	switch err := s.Store.UpdateProfile(r.Context(), user.ID, form); {
	case errors.Is(err, model.ErrUsernameTaken):
		s.profileEditError(w, r, user, form, "That username is already taken.")
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}

// profileEditError shows the form again with what the user typed and a message.
func (s *server) profileEditError(w http.ResponseWriter, r *http.Request, user model.User, form model.ProfileUpdate, message string) {
	user.Username = form.Username
	user.DisplayName = form.DisplayName
	user.Bio = form.Bio
	user.BioLink = form.BioLink
	user.LifeAspirations = form.LifeAspirations
	user.ThingsILikeToDo = form.ThingsILikeToDo
	s.render(w, r, http.StatusUnprocessableEntity, "profile_edit", profileEditView{User: user, ErrorMessage: message})
}
