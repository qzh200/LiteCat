package main

import "log"
import "os"
import "strings"
import "github.com/egoist/mygo"
import "github.com/egoist/mygo/ui"
import "litecat/internal/assets"
import "litecat/internal/editor"
import "litecat/internal/model"
import "litecat/internal/modres"
import "litecat/internal/screen"

type desktopHost struct{ *pointerManager }

func (desktopHost) OpenFileDialog() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.FocusedWindow(), Title: "打开 Minecraft 投影文件", Filters: []mygo.FileFilter{{Name: "Minecraft 投影文件", Extensions: []string{"litematic", "schem", "schematic", "nbt"}}, {Name: "所有文件", Extensions: []string{"*"}}}})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
func (desktopHost) SaveFileDialog(suggested string, format model.Format) (string, error) {
	ext := strings.TrimPrefix(format.Ext(), ".")
	return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: mygo.FocusedWindow(), Title: "导出 " + format.Label(), DefaultPath: suggested, Filters: []mygo.FileFilter{{Name: format.Label(), Extensions: []string{ext}}}})
}
func (desktopHost) Confirm(title, message string, buttons []string) (int, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: mygo.FocusedWindow(), Type: mygo.MessageWarning, Title: title, Message: message, Buttons: buttons})
	return res.Button, err
}
func (desktopHost) ToggleTheme(dark bool) {
	mygo.Theme.SetSource(map[bool]mygo.ThemeSource{true: mygo.ThemeDark, false: mygo.ThemeLight}[dark])
}
func main() {
	if report, err := modres.LoadDir(modres.DefaultDir()); err != nil {
		log.Printf("初始化模组目录失败: %v", err)
	} else {
		log.Printf("模组目录 %s：已加载 %d 个模组、%d 张纹理、%d 个方块模型、%d 条中文名", report.Dir, report.ModCount(), report.Textures, report.Models, report.Names)
		for _, issue := range report.Issues {
			log.Printf("模组资源提示: %s", issue)
		}
	}
	app := editor.New(nil, "")
	host := &desktopHost{&pointerManager{}}
	state := screen.NewState(app, editor.OSStore{}, host)
	state.StartVersionFetch()
	if len(os.Args) > 1 {
		_ = state.OpenPath(os.Args[1])
	}
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{Title: "LiteCat · Minecraft 投影编辑器", Width: 1320, Height: 860, MinWidth: 1120, MinHeight: 700, TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 58, BackgroundColor: "light-dark(#f1f3f7, #0c0d11)", Content: ui.View(screen.View(state))})
		if err := win.SetIcon(assets.IconPNG); err != nil {
			log.Printf("设置窗口图标失败: %v", err)
		}
		host.attach(win)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
