package backup

import (
	"fmt"
	"sync"
)

// Operation is work on the backups of a router. Only one runs per router at a time.
type Operation string

// The operations that exclude each other.
const (
	OperationBackup  Operation = "backup"
	OperationRestore Operation = "restore"
	OperationDelete  Operation = "deletion"
)

var (
	operationsGuard sync.Mutex
	operations      = map[string]Operation{}
)

// ConflictError is returned when another operation is running on the router.
type ConflictError struct {
	Running Operation
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("a backup operation (%s) is in progress on this router", e.Running)
}

// Begin claims the router at host for op. It returns the operation already running there, or ""
// when the claim succeeded and the caller must call End.
func Begin(host string, op Operation) (running Operation) {
	operationsGuard.Lock()
	defer operationsGuard.Unlock()
	if current, busy := operations[host]; busy {
		return current
	}
	operations[host] = op
	return ""
}

// End releases the router at host.
func End(host string) {
	operationsGuard.Lock()
	defer operationsGuard.Unlock()
	delete(operations, host)
}
