package catalog_test

import (
	"context"
	"slices"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/catalog"
)

// Photo credits read back from Postgres (CNT-6). The fixture has a full
// credit on tortilla/gal, a sparse one (no author link, no title, not
// cropped) on the tortilla dish, and none elsewhere.

func fixtureCredit(t *testing.T, dishKey, regionKey string) *catalog.PhotoCredit {
	t.Helper()
	f := fixture()
	if regionKey == "" {
		return domainCredit(f.Dish(t, dishKey).Photos.Credit)
	}
	_, v, ok := fixtureVariation(f, dishKey, regionKey)
	if !ok {
		t.Fatalf("fixture has no variation %s/%s", dishKey, regionKey)
	}
	return domainCredit(v.Photos.Credit)
}

func TestPGRepository_DishesCarryPhotoCredits(t *testing.T) {
	p := loadPGFixture(t)

	dishes := p.fixtureDishes(t)

	tortilla, cocido := dishes[0], dishes[1]
	assertDeepEqual(t, "tortilla credit", tortilla.Photos.Credit, fixtureCredit(t, "tortilla", ""))
	assertDeepEqual(t, "tortilla/gal credit", tortilla.Variations[0].Photos.Credit, fixtureCredit(t, "tortilla", "gal"))
	assertDeepEqual(t, "tortilla/ast credit", tortilla.Variations[1].Photos.Credit, (*catalog.PhotoCredit)(nil))
	assertDeepEqual(t, "cocido credit", cocido.Photos.Credit, (*catalog.PhotoCredit)(nil))
	assertDeepEqual(t, "cocido/ast credit", cocido.Variations[0].Photos.Credit, (*catalog.PhotoCredit)(nil))
}

// The sparse credit keeps its nulls: no author link and no title are nil,
// not empty strings.
func TestPGRepository_SparseCreditKeepsItsNulls(t *testing.T) {
	p := loadPGFixture(t)

	credit := p.fixtureDishes(t)[0].Photos.Credit

	if credit == nil {
		t.Fatal("tortilla credit: got nil, want the fixture's")
	}
	if credit.AuthorURL != nil || credit.Title != nil || credit.Cropped {
		t.Errorf("tortilla credit: got authorURL %v, title %v, cropped %v, want nil, nil, false",
			credit.AuthorURL, credit.Title, credit.Cropped)
	}
}

func TestPGRepository_RecipeCarriesItsVariationCredit(t *testing.T) {
	p := loadPGFixture(t)
	for _, pair := range fixtureRecipePairs {
		t.Run(pair.dish+"/"+pair.region, func(t *testing.T) {
			rc, err := p.repo.Recipe(context.Background(), pair.dish, pair.region, "ru")
			if err != nil {
				t.Fatalf("Recipe: %v", err)
			}
			assertDeepEqual(t, "credit", rc.Photos.Credit, fixtureCredit(t, pair.dish, pair.region))
		})
	}
}

func TestPGService_PhotoCreditsListsTheFixtureCredits(t *testing.T) {
	p := loadPGFixture(t)
	svc := catalog.NewService(p.repo)
	for _, l := range locales {
		t.Run(string(l), func(t *testing.T) {
			got, _, err := svc.PhotoCredits(context.Background(), l)
			if err != nil {
				t.Fatalf("PhotoCredits: %v", err)
			}
			got = slices.DeleteFunc(got, func(v catalog.RegionVariation) bool {
				return v.DishKey != "tortilla" && v.DishKey != "cocido"
			})
			tortilla := domainDishByKey(t, "tortilla", l)
			want := []catalog.RegionVariation{{
				DishKey: tortilla.Key, DishName: tortilla.Name, DishNameEs: tortilla.NameEs,
				Variation: tortilla.Variations[0],
			}}
			assertDeepEqual(t, "credits", got, want)
		})
	}
}
