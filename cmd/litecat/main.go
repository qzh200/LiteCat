package main

import (
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"litecat/internal/assets"
	"litecat/internal/editor"
	"litecat/internal/model"
	"litecat/internal/screen"
)

// desktopHost implements screen.Host with native dialogs and system theme.
type desktopHost struct{}

var projectionFilter = mygo.FileFilter{
	Name:       "Minecraft 投影文件",
	Extensions: []string{"litematic", "schem", "schematic", "nbt"},
}

func (desktopHost) OpenFileDialog() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  mygo.FocusedWindow(),
		Title:   "打开 Minecraft 投影文件",
		Filters: []mygo.FileFilter{projectionFilter, {Name: "所有文件", Extensions: []string{"*"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (desktopHost) SaveFileDialog(suggested string, format model.Format) (string, error) {
	ext := strings.TrimPrefix(format.Ext(), ".")
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.FocusedWindow(),
		Title:       "导出 " + format.Label(),
		DefaultPath: suggested,
		Filters:     []mygo.FileFilter{{Name: format.Label(), Extensions: []string{ext}}},
	})
}

func (desktopHost) Confirm(title, message string, buttons []string) (int, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  mygo.FocusedWindow(),
		Type:    mygo.MessageWarning,
		Title:   title,
		Message: message,
		Buttons: buttons,
	})
	return res.Button, err
}

func (desktopHost) ToggleTheme(dark bool) {
	if dark {
		mygo.Theme.SetSource(mygo.ThemeDark)
	} else {
		mygo.Theme.SetSource(mygo.ThemeLight)
	}
}

func main() {
	app := editor.New(nil, "")
	state := screen.NewState(app, editor.OSStore{}, desktopHost{})
	if len(os.Args) > 1 {
		_ = state.OpenPath(os.Args[1])
	}

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "LiteCat · Minecraft 投影编辑器",
			Width:          1320,
			Height:         860,
			MinWidth:       1120,
			MinHeight:      700,
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: 58,
			// Matches the app background so resize never flashes another surface.
			BackgroundColor: "light-dark(#f1f3f7, #0c0d11)",
			Content:         ui.View(screen.View(state)),
		})
		if err := win.SetIcon(assets.IconPNG); err != nil {
			log.Printf("设置窗口图标失败: %v", err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
