package document

import (
	"fmt"
	"os"

	"thennative/internal/proofread"
)

// LoadProjectProofreadTerms reads .then/project.json's proofreadTerms array.
func LoadProjectProofreadTerms(root string) ([]proofread.Term, error) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("project root does not exist: %s", root)
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return nil, err
	}
	var raw []proofread.Term
	if err := doc.get("proofreadTerms", &raw); err != nil {
		return nil, err
	}
	return proofread.NormalizeTerms(raw, proofread.TermScopeProject), nil
}

// SaveProjectProofreadTerms updates only proofreadTerms in .then/project.json.
func SaveProjectProofreadTerms(root string, terms []proofread.Term) error {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("project root does not exist: %s", root)
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	stored := make([]proofread.Term, len(terms))
	for i, t := range terms {
		t.Scope = "" // Tauri's ProofreadTermConfig omits scope in project.json.
		if t.Variants == nil {
			t.Variants = []string{}
		}
		stored[i] = t
	}
	doc.set("proofreadTerms", stored)
	return doc.save()
}

// LoadProjectProofreadIgnored reads .then/project.json's proofreadIgnored map.
func LoadProjectProofreadIgnored(root string) (map[string][]string, error) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("project root does not exist: %s", root)
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return nil, err
	}
	var raw map[string][]string
	if err := doc.get("proofreadIgnored", &raw); err != nil {
		return nil, err
	}
	return proofread.NormalizeIgnored(raw), nil
}

// SaveProjectProofreadIgnored updates only proofreadIgnored in .then/project.json.
func SaveProjectProofreadIgnored(root string, ignored map[string][]string) error {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("project root does not exist: %s", root)
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	doc.set("proofreadIgnored", proofread.NormalizeIgnored(ignored))
	return doc.save()
}
