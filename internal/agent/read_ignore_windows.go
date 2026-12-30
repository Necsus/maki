//go:build windows

package agent

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

type readIgnoreStamp struct {
	dir, file winFileID
	present   bool
}

type readIgnorePolicy struct {
	path       string
	exception  string // Cible explicite ; les exclusions sous ce préfixe restent actives.
	stamps     map[int]readIgnoreStamp
	rules      []readIgnoreRule
	scan, work int
	names      int
	exclusions bool
	exactNames bool
	newLeaf    bool
	directory  bool
	total      *int
}

func newReadIgnorePolicy(path string) readIgnorePolicy {
	return readIgnorePolicy{
		path: path, stamps: make(map[int]readIgnoreStamp),
		scan: maxIgnoreRead, work: maxIgnoreWork, names: maxIgnoreNameLookups,
	}
}

func (p *readIgnorePolicy) collect(ctx context.Context, dir windows.Handle, base int, rest string) error {
	stamp, err := statReadIgnore(dir)
	if err != nil {
		return err
	}
	p.stamps[base] = stamp
	if stamp.present {
		size := stamp.file.size()
		if size < 0 || size > int64(min(maxIgnoreFile, p.scan)) {
			return errReadIgnoreRules
		}
		if p.total != nil {
			if size > int64(*p.total) {
				return errReadBudget
			}
			*p.total -= int(size)
		}
		data, err := readIgnoreData(dir, stamp)
		if err != nil {
			return err
		}
		p.scan -= len(data)
		first := len(p.rules)
		p.rules, err = parseReadIgnore(ctx, data, base, p.rules)
		if err != nil {
			return err
		}
		for _, rule := range p.rules[first:] {
			p.exclusions = p.exclusions || !rule.include
		}
	}
	name, _, more := strings.Cut(rest, "/")
	if p.exclusions {
		prefix := p.path[:base+len(name)]
		ignored, err := ignoredReadPath(ctx, p.rules, prefix, name, more || p.directory, &p.work)
		if err != nil {
			return err
		}
		if ignored && !winSameOrUnder(p.exception, prefix) {
			return errReadIgnored
		}
	}
	if (p.exclusions || p.exactNames) && (!p.newLeaf || more) {
		return checkReadName(ctx, dir, name, &p.names)
	}
	return nil
}

func winSameOrUnder(exception, prefix string) bool {
	if exception == "" {
		return false
	}
	if exception == prefix {
		return true
	}
	return strings.HasPrefix(exception, prefix+"/")
}

func (p *readIgnorePolicy) recheck(_ context.Context, dir windows.Handle, base int, _ string) error {
	previous, ok := p.stamps[base]
	current, err := statReadIgnore(dir)
	if !ok || err != nil || !sameReadFile(previous.dir, current.dir) || previous.present != current.present ||
		previous.present && !sameReadFile(previous.file, current.file) {
		return errReadChanged
	}
	return nil
}

func statReadIgnore(dir windows.Handle) (stamp readIgnoreStamp, err error) {
	stamp.dir, err = winStat(dir)
	if err != nil {
		return stamp, errReadIgnoreRules
	}
	info, err := statNoFollow(dir, readIgnoreName)
	if isWinNotFound(err) {
		return stamp, nil
	}
	if err != nil {
		return stamp, errReadIgnoreRules
	}
	stamp.file = info
	stamp.present = true
	if info.attrs&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) == 0 &&
		info.nlink == 1 && info.volume == stamp.dir.volume {
		return stamp, nil
	}
	return stamp, errReadIgnoreRules
}

func readIgnoreData(dir windows.Handle, stamp readIgnoreStamp) (string, error) {
	h, err := openFileNoFollow(dir, readIgnoreName)
	if err != nil {
		return "", errReadIgnoreRules
	}
	file := os.NewFile(uintptr(h), readIgnoreName)
	defer file.Close()
	current, err := winStat(windows.Handle(file.Fd()))
	if err != nil || !sameReadFile(stamp.file, current) {
		return "", errReadChanged
	}
	expected := stamp.file.size()
	data, err := io.ReadAll(io.LimitReader(file, expected))
	if err != nil {
		return "", errReadIgnoreRules
	}
	current, err = winStat(windows.Handle(file.Fd()))
	if int64(len(data)) != expected || err != nil || !sameReadFile(stamp.file, current) {
		return "", errReadChanged
	}
	return string(data), nil
}

func checkReadName(ctx context.Context, dir windows.Handle, name string, budget *int) error {
	dup, err := openNTPath(dir, "", winDirAccess, winDirOptions)
	if err != nil {
		return errReadIgnoreRules
	}
	defer windows.CloseHandle(dup)
	buf := allocDirBuf()
	restart := true
	for *budget > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, eof, err := readDirBatch(dup, restart, buf)
		restart = false
		if err != nil {
			return errReadIgnoreRules
		}
		if len(names) > *budget {
			names = names[:*budget]
		}
		*budget -= len(names)
		if slices.Contains(names, name) {
			return nil
		}
		if eof {
			break
		}
	}
	return errReadIgnoreRules
}
