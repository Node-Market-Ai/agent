package sandbox

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/nodemarket/agent/internal/domain"
)

type Config struct {
	MaxCPUSeconds  int
	MaxMemoryMB    int
	MaxFileSizeKB  int
	NetworkBlocked bool
}

type Result struct {
	Passed  bool
	Results []domain.TestCaseResult
	Error   string
}

var DangerousPatterns = []string{
	`os\.RemoveAll\s*\(`,
	`os\.Remove\s*\(`,
	`syscall\.`,
	`exec\.Command`,
	`exec\.LookPath`,
	`subprocess\.(call|Popen|run)`,
	`os\.system`,
	`shutil\.rmtree`,
	`__import__`,
	`os\.exec`,
	`fork\(\)`,
	`ptrace`,
	`os\.chmod`,
	`os\.chown`,
	`os\.Truncate`,
	`open\([^)]*,\s*['\"]w['\"]`,
	`open\([^)]*,\s*['\"]a['\"]`,
	`base64\.(b64decode|decode)`,
	`eval\(`,
	`exec\(`,
	`compile\(`,
	`__builtins__`,
}

func StaticAnalyze(code, language string) []string {
	var warnings []string
	for _, pattern := range DangerousPatterns {
		re := regexp.MustCompile(pattern)
		if re.MatchString(code) {
			warnings = append(warnings, pattern)
		}
	}
	return warnings
}

func ExtractCode(response, language string) string {
	fenced := regexp.MustCompile("```" + regexp.QuoteMeta(language) + "?\\s*\n(.*?)\n```")
	if m := fenced.FindStringSubmatch(response); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	fencedAny := regexp.MustCompile("```\n(.*?)\n```")
	if m := fencedAny.FindStringSubmatch(response); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(response)
}

func Run(cfg Config, language string, code string, ct domain.CodeTest) Result {
	code = ExtractCode(code, language)
	if code == "" {
		return Result{Error: "не удалось извлечь код из ответа модели"}
	}

	warnings := StaticAnalyze(code, language)
	if len(warnings) > 0 {
		return Result{Error: fmt.Sprintf("обнаружены опасные вызовы: %s", strings.Join(warnings, ", "))}
	}

	dir, err := os.MkdirTemp("", "nmsandbox-*")
	if err != nil {
		return Result{Error: fmt.Sprintf("temp dir: %v", err)}
	}
	defer os.RemoveAll(dir)

	var source string
	var ext string
	var cmd *exec.Cmd

	switch strings.ToLower(language) {
	case "python":
		source = buildPythonSource(code, ct)
		ext = ".py"
		srcFile := filepath.Join(dir, "main"+ext)
		os.WriteFile(srcFile, []byte(source), 0644)
		cmd = exec.Command("python3", srcFile)

	case "go":
		source = buildGoSource(code, ct)
		ext = ".go"
		srcFile := filepath.Join(dir, "main"+ext)
		os.WriteFile(srcFile, []byte(source), 0644)
		cmd = exec.Command("go", "run", srcFile)

	case "javascript":
		source = buildJSSource(code, ct)
		ext = ".js"
		srcFile := filepath.Join(dir, "main"+ext)
		os.WriteFile(srcFile, []byte(source), 0644)
		cmd = exec.Command("node", srcFile)

	default:
		return Result{Error: fmt.Sprintf("язык не поддерживается: %s", language)}
	}

	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
	}
	if cfg.NetworkBlocked {
		// Удаляем переменные, дающие доступ к сети
		cmd.Env = append(cmd.Env,
			"HTTP_PROXY=",
			"HTTPS_PROXY=",
			"http_proxy=",
			"https_proxy=",
			"ALL_PROXY=",
			"NO_PROXY=",
		)
	}

	timeoutSec := ct.Timeout
	if timeoutSec <= 0 {
		timeoutSec = 15
	}
	if cfg.MaxCPUSeconds > 0 && timeoutSec > cfg.MaxCPUSeconds {
		timeoutSec = cfg.MaxCPUSeconds
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	applyLimits(cmd, cfg)

	timer := time.AfterFunc(time.Duration(timeoutSec)*time.Second, func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	})
	defer timer.Stop()

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			if exitErr, ok := err.(*exec.ExitError); ok {
				errMsg = fmt.Sprintf("exit code %d", exitErr.ExitCode())
			} else {
				errMsg = err.Error()
			}
		}
		return Result{Error: fmt.Sprintf("ошибка выполнения:\n%s", errMsg)}
	}

	output := strings.TrimSpace(stdout.String())
	lines := strings.Split(output, "\n")

	results := make([]domain.TestCaseResult, 0, len(ct.TestCases))
	allPassed := true

	for i, tc := range ct.TestCases {
		r := domain.TestCaseResult{
			Input:    tc.Input,
			Expected: tc.Expected,
		}
		if i < len(lines) {
			line := strings.TrimSpace(lines[i])
			if strings.HasPrefix(line, "ERROR:") {
				r.Error = strings.TrimPrefix(line, "ERROR:")
				r.Passed = false
			} else {
				r.Got = line
				r.Passed = normalize(line) == normalize(tc.Expected)
			}
		} else {
			r.Got = "<нет вывода>"
			r.Passed = false
		}
		if !r.Passed {
			allPassed = false
		}
		results = append(results, r)
	}

	return Result{Passed: allPassed, Results: results}
}

func buildPythonSource(code string, ct domain.CodeTest) string {
	var b strings.Builder
	if ct.SetupCode != "" {
		b.WriteString(strings.TrimSpace(ct.SetupCode))
		b.WriteString("\n\n")
	}
	b.WriteString(code)
	b.WriteString("\n\nimport sys\n")
	b.WriteString("def _run_tests():\n")
	b.WriteString("    results = []\n")
	for _, tc := range ct.TestCases {
		b.WriteString(fmt.Sprintf("    try:\n"))
		b.WriteString(fmt.Sprintf("        result = %s(%s)\n", ct.Function, tc.Input))
		b.WriteString(fmt.Sprintf("        results.append(str(result))\n"))
		b.WriteString(fmt.Sprintf("    except Exception as e:\n"))
		b.WriteString(fmt.Sprintf("        results.append('ERROR:' + str(e))\n"))
	}
	b.WriteString("    sys.stdout.write('\\n'.join(results))\n")
	b.WriteString("if __name__ == '__main__':\n    _run_tests()\n")
	return b.String()
}

func buildGoSource(code string, ct domain.CodeTest) string {
	var b strings.Builder
	if ct.SetupCode != "" {
		b.WriteString(strings.TrimSpace(ct.SetupCode))
		b.WriteString("\n\n")
	}
	b.WriteString(code)
	b.WriteString("\n\nimport \"fmt\"\n")
	b.WriteString("func main() {\n")
	for _, tc := range ct.TestCases {
		b.WriteString(fmt.Sprintf("    fmt.Println(%s(%s))\n", ct.Function, tc.Input))
	}
	b.WriteString("}\n")
	return b.String()
}

func buildJSSource(code string, ct domain.CodeTest) string {
	var b strings.Builder
	if ct.SetupCode != "" {
		b.WriteString(strings.TrimSpace(ct.SetupCode))
		b.WriteString("\n\n")
	}
	b.WriteString(code)
	b.WriteString("\n\n")
	for _, tc := range ct.TestCases {
		b.WriteString(fmt.Sprintf("try { console.log(String(%s(%s))); } catch(e) { console.log('ERROR:' + e.message); }\n", ct.Function, tc.Input))
	}
	return b.String()
}

func normalize(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\t", "")
	return s
}


