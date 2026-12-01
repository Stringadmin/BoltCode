package workbench

import "testing"

func TestTerminalRequestUsesDirectInstructions(t *testing.T) {
	for _, input := range []string{
		"请在项目终端执行 type marker.txt",
		"请通过 PowerShell 检查构建版本",
		"打开系统命令提示符，运行 ver",
		"Please use the shell to display this file.",
		"Run git status in the project terminal.",
	} {
		if !explicitTerminalRequest(input) {
			t.Errorf("missed direct request %q", input)
		}
	}
	for _, input := range []string{
		"读取项目文件", "请解释终端命令是什么意思",
		"Explain the following: run this in the terminal.",
		"请在终端中不要执行命令，只解释参数。", "Use the terminal only if I confirm later.",
		"Please run a search for references to the terminal component.",
		"Translate: open the command prompt.", "Run the example in the terminal?",
		"Review this text:\n请在项目终端执行操作", "请先查看脚本，再从终端运行。",
	} {
		if explicitTerminalRequest(input) {
			t.Errorf("treated indirect text as a command request %q", input)
		}
	}
}

func TestRequestedCmdletPreservesSpecifiedInterpreter(t *testing.T) {
	for text, want := range map[string]string{
		"请在项目终端执行 Get-Content notes.txt":                "Get-Content",
		"Please use the shell to print a file":          "",
		"Run Get-Content in the Windows command prompt": "",
		"请在终端复现 Get-Content 报错":                         "",
	} {
		if got := requestedCmdlet(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
