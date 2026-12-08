package web

// The design rules of the site, checked on every test run so a page cannot drift
// from the system: values come from tokens.css, components look the same everywhere,
// and patterns we decided against cannot come back. See docs/DESIGN.md.

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
)

// cssRule is one rule: its selector, the at-rules around it and its declarations.
type cssRule struct {
	file, sel string
	at        []string
	decls     []cssDecl
}

type cssDecl struct {
	prop, val string
	line      int
}

func lineAt(src string, off int) int { return strings.Count(src[:off], "\n") + 1 }

func stripComments(s string) string {
	re := regexp.MustCompile(`(?s)/\*.*?\*/`)
	return re.ReplaceAllStringFunc(s, func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) + strings.Repeat(" ", 0) })
}

// parseCSS reads flat CSS with @media, @supports and @keyframes blocks. No nesting.
func parseCSS(t *testing.T, file, src string) []cssRule {
	src = stripComments(src)
	var out []cssRule
	var walk func(start, end int, at []string)
	walk = func(start, end int, at []string) {
		i := start
		for i < end {
			open := strings.IndexByte(src[i:end], '{')
			semi := strings.IndexByte(src[i:end], ';')
			if open < 0 {
				return
			}
			if semi >= 0 && semi < open { // a statement at-rule like @import
				i += semi + 1
				continue
			}
			sel := strings.TrimSpace(src[i : i+open])
			bodyStart := i + open + 1
			depth, j := 1, bodyStart
			for ; j < end && depth > 0; j++ {
				switch src[j] {
				case '{':
					depth++
				case '}':
					depth--
				}
			}
			bodyEnd := j - 1
			if strings.HasPrefix(sel, "@media") || strings.HasPrefix(sel, "@supports") || strings.HasPrefix(sel, "@keyframes") {
				walk(bodyStart, bodyEnd, append(append([]string{}, at...), sel))
			} else {
				if strings.Contains(src[bodyStart:bodyEnd], "{") {
					t.Errorf("%s:%d: nested CSS is not used here: %q", file, lineAt(src, i+open), sel)
				}
				r := cssRule{file: file, sel: sel, at: at}
				off := bodyStart
				for _, part := range strings.Split(src[bodyStart:bodyEnd], ";") {
					if k := strings.IndexByte(part, ':'); k > 0 && strings.TrimSpace(part) != "" {
						lead := len(part) - len(strings.TrimLeft(part, " \t\n"))
						r.decls = append(r.decls, cssDecl{
							prop: strings.ToLower(strings.TrimSpace(part[:k])),
							val:  strings.TrimSpace(part[k+1:]),
							line: lineAt(src, off+lead),
						})
					}
					off += len(part) + 1
				}
				out = append(out, r)
			}
			i = j
		}
	}
	walk(0, len(src), nil)
	return out
}

// parts splits a value at spaces outside parentheses.
func parts(v string) []string {
	var out []string
	depth, cur := 0, strings.Builder{}
	for _, c := range v {
		switch {
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		if (c == ' ' || c == '\t' || c == '\n') && depth == 0 {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteRune(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

var (
	reColour     = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|hwb|lab|lch|oklch|oklab)\(|\b(white|black)\b`)
	reDuration   = regexp.MustCompile(`(^|[\s,(])-?\d*\.?\d+m?s\b`)
	reAccentText = regexp.MustCompile(`^var\(--(sakura|orange|lemon|mint|sky|violet|coral|c)\)$`)
	reSpaceTok   = regexp.MustCompile(`^(0|auto|inherit|-?var\(--s-\d+\)|var\(--(fw|ft|control)\)|-?calc\(.*var\(--.*\).*\)|max\(.*\)|min\(.*\)|clamp\(.*\)|-?\d*\.?\d+(%|em|vh|vw|svh)|-?[12]px)$`) // hairlines and relative units are fine
	reRadius     = regexp.MustCompile(`^(0|\d+%|inherit|var\(--r-[a-z0-9]+\)|calc\(.*var\(--r-.*\).*\))$`)
	reInsetRing  = regexp.MustCompile(`^inset\s+0(px)?\s+0(px)?\s+0(px)?\s`)
	reZ          = regexp.MustCompile(`^(-1|[0-5]|var\(--z-[a-z]+\)|auto)$`)
	reDashes     = regexp.MustCompile("[–—]")
	reJapanese   = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
)

// components may style .btn; page stylesheets may only place it.
var componentCSS = map[string]bool{"site.css": true}
var placeProps = map[string]bool{"margin": true, "margin-top": true, "margin-left": true, "margin-right": true, "margin-bottom": true, "align-self": true, "justify-self": true, "grid-column": true, "grid-row": true, "order": true, "width": true, "flex": true, "display": true}

func readAll(t *testing.T, glob string) map[string]string {
	t.Helper()
	files, err := fs.Glob(assets, glob)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := fs.ReadFile(assets, f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	return out
}

func TestDesignCSS(t *testing.T) {
	for file, src := range readAll(t, "assets/static/css/*.css") {
		name := path.Base(file)
		if name == "tokens.css" {
			continue
		}
		for _, p := range lintCSS(t, name, src) {
			t.Error(p)
		}
	}
}

// The checks must catch what they are for.
func TestDesignRulesCatch(t *testing.T) {
	bad := `.card { color: #fff; border-left: 3px solid var(--mint); font-size: 15px; border-radius: 14px; padding: 13px; transition: color .3s }
.btn:hover { transform: rotate(-3deg) }
.x { box-shadow: inset 3px 0 0 var(--c); color: var(--mint); z-index: 99; animation: pop .5s ease }`
	want := []string{"colours come from tokens", "no side bars", "font sizes", "radii", "spacing", "durations", "nothing rotates", "inset shadow", "-ink variant", "z-index", "one-off animations", "page CSS may only place"}
	got := strings.Join(lintCSS(t, "page.css", bad), "\n")
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("the rule %q did not fire", w)
		}
	}
	if p := lintCSS(t, "page.css", `.ok { color: var(--ink); padding: var(--s-3) var(--s-4); border-radius: var(--r-m); transition: color var(--t-med) var(--ease); box-shadow: inset 0 0 0 1px var(--line) }`); len(p) > 0 {
		t.Errorf("good CSS was refused: %v", p)
	}
	if !reJapanese.MatchString("ヒデコ 呪文") || reJapanese.MatchString("Größe, Pokédex, Läuft") {
		t.Error("the Japanese text rule is wrong")
	}
}

func lintCSS(t *testing.T, name, src string) []string {
	var problems []string
	errorf := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	{
		if strings.Contains(src, "@font-face") {
			errorf("%s: fonts are declared in tokens.css only", name)
		}
		for _, r := range parseCSS(t, name, src) {
			hover := strings.Contains(r.sel, ":hover") || strings.Contains(r.sel, ".is-hot")
			btnSel := regexp.MustCompile(`\.btn\b`).MatchString(r.sel)
			for _, d := range r.decls {
				where := fmt.Sprintf("%s:%d %s { %s: %s }", name, d.line, r.sel, d.prop, d.val)
				v := d.val
				if strings.Contains(v, "!important") {
					errorf("%s: no !important", where)
				}
				if reColour.MatchString(v) {
					errorf("%s: colours come from tokens.css", where)
				}
				switch {
				case d.prop == "font":
					errorf("%s: use font-family and font-size with tokens, not the font shorthand", where)
				case d.prop == "font-size" && !strings.HasPrefix(v, "var(--fs-") && v != "inherit" && v != "1em":
					errorf("%s: font sizes come from --fs-*", where)
				case d.prop == "font-family" && !strings.HasPrefix(v, "var(--font-") && v != "inherit":
					errorf("%s: fonts come from --font-*", where)
				case d.prop == "border-radius":
					for _, p := range parts(v) {
						if !reRadius.MatchString(p) {
							errorf("%s: radii come from --r-*", where)
							break
						}
					}
				case d.prop == "padding" || strings.HasPrefix(d.prop, "padding-") || d.prop == "margin" || strings.HasPrefix(d.prop, "margin-") || d.prop == "gap" || d.prop == "row-gap" || d.prop == "column-gap":
					for _, p := range parts(v) {
						if !reSpaceTok.MatchString(p) {
							errorf("%s: spacing comes from --s-*", where)
							break
						}
					}
				case d.prop == "transition" || d.prop == "transition-duration" || d.prop == "animation-duration":
					if reDuration.MatchString(regexp.MustCompile(`\b0m?s\b`).ReplaceAllString(v, "")) {
						errorf("%s: durations come from --t-*", where)
					}
				case d.prop == "animation":
					if reDuration.MatchString(v) && !strings.Contains(v, "infinite") {
						errorf("%s: one-off animations take their duration from --t-*; only endless ambient loops may set their own", where)
					}
				case d.prop == "color" && reAccentText.MatchString(v):
					errorf("%s: accent fills are not text colours, use the -ink variant (contrast in the light theme)", where)
				case d.prop == "z-index" && !reZ.MatchString(v):
					errorf("%s: z-index is 0 to 5 inside a component or a --z-* layer", where)
				case strings.HasPrefix(d.prop, "border-left") || strings.HasPrefix(d.prop, "border-inline-start") || strings.HasPrefix(d.prop, "border-right") || strings.HasPrefix(d.prop, "border-inline-end"):
					errorf("%s: no side bars on cards and rows", where)
				case d.prop == "box-shadow":
					for _, s := range strings.Split(v, ",") {
						s = strings.TrimSpace(s)
						if strings.HasPrefix(s, "inset") && !reInsetRing.MatchString(s) {
							errorf("%s: an inset shadow may only be an even ring (inset 0 0 0 Npx), no accent bars", where)
						}
					}
				}
				if hover && (strings.Contains(v, "rotate") || strings.Contains(v, "skew") || d.prop == "rotate") {
					errorf("%s: nothing rotates on hover", where)
				}
				if btnSel && !componentCSS[name] && !placeProps[d.prop] {
					errorf("%s: buttons look the same everywhere; page CSS may only place .btn (%s)", where, d.prop)
				}
			}
		}
	}
	return problems
}

// buttonClasses are the components a <button> may be.
var buttonClasses = regexp.MustCompile(`\b(btn|tab|cmd-row|nav-item|switch|chip|choice|bchip|copy|sort|nav-fold)\b`)

func TestDesignTemplates(t *testing.T) {
	reButton := regexp.MustCompile(`<button[^>]*>`)
	reClass := regexp.MustCompile(`class="([^"]*)"`)
	for file, src := range readAll(t, "assets/templates/*.html") {
		name := path.Base(file)
		if regexp.MustCompile(`\sstyle="`).MatchString(src) {
			t.Errorf("%s: no style attributes (the CSP blocks them, and values belong in CSS)", name)
		}
		for _, b := range reButton.FindAllString(src, -1) {
			m := reClass.FindStringSubmatch(b)
			if m == nil || !buttonClasses.MatchString(m[1]) {
				t.Errorf("%s: every button is a component (btn, tab, ...): %s", name, b)
			}
		}
		if strings.Contains(src, "kira") {
			t.Errorf("%s: buttons get their effects from the component, not from extra classes", name)
		}
	}
}

// artJS draws the world and the logo; it may hold its own colours.
var artJS = map[string]bool{"world.js": true, "fg.js": true, "fox.js": true, "mark.js": true}

func TestDesignJS(t *testing.T) {
	reHex := regexp.MustCompile(`['"\x60]#[0-9a-fA-F]{3,8}['"\x60]|rgba?\(`)
	for file, src := range readAll(t, "assets/static/js/*.js") {
		name := path.Base(file)
		if artJS[name] {
			continue
		}
		for i, ln := range strings.Split(src, "\n") {
			if reHex.MatchString(ln) {
				t.Errorf("%s:%d: UI scripts take colours from CSS variables", name, i+1)
			}
			if strings.Contains(ln, "style.cssText") || strings.Contains(ln, "setAttribute('style'") {
				t.Errorf("%s:%d: set single properties through the CSSOM", name, i+1)
			}
		}
	}
}

func TestNoDashes(t *testing.T) {
	for _, glob := range []string{"assets/templates/*.html", "assets/static/css/*.css", "assets/static/js/*.js"} {
		for file, src := range readAll(t, glob) {
			if loc := reDashes.FindStringIndex(src); loc != nil {
				t.Errorf("%s:%d: no em or en dashes", path.Base(file), lineAt(src, loc[0]))
			}
			if loc := reJapanese.FindStringIndex(src); loc != nil {
				t.Errorf("%s:%d: no Japanese text, the site is German", path.Base(file), lineAt(src, loc[0]))
			}
		}
	}
}

// A page's CSS must not take a name the shared CSS already uses: a page rule for ".bar"
// (a progress bar) once hid the site's top bar. Pages style their own names; a shared
// component is changed in site.css or nested under a page class.
func TestPageCSSKeepsSharedNames(t *testing.T) {
	shared := map[string]string{}
	for _, f := range []string{"assets/static/css/site.css", "assets/static/css/panel.css"} {
		for file, src := range readAll(t, f) {
			for _, n := range ownClasses(src) {
				shared[n] = path.Base(file)
			}
		}
	}
	for file, src := range readAll(t, "assets/static/css/*.css") {
		name := path.Base(file)
		if name == "site.css" || name == "tokens.css" || name == "panel.css" {
			continue
		}
		for _, n := range leadingClasses(src) {
			if owner, ok := shared[n]; ok {
				t.Errorf("%s: .%s is already a name in %s; give the page's thing its own name or nest it", name, n, owner)
			}
		}
	}
	if got := leadingClasses(".bar { a: b }\n.pf .bar { c: d }\n.x:hover, .y { e: f }"); strings.Join(got, ",") != "bar,pf,x,y" {
		t.Errorf("leadingClasses: %v", got)
	}
	if got := ownClasses(".bar { a: b }\n.hero, .page { c: d }\n.bar:hover { e: f }"); strings.Join(got, ",") != "bar" {
		t.Errorf("ownClasses: %v", got)
	}
}

// leadingClasses lists the classes that start a selector on their own (".bar", ".bar:hover",
// ".bar i"), not those nested under something else (".pf .bar").
func leadingClasses(src string) []string {
	src = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(src, "")
	src = regexp.MustCompile(`@media[^{]*\{`).ReplaceAllString(src, "")
	var out []string
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)(?:^|\})\s*([^{}@]+)\{`).FindAllStringSubmatch(src, -1) {
		for _, sel := range strings.Split(m[1], ",") {
			sel = strings.TrimSpace(sel)
			if c := regexp.MustCompile(`^\.([a-zA-Z][\w-]*)`).FindStringSubmatch(sel); c != nil && !seen[c[1]] {
				seen[c[1]] = true
				out = append(out, c[1])
			}
		}
	}
	return out
}

// ownClasses are the classes shared CSS defines as its own: rules with one selector that
// starts with the class. A group like ".hero, .page { opacity }" only touches pages' names.
func ownClasses(src string) []string {
	src = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(src, "")
	src = regexp.MustCompile(`@media[^{]*\{`).ReplaceAllString(src, "")
	var out []string
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)(?:^|\})\s*([^{}@]+)\{`).FindAllStringSubmatch(src, -1) {
		sel := strings.TrimSpace(m[1])
		if strings.Contains(sel, ",") {
			continue
		}
		if c := regexp.MustCompile(`^\.([a-zA-Z][\w-]*)`).FindStringSubmatch(sel); c != nil && !seen[c[1]] {
			seen[c[1]] = true
			out = append(out, c[1])
		}
	}
	return out
}
