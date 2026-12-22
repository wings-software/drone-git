package posix

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Regression test for CI-26027. The binary plugin can run these scripts with
// dash, so copy-file-content must not rely on bash syntax.
func TestCopyFileContentPosixShells(t *testing.T) {
	script, err := filepath.Abs("copy-file-content")
	if err != nil {
		t.Fatal(err)
	}

	for _, shell := range []string{"sh", "dash", "bash"} {
		shell := shell
		t.Run(shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s not available", shell)
			}

			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\\nworld\nline2\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("short"), 0644); err != nil {
				t.Fatal(err)
			}
			outputPath := filepath.Join(dir, "output")

			cmd := exec.Command(shellPath, script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PLUGIN_OUTPUT_FILE_PATHS_CONTENT=a.txt,b.txt",
				"DRONE_OUTPUT="+outputPath,
			)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s failed: %v\n%s", shell, err, output)
			}

			got, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}
			want := "a.txt=aGVsbG9cbndvcmxkCmxpbmUyCg--\nb.txt=c2hvcnQK\n"
			if string(got) != want {
				t.Errorf("want output %q, got %q", want, got)
			}
		})
	}
}

func TestCopyFileContentHarnessWorkdir(t *testing.T) {
	script, err := filepath.Abs("copy-file-content")
	if err != nil {
		t.Fatal(err)
	}

	for _, shell := range []string{"sh", "dash", "bash"} {
		shell := shell
		t.Run(shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s not available", shell)
			}

			workdir := t.TempDir()
			absPath := "/ci26395-" + filepath.Base(workdir) + "/step/c.txt"
			if _, err := os.Stat(absPath); err == nil {
				t.Skipf("%s unexpectedly exists", absPath)
			}
			stageDir := filepath.Join(workdir, filepath.Dir(absPath))
			if err := os.MkdirAll(stageDir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(workdir, absPath), []byte("short"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(stageDir, "rel.txt"), []byte("short"), 0644); err != nil {
				t.Fatal(err)
			}
			existing := filepath.Join(t.TempDir(), "existing.txt")
			if err := os.WriteFile(existing, []byte("short"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(workdir+"rel.txt", []byte("wrong"), 0644); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Remove(workdir + "rel.txt") })
			underWorkdir := filepath.Join(workdir, "already.txt")
			if err := os.WriteFile(underWorkdir, []byte("short"), 0644); err != nil {
				t.Fatal(err)
			}
			outputPath := filepath.Join(t.TempDir(), "output")

			cmd := exec.Command(shellPath, script)
			cmd.Dir = stageDir
			cmd.Env = append(os.Environ(),
				"PLUGIN_OUTPUT_FILE_PATHS_CONTENT="+absPath+",rel.txt,"+existing+","+underWorkdir,
				"HARNESS_WORKDIR="+workdir+"/",
				"DRONE_OUTPUT="+outputPath,
			)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s failed: %v\n%s", shell, err, output)
			}

			got, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}
			want := absPath + "=c2hvcnQK\nrel.txt=c2hvcnQK\n" + existing + "=c2hvcnQK\n" + underWorkdir + "=c2hvcnQK\n"
			if string(got) != want {
				t.Errorf("want output %q, got %q\n%s", want, got, output)
			}
		})
	}
}

// The target branch fetch of the merge commit PR strategy opts in to packfile
// URIs (fetch.uriProtocols) so servers that support them can hand out a URL
// for a prebuilt pack. Depth must keep coming from PLUGIN_DEPTH, and no other
// git invocation should get the setting. HARNESS_GIT_DISABLE_PACKFILE_URIS=true
// opts out.
func TestClonePullRequestFetchUriProtocols(t *testing.T) {
	script, err := filepath.Abs("clone-pull-request")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		env  []string
		want []string
	}{
		{
			name: "merge commit with depth",
			env:  []string{"PLUGIN_DEPTH=50"},
			want: []string{
				"-c fetch.uriProtocols=https fetch --depth=50 origin +refs/heads/main:",
				"checkout 1111111 -B main",
				"fetch origin refs/pull/7/head:",
				"merge 2222222",
			},
		},
		{
			name: "merge commit without depth",
			want: []string{
				"-c fetch.uriProtocols=https fetch origin +refs/heads/main:",
				"checkout 1111111 -B main",
				"fetch origin refs/pull/7/head:",
				"merge 2222222",
			},
		},
		{
			name: "merge commit with branch merge strategy",
			env:  []string{"PLUGIN_DEPTH=50", "DRONE_PR_MERGE_STRATEGY_BRANCH=true"},
			want: []string{
				"-c fetch.uriProtocols=https fetch --depth=50 origin +refs/heads/main:",
				"checkout -B main origin/main",
				"fetch origin refs/pull/7/head:",
				"merge 2222222",
			},
		},
		{
			name: "kill switch disables packfile uris",
			env:  []string{"PLUGIN_DEPTH=50", "HARNESS_GIT_DISABLE_PACKFILE_URIS=true"},
			want: []string{
				"fetch --depth=50 origin +refs/heads/main:",
				"checkout 1111111 -B main",
				"fetch origin refs/pull/7/head:",
				"merge 2222222",
			},
		},
		{
			name: "kill switch only honors true",
			env:  []string{"HARNESS_GIT_DISABLE_PACKFILE_URIS=false"},
			want: []string{
				"-c fetch.uriProtocols=https fetch origin +refs/heads/main:",
				"checkout 1111111 -B main",
				"fetch origin refs/pull/7/head:",
				"merge 2222222",
			},
		},
		{
			name: "source branch strategy",
			env:  []string{"PLUGIN_DEPTH=50", "PLUGIN_PR_CLONE_STRATEGY=SourceBranch"},
			want: []string{
				"fetch --depth=50 origin refs/pull/7/head:",
				"checkout 2222222 -B feature",
			},
		},
	}

	for _, shell := range []string{"sh", "dash", "bash"} {
		shell := shell
		shellPath, err := exec.LookPath(shell)
		for _, test := range tests {
			test := test
			t.Run(shell+"/"+test.name, func(t *testing.T) {
				if err != nil {
					t.Skipf("%s not available", shell)
				}

				// stub git that records its arguments, one invocation per line
				binDir := t.TempDir()
				logPath := filepath.Join(t.TempDir(), "git.log")
				stub := "#!/bin/sh\necho \"$@\" >> \"$GIT_ARGS_LOG\"\n"
				if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(stub), 0755); err != nil {
					t.Fatal(err)
				}

				cmd := exec.Command(shellPath, script)
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"GIT_ARGS_LOG="+logPath,
					"PLUGIN_DEPTH=",
					"PLUGIN_PR_CLONE_STRATEGY=",
					"DRONE_PR_MERGE_STRATEGY_BRANCH=",
					"HARNESS_GIT_DISABLE_PACKFILE_URIS=",
					"DRONE_COMMIT_BRANCH=main",
					"DRONE_SOURCE_BRANCH=feature",
					"DRONE_COMMIT_BEFORE=1111111",
					"DRONE_COMMIT_SHA=2222222",
					"DRONE_COMMIT_REF=refs/pull/7/head",
				)
				cmd.Env = append(cmd.Env, test.env...)
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s failed: %v\n%s", shell, err, output)
				}

				raw, err := os.ReadFile(logPath)
				if err != nil {
					t.Fatal(err)
				}
				got := strings.Split(strings.TrimSpace(string(raw)), "\n")
				if strings.Join(got, "\n") != strings.Join(test.want, "\n") {
					t.Errorf("unexpected git invocations\nwant:\n%s\ngot:\n%s",
						strings.Join(test.want, "\n"), strings.Join(got, "\n"))
				}
			})
		}
	}
}

func TestCommits(t *testing.T) {
	remote := fixtureRemote(t)

	base, err := ioutil.TempDir("", "test")
	if err != nil {
		t.Error(err)
		return
	}
	defer os.Remove(base)

	for i, test := range tests {
		local := filepath.Join(base, fmt.Sprint(i))
		err = os.MkdirAll(local, 0777)
		if err != nil {
			t.Error(err)
			return
		}
		initGit(t, local, remote)

		bin, err := filepath.Abs("clone-commit")
		if err != nil {
			t.Error(err)
			return
		}

		cmd := exec.Command(bin)
		cmd.Dir = local
		cmd.Env = scriptEnv(
			fmt.Sprintf("DRONE_COMMIT_BRANCH=%s", test.branch),
			fmt.Sprintf("DRONE_COMMIT_SHA=%s", test.commit),
			fmt.Sprintf("DRONE_WORKSPACE=%s", local),
			fmt.Sprintf("DRONE_REMOTE_URL=%s", remote),
		)

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Error(err)
			t.Log(string(out))
			return
		}

		commit, err := getCommit(local)
		if err != nil {
			t.Error(err)
			return
		}

		branch, err := getBranch(local)
		if err != nil {
			t.Error(err)
			return
		}

		if want, got := test.commit, commit; got != want {
			t.Errorf("Want commit %s, got %s", want, got)
		}

		if want, got := test.branch, branch; got != want {
			t.Errorf("Want branch %s, got %s", want, got)
		}

		file := filepath.Join(local, test.file)
		out, err = ioutil.ReadFile(file)
		if err != nil {
			t.Error(err)
			return
		}

		if want, got := test.text, string(out); want != got {
			t.Errorf("Want file content %q, got %q", want, got)
		}
	}
}

func TestTags(t *testing.T) {
	remote := fixtureRemote(t)

	base, err := ioutil.TempDir("", "test")
	if err != nil {
		t.Error(err)
		return
	}
	defer os.Remove(base)

	for i, test := range tests {
		local := filepath.Join(base, fmt.Sprint(i))
		err = os.MkdirAll(local, 0777)
		if err != nil {
			t.Error(err)
			return
		}
		initGit(t, local, remote)

		bin, err := filepath.Abs("clone-tag")
		if err != nil {
			t.Error(err)
			return
		}

		cmd := exec.Command(bin)
		cmd.Dir = local
		cmd.Env = scriptEnv(
			fmt.Sprintf("DRONE_TAG=%s", test.tag),
			fmt.Sprintf("DRONE_COMMIT_SHA=%s", test.commit),
			fmt.Sprintf("DRONE_WORKSPACE=%s", local),
			fmt.Sprintf("DRONE_REMOTE_URL=%s", remote),
		)

		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Error(err)
			t.Log(string(out))
			return
		}

		commit, err := getCommit(local)
		if err != nil {
			t.Error(err)
			return
		}

		if want, got := test.commit, commit; got != want {
			t.Errorf("Want commit %s, got %s", want, got)
		}

		file := filepath.Join(local, test.file)
		out, err = ioutil.ReadFile(file)
		if err != nil {
			t.Error(err)
			return
		}

		if want, got := test.text, string(out); want != got {
			t.Errorf("Want file content %q, got %q", want, got)
		}
	}
}

func TestPullRequest(t *testing.T) {
	remote := "https://github.com/octocat/Spoon-Knife.git"

	local, err := ioutil.TempDir("", "test")
	if err != nil {
		t.Error(err)
		return
	}
	defer os.Remove(local)
	initGit(t, local, remote)

	bin, err := filepath.Abs("clone-pull-request")
	if err != nil {
		t.Error(err)
		return
	}

	cmd := exec.Command(bin)
	cmd.Dir = local
	cmd.Env = scriptEnv(
		fmt.Sprintf("DRONE_COMMIT_REF=%s", "refs/pull/14596/head"),
		fmt.Sprintf("DRONE_COMMIT_BRANCH=%s", "main"),
		fmt.Sprintf("DRONE_COMMIT_SHA=%s", "26923a8f37933ccc23943de0d4ebd53908268582"),
		fmt.Sprintf("DRONE_WORKSPACE=%s", local),
		fmt.Sprintf("DRONE_REMOTE_URL=%s", remote),
	)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Error(err)
		t.Log(string(out))
		return
	}

	commit, err := getCommit(local)
	if err != nil {
		t.Error(err)
		return
	}

	branch, err := getBranch(local)
	if err != nil {
		t.Error(err)
		return
	}

	if want, got := "26923a8f37933ccc23943de0d4ebd53908268582", commit; got != want {
		t.Errorf("Want commit %s, got %s", want, got)
	}

	if want, got := "main", branch; got != want {
		t.Errorf("Want branch %s, got %s", want, got)
	}

	file := filepath.Join(local, "directory/file.txt")
	out, err = ioutil.ReadFile(file)
	if err != nil {
		t.Error(err)
		return
	}
}

// fixtureRemote unpacks posix/fixtures.tar into a temp directory and returns the greeting repo.
func fixtureRemote(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("tar", "-xf", "fixtures.tar", "-C", dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("extract fixtures.tar: %v\n%s", err, out)
	}
	return filepath.Join(dir, "tmp", "remote", "greeting")
}

// initGit prepares the workspace the way posix/common does before clone-commit,
// clone-tag, and clone-pull-request run.
func initGit(t *testing.T, dir, remote string) {
	t.Helper()
	commands := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "drone@localhost"},
		{"git", "config", "user.name", "drone"},
		{"git", "remote", "add", "origin", remote},
	}
	for _, args := range commands {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
}

// scriptEnv keeps PATH and HOME so git can run, and does not inherit CI DRONE_* or PLUGIN_* values.
func scriptEnv(extra ...string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=safe.directory",
		"GIT_CONFIG_VALUE_0=*",
		"GIT_AUTHOR_NAME=drone",
		"GIT_AUTHOR_EMAIL=drone@localhost",
		"GIT_COMMITTER_NAME=drone",
		"GIT_COMMITTER_EMAIL=drone@localhost",
	}
	if tmp := os.Getenv("TMPDIR"); tmp != "" {
		env = append(env, "TMPDIR="+tmp)
	}
	return append(env, extra...)
}

func getBranch(path string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = path
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func getCommit(path string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = path
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

var tests = []struct {
	branch string
	commit string
	tag    string
	file   string
	text   string
}{
	{
		commit: "9cd29dca0a98f76df94d66493ee54788a18190a0",
		branch: "master",
		tag:    "v1.0.0",
		file:   "hello.txt",
		text:   "hi world\n",
	},
	{
		commit: "bbdf5d4028a6066431f59fcd8d83afff610a55ae",
		branch: "master",
		tag:    "v1.1.0",
		file:   "hello.txt",
		text:   "hello world\n",
	},
	{
		commit: "553af1ca53c9ad54b096d7ff1416f6c4d1e5049f",
		branch: "fr",
		tag:    "v2.0.0",
		file:   "hello.txt",
		text:   "salut monde\n",
	},
	{
		commit: "94b4a1710d1581b8b00c5f7b077026eae3c07646",
		branch: "fr",
		tag:    "v2.1.0",
		file:   "hello.txt",
		text:   "bonjour monde\n",
	},
}

func TestCopyFileContentHarnessWorkdirSlashes(t *testing.T) {
	script, err := filepath.Abs("copy-file-content")
	if err != nil {
		t.Fatal(err)
	}

	for _, shell := range []string{"sh", "dash", "bash"} {
		for _, suffix := range []string{"", "/"} {
			shell, suffix := shell, suffix
			t.Run(shell+"/workdir"+suffix, func(t *testing.T) {
				shellPath, err := exec.LookPath(shell)
				if err != nil {
					t.Skipf("%s not available", shell)
				}

				workdir := t.TempDir()
				absPath := "/ci26395-" + filepath.Base(workdir) + "/step/c.txt"
				if err := os.MkdirAll(filepath.Join(workdir, filepath.Dir(absPath)), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(workdir, absPath), []byte("short"), 0644); err != nil {
					t.Fatal(err)
				}
				underWorkdir := filepath.Join(workdir, "already.txt")
				if err := os.WriteFile(underWorkdir, []byte("short"), 0644); err != nil {
					t.Fatal(err)
				}
				decoy := filepath.Join(workdir, underWorkdir)
				if err := os.MkdirAll(filepath.Dir(decoy), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(decoy, []byte("wrong"), 0644); err != nil {
					t.Fatal(err)
				}
				outputPath := filepath.Join(t.TempDir(), "output")

				cmd := exec.Command(shellPath, script)
				cmd.Dir = workdir
				cmd.Env = append(os.Environ(),
					"PLUGIN_OUTPUT_FILE_PATHS_CONTENT="+absPath+","+underWorkdir,
					"HARNESS_WORKDIR="+workdir+suffix,
					"DRONE_OUTPUT="+outputPath,
				)
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s failed: %v\n%s", shell, err, output)
				}

				got, err := os.ReadFile(outputPath)
				if err != nil {
					t.Fatal(err)
				}
				want := absPath + "=c2hvcnQK\n" + underWorkdir + "=c2hvcnQK\n"
				if string(got) != want {
					t.Errorf("want output %q, got %q\n%s", want, got, output)
				}
			})
		}
	}
}
