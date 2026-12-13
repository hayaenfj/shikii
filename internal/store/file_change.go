package store

import (
	"os"
	"reflect"
	"syscall"
)

// fileChange returns the file's inode number and the time its status last changed. The system sets that time on every write,
// rename, and change of mode or owner, and no call sets it back, unlike the modification time. ok is false when it is not known.
// The field is named Ctimespec on macOS and Ctim on Linux, with integers of the platform's width: it is read by name, so one file
// serves both (the readers of this package's sources take every file as one build).
func fileChange(info os.FileInfo) (inode uint64, changed int64, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	v := reflect.ValueOf(st).Elem()
	ts := v.FieldByName("Ctimespec")
	if !ts.IsValid() {
		ts = v.FieldByName("Ctim")
	}
	ino := v.FieldByName("Ino")
	if !ts.IsValid() || !ino.IsValid() || !ino.CanUint() {
		return 0, 0, false
	}
	sec, nsec := ts.FieldByName("Sec"), ts.FieldByName("Nsec")
	if !sec.IsValid() || !nsec.IsValid() || !sec.CanInt() || !nsec.CanInt() {
		return 0, 0, false
	}
	return ino.Uint(), sec.Int()*1e9 + nsec.Int(), true
}
