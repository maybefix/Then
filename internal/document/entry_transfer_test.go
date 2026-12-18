package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportReferenceFiles(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "作品")
	srcDir := filepath.Join(base, "outside")
	writeTree(t, work, map[string]string{
		".then/project.json": `{"schemaVersion":1}`,
		"本編.md":              "# 本編\n",
	})
	writeTree(t, srcDir, map[string]string{
		"地図.png":  "png-bytes",
		"資料.pdf":  "pdf-bytes",
		"メモ.txt":  "# メモ\n",
		"対象外.exe": "bin",
	})

	res, err := ImportReferenceFiles(work, []string{
		filepath.Join(srcDir, "地図.png"),
		filepath.Join(srcDir, "資料.pdf"),
		filepath.Join(srcDir, "メモ.txt"),
		filepath.Join(srcDir, "対象外.exe"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 || len(res.Paths) != 3 || len(res.Failures) != 1 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	// Materials folder was automatically created and registered.
	if readConfig(t, work)["materialsFolder"] != "素材" {
		t.Fatalf("materialsFolder not registered: %v", readConfig(t, work))
	}
	for _, name := range []string{"地図.png", "資料.pdf", "メモ.txt"} {
		if _, err := os.Stat(filepath.Join(work, "素材", "資料", name)); err != nil {
			t.Fatalf("imported %s missing: %v", name, err)
		}
	}
	// Importing the same file again creates -2 without overwriting.
	res2, err := ImportReferenceFiles(work, []string{filepath.Join(srcDir, "地図.png")})
	if err != nil || len(res2.Paths) != 1 || filepath.Base(res2.Paths[0]) != "地図-2.png" {
		t.Fatalf("duplicate import: %+v, %v", res2, err)
	}
}

func TestTransferProjectEntriesAndUndo(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	base := t.TempDir()
	lib := filepath.Join(base, "ライブラリ")
	workA := filepath.Join(lib, "作品A")
	workB := filepath.Join(lib, "作品B")
	writeTree(t, lib, map[string]string{
		".then/library.json":     `{"schemaVersion":1,"id":"lib-t","name":"ライブラリ","projectOrder":["作品A","作品B"]}`,
		"作品A/.then/project.json": `{"schemaVersion":1,"materialsFolder":"資料","order":{"資料":["人物.md","年表.md"]}}`,
		"作品A/本編.md":              "# 本編\n",
		"作品A/資料/人物.md":           "# 人物\n参照: @[[資料/画像/地図.png]] と @[[資料/年表.md]]\n",
		"作品A/資料/年表.md":           "# 年表\n",
		"作品A/資料/画像/地図.png":       "png-data",
		"作品B/.then/project.json": `{"schemaVersion":1}`,
		"作品B/本文.md":              "# 本文\n",
		"直下ノート.md":               "# 直下ノート\n",
		"資料/共通地図.png":            "lib-png",
	})

	// Manuscript outside materials cannot be transferred.
	if _, err := TransferProjectEntries(workA, workB, []string{filepath.Join(workA, "本編.md")}, false); err == nil {
		t.Fatal("accepted manuscript outside materials")
	}

	// Copy note + image + linked note from workA to workB (creates 素材 in workB and rewrites @[[...]] links).
	copyRes, err := TransferProjectEntries(workA, workB, []string{
		filepath.Join(workA, "資料", "人物.md"),
		filepath.Join(workA, "資料", "年表.md"),
		filepath.Join(workA, "資料", "画像", "地図.png"),
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if copyRes.CreatedMaterialsFolder != "素材" || len(copyRes.Entries) != 3 {
		t.Fatalf("unexpected copy result: %+v", copyRes)
	}
	copiedChar, err := os.ReadFile(filepath.Join(workB, "素材", "人物.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(copiedChar), "@[[素材/資料/地図.png]]") || !strings.Contains(string(copiedChar), "@[[素材/年表.md]]") {
		t.Fatalf("path links not rewritten: %q", string(copiedChar))
	}
	// Originals still exist.
	if _, err := os.Stat(filepath.Join(workA, "資料", "人物.md")); err != nil {
		t.Fatal("copy removed original")
	}

	// Undo copy: unchanged copies go to trash, modified copy is skipped.
	if err := os.WriteFile(filepath.Join(workB, "素材", "年表.md"), []byte("# 年表\n追記\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trash := filepath.Join(base, "trash")
	undoCopy, err := UndoTransferProjectEntries(workA, workB, copyRes.Entries, false, trash)
	if err != nil {
		t.Fatal(err)
	}
	if len(undoCopy.Undone) != 2 || undoCopy.Skipped != 1 {
		t.Fatalf("unexpected undo copy result: %+v", undoCopy)
	}
	if _, err := os.Stat(filepath.Join(workB, "素材", "人物.md")); !os.IsNotExist(err) {
		t.Fatal("undone copied note still exists")
	}
	if _, err := os.Stat(filepath.Join(workB, "素材", "年表.md")); err != nil {
		t.Fatal("modified copied note should have been kept")
	}

	// Move from workA to library root, then undo move.
	moveRes, err := TransferProjectEntries(workA, lib, []string{
		filepath.Join(workA, "資料", "年表.md"),
		filepath.Join(workA, "資料", "画像", "地図.png"),
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workA, "資料", "年表.md")); !os.IsNotExist(err) {
		t.Fatal("moved file still at source")
	}
	if _, err := os.Stat(filepath.Join(lib, "年表.md")); err != nil {
		t.Fatal("moved note missing at library root")
	}
	if _, err := os.Stat(filepath.Join(lib, "資料", "地図.png")); err != nil {
		t.Fatal("moved image missing at library 資料")
	}
	undoMove, err := UndoTransferProjectEntries(workA, lib, moveRes.Entries, true, trash)
	if err != nil || len(undoMove.Undone) != 2 || undoMove.Skipped != 0 {
		t.Fatalf("undo move failed: %+v, %v", undoMove, err)
	}
	if _, err := os.Stat(filepath.Join(workA, "資料", "年表.md")); err != nil {
		t.Fatal("undone moved note not restored")
	}
	if _, err := os.Stat(filepath.Join(workA, "資料", "画像", "地図.png")); err != nil {
		t.Fatal("undone moved image not restored")
	}
}
