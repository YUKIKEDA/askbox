package investigation

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type Source struct {
	Pages int `yaml:"metadata_pages"`
	Pulls int `yaml:"pull_details"`

	Folder          bool   `yaml:"folder"`
	Optional        bool   `yaml:"optional"`
	Repository      string `yaml:"repository"`
	API             string `yaml:"api"`
	Origin          string `yaml:"origin"`
	AllowIssue      bool   `yaml:"allow_issue"`
	CodeMinutes     int    `yaml:"code_minutes"`
	MetadataMinutes int    `yaml:"metadata_minutes"`
	m               *mirror
	Name            string `yaml:"name"`
	Directory       string `yaml:"directory"`
	Revision        string `yaml:"revision"`
}
type Hit struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}
type Report struct {
	History []string `json:"history,omitempty"`
	Name    string   `json:"name"`
	SHA     string   `json:"sha"`
	Hits    []Hit    `json:"hits"`
	Error   string   `json:"error,omitempty"`
}
type limitedOutput struct{ bytes.Buffer }

func (b *limitedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 256*1024 {
		return 0, errors.New("too many matches")
	}
	return b.Buffer.Write(p)
}

var identifier = regexp.MustCompile(`(?i)\b[a-z]{1,12}[-_]?[0-9]{2,10}\b|[一-龯ァ-ヴー]{3,18}|[a-z]{4,24}`)

func Keywords(body string) []string {
	terms := []string{}
	for _, term := range identifier.FindAllString(body, 16) {
		if len(terms) == 5 {
			break
		}
		if !strings.ContainsAny(term, "\r\n\x00") {
			terms = append(terms, term)
		}
	}
	return terms
}

// Search only a committed tree selected by the operator. No checkout or network fetch.
func (s Source) searchGit(ctx context.Context, terms []string) Report {
	report := Report{Name: s.Name, Hits: []Hit{}}
	ref := s.Revision
	if ref == "" {
		ref = "HEAD"
	}
	if s.Directory == "" {
		report.Error = "対象が未設定です"
		return report
	}
	sha, err := s.gitCommand(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}").Output()
	if err != nil {
		report.Error = "指定した版を取得できません"
		return report
	}
	report.SHA = strings.TrimSpace(string(sha))
	if len(terms) == 0 {
		return report
	}
	args := []string{"grep", "--no-color", "--no-textconv", "-I", "-n", "-z", "-i", "-F", "-m", "3"}
	for _, t := range terms {
		args = append(args, "-e", t)
	}
	args = append(args, report.SHA, "--", "*.go", "*.cs", "*.ts", "*.js", "*.py", "*.md", "*.java", "*.sql", "*.vue", "*.svelte", "*.tsx", "*.cpp", "*.hpp", "*.resx")
	cmd := s.gitCommand(ctx, args...)
	var out limitedOutput
	cmd.Stdout = &out
	if err = cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return report
		}
		report.Error = "検索できませんでした。検索語や対象の版を確認してください"
		return report
	}
	for data := out.String(); data != "" && len(report.Hits) < 10; {
		path, rest, ok := strings.Cut(data, "\x00")
		if !ok {
			break
		}
		line, rest, ok := strings.Cut(rest, "\x00")
		if !ok {
			break
		}
		text, rest, _ := strings.Cut(rest, "\n")
		number, err := strconv.Atoi(line)
		if err != nil {
			break
		}
		report.Hits = append(report.Hits, Hit{strings.TrimPrefix(path, report.SHA+":"), number, strings.TrimSpace(string([]rune(text)[:min(300, len([]rune(text)))]))})
		data = rest
	}
	return report
}
