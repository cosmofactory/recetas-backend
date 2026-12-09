package importer_test

import (
	"reflect"
	"testing"

	"github.com/cosmofactory/recetas-backend/internal/catalog/importer"
)

// Photo credits in the bundle (CNT-6, D-CNT6-2, D-CNT6-3): a photos object
// may carry a nullable credit; missing or null means a generated photo. The
// field is additive, so schemaVersion stays 1.

const (
	dishCreditPointer      = "/dishes/0/photos/credit"
	variationCreditPointer = "/dishes/0/variations/0/photos/credit" //nolint:gosec // a JSON pointer, not a credential
)

// creditDoc is a complete free-photo credit as the content build writes it.
func creditDoc() jsonDoc {
	return jsonDoc{
		"author":     "María Fernández",
		"authorUrl":  "https://commons.wikimedia.org/wiki/User:Mar%C3%ADa_Fern%C3%A1ndez",
		"license":    "CC-BY-SA-4.0",
		"licenseUrl": "https://creativecommons.org/licenses/by-sa/4.0/",
		"sourceUrl":  "https://commons.wikimedia.org/wiki/File:Tortilla_de_Betanzos.jpg",
		"title":      "Tortilla de Betanzos",
		"cropped":    true,
	}
}

// sparseCreditDoc has no author link and no title, and was not cropped.
func sparseCreditDoc() jsonDoc {
	return jsonDoc{
		"author":     "Juan Pérez",
		"authorUrl":  nil,
		"license":    "CC0-1.0",
		"licenseUrl": "https://creativecommons.org/publicdomain/zero/1.0/",
		"sourceUrl":  "https://commons.wikimedia.org/wiki/File:Tortilla_de_patatas.jpg",
		"title":      nil,
		"cropped":    false,
	}
}

// creditMinimalDoc is minimalDoc with a free hero photo on the dish and on its
// variation, the dish's credited with creditDoc and the variation's with
// sparseCreditDoc.
func creditMinimalDoc(t *testing.T) jsonDoc {
	t.Helper()
	doc := minimalDoc(t)
	member(doc, "dishes")["photos"] = jsonDoc{"hero": "dishes/tortilla/hero-9c0d1e2f", "credit": creditDoc()}
	firstVariation(doc)["photos"] = jsonDoc{"hero": "dishes/tortilla/gal/hero-1c2d3e4f", "credit": sparseCreditDoc()}
	return doc
}

func dishCredit(doc jsonDoc) jsonDoc {
	return member(doc, "dishes")["photos"].(jsonDoc)["credit"].(jsonDoc)
}

func variationCredit(doc jsonDoc) jsonDoc {
	return firstVariation(doc)["photos"].(jsonDoc)["credit"].(jsonDoc)
}

func TestParse_ReadsPhotoCredits(t *testing.T) {
	b := parseString(t, encode(t, creditMinimalDoc(t)))

	wantDish := &importer.PhotoCredit{
		Author:     "María Fernández",
		AuthorURL:  strp("https://commons.wikimedia.org/wiki/User:Mar%C3%ADa_Fern%C3%A1ndez"),
		License:    "CC-BY-SA-4.0",
		LicenseURL: "https://creativecommons.org/licenses/by-sa/4.0/",
		SourceURL:  "https://commons.wikimedia.org/wiki/File:Tortilla_de_Betanzos.jpg",
		Title:      strp("Tortilla de Betanzos"),
		Cropped:    true,
	}
	wantVariation := &importer.PhotoCredit{
		Author:     "Juan Pérez",
		License:    "CC0-1.0",
		LicenseURL: "https://creativecommons.org/publicdomain/zero/1.0/",
		SourceURL:  "https://commons.wikimedia.org/wiki/File:Tortilla_de_patatas.jpg",
	}
	if got := b.Dishes[0].Photos.Credit; !reflect.DeepEqual(got, wantDish) {
		t.Errorf("dish credit: got %+v, want %+v", got, wantDish)
	}
	if got := b.Dishes[0].Variations[0].Photos.Credit; !reflect.DeepEqual(got, wantVariation) {
		t.Errorf("variation credit: got %+v, want %+v", got, wantVariation)
	}
	if err := importer.Validate(b); err != nil {
		t.Errorf("Validate: got %v, want nil", err)
	}
}

// A bundle written before credits existed parses as generated photos.
func TestParse_MissingOrNullCreditIsAGeneratedPhoto(t *testing.T) {
	tests := []struct {
		name string
		edit func(photos jsonDoc)
	}{
		{"credit missing", func(photos jsonDoc) { delete(photos, "credit") }},
		{"credit null", func(photos jsonDoc) { photos["credit"] = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := creditMinimalDoc(t)
			tt.edit(member(doc, "dishes")["photos"].(jsonDoc))

			b := parseString(t, encode(t, doc))

			if got := b.Dishes[0].Photos.Credit; got != nil {
				t.Errorf("dish credit: got %+v, want nil", got)
			}
			if err := importer.Validate(b); err != nil {
				t.Errorf("Validate: got %v, want nil", err)
			}
		})
	}
}

// Every credit-less bundle keeps its checksum: credit null and no credit are
// the same content, so re-importing an old bundle is still "no changes".
func TestParse_NullCreditChecksumsLikeNoCredit(t *testing.T) {
	withNull, without := creditMinimalDoc(t), creditMinimalDoc(t)
	member(withNull, "dishes")["photos"].(jsonDoc)["credit"] = nil
	delete(member(without, "dishes")["photos"].(jsonDoc), "credit")

	got := importer.Checksum(parseString(t, encode(t, withNull)))
	want := importer.Checksum(parseString(t, encode(t, without)))
	if got != want {
		t.Errorf("checksum: got %s, want %s as without a credit", got, want)
	}
}

// CC0, the Public Domain Mark, CC BY and CC BY-SA 2.0-4.0 (D-CNT6-2).
func TestParse_AcceptsTheAllowedLicences(t *testing.T) {
	for _, code := range []string{
		"CC0-1.0", "PDM-1.0",
		"CC-BY-2.0", "CC-BY-2.5", "CC-BY-3.0", "CC-BY-4.0",
		"CC-BY-SA-2.0", "CC-BY-SA-2.5", "CC-BY-SA-3.0", "CC-BY-SA-4.0",
	} {
		t.Run(code, func(t *testing.T) {
			doc := creditMinimalDoc(t)
			dishCredit(doc)["license"] = code

			if err := parseAndValidate(encode(t, doc)); err != nil {
				t.Errorf("got %v, want nil", err)
			}
		})
	}
}

// An author's profile may be plain http (some Flickr and Openverse links
// are); the licence deed and the source page are always https.
func TestParse_AcceptsAnHTTPAuthorURL(t *testing.T) {
	doc := creditMinimalDoc(t)
	dishCredit(doc)["authorUrl"] = "http://www.example.org/~fotografo/"

	if err := parseAndValidate(encode(t, doc)); err != nil {
		t.Errorf("got %v, want nil", err)
	}
}

func TestParse_RejectsBadCredits(t *testing.T) {
	tests := []struct {
		name        string
		edit        func(credit jsonDoc)
		wantPointer string // under dishCreditPointer
		wantInMsg   string // the offending field name, when the pointer is its parent
	}{
		// licence (D-CNT6-2)
		{"non-commercial licence", func(c jsonDoc) { c["license"] = "CC-BY-NC-4.0" }, "/license", ""},
		{"no-derivatives licence", func(c jsonDoc) { c["license"] = "CC-BY-ND-4.0" }, "/license", ""},
		{"share-alike non-commercial licence", func(c jsonDoc) { c["license"] = "CC-BY-NC-SA-4.0" }, "/license", ""},
		{"GFDL", func(c jsonDoc) { c["license"] = "GFDL-1.3" }, "/license", ""},
		{"CC BY 1.0", func(c jsonDoc) { c["license"] = "CC-BY-1.0" }, "/license", ""},
		{"lowercase code", func(c jsonDoc) { c["license"] = "cc-by-sa-4.0" }, "/license", ""},
		{"licence name instead of code", func(c jsonDoc) { c["license"] = "CC BY-SA 4.0" }, "/license", ""},
		{"code with trailing space", func(c jsonDoc) { c["license"] = "CC-BY-4.0 " }, "/license", ""},
		{"empty licence", func(c jsonDoc) { c["license"] = "" }, "/license", ""},
		{"licence missing", func(c jsonDoc) { delete(c, "license") }, "", "license"},

		// URLs
		{"licence URL without scheme", func(c jsonDoc) { c["licenseUrl"] = "creativecommons.org/licenses/by-sa/4.0/" }, "/licenseUrl", ""},
		{"licence URL over http", func(c jsonDoc) { c["licenseUrl"] = "http://creativecommons.org/licenses/by-sa/4.0/" }, "/licenseUrl", ""},
		{"licence URL null", func(c jsonDoc) { c["licenseUrl"] = nil }, "/licenseUrl", ""},
		{"licence URL missing", func(c jsonDoc) { delete(c, "licenseUrl") }, "", "licenseUrl"},
		{"source URL as javascript", func(c jsonDoc) { c["sourceUrl"] = "javascript:alert(1)" }, "/sourceUrl", ""},
		{"source URL over http", func(c jsonDoc) { c["sourceUrl"] = "http://commons.wikimedia.org/wiki/File:Tortilla.jpg" }, "/sourceUrl", ""},
		{"source URL with no host", func(c jsonDoc) { c["sourceUrl"] = "https://" }, "/sourceUrl", ""},
		{"source URL with a space", func(c jsonDoc) { c["sourceUrl"] = "https://commons.wikimedia.org/wiki/File:Tortilla de patatas.jpg" }, "/sourceUrl", ""},
		{"source URL missing", func(c jsonDoc) { delete(c, "sourceUrl") }, "", "sourceUrl"},
		{"author URL not a URL", func(c jsonDoc) { c["authorUrl"] = "María Fernández" }, "/authorUrl", ""},
		{"author URL over ftp", func(c jsonDoc) { c["authorUrl"] = "ftp://example.org/maria" }, "/authorUrl", ""},
		{"author URL as javascript", func(c jsonDoc) { c["authorUrl"] = "javascript:alert(1)" }, "/authorUrl", ""},
		{"author URL empty", func(c jsonDoc) { c["authorUrl"] = "" }, "/authorUrl", ""},
		{"author URL with userinfo", func(c jsonDoc) { c["authorUrl"] = "http://maria@example.org/" }, "/authorUrl", ""},

		// a URL needs a host (letters, digits, dots, hyphens) and printable ASCII
		{"source URL with only a query", func(c jsonDoc) { c["sourceUrl"] = "https://?x" }, "/sourceUrl", ""},
		{"source URL with only a fragment", func(c jsonDoc) { c["sourceUrl"] = "https://#frag" }, "/sourceUrl", ""},
		{"source URL with only a port", func(c jsonDoc) { c["sourceUrl"] = "https://:443/a" }, "/sourceUrl", ""},
		{"source URL with only userinfo", func(c jsonDoc) { c["sourceUrl"] = "https://@" }, "/sourceUrl", ""},
		{"source URL with a dot for a host", func(c jsonDoc) { c["sourceUrl"] = "https://." }, "/sourceUrl", ""},
		{"licence URL with a no-break space", func(c jsonDoc) {
			c["licenseUrl"] = "https://creativecommons.org/licenses/by-sa/4.0/\u00a0x"
		}, "/licenseUrl", ""},
		{"author URL with a no-break space in the host", func(c jsonDoc) { c["authorUrl"] = "http://example\u00a0.org/" }, "/authorUrl", ""},

		// author, title, cropped
		{"empty author", func(c jsonDoc) { c["author"] = "" }, "/author", ""},
		{"whitespace-only author", func(c jsonDoc) { c["author"] = " \t" }, "/author", ""},
		{"author null", func(c jsonDoc) { c["author"] = nil }, "/author", ""},
		{"author missing", func(c jsonDoc) { delete(c, "author") }, "", "author"},
		{"title not a string", func(c jsonDoc) { c["title"] = 7 }, "/title", ""},
		{"cropped not a boolean", func(c jsonDoc) { c["cropped"] = "yes" }, "/cropped", ""},

		// shape
		{"unknown property", func(c jsonDoc) { c["licence"] = "CC0-1.0" }, "", "licence"},
		{"source name as a property", func(c jsonDoc) { c["source"] = "commons" }, "", "source"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := creditMinimalDoc(t)
			tt.edit(dishCredit(doc))

			err := parseAndValidate(encode(t, doc))

			assertHasProblem(t, validationProblems(t, err), dishCreditPointer+tt.wantPointer, tt.wantInMsg)
		})
	}
}

func TestParse_RejectsACreditThatIsNotAnObject(t *testing.T) {
	for name, credit := range map[string]any{
		"string": "María Fernández, CC BY-SA 4.0",
		"array":  []any{creditDoc()},
		"true":   true,
	} {
		t.Run(name, func(t *testing.T) {
			doc := creditMinimalDoc(t)
			member(doc, "dishes")["photos"].(jsonDoc)["credit"] = credit

			err := parseAndValidate(encode(t, doc))

			assertHasProblem(t, validationProblems(t, err), dishCreditPointer, "")
		})
	}
}

// A variation's credit is checked like a dish's, at its own pointer.
func TestParse_RejectsABadVariationCredit(t *testing.T) {
	doc := creditMinimalDoc(t)
	variationCredit(doc)["license"] = "CC-BY-NC-2.0"

	err := parseAndValidate(encode(t, doc))

	assertHasProblem(t, validationProblems(t, err), variationCreditPointer+"/license", "")
}

// Ports, queries, fragments and punycode hosts are fine.
func TestParse_AcceptsCreditURLsWithPortQueryAndFragment(t *testing.T) {
	doc := creditMinimalDoc(t)
	dishCredit(doc)["sourceUrl"] = "https://commons.wikimedia.org:443/wiki/File:Tortilla.jpg?uselang=es#Summary"
	dishCredit(doc)["authorUrl"] = "http://xn--espaa-rta.example/~fotografo/"

	if err := parseAndValidate(encode(t, doc)); err != nil {
		t.Errorf("got %v, want nil", err)
	}
}
