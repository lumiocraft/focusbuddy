//go:build windows

// Package overlay shows the buddy in a transparent, always-on-top, click-through
// window on Windows using plain Win32 calls (no cgo, no GUI toolkit).
package overlay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/lumiocraft/focusbuddy/internal/buddy"
	"github.com/lumiocraft/focusbuddy/internal/migrate"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	pRegisterClassEx     = user32.NewProc("RegisterClassExW")
	pCreateWindowEx      = user32.NewProc("CreateWindowExW")
	pDefWindowProc       = user32.NewProc("DefWindowProcW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pGetMessage          = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessage     = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
	pUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pLoadCursor          = user32.NewProc("LoadCursorW")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	pGetWindowRect       = user32.NewProc("GetWindowRect")
	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenu          = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu         = user32.NewProc("DestroyMenu")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pSystemParametersInf = user32.NewProc("SystemParametersInfoW")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pSetProcessDPIAware  = user32.NewProc("SetProcessDPIAware")
	pRegisterWindowMsg   = user32.NewProc("RegisterWindowMessageW")
	pCreateIconIndirect  = user32.NewProc("CreateIconIndirect")
	pDestroyIcon         = user32.NewProc("DestroyIcon")
	pPostMessage         = user32.NewProc("PostMessageW")
	pMessageBeep         = user32.NewProc("MessageBeep")
	pSetWindowLongPtr    = user32.NewProc("SetWindowLongPtrW")
	pGetWindowLongPtr    = user32.NewProc("GetWindowLongPtrW")
	pQueryNotifState     = shell32.NewProc("SHQueryUserNotificationState")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pCreateBitmap       = gdi32.NewProc("CreateBitmap")

	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex     = kernel32.NewProc("CreateMutexW")

	pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	pShellExecute    = shell32.NewProc("ShellExecuteW")
)

const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmEndSession  = 0x0016
	wmLButtonDown = 0x0201
	wmMouseMove   = 0x0200
	wmCommand     = 0x0111
	wmTimer       = 0x0113
	wmApp         = 0x8000
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205

	wsPopup          = 0x80000000
	wsExLayered      = 0x00080000
	wsExTopmost      = 0x00000008
	wsExToolWindow   = 0x00000080
	wsExNoActivate   = 0x08000000
	ulwAlpha         = 2
	acSrcOver        = 0
	acSrcAlpha       = 1
	swShowNoActivate = 4
	swpNoSize        = 0x1
	swpNoMove        = 0x2
	swpNoActivate    = 0x10
	swpNoZOrder      = 0x4
	spiGetWorkArea   = 0x30
	mfString         = 0
	mfChecked        = 8
	mfGrayed         = 1
	mfSeparator      = 0x800
	mfPopup          = 0x10
	tpmRightButton   = 0x2
	tpmReturnCmd     = 0x100
	nimAdd           = 0
	nimModify        = 1
	nimDelete        = 2
	nifMessage       = 1
	nifIcon          = 2
	nifTip           = 4

	idPause    = 1
	idAutorun  = 2
	idGitHub   = 3
	idQuit     = 4
	idSizeBase = 10

	trayMsg     = wmApp + 1
	timerID     = 1
	runKeyPath  = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue    = "FocusBuddy"
	oldRunValue = "LumioFocusBuddy"
	repoURL     = "https://github.com/lumiocraft/focusbuddy"
)

var hwndTopmost = ^uintptr(0) // HWND_TOPMOST (-1)

type point struct{ X, Y int32 }
type size struct{ Cx, Cy int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}
type blendFunction struct{ BlendOp, BlendFlags, SourceConstantAlpha, AlphaFormat byte }
type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type iconInfo struct {
	FIcon          int32
	XHot, YHot     uint32
	MaskBmp, Color uintptr
}
type notifyIconData struct {
	Size            uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     uintptr
}

// Extra ids and flags.
const (
	idStart      = 5
	idSkip       = 6
	idReset      = 7
	idFullscreen = 8
	idLock       = 9
	idKindBase   = 20
	idPresetBase = 40
	idWaterBase  = 50
	idStrBase    = 60
	idAuto       = 70
	idDrink      = 71
	idStretched  = 72
	wsExTransp   = 0x20
	swHide       = 0
	nifInfo      = 0x10
)

var gwlEx = ^uintptr(19) // GWL_EXSTYLE (-20)

var presets = []struct {
	Name           string
	Focus, Brk, Lg int
}{
	{"Classic 25 / 5 (long 15)", 25, 5, 15},
	{"Deep work 50 / 10 (long 20)", 50, 10, 20},
	{"Short sprints 15 / 3 (long 10)", 15, 3, 10},
	{"Study 40 / 8 (long 20)", 40, 8, 20},
	{"Test mode 1 / 1 (long 1)", 1, 1, 1},
}

var waterChoices = []int{0, 20, 30, 45, 60, 90}
var stretchChoices = []int{0, 30, 45, 60, 90}

// Config is stored in %AppData%\FocusBuddy\config.json.
type Config struct {
	X, Y       int32
	Scale      float64
	Set        bool
	Kind       int
	KeepInGame bool // true = do NOT hide in full-screen apps
	Lock       bool // click-through
	Timer      buddy.Settings
	Stats      buddy.Stats
	NoSound    bool
}

var sizes = []struct {
	Name  string
	Scale float64
}{{"Tiny", 0.6}, {"Small", 0.8}, {"Medium", 1.0}, {"Large", 1.4}}

type app struct {
	version  string
	hwnd     uintptr
	cfg      Config
	model    *buddy.Model
	rend     *buddy.Renderer
	memDC    uintptr
	dib      uintptr
	oldBmp   uintptr
	bits     []byte
	prev     []byte
	last     time.Time
	interval int
	hidden   bool
	icon     uintptr
	taskbar  uint32
	posAtDn  rect
	dragFrom point
	dragging bool
	pressed  bool
	lastTop  time.Time
	lastFS   time.Time
	lastSecs int
	lastSave time.Time

	selftest bool
	ticks    int
	failure  string
}

var theApp *app

func cfgPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "FocusBuddy", "config.json")
}

// oldCfgPath is where versions before the rename kept the settings.
func oldCfgPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Lumio", "FocusBuddy", "config.json")
}

func today() string { return time.Now().Format("2006-01-02") }

func (a *app) loadConfig() {
	migrateAutorun()
	_, _ = migrate.CopyOnce(oldCfgPath(), cfgPath())
	a.cfg = Config{Scale: 1.0, Timer: buddy.DefaultSettings()}
	if b, err := os.ReadFile(cfgPath()); err == nil {
		_ = json.Unmarshal(b, &a.cfg)
	}
	if math.IsNaN(a.cfg.Scale) || math.IsInf(a.cfg.Scale, 0) || a.cfg.Scale < 0.4 || a.cfg.Scale > 3 {
		a.cfg.Scale = 1.0
	}
	if a.cfg.Kind < 0 || a.cfg.Kind >= int(buddy.NumKinds) {
		a.cfg.Kind = 0
	}
	t := &a.cfg.Timer
	if t.FocusMin < 1 || t.FocusMin > 99 || t.BreakMin < 1 || t.BreakMin > 99 || t.LongMin < 1 || t.LongMin > 99 || t.WaterMin < 0 || t.WaterMin > 1440 || t.StretchMin < 0 || t.StretchMin > 1440 || t.Cycles < 1 || t.Cycles > 8 {
		a.cfg.Timer = buddy.DefaultSettings()
	}
	if a.cfg.Stats.Date != today() {
		a.cfg.Stats = buddy.Stats{Date: today()}
	}
}

func (a *app) saveConfig() {
	if a.selftest {
		return
	}
	a.cfg.Timer = a.model.Set
	a.cfg.Stats = a.model.Stats
	p := cfgPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	_ = os.WriteFile(p, b, 0o644)
}

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// Run starts the overlay and blocks until the user quits.
func Run(version string, scale float64, selftest bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	pSetProcessDPIAware.Call()
	mname := `Local\FocusBuddySingleton`
	if selftest {
		mname += "Test"
	}
	h, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(u16(mname))))
	if h == 0 {
		return fmt.Errorf("mutex: %w", err)
	}
	defer windows.CloseHandle(windows.Handle(h))
	if err == windows.ERROR_ALREADY_EXISTS {
		return nil
	}

	a := &app{version: version, last: time.Now(), interval: 50, selftest: selftest, lastSecs: -1}
	theApp = a
	a.loadConfig()
	if selftest {
		a.cfg = Config{Scale: 1, Timer: buddy.DefaultSettings()}
	}
	if !math.IsNaN(scale) && !math.IsInf(scale, 0) && scale > 0 {
		a.cfg.Scale = math.Max(.4, math.Min(3, scale))
	}
	a.model = buddy.NewModel(time.Now().UnixNano(), buddy.Kind(a.cfg.Kind), a.cfg.Timer)
	a.model.Stats = a.cfg.Stats
	a.rend = buddy.NewRenderer(1, a.cfg.Scale)
	a.taskbar = uint32(a.regMsg("TaskbarCreated"))

	inst, _, _ := pGetModuleHandle.Call(0)
	cur, _, _ := pLoadCursor.Call(0, 32649)
	cls := u16("FocusBuddyWindow")
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: syscall.NewCallback(wndProc), Instance: inst, Cursor: cur, ClassName: cls}
	if r, _, e := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %w", e)
	}
	ex := uintptr(wsExLayered | wsExTopmost | wsExToolWindow | wsExNoActivate)
	if a.cfg.Lock {
		ex |= wsExTransp
	}
	hwnd, _, e := pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("Focus Buddy"))), wsPopup,
		0, 0, uintptr(a.rend.W), uintptr(a.rend.H), 0, 0, inst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", e)
	}
	a.hwnd = hwnd
	if err := a.makeSurface(); err != nil {
		pDestroyWindow.Call(hwnd)
		return err
	}
	defer a.freeSurface()
	a.placeInitial()
	a.draw()
	pShowWindow.Call(hwnd, swShowNoActivate)
	a.addTray()
	pSetTimer.Call(hwnd, timerID, uintptr(a.interval), 0)

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	a.delTray()
	if a.failure != "" {
		return fmt.Errorf("selftest failed: %s", a.failure)
	}
	return nil
}

func (a *app) regMsg(s string) uintptr {
	r, _, _ := pRegisterWindowMsg.Call(uintptr(unsafe.Pointer(u16(s))))
	return r
}

func (a *app) freeSurface() {
	if a.memDC != 0 {
		pSelectObject.Call(a.memDC, a.oldBmp)
		pDeleteObject.Call(a.dib)
		pDeleteDC.Call(a.memDC)
		a.memDC = 0
		a.dib = 0
		a.oldBmp = 0
		a.bits = nil
	}
}
func (a *app) makeSurface() error {
	a.freeSurface()
	screen, _, _ := pGetDC.Call(0)
	a.memDC, _, _ = pCreateCompatibleDC.Call(screen)
	if a.memDC == 0 {
		pReleaseDC.Call(0, screen)
		return fmt.Errorf("CreateCompatibleDC failed")
	}
	bi := bitmapInfoHeader{Size: 40, Width: int32(a.rend.W), Height: -int32(a.rend.H), Planes: 1, BitCount: 32}
	var ptr unsafe.Pointer
	a.dib, _, _ = pCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&ptr)), 0, 0)
	pReleaseDC.Call(0, screen)
	if a.dib == 0 || ptr == nil {
		pDeleteDC.Call(a.memDC)
		a.memDC = 0
		return fmt.Errorf("CreateDIBSection failed")
	}
	a.oldBmp, _, _ = pSelectObject.Call(a.memDC, a.dib)
	n := a.rend.W * a.rend.H * 4
	a.bits = unsafe.Slice((*byte)(ptr), n)
	a.prev = make([]byte, n)
	return nil
}

func (a *app) placeInitial() {
	var wa rect
	pSystemParametersInf.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	vx, _, _ := pGetSystemMetrics.Call(76)
	vy, _, _ := pGetSystemMetrics.Call(77)
	vw, _, _ := pGetSystemMetrics.Call(78)
	vh, _, _ := pGetSystemMetrics.Call(79)
	x := wa.Right - int32(a.rend.W) - 24
	y := wa.Bottom - int32(a.rend.H)
	if a.cfg.Set {
		cx, cy := a.cfg.X+int32(a.rend.W)/2, a.cfg.Y+int32(a.rend.H)/2
		if cx >= int32(vx) && cx < int32(vx)+int32(vw) && cy >= int32(vy) && cy < int32(vy)+int32(vh) {
			x, y = a.cfg.X, a.cfg.Y
		}
	}
	pSetWindowPos.Call(a.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(a.rend.W), uintptr(a.rend.H), swpNoActivate)
}

func (a *app) draw() {
	img := a.rend.Render(a.model.Scene())
	px := img.Pix
	for i := 0; i+3 < len(px); i += 4 {
		a.bits[i], a.bits[i+1], a.bits[i+2], a.bits[i+3] = px[i+2], px[i+1], px[i], px[i+3]
	}
	if bytes.Equal(a.bits, a.prev) {
		return
	}
	copy(a.prev, a.bits)
	screen, _, _ := pGetDC.Call(0)
	sz := size{int32(a.rend.W), int32(a.rend.H)}
	src := point{}
	bf := blendFunction{BlendOp: acSrcOver, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	ok, _, _ := pUpdateLayeredWindow.Call(a.hwnd, screen, 0, uintptr(unsafe.Pointer(&sz)), a.memDC,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bf)), ulwAlpha)
	pReleaseDC.Call(0, screen)
	if ok == 0 && a.selftest {
		a.failure = "UpdateLayeredWindow failed"
	}
}

func (a *app) dragStep() {
	if !a.pressed {
		return
	}
	st, _, _ := pGetAsyncKeyState.Call(0x01)
	var c point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&c)))
	dx, dy := c.X-a.dragFrom.X, c.Y-a.dragFrom.Y
	if !a.dragging && (dx > 4 || dx < -4 || dy > 4 || dy < -4) {
		a.dragging = true
	}
	if a.dragging {
		pSetWindowPos.Call(a.hwnd, 0, uintptr(a.posAtDn.Left+dx), uintptr(a.posAtDn.Top+dy), 0, 0, swpNoSize|swpNoActivate|swpNoZOrder)
	}
	if st&0x8000 == 0 {
		a.pressed = false
		if a.dragging {
			var r rect
			pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
			a.cfg.X, a.cfg.Y, a.cfg.Set = r.Left, r.Top, true
			a.saveConfig()
		} else {
			if msg := a.model.Click(); msg != "" {
				a.balloon("Focus Buddy", msg, false)
			}
			a.saveConfig()
		}
	}
}

func fullscreenApp() bool {
	var st int32
	hr, _, _ := pQueryNotifState.Call(uintptr(unsafe.Pointer(&st)))
	if hr != 0 {
		return false
	}
	return st == 2 || st == 3 || st == 4
}

// announce shows a tray balloon and plays the system sound.
func (a *app) announce(e buddy.Event) {
	if !a.selftest && !a.cfg.NoSound {
		pMessageBeep.Call(0x40)
	}
	a.balloon(e.Title, e.Text, true)
	a.saveConfig()
}

func (a *app) balloon(title, text string, _ bool) {
	if a.selftest {
		return
	}
	nd := a.trayData()
	nd.Flags |= nifInfo
	t, _ := windows.UTF16FromString(text)
	copy(nd.Info[:len(nd.Info)-1], t)
	tt, _ := windows.UTF16FromString(title)
	copy(nd.InfoTitle[:len(nd.InfoTitle)-1], tt)
	nd.InfoFlags = 1 // NIIF_INFO
	pShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&nd)))
}

func (a *app) tick() {
	a.dragStep()
	now := time.Now()
	dt := now.Sub(a.last).Seconds()
	if dt > 5 { // the PC slept: do not fast-forward the timer through the gap
		dt = 0.05
	}
	a.last = now
	if a.selftest {
		dt = 0.4
	}
	if !a.selftest && a.model.Stats.Date != today() {
		a.model.Stats = buddy.Stats{Date: today()}
		a.saveConfig()
	}
	for _, e := range a.model.Update(dt) {
		a.announce(e)
	}
	if !a.selftest && now.Sub(a.lastFS) > time.Second {
		a.lastFS = now
		if fs := !a.cfg.KeepInGame && fullscreenApp(); fs != a.hidden {
			a.hidden = fs
			if fs {
				pShowWindow.Call(a.hwnd, swHide)
			} else {
				pShowWindow.Call(a.hwnd, swShowNoActivate)
				a.prev = make([]byte, len(a.prev))
			}
		}
	}
	if !a.hidden {
		a.draw()
	}
	if a.selftest {
		a.selfStep()
		return
	}
	iv := a.model.IntervalMS()
	if a.hidden {
		iv = 500
	}
	if iv != a.interval {
		a.interval = iv
		pSetTimer.Call(a.hwnd, timerID, uintptr(iv), 0)
	}
	if now.Sub(a.lastSave) > time.Minute && a.model.Mode() != buddy.Idle {
		a.lastSave = now
		a.saveConfig()
	}
	if !a.hidden && now.Sub(a.lastTop) > 3*time.Second {
		a.lastTop = now
		pSetWindowPos.Call(a.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
}

// selfStep drives --selftest: a one-minute focus, a break, the reminders, every pet.
func (a *app) selfStep() {
	a.ticks++
	switch a.ticks {
	case 5:
		a.model.Set.FocusMin, a.model.Set.BreakMin, a.model.Set.LongMin = 1, 1, 1
		a.model.Set.WaterMin, a.model.Set.StretchMin = 1, 0
		a.model.Start()
	case 200: // 80 s of fake time: the focus minute is over and a break runs; water is due
		if a.model.Stats.Sessions != 1 || a.model.Mode() == buddy.Focus || !a.model.WaterDue() {
			a.failure = fmt.Sprintf("timer logic wrong: sessions=%d mode=%d water=%v", a.model.Stats.Sessions, a.model.Mode(), a.model.WaterDue())
		}
		a.model.Click()
		if a.model.Stats.Cups != 1 {
			a.failure = "water click not counted"
		}
	}
	if a.ticks >= 210 && a.ticks < 370 && a.ticks%20 == 0 {
		a.cfg.Kind = (a.cfg.Kind + 1) % int(buddy.NumKinds)
		a.model.Kind = buddy.Kind(a.cfg.Kind)
	}
	if a.ticks == 420 {
		n := 0
		for i := 3; i < len(a.bits); i += 4 {
			if a.bits[i] > 0 {
				n++
			}
		}
		if n < 5000 {
			a.failure = fmt.Sprintf("only %d painted pixels", n)
		}
		fmt.Printf("selftest: %d frames, %d painted pixels, sessions %d, cups %d\n", a.ticks, n, a.model.Stats.Sessions, a.model.Stats.Cups)
		pPostMessage.Call(a.hwnd, wmClose, 0, 0)
	}
	if a.ticks <= 420 && a.interval != 8 {
		a.interval = 8
		pSetTimer.Call(a.hwnd, timerID, 8, 0)
	}
}

func wndProc(hwnd, m, wParam, lParam uintptr) uintptr {
	a := theApp
	if a != nil {
		switch uint32(m) {
		case wmTimer:
			a.tick()
			return 0
		case wmLButtonDown:
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&a.dragFrom)))
			pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&a.posAtDn)))
			a.dragging, a.pressed = false, true
			return 0
		case wmLButtonUp:
			a.dragStep()
			return 0
		case wmRButtonUp:
			a.showMenu()
			return 0
		case wmCommand:
			a.command(int(wParam & 0xffff))
			return 0
		case trayMsg:
			switch uint32(lParam & 0xffff) {
			case wmLButtonUp:
				a.model.Click()
				a.saveConfig()
			case wmRButtonUp:
				a.showMenu()
			}
			return 0
		case wmClose, wmEndSession:
			a.saveConfig()
			pDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			pPostQuitMessage.Call(0)
			return 0
		}
		if a.taskbar != 0 && uint32(m) == a.taskbar {
			a.addTray()
			return 0
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wParam, lParam)
	return r
}

func (a *app) autorunOn() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

func (a *app) setAutorun(on bool) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if on {
		if exe, err := os.Executable(); err == nil {
			_ = k.SetStringValue(runValue, `"`+exe+`"`)
			_ = k.DeleteValue(oldRunValue)
		}
	} else {
		_ = k.DeleteValue(runValue)
		_ = k.DeleteValue(oldRunValue)
	}
}

func (a *app) showMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	add := func(m uintptr, flags uintptr, id uintptr, text string) {
		pAppendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(u16(text))))
	}
	chk := func(on bool) uintptr {
		if on {
			return mfString | mfChecked
		}
		return mfString
	}
	sub := func(title string, fill func(m uintptr)) {
		m, _, _ := pCreatePopupMenu.Call()
		fill(m)
		add(menu, mfPopup, m, title)
	}
	st := a.model.Stats
	add(menu, mfString|mfGrayed, 0, fmt.Sprintf("Today: %d focus sessions, %d cups of water, %d stretches", st.Sessions, st.Cups, st.Stretch))
	add(menu, mfSeparator, 0, "")
	switch a.model.Mode() {
	case buddy.Idle:
		add(menu, mfString, idStart, "Start focus session")
	default:
		pl := "Pause"
		if a.model.Paused() {
			pl = "Resume"
		}
		add(menu, mfString, idStart, pl)
		add(menu, mfString, idSkip, "Skip to next phase")
		add(menu, mfString, idReset, "Stop and reset")
	}
	if a.model.WaterDue() {
		add(menu, mfString, idDrink, "I drank water")
	}
	if a.model.StretchDue() {
		add(menu, mfString, idStretched, "I stretched")
	}
	add(menu, mfSeparator, 0, "")
	sub("Timer preset", func(m uintptr) {
		for i, p := range presets {
			on := a.model.Set.FocusMin == p.Focus && a.model.Set.BreakMin == p.Brk && a.model.Set.LongMin == p.Lg
			add(m, chk(on), uintptr(idPresetBase+i), p.Name)
		}
		add(m, mfSeparator, 0, "")
		add(m, chk(a.model.Set.AutoNext), idAuto, "Start the next phase automatically")
	})
	sub("Water reminder", func(m uintptr) {
		for i, v := range waterChoices {
			t := "Off"
			if v > 0 {
				t = fmt.Sprintf("Every %d minutes", v)
			}
			add(m, chk(a.model.Set.WaterMin == v), uintptr(idWaterBase+i), t)
		}
	})
	sub("Stretch reminder", func(m uintptr) {
		for i, v := range stretchChoices {
			t := "Off"
			if v > 0 {
				t = fmt.Sprintf("Every %d minutes", v)
			}
			add(m, chk(a.model.Set.StretchMin == v), uintptr(idStrBase+i), t)
		}
	})
	sub("Buddy", func(m uintptr) {
		for k := 0; k < int(buddy.NumKinds); k++ {
			add(m, chk(a.cfg.Kind == k), uintptr(idKindBase+k), buddy.Names[k])
		}
	})
	sub("Size", func(m uintptr) {
		for i, s := range sizes {
			add(m, chk(s.Scale == a.cfg.Scale), uintptr(idSizeBase+i), s.Name)
		}
	})
	add(menu, mfSeparator, 0, "")
	add(menu, chk(!a.cfg.NoSound), idSound, "Play a sound with reminders")
	add(menu, chk(!a.cfg.KeepInGame), idFullscreen, "Hide in full-screen games and videos")
	add(menu, chk(a.cfg.Lock), idLock, "Click-through (buddy ignores the mouse)")
	add(menu, chk(a.autorunOn()), idAutorun, "Start with Windows")
	add(menu, mfString, idGitHub, "Focus Buddy on GitHub")
	add(menu, mfSeparator, 0, "")
	add(menu, mfString, idQuit, "Quit")

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(a.hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
	pPostMessage.Call(a.hwnd, 0, 0, 0)
	pDestroyMenu.Call(menu)
	if cmd != 0 {
		a.command(int(cmd))
	}
}

const idSound = 73

func (a *app) command(id int) {
	switch {
	case id == idStart:
		if a.model.Mode() == buddy.Idle {
			a.model.Start()
		} else {
			a.model.TogglePause()
		}
	case id == idSkip:
		a.model.Skip()
	case id == idReset:
		a.model.Reset()
	case id == idDrink:
		a.model.Drink()
	case id == idStretched:
		a.model.Stretch()
	case id == idAuto:
		a.model.Set.AutoNext = !a.model.Set.AutoNext
	case id == idSound:
		a.cfg.NoSound = !a.cfg.NoSound
	case id == idAutorun:
		a.setAutorun(!a.autorunOn())
	case id == idGitHub:
		pShellExecute.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(repoURL))), 0, 0, 1)
	case id == idQuit:
		pPostMessage.Call(a.hwnd, wmClose, 0, 0)
	case id == idFullscreen:
		a.cfg.KeepInGame = !a.cfg.KeepInGame
	case id == idLock:
		a.cfg.Lock = !a.cfg.Lock
		ex, _, _ := pGetWindowLongPtr.Call(a.hwnd, gwlEx)
		if a.cfg.Lock {
			ex |= wsExTransp
		} else {
			ex &^= wsExTransp
		}
		pSetWindowLongPtr.Call(a.hwnd, gwlEx, ex)
	case id >= idKindBase && id < idKindBase+int(buddy.NumKinds):
		a.cfg.Kind = id - idKindBase
		a.model.Kind = buddy.Kind(a.cfg.Kind)
	case id >= idPresetBase && id < idPresetBase+len(presets):
		p := presets[id-idPresetBase]
		a.model.Set.FocusMin, a.model.Set.BreakMin, a.model.Set.LongMin = p.Focus, p.Brk, p.Lg
		if a.model.Mode() == buddy.Idle {
			a.model.Reset()
		}
	case id >= idWaterBase && id < idWaterBase+len(waterChoices):
		a.model.Set.WaterMin = waterChoices[id-idWaterBase]
	case id >= idStrBase && id < idStrBase+len(stretchChoices):
		a.model.Set.StretchMin = stretchChoices[id-idStrBase]
	case id >= idSizeBase && id < idSizeBase+len(sizes):
		a.cfg.Scale = sizes[id-idSizeBase].Scale
		a.rebuild()
	}
	a.saveConfig()
}

func (a *app) rebuild() {
	var r rect
	pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	oldW, oldH := int32(a.rend.W), int32(a.rend.H)
	a.rend = buddy.NewRenderer(1, a.cfg.Scale)
	if err := a.makeSurface(); err != nil {
		a.failure = err.Error()
		pPostMessage.Call(a.hwnd, wmClose, 0, 0)
		return
	}
	nx := r.Left + oldW/2 - int32(a.rend.W)/2
	ny := r.Top + oldH - int32(a.rend.H)
	pSetWindowPos.Call(a.hwnd, hwndTopmost, uintptr(nx), uintptr(ny), uintptr(a.rend.W), uintptr(a.rend.H), swpNoActivate)
	if !a.selftest {
		a.cfg.X, a.cfg.Y, a.cfg.Set = nx, ny, true
	}
	a.draw()
}

func (a *app) trayData() notifyIconData {
	nd := notifyIconData{Hwnd: a.hwnd, ID: 1, Flags: nifMessage | nifIcon | nifTip, CallbackMessage: trayMsg, Icon: a.icon}
	nd.Size = uint32(unsafe.Sizeof(nd))
	tip, _ := windows.UTF16FromString("Focus Buddy")
	copy(nd.Tip[:], tip)
	return nd
}

func (a *app) addTray() {
	if a.icon == 0 {
		a.icon = makeIcon(buddy.Icon(32))
	}
	nd := a.trayData()
	pShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&nd)))
}

func (a *app) delTray() {
	nd := a.trayData()
	pShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&nd)))
	if a.icon != 0 {
		pDestroyIcon.Call(a.icon)
	}
}

// makeIcon builds an HICON from a premultiplied RGBA image.
func makeIcon(img *image.RGBA) uintptr {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	bi := bitmapInfoHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var ptr unsafe.Pointer
	color, _, _ := pCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&ptr)), 0, 0)
	if color == 0 {
		return 0
	}
	bits := unsafe.Slice((*byte)(ptr), w*h*4)
	px := img.Pix
	for i := 0; i+3 < len(px); i += 4 {
		bits[i], bits[i+1], bits[i+2], bits[i+3] = px[i+2], px[i+1], px[i], px[i+3]
	}
	mask, _, _ := pCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	ii := iconInfo{FIcon: 1, MaskBmp: mask, Color: color}
	icon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(color)
	pDeleteObject.Call(mask)
	return icon
}

// migrateAutorun copies the startup entry of older versions (the old value
// name) to the new name once. It never overwrites the new value and leaves
// the old one in place; switching Start with Windows off or on removes it.
func migrateAutorun() {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_, _ = migrate.CopyValueOnce(
		func(n string) (string, bool) { v, _, err := k.GetStringValue(n); return v, err == nil },
		func(n, v string) error { return k.SetStringValue(n, v) },
		oldRunValue, runValue)
}
