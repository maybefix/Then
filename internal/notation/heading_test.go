package notation

import (
	"slices"
	"strings"
	"testing"
)

func TestHeadingsMatchThenOutline(t *testing.T) {
	lines := []string{
		"### first root", "# 窓辺🌊 ###", "#### 同名", "##\t同名",
		"  # indent", "####### too many", "#missing", "Setext", "------", "#", "#   ", "# ###",
		"````go", "# fenced", "```", "## still fenced", "`````",
		"  ~~~js", "# tilde", "   ~~~~ \t",
		"<!--", "## hidden", "-->　",
		"# [(al:center)]［＃地付き］>>　舟 ###", "## \uFEFF舟#",
		"```unclosed", "# stays visible",
	}
	// Expected entries come from the Tauri document AST, with zero-based line indices.
	want := []Heading{
		{Line: 0, Level: 3, Depth: 0, Title: "first root", SectionCount: 15},
		{Line: 1, Level: 1, Depth: 0, Title: "窓辺🌊", SectionCount: 10},
		{Line: 2, Level: 4, Depth: 1, Title: "同名", SectionCount: 8},
		{Line: 3, Level: 2, Depth: 1, Title: "同名", SectionCount: 64},
		{Line: 11, Level: 1, Depth: 0, Title: "###", SectionCount: 74},
		{Line: 23, Level: 1, Depth: 0, Title: "舟", SectionCount: 30},
		{Line: 24, Level: 2, Depth: 1, Title: "舟#", SectionCount: 19},
		{Line: 26, Level: 1, Depth: 0, Title: "stays visible", SectionCount: 15},
	}
	if got := Headings(strings.Join(lines, "\n")); !slices.Equal(got, want) {
		t.Fatalf("Headings = %+v, want %+v", got, want)
	}
}
