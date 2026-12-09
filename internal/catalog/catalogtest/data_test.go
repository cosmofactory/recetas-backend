package catalogtest_test

import (
	"strconv"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/catalog/catalogtest"
)

func TestDataIsCompleteInEveryLocale(t *testing.T) {
	f := catalogtest.Data()
	for _, r := range f.Regions {
		checkRegion(t, r)
	}
	for _, d := range f.Dishes {
		checkLocales(t, d.Key+" name", d.Name)
		checkLocales(t, d.Key+" description", d.Description)
		for _, v := range d.Variations {
			checkVariation(t, v)
		}
	}
}

func checkLocales(t *testing.T, what string, text catalogtest.Text) {
	t.Helper()
	if len(text) != len(catalogtest.Locales) {
		t.Errorf("%s: got %d locales, want %d", what, len(text), len(catalogtest.Locales))
	}
	for _, loc := range catalogtest.Locales {
		if text[loc] == "" {
			t.Errorf("%s: missing %q", what, loc)
		}
	}
}

func checkRegion(t *testing.T, r catalogtest.Region) {
	t.Helper()
	checkLocales(t, r.Key+" name", r.Name)
	checkLocales(t, r.Key+" mapLabel", r.MapLabel)
	checkLocales(t, r.Key+" description", r.Description)
	if len(r.RegionalDishes) == 0 {
		t.Errorf("%s: got no regional dishes, want some", r.Key)
	}
}

func checkVariation(t *testing.T, v catalogtest.Variation) {
	t.Helper()
	checkLocales(t, v.RecipeKey+" name", v.Name)
	checkLocales(t, v.RecipeKey+" description", v.Description)
	if v.Recipe.TimeNote != nil {
		checkLocales(t, v.RecipeKey+" time note", *v.Recipe.TimeNote)
	}
	for i, ing := range v.Recipe.Ingredients {
		checkLocales(t, v.RecipeKey+" ingredient "+strconv.Itoa(i+1), ing.Name)
	}
	for i, s := range v.Recipe.Steps {
		checkLocales(t, v.RecipeKey+" step "+strconv.Itoa(i+1), s)
	}
	for i, tip := range v.Recipe.Tips {
		checkLocales(t, v.RecipeKey+" tip "+strconv.Itoa(i+1), tip)
	}
}

// Betanzos has two tips and fabada the most allowed, three; chorizo has none,
// so readers are tested with and without tips.
func TestDataTipsPerRecipe(t *testing.T) {
	want := map[string]int{"tortilla-betanzos": 2, "tortilla-chorizo": 0, "fabada-asturiana": 3}
	for _, d := range catalogtest.Data().Dishes {
		for _, v := range d.Variations {
			if got := len(v.Recipe.Tips); got != want[v.RecipeKey] {
				t.Errorf("%s: got %d tips, want %d", v.RecipeKey, got, want[v.RecipeKey])
			}
		}
	}
}

// Only the tortilla dish and its Betanzos variation have photos, so the
// round-trip covers both set and NULL columns.
func TestDataPhotosOnTortillaAndBetanzosOnly(t *testing.T) {
	f := catalogtest.Data()
	for _, d := range f.Dishes {
		checkPhotos(t, "dish "+d.Key, d.Photos, d.Key == "tortilla")
		for _, v := range d.Variations {
			checkPhotos(t, "variation "+v.RecipeKey, v.Photos, v.RecipeKey == "tortilla-betanzos")
		}
	}
}

func checkPhotos(t *testing.T, what string, p catalogtest.Photos, wantSet bool) {
	t.Helper()
	for role, key := range map[string]*string{"thumb": p.Thumb, "card": p.Card, "hero": p.Hero} {
		if (key != nil) != wantSet {
			t.Errorf("%s %s photo: got set=%v, want set=%v", what, role, key != nil, wantSet)
		}
	}
}

// Only the tortilla dish (CC0, no author link or title, uncropped) and its
// Betanzos variation (CC BY-SA, every field set, cropped) have free photos,
// so readers are tested with a full credit, a sparse one and none (CNT-6).
func TestDataCreditsOnTortillaAndBetanzosOnly(t *testing.T) {
	for _, d := range catalogtest.Data().Dishes {
		checkCredit(t, "dish "+d.Key, d.Photos.Credit, d.Key == "tortilla")
		for _, v := range d.Variations {
			checkCredit(t, "variation "+v.RecipeKey, v.Photos.Credit, v.RecipeKey == "tortilla-betanzos")
		}
	}
}

func checkCredit(t *testing.T, what string, c *catalogtest.PhotoCredit, wantSet bool) {
	t.Helper()
	if (c != nil) != wantSet {
		t.Fatalf("%s credit: got set=%v, want set=%v", what, c != nil, wantSet)
	}
	if c != nil && (c.Author == "" || c.License == "" || c.LicenseURL == "" || c.SourceURL == "") {
		t.Errorf("%s credit: got %+v, want author, license, licenseUrl and sourceUrl set", what, *c)
	}
}
