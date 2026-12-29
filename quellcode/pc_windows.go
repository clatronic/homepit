package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed winres/flypad.ico
var trayIcon []byte

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "FlyPadRemote" // the installer uses the same name

const linkName = "HomePit.lnk"

// desktopLinks are the link that the installer puts into the start menu and the one on the desktop.
func desktopLinks() (menu, desktop string) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return "", ""
	}
	on, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err != nil {
		return "", ""
	}
	return filepath.Join(programs, linkName), filepath.Join(on, linkName)
}

func onDesktop() bool {
	_, link := desktopLinks()
	_, err := os.Stat(link)
	return link != "" && err == nil
}

// canDesktop tells whether there is a link to put on the desktop. A program that was not installed has none.
func canDesktop() bool {
	menu, _ := desktopLinks()
	_, err := os.Stat(menu)
	return menu != "" && err == nil
}

func setDesktop(on bool) error {
	menu, link := desktopLinks()
	if link == "" {
		return errors.New("Das hat nicht geklappt.")
	}
	if !on {
		if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := os.ReadFile(menu)
	if err != nil {
		return err
	}
	return os.WriteFile(link, data, 0o644)
}

func autostartCommand() (string, error) {
	exe, err := os.Executable()
	return fmt.Sprintf(`"%s" -autostart`, exe), err
}

func autostart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runName)
	return err == nil && v != ""
}

// windowsLanguage is the one that Windows shows its own menus in, such as de-DE.
func windowsLanguage() string {
	if l, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil && len(l) > 0 {
		return l[0]
	}
	return ""
}

// setAutostart starts the program when this user signs in. A Windows service could not open any windows.
func setAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runName); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	command, err := autostartCommand()
	if err != nil {
		return err
	}
	return k.SetStringValue(runName, command)
}

func findBrowser() string {
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			file, _, err := k.GetStringValue("")
			k.Close()
			if err == nil {
				if _, err := os.Stat(file); err == nil {
					return file
				}
			}
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			file := filepath.Join(os.Getenv(env), rel)
			if _, err := os.Stat(file); err == nil {
				return file
			}
		}
	}
	return ""
}

// profileInUse tells whether a browser is running with this profile. It keeps this file locked and deletes it at the end.
func profileInUse(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, "lockfile"), os.O_RDWR, 0)
	if err == nil {
		f.Close()
		return false
	}
	return !os.IsNotExist(err)
}

func openPage(url string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// tell shows a message. The program has no console window.
func tell(text string, bad bool) {
	log.Print(text)
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("HomePit")
	style := uint32(windows.MB_ICONINFORMATION)
	if bad {
		style = windows.MB_ICONERROR
	}
	windows.MessageBox(0, t, c, style|windows.MB_SETFOREGROUND)
}

// ask puts a question that is answered with yes or no.
func ask(text string) bool {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("HomePit")
	answer, _ := windows.MessageBox(0, t, c, windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return answer == 6 // IDYES
}

var playSoundW = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

// playSound plays a WAV file from memory and returns when it is over.
func playSound(wav []byte) error {
	const memory, noDefault = 0x4, 0x2
	if ok, _, err := playSoundW.Call(uintptr(unsafe.Pointer(&wav[0])), 0, memory|noDefault); ok == 0 {
		return err
	}
	return nil
}

func startLog(dir string) {
	os.MkdirAll(dir, 0o755)
	file := filepath.Join(dir, "protokoll.txt")
	if s, err := os.Stat(file); err == nil && s.Size() > 1<<20 {
		os.Rename(file, file+".alt")
	}
	if f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		log.SetFlags(log.Ldate | log.Ltime)
		log.SetOutput(io.Writer(f))
	}
}

// wait keeps the program running with a symbol next to the clock.
func wait(overview, setup, windowsAgain func(), quit chan struct{}, lang, news func() string, bye func()) {
	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetOnTapped(overview)
		update := systray.AddMenuItem("…", "") // a newer version
		update.Hide()
		first := systray.AddMenuItem("HomePit", "")
		page := systray.AddMenuItem("PIN", "")
		again := systray.AddMenuItem("…", "")
		systray.AddSeparator()
		end := systray.AddMenuItem("…", "")
		shown := ""
		inWords := func() {
			l, version := lang(), news()
			if l+version == shown {
				return
			}
			shown = l + version
			if version == "" {
				update.Hide()
				systray.SetTooltip(say(l, "HomePit läuft"))
			} else {
				text := strings.ReplaceAll(say(l, "Version {0} ist da"), "{0}", version)
				update.SetTitle(text)
				update.Show()
				systray.SetTooltip("HomePit: " + text)
			}
			first.SetTitle(say(l, "HomePit öffnen"))
			page.SetTitle(say(l, "Einstellungen, Adresse und PIN"))
			again.SetTitle(say(l, "Gemerkte Fenster öffnen"))
			end.SetTitle(say(l, "Beenden"))
		}
		inWords()
		go func() {
			look := time.Tick(2 * time.Second) // the pilot may have chosen another language
			for {
				select {
				case <-look:
					inWords()
				case <-first.ClickedCh:
					overview()
				case <-update.ClickedCh:
					setup()
				case <-page.ClickedCh:
					setup()
				case <-again.ClickedCh:
					windowsAgain()
				case <-end.ClickedCh:
					bye()
					systray.Quit()
				case <-quit:
					systray.Quit()
				}
			}
		}()
	}, nil)
}

// dialSim opens SimConnect the way SimConnect.dll does on the same PC. Overlapped, so that reading can time out.
func dialSim() (simStream, error) {
	return os.OpenFile(`\\.\pipe\Microsoft Flight Simulator\SimConnect`, os.O_RDWR|windows.O_FILE_FLAG_OVERLAPPED, 0)
}

func systemVersion() string {
	v := windows.RtlGetVersion()
	name := "Windows 10"
	if v.BuildNumber >= 22000 {
		name = "Windows 11"
	}
	return fmt.Sprintf("%s, %d.%d.%d", name, v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// runInstaller installs over this program without questions and starts it again, see installer.nsi.
func runInstaller(file string) error {
	cmd := exec.Command(file, "/S", "/START")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
