//go:build !darwin || ios

package agent

func defaultBashExecutor() (BashExecutor, string) {
	return nil, "bash confinement is not validated on this platform"
}
