package gtkui

import (
	"reflect"
	"slices"
	"testing"
)

func TestTreeRoots(t *testing.T) {
	cases := []struct {
		fsRoot, home string
		want         []string
	}{
		{"", "/home/me", []string{"/home/me", "/"}},
		{"", "/", []string{"/"}},
		{"", "", []string{"/"}},
		{"sftp://me@nas", "/home/me", []string{"/"}},
	}
	for _, c := range cases {
		if got := treeRoots(c.fsRoot, c.home); !reflect.DeepEqual(got, c.want) {
			t.Errorf("treeRoots(%q, %q) = %v, want %v", c.fsRoot, c.home, got, c.want)
		}
	}
}

func TestTreeRootLabel(t *testing.T) {
	cases := []struct{ fsRoot, p, name, icon string }{
		{"", "/home/me", "Home", "user-home"},
		{"", "/", "/", "drive-harddisk"},
		{"sftp://me@nas", "/", "sftp://me@nas", "folder-remote"},
	}
	for _, c := range cases {
		name, icon := treeRootLabel(c.fsRoot, "/home/me", c.p)
		if name != c.name || icon != c.icon {
			t.Errorf("treeRootLabel(%q, %q) = %q, %q", c.fsRoot, c.p, name, icon)
		}
	}
}

func TestRevealChain(t *testing.T) {
	roots := []string{"/home/me", "/"}
	cases := []struct {
		target string
		root   int
		chain  []string
	}{
		{"/home/me/Pictures/2024", 0, []string{"/home/me", "/home/me/Pictures", "/home/me/Pictures/2024"}},
		{"/home/me", 0, []string{"/home/me"}},
		{"/home/meg", 1, []string{"/", "/home", "/home/meg"}},
		{"/home", 1, []string{"/", "/home"}},
		{"/", 1, []string{"/"}},
	}
	for _, c := range cases {
		root, chain := revealChain(roots, c.target)
		if root != c.root || !reflect.DeepEqual(chain, c.chain) {
			t.Errorf("revealChain(%s) = %d %v, want %d %v", c.target, root, chain, c.root, c.chain)
		}
	}
	if root, chain := revealChain([]string{"/home/me"}, "/etc"); root != -1 || chain != nil {
		t.Errorf("outside every root: %d %v", root, chain)
	}
}

func TestSpliceOps(t *testing.T) {
	cases := [][2][]string{
		{nil, nil},
		{nil, {"/a", "/b"}},
		{{"/a", "/b"}, nil},
		{{"/a", "/b", "/c"}, {"/a", "/b", "/c"}},
		{{"/a", "/c"}, {"/a", "/b", "/c"}},
		{{"/a", "/b", "/c"}, {"/a", "/c"}},
		{{"/a", "/b", "/c"}, {"/a", "/c", "/d"}},
		{{"/b", "/c"}, {"/a", "/b"}},
		{{"/a", "/b", "/c"}, {"/c", "/a", "/b"}},
		{{"/x", "/y"}, {"/a", "/b", "/c"}},
	}
	for _, c := range cases {
		old, want := c[0], c[1]
		work := slices.Clone(old)
		ops := spliceOps(old, want)
		for _, op := range ops {
			work = slices.Delete(work, int(op.pos), int(op.pos+op.remove))
			work = slices.Insert(work, int(op.pos), op.add...)
		}
		if !slices.Equal(work, want) {
			t.Errorf("spliceOps(%v, %v) gave %v via %+v", old, want, work, ops)
		}
		if slices.Equal(old, want) && len(ops) != 0 {
			t.Errorf("unchanged list produced ops %+v", ops)
		}
	}
	// A Folder added in the middle must not disturb its neighbours' rows.
	ops := spliceOps([]string{"/a", "/c"}, []string{"/a", "/b", "/c"})
	if len(ops) != 1 || ops[0].pos != 1 || ops[0].remove != 0 {
		t.Errorf("insert in the middle: %+v", ops)
	}
}
