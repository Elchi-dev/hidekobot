package achieve

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestList(t *testing.T) {
	if len(All) < 100 {
		t.Fatalf("only %d achievements", len(All))
	}
	cats := map[string]bool{}
	for _, c := range Cats {
		cats[c.ID] = true
	}
	icons := map[string]bool{"bubble": true, "clock": true, "calendar": true, "flame": true, "flag": true, "coin": true, "gift": true, "heart": true, "star": true, "gem": true, "bolt": true, "raid": true, "braces": true, "film": true, "eye": true, "moon": true, "sun": true, "party": true, "trophy": true, "seed": true, "sparkle": true}
	seen, names := map[string]bool{}, map[string]bool{}
	for _, d := range All {
		switch {
		case seen[d.ID]:
			t.Errorf("%s twice", d.ID)
		case names[d.Name]:
			t.Errorf("the name %q twice", d.Name)
		case !cats[d.Cat]:
			t.Errorf("%s: no category %q", d.ID, d.Cat)
		case !icons[d.Icon]:
			t.Errorf("%s: no icon %q", d.ID, d.Icon)
		case d.Metric != "" && d.Need < 1:
			t.Errorf("%s: a metric needs a number", d.ID)
		case utf8.RuneCountInString(d.Name) > 26 || utf8.RuneCountInString(d.About) > 80:
			t.Errorf("%s: too long for a card", d.ID)
		case strings.ContainsAny(d.Name+d.About, "–—"):
			t.Errorf("%s: dash", d.ID)
		}
		seen[d.ID], names[d.Name] = true, true
	}
	var mythic int
	for _, d := range All {
		if d.Rarity == Mythic {
			mythic++
		}
	}
	if mythic < 5 || mythic > len(All)/6 {
		t.Errorf("%d mythic achievements", mythic)
	}
}

func TestReached(t *testing.T) {
	got := Reached(map[string]int64{"messages": 120, "watch_hours": 1}, map[string]bool{"msg1": true})
	var ids []string
	for _, d := range got {
		ids = append(ids, d.ID)
	}
	if strings.Join(ids, ",") != "msg10,msg50,msg100,watch1" {
		t.Fatalf("%v", ids)
	}
}

// docs/ACHIEVEMENTS.md is written from the list: UPDATE=1 go test ./internal/achieve
func TestDoc(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Achievements\n\nGenerated from `internal/achieve/achieve.go` (`UPDATE=1 go test ./internal/achieve`). ")
	b.WriteString("Rarity is fixed per achievement; only Mythisch is announced in chat. Secret ones show as ??? until found.\n\n")
	counts := make([]int, len(RarityNames))
	for _, d := range All {
		counts[d.Rarity]++
	}
	b.WriteString("| Rarity | Count |\n|---|---|\n")
	for i, n := range RarityNames {
		b.WriteString("| " + n + " | " + strconv.Itoa(counts[i]) + " |\n")
	}
	b.WriteString("| **Total** | **" + strconv.Itoa(len(All)) + "** |\n")
	for _, c := range Cats {
		b.WriteString("\n## " + c.Name + "\n\n| Name | Wofür | Seltenheit |\n|---|---|---|\n")
		for _, d := range All {
			if d.Cat == c.ID {
				name := d.Name
				if d.Secret {
					name += " (geheim)"
				}
				b.WriteString("| " + name + " | " + d.About + " | " + d.Rarity.Name() + " |\n")
			}
		}
	}
	path := "../../docs/ACHIEVEMENTS.md"
	if os.Getenv("UPDATE") == "1" {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != b.String() {
		t.Fatal("docs/ACHIEVEMENTS.md is out of date: UPDATE=1 go test ./internal/achieve")
	}
}
