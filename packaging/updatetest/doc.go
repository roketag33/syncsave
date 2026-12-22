// Package updatetest holds the end-to-end test of the signed update (story
// 4.8, E04-REQ-132 to E04-REQ-135): a version N installed as a player
// installs it (NSIS installer, AppImage, Daemon alone under systemd) is
// enrolled with a real Service, refuses a forged manifest, then becomes the
// version N+1 that the Service publishes, its state and its saves left as
// they were.
//
// The test runs on throwaway machines only (jobs update-windows and
// update-linux of ci.yml): it installs SyncSave for the current user. It is
// compiled with the build tag updatetest alone:
//
//	go test -count=1 -tags updatetest -run TestAppImage ./packaging/updatetest/
package updatetest
