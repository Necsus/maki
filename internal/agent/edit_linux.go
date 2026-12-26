//go:build linux && !android

package agent

import "golang.org/x/sys/unix"

func renameNoReplace(dir int, from, to string) error {
	return unix.Renameat2(dir, from, dir, to, unix.RENAME_NOREPLACE)
}

func plainEditFile(fd int, file unix.Stat_t) bool {
	var volume unix.Statfs_t
	if file.Mode&(unix.S_ISUID|unix.S_ISGID|unix.S_ISVTX) != 0 || unix.Fstatfs(fd, &volume) != nil {
		return false
	}
	// Limiter l’écriture aux volumes locaux pour lesquels on contrôle les
	// drapeaux et sur lesquels un échec de renommage ne masque pas un succès distant.
	switch uint32(volume.Type) {
	case unix.EXT4_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC, unix.TMPFS_MAGIC:
	default:
		return false
	}
	size, err := unix.Flistxattr(fd, nil) // Inclut system.posix_acl_access.
	if err != nil || size != 0 {
		return false
	}
	const extents = 0x00080000 // FS_EXTENT_FL est un détail de stockage, pas un attribut utilisateur.
	flags, err := unix.IoctlGetInt(fd, unix.FS_IOC_GETFLAGS)
	return err == nil && flags&^extents == 0
}
