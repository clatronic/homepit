package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnreadSettingsAreKept(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "cockpitfenster.json")
	if err := loadOptions(dir).save(dir); err != nil { // there was none
		t.Fatal(err)
	}
	os.Remove(name)
	os.Mkdir(name, 0o755) // cannot be read, like a locked file
	o := loadOptions(dir)
	if err := o.save(dir); err == nil || !o.unread {
		t.Error("overwritten")
	}
	os.Remove(name)
	o = options{Head: 2}
	if o.save(dir) != nil || loadOptions(dir).Head != 2 {
		t.Error("the way of following the head is lost")
	}
}
