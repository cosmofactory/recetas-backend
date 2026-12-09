package catalog_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/api/apigen"
)

// Photo credits (CNT-6, D-CNT6-3): every photos object carries credit, null
// for a generated photo, and GET /v1/photo-credits lists the credited
// variation photos. The shared endpoint tests (handler_test.go) cover its
// ETag, Cache-Control, If-None-Match, lang and 500 handling.

const photoCreditsPath = "/v1/photo-credits"

// rawPhotos returns the "photos" member of a JSON object as sent.
func rawPhotos(t *testing.T, object json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(object, &fields); err != nil {
		t.Fatalf("not a JSON object: %v (%.300q)", err, object)
	}
	var photos map[string]json.RawMessage
	if err := json.Unmarshal(fields["photos"], &photos); err != nil {
		t.Fatalf("photos is not a JSON object: %v (%.300q)", err, object)
	}
	return photos
}

// A generated photo still sends the member, as null: credit is required.
func TestHandler_GeneratedPhotoSendsNullCredit(t *testing.T) {
	t.Parallel()
	srv := newAPIServer(t, newFakeRepo())

	rec := srv.get(t, recipePath(chorizoPair)+"?lang=en")

	assertStatus(t, rec, http.StatusOK)
	credit, ok := rawPhotos(t, rec.Body.Bytes())["credit"]
	if !ok {
		t.Fatalf("got photos without credit, want credit: null (body=%.300q)", rec.Body.String())
	}
	if got := string(credit); got != "null" {
		t.Errorf("credit: got %s, want null", got)
	}
}

// Licence codes, names and URLs are never translated (D-CNT6-3).
func TestHandler_RecipeCreditIsTheSameInEveryLocale(t *testing.T) {
	t.Parallel()
	srv := newAPIServer(t, newFakeRepo())
	want := apiRecipe(t, recipePair{"tortilla", "gal"}, "en").Photos.Credit
	for _, l := range locales {
		t.Run(string(l), func(t *testing.T) {
			rec := srv.get(t, withLang("/v1/dishes/tortilla/variations/gal/recipe", string(l)))

			assertStatus(t, rec, http.StatusOK)
			assertSameJSON(t, decodeStrict[apigen.Recipe](t, rec).Photos.Credit, want)
		})
	}
}

func TestHandler_RegionVariationsCarryTheirCredit(t *testing.T) {
	t.Parallel()
	srv := newAPIServer(t, newFakeRepo())

	rec := srv.get(t, "/v1/regions/gal?lang=es")

	assertStatus(t, rec, http.StatusOK)
	assertSameJSON(t, decodeStrict[apigen.RegionDetail](t, rec), apiRegionDetail(t, "gal", "es"))
}

func TestHandler_PhotoCreditsBeforeAnyImportIsEmpty(t *testing.T) {
	t.Parallel()
	srv := newAPIServer(t, newEmptyFakeRepo())
	for _, l := range locales {
		loc := string(l)
		t.Run(loc, func(t *testing.T) {
			rec := srv.get(t, withLang(photoCreditsPath, loc))

			assertStatus(t, rec, http.StatusOK)
			if got := strings.TrimSpace(rec.Body.String()); got != `{"credits":[]}` {
				t.Errorf("got body %q, want {\"credits\":[]}", got)
			}
			assertHeader(t, rec, "ETag", listETag(0, loc))
			assertHeader(t, rec, "Cache-Control", wantCacheControl)
		})
	}
}

func TestHandler_PhotoCreditsListSpanishAndRegionalVariations(t *testing.T) {
	t.Parallel()
	srv := newAPIServer(t, newFakeRepoWithDishes(creditedSpainWideDishes("en")))

	rec := srv.get(t, withLang(photoCreditsPath, "en"))

	assertStatus(t, rec, http.StatusOK)
	want := photoCreditsBody{Credits: []photoCreditItem{
		apiPhotoCredits("en").Credits[0],
		{
			DishKey: allioliKey, DishName: "Allioli", DishNameEs: "Allioli",
			RegionKey: "ast", RegionName: ptr("Asturias"), RecipeKey: allioliAst,
			Name: "Allioli asturiano", NameEs: "Allioli asturiano", Credit: toAPICredit(cc0Credit()),
		},
		{
			DishKey: allioliKey, DishName: "Allioli", DishNameEs: "Allioli",
			RegionKey: spainWideKey, VariationSlug: ptr(codonySlug), RecipeKey: spainWideRecipeKey(codonySlug),
			Name: "Allioli de codony", NameEs: "Allioli de codony", Credit: toAPICredit(byCredit()),
		},
	}}
	assertSameJSON(t, decodeStrict[photoCreditsBody](t, rec), want)
}

// Optional credit fields are sent as null, never left out.
func TestHandler_PhotoCreditSendsNullOptionalFields(t *testing.T) {
	t.Parallel()
	srv := newAPIServer(t, newFakeRepoWithDishes(creditedSpainWideDishes("en")))

	rec := srv.get(t, photoCreditsPath)

	assertStatus(t, rec, http.StatusOK)
	credit := rawCredit(t, rec, 1)
	for _, field := range []string{"authorUrl", "title"} {
		if got, ok := credit[field]; !ok || string(got) != "null" {
			t.Errorf("%s: got %s (present=%v), want null", field, got, ok)
		}
	}
}

// rawCredit returns item i's credit object as sent.
func rawCredit(t *testing.T, rec *httptest.ResponseRecorder, i int) map[string]json.RawMessage {
	t.Helper()
	var body struct {
		Credits []struct {
			Credit map[string]json.RawMessage `json:"credit"`
		} `json:"credits"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v (body=%.300q)", err, rec.Body.String())
	}
	if len(body.Credits) <= i {
		t.Fatalf("got %d credits, want more than %d", len(body.Credits), i)
	}
	return body.Credits[i].Credit
}
