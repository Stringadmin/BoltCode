package workbench

import (
	"regexp"
	"strings"
)

// Select the terminal tool for the first request of a short, direct instruction.
// Inspect only the user's own words. This chooses a tool menu, never a command.
const terminalNoun = `(?:终端|命令行|命令提示符|powershell|pwsh|cmd(?:\.exe)?|terminal|shell|command prompt)`

var explicitShell = regexp.MustCompile(`(?i)^(?:(?:请|麻烦)?(?:打开|通过|使用|用|在|运行|执行)\s*(?:当前项目|项目|系统|本地|windows)?\s*` + terminalNoun +
	`|(?:please\s+)?(?:use|open|run|execute)\s+(?:(?:a|the|project|windows|local)\s+)*` + terminalNoun + `\b` +
	`|(?:please\s+)?(?:run|execute)\b.{1,240}?\b(?:in|via|using|from|through)\s+(?:(?:a|the|project|windows|local)\s+)*` + terminalNoun + `\b)`)
var indirectInstruction = regexp.MustCompile("(?i)不要|别执行|别运行|无需|不用|不必|禁止|只解释|解释|翻译|假设|如果|示例|举例|是否|之前|先读|先查|先看|\\b(?:not|never|without|explain|example|translate|simulate|before|if|instead)\\b|n['’]t\\b|[?？\\r\\n]")

// A request to use cmd itself or demonstrate an error keeps the original interpreter.
var explicitCmdOrFailure = regexp.MustCompile(`(?i)\b(?:cmd|command prompt|fail(?:s|ure)?|error)\b|命令提示符|失败|报错|错误`)
var cmdletName = regexp.MustCompile(`(?i)\b[a-z]+-[a-z]+\b`)

func requestedCmdlet(text string) string {
	if explicitCmdOrFailure.MatchString(text) {
		return ""
	}
	return cmdletName.FindString(text)
}

func explicitTerminalRequest(text string) bool {
	text = strings.TrimSpace(text)
	return len(text) <= 512 && explicitShell.MatchString(text) && !indirectInstruction.MatchString(text)
}
