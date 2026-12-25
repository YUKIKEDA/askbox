package investigation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (s Source) gitCommand(ctx context.Context, args ...string) *exec.Cmd {
	dir := ".git"
	if _, err := os.Lstat(filepath.Join(s.Directory, dir)); os.IsNotExist(err) {
		dir = "."
	}
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + dir}, args...)...)
	cmd.Dir = s.Directory
	for _, pair := range os.Environ() {
		upper := strings.ToUpper(pair)
		if !strings.HasPrefix(upper, "GIT_") && !strings.HasPrefix(upper, "ASKBOX_") {
			cmd.Env = append(cmd.Env, pair)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1")
	return cmd
}
func (s Source) gitRead(ctx context.Context, args ...string) string {
	if s.Directory == "" {
		return ""
	}
	cmd := s.gitCommand(ctx, args...)
	var out limitedOutput
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return ""
	}
	return strings.TrimSpace(out.String())
}
func (s Source) head(ctx context.Context) string {
	ref := s.Revision
	if ref == "" {
		ref = "HEAD"
		if s.m != nil {
			ref = "refs/askbox/default"
		}
	}
	return s.gitRead(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
}
func (s Source) Reference(ctx context.Context) string {
	if s.Folder {
		return ""
	}
	return s.head(ctx)
}
func (s Source) history(parent context.Context, report *Report, terms []string) {
	if report.SHA == "" || len(terms) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	for _, hit := range report.Hits[:min(3, len(report.Hits))] {
		line := strconv.Itoa(hit.Line)
		blame := s.gitRead(ctx, "blame", "--porcelain", "-L", line+","+line, report.SHA, "--", hit.Path)
		if len(blame) < 40 {
			continue
		}
		hash, _, _ := strings.Cut(blame, " ")
		summary := s.gitRead(ctx, "show", "-s", "--format=%cs %s", hash)
		report.History = append(report.History, fmt.Sprintf("%s:%d → %.12s %s", hit.Path, hit.Line, hash, summary))
	}
	args := []string{"log", "--no-ext-diff", "--format=%h %cs %s", "-n", "5", "-i", "--fixed-strings"}
	for _, term := range terms {
		args = append(args, "--grep="+term)
	}
	if log := s.gitRead(ctx, append(args, report.SHA, "--")...); log != "" {
		report.History = append(report.History, log)
	}
	latest := "HEAD"
	if s.m != nil {
		latest = "refs/askbox/default"
	}
	if diff := s.gitRead(ctx, append(args, report.SHA+".."+latest, "--")...); diff != "" {
		report.History = append(report.History, "指定版に含まれない変更\n"+diff)
	}
}
func (s Source) folder(ctx context.Context, terms []string) Report {
	report := Report{Name: s.Name, Hits: []Hit{}}
	if s.Directory == "" || len(terms) == 0 {
		return report
	}
	remaining := int64(16 << 20)
	count := 0
	err := filepath.WalkDir(s.Directory, func(path string, entry fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") && path != s.Directory {
				return filepath.SkipDir
			}
			return nil
		}
		count++
		if count > 2000 || remaining <= 0 || len(report.Hits) >= 10 {
			return filepath.SkipAll
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".md", ".txt", ".csv", ".log":
		default:
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(f, min(remaining, 1<<20)))
		_ = f.Close()
		if err != nil {
			return err
		}
		remaining -= int64(len(raw))
		rel, err := filepath.Rel(s.Directory, path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			for _, term := range terms {
				if strings.Contains(strings.ToLower(line), strings.ToLower(term)) {
					snippet := []rune(line)
					report.Hits = append(report.Hits, Hit{rel, i + 1, string(snippet[:min(len(snippet), 300)])})
					break
				}
			}
			if len(report.Hits) >= 10 {
				return filepath.SkipAll
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, filepath.SkipAll) {
		report.Error = "共有資料の読み取りに失敗しました"
	}
	return report
}

var commitID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func (s Source) Impact(ctx context.Context, old, current string, paths []string) string {
	const unavailable = "根拠の版を比較できません"
	if s.Directory == "" || !commitID.MatchString(old) || !commitID.MatchString(current) || len(paths) == 0 {
		return unavailable
	}
	args := []string{"--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv", "--quiet", old, current, "--"}
	err := s.gitCommand(ctx, append(args, paths...)...).Run()
	if err == nil {
		return "参照ファイルに変更なし。関連機能への影響を確認してください"
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "根拠ファイルに変更があります"
	}
	return unavailable
}
