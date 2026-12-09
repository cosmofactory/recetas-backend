package importer_test

import (
	"context"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/catalog/importer"
)

// creditedBundle is validBundle with free photos: a sparse CC0 credit on the
// tortilla dish and a full CC BY-SA one on tortilla/gal (Betanzos).
func creditedBundle() importer.Bundle {
	b := validBundle()
	b.Dishes[0].Photos.Credit = cc0Credit()
	betanzosPhotos(&b).Credit = bySACredit()
	return b
}

// betanzosPhotos is tortilla/gal's photos in validBundle.
func betanzosPhotos(b *importer.Bundle) *importer.Photos {
	return b.Dishes[0].Variations[0].Photos
}

func TestApply_StoresPhotoCredits(t *testing.T) {
	tx := emptyTx(t)
	b := creditedBundle()

	mustApply(t, tx, b, realImport("credits"))

	assertCatalogMatches(t, tx, b)
	recipe := mustRecipe(t, newService(tx), betanzosPair, "ru")
	assertDeepEqual(t, "betanzos recipe credit", recipe.Photos.Credit, creditOf(bySACredit()))
}

func TestApply_PhotoCreditsAreListedPerCreditedVariation(t *testing.T) {
	tx := emptyTx(t)
	mustApply(t, tx, creditedBundle(), realImport("credits"))

	got, _, err := newService(tx).PhotoCredits(context.Background(), "en")
	if err != nil {
		t.Fatalf("PhotoCredits: %v", err)
	}

	requireLen(t, "credits", len(got), 1)
	if got[0].DishKey != "tortilla" || got[0].RegionKey != "gal" {
		t.Errorf("got credit for %s/%s, want tortilla/gal", got[0].DishKey, got[0].RegionKey)
	}
	assertDeepEqual(t, "credit", got[0].Photos.Credit, creditOf(bySACredit()))
}

func TestApply_ReimportingACreditedBundleMakesNoChanges(t *testing.T) {
	tx := emptyTx(t)
	first := mustApply(t, tx, creditedBundle(), realImport("first"))
	before := readState(t, tx)

	again := mustApply(t, tx, creditedBundle(), realImport("second"))

	if !again.NoChanges {
		t.Errorf("got changes %+v, want NoChanges", again.Changes)
	}
	if again.Version != first.Version {
		t.Errorf("got version %d, want the unchanged %d", again.Version, first.Version)
	}
	assertStateUnchanged(t, tx, before)
}

// Changing only a credit is an update of its dish or variation, in place,
// and a new content version; dropping it from the bundle clears it.
func TestApply_ChangedCreditUpdatesOnlyItsOwner(t *testing.T) {
	variationUpdated := map[string]importer.Counts{"variations": {Updated: 1}}
	dishUpdated := map[string]importer.Counts{"dishes": {Updated: 1}}
	tests := []struct {
		name string
		base func() importer.Bundle
		edit func(b *importer.Bundle)
		want map[string]importer.Counts
	}{
		{"variation credit added", validBundle, func(b *importer.Bundle) { betanzosPhotos(b).Credit = cc0Credit() }, variationUpdated},
		{"variation credit author", creditedBundle, func(b *importer.Bundle) { betanzosPhotos(b).Credit.Author = "M. Fernández" }, variationUpdated},
		{"variation credit licence", creditedBundle, func(b *importer.Bundle) {
			c := betanzosPhotos(b).Credit
			c.License, c.LicenseURL = "CC-BY-SA-3.0", "https://creativecommons.org/licenses/by-sa/3.0/"
		}, variationUpdated},
		{"variation credit source", creditedBundle, func(b *importer.Bundle) {
			betanzosPhotos(b).Credit.SourceURL = "https://commons.wikimedia.org/wiki/File:Tortilla_de_Betanzos_2.jpg"
		}, variationUpdated},
		{"variation credit author link cleared", creditedBundle, func(b *importer.Bundle) { betanzosPhotos(b).Credit.AuthorURL = nil }, variationUpdated},
		{"variation credit title cleared", creditedBundle, func(b *importer.Bundle) { betanzosPhotos(b).Credit.Title = nil }, variationUpdated},
		{"variation credit no longer cropped", creditedBundle, func(b *importer.Bundle) { betanzosPhotos(b).Credit.Cropped = false }, variationUpdated},
		{"variation credit removed", creditedBundle, func(b *importer.Bundle) { betanzosPhotos(b).Credit = nil }, variationUpdated},
		{"variation photos removed with their credit", creditedBundle, func(b *importer.Bundle) { b.Dishes[0].Variations[0].Photos = nil }, variationUpdated},
		{"dish credit added", validBundle, func(b *importer.Bundle) { b.Dishes[0].Photos.Credit = bySACredit() }, dishUpdated},
		{"dish credit author", creditedBundle, func(b *importer.Bundle) { b.Dishes[0].Photos.Credit.Author = "J. Pérez" }, dishUpdated},
		{"dish credit removed", creditedBundle, func(b *importer.Bundle) { b.Dishes[0].Photos.Credit = nil }, dishUpdated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := emptyTx(t)
			base := mustApply(t, tx, tt.base(), realImport("base"))
			idsBefore := rowIDs(t, tx)

			b := tt.base()
			tt.edit(&b)
			s := mustApply(t, tx, b, realImport("edit"))

			assertChanges(t, s, tt.want)
			assertNewVersion(t, s, base)
			assertDeepEqual(t, "row ids", rowIDs(t, tx), idsBefore)
			assertCatalogMatches(t, tx, b)
		})
	}
}

func assertNewVersion(t *testing.T, s, before importer.Summary) {
	t.Helper()
	if s.NoChanges || s.Version <= before.Version {
		t.Errorf("got version %d (NoChanges %v), want a version after %d", s.Version, s.NoChanges, before.Version)
	}
}

// A dry run reports the credit change but leaves the stored credit alone.
func TestApply_DryRunKeepsTheStoredCredit(t *testing.T) {
	tx := emptyTx(t)
	mustApply(t, tx, creditedBundle(), realImport("base"))
	before := readState(t, tx)

	b := creditedBundle()
	betanzosPhotos(&b).Credit = nil
	s := mustApply(t, tx, b, dryRun("dry"))

	assertChanges(t, s, map[string]importer.Counts{"variations": {Updated: 1}})
	assertStateUnchanged(t, tx, before)
	recipe := mustRecipe(t, newService(tx), betanzosPair, "en")
	assertDeepEqual(t, "betanzos credit", recipe.Photos.Credit, creditOf(bySACredit()))
}
