//go:build windows

package desktop

import (
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	pack "github.com/mohamed-rekiba/laravel-pack"
)

// listenLocal listens on the named pipe \\.\pipe\<identifier>-<SID>. The
// names of pipes are the same for each user of the computer, so the name
// holds the user's SID. The pipe's ACL gives access to that SID alone, so
// only the user's programs can connect.
func listenLocal(app *pack.App) (net.Listener, func(), error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	sid := user.User.Sid.String()
	listener, err := winio.ListenPipe(`\\.\pipe\`+app.Config.Identifier+"-"+sid, &winio.PipeConfig{
		// D:P is a protected DACL. GA is full access, for the user alone.
		SecurityDescriptor: "D:P(A;;GA;;;" + sid + ")",
	})
	if err != nil {
		return nil, nil, err
	}
	return listener, func() {}, nil
}
