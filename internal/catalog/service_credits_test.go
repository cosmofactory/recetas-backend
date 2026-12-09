package catalog_test

import (
	"context"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/catalog"
)

// creditPath names a credit item like its variation's URL: dish/region or
// dish/esp/slug.
func creditPath(v catalog.RegionVariation) string {
	if v.VariationSlug != "" {
		return v.DishKey + "/" + v.RegionKey + "/" + v.VariationSlug
	}
	return v.DishKey + "/" + v.RegionKey
}

func creditPaths(items []catalog.RegionVariation) []string {
	out := []string{}
	for _, v := range items {
		out = append(out, creditPath(v))
	}
	return out
}

func mustPhotoCredits(t *testing.T, svc *catalog.Service, l catalog.Locale) []catalog.RegionVariation {
	t.Helper()
	got, version, err := svc.PhotoCredits(context.Background(), l)
	if err != nil {
		t.Fatalf("PhotoCredits(%s): %v", l, err)
	}
	assertVersion(t, version, fakeVersion)
	return got
}

// Only variations whose photo has a credit are listed, in dish display order
// then variation order (regional by region order, then Spanish in bundle
// order). Generated photos (no credit) and dish-level credits are left out.
func TestService_PhotoCreditsListsCreditedVariationsInDishThenVariationOrder(t *testing.T) {
	t.Parallel()
	svc := catalog.NewService(newFakeRepoWithDishes(creditedSpainWideDishes("en")))

	got := mustPhotoCredits(t, svc, "en")

	want := []string{"tortilla/gal", "allioli/ast", "allioli/esp/" + codonySlug}
	assertDeepEqual(t, "credited variations", creditPaths(got), want)
}

func TestService_PhotoCreditsCarryDishAndVariationNames(t *testing.T) {
	t.Parallel()
	for _, l := range locales {
		t.Run(string(l), func(t *testing.T) {
			svc := catalog.NewService(newFakeRepo())

			got := mustPhotoCredits(t, svc, l)

			tortilla := domainDishByKey(t, "tortilla", l)
			want := []catalog.RegionVariation{{
				DishKey: tortilla.Key, DishName: tortilla.Name, DishNameEs: tortilla.NameEs,
				Variation: tortilla.Variations[0],
			}}
			assertDeepEqual(t, "credits", got, want)
		})
	}
}

// A Spanish variation's item keeps its slug and has no region name, like
// everywhere else (D-ESP-3).
func TestService_PhotoCreditsOfSpanishVariationKeepTheirSlug(t *testing.T) {
	t.Parallel()
	svc := catalog.NewService(newFakeRepoWithDishes(creditedSpainWideDishes("en")))

	got := mustPhotoCredits(t, svc, "en")

	requireLen(t, "credits", len(got), 3)
	codony := got[2]
	if codony.RegionKey != spainWideKey || codony.VariationSlug != codonySlug || codony.RegionName != "" {
		t.Errorf("codony: got regionKey %q, slug %q, regionName %q, want esp, %s, none",
			codony.RegionKey, codony.VariationSlug, codony.RegionName, codonySlug)
	}
	assertDeepEqual(t, "codony credit", codony.Photos.Credit, byCredit())
}

func TestService_PhotoCreditsEmptyWithoutCredits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		repo *fakeRepo
	}{
		{"before any import", newEmptyFakeRepo()},
		{"only generated photos", newFakeRepoWithDishes(withoutCredits(domainDishes("en")))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := catalog.NewService(tt.repo).PhotoCredits(context.Background(), "en")
			if err != nil {
				t.Fatalf("PhotoCredits: %v", err)
			}
			if len(got) != 0 {
				t.Errorf("got %d credits %v, want none", len(got), creditPaths(got))
			}
		})
	}
}

// withoutCredits drops every credit, keeping the photo keys.
func withoutCredits(dishes []catalog.Dish) []catalog.Dish {
	for i := range dishes {
		dishes[i].Photos.Credit = nil
		for j := range dishes[i].Variations {
			dishes[i].Variations[j].Photos.Credit = nil
		}
	}
	return dishes
}
