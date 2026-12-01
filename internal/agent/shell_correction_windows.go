package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

// Only translate literal arguments. Expressions, shell operators, environment
// expansion and mixed quoting retain their original interpreter and approval.
const literalChars = `\p{L}\p{M}\p{N}_.:/\\*?+\-`

var simplePowerShellArg = regexp.MustCompile(`^(?:[` + literalChars + `]+|'[` + literalChars + ` ]+'|"[` + literalChars + ` ]+")`)

var preflightOptions = map[string][]string{
	"get-childitem": {"-path", "-literalpath", "-filter", "-file", "-directory", "-name", "-force", "-recurse", "-depth"},
	"get-content":   {"-path", "-literalpath", "-raw", "-totalcount", "-tail", "-encoding"},
	"select-string": {"-path", "-literalpath", "-pattern", "-simplematch", "-casesensitive", "-list"},
	"test-path":     {"-path", "-literalpath", "-pathtype", "-isvalid"},
}

func correctedPowerShellCommand(dir, original string) string {
	command := strings.Trim(original, " \t")
	if len(command) > 4096 || !readPowerShellCmdlet.MatchString(command) {
		return ""
	}
	name := strings.Fields(command)[0]
	options, known := preflightOptions[strings.ToLower(name)]
	if !known {
		return ""
	}
	args := strings.TrimLeft(command[len(name):], " \t")
	for args != "" {
		token := simplePowerShellArg.FindString(args)
		if token == "" || (strings.HasPrefix(token, "-") && !slices.Contains(options, strings.ToLower(token))) {
			return ""
		}
		args = args[len(token):]
		if args != "" && args[0] != ' ' && args[0] != '\t' {
			return ""
		}
		args = strings.TrimLeft(args, " \t")
	}

	// An existing executable or workspace .cmd/.bat of this name is a valid
	// cmd command. exec.LookPath alone uses the desktop process's current dir.
	if found, _ := exec.LookPath(name); found != "" || workspaceCommandExists(dir, name) {
		return ""
	}
	system, err := windows.GetSystemDirectory()
	if err != nil || strings.ContainsAny(system, "%!^\"") {
		return ""
	}
	exe := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	if stat, err := os.Stat(exe); err != nil || !stat.Mode().IsRegular() {
		return ""
	}
	return `"` + exe + `" -NoProfile -NonInteractive -Command "` + strings.ReplaceAll(command, `"`, "'") + `"`
}

func workspaceCommandExists(dir, name string) bool {
	extensions := filepath.SplitList(os.Getenv("PATHEXT"))
	if len(extensions) == 0 {
		extensions = []string{".com", ".exe", ".bat", ".cmd"}
	}
	search := []string{dir}
	for _, path := range filepath.SplitList(os.Getenv("PATH")) {
		if path != "" && !filepath.IsAbs(path) {
			search = append(search, filepath.Join(dir, path))
		}
	}
	for _, path := range search {
		for _, ext := range extensions {
			if stat, err := os.Stat(filepath.Join(path, name+ext)); err == nil && !stat.IsDir() {
				return true
			}
		}
	}
	return false
}
