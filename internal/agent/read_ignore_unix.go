//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	readIgnoreName       = ".gitignore"
	maxIgnoreNameLookups = 16 << 10
)

type readIgnoreStamp struct {
	dir, file unix.Stat_t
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
	exactNames bool // L’écriture refuse aussi les alias sans règle d’exclusion.
	newLeaf    bool // Une création n’exige pas que le dernier composant existe.
	directory  bool
	total      *int // Budget partagé facultatif, compté avant chaque lecture de règles.
}

func newReadIgnorePolicy(path string) readIgnorePolicy {
	return readIgnorePolicy{
		path: path, stamps: make(map[int]readIgnoreStamp),
		scan: maxIgnoreRead, work: maxIgnoreWork, names: maxIgnoreNameLookups,
	}
}

func (p *readIgnorePolicy) collect(ctx context.Context, dir, base int, rest string) error {
	stamp, err := statReadIgnore(dir)
	if err != nil {
		return err
	}
	p.stamps[base] = stamp
	if stamp.present {
		size := stamp.file.Size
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
		if ignored && p.exception != prefix && !strings.HasPrefix(p.exception, prefix+"/") {
			return errReadIgnored
		}
	}
	if (p.exclusions || p.exactNames) && (!p.newLeaf || more) {
		return checkReadName(ctx, dir, name, &p.names)
	}
	return nil
}

func (p *readIgnorePolicy) recheck(_ context.Context, dir, base int, _ string) error {
	previous, ok := p.stamps[base]
	current, err := statReadIgnore(dir)
	if !ok || err != nil || !sameReadFile(previous.dir, current.dir) || previous.present != current.present ||
		previous.present && !sameReadFile(previous.file, current.file) {
		return errReadChanged
	}
	return nil
}

func statReadIgnore(dir int) (stamp readIgnoreStamp, err error) {
	if unix.Fstat(dir, &stamp.dir) != nil {
		return stamp, errReadIgnoreRules
	}
	switch unix.Fstatat(dir, readIgnoreName, &stamp.file, unix.AT_SYMLINK_NOFOLLOW) {
	case unix.ENOENT:
		return stamp, nil
	case nil:
		stamp.present = true
		if stamp.file.Mode&unix.S_IFMT == unix.S_IFREG && stamp.file.Nlink == 1 && stamp.file.Dev == stamp.dir.Dev {
			return stamp, nil
		}
	}
	return stamp, errReadIgnoreRules
}

func readIgnoreData(dir int, stamp readIgnoreStamp) (string, error) {
	fd, err := unix.Openat(dir, readIgnoreName, readRegularFlags, 0)
	if err != nil {
		return "", errReadIgnoreRules
	}
	file := os.NewFile(uintptr(fd), readIgnoreName)
	defer file.Close()
	var current unix.Stat_t
	if unix.Fstat(fd, &current) != nil || !sameReadFile(stamp.file, current) {
		return "", errReadChanged
	}
	data, err := io.ReadAll(io.LimitReader(file, stamp.file.Size))
	if err != nil {
		return "", errReadIgnoreRules
	}
	if int64(len(data)) != stamp.file.Size || unix.Fstat(fd, &current) != nil || !sameReadFile(stamp.file, current) {
		return "", errReadChanged
	}
	return string(data), nil
}

// Une négation ne doit pas autoriser un alias proposé par le modèle qui désigne
// en réalité une autre entrée (par exemple sur un volume insensible à la casse).
func checkReadName(ctx context.Context, dir int, name string, budget *int) error {
	fd, err := unix.Openat(dir, ".", readDirectoryFlags, 0)
	if err != nil {
		return errReadIgnoreRules
	}
	file := os.NewFile(uintptr(fd), ".")
	defer file.Close()
	for *budget > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, err := file.Readdirnames(min(64, *budget))
		*budget -= len(names)
		if err != nil && err != io.EOF {
			return errReadIgnoreRules
		}
		if slices.Contains(names, name) {
			return nil
		}
		if err == io.EOF || len(names) == 0 {
			break
		}
	}
	return errReadIgnoreRules
}
