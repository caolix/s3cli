package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestConfigPrecedence 验证按进程的当前目录加载配置，且命令行参数优先。
func TestConfigPrecedence(t *testing.T) {
	t.Chdir(t.TempDir())
	contents := "# connection\nendpoint = https://s3.example.test\nretry=7\ninsecure=true\nsession_token=abc==\naccess_key_id=example\nsecret_access_key=placeholder\nforce_path_style=false\nv2_auth=true\n"
	if err := os.WriteFile(defaultConfigPath, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	root := newConfigTestCommand()
	root.SetArgs([]string{"list", "-e", "https://override.example.test", "--insecure=false"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	flags := root.PersistentFlags()
	for key, want := range map[string]string{
		"endpoint": "https://override.example.test", "retry": "7", "insecure": "false", "tk": "abc==",
		"ak": "example", "sk": "placeholder", "vhost-style": "true", "v2sign": "true",
	} {
		if got := flags.Lookup(key).Value.String(); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// TestConfigPath 验证指定的配置路径和不存在文件的处理。
func TestConfigPath(t *testing.T) {
	t.Chdir(t.TempDir())
	custom := filepath.Join(t.TempDir(), "other.conf")
	if err := os.WriteFile(custom, []byte("retry=3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
		bad  bool
	}{
		{name: "default file absent", args: []string{"list"}, want: "0"},
		{name: "explicit file", args: []string{"list", "--config", custom}, want: "3"},
		{name: "explicit default file absent", args: []string{"--config", defaultConfigPath, "list"}, bad: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newConfigTestCommand()
			root.SetArgs(tc.args)
			err := root.Execute()
			if tc.bad {
				if err == nil || !strings.Contains(err.Error(), defaultConfigPath) {
					t.Fatalf("expected missing config error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := root.PersistentFlags().Lookup("retry").Value.String(); got != tc.want {
				t.Errorf("retry = %q, want %q", got, tc.want)
			}
		})
	}
}

// newConfigTestCommand 构建带子命令的测试入口，并运行实际的配置读取逻辑。
func newConfigTestCommand() *cobra.Command {
	root := &cobra.Command{Use: "s3cli", SilenceErrors: true, SilenceUsage: true}
	path := root.PersistentFlags().String(configFlag, defaultConfigPath, "")
	root.PersistentFlags().StringP("endpoint", "e", "", "")
	root.PersistentFlags().Int("retry", 0, "")
	root.PersistentFlags().Bool("insecure", false, "")
	root.PersistentFlags().String("tk", "", "")
	root.PersistentFlags().String("ak", "", "")
	root.PersistentFlags().String("sk", "", "")
	root.PersistentFlags().Bool("vhost-style", false, "")
	root.PersistentFlags().Bool("v2sign", false, "")
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		return loadConfig(cmd.Root(), *path)
	}
	root.AddCommand(&cobra.Command{Use: "list", Run: func(*cobra.Command, []string) {}})
	return root
}
