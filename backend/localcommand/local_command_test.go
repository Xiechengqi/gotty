package localcommand

import (
	"bufio"
	"bytes"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNewFactory(t *testing.T) {
	factory, err := NewFactory("/bin/false", []string{}, &Options{CloseSignal: 123, CloseTimeout: 321})
	if err != nil {
		t.Errorf("NewFactory() returned error")
		return
	}
	if factory.command != "/bin/false" {
		t.Errorf("factory.command = %v, expected %v", factory.command, "/bin/false")
	}
	if !reflect.DeepEqual(factory.argv, []string{}) {
		t.Errorf("factory.argv = %v, expected %v", factory.argv, []string{})
	}
	if !reflect.DeepEqual(factory.options, &Options{CloseSignal: 123, CloseTimeout: 321}) {
		t.Errorf("factory.options = %v, expected %v", factory.options, &Options{})
	}

	slave, _ := factory.New(nil, nil)
	lcmd := slave.(*LocalCommand)
	if lcmd.closeSignal != 123 {
		t.Errorf("lcmd.closeSignal = %v, expected %v", lcmd.closeSignal, 123)
	}
	if lcmd.closeTimeout != time.Second*321 {
		t.Errorf("lcmd.closeTimeout = %v, expected %v", lcmd.closeTimeout, time.Second*321)
	}
}

func TestFactoryNew(t *testing.T) {
	factory, err := NewFactory("/bin/cat", []string{}, &Options{})
	if err != nil {
		t.Errorf("NewFactory() returned error")
		return
	}

	slave, err := factory.New(nil, nil)
	if err != nil {
		t.Errorf("factory.New() returned error")
		return
	}

	writeBuf := []byte("foobar\n")
	n, err := slave.Write(writeBuf)
	if err != nil {
		t.Errorf("write() failed: %v", err)
		return
	}
	if n != 7 {
		t.Errorf("Unexpected write length. n = %d, expected n = %d", n, 7)
		return
	}

	// Local echo is on, so we get the output twice:
	// Once because we're "typing" it, and once more
	// repeated back to us by `cat`. Also, \r\n
	// because we're a terminal.
	expectedBuf := []byte("foobar\r\nfoobar\r\n")
	readBuf := make([]byte, 1024)
	var totalRead int
	for totalRead < 16 {
		n, err = slave.Read(readBuf[totalRead:])
		if err != nil {
			t.Errorf("read() failed: %v", err)
			return
		}
		totalRead += n
	}
	if totalRead != 16 {
		t.Errorf("Unexpected read length. totalRead = %d, expected totalRead = %d", totalRead, 16)
		return
	}
	if !bytes.Equal(readBuf[:totalRead], expectedBuf) {
		t.Errorf("unexpected output from slave: got %v, expected %v", readBuf[:totalRead], expectedBuf)
	}
	err = slave.Close()
	if err != nil {
		t.Errorf("close() failed: %v", err)
		return
	}

}

func TestShellHome(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	work, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(work, "user home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENV", "")
	t.Setenv("PS1", "")
	for _, tc := range []struct {
		name, home, wantDir string
		args                []string
	}{
		{"interactive", home, home, nil},
		{"missing directory", filepath.Join(work, "missing"), work, nil},
		{"script", home, work, []string{"-c", "exec /bin/sh"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", tc.home)
			cmd, err := New("/bin/sh", tc.args, nil, WithCloseSignal(syscall.SIGHUP), WithCloseTimeout(time.Second))
			if err != nil {
				t.Fatal(err)
			}
			defer cmd.Close()
			if err := cmd.pty.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := cmd.Write([]byte("printf '\\nresult=%s|%s|%s\\n' \"$HOME\" \"$PWD\" \"$(pwd -P)\"\n")); err != nil {
				t.Fatal(err)
			}
			scanner := bufio.NewScanner(cmd)
			for scanner.Scan() {
				if got := scanner.Text(); strings.HasPrefix(got, "result=") {
					want := "result=" + tc.home + "|" + tc.wantDir + "|" + tc.wantDir
					if got != want {
						t.Fatalf("got %q, want %q", got, want)
					}
					return
				}
			}
			t.Fatalf("no shell output: %v", scanner.Err())
		})
	}
}

func TestMissingHome(t *testing.T) {
	t.Setenv("HOME", "")
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		t.Skip("no home directory for current user")
	}
	cmd, err := New("/bin/cat", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cmd.Close()
	for _, entry := range cmd.cmd.Environ() {
		if entry == "HOME="+u.HomeDir {
			return
		}
	}
	t.Fatalf("expected child HOME=%s", u.HomeDir)
}
