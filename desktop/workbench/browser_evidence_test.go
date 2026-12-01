package workbench

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"strings"
	"testing"
)

func TestProjectRecipeAndEvidenceLifecycle(t *testing.T) {
	folder, root := t.TempDir(), t.TempDir()
	s, err := New(root, func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := s.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	var img bytes.Buffer
	if err := jpeg.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	host := &checkDesktopHost{}
	ConfigureDesktop(s, host)
	result := func(status string) {
		raw, err := json.Marshal(BrowserCheckResult{Status: status, Steps: []BrowserCheckLog{{Status: "passed"}, {Status: status}}, Screenshot: base64.StdEncoding.EncodeToString(img.Bytes())})
		if err != nil {
			t.Fatal(err)
		}
		host.result = raw
	}
	address := "http://localhost:3000/settings?session=private"
	recipe, err := browserCheckRecipe(address, `[{"action":"assert_text","selector":"#result","value":"saved"}]`)
	if err != nil {
		t.Fatal(err)
	}
	result("failed")
	recipe, err = s.runBrowserCheck(context.Background(), chat.ID, recipe, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.projectBrowserRecipes()) != 0 {
		t.Fatal("retained an unverified failure")
	}
	result("passed")
	if err := s.RerunBrowserCheck(chat.ID, recipe.ID); err != nil {
		t.Fatal(err)
	}
	old, _ := s.loadBrowserCheck(chat.ID, recipe.ID)
	if err := s.RerunBrowserCheck(chat.ID, recipe.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BrowserScreenshot(chat.ID, recipe.ID, old.Latest.Screenshot); err == nil {
		t.Fatal("superseded image still available")
	}
	if entries, err := os.ReadDir(s.browserImageDir(chat.ID)); err != nil || len(entries) != 2 {
		t.Fatalf("expected first/latest images: %v, %v", entries, err)
	}
	other, err := s.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	memory, err := s.ReadWorkspaceMemory(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(memory.BrowserRecipes) != 1 || memory.BrowserRecipes[0].Route != "/settings" || strings.Contains(memory.prompt(), "private") {
		t.Fatal("incorrect project memory")
	}
	if len(recipesForTurn(memory.BrowserRecipes, "update a Go import")) != 0 || len(recipesForTurn(memory.BrowserRecipes, "回归")) != 1 {
		t.Fatal("irrelevant recall")
	}
	if _, err := s.BrowserScreenshot(other.ID, recipe.ID, old.First.Screenshot); err == nil {
		t.Fatal("read another chat's image")
	}
	fresh, err := s.copyBrowserRecipe(other.ID, recipe.ID, "http://localhost:4321/settings")
	if err != nil || fresh.ID == recipe.ID || fresh.URL == address {
		t.Fatal("failed to bind new recipe to current chat and URL")
	}
	if err := s.SetChatArchived(chat.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.copyBrowserRecipe(other.ID, recipe.ID, address); err == nil {
		t.Fatal("reused archived recipe")
	}
	if err := s.SetChatArchived(chat.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspaceMemory(other.ID, "recipe:"+recipe.ID); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.projectBrowserRecipes()) != 0 {
		t.Fatal("forgotten recipe restored")
	}
	if _, err := reopened.BrowserScreenshot(chat.ID, recipe.ID, old.First.Screenshot); err != nil {
		t.Fatal(err)
	}
	if err := reopened.DeleteChat(chat.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.browserImageDir(chat.ID)); !os.IsNotExist(err) {
		t.Fatal("deleted chat left evidence behind")
	}
}
