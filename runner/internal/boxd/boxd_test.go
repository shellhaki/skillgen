package boxd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubScript emulates enough of the boxd CLI to test argument shapes: it
// logs argv, answers --json probes with canned payloads, and pipes stdin
// through for cp uploads.
const stubScript = `#!/bin/sh
echo "$@" >> "$BOXD_STUB_LOG"
if [ "$1" = "machine" ] && [ "$2" = "new" ]; then
  echo "{\"name\":\"$3\",\"id\":\"m-stub\",\"url\":\"https://$3.boxd.sh\"}"
elif [ "$1" = "machine" ] && [ "$2" = "get" ]; then
  echo '{"status":"running"}'
elif [ "$1" = "machine" ] && [ "$2" = "exec" ]; then
  if [ -n "$BOXD_STUB_FAIL" ]; then
    echo '{"output":"kaboom","exit_code":3}'
  else
    echo '{"output":"stub-out","exit_code":0}'
  fi
elif [ "$1" = "machine" ] && [ "$2" = "cp" ] && [ "$3" = "-" ]; then
  cat > /dev/null
  echo "uploaded"
elif [ "$1" = "machine" ] && [ "$2" = "cp" ]; then
  printf 'stub-bytes'
elif [ "$1" = "machine" ] && [ "$2" = "remove" ]; then
  echo "{\"name\":\"$3\",\"status\":\"destroyed\"}"
else
  echo "stub: unknown command $*" >&2
  exit 1
fi
`

func stubCLI(t *testing.T) (*CLI, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "boxd")
	if err := os.WriteFile(bin, []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "argv.log")
	t.Setenv("BOXD_STUB_LOG", log)
	return NewCLI(Options{Binary: bin, VCPU: 2, Memory: "8G", DeleteAfter: "2h"}), log
}

func logged(t *testing.T, log string) string {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestCLICreateShape(t *testing.T) {
	cli, log := stubCLI(t)
	sb, err := cli.Create(context.Background(), "job-1", map[string]string{"job": "Job 1!"})
	if err != nil {
		t.Fatal(err)
	}
	if sb.Name != "job-1" || sb.WorkDir != GuestWorkDir {
		t.Fatalf("sandbox = %+v", sb)
	}
	argv := logged(t, log)
	for _, want := range []string{
		"machine new job-1",
		"--vcpu 2", "--memory 8G", "--delete-after 2h",
		"--label job=job-1", "--json",
		"machine get job-1 --json",
		"machine exec job-1",
		"mkdir -p /home/boxd/job",
	} {
		if !strings.Contains(argv, want) {
			t.Fatalf("argv log lacks %q:\n%s", want, argv)
		}
	}
}

func TestCLIExecMergesEnvAndTimeout(t *testing.T) {
	cli, log := stubCLI(t)
	cli.opts.ExtraEnv = map[string]string{"A": "1", "B": "base"}
	sb := &Sandbox{Name: "m", WorkDir: GuestWorkDir}
	out, err := cli.Exec(context.Background(), sb, "echo hi", map[string]string{"B": "over", "C": "3"}, 45*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out != "stub-out" {
		t.Fatalf("output = %q", out)
	}
	argv := logged(t, log)
	for _, want := range []string{"-e A=1", "-e B=over", "-e C=3", "--timeout 45", "--json -- echo hi"} {
		if !strings.Contains(argv, want) {
			t.Fatalf("argv log lacks %q:\n%s", want, argv)
		}
	}
	if strings.Contains(argv, "B=base") {
		t.Fatalf("per-call env did not override ExtraEnv:\n%s", argv)
	}
}

func TestCLIExecNonZeroExitIsError(t *testing.T) {
	cli, _ := stubCLI(t)
	t.Setenv("BOXD_STUB_FAIL", "1")
	_, err := cli.Exec(context.Background(), &Sandbox{Name: "m"}, "false", nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "exit 3") || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("error = %v, want exit-3 with output", err)
	}
}

func TestCLICopyAndDestroy(t *testing.T) {
	cli, log := stubCLI(t)
	ctx := context.Background()
	sb := &Sandbox{Name: "m", WorkDir: GuestWorkDir}
	if err := cli.WriteFile(ctx, sb, "/home/boxd/job/a.txt", []byte("hello"), ""); err != nil {
		t.Fatal(err)
	}
	got, err := cli.ReadFile(ctx, sb, "/home/boxd/job/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "stub-bytes" {
		t.Fatalf("read = %q", got)
	}
	if err := cli.Destroy(ctx, sb); err != nil {
		t.Fatal(err)
	}
	argv := logged(t, log)
	for _, want := range []string{
		"machine cp - m:/home/boxd/job/a.txt",
		"machine cp m:/home/boxd/job/a.txt -",
		"machine remove m --confirm",
	} {
		if !strings.Contains(argv, want) {
			t.Fatalf("argv log lacks %q:\n%s", want, argv)
		}
	}
}
