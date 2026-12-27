package main

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestPaletteCSSBothDefaults(t *testing.T) {
	for _, light := range []bool{false, true} {
		base := baseTheme(light)
		snapshot := maps.Clone(base)
		css := renderThemeCSS(base)
		if len(base) != len(paletteCSSKeys) || strings.Count(css, "--") != len(base) || !strings.HasPrefix(css, ":root {\n  --paper: #") || !strings.HasSuffix(css, ";\n}\n") {
			t.Fatal("missing, reordered or unexpected variables", css)
		}
		result, err := compileThemeCSS(css, nil)
		if err != nil || !maps.Equal(base, result) || renderThemeCSS(result) != css {
			t.Fatal("round-trip changed a color", err, css)
		}
		if err = checkPalette(result); err != nil {
			t.Fatal(err)
		}
		result, err = compileThemeCSS(" /* no overrides */ ", base)
		if err != nil || !maps.Equal(base, result) {
			t.Fatal(err)
		}
		result["ink"] = s.RGB(1, 2, 3)
		if !maps.Equal(snapshot, base) {
			t.Fatal("output aliases the built-in palette")
		}
	}
}

func TestPaletteCSSReferences(t *testing.T) {
	base := baseTheme(false)
	css := "\ufeff/* 中文注释 */\r\n" + `:root/* 说明 */ {
  --accent:var( /* forward reference */ --strong);
  --mint: var(--accent);
  --body: var(--ink);
  --strong: RGB(10%, 40%, 100%);
  --today:#Ab9 /* 最后一项可以不写分号 */
 } /* end */`
	result, err := compileThemeCSS(css, base)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]col{"accent": s.RGB(26, 102, 255), "mint": s.RGB(26, 102, 255), "body": base["ink"], "today": s.RGB(170, 187, 153), "paper": base["paper"]} {
		if result[k] != want {
			t.Fatalf("%s expected %#v, got %#v", k, want, result[k])
		}
	}
	out := renderThemeCSS(result)
	if strings.Contains(out, "var(") || strings.Contains(out, "/*") {
		t.Fatal("export did not resolve references", out)
	}
	again, err := compileThemeCSS(out, baseTheme(true))
	if err != nil || !maps.Equal(result, again) {
		t.Fatal("export inherited colors from the wrong mode", err)
	}
}

func TestPaletteCSSValues(t *testing.T) {
	cases := map[string]string{
		"#000": "#000000", "#0aF": "#00aaff", "#0e0F10": "#0e0f10",
		"rgb(1,2,255)": "#0102ff", "rgb(100% 50% 0%)": "#ff8000", "Rgb(0 .5 2.54e2)": "#0001fe",
		"rgb(255 /* mid */ 0 12)": "#ff000c", "hsl(0, 100%, 50%)": "#ff0000",
		"HSL(-120deg 100% 50%)": "#0000ff", "hsl(480 100% 50%)": "#00ff00",
		"hsl(.5turn,100%,50%)": "#00ffff", "hsl(100grad 100% 50%)": "#80ff00",
		"hsl(3.141592653589793rad 100% 50%)": "#00ffff", "hsl(300 100% 50%)": "#ff00ff",
		"hsl(1.2deg 0% 50%)": "#808080", "hsl(30deg,50%,40%)": "#996633",
	}
	for raw, want := range cases {
		t.Run(raw, func(t *testing.T) {
			got, err := compileThemeCSS(":root {--blue:"+raw+"}", nil)
			if err != nil || got["blue"] != s.Hex(want) {
				t.Fatalf("want %s, got %s, err %v", want, renderThemeCSS(got), err)
			}
		})
	}
}
func TestPaletteCSSFailClosed(t *testing.T) {
	tests := []struct {
		src  string
		line int
	}{
		{"@import url(https://example.invalid/);", 1},
		{"/* x */\nhtml { --ink:#333 }", 2},
		{":root {\n--paper:URL(data:text/css,red);}", 2},
		{":root {\n--paper:#abc;\n@font-face{}}", 3},
		{":root { --ink:#111 }\n:root { --title:#fff }", 2},
		{":root { --ink:#111 }\n<script>alert(0)</script>", 2},
		{":root {\nbackground: #888;}", 2},
		{":root {\n--ink:#aa2 !important;}", 2},
		{":root {\n--ink: #abc;\n--ink:#def;}", 3},
		{":root {\n--unknown:#fff;}", 2},
		{":root {--ink: var(\n--unknown)}", 2},
		{":root { --ink:var(--ink) }", 1},
		{":root {\n--paper:var(--ink);\n--ink:var(--body);\n--body:var(--paper);}", 4},
		{":root {\n--ink:var(--body,#abc)}", 2},
		{":root {\n--ink:#123\n--body:#456}", 3},
		{":root {\n--ink: #111;\n", 3},
		{":root {\n/* unfinished", 2},
		{":root {\n--in/**/k:#000}", 2},
		{":root {--ink:#aa/**/b}", 1},
		{":root {--ink:u/**/rl(x)}", 1},
		{":root {--ink:var(--paper);\n--body:\\75rl(x)}", 2},
		{":root {\n--ink: #000;\n/* text */\x00}", 3},
		{":root {\r--ink:var(--body);\r\n--paper:\xff}", 3},
		{"/*\n\n*/\n:root {\n --ink:rgb(255,\n 256,\n 16); }", 6},
		{strings.Repeat(" ", maxPaletteCSSBytes+1), 1},
	}
	for _, value := range []string{
		"transparent", "#1234", "#12345678", "#FFFA", "#fFfFFF00", "rgba(0,0,0,.5)", "hsla(0,0%,99%,1)", "rgb(0 0 0 / 1)",
		"color-mix(in srgb,#123,#abc)", "rgb(0,0,0,0)", "rgb(0,0 0)", "rgb(00,0,)", "rgb(0, -1, 0)", "rgb(30% 110% 0%)",
		"rgb(0x40 12 99)", "rgb(1e+ 10 100)", "rgb(1e400 0 0)", "rgb(NaN 1 1)", "rgb(0+1+2)", "rgb(calc(20 + 10),0,2)",
		"hsl(100% 50% 25%)", "hsl(120 0.8 90%)", "hsl(2 90% -1%)", "hsl(2 90% 101%)", "hsl(1foo 20% 30%)",
		"#", "##abc", "#ggg", "$ink", "'url(red)'", "var(--PAPER)", "var(--ink, url(a))", "var(var(--accent))",
	} {
		tests = append(tests, struct {
			src  string
			line int
		}{":root {\n--body:" + value + ";}", 2})
	}
	base := baseTheme(true)
	snapshot := maps.Clone(base)
	for i, tc := range tests {
		got, err := compileThemeCSS(tc.src, base)
		if err == nil || got != nil || !strings.Contains(err.Error(), fmt.Sprintf("第 %d 行", tc.line)) {
			t.Errorf("input %d expected line %d, got palette %v, err %v", i, tc.line, got, err)
		}
		if !maps.Equal(base, snapshot) {
			t.Fatal("invalid import changed current colors")
		}
	}
}
func TestPaletteCSSExportHygiene(t *testing.T) {
	illegal := map[string]col{"ink": s.Hex("#cde"), "paper": s.Transparent, "ink: #fff; } @import 'x'; :root {--edge": s.Hex("#123")}
	if got := renderThemeCSS(illegal); got != ":root {\n  --ink: #ccddee;\n}\n" {
		t.Fatal(got)
	}
	if _, err := compileThemeCSS(":root{--ink:var(--paper)}", nil); err == nil {
		t.Fatal("unresolved alias accepted")
	}
}
func FuzzPaletteCSSRoundTrip(f *testing.F) {
	for _, src := range []string{"", ":root{}", ":root{--accent: #abc;}", ":root{--paper:var(--paper)}", ":root{--ink:hsl(.8turn 40% 30%)}", "/*\xff*/"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		base := baseTheme(false)
		original := maps.Clone(base)
		p, err := compileThemeCSS(src, base)
		if !maps.Equal(base, original) {
			t.Fatal("input changed")
		}
		if err != nil {
			if p != nil {
				t.Fatal("partial palette escaped")
			}
			return
		}
		css := renderThemeCSS(p)
		again, err := compileThemeCSS(css, nil)
		if err != nil || !maps.Equal(p, again) {
			t.Fatal("round trip", css, err)
		}
	})
}
