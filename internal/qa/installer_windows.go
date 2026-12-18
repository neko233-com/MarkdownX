//go:build windows

package qa

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

// InstallerAcceptance builds an isolated NSIS package and verifies the
// installer hooks: default path, Unicode custom path, in-place upgrade and a
// selective uninstall.
func InstallerAcceptance(root, scratch string, env []string) error {
	folder := filepath.Join(scratch, "installer")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	def := filepath.Join(folder, "Default")
	custom := filepath.Join(folder, "自选 安装目录")
	key := `Software\Microsoft\Windows\CurrentVersion\Uninstall\MarkdownX-QA-` + randomHex(16)
	hook := filepath.Join(root, "scripts", "windows-installer.nsh")
	licenseDir := filepath.Join(root, "resources", "licenses")
	entries, err := os.ReadDir(licenseDir)
	if err != nil {
		return err
	}
	var licenseNames []string
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			licenseNames = append(licenseNames, entry.Name())
		}
	}
	if len(licenseNames) == 0 {
		return fmt.Errorf("no license files to install")
	}
	hookText, err := os.ReadFile(hook)
	if err != nil {
		return err
	}
	for _, name := range licenseNames {
		if !strings.Contains(string(hookText), `\licenses\`+name+`"`) {
			return fmt.Errorf("the installer hook does not uninstall licenses/%s", name)
		}
	}
	installer := filepath.Join(folder, "fixture-setup.exe")
	payload := filepath.Join(folder, "fixture.bin")
	if err := os.WriteFile(payload, []byte("MarkdownX isolated installer fixture"), 0o644); err != nil {
		return err
	}
	script := filepath.Join(folder, "fixture.nsi")
	template := `Unicode true
Name "MarkdownX QA"
OutFile "{{INSTALLER}}"
InstallDir "{{FOLDER}}\NSIS default"
InstallDirRegKey HKCU "{{KEY}}" "InstallLocation"
RequestExecutionLevel user
!include "FileFunc.nsh"
Page directory
Page instfiles
UninstPage instfiles
!define MDX_DEFAULT_INSTALL_DIR "{{DEFAULT}}"
!define MDX_UNINSTALL_KEY "{{KEY}}"
!include "{{HOOK}}"
Function .onInit
    !insertmacro customInit
FunctionEnd
Section
    SetOutPath "$INSTDIR"
    File /oname=MarkdownX.exe "{{PAYLOAD}}"
    File /oname=.mygo-files "{{PAYLOAD}}"
    SetOutPath "$INSTDIR\licenses"
    File "{{LICENSES}}\*.txt"
    WriteUninstaller "$INSTDIR\Uninstall.exe"
    WriteRegStr HKCU "{{KEY}}" "InstallLocation" "$INSTDIR"
SectionEnd
Section "Uninstall"
    DeleteRegKey HKCU "{{KEY}}"
    !insertmacro customUnInstall
    RMDir /r "$INSTDIR"
SectionEnd
`
	replacer := strings.NewReplacer(
		"{{INSTALLER}}", installer, "{{FOLDER}}", folder, "{{KEY}}", key,
		"{{DEFAULT}}", def, "{{HOOK}}", hook, "{{PAYLOAD}}", payload, "{{LICENSES}}", licenseDir,
	)
	if err := os.WriteFile(script, []byte(replacer.Replace(template)), 0o644); err != nil {
		return err
	}
	makensis, err := findMakensis(env)
	if err != nil {
		return err
	}
	if out, err := runOutput(folder, env, makensis, "-V2", "-INPUTCHARSET", "UTF8", script); err != nil {
		return fmt.Errorf("makensis: %v\n%s", err, out)
	}

	installed := func() string {
		entry, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
		defer entry.Close()
		value, _, err := entry.GetStringValue("InstallLocation")
		if err != nil {
			return ""
		}
		return value
	}
	setup := func(path string, code int) error {
		command := quoteArg(installer) + " /S"
		if path != "" {
			command += " /D=" + path
		}
		cmd := exec.Command(installer)
		cmd.Dir = folder
		cmd.Env = env
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: command}
		if err := cmd.Run(); err != nil {
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != code {
				return fmt.Errorf("installer exit code %v, expected %d", err, code)
			}
			return nil
		}
		if code != 0 {
			return fmt.Errorf("installer exit code 0, expected %d", code)
		}
		return nil
	}
	uninstall := func(path string) error {
		if path != def && path != custom {
			return fmt.Errorf("unexpected install path %q", path)
		}
		if installed() != path {
			return fmt.Errorf("registry says %q, expected %q", installed(), path)
		}
		exe := filepath.Join(path, "Uninstall.exe")
		if out, err := runOutput(folder, env, exe, "/S"); err != nil {
			return fmt.Errorf("uninstaller: %v\n%s", err, out)
		}
		deadline := time.Now().Add(10 * time.Second)
		for installed() != "" {
			if time.Now().After(deadline) {
				return fmt.Errorf("isolated uninstaller did not finish")
			}
			time.Sleep(50 * time.Millisecond)
		}
		for _, name := range append([]string{"MarkdownX.exe", ".mygo-files"}, prefixAll("licenses/", licenseNames)...) {
			if _, err := os.Stat(filepath.Join(path, filepath.FromSlash(name))); err == nil {
				return fmt.Errorf("the uninstaller kept %s", name)
			}
		}
		return nil
	}
	defer func() {
		if path := installed(); path != "" {
			_ = uninstall(path)
		}
	}()

	if err := setup("", 0); err != nil {
		return err
	}
	if installed() != def {
		return fmt.Errorf("default install landed in %q", installed())
	}
	if got, err := os.ReadFile(filepath.Join(def, "MarkdownX.exe")); err != nil || string(got) != string([]byte("MarkdownX isolated installer fixture")) {
		return fmt.Errorf("the default install payload is wrong: %v", err)
	}
	note := filepath.Join(def, "licenses", "留存.md")
	if err := os.WriteFile(note, []byte("unrelated file"), 0o644); err != nil {
		return err
	}
	if err := setup(custom, 2); err != nil {
		return err
	}
	if installed() != def {
		return fmt.Errorf("a second install moved the app: %q", installed())
	}
	if _, err := os.Stat(custom); err == nil {
		return fmt.Errorf("the refused install created %q", custom)
	}
	if err := uninstall(def); err != nil {
		return err
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != "unrelated file" {
		return fmt.Errorf("the uninstaller removed an unrelated file: %v", err)
	}
	if err := setup(custom, 0); err != nil {
		return err
	}
	if installed() != custom {
		return fmt.Errorf("the custom install landed in %q", installed())
	}
	if err := setup("", 0); err != nil {
		return err
	}
	if installed() != custom {
		return fmt.Errorf("the upgrade moved the app to %q", installed())
	}
	if got, err := os.ReadFile(filepath.Join(custom, "MarkdownX.exe")); err != nil || string(got) != "MarkdownX isolated installer fixture" {
		return fmt.Errorf("the upgrade payload is wrong: %v", err)
	}
	if err := uninstall(custom); err != nil {
		return err
	}
	if _, err := os.Stat(custom); err == nil {
		return fmt.Errorf("the uninstaller kept %q", custom)
	}
	fmt.Println("Windows installer passed default path, Unicode custom path, in-place upgrade and selective uninstall.")
	return nil
}

func prefixAll(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = prefix + name
	}
	return out
}

func findMakensis(env []string) (string, error) {
	vars := map[string]string{}
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		vars[strings.ToUpper(name)] = value
	}
	if path, err := lookPathIn("makensis", vars["PATH"]); err == nil {
		return path, nil
	}
	var candidates []string
	for _, name := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)"} {
		if dir := vars[name]; dir != "" {
			candidates = append(candidates, filepath.Join(dir, "NSIS", "makensis.exe"))
		}
	}
	matches, _ := filepath.Glob(filepath.Join(vars["LOCALAPPDATA"], "mygo", "nsis-*", "Bin", "makensis.exe"))
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	candidates = append(candidates, matches...)
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", fmt.Errorf("NSIS is needed for Windows installer acceptance (mygo build installs it on Windows)")
}

func lookPathIn(name, pathEnv string) (string, error) {
	for _, dir := range filepath.SplitList(pathEnv) {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
		if info, err := os.Stat(candidate + ".exe"); err == nil && !info.IsDir() {
			return candidate + ".exe", nil
		}
	}
	return "", exec.ErrNotFound
}

// quoteArg quotes one executable path for a CreateProcess command line.
func quoteArg(arg string) string {
	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
}

func runOutput(dir string, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}
