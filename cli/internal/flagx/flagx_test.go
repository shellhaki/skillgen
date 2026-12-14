package flagx

import (
	"errors"
	"flag"
	"testing"
)

func testSet() (*flag.FlagSet, *string, *bool) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	tag := fs.String("tag", "", "")
	global := fs.Bool("global", false, "")
	return fs, tag, global
}

func TestFlagsFirst(t *testing.T) {
	fs, tag, _ := testSet()
	pos, err := Parse(fs, []string{"--tag", "a/b", "pos"})
	if err != nil || len(pos) != 1 || pos[0] != "pos" || *tag != "a/b" {
		t.Errorf("pos=%v tag=%q err=%v", pos, *tag, err)
	}
}

func TestFlagsAfterPositional(t *testing.T) {
	fs, tag, _ := testSet()
	pos, err := Parse(fs, []string{"pos", "--tag", "a/b"})
	if err != nil || len(pos) != 1 || pos[0] != "pos" || *tag != "a/b" {
		t.Errorf("pos=%v tag=%q err=%v", pos, *tag, err)
	}
}

func TestBoolAndEqualsForms(t *testing.T) {
	fs, tag, global := testSet()
	pos, err := Parse(fs, []string{"pos", "--global", "--tag=a/b"})
	if err != nil || !*global || *tag != "a/b" || len(pos) != 1 {
		t.Errorf("pos=%v tag=%q global=%v err=%v", pos, *tag, *global, err)
	}
}

func TestDoubleDash(t *testing.T) {
	fs, tag, _ := testSet()
	pos, err := Parse(fs, []string{"--", "--tag"})
	if err != nil || len(pos) != 1 || pos[0] != "--tag" || *tag != "" {
		t.Errorf("pos=%v tag=%q err=%v", pos, *tag, err)
	}
}

func TestUnknownFlag(t *testing.T) {
	fs, _, _ := testSet()
	if _, err := Parse(fs, []string{"pos", "--bogus"}); err == nil {
		t.Error("want error for unknown flag")
	}
}

func TestHelp(t *testing.T) {
	fs, _, _ := testSet()
	for _, h := range []string{"-h", "--help", "-help"} {
		if _, err := Parse(fs, []string{"pos", h}); !errors.Is(err, ErrHelp) {
			t.Errorf("%s err = %v", h, err)
		}
	}
}
