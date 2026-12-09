package importer_test

import (
	"reflect"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/catalog/importer"
)

// bySACredit is a free photo's full credit (D-CNT6-2).
func bySACredit() *importer.PhotoCredit {
	return &importer.PhotoCredit{
		Author:     "María Fernández",
		AuthorURL:  strp("https://commons.wikimedia.org/wiki/User:Mar%C3%ADa_Fern%C3%A1ndez"),
		License:    "CC-BY-SA-4.0",
		LicenseURL: "https://creativecommons.org/licenses/by-sa/4.0/",
		SourceURL:  "https://commons.wikimedia.org/wiki/File:Tortilla_de_Betanzos.jpg",
		Title:      strp("Tortilla de Betanzos"),
		Cropped:    true,
	}
}

// cc0Credit has no author link and no title, and was not cropped.
func cc0Credit() *importer.PhotoCredit {
	return &importer.PhotoCredit{
		Author:     "Juan Pérez",
		License:    "CC0-1.0",
		LicenseURL: "https://creativecommons.org/publicdomain/zero/1.0/",
		SourceURL:  "https://commons.wikimedia.org/wiki/File:Tortilla_de_patatas.jpg",
	}
}

func TestValidate_AcceptsPhotoCredits(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *importer.Bundle)
	}{
		{"credit on a dish photo", func(b *importer.Bundle) { b.Dishes[0].Photos.Credit = cc0Credit() }},
		{"credit on a variation photo", func(b *importer.Bundle) { b.Dishes[0].Variations[0].Photos.Credit = bySACredit() }},
		{"credit on a photo with only a hero", func(b *importer.Bundle) {
			b.Dishes[0].Photos.Thumb, b.Dishes[0].Photos.Card = nil, nil
			b.Dishes[0].Photos.Credit = bySACredit()
		}},
		{"credit on a spanish variation's photo", func(b *importer.Bundle) {
			b.Dishes[2].Variations[0].Photos = &importer.Photos{
				Hero:   strp("dishes/allioli/esp-" + morterSlug + "/hero-1a2b3c4d"),
				Credit: cc0Credit(),
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := spainWideBundle()
			tt.edit(&b)
			if err := importer.Validate(b); err != nil {
				t.Errorf("got %v, want nil", err)
			}
		})
	}
}

// A credit names a photo's author, so it needs a photo: a credit beside no
// photo key at all is a content error (CNT-6).
func TestValidate_RejectsCreditMistakesWithPointers(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *importer.Bundle)
		want []string // sorted
	}{
		{"credit on a dish without photos", func(b *importer.Bundle) {
			b.Dishes[1].Photos = &importer.Photos{Credit: cc0Credit()}
		}, []string{"/dishes/1/photos/credit"}},
		{"credit on a variation without photos", func(b *importer.Bundle) {
			b.Dishes[1].Variations[0].Photos = &importer.Photos{Credit: bySACredit()}
		}, []string{"/dishes/1/variations/0/photos/credit"}},
		{"blank author", func(b *importer.Bundle) {
			credit := bySACredit()
			credit.Author = "  "
			b.Dishes[0].Photos.Credit = credit
		}, []string{"/dishes/0/photos/credit/author"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := validBundle()
			tt.edit(&b)
			got := sortedPointers(t, validationProblems(t, importer.Validate(b)))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got pointers %q, want %q", got, tt.want)
			}
		})
	}
}

// Validate re-checks the schema's URL rules, so a bundle built in code can't
// store a URL without a host or with non-ASCII in it.
func TestValidate_RejectsCreditURLsWithoutAHost(t *testing.T) {
	for _, url := range []string{
		"https://?x", "https://#frag", "https://:443/a", "https://@", "https://.",
		"https://maria@commons.wikimedia.org/", "https://commons.wikimedia.org/wiki/File:Tortilla\u00a0.jpg",
	} {
		t.Run(url, func(t *testing.T) {
			b := validBundle()
			credit := bySACredit()
			credit.SourceURL, credit.LicenseURL, credit.AuthorURL = url, url, strp(url)
			b.Dishes[0].Photos.Credit = credit

			got := sortedPointers(t, validationProblems(t, importer.Validate(b)))

			want := []string{
				"/dishes/0/photos/credit/authorUrl",
				"/dishes/0/photos/credit/licenseUrl",
				"/dishes/0/photos/credit/sourceUrl",
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got pointers %q, want %q", got, want)
			}
		})
	}
}
