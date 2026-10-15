package account

import (
	"os/exec"
	"runtime"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

// The system browser, never an embedded webview: Google blocks OAuth in
// embedded views, and it is the right call regardless — the user can see the
// real URL and use their existing session and password manager.
func openBrowser(target string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		// The empty string is rundll's window-title argument. Without it a URL
		// containing spaces is taken as the title and nothing opens.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}

	if err := cmd.Start(); err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not open your browser")
	}

	// Release, not Wait: on some desktops the launcher stays alive as long as
	// the browser does, and waiting would block sign-in until the browser quits.
	return cmd.Process.Release()
}
