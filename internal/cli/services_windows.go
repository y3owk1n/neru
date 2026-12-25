//go:build windows

package cli

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// On Windows the service is a Task Scheduler task with a logon trigger for the
// current user. A Run key can't report status, stop or restart.
//
// CGO is off, so this calls COM vtables directly, like
// internal/adapter/accessibility/native/windows does. The task goes to
// ITaskFolder::RegisterTask as XML, so only three COM objects are involved.
const (
	// serviceTaskPath is the task path, also what a user passes to
	// `schtasks /TN`.
	serviceTaskPath = `\Neru`

	// serviceTaskMarker goes in the task description. It marks a \Neru task
	// as ours to stop and delete.
	serviceTaskMarker = "Installed by `neru services install`"
)

// serviceTaskTemplate is the task definition Neru registers.
//
// Trigger and principal name the current user. ExecutionTimeLimit PT0S lifts
// the default three-day kill. Priority 4 is normal class with an above-normal
// main thread (the default 7 is below normal). RestartOnFailure matches
// launchd's KeepAlive and systemd's Restart=on-failure.
const serviceTaskTemplate = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Neru keyboard-driven mouse replacement daemon. ` + serviceTaskMarker + `. Neru rewrites this task on install and deletes it on uninstall.</Description>
    <URI>` + serviceTaskPath + `</URI>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>NERU_USER_ID</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>NERU_USER_ID</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>4</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>NERU_BINARY_PATH</Command>
      <Arguments>launch</Arguments>
    </Exec>
  </Actions>
</Task>`

// xmlTextEscaper escapes XML element text. A path like "A&B" would otherwise
// make the scheduler refuse the task.
var xmlTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// renderServiceTask fills the template with the binary path and user SID.
func renderServiceTask(binaryPath, userSID string) string {
	return strings.NewReplacer(
		"NERU_BINARY_PATH", xmlTextEscaper.Replace(binaryPath),
		"NERU_USER_ID", xmlTextEscaper.Replace(userSID),
	).Replace(serviceTaskTemplate)
}

// getBinaryPath resolves the running binary to a real path, since the task
// outlives the PATH or link used to install it.
func getBinaryPath() (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeConfigIOFailed, "failed to locate the neru binary")
	}

	resolved, err := filepath.EvalSymlinks(execPath)
	if err != nil {
		return "", derrors.Wrap(
			err,
			derrors.CodeConfigIOFailed,
			"failed to resolve the neru binary path",
		)
	}

	return resolved, nil
}

// currentUserSID returns the SID the task runs as. A SID survives an account
// rename.
func currentUserSID() (string, error) {
	current, err := user.Current()
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeInternal, "failed to look up the current user")
	}

	return current.Uid, nil
}

// COM plumbing for the Task Scheduler 2.0 API (taskschd.h).
var (
	modole32    = windows.NewLazySystemDLL("ole32.dll")
	modoleaut32 = windows.NewLazySystemDLL("oleaut32.dll")

	procCoInitializeEx   = modole32.NewProc("CoInitializeEx")
	procCoUninitialize   = modole32.NewProc("CoUninitialize")
	procCoCreateInstance = modole32.NewProc("CoCreateInstance")
	procSysFreeString    = modoleaut32.NewProc("SysFreeString")

	clsidTaskScheduler = guidMust("{0F87369F-A4E5-4CFC-BD3E-73E6154572DD}")
	iidITaskService    = guidMust("{2FABA4C7-4DA9-4013-9697-20CC3FD40F85}")
)

const (
	coinitMultithreaded = 0x0
	clsctxInprocServer  = 0x1

	hresultSOK         = 0
	hresultSFalse      = 1
	hresultChangedMode = 0x80010106 // RPC_E_CHANGED_MODE
	hresultNotFound    = 0x80070002 // HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND)

	// TASK_CREATE refuses to replace an existing task. Install checks first so
	// it can say who owns it.
	taskCreate = 0x2
	// TASK_LOGON_INTERACTIVE_TOKEN runs in the logged-on user's session, the
	// only one a desktop daemon can use.
	taskLogonInteractiveToken = 0x3

	// TASK_STATE values from get_State.
	taskStateUnknown  = 0
	taskStateDisabled = 1
	taskStateQueued   = 2
	taskStateReady    = 3
	taskStateRunning  = 4

	// Vtable slots. IUnknown holds 0 to 2 and IDispatch 3 to 6 on every
	// interface here. The rest follow the order in taskschd.h.
	vtRelease = 2

	vtServiceGetFolder = 7
	vtServiceConnect   = 10

	vtFolderGetTask      = 13
	vtFolderDeleteTask   = 15
	vtFolderRegisterTask = 16

	vtTaskGetState   = 9
	vtTaskGetEnabled = 10
	vtTaskPutEnabled = 11
	vtTaskRun        = 12
	vtTaskGetXML     = 20
	vtTaskStop       = 23
)

func guidMust(value string) windows.GUID {
	guid, err := windows.GUIDFromString(value)
	if err != nil {
		panic(err)
	}

	return guid
}

// variant is a VARIANT for 64-bit Windows. All of them here are VT_EMPTY and
// passed by value, which x64 and ARM64 pass as a pointer to a copy. The caller
// keeps the copy alive across the call.
type variant struct {
	vt       uint16
	reserved [3]uint16
	value    [2]uintptr
}

func (v *variant) ptr() uintptr {
	return uintptr(unsafe.Pointer(v))
}

// bstr is a BSTR in Go memory: a four-byte length prefix, UTF-16 text and a
// NUL, with the pointer at the text. The callee copies it, so no
// SysAllocString or free. runtime.KeepAlive holds it across the call.
type bstr struct {
	buf []uint16
}

const (
	// bstrPrefixUnits is the four-byte length prefix measured in UTF-16 units.
	bstrPrefixUnits = 2
	utf16UnitBytes  = 2
	bitsPerUint16   = 16
)

func newBSTR(value string) (bstr, error) {
	chars, err := windows.UTF16FromString(value)
	if err != nil {
		return bstr{}, derrors.Wrap(
			err,
			derrors.CodeInvalidInput,
			"failed to encode a string for the Task Scheduler",
		)
	}

	byteLen := uint32(len(chars)-1) * utf16UnitBytes // excludes the terminator
	buf := make([]uint16, bstrPrefixUnits+len(chars))
	buf[0] = uint16(byteLen)
	buf[1] = uint16(byteLen >> bitsPerUint16)
	copy(buf[bstrPrefixUnits:], chars)

	return bstr{buf: buf}, nil
}

func (b bstr) ptr() uintptr {
	return uintptr(unsafe.Pointer(&b.buf[bstrPrefixUnits]))
}

// readBSTR copies a BSTR the scheduler allocated into a Go string and frees it.
func readBSTR(value *uint16) string {
	if value == nil {
		return ""
	}

	text := windows.UTF16PtrToString(value)
	discardCall(procSysFreeString.Call(uintptr(unsafe.Pointer(value))))

	return text
}

// discardCall drops a COM call result. Release and free failures can't be
// acted on.
func discardCall(uintptr, uintptr, error) {}

// comCall invokes the method at vtable slot index on the COM object this.
//
// Out parameters in args are untracked uintptrs. A stack growth before
// SyscallN would move them. //go:uintptrescapes puts them on the heap for
// the call, like syscall.Proc.Call.
//
//go:uintptrescapes
func comCall(this unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(this)
	method := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))

	full := make([]uintptr, 0, len(args)+1)
	full = append(full, uintptr(this))
	full = append(full, args...)

	ret, _, _ := syscall.SyscallN(method, full...)

	return ret
}

func failed(hresult uintptr) bool {
	return int32(hresult) < 0
}

func release(object unsafe.Pointer) {
	if object != nil {
		comCall(object, vtRelease)
	}
}

// hresultError turns a failed COM call into an error with FormatMessage's
// text, which exists for SCHED_E_* and Win32 codes. Unknown codes keep the
// number.
func hresultError(attempt string, hresult uintptr) error {
	return derrors.Newf(
		derrors.CodeExecFailed,
		"failed to %s: %s (HRESULT 0x%08X)",
		attempt,
		windows.Errno(uint32(hresult)).Error(),
		uint32(hresult),
	)
}

// taskFolder is a connected ITaskService's root folder. It lives only inside
// withTaskFolder, on one locked OS thread.
type taskFolder struct {
	folder unsafe.Pointer
}

// withTaskFolder connects to the scheduler and runs body on its root folder.
// All COM work runs on one locked OS thread and nothing escapes the closure.
func withTaskFolder(body func(taskFolder) error) error {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	hresult, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)

	// S_OK and S_FALSE mean we own init and must CoUninitialize.
	// RPC_E_CHANGED_MODE means COM is already up in another mode.
	switch uint32(hresult) {
	case hresultSOK, hresultSFalse:
		defer func() { discardCall(procCoUninitialize.Call()) }()
	case hresultChangedMode:
	default:
		return hresultError("initialize COM", hresult)
	}

	var service unsafe.Pointer

	hresult, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidTaskScheduler)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidITaskService)),
		uintptr(unsafe.Pointer(&service)),
	)
	if failed(hresult) || service == nil {
		return hresultError("create the Task Scheduler service", hresult)
	}
	defer release(service)

	// Connect(serverName, user, domain, password), all empty: local machine,
	// current user.
	var connectArgs [4]variant

	hresult = comCall(
		service,
		vtServiceConnect,
		connectArgs[0].ptr(),
		connectArgs[1].ptr(),
		connectArgs[2].ptr(),
		connectArgs[3].ptr(),
	)
	runtime.KeepAlive(&connectArgs)

	if failed(hresult) {
		return hresultError("connect to the Task Scheduler service", hresult)
	}

	rootPath, err := newBSTR(`\`)
	if err != nil {
		return err
	}

	var folder unsafe.Pointer

	hresult = comCall(
		service,
		vtServiceGetFolder,
		rootPath.ptr(),
		uintptr(unsafe.Pointer(&folder)),
	)
	runtime.KeepAlive(rootPath)

	if failed(hresult) || folder == nil {
		return hresultError("open the Task Scheduler root folder", hresult)
	}
	defer release(folder)

	return body(taskFolder{folder: folder})
}

// getTask returns the registered task at path, and whether there is one. The
// caller releases a found task.
func (f taskFolder) getTask(path string) (unsafe.Pointer, bool, error) {
	taskPath, err := newBSTR(path)
	if err != nil {
		return nil, false, err
	}

	var task unsafe.Pointer

	hresult := comCall(f.folder, vtFolderGetTask, taskPath.ptr(), uintptr(unsafe.Pointer(&task)))
	runtime.KeepAlive(taskPath)

	if uint32(hresult) == hresultNotFound {
		return nil, false, nil
	}

	if failed(hresult) || task == nil {
		return nil, false, hresultError("look up the Task Scheduler task "+path, hresult)
	}

	return task, true, nil
}

// registerTask registers a new task at path from its XML definition, refusing
// to replace one that exists.
func (f taskFolder) registerTask(path, xml string) error {
	taskPath, err := newBSTR(path)
	if err != nil {
		return err
	}

	definition, err := newBSTR(xml)
	if err != nil {
		return err
	}

	var (
		task     unsafe.Pointer
		userID   variant
		password variant
		sddl     variant
	)

	// RegisterTask(path, xmlText, flags, userId, password, logonType, sddl,
	// ppTask). User and password are empty since the XML sets the principal
	// and an interactive token needs no password.
	hresult := comCall(
		f.folder,
		vtFolderRegisterTask,
		taskPath.ptr(),
		definition.ptr(),
		taskCreate,
		userID.ptr(),
		password.ptr(),
		taskLogonInteractiveToken,
		sddl.ptr(),
		uintptr(unsafe.Pointer(&task)),
	)
	runtime.KeepAlive(taskPath)
	runtime.KeepAlive(definition)
	runtime.KeepAlive(&userID)
	runtime.KeepAlive(&password)
	runtime.KeepAlive(&sddl)

	if failed(hresult) {
		return hresultError("register the Task Scheduler task "+path, hresult)
	}

	release(task)

	return nil
}

func (f taskFolder) deleteTask(path string) error {
	taskPath, err := newBSTR(path)
	if err != nil {
		return err
	}

	hresult := comCall(f.folder, vtFolderDeleteTask, taskPath.ptr(), 0)
	runtime.KeepAlive(taskPath)

	if failed(hresult) {
		return hresultError("delete the Task Scheduler task "+path, hresult)
	}

	return nil
}

// taskState reads IRegisteredTask::get_State.
func taskState(task unsafe.Pointer) (int32, error) {
	var state int32

	hresult := comCall(task, vtTaskGetState, uintptr(unsafe.Pointer(&state)))
	if failed(hresult) {
		return taskStateUnknown, hresultError("read the task state", hresult)
	}

	return state, nil
}

// taskEnabled reads IRegisteredTask::get_Enabled, a VARIANT_BOOL.
func taskEnabled(task unsafe.Pointer) (bool, error) {
	var enabled int16

	hresult := comCall(task, vtTaskGetEnabled, uintptr(unsafe.Pointer(&enabled)))
	if failed(hresult) {
		return false, hresultError("read whether the task is enabled", hresult)
	}

	return enabled != 0, nil
}

// variantTrue is VARIANT_TRUE, a VARIANT_BOOL of -1, in the low 16 bits of
// the argument register.
const variantTrue = 0xFFFF

// setTaskEnabled is IRegisteredTask::put_Enabled. The flag persists across
// logins.
func setTaskEnabled(task unsafe.Pointer, enabled bool) error {
	var value uintptr
	if enabled {
		value = variantTrue
	}

	hresult := comCall(task, vtTaskPutEnabled, value)
	if failed(hresult) {
		return hresultError("set whether the task is enabled", hresult)
	}

	return nil
}

// taskXML reads IRegisteredTask::get_Xml, the definition as registered.
func taskXML(task unsafe.Pointer) (string, error) {
	var xml *uint16

	hresult := comCall(task, vtTaskGetXML, uintptr(unsafe.Pointer(&xml)))
	if failed(hresult) {
		return "", hresultError("read the task definition", hresult)
	}

	return readBSTR(xml), nil
}

// runTask is IRegisteredTask::Run, which starts an instance now.
func runTask(task unsafe.Pointer) error {
	var (
		running unsafe.Pointer
		params  variant
	)

	hresult := comCall(task, vtTaskRun, params.ptr(), uintptr(unsafe.Pointer(&running)))
	runtime.KeepAlive(&params)

	if failed(hresult) {
		return hresultError("start the task", hresult)
	}

	release(running)

	return nil
}

// stopTask is IRegisteredTask::Stop, which ends every running instance.
// Idempotent.
func stopTask(task unsafe.Pointer) error {
	hresult := comCall(task, vtTaskStop, 0)
	if failed(hresult) {
		return hresultError("stop the task", hresult)
	}

	return nil
}

// requireOwnTask refuses a \Neru task someone else registered, like a
// deployment tool or a hand-made one. Ownership is the serviceTaskMarker line
// in the description.
func requireOwnTask(task unsafe.Pointer, path string) error {
	xml, err := taskXML(task)
	if err != nil {
		return err
	}

	if !strings.Contains(xml, serviceTaskMarker) {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"the Task Scheduler task %s carries no %q line in its description, so Neru "+
				"did not register it. Remove it in Task Scheduler or with `schtasks /Delete "+
				"/TN Neru`, and `neru services install` will register Neru's own in its place",
			path,
			serviceTaskMarker,
		)
	}

	return nil
}

func installServiceTask(path string) error {
	binPath, err := getBinaryPath()
	if err != nil {
		return err
	}

	userSID, err := currentUserSID()
	if err != nil {
		return err
	}

	return withTaskFolder(func(folder taskFolder) error {
		existing, found, err := folder.getTask(path)
		if err != nil {
			return err
		}

		if found {
			release(existing)

			return derrors.Newf(
				derrors.CodeInvalidInput,
				"a Task Scheduler task %s already exists. Run `neru services uninstall` "+
					"(or remove it in Task Scheduler if something else registered it) "+
					"before installing again",
				path,
			)
		}

		err = folder.registerTask(path, renderServiceTask(binPath, userSID))
		if err != nil {
			return err
		}

		// A registered task that didn't start would block the next install,
		// so undo the registration on failure, like the other platforms do.
		task, found, err := folder.getTask(path)
		if err != nil {
			_ = folder.deleteTask(path)

			return err
		}

		if !found {
			_ = folder.deleteTask(path)

			return derrors.New(
				derrors.CodeInternal,
				"the Task Scheduler task "+path+" was registered but cannot be found",
			)
		}

		defer release(task)

		err = runTask(task)
		if err != nil {
			_ = folder.deleteTask(path)

			return err
		}

		return nil
	})
}

func uninstallServiceTask(path string) error {
	return withTaskFolder(func(folder taskFolder) error {
		task, found, err := folder.getTask(path)
		if err != nil {
			return err
		}

		// Nothing to uninstall is fine.
		if !found {
			return nil
		}

		defer release(task)

		err = requireOwnTask(task, path)
		if err != nil {
			return err
		}

		// A failed stop leaves the daemon running, so report it.
		err = stopTask(task)
		if err != nil {
			return err
		}

		return folder.deleteTask(path)
	})
}

// errNotInstalled is the error start, stop and restart return with no task.
func errNotInstalled(action, path string) error {
	return derrors.Newf(
		derrors.CodeInvalidInput,
		"services %s: no Task Scheduler task at %s, run `neru services install` first",
		action,
		path,
	)
}

// driveServiceTask runs verb against the installed task. It refuses when there
// is none, and, like uninstall, when Neru did not register the task.
func driveServiceTask(action, path string, verb func(unsafe.Pointer) error) error {
	return withTaskFolder(func(folder taskFolder) error {
		task, found, err := folder.getTask(path)
		if err != nil {
			return err
		}

		if !found {
			return errNotInstalled(action, path)
		}

		defer release(task)

		err = requireOwnTask(task, path)
		if err != nil {
			return err
		}

		return verb(task)
	})
}

// enableAndRunTask undoes disableAndStopTask. It enables the task for login
// and runs it now.
func enableAndRunTask(task unsafe.Pointer) error {
	err := setTaskEnabled(task, true)
	if err != nil {
		return err
	}

	return runTask(task)
}

// disableAndStopTask disables and ends the task, so it stays stopped across
// logins until enableAndRunTask.
func disableAndStopTask(task unsafe.Pointer) error {
	err := setTaskEnabled(task, false)
	if err != nil {
		return err
	}

	return stopTask(task)
}

// restartTask refuses a task disableAndStopTask disabled, which would run the
// daemon while it stays off at login.
func restartTask(task unsafe.Pointer) error {
	enabled, err := taskEnabled(task)
	if err != nil {
		return err
	}

	if !enabled {
		return derrors.New(
			derrors.CodeInvalidInput,
			"the service is stopped, run `neru services start` to start it",
		)
	}

	err = stopTask(task)
	if err != nil {
		return err
	}

	return runTask(task)
}

func installService() error {
	return installServiceTask(serviceTaskPath)
}

func uninstallService() error {
	return uninstallServiceTask(serviceTaskPath)
}

func startService() error {
	return driveServiceTask("start", serviceTaskPath, enableAndRunTask)
}

func stopService() error {
	return driveServiceTask("stop", serviceTaskPath, disableAndStopTask)
}

func restartService() error {
	return driveServiceTask("restart", serviceTaskPath, restartTask)
}

// serviceTaskState is what `neru services status` reports, kept apart from
// the wording so that can be tested without a scheduler.
type serviceTaskState struct {
	installed bool
	// path is where Neru registers its task, installed or not.
	path string
	// state is the TASK_STATE. enabled is the task's flag and triggerEnabled
	// the logon trigger's, which can be switched off separately. Both must be
	// true to start at login.
	state          int32
	enabled        bool
	triggerEnabled bool
}

// logonTriggerEnabled reads the logon trigger's state from a task definition.
// No <Enabled> means enabled. No logon trigger means false.
func logonTriggerEnabled(xml string) bool {
	_, trigger, found := strings.Cut(xml, "<LogonTrigger")
	if !found {
		return false
	}

	trigger, _, _ = strings.Cut(trigger, "</LogonTrigger>")

	return !strings.Contains(trigger, "<Enabled>false</Enabled>")
}

// Task states as `neru services status` prints them, mostly in Task
// Scheduler's words. "ready" is glossed since it means not running. A disabled
// task reads stopped, as on macOS and Linux. taskWordDisabled is for the login
// column.
const (
	taskWordRunning  = "running"
	taskWordReady    = "ready (not running)"
	taskWordQueued   = "queued"
	taskWordDisabled = "disabled"
	taskWordStopped  = "stopped"
	taskWordUnknown  = "unknown"
)

func taskStateWord(state int32) string {
	switch state {
	case taskStateRunning:
		return taskWordRunning
	case taskStateReady:
		return taskWordReady
	case taskStateQueued:
		return taskWordQueued
	case taskStateDisabled:
		return taskWordStopped
	default:
		return taskWordUnknown
	}
}

// describeServiceStatus renders state as one line. A missing task gets a
// normal line with the next step.
func describeServiceStatus(state serviceTaskState) string {
	if !state.installed {
		return "Service not installed: no Task Scheduler task at " + state.path +
			". Run `neru services install` to create it"
	}

	enabled := "enabled"
	if !state.enabled || !state.triggerEnabled {
		enabled = taskWordDisabled
	}

	return "Service installed: " + taskStateWord(state.state) + ", " + enabled + " at login"
}

func statusServiceTask(path string) serviceStatus {
	state := serviceTaskState{path: path}

	err := withTaskFolder(func(folder taskFolder) error {
		task, found, err := folder.getTask(path)
		if err != nil {
			return err
		}

		if !found {
			return nil
		}

		defer release(task)

		state.installed = true

		state.state, err = taskState(task)
		if err != nil {
			return err
		}

		state.enabled, err = taskEnabled(task)
		if err != nil {
			return err
		}

		xml, err := taskXML(task)
		if err != nil {
			return err
		}

		state.triggerEnabled = logonTriggerEnabled(xml)

		return nil
	})
	if err != nil {
		return serviceStatus{
			Supported: true,
			Message:   "Service status unavailable: " + err.Error(),
			Error:     err.Error(),
		}
	}

	return reportServiceStatus(state)
}

// reportServiceStatus is a gathered state as `neru services status` reports it.
func reportServiceStatus(state serviceTaskState) serviceStatus {
	return serviceStatus{
		Supported:     true,
		Installed:     state.installed,
		Running:       state.state == taskStateRunning,
		StartsAtLogin: state.enabled && state.triggerEnabled,
		Message:       describeServiceStatus(state),
	}
}

func statusService() serviceStatus {
	return statusServiceTask(serviceTaskPath)
}
