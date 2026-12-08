//go:build windows

package desktop

import (
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	pack "github.com/mohamed-rekiba/laravel-pack"
)

// listenLocal listens on the named pipe \\.\pipe\<identifier>. The pipe's ACL
// gives access to the user's SID alone, so only the user's programs can
// connect.
func listenLocal(app *pack.App) (net.Listener, func(), error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	listener, err := winio.ListenPipe(`\\.\pipe\`+app.Config.Identifier, &winio.PipeConfig{
		// D:P is a protected DACL. GA is full access, for the user alone.
		SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")",
	})
	if err != nil {
		return nil, nil, err
	}
	return listener, func() {}, nil
}
