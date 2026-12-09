// Package catalog serves the read-only atlas: regions, dishes with their
// variations (one per dish and region, plus any Spanish ones), and one
// recipe per variation.
package catalog

import "context"

// Locale is a content locale code (en, es, ru).
type Locale string

// localeSpanish is the locale that feeds every NameEs field.
const localeSpanish Locale = "es"

// spainWideRegionKey is the reserved region key of a Spanish (Spain-wide)
// variation, which belongs to no region (D-ESP-1). It is never a region. It
// equals importer.SpainWideRegionKey; the server doesn't import the importer.
const spainWideRegionKey = "esp"

// Photos are media object key prefixes; nil means no photo yet. Credit is
// set for a free photo and nil for a generated one; it covers every role.
type Photos struct {
	Thumb  *string
	Card   *string
	Hero   *string
	Credit *PhotoCredit
}

// PhotoCredit is a free photo's author and licence (CNT-6, D-CNT6-2), the
// same in every locale. AuthorURL and Title are nil when the source has none.
type PhotoCredit struct {
	Author     string
	AuthorURL  *string
	License    string
	LicenseURL string
	SourceURL  string
	Title      *string
	Cropped    bool
}

type Region struct {
	Key            string
	Order          int
	Name           string
	NameEs         string
	MapLabel       string
	TileColor      string
	Description    string
	RegionalDishes []string // Spanish proper names, not translated
}

type Flags struct {
	Vegetarian bool
	Seafood    bool
	Pork       bool
	Quick      bool
	SlowCooked bool
}

// Variation is a dish as cooked in one region, or a Spanish variation
// (RegionKey spainWideRegionKey, identified by VariationSlug). All variations
// of a dish are equal; regional ones come in region order, then Spanish ones
// in bundle order. Score is the hidden importance score (stack.md X15) and is
// never served; RegionRank is the variation's 1-based position in its
// region's list. A Spanish variation has no RegionName ("") and no
// RegionRank (0); a regional one has no VariationSlug ("").
type Variation struct {
	RegionKey     string
	RegionName    string
	VariationSlug string
	RecipeKey     string
	Name          string
	NameEs        string
	Description   string
	Photos        Photos
	Score         float64
	RegionRank    int
}

type Dish struct {
	Key         string
	Order       int // 1-based display position
	Name        string
	NameEs      string
	Description string
	Flags       Flags
	Course      string
	Season      string
	Photos      Photos
	Variations  []Variation // regional in region order, then Spanish
}

// RegionVariation is a variation listed under its region, named by its dish.
type RegionVariation struct {
	DishKey    string
	DishName   string
	DishNameEs string
	Variation
}

type RegionDetail struct {
	Region
	Variations []RegionVariation // in RegionRank order
}

type Ingredient struct {
	Quantity float64
	Unit     *string // nil is a counted item
	Name     string
}

// Recipe is one variation's recipe; RegionName and VariationSlug follow
// Variation's rules.
type Recipe struct {
	DishKey       string
	DishName      string
	RegionKey     string
	RegionName    string
	VariationSlug string
	RecipeKey     string
	Name          string
	NameEs        string
	Description   string
	TimeMinutes   int
	TimeNote      *string
	BaseServings  int
	Ingredients   []Ingredient
	Steps         []string
	Tips          []string // nil when the recipe has none
	Photos        Photos
}

// Repository reads the catalog in one locale. Regions come in region order;
// dishes in display order (dish score, then editorial order) with Order and
// every variation's RegionRank set.
type Repository interface {
	// ContentVersion is the latest content import, or 0 before the first.
	ContentVersion(ctx context.Context) (int64, error)
	Regions(ctx context.Context, l Locale) ([]Region, error)
	Dishes(ctx context.Context, l Locale) ([]Dish, error)
	// Recipe returns ErrNotFound when the dish has no variation in the region.
	Recipe(ctx context.Context, dishKey, regionKey string, l Locale) (Recipe, error)
	// SpainWideRecipe returns ErrNotFound when the dish has no Spanish
	// variation with that slug.
	SpainWideRecipe(ctx context.Context, dishKey, variationSlug string, l Locale) (Recipe, error)
}
