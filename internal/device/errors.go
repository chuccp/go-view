package device

import internalsystem "github.com/chuccp/go-view/internal/system"

// unsupportedError reports a missing platform capability while preserving the
// device-specific message and matching system.ErrAdapterUnsupported.
type unsupportedError string

func (e unsupportedError) Error() string { return string(e) }

func (e unsupportedError) Is(target error) bool {
	return target == internalsystem.ErrAdapterUnsupported
}
