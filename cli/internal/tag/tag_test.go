package tag

import "testing"

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"meta/react", "meta/react"},
		{"  Meta/React  ", "meta/react"},
		{"local/my-skill", "local/my-skill"},
		{"a.b_c-d/e.f_g-h", "a.b_c-d/e.f_g-h"},
	} {
		got, err := Normalize(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"", "no-slash", "a/b/c", "NOT A TAG!!", "/b", "a/", "a b/c"} {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) = %q; want error", in, got)
		}
	}
}

func TestSlugifyLocal(t *testing.T) {
	got, err := SlugifyLocal("My Cool_Project.v2")
	if err != nil || got != "local/my-cool_project.v2" {
		t.Errorf("SlugifyLocal = %q, %v", got, err)
	}
	if _, err := SlugifyLocal("!!!"); err == nil {
		t.Error("SlugifyLocal(!!!) want error")
	}
}

func TestSkillName(t *testing.T) {
	got, err := SkillName("meta/react")
	if err != nil || got != "meta-react" {
		t.Errorf("SkillName = %q, %v", got, err)
	}
	got, err = SkillName("ACME/my_skill.v2")
	if err != nil || got != "acme-my-skill-v2" {
		t.Errorf("SkillName = %q, %v", got, err)
	}
	long := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/b"
	got, err = SkillName(long)
	if err != nil || len(got) > 64 {
		t.Errorf("SkillName(long) = %q len %d, %v", got, len(got), err)
	}
	if _, err := SkillName("nope"); err == nil {
		t.Error("SkillName(nope) want error")
	}
}
