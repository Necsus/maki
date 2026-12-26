//go:build darwin && !ios

package agent

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func renameNoReplace(dir int, from, to string) error {
	return unix.RenameatxNp(dir, from, dir, to, unix.RENAME_EXCL)
}

func plainEditFile(fd int, file unix.Stat_t) bool {
	var volume unix.Statfs_t
	if file.Mode&(unix.S_ISUID|unix.S_ISGID|unix.S_ISVTX) != 0 || file.Flags != 0 ||
		unix.Fstatfs(fd, &volume) != nil || volume.Flags&unix.MNT_LOCAL == 0 || unix.ByteSliceToString(volume.Fstypename[:]) != "apfs" {
		return false
	}
	// Flistxattr sépare les noms par NUL. Seule la provenance gérée par
	// macOS est admise ; une liste trop longue ou illisible reste bloquante.
	var names [len(darwinProvenance) + 1]byte
	n, err := unix.Flistxattr(fd, names[:])
	return err == nil && n <= len(names) && allowedDarwinAttributes(string(names[:n])) && editDarwinNoACL(fd)
}

const darwinProvenance = "com.apple.provenance\x00"

func allowedDarwinAttributes(names string) bool {
	return names == "" || names == darwinProvenance
}

func editDarwinNoACL(fd int) bool {
	// Les ACL ne figurent pas dans listxattr. Demander le masque des attributs
	// retournés par APFS, sur le descripteur déjà validé et sans cgo.
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_EXTENDED_SECURITY,
	}
	var result [8]uint32 // Taille, cinq bitmaps, puis référence à l’ACL si présente.
	_, _, errno := syscall.Syscall6(unix.SYS_FGETATTRLIST, uintptr(fd), uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&result)), unsafe.Sizeof(result), unix.FSOPT_REPORT_FULLSIZE, 0)
	return errno == 0 && (result[0] == 24 || result[0] == uint32(unsafe.Sizeof(result))) &&
		result[1] == unix.ATTR_CMN_RETURNED_ATTRS && result[7] == 0
}
