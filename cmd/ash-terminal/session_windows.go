//go:build windows

package main

// Windows terminal sessions need ConPTY (CreatePseudoConsole), which
// creack/pty does not provide. The UI and config layers are platform
// neutral; implement startSession here with a ConPTY library (e.g.
// github.com/UserExistsError/conpty) returning the same session interface,
// and tabs will work on Windows without UI changes. Until then the app
// builds and runs on Windows, and opening a tab reports this clearly
// instead of failing obscurely.

func startSession(cfg Config, cols, rows int, onOutput func([]byte)) (session, string, error) {
	_, _, label := commandFor(cfg)
	return nil, label, errSessionUnsupported
}
