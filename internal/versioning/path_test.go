package versioning

import "testing"

func TestUnquotePath(t *testing.T) {
	for _, tt := range []struct{ field, want string }{
		{"pages/a.md", "pages/a.md"},
		{"with space.md", "with space.md"},
		{`"caf\303\251.md"`, "café.md"},
		{`"\346\227\245\346\234\254/\350\252\236.md"`, "日本/語.md"},
		{`"say \"hi\".md"`, `say "hi".md`},
		{`"tab\there.md"`, "tab\there.md"},
		{`"back\\slash.md"`, `back\slash.md`},
		{`"not closed`, `"not closed`},
		{"", ""},
	} {
		if got := UnquotePath(tt.field); got != tt.want {
			t.Errorf("UnquotePath(%s) = %q, want %q", tt.field, got, tt.want)
		}
	}
}

func TestNumstatLines(t *testing.T) {
	out := "aaa|alice|1700000000\x00\n" +
		"2\t1\tdocs/a.md\x00-\t-\timg.png\x00" +
		"bbb|bob|1700000001\x00\n" +
		"0\t0\t\x00docs/old.md\x00docs/new.md\x00" +
		"3\t0\t\x00docs/e.md\x00docs/x => y.md\x00" +
		"1\t0\tcafé.md\x00"
	want := []string{
		"aaa|alice|1700000000",
		"2\t1\tdocs/a.md",
		"-\t-\timg.png",
		"bbb|bob|1700000001",
		"0\t0\tdocs/new.md",
		"3\t0\tdocs/x => y.md",
		"1\t0\tcafé.md",
	}
	got := NumstatLines([]byte(out))
	if len(got) != len(want) {
		t.Fatalf("NumstatLines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}
