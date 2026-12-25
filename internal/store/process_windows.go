package store

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"syscall"
	"unsafe"
)

// Assign the suspended parser before it can read data or launch child processes.
func startParser(cmd *exec.Cmd) (func(), error) {
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return nil, e
	}
	closeJob := func() { _ = windows.CloseHandle(job) }
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	limits.JobMemoryLimit = 1 << 30
	_, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if e != nil {
		closeJob()
		return nil, e
	}
	// JOB_OBJECT_CPU_RATE_CONTROL_ENABLE | HARD_CAP, in 1/100 percent.
	rate := [2]uint32{1 | 4, 5000}
	_, e = windows.SetInformationJobObject(job, windows.JobObjectCpuRateControlInformation, uintptr(unsafe.Pointer(&rate)), uint32(unsafe.Sizeof(rate)))
	if e != nil {
		closeJob()
		return nil, e
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_SUSPENDED | windows.BELOW_NORMAL_PRIORITY_CLASS}
	if e = cmd.Start(); e != nil {
		closeJob()
		return nil, e
	}
	pid := uint32(cmd.Process.Pid)
	if e = assignAndResume(job, pid); e != nil {
		_ = cmd.Process.Kill()
		closeJob()
		_ = cmd.Wait()
		return nil, e
	}
	return closeJob, nil
}
func assignAndResume(job windows.Handle, pid uint32) error {
	p, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if e != nil {
		return e
	}
	defer func() { _ = windows.CloseHandle(p) }()
	if e = windows.AssignProcessToJobObject(job, p); e != nil {
		return e
	}
	h, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if e != nil {
		return e
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var thread windows.ThreadEntry32
	thread.Size = uint32(unsafe.Sizeof(thread))
	for e = windows.Thread32First(h, &thread); e == nil; e = windows.Thread32Next(h, &thread) {
		if thread.OwnerProcessID != pid {
			continue
		}
		t, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, thread.ThreadID)
		if err != nil {
			return err
		}
		_, err = windows.ResumeThread(t)
		_ = windows.CloseHandle(t)
		return err
	}
	return e
}
