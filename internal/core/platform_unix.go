//go:build !windows

package core

import (
	"errors"
	"os"
	"syscall"
)

func dirLink(target, path string) error { return os.Symlink(target, path) }

func openLock(path string) (*os.File, func() error, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		if err == nil {
			err = problem("INVALID_LOCK", "配置锁必须是普通文件。")
		}
		return nil, nil, err
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = problem("BUSY", "另一个管理操作正在运行，请稍后重试。")
		}
		return nil, nil, err
	}
	return file, file.Close, nil
}

func processAlive(pid int) bool         { return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }
func replaceFile(from, to string) error { return os.Rename(from, to) }
