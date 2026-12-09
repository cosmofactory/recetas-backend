package catalog

import (
	"encoding/json"
	"fmt"
)

// storedCredit is the photo_credit column's JSON: the bundle's credit object
// as the importer writes it (docs/schema.md).
type storedCredit struct {
	Author     string  `json:"author"`
	AuthorURL  *string `json:"authorUrl"`
	License    string  `json:"license"`
	LicenseURL string  `json:"licenseUrl"`
	SourceURL  string  `json:"sourceUrl"`
	Title      *string `json:"title"`
	Cropped    bool    `json:"cropped"`
}

// creditFromColumn decodes a photo_credit column; NULL is a generated photo.
func creditFromColumn(raw []byte) (*PhotoCredit, error) {
	if raw == nil {
		return nil, nil
	}
	var c storedCredit
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("decode photo credit: %w", err)
	}
	credit := PhotoCredit(c)
	return &credit, nil
}
