package model_test

import (
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
)

func validProfile() model.ProfileUpdate {
	return model.ProfileUpdate{
		Username:        "ada_l",
		DisplayName:     "Ada Lovelace",
		Bio:             "Learning in public.",
		BioLink:         "https://example.com/ada",
		LifeAspirations: "Run a marathon.",
		ThingsILikeToDo: "Sketching",
	}
}

func fieldsOf(errs []model.FieldError) []string {
	var fields []string
	for _, e := range errs {
		fields = append(fields, e.Field)
	}
	return fields
}

func TestProfileUpdateNormalize(t *testing.T) {
	got := model.ProfileUpdate{
		Username:        "  Ada_L  ",
		DisplayName:     "  Ada  ",
		Bio:             "\n bio \n",
		BioLink:         " https://example.com ",
		LifeAspirations: " goals ",
		ThingsILikeToDo: " things ",
	}.Normalize()

	want := model.ProfileUpdate{
		Username:        "ada_l",
		DisplayName:     "Ada",
		Bio:             "bio",
		BioLink:         "https://example.com",
		LifeAspirations: "goals",
		ThingsILikeToDo: "things",
	}
	if got != want {
		t.Errorf("Normalize() = %+v, want %+v", got, want)
	}
}

func TestProfileUpdateValidateAcceptsAValidProfile(t *testing.T) {
	if errs := validProfile().Validate(); len(errs) != 0 {
		t.Errorf("Validate() = %v, want no errors", errs)
	}
}

func TestProfileUpdateValidateAcceptsAnOptionalProfile(t *testing.T) {
	if errs := (model.ProfileUpdate{Username: "abc"}).Validate(); len(errs) != 0 {
		t.Errorf("only the username is required, got errors: %v", errs)
	}
}

func TestProfileUpdateValidateRejects(t *testing.T) {
	tests := []struct {
		name      string
		change    func(*model.ProfileUpdate)
		wantField string
	}{
		{"empty username", func(p *model.ProfileUpdate) { p.Username = "" }, "username"},
		{"short username", func(p *model.ProfileUpdate) { p.Username = "ab" }, "username"},
		{"long username", func(p *model.ProfileUpdate) { p.Username = strings.Repeat("a", 31) }, "username"},
		{"username with a space", func(p *model.ProfileUpdate) { p.Username = "ada l" }, "username"},
		{"username with a slash", func(p *model.ProfileUpdate) { p.Username = "ada/l" }, "username"},
		{"username with a capital letter", func(p *model.ProfileUpdate) { p.Username = "Ada" }, "username"},
		{"long display name", func(p *model.ProfileUpdate) { p.DisplayName = strings.Repeat("x", 101) }, "display_name"},
		{"long bio", func(p *model.ProfileUpdate) { p.Bio = strings.Repeat("x", 161) }, "bio"},
		{"javascript link", func(p *model.ProfileUpdate) { p.BioLink = "javascript:alert(1)" }, "bio_link"},
		{"link without a scheme", func(p *model.ProfileUpdate) { p.BioLink = "example.com" }, "bio_link"},
		{"link without a host", func(p *model.ProfileUpdate) { p.BioLink = "https://" }, "bio_link"},
		{"link that is too long", func(p *model.ProfileUpdate) { p.BioLink = "https://example.com/" + strings.Repeat("x", 250) }, "bio_link"},
		{"long life aspirations", func(p *model.ProfileUpdate) { p.LifeAspirations = strings.Repeat("x", 2001) }, "life_aspirations"},
		{"long things I like to do", func(p *model.ProfileUpdate) { p.ThingsILikeToDo = strings.Repeat("x", 2001) }, "things_i_like_to_do"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validProfile()
			tt.change(&p)
			errs := p.Validate()
			if got := fieldsOf(errs); len(got) != 1 || got[0] != tt.wantField {
				t.Fatalf("Validate() fields = %v, want only [%s]", got, tt.wantField)
			}
			if errs[0].Message == "" {
				t.Error("the error has no message")
			}
		})
	}
}

func TestProfileUpdateValidateCountsCharactersNotBytes(t *testing.T) {
	p := validProfile()
	p.Bio = strings.Repeat("é", 160) // 160 characters, 320 bytes
	if errs := p.Validate(); len(errs) != 0 {
		t.Errorf("160 multi-byte characters should be allowed, got %v", errs)
	}
	p.Bio = strings.Repeat("é", 161)
	if errs := p.Validate(); len(fieldsOf(errs)) != 1 {
		t.Errorf("161 characters should be rejected, got %v", errs)
	}
}

func TestProfileUpdateValidateReportsFieldsInFormOrder(t *testing.T) {
	p := model.ProfileUpdate{
		Username:        "",
		DisplayName:     strings.Repeat("x", 101),
		Bio:             strings.Repeat("x", 161),
		BioLink:         "nope",
		LifeAspirations: strings.Repeat("x", 2001),
		ThingsILikeToDo: strings.Repeat("x", 2001),
	}
	got := fieldsOf(p.Validate())
	want := []string{"username", "display_name", "bio", "bio_link", "life_aspirations", "things_i_like_to_do"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("fields = %v, want %v", got, want)
	}
}
