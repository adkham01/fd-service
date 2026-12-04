package handler

import (
	"errors"
	"net/http"

	"github.com/adkham01/goals-hub/internal/model"
)

func (s *server) profileEditForm(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	s.renderProfileEdit(w, r, http.StatusOK, user, formOf(user), nil)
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
		errs := make(map[string]string, len(problems))
		for _, p := range problems {
			errs[p.Field] = p.Message
		}
		s.renderProfileEdit(w, r, http.StatusUnprocessableEntity, user, form, errs)
		return
	}
	switch err := s.Store.UpdateProfile(r.Context(), user.ID, form); {
	case errors.Is(err, model.ErrUsernameTaken):
		s.renderProfileEdit(w, r, http.StatusUnprocessableEntity, user, form,
			map[string]string{"username": "That username is already taken."})
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}

// formOf returns the editable fields of a user.
func formOf(u model.User) model.ProfileUpdate {
	return model.ProfileUpdate{
		Username:        u.Username,
		DisplayName:     u.DisplayName,
		Bio:             u.Bio,
		BioLink:         u.BioLink,
		LifeAspirations: u.LifeAspirations,
		ThingsILikeToDo: u.ThingsILikeToDo,
	}
}

// renderProfileEdit shows the form with the given values and one message per invalid field.
func (s *server) renderProfileEdit(w http.ResponseWriter, r *http.Request, status int, user model.User, form model.ProfileUpdate, errs map[string]string) {
	s.render(w, r, status, "profile_edit", profileEditView{
		Base:   newBase("Edit profile", user, true),
		Form:   form,
		Errors: errs,
		Email:  user.Email,
	})
}
