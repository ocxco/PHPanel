//go:build !windows && !linux

package panel

type runtimeLease struct{}

func acquireRuntimeLease(string, Instance) (*runtimeLease, error) { return &runtimeLease{}, nil }
func (*runtimeLease) release()                                    {}
