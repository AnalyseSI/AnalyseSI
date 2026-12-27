package asioutil

import (
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/brunodabo/analysesi/internal/model"
	"github.com/brunodabo/analysesi/internal/parser"
)

// --- XML structures for writing .asi files ---

type xmlASI struct {
	XMLName xml.Name  `xml:"analyse"`
	About   xmlAbout  `xml:"about"`
	Module  xmlModule `xml:"module"`
}

type xmlAbout struct {
	Release xmlRelease `xml:"release"`
}

type xmlRelease struct {
	Release string `xml:"release,attr"`
}

type xmlModule struct {
	ID           string  `xml:"id,attr"`
	Dictionnaire xmlDico `xml:"dictionnaire"`
	MCD          xmlMCD  `xml:"mcd"`
}

type xmlDico struct {
	Informations []xmlInfo `xml:"information"`
}

type xmlInfo struct {
	Code    string `xml:"code,attr"`
	Nom     string `xml:"nom,attr"`
	Type    string `xml:"type,attr"`
	Taille  string `xml:"taille,attr"`
	Utilise string `xml:"utilise,attr"`
}

type xmlMCD struct {
	Entites      []xmlEntite `xml:"entite"`
	Associations []xmlAssoc  `xml:"association"`
	Liens        []xmlLien   `xml:"lien"`
}

type xmlEntite struct {
	Nom          string       `xml:"nom,attr"`
	X            string       `xml:"x,attr"`
	Y            string       `xml:"y,attr"`
	Informations []xmlInfoRef `xml:"information"`
}

type xmlAssoc struct {
	Nom          string       `xml:"nom,attr"`
	X            string       `xml:"x,attr"`
	Y            string       `xml:"y,attr"`
	Informations []xmlInfoRef `xml:"information"`
}

type xmlInfoRef struct {
	Code string `xml:"code,attr"`
}

type xmlLien struct {
	CardMin string `xml:"cardmin,attr"`
	CardMax string `xml:"cardmax,attr"`
	Elem1   string `xml:"elem1,attr"`
	Elem2   string `xml:"elem2,attr"`
}

// ExportASI writes the MCD model as a gzip-compressed .asi file.
func ExportASI(mcd *model.MCDModel, w io.Writer) error {
	doc := xmlASI{
		About: xmlAbout{
			Release: xmlRelease{Release: model.Version},
		},
		Module: xmlModule{
			ID: "merise",
		},
	}

	// Build dictionary set for tracking used attributes
	usedCodes := make(map[string]bool)
	for _, e := range mcd.Entities {
		for _, a := range e.Attributes {
			usedCodes[a.Code] = true
		}
	}
	for _, a := range mcd.Associations {
		for _, attr := range a.Attributes {
			usedCodes[attr.Code] = true
		}
	}

	// Dictionary entries
	for _, attr := range mcd.Dictionary {
		used := usedCodes[attr.Code]
		doc.Module.Dictionnaire.Informations = append(doc.Module.Dictionnaire.Informations, xmlInfo{
			Code:    attr.Code,
			Nom:     attr.Name,
			Type:    attr.Type,
			Taille:  fmt.Sprintf("%d", attr.Size),
			Utilise: fmt.Sprintf("%t", used),
		})
	}

	// Entities
	for _, e := range mcd.Entities {
		ent := xmlEntite{
			Nom: e.Name,
			X:   fmt.Sprintf("%d", e.X),
			Y:   fmt.Sprintf("%d", e.Y),
		}
		for _, attr := range e.Attributes {
			ent.Informations = append(ent.Informations, xmlInfoRef{Code: attr.Code})
		}
		doc.Module.MCD.Entites = append(doc.Module.MCD.Entites, ent)
	}

	// Associations
	for _, a := range mcd.Associations {
		assoc := xmlAssoc{
			Nom: a.Name,
			X:   fmt.Sprintf("%d", a.X),
			Y:   fmt.Sprintf("%d", a.Y),
		}
		for _, attr := range a.Attributes {
			assoc.Informations = append(assoc.Informations, xmlInfoRef{Code: attr.Code})
		}
		doc.Module.MCD.Associations = append(doc.Module.MCD.Associations, assoc)
	}

	// Links
	for _, l := range mcd.Links {
		doc.Module.MCD.Liens = append(doc.Module.MCD.Liens, xmlLien{
			CardMin: l.CardMin,
			CardMax: l.CardMax,
			Elem1:   l.AssociationName,
			Elem2:   l.EntityName,
		})
	}

	// Write as gzip-compressed XML
	gzw := gzip.NewWriter(w)
	defer gzw.Close()

	enc := xml.NewEncoder(gzw)
	enc.Indent("", "")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("encoding asi xml: %w", err)
	}
	return nil
}

// ExportASIToFile writes the MCD model to a file path.
func ExportASIToFile(mcd *model.MCDModel, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating file %s: %w", path, err)
	}
	defer f.Close()
	return ExportASI(mcd, f)
}

// ImportASIFromFile reads a .asi file and returns the MCD model.
func ImportASIFromFile(path string) (*model.MCDModel, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close()
	return parser.ParseASI(f)
}

// HasASIExtension checks if the filename has a .asi extension.
func HasASIExtension(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".asi")
}
