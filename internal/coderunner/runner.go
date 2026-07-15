package coderunner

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

type Result struct {
	Passed  bool
	Results []domain.TestCaseResult
	Error   string
}

func ExtractCode(response, language string) string {
	fenced := regexp.MustCompile("```" + language + "?\\s*\n(.*?)\n```")
	if m := fenced.FindStringSubmatch(response); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	fencedAny := regexp.MustCompile("```\n(.*?)\n```")
	if m := fencedAny.FindStringSubmatch(response); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(response)
}

func Run(language string, ct domain.CodeTest, code string) Result {
	switch strings.ToLower(language) {
	case "python":
		return runPython(ct, code)
	case "go":
		return runGo(ct, code)
	default:
		return Result{Error: fmt.Sprintf("язык не поддерживается: %s", language)}
	}
}

func runPython(ct domain.CodeTest, code string) Result {
	code = ExtractCode(code, "python")
	if code == "" {
		return Result{Error: "не удалось извлечь код из ответа модели"}
	}

	var b strings.Builder
	if ct.SetupCode != "" {
		b.WriteString(strings.TrimSpace(ct.SetupCode))
		b.WriteString("\n\n")
	}
	b.WriteString(code)
	b.WriteString("\n\nimport sys, json\n")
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

	return runCode("python3", b.String(), ".py", ct.TestCases, ct.Timeout)
}

func runGo(ct domain.CodeTest, code string) Result {
	code = ExtractCode(code, "go")
	if code == "" {
		return Result{Error: "не удалось извлечь код из ответа модели"}
	}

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

	return runCode("go", b.String(), ".go", ct.TestCases, ct.Timeout)
}

func runCode(runtime, source, ext string, cases []domain.TestCase, timeoutSec int) Result {
	dir, err := os.MkdirTemp("", "nmrun-*")
	if err != nil {
		return Result{Error: fmt.Sprintf("temp dir: %v", err)}
	}
	defer os.RemoveAll(dir)

	srcFile := filepath.Join(dir, "main"+ext)
	if err := os.WriteFile(srcFile, []byte(source), 0644); err != nil {
		return Result{Error: fmt.Sprintf("write source: %v", err)}
	}

	var cmd *exec.Cmd
	switch runtime {
	case "python3":
		cmd = exec.Command("python3", srcFile)
	case "go":
		cmd = exec.Command("go", "run", srcFile)
	default:
		return Result{Error: fmt.Sprintf("runtime: %s", runtime)}
	}

	if timeoutSec <= 0 {
		timeoutSec = 15
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	timer := time.AfterFunc(time.Duration(timeoutSec)*time.Second, func() {
		cmd.Process.Kill()
	})
	defer timer.Stop()

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return Result{Error: fmt.Sprintf("ошибка выполнения:\n%s", errMsg)}
	}

	output := strings.TrimSpace(stdout.String())
	lines := strings.Split(output, "\n")

	results := make([]domain.TestCaseResult, 0, len(cases))
	allPassed := true

	for i, tc := range cases {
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

func normalize(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\t", "")
	return s
}
