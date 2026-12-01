//go:build ignore

// Build from the tested BoltCode desktop module. One invocation is a new chat.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
)

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "expected STATE PROJECT ENDPOINT PROMPT")
		os.Exit(2)
	}
	state, project, endpoint, prompt := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	service, err := workbench.New(state, func() (string, error) { return project, nil }, nil)
	check(err)
	defer workbench.Close(service)
	if service.State().Repository == "" {
		_, err = service.ChooseRepository()
		check(err)
		check(service.SaveModel("openai", "boltcode-memory-eval", endpoint, ""))
		check(service.SetFullAccess(project, true))
	}
	chat, err := service.NewChat()
	check(err)
	sendErr := service.Send(chat.ID, prompt, "build")
	for _, c := range service.State().Chats {
		if c.ID == chat.ID {
			check(json.NewEncoder(os.Stdout).Encode(c))
			break
		}
	}
	check(sendErr)
}
