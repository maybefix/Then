package document

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// CanvasReferenceFile matches the fixed Then's ReferenceFileInfo (src/types.ts
// and src-tauri/src/lib.rs, 6b8766b).
type CanvasReferenceFile struct {
	Scope      string `json:"scope"`
	SourcePath string `json:"sourcePath"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Size       int64  `json:"size"`
	Imported   bool   `json:"imported"`
}

// ReferenceKindForPath matches canvasReferenceKind / reference_kind_for_path.
func ReferenceKindForPath(p string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(p), ".")) {
	case "txt":
		return "text"
	case "md":
		return "markdown"
	case "png", "jpg", "jpeg", "webp":
		return "image"
	case "pdf":
		return "pdf"
	default:
		return "unknown"
	}
}

func isSupportedReferenceExt(p string) bool {
	return ReferenceKindForPath(p) != "unknown"
}

// NormalizedReferenceKey matches normalizedReferenceKey in ideaReferenceModel.ts.
func NormalizedReferenceKey(value string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	for strings.HasPrefix(cleaned, "./") {
		cleaned = strings.TrimPrefix(cleaned, "./")
	}
	return strings.ToLower(strings.TrimSuffix(cleaned, "/"))
}

// referenceAreas matches idea_migration::reference_areas: .then/references/imports
// plus the materials folder (project) or references folder (library root).
func referenceAreas(root string) []string {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil
	}
	candidates := []string{filepath.Join(absRoot, ".then", "references", "imports")}
	if config, err := readProjectConfig(absRoot); err == nil {
		if isLibraryRoot(absRoot) {
			var migration struct{ ReferencesFolder string }
			_ = json.Unmarshal(config.IdeaMigration, &migration)
			name := strings.TrimSpace(migration.ReferencesFolder)
			if name == "" {
				name = "資料"
			}
			if filepath.IsLocal(name) {
				candidates = append(candidates, filepath.Join(absRoot, filepath.FromSlash(name)))
			}
		} else if name := strings.TrimSpace(config.MaterialsFolder); name != "" && filepath.IsLocal(name) && filepath.Base(name) == name {
			candidates = append(candidates, filepath.Join(absRoot, name))
		}
	}
	var areas []string
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if resolved, err := filepath.EvalSymlinks(dir); err == nil {
				areas = append(areas, resolved)
			} else {
				areas = append(areas, dir)
			}
		}
	}
	return areas
}

func pathWithinDir(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func isImportedReference(root, resolvedPath string) bool {
	for _, area := range referenceAreas(root) {
		if pathWithinDir(area, resolvedPath) {
			return true
		}
	}
	return false
}

// ResolveReferencePath resolves a project-relative reference sourcePath to an
// existing supported file inside root, as resolve_reference_source_path does.
func ResolveReferencePath(root, sourcePath string) (string, error) {
	if strings.TrimSpace(sourcePath) == "" {
		return "", errors.New("reference path is required")
	}
	if filepath.IsAbs(sourcePath) {
		return "", errors.New("reference path must be project-relative")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	resolvedRoot := absRoot
	if eval, err := filepath.EvalSymlinks(absRoot); err == nil {
		resolvedRoot = eval
	}
	candidate := filepath.Join(absRoot, filepath.FromSlash(sourcePath))
	info, err := os.Stat(candidate)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", os.ErrNotExist
		}
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	resolved := candidate
	if eval, err := filepath.EvalSymlinks(candidate); err == nil {
		resolved = eval
	}
	if !pathWithinDir(resolvedRoot, resolved) {
		return "", errors.New("reference file must be inside the project folder")
	}
	if !isSupportedReferenceExt(resolved) {
		return "", errors.New("unsupported reference file type")
	}
	return resolved, nil
}

// ReferenceFileInfo builds CanvasReferenceFile metadata for an existing file in root.
func ReferenceFileInfo(root, absPath string) (CanvasReferenceFile, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return CanvasReferenceFile{}, err
	}
	resolvedRoot := absRoot
	if eval, err := filepath.EvalSymlinks(absRoot); err == nil {
		resolvedRoot = eval
	}
	resolved, err := filepath.Abs(absPath)
	if err != nil {
		return CanvasReferenceFile{}, err
	}
	if eval, err := filepath.EvalSymlinks(resolved); err == nil {
		resolved = eval
	}
	if !pathWithinDir(resolvedRoot, resolved) {
		return CanvasReferenceFile{}, errors.New("reference file must be inside the project folder")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return CanvasReferenceFile{}, os.ErrNotExist
	}
	rel, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil {
		return CanvasReferenceFile{}, err
	}
	return CanvasReferenceFile{
		Scope:      "project",
		SourcePath: filepath.ToSlash(rel),
		Name:       filepath.Base(resolved),
		Kind:       ReferenceKindForPath(resolved),
		Size:       info.Size(),
		Imported:   isImportedReference(absRoot, resolved),
	}, nil
}

// ProjectReferenceFiles returns the reference files in root's reference areas
// (materials folder / library references folder / .then/references/imports),
// matching list_reference_files for scope "project".
func ProjectReferenceFiles(root string) []CanvasReferenceFile {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil
	}
	resolvedRoot := absRoot
	if eval, err := filepath.EvalSymlinks(absRoot); err == nil {
		resolvedRoot = eval
	}
	seen := map[string]bool{}
	var out []CanvasReferenceFile
	for _, area := range referenceAreas(absRoot) {
		_ = filepath.WalkDir(area, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != area && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !isSupportedReferenceExt(p) {
				return nil
			}
			resolved := p
			if eval, err := filepath.EvalSymlinks(p); err == nil {
				resolved = eval
			}
			if !pathWithinDir(resolvedRoot, resolved) {
				return nil
			}
			rel, err := filepath.Rel(resolvedRoot, resolved)
			if err != nil {
				return nil
			}
			slash := filepath.ToSlash(rel)
			key := NormalizedReferenceKey(slash)
			if seen[key] {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			seen[key] = true
			out = append(out, CanvasReferenceFile{
				Scope:      "project",
				SourcePath: slash,
				Name:       d.Name(),
				Kind:       ReferenceKindForPath(p),
				Size:       info.Size(),
				Imported:   true,
			})
			return nil
		})
	}
	slices.SortStableFunc(out, func(a, b CanvasReferenceFile) int {
		if cmp := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); cmp != 0 {
			return cmp
		}
		return strings.Compare(strings.ToLower(a.SourcePath), strings.ToLower(b.SourcePath))
	})
	return out
}

// referencesFolderForImport matches idea_migration::references_folder_for_import:
// <materials>/資料 for a project (creating and registering "素材" when missing),
// or <referencesFolder> ("資料") for a library root.
func referencesFolderForImport(root string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	var folder string
	if isLibraryRoot(absRoot) {
		config, err := readProjectConfig(absRoot)
		if err != nil {
			return "", err
		}
		var migration struct{ ReferencesFolder string }
		_ = json.Unmarshal(config.IdeaMigration, &migration)
		name := strings.TrimSpace(migration.ReferencesFolder)
		if name == "" {
			name = "資料"
		}
		folder = filepath.Join(absRoot, filepath.FromSlash(name))
	} else {
		doc, err := readProjectDoc(absRoot)
		if err != nil {
			return "", err
		}
		var materials string
		_ = doc.get("materialsFolder", &materials)
		dir, err := ideaNoteDir(absRoot, materials)
		if err != nil {
			return "", err
		}
		if filepath.Base(dir) != materials {
			doc.set("materialsFolder", filepath.Base(dir))
			if err := doc.save(); err != nil {
				_ = os.Remove(dir)
				return "", err
			}
		}
		folder = filepath.Join(dir, "資料")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	return folder, nil
}

func uniqueReferenceImportPath(dir, fileName string) string {
	candidate := filepath.Join(dir, fileName)
	if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	if stem == "" {
		stem = "reference"
	}
	for index := 2; ; index++ {
		next := stem + "-" + strconv.Itoa(index) + ext
		candidate = filepath.Join(dir, next)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

// ReferenceImportFailure reports one file that could not be imported.
type ReferenceImportFailure struct {
	Path    string
	Message string
}

// ReferenceImportResult is the batch outcome of ImportReferenceFiles.
type ReferenceImportResult struct {
	Files    []CanvasReferenceFile
	Paths    []string
	Failures []ReferenceImportFailure
}

// ImportReferenceFiles copies selected reference files (txt, md, png, jpg,
// jpeg, webp, pdf) into root's reference folder (<materials>/資料 for a work,
// creating and registering "素材" when missing; or <referencesFolder> for a
// library root), matching Tauri's pick_reference_files.
func ImportReferenceFiles(root string, sourcePaths []string) (ReferenceImportResult, error) {
	var result ReferenceImportResult
	if len(sourcePaths) == 0 {
		return result, nil
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return result, err
	}
	if info, err := os.Stat(absRoot); err != nil || !info.IsDir() {
		return result, errors.New("フォルダーがありません: " + absRoot)
	}
	var importsDir string
	for _, src := range sourcePaths {
		if !isSupportedReferenceExt(src) {
			result.Failures = append(result.Failures, ReferenceImportFailure{Path: src, Message: "対応していないファイル形式です"})
			continue
		}
		info, err := os.Stat(src)
		if err != nil || !info.Mode().IsRegular() {
			msg := "ファイルが見つかりません"
			if err != nil {
				msg = err.Error()
			}
			result.Failures = append(result.Failures, ReferenceImportFailure{Path: src, Message: msg})
			continue
		}
		if importsDir == "" {
			importsDir, err = referencesFolderForImport(absRoot)
			if err != nil {
				return result, err
			}
		}
		dst := uniqueReferenceImportPath(importsDir, filepath.Base(src))
		if err := copyReferenceFile(src, dst); err != nil {
			result.Failures = append(result.Failures, ReferenceImportFailure{Path: src, Message: err.Error()})
			continue
		}
		refInfo, err := ReferenceFileInfo(absRoot, dst)
		if err != nil {
			result.Failures = append(result.Failures, ReferenceImportFailure{Path: src, Message: err.Error()})
			continue
		}
		result.Files = append(result.Files, refInfo)
		result.Paths = append(result.Paths, dst)
	}
	return result, nil
}

func copyReferenceFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// TransferReferenceFiles copies existing reference files from sourceRoot into
// targetRoot's reference import folder, returning a map keyed by
// normalizedReferenceKey(sourcePath), as transfer_reference_files does.
func TransferReferenceFiles(sourceRoot, targetRoot string, sourcePaths []string) (map[string]CanvasReferenceFile, error) {
	if !sameLibrary(sourceRoot, targetRoot) {
		return nil, errors.New("同じライブラリ内の作品へだけ送れます")
	}
	copied := map[string]CanvasReferenceFile{}
	var importsDir string
	for _, srcPath := range sourcePaths {
		absSrc, err := ResolveReferencePath(sourceRoot, srcPath)
		if err != nil {
			continue
		}
		if importsDir == "" {
			importsDir, err = referencesFolderForImport(targetRoot)
			if err != nil {
				return nil, err
			}
		}
		dstPath := uniqueReferenceImportPath(importsDir, filepath.Base(absSrc))
		if err := copyReferenceFile(absSrc, dstPath); err != nil {
			return nil, err
		}
		info, err := ReferenceFileInfo(targetRoot, dstPath)
		if err != nil {
			return nil, err
		}
		copied[NormalizedReferenceKey(srcPath)] = info
	}
	return copied, nil
}

func sameLibrary(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	libA, libB := libraryRootFor(absA), libraryRootFor(absB)
	return libA != "" && libB != "" && sameFilePath(libA, libB)
}

// RetargetCanvasBoards updates file and project reference paths in every board
// under root/.then/boards when files or folders are renamed or moved, matching
// retargetCanvasReferenceNodes in canvasTypes.ts.
func RetargetCanvasBoards(root string, changes [][2]string) error {
	if len(changes) == 0 {
		return nil
	}
	type pair struct{ oldPath, newPath string }
	var pairs []pair
	for _, ch := range changes {
		oldRel, err1 := filepath.Rel(root, ch[0])
		newRel, err2 := filepath.Rel(root, ch[1])
		if err1 != nil || err2 != nil || !filepath.IsLocal(oldRel) || !filepath.IsLocal(newRel) {
			continue
		}
		o, n := filepath.ToSlash(oldRel), filepath.ToSlash(newRel)
		if o != "" && n != "" && o != n {
			pairs = append(pairs, pair{o, n})
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	retarget := func(p string) (string, bool) {
		orig := strings.ReplaceAll(p, "\\", "/")
		next := orig
		for _, ch := range pairs {
			switch {
			case strings.EqualFold(next, ch.oldPath):
				next = ch.newPath
			case len(next) > len(ch.oldPath) && strings.EqualFold(next[:len(ch.oldPath)], ch.oldPath) && next[len(ch.oldPath)] == '/':
				next = ch.newPath + next[len(ch.oldPath):]
			}
		}
		return next, next != orig
	}
	dir := boardsDir(root)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	canvasWrites.Lock()
	defer canvasWrites.Unlock()
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".canvas" {
			continue
		}
		boardPath := filepath.Join(dir, entry.Name())
		raw, file, err := ReadContents(boardPath)
		if err != nil {
			continue
		}
		var stored map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &stored) != nil || stored == nil {
			continue
		}
		var nodes []json.RawMessage
		if json.Unmarshal(stored["nodes"], &nodes) != nil {
			continue
		}
		changed := false
		for i, nodeRaw := range nodes {
			var card CanvasCard
			if json.Unmarshal(nodeRaw, &card) != nil {
				continue
			}
			switch card.Type {
			case "file":
				if next, ok := retarget(card.File); ok {
					if patched, err := patchPost(string(nodeRaw), map[string]any{"file": next}); err == nil {
						nodes[i] = json.RawMessage(patched)
						changed = true
					}
				}
			case "reference":
				if card.Scope != "project" {
					continue
				}
				if next, ok := retarget(card.SourcePath); ok {
					name := path.Base(next)
					if name == "." || name == "/" {
						name = next
					}
					if patched, err := patchPost(string(nodeRaw), map[string]any{
						"sourcePath": next,
						"name":       name,
						"kind":       ReferenceKindForPath(next),
					}); err == nil {
						nodes[i] = json.RawMessage(patched)
						changed = true
					}
				}
			}
		}
		if !changed {
			continue
		}
		nodesJSON, err := json.Marshal(nodes)
		if err != nil {
			continue
		}
		stored["nodes"] = nodesJSON
		data, err := json.MarshalIndent(stored, "", "  ")
		if err != nil {
			continue
		}
		_ = file.SaveContents(string(data) + "\n")
	}
	return nil
}
