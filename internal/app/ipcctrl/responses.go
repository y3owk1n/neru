package ipcctrl

import "github.com/y3owk1n/neru/v2/internal/adapter/ipc"

// succeed builds a success reply with a message and no data.
func succeed(message string) ipc.Response {
	return ipc.Response{
		Success: true,
		Message: message,
		Code:    ipc.CodeOK,
	}
}

// refuseAction builds the reply for a request that could not be used as given.
func refuseAction(message string) ipc.Response {
	return failWith(ipc.CodeInvalidInput, message)
}

// failAction builds the reply for a request that was understood but could not
// be carried out.
func failAction(message string) ipc.Response {
	return failWith(ipc.CodeActionFailed, message)
}

// failWith builds a failure reply with the given code.
func failWith(code, message string) ipc.Response {
	return ipc.Response{
		Success: false,
		Message: message,
		Code:    code,
	}
}
