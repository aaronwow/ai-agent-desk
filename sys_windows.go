package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// tryLock 占住一个文件，程序退出或崩溃时系统会自动放开。锁在很靠后的位置，内容仍可读。
func tryLock(f *os.File) bool {
	at := &windows.Overlapped{Offset: 1 << 30}
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, at) == nil
}

func shell(line string) *exec.Cmd {
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /d /s /c "` + line + `"`}
	return cmd
}

func killTree(cmd *exec.Cmd) error {
	return exec.Command("taskkill", "/t", "/f", "/pid", fmt.Sprint(cmd.Process.Pid)).Run()
}

// clicked 判断是不是双击打开的：这时控制台里只有本程序。
func clicked() bool {
	var ids [4]uint32
	n, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 4)
	return n == 1
}

func browse(url string) { exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start() }
