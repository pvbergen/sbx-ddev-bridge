package main

import (
	"reflect"
	"testing"
)

func TestPhpArgv(t *testing.T) {
	root := "/home/u/ws/proj"
	cases := []struct {
		cwd  string
		args []string
		want []string
	}{
		// git hook: `exec vendor/bin/grumphp git:pre-commit` via the shebang
		{root, []string{"vendor/bin/grumphp", "git:pre-commit", "--skip-success-output"},
			[]string{"exec", "--dir", "/var/www/html", "php", "vendor/bin/grumphp", "git:pre-commit", "--skip-success-output"}},
		{root + "/web/modules", []string{"-l", root + "/web/index.php"},
			[]string{"exec", "--dir", "/var/www/html/web/modules", "php", "-l", "/var/www/html/web/index.php"}},
		{root, []string{"vendor/bin/phpstan", "--configuration=" + root + "/phpstan.neon"},
			[]string{"exec", "--dir", "/var/www/html", "php", "vendor/bin/phpstan", "--configuration=/var/www/html/phpstan.neon"}},
		// outside the project or a sibling with the same prefix: unchanged
		{root, []string{"/tmp/x.php", root + "-other/x.php"},
			[]string{"exec", "--dir", "/var/www/html", "php", "/tmp/x.php", root + "-other/x.php"}},
	}
	for _, c := range cases {
		got, err := phpArgv(root, c.cwd, c.args)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("phpArgv(%q, %q) = %q, %v; want %q", c.cwd, c.args, got, err, c.want)
		}
	}
}

func TestPhpArgvRefuses(t *testing.T) {
	if _, err := phpArgv("/p", "/p", nil); err == nil {
		t.Error("php without arguments reads stdin; must fail")
	}
	if _, err := phpArgv("/p", "/elsewhere", []string{"x.php"}); err == nil {
		t.Error("cwd outside the project must fail")
	}
}
