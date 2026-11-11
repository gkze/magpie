//go:build !nogui

package gui

import (
	"fmt"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/yetone/magpie/internal/settings"
)

// mainMacWindow: the main window's Mac options. A window belongs to the
// Space it was last shown on, and showing it again takes the user there; one
// first shown while another app was full screen (a restart to update, with
// the user in that app) belonged to that app's Space from then on, and every
// Open went back to it. It moves to the Space the user is on whenever it is
// shown instead, and can still be made full screen itself, when it isn't
// moved (showHere). Once shown it
// stays on its Space (showHere), so a click on the Dock icon goes to it there
// (reopenMain).
//
// The window takes the page's theme from the start (macAppearance), so the
// title bar and traffic lights are drawn for it before the page paints.
func mainMacWindow(theme string) application.MacWindow {
	return application.MacWindow{
		Appearance: macAppearance(theme),
		// no InvisibleTitleBarHeight: that strip drags from anywhere in
		// it, tabs included; the header marks what drags instead. In
		// the design of macOS 26 its toolbar is taken off once it has
		// placed the traffic lights, and in the earlier one made unified,
		// which centres them level with the logo (plainTitlebar)
		TitleBar: application.MacTitleBarHiddenInset,
		CollectionBehavior: application.MacWindowCollectionBehaviorMoveToActiveSpace |
			application.MacWindowCollectionBehaviorFullScreenPrimary,
	}
}

// windowTheme is the theme the main window and its page are drawn in:
// MAGPIE_THEME's (light or dark, for screenshots), which holds it whatever
// is saved, else the saved one.
func windowTheme() (theme string, forced bool) {
	if t := os.Getenv("MAGPIE_THEME"); t != "" {
		return t, true
	}
	return settings.Shared().Theme, false
}

// macAppearance is the Mac window's appearance for a theme (settings'
// system | light | dark): light or dark mode's own for a theme of the page's
// own, so a light page in a dark Mac doesn't get dark mode's traffic lights
// over it, and the Mac's (the default) for system or a theme it doesn't know.
// The webview takes prefers-color-scheme from the window's appearance, so a
// page that follows the Mac keeps following it only in a window that does.
// The window opens with it (mainMacWindow) and follows it (followTheme).
func macAppearance(theme string) application.MacAppearanceType {
	switch theme {
	case "light":
		return application.NSAppearanceNameAqua
	case "dark":
		return application.NSAppearanceNameDarkAqua
	}
	return application.DefaultAppearance
}

// mainFrameless: the main window on Windows has no title bar of its own.
// The page's header is its title bar, as on the Mac, so a wallpaper or the
// page's colour runs to the top of the window instead of under a separate
// strip (258a14 on X); the page draws minimise, maximise and close
// (#wincap). Wails keeps the frame's styles, so the window still snaps,
// casts its shadow and has rounded corners on Windows 11.
func mainFrameless(goos string) bool { return goos == "windows" }

// captionJS tells the page whether the window is maximised, and keeps
// Wails' resize edges inside the page off while it is. A frameless window
// is resized by those edges (SM_CYSIZEFRAME pixels, Wails' drag.ts), which
// Wails arms whenever the window is resizable; maximised, they would take
// the top-right pixel from Close and the top row from the header's drag.
// Wails turns them on again once its script is ready, which may come
// before this or after, so its switch is wrapped once and remembers what
// it was last asked.
func captionJS(maximised bool) string {
	return fmt.Sprintf(`(()=>{const m=%t;window.magpieMaximised=m;const w=window._wails;`+
		`if(w&&typeof w.setResizable==="function"){if(!w.setResizable.edges){const f=w.setResizable,g=v=>{g.on=v;f(!!v&&!window.magpieMaximised)};g.edges=true;g.on=true;w.setResizable=g}w.setResizable(w.setResizable.on)}`+
		`if(typeof window.magpieCaption==="function")window.magpieCaption(m)})();`, maximised)
}

type closeAction int

const (
	closeHide            closeAction = iota // hide the window now
	closeLeaveFullscreen                    // leave full screen, then hide it
)

// closeStep: what closing the main window does. A full-screen window on the
// Mac hidden as it is leaves its Space behind, black, with nothing in it; it
// leaves full screen first and is hidden once it has.
func closeStep(goos string, fullscreen bool) closeAction {
	if goos == "darwin" && fullscreen {
		return closeLeaveFullscreen
	}
	return closeHide
}

// mainClosedJS tells the page its window was closed: an account shown
// while Hide accounts is on (its eye) is hidden again, as each is shown for
// the window's session only (yogurt36 on Discord). The page stays loaded
// while the window is hidden, so it can't tell by itself.
const mainClosedJS = "window.hideAccounts?.closed?.()"

// hideMain hides the main window, and takes magpie out of the Dock if it is
// there only while the window is shown.
func (h *host) hideMain() {
	application.InvokeSync(func() {
		if h.main != nil {
			h.main.ExecJS(mainClosedJS)
			hideWebview(h.main)
		}
	})
	h.dock(settings.Load(), false)
}

// leaveFullscreenThenHide takes the closed full-screen window out of full
// screen; WindowDidExitFullScreen hides it. Should that never come (the
// system refused to leave), it is hidden after a while all the same.
func (h *host) leaveFullscreenThenHide() {
	h.closing.Store(true)
	application.InvokeSync(func() {
		if h.main != nil {
			h.main.UnFullscreen()
		}
	})
	time.AfterFunc(3*time.Second, func() {
		if h.closing.Swap(false) {
			application.InvokeAsync(h.hideMain)
		}
	})
}
