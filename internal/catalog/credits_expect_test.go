package catalog_test

import (
	"github.com/cosmofactory/recetas-backend/internal/api/apigen"
	"github.com/cosmofactory/recetas-backend/internal/catalog"
	"github.com/cosmofactory/recetas-backend/internal/catalog/catalogtest"
)

// The GET /v1/photo-credits body (CNT-6, D-CNT6-3), declared here rather than
// taken from apigen so the test pins the JSON shape, not the generated names:
// decodeStrict fails on any field the contract doesn't list.

type photoCreditsBody struct {
	Credits []photoCreditItem `json:"credits"`
}

// photoCreditItem is one credited variation photo. regionName is null and
// variationSlug set exactly for a Spanish (esp) variation, as elsewhere.
type photoCreditItem struct {
	DishKey       string             `json:"dishKey"`
	DishName      string             `json:"dishName"`
	DishNameEs    string             `json:"dishNameEs"`
	RegionKey     string             `json:"regionKey"`
	RegionName    *string            `json:"regionName"`
	VariationSlug *string            `json:"variationSlug"`
	RecipeKey     string             `json:"recipeKey"`
	Name          string             `json:"name"`
	NameEs        string             `json:"nameEs"`
	Credit        apigen.PhotoCredit `json:"credit"`
}

// apiPhotoCredits lists the fixture's credited variation photos in dish
// display order, then variation order. Dish photo credits are not listed: the
// endpoint lists variations.
func apiPhotoCredits(loc string) photoCreditsBody {
	f := fixture()
	body := photoCreditsBody{Credits: []photoCreditItem{}}
	for _, d := range f.Dishes {
		for _, v := range d.Variations {
			if v.Photos.Credit == nil {
				continue
			}
			body.Credits = append(body.Credits, fixtureCreditItem(f, d, v, loc))
		}
	}
	return body
}

// fixtureCreditItem is a regional fixture variation's credit item.
func fixtureCreditItem(f catalogtest.Fixture, d catalogtest.Dish, v catalogtest.Variation, loc string) photoCreditItem {
	return photoCreditItem{
		DishKey:    d.Key,
		DishName:   d.Name[loc],
		DishNameEs: d.Name[spanish],
		RegionKey:  v.RegionKey,
		RegionName: ptr(regionName(f, v.RegionKey, catalog.Locale(loc))),
		RecipeKey:  v.RecipeKey,
		Name:       v.Name[loc],
		NameEs:     v.Name[spanish],
		Credit:     *apiCredit(v.Photos.Credit),
	}
}

// Credits for dishes built in tests, in every licence family the site takes
// (D-CNT6-2).
func cc0Credit() *catalog.PhotoCredit {
	return &catalog.PhotoCredit{
		Author:     "Ana López",
		License:    "CC0-1.0",
		LicenseURL: "https://creativecommons.org/publicdomain/zero/1.0/",
		SourceURL:  "https://commons.wikimedia.org/wiki/File:Allioli.jpg",
	}
}

func byCredit() *catalog.PhotoCredit {
	return &catalog.PhotoCredit{
		Author:     "Pere Vila",
		AuthorURL:  ptr("https://www.flickr.com/people/perevila/"),
		License:    "CC-BY-2.0",
		LicenseURL: "https://creativecommons.org/licenses/by/2.0/",
		SourceURL:  "https://www.flickr.com/photos/perevila/123456/",
		Title:      ptr("Allioli de codony"),
		Cropped:    true,
	}
}

func toAPICredit(c *catalog.PhotoCredit) apigen.PhotoCredit {
	return apigen.PhotoCredit{
		Author: c.Author, AuthorUrl: c.AuthorURL, License: c.License, LicenseUrl: c.LicenseURL,
		SourceUrl: c.SourceURL, Title: c.Title, Cropped: c.Cropped,
	}
}

// creditedSpainWideDishes is spainWideDishes with credits on allioli's
// regional variation and its second Spanish one (codony), none on morter,
// and a dish-level credit on allioli that the list must leave out.
func creditedSpainWideDishes(l catalog.Locale) []catalog.Dish {
	dishes := spainWideDishes(l)
	allioli := &dishes[len(dishes)-1]
	allioli.Photos = freePhoto("dishes/allioli/", cc0Credit())
	allioli.Variations[0].Photos = freePhoto("dishes/allioli/ast/", cc0Credit())
	allioli.Variations[2].Photos = freePhoto("dishes/allioli/esp-"+codonySlug+"/", byCredit())
	return dishes
}

// freePhoto is a hero photo under prefix with its credit.
func freePhoto(prefix string, c *catalog.PhotoCredit) catalog.Photos {
	return catalog.Photos{Hero: ptr(prefix + "hero-1a2b3c4d"), Credit: c}
}
