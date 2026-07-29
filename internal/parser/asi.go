package parser

import (
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
)

// XML structure matching the .asi file format
type asidocument struct {
	XMLName xml.Name  `xml:"analyse"`
	Module  asimodule `xml:"module"`
}

type asimodule struct {
	ID           string          `xml:"id,attr"`
	Dictionnaire asidictionnaire `xml:"dictionnaire"`
	MCD          asimcd          `xml:"mcd"`
}

type asidictionnaire struct {
	Informations []asiinformation `xml:"information"`
}

type asiinformation struct {
	Code    string `xml:"code,attr"`
	Nom     string `xml:"nom,attr"`
	Type    string `xml:"type,attr"`
	Taille  string `xml:"taille,attr"`
	Utilise string `xml:"utilise,attr"`
}

type asimcd struct {
	Entites      []asientite      `xml:"entite"`
	Associations []asiassociation `xml:"association"`
	Liens        []asilien        `xml:"lien"`
}

type asientite struct {
	Nom          string       `xml:"nom,attr"`
	X            string       `xml:"x,attr"`
	Y            string       `xml:"y,attr"`
	Informations []asiinfoRef `xml:"information"`
}

type asiassociation struct {
	Nom          string       `xml:"nom,attr"`
	X            string       `xml:"x,attr"`
	Y            string       `xml:"y,attr"`
	Informations []asiinfoRef `xml:"information"`
}

type asiinfoRef struct {
	Code string `xml:"code,attr"`
}

type asilien struct {
	CardMin string `xml:"cardmin,attr"`
	CardMax string `xml:"cardmax,attr"`
	Elem1   string `xml:"elem1,attr"`
	Elem2   string `xml:"elem2,attr"`
}

// ParseASI reads a gzip-compressed .asi file and returns the parsed MCDModel.
func ParseASI(r io.Reader) (*model.MCDModel, error) {
	gzr, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("failed to decompress asi file: %w", err)
	}
	defer gzr.Close()

	var doc asidocument
	decoder := xml.NewDecoder(gzr)
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("failed to parse asi xml: %w", err)
	}

	mcd := model.NewMCDModel()

	// Parse dictionary
	for _, info := range doc.Module.Dictionnaire.Informations {
		size, _ := strconv.Atoi(info.Taille)
		used := info.Utilise == "true"
		attr := model.Attribute{
			Code:  strings.ToLower(info.Code),
			Name:  info.Nom,
			Type:  info.Type,
			Size:  size,
			InUse: used,
		}
		if err := mcd.AddToDictionary(attr); err != nil {
			return nil, fmt.Errorf("dictionary error: %w", err)
		}
	}

	// Attribute codes must be unique across the model: when a dictionary entry
	// is referenced by several entities/associations, the first occurrence
	// keeps its code and the following ones are suffixed with the owner name.
	usedCodes := make(map[string]bool)

	// Parse entities
	for _, ent := range doc.Module.MCD.Entites {
		x, _ := strconv.Atoi(ent.X)
		y, _ := strconv.Atoi(ent.Y)
		entity := model.NewEntity(ent.Nom, x, y)

		for _, ref := range ent.Informations {
			attr := findDictionaryEntry(mcd, strings.ToLower(ref.Code))
			if attr != nil {
				a := *attr
				code := model.UniqueAttributeCode(usedCodes, a.Code, ent.Nom)
				a.Code = code
				usedCodes[strings.ToLower(code)] = true
				entity.AddAttribute(a)
			}
		}
		// First attribute is the identifier
		if len(entity.Attributes) > 0 {
			entity.Attributes[0].IsIdentifier = true
			entity.Identifiers = append(entity.Identifiers, entity.Attributes[0].Code)
		}

		if err := mcd.AddEntity(entity); err != nil {
			return nil, fmt.Errorf("entity error: %w", err)
		}
	}

	// Parse associations
	for _, assoc := range doc.Module.MCD.Associations {
		x, _ := strconv.Atoi(assoc.X)
		y, _ := strconv.Atoi(assoc.Y)
		association := model.NewAssociation(assoc.Nom, x, y)

		for _, ref := range assoc.Informations {
			attr := findDictionaryEntry(mcd, strings.ToLower(ref.Code))
			if attr != nil {
				a := *attr
				code := model.UniqueAttributeCode(usedCodes, a.Code, assoc.Nom)
				a.Code = code
				usedCodes[strings.ToLower(code)] = true
				association.AddAttribute(a)
			}
		}

		if err := mcd.AddAssociation(association); err != nil {
			return nil, fmt.Errorf("association error: %w", err)
		}
	}

	// Parse links
	for _, lien := range doc.Module.MCD.Liens {
		link := model.NewLink(lien.Elem2, lien.Elem1, lien.CardMin, lien.CardMax)
		if err := mcd.AddLink(link); err != nil {
			// Skip invalid links (orphaned references) rather than failing
			continue
		}
	}

	return mcd, nil
}

func findDictionaryEntry(mcd *model.MCDModel, code string) *model.Attribute {
	for i, attr := range mcd.Dictionary {
		if attr.Code == code {
			return &mcd.Dictionary[i]
		}
	}
	return nil
}
