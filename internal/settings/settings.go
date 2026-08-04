package settings

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxConfigSize = 1 << 20

type Options struct {
	WorkDir       string
	UserConfigDir string
	LookupEnv     func(string) string
	GitBinary     string
}

type Values struct {
	AppToken string
	BotToken string
	Tail     Tail
}

type Tail struct {
	Channel     string
	Profile     string
	NoState     bool
	IncludeSelf bool
}

type userFile struct {
	Credentials credentialsFile `yaml:"credentials"`
}

type projectFile struct {
	Tail tailFile `yaml:"tail"`
}

type credentialsFile struct {
	AppToken string `yaml:"app_token"`
	BotToken string `yaml:"bot_token"`
}

type tailFile struct {
	Channel     string `yaml:"channel"`
	Profile     string `yaml:"profile"`
	NoState     *bool  `yaml:"no_state"`
	IncludeSelf *bool  `yaml:"include_self"`
}

func Load(opts Options) (Values, error) {
	workDir, err := resolveWorkDir(opts.WorkDir)
	if err != nil {
		return Values{}, err
	}
	userConfigDir, err := resolveUserConfigDir(opts.UserConfigDir)
	if err != nil {
		return Values{}, err
	}
	lookupEnv := opts.LookupEnv
	if lookupEnv == nil {
		lookupEnv = os.Getenv
	}
	gitBinary := opts.GitBinary
	if gitBinary == "" {
		gitBinary = "git"
	}

	dotenvPath := filepath.Join(workDir, ".env")
	dotenv, err := loadDotenv(dotenvPath, gitBinary)
	if err != nil {
		return Values{}, err
	}

	userPath := filepath.Join(userConfigDir, "slack-watch", "config.yaml")
	var user userFile
	if err := loadYAML(userPath, true, gitBinary, &user); err != nil {
		return Values{}, err
	}

	projectPath := filepath.Join(workDir, ".slack-watch.yaml")
	var project projectFile
	if err := loadYAML(projectPath, false, gitBinary, &project); err != nil {
		return Values{}, err
	}

	values := Values{
		AppToken: dotenv["SLACK_APP_TOKEN"],
		BotToken: dotenv["SLACK_BOT_TOKEN"],
		Tail:     Tail{Profile: "default"},
	}
	if user.Credentials.AppToken != "" {
		values.AppToken = user.Credentials.AppToken
	}
	if user.Credentials.BotToken != "" {
		values.BotToken = user.Credentials.BotToken
	}
	applyTail(&values.Tail, project.Tail)
	if value := lookupEnv("SLACK_APP_TOKEN"); value != "" {
		values.AppToken = value
	}
	if value := lookupEnv("SLACK_BOT_TOKEN"); value != "" {
		values.BotToken = value
	}
	return values, nil
}

func resolveWorkDir(path string) (string, error) {
	if path == "" {
		var err error
		path, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("config: determine working directory")
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("config: determine working directory")
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("config: determine working directory")
	}
	return real, nil
}

func resolveUserConfigDir(path string) (string, error) {
	if path != "" {
		return path, nil
	}
	path, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: determine user config directory")
	}
	return path, nil
}

func applyTail(dst *Tail, src tailFile) {
	if src.Channel != "" {
		dst.Channel = src.Channel
	}
	if src.Profile != "" {
		dst.Profile = src.Profile
	}
	if src.NoState != nil {
		dst.NoState = *src.NoState
	}
	if src.IncludeSelf != nil {
		dst.IncludeSelf = *src.IncludeSelf
	}
}

func loadYAML(path string, secret bool, gitBinary string, out any) error {
	exists, err := pathExists(path)
	if err != nil {
		return fmt.Errorf("config: inspect %s", path)
	}
	if !exists {
		return nil
	}
	var data []byte
	if secret {
		data, err = readSecretFile(path, gitBinary)
	} else {
		data, err = readSmallFile(path)
	}
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("config: %s has invalid YAML or an unknown field", path)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("config: %s must contain one YAML document", path)
	}
	return nil
}

func loadDotenv(path string, gitBinary string) (map[string]string, error) {
	values := make(map[string]string)
	exists, err := pathExists(path)
	if err != nil {
		return nil, fmt.Errorf("config: inspect %s", path)
	}
	if !exists {
		return values, nil
	}
	data, err := readSecretFile(path, gitBinary)
	if err != nil {
		return nil, err
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		key, raw, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key != "SLACK_APP_TOKEN" && key != "SLACK_BOT_TOKEN" {
			continue
		}
		value, err := parseDotenvValue(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("config: %s has an invalid value on line %d", path, lineNumber)
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("config: read %s", path)
	}
	return values, nil
}

func parseDotenvValue(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if raw[0] == '\'' {
		if len(raw) < 2 || raw[len(raw)-1] != '\'' {
			return "", errors.New("unterminated quote")
		}
		return raw[1 : len(raw)-1], nil
	}
	if raw[0] == '"' {
		value, err := strconv.Unquote(raw)
		if err != nil {
			return "", err
		}
		return value, nil
	}
	return raw, nil
}

func pathExists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func readSmallFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readSmall(file)
}

func readSmall(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxConfigSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigSize {
		return nil, errors.New("configuration file is too large")
	}
	return data, nil
}

func readSecretFile(path string, gitBinary string) ([]byte, error) {
	canonicalDir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("config: inspect credential file %s", path)
	}
	canonicalPath := filepath.Join(canonicalDir, filepath.Base(path))
	before, err := os.Lstat(canonicalPath)
	if err != nil {
		return nil, fmt.Errorf("config: inspect credential file %s", path)
	}
	if err := validatePreOpenSecret(before); err != nil {
		return nil, secretMetadataError(path, err)
	}
	file, err := os.Open(canonicalPath)
	if err != nil {
		return nil, fmt.Errorf("config: open credential file %s", path)
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("config: inspect opened credential file %s", path)
	}
	if err := validateOpenedSecret(before, after); err != nil {
		return nil, secretMetadataError(path, err)
	}
	repoHint, inGit, err := findGitWorktree(canonicalPath)
	if err != nil {
		return nil, fmt.Errorf("config: cannot verify Git safety for credential file %s", path)
	}
	if !inGit {
		return readSmall(file)
	}
	if err := validateGitIgnored(canonicalPath, repoHint, gitBinary); err != nil {
		return nil, err
	}
	return readSmall(file)
}

var errSecretMode = errors.New("secret file mode")

func validatePreOpenSecret(info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return errors.New("secret file is not regular")
	}
	if info.Mode().Perm() != 0o600 {
		return errSecretMode
	}
	return nil
}

func validateOpenedSecret(before os.FileInfo, after os.FileInfo) error {
	if err := validatePreOpenSecret(before); err != nil {
		return err
	}
	if err := validatePreOpenSecret(after); err != nil {
		return err
	}
	if !os.SameFile(before, after) {
		return errors.New("secret file changed while opening")
	}
	return nil
}

func secretMetadataError(path string, err error) error {
	if errors.Is(err, errSecretMode) {
		return fmt.Errorf("config: credential file %s must have permission 0600; run chmod 600 %q", path, path)
	}
	return fmt.Errorf("config: credential file %s must be an unchanged regular file", path)
}

func findGitWorktree(path string) (string, bool, error) {
	dir := filepath.Dir(path)
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false, nil
		}
		dir = parent
	}
}

func validateGitIgnored(path string, repoHint string, gitBinary string) error {
	rootOutput, err := exec.Command(gitBinary, "-C", repoHint, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return fmt.Errorf("config: cannot verify Git safety for credential file %s", path)
	}
	root, err := filepath.EvalSymlinks(strings.TrimSpace(string(rootOutput)))
	if err != nil {
		return fmt.Errorf("config: cannot verify Git safety for credential file %s", path)
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("config: cannot verify Git safety for credential file %s", path)
	}
	rel, err := filepath.Rel(root, realPath)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("config: cannot verify Git safety for credential file %s", path)
	}

	tracked := exec.Command(gitBinary, "-C", root, "ls-files", "--error-unmatch", "--", literalPathspec(rel))
	if err := tracked.Run(); err == nil {
		return fmt.Errorf("config: credential file %s is tracked by Git", path)
	} else if !isExitCode(err, 1) {
		return fmt.Errorf("config: cannot verify whether credential file %s is tracked", path)
	}

	ignore := exec.Command(gitBinary, "-C", root, "check-ignore", "-z", "-v", "--no-index", "--stdin")
	ignore.Stdin = strings.NewReader(filepath.ToSlash(rel) + "\x00")
	output, err := ignore.Output()
	if err != nil {
		if isExitCode(err, 1) {
			return fmt.Errorf("config: credential file %s must be ignored by a tracked repository .gitignore", path)
		}
		return fmt.Errorf("config: cannot verify .gitignore protection for credential file %s", path)
	}
	fields := bytes.Split(bytes.TrimSuffix(output, []byte{0}), []byte{0})
	if len(fields) < 4 {
		return fmt.Errorf("config: cannot verify .gitignore protection for credential file %s", path)
	}
	ignoreSource := string(fields[0])
	if filepath.Base(ignoreSource) != ".gitignore" {
		return fmt.Errorf("config: credential file %s must be ignored by a tracked repository .gitignore", path)
	}
	if filepath.IsAbs(ignoreSource) {
		ignoreSource, err = filepath.Rel(root, ignoreSource)
		if err != nil {
			return fmt.Errorf("config: cannot verify .gitignore protection for credential file %s", path)
		}
	}
	ignoreSource = filepath.Clean(ignoreSource)
	if ignoreSource == ".." || strings.HasPrefix(ignoreSource, ".."+string(filepath.Separator)) {
		return fmt.Errorf("config: credential file %s must be ignored by a tracked repository .gitignore", path)
	}
	trackedIgnore := exec.Command(gitBinary, "-C", root, "ls-files", "--error-unmatch", "--", literalPathspec(ignoreSource))
	if err := trackedIgnore.Run(); err != nil {
		return fmt.Errorf("config: credential file %s must be ignored by a tracked repository .gitignore", path)
	}
	return nil
}

func literalPathspec(path string) string {
	return ":(literal)" + filepath.ToSlash(path)
}

func isExitCode(err error, code int) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == code
}
