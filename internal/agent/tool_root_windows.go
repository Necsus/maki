//go:build windows

package agent

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winFileShareAll   = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	winDirAccess      = windows.FILE_LIST_DIRECTORY | windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
	winAttrAccess     = windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
	winReadAccess     = windows.FILE_READ_DATA | windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
	winDirOptions     = windows.FILE_DIRECTORY_FILE | windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT
	winRegularOptions = windows.FILE_NON_DIRECTORY_FILE | windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT
	winMetaOptions    = windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT
)

type winFileID struct {
	volume     uint32
	indexHigh  uint32
	indexLow   uint32
	attrs      uint32
	nlink      uint32
	sizeHigh   uint32
	sizeLow    uint32
	writeTime  windows.Filetime
	changeTime int64
}

func (id winFileID) size() int64 {
	return int64(uint64(id.sizeHigh)<<32 | uint64(id.sizeLow))
}

type winFileBasicInfo struct {
	creationTime   int64
	lastAccessTime int64
	lastWriteTime  int64
	changeTime     int64
	fileAttributes uint32
	_              uint32
}

type readRoot struct {
	winFileID
	path     string
	external bool
}

func captureReadRoot() (readRoot, error) {
	var root readRoot
	dir, err := os.Getwd()
	if err != nil {
		return root, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return root, err
	}
	norm, abs, ok := normalizeWindowsToolPath(resolved)
	if !ok || !abs {
		return root, errReadDenied
	}
	root.path = norm
	h, err := openAbsoluteDirectory(context.Background(), root.path)
	if err != nil {
		return root, err
	}
	defer windows.CloseHandle(h)
	root.winFileID, err = winStat(h)
	if err != nil {
		return root, err
	}
	if root.attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || root.attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return root, errReadDenied
	}
	return root, nil
}

func captureExternalRoot(ctx context.Context, path string) (readRoot, error) {
	norm, abs, ok := normalizeWindowsToolPath(path)
	if !ok || !abs {
		return readRoot{}, errReadDenied
	}
	root := readRoot{path: norm, external: true}
	h, err := openAbsoluteDirectory(ctx, norm)
	if err != nil {
		return root, err
	}
	defer windows.CloseHandle(h)
	root.winFileID, err = winStat(h)
	return root, err
}

func openAbsoluteDirectory(ctx context.Context, normalized string) (windows.Handle, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(normalized) < 3 || !isASCIILetter(normalized[0]) || normalized[1] != ':' || normalized[2] != '/' {
		return 0, errReadDenied
	}
	ntDrive := `\??\` + strings.ToUpper(normalized[:1]) + `:\`
	h, err := openNTPath(0, ntDrive, winDirAccess, winDirOptions)
	if err != nil {
		return 0, errReadDenied
	}
	info, err := winStat(h)
	if err != nil || info.attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		windows.CloseHandle(h)
		return 0, errReadDenied
	}
	if len(normalized) > 3 {
		for part := range strings.SplitSeq(normalized[3:], "/") {
			if err := ctx.Err(); err != nil {
				windows.CloseHandle(h)
				return 0, err
			}
			next, _, err := openDirNoFollow(h, part)
			windows.CloseHandle(h)
			if err != nil {
				return 0, errReadDenied
			}
			h = next
		}
	}
	return h, nil
}

func (root readRoot) resultPath(relative string) string {
	if root.external {
		return strings.TrimSuffix(root.path, "/") + "/" + relative
	}
	return relative
}

func (root readRoot) open(ctx context.Context) (windows.Handle, winFileID, error) {
	var current winFileID
	if err := ctx.Err(); err != nil {
		return 0, current, err
	}
	h, err := openAbsoluteDirectory(ctx, root.path)
	if err != nil {
		if ctx.Err() != nil {
			return 0, current, ctx.Err()
		}
		return 0, current, errReadDenied
	}
	current, err = winStat(h)
	if err != nil || current.volume != root.volume || current.indexHigh != root.indexHigh || current.indexLow != root.indexLow {
		windows.CloseHandle(h)
		return 0, current, errReadChanged
	}
	return h, current, nil
}

func openNTPath(parent windows.Handle, name string, access, options uint32) (windows.Handle, error) {
	ntName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	oa := windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: parent,
		ObjectName:    ntName,
		Attributes:    windows.OBJ_CASE_INSENSITIVE,
	}
	var h windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	status := windows.NtCreateFile(
		&h,
		access,
		&oa,
		&iosb,
		nil,
		windows.FILE_ATTRIBUTE_NORMAL,
		winFileShareAll,
		windows.FILE_OPEN,
		options,
		0,
		0,
	)
	if status != nil {
		return 0, status
	}
	return h, nil
}

func openDirNoFollow(parent windows.Handle, name string) (windows.Handle, winFileID, error) {
	var info winFileID
	h, err := openNTPath(parent, name, winDirAccess, winDirOptions)
	if err != nil {
		return 0, info, err
	}
	info, err = winStat(h)
	if err != nil || info.attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		windows.CloseHandle(h)
		return 0, info, errReadDenied
	}
	return h, info, nil
}

func openFileNoFollow(parent windows.Handle, name string) (windows.Handle, error) {
	h, err := openNTPath(parent, name, winReadAccess, winRegularOptions)
	if err != nil {
		return 0, err
	}
	if fileType, err := windows.GetFileType(h); err != nil || fileType != windows.FILE_TYPE_DISK {
		windows.CloseHandle(h)
		return 0, errReadDenied
	}
	return h, nil
}

func statNoFollow(parent windows.Handle, name string) (winFileID, error) {
	var info winFileID
	h, err := openNTPath(parent, name, winAttrAccess, winMetaOptions)
	if err != nil {
		return info, err
	}
	defer windows.CloseHandle(h)
	return winStat(h)
}

func winStat(h windows.Handle) (winFileID, error) {
	var byHandle windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &byHandle); err != nil {
		return winFileID{}, err
	}
	var basic winFileBasicInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return winFileID{}, err
	}
	return winFileID{
		volume:     byHandle.VolumeSerialNumber,
		indexHigh:  byHandle.FileIndexHigh,
		indexLow:   byHandle.FileIndexLow,
		attrs:      byHandle.FileAttributes,
		nlink:      byHandle.NumberOfLinks,
		sizeHigh:   byHandle.FileSizeHigh,
		sizeLow:    byHandle.FileSizeLow,
		writeTime:  byHandle.LastWriteTime,
		changeTime: basic.changeTime,
	}, nil
}

func isWinNotFound(err error) bool {
	status, ok := err.(windows.NTStatus)
	return ok && (status == windows.STATUS_OBJECT_NAME_NOT_FOUND || status == windows.STATUS_OBJECT_PATH_NOT_FOUND)
}

// GetFileInformationByHandleEx(FileIdBothDirectoryInfo) exige un tampon aligné sur 8 octets.
func allocDirBuf() []byte {
	raw := make([]uint64, (32<<10)/8)
	return unsafe.Slice((*byte)(unsafe.Pointer(&raw[0])), len(raw)*8)
}

func readDirBatch(h windows.Handle, restart bool, buf []byte) ([]string, bool, error) {
	var class uint32 = windows.FileIdBothDirectoryInfo
	if restart {
		class = windows.FileIdBothDirectoryRestartInfo
	}
	err := windows.GetFileInformationByHandleEx(h, class, &buf[0], uint32(len(buf)))
	if err != nil {
		if err == windows.ERROR_NO_MORE_FILES {
			return nil, true, nil
		}
		return nil, false, err
	}
	var names []string
	offset := 0
	for {
		entry := buf[offset:]
		if len(entry) < 104 {
			return nil, false, errReadIgnoreRules
		}
		next := binary.LittleEndian.Uint32(entry[0:4])
		nameLen := int(binary.LittleEndian.Uint32(entry[60:64]))
		if nameLen < 0 || nameLen%2 != 0 || 104+nameLen > len(entry) {
			return nil, false, errReadIgnoreRules
		}
		u16 := make([]uint16, nameLen/2)
		for i := range u16 {
			u16[i] = binary.LittleEndian.Uint16(entry[104+i*2 : 106+i*2])
		}
		name := string(utf16.Decode(u16))
		if name != "." && name != ".." {
			names = append(names, name)
		}
		if next == 0 {
			break
		}
		offset += int(next)
	}
	return names, false, nil
}
