package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Size limits for the small release files.
const (
	maxSumsBytes     = 1 << 20
	maxSigBytes      = 4 << 10
	maxBreakingBytes = 64 << 10
)

// tmpAge is how old a leftover download must be before it is removed, so a
// download running in another fetchhost at the same time is left alone.
const tmpAge = pkgman.Time_Hour

const smokeTimeout = 15 * pkgman.Time_Second

// smokeWaitDelay is how long the output may stay open after the app has
// exited or been stopped.
const smokeWaitDelay = pkgman.Time_Second

// Install downloads, checks and installs version v into app/<v>. It does
// nothing when v is installed already. It never changes app/current. On any
// failure the download is deleted and the current install is untouched.
func (m *Manager) Install(ctx pkgman.Context_Context, v string) *models.AppError {
	if err := m.ready(); err != nil {
		return err
	}
	if m.isInstalled(v) {
		return nil
	}
	if _, err := pkgman.OS_Lstat(m.appDir(v)); err == nil {
		return models.NewAppError("installman.folder_exists", nil).With("path", m.appDir(v))
	}
	rel, err := m.release(ctx, v)
	if err != nil {
		return err
	}

	work, err := m.workDir()
	if err != nil {
		return err
	}
	defer pkgman.OS_RemoveAll(work)

	m.say("Downloading fetchhost " + v + "...")
	sums, info, err := m.signedFiles(ctx, rel, work)
	if err != nil {
		return err
	}
	archiveName := models.AppArchiveName(v, m.GOOS, m.GOARCH)
	want, ok := sums[archiveName]
	if !ok {
		return models.NewAppError("installman.no_build", nil).With("version", v).With("platform", m.GOOS+"/"+m.GOARCH)
	}
	asset, ok := rel.Assets[archiveName]
	if !ok {
		return models.NewAppError("installman.no_build", nil).With("version", v).With("platform", m.GOOS+"/"+m.GOARCH)
	}
	archive := pkgman.Path_filepath_Join(work, archiveName)
	if err := m.downloadFile(ctx, asset, archive, m.MaxDownload); err != nil {
		return err
	}
	got, herr := tools.FileSHA256(archive)
	if herr != nil {
		return models.NewAppError("tools.file_read", herr).With("path", archive)
	}
	if got != want {
		return models.NewAppError("installman.hash_mismatch", nil).With("version", v).With("file", archiveName)
	}

	partial := pkgman.Path_filepath_Join(work, v+".partial")
	if err := pkgman.OS_Mkdir(partial, dirMode); err != nil {
		return models.NewAppError("tools.folder_bad", err).With("path", partial)
	}
	rules := tools.ExtractRules{
		Files:    map[string]pkgman.IO_fs_FileMode{binaryName: exeMode, licenseName: fileMode},
		MaxBytes: m.MaxDownload,
	}
	if err := tools.ExtractTarGz(archive, partial, rules); err != nil {
		return models.NewAppError("installman.archive_bad", nil).With("version", v).With("reason", err.Args["reason"])
	}
	if err := checkBinary(pkgman.Path_filepath_Join(partial, binaryName)); err != nil {
		return err.With("version", v)
	}
	// Keep the verified breaking.json, so later runs know it without the network.
	if data, jerr := pkgman.JSON_Marshal(info); jerr == nil {
		pkgman.OS_WriteFile(pkgman.Path_filepath_Join(partial, models.AppBreakingFile), data, fileMode)
	}
	if err := smokeTest(ctx, pkgman.Path_filepath_Join(partial, binaryName), v); err != nil {
		return err
	}

	if err := tools.EnsureDir(m.appDir(), dirMode); err != nil {
		return models.NewAppError("tools.folder_bad", err).With("path", m.appDir())
	}
	if _, err := pkgman.OS_Lstat(m.appDir(v)); err == nil {
		return models.NewAppError("installman.folder_exists", nil).With("path", m.appDir(v))
	}
	if err := pkgman.OS_Rename(partial, m.appDir(v)); err != nil {
		return models.NewAppError("installman.install_failed", err).With("version", v)
	}
	return nil
}

// signedFiles downloads SHA256SUMS and its signature, checks the signature,
// then downloads breaking.json and checks it against the signed list.
func (m *Manager) signedFiles(ctx pkgman.Context_Context, rel models.AppRelease, work string) (map[string]string, models.BreakingInfo, *models.AppError) {
	var info models.BreakingInfo
	sumsAsset, ok1 := rel.Assets[models.AppSumsFile]
	sigAsset, ok2 := rel.Assets[models.AppSumsSigFile]
	if !ok1 || !ok2 {
		return nil, info, models.NewAppError("installman.unsigned", nil).With("version", rel.Version)
	}
	sumsPath := pkgman.Path_filepath_Join(work, models.AppSumsFile)
	sigPath := pkgman.Path_filepath_Join(work, models.AppSumsSigFile)
	if err := m.downloadFile(ctx, sumsAsset, sumsPath, maxSumsBytes); err != nil {
		return nil, info, err
	}
	if err := m.downloadFile(ctx, sigAsset, sigPath, maxSigBytes); err != nil {
		return nil, info, err
	}
	sumsData, err1 := pkgman.OS_ReadFile(sumsPath)
	sigData, err2 := pkgman.OS_ReadFile(sigPath)
	if err1 != nil || err2 != nil {
		return nil, info, models.NewAppError("tools.file_read", nil).With("path", work)
	}
	if err := tools.VerifyDetached(m.Keys, sumsData, sigData); err != nil {
		return nil, info, models.NewAppError("installman.signature_bad", nil).With("version", rel.Version)
	}
	sums, err := models.ParseSHA256Sums(sumsData)
	if err != nil {
		return nil, info, err
	}

	want, listed := sums[models.AppBreakingFile]
	asset, present := rel.Assets[models.AppBreakingFile]
	if !listed || !present {
		return nil, info, models.NewAppError("installman.release_file_bad", pkgman.Errors_New("it is missing")).With("file", models.AppBreakingFile)
	}
	path := pkgman.Path_filepath_Join(work, models.AppBreakingFile)
	if err := m.downloadFile(ctx, asset, path, maxBreakingBytes); err != nil {
		return nil, info, err
	}
	data, rerr := pkgman.OS_ReadFile(path)
	if rerr != nil {
		return nil, info, models.NewAppError("tools.file_read", rerr).With("path", path)
	}
	if tools.SHA256Hex(data) != want {
		return nil, info, models.NewAppError("installman.hash_mismatch", nil).With("version", rel.Version).With("file", models.AppBreakingFile)
	}
	info, err = models.ParseBreaking(data)
	if err != nil {
		return nil, info, err
	}
	return sums, info, nil
}

// downloadFile saves one release file at path, at most max bytes.
func (m *Manager) downloadFile(ctx pkgman.Context_Context, a models.ReleaseAsset, path string, max int64) *models.AppError {
	f, err := pkgman.OS_OpenFile(path, pkgman.OS_O_WRONLY|pkgman.OS_O_CREATE|pkgman.OS_O_EXCL, 0o600)
	if err != nil {
		return models.NewAppError("tools.file_write", err).With("path", path)
	}
	derr := m.Source.Download(ctx, a, f, max)
	if cerr := f.Close(); derr == nil && cerr != nil {
		return models.NewAppError("tools.file_write", cerr).With("path", path)
	}
	return derr
}

// workDir makes a fresh folder under <root>/tmp for one install, after
// removing old leftovers there.
func (m *Manager) workDir() (string, *models.AppError) {
	tmp := pkgman.Path_filepath_Join(m.Root, tmpDirName)
	if err := tools.EnsureDir(tmp, dirMode); err != nil {
		return "", models.NewAppError("tools.folder_bad", err).With("path", tmp)
	}
	if entries, err := pkgman.OS_ReadDir(tmp); err == nil {
		for _, e := range entries {
			if info, ierr := e.Info(); ierr == nil && pkgman.Time_Since(info.ModTime()) > tmpAge {
				pkgman.OS_RemoveAll(pkgman.Path_filepath_Join(tmp, e.Name()))
			}
		}
	}
	dir := pkgman.Path_filepath_Join(tmp, "dl-"+pkgman.Crypto_rand_Text())
	if err := pkgman.OS_Mkdir(dir, 0o700); err != nil {
		return "", models.NewAppError("tools.folder_bad", err).With("path", dir)
	}
	return dir, nil
}

// checkBinary checks the new app is a plain executable file.
func checkBinary(path string) *models.AppError {
	info, err := pkgman.OS_Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return models.NewAppError("installman.archive_bad", nil).With("reason", "the app in it is not an executable file")
	}
	return nil
}

// smokeTest runs the app at path with "version" and needs the expected
// version back. Only the version check variable is passed to it.
func smokeTest(ctx pkgman.Context_Context, path, v string) *models.AppError {
	ctx, cancel := pkgman.Context_WithTimeout(ctx, smokeTimeout)
	defer cancel()
	cmd := pkgman.OS_exec_CommandContext(ctx, path, "version")
	cmd.Env = []string{VersionCheckEnv + "=1"}
	cmd.Dir = pkgman.Path_filepath_Dir(path)
	// The app runs in its own process group, so a timeout stops anything it
	// started too, and a child left holding the output cannot keep us here.
	cmd.SysProcAttr = &pkgman.Syscall_SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return pkgman.Syscall_Kill(-cmd.Process.Pid, pkgman.Syscall_SIGKILL) }
	cmd.WaitDelay = smokeWaitDelay
	out, err := cmd.Output()
	stopped := ctx.Err() != nil || pkgman.Errors_Is(err, pkgman.OS_exec_ErrWaitDelay)
	if stopped && cmd.Process != nil { // nil when it was stopped before it started
		pkgman.Syscall_Kill(-cmd.Process.Pid, pkgman.Syscall_SIGKILL)
	}
	got := pkgman.Strings_TrimSpace(string(out))
	if err != nil || got != "fetchhost: "+v {
		reason := "it reported " + pkgman.Strconv_Quote(firstLine(got))
		if err != nil {
			reason = "it did not run (" + err.Error() + ")"
		}
		return models.NewAppError("installman.smoke_failed", nil).With("version", v).With("reason", reason)
	}
	return nil
}

func firstLine(s string) string {
	if i := pkgman.Strings_IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}
