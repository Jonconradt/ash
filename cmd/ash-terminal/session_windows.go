//go:build windows

package main

// Windows terminal sessions need ConPTY (CreatePseudoConsole), which
// creack/pty does not provide. The UI and config layers are platform
// neutral; implement startSession here with a ConPTY library (e.g.
// github.com/UserExistsError/conpty) returning the same session interface,
// and tabs will work on Windows without UI changes. Until then the app
// builds and runs on Windows, and opening a tab reports this clearly
// instead of failing obscurely.

func startSession(_ tabCommand, _, _ int, _ func([]byte)) (session, error) {
	return nil, errSessionUnsupported
}
