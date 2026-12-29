package main

import (
	"testing"

	"fetchhost/build/signkit"
	"fetchhost/pkgs"
)

func TestKeygen(t *testing.T) {
	path := pkgman.Path_filepath_Join(t.TempDir(), "key")
	var out pkgman.Strings_Builder
	if err := run([]string{path}, &out); err != nil {
		t.Fatal(err)
	}
	info, err := pkgman.OS_Lstat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	saved, _ := pkgman.OS_ReadFile(path)
	priv, err := signkit.ParseKey(string(saved))
	if err != nil {
		t.Fatal(err)
	}
	// Only the public key is printed, and it is the saved key's.
	pub := pkgman.Strings_TrimSpace(out.String())
	if _, err := signkit.Sign(priv, []byte("x"), []string{pub}); err != nil {
		t.Error(err)
	}
	if out.String() != pub+"\n" || pkgman.Strings_Contains(out.String(), pkgman.Strings_TrimSpace(string(saved))) {
		t.Error("printed more than the public key")
	}

	out.Reset()
	if err := run([]string{path}, &out); err == nil || out.String() != "" {
		t.Errorf("replaced a key: %v", err)
	}
	if again, _ := pkgman.OS_ReadFile(path); string(again) != string(saved) {
		t.Error("the key changed")
	}
}

func TestKeygenRefuses(t *testing.T) {
	repo := t.TempDir()
	deep := pkgman.Path_filepath_Join(repo, "a", "b")
	pkgman.OS_MkdirAll(deep, 0o755)
	pkgman.OS_Mkdir(pkgman.Path_filepath_Join(repo, ".git"), 0o755)
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
	outside := t.TempDir()
	pkgman.OS_Symlink(deep, pkgman.Path_filepath_Join(outside, "link"))
	pkgman.OS_Symlink("elsewhere", pkgman.Path_filepath_Join(outside, "dangling"))
	for _, args := range [][]string{
		nil, {"a", "b"}, {"-h"},
		{pkgman.Path_filepath_Join(repo, "key")},
		{pkgman.Path_filepath_Join(deep, "key")},
		{pkgman.Path_filepath_Join(outside, "link", "key")},
		{pkgman.Path_filepath_Join(outside, "none", "key")},
		{pkgman.Path_filepath_Join(outside, "dangling")},
	} {
		var out pkgman.Strings_Builder
		if err := run(args, &out); err == nil || out.String() != "" {
			t.Errorf("%v accepted", args)
		}
	}
	if left, _ := pkgman.OS_ReadDir(deep); len(left) != 0 {
		t.Error("a file was left in the repo")
	}
}

// Some tools leave an empty .git folder in the temp folder. Git does not see
// that as a repo, so it is no reason to refuse.
func TestRepoAbove(t *testing.T) {
	join := pkgman.Path_filepath_Join
	repo := t.TempDir()
	inner := join(repo, "a", "b")
	pkgman.OS_MkdirAll(join(inner, ".git"), 0o755)
	var out pkgman.Strings_Builder
	if err := run([]string{join(inner, "key")}, &out); err != nil {
		t.Errorf("empty .git: %v", err)
	}

	// A repo further up still counts.
	pkgman.OS_MkdirAll(join(repo, ".git", "objects"), 0o755)
	if got := repoAbove(inner); got != repo {
		t.Errorf("repo further up: %q", got)
	}
	// Worktrees and submodules have a .git file, and it may be a link.
	file, link := t.TempDir(), t.TempDir()
	pkgman.OS_WriteFile(join(file, ".git"), nil, 0o644)
	pkgman.OS_Symlink("elsewhere", join(link, ".git"))
	for _, dir := range []string{file, link} {
		if got := repoAbove(dir); got != dir {
			t.Errorf("%s: %q", dir, got)
		}
	}
	// A folder that cannot be read may be a repo.
	if pkgman.OS_Getuid() != 0 {
		shut := t.TempDir()
		pkgman.OS_Mkdir(join(shut, ".git"), 0)
		if got := repoAbove(shut); got != shut {
			t.Errorf("unreadable .git: %q", got)
		}
	}
}
