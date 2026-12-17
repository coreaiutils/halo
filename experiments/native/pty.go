//go:build nativeprobe && (darwin || linux) && cgo

package native

/*
#cgo linux LDFLAGS: -lutil
#ifdef __linux__
#include <pty.h>
#else
#include <util.h>
#endif
static int terminal(int *master,int *slave){
 struct winsize size = {.ws_row=42,.ws_col=142};
 return openpty(master,slave,NULL,NULL,&size);
}
*/
import "C"

import (
	"os"
	"testing"
)

func terminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	var master, slave C.int
	if n, err := C.terminal(&master, &slave); n != 0 {
		t.Fatal(err)
	}
	return os.NewFile(uintptr(master), "master"), os.NewFile(uintptr(slave), "slave")
}
