package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func writeTaskShot(t *testing.T, name string, screenshot image.Image) {
	t.Helper()
	if dir := os.Getenv("THEN_HEADING_IDEA_SCREENSHOTS"); dir != "" {
		file, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, screenshot)
		if closeErr := file.Close(); err != nil || closeErr != nil {
			t.Fatalf("capture: %v, close: %v", err, closeErr)
		}
	}
}

func TestIdeasQuickPostAndThreadNote(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Key(ui.Cmd|ui.Alt, ui.KeyI)
	h.view.Frame()
	if !h.app.ideas.quick {
		t.Fatal("quick composer did not open")
	}
	h.view.Type("港で手紙を拾う")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if h.app.ideas.quick {
		t.Fatal("Enter did not submit the quick post")
	}
	h.openAuxPanel(ideaPanelTitle)
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	panel := h.panelBox(ideaPanelTitle)
	if panel.W != 340 || panel.H != 460 {
		t.Fatalf("idea panel frame: %v", panel)
	}
	composer, ok := h.view.AccessByRole(ui.RoleTextField, "投稿")
	inbox, inboxOK := h.view.AccessByRole(ui.RoleButton, ideaInbox)
	work, workOK := h.view.AccessByRole(ui.RoleButton, ideaWork)
	all, allOK := h.view.AccessByRole(ui.RoleButton, ideaAll)
	toggle, toggleOK := h.view.AccessByRole(ui.RoleButton, "投稿検索を開く")
	_, searchOK := h.view.AccessByRole(ui.RoleTextField, "投稿を検索")
	if !ok || !inboxOK || !workOK || !allOK || !toggleOK || searchOK || composer.Bounds.H != 22 ||
		composer.Bounds.Y < inbox.Bounds.Y+inbox.Bounds.H || inbox.Bounds.X >= work.Bounds.X ||
		work.Bounds.X >= all.Bounds.X || all.Bounds.X >= toggle.Bounds.X || inbox.Bounds.Y != toggle.Bounds.Y {
		t.Fatalf("idle composer and controls: %+v %+v %+v %+v %+v", composer, inbox, work, all, toggle)
	}
	writeTaskShot(t, "idea-folder-tabs-closed", h.view.Image())
	h.clickRole(ui.RoleTextField, "投稿")
	h.view.Type("灯台の階段")
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	composer, _ = h.view.AccessByRole(ui.RoleTextField, "投稿")
	if composer.Bounds.H != 49 {
		t.Fatalf("active composer: %+v", composer.Bounds)
	}
	writeTaskShot(t, "idea-composing-v2", h.view.Image())
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Key(0, ui.KeyBackspace)
	h.click("返信")
	h.view.Type("宛名は消えている")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if len(h.app.ideas.posts) != 2 || h.app.ideas.posts[1].ReplyTo != h.app.ideas.posts[0].ID {
		t.Fatalf("posts: %+v", h.app.ideas.posts)
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	writeTaskShot(t, "idea-thread-v2", h.view.Image())
	h.clickRole(ui.RoleButton, "ノートにする")
	h.click("ノートを作成")
	if h.app.ideas.noteOpen || h.app.ideas.posts[0].Note == nil || h.app.ideas.posts[1].Note == nil {
		t.Fatalf("note conversion: %+v", h.app.ideas.posts)
	}
	path := filepath.Join(fx.work, filepath.FromSlash(h.app.ideas.posts[0].Note.Path))
	if got := readText(t, path); !strings.Contains(got, "港で手紙を拾う\n\n宛名は消えている") {
		t.Fatalf("note: %q", got)
	}
	if !strings.Contains(readText(t, filepath.Join(fx.library, ".then", "posts.jsonl")), "\"replyTo\"") {
		t.Fatal("posts were not stored in the library")
	}
	h.click("すべて")
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	writeTaskShot(t, "idea-noted-v2", h.view.Image())
	h.clickRole(ui.RoleButton, "港で手紙を拾う")
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type("港で青い封筒を拾う")
	h.clickRole(ui.RoleButton, "投稿検索を開く")
	if got := h.app.ideas.posts[0].Body; got != "港で青い封筒を拾う" {
		t.Fatalf("inline edit on blur: %q", got)
	}
	h.view.Type("封筒")
	h.view.Frame()
	if rows := ideaRows(h.app.ideas.posts, h.app.ideas.work, h.app.ideas.filter, h.app.ideas.query); len(rows) != 1 {
		t.Fatalf("post search: %+v", rows)
	}
	if h.app.ideas.query != "封筒" {
		t.Fatalf("search field did not take focus: %q", h.app.ideas.query)
	}
	search, searchOK := h.view.AccessByRole(ui.RoleTextField, "投稿を検索")
	composer, ok = h.view.AccessByRole(ui.RoleTextField, "投稿")
	if !searchOK || !ok || search.Bounds.Y+search.Bounds.H > composer.Bounds.Y {
		t.Fatalf("open search should be above the composer: search=%+v composer=%+v", search.Bounds, composer.Bounds)
	}
	writeTaskShot(t, "idea-folder-tabs-search", h.view.Image())
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	if _, visible := h.view.AccessByRole(ui.RoleTextField, "投稿を検索"); visible || h.app.ideas.query != "" || h.app.ideas.filter != ideaAll {
		t.Fatalf("closing search: visible=%v query=%q scope=%q", visible, h.app.ideas.query, h.app.ideas.filter)
	}
}

func TestIdeasCanvasAndManuscriptDrop(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.openAuxPanel(ideaPanelTitle)
	const body = "桟橋に並んだ古い瓶"
	if !h.app.addIdea(body, "") {
		t.Fatal("could not create post")
	}
	h.view.Frame()
	post := h.app.ideas.posts[0]
	when, _ := time.Parse(time.RFC3339, post.At)
	drag := func(x, y float32) {
		t.Helper()
		source, ok := h.view.Find(when.Local().Format("15:04"))
		if !ok {
			t.Fatalf("post drag handle not found: %v", h.view.Texts())
		}
		sx, sy := source.X+source.W/2, source.Y+source.H/2
		h.view.Press(ui.Point{X: sx, Y: sy}, 0)
		for n := 1; n <= 8; n++ {
			ratio := float32(n) / 8
			h.view.MoveTo(ui.Point{X: sx + (x-sx)*ratio, Y: sy + (y-sy)*ratio})
			h.view.Frame()
		}
		h.view.Release(ui.Point{X: x, Y: y})
		h.view.Frame()
	}
	drag(470, 205)
	if draft := h.app.active.editor.Text().String(); !strings.Contains(draft, body) {
		t.Fatalf("post not inserted in manuscript: %q", draft)
	}
	h.view.Key(ui.Cmd|ui.Alt, ui.KeyB)
	h.view.Frame()
	// The idea panel covers the canvas top bar here; open the create modal directly.
	h.app.createIdeaBoard()
	h.view.Frame()
	h.click("作成")
	if h.app.home.board == nil {
		t.Fatal("Idea Board did not open")
	}
	drag(421, 190)
	board := *h.app.home.board
	saved, err := document.ReadCanvasBoard(board.Root, board.Path)
	if err != nil || len(saved.Cards) != 1 || saved.Cards[0].Type != "post" || saved.Cards[0].Post != post.ID || saved.Cards[0].Text != "" {
		t.Fatalf("board did not store the post by reference: %+v %v", saved, err)
	}
	h.click("アイデアパネルを閉じる")
	writeTaskShot(t, "idea-board-card", h.view.Image())
}

func TestIdeaEditorGrowsWithWrappedText(t *testing.T) {
	h := startSessionWork(t, portalModes[0], newSessionFixture(t))
	h.openAuxPanel(ideaPanelTitle)
	const initial = "桟橋で手紙を拾う。"
	if !h.app.addIdea(initial, "") {
		t.Fatal("could not create post")
	}
	h.view.Frame()
	h.clickRole(ui.RoleButton, initial)
	editBounds := func() ui.Rect {
		t.Helper()
		field, ok := h.view.AccessByRole(ui.RoleTextField, "投稿を編集")
		if !ok {
			t.Fatal("post editor did not open")
		}
		return field.Bounds
	}
	short := editBounds()
	if short.H < 60 {
		t.Fatalf("short post editing area is only %v DIP tall", short.H)
	}
	continuation := strings.Repeat("宛名は潮風に消えていた。港の灯りを頼りに、封筒をよく見た。", 4)
	h.view.Type(continuation)
	h.view.Frame()
	if wrapped := editBounds(); wrapped.H <= short.H+20 || wrapped.W != short.W {
		t.Fatalf("wrapped draft did not grow at the same width: initial %v, wrapped %v", short, wrapped)
	}
	writeTaskShot(t, "go-idea-edit-wrapped", h.view.Image())
	h.clickRole(ui.RoleButton, "投稿検索を開く")
	if got := h.app.ideas.posts[0].Body; got != initial+continuation {
		t.Fatalf("wrapped edit on blur: %q", got)
	}
}
