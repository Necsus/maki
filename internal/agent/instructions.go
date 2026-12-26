package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	instructionName = "AGENTS.md"
	// Deux emplacements fixes, donc au plus 64 Kio de consignes au total.
	maxInstructionBytes = 32 << 10
)

// InstructionFiles est l’instantané de la session. Les états restent locaux.
type InstructionFiles struct {
	Global, Local InstructionFile
}

type InstructionFile struct {
	Text, Status string
}

func (f InstructionFiles) Active() bool {
	return f.Global.Text != "" || f.Local.Text != ""
}

func (f InstructionFiles) prefix() string {
	prefix := SystemInstructions
	if f.Global.Text != "" {
		prefix += "\n\nGlobal instructions:\n" + f.Global.Text
	}
	if f.Local.Text != "" {
		prefix += "\n\nProject instructions:\n" + f.Local.Text
	}
	return prefix
}

// LoadInstructionFiles ne parcourt ni les parents, ni les références du texte.
func LoadInstructionFiles(ctx context.Context, configDir string) InstructionFiles {
	var files InstructionFiles
	if !filepath.IsAbs(configDir) {
		files.Global.Status = "home directory unavailable"
		files.Local = loadProjectInstructions(ctx)
		return files
	}
	config, err := os.Lstat(configDir)
	switch {
	case os.IsNotExist(err):
		files.Global.Status = "not found"
	case err != nil || !config.IsDir():
		files.Global.Status = "invalid configuration directory"
	default:
		files.Global = loadInstructions(filepath.Join(configDir, instructionName))
		if cwd, err := os.Stat("."); err == nil && os.SameFile(cwd, config) {
			files.Local.Status = "same source as global"
			return files
		}
	}
	files.Local = loadProjectInstructions(ctx)
	return files
}

func loadProjectInstructions(ctx context.Context) InstructionFile {
	const unchecked = "cannot verify .agentignore"
	if _, err := os.Lstat(instructionName); os.IsNotExist(err) {
		return InstructionFile{Status: "not found"}
	}
	data, stamp, err := readInstructionText(readIgnoreName, maxIgnoreFile)
	if err != nil {
		return InstructionFile{Status: unchecked}
	}
	rules, err := parseReadIgnore(ctx, data, 0, nil)
	if err != nil {
		return InstructionFile{Status: unchecked}
	}
	work := maxIgnoreWork
	ignored, err := ignoredReadPath(ctx, rules, instructionName, instructionName, false, &work)
	if err != nil {
		return InstructionFile{Status: unchecked}
	}
	if ignored {
		return InstructionFile{Status: "excluded by .agentignore"}
	}
	if len(rules) > 0 {
		dir, err := os.Open(".")
		if err != nil {
			return InstructionFile{Status: unchecked}
		}
		defer dir.Close()
		budget := maxIgnoreNameLookups
		if checkExactName(ctx, dir, instructionName, &budget) != nil {
			return InstructionFile{Status: unchecked}
		}
	}
	local := loadInstructions(instructionName)
	if !unchangedInstructionFile(readIgnoreName, stamp) {
		return InstructionFile{Status: unchecked}
	}
	return local
}

func loadInstructions(path string) InstructionFile {
	text, info, err := readInstructionText(path, maxInstructionBytes)
	switch {
	case err != nil:
		return InstructionFile{Status: err.Error()}
	case info == nil:
		return InstructionFile{Status: "not found"}
	case strings.TrimSpace(text) == "":
		return InstructionFile{Status: "empty"}
	default:
		return InstructionFile{Status: "active", Text: text}
	}
}

// Une absence est normale. Toute autre erreur exclut le fichier entier, sans
// recopier le chemin système ni des octets partiels dans les diagnostics.
func readInstructionText(path string, limit int64) (string, os.FileInfo, error) {
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		return "", nil, nil
	case err != nil:
		return "", nil, errors.New("cannot inspect file")
	case !info.Mode().IsRegular():
		return "", nil, errors.New("link or non-regular file")
	case info.Size() > limit:
		return "", nil, errors.New("file too large")
	}
	file, err := openInstructionFile(path)
	if err != nil {
		return "", nil, errors.New("cannot open file or multiple links")
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return "", nil, errors.New("file changed")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) != info.Size() || !unchangedInstructionFile(path, info) {
		return "", nil, errors.New("read failed or file changed")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", nil, errors.New("not UTF-8 text")
	}
	return strings.TrimPrefix(string(data), "\ufeff"), info, nil
}

func unchangedInstructionFile(path string, before os.FileInfo) bool {
	after, err := os.Lstat(path)
	if before == nil {
		return os.IsNotExist(err)
	}
	return err == nil && after.Mode().IsRegular() && os.SameFile(before, after) &&
		before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}
