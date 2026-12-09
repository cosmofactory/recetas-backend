package importer

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// urlHostAndRest follows a URL's scheme: DNS labels joined by dots, an
// optional port, then a path, query or fragment of printable ASCII. The same
// pattern is in api/content-bundle.schema.json and api/openapi.yaml.
const urlHostAndRest = `[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*(:[0-9]{1,5})?([/?#][!-~]*)?$`

// Free-photo credit rules shared with api/content-bundle.schema.json
// (CNT-6): CC0, the Public Domain Mark, CC BY and CC BY-SA 2.0-4.0
// (D-CNT6-2); the licence deed and source page over https, the author's
// page over http or https.
var (
	licensePattern = regexp.MustCompile(`^(CC0-1\.0|PDM-1\.0|CC-BY(-SA)?-(2\.0|2\.5|3\.0|4\.0))$`)
	httpsURL       = urlRule{regexp.MustCompile(`^https://` + urlHostAndRest), "https"}
	webURL         = urlRule{regexp.MustCompile(`^https?://` + urlHostAndRest), "http(s)"}
)

// urlRule is an absolute URL in schemes with a DNS host (no userinfo), an
// optional port, then printable ASCII only. Explicit classes rather than \s,
// so Go's RE2 and an ECMA-262 schema validator agree (e.g. on a no-break
// space); non-ASCII must be percent-encoded.
type urlRule struct {
	pattern *regexp.Regexp
	schemes string
}

func (r urlRule) check(ps *problems, at pointer, url string) {
	if !r.pattern.MatchString(url) {
		ps.add(at, "%q is not an %s URL with a host", url, r.schemes)
	}
}

// checkCredit checks the credit of p, which has one: it names a photo's
// author, so p needs a photo key too.
func checkCredit(ps *problems, at pointer, p Photos) {
	if p.Thumb == nil && p.Card == nil && p.Hero == nil {
		ps.add(at, "a credit needs a photo (thumb, card or hero)")
	}
	c := p.Credit
	if strings.TrimSpace(c.Author) == "" {
		ps.add(at.at("author"), "author is blank")
	}
	if !licensePattern.MatchString(c.License) {
		ps.add(at.at("license"), "licence %q is not CC0-1.0, PDM-1.0, CC-BY-<v> or CC-BY-SA-<v> (v 2.0, 2.5, 3.0 or 4.0)", c.License)
	}
	httpsURL.check(ps, at.at("licenseUrl"), c.LicenseURL)
	httpsURL.check(ps, at.at("sourceUrl"), c.SourceURL)
	if c.AuthorURL != nil {
		webURL.check(ps, at.at("authorUrl"), *c.AuthorURL)
	}
}

// creditColumn encodes a credit for its photo_credit column; nil (a
// generated photo) is NULL.
func creditColumn(c *PhotoCredit) ([]byte, error) {
	if c == nil {
		return nil, nil
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, fmt.Errorf("encode photo credit: %w", err)
	}
	return raw, nil
}

// creditFromColumn decodes a photo_credit column; NULL is a generated photo.
func creditFromColumn(raw []byte) (*PhotoCredit, error) {
	if raw == nil {
		return nil, nil
	}
	var c PhotoCredit
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("decode photo credit: %w", err)
	}
	return &c, nil
}
