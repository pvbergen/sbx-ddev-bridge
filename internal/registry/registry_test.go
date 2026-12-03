package registry

import (
	"os"
	"path/filepath"
	"testing"
)

func project(t *testing.T) string {
	t.Helper()
	t.Setenv("DDEV_BRIDGE_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".ddev"), 0o755)
	os.WriteFile(filepath.Join(dir, ".ddev", "config.yaml"), []byte("name: p\n"), 0o644)
	return dir
}

func TestRegisterWritesToken(t *testing.T) {
	dir := project(t)
	reg, _ := Load()
	p, err := reg.Register(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, TokenFile))
	if err != nil || len(b) != 65 {
		t.Fatalf("token %q, %v", b, err)
	}
	if got, ok := reg.Lookup(string(b[:64])); !ok || got.Root != p.Root {
		t.Fatal("token does not resolve to the project")
	}
}

// The sandbox controls the project tree: a token or .ddev-bridge/ symlinked
// out of it must not redirect the token write to a host file.
func TestRegisterRefusesTokenSymlinkOut(t *testing.T) {
	for _, link := range []string{Dir, TokenFile} {
		t.Run(link, func(t *testing.T) {
			dir := project(t)
			outside := filepath.Join(t.TempDir(), "victim")
			os.WriteFile(outside, []byte("keep\n"), 0o644)
			target := outside
			if link == Dir {
				target = filepath.Dir(outside)
			}
			os.MkdirAll(filepath.Dir(filepath.Join(dir, link)), 0o755)
			if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
				t.Fatal(err)
			}
			reg, _ := Load()
			if _, err := reg.Register(dir); err == nil {
				t.Fatal("register through a symlink out of the project must fail")
			}
			if b, _ := os.ReadFile(outside); string(b) != "keep\n" {
				t.Fatalf("host file changed: %q", b)
			}
			if entries, _ := os.ReadDir(filepath.Dir(outside)); len(entries) != 1 {
				t.Fatalf("wrote next to the host file: %v", entries)
			}
			if len(reg.Projects) != 0 {
				t.Fatal("project registered despite the failed token write")
			}
		})
	}
}

func TestPruneDropsOnlyGoneRoots(t *testing.T) {
	kept := project(t)
	moved := t.TempDir()
	os.MkdirAll(filepath.Join(moved, ".ddev"), 0o755)
	os.WriteFile(filepath.Join(moved, ".ddev", "config.yaml"), []byte("name: m\n"), 0o644)
	reg, _ := Load()
	for _, dir := range []string{kept, moved} {
		if _, err := reg.Register(dir); err != nil {
			t.Fatal(err)
		}
	}
	os.RemoveAll(moved)

	gone, err := reg.Prune()
	if err != nil || len(gone) != 1 || gone[0].Name != "m" {
		t.Fatalf("gone=%+v err=%v", gone, err)
	}
	again, _ := Load()
	if len(again.Projects) != 1 || again.Projects[0].Name != "p" {
		t.Fatalf("registry after prune: %+v", again.Projects)
	}
	if gone, _ := again.Prune(); gone != nil {
		t.Fatalf("second prune removed %+v", gone)
	}
}

func TestNamesFollowDdevOverrides(t *testing.T) {
	dir := project(t)
	ddev := filepath.Join(dir, ".ddev")
	if n, r := Names(dir); n != "p" || r != "p" {
		t.Fatalf("plain: %q %q", n, r)
	}
	// Lexical order, the last name wins; files without a name don't count.
	os.WriteFile(filepath.Join(ddev, "config.local.yaml"), []byte("name: 'p-wt'\n"), 0o644)
	os.WriteFile(filepath.Join(ddev, "config.a.yaml"), []byte("name: p-a\n"), 0o644)
	os.WriteFile(filepath.Join(ddev, "config.z.yaml"), []byte("php_version: \"8.3\"\n"), 0o644)
	if n, r := Names(dir); n != "p-wt" || r != "p" {
		t.Fatalf("overrides: %q %q", n, r)
	}
	// An override symlinked out of the project is not read.
	outside := filepath.Join(t.TempDir(), "x.yaml")
	os.WriteFile(outside, []byte("name: host-file\n"), 0o644)
	os.Symlink(outside, filepath.Join(ddev, "config.zz.yaml"))
	if n, _ := Names(dir); n != "p-wt" {
		t.Fatalf("symlink out: %q", n)
	}
	if _, n, err := ValidateRoot(dir); err != nil || n != "p-wt" {
		t.Fatalf("ValidateRoot: %q %v", n, err)
	}
}

func TestApproveRefreshesName(t *testing.T) {
	dir := project(t)
	reg, _ := Load()
	reg.Register(dir)
	os.WriteFile(filepath.Join(dir, ".ddev", "config.local.yaml"), []byte("name: p-wt\n"), 0o644)
	if p, _, err := reg.Approve(dir); err != nil || p.Name != "p-wt" {
		t.Fatalf("approve: %+v %v", p, err)
	}
}
